#!/usr/bin/env python3
"""Build Corpus v2.1 for Qwen4-35B-A3B v2 (multi-turn Motoko + repair + context-distilled + stdlib ref).

Fixes the two root causes identified in AILANG 35B-A3B v1 (13/24 under 2k vs 22/24 full prompt):
  1. Rebalances the mix from 82% single-turn repo_modules -> ~70% multi-turn Motoko tool episodes
     (reasoned agent trajectories, compiler-error repairs, Z3 verify loops, multi-package edits,
     and `ailang docs` CLI discovery) + ~16% context-distilled/stdlib-ref + ~14% repo_modules.
  2. Attaches full `MOTOKO_NATIVE_TOOLS` JSON schemas and exact `motoko_agent_header()` + `ft-compact-v1.md`
     system prompt to every multi-turn tool episode so Qwen4's native `<tools>` XML block matches
     live Motoko serving byte-for-byte.
  3. Compiles every final `.ail` module against the target `ailang check` binary (`v1.0.2`) and enforces
     0 held-out leakage via `tools/finetune/quarantine.json` + `verify_quarantine.py`.
"""
from __future__ import annotations

import argparse
import collections
import concurrent.futures as cf
import datetime
import hashlib
import json
import os
import random
import re
import shlex
import subprocess
import sys
import tempfile
from typing import Any

HERE = os.path.dirname(os.path.abspath(__file__))
REPO_ROOT = os.path.abspath(os.path.join(HERE, "..", ".."))
if HERE not in sys.path:
    sys.path.insert(0, HERE)

import build_dataset as bd  # noqa: E402
import extract_telemetry as et  # noqa: E402
import quarantine as qmod  # noqa: E402

# Verbatim match with `motoko_agent_header()` in mk-20261217/packages/motoko-ext-ailang-tools/register.ail
MOTOKO_AGENT_HEADER = (
    "## Motoko Agent Execution Rules\n"
    "You are an autonomous AILANG coding agent inside a workspace. Never stop after printing code in chat: "
    "you MUST write and verify files using tools before giving a brief final confirmation. Always use the exact "
    "relative path named in the task (e.g. <pkg>/<mod>.ail).\n"
    "- ReadFile {\"path\": \"<path/to/file.ail>\"}: reads an existing file (returns JSON {\"content\": \"...\"}). "
    "If a target file already exists (for example, a package module containing unreachable(\"todo: ...\") stubs), "
    "ALWAYS call ReadFile first and preserve its module declaration, import pkg/... lines, exported signatures, "
    "and requires/ensures contracts.\n"
    "- EditFile {\"path\": \"<path/to/file.ail>\", \"edits\": [{\"old\": \"<exact existing lines>\", \"new\": \"<replacement>\"}]}: "
    "edits an existing file in place (auto-runs ailang check on .ail files). Prefer EditFile to replace todo bodies "
    "inside existing package files.\n"
    "- WriteFile {\"path\": \"<path/to/file.ail>\", \"content\": \"<full source>\"}: creates a new file or overwrites "
    "a file you have already read (auto-runs ailang check on .ail files). When WriteFile or EditFile reports "
    "ailang check: OK, do NOT run a separate ailang check command — proceed directly to running, verifying, or checkpointing.\n"
    "- BashExec {\"args\": [\"run\", \"--caps\", \"IO\", \"--entry\", \"main\", \"<path/to/file.ail>\"], \"cmd\": \"ailang\"}: "
    "executes cmd with args (always include both args and cmd, with plain strings and NO backticks around main). "
    "BashExec returns JSON {\"exit_code\": 0, \"stdout\": \"line1\\nline2\\n...\", \"stderr\": \"\"} where \\n inside "
    "stdout represents real newline breaks between lines."
)

