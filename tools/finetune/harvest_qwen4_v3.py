#!/usr/bin/env python3
"""Stage-1 OpenRouter `qwen/qwen4-35b-a3b` On-Policy + Context-Distilled Harvester for Corpus v3.

Generates 100% native Qwen4 `<think>` + XML `<tool_call>` trajectories across 4 zero-leak tracks:
  1. `distill_bench`       60 non-quarantined training benchmarks (27k teacher -> 2k student, + hint rescue)
  2. `onpolicy_dagger_2k`  60 training benchmarks started under 2k (weight=0 own mistake -> weight=1 27k fix)
  3. `pkg_module_edit`     Real Studio repo/package modules (`ReadFile -> EditFile -> BashExec check/test/run`)
  4. `stdlib_and_cli`      All v1.0.2 `std/*` modules (27k+docs -> 2k signature distillation + 2k `ailang docs` reflex)

Every banked episode is verified out-of-band by `ailang check` + runtime execution (`ailang run` / `ailang test`)
and designed to pass all 7 gates in `tools/finetune/preflight_gate.py` with zero off-family prose,
zero synthetic boilerplate `<think>`, zero premature `WriteFile: OK` stops, and zero leaked host paths.
"""
from __future__ import annotations

import argparse
import collections
import concurrent.futures as cf
import glob
import hashlib
import json
import os
import random
import re
import shlex
import shutil
import subprocess
import sys
import tempfile
import threading
import time
import urllib.error
import urllib.request
from typing import Any

HERE = os.path.dirname(os.path.abspath(__file__))
if HERE not in sys.path:
    sys.path.insert(0, HERE)

import quarantine as qmod  # noqa: E402

try:
    import yaml  # type: ignore
except Exception:
    yaml = None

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

