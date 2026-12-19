#!/usr/bin/env python3
"""Synthesize compiler-verified multi-package edit and CLI-discovery SFT episodes.

Mode A (`synth_pkg_edit`):
  Walks clean `ailang.toml` packages, verifies `ailang check --package .` in a scratch
  copy, injects a typed placeholder or realistic fault into an exported function (preferring
  modules importing a sibling module), captures real compiler diagnostics, and emits multi-turn
  ReadFile -> EditFile -> BashExec(`ailang check --package .`) recovery episodes.

Mode B (`synth_cli_discovery`):
  Grounded in real outputs of `ailang docs <std_module>`, `ailang iface -compact`, and
  `ailang docs --all-functions <filter>`, emits discovery-before-edit episodes writing
  compiler-verified `.ail` modules under realistic project paths (`src/<topic>.ail` or pkg).
"""
from __future__ import annotations

import argparse
import collections
import concurrent.futures as cf
import json
import os
import re
import shutil
import subprocess
import sys
import tempfile
import tomllib

HERE = os.path.dirname(os.path.abspath(__file__))
REPO = os.path.abspath(os.path.join(HERE, "..", ".."))
if HERE not in sys.path:
    sys.path.insert(0, HERE)

import ai_contract_linter as acl  # noqa: E402
import extract_telemetry as et  # noqa: E402

IGNORE_DIRS = {".git", "node_modules", ".ailang", "target", "dist", "__pycache__", ".claude"}
EXPORT_FN_RE = re.compile(r"^export\s+(?:pure\s+)?func\s+([A-Za-z_]\w*)\s*\(", re.M)
IMPORT_RE = re.compile(r"^\s*import\s+([^\s(\n]+)\s*(?:\(([^)]*)\)|as\s+([A-Za-z_]\w*))?", re.M)

_STD_RECIPES: list[dict] = [
    {
        "topic": "text_norm",
        "std_mod": "std/string",
        "filter": "trim",
        "task": "Write `src/text_norm.ail` using `std/string` to normalize CSV tag headers: trim whitespace, lowercase, and join non-empty tokens with `|`.",
        "code": (
            "module src/text_norm\n\n"
            "import std/string (trim, toLower, split, join, length)\n"
            "import std/list (map, filter)\n\n"
            "export pure func normalizeTags(raw: string) -> string {\n"
            "  let parts = split(raw, \",\")\n"
            "  let cleaned = filter(\\s. length(s) > 0, map(\\s. toLower(trim(s)), parts))\n"
            "  join(\"|\", cleaned)\n"
            "}\n"
        ),
    },
    {
        "topic": "math_bounds",
        "std_mod": "std/math",
        "filter": "clampInt",
        "task": "Implement `src/math_bounds.ail` using `std/math` to clamp integer scores and compute positive deltas.",
        "code": (
            "module src/math_bounds\n\n"
            "import std/math (clampInt, absInt, maxInt)\n\n"
            "export pure func boundedGap(a: int, b: int, lo: int, hi: int) -> int {\n"
            "  let ca = clampInt(a, lo, hi)\n"
            "  let cb = clampInt(b, lo, hi)\n"
            "  maxInt(0, absInt(ca - cb))\n"
            "}\n"
        ),
    },
    {
        "topic": "list_metrics",
        "std_mod": "std/list",
        "filter": "foldl",
        "task": "Create `src/list_metrics.ail` using `std/list` to count passing scores and compute the sorted top slice.",
        "code": (
            "module src/list_metrics\n\n"
            "import std/list (filter, length, sortBy, take)\n\n"
            "export pure func topPassing(scores: [int], cutoff: int, limit: int) -> [int] {\n"
            "  let passing = filter(\\x. x >= cutoff, scores)\n"
            "  let ordered = sortBy(\\a b. if a > b then -1 else if a < b then 1 else 0, passing)\n"
            "  take(limit, ordered)\n"
            "}\n\n"
            "export pure func passingCount(scores: [int], cutoff: int) -> int =\n"
            "  length(filter(\\x. x >= cutoff, scores))\n"
        ),
    },
    {
        "topic": "json_config",
        "std_mod": "std/json",
        "filter": "getString",
        "task": "Create `src/json_config.ail` using `std/json` and `std/option` to decode a JSON string and extract a string field with fallback.",
        "code": (
            "module src/json_config\n\n"
            "import std/json (decode, getString)\n"
            "import std/option (getOrElse)\n"
            "import std/result (Result, Ok, Err)\n\n"
            "export pure func extractName(raw: string, fallback: string) -> string =\n"
            "  match decode(raw) {\n"
            "    Ok(doc) => getOrElse(getString(doc, \"name\"), fallback),\n"
            "    Err(_) => fallback\n"
            "  }\n"
        ),
    },
    {
        "topic": "option_chain",
        "std_mod": "std/option",
        "filter": "getOrElse",
        "task": "Write `src/option_chain.ail` using `std/option` to transform optional numeric ports safely.",
        "code": (
            "module src/option_chain\n\n"
            "import std/option (Option, Some, None, map, filter, getOrElse)\n\n"
            "export pure func resolvePort(opt: Option[int], defaultPort: int) -> int {\n"
            "  let valid = filter(\\p. p > 0 && p <= 65535, opt)\n"
            "  getOrElse(map(\\p. p, valid), defaultPort)\n"
            "}\n"
        ),
    },
    {
        "topic": "result_guard",
        "std_mod": "std/result",
        "filter": "getOrElse",
        "task": "Write `src/result_guard.ail` using `std/result` to map and unwrap a division result safely.",
        "code": (
            "module src/result_guard\n\n"
            "import std/result (Result, Ok, Err, map, getOrElse)\n\n"
            "export pure func safeRatioScaled(num: int, den: int) -> int {\n"
            "  let res = if den == 0 then Err(\"zero\") else Ok(num * 100 / den)\n"
            "  getOrElse(map(\\v. v, res), 0)\n"
            "}\n"
        ),
    },
]


