#!/usr/bin/env python3
"""Compiler- & Z3-Refereed Semantic Contract Linter (Symbiosis Mission Reference Oracle).

Uses `AILANG 12B` (`marked/ailang-gemma-4-12b:nvfp4` by default) to propose formal `requires` /
`ensures` contracts and boundary `tests [...]` for uncontracted exported pure functions, then
filters every proposal through `ailang check --verify` (Z3) + `ailang test` + a Z3 mutation
non-vacuity check:

  1. Compile & Prove Gate: `ailang check --verify` must pass with `verified >= 1` and
     `counterexample == 0` (non-compiling proposals are dropped with zero false-positive noise).
  2. Non-Vacuity Mutation Gate: perturbs the target function body in a scratch copy (e.g. shifting
     an integer constant, flipping a boolean/comparison, or altering a string literal) and re-runs
     `ailang check --verify`. A contract is marked `non_vacuous: true` only if at least one type-valid
     body mutation is REFUTED (or fails to prove) by Z3 — automatically rejecting structural
     tautologies such as `match result { Ok(_) => true, Err(_) => true }`.
  3. Parallel Function Batching (`--parallel 4`): dispatches up to N functions concurrently to
     amortize weight bandwidth on 4-slot Ollama / vLLM servers.

Per Symbiosis Mission D-6, this script serves as the tested Python reference oracle for the
upcoming pure-AILANG port (`! {FS, Process, Net}`) and `motoko-ext-ailang-lint` extension.
"""
from __future__ import annotations

import argparse, json, os, re, shutil, subprocess, tempfile, time, urllib.request
import concurrent.futures as cf

import extract_telemetry as et  # noqa: E402

def _default_ailang_bin() -> str:
    env_bin = os.environ.get("AILANG_BIN")
    if env_bin:
        return env_bin
    home_bin = os.path.expanduser("~/go/bin/ailang")
    if os.path.isfile(home_bin):
        return home_bin
    return shutil.which("ailang") or home_bin

AILANG_BIN = _default_ailang_bin()
DEFAULT_MODEL = os.environ.get("LINT_MODEL", "marked/ailang-gemma-4-12b:nvfp4")
DEFAULT_OLLAMA_URL = os.environ.get("LINT_OLLAMA_URL", "http://127.0.0.1:11434")

TRIVIAL_ENSURES = {"", "true", "false", "1 == 1", "0 == 0", "result == result", "(result == result)"}
PURE_EXPORT_RE = re.compile(r"^export\s+pure\s+func\s+([A-Za-z_]\w*)\s*\(", re.M)
ANY_EXPORT_RE = re.compile(r"^export\s+(?:pure\s+)?func\s+([A-Za-z_]\w*)\s*\(", re.M)
CONTRACT_SYSTEM_PROMPT = "You are AILANG's formal contract verifier. Given a pure exported function, add non-trivial Z3-verifiable `requires` / `ensures` contracts (and boundary `tests` when helpful) matching exact types."


def _find_matching_brace(code: str, open_idx: int) -> int:
    n, depth, i, in_str = len(code), 0, open_idx, False
    while i < n:
        ch = code[i]
        if in_str:
            if ch == "\\" and i + 1 < n: i += 2; continue
            if ch == '"': in_str = False
            i += 1; continue
        if ch == '"': in_str = True; i += 1; continue
        if ch in ("-", "/") and i + 1 < n and code[i + 1] == ch:
            nl = code.find("\n", i); i = n if nl == -1 else nl + 1; continue
        if ch == "{": depth += 1
        elif ch == "}":
            depth -= 1
            if depth == 0: return i
        i += 1
    return -1


def locate_function(code: str, fn_name: str) -> dict:
    """Locate header start, body start, body end, and kind ('{' or '=') for `export [pure] func <fn_name>`."""
    m = re.search(rf"^export\s+(?:pure\s+)?func\s+{re.escape(fn_name)}\b", code, re.M)
    if not m: raise ValueError(f"function {fn_name} not found")
    hdr_start, i, n, pdepth, seen_arrow, in_str = m.start(), m.start(), len(code), 0, False, False
    while i < n:
        ch = code[i]
        if in_str:
            if ch == "\\" and i + 1 < n: i += 2; continue
            if ch == '"': in_str = False
            i += 1; continue
        if ch == '"': in_str = True; i += 1; continue
        if ch in ("-", "/") and i + 1 < n and code[i + 1] == ch:
            nl = code.find("\n", i); i = n if nl == -1 else nl + 1; continue
        if ch in "([": pdepth += 1
        elif ch in ")]": pdepth = max(0, pdepth - 1)
        elif pdepth == 0:
            if ch == "-" and i + 1 < n and code[i + 1] == ">": seen_arrow = True; i += 2; continue
            if seen_arrow and ch == "=" and code[i + 1 : i + 2] not in (">", "=") and code[i - 1 : i] not in ("!", "<", ">", "="):
                nl = code.find("\n\n", i); body_end = n if nl == -1 else nl
                return {"name": fn_name, "hdr_start": hdr_start, "body_open": i, "body_end": body_end, "kind": "=", "header": code[hdr_start:i].strip(), "body": code[i + 1 : body_end]}
            if seen_arrow and ch == "{":
                before = code[hdr_start:i].rstrip()
                if before.endswith("!") or before.endswith("->") or re.search(r"\b(requires|ensures|tests)\s*$", before):
                    close = _find_matching_brace(code, i)
                    if close == -1: break
                    i = close + 1; continue
                close = _find_matching_brace(code, i)
                if close == -1: raise ValueError(f"unclosed body brace for {fn_name}")
                return {"name": fn_name, "hdr_start": hdr_start, "body_open": i, "body_end": close + 1, "kind": "{", "header": code[hdr_start:i].strip(), "body": code[i + 1 : close]}
        i += 1
    raise ValueError(f"body start not found for {fn_name}")


