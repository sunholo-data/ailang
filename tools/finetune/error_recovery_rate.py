#!/usr/bin/env python3
"""Per-error-code recovery rate analyzer for Symbiosis Mission Clause 3.

Measures how often a model's next `.ail` edit + verification attempt fixes an
AILANG error code it was shown, without survivorship bias (failing and
abandoned episodes are included alongside passing episodes).

Grounded in `design_docs/planned/v1_1_0/m-symbiosis-error-recovery-rate.md`
and the full 14-prefix error-code taxonomy in `internal/errors/codes.go`.

Zero external dependencies (Python 3 stdlib only). Read-only over transcripts;
never writes transcript text to any training mix (sealed held-out guardrail).
"""
import argparse
import glob
import json
import math
import os
import re
import shlex
import sys
from collections import Counter
from dataclasses import dataclass, field
from typing import Dict, Iterable, List, Optional, Sequence, Tuple


def strip_meta(text: str) -> str:
    text = re.sub(r"<system-reminder>.*?</system-reminder>", "", text, flags=re.S)
    text = re.sub(r"<(command|local-command)[^>]*>.*?</\1[^>]*>", "", text, flags=re.S)
    return text.strip()


def _strip_microrag_tail(text: str) -> str:
    """Remove trailing auto-injected micro-RAG context blocks from tool outputs."""
    if not text:
        return ""
    return re.sub(
        r"\n+\[(?:μRAG|microrag)[^\n\]]*\]:.*$",
        "",
        text,
        flags=re.S | re.I,
    ).strip()


def relpath(p: Optional[str], cwd: Optional[str]) -> Optional[str]:
    if not p:
        return p
    m = re.search(r"/(benchmark/[^\s\"']+)$", p)
    if m:
        return m.group(1)
    if cwd and p.startswith(cwd.rstrip("/") + "/"):
        return p[len(cwd.rstrip("/")) + 1:]
    return p


def is_ail(p: object) -> bool:
    return isinstance(p, str) and p.endswith(".ail")


def _map_world_mcp_tool(
    name: Optional[str],
    inp: Optional[dict],
    cwd: Optional[str] = None,
) -> Optional[Tuple[str, dict]]:
    """Map World MCP tools (`mcp__world__*`, `mcp__ailang-world_world__*`, `ailang-*`, or AGY `call_mcp_tool`)."""
    if not name:
        return None
    a = inp if isinstance(inp, dict) else {}

    # Unwrap AGY lazy MCP dispatcher: call_mcp_tool({ServerName, ToolName, Arguments})
    if name in ("call_mcp_tool", "mcp_call"):
        inner_tool = a.get("ToolName") or a.get("tool_name") or a.get("tool")
        inner_args = a.get("Arguments") if isinstance(a.get("Arguments"), dict) else (
            a.get("arguments") if isinstance(a.get("arguments"), dict) else {}
        )
        if isinstance(inner_tool, str) and inner_tool.strip():
            return _map_world_mcp_tool(inner_tool.strip(), inner_args, cwd)
        return None

    stripped = name.strip()
    m_mcp = re.match(r"^mcp__[^_].*?__([A-Za-z0-9_.-]+)$", stripped)
    if m_mcp:
        stripped = m_mcp.group(1)
    elif stripped.startswith("world_") or stripped.startswith("world/"):
        stripped = stripped[6:]
    elif stripped.startswith("ailang-world_world:"):
        stripped = stripped.split(":", 1)[1]

    base = stripped.replace("_", "-").lower()
    if base == "ailang-read":
        out_a = {"path": relpath(a.get("path"), cwd)}
        if a.get("offset"):
            out_a["offset"] = a["offset"]
        if a.get("limit"):
            out_a["limit"] = a["limit"]
        return "read", out_a
    if base == "ailang-write":
        return "write", {"path": relpath(a.get("path"), cwd), "content": a.get("content", "")}
    if base == "ailang-edit":
        old = a.get("old_text") if "old_text" in a else (a.get("oldText") or a.get("old_string") or "")
        new = a.get("new_text") if "new_text" in a else (a.get("newText") or a.get("new_string") or "")
        return "edit", {
            "path": relpath(a.get("path"), cwd),
            "edits": [{"oldText": str(old or ""), "newText": str(new or "")}],
        }
    if base in ("ailang-check", "ailang-verify"):
        p = relpath(a.get("path", ""), cwd) or ""
        verb = "verify" if base == "ailang-verify" else "check"
        return "ailang_check", {"path": p, "command": f"ailang {verb} {p}".strip()}
    if base == "ailang-run":
        p = relpath(a.get("path", ""), cwd) or ""
        return "ailang_run", {"path": p, "command": f"ailang run {p}".strip()}
    if base == "ailang-cli":
        op = str(a.get("op") or "").strip()
        target = relpath(a.get("path") or a.get("package") or "", cwd) or ""
        raw_args = a.get("args")
        extra = " ".join(str(x) for x in raw_args if x is not None) if isinstance(raw_args, list) else ""
        cmd = " ".join(x for x in ("ailang", op, extra, target) if x).strip()
        return "bash", {"command": cmd}
    if base == "workspace-exec":
        cmd_id = str(a.get("command") or "").strip()
        raw_args = a.get("args")
        extra = " ".join(str(x) for x in raw_args if x is not None) if isinstance(raw_args, list) else ""
        return "bash", {"command": f"workspace-exec {cmd_id} {extra}".strip()}
    if base in (
        "ailang-delete",
        "builtins-search",
        "examples-search",
        "episode-summary",
        "workspace-list",
        "workspace-search",
        "workspace-checkpoint",
        "workspace-checkpoint-diff",
        "workspace-restore",
        "workspace-read-image",
    ):
        return "read", {"path": relpath(a.get("path"), cwd)}
    return None


def map_claude(name: Optional[str], inp: dict, cwd: Optional[str]):
    world_mp = _map_world_mcp_tool(name, inp, cwd)
    if world_mp is not None:
        return world_mp
    if name == "Bash":
        return "bash", {"command": inp.get("command", "")}
    if name == "Read":
        a = {"path": relpath(inp.get("file_path"), cwd)}
        if inp.get("offset"):
            a["offset"] = inp["offset"]
        if inp.get("limit"):
            a["limit"] = inp["limit"]
        return "read", a
    if name == "Write":
        return "write", {"path": relpath(inp.get("file_path"), cwd), "content": inp.get("content", "")}
    if name == "Edit":
        return "edit", {"path": relpath(inp.get("file_path"), cwd),
                        "edits": [{"oldText": inp.get("old_string", ""), "newText": inp.get("new_string", "")}]}
    if name == "MultiEdit":
        return "edit", {"path": relpath(inp.get("file_path"), cwd),
                        "edits": [{"oldText": e.get("old_string", ""), "newText": e.get("new_string", "")}
                                  for e in inp.get("edits", [])]}
    if name == "Grep":
        return "bash", {"command": f"grep -rn {shlex.quote(inp.get('pattern', ''))} {shlex.quote(inp.get('path') or '.')}"}
    if name == "Glob":
        return "bash", {"command": f"find {shlex.quote(inp.get('path') or '.')} -path {shlex.quote('*' + inp.get('pattern', ''))}"}
    return None


def map_pi(name: Optional[str], a: Optional[dict]):
    a = a or {}
    world_mp = _map_world_mcp_tool(name, a, None)
    if world_mp is not None:
        return world_mp
    if name in ("bash", "read", "write"):
        return name, a
    if name == "edit":
        edits = a.get("edits")
        if not edits and ("oldText" in a or "newText" in a or "old_text" in a or "new_text" in a):
            edits = [{"oldText": a.get("oldText") or a.get("old_text", ""),
                      "newText": a.get("newText") or a.get("new_text", "")}]
        return "edit", {"path": a.get("path"), "edits": edits or []}
    if name in ("ailang_read", "world_ailang-read"):
        return "read", {"path": a.get("path")}
    if name in ("ailang_write", "world_ailang-write"):
        return "write", {"path": a.get("path"), "content": a.get("content", "")}
    if name in ("ailang_edit", "world_ailang-edit"):
        return "edit", {"path": a.get("path"), "edits": [{"oldText": a.get("old_text", ""), "newText": a.get("new_text", "")}]}
    if name in ("ailang_check", "world_ailang-check", "ailang_verify", "world_ailang-verify"):
        return "ailang_check", {"path": a.get("path"), "command": f"ailang check {a.get('path', '')}".strip()}
    if name in ("ailang_run", "world_ailang-run"):
        return "ailang_run", {"path": a.get("path"), "command": f"ailang run {a.get('path', '')}".strip()}
    if name == "ailang_cli":
        op = str(a.get("op") or "").strip()
        target = a.get("path") or a.get("package") or ""
        return "bash", {"command": f"ailang {op} {target}".strip()}
    return None


def map_motoko(name: Optional[str], a: Optional[dict]):
    a = a or {}
    world_mp = _map_world_mcp_tool(name, a, None)
    if world_mp is not None:
        return world_mp
    if name in ("BashExec", "Bash", "Exec"):
        raw_cmd = a.get("cmd") or a.get("command") or ""
        raw_args = a.get("args")
        if isinstance(raw_args, (list, tuple)) and raw_args:
            cmd_str = " ".join([str(raw_cmd)] + [str(x) for x in raw_args if x is not None]).strip()
        elif isinstance(raw_args, str) and raw_args.strip():
            cmd_str = f"{raw_cmd} {raw_args.strip()}".strip()
        else:
            cmd_str = str(raw_cmd)
        return "bash", {"command": cmd_str}
    if name in ("ReadFile", "Read", "ailang_read", "world_ailang-read"):
        return "read", {"path": relpath(a.get("path"), None)}
    if name in ("WriteFile", "Write", "CreateFile", "ailang_write", "world_ailang-write"):
        return "write", {"path": relpath(a.get("path"), None), "content": a.get("content", "")}
    if name in ("EditFile", "Edit", "StrReplace", "ReplaceInFile"):
        raw_edits = a.get("edits")
        norm_edits = []
        if isinstance(raw_edits, list) and raw_edits:
            for e in raw_edits:
                if isinstance(e, dict):
                    norm_edits.append({
                        "oldText": e.get("old") or e.get("old_string") or e.get("oldText") or e.get("search", ""),
                        "newText": e.get("new") or e.get("new_string") or e.get("newText") or e.get("replace", ""),
                    })
        if not norm_edits:
            old = a.get("old") or a.get("old_string") or a.get("oldText") or a.get("search", "")
            new = a.get("new") or a.get("new_string") or a.get("newText") or a.get("replace", "")
            norm_edits = [{"oldText": old, "newText": new}]
        return "edit", {"path": relpath(a.get("path"), None), "edits": norm_edits}
    if name == "EditDecl":
        return "edit", {
            "path": relpath(a.get("path"), None),
            "edits": [{"oldText": f"decl:{a.get('decl', '')}", "newText": a.get("new_body", "")}],
        }
    if name in ("ailang_edit", "world_ailang-edit"):
        return "edit", {"path": relpath(a.get("path"), None),
                        "edits": [{"oldText": a.get("old_text", ""), "newText": a.get("new_text", "")}]}
    if name in ("ListDir", "Ls"):
        return "bash", {"command": f"ls {relpath(a.get('path') or '.', None)}"}
    if name in ("ailang_check", "world_ailang-check", "ailang_verify", "world_ailang-verify"):
        p = relpath(a.get("path", ""), None) or ""
        return "ailang_check", {"path": p, "command": f"ailang check {p}".strip()}
    if name in ("ailang_run", "world_ailang-run"):
        p = relpath(a.get("path", ""), None) or ""
        return "ailang_run", {"path": p, "command": f"ailang run {p}".strip()}
    if name == "ailang_cli":
        op = str(a.get("op") or "").strip()
        target = relpath(a.get("path") or a.get("package") or "", None) or ""
        return "bash", {"command": f"ailang {op} {target}".strip()}
    if name in ("docs_search", "builtins_search", "examples_search", "microrag_search", "ReadInterface"):
        return "read", {"path": None}
    if name:
        low = name.lower()
        if "ailang" in low and ("check" in low or "verify" in low or "test" in low):
            p = relpath(a.get("path", ""), None) or ""
            return "ailang_check", {"path": p, "command": f"{name} {p}".strip()}
        return "ext_other", {"raw_tool": name, "path": relpath(a.get("path"), None)}
    return None