def _run_ailang(args: list[str], cwd: str, ailang_bin: str = et.DEFAULT_AILANG, timeout: int = 10) -> tuple[int, str, str]:
    if not os.path.isfile(ailang_bin):
        return 127, "", f"ailang binary not found: {ailang_bin}"
    try:
        r = subprocess.run([ailang_bin, *args], cwd=cwd, capture_output=True, text=True, timeout=timeout)
        return r.returncode, r.stdout, r.stderr
    except (OSError, subprocess.TimeoutExpired) as exc:
        return 1, "", str(exc)


def _copy_pkg(src_dir: str, dst_dir: str):
    shutil.copytree(src_dir, dst_dir, symlinks=True, ignore=shutil.ignore_patterns(*IGNORE_DIRS))


def _load_manifest(pkg_dir: str) -> dict:
    p = os.path.join(pkg_dir, "ailang.toml")
    try:
        with open(p, "rb") as f:
            return tomllib.load(f)
    except (OSError, tomllib.TOMLDecodeError):
        return {}


def find_clean_packages(pkg_roots: list[str], spec) -> list[str]:
    found, seen = [], set()
    for root in pkg_roots:
        r = os.path.expanduser(root)
        if not os.path.isdir(r):
            continue
        for dp, dnames, fns in os.walk(r):
            dnames[:] = sorted(d for d in dnames if d not in IGNORE_DIRS and not et.banned_path(spec, os.path.join(dp, d)))
            if "ailang.toml" in fns:
                ap = os.path.abspath(dp)
                if ap not in seen and not et.banned_path(spec, ap):
                    seen.add(ap)
                    found.append(ap)
    return sorted(found)


def _resolve_sibling_import(pkg_dir: str, pkg_name: str, mod_rel: str, imp: str) -> str | None:
    imp_clean = imp.strip()
    cands = []
    if imp_clean.startswith("./"):
        base_dir = os.path.dirname(mod_rel)
        rel = os.path.normpath(os.path.join(base_dir, imp_clean[2:])).replace("\\", "/") + ".ail"
        cands.append(rel)
    elif pkg_name and imp_clean.startswith(pkg_name + "/"):
        tail = imp_clean[len(pkg_name) + 1:]
        cands.extend([tail + ".ail", "src/" + tail + ".ail"])
    elif imp_clean.startswith("pkg/" + pkg_name + "/"):
        tail = imp_clean[len("pkg/" + pkg_name) + 1:]
        cands.extend([tail + ".ail", "src/" + tail + ".ail"])
    for c in cands:
        c_norm = c.replace("\\", "/").lstrip("./")
        if os.path.isfile(os.path.join(pkg_dir, c_norm)):
            return c_norm
    return None