def discover_uncontracted_pure_funcs(code: str) -> list[str]:
    names = []
    for m in PURE_EXPORT_RE.finditer(code):
        fn = m.group(1)
        try: loc = locate_function(code, fn)
        except ValueError: continue
        if not re.search(r"\b(requires|ensures|tests)\b", code[loc["hdr_start"] : loc["body_open"]]):
            names.append(fn)
    return names


def splice_clauses(code: str, body_open: int, req: str = "", ens: str = "", tests: str = "") -> str:
    clauses = []
    if req:
        clauses.append(f"  requires {{ {req} }}")
    if ens:
        clauses.append(f"  ensures {{ {ens} }}")
    if tests:
        t_clean = tests.strip()
        if t_clean.startswith("tests"):
            t_clean = t_clean[len("tests") :].strip()
        clauses.append(f"  tests {t_clean}")
    if not clauses:
        return code
    return code[:body_open].rstrip() + "\n" + "\n".join(clauses) + "\n" + code[body_open:]


def is_syntactically_nontrivial(ens: str) -> bool:
    s = re.sub(r"\s+", " ", (ens or "").strip())
    if s.lower() in TRIVIAL_ENSURES or "result" not in s:
        return False
    m = re.match(r"^\(?([A-Za-z0-9_.]+)\s*==\s*([A-Za-z0-9_.]+)\)?$", s)
    if m and m.group(1) == m.group(2):
        return False
    # Reject exhaustive ADT wildcard tautologies like `match result { Ok(_) => true, Err(_) => true }`
    arms = re.findall(r"=>\s*([A-Za-z0-9_]+)", s)
    if "match result" in s and arms and all(a == "true" for a in arms):
        return False
    return True


def generate_body_mutations(body: str, header: str = "") -> list[str]:
    """Generate up to 3 small type-preserving body perturbations to test contract non-vacuity."""
    muts = []
    # 1. Perturb first integer literal
    m_int = re.search(r"(?<![A-Za-z0-9_.])(\d+)(?![A-Za-z0-9_.])", body)
    if m_int:
        v = int(m_int.group(1))
        alt = "-1" if v == 0 else str(v + 999)
        muts.append(body[: m_int.start()] + alt + body[m_int.end() :])
    # 2. Perturb float literal
    m_flt = re.search(r"(?<![A-Za-z0-9_])(\d+\.\d+)", body)
    if m_flt:
        v = float(m_flt.group(1))
        muts.append(body[: m_flt.start()] + f"{v + 9999.0:.1f}" + body[m_flt.end() :])
    # 3. Perturb string literal
    m_str = re.search(r'"([^"]*)"', body)
    if m_str:
        muts.append(body[: m_str.start()] + '""' + body[m_str.end() :] if m_str.group(1) else body[: m_str.start()] + '"__mut__"' + body[m_str.end() :])
    # 4. Flip boolean / comparison / arithmetic operator
    for op, repl in ((" >= ", " < "), (" <= ", " > "), (" < ", " >= "), (" > ", " <= "), (" == ", " != "), ("true", "false"), (" + ", " - "), (" - ", " + ")):
        if op in body:
            muts.append(body.replace(op, repl, 1))
            break
    # 5. Return-type-aware constant fallback for trivial single-var bodies like `{ x }`
    if len(muts) < 3 and header:
        ret_m = re.search(r"->\s*([A-Za-z0-9_\[\]]+)", header)
        ret_t = ret_m.group(1) if ret_m else ""
        fallbacks = {"int": "\n  -9999\n", "float": "\n  -9999.0\n", "bool": "\n  false\n", "string": '\n  "__mut__"\n'}
        if ret_t in fallbacks and fallbacks[ret_t].strip() != body.strip():
            muts.append(fallbacks[ret_t])
    return muts[:3]


