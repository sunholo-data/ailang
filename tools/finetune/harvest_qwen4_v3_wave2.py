#!/usr/bin/env python3
"""Wave-2 OpenRouter Qwen4 Harvester: Multi-file `ailang.toml` packages + Z3 verify + 11 uncovered benchmarks + extra DAGGER repairs.

Imports `harvest_qwen4_v3` directly and appends verified episodes into `corpus-v3-qwen4-32k`,
then re-splits `train.jsonl` / `valid.jsonl` strictly by `family_group` with 0 hash overlap.
"""
from __future__ import annotations

import collections
import concurrent.futures as cf
import glob
import json
import os
import random
import re
import subprocess
import sys
import tempfile
import threading
import time
from typing import Any

HERE = os.path.dirname(os.path.abspath(__file__))
if HERE not in sys.path:
    sys.path.insert(0, HERE)

import harvest_qwen4_v3 as hv  # noqa: E402
import quarantine as qmod  # noqa: E402


def load_multifile_ailang_packages(
    qspec: qmod.QuarantineSpec,
    banned_hashes: dict[str, str],
    ailang_bin: str,
    stdlib_path: str,
) -> list[dict[str, Any]]:
    roots = [
        "/Users/voightkampff/dev/sunholo-data/ailang",
        "/Users/voightkampff/dev/mk-20261217",
        "/Users/voightkampff/dev/sunholo-data/ailang-packages",
        "/Users/voightkampff/dev/sunholo-data/ailang-parse",
        "/Users/voightkampff/dev/sunholo-data/email-parse",
        "/Users/voightkampff/dev/sunholo-data/ailang-world",
        "/Users/voightkampff/dev/sunholo-data/docparse",
    ]
    env = dict(os.environ)
    env["AILANG_STDLIB_PATH"] = stdlib_path
    tasks: list[dict[str, Any]] = []

    for rt in roots:
        if not os.path.isdir(rt):
            continue
        repo_label = os.path.basename(rt)
        for dp, dns, fns in os.walk(rt):
            dns[:] = [d for d in dns if d not in (".git", ".claude", "node_modules", "vendor", "hidden_tests", "target", "dist")]
            if "ailang.toml" not in fns:
                continue
            ails = sorted(glob.glob(os.path.join(dp, "**", "*.ail"), recursive=True))
            ails = [a for a in ails if "/.git/" not in a and not a.endswith("_test.ail")]
            if not (1 <= len(ails) <= 10):
                continue
            if any(qspec.is_banned_path(os.path.relpath(a, rt))[0] or qspec.is_banned_path(a)[0] for a in ails):
                continue

            # Read package files (skip if external path deps outside this package dir won't resolve standalone)
            toml_txt = open(os.path.join(dp, "ailang.toml"), encoding="utf-8", errors="ignore").read()
            if "path =" in toml_txt or "path=" in toml_txt:
                continue
            if qspec.is_banned_text(toml_txt)[0]:
                continue

            pkg_files: dict[str, str] = {"ailang.toml": toml_txt}
            skip_pkg = False
            for ap in ails:
                rel_in_pkg = os.path.relpath(ap, dp)
                c = open(ap, encoding="utf-8", errors="ignore").read()
                if len(c.splitlines()) > 260 or qmod.norm_sha256(c) in banned_hashes or qspec.is_banned_text(c)[0]:
                    skip_pkg = True
                    break
                pkg_files[rel_in_pkg] = c
            if skip_pkg:
                continue

            pkg_name = os.path.basename(dp)
            # Test which .ail files compile cleanly inside a standalone copy of this package
            with tempfile.TemporaryDirectory(prefix="q4pkg_") as td:
                for rp, content in pkg_files.items():
                    fp = os.path.join(td, rp)
                    os.makedirs(os.path.dirname(fp) or td, exist_ok=True)
                    with open(fp, "w", encoding="utf-8") as fh:
                        fh.write(content)

                for rp, code in list(pkg_files.items()):
                    if not rp.endswith(".ail"):
                        continue
                    r_chk = subprocess.run([ailang_bin, "check", "--relax-modules", rp], cwd=td, env=env, capture_output=True, text=True, timeout=15)
                    if r_chk.returncode != 0:
                        continue

                    matches = [m for m in hv.EXPORT_FUNC_RE.finditer(code) if m.group(2) != "main"]
                    for m in matches[:2]:
                        search_pos = m.end()
                        brace_idx = code.find("{", search_pos)
                        while brace_idx != -1:
                            prefix_between = code[search_pos:brace_idx].strip()
                            if prefix_between.endswith(("requires", "ensures")):
                                end_c = hv._find_matching_brace(code, brace_idx)
                                if end_c == -1:
                                    brace_idx = -1
                                    break
                                search_pos = end_c + 1
                                brace_idx = code.find("{", search_pos)
                            else:
                                break
                        if brace_idx == -1:
                            continue
                        close_idx = hv._find_matching_brace(code, brace_idx)
                        if close_idx == -1:
                            continue
                        orig_body = code[brace_idx + 1 : close_idx].strip()
                        if not (10 <= len(orig_body) <= 1800):
                            continue

                        fn_name = m.group(2).strip()
                        sig_line = m.group(1).strip()
                        m_mod = re.search(r"(?m)^\s*module\s+([A-Za-z0-9_./-]+)", code)
                        mod_decl = m_mod.group(1) if m_mod else rp[:-4]

                        seed_copy = dict(pkg_files)
                        seed_copy[rp] = (
                            code[:brace_idx]
                            + f'{{\n  // todo: implement {fn_name} matching package types and contracts\n  ???\n}}'
                            + code[close_idx + 1 :]
                        )
                        siblings = [k for k in pkg_files if k != rp]
                        sib_note = f" (sibling package files in workspace: {', '.join(siblings[:6])})" if siblings else ""
                        v_cmd = f"ailang test {rp}" if "tests [" in code else f"ailang ai-check {rp}"
                        user_prompt = (
                            f"Working in AILANG package `{pkg_name}`{sib_note}: first inspect `{rp}` (and any imported sibling "
                            f"files or `ailang.toml` if needed) with `ReadFile`, then replace the placeholder `???` body of "
                            f"`{sig_line}` in `{rp}` using `EditFile` without changing module headers or exported signatures, "
                            f"and verify with `BashExec` (`{v_cmd}`)."
                        )
                        tasks.append(
                            {
                                "id": f"pkg_{repo_label}_{pkg_name}_{rp.replace('/', '_')}_{fn_name}",
                                "track": "multifile_pkg_swarm",
                                "family_group": f"pkg:{repo_label}:{pkg_name}",
                                "target_file": rp,
                                "user_prompt": user_prompt,
                                "seed_files": seed_copy,
                                "must_preserve": [f"module {mod_decl}", f"func {fn_name}"],
                                "grade_type": "pkg_or_module_edit",
                                "teacher_extra": (
                                    f"\n\n## Package Implementation Reference (teacher context only)\n"
                                    f"Target body for `{fn_name}` in `{rp}`:\n```ailang\n{orig_body[:1300]}\n```"
                                ),
                            }
                        )
    return tasks