def _stub_and_fault_for_fn(code: str, loc: dict) -> tuple[str, str, str, str]:
    """Return (stub_fn_text, fault_fn_text, orig_fn_text, diag_hint) with unique replacement spans."""
    orig_fn = code[loc["hdr_start"]:loc["body_end"]]
    hdr = loc["header"]
    ret_m = re.search(r"->\s*([A-Za-z0-9_\[\]{}, ]+?)(?:\s*!|\s*$)", hdr)
    ret_t = ret_m.group(1).strip() if ret_m else ""
    if ret_t == "int":
        stub_body = " 0 " if loc["kind"] == "{" else " 0"
        fault_body = ' "__type_fault__" ' if loc["kind"] == "{" else ' "__type_fault__"'
    elif ret_t == "string":
        stub_body = ' "" ' if loc["kind"] == "{" else ' ""'
        fault_body = " 9999 " if loc["kind"] == "{" else " 9999"
    elif ret_t == "bool":
        stub_body = " false " if loc["kind"] == "{" else " false"
        fault_body = " 123 " if loc["kind"] == "{" else " 123"
    else:
        stub_body = " todo_placeholder() " if loc["kind"] == "{" else " todo_placeholder()"
        fault_body = " unknown_symbol_fault() " if loc["kind"] == "{" else " unknown_symbol_fault()"

    prefix = code[loc["hdr_start"]:loc["body_open"]]
    if loc["kind"] == "{":
        stub_fn = f"{prefix}{{{stub_body}}}"
        fault_fn = f"{prefix}{{{fault_body}}}"
    else:
        stub_fn = f"{prefix}={stub_body}"
        fault_fn = f"{prefix}={fault_body}"
    return stub_fn, fault_fn, orig_fn, ret_t or "inferred"


def _bash_tool_result(cmd_args: list[str], rc: int, stdout: str, stderr: str) -> str:
    return json.dumps({
        "tool": "BashExec", "cmd": " ".join(["ailang", *cmd_args]),
        "exit_code": rc, "stdout": stdout, "stderr": stderr, "truncated": False,
    }, ensure_ascii=False)