def ask_model(file_code: str, fn_name: str, model: str, ollama_url: str, temp: float) -> tuple[dict, float, int]:
    lease = os.environ.get("AILANG_RIG_LEASE", "").strip()
    hdrs = {"Content-Type": "application/json"}
    if lease and lease != "none":
        hdrs["X-Rig-Lease"] = lease
    user_msg = (
        f"You are AILANG's formal contract & edge-case linter. Inspect `{fn_name}` in the module below and "
        f"propose a non-trivial Z3 postcondition (`ensures`), optional precondition (`requires`), and 3 boundary "
        f"inline `tests`.\n"
        f"Rules:\n"
        f"- In `ensures`, `result` names the return value. Only use pure expressions/imports already in scope in this file "
        f"(never write trivial `true`, `result == result`, or `Ok(_) => true, Err(_) => true`).\n"
        f"- For `tests`, 1-arg functions use `[(arg1, expected), ...]`; multi-arg functions wrap args in a tuple "
        f"`[((a, b), expected), ...]`; 0-arg functions use `[((), expected)]`.\n"
        f"- Reply with ONLY a single JSON object:\n"
        f"{{\"requires\": \"\", \"ensures\": \"<bool expr>\", \"tests\": \"[...]\" }}\n\n"
        f"```ailang\n{file_code}\n```"
    )
    payload = json.dumps({
        "model": model,
        "messages": [{"role": "user", "content": user_msg}],
        "stream": False,
        "options": {"temperature": temp, "num_predict": 900, "num_ctx": 16384},
    }).encode("utf-8")
    t0 = time.perf_counter()
    req = urllib.request.Request(f"{ollama_url.rstrip('/')}/api/chat", data=payload, headers=hdrs)
    with urllib.request.urlopen(req, timeout=180) as resp:
        d = json.loads(resp.read().decode("utf-8"))
    wall = time.perf_counter() - t0
    content = (d.get("message") or {}).get("content") or ""
    toks = int(d.get("eval_count") or 0)
    m = re.search(r"\{.*\}", content, re.S)
    if not m:
        return {}, wall, toks
    try:
        return json.loads(m.group(0)), wall, toks
    except json.JSONDecodeError:
        return {}, wall, toks


def verify_candidate(pkg_dir: str, rel_file: str, candidate_code: str, run_tests: bool = False) -> dict:
    rel_norm = rel_file.replace("\\", "/")
    has_pkg = os.path.isfile(os.path.join(pkg_dir, "ailang.toml"))
    with tempfile.TemporaryDirectory() as td:
        work = os.path.join(td, os.path.basename(os.path.abspath(pkg_dir)) or "pkg")
        if has_pkg:
            shutil.copytree(pkg_dir, work, symlinks=True, ignore=shutil.ignore_patterns(".git", "node_modules", ".ailang", "eval_results", "target", "dist", ".claude", "__pycache__"))
        else:
            src_sub, dst_sub = os.path.dirname(os.path.join(pkg_dir, rel_norm)), os.path.join(work, os.path.dirname(rel_norm))
            os.makedirs(dst_sub, exist_ok=True)
            for fn in (os.listdir(src_sub) if os.path.isdir(src_sub) else []):
                if fn.endswith(".ail"):
                    shutil.copy2(os.path.join(src_sub, fn), os.path.join(dst_sub, fn))
        target_p = os.path.join(work, rel_norm)
        os.makedirs(os.path.dirname(target_p), exist_ok=True)
        with open(target_p, "w", encoding="utf-8") as f:
            f.write(candidate_code)
        cmd = [AILANG_BIN, "check", "--verify"] + ([] if has_pkg else ["--relax-modules"]) + [rel_norm]
        try:
            r = subprocess.run(cmd, cwd=work, capture_output=True, text=True, timeout=12)
        except (OSError, subprocess.TimeoutExpired):
            return {"check_passed": False, "verified": 0, "counterexample": 0, "verify_results": [], "raw_json": {}}
        jm = re.search(r"\{.*\}", r.stdout, re.S)
        try:
            out = json.loads(jm.group(0)) if jm else {}
        except Exception:
            out = {}
        chk_ok, ver = bool(out.get("check", {}).get("passed")), out.get("verify", {})
        res = {"check_passed": chk_ok, "verified": int(ver.get("verified") or 0),
               "counterexample": int(ver.get("counterexample") or 0), "verify_results": ver.get("results") or [], "raw_json": out}
        if chk_ok and run_tests:
            try:
                rt = subprocess.run([AILANG_BIN, "test", rel_norm], cwd=work, capture_output=True, text=True, timeout=12)
                res.update({"tests_passed": rt.returncode == 0, "tests_out": (rt.stdout + rt.stderr)[-300:]})
            except (OSError, subprocess.TimeoutExpired):
                res.update({"tests_passed": False, "tests_out": "timeout"})
        return res


def _fn_verified(v: dict, fn_name: str = "") -> bool:
    if not (v.get("check_passed") and v.get("verified", 0) >= 1 and v.get("counterexample", 0) == 0):
        return False
    return next((r.get("status") == "verified" for r in (v.get("verify_results") or []) if fn_name and r.get("function") == fn_name), True)


