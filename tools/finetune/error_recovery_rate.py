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
import hashlib
import json
import math
import os
import re
import shlex
import sys
from collections import Counter
from dataclasses import dataclass, field
from typing import Dict, Iterable, List, Optional, Sequence, Set, Tuple


def strip_meta(text: str) -> str:
    text = re.sub(r"<system-reminder>.*?</system-reminder>", "", text, flags=re.S)
    text = re.sub(r"<(command|local-command)[^>]*>.*?</\1[^>]*>", "", text, flags=re.S)
    return text.strip()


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


def map_claude(name: Optional[str], inp: dict, cwd: Optional[str]):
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


def _coerce_args_dict(a: object) -> dict:
    if isinstance(a, dict):
        return a
    if isinstance(a, str) and a.strip():
        try:
            parsed = json.loads(a)
            if isinstance(parsed, dict):
                return parsed
        except ValueError:
            pass
    return {}


def map_pi(name: Optional[str], a: object):
    d = _coerce_args_dict(a)
    if name in ("bash", "read", "write"):
        return name, d
    if name == "edit":
        return "edit", {"path": d.get("path"), "edits": d.get("edits") or []}
    if name in ("ailang_read", "ailang-read", "world_ailang-read"):
        return "read", {"path": d.get("path") or d.get("file")}
    if name in ("ailang_write", "ailang-write", "world_ailang-write"):
        return "write", {"path": d.get("path") or d.get("file"), "content": d.get("content", "")}
    if name in ("ailang_check", "ailang-check", "world_ailang-check"):
        target = d.get("path") or d.get("file") or ""
        return "bash", {"command": f"ailang check {target}".strip()}
    if name in ("ailang_verify", "ailang-verify", "world_ailang-verify"):
        target = d.get("path") or d.get("file") or ""
        return "bash", {"command": f"ailang verify {target}".strip()}
    if name in ("ailang_run", "ailang-run", "world_ailang-run"):
        target = d.get("path") or d.get("file") or ""
        return "bash", {"command": f"ailang run {target}".strip()}
    if name in ("ailang_test", "ailang-test", "world_ailang-test"):
        target = d.get("path") or d.get("file") or ""
        return "bash", {"command": f"ailang test {target}".strip()}
    if name in ("ailang_edit", "ailang-edit", "world_ailang-edit"):
        return "edit", {"path": d.get("path") or d.get("file"),
                        "edits": [{"oldText": d.get("old_text", ""), "newText": d.get("new_text", "")}]}
    return None


def map_motoko(name: Optional[str], a: object):
    d = _coerce_args_dict(a)
    if name in ("BashExec", "Bash", "Exec", "RunTests"):
        cmd = str(d.get("cmd") or d.get("command") or "").strip()
        raw_args = d.get("args")
        if isinstance(raw_args, list) and raw_args:
            parts = ([cmd] if cmd else []) + [str(x) for x in raw_args if x is not None]
            full_cmd = " ".join(parts)
        else:
            full_cmd = cmd or ("make test" if name == "RunTests" else "")
        return "bash", {"command": full_cmd}
    if name in ("ReadFile", "Read", "ailang_read", "ailang-read"):
        p = relpath(d.get("path") or d.get("file") or d.get("file_path"), None)
        return "read", {"path": p}
    if name in ("WriteFile", "Write", "CreateFile", "ailang_write", "ailang-write"):
        p = relpath(d.get("path") or d.get("file") or d.get("file_path"), None)
        return "write", {"path": p, "content": d.get("content", ""), "raw_tool": name}
    if name in ("EditFile", "Edit", "EditDecl", "StrReplace", "ReplaceInFile", "ailang_edit", "ailang-edit"):
        p = relpath(d.get("path") or d.get("file") or d.get("file_path"), None)
        raw_edits = d.get("edits")
        if isinstance(raw_edits, list) and raw_edits:
            edits = [
                {
                    "oldText": e.get("old") or e.get("oldText") or e.get("old_string") or e.get("old_text") or "",
                    "newText": e.get("new") or e.get("newText") or e.get("new_string") or e.get("new_text") or "",
                }
                for e in raw_edits
                if isinstance(e, dict)
            ]
        else:
            old = (
                d.get("old")
                or d.get("old_text")
                or d.get("old_string")
                or d.get("oldText")
                or d.get("search")
                or d.get("decl_name")
                or ""
            )
            new = (
                d.get("new")
                or d.get("new_text")
                or d.get("new_string")
                or d.get("newText")
                or d.get("replace")
                or d.get("content")
                or d.get("decl")
                or ""
            )
            edits = [{"oldText": old, "newText": new}]
        return "edit", {"path": p, "edits": edits, "raw_tool": name}
    if name in ("ListDir", "Ls"):
        return "bash", {"command": f"ls {relpath(d.get('path') or '.', None)}"}
    if name in ("ailang_check", "ailang-check"):
        target = relpath(d.get("path") or d.get("file") or d.get("package") or "", None) or ""
        return "bash", {"command": f"ailang check {target}".strip()}
    if name in ("ailang_verify", "ailang-verify"):
        target = relpath(d.get("path") or d.get("file") or d.get("package") or "", None) or ""
        return "bash", {"command": f"ailang verify {target}".strip()}
    if name in ("ailang_run", "ailang-run"):
        target = relpath(d.get("path") or d.get("file") or "", None) or ""
        return "bash", {"command": f"ailang run {target}".strip()}
    if name in ("ailang_test", "ailang-test"):
        target = relpath(d.get("path") or d.get("file") or d.get("package") or "", None) or ""
        return "bash", {"command": f"ailang test {target}".strip()}
    if name in ("ailang_cli", "ailang-cli"):
        op = str(d.get("op") or d.get("command") or "").strip()
        rest = " ".join(str(x) for x in (d.get("args") or []) if x is not None)
        return "bash", {"command": f"ailang {op} {rest}".strip()}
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
VERIFY_RE = re.compile(r"(^|[;&|(\s])ailang\s+(check|run|test|verify|ai-check)\b")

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
    lines = [ln.strip() for ln in (output or "").splitlines() if ln.strip()]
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


