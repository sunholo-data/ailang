#!/usr/bin/env python3
"""Extract canonical multi-turn agent trajectories from Motoko JSONL logs and Observatory DB."""
from __future__ import annotations

import argparse, collections, glob, hashlib, json, os, pathlib, re, sqlite3, subprocess, sys, tempfile
import concurrent.futures as cf

HERE = os.path.dirname(os.path.abspath(__file__))
REPO_ROOT = os.path.abspath(os.path.join(HERE, "..", ".."))
if HERE not in sys.path:
    sys.path.insert(0, HERE)

DEFAULT_AILANG = os.environ.get("AILANG_BIN") or os.path.expanduser("~/go/bin/ailang")
TRUNC_MARKERS = ("…(+", "bytes)", "... (truncated")
DEFAULT_SYSTEM_PROMPT = "You are an autonomous AILANG coding agent inside a workspace. Inspect existing files and interfaces with tools, make targeted edits, verify with `ailang check` / `ailang test`, and summarize only after verification passes."
_BANNED_SUBSTRS = (
    "/benchmarks/", "/eval_results/", "/eval_projects/", "/task-chess/", "/task-inventory/", "/examples/chess/",
    "chess_perft.ail", "docx_parser.ail", "markdown_parser.ail", "/thirdparty-bench/", "/ple-harness/runs/",
    "/ple-harness/workspaces/", "/ple-harness/.worktrees/", "/testdata/", "/archive/broken/", "/.ailang/cache/", "/.ailang-scratch/",
)
_VN_RE, _EVAL_SEG_RE = re.compile(r"_v\d+$"), re.compile(r"(?:^|/)ailang_eval/([^/\s\"']+)")

def _fallback_norm_sha256(code: str) -> str:
    return hashlib.sha256(re.sub(r"\s+", "", re.sub(r"--[^\n]*|//[^\n]*", "", code or "")).encode("utf-8")).hexdigest()

class _FallbackQuarantineSpec:
    def __init__(self, ids: set[str]):
        self.eval_benchmark_ids, self.quarantined_code_sha256 = ids, set()

    @classmethod
    def load(cls, path: str | None = None) -> "_FallbackQuarantineSpec":
        ids: set[str] = set()
        for p in (path or os.path.join(HERE, "quarantine.json"), os.path.join(HERE, "heldout.json")):
            if p and os.path.isfile(p):
                with open(p, encoding="utf-8") as f: d = json.load(f)
                for k in ("eval_benchmark_ids", "core", "stretch", "retired_excluded"): ids.update(d.get(k) or [])
        return cls(ids | {_VN_RE.sub("", b) for b in ids if b})

    def is_banned_path(self, p: str) -> tuple[bool, str]:
        norm = "/" + (p or "").replace("\\", "/").lstrip("/")
        if any(s in norm.lower() for s in _BANNED_SUBSTRS): return True, "banned_path"
        segs = [s for s in norm.split("/") if s]
        parts = segs[:-1] + ([os.path.splitext(segs[-1])[0]] if segs else [])
        hit = next((s for s in parts if s in self.eval_benchmark_ids or _VN_RE.sub("", s) in self.eval_benchmark_ids), "")
        return (True, f"banned_id:{hit}") if hit else (False, "")

    def is_banned_text(self, text: str) -> tuple[bool, str]:
        norm = (text or "").replace("\\", "/")
        bad = any(self.is_banned_path(f"ailang_eval/{m.group(1)}")[0] for m in _EVAL_SEG_RE.finditer(norm)) or any(b and (f"/{b}_" in norm or f"/{b}/" in norm) for b in self.eval_benchmark_ids)
        return (True, "banned_text") if bad else (False, "")

def load_norm_fn():
    """Return shared comment/whitespace-stripped norm_sha256 helper."""
    try: from quarantine import norm_sha256; return norm_sha256  # type: ignore
    except ImportError: return _fallback_norm_sha256

def load_quarantine(quarantine_path: str | None = None):
    """Lazily import `quarantine.py` if present, otherwise use local fallback."""
    try:
        from quarantine import QuarantineSpec, norm_sha256  # type: ignore
        try: return (QuarantineSpec.load(quarantine_path) if quarantine_path else QuarantineSpec.load()), norm_sha256
        except TypeError: return QuarantineSpec.load(), norm_sha256
    except ImportError:
        return _FallbackQuarantineSpec.load(quarantine_path), _fallback_norm_sha256

def default_banned_hashes(spec, roots=None) -> dict[str, str] | None:
    """Collect quarantined norm_sha256 digests when QuarantineSpec supports it."""
    if spec is not None and hasattr(spec, "collect_quarantined_code_hashes"):
        try:
            scan = [r for r in (roots or [REPO_ROOT]) if r and os.path.isdir(r)]
            return spec.collect_quarantined_code_hashes(scan) if scan else None
        except OSError: return None
    return None

def _flag(res) -> bool: return bool(res[0]) if isinstance(res, tuple) else bool(res)
def banned_path(spec, p: str) -> bool: return bool(p) and _flag(spec.is_banned_path(p))
def banned_text(spec, text: str) -> bool:
    return bool(text) and (_flag(spec.is_banned_text(text)) or any(banned_path(spec, f"ailang_eval/{m.group(1)}") for m in _EVAL_SEG_RE.finditer(text.replace("\\", "/"))))