def find_non_vacuous_witness(pkg_dir: str, rel_file: str, orig_code: str, loc: dict, req: str = "", ens: str = "",
                             existing_contracts: bool = False) -> dict | None:
    """Return mutation witness dict if at least one type-checking mutation fails to prove `ens`."""
    fn_name, fallback = loc.get("name", ""), None
    for mut_body in generate_body_mutations(loc["body"], loc.get("header", "")):
        mut_full = orig_code[: loc["body_open"]] + ("{" + mut_body + "}" if loc["kind"] == "{" else "=" + mut_body) + orig_code[loc["body_end"] :]
        cand = mut_full if existing_contracts else splice_clauses(mut_full, loc["body_open"], req=req, ens=ens)
        v = verify_candidate(pkg_dir, rel_file, cand, run_tests=False)
        if not v.get("check_passed"):
            continue
        fn_res = next((r for r in (v.get("verify_results") or []) if r.get("function") == fn_name), None)
        has_cex = (fn_res.get("status") == "counterexample") if fn_res else (v.get("counterexample", 0) >= 1)
        if has_cex:
            return {"mutated_body": mut_body, "mutated_code": cand,
                    "verify_report": v.get("raw_json") or {"verify": {"counterexample": v["counterexample"], "results": v["verify_results"]}},
                    "counterexample_results": [fn_res] if fn_res else v.get("verify_results") or [], "has_counterexample": True}
        if ((fn_res.get("status") != "verified") if fn_res else (v.get("verified", 0) == 0)) and fallback is None:
            fallback = {"mutated_body": mut_body, "mutated_code": cand, "verify_report": v.get("raw_json") or {},
                        "counterexample_results": v.get("verify_results") or [], "has_counterexample": False}
    return fallback


def check_mutation_non_vacuous(pkg_dir: str, rel_file: str, orig_code: str, loc: dict, req: str, ens: str) -> bool:
    """Return True if at least one type-checking mutation of `fn_name`'s body fails to prove `ens`."""
    return find_non_vacuous_witness(pkg_dir, rel_file, orig_code, loc, req=req, ens=ens) is not None


def lint_function(pkg_dir: str, rel_file: str, fn_name: str, model: str = DEFAULT_MODEL,
                  ollama_url: str = DEFAULT_OLLAMA_URL, trials: int = 2) -> dict:
    with open(os.path.join(pkg_dir, rel_file), encoding="utf-8") as f:
        orig_code = f.read()
    loc = locate_function(orig_code, fn_name)
    out = {"package": os.path.basename(os.path.abspath(pkg_dir)), "file": rel_file.replace("\\", "/"),
           "function": fn_name, "z3_proved": False, "non_vacuous": False, "z3_counterexample": False,
           "tests_verified": False, "verified": 0, "counterexample": 0, "requires": "", "ensures": "",
           "tests": "", "counterexample_detail": "", "llm_sec": 0.0, "tokens": 0, "trials_used": 0}
    for t_idx in range(trials):
        prop, wall, toks = ask_model(orig_code, fn_name, model=model, ollama_url=ollama_url, temp=0.2 if t_idx == 0 else 0.8)
        out["llm_sec"], out["tokens"], out["trials_used"] = round(out["llm_sec"] + wall, 2), out["tokens"] + toks, out["trials_used"] + 1
        req, ens, tst = str(prop.get("requires") or "").strip(), str(prop.get("ensures") or "").strip(), str(prop.get("tests") or "").strip()
        if not out["z3_proved"] and is_syntactically_nontrivial(ens):
            c_code = splice_clauses(orig_code, loc["body_open"], req=req, ens=ens)
            v = verify_candidate(pkg_dir, rel_file, c_code, run_tests=False)
            if _fn_verified(v, fn_name):
                witness = find_non_vacuous_witness(pkg_dir, rel_file, orig_code, loc, req=req, ens=ens)
                if witness is not None:
                    out.update({"z3_proved": True, "non_vacuous": True, "requires": req, "ensures": ens,
                                "verified": int(v["verified"]), "counterexample": int(v["counterexample"]),
                                "verify_report": v.get("raw_json") or {}, "mutation_witness": witness, "contracted_code": c_code})
            elif v["check_passed"] and v["counterexample"] >= 1:
                out.update({"z3_counterexample": True, "requires": req, "ensures": ens,
                            "counterexample": int(v["counterexample"]), "counterexample_detail": json.dumps(v["verify_results"])[:400]})
        if not out["tests_verified"] and tst.startswith("["):
            vt = verify_candidate(pkg_dir, rel_file, splice_clauses(orig_code, loc["body_open"], tests=tst), run_tests=True)
            if vt["check_passed"] and vt.get("tests_passed"):
                out["tests_verified"], out["tests"] = True, tst
                if out["z3_proved"]:
                    out["contracted_code"] = splice_clauses(orig_code, loc["body_open"], req=out["requires"], ens=out["ensures"], tests=tst)
        if out["z3_proved"] and out["tests_verified"]:
            break
    out["status"] = ("PROVED+TESTS" if (out["z3_proved"] and out["tests_verified"]) else "PROVED_Z3" if out["z3_proved"]
                     else "COUNTEREXAMPLE" if out["z3_counterexample"] else "TESTS_ONLY" if out["tests_verified"] else "DROPPED_SILENTLY")
    return out