def load_z3_contract_tasks(
    raw_v2_path: str,
    qspec: qmod.QuarantineSpec,
    banned_hashes: dict[str, str],
) -> list[dict[str, Any]]:
    """Build Z3 `requires`/`ensures` + `ailang ai-check` & `ailang test` verification tasks."""
    specs = [
        ("clamp_range", "pure func clamp(x: int, lo: int, hi: int) -> int\n  requires { lo <= hi }\n  ensures { result >= lo && result <= hi }", "clamp an integer `x` into `[lo, hi]` with Z3 `requires`/`ensures` contracts and `main()` printing `clamp(-5, 0, 10)`, `clamp(7, 0, 10)`, `clamp(25, 0, 10)`"),
        ("abs_nonneg", "pure func absVal(x: int) -> int\n  requires { x > -1000000 }\n  ensures { result >= 0 }", "compute `absVal(x)` with Z3 `requires`/`ensures` contracts and `main()` printing `absVal(-42)` and `absVal(19)`"),
        ("max3_contract", "pure func max3(a: int, b: int, c: int) -> int\n  ensures { result >= a && result >= b && result >= c }", "compute the maximum of three integers with Z3 `ensures` contract and `main()` printing `max3(3, 9, 5)` and `max3(-1, -5, -2)`"),
        ("safe_div_floor", "pure func safeDiv(n: int, d: int) -> int\n  requires { d > 0 }\n  ensures { d > 0 }", "compute integer division `n / d` guarded by `requires { d > 0 }`, plus `safeMod(n, d)` with `requires { d > 0 }`, and `main()` printing `safeDiv(17, 5)`"),
        ("tax_bracket_bps", "pure func feeBps(amount: int, bps: int) -> int\n  requires { amount >= 0 && bps >= 0 && bps <= 10000 }\n  ensures { result >= 0 && result <= amount }", "compute `amount * bps / 10000` in basis points with Z3 `requires`/`ensures` bounds and `main()` printing `feeBps(20000, 250)`"),
        ("midpoint_ordered", "pure func midpoint(lo: int, hi: int) -> int\n  requires { lo >= 0 && hi >= lo && hi <= 1000000 }\n  ensures { result >= lo && result <= hi }", "compute integer midpoint `(lo + hi) / 2` with Z3 bounds contracts and `main()` printing `midpoint(10, 20)`"),
        ("relu_scaled", "pure func reluScaled(x: int, scale: int) -> int\n  requires { scale >= 0 && scale <= 100 && x >= -10000 && x <= 10000 }\n  ensures { result >= 0 }", "compute `if x <= 0 then 0 else x * scale` with Z3 non-negativity contract and `main()` printing `reluScaled(-3, 4)` and `reluScaled(5, 4)`"),
        ("bounded_step", "pure func stepToward(cur: int, target: int, maxStep: int) -> int\n  requires { maxStep > 0 }\n  ensures { (cur <= target && result >= cur) || (cur > target && result <= cur) }", "move `cur` toward `target` by at most `maxStep` with Z3 direction contract and `main()` printing `stepToward(0, 10, 3)` and `stepToward(10, 8, 5)`"),
        ("discount_price", "pure func applyDiscount(price: int, off: int) -> int\n  requires { price >= 0 && off >= 0 }\n  ensures { result >= 0 && result <= price }", "subtract `off` from `price` floored at `0` with Z3 bounds contracts and `main()` printing `applyDiscount(100, 30)` and `applyDiscount(20, 50)`"),
        ("saturating_add", "pure func satAdd(a: int, b: int, cap: int) -> int\n  requires { a >= 0 && b >= 0 && cap >= 0 }\n  ensures { result >= 0 && result <= cap }", "add `a + b` capped at `cap` with Z3 contracts and `main()` printing `satAdd(40, 30, 100)` and `satAdd(80, 50, 100)`"),
    ]
    out: list[dict[str, Any]] = []
    for slug, sig, desc in specs:
        rel_file = f"src/{slug}.ail"
        out.append(
            {
                "id": f"z3_{slug}",
                "track": "z3_verify",
                "family_group": f"z3:{slug}",
                "target_file": rel_file,
                "user_prompt": (
                    f"Write `{rel_file}` (`module src/{slug}`) to {desc} using signature:\n```ailang\nexport {sig}\n```\n"
                    f"Verify contracts symbolically via `BashExec` (`ailang ai-check {rel_file}`) AND run `main` via "
                    f"`BashExec` (`ailang run --caps IO --entry main {rel_file}`) before finishing."
                ),
                "seed_files": {},
                "caps": ["IO"],
                "grade_type": "run_nonempty",
            }
        )
    return out


