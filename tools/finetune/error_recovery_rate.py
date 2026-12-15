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


def map_pi(name: Optional[str], a: Optional[dict]):
    a = a or {}
    if name in ("bash", "read", "write"):
        return name, a
    if name == "edit":
        return "edit", {"path": a.get("path"), "edits": a.get("edits") or []}
    if name in ("ailang_read", "world_ailang-read"):
        return "read", {"path": a.get("path")}
    if name in ("ailang_check", "world_ailang-check"):
        return "bash", {"command": f"ailang check {a.get('path', '')}"}
    if name in ("ailang_run", "world_ailang-run"):
        return "bash", {"command": f"ailang run {a.get('path', '')}"}
    if name == "world_ailang-edit":
        return "edit", {"path": a.get("path"), "edits": [{"oldText": a.get("old_text", ""), "newText": a.get("new_text", "")}]}
    return None


def map_motoko(name: Optional[str], a: Optional[dict]):
    a = a or {}
    if name in ("BashExec", "Bash", "Exec"):
        return "bash", {"command": a.get("cmd") or a.get("command", "")}
    if name in ("ReadFile", "Read"):
        return "read", {"path": relpath(a.get("path"), None)}
    if name in ("WriteFile", "Write", "CreateFile"):
        return "write", {"path": relpath(a.get("path"), None), "content": a.get("content", "")}
    if name in ("EditFile", "Edit", "StrReplace", "ReplaceInFile"):
        old = a.get("old") or a.get("old_string") or a.get("oldText") or a.get("search", "")
        new = a.get("new") or a.get("new_string") or a.get("newText") or a.get("replace", "")
        return "edit", {"path": relpath(a.get("path"), None), "edits": [{"oldText": old, "newText": new}]}
    if name in ("ListDir", "Ls"):
        return "bash", {"command": f"ls {relpath(a.get('path') or '.', None)}"}
    if name == "ailang_write":
        return "write", {"path": relpath(a.get("path"), None), "content": a.get("content", "")}
    if name == "ailang_edit":
        return "edit", {"path": relpath(a.get("path"), None),
                        "edits": [{"oldText": a.get("old_text", ""), "newText": a.get("new_text", "")}]}
    if name == "ailang_read":
        return "read", {"path": relpath(a.get("path"), None)}
    if name == "ailang_check":
        return "bash", {"command": f"ailang check {relpath(a.get('path', ''), None)}"}
    if name == "ailang_run":
        return "bash", {"command": f"ailang run {relpath(a.get('path', ''), None)}"}
    if name == "ailang_cli":
        return "bash", {"command": f"ailang {a.get('op', '')}"}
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


def normalize_stratum(raw_model: Optional[str], path: str = "") -> str:
    """Normalize model identifier into a clean display stratum (obeying D-FT-23)."""
    hay = f"{raw_model or ''} {path or ''}".lower()
    if any(k in hay for k in ("ailang-12b-v1.1.0", "p5g2d", "g2d")):
        return "ailang-12b-v1.1.0"
    if any(k in hay for k in ("ailang-12b-v1.0.0", "p5g2c", "g2c")):
        return "ailang-12b-v1.0.0"
    if "opus" in hay:
        return "claude-opus"
    if "sonnet" in hay:
        return "claude-sonnet"
    if "haiku" in hay:
        return "claude-haiku"
    if raw_model:
        cleaned = raw_model.strip().lower()
        # D-FT-23: never emit "gemma" in display stratum names
        if "gemma" in cleaned:
            if "12b" in cleaned:
                return "base-12b-untrained"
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


def extract_codes_from_output(output: str, is_error: bool) -> Tuple[bool, List[str], Counter, Optional[str]]:
    """Classify a verification tool output.

    Returns (passed, unique_codes, raw_counts, uncoded_sig).
    - passed is True iff not is_error and ERRTXT_RE does not match output.
    - When passed is False, unique_codes is sorted deduplicated error codes
      (or ['UNCODED'] if no registered code matched).
    """
    text = output or ""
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


