#!/usr/bin/env python3
"""Fine-tune extractor v0, language-data half (m-eval-finetuning-data-pipeline §Data spec).

Collects AILANG programs from two sources and keeps only what the CURRENT compiler
accepts:

  repo   every unique .ail file under the given roots (sunholo-data repos, motoko
         checkouts, daneel...), de-duplicated by content hash, checked in place
         from its git top-level so sibling-module imports resolve.
  eval   passing programs from eval_results/ on TRAINING-SPLIT benchmarks only
         (tools/finetune/heldout.json is excluded), checked as benchmark/solution.ail.

Contamination guard: any program whose normalised code hash equals a held-out
benchmark solution (from any model) is dropped from BOTH sources.

Output (in --out): repo.jsonl, eval.jsonl (one record per kept program, with
source path / benchmark id / task prompt where known), and report.json with
per-source counts and rejection reasons. No task descriptions are written here;
repo code gets those in the G2 back-translation step.

Usage:
  uv run --with pyyaml python tools/finetune/extract_lang.py --out DIR --roots R1 R2 ...
"""
import argparse
import concurrent.futures as cf
import hashlib
import json
import os
import re
import subprocess
import sys
import tempfile
from collections import Counter

try:
    import yaml
except ModuleNotFoundError:
    yaml = None

SCRIPT_DIR = os.path.dirname(os.path.abspath(__file__))
if SCRIPT_DIR not in sys.path:
    sys.path.insert(0, SCRIPT_DIR)

import quarantine  # noqa: E402

AILANG = os.path.expanduser("~/go/bin/ailang")
SKIP = ("node_modules", "/.ailang/cache", "/eval_results", "/.git/", "/target/", "/dist/")
HERE = SCRIPT_DIR
REPO = os.path.abspath(os.path.join(HERE, "..", ".."))


def norm_hash(code: str) -> str:
    """Hash with comments and whitespace removed, so trivially reformatted copies collide."""
    code = re.sub(r"--[^\n]*|//[^\n]*", "", code)
    code = re.sub(r"\s+", "", code)
    return hashlib.sha1(code.encode()).hexdigest()


def git_top(path: str) -> str:
    d = os.path.dirname(path)
    while d and d != "/":
        if os.path.exists(os.path.join(d, ".git")):
            return d
        d = os.path.dirname(d)
    return os.path.dirname(path)


WORKTREE_MARKERS = ("worktree", "/.wt-", "-wt/", "/.claude/", "/tmp/")


def copy_priority(path: str) -> tuple:
    """Order duplicate copies: this repo's main checkout first, worktrees and scratch copies last.

    Identical files live in many worktrees, and a stale or relocated copy can fail
    `ailang check` (wrong git top, missing sibling modules) while the canonical one
    passes. Pilot-1 lost ~370 of ~397 passing examples/ files that way (2026-11-06).
    """
    norm_p = path.replace("\\", "/")
    norm_repo = REPO.replace("\\", "/").rstrip("/") + "/"
    in_repo = norm_p.startswith(norm_repo)
    return (not in_repo, any(m in norm_p for m in WORKTREE_MARKERS), norm_p)


def check_first_passing(paths: list) -> tuple:
    """Check copies in priority order (at most 3); return (path, ok, why) for the first that passes."""
    why = "no copy checked"
    for p in sorted(paths, key=copy_priority)[:3]:
        ok, why = check_file(p, git_top(p))
        if ok:
            return p, True, ""
    return paths[0], False, why


def check_file(path: str, cwd: str) -> tuple[bool, str]:
    # Pass the path RELATIVE to the git top: ailang derives the expected module name
    # from the path it is given, so an absolute path makes every path-named module
    # (`module examples/runnable/x`) fail MOD010 against "Users/<user>/dev/...".
    rel = os.path.relpath(path, cwd) if path.startswith(cwd + os.sep) else path
    try:
        r = subprocess.run([AILANG, "check", rel], cwd=cwd, capture_output=True, text=True, timeout=60)
    except subprocess.TimeoutExpired:
        return False, "timeout"
    if r.returncode == 0:
        return True, ""
    first = next((ln for ln in (r.stderr + r.stdout).splitlines() if "Error" in ln or "error" in ln), "error")
    return False, re.sub(r"\S+\.ail:\d+:\d+", "<loc>", first)[:120]


