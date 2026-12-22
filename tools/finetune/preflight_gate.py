#!/usr/bin/env python3
"""Deterministic pre-training gate for AILANG fine-tuning runs.

Encodes hard-won lessons from docs/docs/finetuning/field-notes.md (Notes 4, 5, 6,
11, 16, 17, 18, 19, 23, 25, 27, 30, 33, 34, 36) as executable checks that block
cloud/local GPU launch (`exit 1`) before a single GPU dollar is spent.

Gates enforced:
  G1_CONTROL_ZERO                  Untrained local base evaluated under BOTH compact & full prompts (Note 11)
  G2_QUARANTINE_ZERO_LEAK          0 held-out hash/text/ID leaks + 0 train/valid family_group overlap (Note 6)
  G3_TEACHER_PARITY                0 off-family / weaker-teacher sources (Note 19, Round 7 s2)
  G4_NO_BOILERPLATE_THOUGHTS       100% non-empty thoughts, 0 template filler strings, >=0.75 diversity (Notes 16,18,27,30)
  G5_NO_PREMATURE_CHECK_OK_STOP    0 tool episodes stopping on WriteFile/EditFile without run/test/verify (Note 33)
  G6_SERVING_SCHEMA_AND_PATHS      Exact tool schema match + 0 leaked host paths (/home/..., /Users/..., /var/folders/...) (Notes 4,23,36)
  G7_HYPERPARAM_SANITY             Gentle LoRA optimization budget (lr * epochs <= ceiling, alpha/rank in [0.5, 4.0]) (Notes 17,25)

When all gates pass, writes `<dataset>/preflight_receipt.json` binding the exact
SHA-256 digests of `train.jsonl` and `valid.jsonl`. `gcp_qwen4_train_job.sh`
verifies this receipt on startup and refuses to train without it.
"""
from __future__ import annotations

import argparse
import glob
import hashlib
import json
import os
import re
import sys
import time
from typing import Any

HERE = os.path.dirname(os.path.abspath(__file__))
if HERE not in sys.path:
    sys.path.insert(0, HERE)

import quarantine as qmod  # noqa: E402
import verify_quarantine as vqmod  # noqa: E402

# Known synthetic boilerplate thought patterns that polluted Corpus v2.1 (Notes 16, 19, 30)
BOILERPLATE_THOUGHT_RES: list[tuple[str, re.Pattern[str]]] = [
    ("call_to_inspect_template", re.compile(r"^Call (?:ReadFile|WriteFile|EditFile|BashExec|Grep) to inspect or verify the AILANG solution\.$")),
    ("proceed_next_action_template", re.compile(r"^Proceed with the next verified tool action or concise final summary\.$")),
    ("write_initial_draft_template", re.compile(r"^Write initial draft of .+ to test against `ailang check`\.$")),
    ("writefile_ok_stop_template", re.compile(r"^`WriteFile` returned `ailang check: OK` with the compiler error resolved\. Stop and report concisely\.$")),
    ("solution_compiled_stop_template", re.compile(r"^The solution compiled and produced the exact expected output\. Stop and summarize concisely\.$")),
    ("stdlib_ref_boilerplate", re.compile(r"^Import `.+` from `.+`(?: with signature `.+`)?, write a self-contained example module with explicit effect annotations, and ensure it passes `ailang check`\.$")),
]

# Leaked workstation / eval-sandbox absolute paths (Note 23 & Corpus v2.1 `/home/kim_lutz` leak)
LEAKED_PATH_RE = re.compile(
    r"(?:/Users/[A-Za-z0-9._-]+/|/home/[A-Za-z0-9._-]+/|/var/folders/[A-Za-z0-9_/-]+|/private/var/folders/|/tmp/ailang_eval/)"
)