def _strip_fn_contracts(code: str, fn_name: str) -> tuple[str, str, str, str]:
    loc = locate_function(code, fn_name)
    hdr_zone = code[loc["hdr_start"]:loc["body_open"]]
    vals, spans = {"requires": "", "ensures": "", "tests": ""}, []
    for kw in ("requires", "ensures"):
        m = re.search(rf"\b{kw}\s*\{{", hdr_zone)
        if m and (cl := _find_matching_brace(hdr_zone, op := hdr_zone.find("{", m.start()))) != -1:
            vals[kw] = hdr_zone[op + 1:cl].strip()
            spans.append((m.start(), cl + 1))
    if (m_t := re.search(r"\btests\s*\[", hdr_zone)):
        op, depth = hdr_zone.find("[", m_t.start()), 0
        for i in range(op, len(hdr_zone)):
            depth += (1 if hdr_zone[i] == "[" else (-1 if hdr_zone[i] == "]" else 0))
            if depth == 0:
                vals["tests"] = hdr_zone[op:i + 1].strip()
                spans.append((m_t.start(), i + 1))
                break
    if not spans:
        return code, vals["requires"], vals["ensures"], vals["tests"]
    kept, prev = [], 0
    for s, e in sorted(spans):
        kept.append(hdr_zone[prev:s]); prev = e
    clean_hdr = re.sub(r"[ \t]*\n[ \t]*\n", "\n", "".join(kept) + hdr_zone[prev:]).rstrip() + " "
    return code[:loc["hdr_start"]] + clean_hdr + code[loc["body_open"]:], vals["requires"], vals["ensures"], vals["tests"]