def parse_claude(path: str) -> List[tuple]:
    steps, cwd = [], None
    with open(path, errors="replace") as fh:
        for line in fh:
            try:
                d = json.loads(line)
            except ValueError:
                continue
            if not isinstance(d, dict) or d.get("isSidechain") or d.get("type") not in ("user", "assistant"):
                continue
            cwd = d.get("cwd") or cwd
            m = d.get("message") or {}
            c = m.get("content")
            if d["type"] == "user":
                if isinstance(c, str):
                    t = strip_meta(c)
                    if t and not t.startswith("Caveat:"):
                        steps.append(("user", t))
                    continue
                for b in c or []:
                    if not isinstance(b, dict):
                        continue
                    if b.get("type") == "tool_result":
                        out = b.get("content")
                        if isinstance(out, list):
                            out = "\n".join(x.get("text", "") for x in out if isinstance(x, dict))
                        steps.append(("tool", b.get("tool_use_id"), str(out or ""), bool(b.get("is_error"))))
                    elif b.get("type") == "text":
                        t = strip_meta(b.get("text", ""))
                        if t:
                            steps.append(("user", t))
            else:
                text, calls = [], []
                for b in c or []:
                    if not isinstance(b, dict):
                        continue
                    if b.get("type") == "text":
                        text.append(b.get("text", ""))
                    elif b.get("type") == "tool_use":
                        mp = map_claude(b.get("name"), b.get("input") or {}, cwd)
                        calls.append(None if mp is None else {"id": b.get("id"), "name": mp[0], "args": mp[1]})
                if text or calls:
                    steps.append(("assistant", "\n".join(text).strip(), calls))
    return steps


def parse_pi(path: str) -> List[tuple]:
    steps = []
    with open(path, errors="replace") as fh:
        for line in fh:
            try:
                d = json.loads(line)
            except ValueError:
                continue
            if not isinstance(d, dict):
                continue
            m = d.get("message") or {}
            role, c = m.get("role"), m.get("content")
            if role == "user":
                t = c if isinstance(c, str) else "\n".join(x.get("text", "") for x in c or [] if isinstance(x, dict) and x.get("type") == "text")
                t = strip_meta(t)
                if t:
                    steps.append(("user", t))
            elif role == "assistant":
                text, calls = [], []
                for b in c or []:
                    if not isinstance(b, dict):
                        continue
                    if b.get("type") == "text":
                        text.append(b.get("text", ""))
                    elif b.get("type") == "toolCall":
                        mp = map_pi(b.get("name"), b.get("arguments"))
                        calls.append(None if mp is None else {"id": b.get("id"), "name": mp[0], "args": mp[1]})
                if text or calls:
                    steps.append(("assistant", "\n".join(text).strip(), calls))
            elif role == "toolResult":
                out = "\n".join(x.get("text", "") for x in c or [] if isinstance(x, dict))
                steps.append(("tool", m.get("toolCallId"), out, bool(m.get("isError"))))
    return steps


# Full 14-prefix error-code taxonomy from internal/errors/codes.go.
PREFIX_TO_PHASE: Dict[str, str] = {
    "TST": "typecheck",
    "PAR": "parser",
    "MOD": "module",
    "EXT": "elaborate",
    "BC": "bytecode",
    "CTR": "runtime",
    "LDR": "loader",
    "IMP": "import",
    "DSG": "desugar",
    "TC": "typecheck",
    "ELB": "elaborate",
    "LNK": "link",
    "EVA": "eval",
    "RT": "runtime",
}

CODE_PREFIXES = tuple(PREFIX_TO_PHASE.keys())
CODE_RE = re.compile(
    r"\b(?:TST|PAR|MOD|EXT|BC|CTR|LDR|IMP|DSG|TC|ELB|LNK|EVA|RT)\d{3}\b"
)
ERRTXT_RE = re.compile(
    r"\bError\b|\berror:|"
    r"\b(?:TST|PAR|MOD|EXT|BC|CTR|LDR|IMP|DSG|TC|ELB|LNK|EVA|RT)\d{3}\b"
)
VERIFY_RE = re.compile(
    r"(^|[;&|(\s])(?:[^\s;&|()\"']*/)?ailang\s+"
    r"(?:check|run|test|verify|ai-check|iface|pkg\s+(?:checkpoint|quality|check))\b"
)

EDIT_TOOL_NAMES = frozenset({
    "WriteFile", "EditFile", "EditDecl", "Write", "Edit", "CreateFile",
    "StrReplace", "ReplaceInFile", "MultiEdit",
    "write", "edit", "ailang_write", "ailang_edit",
    "ailang-write", "ailang-edit",
    "world_ailang-write", "world_ailang-edit",
    "mcp__world__ailang-write", "mcp__world__ailang-edit",
    "mcp__ailang-world_world__ailang-write", "mcp__ailang-world_world__ailang-edit",
})

WORLD_VERIFY_TOOL_NAMES = frozenset({
    "ailang_check", "ailang-check", "world_ailang-check",
    "mcp__world__ailang-check", "mcp__ailang-world_world__ailang-check",
    "ailang_verify", "ailang-verify", "world_ailang-verify",
    "mcp__world__ailang-verify", "mcp__ailang-world_world__ailang-verify",
    "ailang_run", "ailang-run", "world_ailang-run",
    "mcp__world__ailang-run", "mcp__ailang-world_world__ailang-run",
})

WILSON_Z_95 = 1.959963984540054
MAX_EXCERPT_CHARS = 400
DEFAULT_MAX_EXCERPTS = 3


def phase_for_code(code: str) -> str:
    """Return the compiler phase for an AILANG error code (or 'fallback' for UNCODED)."""
    if code == "UNCODED":
        return "fallback"
    m = re.match(r"^([A-Z]+)\d{3}$", code)
    if not m:
        return "unknown"
    return PREFIX_TO_PHASE.get(m.group(1), "unknown")


def scrub_home(text: str) -> str:
    """Scrub user home directory paths from anonymized excerpts."""
    if not text:
        return ""
    home = os.path.expanduser("~")
    if home and home != "~":
        text = text.replace(home, "$HOME")
    text = re.sub(r"/Users/[^/\s\"']+", "$HOME", text)
    text = re.sub(r"/home/[^/\s\"']+", "$HOME", text)
    return text


def clip_text(text: str, limit: int = MAX_EXCERPT_CHARS) -> str:
    text = scrub_home(text or "").strip()
    if len(text) <= limit:
        return text
    head = limit * 6 // 10
    tail = limit - head - 5
    return text[:head] + " ... " + text[-tail:]


def normalize_uncoded_line(output: str) -> str:
    """Extract and normalize the first error-bearing line of an UNCODED failure."""
    raw_lines = [ln.strip() for ln in (output or "").splitlines() if ln.strip()]
    # Skip generic motoko inline check header when an actual diagnostic line follows.
    lines = [
        ln for ln in raw_lines
        if not (len(raw_lines) > 1 and re.match(r"^\[?ailang check:\s*FAILED\b.*:\s*$", ln, flags=re.I))
    ] or raw_lines
    picked = ""
    for ln in lines:
        if re.search(r"\bError\b|\berror:", ln):
            picked = ln
            break
    if not picked and lines:
        picked = lines[0]
    if not picked:
        return "<empty error output>"
    picked = scrub_home(picked)
    # Normalize file paths with line/col numbers (e.g. foo/bar.ail:12:5 -> <file>:<loc>)
    picked = re.sub(r"[^\s:\"'()]+\.ail:\d+(?::\d+)?", "<file>:<loc>", picked)
    picked = re.sub(r"line \d+(?:,?\s*col(?:umn)? \d+)?", "line <N>", picked, flags=re.I)
    picked = re.sub(r"\s+", " ", picked).strip()
    return picked[:120]


def _classify_model_token(s: str) -> Optional[str]:
    """Match known AILANG trained releases, pilot rounds, or Claude tiers (obeying D-FT-23)."""
    if not s:
        return None

    # 1. Published Ollama Hub / Hugging Face tags: marked/ailang-* or sunholo/ailang-*
    # Examples:
    #   ollama/marked/ailang-gemma-4-12b:v1.1.0   -> ailang-12b-v1.1.0
    #   ollama/marked/ailang-gemma-4-12b:v1.0.0   -> ailang-12b-v1.0.0
    #   ollama/marked/ailang-gemma-4-12b:latest   -> ailang-12b-v1.1.0 (frozen latest = v1.1.0)
    #   ollama/marked/ailang-gemma-4-12b:nvfp4    -> ailang-12b-v1.1.0-nvfp4
    #   marked/ailang-gemma-4-12b:v1.1.0-nvfp4    -> ailang-12b-v1.1.0-nvfp4
    #   pi:marked/ailang-gemma-4-12b              -> ailang-12b-v1.1.0
    #   Sunholo/ailang-gemma-4-12b-mlx-4bit       -> ailang-12b-v1.1.0-mlx-4bit
    m_pub = re.search(r"(?:marked|sunholo)/ailang-([a-z0-9._-]+)(?::([a-z0-9._-]+))?", s)
    if m_pub:
        slug, tag = m_pub.group(1), (m_pub.group(2) or "").strip()
        m_size = re.search(r"(\d+b(?:-a\d+b)?)", slug)
        size = m_size.group(1) if m_size else "12b"
        m_ver = re.match(r"^(v\d+\.\d+(?:\.\d+)?)(?:-(.+))?$", tag)
        if m_ver:
            ver, variant = m_ver.group(1), m_ver.group(2)
            if variant:
                variant = re.sub(r"gemma[-_]?\d*[-_]?", "", variant).strip("-_")
            return f"ailang-{size}-{ver}-{variant}" if variant else f"ailang-{size}-{ver}"
        if tag == "nvfp4":
            return f"ailang-{size}-v1.1.0-nvfp4"
        if tag in ("", "latest", "mxfp8"):
            if slug.endswith("-mlx-4bit"):
                return f"ailang-{size}-v1.1.0-mlx-4bit"
            if slug.endswith("-nvfp4"):
                return f"ailang-{size}-v1.1.0-nvfp4"
            return f"ailang-{size}-v1.1.0"
        clean_tag = re.sub(r"gemma[-_]?\d*[-_]?", "", tag).strip("-_") or "v1.1.0"
        return f"ailang-{size}-{clean_tag}"

    # 2. Already-canonical ailang-<size>-vX.Y.Z[-variant]
    m_can = re.search(r"\bailang-(\d+b(?:-a\d+b)?)-(v\d+\.\d+(?:\.\d+)?(?:-[a-z0-9._-]+)?)", s)
    if m_can:
        return f"ailang-{m_can.group(1)}-{m_can.group(2)}"

    # 3. Internal pilot / round identifiers (g2d = v1.1.0, g2c = v1.0.0, g2e = Round 9 candidate)
    if any(k in s for k in ("p5g2d", "g2d")):
        if "nvfp4" in s:
            return "ailang-12b-v1.1.0-nvfp4"
        return "ailang-12b-v1.1.0"
    if any(k in s for k in ("p5g2c", "g2c")):
        if "nvfp4" in s:
            return "ailang-12b-v1.0.0-nvfp4"
        return "ailang-12b-v1.0.0"
    if any(k in s for k in ("p5g2e", "g2e")):
        if "nvfp4" in s:
            return "ailang-12b-g2e-nvfp4"
        return "ailang-12b-g2e"
    m_pilot = re.search(r"(?:\bp5(g[12][ab])\b|\b(g[12]b)\b|ailang-(ft\d+)\b)", s)
    if m_pilot:
        tag = m_pilot.group(1) or m_pilot.group(2) or m_pilot.group(3)
        return f"ailang-12b-{tag}"

    # 4. Claude tiers
    if "opus" in s:
        return "claude-opus"
    if "sonnet" in s:
        return "claude-sonnet"
    if "haiku" in s:
        return "claude-haiku"

    return None


def normalize_stratum(raw_model: Optional[str], path: str = "") -> str:
    """Normalize model identifier into a clean display stratum (obeying D-FT-23)."""
    by_model = _classify_model_token((raw_model or "").strip().lower())
    if by_model:
        return by_model
    by_path = _classify_model_token((path or "").strip().lower())
    if by_path:
        return by_path
    if raw_model and raw_model.strip():
        cleaned = raw_model.strip().lower()
        # D-FT-23: never emit "gemma" in display stratum names.
        if "gemma" in cleaned:
            m_sz = re.search(r"(\d+b)", cleaned)
            if m_sz:
                return f"base-{m_sz.group(1)}-untrained"
            return "base-untrained"
        return cleaned
    return "unknown"


def wilson_ci(successes: int, n: int, z: float = WILSON_Z_95) -> Tuple[float, float]:
    """Compute Wilson score confidence interval (default 95%) clamped to [0, 1]."""
    if n <= 0:
        return (0.0, 0.0)
    p = successes / n
    z2 = z * z
    denom = 1.0 + z2 / n
    center = (p + z2 / (2.0 * n)) / denom
    half = (z * math.sqrt((p * (1.0 - p) + z2 / (4.0 * n)) / n)) / denom
    return (max(0.0, center - half), min(1.0, center + half))