def parse_motoko_all(path: str) -> Tuple[List[tuple], Optional[str]]:
    """Parse any motoko session JSONL (benchmark OR package/chess), without dropping unknown bids."""
    bid = re.sub(r"^session_|_[0-9a-f]{8}$", "", os.path.basename(path)[:-6])
    steps: List[tuple] = [("user", f"motoko:{bid}")]
    model: Optional[str] = None
    with open(path, errors="replace") as fh:
        for line in fh:
            try:
                d = json.loads(line)
            except ValueError:
                continue
            if not isinstance(d, dict):
                continue
            if model is None and isinstance(d.get("model"), str) and d["model"].strip():
                model = d["model"].strip()
            t = d.get("type")
            if t == "user_prompt" and isinstance(d.get("content"), str) and d["content"].strip():
                steps.append(("user", strip_meta(d["content"])))
            elif t == "native_tool_calls":
                calls = []
                for tc in d.get("tool_calls") or []:
                    mp = map_motoko(tc.get("tool"), tc.get("arguments"))
                    calls.append(None if mp is None else {"id": tc.get("id"), "name": mp[0], "args": mp[1]})
                if calls:
                    steps.append(("assistant", "", calls))
            elif t == "native_tool_results":
                for r in d.get("results") or []:
                    pl = r.get("payload") or {}
                    out = (r.get("stdout") or "") + (r.get("stderr") or "")
                    if not out and isinstance(pl, dict):
                        out = pl.get("content") or pl.get("message") or ""
                    steps.append(("tool", r.get("tool_call_id"), str(out), (r.get("exit_code") or 0) != 0))
    return steps, model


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
    for d in parsed_objs[:50]:
        for cand in (
            d.get("model"),
            (d.get("message") or {}).get("model") if isinstance(d.get("message"), dict) else None,
        ):
            if isinstance(cand, str) and cand.strip():
                model = cand.strip()
                break
        if model:
            break

    # Detect format
    types = {d.get("type") for d in parsed_objs}
    if "native_tool_calls" in types or "native_tool_results" in types:
        steps: List[tuple] = [("user", "eval-transcript")]
        for d in parsed_objs:
            t = d.get("type")
            if t == "native_tool_calls":
                calls = []
                for tc in d.get("tool_calls") or []:
                    mp = map_motoko(tc.get("tool"), tc.get("arguments"))
                    calls.append(None if mp is None else {"id": tc.get("id"), "name": mp[0], "args": mp[1]})
                if calls:
                    steps.append(("assistant", "", calls))
            elif t == "native_tool_results":
                for r in d.get("results") or []:
                    pl = r.get("payload") or {}
                    out = (r.get("stdout") or "") + (r.get("stderr") or "")
                    if not out and isinstance(pl, dict):
                        out = pl.get("content") or pl.get("message") or ""
                    steps.append(("tool", r.get("tool_call_id"), str(out), (r.get("exit_code") or 0) != 0))
        return steps, model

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


def load_eval_dir(eval_dir: str) -> List[Tuple[str, str, List[tuple]]]:
    """Load sessions from an eval_results directory (eval-suite JSONs and trace JSONLs).

    Returns list of (stratum, session_label, steps).
    """
    sessions: List[Tuple[str, str, List[tuple]]] = []
    if not eval_dir or not os.path.isdir(eval_dir):
        return sessions

    for p in sorted(glob.glob(os.path.join(eval_dir, "**", "*.json"), recursive=True)):
        try:
            with open(p, errors="replace") as fh:
                r = json.load(fh)
        except (OSError, ValueError):
            continue
        if not isinstance(r, dict):
            continue
        transcript = r.get("agent_transcript") or r.get("transcript")
        if not isinstance(transcript, str) or not transcript.strip():
            continue
        steps, inferred = parse_jsonl_lines_auto(transcript.splitlines())
        if not steps:
            continue
        stratum = normalize_stratum(r.get("model") or inferred, p)
        label = os.path.relpath(p, eval_dir)
        sessions.append((stratum, label, steps))

    for p in sorted(glob.glob(os.path.join(eval_dir, "**", "*.jsonl"), recursive=True)):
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
                if c.get("name") in ("write", "edit") and is_ail((c.get("args") or {}).get("path")):
                    timeline.append(("ail_edit", _summarize_ail_edit(c)))
        elif kind == "tool":
            cid, out, is_err = s[1], s[2], bool(s[3])
            if cid not in calls_by_id:
                continue
            _, c = calls_by_id[cid]
            if c.get("name") == "bash":
                cmd = (c.get("args") or {}).get("command", "")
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


def aggregate_sessions(
    sessions: Sequence[Tuple[str, str, Sequence[tuple]]],
    min_exposures: int = 5,
    max_excerpts: int = DEFAULT_MAX_EXCERPTS,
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

    return {
        "min_exposures": min_exposures,
        "strata": result_strata,
    }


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

    return "\n".join(lines) + "\n"


# ---------- CLI ----------

def collect_sessions(args: argparse.Namespace) -> List[Tuple[str, str, List[tuple]]]:
    sessions: List[Tuple[str, str, List[tuple]]] = []

    if args.eval_dir:
        sessions.extend(load_eval_dir(os.path.expanduser(args.eval_dir)))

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

    return sessions


def build_arg_parser() -> argparse.ArgumentParser:
    ap = argparse.ArgumentParser(
        description="Measure per-error-code recovery rates from AILANG eval transcripts (Symbiosis Clause 3)."
    )
    ap.add_argument("--eval-dir", default="", help="Directory of eval-suite JSON/JSONL transcripts")
    ap.add_argument("--chains-json", default="", help="Optional `ailang chains` JSON export file")
    ap.add_argument("--motoko-glob", action="append", default=[], help="Glob for motoko session JSONL files")
    ap.add_argument("--pi-glob", action="append", default=[], help="Glob for pi session JSONL files")
    ap.add_argument("--claude-glob", action="append", default=[], help="Glob for Claude Code session JSONL files")
    ap.add_argument("--min-exposures", type=int, default=5, help="Minimum exposures for routing eligibility (default: 5)")
    ap.add_argument("--primary-stratum", default="ailang-12b-v1.1.0", help="Primary model stratum to list first")
    ap.add_argument("--out-md", default="", help="Path to write Markdown report")
    ap.add_argument("--out-json", default="", help="Path to write JSON report")
    return ap


def main(argv: Optional[Sequence[str]] = None) -> int:
    args = build_arg_parser().parse_args(argv)
    sessions = collect_sessions(args)
    report = aggregate_sessions(sessions, min_exposures=args.min_exposures)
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