def audit_record_to_sft_episodes(record: dict, source_code: str, spec=None, norm_fn=None,
                                 banned_hashes=None, system_prompt: str | None = None) -> list[dict]:
    """Convert a verified, non-vacuous audit record into `z3_contract_pair` (+ optional `z3_contract_repair`) episodes."""
    verified = int(record["verified"]) if "verified" in record else (1 if record.get("z3_proved") else 0)
    counterexample = int(record["counterexample"]) if "counterexample" in record else (1 if record.get("z3_counterexample") else 0)
    if verified < 1 or counterexample != 0 or not bool(record.get("non_vacuous")):
        return []
    if spec is None or norm_fn is None:
        spec, norm_fn = et.load_quarantine()
    rel_file, fn_name, pkg = et.sanitize_path_str(record.get("file") or "module.ail"), str(record.get("function") or ""), str(record.get("package") or "")
    if et.banned_path(spec, rel_file) or et.banned_text(spec, source_code) or et.banned_code(spec, norm_fn, source_code, banned_hashes=banned_hashes):
        return []
    uncontracted, ex_req, ex_ens, ex_tst = _strip_fn_contracts(source_code, fn_name)
    req = str(record.get("requires") or "").strip() or ex_req
    ens = str(record.get("ensures") or "").strip() or ex_ens
    tst = str(record.get("tests") or "").strip() or ex_tst
    if not is_syntactically_nontrivial(ens):
        return []
    contracted = str(record.get("contracted_code") or "") or (source_code if (ex_ens or ex_req) else splice_clauses(uncontracted, locate_function(uncontracted, fn_name)["body_open"], req=req, ens=ens, tests=tst))
    if et.banned_code(spec, norm_fn, contracted, banned_hashes=banned_hashes):
        return []
    fam = f"pkg:{pkg}" if pkg and "/" in pkg else et._infer_family_group(rel_file, contracted, f"z3:{rel_file}")
    pair_thought = f"Analyze `{fn_name}` in `{rel_file}` for Z3 formal verification: " + (f"enforce `requires {{ {req} }}`; " if req else "") + f"prove `ensures {{ {ens} }}`" + (f" with boundary `tests {tst}`." if tst else ".")
    episodes = [et.make_episode(f"z3_pair:{rel_file}:{fn_name}", "z3_contract_pair", fam, rel_file, contracted, [
        {"role": "system", "content": system_prompt or CONTRACT_SYSTEM_PROMPT},
        {"role": "user", "content": f"Add formal Z3-verifiable contracts (`requires`/`ensures`)" + (" and inline `tests`" if tst else "") + f" to `{fn_name}` in `{rel_file}`, returning the complete AILANG module.\n\n```ailang\n{uncontracted.strip()}\n```"},
        {"role": "assistant", "reasoning_content": pair_thought, "content": contracted, "weight": 1},
    ], norm_fn)]

    witness = record.get("mutation_witness") or {}
    mut_code = str(witness.get("mutated_code") or "")
    if witness.get("has_counterexample") and mut_code and mut_code != contracted:
        try:
            bad_loc, good_loc = locate_function(mut_code, fn_name), locate_function(contracted, fn_name)
            bad_span, good_span = mut_code[bad_loc["hdr_start"]:bad_loc["body_end"]], contracted[good_loc["hdr_start"]:good_loc["body_end"]]
        except ValueError:
            bad_span = good_span = ""
        if bad_span and good_span and mut_code.count(bad_span) == 1 and mut_code.replace(bad_span, good_span, 1) == contracted:
            cex_json = json.dumps(witness.get("verify_report") or {"verify": {"counterexample": 1, "results": witness.get("counterexample_results") or []}}, ensure_ascii=False)
            pass_json = json.dumps(record.get("verify_report") or {"check": {"passed": True}, "verify": {"outcome": "verified", "verified": verified, "counterexample": 0}}, ensure_ascii=False)
            cex_items = witness.get("counterexample_results") or []
            hint = (" (" + ", ".join(f"{m['name']}={m['value']}" for m in cex_items[0]["model"][:4]) + ")") if (cex_items and isinstance(cex_items[0], dict) and cex_items[0].get("model")) else ""
            def _b(args): return json.dumps(args, ensure_ascii=False, sort_keys=True)
            episodes.append(et.make_episode(f"z3_repair:{rel_file}:{fn_name}", "z3_contract_repair", fam, rel_file, contracted, [
                {"role": "system", "content": system_prompt or et.DEFAULT_SYSTEM_PROMPT},
                {"role": "user", "content": f"Verify `{fn_name}` in `{rel_file}` using `ailang check --verify` and repair any Z3 contract violation."},
                {"role": "assistant", "reasoning_content": f"Read `{rel_file}` to inspect `{fn_name}` and its contracts.", "content": "", "tool_calls": [{"id": "call_1", "type": "function", "function": {"name": "ReadFile", "arguments": _b({"path": rel_file})}}], "weight": 1},
                {"role": "tool", "tool_call_id": "call_1", "name": "ReadFile", "content": json.dumps({"tool": "ReadFile", "path": rel_file, "content": contracted})},
                {"role": "assistant", "reasoning_content": f"Test candidate body edit in `{fn_name}`.", "content": "", "tool_calls": [{"id": "call_2", "type": "function", "function": {"name": "EditFile", "arguments": _b({"path": rel_file, "edits": [{"old": good_span, "new": bad_span}]})}}], "weight": 0},
                {"role": "tool", "tool_call_id": "call_2", "name": "EditFile", "content": f"Edited `{rel_file}` (1 block replaced)."},
                {"role": "assistant", "reasoning_content": f"Run `ailang check --verify {rel_file}` to verify Z3 obligations.", "content": "", "tool_calls": [{"id": "call_3", "type": "function", "function": {"name": "BashExec", "arguments": _b({"cmd": "ailang", "args": ["check", "--verify", rel_file]})}}], "weight": 1},
                {"role": "tool", "tool_call_id": "call_3", "name": "BashExec", "content": json.dumps({"tool": "BashExec", "cmd": f"ailang check --verify {rel_file}", "exit_code": 1, "stdout": cex_json, "stderr": "", "truncated": False}, ensure_ascii=False)},
                {"role": "assistant", "reasoning_content": f"Z3 refuted `{fn_name}` with counterexample{hint} violating `ensures {{ {ens} }}`. Restore contract-compliant body via `EditFile`.", "content": "", "tool_calls": [{"id": "call_4", "type": "function", "function": {"name": "EditFile", "arguments": _b({"path": rel_file, "edits": [{"old": bad_span, "new": good_span}]})}}], "weight": 1},
                {"role": "tool", "tool_call_id": "call_4", "name": "EditFile", "content": f"Edited `{rel_file}` (1 block replaced)."},
                {"role": "assistant", "reasoning_content": f"Re-run `ailang check --verify {rel_file}` to confirm Z3 proves `{fn_name}`.", "content": "", "tool_calls": [{"id": "call_5", "type": "function", "function": {"name": "BashExec", "arguments": _b({"cmd": "ailang", "args": ["check", "--verify", rel_file]})}}], "weight": 1},
                {"role": "tool", "tool_call_id": "call_5", "name": "BashExec", "content": json.dumps({"tool": "BashExec", "cmd": f"ailang check --verify {rel_file}", "exit_code": 0, "stdout": pass_json, "stderr": "", "truncated": False}, ensure_ascii=False)},
                {"role": "assistant", "reasoning_content": f"`ailang check --verify {rel_file}` passed with `counterexample: 0`.", "content": f"Repaired `{fn_name}` in `{rel_file}` and verified Z3 contracts pass.", "weight": 1},
            ], norm_fn))
    return episodes