# Off-family teacher sources forbidden when fine-tuning a non-Gemma model (e.g. Qwen4-35B-A3B)
OFF_FAMILY_PATTERNS_BY_BASE: dict[str, list[str]] = {
    "qwen4": [
        "reasoned_episodes.jsonl",
        "reasoned_repairs.jsonl",
        "verify_episodes.jsonl",
        "context_distilled.jsonl",
        "distill_gemma4",
        "data-p5",
        "data-p7",
        "pilot5",
        "gemma4",
        "gemma-4",
    ],
}

EXEC_VERIFY_CMD_RE = re.compile(
    r"\bailang\s+(?:run|test|ai-check|verify|pkg|iface|check\s+--package)\b|\bpytest\b|\bmake\s+test\b"
)

_VN_RE = re.compile(r"_v\d+$")


def sha256_file(path: str) -> str:
    h = hashlib.sha256()
    with open(path, "rb") as fh:
        while True:
            chunk = fh.read(1 << 20)
            if not chunk:
                break
            h.update(chunk)
    return h.hexdigest()


def _load_jsonl(path: str) -> list[dict[str, Any]]:
    rows: list[dict[str, Any]] = []
    with open(path, encoding="utf-8") as fh:
        for line_no, line in enumerate(fh, 1):
            s = line.strip()
            if not s:
                continue
            try:
                rows.append(json.loads(s))
            except json.JSONDecodeError as exc:
                raise ValueError(f"{path}:{line_no}: invalid JSON: {exc}") from exc
    return rows


def _extract_thought(msg: dict[str, Any]) -> str:
    return str(msg.get("reasoning_content") or msg.get("reasoning") or "").strip()


def _load_eval_jsons(eval_dir: str | None) -> list[dict[str, Any]]:
    if not eval_dir or not os.path.isdir(eval_dir):
        return []
    candidates = glob.glob(os.path.join(eval_dir, "*.json")) + glob.glob(os.path.join(eval_dir, "agent", "*.json"))
    out: list[dict[str, Any]] = []
    seen: set[str] = set()
    for p in sorted(candidates):
        ap = os.path.abspath(p)
        if ap in seen or os.path.basename(ap) in ("summary.json", "cohort_manifest.json", "wallclock_stopped.json", "budget_stopped.json"):
            continue
        seen.add(ap)
        try:
            with open(ap, encoding="utf-8") as fh:
                obj = json.load(fh)
        except Exception:
            continue
        if isinstance(obj, dict) and "id" in obj and "stdout_ok" in obj:
            out.append(obj)
    return out


def check_g1_control_zero(
    control_compact_dir: str | None,
    control_full_dir: str | None,
    base_family: str,
    min_benchmarks: int = 12,
) -> dict[str, Any]:
    """Field Note 11: Untrained target quantized base must be scored under BOTH compact & full prompts first."""
    compact_rows = _load_eval_jsons(control_compact_dir)
    full_rows = _load_eval_jsons(control_full_dir)
    errors: list[str] = []

    if len(compact_rows) < min_benchmarks:
        errors.append(
            f"compact-prompt untrained control ({control_compact_dir!r}) has {len(compact_rows)} eval JSONs (need >= {min_benchmarks})"
        )
    if len(full_rows) < min_benchmarks:
        errors.append(
            f"full-prompt untrained control ({control_full_dir!r}) has {len(full_rows)} eval JSONs (need >= {min_benchmarks})"
        )

    compact_prompts = sorted({str(r.get("prompt_version") or "") for r in compact_rows})
    full_prompts = sorted({str(r.get("prompt_version") or "") for r in full_rows})
    if compact_rows and full_rows and set(compact_prompts) == set(full_prompts):
        errors.append(f"compact and full controls used identical prompt_version {compact_prompts}")

    fam = base_family.lower().strip()
    for label, rows in (("compact", compact_rows), ("full", full_rows)):
        for r in rows:
            m = str(r.get("model") or "").lower()
            if fam and fam not in m:
                errors.append(f"{label} control row {r.get('id')} has model={m!r} not matching base_family={fam!r}")
                break
            if any(ft_tag in m for ft_tag in ("ailang-35b", "ailang-12b", "-ft", "-v1", "-v2", "-v3")):
                errors.append(f"{label} control row {r.get('id')} used fine-tuned model={m!r} instead of untrained base")
                break

    def _stats(rows: list[dict[str, Any]]) -> dict[str, Any]:
        if not rows:
            return {"n": 0, "passes": 0, "pass_rate": 0.0}
        passes = sum(1 for r in rows if r.get("stdout_ok"))
        return {
            "n": len(rows),
            "passes": passes,
            "pass_rate": round(passes / len(rows), 4),
            "models": sorted({str(r.get("model") or "") for r in rows}),
            "prompt_versions": sorted({str(r.get("prompt_version") or "") for r in rows}),
        }

    return {
        "gate": "G1_CONTROL_ZERO",
        "pass": len(errors) == 0,
        "compact_control": _stats(compact_rows),
        "full_control": _stats(full_rows),
        "errors": errors,
    }