def is_policy_refusal(output: str, meta: Optional[dict] = None) -> bool:
    """Return True when a tool result represents a sandbox/policy denial rather than execution."""
    if meta and (meta.get("denied_by_policy") or meta.get("refused")):
        return True
    stripped = (output or "").strip()
    if stripped.startswith("{"):
        try:
            d = json.loads(stripped)
            if isinstance(d, dict) and (d.get("denied_by_policy") or d.get("refused")):
                return True
        except ValueError:
            pass
    return False


def is_write_or_edit_refusal(output: str, meta: Optional[dict] = None) -> bool:
    """Return True when a WriteFile/EditFile/EditDecl call was refused or failed to apply.

    In motoko `ollama_12b` (`motoko-ext-ailang-tools`), `WriteFile` refuses unread
    overwrites (`WriteFile refused: <path> already exists and has not been read yet...`)
    and `EditFile` refuses drifted `old` substrings (`EditFile: `old` matched 0 occurrences`).
    These refusals do not modify disk and do not run `ailang check`; they must never be
    counted as verification events (even if embedded existing file contents mention error codes).
    """
    if is_policy_refusal(output, meta):
        return True
    text = (output or "").strip()
    if not text:
        return False
    if re.match(
        r"^(?:Error:\s*)?(?:WriteFile|EditFile|EditDecl|CreateFile|ailang_write|ailang_edit|write|edit)\s+"
        r"(?:refused|denied|blocked)\b",
        text,
        flags=re.I,
    ):
        return True
    if "already exists and has not been read yet" in text:
        return True
    if re.search(r"EditFile:\s*`?old`?\s+matched\s+(?:0\s+occurrences|\d+\s+places)", text, flags=re.I):
        return True
    if re.search(
        r"\b(?:no-op edit|oldText\s*===\s*newText|old_string not found|old_text not found|does not contain old_text|exact match not found)\b",
        text,
        flags=re.I,
    ):
        return True
    if (
        meta
        and meta.get("acp_status") == "failed"
        and "ailang check:" not in text
        and not meta.get("typecheck")
    ):
        return True
    if (
        re.search(r"\b(?:Operation not permitted|Permission denied|Read-only file system)\b", text, flags=re.I)
        and "ailang check:" not in text
        and not (meta and meta.get("typecheck"))
    ):
        return True
    return False


def extract_inline_edit_check(output: str, meta: Optional[dict] = None) -> Optional[str]:
    """Extract motoko `ext_tool` / pi `eval-ailang-12b` inline `ailang check` verdict from a write/edit result.

    Returns None when the write/edit result carries no inline type-check verdict (e.g. plain Claude/pi Write),
    'ailang check: OK' on a clean type-check pass, or the diagnostic text on a type-check failure.
    """
    if is_write_or_edit_refusal(output, meta):
        return None

    tc_meta = (meta or {}).get("typecheck")
    if isinstance(tc_meta, str) and tc_meta.strip():
        cleaned = _strip_microrag_tail(tc_meta.strip())
        if re.search(r"\[?ailang check:\s*(?:OK\b|✓|No errors found\b)", cleaned, flags=re.I) or re.match(
            r"^(?:OK\b|✓)", cleaned
        ):
            return "ailang check: OK"
        return cleaned

    text = output or ""
    m = re.search(r"(?:^|\n)\s*\[?ailang check:\s*([^\n]*)(.*)", text, flags=re.S)
    if not m:
        return None
    first_line = m.group(1).strip().rstrip("]")
    rest = _strip_microrag_tail(m.group(2) or "")
    if re.match(r"^(?:OK\b|✓|No errors found\b)", first_line, flags=re.I):
        return "ailang check: OK"
    if rest:
        return f"ailang check: {first_line}\n{rest}".strip()
    return f"ailang check: {first_line}".strip()


def _unpack_verification_evidence(ev: dict, parts: List[str], is_error: bool) -> Tuple[List[str], bool, Optional[bool]]:
    """Unpack `ailang.verification-evidence/v1` JSON emitted by `ailang verify` / World `ailang-verify`."""
    outcome = str(ev.get("outcome") or "").strip().lower()
    ce = ev.get("counterexample") if isinstance(ev.get("counterexample"), int) else 0
    z3_errs = ev.get("errors") if isinstance(ev.get("errors"), int) else 0
    comp_errs = ev.get("compile_errors") if isinstance(ev.get("compile_errors"), list) else []

    if comp_errs:
        out_parts = [str(item).strip() for item in comp_errs if str(item).strip()]
        return out_parts or parts, True, False

    if ce > 0 or outcome == "counterexample":
        ce_parts: List[str] = []
        for r in ev.get("results") or []:
            if isinstance(r, dict) and str(r.get("status") or "").lower() == "counterexample":
                fn = str(r.get("function") or "<fn>").strip()
                reason = str(r.get("reason") or "contract refuted by Z3").strip()
                ce_parts.append(f"Error: contract counterexample in {fn}: {reason}")
        if not ce_parts:
            ce_parts.append("Error: contract counterexample in module")
        return ce_parts, True, False

    if z3_errs > 0 or outcome in ("error", "not_run") or is_error:
        err_parts: List[str] = []
        for r in ev.get("results") or []:
            if isinstance(r, dict) and str(r.get("status") or "").lower() == "error":
                fn = str(r.get("function") or "<fn>").strip()
                reason = str(r.get("reason") or "verification error").strip()
                err_parts.append(f"Error: verification error in {fn}: {reason}")
        return (err_parts or parts or ["Error: verification failed"]), True, False

    return ["ailang verify: OK"], False, True


def _unpack_structured_check_output(output: str, is_error: bool, meta: Optional[dict] = None) -> Tuple[str, bool, Optional[bool]]:
    """Unpack JSON envelopes returned by Motoko `ailang_check` or World MCP `ailang-check`/`ailang-verify`/`ailang-cli`."""
    text = _strip_microrag_tail(output or "")
    ok_flag: Optional[bool] = (meta or {}).get("ok") if isinstance((meta or {}).get("ok"), bool) else None
    diag_list = (meta or {}).get("diagnostics") if isinstance((meta or {}).get("diagnostics"), list) else None

    stripped = text.strip()
    if stripped.startswith("{"):
        try:
            d = json.loads(stripped)
        except ValueError:
            d = None
        if isinstance(d, dict):
            is_world_envelope = isinstance(d.get("world"), dict)

            # In World MCP responses (`{"ok": true, "passed": false, "errors": [...]}`),
            # `ok` is the broker transport/effect verdict while `passed` is the compiler verdict.
            if isinstance(d.get("passed"), bool):
                ok_flag = d["passed"]
                if d["passed"] is False:
                    is_error = True
            elif is_world_envelope:
                if d.get("ok") is False:
                    ok_flag = False
                    is_error = True
            elif isinstance(d.get("ok"), bool):
                ok_flag = d["ok"]

            if isinstance(d.get("error_count"), int) and d["error_count"] > 0:
                is_error = True
                ok_flag = False
            if d.get("timed_out") is True:
                is_error = True
                ok_flag = False
            if isinstance(d.get("exit_code"), int) and d["exit_code"] != 0:
                is_error = True
                if ok_flag is True and is_world_envelope:
                    ok_flag = False

            combined_diags: List[object] = []
            if isinstance(d.get("diagnostics"), list):
                combined_diags.extend(d["diagnostics"])
            elif isinstance(diag_list, list):
                combined_diags.extend(diag_list)
            if isinstance(d.get("errors"), list):
                combined_diags.extend(d["errors"])
            if combined_diags:
                diag_list = combined_diags

            if d.get("evidence_schema") == "ailang.verification-evidence/v1":
                ev_parts, is_error, ok_flag = _unpack_verification_evidence(d, [], is_error)
                return "\n".join(ev_parts), is_error, ok_flag

            raw_stdout = d.get("stdout")
            if isinstance(raw_stdout, str) and raw_stdout.strip().startswith("{") and "evidence_schema" in raw_stdout:
                try:
                    inner_ev = json.loads(raw_stdout.strip())
                except ValueError:
                    inner_ev = None
                if isinstance(inner_ev, dict) and inner_ev.get("evidence_schema") == "ailang.verification-evidence/v1":
                    stderr_parts = [d["stderr"].strip()] if isinstance(d.get("stderr"), str) and d["stderr"].strip() else []
                    ev_parts, is_error, ok_flag = _unpack_verification_evidence(inner_ev, stderr_parts, is_error)
                    return "\n".join(ev_parts), is_error, ok_flag

            parts: List[str] = []
            for k in ("stdout", "stderr", "error", "message", "content"):
                v = d.get(k)
                if isinstance(v, str) and v.strip():
                    parts.append(v.strip())
            if isinstance(diag_list, list):
                for item in diag_list:
                    if isinstance(item, dict):
                        c_str = str(item.get("code") or "").strip()
                        m_str = str(item.get("message") or "").strip()
                        if c_str and m_str:
                            parts.append(f"{c_str}: {m_str}")
                        elif c_str or m_str:
                            parts.append(c_str or m_str)
                    elif isinstance(item, str) and item.strip():
                        parts.append(item.strip())
            if parts or ok_flag is not None or diag_list is not None:
                text = "\n".join(parts)

    elif isinstance(diag_list, list) and diag_list:
        extra: List[str] = []
        for item in diag_list:
            if isinstance(item, dict):
                c_str = str(item.get("code") or "").strip()
                m_str = str(item.get("message") or "").strip()
                extra.append(f"{c_str}: {m_str}".strip(": "))
        if extra:
            text = (text + "\n" + "\n".join(extra)).strip()

    if ok_flag is False:
        is_error = True
    return text, is_error, ok_flag


def extract_codes_from_output(
    output: str,
    is_error: bool,
    meta: Optional[dict] = None,
) -> Tuple[bool, List[str], Counter, Optional[str]]:
    """Classify a verification tool output.

    Returns (passed, unique_codes, raw_counts, uncoded_sig).
    - passed is True iff not is_error and ERRTXT_RE does not match output.
    - When passed is False, unique_codes is sorted deduplicated error codes
      (or ['UNCODED'] if no registered code matched).
    """
    if (output or "").strip() == "ailang check: OK" and not is_error:
        return True, [], Counter(), None

    text, eff_is_err, ok_flag = _unpack_structured_check_output(output or "", is_error, meta)
    raw_matches = CODE_RE.findall(text)
    if ok_flag is True and not eff_is_err and not raw_matches:
        return True, [], Counter(), None
    has_err = bool(eff_is_err) or bool(raw_matches) or bool(ERRTXT_RE.search(text))
    if not has_err:
        return True, [], Counter(), None
    if raw_matches:
        counts = Counter(raw_matches)
        return False, sorted(counts.keys()), counts, None
    return False, ["UNCODED"], Counter({"UNCODED": 1}), normalize_uncoded_line(text)


# ---------- Session & transcript parsers ----------

def _extract_model_from_obj(d: dict) -> Optional[str]:
    msg = d.get("message") if isinstance(d.get("message"), dict) else None
    msg_model = None
    if msg and isinstance(msg.get("model"), str) and msg["model"].strip():
        prov = msg.get("provider")
        if isinstance(prov, str) and prov.strip() and "/" not in msg["model"]:
            msg_model = f"{prov.strip()}/{msg['model'].strip()}"
        else:
            msg_model = msg["model"].strip()
    for candidate in (
        d.get("model"),
        msg_model,
        (d.get("meta") or {}).get("model") if isinstance(d.get("meta"), dict) else None,
        (d.get("config") or {}).get("model") if isinstance(d.get("config"), dict) else None,
    ):
        if isinstance(candidate, str) and candidate.strip():
            return candidate.strip()
    return None


def _infer_model_from_jsonl(path: str) -> Optional[str]:
    """Best-effort model detection from JSONL session metadata."""
    try:
        with open(path, errors="replace") as fh:
            for idx, line in enumerate(fh):
                if idx > 2000:
                    break
                try:
                    d = json.loads(line)
                except ValueError:
                    continue
                if not isinstance(d, dict):
                    continue
                found = _extract_model_from_obj(d)
                if found:
                    return found
    except OSError:
        return None
    return None


def _unwrap_acp_frame(d: dict) -> dict:
    """Unwrap optional World JSONL transport wrapper (`{ts, episode, msg|event|rpc: {...}}`)."""
    for k in ("msg", "event", "rpc", "payload"):
        inner = d.get(k)
        if isinstance(inner, dict) and (
            "method" in inner
            or "sessionUpdate" in inner
            or "update" in inner
            or "jsonrpc" in inner
        ):
            return inner
    return d


def _extract_acp_update(d: dict) -> Optional[dict]:
    """Extract the `update` object from an ACP `session/update` frame (raw or unwrapped)."""
    f = _unwrap_acp_frame(d)
    if f.get("method") == "session/update" and isinstance(f.get("params"), dict):
        upd = f["params"].get("update")
        if isinstance(upd, dict) and isinstance(upd.get("sessionUpdate"), str):
            return upd
    if isinstance(f.get("update"), dict) and isinstance(f["update"].get("sessionUpdate"), str):
        return f["update"]
    if isinstance(f.get("sessionUpdate"), str):
        return f
    return None