LATEST_AILANG_RELEASE_BY_SIZE: Dict[str, str] = {
    "12b": "v1.1.0",
}

TRAINED_SLUG_RE = re.compile(
    r"(?:marked|sunholo)/ailang-(?:[a-z0-9._]+-)*?"
    r"(?P<size>\d+b(?:-a\d+b)?)"
    r"(?P<variant>-(?:mlx-4bit|nvfp4|mxfp8))?"
    r"(?::(?P<tag>[a-z0-9._-]+))?"
    r"(?=$|[\s/\"',;)])"
)

CANONICAL_AILANG_RE = re.compile(
    r"\bailang-(?P<size>\d+b(?:-a\d+b)?)-(?P<ver>v\d+\.\d+\.\d+(?:-[a-z0-9._-]+)?)\b"
)

WRITE_EDIT_EXPLICIT_REFUSAL_RE = re.compile(
    r"(?:^\s*(?:Error:\s*)?(?:WriteFile|EditFile|EditDecl)\s+refused\b)"
    r"|(?:^\s*EditFile:\s*`?old`?\s+matched\b)"
    r"|(?:\bedit did NOT modify\b)"
    r"|(?:\bCould not find the exact text\b)"
    r"|(?:\bNo changes made to\b)"
    r"|(?:\bdenied_by_policy\b)",
    flags=re.I | re.M,
)

WRITE_EDIT_FS_REFUSAL_RE = re.compile(
    r"\b(?:Operation not permitted|Permission denied|EPERM|EACCES|EROFS|"
    r"Read-only file system|Is a directory|outside workspace|outside sandbox)\b",
    flags=re.I,
)

INLINE_CHECK_OK_RE = re.compile(r"ailang check:\s*(?:OK\b|✓)", flags=re.I)
INLINE_CHECK_FAIL_RE = re.compile(r"ailang check:\s*(?:FAILED\b|✗)[^\n]*\n?(.*)", flags=re.I | re.S)
INLINE_FMT_PARSE_FAIL_RE = re.compile(r"fmt:\s*NOT formatted[^\n]*\n+(.*)", flags=re.I | re.S)
MICRORAG_TAIL_RE = re.compile(r"\n*\[μRAG auto-injected for next turn\]:.*$", flags=re.S)


def _match_trained_ailang_stratum(text: str) -> Optional[str]:
    """Match trained AILANG model slugs/tags (marked/ailang-*, Sunholo/ailang-*, p5g2*)."""
    s = (text or "").strip().lower()
    if not s:
        return None

    m = TRAINED_SLUG_RE.search(s)
    if m:
        size = m.group("size")
        variant = m.group("variant") or ""
        if variant == "-mxfp8":
            variant = ""
        tag = (m.group("tag") or "").strip()
        default_ver = LATEST_AILANG_RELEASE_BY_SIZE.get(size, "v1.0.0")

        if not tag or tag in ("latest", "mxfp8"):
            return f"ailang-{size}-{default_ver}{variant}"
        if tag == "nvfp4":
            return f"ailang-{size}-{default_ver}-nvfp4"
        if re.match(r"^v\d+\.\d+\.\d+(?:-[a-z0-9._-]+)?$", tag):
            clean_tag = tag[:-6] if tag.endswith("-mxfp8") else tag
            if variant and not clean_tag.endswith(variant):
                clean_tag = f"{clean_tag}{variant}"
            return f"ailang-{size}-{clean_tag}"
        # Scrub base-model brand if any custom tag ever included it (D-FT-23)
        safe_tag = tag.replace("gemma", "base")
        return f"ailang-{size}-{safe_tag}"

    cm = CANONICAL_AILANG_RE.search(s)
    if cm:
        ver = cm.group("ver")
        if ver.endswith("-mxfp8"):
            ver = ver[:-6]
        return f"ailang-{cm.group('size')}-{ver}"

    # Internal pilot / eval-suite aliases (check nvfp4 before generic g2d/g2c/g2e)
    if any(k in s for k in ("p5g2d-nvfp4", "g2d-nvfp4", "g2d_motoko_nvfp4")):
        return "ailang-12b-v1.1.0-nvfp4"
    if any(k in s for k in ("p5g2d", "g2d")):
        return "ailang-12b-v1.1.0"
    if any(k in s for k in ("p5g2c-nvfp4", "g2c-nvfp4")):
        return "ailang-12b-v1.0.0-nvfp4"
    if any(k in s for k in ("p5g2c", "g2c")):
        return "ailang-12b-v1.0.0"
    if any(k in s for k in ("p5g2e-nvfp4", "g2e-nvfp4")):
        return "ailang-12b-v1.2.0-nvfp4"
    if any(k in s for k in ("p5g2e", "g2e")):
        return "ailang-12b-v1.2.0"
    return None


def _match_frontier_stratum(text: str) -> Optional[str]:
    s = (text or "").strip().lower()
    if not s:
        return None
    if "opus" in s:
        return "claude-opus"
    if "sonnet" in s:
        return "claude-sonnet"
    if "haiku" in s:
        return "claude-haiku"
    return None


def normalize_stratum(raw_model: Optional[str], path: str = "") -> str:
    """Normalize model identifier into a clean display stratum (obeying D-FT-23)."""
    trained_from_model = _match_trained_ailang_stratum(raw_model or "")
    if trained_from_model:
        return trained_from_model

    frontier_from_model = _match_frontier_stratum(raw_model or "")
    if frontier_from_model:
        return frontier_from_model

    # Only fall back to path hints when raw_model is absent or a generic placeholder
    cleaned_raw = (raw_model or "").strip().lower()
    if not cleaned_raw or cleaned_raw in ("motoko", "motoko-agent", "pi", "claude", "unknown"):
        trained_from_path = _match_trained_ailang_stratum(path or "")
        if trained_from_path:
            return trained_from_path
        frontier_from_path = _match_frontier_stratum(path or "")
        if frontier_from_path:
            return frontier_from_path

    if cleaned_raw:
        # D-FT-23: never emit "gemma" in display stratum names
        if "gemma" in cleaned_raw:
            if "12b" in cleaned_raw:
                return "base-12b-untrained"
            return "base-untrained"
        return cleaned_raw

    trained_from_path = _match_trained_ailang_stratum(path or "")
    if trained_from_path:
        return trained_from_path
    frontier_from_path = _match_frontier_stratum(path or "")
    if frontier_from_path:
        return frontier_from_path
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