def check_g2_quarantine(
    dataset_dir: str,
    quarantine_path: str | None = None,
) -> dict[str, Any]:
    """Field Note 6: Delegate to verify_quarantine.verify_dataset_dir (0 leaks + 0 group/hash overlap)."""
    spec = qmod.QuarantineSpec.load(path=quarantine_path)
    qrep = vqmod.verify_dataset_dir(dataset_dir, spec=spec)
    viols = qrep.get("violations") or []
    err_lines = [
        f"{v.get('split')}:{v.get('line')} [{v.get('rule')}] id={v.get('id')} {v.get('detail')}"
        for v in viols[:20]
    ]
    return {
        "gate": "G2_QUARANTINE_ZERO_LEAK",
        "pass": qrep.get("quarantine_gate") == "PASS",
        "banned_hashes_checked": qrep.get("banned_hashes_loaded", 0),
        "train_groups": qrep.get("train_groups", 0),
        "valid_groups": qrep.get("valid_groups", 0),
        "violation_count": len(viols),
        "errors": err_lines,
    }


def check_g3_teacher_parity(
    all_rows: list[dict[str, Any]],
    base_family: str,
    extra_forbidden_patterns: list[str] | None = None,
) -> dict[str, Any]:
    """Field Note 19 & Round 7 s2: Never distill a strong base model on a weaker/off-family teacher."""
    fam = base_family.lower().strip()
    forbidden = list(OFF_FAMILY_PATTERNS_BY_BASE.get(fam, []))
    if extra_forbidden_patterns:
        forbidden.extend(extra_forbidden_patterns)

    bad_rows: list[str] = []
    bad_by_source: dict[str, int] = {}
    for idx, row in enumerate(all_rows):
        src = str(row.get("source_path") or "")
        teacher = str(row.get("teacher_model") or row.get("teacher_family") or "")
        probe = f"{src} | {teacher}".lower()
        for pat in forbidden:
            if pat.lower() in probe:
                key = src.split(":")[0] if src else pat
                bad_by_source[key] = bad_by_source.get(key, 0) + 1
                if len(bad_rows) < 15:
                    bad_rows.append(f"row[{idx}] id={row.get('id')} matched forbidden off-family source {pat!r} ({src!r})")
                break

    total_bad = sum(bad_by_source.values())
    return {
        "gate": "G3_TEACHER_PARITY",
        "pass": total_bad == 0,
        "base_family": fam,
        "off_family_row_count": total_bad,
        "off_family_by_source": bad_by_source,
        "errors": bad_rows,
    }