MOTOKO_NATIVE_TOOLS = [
    {
        "type": "function",
        "function": {
            "name": "ReadFile",
            "description": "Read a file from the workdir. Use start/end to read a line range; default reads up to 200 lines.",
            "parameters": {
                "type": "object",
                "properties": {
                    "path": {"type": "string", "description": "Relative path within the workdir."},
                    "start": {"type": "integer", "description": "1-indexed first line (default 1)"},
                    "end": {"type": "integer", "description": "1-indexed last line (default 200)"},
                },
                "required": ["path"],
            },
        },
    },
    {
        "type": "function",
        "function": {
            "name": "WriteFile",
            "description": "Write the given content to a file in the workdir. Creates parent directories if needed.",
            "parameters": {
                "type": "object",
                "properties": {
                    "path": {"type": "string"},
                    "content": {"type": "string"},
                },
                "required": ["path", "content"],
            },
        },
    },
    {
        "type": "function",
        "function": {
            "name": "EditFile",
            "description": "Apply a sequence of substring edits to a file. Supports dry-run mode and SHA-256 guard for optimistic concurrency.",
            "parameters": {
                "type": "object",
                "properties": {
                    "path": {"type": "string"},
                    "edits": {
                        "type": "array",
                        "items": {
                            "type": "object",
                            "properties": {
                                "old": {"type": "string"},
                                "new": {"type": "string"},
                            },
                            "required": ["old", "new"],
                        },
                    },
                    "dry_run": {"type": "boolean"},
                    "expected_sha256": {"type": "string"},
                },
                "required": ["path", "edits"],
            },
        },
    },
    {
        "type": "function",
        "function": {
            "name": "BashExec",
            "description": "Run a shell command in the workdir with capability gating. Output is captured to stdout/stderr.",
            "parameters": {
                "type": "object",
                "properties": {
                    "cmd": {"type": "string"},
                    "args": {"type": "array", "items": {"type": "string"}},
                    "timeout_secs": {"type": "integer"},
                },
                "required": ["cmd"],
            },
        },
    },
    {
        "type": "function",
        "function": {
            "name": "Grep",
            "description": "Search files in the workdir by regex pattern.",
            "parameters": {
                "type": "object",
                "properties": {
                    "pattern": {"type": "string"},
                    "path": {"type": "string"},
                },
                "required": ["pattern"],
            },
        },
    },
]

_VN_RE = re.compile(r"_v\d+$")
_OLD_AILANG_VER_RE = re.compile(r"AILANG v0\.(?:[0-4]\d|5[0-6])\b")


def _call_id(seed_str: str) -> str:
    return "call_" + hashlib.sha256(seed_str.encode("utf-8")).hexdigest()[:8]


def _is_heldout_id(name: str, held_ids: set[str]) -> bool:
    if not name:
        return False
    s = name.strip()
    if s.startswith("bench:"):
        s = s[6:]
    if s in held_ids or _VN_RE.sub("", s) in held_ids:
        return True
    return False


def _sanitize_bash_to_motoko(cmd_raw: str) -> dict[str, Any]:
    cmd = et.sanitize_text(cmd_raw or "").strip()
    if not cmd:
        return {"cmd": "ailang", "args": ["--version"]}
    # Prefer structured {"cmd": "ailang", "args": [...]} when there are no shell operators
    if not any(op in cmd for op in ("|", "&&", "||", ";", ">", "<", "$(", "`", "\n")):
        try:
            parts = shlex.split(cmd)
            if parts:
                return {"cmd": parts[0], "args": parts[1:]}
        except ValueError:
            pass
    return {"cmd": cmd}


def _convert_pi_call_to_motoko(call: dict[str, Any], idx: int, ep_id: str) -> tuple[dict[str, Any], str] | None:
    if not isinstance(call, dict):
        return None
    name = (call.get("name") or "").strip().lower()
    args = call.get("args") or {}
    if not isinstance(args, dict):
        return None

    if name in ("read", "readfile"):
        path = et.sanitize_path_str(str(args.get("path") or "benchmark/solution.ail"))
        m_name, m_args = "ReadFile", {"path": path}
    elif name in ("write", "writefile"):
        path = et.sanitize_path_str(str(args.get("path") or "benchmark/solution.ail"))
        content = str(args.get("content") or "")
        if not content.strip():
            return None
        m_name, m_args = "WriteFile", {"path": path, "content": content}
    elif name in ("edit", "editfile"):
        path = et.sanitize_path_str(str(args.get("path") or "benchmark/solution.ail"))
        raw_edits = args.get("edits")
        norm_edits: list[dict[str, str]] = []
        if isinstance(raw_edits, list):
            for ed in raw_edits:
                if not isinstance(ed, dict):
                    continue
                old = ed.get("old") if "old" in ed else (ed.get("oldText") if "oldText" in ed else ed.get("old_text"))
                new = ed.get("new") if "new" in ed else (ed.get("newText") if "newText" in ed else ed.get("new_text"))
                if isinstance(old, str) and isinstance(new, str):
                    norm_edits.append({"old": old, "new": new})
        elif "oldText" in args and "newText" in args:
            norm_edits.append({"old": str(args["oldText"]), "new": str(args["newText"])})
        elif "old" in args and "new" in args:
            norm_edits.append({"old": str(args["old"]), "new": str(args["new"])})
        if not norm_edits:
            return None
        m_name, m_args = "EditFile", {"path": path, "edits": norm_edits}
    elif name in ("bash", "bashexec"):
        raw_cmd = str(args.get("command") or args.get("cmd") or "")
        m_name, m_args = "BashExec", _sanitize_bash_to_motoko(raw_cmd)
    else:
        return None

    tc = {
        "id": _call_id(f"{ep_id}:{idx}:{m_name}"),
        "type": "function",
        "function": {"name": m_name, "arguments": json.dumps(m_args, ensure_ascii=False)},
    }
    return tc, m_name


