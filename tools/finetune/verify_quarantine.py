#!/usr/bin/env python3
"""Post-build hard-fail quarantine gate for AILANG Corpus v2 datasets.

Scans train.jsonl and valid.jsonl against quarantine.json rules, norm_sha256 hashes
of quarantined repo/eval artifacts, canonical weight=1 reasoning_content integrity,
and strict train/valid family_group & norm_sha256 disjointness.

Exits 0 on PASS, 1 on FAIL. Stdlib-only (`python3 -I` safe).
"""
from __future__ import annotations

import argparse
import json
import os
import re
import sys
from typing import Any

HERE = os.path.dirname(os.path.abspath(__file__))
if HERE not in sys.path:
    sys.path.insert(0, HERE)

import quarantine  # noqa: E402

REPO = os.path.abspath(os.path.join(HERE, "..", ".."))
_FENCE_RE = re.compile(r"```(?:[A-Za-z0-9_+-]+)?\s*\n(.*?)```", re.DOTALL)
_THOUGHT_TAG_RE = re.compile(
    r"<think>.*?</think>|<\|channel>thought.*?<channel\|>", re.DOTALL
)
_AIL_DECL_RE = re.compile(
    r"^(?:module |import |export |pure func |func |type )", re.MULTILINE
)
_PATH_KEYS = frozenset({"path", "file_path", "target_file", "cwd", "workdir", "workspace"})
_CODE_KEYS = frozenset({"content", "code", "new", "old"})
_BANNED_TEXT_PATH_FRAGMENTS = (
    "benchmarks/frontier_refs/",
    "benchmarks/prompt_injection/",
    "docparse/services/docx_parser.ail",
    "docparse/services/markdown_parser.ail",
    "eval_projects/docx_reimplement/",
    "eval_projects/markdown_reimplement/",
    "tools/pkgpar_swarm/task-chess/",
    "tools/pkgpar_swarm/task-inventory/",
    "examples/chess/",
    "examples/runnable/chess_perft.ail",
    "pkgpar-pilot/",
    "pkgpar-world/",
    "ple-bench/",
    "ple_bench/",
    "ple-tasks/",
    "ple-graders/",
    "ple-harness/runs/",
    "ple-harness/workspaces/",
    "ple-harness/.worktrees/",
)


def _iter_message_texts(content: Any) -> list[str]:
    if isinstance(content, str):
        return [content]
    if isinstance(content, list):
        out: list[str] = []
        for item in content:
            if isinstance(item, dict) and isinstance(item.get("text"), str):
                out.append(item["text"])
            elif isinstance(item, str):
                out.append(item)
        return out
    return []


def _extract_code_candidates(text: str, role: str) -> list[str]:
    cands = [m.group(1) for m in _FENCE_RE.finditer(text)]
    if role in ("assistant", "tool", "user"):
        stripped = _THOUGHT_TAG_RE.sub("", text).strip()
        if stripped and _AIL_DECL_RE.search(stripped):
            cands.append(stripped)
    return cands


def _check_embedded_paths(text: str, spec: quarantine.QuarantineSpec) -> str | None:
    norm = text.replace("\\", "/")
    for frag in _BANNED_TEXT_PATH_FRAGMENTS:
        if frag in norm:
            return f"banned_path_ref:{frag}"
    for m in quarantine.AILANG_EVAL_SEG_RE.finditer(norm):
        ws = m.group(1)
        banned, reason = spec.is_banned_path(f"ailang_eval/{ws}")
        if banned:
            return reason
    return None


def _check_tool_arg_value(
    val: Any,
    spec: quarantine.QuarantineSpec,
    banned_hashes: dict[str, str],
    add_violation,
) -> None:
    if isinstance(val, dict):
        for k, v in val.items():
            if k in _PATH_KEYS and isinstance(v, str):
                banned, reason = spec.is_banned_path(v)
                if banned:
                    add_violation("tool_arg_path", reason)
            elif k in _CODE_KEYS and isinstance(v, str):
                banned, reason = spec.is_banned_code(v, banned_hashes)
                if banned:
                    add_violation("tool_arg_code", reason)
                path_hit = _check_embedded_paths(v, spec)
                if path_hit:
                    add_violation("tool_arg_path", path_hit)
            elif k == "args" and isinstance(v, list):
                for arg in v:
                    if isinstance(arg, str):
                        bp, r1 = spec.is_banned_path(arg)
                        if bp:
                            add_violation("tool_arg_path", r1)
                        bt, r2 = spec.is_banned_text(arg)
                        if bt:
                            add_violation("tool_arg_text", r2)
            else:
                _check_tool_arg_value(v, spec, banned_hashes, add_violation)
    elif isinstance(val, list):
        for item in val:
            _check_tool_arg_value(item, spec, banned_hashes, add_violation)
    elif isinstance(val, str):
        bt, reason = spec.is_banned_text(val)
        if bt:
            add_violation("tool_arg_text", reason)
        path_hit = _check_embedded_paths(val, spec)
        if path_hit:
            add_violation("tool_arg_path", path_hit)