def banned_code(spec, norm_fn, code: str, banned_hashes=None) -> bool:
    if not code: return False
    if hasattr(spec, "is_banned_code"):
        try:
            if _flag(spec.is_banned_code(code, banned_hashes=banned_hashes)): return True
        except TypeError:
            if _flag(spec.is_banned_code(code)): return True
    return norm_fn(code) in (banned_hashes if banned_hashes is not None else (getattr(spec, "quarantined_code_sha256", None) or set()))

_HOST_PATH_PATTERNS = (
    re.compile(r"(?:[A-Za-z]:)?(?:/private)?/var/folders/[^/\s\"']+/[^/\s\"']+/T/ailang_eval/[^/\s\"']+/(?:[^/\s\"']+/)?"),
    re.compile(r"(?:[A-Za-z]:)?(?:/private)?/var/folders/[^/\s\"']+/[^/\s\"']+/T/[^/\s\"']+/"),
    re.compile(r"(?:[A-Za-z]:)?/(?:Users|home)/[^/\s\"']+/(?:[^/\s\"']+/){0,8}?workspace/"),
    re.compile(r"(?:[A-Za-z]:)?/(?:Users|home)/[^/\s\"']+/(?:\.claude/worktrees/[^/\s\"']+/|dev/(?:sunholo-data/)?[^/\s\"']+/)"),
    re.compile(r"(?:[A-Za-z]:)?(?:/private)?/tmp/[^/\s\"']+/"),
    re.compile(r"(?:[A-Za-z]:)?(?:/Users|/home)/[^/\s\"']+/"),
)

def _ws_cands(ws: str) -> list[str]:
    w = (ws or "").replace("\\", "/").rstrip("/")
    return [] if len(w) <= 3 else ([w] + ([w[8:]] if w.startswith("/private/") else (["/private" + w] if w.startswith(("/var/", "/tmp/")) else [])))

def sanitize_path_str(path: str, workspace: str = "") -> str:
    """Strip host prefixes from a file path while preserving clean relative paths."""
    if not path: return ""
    p = path.replace("\\", "/").strip()
    for c in _ws_cands(workspace):
        if p == c: return "."
        if p.startswith(c + "/"): p = p[len(c) + 1:]; break
    for rx in _HOST_PATH_PATTERNS: p = rx.sub("", p)
    return (p[2:] if p.startswith("./") else p).lstrip("/") or "."

def sanitize_text(text: str, workspace: str = "") -> str:
    """Strip host path prefixes inside text without corrupting JSON escapes."""
    out = text or ""
    for c in _ws_cands(workspace): out = out.replace(c + "/", "").replace(c, ".")
    for rx in _HOST_PATH_PATTERNS: out = rx.sub("", out)
    return out

def has_truncation(text: str) -> bool: return bool(text) and any(m in text for m in TRUNC_MARKERS)

def _sanitize_obj(obj, ws: str = ""):
    if isinstance(obj, dict):
        return {k: (sanitize_path_str(v, ws) if k in ("path", "file_path", "filePath", "dir", "package") and isinstance(v, str) else _sanitize_obj(v, ws)) for k, v in obj.items()}
    return [_sanitize_obj(x, ws) for x in obj] if isinstance(obj, list) else (sanitize_text(obj, ws) if isinstance(obj, str) else obj)


def _json_args_str(args_obj, ws: str = "") -> str:
    if isinstance(args_obj, str):
        try:
            args_obj = json.loads(args_obj)
        except ValueError:
            return sanitize_text(args_obj, ws)
    return json.dumps(_sanitize_obj(args_obj, ws), ensure_ascii=False, sort_keys=True) if isinstance(args_obj, dict) else json.dumps(args_obj or {}, ensure_ascii=False)

def _extract_paths(args: dict) -> list[str]:
    paths = [str(args[k]).strip() for k in ("path", "file_path", "filePath", "dir", "package") if isinstance(args.get(k), str) and args[k].strip()]
    cmd = args.get("cmd") or args.get("command") or ""
    return paths + (re.findall(r"[^\s\"']+\.ail\b", cmd) if isinstance(cmd, str) else []) + [x for x in (args.get("args") or []) if isinstance(x, str) and (".ail" in x or "/" in x)]

