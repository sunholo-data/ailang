#!/usr/bin/env python3
"""Fine-tune round 6, Phase 2 gate (TST-FT6-05; design_docs/planned/v1_1_0/m-finetune-round6-useful-12b.md).

Compares two single-shot result directories scored under the SAME prompt: A = the fine-tune arm,
B = the untrained arm. A sample passes when compile_ok, runtime_ok and stdout_ok are all true.

  margin = passes(A) - passes(B), in samples
  PASS   margin >= 8          (8 of 72 is the smallest whole number of samples above 10 points)
  RERUN  5 <= margin <= 7     (exactly one re-run of both arms; the re-run counts stand)
  FAIL   otherwise

Also printed: the per-task paired table (samples paired by benchmark id and trial: both pass /
only A / only B / neither), the number of samples per arm whose output_tokens reached the output
limit, and the prompt versions seen (a mismatch between or within arms voids the comparison, exit 3).

  python3 -I tools/finetune/gate6.py A_DIR B_DIR [--limit 12000] [--json]
Exit: 0 PASS, 1 FAIL, 2 RERUN, 3 void (prompt-version mismatch or no rows). Unpaired samples are warned.
"""
import argparse
import collections
import glob
import json
import os
import sys

PASS_MARGIN, RERUN_MARGIN = 8, 5


def load(d):
    """{(id, trial): row} from every eval-suite result JSON under D (summary files skipped).
    A sample banked twice (a resumed run) keeps the later timestamp."""
    rows = {}
    for p in glob.glob(os.path.join(d, "**", "*.json"), recursive=True):
        try:
            with open(p) as f:
                r = json.load(f)
        except (OSError, ValueError):
            continue
        if not isinstance(r, dict) or "compile_ok" not in r or "id" not in r:
            continue
        key = (r["id"], int(r.get("trial") or 1))
        if key not in rows or str(r.get("timestamp", "")) > str(rows[key].get("timestamp", "")):
            rows[key] = r
    return rows


def passed(r):
    return bool(r.get("compile_ok") and r.get("runtime_ok") and r.get("stdout_ok"))


def verdict(margin):
    if margin >= PASS_MARGIN:
        return "PASS"
    if RERUN_MARGIN <= margin < PASS_MARGIN:
        return "RERUN"
    return "FAIL"


def compare(a_rows, b_rows, limit):
    keys = sorted(set(a_rows) | set(b_rows))
    per = collections.defaultdict(lambda: collections.Counter())
    unpaired = [k for k in keys if k not in a_rows or k not in b_rows]
    for k in keys:
        if k in unpaired:
            continue
        pa, pb = passed(a_rows[k]), passed(b_rows[k])
        per[k[0]]["both" if pa and pb else "only_a" if pa else "only_b" if pb else "neither"] += 1
    pa_n = sum(passed(r) for r in a_rows.values())
    pb_n = sum(passed(r) for r in b_rows.values())
    margin = pa_n - pb_n
    tot = collections.Counter()
    for c in per.values():
        tot.update(c)
    return {
        "a": {"samples": len(a_rows), "pass": pa_n, "compile": sum(bool(r.get("compile_ok")) for r in a_rows.values()),
              "at_limit": sum((r.get("output_tokens") or 0) >= limit for r in a_rows.values()),
              "prompt_versions": dict(collections.Counter(r.get("prompt_version") or "?" for r in a_rows.values()))},
        "b": {"samples": len(b_rows), "pass": pb_n, "compile": sum(bool(r.get("compile_ok")) for r in b_rows.values()),
              "at_limit": sum((r.get("output_tokens") or 0) >= limit for r in b_rows.values()),
              "prompt_versions": dict(collections.Counter(r.get("prompt_version") or "?" for r in b_rows.values()))},
        "margin": margin, "verdict": verdict(margin), "rerun_band": verdict(margin) == "RERUN",
        "paired_total": dict(tot), "per_task": {t: dict(c) for t, c in sorted(per.items())},
        "unpaired": [f"{t}#{n}" for t, n in unpaired], "limit": limit,
    }


def void_reason(res):
    if not res["a"]["samples"] or not res["b"]["samples"]:
        return "no result rows in one of the directories"
    va = set(res["a"]["prompt_versions"]) - {"?"}
    vb = set(res["b"]["prompt_versions"]) - {"?"}
    if len(va) > 1 or len(vb) > 1 or va != vb:
        return f"prompt versions differ: A {sorted(va)} B {sorted(vb)}"
    return ""


def main(argv=None):
    ap = argparse.ArgumentParser()
    ap.add_argument("a_dir", help="fine-tune arm")
    ap.add_argument("b_dir", help="untrained arm, same prompt")
    ap.add_argument("--limit", type=int, default=12000, help="output-token limit the arms ran under")
    ap.add_argument("--json", action="store_true")
    a = ap.parse_args(argv)
    res = compare(load(a.a_dir), load(a.b_dir), a.limit)
    res["void"] = void_reason(res)
    if a.json:
        print(json.dumps(res))
    else:
        A, B = res["a"], res["b"]
        print(f"A {a.a_dir}: pass {A['pass']}/{A['samples']}, compile {A['compile']}, at output limit {A['at_limit']}, versions {A['prompt_versions']}")
        print(f"B {a.b_dir}: pass {B['pass']}/{B['samples']}, compile {B['compile']}, at output limit {B['at_limit']}, versions {B['prompt_versions']}")
        print(f"{'task':32} both only_A only_B neither")
        for t, c in res["per_task"].items():
            print(f"{t:32} {c.get('both', 0):4} {c.get('only_a', 0):6} {c.get('only_b', 0):6} {c.get('neither', 0):7}")
        t = res["paired_total"]
        print(f"{'TOTAL':32} {t.get('both', 0):4} {t.get('only_a', 0):6} {t.get('only_b', 0):6} {t.get('neither', 0):7}")
        print(f"margin {res['margin']:+d} samples (PASS >= {PASS_MARGIN}, RERUN {RERUN_MARGIN}..{PASS_MARGIN - 1}): {res['verdict']}"
              + ("  -> re-run both arms once; the re-run counts stand" if res["rerun_band"] else ""))
        if res["unpaired"]:
            print(f"WARNING: {len(res['unpaired'])} samples have no partner in the other arm (counted in pass totals, not in the paired table): {', '.join(res['unpaired'][:10])}")
        if res["void"]:
            print(f"VOID: {res['void']}")
    if res["void"]:
        sys.exit(3)
    sys.exit({"PASS": 0, "FAIL": 1, "RERUN": 2}[res["verdict"]])


if __name__ == "__main__":
    main()