def _synth_one_pkg_edit(pkg_dir: str, mod_rel: str, dep_rel: str | None, fn_name: str, with_fault: bool,
                        pkg_name: str, toml_txt: str, spec, norm_fn, sys_prompt: str, ailang_bin: str,
                        banned_hashes=None, prechecked_work: tuple[str, int, str, str] | None = None) -> dict | None:
    mod_abs = os.path.join(pkg_dir, mod_rel)
    with open(mod_abs, encoding="utf-8") as f:
        orig_code = f.read()
    if et.banned_code(spec, norm_fn, orig_code, banned_hashes=banned_hashes) or et.banned_path(spec, mod_rel):
        return None
    try:
        loc = acl.locate_function(orig_code, fn_name)
    except ValueError:
        return None
    stub_fn, fault_fn, orig_fn, ret_t = _stub_and_fault_for_fn(orig_code, loc)
    if orig_code.count(orig_fn) != 1 or orig_fn == fault_fn:
        return None

    def _check_fault_in_work(work: str, rc_ok: int, out_ok: str, err_ok: str):
        nonlocal fault_fn
        mod_work = os.path.join(work, mod_rel)
        stub_c = orig_code.replace(orig_fn, stub_fn, 1)
        fault_c = orig_code.replace(orig_fn, fault_fn, 1)
        try:
            with open(mod_work, "w", encoding="utf-8") as f:
                f.write(fault_c)
            rc_b, out_b, err_b = _run_ailang(["check", "--package", "."], work, ailang_bin)
            if rc_b == 0:
                fault_fn = f"{orig_code[loc['hdr_start']:loc['body_open']]}" + ("{ __missing_pkg_ref() }" if loc["kind"] == "{" else "= __missing_pkg_ref()")
                fault_c = orig_code.replace(orig_fn, fault_fn, 1)
                with open(mod_work, "w", encoding="utf-8") as f:
                    f.write(fault_c)
                rc_b, out_b, err_b = _run_ailang(["check", "--package", "."], work, ailang_bin)
            if rc_b == 0:
                return None
            assert fault_c.count(fault_fn) == 1 and fault_c.replace(fault_fn, orig_fn, 1) == orig_code
            assert stub_c.count(stub_fn) == 1 and stub_c.replace(stub_fn, orig_fn, 1) == orig_code
            return stub_c, fault_c, rc_b, out_b, err_b, rc_ok, out_ok, err_ok
        finally:
            with open(mod_work, "w", encoding="utf-8") as f:
                f.write(orig_code)

    if prechecked_work is not None:
        checked = _check_fault_in_work(*prechecked_work)
    else:
        with tempfile.TemporaryDirectory() as td:
            work = os.path.join(td, "pkg")
            _copy_pkg(pkg_dir, work)
            rc_ok, out_ok, err_ok = _run_ailang(["check", "--package", "."], work, ailang_bin)
            if rc_ok != 0:
                return None
            checked = _check_fault_in_work(work, rc_ok, out_ok, err_ok)
    if checked is None:
        return None
    stub_code, fault_code, rc_bad, out_bad, err_bad, rc_ok, out_ok, err_ok = checked

    dep_txt = ""
    if dep_rel:
        with open(os.path.join(pkg_dir, dep_rel), encoding="utf-8") as f:
            dep_txt = f.read()

    mod_slash = mod_rel.replace("\\", "/")
    dep_slash = dep_rel.replace("\\", "/") if dep_rel else ""
    calls = []
    cid = 1

    def _add(thought: str, name: str, args: dict, result: str, weight: int = 1):
        nonlocal cid
        call_id = f"call_{cid}"; cid += 1
        calls.append({"role": "assistant", "reasoning_content": thought, "content": "", "tool_calls": [
            {"id": call_id, "type": "function", "function": {"name": name, "arguments": json.dumps(args, ensure_ascii=False, sort_keys=True)}}
        ], "weight": weight})
        calls.append({"role": "tool", "tool_call_id": call_id, "name": name, "content": result})

    _add(f"Inspect `ailang.toml` to confirm package `{pkg_name}` exports and effect boundaries before editing `{mod_slash}`.",
         "ReadFile", {"path": "ailang.toml"}, json.dumps({"tool": "ReadFile", "path": "ailang.toml", "content": toml_txt}))
    if dep_slash:
        _add(f"Read sibling dependency `{dep_slash}` so `{fn_name}` in `{mod_slash}` uses exact exported types and signatures.",
             "ReadFile", {"path": dep_slash}, json.dumps({"tool": "ReadFile", "path": dep_slash, "content": dep_txt}))

    start_code, start_fn = (stub_code, stub_fn) if with_fault else (fault_code, fault_fn)
    _add(f"Read `{mod_slash}` to inspect the current definition of `{fn_name}` and its imports.",
         "ReadFile", {"path": mod_slash}, json.dumps({"tool": "ReadFile", "path": mod_slash, "content": start_code}))

    bad_diag = et.first_diag(out_bad + "\n" + err_bad)
    if with_fault:
        _add(f"Draft an initial update to `{fn_name}` in `{mod_slash}`.",
             "EditFile", {"path": mod_slash, "edits": [{"old": stub_fn, "new": fault_fn}]},
             f"Edited `{mod_slash}` (1 block replaced).", weight=0)
        _add(f"Run `ailang check --package .` to verify `{pkg_name}` compiles after the edit.",
             "BashExec", {"cmd": "ailang", "args": ["check", "--package", "."]},
             _bash_tool_result(["check", "--package", "."], rc_bad, out_bad, err_bad), weight=1)
        fix_thought = f"`ailang check --package .` failed ({bad_diag}); restore a type-safe `{ret_t}` implementation for `{fn_name}` in `{mod_slash}` via `EditFile`."
        old_target = fault_fn
    else:
        _add(f"Run `ailang check --package .` on `{pkg_name}` to diagnose any existing package errors in `{mod_slash}`.",
             "BashExec", {"cmd": "ailang", "args": ["check", "--package", "."]},
             _bash_tool_result(["check", "--package", "."], rc_bad, out_bad, err_bad), weight=1)
        fix_thought = f"Compiler reported `{bad_diag}` in `{mod_slash}`. Patch `{fn_name}` in place with `EditFile` matching `{pkg_name}`'s interfaces."
        old_target = fault_fn

    _add(fix_thought, "EditFile", {"path": mod_slash, "edits": [{"old": old_target, "new": orig_fn}]},
         f"Edited `{mod_slash}` (1 block replaced).", weight=1)
    _add(f"Verify the entire package `{pkg_name}` passes `ailang check --package .`.",
         "BashExec", {"cmd": "ailang", "args": ["check", "--package", "."]},
         _bash_tool_result(["check", "--package", "."], rc_ok, out_ok, err_ok), weight=1)

    msgs = [
        {"role": "system", "content": sys_prompt},
        {"role": "user", "content": f"In AILANG package `{pkg_name}`, implement and verify `{fn_name}` in `{mod_slash}`" + (f" (using sibling `{dep_slash}`)" if dep_slash else "") + " so `ailang check --package .` passes."},
        *calls,
        {"role": "assistant", "reasoning_content": f"`ailang check --package .` exited 0 on `{pkg_name}` with `{mod_slash}` verified.", "content": f"Updated `{fn_name}` in `{mod_slash}` and verified `{pkg_name}` passes `ailang check --package .`.", "weight": 1},
    ]
    return et.make_episode(f"synth_pkg:{pkg_name}:{mod_slash}:{fn_name}", "synth_pkg_edit", f"pkg:{pkg_name}", mod_slash, orig_code, msgs, norm_fn)


