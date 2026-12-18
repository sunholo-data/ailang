#!/usr/bin/env python3
"""Unified Round 7 dataset builder (`--mode g1` and `--mode g2`).

Combines mode-consistent pure-AILANG code items (`enable_thinking=False` prefill in
train2.py) with same-family Gemma 4 Context Distillation (`reasoning` present) and
verified `synth_compare.py` lean-pi agent episodes (`tools` present). Enforces held-out
exclusion across all 8 sources, canonical group 95/5 split, and exact token checks.
"""
import argparse
import collections
import hashlib
import json
import os
import random
import re
import sys

HERE = os.path.dirname(os.path.abspath(__file__))
if HERE not in sys.path:
    sys.path.insert(0, HERE)

import build_mix2  # noqa: E402
import distill_gemma4  # noqa: E402
import indist_test  # noqa: E402
import synth_compare  # noqa: E402

try:
    import extract_lang  # noqa: E402
except ModuleNotFoundError as _exc:
    if _exc.name != "yaml":
        raise
    import types as _types
    sys.modules["yaml"] = _types.ModuleType("yaml")
    try:
        import extract_lang  # noqa: E402
    finally:
        sys.modules.pop("yaml", None)

FT = os.path.expanduser("~/models/finetune")
REF_TASK = "Show the signature of `{name}` from `{module}` and one short use."
MOD_RE = re.compile(r"^\s*module\s+([\w/.\-]+)", re.M)
IMPORT_RE = re.compile(r"^\s*import\s+([^\n]+)", re.M)
TYPE_RE = re.compile(r"^\s*(?:export\s+)?type\s+([A-Za-z_]\w*)", re.M)
FUNC_RE = re.compile(
    r"^\s*(?:export\s+)?(?:pure\s+)?func\s+([A-Za-z_]\w*\s*(?:\[[^\]]+\])?\s*\([^)\n]*\)(?:\s*->\s*[^={\n]+)?)",
    re.M,
)
_CTRL_TOKENS = ("<|channel>", "<channel|>", "<|turn>", "<turn|>", "<|think|>", "<bos>")


def _clean_plan_text(s: str, max_chars: int = 380) -> str:
    for tok in _CTRL_TOKENS:
        s = s.replace(tok, "")
    s = re.sub(r"[ \t]+", " ", s).strip()
    if len(s) > max_chars:
        s = s[:max_chars].rsplit(" ", 1)[0].rstrip(",;:") + "."
    return s


def synthesize_code_plan(code: str) -> str:
    """Build a concise, 100% source-accurate structural plan (~25-65 tokens) for unreasoned code rows.

    Field Note 30: under enable_thinking=True, every weight=1 turn must open <|channel>thought,
    emit non-empty planning text, and close <channel|> in mask=1 so the adapter neither collapses
    thought to 0 tokens (f1) nor writes raw code inside <|channel>thought without <channel|> (g1),
    while keeping ~90% of unmasked tokens on verified AILANG code (avoiding Run e's prose dilution).
    """
    m_mod = MOD_RE.search(code)
    imports = [m.group(1).strip() for m in IMPORT_RE.finditer(code)][:4]
    types = [m.group(1).strip() for m in TYPE_RE.finditer(code)][:4]
    funcs = []
    for m in FUNC_RE.finditer(code):
        sig = re.sub(r"\s+", " ", m.group(1)).strip()
        for cut in (" requires ", " ensures ", " tests "):
            idx = sig.find(cut)
            if idx != -1:
                sig = sig[:idx].strip()
        funcs.append(sig)
        if len(funcs) >= 5:
            break

    parts = [f"Plan module `{m_mod.group(1)}`." if m_mod else "Plan AILANG declarations for this slice."]
    if imports:
        parts.append("Imports: " + ", ".join(f"`{imp}`" for imp in imports) + ".")
    if types:
        parts.append("Types: " + ", ".join(f"`{t}`" for t in types) + ".")
    if funcs:
        parts.append("Functions: " + ", ".join(f"`{fn}`" for fn in funcs) + ".")
    has_contracts = bool(re.search(r"\b(?:requires|ensures)\s*\{", code))
    has_tests = bool(re.search(r"\btests\s*\[", code))
    if has_contracts and has_tests:
        parts.append("Verify `requires`/`ensures` contracts and inline `tests` tables.")
    elif has_contracts:
        parts.append("Include `requires`/`ensures` contracts.")
    elif has_tests:
        parts.append("Include inline `tests` cases.")
    if len(parts) == 1:
        parts.append("Write clean, type-safe AILANG definitions that pass `ailang check`.")
    return _clean_plan_text("\n".join(parts))