def is_acp_objects(objs: Sequence[dict]) -> bool:
    """Return True if JSONL objects follow the ACP `session/prompt` / `session/update` schema."""
    for d in objs:
        if not isinstance(d, dict):
            continue
        if _extract_acp_update(d) is not None:
            return True
        f = _unwrap_acp_frame(d)
        if f.get("method") in ("session/prompt", "session/new", "session/request_permission"):
            return True
    return False


def is_attended_world_episode(
    episode_id: str,
    preset: str = "",
    explicit_attended: bool = False,
    path: str = "",
) -> bool:
    """Return True when a World episode represents an attended/interactive session (`launch-*`).

    Per Queue Item 7 & Item 1's privacy rule, attended sessions can hold Mark's private work
    and are quarantined from `--acp-glob` unless `--include-attended-episodes` is passed.
    """
    if explicit_attended:
        return True
    pr = (preset or "").strip().lower()
    if pr in ("interactive", "attended"):
        return True
    for cand in (episode_id, os.path.basename(path or "")):
        c = (cand or "").strip().lower()
        if c.startswith(("launch-", "attended-", "interactive-")):
            return True
    return False


def _coerce_dict(val: object) -> dict:
    if isinstance(val, dict):
        return dict(val)
    if isinstance(val, str) and val.strip().startswith("{"):
        try:
            parsed = json.loads(val.strip())
            if isinstance(parsed, dict):
                return parsed
        except ValueError:
            pass
    return {}


def map_acp(
    name: Optional[str],
    title: Optional[str],
    kind: Optional[str],
    raw_input: Optional[dict],
    locations: Optional[Sequence[dict]] = None,
    diffs: Optional[Sequence[dict]] = None,
    cwd: Optional[str] = None,
) -> Optional[Tuple[str, dict]]:
    """Map an ACP `tool_call` (merged with `tool_call_update` fields) to canonical step tool args."""
    inp = dict(raw_input or {})
    loc_path: Optional[str] = None
    for loc in locations or []:
        if isinstance(loc, dict) and isinstance(loc.get("path"), str) and loc["path"].strip():
            loc_path = loc["path"].strip()
            break
    diff_list = [df for df in (diffs or []) if isinstance(df, dict)]
    if not inp.get("path") and not inp.get("file_path"):
        if diff_list and isinstance(diff_list[0].get("path"), str) and diff_list[0]["path"].strip():
            inp["path"] = diff_list[0]["path"].strip()
        elif loc_path:
            inp["path"] = loc_path

    # 1. Try World MCP tool names or harness tool names (`name`, `toolName`, or first token of `title`).
    candidates: List[str] = []
    for c in (name, title):
        if isinstance(c, str) and c.strip():
            s = c.strip()
            candidates.append(s)
            first_tok = s.split()[0].strip("`:,")
            if first_tok and first_tok != s:
                candidates.append(first_tok)

    for cand in candidates:
        w = _map_world_mcp_tool(cand, inp, cwd)
        if w is not None:
            # Enrich edit payload from ACP `diff` blocks if `rawInput` lacked old/new text.
            if w[0] == "edit" and diff_list:
                ed = w[1].get("edits") or []
                if not ed or (not ed[0].get("oldText") and not ed[0].get("newText")):
                    w[1]["edits"] = [
                        {
                            "oldText": str(df.get("oldText") or ""),
                            "newText": str(df.get("newText") or ""),
                        }
                        for df in diff_list
                    ]
                if not w[1].get("path") and diff_list[0].get("path"):
                    w[1]["path"] = relpath(str(diff_list[0]["path"]), cwd)
            return w
        for mapper in (
            lambda n: map_claude(n, inp, cwd),
            lambda n: map_pi(n, inp),
            lambda n: map_motoko(n, inp),
        ):
            mp = mapper(cand)
            if mp is not None and mp[0] != "ext_other":
                return mp

    # 2. ACP `diff` content block or `kind == "edit"` fallback.
    k_low = (kind or "").strip().lower()
    target_path = relpath(inp.get("path") or inp.get("file_path") or loc_path, cwd)
    if diff_list:
        d_path = relpath(str(diff_list[0].get("path") or target_path or ""), cwd)
        return "edit", {
            "path": d_path,
            "edits": [
                {"oldText": str(df.get("oldText") or ""), "newText": str(df.get("newText") or "")}
                for df in diff_list
            ],
        }
    if k_low == "edit" and target_path:
        if "content" in inp and not any(x in inp for x in ("old_text", "oldText", "old_string", "edits")):
            return "write", {"path": target_path, "content": str(inp.get("content") or "")}
        return "edit", {
            "path": target_path,
            "edits": [{
                "oldText": str(inp.get("old_text") or inp.get("oldText") or inp.get("old_string") or ""),
                "newText": str(inp.get("new_text") or inp.get("newText") or inp.get("new_string") or ""),
            }],
        }
    if k_low in ("read", "search") and target_path:
        return "read", {"path": target_path}

    # 3. ACP `kind == "execute"` or command-bearing `title` (e.g. `ailang check san/san.ail`).
    cmd_str = str(inp.get("command") or inp.get("cmd") or "").strip()
    if isinstance(inp.get("args"), list) and cmd_str:
        cmd_str = " ".join([cmd_str] + [str(x) for x in inp["args"] if x is not None]).strip()
    if not cmd_str and isinstance(title, str) and VERIFY_RE.search(title):
        cmd_str = title.strip()
    if cmd_str and (k_low in ("execute", "") or VERIFY_RE.search(cmd_str)):
        return "bash", {"command": cmd_str}

    return None


def _extract_acp_prompt_text(prompt_field: object) -> str:
    if isinstance(prompt_field, str):
        return strip_meta(prompt_field)
    if isinstance(prompt_field, list):
        chunks: List[str] = []
        for b in prompt_field:
            if isinstance(b, dict):
                if isinstance(b.get("text"), str):
                    chunks.append(b["text"])
                elif isinstance(b.get("content"), dict) and isinstance(b["content"].get("text"), str):
                    chunks.append(b["content"]["text"])
            elif isinstance(b, str):
                chunks.append(b)
        return strip_meta("\n".join(chunks))
    return ""


def _ingest_acp_tool_content(state: dict, content_field: object) -> None:
    """Merge ACP `ToolCallContent[]` (`content`, `diff`, `terminal`) into coalesced call state."""
    if isinstance(content_field, str) and content_field.strip():
        if content_field not in state["text_chunks"]:
            state["text_chunks"].append(content_field)
        return
    if not isinstance(content_field, list):
        return
    for item in content_field:
        if not isinstance(item, dict):
            continue
        itype = item.get("type")
        if itype == "diff":
            sig = (item.get("path"), item.get("oldText"), item.get("newText"))
            if sig not in state["diff_sigs"]:
                state["diff_sigs"].add(sig)
                state["diffs"].append(item)
        elif itype == "content" and isinstance(item.get("content"), dict):
            txt = item["content"].get("text")
            if isinstance(txt, str) and txt and txt not in state["text_chunks"]:
                state["text_chunks"].append(txt)
        elif isinstance(item.get("text"), str) and item["text"]:
            if item["text"] not in state["text_chunks"]:
                state["text_chunks"].append(item["text"])
        elif isinstance(item.get("output"), str) and item["output"]:
            if item["output"] not in state["text_chunks"]:
                state["text_chunks"].append(item["output"])


def _finalize_acp_tool_state(state: dict, cwd: Optional[str]) -> Tuple[Optional[dict], Optional[tuple]]:
    """Build `(mapped_call, tool_step)` from a coalesced ACP `tool_call` + `tool_call_update` record."""
    cid = state["id"]
    mapped = map_acp(
        name=state.get("name"),
        title=state.get("title"),
        kind=state.get("kind"),
        raw_input=state.get("raw_input"),
        locations=state.get("locations"),
        diffs=state.get("diffs"),
        cwd=cwd,
    )
    call_obj = None if mapped is None else {"id": cid, "name": mapped[0], "args": mapped[1]}

    status = str(state.get("status") or "").strip().lower()
    raw_out = state.get("raw_output")
    has_result = (
        status in ("completed", "failed")
        or raw_out is not None
        or bool(state["text_chunks"])
    )
    if not has_result:
        return call_obj, None

    meta: dict = {"acp_status": status or None}
    out_str = ""
    is_err = status == "failed"

    if isinstance(raw_out, dict):
        if raw_out.get("denied_by_policy") or raw_out.get("refused"):
            meta["denied_by_policy"] = bool(raw_out.get("denied_by_policy"))
            meta["refused"] = raw_out.get("refused")
        if isinstance(raw_out.get("passed"), bool) and raw_out["passed"] is False:
            is_err = True
        if isinstance(raw_out.get("exit_code"), int) and raw_out["exit_code"] != 0:
            is_err = True
        out_str = json.dumps(raw_out)
    elif isinstance(raw_out, str) and raw_out.strip():
        out_str = raw_out
    if state["text_chunks"]:
        joined_txt = "\n".join(state["text_chunks"]).strip()
        if not out_str:
            out_str = joined_txt
        elif joined_txt and joined_txt not in out_str and not out_str.lstrip().startswith("{"):
            out_str = f"{out_str}\n{joined_txt}".strip()

    return call_obj, ("tool", cid, out_str, is_err, meta)


