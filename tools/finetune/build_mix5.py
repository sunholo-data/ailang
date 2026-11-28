#!/usr/bin/env python3
"""Pilot-5 training mix: single-turn language examples (docs/docs/finetuning/pilot-5.md).

Each example is one user message and one assistant message, in the shape the single-shot test
sends (cmd/ailang/eval_benchmark.go):

    user       <teaching prompt>\\n\\n## Task\\n\\n<task description>
    assistant  <the verified program>

The teaching prompt is `none` or `slim`, alternating by the program's hash. The full prompt is
about 27,000 tokens, more than twice the trainer's sequence limit, so it is not rendered here;
whether a fine-tune still works with it is measured at test time instead.

Only split == "train" records are used. Validation is 5% of the near-duplicate GROUPS, so no
validation program has a sibling in training.

--eval adds passing solutions to TRAINING-split benchmarks (extract_lang.py's eval.jsonl; held-out
tasks are already excluded there). They are the only examples shaped like the test: read stdin,
print exact output, `module benchmark/solution`. At most --eval-cap per task, each from a different
model where possible, re-checked with the pinned compiler; a task's solutions go to one split.

  python3 -I tools/finetune/build_mix5.py --desc desc.jsonl --prompts DIR --out DIR [--limit N]
      [--eval eval.jsonl --eval-cap 8]

Round 6 (design_docs/planned/v1_1_0/m-finetune-round6-useful-12b.md). With neither flag below the
output is byte-identical to the mix c build.
  --prompt NAME      render EVERY example under one prompt (NAME or NAME.md in --prompts, e.g.
                     ft-compact-v1; none/slim also accepted). Train/valid assignment is unchanged.
                     Records whose path names a held-out task (heldout.json) are dropped and counted.
  --reference FILE   append stdlib_reference.py entries, one example each, under the same prompt.
                     An entry follows its source program's split when that program is in this mix,
                     else a stable hash of module.name (1 in 20 to valid); each entry goes wholly to
                     one side. Needs --prompt.
  --tokenizer DIR    exact length check with the training render (train2._render; transformers on
                     CPU, MLX is never loaded): examples over --max-tokens (12288) are dropped and
                     counted, token totals go in mix_report.json. Run under the fine-tune venv.
                     Without it, --prompt/--reference need an explicit --max-chars.
"""
import argparse
import collections
import json
import os
import hashlib
import random
import sys

sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))
from stdlib_reference import heldout_path  # noqa: E402  one held-out path rule for mix and entries

PROMPTS = {"none": "ft-none.md", "slim": "ft-slim-v1.md"}
HERE = os.path.dirname(os.path.abspath(__file__))
REF_TASK = "Show the signature of `{name}` from `{module}` and one short use."


def load_prompt(prompts_dir, name):
    fn = PROMPTS.get(name) or (name if name.endswith(".md") else name + ".md")
    return open(os.path.join(prompts_dir, fn)).read().strip()


def token_counter(tokdir):
    """len(training render) for a messages list: train2._render on a transformers tokenizer.
    mlx_lm.load_tokenizer wraps the same tokenizer; MLX is blocked so no GPU is touched."""
    for m in ("mlx", "mlx_lm"):
        sys.modules.setdefault(m, None)
    from transformers import AutoTokenizer
    from train2 import _render
    tok = AutoTokenizer.from_pretrained(os.path.expanduser(tokdir))
    return lambda msgs: len(_render(tok, msgs))


def reference_split(e, split_of_hash, valid_share=20):
    if e.get("source_hash") in split_of_hash:
        return split_of_hash[e["source_hash"]]
    h = int(hashlib.sha256(f"{e['module']}.{e['name']}".encode()).hexdigest(), 16)
    return "valid" if h % valid_share == 0 else "train"


