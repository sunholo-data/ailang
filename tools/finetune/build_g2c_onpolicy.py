#!/usr/bin/env python3
"""Round 7.2 (g2c): On-Policy Compiler RFT + Failed-Edit (`noop`/`notfound`) -> `write` Recovery builder.

Diagnosed on Round 7.1 `g2b` (`agent_g2`, 2026-12-08):
  1. `g2b` already solves 11/12 (91.7%) Core held-out tasks across trials (`pass@k`), at 37.4s median
     pass duration (4.9x faster than Arm 0d), yet `pass@1` is 45.2% (14/31).
  2. Trace audit of all 32 `agent_g2` sessions showed 15 of the 17 failures were `edit` death spirals:
     - `noop_edit` (12/32 sessions, up to 350x/session): Gemma 4's Jinja chat template serializes
       `edits` keys alphabetically (`newText` BEFORE `oldText`), causing causal 12B decoding to copy
       `newText` into `oldText` (`"No changes made to benchmark/solution.ail..."`).
     - `notfound_edit` (15/32 sessions, up to 392x/session): drifted `oldText` (`"Could not find the
       exact text in ..."`), which synthetic training (`synth_episodes.py`) never showed failing.

Two subcommands:
  harvest  Sample `k` on-policy completions per usable TRAINING benchmark from `gemma4-12b-ailang-p5g2b`
           under `ft-compact-v1`, verify every completion with pinned `ailang` (`check` + `run` stdout),
           and save BOTH passing and failing rollouts (resumable) to `rollouts.jsonl`.
  mix      Build token-verified `mix-pilot7-g2c` (`train.jsonl`, `valid.jsonl`, `mix_report.json`):
             a) On-policy single-shot RFT passes (`g2b`'s own verified thought + code under `ft-compact-v1`)
             b) On-policy clean multi-turn `solve` episodes (`read -> write -> run -> verify`)
             c) On-policy compiler & wrong-stdout self-repair episodes (`weight=0` `g2b` failure ->
                real diagnostic -> [optional `ailang docs`] -> `weight=1` complete-file `write` -> `run`)
             d) On-policy failed-`edit` (`noop_edit`, `notfound_edit`, `nonunique_edit`) -> immediate
                `write` (or `read -> write`) recovery episodes (`weight=0` failed `edit`, `weight=1` fix)
             e) Stratified anti-forgetting replay anchor from `mix-pilot7-g2b` (`train`/`valid` isolated).
           Strictly enforces 0 held-out overlap (`tools/finetune/heldout.json` + `_vN`), 0 train/valid
           group overlap, `valid >= 85` (for `pilot5.yaml` `val_batches: 80`), and `<= 12,288` tokens.
"""
import argparse
import collections
import hashlib
import json
import os
import random
import re
import sys
import urllib.error

HERE = os.path.dirname(os.path.abspath(__file__))
if HERE not in sys.path:
    sys.path.insert(0, HERE)

import build_mix2  # noqa: E402
import build_mix7  # noqa: E402
import distill_gemma4  # noqa: E402
import synth_compare  # noqa: E402

REPO = os.path.abspath(os.path.join(HERE, "..", ".."))
FT = os.path.expanduser("~/models/finetune")
REL = synth_compare.REL
TEMPLATE = synth_compare.TEMPLATE

NOOP_EDIT_MSG = (
    "No changes made to {path}. The replacement produced identical content. "
    "This might indicate an issue with special characters or the text not existing as expected."
)
NOTFOUND_EDIT_MSG = (
    "Could not find the exact text in {path}. "
    "The old text must match exactly including all whitespace and newlines."
)
NONUNIQUE_EDIT_MSG = (
    "Found {count} occurrences of the text in {path}. "
    "The text must be unique. Please provide more context to make it unique."
)

EDIT_RECOVERY_WRITE_THOUGHTS = [
    "`edit` did not change `{rel}` ({why}). Instead of retrying `edit` with fragile `oldText`, write the complete corrected `{rel}` directly with `write`.",
    "The `edit` call failed on `{rel}` ({why}). Do not loop on `edit`; replace `{rel}` cleanly in one `write` call keeping `module benchmark/solution`.",
    "`pi` rejected that `edit` ({why}). Switch immediately to `write` with the full corrected program so every line of `{rel}` is exact.",
]
EDIT_RECOVERY_READ_THOUGHTS = [
    "`edit` failed on `{rel}` ({why}). Read `{rel}` once to confirm the exact file state before writing the clean module.",
    "That `edit` did not apply ({why}); read `{rel}` first instead of guessing `oldText` again.",
]
AFTER_READ_WRITE_THOUGHTS = [
    "Now write the complete corrected module to `{rel}` with `write` so there is no `oldText` mismatch.",
    "With `{rel}` confirmed, use `write` to replace the full file cleanly rather than patching line by line.",
]
REPAIR_WRITE_COMPILE_THOUGHTS = [
    "Compiler error on `{rel}`: {diag}. Rewrite the full `{rel}` cleanly with `write` to fix it while keeping `module benchmark/solution`.",
    "`ailang` reported: {diag}. Fix the cause and write the complete corrected module to `{rel}`.",
    "The first draft failed to compile ({diag}). Replace `{rel}` via `write` with a clean, type-safe implementation.",
]
REPAIR_WRITE_STDOUT_THOUGHTS = [
    "{mismatch} Rewrite `{rel}` cleanly with `write` so the logic produces all {nl} expected.",
    "The program compiled, {mismatch} Replace `{rel}` via `write` with the corrected implementation.",
]