def extract_codes_from_output(output: str, is_error: bool) -> Tuple[bool, List[str], Counter, Optional[str]]:
    """Classify a verification tool output.

    Returns (passed, unique_codes, raw_counts, uncoded_sig).
    - passed is True iff not is_error and ERRTXT_RE does not match output.
    - Handles structured JSON check payloads (`{"passed": true/false}`, `{"ok": true/false}`).
    - When passed is False, unique_codes is sorted deduplicated error codes
      (or ['UNCODED'] if no registered code matched).
    """
    text = MICRORAG_TAIL_RE.sub("", output or "")
    stripped = text.strip()
    if stripped.startswith("{") and stripped.endswith("}"):
        try:
            d = json.loads(stripped)
        except ValueError:
            d = None
        if isinstance(d, dict):
            json_ok = None
            if isinstance(d.get("ok"), bool):
                json_ok = d["ok"]
            elif isinstance(d.get("passed"), bool):
                json_ok = d["passed"]
            elif isinstance(d.get("check"), dict) and isinstance(d["check"].get("passed"), bool):
                json_ok = d["check"]["passed"]
            if json_ok is True and not is_error and not CODE_RE.search(text):
                return True, [], Counter(), None
            if json_ok is False:
                is_error = True

    raw_matches = CODE_RE.findall(text)
    has_err = bool(is_error) or bool(raw_matches) or bool(ERRTXT_RE.search(text))
    if not has_err:
        return True, [], Counter(), None
    if raw_matches:
        counts = Counter(raw_matches)
        return False, sorted(counts.keys()), counts, None
    return False, ["UNCODED"], Counter({"UNCODED": 1}), normalize_uncoded_line(text)


# ---------- Session & transcript parsers ----------

def _infer_model_from_jsonl(path: str) -> Optional[str]:
    """Best-effort model detection from JSONL session metadata."""
    try:
        with open(path, errors="replace") as fh:
            for idx, line in enumerate(fh):
                if idx > 80:
                    break
                try:
                    d = json.loads(line)
                except ValueError:
                    continue
                if not isinstance(d, dict):
                    continue
                for candidate in (
                    d.get("model"),
                    (d.get("message") or {}).get("model") if isinstance(d.get("message"), dict) else None,
                    (d.get("meta") or {}).get("model") if isinstance(d.get("meta"), dict) else None,
                    (d.get("config") or {}).get("model") if isinstance(d.get("config"), dict) else None,
                ):
                    if isinstance(candidate, str) and candidate.strip():
                        return candidate.strip()
    except OSError:
        return None
    return None


def _extract_motoko_result_fields(r: dict) -> Tuple[Optional[str], str, bool, dict]:
    """Extract (call_id, text_output, is_error, meta) from one motoko tool result entry."""
    pl = r.get("payload") if isinstance(r.get("payload"), dict) else {}
    cid = r.get("tool_call_id") or r.get("id") or pl.get("tool_call_id") or pl.get("id")

    stdout = r.get("stdout") if isinstance(r.get("stdout"), str) and r.get("stdout") else (pl.get("stdout") or "")
    stderr = r.get("stderr") if isinstance(r.get("stderr"), str) and r.get("stderr") else (pl.get("stderr") or "")
    if stdout and stderr and not str(stdout).endswith("\n"):
        out = f"{stdout}\n{stderr}"
    else:
        out = f"{stdout or ''}{stderr or ''}"

    if not out.strip():
        for cand in (
            r.get("output"),
            r.get("content"),
            r.get("message"),
            pl.get("content"),
            pl.get("message"),
            pl.get("output"),
            pl.get("diagnostics"),
            pl.get("errors"),
        ):
            if isinstance(cand, str) and cand.strip():
                out = cand
                break
            if isinstance(cand, (dict, list)) and cand:
                out = json.dumps(cand)
                break
        if not out.strip():
            for err_cand in (r.get("error"), pl.get("error")):
                if isinstance(err_cand, str) and err_cand.strip():
                    out = err_cand
                    break

    raw_exit = r.get("exit_code") if r.get("exit_code") is not None else pl.get("exit_code", 0)
    try:
        exit_code = int(raw_exit or 0)
    except (TypeError, ValueError):
        exit_code = 1
    denied = bool(r.get("denied_by_policy")) or bool(pl.get("denied_by_policy"))
    is_err = (
        (exit_code != 0)
        or denied
        or bool(r.get("is_error"))
        or (pl.get("error") is True)
        or (isinstance(pl.get("error"), str) and bool(pl.get("error").strip()))
    )
    meta = {
        "denied_by_policy": denied,
        "tool": r.get("tool") or pl.get("tool"),
        "typecheck": r.get("typecheck") or pl.get("typecheck"),
    }
    return cid, str(out), is_err, meta