def synthesize_pkg_episodes(pkg_roots: list[str], spec, norm_fn, sys_prompt: str, ailang_bin: str,
                            max_per_pkg: int = 4, banned_hashes=None) -> list[dict]:
    episodes = []
    for pkg_dir in find_clean_packages(pkg_roots, spec):
        manifest = _load_manifest(pkg_dir)
        pkg_name = str((manifest.get("package") or {}).get("name") or os.path.basename(pkg_dir))
        if et.banned_text(spec, pkg_name) or et.banned_path(spec, pkg_name):
            continue
        with open(os.path.join(pkg_dir, "ailang.toml"), encoding="utf-8") as f:
            toml_txt = f.read()

        cands: list[tuple[int, str, str | None, str]] = []
        ail_file_count = 0
        for dp, dnames, fns in os.walk(pkg_dir):
            dnames[:] = sorted(d for d in dnames if d not in IGNORE_DIRS)
            for fn in sorted(fns):
                if not fn.endswith(".ail"):
                    continue
                ail_file_count += 1
                if ail_file_count > 35:
                    break
                mod_rel = os.path.relpath(os.path.join(dp, fn), pkg_dir).replace("\\", "/")
                if et.banned_path(spec, mod_rel):
                    continue
                with open(os.path.join(dp, fn), encoding="utf-8") as f:
                    code = f.read()
                deps = [d for m in IMPORT_RE.finditer(code) for d in [_resolve_sibling_import(pkg_dir, pkg_name, mod_rel, m.group(1))] if d and d != mod_rel]
                dep_rel = deps[0] if deps else None
                for fn_name in EXPORT_FN_RE.findall(code):
                    cands.append((0 if dep_rel else 1, mod_rel, dep_rel, fn_name))
            if ail_file_count > 35:
                break
        if ail_file_count == 0 or ail_file_count > 35 or not cands:
            continue
        cands.sort()
        with tempfile.TemporaryDirectory() as td:
            work = os.path.join(td, "pkg")
            _copy_pkg(pkg_dir, work)
            rc_ok, out_ok, err_ok = _run_ailang(["check", "--package", "."], work, ailang_bin)
            if rc_ok != 0:
                continue
            prechecked = (work, rc_ok, out_ok, err_ok)
            kept = 0
            max_tries = max(max_per_pkg * 2, 6)
            for idx, (_, mod_rel, dep_rel, fn_name) in enumerate(cands[:max_tries]):
                if kept >= max_per_pkg:
                    break
                ep = _synth_one_pkg_edit(pkg_dir, mod_rel, dep_rel, fn_name, with_fault=(idx % 2 == 0),
                                         pkg_name=pkg_name, toml_txt=toml_txt, spec=spec, norm_fn=norm_fn,
                                         sys_prompt=sys_prompt, ailang_bin=ailang_bin, banned_hashes=banned_hashes,
                                         prechecked_work=prechecked)
                if ep is not None:
                    episodes.append(ep)
                    kept += 1
    return episodes


def _verify_single_file(rel_path: str, code: str, ailang_bin: str) -> tuple[bool, str, str]:
    with tempfile.TemporaryDirectory() as td:
        full = os.path.join(td, rel_path)
        os.makedirs(os.path.dirname(full), exist_ok=True)
        with open(full, "w", encoding="utf-8") as f:
            f.write(code)
        rc, out, err = _run_ailang(["check", rel_path], td, ailang_bin)
        return rc == 0, out, err