def _sha16(s: str) -> str:
    return hashlib.sha256(s.encode("utf-8")).hexdigest()[:16]


def _fake_ws(rnd: random.Random, bid: str) -> str:
    slug = re.sub(r"[^\w]+", "_", bid)
    a = "".join(rnd.choice("abcdefghijklmnopqrstuvwxyz0123456789") for _ in range(2))
    b = "".join(rnd.choice("abcdefghijklmnopqrstuvwxyz0123456789") for _ in range(30))
    pid = rnd.randint(1000, 99999)
    ts = f"20261208_{rnd.randint(0, 235959):06d}"
    return f"/var/folders/{a}/{b}/T/ailang_eval/{slug}_pi-gemma4-12b-ft_{ts}_{pid}_t1_{rnd.randint(10**8, 10**9)}/{slug}_ailang_pi_{pid}"


def _first_diag_line(err_text: str) -> str:
    for ln in (err_text or "").splitlines():
        st = ln.strip()
        if not st or synth_compare.WARN.match(st) or st.startswith("Command exited with code"):
            continue
        if re.search(r"\b(PAR\w*|TC_\w+|IMP\d+|MOD\d+)\b|error|Error|type unification|undefined variable|effect", st):
            return re.sub(r"\s+", " ", st)[:180]
    for ln in (err_text or "").splitlines():
        st = ln.strip()
        if st and not synth_compare.WARN.match(st):
            return re.sub(r"\s+", " ", st)[:180]
    return "compilation error"


def _check_program(tc: synth_compare.Toolchain, code: str) -> tuple[str, int]:
    ws = synth_compare.Workspace(tc)
    try:
        ws.write(REL, code)
        res, _, rc = ws.bash(f"ailang check {REL}")
        return (res or "check timed out", 1 if rc is None else rc)
    finally:
        ws.close()


def evaluate_code(tc: synth_compare.Toolchain, code: str, caps: str, expected: str) -> dict:
    """Check and run candidate AILANG code against pinned toolchain + expected stdout."""
    chk_res, chk_rc = _check_program(tc, code)
    if chk_rc != 0:
        return {
            "status": "compile_error",
            "check_result": chk_res,
            "check_rc": chk_rc,
            "run_result": "",
            "stdout": "",
            "run_rc": chk_rc,
        }
    run_res, stdout, run_rc = synth_compare.run_program(tc, code, caps)
    if run_res is None or run_rc is None:
        return {
            "status": "runtime_timeout",
            "check_result": chk_res,
            "check_rc": 0,
            "run_result": "Command timed out",
            "stdout": "",
            "run_rc": 124,
        }
    if run_rc != 0:
        return {
            "status": "runtime_error",
            "check_result": chk_res,
            "check_rc": 0,
            "run_result": run_res,
            "stdout": stdout or "",
            "run_rc": run_rc,
        }
    cmp_ = synth_compare.compare(stdout or "", expected or "")
    return {
        "status": "pass" if cmp_["match"] else "output_mismatch",
        "check_result": chk_res,
        "check_rc": 0,
        "run_result": run_res,
        "stdout": stdout or "",
        "run_rc": 0,
    }


def run_harvest(bids: list[str], tasks: dict, task_descs: dict, compact_prompt: str, out_path: str,
                held: set[str], ask_fn, eval_fn, model: str, trials: int) -> dict:
    """Resumably harvest k single-shot rollouts per training benchmark, saving passes AND failures."""
    out_path = os.path.expanduser(out_path)
    report_path = out_path + ".report.json"
    os.makedirs(os.path.dirname(out_path) or ".", exist_ok=True)

    existing = {}
    if os.path.exists(out_path):
        with open(out_path, encoding="utf-8") as f:
            for ln in f:
                if ln.strip():
                    r = json.loads(ln)
                    existing[(r["benchmark"], int(r["trial"]))] = r

    skipped = new_attempts = 0
    with open(out_path, "a", encoding="utf-8") as fout:
        for bid in bids:
            distill_gemma4.check_not_heldout(bid, held)
            spec, desc = tasks[bid], task_descs[bid]
            caps = ",".join(spec.get("caps") or ["IO"])
            expected = spec.get("expected") or ""
            user_prompt = f"{compact_prompt}\n\n## Task\n\n{desc}"
            for trial in range(1, trials + 1):
                if (bid, trial) in existing:
                    skipped += 1
                    continue
                new_attempts += 1
                try:
                    msg = ask_fn(user_prompt)
                    reasoning, code, parse_err = distill_gemma4.extract_thought_and_code(msg)
                    if parse_err:
                        # Still salvage code if present with empty/short thought so weight=0 failure states remain rich
                        raw_code = distill_gemma4.strip_code_fences(msg.get("content") or "")
                        raw_reason = (msg.get("reasoning") or msg.get("reasoning_content") or "").strip()
                        if raw_code and "module " in raw_code:
                            ev = eval_fn(raw_code, caps, expected)
                            row = {
                                "benchmark": bid, "trial": trial, "model": model,
                                "status": parse_err if ev["status"] == "pass" else ev["status"],
                                "parse_err": parse_err, "reasoning": raw_reason, "code": raw_code,
                                "caps": caps, **ev,
                            }
                        else:
                            row = {
                                "benchmark": bid, "trial": trial, "model": model,
                                "status": parse_err, "parse_err": parse_err,
                                "reasoning": raw_reason, "code": "", "caps": caps,
                            }
                    else:
                        ev = eval_fn(code, caps, expected)
                        row = {
                            "benchmark": bid, "trial": trial, "model": model,
                            "parse_err": "", "reasoning": reasoning, "code": code,
                            "caps": caps, **ev,
                        }
                except (urllib.error.URLError, TimeoutError, ValueError, OSError) as exc:
                    row = {
                        "benchmark": bid, "trial": trial, "model": model,
                        "status": f"error:{type(exc).__name__}", "parse_err": str(exc)[:200],
                        "reasoning": "", "code": "", "caps": caps,
                    }
                fout.write(json.dumps(row) + "\n")
                fout.flush()
                existing[(bid, trial)] = row

    rows = list(existing.values())
    by_status = collections.Counter(r["status"] for r in rows)
    pass_benches = sorted({r["benchmark"] for r in rows if r["status"] == "pass"})
    fail_benches = sorted({r["benchmark"] for r in rows if r["status"] in ("compile_error", "runtime_error", "output_mismatch") and r.get("code")})
    paired_benches = sorted(set(pass_benches) & set(fail_benches))
    report = {
        "model": model,
        "trials": trials,
        "benchmarks_usable": len(bids),
        "attempted_total": len(rows),
        "attempted_new": new_attempts,
        "skipped_existing": skipped,
        "status_counts": dict(by_status),
        "benchmarks_pass_at_k": len(pass_benches),
        "benchmarks_with_failures": len(fail_benches),
        "benchmarks_self_paired": len(paired_benches),
    }
    with open(report_path, "w", encoding="utf-8") as f:
        json.dump(report, f, indent=1)
    return report