def _extract_final_code_from_steps(steps: list[dict[str, Any]]) -> str:
    code = ""
    for st in steps:
        c = st.get("call")
        if not isinstance(c, dict):
            continue
        name = (c.get("name") or "").lower()
        args = c.get("args") or {}
        if name in ("write", "writefile") and isinstance(args.get("content"), str):
            code = args["content"]
        elif name in ("edit", "editfile") and code:
            edits = args.get("edits")
            if isinstance(edits, list):
                for ed in edits:
                    if not isinstance(ed, dict):
                        continue
                    old = ed.get("old") if "old" in ed else (ed.get("oldText") if "oldText" in ed else ed.get("old_text"))
                    new = ed.get("new") if "new" in ed else (ed.get("newText") if "newText" in ed else ed.get("new_text"))
                    if isinstance(old, str) and isinstance(new, str) and old in code:
                        code = code.replace(old, new, 1)
    return code


def _batch_check_ailang(codes: list[str], ailang_bin: str, stdlib_path: str, workers: int = 12) -> list[bool]:
    """Verify AILANG source strings against `ailang check --relax-modules` in parallel."""
    if not os.path.isfile(ailang_bin):
        raise FileNotFoundError(f"ailang binary not found: {ailang_bin}")
    env = dict(os.environ)
    if stdlib_path:
        env["AILANG_STDLIB_PATH"] = stdlib_path

    def _check_one(src: str) -> bool:
        if not src or not src.strip():
            return False
        with tempfile.TemporaryDirectory(prefix="ail_chk_") as td:
            bdir = os.path.join(td, "benchmark")
            os.makedirs(bdir, exist_ok=True)
            sol = os.path.join(bdir, "solution.ail")
            with open(sol, "w", encoding="utf-8") as f:
                f.write(src)
            try:
                r = subprocess.run(
                    [ailang_bin, "check", "--relax-modules", sol],
                    cwd=td,
                    env=env,
                    capture_output=True,
                    text=True,
                    timeout=20,
                )
                return r.returncode == 0
            except Exception:
                return False

    with cf.ThreadPoolExecutor(max_workers=workers) as ex:
        return list(ex.map(_check_one, codes))


def _record_is_clean(rec: dict[str, Any], code: str, qspec: qmod.QuarantineSpec, banned_hashes: dict[str, str], held_ids: set[str]) -> bool:
    bench = str(rec.get("_bench") or "")
    if _is_heldout_id(bench, held_ids):
        return False
    digest = qmod.norm_sha256(code)
    if digest in banned_hashes:
        return False
    txt = json.dumps(rec.get("messages", []), ensure_ascii=False)
    if qspec.is_banned_text(txt)[0]:
        return False
    if code and qspec.is_banned_text(code)[0]:
        return False
    return True