def _parse_motoko_objs(parsed_objs: Sequence[dict], initial_user: str) -> Tuple[List[tuple], Optional[str]]:
    """Convert parsed motoko v1/v2 JSONL event dicts into canonical steps."""
    steps: List[tuple] = [("user", initial_user)]
    model: Optional[str] = None
    dp7_seq = 0

    for d in parsed_objs:
        if model is None and isinstance(d.get("model"), str) and d["model"].strip():
            model = d["model"].strip()
        t = d.get("type")
        if t == "user_prompt" and isinstance(d.get("content"), str) and d["content"].strip():
            steps.append(("user", strip_meta(d["content"])))
        elif t in ("native_tool_calls", "ext_tool_calls"):
            raw_calls = d.get("tool_calls")
            if not isinstance(raw_calls, list):
                continue
            calls = []
            for tc in raw_calls:
                if not isinstance(tc, dict):
                    continue
                tname = tc.get("tool") or tc.get("name")
                targs = tc.get("arguments") if "arguments" in tc else tc.get("input")
                mp = map_motoko(tname, targs)
                tc_id = tc.get("id") or tc.get("tool_call_id")
                calls.append(None if mp is None else {"id": tc_id, "name": mp[0], "args": mp[1]})
            if calls:
                steps.append(("assistant", "", calls))
        elif t in ("native_tool_results", "ext_tool_results"):
            raw_results = d.get("results")
            if not isinstance(raw_results, list):
                continue
            for r in raw_results:
                if not isinstance(r, dict):
                    continue
                cid, out, is_err, meta = _extract_motoko_result_fields(r)
                steps.append(("tool", cid, out, is_err, meta))
        elif t == "dp7_verifier_rejected":
            errs = str(d.get("errors") or "").strip()
            # Only treat SolverJudge/dp7 rejections as compiler verify failures when they carry
            # an AILANG diagnostic (ignore task-level bounces such as remaining todo stubs or missing checkpoint).
            if errs and (CODE_RE.search(errs) or "ailang check" in errs.lower() or ERRTXT_RE.search(errs)):
                dp7_seq += 1
                syn_id = f"_dp7_{dp7_seq}"
                steps.append(("assistant", "", [{"id": syn_id, "name": "bash", "args": {"command": "ailang check"}}]))
                steps.append(("tool", syn_id, errs, True, {"source": "dp7_verifier_rejected"}))

    return steps, model


def parse_motoko_all(path: str) -> Tuple[List[tuple], Optional[str]]:
    """Parse any motoko session JSONL (benchmark OR package/chess), without dropping unknown bids."""
    base = os.path.basename(path)
    stem = base[:-6] if base.endswith(".jsonl") else os.path.splitext(base)[0]
    bid = re.sub(r"^session_|_[0-9a-f]{8}$", "", stem)
    parsed_objs: List[dict] = []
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
                parsed_objs.append(d)
    return _parse_motoko_objs(parsed_objs, f"motoko:{bid}")


MOTOKO_EVENT_TYPES = frozenset({
    "native_tool_calls",
    "native_tool_results",
    "ext_tool_calls",
    "ext_tool_results",
    "ext_tool_handled",
    "dp7_verifier_rejected",
    "v2_mode",
    "run_summary",
})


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
    for d in parsed_objs[:80]:
        for cand in (
            d.get("model"),
            (d.get("message") or {}).get("model") if isinstance(d.get("message"), dict) else None,
        ):
            if isinstance(cand, str) and cand.strip():
                model = cand.strip()
                break
        if model:
            break

    # Detect motoko v1/v2 format
    types = {d.get("type") for d in parsed_objs}
    if types & MOTOKO_EVENT_TYPES:
        steps, mk_model = _parse_motoko_objs(parsed_objs, "eval-transcript")
        return steps, (mk_model or model)

    # Pi format has message.role in ("user", "assistant", "toolResult")
    if any(isinstance(d.get("message"), dict) and d["message"].get("role") == "toolResult" for d in parsed_objs):
        steps = []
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


def _parse_motoko_call_only_transcript(transcript: str) -> Tuple[Counter, int, int]:
    """Parse Motoko executor's compact call-only `agent_transcript` lines (`tool_call: <Tool> <json>`).

    Returns (tool_histogram, ail_edit_calls, verify_capable_calls).
    Note: verify outcomes/error codes are NOT present in call-only transcripts.
    """
    hist: Counter = Counter()
    edit_calls = 0
    verify_calls = 0
    for raw_line in (transcript or "").splitlines():
        line = raw_line.strip()
        if not line.startswith("tool_call:"):
            continue
        body = line[len("tool_call:"):].strip()
        if not body:
            continue
        parts = body.split(" ", 1)
        tname = parts[0]
        arg_text = parts[1].strip() if len(parts) > 1 else ""
        hist[tname] += 1

        # Best-effort parse of truncated JSON arguments (`…(+N bytes)` suffix when truncated)
        parsed_args: dict = {}
        if arg_text.startswith("{"):
            clean_json = re.sub(r"…\(\+\d+\s+bytes\)\s*$", "", arg_text)
            try:
                cand = json.loads(clean_json)
                if isinstance(cand, dict):
                    parsed_args = cand
            except ValueError:
                pm = re.search(r'"(?:path|file)"\s*:\s*"([^"]+)"', clean_json)
                if pm:
                    parsed_args["path"] = pm.group(1)
                cm = re.search(r'"(?:cmd|command)"\s*:\s*"([^"]+)"', clean_json)
                if cm:
                    parsed_args["cmd"] = cm.group(1)

        mp = map_motoko(tname, parsed_args)
        if mp is None:
            continue
        m_kind, m_args = mp
        if m_kind in ("write", "edit"):
            target_path = m_args.get("path")
            # When truncated JSON hid "path" on WriteFile/EditFile, benchmark eval rows target .ail
            if is_ail(target_path) or (target_path is None and ".ail" in arg_text):
                edit_calls += 1
                # In motoko's ollama_12b profile, WriteFile/EditFile on .ail runs inline `ailang check`
                verify_calls += 1
        elif m_kind == "bash":
            cmd = m_args.get("command", "")
            if VERIFY_RE.search(cmd) or (tname in ("BashExec", "Bash", "Exec") and '"ailang"' in arg_text):
                verify_calls += 1
    return hist, edit_calls, verify_calls