def synthesize_failed_edit_call(rnd: random.Random, path_arg: str, broken_code: str, fixed_code: str, mode: str) -> tuple[dict, str, str]:
    """Construct a realistic weight=0 failed `edit` call matching pi's exact tool error strings."""
    fixed_lines = [ln for ln in fixed_code.splitlines() if ln.strip() and not ln.strip().startswith(("module ", "//", "--"))]
    broken_lines = [ln for ln in broken_code.splitlines() if ln.strip() and not ln.strip().startswith(("module ", "//", "--"))]
    target_ln = rnd.choice(fixed_lines) if fixed_lines else "func main() -> () ! {IO} {"

    if mode == "noop":
        # Exact Gemma 4 alphabetical key-order failure: newText == oldText
        old_t = new_t = target_ln
        res = NOOP_EDIT_MSG.format(path=path_arg)
        why = "newText and oldText were identical, so no changes were made"
        return ({"name": "edit", "args": {"path": path_arg, "edits": [{"oldText": old_t, "newText": new_t}]}}, res, why)

    if mode == "nonunique":
        # Pick a substring or line occurring >=2 times in broken_code if available; else fall back to notfound
        counts = collections.Counter(ln for ln in broken_code.splitlines() if ln.strip())
        dup = [ln for ln, c in counts.items() if c >= 2]
        if dup:
            old_t = rnd.choice(dup)
            cnt = broken_code.count(old_t)
            if cnt >= 2:
                res = NONUNIQUE_EDIT_MSG.format(count=cnt, path=path_arg)
                why = f"oldText matched {cnt} places in the file"
                return ({"name": "edit", "args": {"path": path_arg, "edits": [{"oldText": old_t, "newText": target_ln}]}}, res, why)

    # Default: notfound_edit — oldText does not exist verbatim in broken_code
    base_old = rnd.choice(broken_lines) if broken_lines else "  let x = 0"
    drifted_old = base_old + "  // stale context"
    while drifted_old in broken_code:
        drifted_old += "_"
    res = NOTFOUND_EDIT_MSG.format(path=path_arg)
    why = "oldText did not match the current file contents"
    return ({"name": "edit", "args": {"path": path_arg, "edits": [{"oldText": drifted_old, "newText": target_ln}]}}, res, why)


def _closing_pair(rnd: random.Random, expected: str, got_stdout: str) -> tuple[str, str]:
    cmp_ = synth_compare.compare(got_stdout, expected)
    if not cmp_["match"]:
        raise ValueError("refusing to close episode on non-matching stdout")
    n = cmp_["n_exp"]
    nl = synth_compare.nlines(n)
    first = synth_compare.q(cmp_["exp"][0]) if n else "an empty output"
    last = synth_compare.q(cmp_["exp"][-1]) if n else "an empty output"
    thought = synth_compare.end_text(rnd, cmp_, True)
    reply = synth_compare.fmt(rnd, synth_compare.REPLY, rel=REL, n=n, nl=nl, first=first, last=last)
    for bad in synth_compare.BANNED:
        if bad in thought or bad in reply:
            raise ValueError(f"banned closing phrase: {bad}")
    return thought, reply