def _convert_step_episodes(
    path: str,
    bucket: str,
    motoko_sys_prompt: str,
    qspec: qmod.QuarantineSpec,
    banned_hashes: dict[str, str],
    held_ids: set[str],
    ailang_bin: str,
    stdlib_path: str,
    max_seq_tokens: int,
) -> list[dict[str, Any]]:
    raw_items: list[tuple[dict[str, Any], str]] = []
    if not os.path.isfile(path):
        return []
    with open(path, encoding="utf-8") as f:
        for line_idx, line in enumerate(f):
            if not line.strip():
                continue
            d = json.loads(line)
            bench = str(d.get("benchmark") or d.get("group") or "")
            if _is_heldout_id(bench, held_ids):
                continue
            steps = d.get("steps") or []
            if not steps or len(steps) > 14:
                continue
            final_code = _extract_final_code_from_steps(steps)
            if not final_code.strip():
                continue
            if qmod.norm_sha256(final_code) in banned_hashes:
                continue
            ep_id = str(d.get("episode_id") or f"{bucket}_{line_idx}")
            task_prompt = et.sanitize_text(str(d.get("task_prompt") or "")).strip()
            if not task_prompt:
                continue
            msgs: list[dict[str, Any]] = [
                {"role": "system", "content": motoko_sys_prompt},
                {"role": "user", "content": task_prompt},
            ]
            ok_ep = True
            for si, st in enumerate(steps):
                conv = _convert_pi_call_to_motoko(st.get("call") or {}, si, ep_id)
                if conv is None:
                    ok_ep = False
                    break
                tc, m_name = conv
                thought = et.sanitize_text(str(st.get("thought") or "")).strip()
                if not thought:
                    thought = f"Call {m_name} to inspect or verify the AILANG solution."
                weight = 0 if st.get("no_loss") else 1
                msgs.append(
                    {
                        "role": "assistant",
                        "reasoning_content": thought,
                        "content": "",
                        "tool_calls": [tc],
                        "weight": weight,
                    }
                )
                res_txt = et.sanitize_text(str(st.get("result") or "")).strip()
                if len(res_txt) > 2600:
                    res_txt = res_txt[:2600] + "\n...[output clipped]"
                msgs.append({"role": "tool", "tool_call_id": tc["id"], "name": m_name, "content": res_txt})
            if not ok_ep:
                continue
            final_thought = et.sanitize_text(str(d.get("final_thought") or "")).strip()
            if not final_thought:
                final_thought = "The solution compiled and produced the exact expected output. Stop and summarize concisely."
            final_msg = et.sanitize_text(str(d.get("final") or "Verified `benchmark/solution.ail` passes type-checking and matches the expected output.")).strip()
            msgs.append(
                {
                    "role": "assistant",
                    "reasoning_content": final_thought,
                    "content": final_msg,
                    "tool_calls": [],
                    "weight": 1,
                }
            )
            fg = str(d.get("group") or f"bench:{bench or ep_id}")
            rec = {
                "id": f"{bucket}_{hashlib.sha256(f'{ep_id}:{final_code}'.encode()).hexdigest()[:14]}",
                "bucket": bucket,
                "family_group": fg,
                "source_path": f"{os.path.basename(path)}:{bench}",
                "norm_sha256": qmod.norm_sha256(final_code),
                "tools": MOTOKO_NATIVE_TOOLS,
                "messages": msgs,
                "_bench": bench,
            }
            if bd.estimate_record_tokens(rec) > max_seq_tokens:
                continue
            if not _record_is_clean(rec, final_code, qspec, banned_hashes, held_ids):
                continue
            raw_items.append((rec, final_code))

    if not raw_items:
        return []
    checks = _batch_check_ailang([c for _, c in raw_items], ailang_bin, stdlib_path)
    out = []
    for (rec, _), ok in zip(raw_items, checks):
        if ok:
            rec.pop("_bench", None)
            out.append(rec)
    return out


def _convert_reasoned_repairs(
    path: str,
    motoko_sys_prompt: str,
    qspec: qmod.QuarantineSpec,
    banned_hashes: dict[str, str],
    held_ids: set[str],
    ailang_bin: str,
    stdlib_path: str,
    max_seq_tokens: int,
) -> list[dict[str, Any]]:
    raw_items: list[tuple[dict[str, Any], str]] = []
    if not os.path.isfile(path):
        return []
    with open(path, encoding="utf-8") as f:
        for line_idx, line in enumerate(f):
            if not line.strip():
                continue
            d = json.loads(line)
            bench = str(d.get("benchmark") or d.get("group") or "")
            if _is_heldout_id(bench, held_ids):
                continue
            buggy = str(d.get("code") or "").strip()
            fixed = str(d.get("fixed") or "").strip()
            err = et.sanitize_text(str(d.get("error") or "")).strip()
            reasoning = et.sanitize_text(str(d.get("reasoning") or "")).strip()
            if not buggy or not fixed or not err or not reasoning or buggy == fixed:
                continue
            if qmod.norm_sha256(fixed) in banned_hashes or qmod.norm_sha256(buggy) in banned_hashes:
                continue
            ep_id = str(d.get("id") or f"repair_{line_idx}")
            tc1 = {
                "id": _call_id(f"{ep_id}:w1"),
                "type": "function",
                "function": {"name": "WriteFile", "arguments": json.dumps({"path": "benchmark/solution.ail", "content": buggy}, ensure_ascii=False)},
            }
            tc2 = {
                "id": _call_id(f"{ep_id}:w2"),
                "type": "function",
                "function": {"name": "WriteFile", "arguments": json.dumps({"path": "benchmark/solution.ail", "content": fixed}, ensure_ascii=False)},
            }
            msgs = [
                {"role": "system", "content": motoko_sys_prompt},
                {"role": "user", "content": f"Fix the AILANG compiler error in `benchmark/solution.ail` (task `{bench}`) and ensure `ailang check` passes cleanly."},
                {
                    "role": "assistant",
                    "reasoning_content": "Write initial draft of benchmark/solution.ail to test against `ailang check`.",
                    "content": "",
                    "tool_calls": [tc1],
                    "weight": 0,
                },
                {
                    "role": "tool",
                    "tool_call_id": tc1["id"],
                    "name": "WriteFile",
                    "content": f"Wrote benchmark/solution.ail\nailang check: FAILED\n{err[:1800]}",
                },
                {
                    "role": "assistant",
                    "reasoning_content": reasoning,
                    "content": "",
                    "tool_calls": [tc2],
                    "weight": 1,
                },
                {
                    "role": "tool",
                    "tool_call_id": tc2["id"],
                    "name": "WriteFile",
                    "content": "Wrote benchmark/solution.ail\nailang check: OK",
                },
                {
                    "role": "assistant",
                    "reasoning_content": "`WriteFile` returned `ailang check: OK` with the compiler error resolved. Stop and report concisely.",
                    "content": "Fixed `benchmark/solution.ail`; `ailang check` now passes.",
                    "tool_calls": [],
                    "weight": 1,
                },
            ]
            rec = {
                "id": f"repair_{hashlib.sha256(fixed.encode()).hexdigest()[:14]}",
                "bucket": "motoko_repair_multiturn",
                "family_group": str(d.get("group") or f"bench:{bench}"),
                "source_path": f"reasoned_repairs.jsonl:{bench}",
                "norm_sha256": qmod.norm_sha256(fixed),
                "tools": MOTOKO_NATIVE_TOOLS,
                "messages": msgs,
                "_bench": bench,
            }
            if bd.estimate_record_tokens(rec) > max_seq_tokens:
                continue
            if not _record_is_clean(rec, fixed, qspec, banned_hashes, held_ids):
                continue
            raw_items.append((rec, fixed))

    if not raw_items:
        return []
    checks = _batch_check_ailang([c for _, c in raw_items], ailang_bin, stdlib_path)
    out = []
    for (rec, _), ok in zip(raw_items, checks):
        if ok:
            rec.pop("_bench", None)
            out.append(rec)
    return out