def _scan_row(
    row: dict[str, Any],
    split: str,
    line_no: int,
    spec: quarantine.QuarantineSpec,
    banned_hashes: dict[str, str],
    violations: list[dict[str, Any]],
) -> tuple[str | None, str | None]:
    row_id = str(row.get("id") or row.get("benchmark_id") or row.get("benchmark") or "")

    def add_v(rule: str, detail: str) -> None:
        violations.append(
            {"split": split, "line": line_no, "id": row_id, "rule": rule, "detail": detail}
        )

    for key in ("source_path", "path", "workspace", "cwd"):
        val = row.get(key)
        if isinstance(val, str) and val:
            banned, reason = spec.is_banned_path(val)
            if banned:
                add_v("source_path", reason)

    for key in ("benchmark", "benchmark_id", "id", "task_id"):
        val = row.get(key)
        if isinstance(val, str) and val:
            banned_id, reason_id = spec.is_banned_benchmark_id(val)
            if banned_id:
                add_v(key, reason_id)
            banned_txt, reason_txt = spec.is_banned_text(val)
            if banned_txt:
                add_v(key, reason_txt)

    grp_raw = row.get("family_group") if row.get("family_group") is not None else row.get("group")
    grp_str = str(grp_raw).strip() if grp_raw is not None and str(grp_raw).strip() else None
    if grp_str:
        banned_id, reason_id = spec.is_banned_benchmark_id(grp_str)
        if banned_id:
            add_v("family_group", reason_id)
        banned_txt, reason_txt = spec.is_banned_text(grp_str)
        if banned_txt:
            add_v("family_group", reason_txt)

    row_hash = row.get("norm_sha256")
    if isinstance(row_hash, str) and row_hash:
        if row_hash in banned_hashes:
            add_v("norm_sha256", f"quarantined_code_hash:{banned_hashes[row_hash]}")
    elif isinstance(row.get("code"), str) and row["code"].strip():
        row_hash = quarantine.norm_sha256(row["code"])

    if isinstance(row.get("code"), str) and row["code"].strip():
        banned_c, reason_c = spec.is_banned_code(row["code"], banned_hashes)
        if banned_c:
            add_v("code", reason_c)

    for key in ("task", "prompt", "reasoning", "reasoning_content"):
        val = row.get(key)
        if isinstance(val, str) and val:
            bt, rt = spec.is_banned_text(val)
            if bt:
                add_v(key, rt)
            path_hit = _check_embedded_paths(val, spec)
            if path_hit:
                add_v(key, path_hit)
            for block in _extract_code_candidates(val, "user"):
                bc, rc = spec.is_banned_code(block, banned_hashes)
                if bc:
                    add_v(f"{key}_code", rc)

    msgs = row.get("messages") or []
    is_canonical = row.get("format") == "canonical" or any(
        isinstance(m, dict) and ("weight" in m or "reasoning_content" in m) for m in msgs
    )
    if is_canonical:
        w1_asst = [m for m in msgs if isinstance(m, dict) and str(m.get("role") or "") == "assistant" and m.get("weight", 1) == 1]
        if w1_asst and not any(isinstance(m.get("reasoning_content"), str) and m["reasoning_content"].strip() for m in w1_asst):
            add_v("empty_reasoning_content", "episode has zero non-empty reasoning_content across all weight=1 assistant turns")

    for msg in msgs:
        if not isinstance(msg, dict):
            continue
        role = str(msg.get("role") or "")

        for txt in _iter_message_texts(msg.get("content")):
            bt, rt = spec.is_banned_text(txt)
            if bt:
                add_v("message_content", rt)
            path_hit = _check_embedded_paths(txt, spec)
            if path_hit:
                add_v("message_content", path_hit)
            if role == "tool" and txt.lstrip().startswith("{"):
                try:
                    parsed_tool = json.loads(txt)
                except ValueError:
                    parsed_tool = None
                if isinstance(parsed_tool, (dict, list)):
                    _check_tool_arg_value(parsed_tool, spec, banned_hashes, add_v)
            for block in _extract_code_candidates(txt, role):
                bc, rc = spec.is_banned_code(block, banned_hashes)
                if bc:
                    add_v("message_code", rc)

        for rkey in ("reasoning_content", "reasoning"):
            rval = msg.get(rkey)
            if isinstance(rval, str) and rval:
                bt, rt = spec.is_banned_text(rval)
                if bt:
                    add_v(rkey, rt)
                path_hit = _check_embedded_paths(rval, spec)
                if path_hit:
                    add_v(rkey, path_hit)
                for block in _extract_code_candidates(rval, "user"):
                    bc, rc = spec.is_banned_code(block, banned_hashes)
                    if bc:
                        add_v(f"{rkey}_code", rc)

        for tc in msg.get("tool_calls") or []:
            if not isinstance(tc, dict):
                continue
            fn = tc.get("function") if isinstance(tc.get("function"), dict) else tc
            raw_args = fn.get("arguments")
            if isinstance(raw_args, str):
                bt, rt = spec.is_banned_text(raw_args)
                if bt:
                    add_v("tool_calls_raw", rt)
                try:
                    parsed = json.loads(raw_args)
                except ValueError:
                    parsed = None
                if parsed is not None:
                    _check_tool_arg_value(parsed, spec, banned_hashes, add_v)
            elif isinstance(raw_args, (dict, list)):
                _check_tool_arg_value(raw_args, spec, banned_hashes, add_v)

    return grp_str, (str(row_hash) if isinstance(row_hash, str) and row_hash else None)