def _parse_acp_events(objs: Iterable[dict], initial_label: str) -> Tuple[List[tuple], dict]:
    """Parse World ACP `session/prompt` + `session/update` JSONL records into canonical steps.

    Coalesces all streaming `tool_call` and `tool_call_update` notifications sharing a `toolCallId`
    and emits them in invocation order so streaming updates never double-count edits or verifies.
    """
    steps: List[tuple] = []
    info: dict = {
        "model": None,
        "episode": "",
        "preset": "",
        "agent": "",
        "attended": False,
        "interpreter_version": "",
    }
    cwd: Optional[str] = None
    user_chunk_buf: List[str] = []
    agent_chunk_buf: List[str] = []
    call_order: List[str] = []
    call_states: Dict[str, dict] = {}
    emitted_cids: set = set()

    def _flush_user_chunks() -> None:
        if user_chunk_buf:
            txt = strip_meta("".join(user_chunk_buf))
            user_chunk_buf.clear()
            if txt:
                steps.append(("user", txt))

    def _flush_agent_text() -> str:
        if not agent_chunk_buf:
            return ""
        txt = "".join(agent_chunk_buf).strip()
        agent_chunk_buf.clear()
        return txt

    def _emit_call(cid: str) -> None:
        if cid in emitted_cids or cid not in call_states:
            return
        emitted_cids.add(cid)
        if not any(s[0] == "user" for s in steps):
            steps.append(("user", initial_label))
        call_obj, tool_step = _finalize_acp_tool_state(call_states[cid], cwd)
        txt = _flush_agent_text()
        if call_obj is not None or txt:
            steps.append(("assistant", txt, [call_obj] if call_obj is not None else []))
        if tool_step is not None and call_obj is not None:
            steps.append(tool_step)

    def _drain_ready_prefix() -> None:
        while call_order:
            head_cid = call_order[0]
            if head_cid in emitted_cids:
                call_order.pop(0)
                continue
            st = call_states.get(head_cid, {})
            if str(st.get("status") or "").lower() in ("completed", "failed"):
                call_order.pop(0)
                _emit_call(head_cid)
            else:
                break

    def _drain_all_calls() -> None:
        while call_order:
            cid = call_order.pop(0)
            _emit_call(cid)
        txt = _flush_agent_text()
        if txt:
            if not any(s[0] == "user" for s in steps):
                steps.append(("user", initial_label))
            steps.append(("assistant", txt, []))

    for raw_d in objs:
        if not isinstance(raw_d, dict):
            continue
        for src in (raw_d, raw_d.get("meta") if isinstance(raw_d.get("meta"), dict) else {}, _unwrap_acp_frame(raw_d)):
            if not isinstance(src, dict):
                continue
            if info["model"] is None:
                info["model"] = _extract_model_from_obj(src)
                params_m = (src.get("params") or {}).get("model") if isinstance(src.get("params"), dict) else None
                if info["model"] is None and isinstance(params_m, str) and params_m.strip():
                    info["model"] = params_m.strip()
            if not info["episode"]:
                for ek in ("episode", "episodeId", "episode_id"):
                    if isinstance(src.get(ek), str) and src[ek].strip():
                        info["episode"] = src[ek].strip()
                        break
            if not info["preset"] and isinstance(src.get("preset"), str) and src["preset"].strip():
                info["preset"] = src["preset"].strip()
            if not info["agent"] and isinstance(src.get("agent"), str) and src["agent"].strip():
                info["agent"] = src["agent"].strip()
            if not info["interpreter_version"] and isinstance(src.get("interpreter_version"), str):
                info["interpreter_version"] = src["interpreter_version"].strip()
            if src.get("attended") is True or str(src.get("mode") or "").lower() == "attended":
                info["attended"] = True
            if isinstance(src.get("cwd"), str) and src["cwd"].strip():
                cwd = src["cwd"].strip()
            params = src.get("params") if isinstance(src.get("params"), dict) else None
            if params and isinstance(params.get("cwd"), str) and params["cwd"].strip():
                cwd = params["cwd"].strip()

        frame = _unwrap_acp_frame(raw_d)

        # 1. Explicit user turn (`session/prompt` request).
        if frame.get("method") == "session/prompt" and isinstance(frame.get("params"), dict):
            _flush_user_chunks()
            _drain_all_calls()
            ptxt = _extract_acp_prompt_text(frame["params"].get("prompt"))
            steps.append(("user", ptxt or initial_label))
            continue

        # 2. Turn completion (`result.stopReason`).
        res_obj = frame.get("result") if isinstance(frame.get("result"), dict) else None
        if res_obj and "stopReason" in res_obj:
            _flush_user_chunks()
            _drain_all_calls()
            continue

        # 3. Streaming `session/update`.
        upd = _extract_acp_update(raw_d)
        if upd is None:
            if raw_d.get("type") in ("user_prompt", "prompt") and isinstance(raw_d.get("content"), str):
                _flush_user_chunks()
                _drain_all_calls()
                steps.append(("user", strip_meta(raw_d["content"]) or initial_label))
            continue

        su = upd.get("sessionUpdate")
        if su == "user_message_chunk":
            _drain_all_calls()
            c_blk = upd.get("content")
            if isinstance(c_blk, dict) and isinstance(c_blk.get("text"), str):
                user_chunk_buf.append(c_blk["text"])
            elif isinstance(c_blk, str):
                user_chunk_buf.append(c_blk)
            continue

        _flush_user_chunks()

        if su == "agent_message_chunk":
            c_blk = upd.get("content")
            if isinstance(c_blk, dict) and isinstance(c_blk.get("text"), str):
                agent_chunk_buf.append(c_blk["text"])
            elif isinstance(c_blk, str):
                agent_chunk_buf.append(c_blk)
        elif su in ("tool_call", "tool_call_update"):
            cid = str(upd.get("toolCallId") or upd.get("id") or "").strip()
            if not cid:
                continue
            st = call_states.get(cid)
            if st is None:
                st = {
                    "id": cid,
                    "name": None,
                    "title": None,
                    "kind": None,
                    "status": "pending",
                    "raw_input": {},
                    "raw_output": None,
                    "locations": [],
                    "diffs": [],
                    "diff_sigs": set(),
                    "text_chunks": [],
                }
                call_states[cid] = st
                call_order.append(cid)

            meta_u = upd.get("_meta") if isinstance(upd.get("_meta"), dict) else {}
            for nk in ("name", "toolName", "tool"):
                nv = upd.get(nk) or meta_u.get(nk)
                if isinstance(nv, str) and nv.strip():
                    st["name"] = nv.strip()
                    break
            if isinstance(upd.get("title"), str) and upd["title"].strip():
                st["title"] = upd["title"].strip()
            if isinstance(upd.get("kind"), str) and upd["kind"].strip():
                st["kind"] = upd["kind"].strip()
            if isinstance(upd.get("status"), str) and upd["status"].strip():
                st["status"] = upd["status"].strip()

            merged_in = _coerce_dict(upd.get("rawInput") if "rawInput" in upd else upd.get("input"))
            if merged_in:
                st["raw_input"].update(merged_in)
            if isinstance(upd.get("locations"), list) and upd["locations"]:
                st["locations"] = upd["locations"]
            if "rawOutput" in upd and upd["rawOutput"] is not None:
                st["raw_output"] = upd["rawOutput"]
            if "content" in upd and upd["content"] is not None:
                _ingest_acp_tool_content(st, upd["content"])

            _drain_ready_prefix()

    _flush_user_chunks()
    _drain_all_calls()
    return steps, info


def parse_acp_all(path: str) -> Tuple[List[tuple], dict]:
    """Parse a World ACP `<episode>.transcript.jsonl` file into `(steps, metadata)`."""
    base = os.path.basename(path)
    ep_guess = re.sub(r"\.(?:transcript\.)?jsonl$", "", base)

    def _iter_objs():
        with open(path, errors="replace") as fh:
            for line in fh:
                line = line.strip()
                if not line:
                    continue
                try:
                    d = json.loads(line)
                except ValueError:
                    continue
                if isinstance(d, dict):
                    yield d

    steps, info = _parse_acp_events(_iter_objs(), f"world-acp:{ep_guess}")
    if not info.get("episode"):
        info["episode"] = ep_guess
    return steps, info


def parse_acp(path: str) -> List[tuple]:
    """Parse a World ACP transcript JSONL file, returning canonical steps."""
    steps, _ = parse_acp_all(path)
    return steps


def _parse_motoko_result_entry(r: dict) -> Tuple[Optional[str], str, bool, dict]:
    """Normalize one entry from motoko `native_tool_results` or `ext_tool_results`."""
    cid = r.get("tool_call_id") or r.get("id")
    pl = r.get("payload") if isinstance(r.get("payload"), dict) else {}

    stdout = r.get("stdout") if isinstance(r.get("stdout"), str) and r.get("stdout") else (
        pl.get("stdout") if isinstance(pl.get("stdout"), str) else ""
    )
    stderr = r.get("stderr") if isinstance(r.get("stderr"), str) and r.get("stderr") else (
        pl.get("stderr") if isinstance(pl.get("stderr"), str) else ""
    )
    if stdout and stderr and not stdout.endswith("\n"):
        out = stdout + "\n" + stderr
    else:
        out = (stdout or "") + (stderr or "")

    if not out:
        for cand in (pl.get("content"), pl.get("message"), r.get("result"), r.get("content")):
            if isinstance(cand, str) and cand:
                out = cand
                break
    if not out and pl and ("ok" in pl or "diagnostics" in pl):
        out = json.dumps(pl)

    tc_val = r.get("typecheck") if isinstance(r.get("typecheck"), str) and r.get("typecheck") else (
        pl.get("typecheck") if isinstance(pl.get("typecheck"), str) else ""
    )
    if tc_val and tc_val not in out:
        out = (f"{out}\n{tc_val}" if out else tc_val).strip()

    exit_code = r.get("exit_code")
    if exit_code is None and isinstance(pl.get("exit_code"), int):
        exit_code = pl.get("exit_code")
    is_err = (
        (exit_code is not None and exit_code != 0)
        or bool(pl.get("error") is True)
        or (pl.get("ok") is False)
    )

    meta = {
        "tool": r.get("tool") or pl.get("tool"),
        "typecheck": tc_val or None,
        "denied_by_policy": bool(r.get("denied_by_policy") or pl.get("denied_by_policy")),
        "refused": r.get("refused") or pl.get("refused"),
        "ok": pl.get("ok") if isinstance(pl.get("ok"), bool) else None,
        "diagnostics": pl.get("diagnostics") if isinstance(pl.get("diagnostics"), list) else None,
    }
    return cid, str(out), is_err, meta


def _parse_motoko_events(objs: Iterable[dict], initial_label: str) -> Tuple[List[tuple], Optional[str]]:
    """Convert motoko v1/v2 event dicts (`native_tool_*`, `ext_tool_*`, `dp7_verifier_rejected`) into steps."""
    steps: List[tuple] = [("user", initial_label)]
    model: Optional[str] = None
    seen_call_ids: set = set()
    seen_result_ids: set = set()

    for d in objs:
        if model is None:
            model = _extract_model_from_obj(d)
        t = d.get("type")
        if t == "user_prompt" and isinstance(d.get("content"), str) and d["content"].strip():
            steps.append(("user", strip_meta(d["content"])))
        elif t in ("native_tool_calls", "ext_tool_calls"):
            calls = []
            for tc in d.get("tool_calls") or d.get("calls") or []:
                if not isinstance(tc, dict):
                    continue
                cid = tc.get("id")
                if cid and cid in seen_call_ids:
                    continue
                if cid:
                    seen_call_ids.add(cid)
                mp = map_motoko(tc.get("tool") or tc.get("name"), tc.get("arguments"))
                calls.append(None if mp is None else {"id": cid, "name": mp[0], "args": mp[1]})
            if calls:
                steps.append(("assistant", "", calls))
        elif t in ("native_tool_results", "ext_tool_results"):
            for r in d.get("results") or d.get("native_tool_results") or []:
                if not isinstance(r, dict):
                    continue
                cid, out, is_err, meta = _parse_motoko_result_entry(r)
                if cid and cid in seen_result_ids:
                    continue
                if cid:
                    seen_result_ids.add(cid)
                steps.append(("tool", cid, out, is_err, meta))
        elif t == "dp7_verifier_rejected":
            errs = str(d.get("errors") or "").strip()
            if errs and (CODE_RE.search(errs) or ERRTXT_RE.search(errs)):
                steps.append(("verifier_rejected", errs))
        elif t == "done":
            steps.append(("verifier_accepted", str(d.get("output") or "ok")))
    return steps, model


def parse_motoko_all(path: str) -> Tuple[List[tuple], Optional[str]]:
    """Parse any motoko session JSONL (benchmark OR package/chess), without dropping unknown bids."""
    bid = re.sub(r"^session_|_[0-9a-f]{8}$", "", os.path.basename(path)[:-6])

    def _iter_objs():
        with open(path, errors="replace") as fh:
            for line in fh:
                try:
                    d = json.loads(line)
                except ValueError:
                    continue
                if isinstance(d, dict):
                    yield d

    return _parse_motoko_events(_iter_objs(), f"motoko:{bid}")


def parse_jsonl_lines_auto(lines: Iterable[str]) -> Tuple[List[tuple], Optional[str]]:
    """Auto-detect Claude / pi / motoko JSONL lines (used for embedded agent_transcript)."""
    parsed_objs = []
    for line in lines:
        line = line.strip()
        if not line:
            continue
        try:
            d = json.loads(line)
        except ValueError:
            continue
        if isinstance(d, dict):
            parsed_objs.append(d)
    if not parsed_objs:
        return [], None

    model: Optional[str] = None
    for d in parsed_objs:
        model = _extract_model_from_obj(d)
        if model:
            break

    # Detect World ACP (`session/prompt` / `session/update`) format
    if is_acp_objects(parsed_objs):
        steps, acp_info = _parse_acp_events(parsed_objs, "acp-transcript")
        return steps, (model or acp_info.get("model"))

    # Detect motoko format
    types = {d.get("type") for d in parsed_objs}
    if types & {"native_tool_calls", "native_tool_results", "ext_tool_calls", "ext_tool_results", "dp7_verifier_rejected"}:
        steps, mk_model = _parse_motoko_events(parsed_objs, "eval-transcript")
        return steps, (model or mk_model)

    # Pi format has message.role in ("user", "assistant", "toolResult")
    if any(isinstance(d.get("message"), dict) and d["message"].get("role") == "toolResult" for d in parsed_objs):
        steps: List[tuple] = []
        for d in parsed_objs:
            m = d.get("message") or {}
            role, c = m.get("role"), m.get("content")
            if role == "user":
                t = c if isinstance(c, str) else "\n".join(x.get("text", "") for x in c or [] if isinstance(x, dict) and x.get("type") == "text")
                t = strip_meta(t)
                if t:
                    steps.append(("user", t))
            elif role == "assistant":
                text, calls = [], []
                for b in c or []:
                    if not isinstance(b, dict):
                        continue
                    if b.get("type") == "text":
                        text.append(b.get("text", ""))
                    elif b.get("type") == "toolCall":
                        mp = map_pi(b.get("name"), b.get("arguments"))
                        calls.append(None if mp is None else {"id": b.get("id"), "name": mp[0], "args": mp[1]})
                if text or calls:
                    steps.append(("assistant", "\n".join(text).strip(), calls))
            elif role == "toolResult":
                out = "\n".join(x.get("text", "") for x in c or [] if isinstance(x, dict))
                steps.append(("tool", m.get("toolCallId"), out, bool(m.get("isError"))))
        return steps, model

    # Claude format
    steps, cwd = [], None
    for d in parsed_objs:
        if d.get("isSidechain") or d.get("type") not in ("user", "assistant"):
            continue
        cwd = d.get("cwd") or cwd
        m = d.get("message") or {}
        c = m.get("content")
        if d["type"] == "user":
            if isinstance(c, str):
                t = strip_meta(c)
                if t and not t.startswith("Caveat:"):
                    steps.append(("user", t))
                continue
            for b in c or []:
                if not isinstance(b, dict):
                    continue
                if b.get("type") == "tool_result":
                    out = b.get("content")
                    if isinstance(out, list):
                        out = "\n".join(x.get("text", "") for x in out if isinstance(x, dict))
                    steps.append(("tool", b.get("tool_use_id"), str(out or ""), bool(b.get("is_error"))))
                elif b.get("type") == "text":
                    t = strip_meta(b.get("text", ""))
                    if t:
                        steps.append(("user", t))
        else:
            text, calls = [], []
            for b in c or []:
                if not isinstance(b, dict):
                    continue
                if b.get("type") == "text":
                    text.append(b.get("text", ""))
                elif b.get("type") == "tool_use":
                    mp = map_claude(b.get("name"), b.get("input") or {}, cwd)
                    calls.append(None if mp is None else {"id": b.get("id"), "name": mp[0], "args": mp[1]})
            if text or calls:
                steps.append(("assistant", "\n".join(text).strip(), calls))
    return steps, model