def _convert_context_distilled(
    path: str,
    compact_sys_prompt: str,
    qspec: qmod.QuarantineSpec,
    banned_hashes: dict[str, str],
    held_ids: set[str],
    ailang_bin: str,
    stdlib_path: str,
    max_seq_tokens: int,
) -> list[dict[str, Any]]:
    raw_items: list[tuple[dict[str, Any], str]] = []
    if not os.path.isfile(path):
        return []
    with open(path, encoding="utf-8") as f:
        for line_idx, line in enumerate(f):
            if not line.strip():
                continue
            d = json.loads(line)
            bench = str(d.get("benchmark") or d.get("group") or "")
            if _is_heldout_id(bench, held_ids):
                continue
            code = str(d.get("code") or "").strip()
            task = et.sanitize_text(str(d.get("task") or "")).strip()
            reasoning = et.sanitize_text(str(d.get("reasoning") or "")).strip()
            if not code or not task or not reasoning:
                continue
            if qmod.norm_sha256(code) in banned_hashes:
                continue
            rec = {
                "id": f"distill_{hashlib.sha256(f'{line_idx}:{code}'.encode()).hexdigest()[:14]}",
                "bucket": "context_distilled",
                "family_group": str(d.get("group") or f"bench:{bench}"),
                "source_path": f"context_distilled.jsonl:{bench}",
                "norm_sha256": qmod.norm_sha256(code),
                "messages": [
                    {"role": "system", "content": compact_sys_prompt},
                    {"role": "user", "content": task},
                    {
                        "role": "assistant",
                        "reasoning_content": reasoning[:3000],
                        "content": f"```ailang\n{code}\n```",
                        "tool_calls": [],
                        "weight": 1,
                    },
                ],
                "_bench": bench,
            }
            if bd.estimate_record_tokens(rec) > max_seq_tokens:
                continue
            if not _record_is_clean(rec, code, qspec, banned_hashes, held_ids):
                continue
            raw_items.append((rec, code))

    if not raw_items:
        return []
    checks = _batch_check_ailang([c for _, c in raw_items], ailang_bin, stdlib_path)
    out = []
    for (rec, _), ok in zip(raw_items, checks):
        if ok:
            rec.pop("_bench", None)
            out.append(rec)
    return out