def _collect_cli_targets(std_dir: str, examples_dir: str, spec, norm_fn, banned_hashes=None) -> list[dict]:
    targets = []
    if std_dir and os.path.isdir(std_dir):
        for r in _STD_RECIPES:
            mod_file = os.path.join(std_dir, r["std_mod"][4:] + ".ail")
            if os.path.isfile(mod_file):
                targets.append({**r, "target_path": f"src/{r['topic']}.ail"})
    if examples_dir and os.path.isdir(examples_dir):
        for dp, dnames, fns in os.walk(examples_dir):
            dnames[:] = sorted(d for d in dnames if d not in IGNORE_DIRS)
            for fn in sorted(fns):
                if not fn.endswith(".ail"):
                    continue
                ap = os.path.join(dp, fn)
                if et.banned_path(spec, ap):
                    continue
                with open(ap, encoding="utf-8") as f:
                    raw = f.read()
                if et.banned_code(spec, norm_fn, raw, banned_hashes=banned_hashes) or len(raw.splitlines()) > 90:
                    continue
                std_imps = re.findall(r"^\s*import\s+(std/[\w/]+)\s*\(([^)]*)\)", raw, re.M)
                if not std_imps or re.search(r"^\s*import\s+(?!std/)", raw, re.M):
                    continue
                stem = re.sub(r"[^a-zA-Z0-9_]+", "_", os.path.splitext(fn)[0]).strip("_")
                tpath = f"src/{stem}.ail"
                retargeted = re.sub(r"^module\s+\S+", f"module src/{stem}", raw, count=1, flags=re.M)
                if et.banned_code(spec, norm_fn, retargeted, banned_hashes=banned_hashes):
                    continue
                first_mod, first_syms = std_imps[0]
                flt = next((s.strip().split(" as ")[0].strip() for s in first_syms.split(",") if s.strip()), first_mod.split("/")[-1])
                targets.append({
                    "topic": stem, "std_mod": first_mod, "filter": flt, "target_path": tpath,
                    "task": f"Write `{tpath}` using `{first_mod}` (`{flt}`) and verify it with `ailang check`.",
                    "code": retargeted,
                })
    return targets