def verify_existing_contract_file(pkg_dir: str, rel_file: str, spec=None, norm_fn=None, banned_hashes=None) -> list[tuple[dict, str]]:
    """Offline CPU-only Z3 verification + non-vacuity check on already-contracted `.ail` files."""
    if spec is None or norm_fn is None:
        spec, norm_fn = et.load_quarantine()
    rel_norm = rel_file.replace("\\", "/")
    full_p = os.path.join(pkg_dir, rel_norm)
    if et.banned_path(spec, full_p) or et.banned_path(spec, rel_norm):
        return []
    with open(full_p, encoding="utf-8") as f:
        code = f.read()
    if et.banned_text(spec, code) or et.banned_code(spec, norm_fn, code, banned_hashes=banned_hashes) or ("ensures" not in code and "requires" not in code):
        return []
    cands = []
    for m in ANY_EXPORT_RE.finditer(code):
        fn_name = m.group(1)
        try: loc = locate_function(code, fn_name)
        except ValueError: continue
        if not re.search(r"\b(requires|ensures)\b", code[loc["hdr_start"]:loc["body_open"]]): continue
        _, req, ens, tst = _strip_fn_contracts(code, fn_name)
        if is_syntactically_nontrivial(ens):
            cands.append((fn_name, loc, req, ens, tst))
    if not cands:
        return []
    v = verify_candidate(pkg_dir, rel_norm, code, run_tests=False)
    if not (v.get("check_passed") and v.get("verified", 0) >= 1 and v.get("counterexample", 0) == 0):
        return []
    records = []
    for fn_name, loc, req, ens, tst in cands:
        if not _fn_verified(v, fn_name): continue
        witness = find_non_vacuous_witness(pkg_dir, rel_norm, code, loc, req=req, ens=ens, existing_contracts=True)
        if witness is None: continue
        records.append(({
            "package": os.path.basename(os.path.abspath(pkg_dir)), "file": rel_norm, "function": fn_name,
            "z3_proved": True, "non_vacuous": True, "z3_counterexample": False, "tests_verified": bool(tst),
            "verified": int(v["verified"]), "counterexample": int(v["counterexample"]),
            "requires": req, "ensures": ens, "tests": tst, "status": "PROVED+TESTS" if tst else "PROVED_Z3",
            "verify_report": v.get("raw_json") or {}, "mutation_witness": witness, "contracted_code": code,
        }, code))
    return records


def _resolve_scan_target(path: str, stop_root: str) -> tuple[str, str]:
    abs_f = os.path.abspath(path)
    cur, stop = os.path.dirname(abs_f), os.path.abspath(stop_root)
    while True:
        if os.path.isfile(os.path.join(cur, "ailang.toml")):
            return cur, os.path.relpath(abs_f, cur).replace("\\", "/")
        if cur == stop or os.path.dirname(cur) == cur:
            break
        cur = os.path.dirname(cur)
    try:
        with open(abs_f, encoding="utf-8", errors="ignore") as f:
            head = f.read(1024)
        m = re.search(r"^\s*module\s+([A-Za-z0-9_/-]+)", head, re.M)
        if m:
            mod_suf = m.group(1).strip("/") + ".ail"
            if abs_f.replace("\\", "/").endswith("/" + mod_suf):
                root_dir = abs_f
                for _ in range(mod_suf.count("/") + 1): root_dir = os.path.dirname(root_dir)
                return root_dir, mod_suf
    except OSError:
        pass
    return stop, os.path.relpath(abs_f, stop).replace("\\", "/")


def _scan_existing_contracts(roots: list[str], spec, norm_fn, max_functions: int = 0,
                             banned_hashes=None, system_prompt: str | None = None) -> tuple[list[dict], list[dict]]:
    targets = []
    skip_dirs = {".git", "node_modules", ".ailang", ".claude", "target", "dist", "testdata", "eval_results", ".godot"}
    pkg_ail_counts: dict[str, int] = {}
    for sdir in roots:
        root = os.path.abspath(os.path.expanduser(sdir))
        if not os.path.isdir(root): continue
        for dp, dnames, fns in os.walk(root):
            dnames[:] = sorted(d for d in dnames if d not in skip_dirs and not d.startswith(".wt-") and not et.banned_path(spec, os.path.join(dp, d)))
            for fn in sorted(fns):
                if not fn.endswith(".ail"): continue
                ap_f = os.path.join(dp, fn)
                if et.banned_path(spec, ap_f): continue
                try:
                    with open(ap_f, encoding="utf-8", errors="ignore") as f_chk:
                        txt = f_chk.read()
                except OSError:
                    continue
                if "ensures" not in txt:
                    continue
                pdir, rfile = _resolve_scan_target(ap_f, root)
                if os.path.isfile(os.path.join(pdir, "ailang.toml")):
                    if pdir not in pkg_ail_counts:
                        pkg_ail_counts[pdir] = sum(1 for _, _, pfs in os.walk(pdir) for pf in pfs if pf.endswith(".ail"))
                    if pkg_ail_counts[pdir] > 35:
                        continue
                targets.append((pdir, rfile))
    results, sft_eps = [], []
    max_target_files = max_functions * 2 if max_functions else len(targets)
    for pdir, rfile in targets[:max_target_files]:
        if max_functions and len(results) >= max_functions: break
        for rec, src in verify_existing_contract_file(pdir, rfile, spec, norm_fn, banned_hashes=banned_hashes):
            results.append(rec)
            sft_eps.extend(audit_record_to_sft_episodes(rec, src, spec=spec, norm_fn=norm_fn, banned_hashes=banned_hashes, system_prompt=system_prompt))
            if max_functions and len(results) >= max_functions: break
    return results, sft_eps