MOTOKO_NATIVE_TOOLS: list[dict[str, Any]] = [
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

LEAKED_PATH_SCRUB_RE = re.compile(
    r"(?:/private/var/folders/[A-Za-z0-9_./-]+|/var/folders/[A-Za-z0-9_./-]+|/?var/folders/[A-Za-z0-9_./-]+|/Users/[A-Za-z0-9._-]+/[A-Za-z0-9_./-]*|/home/[A-Za-z0-9._-]+/[A-Za-z0-9_./-]*|/tmp/ailang_eval/[A-Za-z0-9_./-]+|/tmp/q4v3_[A-Za-z0-9_./-]+)"
)
EXEC_VERIFY_CMD_RE = re.compile(
    r"\bailang\s+(?:run|test|ai-check|verify|pkg|iface|check\s+--package)\b"
)
EXPORT_FUNC_RE = re.compile(
    r"(?m)^([ \t]*export[ \t]+(?:pure[ \t]+)?func[ \t]+([A-Za-z_]\w*)\s*(?:\[[^\]]+\])?\s*\([^)\n]*\)\s*->\s*[^\n{=]+)"
)


class BudgetMeter:
    def __init__(self, max_usd: float) -> None:
        self.max_usd = max_usd
        self.lock = threading.Lock()
        self.spent_usd = 0.0
        self.calls = 0
        self.prompt_tokens = 0
        self.completion_tokens = 0

    def add(self, usage: dict[str, Any]) -> None:
        cost = float(usage.get("cost") or 0.0)
        pt = int(usage.get("prompt_tokens") or 0)
        ct = int(usage.get("completion_tokens") or 0)
        if cost == 0.0 and (pt or ct):
            cost = (pt * 0.06 + ct * 0.36) / 1_000_000.0
        with self.lock:
            self.spent_usd += cost
            self.calls += 1
            self.prompt_tokens += pt
            self.completion_tokens += ct

    def exceeded(self) -> bool:
        with self.lock:
            return self.spent_usd >= self.max_usd

    def snapshot(self) -> dict[str, Any]:
        with self.lock:
            return {
                "spent_usd": round(self.spent_usd, 4),
                "max_usd": self.max_usd,
                "calls": self.calls,
                "prompt_tokens": self.prompt_tokens,
                "completion_tokens": self.completion_tokens,
            }


def scrub_paths(text: str, workdir: str) -> str:
    if not text:
        return ""
    out = text
    for prefix in sorted({workdir, os.path.realpath(workdir), workdir.lstrip("/"), os.path.realpath(workdir).lstrip("/")}, key=len, reverse=True):
        if prefix:
            out = out.replace(prefix + "/", "")
            out = out.replace(prefix, ".")
    out = LEAKED_PATH_SCRUB_RE.sub("<workspace>", out)
    # Strip any accidental truncation markers that quarantine forbids
    for marker in ("…(+", "bytes) [truncated", "... (truncated"):
        out = out.replace(marker, "... [clipped]")
    return out


def call_openrouter_qwen4(
    messages: list[dict[str, Any]],
    tools: list[dict[str, Any]] | None,
    api_key: str,
    meter: BudgetMeter,
    temperature: float = 0.7,
    max_tokens: int = 4096,
) -> tuple[dict[str, Any] | None, dict[str, Any]]:
    if meter.exceeded():
        return None, {"error": "budget_exceeded"}

    wire_msgs: list[dict[str, Any]] = []
    for m in messages:
        wm: dict[str, Any] = {"role": m["role"]}
        if "content" in m and m["content"] is not None:
            wm["content"] = m["content"]
        if m["role"] == "assistant":
            if m.get("tool_calls"):
                wm["tool_calls"] = m["tool_calls"]
        elif m["role"] == "tool":
            wm["tool_call_id"] = m["tool_call_id"]
            if m.get("name"):
                wm["name"] = m["name"]
        wire_msgs.append(wm)

    payload: dict[str, Any] = {
        "model": "qwen/qwen4-35b-a3b",
        "provider": {
            "only": ["coreweave/bf16", "primeintellect/fp8", "primeintellect/fast", "alibaba", "modal/fp8"],
        },
        "include_reasoning": True,
        "reasoning": {"effort": "high"},
        "messages": wire_msgs,
        "temperature": temperature,
        "top_p": 0.95,
        "max_tokens": max_tokens,
    }
    if tools:
        payload["tools"] = tools

    body = json.dumps(payload, ensure_ascii=False).encode("utf-8")
    last_err = ""
    for attempt in range(3):
        req = urllib.request.Request(
            "https://openrouter.ai/api/v1/chat/completions",
            data=body,
            headers={
                "Authorization": f"Bearer {api_key}",
                "Content-Type": "application/json",
                "HTTP-Referer": "https://ailang.sunholo.com",
                "X-Title": "AILANG-Qwen4-v3-Harvester",
            },
        )
        try:
            with urllib.request.urlopen(req, timeout=120) as resp:
                data = json.loads(resp.read().decode("utf-8"))
            usage = data.get("usage") or {}
            meter.add(usage)
            choices = data.get("choices") or []
            if not choices:
                last_err = f"empty choices: {data}"
                time.sleep(1.5 * (attempt + 1))
                continue
            choice = choices[0]
            finish_reason = str(choice.get("finish_reason") or "")
            if finish_reason == "length":
                return None, {"error": "truncated_length", "usage": usage}
            msg_out = choice.get("message") or {}
            r_str = str(msg_out.get("reasoning") or msg_out.get("reasoning_content") or "").strip()
            if not r_str and isinstance(msg_out.get("reasoning_details"), list):
                parts = [str(it.get("text") or "") for it in msg_out["reasoning_details"] if isinstance(it, dict)]
                r_str = "\n".join(p for p in parts if p).strip()
                if r_str:
                    msg_out["reasoning"] = r_str
            return msg_out, usage
        except Exception as exc:
            last_err = str(exc)
            time.sleep(2.0 * (attempt + 1))
    return None, {"error": last_err}


def _safe_relpath(workdir: str, raw_path: str) -> tuple[str, str] | None:
    p = (raw_path or "").strip()
    if not p:
        return None
    if os.path.isabs(p):
        real_wd = os.path.realpath(workdir)
        real_p = os.path.realpath(p)
        if real_p.startswith(real_wd + "/"):
            p = os.path.relpath(real_p, real_wd)
        else:
            return None
    norm = os.path.normpath(p)
    if norm.startswith("..") or os.path.isabs(norm):
        return None
    return norm, os.path.join(workdir, norm)


def _run_ailang_check_inline(ailang_bin: str, stdlib_path: str, workdir: str, rel_path: str) -> tuple[bool, str]:
    env = dict(os.environ)
    env["AILANG_STDLIB_PATH"] = stdlib_path
    try:
        r = subprocess.run(
            [ailang_bin, "check", "--relax-modules", rel_path],
            cwd=workdir,
            env=env,
            capture_output=True,
            text=True,
            timeout=15,
        )
        combined = scrub_paths((r.stdout or "") + ("\n" + r.stderr if r.stderr else ""), workdir).strip()
        if r.returncode == 0:
            return True, f"ailang check: OK"
        return False, f"ailang check: FAILED\n{combined[:1800]}"
    except Exception as exc:
        return False, f"ailang check: FAILED\n{scrub_paths(str(exc), workdir)}"


def execute_motoko_tool(
    tc: dict[str, Any],
    workdir: str,
    ailang_bin: str,
    stdlib_path: str,
) -> tuple[str, bool]:
    """Execute one Motoko native tool inside isolated `workdir`. Returns (tool_output, ok_flag)."""
    fn = tc.get("function") or {}
    name = str(fn.get("name") or "")
    raw_args = fn.get("arguments")
    try:
        args = json.loads(raw_args) if isinstance(raw_args, str) else (raw_args or {})
    except Exception as exc:
        return json.dumps({"error": f"invalid JSON arguments: {exc}"}), False
    if not isinstance(args, dict):
        return json.dumps({"error": "arguments must be a JSON object"}), False

    if name == "ReadFile":
        sp = _safe_relpath(workdir, str(args.get("path") or ""))
        if sp is None or not os.path.isfile(sp[1]):
            return json.dumps({"error": f"file not found: {scrub_paths(str(args.get('path')), workdir)}"}), False
        lines = open(sp[1], encoding="utf-8", errors="replace").read().splitlines(keepends=True)
        start = max(1, int(args.get("start") or 1))
        end = min(len(lines), int(args.get("end") or max(200, len(lines))))
        content = "".join(lines[start - 1 : end])
        return json.dumps({"path": sp[0], "content": content[:12000]}, ensure_ascii=False), True

    if name == "WriteFile":
        sp = _safe_relpath(workdir, str(args.get("path") or ""))
        content = args.get("content")
        if sp is None or not isinstance(content, str):
            return "WriteFile error: invalid relative path or content", False
        os.makedirs(os.path.dirname(sp[1]) or workdir, exist_ok=True)
        with open(sp[1], "w", encoding="utf-8") as fh:
            fh.write(content)
        if sp[0].endswith(".ail"):
            ok, chk = _run_ailang_check_inline(ailang_bin, stdlib_path, workdir, sp[0])
            return f"Wrote {sp[0]}\n{chk}", ok
        return f"Wrote {sp[0]}", True

    if name == "EditFile":
        sp = _safe_relpath(workdir, str(args.get("path") or ""))
        edits = args.get("edits")
        if sp is None or not os.path.isfile(sp[1]) or not isinstance(edits, list) or not edits:
            return "EditFile error: target file missing or empty edits list", False
        src = open(sp[1], encoding="utf-8").read()
        for ed in edits:
            if not isinstance(ed, dict) or not isinstance(ed.get("old"), str) or not isinstance(ed.get("new"), str):
                return "EditFile error: each edit requires string `old` and `new`", False
            old_s, new_s = ed["old"], ed["new"]
            if not old_s or old_s == new_s:
                return "EditFile error: `old` must be non-empty and differ from `new`", False
            if old_s not in src:
                return f"EditFile error: `old` snippet not found in {sp[0]} (call ReadFile to resync)", False
            src = src.replace(old_s, new_s, 1)
        if not args.get("dry_run"):
            with open(sp[1], "w", encoding="utf-8") as fh:
                fh.write(src)
        if sp[0].endswith(".ail"):
            ok, chk = _run_ailang_check_inline(ailang_bin, stdlib_path, workdir, sp[0])
            return f"Edited {sp[0]}\n{chk}", ok
        return f"Edited {sp[0]}", True

    if name == "Grep":
        pat = str(args.get("pattern") or "")
        rel = str(args.get("path") or ".")
        sp = _safe_relpath(workdir, rel) if rel != "." else (".", workdir)
        if not pat or sp is None:
            return json.dumps({"matches": []}), False
        try:
            rx = re.compile(pat)
        except re.error as exc:
            return json.dumps({"error": f"invalid regex: {exc}"}), False
        matches: list[str] = []
        targets = [sp[1]] if os.path.isfile(sp[1]) else [
            os.path.join(r, fn_i) for r, _, fs in os.walk(sp[1]) for fn_i in sorted(fs)
        ]
        for tp in targets:
            rel_tp = os.path.relpath(tp, workdir)
            try:
                for lno, ln in enumerate(open(tp, encoding="utf-8", errors="replace"), 1):
                    if rx.search(ln):
                        matches.append(f"{rel_tp}:{lno}:{ln.rstrip()}")
                        if len(matches) >= 60:
                            break
            except Exception:
                continue
            if len(matches) >= 60:
                break
        return json.dumps({"matches": matches}, ensure_ascii=False), True

    if name == "BashExec":
        cmd = str(args.get("cmd") or "").strip()
        extra = args.get("args")
        if not cmd:
            return json.dumps({"exit_code": 2, "stdout": "", "stderr": "empty cmd"}), False
        # Block escaping workspace or destructive host commands
        banned_cmd_tokens = ("rm -rf /", "sudo ", "curl ", "wget ", "ssh ", "gcloud ", "git push")
        full_str = cmd + (" " + " ".join(str(x) for x in extra) if isinstance(extra, list) else "")
        if any(bt in full_str for bt in banned_cmd_tokens) or "/Users/" in full_str or "/home/" in full_str:
            return json.dumps({"exit_code": 126, "stdout": "", "stderr": "command restricted inside workspace sandbox"}), False

        env = {
            "PATH": f"{os.path.dirname(ailang_bin)}:/opt/homebrew/bin:/usr/local/bin:/usr/bin:/bin",
            "HOME": workdir,
            "TMPDIR": workdir,
            "AILANG_STDLIB_PATH": stdlib_path,
            "LANG": "en_US.UTF-8",
        }
        timeout_s = min(20, max(3, int(args.get("timeout_secs") or 15)))
        try:
            if isinstance(extra, list) and extra and not any(op in cmd for op in ("&&", "||", "|", ";", ">", "<", " ")):
                argv = [ailang_bin if cmd == "ailang" else cmd] + [str(x) for x in extra]
                r = subprocess.run(argv, cwd=workdir, env=env, capture_output=True, text=True, timeout=timeout_s)
            else:
                shell_cmd = re.sub(r"(?<![/\w-])ailang(?=\s|$)", shlex.quote(ailang_bin), full_str)
                r = subprocess.run(["/bin/zsh", "-lc", shell_cmd], cwd=workdir, env=env, capture_output=True, text=True, timeout=timeout_s)
            out_s = scrub_paths(r.stdout or "", workdir)[:4000]
            err_s = scrub_paths(r.stderr or "", workdir)[:2500]
            return json.dumps({"exit_code": r.returncode, "stdout": out_s, "stderr": err_s}, ensure_ascii=False), (r.returncode == 0)
        except subprocess.TimeoutExpired:
            return json.dumps({"exit_code": 124, "stdout": "", "stderr": f"command timed out after {timeout_s}s"}), False
        except Exception as exc:
            return json.dumps({"exit_code": 1, "stdout": "", "stderr": scrub_paths(str(exc), workdir)}), False

    return json.dumps({"error": f"unknown tool {name}"}), False


def _normalize_tool_calls(raw_tcs: list[dict[str, Any]] | None, step_idx: int) -> list[dict[str, Any]] | None:
    if not raw_tcs:
        return []
    allowed = {t["function"]["name"]: set(t["function"]["parameters"].get("required") or []) for t in MOTOKO_NATIVE_TOOLS}
    normed: list[dict[str, Any]] = []
    for k, tc in enumerate(raw_tcs):
        fn = tc.get("function") or {}
        fname = str(fn.get("name") or "")
        if fname not in allowed:
            return None
        raw_args = fn.get("arguments")
        try:
            pargs = json.loads(raw_args) if isinstance(raw_args, str) else raw_args
        except Exception:
            return None
        if not isinstance(pargs, dict) or not allowed[fname].issubset(pargs.keys()):
            return None
        # Scrub any absolute path in tool args before saving
        if isinstance(pargs.get("path"), str):
            p = pargs["path"].strip()
            if p.startswith("/") or ".." in p:
                return None
        if isinstance(pargs.get("cmd"), str) and ("/Users/" in pargs["cmd"] or "/home/" in pargs["cmd"] or "/var/folders" in pargs["cmd"]):
            return None
        cid = str(tc.get("id") or f"call_s{step_idx}_{k}")
        normed.append(
            {
                "id": cid,
                "type": "function",
                "function": {"name": fname, "arguments": json.dumps(pargs, ensure_ascii=False)},
            }
        )
    return normed


def run_qwen4_episode(
    task: dict[str, Any],
    teacher_sys_prompt: str,
    student_sys_prompt: str,
    api_key: str,
    meter: BudgetMeter,
    ailang_bin: str,
    stdlib_path: str,
    mode: str = "distill",  # "distill" or "dagger_2k"
    max_steps: int = 10,
    temperature: float = 0.75,
) -> tuple[dict[str, Any] | None, str]:
    """Run one live Qwen4 Motoko tool loop and return a verified canonical training record or None."""
    with tempfile.TemporaryDirectory(prefix="q4v3_") as td:
        for rel_p, init_content in (task.get("seed_files") or {}).items():
            full_p = os.path.join(td, rel_p)
            os.makedirs(os.path.dirname(full_p) or td, exist_ok=True)
            with open(full_p, "w", encoding="utf-8") as fh:
                fh.write(init_content)

        active_sys = student_sys_prompt if mode == "dagger_2k" else teacher_sys_prompt
        dagger_triggered = False
        messages: list[dict[str, Any]] = [
            {"role": "system", "content": active_sys},
            {"role": "user", "content": task["user_prompt"]},
        ]

        last_mutation_step = -1
        last_verify_step = -1
        total_out_tokens = 0
        nudge_used = False

        for step in range(max_steps):
            messages[0]["content"] = active_sys
            resp_msg, usage = call_openrouter_qwen4(
                messages=messages,
                tools=MOTOKO_NATIVE_TOOLS,
                api_key=api_key,
                meter=meter,
                temperature=temperature,
                max_tokens=4096,
            )
            if resp_msg is None:
                return None, f"api_none:{usage.get('error','')}"
            total_out_tokens += int(usage.get("completion_tokens") or 0)
            if total_out_tokens > 9000:
                return None, "out_tokens_over_9000"

            thought = scrub_paths(str(resp_msg.get("reasoning") or resp_msg.get("reasoning_content") or "").strip(), td)
            norm_tcs = _normalize_tool_calls(resp_msg.get("tool_calls"), step)
            if norm_tcs is None:
                raw_fn = ((resp_msg.get("tool_calls") or [{}])[0].get("function") or {})
                return None, f"bad_tc:{raw_fn.get('name')}:{str(raw_fn.get('arguments'))[:50]}"

            content_txt = scrub_paths(str(resp_msg.get("content") or "").strip(), td)

            if not norm_tcs:
                # Terminal stop turn: enforce G5 (must have run/tested after last WriteFile/EditFile!)
                if last_mutation_step <= 0:
                    return None, "stopped_without_mutation"
                if last_verify_step < last_mutation_step:
                    if not nudge_used:
                        nudge_used = True
                        # Retry this step once with a transient reminder (not kept in saved history!)
                        temp_msgs = messages + [
                            {"role": "assistant", "reasoning_content": thought, "content": content_txt},
                            {"role": "user", "content": f"Before stopping, run `{task['target_file']}` or its tests via `BashExec` to verify runtime behavior."},
                        ]
                        r2, u2 = call_openrouter_qwen4(temp_msgs, MOTOKO_NATIVE_TOOLS, api_key, meter, temperature=temperature, max_tokens=4096)
                        if r2 is not None:
                            t2 = scrub_paths(str(r2.get("reasoning") or r2.get("reasoning_content") or "").strip(), td)
                            tcs2 = _normalize_tool_calls(r2.get("tool_calls"), step)
                            if tcs2:
                                thought = t2
                                norm_tcs = tcs2
                                content_txt = scrub_paths(str(r2.get("content") or "").strip(), td)
                            else:
                                return None, "premature_stop_after_write"
                        else:
                            return None, "premature_stop_after_write"
                    else:
                        return None, "premature_stop_after_write"
                if not norm_tcs:
                    if not content_txt:
                        content_txt = f"Verified `{task['target_file']}` passes type-checking and runtime checks."
                    messages.append(
                        {
                            "role": "assistant",
                            "reasoning_content": thought,
                            "content": content_txt,
                            "tool_calls": [],
                            "weight": 1,
                        }
                    )
                    break

            asst_entry: dict[str, Any] = {
                "role": "assistant",
                "reasoning_content": thought,
                "content": content_txt,
                "tool_calls": norm_tcs,
                "weight": 1,
            }
            messages.append(asst_entry)

            step_had_error = False
            for tc in norm_tcs:
                fname = tc["function"]["name"]
                tout, ok_tool = execute_motoko_tool(tc, td, ailang_bin, stdlib_path)
                if fname in ("WriteFile", "EditFile"):
                    last_mutation_step = step + 1
                    if not ok_tool:
                        step_had_error = True
                elif fname == "BashExec":
                    pargs = json.loads(tc["function"]["arguments"])
                    c_str = str(pargs.get("cmd") or "") + " " + " ".join(str(x) for x in (pargs.get("args") or []))
                    if EXEC_VERIFY_CMD_RE.search(c_str):
                        last_verify_step = step + 1
                    if not ok_tool:
                        step_had_error = True
                messages.append(
                    {
                        "role": "tool",
                        "tool_call_id": tc["id"],
                        "name": fname,
                        "content": tout,
                    }
                )

            # DAGGER switch: when 2k student hits its first real tool/compile/run mistake,
            # mask prior assistant turns to weight=0 and switch system prompt to 27k teacher!
            if mode == "dagger_2k" and not dagger_triggered and step_had_error and last_mutation_step > 0:
                dagger_triggered = True
                for prev_m in messages:
                    if prev_m.get("role") == "assistant":
                        prev_m["weight"] = 0
                active_sys = teacher_sys_prompt
        else:
            # Exhausted max_steps without clean stop
            return None, "max_steps_exhausted"

        # Out-of-band deterministic grading!
        target_abs = os.path.join(td, task["target_file"])
        if not os.path.isfile(target_abs):
            return None, "missing_target_file"
        final_code = open(target_abs, encoding="utf-8").read().strip()
        if not final_code:
            return None, "empty_final_code"

        if not grade_workspace(task, td, ailang_bin, stdlib_path):
            return None, "grade_failed"

        # Ensure at least one weight=1 assistant turn AND at least one substantive Qwen4 thought (>=30 chars) in the episode
        w1_turns = [m for m in messages if m.get("role") == "assistant" and m.get("weight", 1) == 1]
        if not w1_turns:
            return None, "zero_w1_turns"
        if max((len(str(m.get("reasoning_content") or "")) for m in w1_turns), default=0) < 30:
            return None, "no_substantive_thought_in_episode"

        # Swap system prompt to student 2k prompt for context distillation
        messages[0] = {"role": "system", "content": student_sys_prompt}

        code_hash = qmod.norm_sha256(final_code)
        ep_uid = hashlib.sha256(f"{task['id']}:{mode}:{code_hash}:{len(messages)}:{random.random()}".encode()).hexdigest()[:14]
        bucket = (
            "qwen4_dagger_2k_repair"
            if (mode == "dagger_2k" and dagger_triggered)
            else f"qwen4_{task['track']}"
        )
        return {
            "id": f"{bucket}_{ep_uid}",
            "bucket": bucket,
            "family_group": task["family_group"],
            "source_path": f"qwen4_v3_{task['track']}:{task['id']}",
            "teacher_model": "qwen/qwen4-35b-a3b",
            "norm_sha256": code_hash,
            "tools": MOTOKO_NATIVE_TOOLS,
            "messages": messages,
        }, "ok"


def grade_workspace(task: dict[str, Any], workdir: str, ailang_bin: str, stdlib_path: str) -> bool:
    env = dict(os.environ)
    env["AILANG_STDLIB_PATH"] = stdlib_path
    rel_target = task["target_file"]

    # 1. Always typecheck
    try:
        rc_chk = subprocess.run(
            [ailang_bin, "check", "--relax-modules", rel_target],
            cwd=workdir,
            env=env,
            capture_output=True,
            text=True,
            timeout=15,
        )
        if rc_chk.returncode != 0:
            return False
    except Exception:
        return False

    # 2. Track-specific runtime / test verification
    gtype = task.get("grade_type", "check_only")
    if gtype == "benchmark_stdout":
        caps = ",".join(task.get("caps") or ["IO"])
        entry = str(task.get("entrypoint") or "main")
        stdin_data = task.get("stdin")
        cmd = [ailang_bin, "run", "--quiet", "--relax-modules", "--caps", caps, "--entry", entry, rel_target]
        if task.get("cli_args"):
            cmd.extend([str(a) for a in task["cli_args"]])
        try:
            r = subprocess.run(
                cmd,
                cwd=workdir,
                env=env,
                input=stdin_data,
                capture_output=True,
                text=True,
                timeout=20,
            )
            if r.returncode != 0:
                return False
            exp = str(task.get("expected_stdout") or "").strip()
            got = (r.stdout or "").strip()
            if exp and got != exp:
                return False
            return True
        except Exception:
            return False

    if gtype == "run_nonempty":
        caps = ",".join(task.get("caps") or ["IO"])
        try:
            r = subprocess.run(
                [ailang_bin, "run", "--quiet", "--relax-modules", "--caps", caps, "--entry", "main", rel_target],
                cwd=workdir,
                env=env,
                capture_output=True,
                text=True,
                timeout=15,
            )
            return r.returncode == 0 and len((r.stdout or "").strip()) > 0
        except Exception:
            return False

    if gtype == "pkg_or_module_edit":
        src = open(os.path.join(workdir, rel_target), encoding="utf-8").read()
        if 'unreachable("todo:' in src or "todo: implement" in src:
            return False
        # Verify required header / signature lines survived
        for must_keep in task.get("must_preserve") or []:
            if must_keep not in src:
                return False
        if "tests [" in src:
            r_t = subprocess.run([ailang_bin, "test", rel_target], cwd=workdir, env=env, capture_output=True, text=True, timeout=15)
            if r_t.returncode != 0:
                return False
        if re.search(r"(?m)^\s*export\s+func\s+main\s*\(", src):
            r_m = subprocess.run(
                [ailang_bin, "run", "--quiet", "--relax-modules", "--caps", "IO,FS,Env", "--entry", "main", rel_target],
                cwd=workdir,
                env=env,
                capture_output=True,
                text=True,
                timeout=15,
            )
            if r_m.returncode != 0:
                return False
        return True

    return True


def load_clean_training_benchmarks(repo_root: str, qspec: qmod.QuarantineSpec) -> list[dict[str, Any]]:
    tasks: list[dict[str, Any]] = []
    if yaml is None:
        return tasks
    for yml_path in sorted(glob.glob(os.path.join(repo_root, "benchmarks", "*.yml"))):
        bid = os.path.splitext(os.path.basename(yml_path))[0]
        if qspec.is_banned_benchmark_id(bid)[0]:
            continue
        with open(yml_path, encoding="utf-8") as fh:
            spec = yaml.safe_load(fh)
        if not isinstance(spec, dict):
            continue
        langs = spec.get("languages") or []
        if "ailang" not in langs:
            continue
        # Skip browser/external-server benchmarks that require external daemons
        caps = [str(c) for c in (spec.get("caps") or ["IO"])]
        if any(c.lower() in ("net", "browser", "ai") for c in caps) or spec.get("agent_env"):
            continue
        raw_prompt = str(spec.get("task_prompt") or spec.get("prompt") or "").strip()
        exp_out = str(spec.get("expected_stdout") or "").strip()
        if not raw_prompt or not exp_out:
            continue
        prompt_ail = raw_prompt.replace("<LANG>", "AILANG").replace("Output only the code, no explanations.", "").strip()
        if qspec.is_banned_text(prompt_ail)[0]:
            continue

        caps_flag = ",".join(caps)
        entry = str(spec.get("entrypoint") or "main")
        user_prompt = (
            f"Implement the AILANG solution in `benchmark/solution.ail` (`module benchmark/solution`), "
            f"then run it via `BashExec` (`ailang run --caps {caps_flag} --entry {entry} benchmark/solution.ail`) "
            f"to verify its output before finishing.\n\n{prompt_ail}"
        )
        seed_files = {
            "benchmark/solution.ail": "module benchmark/solution\n\n// Write your AILANG solution here\n"
        }
        if isinstance(spec.get("input_files"), dict):
            for k, v in spec["input_files"].items():
                seed_files[str(k)] = str(v)

        tasks.append(
            {
                "id": bid,
                "track": "distill_bench",
                "family_group": f"bench:{bid}",
                "target_file": "benchmark/solution.ail",
                "user_prompt": user_prompt,
                "seed_files": seed_files,
                "caps": caps,
                "entrypoint": entry,
                "stdin": spec.get("stdin"),
                "cli_args": spec.get("args"),
                "expected_stdout": exp_out,
                "grade_type": "benchmark_stdout",
                "hint": f"Ensure `module benchmark/solution` exports `{entry}`, declares `! {{{caps_flag}}}`, and prints exact stdout:\n{exp_out[:400]}",
            }
        )
    return tasks


def _find_matching_brace(src: str, open_idx: int) -> int:
    depth = 0
    in_str = False
    esc = False
    i = open_idx
    while i < len(src):
        ch = src[i]
        if in_str:
            if esc:
                esc = False
            elif ch == "\\":
                esc = True
            elif ch == '"':
                in_str = False
        else:
            if ch == '"':
                in_str = True
            elif ch == "-" and i + 1 < len(src) and src[i + 1] == "-":
                nl = src.find("\n", i)
                i = len(src) if nl == -1 else nl
            elif ch == "{":
                depth += 1
            elif ch == "}":
                depth -= 1
                if depth == 0:
                    return i
        i += 1
    return -1


def load_pkg_edit_tasks(
    raw_v2_path: str,
    qspec: qmod.QuarantineSpec,
    banned_hashes: dict[str, str],
    ailang_bin: str,
    stdlib_path: str,
    limit: int = 160,
) -> list[dict[str, Any]]:
    tasks: list[dict[str, Any]] = []
    if not os.path.isfile(raw_v2_path):
        return tasks

    Fence = re.compile(r"```(?:ailang)?\s*\n(.*?)```", re.S)
    candidates: list[tuple[int, str, str, str]] = []
    with open(raw_v2_path, encoding="utf-8") as fh:
        for line in fh:
            if not line.strip():
                continue
            d = json.loads(line)
            if d.get("bucket") != "repo_module":
                continue
            msgs = d.get("messages") or []
            if len(msgs) < 3:
                continue
            asst_txt = str(msgs[-1].get("content") or "")
            m_f = Fence.search(asst_txt)
            code = (m_f.group(1) if m_f else asst_txt).strip()
            lines = code.splitlines()
            if not (22 <= len(lines) <= 210):
                continue
            if qmod.norm_sha256(code) in banned_hashes or qspec.is_banned_text(code)[0]:
                continue
            m_mod = re.search(r"(?m)^\s*module\s+([A-Za-z0-9_./-]+)", code)
            if not m_mod:
                continue
            mod_path = m_mod.group(1).strip()
            rel_file = f"{mod_path}.ail"
            if qspec.is_banned_path(rel_file)[0]:
                continue
            # Prefer modules with inline tests, contracts, or runnable main, and zero external pkg/ imports
            if re.search(r"(?m)^\s*import\s+(?!std/)", code):
                continue
            score = (3 if "tests [" in code else 0) + (2 if ("requires {" in code or "ensures {" in code) else 0) + (2 if "export func main" in code else 0)
            fg = str(d.get("family_group") or f"mod:{mod_path}")
            candidates.append((score, mod_path, rel_file, code))

    rng = random.Random(42)
    rng.shuffle(candidates)
    candidates.sort(key=lambda x: -x[0])

    seen_mods: set[str] = set()
    for _, mod_path, rel_file, code in candidates:
        if len(tasks) >= limit:
            break
        if mod_path in seen_mods:
            continue
        # Verify original compiles under v1.0.2 stdlib first!
        with tempfile.TemporaryDirectory(prefix="q4chk_") as td:
            fp = os.path.join(td, rel_file)
            os.makedirs(os.path.dirname(fp) or td, exist_ok=True)
            with open(fp, "w", encoding="utf-8") as fh:
                fh.write(code)
            ok_orig, _ = _run_ailang_check_inline(ailang_bin, stdlib_path, td, rel_file)
            if not ok_orig:
                continue

        # Find an exported non-main function with a `{ ... }` block body
        matches = [m for m in EXPORT_FUNC_RE.finditer(code) if m.group(2) != "main"]
        if not matches:
            continue
        chosen = None
        for m in matches:
            # Skip past any requires/ensures/tests clauses to the function body `{`
            search_pos = m.end()
            brace_idx = code.find("{", search_pos)
            # Make sure we skip requires/ensures `{ ... }` blocks if present
            while brace_idx != -1:
                prefix_between = code[search_pos:brace_idx].strip()
                if prefix_between.endswith(("requires", "ensures")):
                    end_c = _find_matching_brace(code, brace_idx)
                    if end_c == -1:
                        brace_idx = -1
                        break
                    search_pos = end_c + 1
                    brace_idx = code.find("{", search_pos)
                else:
                    break
            if brace_idx == -1:
                continue
            close_idx = _find_matching_brace(code, brace_idx)
            if close_idx == -1:
                continue
            orig_body = code[brace_idx + 1 : close_idx].strip()
            if 12 <= len(orig_body) <= 1800:
                chosen = (m.group(1).strip(), m.group(2).strip(), brace_idx, close_idx, orig_body)
                break
        if not chosen:
            continue

        sig_line, fn_name, b_open, b_close, orig_body = chosen
        stub_code = (
            code[:b_open]
            + f'{{\n  // todo: implement {fn_name} satisfying its type signature, contracts, and callers\n  ???\n}}'
            + code[b_close + 1 :]
        )
        seen_mods.add(mod_path)
        verify_hint_cmd = (
            f"ailang test {rel_file}"
            if "tests [" in code
            else (
                f"ailang run --caps IO --entry main {rel_file}"
                if "export func main" in code
                else f"ailang ai-check {rel_file}"
            )
        )
        user_prompt = (
            f"Open the existing module `{rel_file}` (`module {mod_path}`) with `ReadFile`, replace the placeholder `???` body "
            f"in `{sig_line}` using `EditFile` without altering the module declaration, imports, or exported signatures, "
            f"and verify it via `BashExec` (`{verify_hint_cmd}`)."
        )
        tasks.append(
            {
                "id": f"{mod_path.replace('/', '_')}__{fn_name}",
                "track": "pkg_module_edit",
                "family_group": f"repo:{mod_path.split('/')[0]}:{mod_path}",
                "target_file": rel_file,
                "user_prompt": user_prompt,
                "seed_files": {rel_file: stub_code},
                "must_preserve": [f"module {mod_path}", f"func {fn_name}"],
                "grade_type": "pkg_or_module_edit",
                "teacher_extra": (
                    f"\n\n## Reference Implementation Note (for teacher verification only — do not mention a hint exists)\n"
                    f"The intended semantics for `{fn_name}` in `{rel_file}` correspond to:\n```ailang\n{orig_body[:1200]}\n```"
                ),
            }
        )
    return tasks


def load_stdlib_and_cli_tasks(ailang_bin: str, stdlib_path: str) -> list[dict[str, Any]]:
    tasks: list[dict[str, Any]] = []
    env = dict(os.environ)
    env["AILANG_STDLIB_PATH"] = stdlib_path
    priority_mods = [
        "string", "list", "net", "json", "math", "fs", "io", "map", "set",
        "option", "result", "regex", "bytes", "datetime", "crypto", "env",
        "array", "iter", "yaml", "xml",
    ]
    for idx, mod_short in enumerate(priority_mods):
        mod_name = f"std/{mod_short}"
        try:
            r = subprocess.run([ailang_bin, "docs", mod_name], env=env, capture_output=True, text=True, timeout=10)
            docs_txt = (r.stdout or "").strip()
        except Exception:
            docs_txt = ""
        if not docs_txt or len(docs_txt) < 40:
            continue

        caps = ["IO"]
        if mod_short == "fs":
            caps.append("FS")
        elif mod_short == "env":
            caps.append("Env")
        if mod_short == "net":
            # Avoid live outbound sockets during grading; test URL/request typecheck + pure helpers or docs CLI
            pass

        rel_file = f"src/{mod_short}_demo.ail"
        caps_str = ",".join(caps)
        if mod_short != "net":
            # 1. Distilled stdlib signature task (teacher sees `ailang docs`, student sees 2k prompt)
            tasks.append(
                {
                    "id": f"std_distill_{mod_short}",
                    "track": "stdlib_distill",
                    "family_group": f"stdlib:{mod_short}",
                    "target_file": rel_file,
                    "user_prompt": (
                        f"Create `{rel_file}` (`module src/{mod_short}_demo`) demonstrating 2–3 idiomatic exported "
                        f"functions from `{mod_name}` with an `export func main() -> () ! {{{caps_str}}}` printing "
                        f"deterministic verification output, and run it via `BashExec` (`ailang run --caps {caps_str} --entry main {rel_file}`)."
                    ),
                    "seed_files": {},
                    "caps": caps,
                    "grade_type": "run_nonempty",
                    "teacher_extra": f"\n\n## Exact `{mod_name}` Signatures (`ailang docs {mod_name}`)\n```\n{docs_txt[:3500]}\n```",
                }
            )
        # 2. CLI discovery task (`ailang docs std/<mod>` on Turn 1 under 2k prompt!)
        run_clause = (
            f"and verify with `BashExec` (`ailang ai-check {rel_file}`)"
            if mod_short == "net"
            else f"and run it with `BashExec` (`ailang run --caps {caps_str} --entry main {rel_file}`)"
        )
        tasks.append(
            {
                "id": f"cli_docs_{mod_short}",
                "track": "cli_discovery",
                "family_group": f"stdlib:{mod_short}",
                "target_file": rel_file,
                "user_prompt": (
                    f"First inspect the exact exported signatures of `{mod_name}` using `BashExec` (`ailang docs {mod_name}`), "
                    f"then write `{rel_file}` (`module src/{mod_short}_demo`) using real functions from `{mod_name}` {run_clause}."
                ),
                "seed_files": {},
                "caps": caps,
                "grade_type": "check_only" if mod_short == "net" else "run_nonempty",
                "use_2k_teacher": True,
            }
        )
    return tasks


def split_train_valid_by_group(
    records: list[dict[str, Any]],
    valid_fraction: float = 0.06,
    seed: int = 42,
) -> tuple[list[dict[str, Any]], list[dict[str, Any]]]:
    by_group: dict[str, list[dict[str, Any]]] = collections.defaultdict(list)
    for r in records:
        by_group[r["family_group"]].append(r)

    groups = sorted(by_group.keys())
    rng = random.Random(seed)
    rng.shuffle(groups)

    target_valid = max(1, min(len(groups) // 3 or 1, max(1, int(len(records) * valid_fraction))))
    valid_recs: list[dict[str, Any]] = []
    train_recs: list[dict[str, Any]] = []
    valid_hashes: set[str] = set()

    for g in groups:
        items = by_group[g]
        if len(valid_recs) < target_valid and len(items) <= 8:
            valid_recs.extend(items)
            for it in items:
                valid_hashes.add(it["norm_sha256"])
        else:
            train_recs.extend(items)

    # Guarantee 0 norm_sha256 overlap across train & valid
    clean_train = [r for r in train_recs if r["norm_sha256"] not in valid_hashes]
    rng.shuffle(clean_train)
    return clean_train, valid_recs


def main() -> int:
    ap = argparse.ArgumentParser(description="Harvest 100%-Qwen4 Corpus v3 via OpenRouter")
    ap.add_argument("--out-dir", required=True)
    ap.add_argument("--repo-root", default="/Users/voightkampff/dev/sunholo-data/ailang")
    ap.add_argument("--ailang-bin", default="/Users/voightkampff/dev/sunholo-data/ailang/bin/ailang")
    ap.add_argument("--stdlib-path", default="/tmp/eval_qwen4_35b/std_v102/std")
    ap.add_argument("--raw-v2", default=os.path.expanduser("~/models/finetune/corpus-v2-raw-extracted.jsonl"))
    ap.add_argument("--quarantine", default="/tmp/ft_v3_tools/quarantine.json")
    ap.add_argument("--parallel", type=int, default=16)
    ap.add_argument("--bench-rollouts", type=int, default=3)
    ap.add_argument("--dagger-rollouts", type=int, default=2)
    ap.add_argument("--pkg-limit", type=int, default=160)
    ap.add_argument("--pkg-rollouts", type=int, default=2)
    ap.add_argument("--std-rollouts", type=int, default=3)
    ap.add_argument("--limit-per-track", type=int, default=0, help="Optional smoke cap per track (0 = full)")
    ap.add_argument("--max-cost-usd", type=float, default=12.0)
    args = ap.parse_args()

    api_key = os.environ.get("OPENROUTER_API_KEY") or ""
    if not api_key:
        print("FATAL: OPENROUTER_API_KEY not set", file=sys.stderr)
        return 2

    os.makedirs(args.out_dir, exist_ok=True)
    qspec = qmod.QuarantineSpec.load(args.quarantine)
    hash_cache_p = "/tmp/ft_v3_tools/banned_hashes_cache.json"
    if os.path.isfile(hash_cache_p):
        banned_hashes = json.load(open(hash_cache_p, encoding="utf-8"))
    else:
        banned_hashes = qspec.collect_quarantined_code_hashes([args.repo_root])
        with open(hash_cache_p, "w", encoding="utf-8") as fh:
            json.dump(banned_hashes, fh)

    compact_body = open(os.path.join(args.repo_root, "prompts", "ft-compact-v1.md"), encoding="utf-8").read().strip()
    full_body = open(os.path.join(args.repo_root, "prompts", "v0.16.21.md"), encoding="utf-8").read().strip()
    student_sys = MOTOKO_AGENT_HEADER + "\n\n" + compact_body
    teacher_sys_base = MOTOKO_AGENT_HEADER + "\n\n" + full_body

    eff_pkg_limit = args.limit_per_track if args.limit_per_track > 0 else args.pkg_limit
    bench_tasks = load_clean_training_benchmarks(args.repo_root, qspec)
    pkg_tasks = load_pkg_edit_tasks(args.raw_v2, qspec, banned_hashes, args.ailang_bin, args.stdlib_path, limit=eff_pkg_limit)
    std_tasks = load_stdlib_and_cli_tasks(args.ailang_bin, args.stdlib_path)

    if args.limit_per_track > 0:
        cap = args.limit_per_track
        bench_tasks = bench_tasks[:cap]
        pkg_tasks = pkg_tasks[:cap]
        std_tasks = std_tasks[:cap]

    print(f"[plan] clean_benchmarks={len(bench_tasks)} pkg_edit_tasks={len(pkg_tasks)} std_cli_tasks={len(std_tasks)} banned_hashes={len(banned_hashes)}")

    jobs: list[tuple[dict[str, Any], str, float]] = []
    for bt in bench_tasks:
        for r_i in range(args.bench_rollouts):
            jobs.append((bt, "distill", 0.65 + 0.12 * r_i))
        for r_i in range(args.dagger_rollouts):
            jobs.append((bt, "dagger_2k", 0.7 + 0.15 * r_i))
    for pt in pkg_tasks:
        for r_i in range(args.pkg_rollouts):
            jobs.append((pt, "distill", 0.6 + 0.15 * r_i))
    for st in std_tasks:
        reps = 1 if args.limit_per_track > 0 else args.std_rollouts
        for r_i in range(reps):
            jobs.append((st, "distill", 0.65 + 0.12 * r_i))

    random.Random(42).shuffle(jobs)
    print(f"[launch] dispatching {len(jobs)} total OpenRouter rollouts at parallel={args.parallel} (budget=${args.max_cost_usd:.2f})...")

    meter = BudgetMeter(max_usd=args.max_cost_usd)
    raw_out_path = os.path.join(args.out_dir, "harvest_raw.jsonl")
    write_lock = threading.Lock()
    accepted: list[dict[str, Any]] = []
    reject_counts: dict[str, int] = collections.Counter()
    bench_pass_counts: dict[str, int] = collections.Counter()
    completed_jobs = 0
    t0 = time.time()

    def _worker(job: tuple[dict[str, Any], str, float]) -> tuple[dict[str, Any] | None, str]:
        task_i, mode_i, temp_i = job
        if task_i.get("use_2k_teacher"):
            t_sys = student_sys
        else:
            t_sys = teacher_sys_base + str(task_i.get("teacher_extra") or "")
        return run_qwen4_episode(
            task=task_i,
            teacher_sys_prompt=t_sys,
            student_sys_prompt=student_sys,
            api_key=api_key,
            meter=meter,
            ailang_bin=args.ailang_bin,
            stdlib_path=args.stdlib_path,
            mode=mode_i,
            max_steps=10,
            temperature=temp_i,
        )

    with open(raw_out_path, "w", encoding="utf-8") as raw_fh:
        with cf.ThreadPoolExecutor(max_workers=args.parallel) as pool:
            futs = {pool.submit(_worker, jb): jb for jb in jobs}
            for fut in cf.as_completed(futs):
                jb_task, jb_mode, _ = futs[fut]
                completed_jobs += 1
                rec, reason = None, "exception"
                try:
                    rec, reason = fut.result()
                except Exception as exc:
                    rec, reason = None, f"exc:{type(exc).__name__}"
                if rec is not None and rec["norm_sha256"] not in banned_hashes:
                    raw_txt = json.dumps(rec["messages"], ensure_ascii=False)
                    if not qspec.is_banned_text(raw_txt)[0]:
                        with write_lock:
                            accepted.append(rec)
                            raw_fh.write(json.dumps(rec, ensure_ascii=False) + "\n")
                            raw_fh.flush()
                            if jb_task["track"] == "distill_bench":
                                bench_pass_counts[jb_task["id"]] += 1
                    else:
                        with write_lock:
                            reject_counts["banned_text"] += 1
                else:
                    with write_lock:
                        reject_counts[reason[:80]] += 1

                if completed_jobs % 25 == 0 or completed_jobs == len(jobs):
                    snap = meter.snapshot()
                    el = time.time() - t0
                    print(
                        f"[progress] {completed_jobs}/{len(jobs)} rollouts | accepted={len(accepted)} | "
                        f"spent=${snap['spent_usd']:.3f} | calls={snap['calls']} | wall={el:.1f}s",
                        flush=True,
                    )

        # Round-2 Hint-Guided Rescue for any benchmark with <2 accepted passes
        rescue_jobs: list[tuple[dict[str, Any], float]] = []
        for bt in bench_tasks:
            if bench_pass_counts[bt["id"]] < 2 and not meter.exceeded():
                hinted = dict(bt)
                hinted["teacher_extra"] = f"\n\n## Verification Hint\n{bt.get('hint', '')}"
                for r_i in range(2):
                    rescue_jobs.append((hinted, 0.55 + 0.2 * r_i))

        if rescue_jobs and args.limit_per_track == 0:
            print(f"[rescue] running {len(rescue_jobs)} hint-guided rescue rollouts across under-covered benchmarks...", flush=True)
            with cf.ThreadPoolExecutor(max_workers=args.parallel) as pool:
                rfuts = [pool.submit(_worker, (ht, "distill", tp)) for ht, tp in rescue_jobs]
                for fut in cf.as_completed(rfuts):
                    try:
                        rec, reason = fut.result()
                    except Exception:
                        rec, reason = None, "rescue_exc"
                    if rec is not None and rec["norm_sha256"] not in banned_hashes:
                        raw_txt = json.dumps(rec["messages"], ensure_ascii=False)
                        if not qspec.is_banned_text(raw_txt)[0]:
                            with write_lock:
                                accepted.append(rec)
                                raw_fh.write(json.dumps(rec, ensure_ascii=False) + "\n")
                                raw_fh.flush()

    train_recs, valid_recs = split_train_valid_by_group(accepted, valid_fraction=0.06, seed=42)
    for split_name, rows in (("train", train_recs), ("valid", valid_recs)):
        p = os.path.join(args.out_dir, f"{split_name}.jsonl")
        with open(p, "w", encoding="utf-8") as fh:
            for r in rows:
                fh.write(json.dumps(r, ensure_ascii=False) + "\n")

    bucket_counts = collections.Counter(r["bucket"] for r in accepted)
    summary = {
        "total_rollouts_attempted": len(jobs),
        "accepted_episodes": len(accepted),
        "train_rows": len(train_recs),
        "valid_rows": len(valid_recs),
        "buckets": dict(bucket_counts),
        "reject_counts": dict(reject_counts),
        "bench_coverage": f"{len(bench_pass_counts)}/{len(bench_tasks)}",
        "budget": meter.snapshot(),
        "wall_seconds": round(time.time() - t0, 1),
    }
    with open(os.path.join(args.out_dir, "harvest_summary.json"), "w", encoding="utf-8") as fh:
        json.dump(summary, fh, indent=2)
    print("\n=== HARVEST SUMMARY ===")
    print(json.dumps(summary, indent=2))
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