def verify_dataset_dir(
    dataset_dir: str,
    repo_roots: list[str] | None = None,
    spec: quarantine.QuarantineSpec | None = None,
    eval_results_dir: str | None = None,
) -> dict[str, Any]:
    """Verify train.jsonl and valid.jsonl in dataset_dir against quarantine & split rules."""
    active_spec = spec if spec is not None else quarantine.QuarantineSpec.load()
    roots = [REPO] if repo_roots is None else repo_roots
    banned_hashes = active_spec.collect_quarantined_code_hashes(
        roots, eval_results_dir=eval_results_dir
    )

    violations: list[dict[str, Any]] = []
    counts = {"train": 0, "valid": 0}
    groups: dict[str, set[str]] = {"train": set(), "valid": set()}
    hashes: dict[str, set[str]] = {"train": set(), "valid": set()}

    found_any = False
    for split in ("train", "valid"):
        fpath = os.path.join(dataset_dir, f"{split}.jsonl")
        if not os.path.exists(fpath):
            continue
        found_any = True
        with open(fpath, encoding="utf-8") as f:
            for line_no, raw_line in enumerate(f, start=1):
                if not raw_line.strip():
                    continue
                try:
                    row = json.loads(raw_line)
                except ValueError as exc:
                    violations.append(
                        {
                            "split": split,
                            "line": line_no,
                            "id": "",
                            "rule": "invalid_json",
                            "detail": str(exc),
                        }
                    )
                    continue
                if not isinstance(row, dict):
                    violations.append(
                        {
                            "split": split,
                            "line": line_no,
                            "id": "",
                            "rule": "invalid_row_type",
                            "detail": type(row).__name__,
                        }
                    )
                    continue
                counts[split] += 1
                grp, row_hash = _scan_row(
                    row, split, line_no, active_spec, banned_hashes, violations
                )
                if grp:
                    groups[split].add(grp)
                if row_hash:
                    hashes[split].add(row_hash)

    if not found_any:
        violations.append(
            {
                "split": "",
                "line": 0,
                "id": "",
                "rule": "missing_dataset_files",
                "detail": f"neither train.jsonl nor valid.jsonl found in {dataset_dir}",
            }
        )

    for grp in sorted(groups["train"] & groups["valid"]):
        violations.append(
            {
                "split": "train+valid",
                "line": 0,
                "id": grp,
                "rule": "train_valid_group_overlap",
                "detail": grp,
            }
        )

    for h in sorted(hashes["train"] & hashes["valid"]):
        violations.append(
            {
                "split": "train+valid",
                "line": 0,
                "id": h,
                "rule": "train_valid_hash_overlap",
                "detail": h,
            }
        )

    return {
        "quarantine_gate": "PASS" if not violations else "FAIL",
        "violations": violations,
        "train_rows": counts["train"],
        "valid_rows": counts["valid"],
        "train_groups": len(groups["train"]),
        "valid_groups": len(groups["valid"]),
        "banned_hashes_loaded": len(banned_hashes),
    }


def main(argv: list[str] | None = None) -> int:
    ap = argparse.ArgumentParser(description="Verify dataset JSONL against Corpus v2 quarantine.")
    ap.add_argument("--dataset", required=True, help="Directory containing train.jsonl / valid.jsonl")
    ap.add_argument(
        "--repo-root",
        action="append",
        dest="repo_roots",
        default=None,
        help="Repo root to hash quarantined .ail files from (repeatable; default: ailang repo root)",
    )
    ap.add_argument("--quarantine", default=None, help="Path to quarantine.json")
    ap.add_argument("--heldout", default=None, help="Optional heldout.json path to merge")
    ap.add_argument("--eval-results", default=None, help="Optional eval_results directory")
    ap.add_argument("--json-report", default="", help="Optional path to write JSON report")
    args = ap.parse_args(argv)

    spec = quarantine.QuarantineSpec.load(path=args.quarantine, heldout_path=args.heldout)
    report = verify_dataset_dir(
        args.dataset,
        repo_roots=args.repo_roots,
        spec=spec,
        eval_results_dir=args.eval_results,
    )
    if args.json_report:
        out_dir = os.path.dirname(os.path.abspath(args.json_report))
        os.makedirs(out_dir, exist_ok=True)
        with open(args.json_report, "w", encoding="utf-8") as f:
            json.dump(report, f, indent=2)
    print(json.dumps(report, indent=2))
    return 0 if report["quarantine_gate"] == "PASS" else 1


if __name__ == "__main__":
    raise SystemExit(main())