def _norm_tool(name: str, raw_args) -> tuple[str, dict]:
    if isinstance(raw_args, str):
        try:
            loaded = json.loads(raw_args) if raw_args.strip() else {}
            args = loaded if isinstance(loaded, dict) else {"raw": raw_args}
        except ValueError:
            args = {"raw": raw_args}
    else:
        args = dict(raw_args) if isinstance(raw_args, dict) else {}
    p = args.get("file_path") or args.get("filePath") or args.get("path") or ""
    if name in ("Read", "read"):
        return "ReadFile", {k: v for k, v in (("path", p), ("start", args.get("offset")), ("end", args.get("limit"))) if v is not None}
    if name in ("Write", "write"):
        return "WriteFile", {"path": p, "content": args.get("content") or ""}
    if name in ("Edit", "edit"):
        eds = [{"old": e.get("old") or e.get("oldText") or e.get("old_string") or e.get("oldString") or "",
                "new": e.get("new") or e.get("newText") or e.get("new_string") or e.get("newString") or ""} for e in args["edits"] if isinstance(e, dict)] if isinstance(args.get("edits"), list) else [{"old": args.get("old_string") or args.get("oldString") or "", "new": args.get("new_string") or args.get("newString") or ""}]
        return "EditFile", {"path": p, "edits": eds}
    return ("BashExec", {"cmd": args.get("command") or args.get("cmd") or ""}) if name in ("Bash", "bash") else (name, args)

_ERR_RE = re.compile(
    r"ailang check:\s*FAILED|EditFile:\s*`old` matched|Command exited with code [1-9]|"
    r"\b(?:PAR\d+|PAR_[A-Z_]+|TC\d+|TC_[A-Z_]+|IMP\d+|LDR\d+|MOD\d+)\b|"
    r"\"exit_code\":\s*[1-9]|\"ok\":\s*false|\"outcome\":\s*\"counterexample\"", re.I,
)

def _is_edit(name: str) -> bool:
    return name in ("EditFile", "WriteFile", "edit", "write", "ailang_edit", "ailang_write")

def _is_verify(name: str, args: dict) -> bool:
    if name in ("RunTests", "ailang_check", "ailang_run"):
        return True
    if name in ("BashExec", "bash"):
        return bool(re.search(r"\bailang\s+(check|test|run|ai-check|verify)\b", " ".join([str(args.get("cmd") or args.get("command") or "")] + [str(x) for x in (args.get("args") or [])])))
    return name == "ailang_cli" and args.get("op") in ("check", "ai_check", "test")

def _is_err(content: str, exit_code: int | None = None, is_error: bool = False) -> bool:
    return bool(is_error or (exit_code is not None and exit_code != 0) or (content and _ERR_RE.search(content)))

def first_diag(text: str, limit: int = 150) -> str:
    lines = [ln.strip() for ln in (text or "").splitlines() if ln.strip()]
    return next((s[:limit] for s in lines if any(k in s for k in ("Error", "error", "FAILED", "PAR", "TC", "IMP", "MOD", "EditFile:"))), lines[0][:limit] if lines else "error")

def _synth_thought(tool_calls: list[dict], prev_txt: str, prev_err: bool, is_final: bool) -> str:
    if is_final:
        return "Verification passed cleanly; summarize the verified result." if (prev_txt and not prev_err) else "Completed edits and checks; provide a concise summary."
    names = [tc["function"]["name"] for tc in tool_calls]
    tgts = [str((json.loads(tc["function"]["arguments"]) if tc["function"]["arguments"].startswith("{") else {}).get("path") or (json.loads(tc["function"]["arguments"]) if tc["function"]["arguments"].startswith("{") else {}).get("cmd") or "")[:80] for tc in tool_calls]
    tgt_str = ", ".join(t for t in tgts if t) or ", ".join(names)
    if prev_err:
        return f"Diagnose previous error ({first_diag(prev_txt)}) and recover using `{names[0]}` on `{tgt_str}`."
    if any(_is_edit(n) for n in names):
        return f"Apply the updated implementation to `{tgt_str}` using `{names[0]}`."
    return f"Inspect `{tgt_str}` via `{names[0]}` before modifying code." if any(n in ("ReadFile", "ailang_read", "Search") for n in names) else f"Execute `{names[0]}` on `{tgt_str}` to verify compilation and behavior."

def _infer_family_group(source_path: str, final_code: str, fallback: str) -> str:
    m = re.search(r"^\s*module\s+([A-Za-z0-9_/-]+)", final_code or "", re.M)
    if m:
        parts = m.group(1).split("/")
        return f"pkg:{parts[0]}/{parts[1]}" if len(parts) >= 2 and parts[0] not in ("src", "benchmark") else f"mod:{m.group(1)}"
    p = (source_path or "").replace("\\", "/")
    return f"file:{p}" if p and p != "." else fallback

def make_episode(ep_id: str, bucket: str, family_group: str, source_path: str, final_code: str,
                 messages: list[dict], norm_fn, tools: list[dict] | None = None) -> dict:
    """Build a canonical Corpus v2 JSONL record."""
    rec = {"id": ep_id, "bucket": bucket, "family_group": family_group,
           "source_path": sanitize_path_str(source_path), "norm_sha256": norm_fn(final_code or ""), "messages": messages}
    if tools is not None:
        rec["tools"] = tools
    return rec