def _extract_call_only_eval_row(r: dict, path: str, eval_dir: str) -> Optional[dict]:
    """Extract call-level telemetry from an `eval-suite` RunMetrics JSON row lacking tool results."""
    if not isinstance(r.get("id"), str) or not isinstance(r.get("model"), str):
        return None
    if not any(k in r for k in ("stdout_ok", "compile_ok", "agent_tool_calls", "agent_transcript", "eval_mode")):
        return None
    lang = str(r.get("lang") or "").strip().lower()
    if lang and lang != "ailang":
        return None

    stratum = normalize_stratum(r.get("model"), path)
    rel_dir = os.path.relpath(os.path.dirname(path), eval_dir)
    suite = os.path.basename(os.path.normpath(eval_dir)) if rel_dir == "." else rel_dir
    eval_mode = str(r.get("eval_mode") or "").strip().lower()
    if not eval_mode:
        eval_mode = "agent" if (r.get("executor") or r.get("agent_turns") or r.get("agent_tool_calls")) else "standard"
    executor = str(r.get("executor") or ("standard" if eval_mode == "standard" else "unknown")).strip()

    transcript = r.get("agent_transcript") if isinstance(r.get("agent_transcript"), str) else ""
    tr_hist, tr_edits, tr_verifies = _parse_motoko_call_only_transcript(transcript)

    raw_hist = r.get("agent_tool_histogram")
    hist: Counter = Counter()
    if isinstance(raw_hist, dict) and raw_hist:
        for k, v in raw_hist.items():
            try:
                hist[str(k)] += int(v)
            except (TypeError, ValueError):
                continue
    elif tr_hist:
        hist = tr_hist

    tool_calls = int(r.get("agent_tool_calls") or sum(hist.values()) or 0)
    turns = int(r.get("agent_turns") or (1 + int(bool(r.get("repair_used"))) if eval_mode == "standard" else 0))

    if tr_hist:
        edit_calls = tr_edits
        verify_calls = tr_verifies
    else:
        edit_calls = sum(
            hist.get(k, 0)
            for k in ("WriteFile", "EditFile", "EditDecl", "write", "edit", "ailang_write", "ailang_edit")
        )
        verify_calls = sum(
            hist.get(k, 0)
            for k in ("ailang_check", "ailang_run", "ailang_verify", "ailang_test", "bash", "BashExec")
        )

    return {
        "stratum": stratum,
        "suite": suite,
        "executor": executor,
        "eval_mode": eval_mode,
        "id": r["id"],
        "stdout_ok": bool(r.get("stdout_ok")),
        "compile_ok": bool(r.get("compile_ok")),
        "turns": turns,
        "tool_calls": tool_calls,
        "tool_histogram": dict(hist),
        "edit_calls": edit_calls,
        "verify_capable_calls": verify_calls,
        "repair_used": bool(r.get("repair_used")),
        "repair_ok": bool(r.get("repair_ok")),
    }


def _steps_have_tool_results(steps: Sequence[tuple]) -> bool:
    return any(len(s) >= 4 and s[0] == "tool" for s in steps)


def load_eval_dir_with_call_only(eval_dir: str) -> Tuple[List[Tuple[str, str, List[tuple]]], List[dict]]:
    """Load full-result sessions AND call-only eval rows (e.g. pilot7d) from an eval directory."""
    sessions: List[Tuple[str, str, List[tuple]]] = []
    call_only_rows: List[dict] = []
    if not eval_dir or not os.path.isdir(eval_dir):
        return sessions, call_only_rows

    suites_with_banked_jsonl: Set[str] = set()
    for p in sorted(glob.glob(os.path.join(eval_dir, "**", "*.jsonl"), recursive=True)):
        try:
            with open(p, errors="replace") as fh:
                steps, inferred = parse_jsonl_lines_auto(fh)
        except OSError:
            continue
        if not steps or not _steps_have_tool_results(steps):
            continue
        stratum = normalize_stratum(inferred, p)
        label = os.path.relpath(p, eval_dir)
        sessions.append((stratum, label, steps))
        # Mark parent suite dir (e.g. `<suite>/sessions/session_*.jsonl` -> `<suite>`)
        rel_parent = os.path.relpath(os.path.dirname(p), eval_dir)
        suites_with_banked_jsonl.add(rel_parent)
        if os.path.basename(rel_parent) in ("sessions", "motoko_sessions", "logfile"):
            suites_with_banked_jsonl.add(os.path.dirname(rel_parent) or ".")

    for p in sorted(glob.glob(os.path.join(eval_dir, "**", "*.json"), recursive=True)):
        try:
            with open(p, errors="replace") as fh:
                r = json.load(fh)
        except (OSError, ValueError):
            continue
        if not isinstance(r, dict):
            continue
        lang = str(r.get("lang") or "").strip().lower()
        if lang and lang != "ailang":
            continue
        transcript = r.get("agent_transcript") or r.get("transcript")
        if isinstance(transcript, str) and transcript.strip():
            steps, inferred = parse_jsonl_lines_auto(transcript.splitlines())
            if steps and _steps_have_tool_results(steps):
                stratum = normalize_stratum(r.get("model") or inferred, p)
                label = os.path.relpath(p, eval_dir)
                sessions.append((stratum, label, steps))
                continue

        rel_suite = os.path.relpath(os.path.dirname(p), eval_dir)
        if rel_suite in suites_with_banked_jsonl:
            # Tool-result JSONL sessions are already banked alongside this suite's summary JSONs.
            continue
        call_row = _extract_call_only_eval_row(r, p, eval_dir)
        if call_row is not None:
            call_only_rows.append(call_row)

    return sessions, call_only_rows


def load_eval_dir(eval_dir: str) -> List[Tuple[str, str, List[tuple]]]:
    """Load full-result sessions from an eval_results directory (backward-compatible wrapper)."""
    sessions, _ = load_eval_dir_with_call_only(eval_dir)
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


