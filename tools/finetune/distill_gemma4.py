#!/usr/bin/env python3
"""Same-family Gemma 4 Context Distillation harvester (Round 7, D2).

Queries local Ollama (`gemma4:12b-mxfp8`) with the full teaching prompt (`v0.16.12`)
on training benchmarks, verifies via `synth_compare` Toolchain + exact stdout + thought
length (`15..3500` words), and writes resumable outputs to `context_distilled.jsonl`.
"""
import argparse
import collections
import json
import os
import re
import sys
import urllib.error
import urllib.request

HERE = os.path.dirname(os.path.abspath(__file__))
if HERE not in sys.path:
    sys.path.insert(0, HERE)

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

REPO = os.path.abspath(os.path.join(HERE, "..", ".."))
FT = os.path.expanduser("~/models/finetune")
MIN_THOUGHT_WORDS, MAX_THOUGHT_WORDS = 15, 3500
_INLINE_THOUGHT_RE = re.compile(r"<\|channel>thought\s*(.*?)<channel\|>", re.S)
_VER_RE = re.compile(r"_v\d+$")


def is_heldout_id(bid: str, held: set[str]) -> bool:
    """True when BID or its version-stripped stem matches heldout.json (incl. _v2 variants)."""
    b = (bid or "").strip()
    if not b:
        return False
    base_held = set(held) | {_VER_RE.sub("", h) for h in held}
    return b in held or _VER_RE.sub("", b) in base_held


def check_not_heldout(bid: str, held: set[str]) -> None:
    if is_heldout_id(bid, held):
        raise ValueError(f"Refusing held-out benchmark: {bid}")


def _load_yaml_keys(path: str) -> dict:
    with open(path, encoding="utf-8") as f:
        raw = f.read()
    try:
        import yaml
        return yaml.safe_load(raw) or {}
    except ModuleNotFoundError:
        return {m.group(1): True for m in re.finditer(r"^([A-Za-z0-9_]+):", raw, re.M)}


def usable_benchmarks(bids: list[str], held: set[str], repo: str = REPO) -> tuple[list[str], dict[str, str]]:
    """Exclude held-out IDs, missing specs, and UNVERIFIABLE benchmarks."""
    kept, rejected = [], {}
    for bid in bids:
        if is_heldout_id(bid, held):
            rejected[bid] = "heldout"
            continue
        spec_path = os.path.join(repo, "benchmarks", f"{bid}.yml")
        if not os.path.exists(spec_path):
            rejected[bid] = "missing_yml"
            continue
        spec = _load_yaml_keys(spec_path)
        if any(k in spec for k in synth_compare.UNVERIFIABLE):
            rejected[bid] = "unverifiable"
            continue
        kept.append(bid)
    return kept, rejected


def load_teaching_prompt(evalroot: str, version: str = "v0.16.12") -> str:
    """Load teaching prompt VERSION from EVALROOT/prompts/versions.json."""
    root = os.path.expanduser(evalroot)
    reg_path = os.path.join(root, "prompts", "versions.json")
    with open(reg_path, encoding="utf-8") as f:
        reg = json.load(f)
    entry = reg["versions"].get(version)
    if not entry:
        raise KeyError(f"Prompt version {version!r} not found in {reg_path}")
    cand = os.path.join(root, entry["file"])
    if not os.path.exists(cand):
        cand = os.path.join(root, "prompts", os.path.basename(entry["file"]))
    with open(cand, encoding="utf-8") as f:
        return f.read().strip()


def load_task_descriptions(bids: list[str], repo: str = REPO) -> dict[str, str]:
    """Load single-shot `<LANG>`-substituted task prompts from benchmarks/<id>.yml."""
    import yaml
    out = {}
    for bid in bids:
        with open(os.path.join(repo, "benchmarks", f"{bid}.yml"), encoding="utf-8") as f:
            spec = yaml.safe_load(f) or {}
        out[bid] = (spec.get("task_prompt") or spec.get("prompt") or "").replace("<LANG>", "AILANG").strip()
    return out


def strip_code_fences(text: str) -> str:
    s = (text or "").strip()
    blocks = re.findall(r"```(?:ailang|[\w-]*)\s*\n(.*?)```", s, re.S)
    if blocks:
        return blocks[-1].strip()
    return re.sub(r"^```[\w-]*\s*\n?|\n?```\s*$", "", s).strip()