def _assign_weights_and_reasoning(turns: list[dict]) -> None:
    assts = [i for i, m in enumerate(turns) if m["role"] == "assistant"]
    for pos, idx in enumerate(assts):
        msg, tcalls = turns[idx], turns[idx].get("tool_calls") or []
        if not tcalls:
            msg["weight"] = 1; continue
        imm = [turns[j] for j in range(idx + 1, len(turns)) if turns[j]["role"] == "tool" and not any(turns[k]["role"] != "tool" for k in range(idx + 1, j))]
        is_edit = any(_is_edit(tc["function"]["name"]) for tc in tcalls)
        own_err = any(_is_err(t.get("content", ""), t.get("_exit_code"), bool(t.get("_is_error"))) for t in imm)
        next_err = False
        if is_edit and not own_err and pos + 1 < len(assts):
            nxt = assts[pos + 1]
            parsed = [(tc["function"]["name"], json.loads(tc["function"]["arguments"]) if tc["function"]["arguments"].startswith("{") else {}) for tc in (turns[nxt].get("tool_calls") or [])]
            if any(_is_verify(n, a) for n, a in parsed):
                nxt_tools = [turns[k] for k in range(nxt + 1, len(turns)) if turns[k]["role"] == "tool" and not any(turns[m]["role"] != "tool" for m in range(nxt + 1, k))]
                next_err = any(_is_err(t.get("content", ""), t.get("_exit_code"), bool(t.get("_is_error"))) for t in nxt_tools)
        msg["weight"] = 0 if (msg.get("weight") == 0 or (is_edit and (own_err or next_err))) else 1
    last_txt, last_err = "", False
    for m in turns:
        if m["role"] == "tool":
            last_txt = m.get("content", "")
            last_err = _is_err(last_txt, m.pop("_exit_code", None), bool(m.pop("_is_error", False)))
        elif m["role"] == "assistant":
            rc = (m.get("reasoning_content") or "").strip()
            m["reasoning_content"] = rc if (rc or m.get("weight", 1) == 0) else _synth_thought(m.get("tool_calls") or [], last_txt, last_err, not bool(m.get("tool_calls")))


def _verify_standalone(code: str, ailang_bin: str) -> bool:
    if not code.strip():
        return False
    if re.search(r"^\s*import\s+(?!std/)", code, re.M):
        return True
    m = re.search(r"^\s*module\s+([A-Za-z0-9_/-]+)", code, re.M)
    rel = (m.group(1) if m else "solution") + ".ail"
    with tempfile.TemporaryDirectory() as td:
        p = os.path.join(td, rel)
        os.makedirs(os.path.dirname(p), exist_ok=True)
        with open(p, "w", encoding="utf-8") as f:
            f.write(code)
        try:
            return subprocess.run([ailang_bin, "check", rel], cwd=td, capture_output=True, text=True, timeout=30).returncode == 0
        except (OSError, subprocess.TimeoutExpired):
            return False


def _finalize_episode(ep_id: str, bucket: str, ws: str, task: str, raw_turns: list[dict],
                      spec, norm_fn, sys_prompt: str, ailang_bin: str, verify_compile: bool, banned_hashes=None) -> tuple[dict | None, str]:
    if not task or banned_text(spec, task):
        return None, "quarantined_or_empty_task"
    if ws and banned_path(spec, ws):
        return None, "quarantined_workspace"
    if not any(t["role"] == "assistant" and t.get("tool_calls") for t in raw_turns):
        return None, "no_tool_calls"
    files, calls_by_id, last_w, last_s = {}, {}, "", ""
    msgs: list[dict] = [{"role": "system", "content": sys_prompt}, {"role": "user", "content": sanitize_text(task, ws)}]
    for t in raw_turns:
        if t["role"] == "assistant":
            ncalls = []
            for tc in (t.get("tool_calls") or []):
                ra = tc["function"]["arguments"]
                if isinstance(ra, str) and has_truncation(ra):
                    return None, "truncated_tool_args"
                name, args = _norm_tool(tc["function"]["name"], ra)
                if any(banned_path(spec, p) or banned_path(spec, sanitize_path_str(p, ws)) for p in _extract_paths(args)):
                    return None, "quarantined_tool_path"
                astr = _json_args_str(args, ws)
                if has_truncation(astr):
                    return None, "truncated_tool_args"
                if banned_text(spec, astr):
                    return None, "quarantined_tool_args"
                cid, ca = tc["id"], (json.loads(astr) if astr.startswith("{") else {})
                rp = ca.get("path", "")
                if rp:
                    calls_by_id[cid] = (name, rp)
                    if rp.endswith(".ail"):
                        last_s = rp
                        if name in ("WriteFile", "ailang_write"):
                            wc = ca.get("content", "")
                            if wc and banned_code(spec, norm_fn, wc, banned_hashes):
                                return None, "quarantined_code_sha256"
                            files[rp], last_w = wc, rp
                        elif name in ("EditFile", "ailang_edit"):
                            cur = files.get(rp, "")
                            for ed in (ca.get("edits") or [{"old": ca.get("old_text", ""), "new": ca.get("new_text", "")}]):
                                cur = cur.replace(ed["old"], ed.get("new") or "", 1) if ed.get("old") and ed["old"] in cur else cur
                            files[rp], last_w = cur, rp
                ncalls.append({"id": cid, "type": "function", "function": {"name": name, "arguments": astr}})
            rc, content = sanitize_text(t.get("reasoning_content") or "", ws), sanitize_text(t.get("content") or "", ws)
            if banned_text(spec, rc) or banned_text(spec, content):
                return None, "quarantined_assistant_text"
            am = {"role": "assistant", "reasoning_content": rc, "content": "" if ncalls else content}
            if ncalls:
                am["tool_calls"] = ncalls
            if "weight" in t:
                am["weight"] = t["weight"]
            msgs.append(am)
        elif t["role"] == "tool":
            rc = t.get("content") or ""
            if has_truncation(rc):
                return None, "truncated_tool_result"
            sc = sanitize_text(rc, ws)
            if banned_text(spec, sc):
                return None, "quarantined_tool_result"
            cid = t.get("tool_call_id", "")
            if cid in calls_by_id and calls_by_id[cid][0] in ("ReadFile", "ailang_read") and calls_by_id[cid][1].endswith(".ail") and calls_by_id[cid][1] not in files:
                try:
                    p = json.loads(sc)
                    files[calls_by_id[cid][1]] = p["content"] if isinstance(p, dict) and isinstance(p.get("content"), str) else sc
                except ValueError:
                    files[calls_by_id[cid][1]] = sc
            msgs.append({"role": "tool", "tool_call_id": cid, "name": t.get("name", "tool"), "content": sc, "_exit_code": t.get("_exit_code"), "_is_error": t.get("_is_error", False)})
    if msgs[-1]["role"] != "assistant" or msgs[-1].get("tool_calls"):
        msgs.append({"role": "assistant", "reasoning_content": "", "content": "Completed and verified the AILANG changes.", "weight": 1})
    _assign_weights_and_reasoning(msgs)
    sp = last_w or last_s or "module.ail"
    if banned_path(spec, sp):
        return None, "quarantined_source_path"
    code = files.get(sp, "")
    if any(banned_code(spec, norm_fn, fc, banned_hashes) for fc in files.values() if fc):
        return None, "quarantined_code_sha256"
    if verify_compile and code and sp.endswith(".ail") and not _verify_standalone(code, ailang_bin):
        return None, "compile_check_failed"
    return make_episode(ep_id, bucket, _infer_family_group(sp, code, ep_id), sp, code, msgs, norm_fn), "kept"