def parse_call_only_transcript(transcript: str) -> dict:
    """Parse motoko/eval-suite compact `tool_call: <Tool> <truncated_json>` lines (no tool results)."""
    hist: Counter = Counter()
    edit_calls = 0
    explicit_verify_calls = 0
    inline_check_edit_calls = 0

    for raw_line in (transcript or "").splitlines():
        line = raw_line.strip()
        if not line.startswith("tool_call:"):
            continue
        body = line[len("tool_call:"):].strip()
        if not body:
            continue
        parts = body.split(None, 1)
        tool = parts[0]
        args_frag = parts[1] if len(parts) > 1 else ""
        hist[tool] += 1

        if tool in EDIT_TOOL_NAMES:
            # In Go's json.Marshal, `"content"` precedes `"path"` alphabetically and may truncate
            # at 400 bytes (`…(+N bytes)`) before `"path"` appears. Treat as `.ail` unless an
            # explicit non-`.ail` `"path"` is visible.
            m_path = re.search(r'"path"\s*:\s*"([^"]+)"', args_frag)
            if m_path is None or m_path.group(1).endswith(".ail"):
                edit_calls += 1
                if tool in ("WriteFile", "EditFile", "EditDecl"):
                    inline_check_edit_calls += 1
        elif tool in WORLD_VERIFY_TOOL_NAMES:
            explicit_verify_calls += 1
        elif tool in ("BashExec", "Bash", "Exec", "bash"):
            # Match either `{"args":["run",...],"cmd":"ailang"}` or `{"command":"ailang check ..."}`.
            cmd_str = ""
            if args_frag.startswith("{"):
                try:
                    parsed_a = json.loads(args_frag)
                    if isinstance(parsed_a, dict):
                        _, mapped = map_motoko("BashExec", parsed_a)
                        cmd_str = mapped.get("command", "")
                except ValueError:
                    pass
            if not cmd_str:
                m_cmd = re.search(r'"(?:cmd|command)"\s*:\s*"([^"]+)"', args_frag)
                m_first_arg = re.search(r'"args"\s*:\s*\[\s*"([^"]+)"(?:\s*,\s*"([^"]+)")?', args_frag)
                if m_cmd:
                    cmd_str = m_cmd.group(1)
                    if m_first_arg:
                        cmd_str += " " + m_first_arg.group(1)
                        if m_first_arg.group(2):
                            cmd_str += " " + m_first_arg.group(2)
            if VERIFY_RE.search(cmd_str):
                explicit_verify_calls += 1

    return {
        "tool_histogram": hist,
        "edit_calls": edit_calls,
        "explicit_verify_calls": explicit_verify_calls,
        "inline_check_edit_calls": inline_check_edit_calls,
    }


def _extract_call_only_eval_row(r: dict, path: str, root_dir: str) -> Optional[dict]:
    """Extract call-level summary from a `RunMetrics` eval-suite JSON lacking banked tool results."""
    if not isinstance(r.get("id"), str) or not r.get("id"):
        return None
    if not any(k in r for k in ("compile_ok", "eval_mode", "agent_transcript", "agent_tool_calls", "agent_tool_histogram")):
        return None
    lang = r.get("lang")
    if isinstance(lang, str) and lang.strip() and lang.strip().lower() != "ailang":
        return None

    stratum = normalize_stratum(r.get("model"), path)
    eval_mode = str(
        r.get("eval_mode")
        or ("agent" if (r.get("executor") or r.get("agent_transcript") or r.get("agent_tool_calls")) else "standard")
    ).strip().lower()
    executor = str(r.get("executor") or ("standard" if eval_mode == "standard" else "unknown")).strip().lower()

    # Ruling D2 pass predicate: compile_ok && runtime_ok && stdout_ok
    if "compile_ok" in r and "runtime_ok" in r and "stdout_ok" in r:
        passed = bool(r.get("compile_ok")) and bool(r.get("runtime_ok")) and bool(r.get("stdout_ok"))
    else:
        passed = bool(r.get("first_attempt_ok") or r.get("success"))

    parsed_tr = parse_call_only_transcript(str(r.get("agent_transcript") or ""))
    raw_hist = r.get("agent_tool_histogram")
    if isinstance(raw_hist, dict) and raw_hist:
        hist = Counter({str(k): int(v) for k, v in raw_hist.items() if isinstance(v, (int, float))})
    else:
        hist = parsed_tr["tool_histogram"]

    tool_calls = int(r.get("agent_tool_calls") or sum(hist.values()))
    turns = int(r.get("agent_turns") or (1 if eval_mode == "standard" else 0))

    if parsed_tr["tool_histogram"]:
        edit_calls = parsed_tr["edit_calls"]
        est_verify_calls = parsed_tr["explicit_verify_calls"] + parsed_tr["inline_check_edit_calls"]
    else:
        edit_calls = sum(cnt for tool, cnt in hist.items() if tool in EDIT_TOOL_NAMES)
        est_verify_calls = sum(
            cnt for tool, cnt in hist.items()
            if tool in WORLD_VERIFY_TOOL_NAMES
        )

    rel = os.path.relpath(path, root_dir)
    parts = rel.split(os.sep)
    arm = parts[0] if len(parts) > 1 and parts[0] not in ("agent", "standard") else os.path.basename(os.path.normpath(root_dir))

    return {
        "stratum": stratum,
        "arm": arm,
        "eval_mode": eval_mode,
        "executor": executor,
        "passed": passed,
        "turns": turns,
        "tool_calls": tool_calls,
        "edit_calls": edit_calls,
        "est_verify_calls": est_verify_calls,
        "tool_histogram": hist,
    }


def load_eval_dir_all(eval_dir: str) -> Tuple[List[Tuple[str, str, List[tuple]]], List[dict]]:
    """Load full-result sessions AND call-only eval rows from an eval_results directory."""
    sessions: List[Tuple[str, str, List[tuple]]] = []
    call_only_rows: List[dict] = []
    if not eval_dir or not os.path.isdir(eval_dir):
        return sessions, call_only_rows

    for p in sorted(glob.glob(os.path.join(eval_dir, "**", "*.json"), recursive=True)):
        try:
            with open(p, errors="replace") as fh:
                r = json.load(fh)
        except (OSError, ValueError):
            continue
        if not isinstance(r, dict):
            continue
        lang = r.get("lang")
        if isinstance(lang, str) and lang.strip() and lang.strip().lower() != "ailang":
            continue
        transcript = r.get("agent_transcript") or r.get("transcript")
        if isinstance(transcript, str) and transcript.strip():
            steps, inferred = parse_jsonl_lines_auto(transcript.splitlines())
            if steps and any(s[0] in ("tool", "verifier_rejected") for s in steps):
                stratum = normalize_stratum(r.get("model") or inferred, p)
                label = os.path.relpath(p, eval_dir)
                sessions.append((stratum, label, steps))
                continue

        co = _extract_call_only_eval_row(r, p, eval_dir)
        if co is not None:
            call_only_rows.append(co)

    for p in sorted(glob.glob(os.path.join(eval_dir, "**", "*.jsonl"), recursive=True)):
        if os.path.basename(p) == "summary.jsonl":
            continue
        try:
            with open(p, errors="replace") as fh:
                steps, inferred = parse_jsonl_lines_auto(fh)
        except OSError:
            continue
        if not steps:
            continue
        stratum = normalize_stratum(inferred, p)
        label = os.path.relpath(p, eval_dir)
        sessions.append((stratum, label, steps))

    return sessions, call_only_rows


def load_eval_dir(eval_dir: str) -> List[Tuple[str, str, List[tuple]]]:
    """Load full-result sessions from an eval_results directory (backward-compatible wrapper)."""
    sessions, _ = load_eval_dir_all(eval_dir)
    return sessions


def load_chains_json(path: str) -> List[Tuple[str, str, List[tuple]]]:
    """Load exported `ailang chains` JSON (list of chains or {'chains': [...]})."""
    sessions: List[Tuple[str, str, List[tuple]]] = []
    if not path or not os.path.isfile(path):
        return sessions
    try:
        with open(path, errors="replace") as fh:
            data = json.load(fh)
    except (OSError, ValueError):
        return sessions
    chains = data.get("chains", []) if isinstance(data, dict) else (data if isinstance(data, list) else [])
    for idx, ch in enumerate(chains):
        if not isinstance(ch, dict):
            continue
        cid = str(ch.get("id") or ch.get("chain_id") or f"chain-{idx}")
        raw_model = ch.get("model")
        transcript = ch.get("transcript") or ch.get("agent_transcript")
        if isinstance(transcript, str) and transcript.strip():
            steps, inferred = parse_jsonl_lines_auto(transcript.splitlines())
            if steps:
                sessions.append((normalize_stratum(raw_model or inferred, cid), cid, steps))
        for sidx, st in enumerate(ch.get("stages") or []):
            if not isinstance(st, dict):
                continue
            st_tr = st.get("transcript") or st.get("agent_transcript")
            if isinstance(st_tr, str) and st_tr.strip():
                steps, inferred = parse_jsonl_lines_auto(st_tr.splitlines())
                if steps:
                    st_model = st.get("model") or raw_model or inferred
                    sessions.append((normalize_stratum(st_model, f"{cid}/stage-{sidx}"), f"{cid}/stage-{sidx}", steps))
    return sessions


# ---------- Episode segmentation & exposure extraction ----------

@dataclass
class VerifyEvent:
    step_idx: int
    cmd: str
    output: str
    is_error: bool
    passed: bool
    codes: List[str]
    raw_counts: Counter
    uncoded_sig: Optional[str]


@dataclass
class EpisodeOutcome:
    start: int
    end: int
    passed_any: bool
    verify_count: int
    fail_verify_count: int
    exposures: List[dict] = field(default_factory=list)


def segment_episodes(steps: Sequence[tuple]) -> List[Tuple[int, int]]:
    """Segment steps into [start, end) episode slices at user boundaries.

    Unlike extract_traj.episodes(), keeps ALL episodes (passing AND failing/abandoned).
    """
    if not steps:
        return []
    starts = [i for i, s in enumerate(steps) if s[0] == "user"]
    if not starts:
        return [(0, len(steps))]
    bounds: List[Tuple[int, int]] = []
    if starts[0] > 0:
        bounds.append((0, starts[0]))
    for idx, st in enumerate(starts):
        en = starts[idx + 1] if idx + 1 < len(starts) else len(steps)
        bounds.append((st, en))
    return bounds


def _summarize_ail_edit(call: dict) -> str:
    name = call.get("name", "")
    args = call.get("args") or {}
    path = args.get("path", "")
    if name == "write":
        content = args.get("content", "")
        return f"write {path} ({len(content)} chars)"
    if name == "edit":
        edits = args.get("edits") or []
        if edits and isinstance(edits[0], dict):
            old = clip_text(edits[0].get("oldText", ""), 80)
            new = clip_text(edits[0].get("newText", ""), 80)
            return f"edit {path}: `{old}` -> `{new}`"
        return f"edit {path} ({len(edits)} edits)"
    return f"{name} {path}"