def check_g4_thoughts(
    all_rows: list[dict[str, Any]],
    base_family: str = "qwen4",
    min_diversity: float = 0.75,
    max_p95_chars: int = 8000,
) -> dict[str, Any]:
    """Field Notes 16, 18, 27, 30 + Qwen4 Adaptive Thinking (`encoding_qwen4.py`):
    - Every episode must have >=1 non-empty substantive thought on weight=1 turns (and 100% of turns for gemma4).
    - Zero synthetic boilerplate filler templates, >=0.75 unique-thought diversity, bounded p95 length.
    """
    empty_count = 0
    episodes_without_thought = 0
    boilerplate_hits: dict[str, int] = {}
    lengths: list[int] = []
    thoughts: list[str] = []

    for row in all_rows:
        ep_has_thought = False
        ep_has_w1 = False
        for msg in row.get("messages") or []:
            if msg.get("role") != "assistant" or msg.get("weight", 1) == 0:
                continue
            ep_has_w1 = True
            t = _extract_thought(msg)
            if not t:
                empty_count += 1
                continue
            ep_has_thought = True
            thoughts.append(t)
            lengths.append(len(t))
            for name, rx in BOILERPLATE_THOUGHT_RES:
                if rx.search(t):
                    boilerplate_hits[name] = boilerplate_hits.get(name, 0) + 1
        if ep_has_w1 and not ep_has_thought:
            episodes_without_thought += 1

    total_w1 = empty_count + len(thoughts)
    unique_ratio = (len(set(thoughts)) / len(thoughts)) if thoughts else 0.0
    sorted_lens = sorted(lengths)
    p95_chars = sorted_lens[min(len(sorted_lens) - 1, int(0.95 * len(sorted_lens)))] if sorted_lens else 0
    total_boilerplate = sum(boilerplate_hits.values())

    errors: list[str] = []
    if episodes_without_thought > 0:
        errors.append(f"{episodes_without_thought}/{len(all_rows)} episodes have zero non-empty weight=1 reasoning_content")
    if base_family.lower().startswith("gemma") and empty_count > 0:
        errors.append(f"{empty_count}/{total_w1} weight=1 assistant turns have empty reasoning_content (required on Gemma 4)")
    if total_boilerplate > 0:
        errors.append(f"{total_boilerplate}/{total_w1} weight=1 turns match synthetic boilerplate templates: {boilerplate_hits}")
    if thoughts and unique_ratio < min_diversity:
        errors.append(f"thought diversity {unique_ratio:.3f} < required {min_diversity:.3f} ({len(set(thoughts))}/{len(thoughts)} unique)")
    if p95_chars > max_p95_chars:
        errors.append(f"p95 thought length {p95_chars} chars > max {max_p95_chars} chars (rambling/bloat risk)")

    return {
        "gate": "G4_NO_BOILERPLATE_THOUGHTS",
        "pass": len(errors) == 0,
        "total_weight1_turns": total_w1,
        "adaptive_empty_thought_turns": empty_count,
        "episodes_without_thought": episodes_without_thought,
        "boilerplate_turn_count": total_boilerplate,
        "boilerplate_breakdown": boilerplate_hits,
        "unique_thought_ratio": round(unique_ratio, 4),
        "p95_thought_chars": p95_chars,
        "errors": errors,
    }


def _bash_cmd_text(tc: dict[str, Any]) -> str:
    fn = tc.get("function") or {}
    raw_args = fn.get("arguments")
    if isinstance(raw_args, str):
        try:
            args = json.loads(raw_args)
        except Exception:
            return raw_args
    elif isinstance(raw_args, dict):
        args = raw_args
    else:
        return ""
    cmd = str(args.get("cmd") or args.get("command") or "")
    extra = args.get("args")
    if isinstance(extra, list):
        cmd = (cmd + " " + " ".join(str(x) for x in extra)).strip()
    return cmd