def _parse_motoko_events(path: str):
    sid, task, ws = os.path.splitext(os.path.basename(path))[0], "", ""
    think_ev, calls_st, res_st, r_deltas = {}, {}, {}, collections.defaultdict(list)
    dp7_rej, summary, done_ev, order = set(), None, None, []
    try:
        with open(path, encoding="utf-8", errors="replace") as f:
            for ln in f:
                if not ln.lstrip().startswith("{"): continue
                try: ev = json.loads(ln)
                except ValueError: continue
                et, sid = ev.get("type"), ev.get("session_id") or sid
                if et == "session_start": task, ws = ev.get("task") or task, ev.get("workspace") or ev.get("workdir") or ev.get("cwd") or ws
                elif et == "v2_mode":
                    b = (ev.get("header") or {}).get("boot") or {}
                    task, ws = b.get("task") or task, b.get("workdir") or b.get("workspace") or ws
                elif ev.get("step") is not None:
                    st = int(ev["step"])
                    if st not in order: order.append(st)
                    if et == "reasoning_delta": r_deltas[st].append(ev.get("text_delta") or "")
                    elif et == "thinking": think_ev[st] = ev
                    elif et == "native_tool_calls": calls_st[st] = ev.get("tool_calls") or []
                    elif et == "native_tool_results": res_st[st] = ev.get("results") or []
                    elif et == "dp7_verifier_rejected": dp7_rej.update((max(0, st - 1), st))
                elif et == "done": done_ev = ev
                elif et == "run_summary": summary = ev
    except OSError:
        return None
    return sid, task, ws, think_ev, calls_st, res_st, r_deltas, dp7_rej, summary, done_ev, order