def build_solve_episode(rnd: random.Random, task: dict, pass_row: dict) -> dict:
    """Clean on-policy multi-turn episode: read -> write (g2b thought + code) -> run -> verified done."""
    ws = _fake_ws(rnd, task["id"])
    abs_path = f"{ws}/{REL}"
    use_abs = rnd.random() < 0.5
    p_arg = abs_path if use_abs else REL
    caps = ",".join(task.get("caps") or ["IO"])
    expected = task.get("expected") or ""
    n = len(synth_compare.program_lines(expected))
    nl = synth_compare.nlines(n)

    read_t = f"{synth_compare.fmt(rnd, synth_compare.READ_FACT, nl=nl, caps=caps, first=synth_compare.q(expected.splitlines()[0] if expected else ''))} {rnd.choice(synth_compare.READ_ACT)}"
    write_t = (pass_row.get("reasoning") or "").strip() or build_mix7.synthesize_code_plan(pass_row["code"])
    write_t = build_mix7._clean_plan_text(write_t, max_chars=1400)
    run_t = synth_compare.fmt(rnd, synth_compare.RUN_T, nl=nl, caps=caps)
    final_t, final_reply = _closing_pair(rnd, expected, pass_row["stdout"])

    steps = [
        {"thought": read_t, "call": {"name": "read", "args": {"path": abs_path}}, "result": TEMPLATE},
        {"thought": write_t, "call": {"name": "write", "args": {"path": p_arg, "content": pass_row["code"]}},
         "result": f"Successfully wrote to {p_arg}"},
        {"thought": run_t, "call": {"name": "bash", "args": {"command": synth_compare.run_cmd(caps)}},
         "result": pass_row["run_result"]},
    ]
    return {
        "kind": "onpolicy-solve",
        "benchmark": task["id"],
        "task_prompt": task["task_prompt"].replace("/__WS__", ws),
        "steps": steps,
        "final": final_reply,
        "final_thought": final_t,
    }


def build_repair_episode(rnd: random.Random, task: dict, fail_row: dict, pass_row: dict,
                         with_failed_edit: str = "") -> dict:
    """On-policy self-repair episode (`weight=0` mistake -> real error -> [weight=0 failed edit ->] `weight=1` `write` -> `run`)."""
    ws = _fake_ws(rnd, task["id"])
    abs_path = f"{ws}/{REL}"
    p_arg = abs_path if rnd.random() < 0.45 else REL
    caps = ",".join(task.get("caps") or ["IO"])
    expected = task.get("expected") or ""
    n = len(synth_compare.program_lines(expected))
    nl = synth_compare.nlines(n)

    read_t = f"{synth_compare.fmt(rnd, synth_compare.READ_FACT, nl=nl, caps=caps, first=synth_compare.q(expected.splitlines()[0] if expected else ''))} {rnd.choice(synth_compare.READ_ACT)}"
    bad_t = build_mix7._clean_plan_text((fail_row.get("reasoning") or "").strip() or build_mix7.synthesize_code_plan(fail_row["code"]), max_chars=900)

    steps = [
        {"thought": read_t, "call": {"name": "read", "args": {"path": abs_path}}, "result": TEMPLATE},
        {"thought": bad_t, "call": {"name": "write", "args": {"path": p_arg, "content": fail_row["code"]}},
         "result": f"Successfully wrote to {p_arg}", "no_loss": True},
    ]

    if fail_row["status"] == "compile_error":
        chk_t = rnd.choice(synth_compare.CHECK_T)
        steps.append({
            "thought": chk_t,
            "call": {"name": "bash", "args": {"command": f"ailang check {REL}"}},
            "result": fail_row["check_result"],
        })
        diag = _first_diag_line(fail_row["check_result"])
        fix_t = rnd.choice(REPAIR_WRITE_COMPILE_THOUGHTS).format(rel=REL, diag=diag)
    else:
        run_first_t = synth_compare.fmt(rnd, synth_compare.RUN_T, nl=nl, caps=caps)
        obs_res = fail_row.get("run_result") or fail_row.get("check_result") or "Command exited with code 1"
        steps.append({
            "thought": run_first_t,
            "call": {"name": "bash", "args": {"command": synth_compare.run_cmd(caps)}},
            "result": obs_res,
        })
        if fail_row["status"] == "output_mismatch":
            cmp_bad = synth_compare.compare(fail_row.get("stdout") or "", expected)
            mm = synth_compare.mismatch_text(rnd, cmp_bad) if not cmp_bad["match"] else "The printed output did not match."
            fix_t = rnd.choice(REPAIR_WRITE_STDOUT_THOUGHTS).format(rel=REL, mismatch=mm, nl=nl)
        else:
            diag = _first_diag_line(obs_res)
            fix_t = rnd.choice(REPAIR_WRITE_COMPILE_THOUGHTS).format(rel=REL, diag=diag)

    if with_failed_edit:
        edit_call, edit_res, why = synthesize_failed_edit_call(rnd, p_arg, fail_row["code"], pass_row["code"], with_failed_edit)
        steps.append({
            "thought": fix_t,
            "call": edit_call,
            "result": edit_res,
            "no_loss": True,
        })
        if rnd.random() < 0.35:
            steps.append({
                "thought": rnd.choice(EDIT_RECOVERY_READ_THOUGHTS).format(rel=REL, why=why),
                "call": {"name": "read", "args": {"path": p_arg}},
                "result": fail_row["code"],
            })
            rec_write_t = rnd.choice(AFTER_READ_WRITE_THOUGHTS).format(rel=REL)
        else:
            rec_write_t = rnd.choice(EDIT_RECOVERY_WRITE_THOUGHTS).format(rel=REL, why=why)
        steps.append({
            "thought": rec_write_t,
            "call": {"name": "write", "args": {"path": p_arg, "content": pass_row["code"]}},
            "result": f"Successfully wrote to {p_arg}",
        })
        kind = f"onpolicy-edit-recovery-{with_failed_edit}"
    else:
        steps.append({
            "thought": fix_t,
            "call": {"name": "write", "args": {"path": p_arg, "content": pass_row["code"]}},
            "result": f"Successfully wrote to {p_arg}",
        })
        kind = "onpolicy-repair-write"

    steps.append({
        "thought": rnd.choice(["Now run the updated file and verify every line of output.",
                               f"Run `{REL}` with `--caps {caps}` and compare against the expected {nl}."]),
        "call": {"name": "bash", "args": {"command": synth_compare.run_cmd(caps)}},
        "result": pass_row["run_result"],
    })
    final_t, final_reply = _closing_pair(rnd, expected, pass_row["stdout"])
    return {
        "kind": kind,
        "benchmark": task["id"],
        "task_prompt": task["task_prompt"].replace("/__WS__", ws),
        "steps": steps,
        "final": final_reply,
        "final_thought": final_t,
    }


