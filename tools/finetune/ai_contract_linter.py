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
import argparse
import concurrent.futures as cf
import json
import os
import re
import shutil
import subprocess
import tempfile
import time
import urllib.request

AILANG_BIN = os.environ.get("AILANG_BIN") or os.path.expanduser("~/go/bin/ailang")
DEFAULT_MODEL = os.environ.get("LINT_MODEL", "marked/ailang-gemma-4-12b:nvfp4")
DEFAULT_OLLAMA_URL = os.environ.get("LINT_OLLAMA_URL", "http://127.0.0.1:11434")

TRIVIAL_ENSURES = {"", "true", "false", "1 == 1", "0 == 0", "result == result", "(result == result)"}
PURE_EXPORT_RE = re.compile(r"^export\s+pure\s+func\s+([A-Za-z_]\w*)\s*\(", re.M)


def _find_matching_brace(code: str, open_idx: int) -> int:
    n = len(code)
    depth = 0
    i = open_idx
    in_str = False
    while i < n:
        ch = code[i]
        if in_str:
            if ch == "\\" and i + 1 < n:
                i += 2
                continue
            if ch == '"':
                in_str = False
            i += 1
            continue
        if ch == '"':
            in_str = True
            i += 1
            continue
        if ch in ("-", "/") and i + 1 < n and code[i + 1] == ch:
            nl = code.find("\n", i)
            i = n if nl == -1 else nl + 1
            continue
        if ch == "{":
            depth += 1
        elif ch == "}":
            depth -= 1
            if depth == 0:
                return i
        i += 1
    return -1


def locate_function(code: str, fn_name: str) -> dict:
    """Locate header start, body start, body end, and kind ('{' or '=') for `export [pure] func <fn_name>`."""
    m = re.search(rf"^export\s+(?:pure\s+)?func\s+{re.escape(fn_name)}\b", code, re.M)
    if not m:
        raise ValueError(f"function {fn_name} not found")
    hdr_start = m.start()
    i = hdr_start
    n = len(code)
    pdepth = 0
    seen_arrow = False
    in_str = False
    while i < n:
        ch = code[i]
        if in_str:
            if ch == "\\" and i + 1 < n:
                i += 2
                continue
            if ch == '"':
                in_str = False
            i += 1
            continue
        if ch == '"':
            in_str = True
            i += 1
            continue
        if ch in ("-", "/") and i + 1 < n and code[i + 1] == ch:
            nl = code.find("\n", i)
            i = n if nl == -1 else nl + 1
            continue
        if ch in "([":
            pdepth += 1
        elif ch in ")]":
            pdepth = max(0, pdepth - 1)
        elif pdepth == 0:
            if ch == "-" and i + 1 < n and code[i + 1] == ">":
                seen_arrow = True
                i += 2
                continue
            if seen_arrow and ch == "=" and code[i + 1 : i + 2] not in (">", "=") and code[i - 1 : i] not in ("!", "<", ">", "="):
                nl = code.find("\n\n", i)
                body_end = n if nl == -1 else nl
                return {
                    "name": fn_name,
                    "hdr_start": hdr_start,
                    "body_open": i,
                    "body_end": body_end,
                    "kind": "=",
                    "header": code[hdr_start:i].strip(),
                    "body": code[i + 1 : body_end],
                }
            if seen_arrow and ch == "{":
                before = code[hdr_start:i].rstrip()
                if before.endswith("!") or before.endswith("->") or re.search(r"\b(requires|ensures|tests)\s*$", before):
                    close = _find_matching_brace(code, i)
                    if close == -1:
                        break
                    i = close + 1
                    continue
                close = _find_matching_brace(code, i)
                if close == -1:
                    raise ValueError(f"unclosed body brace for {fn_name}")
                return {
                    "name": fn_name,
                    "hdr_start": hdr_start,
                    "body_open": i,
                    "body_end": close + 1,
                    "kind": "{",
                    "header": code[hdr_start:i].strip(),
                    "body": code[i + 1 : close],
                }
        i += 1
    raise ValueError(f"body start not found for {fn_name}")