def _classify_write_edit_result(
    out: str,
    is_err: bool,
    meta: Optional[dict] = None,
) -> Tuple[bool, Optional[Tuple[bool, List[str], Counter, Optional[str], str, str]]]:
    """Classify a `write`/`edit` tool result on an `.ail` path.

    Returns (is_refusal, inline_verify) where:
    - `is_refusal == True` means the write/edit was rejected before modifying the file
      (policy denial, sandbox EPERM, read-before-overwrite guard, EditFile 0-match refusal):
      it is NEITHER an `.ail` edit NOR a verification event.
    - `inline_verify` is None for plain writes/edits without an inline check hook, or
      `(passed, codes, raw_counts, uncoded_sig, cmd_label, diag_output)` when an extension
      (`motoko-ext-ailang-tools` / `eval-ailang-12b.ts`) ran `ailang check` inline.
    """
    meta = meta or {}
    if meta.get("denied_by_policy"):
        return True, None

    clean_out = MICRORAG_TAIL_RE.sub("", out or "")
    # Explicit write/edit refusals come first so echoed file contents inside a refusal
    # (e.g. `WriteFile refused: ... <existing content>`) can never masquerade as a check verdict.
    if WRITE_EDIT_EXPLICIT_REFUSAL_RE.search(clean_out):
        return True, None

    # 1. Explicit inline `ailang check: FAILED` / `ailang check: ✗`
    m_fail = INLINE_CHECK_FAIL_RE.search(clean_out)
    if m_fail:
        diag = (m_fail.group(1) or "").strip() or clean_out
        _, codes, raw_counts, uncoded_sig = extract_codes_from_output(diag, is_error=True)
        return False, (False, codes, raw_counts, uncoded_sig, "inline:ailang check", diag)

    # 2. Explicit inline `ailang check: OK` / `ailang check: ✓`
    if INLINE_CHECK_OK_RE.search(clean_out):
        return False, (True, [], Counter(), None, "inline:ailang check", clean_out)

    # 3. Inline `fmt: NOT formatted — the file does not parse yet:` on `.ail` write/edit
    m_fmt = INLINE_FMT_PARSE_FAIL_RE.search(clean_out)
    if m_fmt:
        diag = (m_fmt.group(1) or "").strip() or clean_out
        _, codes, raw_counts, uncoded_sig = extract_codes_from_output(diag, is_error=True)
        return False, (False, codes, raw_counts, uncoded_sig, "inline:fmt parse check", diag)

    # 4. Structured `payload.typecheck` field from motoko extension result
    tc_meta = meta.get("typecheck")
    if isinstance(tc_meta, dict):
        tc_ok = tc_meta.get("ok") if isinstance(tc_meta.get("ok"), bool) else tc_meta.get("passed")
        if tc_ok is True:
            return False, (True, [], Counter(), None, "inline:payload.typecheck", clean_out)
        if tc_ok is False:
            diag = str(
                tc_meta.get("stderr")
                or tc_meta.get("error")
                or tc_meta.get("errors")
                or tc_meta.get("message")
                or json.dumps(tc_meta)
            )
            _, codes, raw_counts, uncoded_sig = extract_codes_from_output(diag, is_error=True)
            return False, (False, codes, raw_counts, uncoded_sig, "inline:payload.typecheck", diag)

    # 5. Filesystem / OS / tool-error refusals on WriteFile / EditFile (not compiler verifies!)
    if is_err or WRITE_EDIT_FS_REFUSAL_RE.search(clean_out):
        return True, None

    return False, None


def analyze_episode(steps: Sequence[tuple], start: int, end: int, session_label: str = "") -> EpisodeOutcome:
    """Extract all exposures and recovery outcomes for a single episode slice."""
    calls_by_id: Dict[str, Tuple[int, dict]] = {}
    tool_ids_with_results: Set[str] = {
        s[1] for i in range(start, end) for s in [steps[i]]
        if s[0] == "tool" and len(s) >= 4 and s[1] is not None
    }
    timeline: List[Tuple[str, object]] = []  # ("ail_edit", summary) | ("verify", VerifyEvent)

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
                # Only emit ail_edit immediately if the transcript lacks a matching tool result step;
                # otherwise wait for the tool result so refused WriteFile/EditFile calls are excluded
                # and inline `ext_tool` checks land right after their edit.
                if (
                    c.get("name") in ("write", "edit")
                    and is_ail((c.get("args") or {}).get("path"))
                    and (cid is None or cid not in tool_ids_with_results)
                ):
                    timeline.append(("ail_edit", _summarize_ail_edit(c)))
        elif kind == "tool":
            cid, out, is_err = s[1], s[2], bool(s[3])
            meta = s[4] if len(s) >= 5 and isinstance(s[4], dict) else {}
            if cid not in calls_by_id:
                continue
            _, c = calls_by_id[cid]
            cname = c.get("name")
            cargs = c.get("args") or {}
            if cname in ("write", "edit") and is_ail(cargs.get("path")):
                is_refusal, inline_v = _classify_write_edit_result(out or "", is_err, meta)
                if is_refusal:
                    continue
                timeline.append(("ail_edit", _summarize_ail_edit(c)))
                if inline_v is not None:
                    passed, codes, raw_counts, uncoded_sig, v_cmd, v_out = inline_v
                    timeline.append((
                        "verify",
                        VerifyEvent(
                            step_idx=i,
                            cmd=f"{v_cmd} {cargs.get('path', '')}".strip(),
                            output=v_out,
                            is_error=not passed,
                            passed=passed,
                            codes=codes,
                            raw_counts=raw_counts,
                            uncoded_sig=uncoded_sig,
                        ),
                    ))
            elif cname == "bash":
                if meta.get("denied_by_policy"):
                    continue
                cmd = cargs.get("command", "")
                if VERIFY_RE.search(cmd):
                    passed, codes, raw_counts, uncoded_sig = extract_codes_from_output(out, is_err)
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