def main() -> int:
    out_dir = os.path.expanduser("~/models/finetune/corpus-v3-qwen4-32k")
    repo_root = "/Users/voightkampff/dev/sunholo-data/ailang"
    ailang_bin = "/Users/voightkampff/dev/sunholo-data/ailang/bin/ailang"
    stdlib_path = "/tmp/eval_qwen4_35b/std_v102/std"
    api_key = os.environ["OPENROUTER_API_KEY"]

    qspec = qmod.QuarantineSpec.load("/tmp/ft_v3_tools/quarantine.json")
    banned_hashes = json.load(open("/tmp/ft_v3_tools/banned_hashes_cache.json", encoding="utf-8"))

    compact_body = open(os.path.join(repo_root, "prompts", "ft-compact-v1.md"), encoding="utf-8").read().strip()
    full_body = open(os.path.join(repo_root, "prompts", "v0.16.21.md"), encoding="utf-8").read().strip()
    student_sys = hv.MOTOKO_AGENT_HEADER + "\n\n" + compact_body
    teacher_sys_base = hv.MOTOKO_AGENT_HEADER + "\n\n" + full_body

    # Load existing Wave-1 episodes
    raw_path = os.path.join(out_dir, "harvest_raw.jsonl")
    existing: list[dict[str, Any]] = [json.loads(l) for l in open(raw_path, encoding="utf-8") if l.strip()]
    covered_benches = {r["source_path"].split(":", 1)[1] for r in existing if ":" in r["source_path"]}
    print(f"[wave2] loaded {len(existing)} Wave-1 episodes (covered={len(covered_benches)})")

    all_benches = hv.load_clean_training_benchmarks(repo_root, qspec)
    uncovered = [b for b in all_benches if b["id"] not in covered_benches]
    for b in uncovered:
        # Enrich user_prompt with exact stdin/cli_args info when present so Qwen4 tests accurately!
        extra_io = ""
        if b.get("cli_args"):
            extra_io += f"\nNote: grading passes CLI arguments: `{b['cli_args']}`."
        if b.get("stdin"):
            extra_io += f"\nNote: grading feeds stdin:\n```\n{str(b['stdin'])[:300]}\n```"
        b["user_prompt"] = b["user_prompt"] + extra_io
        b["teacher_extra"] = f"\n\n## Verification Hint\n{b.get('hint', '')}{extra_io}"

    multifile_pkgs = load_multifile_ailang_packages(qspec, banned_hashes, ailang_bin, stdlib_path)
    z3_tasks = load_z3_contract_tasks(os.path.expanduser("~/models/finetune/corpus-v2-raw-extracted.jsonl"), qspec, banned_hashes)
    print(f"[wave2] uncovered_benches={len(uncovered)} multifile_pkg_tasks={len(multifile_pkgs)} z3_tasks={len(z3_tasks)}")

    jobs: list[tuple[dict[str, Any], str, float, int]] = []
    # 1. Rescue uncovered benchmarks (6 rollouts each, 14 max steps)
    for ub in uncovered:
        for r_i in range(6):
            jobs.append((ub, "distill", 0.55 + 0.1 * r_i, 14))
    # 2. Extra DAGGER 2k->27k mistake-repair rollouts across all 56 training benchmarks (3 rollouts each)
    for bt in all_benches:
        for r_i in range(3):
            jobs.append((bt, "dagger_2k", 0.75 + 0.1 * r_i, 12))
    # 3. Multi-file ailang.toml package swarm edits (up to 130 tasks x 2 rollouts)
    rng = random.Random(99)
    rng.shuffle(multifile_pkgs)
    for pt in multifile_pkgs[:130]:
        for r_i in range(2):
            jobs.append((pt, "distill", 0.6 + 0.15 * r_i, 12))
    # 4. Z3 contract ai-check + run tasks (10 specs x 5 rollouts = 50)
    for zt in z3_tasks:
        for r_i in range(5):
            jobs.append((zt, "distill", 0.6 + 0.1 * r_i, 10))

    rng.shuffle(jobs)
    print(f"[wave2] dispatching {len(jobs)} OpenRouter rollouts at parallel=20...", flush=True)

    meter = hv.BudgetMeter(max_usd=8.0)
    write_lock = threading.Lock()
    new_accepted: list[dict[str, Any]] = []
    reject_counts: dict[str, int] = collections.Counter()
    done = 0
    t0 = time.time()

    def _run_one(jb: tuple[dict[str, Any], str, float, int]) -> tuple[dict[str, Any] | None, str]:
        task_i, mode_i, temp_i, msteps = jb
        t_sys = student_sys if task_i.get("use_2k_teacher") else (teacher_sys_base + str(task_i.get("teacher_extra") or ""))
        return hv.run_qwen4_episode(
            task=task_i,
            teacher_sys_prompt=t_sys,
            student_sys_prompt=student_sys,
            api_key=api_key,
            meter=meter,
            ailang_bin=ailang_bin,
            stdlib_path=stdlib_path,
            mode=mode_i,
            max_steps=msteps,
            temperature=temp_i,
        )

    with open(raw_path, "a", encoding="utf-8") as raw_fh:
        with cf.ThreadPoolExecutor(max_workers=20) as pool:
            futs = [pool.submit(_run_one, jb) for jb in jobs]
            for fut in cf.as_completed(futs):
                done += 1
                try:
                    rec, reason = fut.result()
                except Exception as exc:
                    rec, reason = None, f"exc:{type(exc).__name__}"
                if rec is not None and rec["norm_sha256"] not in banned_hashes:
                    raw_txt = json.dumps(rec["messages"], ensure_ascii=False)
                    if not qspec.is_banned_text(raw_txt)[0]:
                        with write_lock:
                            new_accepted.append(rec)
                            raw_fh.write(json.dumps(rec, ensure_ascii=False) + "\n")
                            raw_fh.flush()
                    else:
                        with write_lock:
                            reject_counts["banned_text"] += 1
                else:
                    with write_lock:
                        reject_counts[reason[:80]] += 1
                if done % 40 == 0 or done == len(jobs):
                    snap = meter.snapshot()
                    print(
                        f"[wave2] {done}/{len(jobs)} | new_accepted={len(new_accepted)} | total={len(existing)+len(new_accepted)} | "
                        f"spent=${snap['spent_usd']:.3f} | wall={time.time()-t0:.1f}s",
                        flush=True,
                    )

    combined = existing + new_accepted
    # Deduplicate identical (family_group, norm_sha256, turn_count) triples if more than 2 copies
    seen_sig: dict[tuple[str, str, int], int] = collections.Counter()
    deduped: list[dict[str, Any]] = []
    for r in combined:
        key = (r["family_group"], r["norm_sha256"], len(r["messages"]))
        if seen_sig[key] < 2:
            seen_sig[key] += 1
            deduped.append(r)

    train_recs, valid_recs = hv.split_train_valid_by_group(deduped, valid_fraction=0.06, seed=42)
    for split_name, rows in (("train", train_recs), ("valid", valid_recs)):
        with open(os.path.join(out_dir, f"{split_name}.jsonl"), "w", encoding="utf-8") as fh:
            for r in rows:
                fh.write(json.dumps(r, ensure_ascii=False) + "\n")

    b_counts = collections.Counter(r["bucket"] for r in deduped)
    final_covered = {r["source_path"].split(":", 1)[1] for r in deduped if "distill_bench" in r["source_path"]}
    summary = {
        "wave1_episodes": len(existing),
        "wave2_new_episodes": len(new_accepted),
        "combined_deduped": len(deduped),
        "train_rows": len(train_recs),
        "valid_rows": len(valid_recs),
        "buckets": dict(b_counts),
        "bench_coverage": f"{len(final_covered)}/{len(all_benches)}",
        "wave2_budget": meter.snapshot(),
        "wave2_wall_seconds": round(time.time() - t0, 1),
    }
    with open(os.path.join(out_dir, "harvest_summary_v3.json"), "w", encoding="utf-8") as fh:
        json.dump(summary, fh, indent=2)
    print("\n=== COMBINED V3 HARVEST SUMMARY ===")
    print(json.dumps(summary, indent=2))
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