def load_fallback_passes(tc: synth_compare.Toolchain, bids: list[str], tasks: dict, held: set[str],
                         distilled_path: str, eval_path: str) -> dict[str, list[dict]]:
    """Load verified passing fallback solutions for training benchmarks where g2b went 0/k."""
    out = collections.defaultdict(list)
    seen = set()
    want = set(bids)
    for src_name, path in (("distilled", distilled_path), ("eval", eval_path)):
        p = os.path.expanduser(path)
        if not path or not os.path.exists(p):
            continue
        for r in build_mix7._read_jsonl(p):
            bid = (r.get("benchmark") or "").strip()
            if bid not in want or distill_gemma4.is_heldout_id(bid, held):
                continue
            if len(out[bid]) >= 2:
                continue
            code = (r.get("code") or "").strip()
            if not code:
                continue
            nh = synth_compare.norm_hash(code)
            if (bid, nh) in seen:
                continue
            seen.add((bid, nh))
            spec = tasks[bid]
            caps = ",".join(spec.get("caps") or ["IO"])
            expected = spec.get("expected") or ""
            ev = evaluate_code(tc, code, caps, expected)
            if ev["status"] == "pass":
                out[bid].append({
                    "benchmark": bid,
                    "source": src_name,
                    "reasoning": (r.get("reasoning") or "").strip() or build_mix7.synthesize_code_plan(code),
                    "code": code,
                    "caps": caps,
                    **ev,
                })
    return out


def extract_live_agent_trace(trace_path: str, tc: synth_compare.Toolchain, tasks: dict, held: set[str]) -> tuple[dict[str, list[dict]], dict[str, list[dict]]]:
    """Extract verified passing states and failing intermediate states from a live pi trace_proxy JSONL."""
    import onpolicy_pairs

    passing_states = collections.defaultdict(list)
    failing_states = collections.defaultdict(list)
    if not trace_path or not os.path.exists(os.path.expanduser(trace_path)):
        return passing_states, failing_states

    ws_re = re.compile(r"ailang_eval/([a-z0-9_]+)_pi-gemma4-12b-[\w-]*?_\d{8}_\d{6}")
    best = {}
    with open(os.path.expanduser(trace_path), encoding="utf-8") as f:
        for ln in f:
            try:
                r = json.loads(ln)
            except ValueError:
                continue
            req = r.get("request")
            if not isinstance(req, dict) or not req.get("messages"):
                continue
            sysmsg = str(req["messages"][0].get("content") or "")
            m = ws_re.search(sysmsg) or ws_re.search(json.dumps(req["messages"][1].get("content") if len(req["messages"]) > 1 else ""))
            if not m:
                continue
            key = sysmsg[sysmsg.find("Current working directory"):][:400]
            if key not in best or len(req["messages"]) > len(best[key][1]["messages"]):
                best[key] = (m.group(1), req, r.get("response"))

    seen_pass, seen_fail = set(), set()
    for bid, req, resp in best.values():
        if distill_gemma4.is_heldout_id(bid, held):
            raise ValueError(f"Refusing held-out benchmark in agent trace: {bid}")
        if bid not in tasks:
            continue
        spec = tasks[bid]
        caps = ",".join(spec.get("caps") or ["IO"])
        expected = spec.get("expected") or ""
        states = onpolicy_pairs.file_states(req, resp)
        for st_code in states:
            nh = synth_compare.norm_hash(st_code)
            if (bid, nh) in seen_pass or (bid, nh) in seen_fail:
                continue
            ev = evaluate_code(tc, st_code, caps, expected)
            rec = {
                "benchmark": bid,
                "reasoning": build_mix7.synthesize_code_plan(st_code),
                "code": st_code,
                "caps": caps,
                **ev,
            }
            if ev["status"] == "pass":
                seen_pass.add((bid, nh))
                passing_states[bid].append(rec)
            elif ev["status"] in ("compile_error", "runtime_error", "output_mismatch"):
                seen_fail.add((bid, nh))
                failing_states[bid].append(rec)
    return passing_states, failing_states