def extract_thought_and_code(choice_msg: dict) -> tuple[str, str, str]:
    """Extract (reasoning, code, reject_reason) from an OpenAI-compat assistant message."""
    content = choice_msg.get("content") or ""
    reasoning = (choice_msg.get("reasoning") or choice_msg.get("reasoning_content") or "").strip()
    if not reasoning:
        m = _INLINE_THOUGHT_RE.search(content)
        if m:
            reasoning = m.group(1).strip()
            content = content[m.end():]
    code = strip_code_fences(content)
    words = reasoning.split()
    if not words:
        return "", "", "empty_thought"
    if len(words) < MIN_THOUGHT_WORDS:
        return "", "", "tiny_thought"
    if len(words) > MAX_THOUGHT_WORDS:
        return "", "", "runaway_thought"
    if not code:
        return "", "", "empty_code"
    return reasoning, code, ""


def verify_candidate(bid: str, choice_msg: dict, expected: str, check_and_run, held: set[str]):
    """Verify non-heldout candidate via thought bounds + check_and_run + exact stdout match."""
    check_not_heldout(bid, held)
    reasoning, code, err = extract_thought_and_code(choice_msg)
    if err:
        return None, err
    rc, stdout = check_and_run(code)
    if rc != 0:
        return None, f"rc_{rc}"
    if not synth_compare.compare(stdout or "", expected or "")["match"]:
        return None, "stdout_mismatch"
    return (reasoning, code), "ok"


def chat_complete(ollama_url: str, model: str, prompt: str, temperature: float = 1.0,
                  top_p: float = 0.95, top_k: int = 64, max_tokens: int = 8000, timeout: int = 1800) -> dict:
    """Call Ollama OpenAI-compatible /v1/chat/completions endpoint."""
    url = ollama_url.rstrip("/") + "/v1/chat/completions"
    body = {"model": model, "messages": [{"role": "user", "content": prompt}],
            "temperature": temperature, "top_p": top_p, "top_k": top_k,
            "max_tokens": max_tokens, "stream": False}
    headers = {"Content-Type": "application/json"}
    lease = os.environ.get("AILANG_RIG_LEASE", "").strip()
    if lease:
        headers["X-Rig-Lease"] = lease
    req = urllib.request.Request(url, data=json.dumps(body).encode("utf-8"), headers=headers)
    with urllib.request.urlopen(req, timeout=timeout) as resp:
        data = json.load(resp)
    return (data.get("choices") or [{}])[0].get("message") or {}


def run_distillation(bids: list[str], tasks: dict, task_descs: dict, full_prompt: str, out_path: str,
                     held: set[str], ask_fn, run_fn, model: str = "gemma4:12b-mxfp8", trials: int = 3) -> dict:
    """Resumably distill passing thoughts + code across (bid, trial) pairs."""
    out_path = os.path.expanduser(out_path)
    attempts_path, report_path = out_path + ".attempts.jsonl", out_path + ".report.json"
    os.makedirs(os.path.dirname(out_path) or ".", exist_ok=True)
    attempted, prev_attempts = set(), []
    if os.path.exists(attempts_path):
        with open(attempts_path, encoding="utf-8") as f:
            for line in f:
                if line.strip():
                    row = json.loads(line)
                    attempted.add((row["benchmark"], int(row["trial"])))
                    prev_attempts.append(row)
    skipped = new_attempts = 0
    with open(out_path, "a", encoding="utf-8") as fout, open(attempts_path, "a", encoding="utf-8") as fatt:
        for bid in bids:
            check_not_heldout(bid, held)
            spec, desc = tasks[bid], task_descs[bid]
            caps, expected = ",".join(spec.get("caps") or ["IO"]), spec.get("expected") or ""
            user_prompt = f"{full_prompt}\n\n## Task\n\n{desc}"
            for trial in range(1, trials + 1):
                if (bid, trial) in attempted:
                    skipped += 1
                    continue
                new_attempts += 1
                try:
                    msg = ask_fn(user_prompt)
                    verified, reason = verify_candidate(bid, msg, expected, lambda code: run_fn(code, caps), held)
                except (urllib.error.URLError, TimeoutError, ValueError, OSError) as exc:
                    verified, reason = None, f"error:{type(exc).__name__}"
                passed = verified is not None
                att_row = {"benchmark": bid, "trial": trial, "passed": passed, "reason": reason}
                fatt.write(json.dumps(att_row) + "\n")
                fatt.flush()
                prev_attempts.append(att_row)
                if passed:
                    reasoning, code = verified
                    rec = {"id": f"distill:{bid}:t{trial}", "benchmark": bid, "group": f"bench:{bid}",
                           "split": "train", "kind": "distill", "task": desc,
                           "reasoning": reasoning, "code": code, "model": model}
                    fout.write(json.dumps(rec) + "\n")
                    fout.flush()
    report = {
        "model": model, "trials": trials, "benchmarks_usable": len(bids),
        "attempted_total": len(prev_attempts), "attempted_new": new_attempts,
        "skipped_existing": skipped, "passed": sum(1 for r in prev_attempts if r["passed"]),
        "benchmarks_covered": len({r["benchmark"] for r in prev_attempts if r["passed"]}),
        "failed_reasons": dict(collections.Counter(r["reason"] for r in prev_attempts if not r["passed"])),
    }
    with open(report_path, "w", encoding="utf-8") as f:
        json.dump(report, f, indent=1)
    return report