def analyze_episode(steps: Sequence[tuple], start: int, end: int, session_label: str = "") -> EpisodeOutcome:
    """Extract all exposures and recovery outcomes for a single episode slice."""
    calls_by_id: Dict[str, Tuple[int, dict]] = {}
    refused_edit_cids: set = set()

    # Pre-scan tool calls & identify refused/unapplied write/edit calls so they neither
    # count as applied `.ail` edits nor count as verification events.
    temp_calls: Dict[str, dict] = {}
    for i in range(start, end):
        s = steps[i]
        if s[0] == "assistant":
            for c in s[2]:
                if c and c.get("id") is not None:
                    temp_calls[c["id"]] = c
        elif s[0] == "tool":
            cid, out = s[1], s[2]
            meta = s[4] if len(s) > 4 and isinstance(s[4], dict) else {}
            c = temp_calls.get(cid)
            if c and c.get("name") in ("write", "edit") and is_write_or_edit_refusal(out, meta):
                refused_edit_cids.add(cid)

    timeline: List[Tuple[str, object]] = []  # ("ail_edit", summary) | ("verify", VerifyEvent)
    awaiting_dp7_acceptance = False

    for i in range(start, end):
        s = steps[i]
        kind = s[0]
        if kind == "assistant":
            for c in s[2]:
                if not c:
                    continue
                cid = c.get("id")
                if cid is not None:
                    calls_by_id[cid] = (i, c)
                if (
                    c.get("name") in ("write", "edit")
                    and is_ail((c.get("args") or {}).get("path"))
                    and cid not in refused_edit_cids
                ):
                    timeline.append(("ail_edit", _summarize_ail_edit(c)))
        elif kind == "tool":
            cid, out, is_err = s[1], s[2], bool(s[3])
            meta = s[4] if len(s) > 4 and isinstance(s[4], dict) else {}
            if cid not in calls_by_id:
                continue
            _, c = calls_by_id[cid]
            cname = c.get("name")
            cargs = c.get("args") or {}

            if cname in ("ailang_check", "ailang_run"):
                if is_policy_refusal(out, meta):
                    continue
                cmd = cargs.get("command") or f"{cname} {cargs.get('path', '')}".strip()
                passed, codes, raw_counts, uncoded_sig = extract_codes_from_output(out, is_err, meta=meta)
                if passed:
                    awaiting_dp7_acceptance = False
                timeline.append((
                    "verify",
                    VerifyEvent(
                        step_idx=i,
                        cmd=cmd,
                        output=out or "",
                        is_error=is_err,
                        passed=passed,
                        codes=codes,
                        raw_counts=raw_counts,
                        uncoded_sig=uncoded_sig,
                    ),
                ))
            elif cname == "bash":
                cmd = cargs.get("command", "")
                if VERIFY_RE.search(cmd) and not is_policy_refusal(out, meta):
                    passed, codes, raw_counts, uncoded_sig = extract_codes_from_output(out, is_err, meta=meta)
                    if passed:
                        awaiting_dp7_acceptance = False
                    timeline.append((
                        "verify",
                        VerifyEvent(
                            step_idx=i,
                            cmd=cmd,
                            output=out or "",
                            is_error=is_err,
                            passed=passed,
                            codes=codes,
                            raw_counts=raw_counts,
                            uncoded_sig=uncoded_sig,
                        ),
                    ))
            elif cname in ("write", "edit") and is_ail(cargs.get("path")) and cid not in refused_edit_cids:
                inline_verdict = extract_inline_edit_check(out, meta=meta)
                if inline_verdict is not None:
                    inline_err = inline_verdict != "ailang check: OK"
                    passed, codes, raw_counts, uncoded_sig = extract_codes_from_output(
                        inline_verdict, inline_err, meta=meta
                    )
                    if passed:
                        awaiting_dp7_acceptance = False
                    timeline.append((
                        "verify",
                        VerifyEvent(
                            step_idx=i,
                            cmd=f"inline_check:{cname} {cargs.get('path', '')}".strip(),
                            output=inline_verdict,
                            is_error=not passed,
                            passed=passed,
                            codes=codes,
                            raw_counts=raw_counts,
                            uncoded_sig=uncoded_sig,
                        ),
                    ))
            elif cname == "ext_other" and isinstance(meta.get("typecheck"), str) and meta["typecheck"].strip():
                if not is_policy_refusal(out, meta):
                    inline_verdict = extract_inline_edit_check(out, meta=meta)
                    if inline_verdict is not None:
                        inline_err = inline_verdict != "ailang check: OK"
                        passed, codes, raw_counts, uncoded_sig = extract_codes_from_output(
                            inline_verdict, inline_err, meta=meta
                        )
                        if passed:
                            awaiting_dp7_acceptance = False
                        timeline.append((
                            "verify",
                            VerifyEvent(
                                step_idx=i,
                                cmd=f"ext_tool:{cargs.get('raw_tool', 'check')}",
                                output=inline_verdict,
                                is_error=not passed,
                                passed=passed,
                                codes=codes,
                                raw_counts=raw_counts,
                                uncoded_sig=uncoded_sig,
                            ),
                        ))
        elif kind == "verifier_rejected":
            errs = str(s[1] or "")
            passed, codes, raw_counts, uncoded_sig = extract_codes_from_output(errs, True)
            awaiting_dp7_acceptance = True
            timeline.append((
                "verify",
                VerifyEvent(
                    step_idx=i,
                    cmd="motoko:dp7_verifier",
                    output=errs,
                    is_error=True,
                    passed=passed,
                    codes=codes,
                    raw_counts=raw_counts,
                    uncoded_sig=uncoded_sig,
                ),
            ))
        elif kind == "verifier_accepted" and awaiting_dp7_acceptance:
            awaiting_dp7_acceptance = False
            timeline.append((
                "verify",
                VerifyEvent(
                    step_idx=i,
                    cmd="motoko:dp7_verifier",
                    output="ailang check: OK",
                    is_error=False,
                    passed=True,
                    codes=[],
                    raw_counts=Counter(),
                    uncoded_sig=None,
                ),
            ))

    verifies: List[Tuple[int, VerifyEvent]] = [
        (t_idx, ev) for t_idx, (t_kind, ev) in enumerate(timeline) if t_kind == "verify"
    ]
    passed_any = any(ev.passed for _, ev in verifies)
    fail_verify_count = sum(1 for _, ev in verifies if not ev.passed)
    exposures: List[dict] = []

    for v_pos, (t_idx, ev) in enumerate(verifies):
        if ev.passed:
            continue

        # Find the next verification call that follows at least one `.ail` write/edit.
        next_ev: Optional[VerifyEvent] = None
        next_edit_summary: Optional[str] = None
        saw_edit = False
        for k in range(t_idx + 1, len(timeline)):
            tk, payload = timeline[k]
            if tk == "ail_edit":
                if not saw_edit:
                    next_edit_summary = str(payload)
                saw_edit = True
            elif tk == "verify" and saw_edit:
                next_ev = payload  # type: ignore[assignment]
                break

        # Episode-level recovery: any subsequent verification in the same episode passes cleanly.
        recovered_episode = any(later_ev.passed for _, later_ev in verifies[v_pos + 1:])

        for code in ev.codes:
            if next_ev is None:
                recovered_next = 0
                passed_next = 0
            else:
                recovered_next = 0 if code in next_ev.codes else 1
                passed_next = 1 if next_ev.passed else 0

            exposures.append({
                "code": code,
                "raw_occurrences": int(ev.raw_counts.get(code, 1)),
                "recovered_next": recovered_next,
                "passed_next": passed_next,
                "recovered_episode": 1 if recovered_episode else 0,
                "abandoned": next_ev is None,
                "uncoded_sig": ev.uncoded_sig if code == "UNCODED" else None,
                "session": session_label,
                "error_excerpt": clip_text(ev.output),
                "next_edit": clip_text(next_edit_summary or "<no subsequent .ail edit + verify>", 200),
            })

    return EpisodeOutcome(
        start=start,
        end=end,
        passed_any=passed_any,
        verify_count=len(verifies),
        fail_verify_count=fail_verify_count,
        exposures=exposures,
    )


# ---------- Aggregation ----------

@dataclass
class CodeStats:
    code: str
    phase: str
    exposures: int = 0
    raw_occurrences: int = 0
    recovered_next: int = 0
    passed_next: int = 0
    recovered_episode: int = 0
    abandoned: int = 0
    excerpts: List[dict] = field(default_factory=list)

    def to_dict(self) -> dict:
        rate = (self.recovered_next / self.exposures) if self.exposures else 0.0
        lo, hi = wilson_ci(self.recovered_next, self.exposures)
        pass_rate = (self.passed_next / self.exposures) if self.exposures else 0.0
        ep_rate = (self.recovered_episode / self.exposures) if self.exposures else 0.0
        return {
            "code": self.code,
            "phase": self.phase,
            "exposures": self.exposures,
            "raw_occurrences": self.raw_occurrences,
            "recovered_next": self.recovered_next,
            "next_attempt_recovery_rate": round(rate, 4),
            "wilson_ci_95": [round(lo, 4), round(hi, 4)],
            "passed_next": self.passed_next,
            "full_pass_next_rate": round(pass_rate, 4),
            "recovered_episode": self.recovered_episode,
            "episode_recovery_rate": round(ep_rate, 4),
            "abandoned": self.abandoned,
            "excerpts": self.excerpts,
        }


def _new_stratum_bucket() -> dict:
    return {
        "sessions": 0,
        "episodes": 0,
        "passing_episodes": 0,
        "failing_episodes": 0,
        "verify_calls": 0,
        "failing_verify_calls": 0,
        "total_exposures": 0,
        "codes": {},
        "uncoded_subgroups": Counter(),
        "call_only_rows": [],
    }


def _summarize_call_only_rows(rows: Sequence[dict]) -> Optional[dict]:
    if not rows:
        return None
    hist: Counter = Counter()
    arms_map: Dict[Tuple[str, str, str], dict] = {}
    passing = 0
    turns = 0
    tool_calls = 0
    edit_calls = 0
    est_verify_calls = 0

    for r in rows:
        p = 1 if r.get("passed") else 0
        passing += p
        turns += int(r.get("turns") or 0)
        tool_calls += int(r.get("tool_calls") or 0)
        edit_calls += int(r.get("edit_calls") or 0)
        est_verify_calls += int(r.get("est_verify_calls") or 0)
        hist.update(r.get("tool_histogram") or {})

        key = (str(r.get("arm") or ""), str(r.get("eval_mode") or ""), str(r.get("executor") or ""))
        bucket = arms_map.setdefault(key, {
            "arm": key[0],
            "eval_mode": key[1],
            "executor": key[2],
            "rows": 0,
            "passing_rows": 0,
            "failing_rows": 0,
            "agent_turns": 0,
            "tool_calls": 0,
            "est_edit_calls": 0,
            "est_verify_calls": 0,
        })
        bucket["rows"] += 1
        bucket["passing_rows"] += p
        bucket["failing_rows"] += (1 - p)
        bucket["agent_turns"] += int(r.get("turns") or 0)
        bucket["tool_calls"] += int(r.get("tool_calls") or 0)
        bucket["est_edit_calls"] += int(r.get("edit_calls") or 0)
        bucket["est_verify_calls"] += int(r.get("est_verify_calls") or 0)

    return {
        "verify_outcomes_banked": False,
        "rows": len(rows),
        "passing_rows": passing,
        "failing_rows": len(rows) - passing,
        "agent_turns": turns,
        "tool_calls": tool_calls,
        "est_edit_calls": edit_calls,
        "est_verify_calls": est_verify_calls,
        "tool_histogram": dict(sorted(hist.items())),
        "arms": [arms_map[k] for k in sorted(arms_map.keys())],
    }


def aggregate_sessions(
    sessions: Sequence[Tuple[str, str, Sequence[tuple]]],
    min_exposures: int = 5,
    max_excerpts: int = DEFAULT_MAX_EXCERPTS,
    call_only_rows: Optional[Sequence[dict]] = None,
    skipped_attended_episodes: int = 0,
) -> dict:
    """Aggregate recovery statistics stratified by model (never pooling models)."""
    strata: Dict[str, dict] = {}

    for stratum, label, steps in sessions:
        st = strata.setdefault(stratum, _new_stratum_bucket())
        st["sessions"] += 1
        for start, end in segment_episodes(steps):
            outcome = analyze_episode(steps, start, end, session_label=label)
            if outcome.verify_count == 0:
                continue
            st["episodes"] += 1
            if outcome.passed_any:
                st["passing_episodes"] += 1
            else:
                st["failing_episodes"] += 1
            st["verify_calls"] += outcome.verify_count
            st["failing_verify_calls"] += outcome.fail_verify_count
            for exp in outcome.exposures:
                code = exp["code"]
                st["total_exposures"] += 1
                cs: CodeStats = st["codes"].get(code)
                if cs is None:
                    cs = CodeStats(code=code, phase=phase_for_code(code))
                    st["codes"][code] = cs
                cs.exposures += 1
                cs.raw_occurrences += exp["raw_occurrences"]
                cs.recovered_next += exp["recovered_next"]
                cs.passed_next += exp["passed_next"]
                cs.recovered_episode += exp["recovered_episode"]
                cs.abandoned += int(exp["abandoned"])
                if code == "UNCODED" and exp.get("uncoded_sig"):
                    st["uncoded_subgroups"][exp["uncoded_sig"]] += 1
                if exp["recovered_next"] == 0 and len(cs.excerpts) < max_excerpts:
                    cs.excerpts.append({
                        "session": os.path.basename(exp["session"]),
                        "error_excerpt": exp["error_excerpt"],
                        "next_edit": exp["next_edit"],
                        "abandoned": exp["abandoned"],
                    })

    for row in call_only_rows or []:
        st = strata.setdefault(row["stratum"], _new_stratum_bucket())
        st["call_only_rows"].append(row)

    result_strata = {}
    for stratum, st in sorted(strata.items()):
        rows = [cs.to_dict() for cs in st["codes"].values()]
        sort_key = lambda r: (r["next_attempt_recovery_rate"], -r["exposures"], r["code"])
        eligible = sorted([r for r in rows if r["exposures"] >= min_exposures], key=sort_key)
        appendix = sorted([r for r in rows if r["exposures"] < min_exposures], key=sort_key)
        for rank, r in enumerate(eligible, start=1):
            r["rank"] = rank
        entry = {
            "sessions": st["sessions"],
            "episodes": st["episodes"],
            "passing_episodes": st["passing_episodes"],
            "failing_episodes": st["failing_episodes"],
            "verify_calls": st["verify_calls"],
            "failing_verify_calls": st["failing_verify_calls"],
            "total_exposures": st["total_exposures"],
            "eligible": eligible,
            "appendix": appendix,
            "top5_lowest_recovery": [r["code"] for r in eligible[:5]],
            "uncoded_subgroups": [
                {"signature": sig, "exposures": cnt}
                for sig, cnt in st["uncoded_subgroups"].most_common(15)
            ],
        }
        co_summary = _summarize_call_only_rows(st["call_only_rows"])
        if co_summary is not None:
            entry["call_only_eval"] = co_summary
        result_strata[stratum] = entry

    out_report = {
        "min_exposures": min_exposures,
        "strata": result_strata,
    }
    if skipped_attended_episodes > 0:
        out_report["skipped_attended_episodes"] = skipped_attended_episodes
    return out_report