def check_g5_no_premature_check_ok_stop(all_rows: list[dict[str, Any]]) -> dict[str, Any]:
    """Field Note 33: Multi-turn episodes must verify via execution/tests after WriteFile/EditFile before stopping."""
    premature_stops: list[str] = []
    tool_episodes = 0

    for idx, row in enumerate(all_rows):
        msgs = row.get("messages") or []
        tcs_in_ep = [tc for m in msgs if m.get("role") == "assistant" for tc in (m.get("tool_calls") or [])]
        if not tcs_in_ep:
            continue
        tool_episodes += 1
        if row.get("allow_check_only") is True:
            continue

        last_mutation_step = -1
        last_verify_step = -1
        step_no = 0
        for m in msgs:
            if m.get("role") != "assistant":
                continue
            for tc in m.get("tool_calls") or []:
                step_no += 1
                fn_name = str((tc.get("function") or {}).get("name") or "")
                if fn_name in ("WriteFile", "EditFile", "write", "edit"):
                    last_mutation_step = step_no
                elif fn_name in ("BashExec", "bash"):
                    cmd_str = _bash_cmd_text(tc)
                    if EXEC_VERIFY_CMD_RE.search(cmd_str):
                        last_verify_step = step_no

        if last_mutation_step > 0 and last_verify_step < last_mutation_step:
            premature_stops.append(
                f"row[{idx}] id={row.get('id')} bucket={row.get('bucket')} stopped after WriteFile/EditFile without subsequent run/test/verify"
            )

    return {
        "gate": "G5_NO_PREMATURE_CHECK_OK_STOP",
        "pass": len(premature_stops) == 0,
        "tool_episodes_checked": tool_episodes,
        "premature_stop_count": len(premature_stops),
        "errors": premature_stops[:15],
    }


def check_g6_schema_and_paths(all_rows: list[dict[str, Any]]) -> dict[str, Any]:
    """Field Notes 4, 23, 36: Exact tool schema parity + 0 leaked host paths."""
    path_leaks: list[str] = []
    schema_errors: list[str] = []

    for idx, row in enumerate(all_rows):
        msgs = row.get("messages") or []
        raw_txt = json.dumps(msgs, ensure_ascii=False)
        m_leak = LEAKED_PATH_RE.search(raw_txt)
        if m_leak:
            path_leaks.append(f"row[{idx}] id={row.get('id')} leaked host path {m_leak.group(0)!r}")

        has_tcs = any(m.get("tool_calls") for m in msgs if m.get("role") == "assistant")
        if not has_tcs:
            continue
        tools = row.get("tools") or []
        if not tools:
            schema_errors.append(f"row[{idx}] id={row.get('id')} has tool_calls but missing top-level `tools` schema")
            continue
        tool_map: dict[str, set[str]] = {}
        for t in tools:
            fn = (t.get("function") or {}) if isinstance(t, dict) else {}
            tname = str(fn.get("name") or "")
            req = set((fn.get("parameters") or {}).get("required") or [])
            if tname:
                tool_map[tname] = req

        for m in msgs:
            if m.get("role") != "assistant":
                continue
            for tc in m.get("tool_calls") or []:
                fn = tc.get("function") or {}
                fname = str(fn.get("name") or "")
                if fname not in tool_map:
                    schema_errors.append(f"row[{idx}] id={row.get('id')} tool_call {fname!r} not in declared tools {sorted(tool_map)}")
                    continue
                raw_args = fn.get("arguments")
                try:
                    parsed_args = json.loads(raw_args) if isinstance(raw_args, str) else raw_args
                except Exception as exc:
                    schema_errors.append(f"row[{idx}] id={row.get('id')} tool_call {fname!r} invalid JSON arguments: {exc}")
                    continue
                if not isinstance(parsed_args, dict):
                    schema_errors.append(f"row[{idx}] id={row.get('id')} tool_call {fname!r} arguments not a JSON object")
                    continue
                missing = sorted(tool_map[fname] - set(parsed_args.keys()))
                if missing:
                    schema_errors.append(f"row[{idx}] id={row.get('id')} tool_call {fname!r} missing required keys {missing}")

    errors = path_leaks[:10] + schema_errors[:10]
    return {
        "gate": "G6_SERVING_SCHEMA_AND_PATHS",
        "pass": len(path_leaks) == 0 and len(schema_errors) == 0,
        "leaked_path_row_count": len(path_leaks),
        "schema_error_count": len(schema_errors),
        "errors": errors,
    }