def aggregate_call_only_rows(call_only_rows: Sequence[dict]) -> Dict[str, dict]:
    """Aggregate call-level counts from eval-suite rows lacking tool results (e.g. pilot7d)."""
    grouped: Dict[str, dict] = {}
    for row in call_only_rows:
        stratum = row["stratum"]
        suite = row["suite"]
        st = grouped.setdefault(
            stratum,
            {
                "rows": 0,
                "passed_rows": 0,
                "compile_ok_rows": 0,
                "turns": 0,
                "tool_calls": 0,
                "edit_calls": 0,
                "verify_capable_calls": 0,
                "tool_histogram": Counter(),
                "suites": {},
            },
        )
        st["rows"] += 1
        st["passed_rows"] += int(bool(row.get("stdout_ok")))
        st["compile_ok_rows"] += int(bool(row.get("compile_ok")))
        st["turns"] += int(row.get("turns") or 0)
        st["tool_calls"] += int(row.get("tool_calls") or 0)
        st["edit_calls"] += int(row.get("edit_calls") or 0)
        st["verify_capable_calls"] += int(row.get("verify_capable_calls") or 0)
        st["tool_histogram"].update(row.get("tool_histogram") or {})

        su = st["suites"].setdefault(
            suite,
            {
                "suite": suite,
                "executor": row.get("executor") or "unknown",
                "eval_mode": row.get("eval_mode") or "unknown",
                "rows": 0,
                "passed_rows": 0,
                "compile_ok_rows": 0,
                "turns": 0,
                "tool_calls": 0,
                "edit_calls": 0,
                "verify_capable_calls": 0,
                "repair_used_rows": 0,
                "repair_ok_rows": 0,
                "tool_histogram": Counter(),
            },
        )
        su["rows"] += 1
        su["passed_rows"] += int(bool(row.get("stdout_ok")))
        su["compile_ok_rows"] += int(bool(row.get("compile_ok")))
        su["turns"] += int(row.get("turns") or 0)
        su["tool_calls"] += int(row.get("tool_calls") or 0)
        su["edit_calls"] += int(row.get("edit_calls") or 0)
        su["verify_capable_calls"] += int(row.get("verify_capable_calls") or 0)
        su["repair_used_rows"] += int(bool(row.get("repair_used")))
        su["repair_ok_rows"] += int(bool(row.get("repair_ok")))
        su["tool_histogram"].update(row.get("tool_histogram") or {})

    out: Dict[str, dict] = {}
    for stratum, st in sorted(grouped.items()):
        suites_list = []
        for sname, su in sorted(st["suites"].items()):
            pass_rate = (su["passed_rows"] / su["rows"]) if su["rows"] else 0.0
            suites_list.append({
                "suite": sname,
                "executor": su["executor"],
                "eval_mode": su["eval_mode"],
                "rows": su["rows"],
                "passed_rows": su["passed_rows"],
                "pass_rate": round(pass_rate, 4),
                "compile_ok_rows": su["compile_ok_rows"],
                "turns": su["turns"],
                "tool_calls": su["tool_calls"],
                "edit_calls": su["edit_calls"],
                "verify_capable_calls": su["verify_capable_calls"],
                "repair_used_rows": su["repair_used_rows"],
                "repair_ok_rows": su["repair_ok_rows"],
                "tool_histogram": dict(sorted(su["tool_histogram"].items())),
                "tool_results_kept": False,
            })
        pass_rate = (st["passed_rows"] / st["rows"]) if st["rows"] else 0.0
        out[stratum] = {
            "rows": st["rows"],
            "passed_rows": st["passed_rows"],
            "pass_rate": round(pass_rate, 4),
            "compile_ok_rows": st["compile_ok_rows"],
            "turns": st["turns"],
            "tool_calls": st["tool_calls"],
            "edit_calls": st["edit_calls"],
            "verify_capable_calls": st["verify_capable_calls"],
            "tool_histogram": dict(sorted(st["tool_histogram"].items())),
            "tool_results_kept": False,
            "suites": suites_list,
        }
    return out