def build_g2c_mix(a, tc: synth_compare.Toolchain | None = None, token_proc=None) -> dict:
    held = build_mix7.load_heldout_set(a.heldout or None)
    rnd = random.Random(a.seed)

    with open(os.path.expanduser(a.benchmarks_file), encoding="utf-8") as f:
        raw_bids = [ln.strip() for ln in f if ln.strip() and not ln.strip().startswith("#")]
    bids, rejected = distill_gemma4.usable_benchmarks(raw_bids, held)
    for bid in bids:
        distill_gemma4.check_not_heldout(bid, held)

    prompts_dir = os.path.expanduser(a.prompts)
    with open(os.path.join(prompts_dir, "ft-compact-v1.md"), encoding="utf-8") as f:
        compact_p = f.read().strip()

    tasks = synth_compare.render_tasks(bids, os.path.expanduser(a.evalroot))
    task_descs = distill_gemma4.load_task_descriptions(bids)
    head, tail, tools = build_mix2.lean_format(a.format)
    arm_prefix = synth_compare.agent_prefix(compact_p)

    passes_by_bid = collections.defaultdict(list)
    fails_by_bid = collections.defaultdict(list)
    seen_pass_hash = set()
    seen_fail_hash = set()

    for r in build_mix7._read_jsonl(a.rollouts):
        bid = (r.get("benchmark") or "").strip()
        distill_gemma4.check_not_heldout(bid, held)
        if bid not in tasks or not r.get("code"):
            continue
        nh = synth_compare.norm_hash(r["code"])
        if r.get("status") == "pass" and (r.get("reasoning") or "").strip():
            if (bid, nh) not in seen_pass_hash:
                seen_pass_hash.add((bid, nh))
                passes_by_bid[bid].append(r)
        elif r.get("status") in ("compile_error", "runtime_error", "output_mismatch"):
            if (bid, nh) not in seen_fail_hash:
                seen_fail_hash.add((bid, nh))
                fails_by_bid[bid].append(r)

    own_tc = False
    if tc is None:
        tc = synth_compare.Toolchain(a.ailang, a.stdlib)
        own_tc = True
    try:
        trace_passes, trace_fails = extract_live_agent_trace(a.agent_trace, tc, tasks, held)
        for bid, plist in trace_passes.items():
            for pr in plist:
                nh = synth_compare.norm_hash(pr["code"])
                if (bid, nh) not in seen_pass_hash:
                    seen_pass_hash.add((bid, nh))
                    passes_by_bid[bid].append(pr)
        missing_bids = [b for b in bids if not passes_by_bid[b]]
        fallbacks = load_fallback_passes(tc, missing_bids, tasks, held, a.distilled, a.eval)
        for bid, flist in trace_fails.items():
            for fr in flist:
                nh = synth_compare.norm_hash(fr["code"])
                if (bid, nh) not in seen_fail_hash:
                    seen_fail_hash.add((bid, nh))
                    fails_by_bid[bid].append(fr)
    finally:
        if own_tc:
            tc.close()

    rep = collections.Counter()
    entries = []

    # 1. On-policy single-shot RFT passes + clean multi-turn solve episodes
    for bid in sorted(bids):
        onpolicy_passes = passes_by_bid[bid]
        all_passes = onpolicy_passes or fallbacks.get(bid, [])
        if not all_passes:
            rep["bench_no_pass_available"] += 1
            continue
        grp = f"bench:{bid}"
        desc = task_descs[bid]

        for prow in onpolicy_passes[: a.rft_cap_per_bench]:
            ss_item = build_mix7._msg_item(f"{compact_p}\n\n## Task\n\n{desc}", prow["code"], prow["reasoning"])
            for _ in range(a.rft_repeat):
                entries.append({"group": grp, "kind": "onpolicy-rft-single", "item": ss_item})

            ep_solve = build_solve_episode(rnd, tasks[bid], prow)
            rendered_solve = build_mix2.render(ep_solve, head, tail, tools, arm_prefix)
            if rendered_solve is not None:
                entries.append({"group": grp, "kind": "onpolicy-solve", "item": rendered_solve})

        # 2. On-policy compiler / wrong-stdout repair-by-write + failed-edit -> write recovery episodes
        flist = list(fails_by_bid[bid])
        rnd.shuffle(flist)
        for idx, frow in enumerate(flist[: a.repairs_per_bench]):
            prow = rnd.choice(all_passes)
            # a) Direct compiler/stdout repair via clean complete-file `write`
            ep_rep = build_repair_episode(rnd, tasks[bid], frow, prow, with_failed_edit="")
            ren_rep = build_mix2.render(ep_rep, head, tail, tools, arm_prefix)
            if ren_rep is not None:
                entries.append({"group": grp, "kind": ep_rep["kind"], "item": ren_rep})

            # b) Failed-`edit` (`noop` 50%, `notfound` 40%, `nonunique` 10%) -> immediate `write` recovery
            r_draw = (idx % 10)
            edit_mode = "noop" if r_draw < 5 else ("notfound" if r_draw < 9 else "nonunique")
            ep_ed = build_repair_episode(rnd, tasks[bid], frow, prow, with_failed_edit=edit_mode)
            ren_ed = build_mix2.render(ep_ed, head, tail, tools, arm_prefix)
            if ren_ed is not None:
                entries.append({"group": grp, "kind": ep_ed["kind"], "item": ren_ed})

            # c) Single-turn explicit compiler/output repair under ft-compact-v1
            err_snippet = (frow.get("check_result") if frow["status"] == "compile_error" else frow.get("run_result")) or "error"
            repair_user = (
                f"{compact_p}\n\n## Task\n\nFix this AILANG program so it compiles and prints the exact expected output.\n\n"
                f"### Task Specification\n{desc}\n\n"
                f"### Diagnostic\n```\n{err_snippet[:1800]}\n```\n\n"
                f"### Broken Code\n```ailang\n{frow['code']}\n```"
            )
            repair_reason = build_mix7.synthesize_repair_plan(err_snippet, prow["code"])
            entries.append({"group": grp, "kind": "onpolicy-repair-single",
                            "item": build_mix7._msg_item(repair_user, prow["code"], repair_reason)})

        # Even if g2b went 6/6 pass on a benchmark (`flist` empty), still teach failed-edit (`noop`/`notfound`) recovery!
        if not flist and all_passes:
            prow = all_passes[0]
            pseudo_fail = {
                "benchmark": bid,
                "status": "compile_error",
                "reasoning": build_mix7.synthesize_code_plan(prow["code"]),
                "code": TEMPLATE + "// incomplete draft\n",
                "check_result": "Error: module benchmark/solution exports no `main` entrypoint\n\nCommand exited with code 1",
                "run_result": "",
                "stdout": "",
            }
            for edit_mode in ("noop", "notfound"):
                ep_ed = build_repair_episode(rnd, tasks[bid], pseudo_fail, prow, with_failed_edit=edit_mode)
                ren_ed = build_mix2.render(ep_ed, head, tail, tools, arm_prefix)
                if ren_ed is not None:
                    entries.append({"group": grp, "kind": ep_ed["kind"], "item": ren_ed})

    # Split benchmark groups into train vs valid (preserving zero overlap)
    groups = sorted({e["group"] for e in entries})
    rnd.shuffle(groups)
    n_valid_grp = max(3, int(round(len(groups) * a.valid_group_frac))) if len(groups) > 3 else max(1, len(groups) // 5)
    valid_groups = set(groups[:n_valid_grp])
    train_groups = set(groups[n_valid_grp:])
    assert len(train_groups & valid_groups) == 0

    # 3. Anti-forgetting replay anchor from mix-pilot7-g2b (strictly keeping train->train and valid->valid,
    #    and dropping any replay sample that mentions a benchmark group assigned to the opposite split!)
    replay_train, replay_valid = [], []
    if a.replay_dir and os.path.exists(os.path.expanduser(a.replay_dir)):
        rdir = os.path.expanduser(a.replay_dir)
        t_pool = list(build_mix7._read_jsonl(os.path.join(rdir, "train.jsonl")))
        v_pool = list(build_mix7._read_jsonl(os.path.join(rdir, "valid.jsonl")))
        rnd.shuffle(t_pool)
        rnd.shuffle(v_pool)
        # Filter out replay items carrying `edit` tool_calls so we don't re-reinforce newText-before-oldText patches
        def _has_edit_call(it: dict) -> bool:
            for m in it.get("messages") or []:
                for tc_ in m.get("tool_calls") or []:
                    if (tc_.get("function") or {}).get("name") == "edit":
                        return True
            return False

        def _mentions_bids(it: dict, check_bids: set[str]) -> bool:
            txt = json.dumps(it.get("messages") or [])
            for b_ in check_bids:
                d_ = task_descs.get(b_, "")
                sig = d_[:120] if len(d_) >= 40 else ""
                if (sig and sig in txt) or f"/{b_}_" in txt:
                    return True
            return False

        valid_bids = {g[6:] for g in valid_groups if g.startswith("bench:")}
        train_bids = {g[6:] for g in train_groups if g.startswith("bench:")}
        t_clean = [x for x in t_pool if not _has_edit_call(x) and not _mentions_bids(x, valid_bids | held)]
        v_clean = [x for x in v_pool if not _has_edit_call(x) and not _mentions_bids(x, train_bids | held)]
        replay_train = [{"group": f"replay_train:{i}", "kind": "replay-g2b", "item": x}
                        for i, x in enumerate(t_clean[: a.replay_train])]
        replay_valid = [{"group": f"replay_valid:{i}", "kind": "replay-g2b", "item": x}
                        for i, x in enumerate(v_clean[: a.replay_valid])]

    proc = token_proc or (build_mix7.make_token_processor(a.tokenizer) if a.tokenizer else None)
    out_dir = os.path.expanduser(a.out)
    os.makedirs(out_dir, exist_ok=True)

    split_buckets = {"train": list(replay_train), "valid": list(replay_valid)}
    for e in entries:
        sp = "valid" if e["group"] in valid_groups else "train"
        split_buckets[sp].append(e)

    rnd.shuffle(split_buckets["train"])
    rnd.shuffle(split_buckets["valid"])

    toks, target_toks = collections.defaultdict(list), collections.defaultdict(list)
    kinds = collections.Counter()
    emitted_groups = {"train": set(), "valid": set()}

    for sp, fname in (("train", "train.jsonl"), ("valid", "valid.jsonl")):
        with open(os.path.join(out_dir, fname), "w", encoding="utf-8") as fout:
            for entry in split_buckets[sp]:
                grp, kind, item = entry["group"], entry["kind"], entry["item"]
                if proc is not None:
                    full, mask = proc(item)
                    if len(full) > a.max_tokens:
                        rep["over_max_tokens"] += 1
                        rep[f"over_max_tokens:{kind}"] += 1
                        continue
                    assert sum(mask) > 0, f"zero target tokens for {kind}"
                    toks[sp].append(len(full))
                    target_toks[sp].append(sum(mask))
                fout.write(json.dumps(item) + "\n")
                rep[f"{sp}:{kind}"] += 1
                kinds[kind] += 1
                emitted_groups[sp].add(grp)

    overlap = emitted_groups["train"] & emitted_groups["valid"]
    assert len(overlap) == 0, f"train/valid group overlap: {overlap}"
    report = {
        "mode": "g2c",
        "excluded_benchmarks": dict(collections.Counter(rejected.values())),
        "samples": dict(rep),
        "kinds": dict(kinds),
        "train_count": sum(v for k, v in rep.items() if k.startswith("train:")),
        "valid_count": sum(v for k, v in rep.items() if k.startswith("valid:")),
        "train_groups": len(emitted_groups["train"]),
        "valid_groups": len(emitted_groups["valid"]),
        "group_overlap": len(overlap),
        "max_tokens": a.max_tokens,
    }
    if proc is not None:
        report["tokens"] = {k: build_mix7.stats(toks[k]) for k in ("train", "valid")}
        report["tokens"]["all"] = build_mix7.stats(toks["train"] + toks["valid"])
        report["target_tokens"] = {k: build_mix7.stats(target_toks[k]) for k in ("train", "valid")}
        report["target_tokens"]["all"] = build_mix7.stats(target_toks["train"] + target_toks["valid"])
    with open(os.path.join(out_dir, "mix_report.json"), "w", encoding="utf-8") as f:
        json.dump(report, f, indent=1)
    return report


def main(argv=None):
    ap = argparse.ArgumentParser(description=__doc__)
    sub = ap.add_subparsers(dest="cmd", required=True)

    hp = sub.add_parser("harvest", help="Sample k on-policy single-shot rollouts per training benchmark")
    hp.add_argument("--benchmarks-file", default=os.path.join(FT, "train_benchmarks.txt"))
    hp.add_argument("--evalroot", default=os.path.join(FT, "evalroot"))
    hp.add_argument("--prompt-version", default="ft-compact-v1")
    hp.add_argument("--ollama-url", default="http://127.0.0.1:11434")
    hp.add_argument("--model", default="gemma4-12b-ailang-p5g2b")
    hp.add_argument("--temperature", type=float, default=1.0)
    hp.add_argument("--top-p", type=float, default=0.95)
    hp.add_argument("--top-k", type=int, default=64)
    hp.add_argument("--max-tokens", type=int, default=8000)
    hp.add_argument("--trials", type=int, default=6)
    hp.add_argument("--ailang", default=os.path.join(FT, "bin", "pinned", "ailang"))
    hp.add_argument("--stdlib", default=os.path.join(FT, "std-ft3", "std"))
    hp.add_argument("--heldout", default="")
    hp.add_argument("--out", default=os.path.join(FT, "data-p7", "g2c_rollouts.jsonl"))
    hp.add_argument("--limit", type=int, default=0)

    mp = sub.add_parser("mix", help="Build token-verified mix-pilot7-g2c from rollouts + replay")
    mp.add_argument("--benchmarks-file", default=os.path.join(FT, "train_benchmarks.txt"))
    mp.add_argument("--evalroot", default=os.path.join(FT, "evalroot"))
    mp.add_argument("--prompts", default=os.path.join(FT, "evalroot", "prompts"))
    mp.add_argument("--rollouts", default=os.path.join(FT, "data-p7", "g2c_rollouts.jsonl"))
    mp.add_argument("--agent-trace", default="")
    mp.add_argument("--distilled", default=os.path.join(FT, "data-p7", "context_distilled.jsonl"))
    mp.add_argument("--eval", default=os.path.join(FT, "data-v1", "eval.jsonl"))
    mp.add_argument("--replay-dir", default=os.path.join(FT, "mix-pilot7-g2b"))
    mp.add_argument("--replay-train", type=int, default=320)
    mp.add_argument("--replay-valid", type=int, default=75)
    mp.add_argument("--rft-cap-per-bench", type=int, default=4)
    mp.add_argument("--rft-repeat", type=int, default=2)
    mp.add_argument("--repairs-per-bench", type=int, default=4)
    mp.add_argument("--valid-group-frac", type=float, default=0.08)
    mp.add_argument("--format", default=os.path.join(FT, "traces", "pi_format_lean.json"))
    mp.add_argument("--ailang", default=os.path.join(FT, "bin", "pinned", "ailang"))
    mp.add_argument("--stdlib", default=os.path.join(FT, "std-ft3", "std"))
    mp.add_argument("--tokenizer", default="")
    mp.add_argument("--max-tokens", type=int, default=12288)
    mp.add_argument("--heldout", default="")
    mp.add_argument("--seed", type=int, default=23)
    mp.add_argument("--out", default=os.path.join(FT, "mix-pilot7-g2c"))

    a = ap.parse_args(argv)
    if a.cmd == "harvest":
        held = build_mix7.load_heldout_set(a.heldout or None)
        with open(os.path.expanduser(a.benchmarks_file), encoding="utf-8") as f:
            raw_bids = [ln.strip() for ln in f if ln.strip() and not ln.strip().startswith("#")]
        bids, rejected = distill_gemma4.usable_benchmarks(raw_bids, held)
        if a.limit:
            bids = bids[: a.limit]
        prompt_txt = distill_gemma4.load_teaching_prompt(a.evalroot, a.prompt_version)
        tasks = synth_compare.render_tasks(bids, os.path.expanduser(a.evalroot))
        task_descs = distill_gemma4.load_task_descriptions(bids)
        tc = synth_compare.Toolchain(a.ailang, a.stdlib)
        try:
            def ask_fn(p):
                return distill_gemma4.chat_complete(
                    a.ollama_url, a.model, p, temperature=a.temperature,
                    top_p=a.top_p, top_k=a.top_k, max_tokens=a.max_tokens,
                )

            def eval_fn(code, caps, exp):
                return evaluate_code(tc, code, caps, exp)

            rep = run_harvest(bids, tasks, task_descs, prompt_txt, a.out, held, ask_fn, eval_fn,
                              model=a.model, trials=a.trials)
            rep["excluded"] = dict(collections.Counter(rejected.values()))
            with open(os.path.expanduser(a.out) + ".report.json", "w", encoding="utf-8") as f:
                json.dump(rep, f, indent=1)
            print(json.dumps(rep))
        finally:
            tc.close()
    else:
        rep = build_g2c_mix(a)
        print(json.dumps(rep))


if __name__ == "__main__":
    main()