def extract_motoko_file(path: str, spec, norm_fn, system_prompt: str = DEFAULT_SYSTEM_PROMPT,
                        ailang_bin: str = DEFAULT_AILANG, verify_compile: bool = False, banned_hashes=None) -> tuple[dict | None, str]:
    """Parse one Motoko `.motoko/logfile/session_*.jsonl` wire log into a canonical episode."""
    if banned_path(spec, path.replace("\\", "/")): return None, "quarantined_log_path"
    parsed = _parse_motoko_events(path)
    if parsed is None: return None, "unreadable"
    sid, task, ws, think_ev, calls_st, res_st, r_deltas, dp7_rej, summary, done_ev, order = parsed
    if (summary and (summary.get("finish_reason") != "stop" or summary.get("error"))) or (summary is None and done_ev is None and (think_ev.get(order[-1] if order else -1) or {}).get("finish_reason") != "stop"):
        return None, "incomplete_or_failed_session"
    turns: list[dict] = []
    for st in order:
        tc_list, tr_list = calls_st.get(st) or [], res_st.get(st) or []
        rt, tt = "".join(r_deltas.get(st, [])).strip(), ((think_ev.get(st) or {}).get("text") or "").strip()
        if tc_list:
            rmap = {r.get("tool_call_id"): r for r in tr_list if r.get("tool_call_id")}
            if len(tr_list) < len(tc_list) or len(rmap) != len(tc_list): return None, "missing_tool_results"
            td = {"role": "assistant", "reasoning_content": rt or tt, "content": "", "tool_calls": [
                {"id": tc.get("id") or f"call_{st}_{i}", "type": "function", "function": {"name": tc.get("tool") or "", "arguments": tc.get("arguments") or {}}} for i, tc in enumerate(tc_list)]}
            if st in dp7_rej: td["weight"] = 0
            turns.append(td)
            for i, tc in enumerate(tc_list):
                cid, r = tc.get("id") or f"call_{st}_{i}", rmap[tc.get("id") or f"call_{st}_{i}"]
                if r.get("truncated") is True: return None, "truncated_tool_result"
                pl = r.get("payload")
                rs = json.dumps(pl, ensure_ascii=False) if isinstance(pl, dict) and pl else ((r.get("stdout") or "") + (r.get("stderr") or "") or json.dumps({"exit_code": r.get("exit_code"), "stdout": "", "stderr": ""}))
                turns.append({"role": "tool", "tool_call_id": cid, "name": _norm_tool(tc.get("tool") or "", {})[0], "content": rs, "_exit_code": r.get("exit_code"), "_is_error": int(r.get("exit_code") or 0) != 0})
        elif tt or (done_ev and done_ev.get("step") == st):
            turns.append({"role": "assistant", "reasoning_content": rt, "content": tt or (done_ev.get("output") if done_ev else "") or "", "weight": 1})
    return _finalize_episode(f"motoko:{sid}", "telemetry_motoko", ws, task, turns, spec, norm_fn, system_prompt, ailang_bin, verify_compile, banned_hashes=banned_hashes)

def _obs_blocks(cj: str) -> tuple[list[str], list[str], list[dict], list[dict]]:
    th, tx, us, rs = [], [], [], []
    try: arr = json.loads(cj) if cj else []
    except ValueError: return th, tx, us, rs
    for b in (arr if isinstance(arr, list) else []):
        if not isinstance(b, dict): continue
        bt = b.get("type")
        if bt == "thinking" and (b.get("thinking") or b.get("text")): th.append(str(b.get("thinking") or b.get("text")))
        elif bt == "text" and b.get("text"): tx.append(str(b["text"]))
        elif bt == "tool_use":
            tu = b["tool_use"] if isinstance(b.get("tool_use"), dict) else b
            us.append({"id": tu.get("id") or "", "name": tu.get("name") or "", "input": tu.get("input") or {}})
        elif bt == "tool_result":
            tr = b["tool_result"] if isinstance(b.get("tool_result"), dict) else b
            rc = "\n".join(x.get("text", "") for x in tr["content"] if isinstance(x, dict)) if isinstance(tr.get("content"), list) else tr.get("content")
            rs.append({"tool_use_id": tr.get("tool_use_id") or "", "content": "" if rc is None else str(rc), "is_error": bool(tr.get("is_error"))})
    return th, tx, us, rs

def _flush_pending(raw_turns: list[dict], pending: list[tuple[str, str]], tmap: dict) -> bool:
    for tid, tn in pending:
        st = tmap.get(tid)
        if st is None or st["tool_response"] is None: return False
        raw_turns.append({"role": "tool", "tool_call_id": tid, "name": tn, "content": st["tool_response"] or "", "_is_error": st["success"] is not None and not bool(st["success"])})
    return True


def _build_obs_turns(msgs: list, tlist: list, tmap: dict) -> tuple[str, list[dict]]:
    task, raw_turns, pending = "", [], []
    for mr in msgs:
        th, tx, us, rs = _obs_blocks(mr["content_json"] or "")
        ct = (mr["content_text"] or "").strip()
        if mr["role"] == "user" and rs:
            for tr in rs:
                st, c, ie = tmap.get(tr["tool_use_id"]), tr["content"], tr["is_error"]
                if st is not None:
                    c = st["tool_response"] if (not c or has_truncation(c)) and st["tool_response"] and not has_truncation(st["tool_response"]) else c
                    ie = ie or (st["success"] is not None and not bool(st["success"]))
                raw_turns.append({"role": "tool", "tool_call_id": tr["tool_use_id"], "name": "tool", "content": c, "_is_error": ie})
            pending = []
        elif mr["role"] == "user" and not task:
            cand = ct or "\n".join(tx).strip()
            task = cand if cand and cand != "tool results" else task
        elif mr["role"] == "assistant":
            if not _flush_pending(raw_turns, pending, tmap):
                return task, []
            pending, tcalls = [], []
            for i, u in enumerate(us):
                tid, tn, ti, st = u["id"] or f"call_{len(raw_turns)}_{i}", u["name"], u["input"], tmap.get(u["id"])
                if st is not None:
                    ti = st["tool_input"] if st["tool_input"] and (not ti or has_truncation(json.dumps(ti))) and not has_truncation(st["tool_input"]) else ti
                    tn = tn or st["tool_name"]
                tcalls.append({"id": tid, "type": "function", "function": {"name": tn, "arguments": ti}})
                pending.append((tid, _norm_tool(tn, {})[0]))
            vis = "\n".join(t for t in tx if not t.startswith("[finish_reason=")).strip() or ct
            raw_turns.append({"role": "assistant", "reasoning_content": (mr["content_thinking"] or "").strip() or "\n".join(th).strip(), "content": "" if tcalls else vis, "tool_calls": tcalls})
    if not _flush_pending(raw_turns, pending, tmap):
        return task, []
    if not any(t.get("tool_calls") for t in raw_turns) and tlist and all(r["tool_input"] is not None and r["tool_response"] is not None for r in tlist):
        last_a = next((t for t in reversed(raw_turns) if t["role"] == "assistant"), None)
        raw_turns = [it for i, r in enumerate(tlist) for tid in [r["tool_use_id"] or f"st_{i}"] for it in (
            {"role": "assistant", "reasoning_content": "", "content": "", "tool_calls": [{"id": tid, "type": "function", "function": {"name": r["tool_name"], "arguments": r["tool_input"]}}]},
            {"role": "tool", "tool_call_id": tid, "name": _norm_tool(r["tool_name"], {})[0], "content": r["tool_response"] or "", "_is_error": r["success"] is not None and not bool(r["success"])},
        )] + ([last_a] if last_a else [])
    return task, raw_turns