def check_eval_program(code: str) -> tuple[bool, str]:
    with tempfile.TemporaryDirectory() as td:
        os.makedirs(os.path.join(td, "benchmark"))
        p = os.path.join(td, "benchmark", "solution.ail")
        with open(p, "w") as f:
            f.write(code)
        return check_file("benchmark/solution.ail", td)


def load_heldout():
    with open(os.path.join(HERE, "heldout.json"), encoding="utf-8") as f:
        h = json.load(f)
    return set(h["core"] + h["stretch"] + h.get("retired_excluded", []))


def load_quarantine() -> quarantine.QuarantineSpec:
    q_path = os.path.join(HERE, "quarantine.json")
    if not os.path.exists(q_path):
        q_path = os.path.join(SCRIPT_DIR, "quarantine.json")
    h_path = os.path.join(HERE, "heldout.json")
    return quarantine.QuarantineSpec.load(
        path=q_path,
        heldout_path=h_path if os.path.exists(h_path) else None,
    )


def task_prompt(bid: str) -> str:
    if yaml is None:
        raise RuntimeError("PyYAML is required to load benchmark YAML task prompts")
    try:
        with open(os.path.join(REPO, "benchmarks", f"{bid}.yml"), encoding="utf-8") as f:
            b = yaml.safe_load(f)
    except OSError:
        return ""
    return (b.get("task_prompt") or b.get("prompt") or "").replace("<LANG>", "AILANG")


def _scan_eval_results(
    eval_dir: str, heldout: set[str], spec: quarantine.QuarantineSpec
) -> tuple[set[str], list[tuple], Counter]:
    held_hashes, eval_cands, seen = set(), [], set()
    ec = Counter()
    for root, _, files in os.walk(eval_dir):
        for fn in sorted(files):
            if not fn.endswith(".json") or fn == "summary.json":
                continue
            try:
                with open(os.path.join(root, fn), encoding="utf-8") as f:
                    d = json.load(f)
            except (OSError, ValueError):
                continue
            if not isinstance(d, dict) or d.get("lang") != "ailang" or not d.get("code"):
                continue
            code = d["code"].strip()
            nh256 = quarantine.norm_sha256(code)
            bid = str(d.get("id") or "")
            if bid in heldout or spec.is_banned_benchmark_id(bid)[0]:
                held_hashes.add(nh256)
                ec["heldout_benchmark_program"] += 1
                continue
            if spec.is_banned_text(code)[0]:
                ec["quarantined_text"] += 1
                continue
            if not (d.get("compile_ok") and d.get("runtime_ok") and d.get("stdout_ok")):
                ec["not_passing"] += 1
                continue
            if nh256 in seen:
                ec["duplicate"] += 1
                continue
            seen.add(nh256)
            eval_cands.append((bid, d.get("model"), d.get("ailang_version"), code, nh256))
    ec["candidates"] = len(eval_cands)
    return held_hashes, eval_cands, ec


def _scan_repo_roots(
    roots: list[str], spec: quarantine.QuarantineSpec
) -> tuple[list[list], Counter]:
    repo_cands, rseen = [], {}
    rc = Counter()
    for r in roots:
        root_exp = os.path.expanduser(r)
        for dp, dirnames, fns in os.walk(root_exp):
            norm_dp = dp.replace("\\", "/")
            if any(s in norm_dp + "/" for s in SKIP) or spec.is_banned_path(norm_dp)[0]:
                rc["quarantined_dirs"] += 1
                dirnames[:] = []
                continue
            kept_dirs = []
            for d in sorted(dirnames):
                sub_dp = os.path.join(dp, d)
                norm_sub = sub_dp.replace("\\", "/")
                if any(s in norm_sub + "/" for s in SKIP) or spec.is_banned_path(norm_sub)[0]:
                    rc["quarantined_dirs"] += 1
                else:
                    kept_dirs.append(d)
            dirnames[:] = kept_dirs
            for fn in sorted(fns):
                if not fn.endswith(".ail"):
                    continue
                p = os.path.join(dp, fn)
                if spec.is_banned_path(p)[0]:
                    rc["quarantined_paths"] += 1
                    continue
                try:
                    with open(p, encoding="utf-8") as f:
                        code = f.read()
                except (OSError, UnicodeDecodeError):
                    rc["unreadable"] += 1
                    continue
                rc["scanned"] += 1
                if spec.is_banned_text(code)[0]:
                    rc["quarantined_text"] += 1
                    continue
                h = hashlib.sha256(code.encode("utf-8")).hexdigest()
                if h in rseen:
                    rc["duplicate"] += 1
                    repo_cands[rseen[h]][0].append(p)
                    continue
                rseen[h] = len(repo_cands)
                repo_cands.append(([p], code, quarantine.norm_sha256(code)))
    rc["candidates"] = len(repo_cands)
    return repo_cands, rc