def synthesize_ref_plan(module: str, name: str, signature: str) -> str:
    return _clean_plan_text(
        f"Import `{name}` (`{signature}`) from `{module}` and write a minimal runnable example demonstrating its exact type and effect signature."
    )


def synthesize_repair_plan(error: str, fixed: str) -> str:
    err_lines = [ln.strip() for ln in (error or "").splitlines() if ln.strip()]
    diag = err_lines[0][:160] if err_lines else "compiler check failure"
    base_plan = synthesize_code_plan(fixed)
    return _clean_plan_text(f"Diagnose compiler error: {diag}\n{base_plan}", max_chars=420)


def _sha16(s: str) -> str:
    return hashlib.sha256(s.encode("utf-8")).hexdigest()[:16]


def _read_jsonl(path: str):
    with open(os.path.expanduser(path), encoding="utf-8") as f:
        for line in f:
            if line.strip():
                yield json.loads(line)


def is_heldout_path(path: str, held: set[str]) -> bool:
    if not path:
        return False
    parts = [p for p in path.replace("\\", "/").split("/") if p]
    if not parts:
        return False
    stem = os.path.splitext(parts[-1])[0]
    return any(distill_gemma4.is_heldout_id(p, held) for p in parts[:-1]) or distill_gemma4.is_heldout_id(stem, held)


def load_heldout_set(path: str | None = None) -> set[str]:
    if not path:
        return extract_lang.load_heldout()
    with open(os.path.expanduser(path), encoding="utf-8") as f:
        h = json.load(f)
    return set(h["core"] + h["stretch"] + h.get("retired_excluded", []))


def choose_prompt(key: str, none_frac: float, compact_p: str, none_p: str) -> tuple[str, str]:
    if none_frac > 0 and int(_sha16(key)[:8], 16) / float(16**8) < none_frac:
        return "ft-none", none_p
    return "ft-compact-v1", compact_p


def extract_example_task(rel_path: str, code: str) -> str:
    m_task = re.search(r"^(?:--|//)\s*Task:\s*(.+)$", code, re.M)
    m_mod = MOD_RE.search(code)
    mod = m_mod.group(1) if m_mod else os.path.splitext(rel_path)[0]
    if m_task:
        return f"Write an AILANG module `{mod}`.\n\n{m_task.group(1).strip()}"
    notes = []
    for ln in code.splitlines():
        st = ln.strip()
        if not st:
            continue
        if st.startswith(("--", "//")):
            notes.append(st[2:].strip())
        elif st.startswith("module "):
            continue
        else:
            break
    summary = " ".join(x for x in notes if x)[:500]
    return f"Write AILANG module `{mod}` ({rel_path}).\n\n{summary}" if summary else f"Write AILANG module `{mod}` from `{rel_path}`."


def make_token_processor(tokdir: str):
    for m in ("mlx", "mlx_lm"):
        sys.modules.setdefault(m, None)
    from transformers import AutoTokenizer
    from train2 import _episode_process_tokens
    tok = AutoTokenizer.from_pretrained(os.path.expanduser(tokdir))
    return lambda item: _episode_process_tokens(tok, item["messages"], item.get("tools"))