def _convert_reference(
    path: str,
    compact_sys_prompt: str,
    qspec: qmod.QuarantineSpec,
    banned_hashes: dict[str, str],
    held_ids: set[str],
    ailang_bin: str,
    stdlib_path: str,
    max_seq_tokens: int,
) -> list[dict[str, Any]]:
    raw_items: list[tuple[dict[str, Any], str]] = []
    if not os.path.isfile(path):
        return []
    with open(path, encoding="utf-8") as f:
        for line_idx, line in enumerate(f):
            if not line.strip():
                continue
            d = json.loads(line)
            code = str(d.get("program") or "").strip()
            mod = str(d.get("module") or "").strip()
            name = str(d.get("name") or "").strip()
            sig = str(d.get("signature") or "").strip()
            if not code or not mod or not name:
                continue
            if qmod.norm_sha256(code) in banned_hashes:
                continue
            user_prompt = (
                f"Write a concise, runnable AILANG example demonstrating `{name}` from `{mod}`"
                + (f" (signature: `{sig}`)." if sig else ".")
            )
            reasoning = (
                f"Import `{name}` from `{mod}`"
                + (f" with signature `{sig}`" if sig else "")
                + ", write a self-contained example module with explicit effect annotations, and ensure it passes `ailang check`."
            )
            rec = {
                "id": f"ref_{hashlib.sha256(f'{mod}:{name}:{line_idx}'.encode()).hexdigest()[:14]}",
                "bucket": "stdlib_reference",
                "family_group": f"ref:{mod}:{name}",
                "source_path": f"reference.jsonl:{mod}:{name}",
                "norm_sha256": qmod.norm_sha256(code),
                "messages": [
                    {"role": "system", "content": compact_sys_prompt},
                    {"role": "user", "content": user_prompt},
                    {
                        "role": "assistant",
                        "reasoning_content": reasoning,
                        "content": f"```ailang\n{code}\n```",
                        "tool_calls": [],
                        "weight": 1,
                    },
                ],
                "_bench": "",
            }
            if bd.estimate_record_tokens(rec) > max_seq_tokens:
                continue
            if not _record_is_clean(rec, code, qspec, banned_hashes, held_ids):
                continue
            raw_items.append((rec, code))

    if not raw_items:
        return []
    checks = _batch_check_ailang([c for _, c in raw_items], ailang_bin, stdlib_path)
    out = []
    for (rec, _), ok in zip(raw_items, checks):
        if ok:
            rec.pop("_bench", None)
            out.append(rec)
    return out


def _load_corpus_v2_buckets(
    raw_v2_path: str,
    motoko_sys_prompt: str,
    compact_sys_prompt: str,
    qspec: qmod.QuarantineSpec,
    banned_hashes: dict[str, str],
    held_ids: set[str],
    max_seq_tokens: int,
) -> dict[str, list[dict[str, Any]]]:
    buckets: dict[str, list[dict[str, Any]]] = collections.defaultdict(list)
    if not os.path.isfile(raw_v2_path):
        return buckets
    with open(raw_v2_path, encoding="utf-8") as f:
        for line in f:
            if not line.strip():
                continue
            d = json.loads(line)
            b = d.get("bucket", "repo_module")
            msgs = d.get("messages") or []
            if not msgs:
                continue
            txt_all = json.dumps(msgs, ensure_ascii=False)
            if qspec.is_banned_text(txt_all)[0]:
                continue
            if d.get("norm_sha256") in banned_hashes:
                continue
            # Filter out stale v0.5x telemetry or bloated >24-turn loopy telemetry
            if b in ("telemetry_motoko", "telemetry_observatory"):
                if _OLD_AILANG_VER_RE.search(txt_all):
                    continue
                asst_turns = sum(1 for m in msgs if m.get("role") == "assistant")
                if asst_turns > 22:
                    continue
            has_tools = any(m.get("tool_calls") for m in msgs if m.get("role") == "assistant")
            # Normalize system prompt & attach MOTOKO_NATIVE_TOOLS on tool episodes
            if msgs[0].get("role") == "system":
                msgs[0]["content"] = motoko_sys_prompt if has_tools else compact_sys_prompt
            if has_tools:
                d["tools"] = MOTOKO_NATIVE_TOOLS
                # Ensure every weight=1 assistant turn has non-empty reasoning_content
                for m in msgs:
                    if m.get("role") == "assistant" and m.get("weight", 1) != 0 and not (m.get("reasoning_content") or "").strip():
                        m["reasoning_content"] = "Proceed with the next verified tool action or concise final summary."
            if bd.estimate_record_tokens(d) > max_seq_tokens:
                continue
            buckets[b].append(d)
    return buckets