def main():
    ap = argparse.ArgumentParser()
    ap.add_argument("--out", required=True)
    ap.add_argument("--roots", nargs="+", required=True)
    ap.add_argument("--workers", type=int, default=10)
    a = ap.parse_args()
    os.makedirs(a.out, exist_ok=True)
    heldout = load_heldout()
    spec = load_quarantine()
    compiler_ver = subprocess.run([AILANG, "--version"], capture_output=True, text=True).stdout.strip().splitlines()[0]
    report = {"compiler": compiler_ver, "quarantine_schema": spec.schema_version}

    # ---- eval results: split into held-out (contamination reference) and training candidates
    eval_dir = os.path.join(REPO, "eval_results")
    held_hashes, eval_cands, ec = _scan_eval_results(eval_dir, heldout, spec)
    banned_hashes = spec.collect_quarantined_code_hashes(
        [REPO] + list(a.roots), eval_results_dir=eval_dir
    )
    all_banned_hashes = held_hashes | set(banned_hashes.keys())

    # ---- repo corpus
    repo_cands, rc = _scan_repo_roots(list(a.roots), spec)

    # ---- contamination guard (both sources)
    ec["contaminated"] = sum(1 for c in eval_cands if c[4] in all_banned_hashes)
    rc["contaminated"] = sum(1 for c in repo_cands if c[2] in all_banned_hashes)
    eval_cands = [c for c in eval_cands if c[4] not in all_banned_hashes]
    repo_cands = [c for c in repo_cands if c[2] not in all_banned_hashes]

    # ---- re-grade with the current compiler
    with cf.ThreadPoolExecutor(a.workers) as ex:
        eres = list(ex.map(lambda c: check_eval_program(c[3]), eval_cands))
        rres = list(ex.map(lambda c: check_first_passing(c[0]), repo_cands))

    reasons_e, reasons_r = Counter(), Counter()
    with open(os.path.join(a.out, "eval.jsonl"), "w", encoding="utf-8") as f:
        for (bid, model, ver, code, _), (ok, why) in zip(eval_cands, eres):
            if not ok:
                reasons_e[why] += 1
                continue
            f.write(json.dumps({"source": "eval", "benchmark": bid, "model": model, "banked_version": ver,
                                "task": task_prompt(bid), "code": code}) + "\n")
            ec["kept"] += 1
    with open(os.path.join(a.out, "repo.jsonl"), "w", encoding="utf-8") as f:
        for (_, code, _), (p, ok, why) in zip(repo_cands, rres):
            if not ok:
                reasons_r[why] += 1
                continue
            f.write(json.dumps({"source": "repo", "path": p, "lines": code.count("\n"), "code": code}) + "\n")
            rc["kept"] += 1
            rc["kept_lines"] += code.count("\n")

    report["eval"] = dict(ec, top_reject_reasons=reasons_e.most_common(8),
                          training_benchmarks=len({c[0] for c in eval_cands}))
    report["repo"] = dict(rc, top_reject_reasons=reasons_r.most_common(8))
    with open(os.path.join(a.out, "report.json"), "w", encoding="utf-8") as rf:
        json.dump(report, rf, indent=1)
    print(json.dumps(report, indent=1))


if __name__ == "__main__":
    sys.exit(main())