def check_g7_hyperparams(
    lr: float,
    epochs: float,
    lora_rank: int,
    lora_alpha: int,
    max_lr_epoch_budget: float = 4.0e-5,
) -> dict[str, Any]:
    """Field Notes 17, 25 & v2 Verbosity Audit: Bound total LoRA update magnitude."""
    errors: list[str] = []
    budget = lr * epochs
    if lr <= 0 or epochs <= 0:
        errors.append(f"lr ({lr}) and epochs ({epochs}) must be positive")
    if budget > max_lr_epoch_budget * 1.001:
        errors.append(
            f"lr * epochs = {budget:.2e} exceeds max_lr_epoch_budget {max_lr_epoch_budget:.2e} "
            f"(high LR * multi-epoch caused 1.9x output-token bloat on Qwen4 v2)"
        )
    if lora_rank <= 0 or lora_alpha <= 0:
        errors.append(f"invalid lora_rank={lora_rank} or lora_alpha={lora_alpha}")
    else:
        ratio = lora_alpha / float(lora_rank)
        if not (0.5 <= ratio <= 4.0):
            errors.append(f"lora_alpha / lora_rank = {ratio:.2f} outside safe [0.5, 4.0] range (Note 17)")

    return {
        "gate": "G7_HYPERPARAM_SANITY",
        "pass": len(errors) == 0,
        "lr": lr,
        "epochs": epochs,
        "lr_epoch_product": budget,
        "max_lr_epoch_budget": max_lr_epoch_budget,
        "lora_rank": lora_rank,
        "lora_alpha": lora_alpha,
        "errors": errors,
    }


def verify_existing_receipt(dataset_dir: str) -> dict[str, Any]:
    """Verify `<dataset_dir>/preflight_receipt.json` matches on-disk train/valid SHA-256."""
    receipt_path = os.path.join(dataset_dir, "preflight_receipt.json")
    if not os.path.isfile(receipt_path):
        raise ValueError(f"missing {receipt_path} — run tools/finetune/preflight_gate.py before launching training")
    with open(receipt_path, encoding="utf-8") as fh:
        rec = json.load(fh)
    if not rec.get("overall_pass"):
        raise ValueError(f"{receipt_path} has overall_pass=False")
    for split in ("train", "valid"):
        p = os.path.join(dataset_dir, f"{split}.jsonl")
        if not os.path.isfile(p):
            raise ValueError(f"missing {p}")
        actual = sha256_file(p)
        expected = ((rec.get("dataset_sha256") or {}).get(split)) or ""
        if actual != expected:
            raise ValueError(f"{split}.jsonl SHA-256 mismatch vs preflight_receipt.json ({actual[:12]} != {expected[:12]})")
    return rec


def run_all_gates(
    dataset_dir: str,
    base_family: str = "qwen4",
    control_compact_dir: str | None = None,
    control_full_dir: str | None = None,
    min_control_benchmarks: int = 12,
    lr: float = 2.0e-5,
    epochs: float = 1.0,
    lora_rank: int = 32,
    lora_alpha: int = 64,
    max_lr_epoch_budget: float = 4.0e-5,
    min_thought_diversity: float = 0.75,
    quarantine_path: str | None = None,
    write_receipt: bool = True,
) -> dict[str, Any]:
    train_path = os.path.join(dataset_dir, "train.jsonl")
    valid_path = os.path.join(dataset_dir, "valid.jsonl")
    if not os.path.isfile(train_path) or not os.path.isfile(valid_path):
        raise FileNotFoundError(f"expected train.jsonl and valid.jsonl inside {dataset_dir}")

    train_rows = _load_jsonl(train_path)
    valid_rows = _load_jsonl(valid_path)
    all_rows = train_rows + valid_rows

    gates = [
        check_g1_control_zero(control_compact_dir, control_full_dir, base_family, min_benchmarks=min_control_benchmarks),
        check_g2_quarantine(dataset_dir, quarantine_path=quarantine_path),
        check_g3_teacher_parity(all_rows, base_family=base_family),
        check_g4_thoughts(all_rows, base_family=base_family, min_diversity=min_thought_diversity),
        check_g5_no_premature_check_ok_stop(all_rows),
        check_g6_schema_and_paths(all_rows),
        check_g7_hyperparams(lr=lr, epochs=epochs, lora_rank=lora_rank, lora_alpha=lora_alpha, max_lr_epoch_budget=max_lr_epoch_budget),
    ]
    overall_pass = all(g["pass"] for g in gates)
    report = {
        "timestamp_utc": time.strftime("%Y-%m-%dT%H:%M:%SZ", time.gmtime()),
        "dataset_dir": os.path.abspath(dataset_dir),
        "base_family": base_family,
        "train_rows": len(train_rows),
        "valid_rows": len(valid_rows),
        "dataset_sha256": {
            "train": sha256_file(train_path),
            "valid": sha256_file(valid_path),
        },
        "overall_pass": overall_pass,
        "gates": gates,
    }
    if overall_pass and write_receipt:
        receipt_path = os.path.join(dataset_dir, "preflight_receipt.json")
        with open(receipt_path, "w", encoding="utf-8") as fh:
            json.dump(report, fh, indent=2)
    return report