def synthesize_cli_episodes(std_dir: str, examples_dir: str, pkg_roots: list[str], spec, norm_fn, sys_prompt: str,
                            ailang_bin: str, max_episodes: int = 30, banned_hashes=None) -> list[dict]:
    """Build discovery-before-edit episodes grounded in real `ailang docs` / `ailang iface -compact` stdout."""
    cli_cache: dict[tuple[str, ...], tuple[int, str, str]] = {}

    def _cached(cmd_args: list[str], cwd: str) -> tuple[int, str, str]:
        key = (cwd, *cmd_args)
        if key not in cli_cache:
            cli_cache[key] = _run_ailang(cmd_args, cwd, ailang_bin)
        return cli_cache[key]

    episodes = []
    targets = _collect_cli_targets(std_dir, examples_dir, spec, norm_fn, banned_hashes=banned_hashes)
    pkg_cap = max(1, max_episodes // 3) if targets else max_episodes
    # 1. Clean package iface -compact discovery episodes
    for pkg_dir in find_clean_packages(pkg_roots, spec):
        if len(episodes) >= pkg_cap:
            break
        pkg_name = str((_load_manifest(pkg_dir).get("package") or {}).get("name") or os.path.basename(pkg_dir))
        for dp, dnames, fns in os.walk(pkg_dir):
            dnames[:] = sorted(d for d in dnames if d not in IGNORE_DIRS)
            for fn in sorted(fns):
                if not fn.endswith(".ail") or len(episodes) >= pkg_cap:
                    continue
                mod_rel = os.path.relpath(os.path.join(dp, fn), pkg_dir).replace("\\", "/")
                if et.banned_path(spec, mod_rel):
                    continue
                rc_if, out_if, err_if = _cached(["iface", "-compact", mod_rel], pkg_dir)
                if rc_if != 0 or not out_if.strip():
                    continue
                with open(os.path.join(dp, fn), encoding="utf-8") as f:
                    code = f.read()
                if et.banned_code(spec, norm_fn, code, banned_hashes=banned_hashes):
                    continue
                with tempfile.TemporaryDirectory() as td:
                    work = os.path.join(td, "pkg")
                    _copy_pkg(pkg_dir, work)
                    rc_chk, out_chk, err_chk = _run_ailang(["check", "--package", "."], work, ailang_bin)
                if rc_chk != 0:
                    continue
                msgs = [
                    {"role": "system", "content": sys_prompt},
                    {"role": "user", "content": f"Inspect the exported interface of `{mod_rel}` in package `{pkg_name}` using `ailang iface -compact` and verify the package compiles."},
                    {"role": "assistant", "reasoning_content": f"Inspect `{mod_rel}` via `ailang iface -compact` first to obtain exact exported signatures without guessing.", "content": "", "tool_calls": [
                        {"id": "call_1", "type": "function", "function": {"name": "BashExec", "arguments": json.dumps({"cmd": "ailang", "args": ["iface", "-compact", mod_rel]}, sort_keys=True)}}
                    ], "weight": 1},
                    {"role": "tool", "tool_call_id": "call_1", "name": "BashExec", "content": _bash_tool_result(["iface", "-compact", mod_rel], rc_if, out_if, err_if)},
                    {"role": "assistant", "reasoning_content": f"Confirm package `{pkg_name}` builds cleanly with `ailang check --package .`.", "content": "", "tool_calls": [
                        {"id": "call_2", "type": "function", "function": {"name": "BashExec", "arguments": json.dumps({"cmd": "ailang", "args": ["check", "--package", "."]}, sort_keys=True)}}
                    ], "weight": 1},
                    {"role": "tool", "tool_call_id": "call_2", "name": "BashExec", "content": _bash_tool_result(["check", "--package", "."], rc_chk, out_chk, err_chk)},
                    {"role": "assistant", "reasoning_content": f"Both `ailang iface -compact {mod_rel}` and `ailang check --package .` succeeded.", "content": f"Verified `{mod_rel}` exports and confirmed `{pkg_name}` passes `ailang check --package .`.", "weight": 1},
                ]
                episodes.append(et.make_episode(f"synth_cli:pkg:{pkg_name}:{mod_rel}", "synth_cli_discovery", f"pkg:{pkg_name}", mod_rel, code, msgs, norm_fn))
                break

    # 2. Stdlib discovery-before-edit episodes (`ailang docs`, `ailang docs --all-functions`, `ailang iface -compact`)
    for idx, tgt in enumerate(targets):
        if len(episodes) >= max_episodes:
            break
        ok, out_chk, err_chk = _verify_single_file(tgt["target_path"], tgt["code"], ailang_bin)
        if not ok:
            continue
        mode = idx % 3
        if mode == 0:
            disc_args = ["docs", tgt["std_mod"]]
            disc_thought = f"Before importing from `{tgt['std_mod']}`, run `ailang docs {tgt['std_mod']}` to verify exact export names and type/effect signatures."
        elif mode == 1:
            disc_args = ["iface", "-compact", tgt["std_mod"]]
            disc_thought = f"Inspect `{tgt['std_mod']}` with `ailang iface -compact {tgt['std_mod']}` instead of guessing signatures."
        else:
            disc_args = ["docs", "--all-functions", tgt["filter"]]
            disc_thought = f"Search stdlib signatures with `ailang docs --all-functions {tgt['filter']}` to confirm the exact module and signature before writing `{tgt['target_path']}`."
        rc_d, out_d, err_d = _cached(disc_args, REPO)
        if rc_d != 0 or not out_d.strip():
            continue
        first_sig = next((ln.strip() for ln in out_d.splitlines() if ln.strip() and not ln.startswith("#")), tgt["std_mod"])[:120]
        tpath = tgt["target_path"]
        msgs = [
            {"role": "system", "content": sys_prompt},
            {"role": "user", "content": tgt["task"]},
            {"role": "assistant", "reasoning_content": disc_thought, "content": "", "tool_calls": [
                {"id": "call_1", "type": "function", "function": {"name": "BashExec", "arguments": json.dumps({"cmd": "ailang", "args": disc_args}, sort_keys=True)}}
            ], "weight": 1},
            {"role": "tool", "tool_call_id": "call_1", "name": "BashExec", "content": _bash_tool_result(disc_args, rc_d, out_d, err_d)},
            {"role": "assistant", "reasoning_content": f"Verified `{tgt['std_mod']}` interface (`{first_sig}`). Write `{tpath}` matching `module {tpath[:-4]}` and imported signatures.", "content": "", "tool_calls": [
                {"id": "call_2", "type": "function", "function": {"name": "WriteFile", "arguments": json.dumps({"path": tpath, "content": tgt["code"]}, ensure_ascii=False, sort_keys=True)}}
            ], "weight": 1},
            {"role": "tool", "tool_call_id": "call_2", "name": "WriteFile", "content": f"Wrote {len(tgt['code'].encode('utf-8'))} bytes to {tpath}\n\nailang check: OK - file type-checks."},
            {"role": "assistant", "reasoning_content": f"Run `ailang check {tpath}` to verify the module compiles cleanly.", "content": "", "tool_calls": [
                {"id": "call_3", "type": "function", "function": {"name": "BashExec", "arguments": json.dumps({"cmd": "ailang", "args": ["check", tpath]}, sort_keys=True)}}
            ], "weight": 1},
            {"role": "tool", "tool_call_id": "call_3", "name": "BashExec", "content": _bash_tool_result(["check", tpath], 0, out_chk, err_chk)},
            {"role": "assistant", "reasoning_content": f"`ailang check {tpath}` exited 0 with verified `{tgt['std_mod']}` imports.", "content": f"Created `{tpath}` using `{tgt['std_mod']}` and verified `ailang check {tpath}` passes.", "weight": 1},
        ]
        episodes.append(et.make_episode(f"synth_cli:{tgt['std_mod']}:{tgt['topic']}", "synth_cli_discovery", f"cli:{tgt['std_mod']}", tpath, tgt["code"], msgs, norm_fn))
    return episodes


def synthesize_all(pkg_roots: list[str] | None = None, std_dir: str = "", examples_dir: str | None = None,
                   system_prompt: str = et.DEFAULT_SYSTEM_PROMPT, qspec=None, ailang_bin: str = et.DEFAULT_AILANG,
                   max_per_pkg: int = 4, max_cli_episodes: int = 36) -> list[dict]:
    """Entrypoint for `build_dataset.py` Stage 3 (package edits + CLI discovery)."""
    spec, norm_fn = (qspec, et.load_norm_fn()) if qspec is not None else et.load_quarantine()
    roots = list(pkg_roots or [])
    bh = et.default_banned_hashes(spec, roots or [REPO])
    if examples_dir is None:
        cand_ex = os.path.join(os.path.dirname(os.path.abspath(std_dir)), "examples") if std_dir else os.path.join(REPO, "examples")
        examples_dir = cand_ex if os.path.isdir(cand_ex) else ""
    pkg_eps = synthesize_pkg_episodes(roots, spec, norm_fn, system_prompt, ailang_bin, max_per_pkg=max_per_pkg, banned_hashes=bh) if roots else []
    cli_eps = synthesize_cli_episodes(std_dir, examples_dir or "", roots, spec, norm_fn, system_prompt, ailang_bin, max_episodes=max_cli_episodes, banned_hashes=bh)
    return pkg_eps + cli_eps


def main(argv=None) -> int:
    ap = argparse.ArgumentParser(description=__doc__)
    ap.add_argument("--pkg-roots", nargs="*", default=[])
    ap.add_argument("--std-dir", default=os.path.join(REPO, "std"))
    ap.add_argument("--examples-dir", default="")
    ap.add_argument("--out", required=True)
    ap.add_argument("--report", default="")
    ap.add_argument("--quarantine", default="")
    ap.add_argument("--system-prompt", default="")
    ap.add_argument("--ailang-bin", default=et.DEFAULT_AILANG)
    ap.add_argument("--max-per-pkg", type=int, default=4)
    ap.add_argument("--max-cli-episodes", type=int, default=30)
    a = ap.parse_args(argv)

    spec, norm_fn = et.load_quarantine(a.quarantine or None)
    bh = et.default_banned_hashes(spec, a.pkg_roots or [REPO])
    sys_prompt = et.DEFAULT_SYSTEM_PROMPT
    if a.system_prompt and os.path.isfile(os.path.expanduser(a.system_prompt)):
        with open(os.path.expanduser(a.system_prompt), encoding="utf-8") as f:
            sys_prompt = f.read().strip()

    pkg_eps = synthesize_pkg_episodes(a.pkg_roots, spec, norm_fn, sys_prompt, a.ailang_bin, max_per_pkg=a.max_per_pkg, banned_hashes=bh) if a.pkg_roots else []
    cli_eps = synthesize_cli_episodes(os.path.expanduser(a.std_dir) if a.std_dir else "", os.path.expanduser(a.examples_dir) if a.examples_dir else "", a.pkg_roots, spec, norm_fn, sys_prompt, a.ailang_bin, max_episodes=a.max_cli_episodes, banned_hashes=bh)
    all_eps = pkg_eps + cli_eps
    os.makedirs(os.path.dirname(os.path.abspath(a.out)), exist_ok=True)
    with open(a.out, "w", encoding="utf-8") as f:
        for ep in all_eps:
            f.write(json.dumps(ep, ensure_ascii=False) + "\n")
    rep = {"total_episodes": len(all_eps), "synth_pkg_edit": len(pkg_eps), "synth_cli_discovery": len(cli_eps)}
    if a.report:
        os.makedirs(os.path.dirname(os.path.abspath(a.report)), exist_ok=True)
        with open(a.report, "w", encoding="utf-8") as f:
            json.dump(rep, f, indent=2)
    print(json.dumps(rep, indent=2))
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