def discover_uncontracted_pure_funcs(code: str) -> list[str]:
    names = []
    for m in PURE_EXPORT_RE.finditer(code):
        fn = m.group(1)
        try:
            loc = locate_function(code, fn)
        except ValueError:
            continue
        hdr_zone = code[loc["hdr_start"] : loc["body_open"]]
        if re.search(r"\b(requires|ensures|tests)\b", hdr_zone):
            continue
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


def generate_body_mutations(body: str) -> list[str]:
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
    # 4. Flip boolean / comparison operator
    for op, repl in ((" >= ", " < "), (" <= ", " > "), (" < ", " >= "), (" > ", " <= "), (" == ", " != "), ("true", "false")):
        if op in body:
            muts.append(body.replace(op, repl, 1))
            break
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
    with tempfile.TemporaryDirectory() as td:
        work = os.path.join(td, os.path.basename(os.path.abspath(pkg_dir)))
        shutil.copytree(pkg_dir, work, symlinks=True, ignore=shutil.ignore_patterns(".git", "node_modules"))
        target_p = os.path.join(work, rel_file)
        with open(target_p, "w", encoding="utf-8") as f:
            f.write(candidate_code)
        r = subprocess.run([AILANG_BIN, "check", "--verify", rel_file], cwd=work,
                           capture_output=True, text=True, timeout=25)
        out = {}
        jm = re.search(r"\{.*\}", r.stdout, re.S)
        if jm:
            try:
                out = json.loads(jm.group(0))
            except Exception:
                out = {}
        chk_ok = bool(out.get("check", {}).get("passed"))
        ver = out.get("verify", {})
        res = {
            "check_passed": chk_ok,
            "verified": int(ver.get("verified") or 0),
            "counterexample": int(ver.get("counterexample") or 0),
            "verify_results": ver.get("results") or [],
        }
        if chk_ok and run_tests:
            rt = subprocess.run([AILANG_BIN, "test", rel_file], cwd=work,
                                capture_output=True, text=True, timeout=20)
            res["tests_passed"] = (rt.returncode == 0)
            res["tests_out"] = (rt.stdout + rt.stderr)[-300:]
        return res


def check_mutation_non_vacuous(pkg_dir: str, rel_file: str, orig_code: str, loc: dict, req: str, ens: str) -> bool:
    """Return True if at least one type-checking mutation of `fn_name`'s body fails to prove `ens`."""
    for mut_body in generate_body_mutations(loc["body"]):
        if loc["kind"] == "{":
            mut_full = orig_code[: loc["body_open"]] + "{" + mut_body + "}" + orig_code[loc["body_end"] :]
        else:
            mut_full = orig_code[: loc["body_open"]] + "=" + mut_body + orig_code[loc["body_end"] :]
        spliced = splice_clauses(mut_full, loc["body_open"], req=req, ens=ens)
        v = verify_candidate(pkg_dir, rel_file, spliced, run_tests=False)
        if v["check_passed"] and (v["counterexample"] >= 1 or v["verified"] == 0):
            return True
    return False