def main() -> int:
    ap = argparse.ArgumentParser(description="Deterministic pre-flight gate for AILANG fine-tuning runs")
    ap.add_argument("--dataset", required=True, help="Directory containing train.jsonl and valid.jsonl")
    ap.add_argument("--verify-receipt-only", action="store_true", help="Verify existing preflight_receipt.json SHA-256 and exit")
    ap.add_argument("--base-family", default="qwen4", help="Target base model family (e.g. qwen4, gemma4)")
    ap.add_argument("--control-compact", default=None, help="Eval dir of untrained target base with compact prompt")
    ap.add_argument("--control-full", default=None, help="Eval dir of untrained target base with full prompt")
    ap.add_argument("--min-control-benchmarks", type=int, default=12)
    ap.add_argument("--lr", type=float, default=2.0e-5)
    ap.add_argument("--epochs", type=float, default=1.0)
    ap.add_argument("--lora-rank", type=int, default=32)
    ap.add_argument("--lora-alpha", type=int, default=64)
    ap.add_argument("--max-lr-epoch-budget", type=float, default=4.0e-5)
    ap.add_argument("--min-thought-diversity", type=float, default=0.75)
    ap.add_argument("--no-write-receipt", action="store_true")
    ap.add_argument("--report-out", default=None)
    args = ap.parse_args()

    if args.verify_receipt_only:
        try:
            rec = verify_existing_receipt(args.dataset)
            print(f"[preflight] RECEIPT OK ({rec['train_rows']} train / {rec['valid_rows']} valid, ts={rec['timestamp_utc']})")
            return 0
        except Exception as exc:
            print(f"[preflight] RECEIPT FAILED: {exc}", file=sys.stderr)
            return 1

    report = run_all_gates(
        dataset_dir=args.dataset,
        base_family=args.base_family,
        control_compact_dir=args.control_compact,
        control_full_dir=args.control_full,
        min_control_benchmarks=args.min_control_benchmarks,
        lr=args.lr,
        epochs=args.epochs,
        lora_rank=args.lora_rank,
        lora_alpha=args.lora_alpha,
        max_lr_epoch_budget=args.max_lr_epoch_budget,
        min_thought_diversity=args.min_thought_diversity,
        write_receipt=not args.no_write_receipt,
    )
    if args.report_out:
        with open(args.report_out, "w", encoding="utf-8") as fh:
            json.dump(report, fh, indent=2)

    for g in report["gates"]:
        status = "PASS" if g["pass"] else "FAIL"
        print(f"[{status}] {g['gate']}")
        for err in g.get("errors") or []:
            print(f"       - {err}")
    print(f"\nOVERALL PREFLIGHT: {'PASS' if report['overall_pass'] else 'FAIL (TRAINING BLOCKED)'}")
    return 0 if report["overall_pass"] else 1


if __name__ == "__main__":
    raise SystemExit(main())