def stats(vals):
    v = sorted(vals)
    if not v:
        return {}
    return {"n": len(v), "total": sum(v), "median": v[len(v) // 2], "p95": v[min(len(v) - 1, int(len(v) * 0.95))], "max": v[-1]}


def main(argv=None):
    ap = argparse.ArgumentParser()
    ap.add_argument("--desc", required=True)
    ap.add_argument("--prompts", required=True)
    ap.add_argument("--out", required=True)
    ap.add_argument("--limit", type=int, default=0)
    ap.add_argument("--max-chars", type=int)  # default 24000 (~8k tokens, under the 12,288 sequence limit)
    ap.add_argument("--seed", type=int, default=17)
    ap.add_argument("--eval")
    ap.add_argument("--eval-cap", type=int, default=8)
    ap.add_argument("--prompt")
    ap.add_argument("--reference")
    ap.add_argument("--tokenizer")
    ap.add_argument("--max-tokens", type=int, default=12288)
    ap.add_argument("--heldout", default=os.path.join(HERE, "heldout.json"))
    a = ap.parse_args(argv)
    r6 = bool(a.prompt or a.reference)
    if a.reference and not a.prompt:
        ap.error("--reference needs --prompt (entries are rendered under that one prompt)")
    if r6 and not a.tokenizer and a.max_chars is None:
        ap.error("--prompt/--reference: pass --tokenizer (exact) or an explicit --max-chars")
    if a.max_chars is None:
        a.max_chars = 24000
    ntok = token_counter(a.tokenizer) if a.tokenizer else None
    if a.prompt:
        prompts = {a.prompt: load_prompt(a.prompts, a.prompt)}
    else:
        prompts = {k: open(os.path.join(a.prompts, f)).read().strip() for k, f in PROMPTS.items()}
    held = set()
    if r6:
        h = json.load(open(a.heldout))
        held = set(h["core"] + h["stretch"] + h.get("retired_excluded", []))
    recs = [json.loads(line) for line in open(a.desc)]
    rep = collections.Counter()
    rep["heldback_test"] = sum(r["split"] != "train" for r in recs)
    recs = [r for r in recs if r["split"] == "train"]
    rnd = random.Random(a.seed)
    rnd.shuffle(recs)
    if a.limit:
        recs = recs[:a.limit]
    if a.eval:
        sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))
        from indist_test import check
        per = collections.defaultdict(list)
        for line in open(a.eval):
            d = json.loads(line)
            if d.get("task"):
                per[d["benchmark"]].append(d)
        for bid in sorted(per):
            items = per[bid]
            rnd.shuffle(items)
            kept, models, codes = 0, set(), set()
            for want_new_model in (True, False):
                for d in items:
                    h = hashlib.sha256(d["code"].encode()).hexdigest()[:16]
                    if kept >= a.eval_cap or h in codes or (want_new_model and d["model"] in models):
                        continue
                    if not check(d["code"])[0]:
                        rep["eval_fails_pinned_check"] += 1
                        codes.add(h)
                        continue
                    codes.add(h)
                    models.add(d["model"])
                    kept += 1
                    recs.append({"hash": h, "group": "bench:" + bid, "split": "train", "task": d["task"], "code": d["code"], "kind": "bench"})
        rnd.shuffle(recs)
    groups = sorted({str(r["group"]) for r in recs})
    rnd.shuffle(groups)
    valid_groups = set(groups[:max(1, len(groups) // 20)])
    os.makedirs(a.out, exist_ok=True)
    out = {"train": open(os.path.join(a.out, "train.jsonl"), "w"), "valid": open(os.path.join(a.out, "valid.jsonl"), "w")}
    chars = collections.Counter()
    toks = collections.defaultdict(list)
    lens = collections.defaultdict(list)
    kinds = collections.Counter()

    def emit(split, kind, user, target):
        msgs = [{"role": "user", "content": user}, {"role": "assistant", "content": target.strip()}]
        if r6 and not user.startswith(prompts[a.prompt]):
            raise ValueError("rendered example does not begin with the prompt")
        if ntok is not None:
            n = ntok(msgs)
            if n > a.max_tokens:
                rep["over_max_tokens"] += 1
                rep[f"over_max_tokens:{kind}"] += 1
                return
            toks[split].append(n)
        elif len(user) + len(target) > a.max_chars:
            rep["too_long"] += 1
            return
        out[split].write(json.dumps({"messages": msgs}) + "\n")
        rep[f"{split}:{kind}"] += 1
        kinds[kind] += 1
        chars[split] += len(user) + len(target)
        lens[split].append(len(user) + len(target))

    split_of_hash = {}
    for r in recs:
        split = "valid" if str(r["group"]) in valid_groups else "train"
        split_of_hash.setdefault(r["hash"], split)
        if held and heldout_path(r.get("path", ""), held):
            rep["heldout_path_excluded"] += 1
            continue
        kind = a.prompt or ("none" if int(r["hash"], 16) % 2 == 0 else "slim")
        user = f"{prompts[a.prompt or kind]}\n\n## Task\n\n{r['task']}"
        kind = ("bench-" if r.get("kind") == "bench" else "") + kind
        emit(split, kind, user, r["code"])
    if a.reference:
        seen = set()
        for line in open(a.reference):
            e = json.loads(line)
            key = (e["module"], e["name"])
            if key in seen:
                rep["reference_duplicate"] += 1
                continue
            seen.add(key)
            if heldout_path(e.get("source_path", ""), held):
                rep["reference_heldout_excluded"] += 1
                continue
            target = e.get("target") or f"-- {e['module']}: {e['signature']}\n{e['program'].strip()}\n"
            user = f"{prompts[a.prompt]}\n\n## Task\n\n{REF_TASK.format(name=e['name'], module=e['module'])}"
            emit(reference_split(e, split_of_hash), "ref-" + a.prompt, user, target)
    for f in out.values():
        f.close()
    report = {"samples": dict(rep), "approx_tokens": {k: v // 3 for k, v in chars.items()}}
    if r6 or ntok is not None:
        report["prompt"] = a.prompt or "none/slim by hash"
        report["kinds"] = dict(kinds)
        report["dropped"] = {k: rep[k] for k in ("too_long", "over_max_tokens", "heldout_path_excluded",
                                                 "reference_heldout_excluded", "reference_duplicate", "eval_fails_pinned_check") if rep[k]}
        report["chars"] = {k: stats(v) for k, v in lens.items()}
        if ntok is not None:
            report["max_tokens"] = a.max_tokens
            report["tokens"] = {k: stats(v) for k, v in toks.items()}
            report["tokens"]["all"] = stats(toks["train"] + toks["valid"])
    json.dump(report, open(os.path.join(a.out, "mix_report.json"), "w"), indent=1)
    print(json.dumps(report))


if __name__ == "__main__":
    main()