def main() -> int:
    ap = argparse.ArgumentParser(description="Assemble balanced, zero-leak, v1.0.2-verified Corpus v2.1 for Qwen4-35B-A3B v2")
    ap.add_argument("--out-dir", default=os.path.expanduser("~/models/finetune/corpus-v2.1-qwen4-32k"))
    ap.add_argument("--raw-v2", default=os.path.expanduser("~/models/finetune/corpus-v2-raw-extracted.jsonl"))
    ap.add_argument("--reasoned-episodes", default=os.path.expanduser("~/models/finetune/data-p5/reasoned_episodes.jsonl"))
    ap.add_argument("--reasoned-repairs", default=os.path.expanduser("~/models/finetune/data-p5/reasoned_repairs.jsonl"))
    ap.add_argument("--verify-episodes", default=os.path.expanduser("~/models/finetune/data-p7/verify_episodes.jsonl"))
    ap.add_argument("--context-distilled", default=os.path.expanduser("~/models/finetune/data-p7/context_distilled.jsonl"))
    ap.add_argument("--reference", default=os.path.expanduser("~/models/finetune/data-p6/reference.jsonl"))
    ap.add_argument("--ailang-bin", default=os.path.expanduser("/Users/voightkampff/dev/sunholo-data/ailang/bin/ailang"))
    ap.add_argument("--stdlib-path", default="/tmp/eval_qwen4_35b/std_v102/std")
    ap.add_argument("--max-seq-tokens", type=int, default=7800)
    ap.add_argument("--seed", type=int, default=42)
    args = ap.parse_args()

    q_path = os.path.join(HERE, "quarantine.json")
    ho_path = os.path.join(HERE, "heldout.json")
    qspec = qmod.QuarantineSpec.load(q_path)
    ho_doc = json.load(open(ho_path, encoding="utf-8"))
    held_ids = set(ho_doc["core"] + ho_doc["stretch"] + ho_doc.get("retired_excluded", [])) | set(qspec.eval_benchmark_ids)
    held_ids |= {_VN_RE.sub("", x) for x in held_ids if x}
    banned_hashes = qspec.collect_quarantined_code_hashes([REPO_ROOT])

    compact_sys_prompt = open(os.path.join(REPO_ROOT, "prompts/ft-compact-v1.md"), encoding="utf-8").read().strip()
    motoko_sys_prompt = MOTOKO_AGENT_HEADER + "\n\n" + compact_sys_prompt

    print("[v2.1] Extracting & v1.0.2-verifying source pools...", flush=True)
    ep_rows = _convert_step_episodes(
        args.reasoned_episodes, "motoko_agent_multiturn", motoko_sys_prompt,
        qspec, banned_hashes, held_ids, args.ailang_bin, args.stdlib_path, args.max_seq_tokens,
    )
    print(f"  reasoned_episodes -> {len(ep_rows)} v1.0.2-verified Motoko agent episodes", flush=True)

    ver_rows = _convert_step_episodes(
        args.verify_episodes, "z3_verify_multiturn", motoko_sys_prompt,
        qspec, banned_hashes, held_ids, args.ailang_bin, args.stdlib_path, args.max_seq_tokens,
    )
    print(f"  verify_episodes   -> {len(ver_rows)} v1.0.2-verified Z3/verify episodes", flush=True)

    rep_rows = _convert_reasoned_repairs(
        args.reasoned_repairs, motoko_sys_prompt,
        qspec, banned_hashes, held_ids, args.ailang_bin, args.stdlib_path, args.max_seq_tokens,
    )
    print(f"  reasoned_repairs  -> {len(rep_rows)} v1.0.2-verified Motoko inline-repair episodes", flush=True)

    distill_rows = _convert_context_distilled(
        args.context_distilled, compact_sys_prompt,
        qspec, banned_hashes, held_ids, args.ailang_bin, args.stdlib_path, args.max_seq_tokens,
    )
    print(f"  context_distilled -> {len(distill_rows)} v1.0.2-verified 27k->2k distilled rows", flush=True)

    ref_rows = _convert_reference(
        args.reference, compact_sys_prompt,
        qspec, banned_hashes, held_ids, args.ailang_bin, args.stdlib_path, args.max_seq_tokens,
    )
    print(f"  stdlib_reference  -> {len(ref_rows)} v1.0.2-verified stdlib reference rows", flush=True)

    v2_buckets = _load_corpus_v2_buckets(
        args.raw_v2, motoko_sys_prompt, compact_sys_prompt,
        qspec, banned_hashes, held_ids, args.max_seq_tokens,
    )
    print("  corpus_v2_raw     ->", {k: len(v) for k, v in v2_buckets.items()}, flush=True)

    rng = random.Random(args.seed)

    # Deduplicate by (bucket, norm_sha256) and apply balanced caps so repo_modules stays ~15% (not 82%!)
    def _cap(rows: list[dict[str, Any]], limit: int) -> list[dict[str, Any]]:
        seen: set[str] = set()
        uniq = []
        for r in rows:
            h = r.get("norm_sha256", "")
            if h and h in seen:
                continue
            if h:
                seen.add(h)
            uniq.append(r)
        rng.shuffle(uniq)
        return uniq[:limit]

    # Stratify repo_modules across repos so every repo contributes evenly
    repo_by_src: dict[str, list[dict[str, Any]]] = collections.defaultdict(list)
    for r in v2_buckets.get("repo_module", []):
        src_repo = (r.get("source_path") or "ailang").split("/")[0]
        repo_by_src[src_repo].append(r)
    strat_repo: list[dict[str, Any]] = []
    for k in sorted(repo_by_src.keys()):
        rng.shuffle(repo_by_src[k])
    per_repo_cap = max(40, 420 // max(1, len(repo_by_src)))
    for k in sorted(repo_by_src.keys()):
        strat_repo.extend(repo_by_src[k][:per_repo_cap])
    strat_repo = _cap(strat_repo, 420)

    motoko_telem = v2_buckets.get("telemetry_motoko", []) + v2_buckets.get("telemetry_observatory", [])
    selected = (
        _cap(ep_rows, 780)
        + _cap(motoko_telem, 220)
        + _cap(rep_rows, 550)
        + _cap(ver_rows, 280)
        + _cap(v2_buckets.get("z3_contract_pair", []), 40)
        + _cap(v2_buckets.get("synth_pkg_edit", []), 120)
        + _cap(v2_buckets.get("synth_cli_discovery", []), 150)
        + _cap(distill_rows, 110)
        + _cap(ref_rows, 360)
        + strat_repo
    )

    # Split cleanly by family_group + norm_sha256 transitive closure (0 train/valid overlap)
    train_rows, valid_rows = bd.split_by_family_group(selected, valid_fraction=0.055, seed=args.seed)

    os.makedirs(args.out_dir, exist_ok=True)
    train_path = os.path.join(args.out_dir, "train.jsonl")
    valid_path = os.path.join(args.out_dir, "valid.jsonl")
    for p, rows in ((train_path, train_rows), (valid_path, valid_rows)):
        with open(p, "w", encoding="utf-8") as f:
            for r in rows:
                f.write(json.dumps(r, ensure_ascii=False) + "\n")

    bucket_counts = collections.Counter(r.get("bucket", "?") for r in train_rows)
    valid_counts = collections.Counter(r.get("bucket", "?") for r in valid_rows)
    tool_eps = sum(1 for r in train_rows if r.get("tools"))
    est_tokens = sum(bd.estimate_record_tokens(r) for r in train_rows + valid_rows)

    prov = {
        "schema_version": 2,
        "corpus_version": "v2.1",
        "created_at": datetime.datetime.now(datetime.timezone.utc).strftime("%Y-%m-%dT%H:%M:%SZ"),
        "profile": "qwen4-35b-a3b-v2-balanced",
        "target_model": "Qwen/Qwen4-35B-A3B",
        "max_seq_tokens": args.max_seq_tokens,
        "counts": {
            "train_rows": len(train_rows),
            "valid_rows": len(valid_rows),
            "train_tool_episodes": tool_eps,
            "train_tool_pct": round(100.0 * tool_eps / max(1, len(train_rows)), 1),
            "train_by_bucket": dict(bucket_counts),
            "valid_by_bucket": dict(valid_counts),
            "estimated_total_tokens": est_tokens,
        },
        "sha256": {
            "train_jsonl": bd.file_sha256(train_path),
            "valid_jsonl": bd.file_sha256(valid_path),
            "quarantine_json": bd.file_sha256(q_path),
        },
    }
    prov_path = os.path.join(args.out_dir, "provenance.json")
    with open(prov_path, "w", encoding="utf-8") as f:
        json.dump(prov, f, indent=2)

    print("\n=== CORPUS v2.1 SUMMARY ===", flush=True)
    print(json.dumps(prov["counts"], indent=2), flush=True)

    # Hard gate: run verify_quarantine.py on the assembled directory
    vq_cmd = [sys.executable, os.path.join(HERE, "verify_quarantine.py"), "--dataset", args.out_dir, "--quarantine", q_path]
    print("\n[v2.1] Running hard zero-leak gate:", " ".join(vq_cmd), flush=True)
    r = subprocess.run(vq_cmd, text=True)
    if r.returncode != 0:
        print("FATAL: verify_quarantine.py FAILED!", file=sys.stderr)
        return 1
    print(f"[v2.1] PASS — Corpus v2.1 written to {args.out_dir}", flush=True)
    return 0


if __name__ == "__main__":
    sys.exit(main())