def extract_observatory_db(db_path: str, spec, norm_fn, system_prompt: str = DEFAULT_SYSTEM_PROMPT,
                           ailang_bin: str = DEFAULT_AILANG, verify_compile: bool = False, limit: int = 0, banned_hashes=None) -> tuple[list[dict], collections.Counter]:
    """Read completed non-quarantined trajectories from observatory.db in read-only mode."""
    stats, episodes = collections.Counter(), []
    con = sqlite3.connect(pathlib.Path(db_path).resolve().as_uri() + "?mode=ro", uri=True)
    con.row_factory = sqlite3.Row
    try:
        tbls = {r[0] for r in con.execute("SELECT name FROM sqlite_master WHERE type='table'").fetchall()}
        if not {"sessions", "chat_messages"}.issubset(tbls):
            return [], stats
        scols = {r[1] for r in con.execute("PRAGMA table_info(sessions)").fetchall()}
        ccols = {r[1] for r in con.execute("PRAGMA table_info(chat_messages)").fetchall()}
        hc, ht = {"execution_chains", "chain_stages"}.issubset(tbls) and "chain_id" in scols, "tasks" in tbls and "task_id" in scols
        sel = "s.session_id, s.workspace, s.ended_at, s.turn_count, " + ("ec.status AS cs, ec.workspace_path AS cw, ec.source_ref, stg.status AS ss, " if hc else "NULL AS cs, NULL AS cw, NULL AS source_ref, NULL AS ss, ") + ("t.title AS tt, t.description AS td" if ht else "NULL AS tt, NULL AS td")
        joins = (" LEFT JOIN chain_stages stg ON stg.session_id = s.session_id LEFT JOIN execution_chains ec ON ec.id = COALESCE(s.chain_id, stg.chain_id)" if hc else "") + (" LEFT JOIN tasks t ON t.id = s.task_id" if ht else "")
        tc = "content_thinking" if "content_thinking" in ccols else "'' AS content_thinking"
        for sr in con.execute(f"SELECT {sel} FROM sessions s{joins} ORDER BY s.started_at ASC").fetchall():
            if limit and len(episodes) >= limit:
                break
            stats["obs_sessions_scanned"] += 1
            sid = sr["session_id"]
            if (sr["cs"] and sr["cs"] != "completed") or (sr["ss"] and sr["ss"] != "completed") or (not sr["cs"] and not sr["ended_at"] and not (sr["turn_count"] or 0)):
                stats["obs_skipped_incomplete"] += 1; continue
            tlist = con.execute("SELECT tool_use_id, tool_name, tool_input, tool_response, success FROM session_tools WHERE session_id = ? ORDER BY start_time ASC", (sid,)).fetchall() if "session_tools" in tbls else []
            msgs = con.execute(f"SELECT role, content_text, {tc}, content_json FROM chat_messages WHERE session_id = ? ORDER BY turn_number ASC, timestamp ASC", (sid,)).fetchall()
            task, raw_turns = _build_obs_turns(msgs, tlist, {r["tool_use_id"]: r for r in tlist if r["tool_use_id"]})
            task = task or (sr["td"] or sr["tt"] or "").strip() or (str(sr["source_ref"]).strip() if sr["source_ref"] and not str(sr["source_ref"]).startswith("session_") else "")
            ep, reason = _finalize_episode(f"obs:{sid}", "telemetry_observatory", sr["cw"] or sr["workspace"] or "", task, raw_turns, spec, norm_fn, system_prompt, ailang_bin, verify_compile, banned_hashes=banned_hashes)
            stats[f"obs_{reason}"] += 1
            if ep is not None:
                episodes.append(ep)
    finally:
        con.close()
    return episodes, stats