def aggregate_sessions(
    sessions: Sequence[Tuple[str, str, Sequence[tuple]]],
    min_exposures: int = 5,
    max_excerpts: int = DEFAULT_MAX_EXCERPTS,
    call_only_rows: Optional[Sequence[dict]] = None,
) -> dict:
    """Aggregate recovery statistics stratified by model (never pooling models)."""
    strata: Dict[str, dict] = {}

    for stratum, label, steps in sessions:
        st = strata.setdefault(
            stratum,
            {
                "sessions": 0,
                "episodes": 0,
                "passing_episodes": 0,
                "failing_episodes": 0,
                "verify_calls": 0,
                "failing_verify_calls": 0,
                "total_exposures": 0,
                "codes": {},
                "uncoded_subgroups": Counter(),
            },
        )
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

    result_strata = {}
    for stratum, st in sorted(strata.items()):
        rows = [cs.to_dict() for cs in st["codes"].values()]
        sort_key = lambda r: (r["next_attempt_recovery_rate"], -r["exposures"], r["code"])
        eligible = sorted([r for r in rows if r["exposures"] >= min_exposures], key=sort_key)
        appendix = sorted([r for r in rows if r["exposures"] < min_exposures], key=sort_key)
        for rank, r in enumerate(eligible, start=1):
            r["rank"] = rank
        result_strata[stratum] = {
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

    report = {
        "min_exposures": min_exposures,
        "strata": result_strata,
    }
    if call_only_rows:
        report["call_only_strata"] = aggregate_call_only_rows(call_only_rows)
    return report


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

    call_only = report.get("call_only_strata") or {}
    if call_only:
        lines += [
            "",
            "## Call-Only Eval Summary (Tool Results Not Kept — No Error-Code Recovery Derivable)",
            "",
            "| Stratum | Suite | Executor / Mode | Rows (pass / total) | Pass rate | Turns | Tool calls | `.ail` edits | Verify-capable calls |",
            "|---|---|---|---:|---:|---:|---:|---:|---:|",
        ]
        for st_name, cst in call_only.items():
            for su in cst.get("suites") or []:
                lines.append(
                    f"| `{st_name}` | `{su['suite']}` | `{su['executor']}` (`{su['eval_mode']}`) "
                    f"| {su['passed_rows']} / {su['rows']} | {_fmt_pct(su['pass_rate'])} "
                    f"| {su['turns']} | {su['tool_calls']} | {su['edit_calls']} | {su['verify_capable_calls']} |"
                )

    return "\n".join(lines) + "\n"


# ---------- CLI ----------

def _session_dedup_key_for_file(path: str) -> Optional[str]:
    """Return a stable deduplication key (session_id or content sha256) for a JSONL file."""
    try:
        h = hashlib.sha256()
        session_id: Optional[str] = None
        with open(path, "rb") as fh:
            for idx, raw_line in enumerate(fh):
                h.update(raw_line)
                if session_id is None and idx < 30:
                    try:
                        d = json.loads(raw_line.decode("utf-8", errors="replace"))
                    except ValueError:
                        d = None
                    if isinstance(d, dict):
                        sid = d.get("session_id") or d.get("sessionId")
                        if isinstance(sid, str) and sid.strip():
                            session_id = sid.strip()
        if session_id:
            return f"sid:{session_id}"
        return f"sha256:{h.hexdigest()}"
    except OSError:
        return None


def collect_sessions_and_call_only(
    args: argparse.Namespace,
) -> Tuple[List[Tuple[str, str, List[tuple]]], List[dict]]:
    sessions: List[Tuple[str, str, List[tuple]]] = []
    call_only_rows: List[dict] = []
    seen_keys: Set[str] = set()

    raw_eval_dirs = args.eval_dir or []
    if isinstance(raw_eval_dirs, str):
        eval_dirs = [raw_eval_dirs] if raw_eval_dirs else []
    else:
        eval_dirs = [d for d in raw_eval_dirs if d]

    for ed in eval_dirs:
        exp_ed = os.path.expanduser(ed)
        ed_sessions, ed_call_only = load_eval_dir_with_call_only(exp_ed)
        for stratum, label, steps in ed_sessions:
            full_p = os.path.join(exp_ed, label)
            dkey = _session_dedup_key_for_file(full_p) if os.path.isfile(full_p) else None
            if dkey and dkey in seen_keys:
                continue
            if dkey:
                seen_keys.add(dkey)
            sessions.append((stratum, label, steps))
        call_only_rows.extend(ed_call_only)

    if args.chains_json:
        sessions.extend(load_chains_json(os.path.expanduser(args.chains_json)))

    for pattern in args.motoko_glob or []:
        for p in sorted(glob.glob(os.path.expanduser(pattern))):
            dkey = _session_dedup_key_for_file(p)
            if dkey and dkey in seen_keys:
                continue
            try:
                steps, inferred = parse_motoko_all(p)
            except OSError:
                continue
            if steps:
                if dkey:
                    seen_keys.add(dkey)
                sessions.append((normalize_stratum(inferred, p), p, steps))

    for pattern in args.pi_glob or []:
        for p in sorted(glob.glob(os.path.expanduser(pattern))):
            dkey = _session_dedup_key_for_file(p)
            if dkey and dkey in seen_keys:
                continue
            try:
                steps = parse_pi(p)
                inferred = _infer_model_from_jsonl(p)
            except OSError:
                continue
            if steps:
                if dkey:
                    seen_keys.add(dkey)
                sessions.append((normalize_stratum(inferred, p), p, steps))

    for pattern in args.claude_glob or []:
        for p in sorted(glob.glob(os.path.expanduser(pattern))):
            dkey = _session_dedup_key_for_file(p)
            if dkey and dkey in seen_keys:
                continue
            try:
                steps = parse_claude(p)
                inferred = _infer_model_from_jsonl(p)
            except OSError:
                continue
            if steps:
                if dkey:
                    seen_keys.add(dkey)
                sessions.append((normalize_stratum(inferred, p), p, steps))

    return sessions, call_only_rows


def collect_sessions(args: argparse.Namespace) -> List[Tuple[str, str, List[tuple]]]:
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
        help="Directory of eval-suite JSON/JSONL transcripts (may be passed multiple times, e.g. pilot5 + pilot7d)",
    )
    ap.add_argument("--chains-json", default="", help="Optional `ailang chains` JSON export file")
    ap.add_argument("--motoko-glob", action="append", default=[], help="Glob for motoko session JSONL files")
    ap.add_argument("--pi-glob", action="append", default=[], help="Glob for pi session JSONL files")
    ap.add_argument("--claude-glob", action="append", default=[], help="Glob for Claude Code session JSONL files")
    ap.add_argument("--min-exposures", type=int, default=5, help="Minimum exposures for routing eligibility (default: 5)")
    ap.add_argument("--no-excerpts", action="store_true", help="Omit transcript excerpts from JSON output for git-safe summaries")
    ap.add_argument("--primary-stratum", default="ailang-12b-v1.1.0", help="Primary model stratum to list first")
    ap.add_argument("--out-md", default="", help="Path to write Markdown report")
    ap.add_argument("--out-json", default="", help="Path to write JSON report")
    return ap


def main(argv: Optional[Sequence[str]] = None) -> int:
    args = build_arg_parser().parse_args(argv)
    sessions, call_only_rows = collect_sessions_and_call_only(args)
    max_excerpts = 0 if getattr(args, "no_excerpts", False) else DEFAULT_MAX_EXCERPTS
    report = aggregate_sessions(
        sessions,
        min_exposures=args.min_exposures,
        max_excerpts=max_excerpts,
        call_only_rows=call_only_rows,
    )
    md = render_markdown(report, primary_stratum=args.primary_stratum)

    if args.out_md:
        os.makedirs(os.path.dirname(os.path.abspath(args.out_md)), exist_ok=True)
        with open(args.out_md, "w") as fh:
            fh.write(md)
    if args.out_json:
        os.makedirs(os.path.dirname(os.path.abspath(args.out_json)), exist_ok=True)
        with open(args.out_json, "w") as fh:
            json.dump(report, fh, indent=2, sort_keys=True)
    if not args.out_md:
        sys.stdout.write(md)
    return 0


if __name__ == "__main__":
    sys.exit(main())