def stats(vals: list[int]) -> dict:
    v = sorted(vals)
    if not v:
        return {}
    return {"n": len(v), "total": sum(v), "median": v[len(v) // 2],
            "p95": v[min(len(v) - 1, int(len(v) * 0.95))], "max": v[-1]}


def _msg_item(user: str, code: str, reasoning: str = "") -> dict:
    asst = {"role": "assistant", "content": code.strip()}
    if reasoning:
        asst["reasoning"] = reasoning.strip()
    return {"messages": [{"role": "user", "content": user}, asst]}


def _strip_group_prefix(grp: str) -> str:
    for pfx in ("bench:", "verify:"):
        if grp.startswith(pfx):
            return grp[len(pfx):]
    return grp


def _is_verify_heldout(rec: dict, grp: str, held: set[str]) -> bool:
    bid = (rec.get("benchmark") or "").strip()
    return (distill_gemma4.is_heldout_id(bid, held)
            or distill_gemma4.is_heldout_id(_strip_group_prefix(grp), held)
            or is_heldout_path(rec.get("path", ""), held))


def _collect_episode_source(path, kind, rep_pfx, a, held, compact_p, rep, check_split=False, verify_group=False):
    out = []
    head, tail, tools = build_mix2.lean_format(a.format)
    prefix = synth_compare.agent_prefix(compact_p)
    for ep in _read_jsonl(path):
        if check_split and ep.get("split") and ep.get("split") != "train":
            rep[f"{rep_pfx}_non_train"] += 1
            continue
        bid = (ep.get("benchmark") or "").strip()
        if verify_group:
            grp = str(ep.get("group") or (f"verify:{bid}" if bid else f"verify:{_sha16(ep.get('task_prompt', ''))}"))
            is_held = _is_verify_heldout(ep, grp, held)
        else:
            grp = f"bench:{bid}" if bid else f"ep:{_sha16(ep.get('task_prompt', ''))}"
            is_held = distill_gemma4.is_heldout_id(bid, held) or is_heldout_path(ep.get("path", ""), held)
        if is_held:
            rep[f"{rep_pfx}_heldout_excluded"] += 1
            continue
        rendered = build_mix2.render(ep, head, tail, tools, prefix)
        if rendered is None:
            rep[f"{rep_pfx}_no_workspace"] += 1
            continue
        out.append({"group": grp, "kind": kind, "item": rendered})
    return out


def collect_g1(a, held, compact_p, none_p, check_fn, rep):
    items, group_of_hash, rnd = [], {}, random.Random(a.seed)
    for r in _read_jsonl(a.desc):
        if r.get("split") != "train":
            rep["desc_non_train"] += 1
            continue
        if is_heldout_path(r.get("path", ""), held) or distill_gemma4.is_heldout_id(r.get("benchmark", ""), held):
            rep["desc_heldout_excluded"] += 1
            continue
        grp, h = str(r["group"]), r.get("hash") or _sha16(r["code"])
        group_of_hash[h] = grp
        pname, ptxt = choose_prompt(h, a.none_frac, compact_p, none_p)
        plan = (r.get("reasoning") or "").strip() or synthesize_code_plan(r["code"])
        items.append({"group": grp, "kind": f"desc-{pname}",
                      "item": _msg_item(f"{ptxt}\n\n## Task\n\n{r['task']}", r["code"], plan)})

    if a.eval:
        per = collections.defaultdict(list)
        for d in _read_jsonl(a.eval):
            bid = d.get("benchmark", "")
            if distill_gemma4.is_heldout_id(bid, held) or is_heldout_path(d.get("source", "") or d.get("path", ""), held):
                rep["eval_heldout_excluded"] += 1
                continue
            if d.get("task"):
                per[bid].append(d)
        for bid in sorted(per):
            cands = list(per[bid])
            rnd.shuffle(cands)
            kept, models, seen = 0, set(), set()
            for want_new_model in (True, False):
                for d in cands:
                    h = _sha16(d["code"])
                    if kept >= a.eval_cap or h in seen or (want_new_model and d.get("model") in models):
                        continue
                    seen.add(h)
                    if not check_fn(d["code"])[0]:
                        rep["eval_fails_pinned_check"] += 1
                        continue
                    models.add(d.get("model"))
                    kept += 1
                    pname, ptxt = choose_prompt(f"{bid}:{h}", a.none_frac, compact_p, none_p)
                    plan = (d.get("reasoning") or "").strip() or synthesize_code_plan(d["code"])
                    items.append({"group": f"bench:{bid}", "kind": f"eval-{pname}",
                                  "item": _msg_item(f"{ptxt}\n\n## Task\n\n{d['task']}", d["code"], plan)})

    if a.reference:
        seen_ref = set()
        for e in _read_jsonl(a.reference):
            key = (e["module"], e["name"])
            if key in seen_ref:
                rep["reference_duplicate"] += 1
                continue
            seen_ref.add(key)
            if is_heldout_path(e.get("source_path", ""), held):
                rep["reference_heldout_excluded"] += 1
                continue
            grp = group_of_hash.get(e.get("source_hash", "")) or f"ref:{e['module']}.{e['name']}"
            target = e.get("target") or f"-- {e['module']}: {e['signature']}\n{e['program'].strip()}\n"
            task = REF_TASK.format(name=e["name"], module=e["module"])
            plan = synthesize_ref_plan(e["module"], e["name"], e["signature"])
            items.append({"group": grp, "kind": "ref-ft-compact-v1",
                          "item": _msg_item(f"{compact_p}\n\n## Task\n\n{task}", target, plan)})

    if a.distilled and os.path.exists(os.path.expanduser(a.distilled)):
        for r in _read_jsonl(a.distilled):
            bid = r.get("benchmark", "")
            grp = r.get("group") or f"bench:{bid}"
            grp_bid = grp[6:] if grp.startswith("bench:") else ""
            if distill_gemma4.is_heldout_id(bid, held) or distill_gemma4.is_heldout_id(grp_bid, held) or is_heldout_path(r.get("path", ""), held):
                rep["distilled_heldout_excluded"] += 1
                continue
            reasoning = (r.get("reasoning") or "").strip()
            if not reasoning:
                rep["distilled_missing_reasoning"] += 1
                continue
            item = _msg_item(f"{compact_p}\n\n## Task\n\n{r['task']}", r["code"], reasoning)
            for _ in range(a.distill_repeat):
                items.append({"group": grp, "kind": "distill", "item": item})
    return items, group_of_hash


def collect_g2(a, held, compact_p, none_p, check_fn, group_of_hash, rep):
    items = []
    if a.long_splits:
        for r in _read_jsonl(a.long_splits):
            if r.get("split", "train") != "train":
                rep["long_non_train"] += 1
                continue
            if is_heldout_path(r.get("path", ""), held) or distill_gemma4.is_heldout_id(r.get("benchmark", ""), held):
                rep["long_heldout_excluded"] += 1
                continue
            task = (r.get("task") or r.get("prompt") or "").strip()
            code = (r.get("code") or r.get("target") or r.get("completion") or "").strip()
            if not task or not code:
                continue
            user = task if task.startswith(none_p) else f"{none_p}\n\n## Task\n\n{task}"
            grp = str(r.get("group") if r.get("group") is not None else f"long:{r.get('path', _sha16(code))}")
            plan = (r.get("reasoning") or "").strip() or synthesize_code_plan(code)
            items.append({"group": grp, "kind": "long-ft-none", "item": _msg_item(user, code, plan)})

    if a.examples_dir:
        ex_root = os.path.expanduser(a.examples_dir)
        for dp, _, fns in sorted(os.walk(ex_root)):
            for fn in sorted(fns):
                if not fn.endswith(".ail"):
                    continue
                full_p = os.path.join(dp, fn)
                rel_p = os.path.relpath(full_p, ex_root)
                if is_heldout_path(rel_p, held) or is_heldout_path(full_p, held):
                    rep["examples_heldout_excluded"] += 1
                    continue
                with open(full_p, encoding="utf-8") as f:
                    code = f.read()
                if not check_fn(code)[0]:
                    rep["examples_fails_check"] += 1
                    continue
                grp = group_of_hash.get(_sha16(code)) or f"ex:{rel_p}"
                item = _msg_item(f"{compact_p}\n\n## Task\n\n{extract_example_task(rel_p, code)}", code, synthesize_code_plan(code))
                for _ in range(a.examples_repeat):
                    items.append({"group": grp, "kind": "example", "item": item})

    for raw_path in [p.strip() for p in (a.repairs or "").split(",") if p.strip()]:
        for r in _read_jsonl(raw_path):
            if r.get("ok") is False:
                rep["repairs_not_ok"] += 1
                continue
            bid = (r.get("benchmark") or "").strip()
            if distill_gemma4.is_heldout_id(bid, held) or is_heldout_path(r.get("path", ""), held):
                rep["repairs_heldout_excluded"] += 1
                continue
            broken = (r.get("old") or r.get("code") or "").strip()
            error, fixed = (r.get("error") or "").strip(), (r.get("fixed") or "").strip()
            if not (broken and error and fixed):
                continue
            if not check_fn(fixed)[0]:
                rep["repairs_fails_check"] += 1
                continue
            grp = f"bench:{bid}" if bid else f"repair:{_sha16(broken)}"
            user = (f"{compact_p}\n\n## Task\n\nFix this AILANG program so it compiles and passes checks.\n\n"
                    f"### Error\n```\n{error}\n```\n\n### Code\n```ailang\n{broken}\n```")
            reason = ((r.get("reasoning") or "").strip() if a.repair_reasoning else "") or synthesize_repair_plan(error, fixed)
            items.append({"group": grp, "kind": "repair", "item": _msg_item(user, fixed, reason)})

    if a.episodes:
        eps = _collect_episode_source(a.episodes, "episode", "episodes", a, held, compact_p, rep)
        for _ in range(a.episodes_repeat):
            items += eps

    if a.verify_single and os.path.exists(os.path.expanduser(a.verify_single)):
        for r in _read_jsonl(a.verify_single):
            if r.get("split") != "train":
                rep["verify_single_non_train"] += 1
                continue
            if not (r.get("task") and r.get("code")):
                continue
            bid = (r.get("benchmark") or "").strip()
            grp = str(r.get("group") or (f"verify:{bid}" if bid else f"verify:{r.get('id') or _sha16(r['code'])}"))
            if _is_verify_heldout(r, grp, held):
                rep["verify_single_heldout_excluded"] += 1
                continue
            if not check_fn(r["code"])[0]:
                rep["verify_single_fails_check"] += 1
                continue
            plan = (r.get("reasoning") or "").strip() or synthesize_code_plan(r["code"])
            items.append({"group": grp, "kind": "verify-single",
                          "item": _msg_item(f"{compact_p}\n\n## Task\n\n{r['task']}", r["code"], plan)})

    if a.verify_episodes and os.path.exists(os.path.expanduser(a.verify_episodes)):
        veps = _collect_episode_source(
            a.verify_episodes, "verify-episode", "verify_episodes", a, held, compact_p, rep,
            check_split=True, verify_group=True)
        for _ in range(a.episodes_repeat):
            items += veps
    return items


def main(argv=None, check_fn=None, token_proc=None):
    ap = argparse.ArgumentParser(description=__doc__)
    ap.add_argument("--mode", choices=["g1", "g2"], required=True)
    ap.add_argument("--prompts", default=os.path.join(FT, "evalroot", "prompts"))
    ap.add_argument("--out", required=True)
    ap.add_argument("--desc", default=os.path.join(FT, "data-p5", "desc.jsonl"))
    ap.add_argument("--eval", default=os.path.join(FT, "data-v1", "eval.jsonl"))
    ap.add_argument("--reference", default=os.path.join(FT, "data-p6", "reference.jsonl"))
    ap.add_argument("--distilled", default=os.path.join(FT, "data-p7", "context_distilled.jsonl"))
    ap.add_argument("--long-splits", default="")
    ap.add_argument("--examples-dir", default="")
    ap.add_argument("--repairs", default="")
    ap.add_argument("--episodes", default="")
    ap.add_argument("--verify-episodes", default=os.path.join(FT, "data-p7", "verify_episodes.jsonl"))
    ap.add_argument("--verify-single", default=os.path.join(FT, "data-p7", "verify_single.jsonl"))
    ap.add_argument("--format", default=os.path.join(FT, "traces", "pi_format_lean.json"))
    ap.add_argument("--eval-cap", type=int, default=6)
    ap.add_argument("--none-frac", type=float, default=0.15)
    ap.add_argument("--distill-repeat", type=int, default=3)
    ap.add_argument("--examples-repeat", type=int, default=2)
    ap.add_argument("--episodes-repeat", type=int, default=1)
    ap.add_argument("--repair-reasoning", action="store_true")
    ap.add_argument("--tokenizer", default="")
    ap.add_argument("--max-tokens", type=int, default=12288)
    ap.add_argument("--max-chars", type=int, default=48000)
    ap.add_argument("--heldout", default="")
    ap.add_argument("--seed", type=int, default=17)
    a = ap.parse_args(argv)

    held = load_heldout_set(a.heldout or None)
    prompts_dir = os.path.expanduser(a.prompts)
    with open(os.path.join(prompts_dir, "ft-compact-v1.md"), encoding="utf-8") as f:
        compact_p = f.read().strip()
    with open(os.path.join(prompts_dir, "ft-none.md"), encoding="utf-8") as f:
        none_p = f.read().strip()
    checker = check_fn or indist_test.check
    proc = token_proc or (make_token_processor(a.tokenizer) if a.tokenizer else None)

    rep = collections.Counter()
    items, group_of_hash = collect_g1(a, held, compact_p, none_p, checker, rep)
    if a.mode == "g2":
        items += collect_g2(a, held, compact_p, none_p, checker, group_of_hash, rep)

    groups = sorted({it["group"] for it in items})
    rnd = random.Random(a.seed)
    rnd.shuffle(groups)
    n_valid = max(1, len(groups) // 20) if len(groups) > 1 else 0
    valid_groups, train_groups = set(groups[:n_valid]), set(groups[n_valid:])
    assert len(train_groups & valid_groups) == 0, "group split overlap"

    out_dir = os.path.expanduser(a.out)
    os.makedirs(out_dir, exist_ok=True)
    rnd.shuffle(items)
    toks, target_toks = collections.defaultdict(list), collections.defaultdict(list)
    kinds, emitted_groups = collections.Counter(), {"train": set(), "valid": set()}

    with open(os.path.join(out_dir, "train.jsonl"), "w", encoding="utf-8") as ft, \
         open(os.path.join(out_dir, "valid.jsonl"), "w", encoding="utf-8") as fv:
        for entry in items:
            grp, kind, item = entry["group"], entry["kind"], entry["item"]
            split = "valid" if grp in valid_groups else "train"
            if proc is not None:
                full, mask = proc(item)
                if len(full) > a.max_tokens:
                    rep["over_max_tokens"] += 1
                    rep[f"over_max_tokens:{kind}"] += 1
                    continue
                assert sum(mask) > 0, f"zero target tokens for {kind}"
                toks[split].append(len(full))
                target_toks[split].append(sum(mask))
            elif len(json.dumps(item)) > a.max_chars:
                rep["too_long_chars"] += 1
                continue
            (fv if split == "valid" else ft).write(json.dumps(item) + "\n")
            rep[f"{split}:{kind}"] += 1
            kinds[kind] += 1
            emitted_groups[split].add(grp)

    overlap = emitted_groups["train"] & emitted_groups["valid"]
    assert len(overlap) == 0, f"train/valid group overlap: {overlap}"
    report = {
        "mode": a.mode, "samples": dict(rep), "kinds": dict(kinds),
        "train_groups": len(emitted_groups["train"]), "valid_groups": len(emitted_groups["valid"]),
        "group_overlap": len(overlap), "max_tokens": a.max_tokens,
    }
    if proc is not None:
        report["tokens"] = {k: stats(toks[k]) for k in ("train", "valid")}
        report["tokens"]["all"] = stats(toks["train"] + toks["valid"])
        report["target_tokens"] = {k: stats(target_toks[k]) for k in ("train", "valid")}
        report["target_tokens"]["all"] = stats(target_toks["train"] + target_toks["valid"])
    with open(os.path.join(out_dir, "mix_report.json"), "w", encoding="utf-8") as f:
        json.dump(report, f, indent=1)
    print(json.dumps(report))


if __name__ == "__main__":
    main()