def collect_motoko_paths(globs: list[str], dirs: list[str]) -> list[str]:
    paths = [p for g in globs for p in sorted(glob.glob(os.path.expanduser(g), recursive=True)) if os.path.isfile(p)]
    for d in (os.path.expanduser(x) for x in dirs if os.path.isdir(os.path.expanduser(x))):
        paths.extend(os.path.join(dp, fn) for dp, _, fns in os.walk(d) for fn in sorted(fns) if fn.startswith("session_") and fn.endswith(".jsonl"))
    return list(dict.fromkeys(os.path.abspath(p) for p in paths))


def _collect_all(m_paths: list[str], db_path: str, spec, norm_fn, sys_prompt: str,
                 ailang_bin: str, verify_compile: bool, workers: int, max_sessions: int, banned_hashes=None) -> tuple[list[dict], collections.Counter]:
    stats, episodes, seen_ids = collections.Counter(), [], set()
    scan_paths = m_paths[:max_sessions] if max_sessions else m_paths
    stats["motoko_files_scanned"] = len(scan_paths)
    if scan_paths:
        with cf.ThreadPoolExecutor(max_workers=max(1, workers)) as ex:
            for ep, reason in ex.map(lambda p: extract_motoko_file(p, spec, norm_fn, sys_prompt, ailang_bin, verify_compile, banned_hashes=banned_hashes), scan_paths):
                stats[f"motoko_{reason}"] += 1
                if ep is not None and ep["id"] not in seen_ids:
                    seen_ids.add(ep["id"]); episodes.append(ep)
    if db_path and os.path.isfile(db_path):
        rem = max(0, max_sessions - len(episodes)) if max_sessions else 0
        if not max_sessions or rem > 0:
            try:
                obs_eps, obs_stats = extract_observatory_db(db_path, spec, norm_fn, sys_prompt, ailang_bin, verify_compile, limit=rem, banned_hashes=banned_hashes)
                stats.update(obs_stats)
                for ep in obs_eps:
                    if ep["id"] not in seen_ids:
                        seen_ids.add(ep["id"]); episodes.append(ep)
            except (OSError, sqlite3.Error) as exc:
                stats[f"obs_error:{type(exc).__name__}"] += 1
    return episodes, stats


def extract_all_telemetry(motoko_files: list[str] | None = None, observatory_db: str | None = None,
                          system_prompt: str = DEFAULT_SYSTEM_PROMPT, qspec=None, ailang_bin: str = DEFAULT_AILANG,
                          verify_compile: bool = False, workers: int = 4, max_sessions: int = 0) -> list[dict]:
    """Entrypoint for `build_dataset.py` Stage 2 (Motoko JSONLs + Observatory SQLite DB)."""
    spec, norm_fn = (qspec, load_norm_fn()) if qspec is not None else load_quarantine()
    bh = default_banned_hashes(spec)
    m_paths = list(dict.fromkeys(os.path.abspath(os.path.expanduser(p)) for p in (motoko_files or []) if os.path.isfile(os.path.expanduser(p))))
    db_p = os.path.expanduser(observatory_db) if observatory_db else ""
    episodes, _ = _collect_all(m_paths, db_p, spec, norm_fn, system_prompt, ailang_bin, verify_compile, workers, max_sessions, banned_hashes=bh)
    return episodes


def main(argv=None) -> int:
    ap = argparse.ArgumentParser(description=__doc__)
    for fl, kw in (("--motoko-glob", {"nargs": "*", "default": []}), ("--motoko-dirs", {"nargs": "*", "default": []}),
                    ("--observatory-db", {"default": ""}), ("--out", {"required": True}), ("--report", {"default": ""}),
                    ("--quarantine", {"default": ""}), ("--system-prompt", {"default": ""}), ("--verify-compile", {"action": "store_true"}),
                    ("--ailang-bin", {"default": DEFAULT_AILANG}), ("--max-sessions", {"type": int, "default": 0}), ("--workers", {"type": int, "default": 4})):
        ap.add_argument(fl, **kw)
    a = ap.parse_args(argv)
    spec, norm_fn = load_quarantine(a.quarantine or None)
    bh = default_banned_hashes(spec)
    sys_prompt = DEFAULT_SYSTEM_PROMPT
    if a.system_prompt and os.path.isfile(os.path.expanduser(a.system_prompt)):
        with open(os.path.expanduser(a.system_prompt), encoding="utf-8") as f:
            sys_prompt = f.read().strip()
    episodes, stats = _collect_all(collect_motoko_paths(a.motoko_glob, a.motoko_dirs), os.path.expanduser(a.observatory_db) if a.observatory_db else "",
                                   spec, norm_fn, sys_prompt, a.ailang_bin, a.verify_compile, a.workers, a.max_sessions, banned_hashes=bh)
    os.makedirs(os.path.dirname(os.path.abspath(a.out)), exist_ok=True)
    with open(a.out, "w", encoding="utf-8") as f:
        for ep in episodes:
            f.write(json.dumps(ep, ensure_ascii=False) + "\n")
    rep = {"total_episodes": len(episodes), "stats": dict(sorted(stats.items()))}
    if a.report:
        os.makedirs(os.path.dirname(os.path.abspath(a.report)), exist_ok=True)
        with open(a.report, "w", encoding="utf-8") as f:
            json.dump(rep, f, indent=2)
    print(json.dumps(rep, indent=2))
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