def main(argv=None):
    ap = argparse.ArgumentParser(description=__doc__)
    ap.add_argument("--benchmarks-file", default=os.path.join(FT, "train_benchmarks.txt"))
    ap.add_argument("--evalroot", default=os.path.join(FT, "evalroot"))
    ap.add_argument("--prompt-version", default="v0.16.12")
    ap.add_argument("--ollama-url", default="http://127.0.0.1:11434")
    ap.add_argument("--model", default="gemma4:12b-mxfp8")
    ap.add_argument("--temperature", type=float, default=1.0)
    ap.add_argument("--top-p", type=float, default=0.95)
    ap.add_argument("--top-k", type=int, default=64)
    ap.add_argument("--max-tokens", type=int, default=12000)
    ap.add_argument("--trials", type=int, default=3)
    ap.add_argument("--ailang", default=os.path.join(FT, "bin", "pinned", "ailang"))
    ap.add_argument("--stdlib", default=os.path.join(FT, "std-ft3", "std"))
    ap.add_argument("--out", default=os.path.join(FT, "data-p7", "context_distilled.jsonl"))
    ap.add_argument("--limit", type=int, default=0)
    a = ap.parse_args(argv)

    held = extract_lang.load_heldout()
    with open(os.path.expanduser(a.benchmarks_file), encoding="utf-8") as f:
        raw_bids = [ln.strip() for ln in f if ln.strip() and not ln.strip().startswith("#")]
    bids, rejected = usable_benchmarks(raw_bids, held)
    if a.limit:
        bids = bids[: a.limit]
    full_prompt = load_teaching_prompt(a.evalroot, a.prompt_version)
    tasks = synth_compare.render_tasks(bids, os.path.expanduser(a.evalroot))
    task_descs = load_task_descriptions(bids)

    tc = synth_compare.Toolchain(a.ailang, a.stdlib)
    try:
        def run_fn(code, caps):
            res, out, rc = synth_compare.run_program(tc, code, caps)
            return (1, "") if (res is None or rc is None) else (rc, out or "")

        def ask_fn(prompt):
            return chat_complete(a.ollama_url, a.model, prompt, temperature=a.temperature,
                                 top_p=a.top_p, top_k=a.top_k, max_tokens=a.max_tokens)

        rep = run_distillation(bids, tasks, task_descs, full_prompt, a.out, held, ask_fn, run_fn,
                               model=a.model, trials=a.trials)
        rep.update(benchmarks_input=len(raw_bids), excluded=dict(collections.Counter(rejected.values())),
                   prompt_version=a.prompt_version)
        with open(os.path.expanduser(a.out) + ".report.json", "w", encoding="utf-8") as f:
            json.dump(rep, f, indent=1)
        print(json.dumps(rep))
    finally:
        tc.close()


if __name__ == "__main__":
    main()