def lint_function(pkg_dir: str, rel_file: str, fn_name: str, model: str = DEFAULT_MODEL,
                  ollama_url: str = DEFAULT_OLLAMA_URL, trials: int = 2) -> dict:
    orig_code = open(os.path.join(pkg_dir, rel_file), encoding="utf-8").read()
    loc = locate_function(orig_code, fn_name)
    out = {
        "package": os.path.basename(os.path.abspath(pkg_dir)),
        "file": rel_file,
        "function": fn_name,
        "z3_proved": False,
        "non_vacuous": False,
        "z3_counterexample": False,
        "tests_verified": False,
        "requires": "",
        "ensures": "",
        "tests": "",
        "counterexample_detail": "",
        "llm_sec": 0.0,
        "tokens": 0,
        "trials_used": 0,
    }
    for t_idx in range(trials):
        temp = 0.2 if t_idx == 0 else 0.8
        prop, wall, toks = ask_model(orig_code, fn_name, model=model, ollama_url=ollama_url, temp=temp)
        out["llm_sec"] = round(out["llm_sec"] + wall, 2)
        out["tokens"] += toks
        out["trials_used"] += 1
        req = str(prop.get("requires") or "").strip()
        ens = str(prop.get("ensures") or "").strip()
        tst = str(prop.get("tests") or "").strip()

        if not out["z3_proved"] and is_syntactically_nontrivial(ens):
            c_code = splice_clauses(orig_code, loc["body_open"], req=req, ens=ens)
            v = verify_candidate(pkg_dir, rel_file, c_code, run_tests=False)
            if v["check_passed"] and v["verified"] >= 1 and v["counterexample"] == 0:
                non_vac = check_mutation_non_vacuous(pkg_dir, rel_file, orig_code, loc, req, ens)
                if non_vac:
                    out["z3_proved"] = True
                    out["non_vacuous"] = True
                    out["requires"] = req
                    out["ensures"] = ens
            elif v["check_passed"] and v["counterexample"] >= 1:
                out["z3_counterexample"] = True
                out["requires"] = req
                out["ensures"] = ens
                out["counterexample_detail"] = json.dumps(v["verify_results"])[:400]

        if not out["tests_verified"] and tst.startswith("["):
            t_code = splice_clauses(orig_code, loc["body_open"], tests=tst)
            vt = verify_candidate(pkg_dir, rel_file, t_code, run_tests=True)
            if vt["check_passed"] and vt.get("tests_passed"):
                out["tests_verified"] = True
                out["tests"] = tst

        if out["z3_proved"] and out["tests_verified"]:
            break

    out["status"] = (
        "PROVED+TESTS" if (out["z3_proved"] and out["tests_verified"])
        else "PROVED_Z3" if out["z3_proved"]
        else "COUNTEREXAMPLE" if out["z3_counterexample"]
        else "TESTS_ONLY" if out["tests_verified"]
        else "DROPPED_SILENTLY"
    )
    return out


def main(argv=None):
    ap = argparse.ArgumentParser(description=__doc__)
    ap.add_argument("--pkg-dir", required=True, help="Package root directory (containing ailang.toml)")
    ap.add_argument("--file", required=True, help="Relative .ail path inside --pkg-dir")
    ap.add_argument("--functions", nargs="*", default=None, help="Specific function names (default: all uncontracted pure exports)")
    ap.add_argument("--model", default=DEFAULT_MODEL)
    ap.add_argument("--ollama-url", default=DEFAULT_OLLAMA_URL)
    ap.add_argument("--trials", type=int, default=2)
    ap.add_argument("--parallel", type=int, default=2)
    ap.add_argument("--out", default="")
    a = ap.parse_args(argv)

    code = open(os.path.join(a.pkg_dir, a.file), encoding="utf-8").read()
    fns = a.functions or discover_uncontracted_pure_funcs(code)
    t0 = time.perf_counter()
    results = []
    with cf.ThreadPoolExecutor(max_workers=max(1, a.parallel)) as ex:
        futs = {
            ex.submit(lint_function, a.pkg_dir, a.file, fn, a.model, a.ollama_url, a.trials): fn
            for fn in fns
        }
        for fut in cf.as_completed(futs):
            results.append(fut.result())
    results.sort(key=lambda r: fns.index(r["function"]))
    summary = {
        "model": a.model,
        "total_functions": len(results),
        "z3_proved_non_vacuous": sum(1 for r in results if r["z3_proved"] and r["non_vacuous"]),
        "tests_verified": sum(1 for r in results if r["tests_verified"]),
        "z3_counterexamples": sum(1 for r in results if r["z3_counterexample"]),
        "wall_sec": round(time.perf_counter() - t0, 1),
        "results": results,
    }
    if a.out:
        os.makedirs(os.path.dirname(os.path.abspath(a.out)), exist_ok=True)
        json.dump(summary, open(a.out, "w", encoding="utf-8"), indent=2)
    print(json.dumps(summary, indent=2))


if __name__ == "__main__":
    main()