# ---------- Markdown rendering ----------

def _fmt_pct(rate: float) -> str:
    return f"{rate * 100:.1f}%"


def _fmt_ci(ci: Sequence[float]) -> str:
    return f"[{ci[0] * 100:.1f}%, {ci[1] * 100:.1f}%]"


def render_markdown(report: dict, primary_stratum: str = "ailang-12b-v1.1.0") -> str:
    """Render the Clause 3 ranked recovery report as Markdown."""
    min_exp = report["min_exposures"]
    strata = report["strata"]
    opus = strata.get("claude-opus")
    opus_by_code: Dict[str, dict] = {}
    if opus:
        for r in opus["eligible"] + opus["appendix"]:
            opus_by_code[r["code"]] = r

    lines = [
        "# Symbiosis Clause 3 — Per-Error-Code Recovery Baseline",
        "",
        f"- **Minimum exposures for routing**: `n >= {min_exp}`",
        "- **Anti-survivorship-bias**: includes both passing and failing/abandoned episodes.",
        "- **Metric**: `recovered_next` = next verification after >=1 `.ail` edit no longer emits `code` (abandonment = 0).",
    ]
    if report.get("skipped_attended_episodes"):
        lines.append(
            f"- **Attended World episodes quarantined (off-report)**: `{report['skipped_attended_episodes']}` "
            "(pass `--include-attended-episodes` during attended review only; keep unreviewed excerpts off git)."
        )
    lines += [
        "",
        "## Strata Summary",
        "",
        "| Stratum | Sessions | Episodes (pass / fail) | Verify calls (fail) | Exposures | Eligible codes |",
        "|---|---:|---:|---:|---:|---:|",
    ]
    for name, st in strata.items():
        lines.append(
            f"| `{name}` | {st['sessions']} | {st['episodes']} ({st['passing_episodes']} / {st['failing_episodes']}) "
            f"| {st['verify_calls']} ({st['failing_verify_calls']}) | {st['total_exposures']} | {len(st['eligible'])} |"
        )
    if not strata:
        lines.append("| *(none)* | 0 | 0 (0 / 0) | 0 (0) | 0 | 0 |")

    call_only_arms = []
    for name, st in strata.items():
        co = st.get("call_only_eval")
        if co:
            for arm in co.get("arms") or []:
                call_only_arms.append((name, arm))
    if call_only_arms:
        lines += [
            "",
            "## Call-Only Eval Rows (Tool Results Not Banked — Excluded from Recovery Denominators)",
            "",
            "| Stratum | Arm | Mode / Executor | Rows (pass / fail) | Turns | Tool calls | Edit calls | Est. verify calls |",
            "|---|---|---|---:|---:|---:|---:|---:|",
        ]
        for sname, arm in call_only_arms:
            lines.append(
                f"| `{sname}` | `{arm['arm']}` | {arm['eval_mode']} / {arm['executor']} "
                f"| {arm['rows']} ({arm['passing_rows']} / {arm['failing_rows']}) "
                f"| {arm['agent_turns']} | {arm['tool_calls']} | {arm['est_edit_calls']} | {arm['est_verify_calls']} |"
            )

    ordered_strata = list(strata.keys())
    if primary_stratum in ordered_strata:
        ordered_strata.remove(primary_stratum)
        ordered_strata.insert(0, primary_stratum)

    for name in ordered_strata:
        st = strata[name]
        lines += [
            "",
            f"## Stratum: `{name}`",
            "",
            f"### Ranked Recovery Table (`exposures >= {min_exp}`)",
            "",
            "| Rank | Code | Phase | Exposures | Next-attempt recovery | 95% Wilson CI | Full-pass next | Episode recovery | Opus next-attempt |",
            "|---:|---|---|---:|---:|---|---:|---:|---:|",
        ]
        if not st["eligible"]:
            lines.append(f"| — | *(no codes with exposures >= {min_exp})* | — | — | — | — | — | — | — |")
        for r in st["eligible"]:
            op = opus_by_code.get(r["code"])
            op_cell = f"{_fmt_pct(op['next_attempt_recovery_rate'])} ({op['recovered_next']}/{op['exposures']})" if op else "n/a"
            lines.append(
                f"| {r['rank']} | `{r['code']}` | {r['phase']} | {r['exposures']} "
                f"| {_fmt_pct(r['next_attempt_recovery_rate'])} ({r['recovered_next']}/{r['exposures']}) "
                f"| {_fmt_ci(r['wilson_ci_95'])} "
                f"| {_fmt_pct(r['full_pass_next_rate'])} "
                f"| {_fmt_pct(r['episode_recovery_rate'])} "
                f"| {op_cell} |"
            )

        if st["top5_lowest_recovery"]:
            lines += [
                "",
                f"**Top-5 routing candidates (`n >= {min_exp}`)**: "
                + ", ".join(f"`{c}`" for c in st["top5_lowest_recovery"]),
            ]

        if st["appendix"]:
            lines += [
                "",
                f"### Appendix (`exposures < {min_exp}`)",
                "",
                "| Code | Phase | Exposures | Next-attempt recovery | 95% Wilson CI | Episode recovery |",
                "|---|---|---:|---:|---|---:|",
            ]
            for r in st["appendix"]:
                lines.append(
                    f"| `{r['code']}` | {r['phase']} | {r['exposures']} "
                    f"| {_fmt_pct(r['next_attempt_recovery_rate'])} ({r['recovered_next']}/{r['exposures']}) "
                    f"| {_fmt_ci(r['wilson_ci_95'])} "
                    f"| {_fmt_pct(r['episode_recovery_rate'])} |"
                )

        if st["uncoded_subgroups"]:
            lines += [
                "",
                "### `UNCODED` Error Sub-Groups",
                "",
                "| Normalized first error line | Exposures |",
                "|---|---:|",
            ]
            for ug in st["uncoded_subgroups"]:
                sig = ug["signature"].replace("|", "\\|")
                lines.append(f"| `{sig}` | {ug['exposures']} |")

    return "\n".join(lines) + "\n"


# ---------- CLI ----------

def collect_sessions_and_call_only(
    args: argparse.Namespace,
) -> Tuple[List[Tuple[str, str, List[tuple]]], List[dict]]:
    sessions: List[Tuple[str, str, List[tuple]]] = []
    call_only_rows: List[dict] = []

    raw_eval_dirs = args.eval_dir or []
    if isinstance(raw_eval_dirs, str):
        raw_eval_dirs = [raw_eval_dirs] if raw_eval_dirs else []
    for ed in raw_eval_dirs:
        if not ed:
            continue
        s_list, co_list = load_eval_dir_all(os.path.expanduser(ed))
        sessions.extend(s_list)
        call_only_rows.extend(co_list)

    if args.chains_json:
        sessions.extend(load_chains_json(os.path.expanduser(args.chains_json)))

    for pattern in args.motoko_glob or []:
        for p in sorted(glob.glob(os.path.expanduser(pattern))):
            try:
                steps, inferred = parse_motoko_all(p)
            except OSError:
                continue
            if steps:
                sessions.append((normalize_stratum(inferred, p), p, steps))

    for pattern in args.pi_glob or []:
        for p in sorted(glob.glob(os.path.expanduser(pattern))):
            try:
                steps = parse_pi(p)
                inferred = _infer_model_from_jsonl(p)
            except OSError:
                continue
            if steps:
                sessions.append((normalize_stratum(inferred, p), p, steps))

    for pattern in args.claude_glob or []:
        for p in sorted(glob.glob(os.path.expanduser(pattern))):
            try:
                steps = parse_claude(p)
                inferred = _infer_model_from_jsonl(p)
            except OSError:
                continue
            if steps:
                sessions.append((normalize_stratum(inferred, p), p, steps))

    skipped_attended = 0
    include_attended = bool(getattr(args, "include_attended_episodes", False))
    for pattern in getattr(args, "acp_glob", None) or []:
        for p in sorted(glob.glob(os.path.expanduser(pattern))):
            try:
                steps, acp_info = parse_acp_all(p)
            except OSError:
                continue
            if is_attended_world_episode(
                episode_id=str(acp_info.get("episode") or ""),
                preset=str(acp_info.get("preset") or ""),
                explicit_attended=bool(acp_info.get("attended")),
                path=p,
            ) and not include_attended:
                skipped_attended += 1
                continue
            if steps:
                inferred = acp_info.get("model") or _infer_model_from_jsonl(p)
                sessions.append((normalize_stratum(inferred, p), p, steps))

    setattr(args, "_skipped_attended_episodes", skipped_attended)
    return sessions, call_only_rows


def collect_sessions(args: argparse.Namespace) -> List[Tuple[str, str, List[tuple]]]:
    """Backward-compatible wrapper returning full-result sessions."""
    sessions, _ = collect_sessions_and_call_only(args)
    return sessions


def build_arg_parser() -> argparse.ArgumentParser:
    ap = argparse.ArgumentParser(
        description="Measure per-error-code recovery rates from AILANG eval transcripts (Symbiosis Clause 3)."
    )
    ap.add_argument(
        "--eval-dir",
        action="append",
        default=[],
        help="Directory of eval-suite JSON/JSONL transcripts (may be passed multiple times, e.g. pilot7d)",
    )
    ap.add_argument("--chains-json", default="", help="Optional `ailang chains` JSON export file")
    ap.add_argument("--motoko-glob", action="append", default=[], help="Glob for motoko session JSONL files")
    ap.add_argument("--pi-glob", action="append", default=[], help="Glob for pi session JSONL files")
    ap.add_argument("--claude-glob", action="append", default=[], help="Glob for Claude Code session JSONL files")
    ap.add_argument(
        "--acp-glob",
        action="append",
        default=[],
        help="Glob for uniform World ACP `<episode>.transcript.jsonl` files (`session/update` stream)",
    )
    ap.add_argument(
        "--include-attended-episodes",
        action="store_true",
        help="Include attended/interactive World ACP episodes (`launch-*`); keep outputs off git until reviewed",
    )
    ap.add_argument("--min-exposures", type=int, default=5, help="Minimum exposures for routing eligibility (default: 5)")
    ap.add_argument("--primary-stratum", default="ailang-12b-v1.1.0", help="Primary model stratum to list first")
    ap.add_argument("--out-md", default="", help="Path to write Markdown report")
    ap.add_argument("--out-json", default="", help="Path to write JSON report")
    return ap


def main(argv: Optional[Sequence[str]] = None) -> int:
    args = build_arg_parser().parse_args(argv)
    sessions, call_only_rows = collect_sessions_and_call_only(args)
    report = aggregate_sessions(
        sessions,
        min_exposures=args.min_exposures,
        call_only_rows=call_only_rows,
        skipped_attended_episodes=int(getattr(args, "_skipped_attended_episodes", 0)),
    )
    md = render_markdown(report, primary_stratum=args.primary_stratum)

    if args.out_md:
        os.makedirs(os.path.dirname(os.path.abspath(args.out_md)), exist_ok=True)
        with open(args.out_md, "w") as fh:
            fh.write(md)
    if args.out_json:
        os.makedirs(os.path.dirname(os.path.abspath(args.out_json)), exist_ok=True)
        with open(args.out_json, "w") as fh:
            json.dump(report, fh, indent=2)
    if not args.out_md:
        sys.stdout.write(md)
    return 0


if __name__ == "__main__":
    sys.exit(main())