def extract_existing_contract_sft(roots: list[str] | None = None, system_prompt: str | None = None,
                                  qspec=None, max_functions: int = 0) -> list[dict]:
    """Entrypoint for `build_dataset.py` Stage 4 (CPU-only verified Z3 contracts -> SFT JSONL rows)."""
    spec, norm_fn = (qspec, et.load_norm_fn()) if qspec is not None else et.load_quarantine()
    scan_roots = list(roots or [])
    if not scan_roots:
        return []
    bh = et.default_banned_hashes(spec, scan_roots)
    _, sft_eps = _scan_existing_contracts(scan_roots, spec, norm_fn, max_functions=max_functions, banned_hashes=bh, system_prompt=system_prompt)
    return sft_eps


def main(argv=None):
    ap = argparse.ArgumentParser(description=__doc__)
    for fl, kw in (("--pkg-dir", {"default": ""}), ("--file", {"default": ""}), ("--functions", {"nargs": "*", "default": None}),
                    ("--model", {"default": DEFAULT_MODEL}), ("--ollama-url", {"default": DEFAULT_OLLAMA_URL}),
                    ("--trials", {"type": int, "default": 2}), ("--parallel", {"type": int, "default": 2}),
                    ("--out", {"default": ""}), ("--emit-sft-jsonl", {"default": ""}), ("--from-existing-contracts", {"action": "store_true"}),
                    ("--scan-dirs", {"nargs": "*", "default": []}), ("--quarantine", {"default": ""}), ("--max-functions", {"type": int, "default": 0})):
        ap.add_argument(fl, **kw)
    a = ap.parse_args(argv)
    spec, norm_fn = et.load_quarantine(a.quarantine or None)
    bh = et.default_banned_hashes(spec, a.scan_dirs or ([a.pkg_dir] if a.pkg_dir else None))
    t0, results, sft_eps = time.perf_counter(), [], []

    if a.from_existing_contracts:
        if a.pkg_dir and a.file:
            for rec, src in verify_existing_contract_file(a.pkg_dir, a.file, spec, norm_fn, banned_hashes=bh):
                results.append(rec)
                if a.emit_sft_jsonl: sft_eps.extend(audit_record_to_sft_episodes(rec, src, spec=spec, norm_fn=norm_fn, banned_hashes=bh))
        if a.scan_dirs:
            r2, e2 = _scan_existing_contracts(a.scan_dirs, spec, norm_fn, max_functions=a.max_functions, banned_hashes=bh)
            results.extend(r2); sft_eps.extend(e2 if a.emit_sft_jsonl else [])
    else:
        if not a.pkg_dir or not a.file:
            ap.error("--pkg-dir and --file are required unless --from-existing-contracts is set")
        with open(os.path.join(a.pkg_dir, a.file), encoding="utf-8") as f: code = f.read()
        fns = a.functions or discover_uncontracted_pure_funcs(code)
        with cf.ThreadPoolExecutor(max_workers=max(1, a.parallel)) as ex:
            results = [fut.result() for fut in cf.as_completed({ex.submit(lint_function, a.pkg_dir, a.file, fn, a.model, a.ollama_url, a.trials): fn for fn in fns})]
        results.sort(key=lambda r: fns.index(r["function"]))
        if a.emit_sft_jsonl:
            for rec in results: sft_eps.extend(audit_record_to_sft_episodes(rec, code, spec=spec, norm_fn=norm_fn, banned_hashes=bh))

    if a.emit_sft_jsonl:
        os.makedirs(os.path.dirname(os.path.abspath(a.emit_sft_jsonl)), exist_ok=True)
        with open(a.emit_sft_jsonl, "w", encoding="utf-8") as f:
            for ep in sft_eps: f.write(json.dumps(ep, ensure_ascii=False) + "\n")

    summary = {"model": "offline-z3" if a.from_existing_contracts else a.model, "total_functions": len(results),
               "z3_proved_non_vacuous": sum(1 for r in results if r["z3_proved"] and r["non_vacuous"]),
               "tests_verified": sum(1 for r in results if r["tests_verified"]),
               "z3_counterexamples": sum(1 for r in results if r["z3_counterexample"]), "sft_episodes_emitted": len(sft_eps),
               "wall_sec": round(time.perf_counter() - t0, 1),
               "results": [{k: v for k, v in r.items() if k not in ("verify_report", "mutation_witness", "contracted_code")} for r in results]}
    if a.out:
        os.makedirs(os.path.dirname(os.path.abspath(a.out)), exist_ok=True)
        with open(a.out, "w", encoding="utf-8") as f:
            json.dump(summary, f, indent=2)
    print(json.dumps(summary, indent=2))
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
