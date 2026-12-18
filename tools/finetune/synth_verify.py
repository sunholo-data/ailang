#!/usr/bin/env python3
"""Synthesize Round 7 g2 self-verification episodes and single-turn contract data.

Generates three verified episode families + single-turn verified modules using the
pinned AILANG toolchain and Z3 solver, replaying every episode in a fresh workspace:
  - z3-repair:          buggy write (no_loss) -> ai-check counterexample -> edit -> verified -> run
  - inline-test-repair: buggy write (no_loss) -> ailang test failure -> edit -> test pass -> run
  - verified-clean:     read -> write -> ai-check && test -> run -> exact stdout compare
"""
import argparse, collections, concurrent.futures as cf, hashlib, json, os, random, re, shutil, subprocess, sys, tempfile, time

HERE = os.path.dirname(os.path.abspath(__file__))
if HERE not in sys.path:
    sys.path.insert(0, HERE)
import thoughts  # noqa: E402

REPO = os.path.abspath(os.path.join(HERE, "..", ".."))
FT = os.path.expanduser("~/models/finetune")
PINNED_AILANG = os.path.join(FT, "bin", "pinned", "ailang")
PINNED_STDLIB = os.path.join(FT, "std-ft3", "std")
Z3_BIN_DIR = "/opt/homebrew/bin"
REL = "benchmark/solution.ail"
TEMPLATE = "module benchmark/solution\n// DO NOT CHANGE THE MODULE DECLARATION ABOVE!\n// TODO: Add your solution code below\n\n"
BANNED = tuple(thoughts.DONE)
_VER_RE = re.compile(r"_v\d+$")
_MOD_RE = re.compile(r"^\s*module\s+([\w/.\-]+)", re.M)
_DUR_JSON_RE = re.compile(r'("duration"\s*:\s*)\d+')
_DUR_TEST_RE = re.compile(r"\b\d+(?:\.\d+)?(?:µs|ms|s)\b")
_ANSI_RE = re.compile(r"\x1b\[[0-9;]*m")
_RC_RE = re.compile(r"\n\nCommand exited with code (\d+)\Z")


def _read_text(path):
    with open(path, encoding="utf-8") as f:
        return f.read()


def _write_text(path, text):
    with open(path, "w", encoding="utf-8") as f:
        f.write(text)


def load_heldout_set(path=None):
    """Load core, stretch, and retired_excluded benchmark IDs from heldout.json."""
    h = json.loads(_read_text(os.path.expanduser(path) if path else os.path.join(HERE, "heldout.json")))
    return set(h["core"] + h["stretch"] + h.get("retired_excluded", []))

def is_heldout(name_or_path, held):
    """Return True if benchmark ID, _vN variant, or path segment matches held-out set."""
    if not name_or_path:
        return False
    base = set(held) | {_VER_RE.sub("", h) for h in held}
    s = str(name_or_path).replace("\\", "/").strip()
    if s in held or _VER_RE.sub("", s) in base:
        return True
    return any(c and (c in held or _VER_RE.sub("", c) in base) for p in s.split("/") for c in (p, os.path.splitext(p)[0]))

def check_not_heldout(name_or_path, held):
    """Raise ValueError if NAME_OR_PATH matches any held-out benchmark."""
    if is_heldout(name_or_path, held):
        raise ValueError(f"Refusing held-out item: {name_or_path}")

class VerifyToolchain:
    """Pinned ailang + stdlib + Z3 on PATH."""

    def __init__(self, ailang=PINNED_AILANG, stdlib=PINNED_STDLIB, z3_dir=Z3_BIN_DIR):
        self.bindir = tempfile.mkdtemp(prefix="ft-verify-bin-")
        os.symlink(os.path.expanduser(ailang), os.path.join(self.bindir, "ailang"))
        parts = [self.bindir] + ([z3_dir] if z3_dir and os.path.isdir(z3_dir) else []) + [os.environ.get("PATH", "")]
        self.env = dict(os.environ, PATH=os.pathsep.join(parts), AILANG_STDLIB_PATH=os.path.expanduser(stdlib))
        self.env.pop("AILANG_TRACE", None)

    def close(self):
        shutil.rmtree(self.bindir, ignore_errors=True)

class VerifyWorkspace:
    """Isolated benchmark workspace matching pi's read/write/edit/bash tools."""

    def __init__(self, tc):
        self.tc, self.dir = tc, tempfile.mkdtemp(prefix="ft-verify-ws-")
        os.makedirs(os.path.join(self.dir, "benchmark"), exist_ok=True)
        _write_text(os.path.join(self.dir, REL), TEMPLATE)

    def _file(self, path):
        if not path.endswith(REL):
            raise ValueError(f"unexpected path: {path}")
        return os.path.join(self.dir, REL)

    def read(self, path): return _read_text(self._file(path))

    def write(self, path, content):
        _write_text(self._file(path), content)
        return f"Successfully wrote to {path}"

    def edit(self, path, edits):
        cur = self.read(path)
        for e in edits:
            if cur.count(e["oldText"]) != 1:
                raise ValueError("edit oldText is not unique")
            cur = cur.replace(e["oldText"], e["newText"], 1)
        _write_text(self._file(path), cur)
        return f"Successfully replaced {len(edits)} block(s) in {path}."

    def bash(self, cmd, timeout=45):
        try:
            m = subprocess.run(["/bin/bash", "-c", cmd], cwd=self.dir, env=self.tc.env, stdout=subprocess.PIPE, stderr=subprocess.STDOUT, text=True, timeout=timeout)
            s = subprocess.run(["/bin/bash", "-c", cmd], cwd=self.dir, env=self.tc.env, capture_output=True, text=True, timeout=timeout)
        except subprocess.TimeoutExpired:
            return None, None, None
        if m.returncode != s.returncode or "ft-verify-ws-" in m.stdout:
            return None, None, None
        return ((m.stdout + f"\n\nCommand exited with code {m.returncode}") if m.returncode else (m.stdout or "(no output)")), s.stdout, m.returncode

    def close(self): shutil.rmtree(self.dir, ignore_errors=True)


def _norm_out(text):
    return _DUR_TEST_RE.sub("<DUR>", _DUR_JSON_RE.sub(r"\1<DUR>", text))


def replay_episode(ep, tc=None):
    """Replay every tool step of EP in a fresh directory and verify exit codes and outputs."""
    owned, tc, ws = tc is None, tc or VerifyToolchain(), None
    try:
        ws = VerifyWorkspace(tc)
        for st in ep.get("steps", []):
            name, args = st["call"]["name"], st["call"]["args"]
            if name in ("read", "write", "edit"):
                got = {"read": ws.read, "write": ws.write, "edit": ws.edit}[name](**args)
                if got != st["result"]:
                    return False
            elif name == "bash":
                got, _, rc = ws.bash(args["command"])
                m = _RC_RE.search(st["result"])
                if got is None or rc != (int(m.group(1)) if m else 0) or _norm_out(got) != _norm_out(st["result"]):
                    return False
            else:
                return False
        return True
    except (ValueError, OSError, KeyError):
        return False
    finally:
        if ws:
            ws.close()
        if owned:
            tc.close()


def fake_ws(rnd, bid):
    slug = re.sub(r"[^\w]+", "_", bid)
    a = "".join(rnd.choice("abcdefghijklmnopqrstuvwxyz0123456789") for _ in range(2))
    b = "".join(rnd.choice("abcdefghijklmnopqrstuvwxyz0123456789") for _ in range(28))
    return f"/var/folders/{a}/{b}/T/ailang_eval/{slug}_pi-gemma4-12b-ft_20260701_{rnd.randint(1000,99999)}_t1/{slug}_ailang_pi_{rnd.randint(1000,99999)}"


def render_task_prompt(spec, ws_path):
    caps, sol, exp = ",".join(spec.get("caps") or ["IO"]), f"{ws_path}/{REL}", spec["expected_stdout"].rstrip("\n")
    return (
        f"You are solving an AILANG benchmark.\n\n## Task\n\n{spec['description']}\n\n{spec['task_prompt']}\n\n"
        f"**IMPORTANT: Write your complete solution to: {sol}**\n\nExpected output:\n{exp}\n\n"
        f"## Constraints\n\n- Timeout: 60 seconds\n- Write your solution to: **{sol}**\n"
        f"- Run your solution with: ailang run --entry main --caps {caps} {REL}\n- Your solution must produce output matching the expected output exactly\n\n"
        f"## Verification (REQUIRED)\n\n**Before finishing, you MUST verify your solution works correctly:**\n\n"
        f"1. **Run your solution:** `ailang run --entry main --caps {caps} {REL}`\n2. **Check the output matches expected output exactly**\n"
        "3. **If output doesn't match, fix and re-run until it matches**\n4. **Only finish once you've confirmed output is correct**\n\n"
        "**Available tools:** `ailang run`, `ailang check`, `ailang test`\n\nGood luck!"
    )

def _unique_edit(code, old, new):
    if code.count(old) == 1 and code.replace(old, new, 1) != code:
        return [{"oldText": old, "newText": new}]
    old_ls, new_ls = code.splitlines(), code.replace(old, new, 1).splitlines()
    diffs = [i for i in range(min(len(old_ls), len(new_ls))) if old_ls[i] != new_ls[i]]
    if not diffs or len(old_ls) != len(new_ls):
        return None
    ob = "\n".join(old_ls[max(0, diffs[0] - 1):min(len(old_ls), diffs[-1] + 2)])
    nb = "\n".join(new_ls[max(0, diffs[0] - 1):min(len(new_ls), diffs[-1] + 2)])
    return [{"oldText": ob, "newText": nb}] if code.count(ob) == 1 else None

def _extract_z3_witness(res_text):
    data = json.loads(res_text.split("\n\nCommand exited")[0])
    if not data.get("check", {}).get("passed") or data.get("verify", {}).get("outcome") != "counterexample":
        raise ValueError("missing passing check + Z3 counterexample")
    ce = next(r for r in data["verify"]["results"] if r.get("status") == "counterexample")
    params = [m for m in ce.get("model", []) if str(m.get("name", "")).startswith("$p_")]
    return ce["function"], (", ".join(f"{m['name']} = {m['value']}" for m in params) if params else "returned model")

def _extract_test_failure(res_text):
    clean = _ANSI_RE.sub("", res_text)
    m_fn, m_exp = re.search(r"✗\s+(\w+_test_\d+)", clean), re.search(r"test\s+\d+:\s+(expected\s+.+?,\s+got\s+.+)", clean)
    tname = m_fn.group(1) if m_fn else "inline_test"
    return (tname.rsplit("_test_", 1)[0] if "_test_" in tname else tname), tname, (m_exp.group(1).strip() if m_exp else "assertion mismatch")

def _closing_note(rnd, tag, exp, fn_hint=""):
    lines = exp.rstrip("\n").splitlines()
    n, fq, lq = len(lines), f"`{lines[0]}`" if lines else "(empty)", f"`{lines[-1]}`" if lines else "(empty)"
    bank = {
        "z3": [f"`ailang ai-check` proved all contracts verified after fixing `{fn_hint}`, and `ailang run` prints the {n} expected line(s) starting with {fq}.",
               f"Z3 verification succeeded with 0 counterexamples on `{fn_hint}`, and the {n} output line(s) ({fq}..{lq}) match the spec."],
        "test": [f"All inline tests now pass after patching `{fn_hint}`, and the {n} output line(s) ending with {lq} match expected stdout.",
                 f"`ailang test` reports all checks green after updating `{fn_hint}`, and `ailang run` reproduces all {n} expected line(s) ({fq})."],
        "clean": [f"`ailang ai-check` verified the contracts, `ailang test` passed all inline checks, and `ailang run` matches all {n} expected line(s) ({fq}..{lq}).",
                  f"Both Z3 proof and inline tests passed on the first run, and stdout matches the {n} expected line(s) ({fq})."],
    }
    ft = rnd.choice(bank[tag])
    if any(b in ft for b in BANNED):
        raise ValueError("banned closing sentence")
    return ft

def _run_step(ws, steps, name, args, thought, no_loss=False):
    if name == "bash":
        res, out, rc = ws.bash(args["command"])
        if res is None:
            raise RuntimeError("bash timeout or non-deterministic")
        steps.append({"thought": thought, "call": {"name": name, "args": args}, "result": res})
        return res, out, rc
    res = {"read": ws.read, "write": ws.write, "edit": ws.edit}[name](**args)
    st = {"thought": thought, "call": {"name": name, "args": args}, "result": res}
    if no_loss:
        st["no_loss"] = True
    steps.append(st)
    return res, None, 0

def _start_ws(tc, rnd, ws_path, content, write_thought, no_loss):
    path, ws, steps = rnd.choice([f"{ws_path}/{REL}", REL]), VerifyWorkspace(tc), []
    _run_step(ws, steps, "read", {"path": f"{ws_path}/{REL}"}, rnd.choice([
        "Read the solution template first so the module header stays exact.",
        "Inspect the starter file at the task path before writing code."]))
    _run_step(ws, steps, "write", {"path": path, "content": content}, write_thought.format(path=path), no_loss=no_loss)
    return path, ws, steps

def _finish_ep(ws, steps, rnd, spec, ws_path, kind, final, tag, fn_hint, meta):
    caps = ",".join(spec.get("caps") or ["IO"])
    _, out, rrc = _run_step(ws, steps, "bash", {"command": f"ailang run --entry main --caps {caps} {REL}"},
                            "Run `ailang run` and compare stdout line by line against expected output.")
    if rrc != 0 or out.rstrip("\n") != spec["expected_stdout"].rstrip("\n"):
        raise ValueError(f"stdout mismatch on {kind}")
    return {"benchmark": spec["id"], "group": spec["group"], "kind": kind, "split": "train",
            "task_prompt": render_task_prompt(spec, ws_path), "steps": steps, "final": final,
            "final_thought": _closing_note(rnd, tag, spec["expected_stdout"], fn_hint), "meta": meta}

def build_z3_repair_episode(tc, rnd, spec, ws_path):
    """Build and verify a z3-repair episode where buggy write (no_loss) triggers Z3 counterexample."""
    path, ws, steps = _start_ws(tc, rnd, ws_path, spec["buggy_code"], "Write the implementation with `requires`/`ensures` contracts to `{path}`, then verify with `ailang ai-check`.", True)
    try:
        res1, _, rc1 = _run_step(ws, steps, "bash", {"command": f"ailang ai-check {REL}"}, "Run `ailang ai-check` to type-check and verify contracts with Z3.")
        if rc1 != 1:
            raise ValueError(f"expected ai-check rc=1, got {rc1}")
        fn, witness = _extract_z3_witness(res1)
        edits = _unique_edit(spec["buggy_code"], spec["edit_old"], spec["edit_new"])
        if not edits:
            raise ValueError("non-unique z3 edit")
        _run_step(ws, steps, "edit", {"path": path, "edits": edits},
                  f"Type-checking passed, but `ailang ai-check` found a Z3 counterexample in `{fn}` at {witness}. Replace `{spec['edit_old'].strip()}` with `{spec['edit_new'].strip()}` so the postcondition holds.")
        res2, _, rc2 = _run_step(ws, steps, "bash", {"command": f"ailang ai-check {REL}"}, f"Re-run `ailang ai-check` to confirm Z3 verifies `{fn}` with 0 counterexamples.")
        if rc2 != 0 or json.loads(res2).get("verify", {}).get("outcome") != "verified":
            raise ValueError("fixed code failed ai-check")
        if "tests [" in spec["fixed_code"] and _run_step(ws, steps, "bash", {"command": f"ailang test {REL}"}, "Run `ailang test` to verify all inline tests pass alongside the Z3 proof.")[2] != 0:
            raise ValueError("inline tests failed on fixed code")
        return _finish_ep(ws, steps, rnd, spec, ws_path, "z3-repair", f"Verified `{fn}` in `{REL}` (`ailang ai-check` outcome: verified) and confirmed `ailang run` matches expected output.", "z3", fn, {"family": "z3-repair", "witness": witness, "function": fn})
    finally:
        ws.close()

def build_inline_test_episode(tc, rnd, spec, ws_path):
    """Build and verify an inline-test-repair episode where ailang test catches a helper bug."""
    path, ws, steps = _start_ws(tc, rnd, ws_path, spec["buggy_code"], "Write the multi-helper solution with inline `tests [...]` blocks to `{path}`, then run `ailang test`.", True)
    try:
        res1, _, rc1 = _run_step(ws, steps, "bash", {"command": f"ailang test {REL}"}, "Run `ailang test` to verify every helper against its inline test cases.")
        if rc1 != 1 or "✗" not in res1:
            raise ValueError(f"expected ailang test failure, got rc={rc1}")
        fn, tname, detail = _extract_test_failure(res1)
        edits = _unique_edit(spec["buggy_code"], spec["edit_old"], spec["edit_new"])
        if not edits:
            raise ValueError("non-unique inline edit")
        _run_step(ws, steps, "edit", {"path": path, "edits": edits},
                  f"`ailang test` caught `{tname}` in helper `{fn}` ({detail}). Edit `{fn}` from `{spec['edit_old'].strip()}` to `{spec['edit_new'].strip()}`.")
        res2, _, rc2 = _run_step(ws, steps, "bash", {"command": f"ailang test {REL}"}, f"Re-run `ailang test` to confirm `{tname}` and all inline tests pass.")
        if rc2 != 0 or "All tests passed!" not in res2:
            raise ValueError("inline tests failed after edit")
        return _finish_ep(ws, steps, rnd, spec, ws_path, "inline-test-repair", f"Repaired helper `{fn}` in `{REL}`; `ailang test` passes all checks and `ailang run` matches expected output.", "test", fn, {"family": "inline-test-repair", "failing_test": tname, "function": fn})
    finally:
        ws.close()

def build_verified_clean_episode(tc, rnd, spec, ws_path):
    """Build a clean first-pass verified episode: read -> write -> ai-check && test -> run."""
    _, ws, steps = _start_ws(tc, rnd, ws_path, spec["fixed_code"], "Write the complete solution with contracts and inline `tests [...]` to `{path}`.", False)
    try:
        res_chk, _, rc_chk = _run_step(ws, steps, "bash", {"command": f"ailang ai-check {REL} && ailang test {REL}"}, "Run `ailang ai-check && ailang test` to verify contracts with Z3 and execute inline tests.")
        if rc_chk != 0 or '"verified"' not in res_chk or "All tests passed!" not in res_chk:
            raise ValueError("clean episode failed ai-check && test")
        return _finish_ep(ws, steps, rnd, spec, ws_path, "verified-clean", f"Wrote `{REL}`, verified contracts with `ailang ai-check`, passed `ailang test`, and matched stdout with `ailang run`.", "clean", "", {"family": "verified-clean"})
    finally:
        ws.close()


def _mk_z3(tpl, idx, desc, task, fn, sig, req, ens, tests, bug, fix, calls, exp, adt=""):
    hdr = f"module benchmark/solution\n\n{adt}\n" if adt else "module benchmark/solution\n\n"
    meta = f"export pure func {fn}{sig}\n" + (f"  requires {{ {req} }}\n" if req else "") + f"  ensures {{ {ens} }}\n  tests {tests}\n"
    main_b = ";\n  ".join(f"println(show({c}))" for c in calls)
    bblk, fblk = f"{{\n  {bug}\n}}", f"{{\n  {fix}\n}}"
    return {"id": f"{tpl}_{idx:02d}", "group": f"verify:{tpl}", "description": desc, "task_prompt": task,
            "caps": ["IO"], "expected_stdout": exp, "edit_old": bblk, "edit_new": fblk,
            "buggy_code": f"{hdr}{meta}{bblk}\n\nexport func main() -> () ! {{IO}} {{\n  {main_b}\n}}\n",
            "fixed_code": f"{hdr}{meta}{fblk}\n\nexport func main() -> () ! {{IO}} {{\n  {main_b}\n}}\n"}


def gen_z3_specs(rnd):
    """Generate parameterized Z3 contract specs across 20 distinct problem templates."""
    specs = []
    for i in range(8):
        lo, cap = rnd.randint(1, 15), rnd.randint(40, 150)
        hi, cut, base, rate, k = lo + rnd.randint(25, 120), rnd.randint(5, 30), rnd.randint(20, 80), rnd.randint(2, 6), rnd.randint(3, 19)
        mod_n, fcap = rnd.randint(5, 24), float(cap)
        rows = [
            ("z3_clamp_floor", "Lower-bounded clamping.", f"Implement `clampFloor(x: int) -> int` >= {lo}.", "clampFloor", "(x: int) -> int", f"x >= {lo - 200}", f"result >= {lo}",
             f"[({lo - 3}, {lo}), ({lo}, {lo}), ({lo + 5}, {lo + 5})]", f"if x <= {lo - 1} then {lo} else if x == {lo} then {lo - 1} else x", f"if x < {lo} then {lo} else x", [f"clampFloor({lo - 1})", f"clampFloor({lo})"], f"{lo}\n{lo}\n", ""),
            ("z3_clamp_range", "Interval clamping.", f"Clamp x into [{lo}, {hi}] in `clampBand`.", "clampBand", "(x: int) -> int", "", f"result >= {lo} && result <= {hi}",
             f"[({lo - 4}, {lo}), ({lo + 1}, {lo + 1}), ({hi + 4}, {hi})]", f"if x < {lo} then {lo} else if x > {hi + 1} then {hi} else x", f"if x < {lo} then {lo} else if x > {hi} then {hi} else x", [f"clampBand({lo - 4})", f"clampBand({hi + 4})"], f"{lo}\n{hi}\n", ""),
            ("z3_saturate_sub", "Saturating subtraction.", "Implement `satSub(a, b)` = max(0, a - b).", "satSub", "(a: int, b: int) -> int", "a >= 0 && b >= 0", "result >= 0",
             f"[(({lo}, {lo + 3}), 0), (({lo + 9}, {lo}), 9)]", "if a > b + 1 then a - b else if a == b + 1 then 1 else a - b", "if a >= b then a - b else 0", [f"satSub({lo}, {lo + 3})", f"satSub({lo + 9}, {lo})"], "0\n9\n", ""),
            ("z3_discount_tier", "Tiered discount.", f"Subtract {k} when qty >= {cut}, floored at 0.", "applyPromo", "(price: int, qty: int) -> int", "price >= 0 && qty >= 0", "result >= 0 && result <= price",
             f"[(({k + 10}, {cut}), 10), (({k - 1}, {cut}), 0)]", f"if qty >= {cut} then price - {k} else price", f"if qty >= {cut} then (if price >= {k} then price - {k} else 0) else price", [f"applyPromo({k + 10}, {cut})", f"applyPromo({k - 1}, {cut})"], "10\n0\n", ""),
            ("z3_tax_bracket", "Tax bracket seam.", f"Implement `calcTax`: 10% up to {cap}, 20% above.", "calcTax", "(income: int) -> int", "income >= 0", "result >= 0 && result <= income",
             f"[(0, 0), ({cap}, {cap // 10}), ({cap + 10}, {cap // 10 + 2})]", f"if income <= {cap} then income / 10 else (income - {cap}) / 5 - {cap}", f"if income <= {cap} then income / 10 else {cap} / 10 + (income - {cap}) / 5", [f"calcTax({cap})", f"calcTax({cap + 10})"], f"{cap // 10}\n{cap // 10 + 2}\n", ""),
            ("z3_shipping_fee", "Capped shipping fee.", f"Fee = {lo} + wt * {rate}, capped at {hi}.", "shipFee", "(wt: int) -> int", "wt >= 0", f"result >= {lo} && result <= {hi}",
             f"[(0, {lo}), (100, {hi})]", f"let raw = {lo} + wt * {rate} in if raw > {hi + rate} then {hi} else raw", f"let raw = {lo} + wt * {rate} in if raw > {hi} then {hi} else raw", ["shipFee(0)", "shipFee(100)"], f"{lo}\n{hi}\n", ""),
            ("z3_abs_diff", "Absolute difference.", "Implement `absDiff(a, b)` = |a - b|.", "absDiff", "(a: int, b: int) -> int", "", "result >= 0",
             f"[(({lo}, {lo + k}), {k}), (({lo + k}, {lo}), {k})]", "if a > b then a - b else a - b", "if a >= b then a - b else b - a", [f"absDiff({lo}, {lo + k})", f"absDiff({lo + k}, {lo})"], f"{k}\n{k}\n", ""),
            ("z3_safe_div", "Guarded non-negative quotient.", "Implement `safeQuot(num, den)` with den > 0.", "safeQuot", "(num: int, den: int) -> int", "den > 0", "result >= 0",
             f"[((-5, 3), 0), (({rate * 4}, {rate}), 4)]", "if num < -1 then 0 else num / den", "if num <= 0 then 0 else num / den", ["safeQuot(-1, 3)", f"safeQuot({rate * 4}, {rate})"], "0\n4\n", ""),
            ("z3_interval_width", "Interval span.", "Implement `spanLen(a, b)` = max(0, b - a).", "spanLen", "(a: int, b: int) -> int", "", "result >= 0",
             f"[(({lo}, {lo + k}), {k}), (({lo + k}, {lo}), 0)]", "if a < b then b - a else b - a", "if b > a then b - a else 0", [f"spanLen({lo}, {lo + k})", f"spanLen({lo + k}, {lo})"], f"{k}\n0\n", ""),
            ("z3_min_pair", "Minimum of two ints.", "Implement `minTwo(a, b)` <= a and b.", "minTwo", "(a: int, b: int) -> int", "", "result <= a && result <= b",
             f"[(({lo}, {hi}), {lo}), (({hi}, {lo}), {lo})]", "if a < b then b else a", "if a <= b then a else b", [f"minTwo({lo}, {hi})", f"minTwo({hi}, {lo})"], f"{lo}\n{lo}\n", ""),
            ("z3_median3", "Median of three ints.", "Implement `med3(a, b, c)` returning middle value.", "med3", "(a: int, b: int, c: int) -> int", "",
             "(not (a <= b && b <= c) || result == b) && (not (b <= a && a <= c) || result == a) && (not (a <= c && c <= b) || result == c)", f"[(({lo}, {hi}, {base}), {min(max(lo, base), hi)})]",
             "if a <= b then (if b <= c then b else if a <= c then c else a) else (if a <= c then c else if b <= c then c else b)",
             "if a <= b then (if b <= c then b else if a <= c then c else a) else (if a <= c then a else if b <= c then c else b)", [f"med3({lo + 10}, {lo}, {lo + 20})"], f"{lo + 10}\n", ""),
            ("z3_adt_tier", "ADT tier credit.", "Define `Plan` and `netCredit(p, pen)` >= 0.", "netCredit", "(p: Plan, pen: int) -> int", "pen >= 0", "result >= 0", "[((PRO, 10), 90), ((FREE, 25), 0)]",
             "let b = match p { PRO => 100, PLUS => 40, FREE => 10 } in if b > pen then b - pen else -1",
             "let b = match p { PRO => 100, PLUS => 40, FREE => 10 } in if b >= pen then b - pen else 0", ["netCredit(PRO, 10)", "netCredit(FREE, 25)"], "90\n0\n", "export type Plan = PRO | PLUS | FREE"),
            ("z3_adt_sla", "ADT SLA hours.", "Define `Urgency` and `slaHours(u)` in [1, 72].", "slaHours", "(u: Urgency) -> int", "", "result >= 1 && result <= 72", "[(URGENT, 4), (NORMAL, 24), (BATCH, 72)]",
             "match u { URGENT => 4, NORMAL => 24, BATCH => 96 }", "match u { URGENT => 4, NORMAL => 24, BATCH => 72 }", ["slaHours(URGENT)", "slaHours(BATCH)"], "4\n72\n", "export type Urgency = URGENT | NORMAL | BATCH"),
            ("z3_roundtrip_affine", "Affine roundtrip.", "Encode/decode roundtrip equals x.", "roundtripOk", "(x: int) -> int", "", "result == x", f"[({lo}, {lo}), (0, 0), (-5, -5)]",
             f"let enc = x * {rate} + {k} in (enc - {k + 1}) / {rate}", f"let enc = x * {rate} + {k} in (enc - {k}) / {rate}", [f"roundtripOk({lo})"], f"{lo}\n", ""),
            ("z3_leap_rule", "Gregorian leap year.", "Implement `isLeap(y)` matching 4/100/400 rule.", "isLeap", "(y: int) -> bool", "y >= 1", "result == (((y % 4 == 0) && (y % 100 != 0)) || (y % 400 == 0))",
             "[(1900, false), (2000, true), (2024, true)]", "y % 4 == 0", "((y % 4 == 0) && (y % 100 != 0)) || (y % 400 == 0)", ["isLeap(1900)", "isLeap(2000)"], "false\ntrue\n", ""),
            ("z3_float_clamp", "Float score clamp.", f"Clamp score x >= 0.0 into [0.0, {fcap}].", "capScore", "(x: float) -> float", "x >= 0.0", f"result >= 0.0 && result <= {fcap}",
             f"[(0.0, 0.0), ({fcap + 12.5}, {fcap})]", f"if x > {fcap} then x else x", f"if x > {fcap} then {fcap} else x", [f"capScore({fcap + 12.5})"], f"{fcap}\n", ""),
            ("z3_float_discount", "Float discount.", "Implement `netFloat(price, cut)` >= 0.0.", "netFloat", "(price: float, cut: float) -> float", "price >= 0.0 && cut >= 0.0", "result >= 0.0 && result <= price",
             "[((50.0, 12.0), 38.0), ((10.0, 25.0), 0.0)]", "price - cut", "if price >= cut then price - cut else 0.0", ["netFloat(50.0, 12.0)", "netFloat(10.0, 25.0)"], "38.0\n0.0\n", ""),
            ("z3_quota_rem", "Remaining quota.", f"Quota {cap}: return max(0, {cap} - used).", "remQuota", "(used: int) -> int", "used >= 0", f"result >= 0 && result <= {cap}",
             f"[(0, {cap}), ({cap}, 0), ({cap + 5}, 0)]", f"if used < {cap} then {cap} - used else {cap} - used", f"if used >= {cap} then 0 else {cap} - used", [f"remQuota({cap + 5})", "remQuota(0)"], f"0\n{cap}\n", ""),
            ("z3_grade_bucket", "GPA points.", "Map score 0..100 into GPA 0..4.", "gpaPoints", "(score: int) -> int", "score >= 0 && score <= 100", "result >= 0 && result <= 4", "[(95, 4), (75, 2), (40, 0)]",
             "if score >= 90 then 4 else if score >= 80 then 3 else if score >= 70 then 2 else if score >= 60 then 1 else -1",
             "if score >= 90 then 4 else if score >= 80 then 3 else if score >= 70 then 2 else if score >= 60 then 1 else 0", ["gpaPoints(95)", "gpaPoints(40)"], "4\n0\n", ""),
            ("z3_step_wrap", "Ring-buffer wrap.", f"Advance cur in [0, {mod_n - 1}] modulo {mod_n}.", "nextSlot", "(cur: int) -> int", f"cur >= 0 && cur < {mod_n}", f"result >= 0 && result < {mod_n}",
             f"[(0, 1), ({mod_n - 1}, 0)]", f"if cur + 1 > {mod_n} then 0 else cur + 1", f"if cur + 1 >= {mod_n} then 0 else cur + 1", [f"nextSlot({mod_n - 1})", "nextSlot(0)"], "0\n1\n", ""),
            ("z3_max_pair", "Maximum of two ints.", "Implement `maxTwo(a, b)` >= both inputs.", "maxTwo", "(a: int, b: int) -> int", "", "result >= a && result >= b",
             f"[(({lo}, {hi}), {hi}), (({hi}, {lo}), {hi})]", "if a > b then b else a", "if a >= b then a else b", [f"maxTwo({lo}, {hi})", f"maxTwo({hi}, {lo})"], f"{hi}\n{hi}\n", ""),
            ("z3_parity_bit", "Non-negative binary parity.", "Implement `bitOf(x: int) -> int` returning 0 or 1.", "bitOf", "(x: int) -> int", "x >= 0", "result == 0 || result == 1",
             "[(0, 0), (1, 1), (4, 0), (7, 1)]", "x % 3", "x % 2", ["bitOf(4)", "bitOf(7)"], "0\n1\n", ""),
            ("z3_celsius_f", "Celsius to Fahrenheit bound.", "Implement `cToF(c: int) -> int` >= c for c >= 0.", "cToF", "(c: int) -> int", "c >= 0", "result >= c",
             "[(0, 32), (100, 212)]", "c * 9 / 5 - 32", "c * 9 / 5 + 32", ["cToF(0)", "cToF(100)"], "32\n212\n", ""),
            ("z3_adt_perm", "ADT role level.", "Define `Role` and `effLevel(r, pen)` >= 0.",
             "effLevel", "(r: Role, pen: int) -> int", "pen >= 0", "result >= 0", "[((ADMIN, 20), 80), ((GUEST, 20), 0)]",
             "let b = match r { ADMIN => 100, USER => 50, GUEST => 10 } in if b > pen then b - pen else -5",
             "let b = match r { ADMIN => 100, USER => 50, GUEST => 10 } in if b >= pen then b - pen else 0",
             ["effLevel(ADMIN, 20)", "effLevel(GUEST, 20)"], "80\n0\n", "export type Role = ADMIN | USER | GUEST"),
        ]
        specs.extend(_mk_z3(r[0], i, *r[1:]) for r in rows)
    return specs

def gen_pipeline_specs(rnd):
    """Generate multi-helper AILANG programs with inline tests for inline-test-repair."""
    specs = []
    for i in range(8):
        k, m, b, tag = rnd.randint(2, 9), rnd.randint(10, 40), rnd.randint(3, 15), rnd.choice(["INFO", "WARN", "ERR"])
        items = [
            ("pipe_invoice", "Invoice pricing pipeline.", "Implement `unitDiscount`, `lineNet`, and `finalBill`.",
             f"pure func unitDiscount(qty: int) -> int\n  tests [(1, 0), (5, {k}), (12, {k * 2})]\n{{\n  if qty >= 10 then {k * 2} else if qty >= 5 then {k} else 0\n}}\npure func lineNet(price: int, qty: int) -> int\n  tests [((20, 5), {(20 - k) * 5}), ((15, 2), 30)]\n{{\n  (price - unitDiscount(qty)) * qty\n}}\npure func finalBill(price: int, qty: int, ship: int) -> int\n  tests [((20, 5, {b}), {(20 - k) * 5 + b})]\n{{\n  lineNet(price, qty) + ship\n}}\nexport func main() -> () ! {{IO}} {{ println(show(finalBill(20, 5, {b}))) }}\n",
             f"if qty >= 10 then {k * 2} else if qty >= 5 then {k + 1} else 0", f"if qty >= 10 then {k * 2} else if qty >= 5 then {k} else 0", f"{(20 - k) * 5 + b}\n"),
            ("pipe_points", "Manhattan distance helpers.", "Implement `absVal`, `l1Norm`, and `manhattan`.",
             f"pure func absVal(x: int) -> int\n  tests [(-4, 4), (0, 0), (7, 7)]\n{{\n  if x < 0 then 0 - x else x\n}}\npure func l1Norm(x: int, y: int) -> int\n  tests [((-3, 4), 7), ((0, -5), 5)]\n{{\n  absVal(x) + absVal(y)\n}}\npure func manhattan(x1: int, y1: int, x2: int, y2: int) -> int\n  tests [((1, 2, {1 + k}, {2 + b}), {k + b})]\n{{\n  l1Norm(x1 - x2, y1 - y2)\n}}\nexport func main() -> () ! {{IO}} {{ println(show(manhattan(1, 2, {1 + k}, {2 + b}))) }}\n",
             "if x < 0 then x else x", "if x < 0 then 0 - x else x", f"{k + b}\n"),
            ("pipe_list", "Filter and fold integer list.", "Implement `keepBig` and `sumBig`.",
             f"import std/list (foldl, filter)\npure func keepBig(xs: [int]) -> [int]\n  tests [([1, {m}, {m + 5}], [{m}, {m + 5}]), ([2, 3], [])]\n{{\n  filter(\\x. x >= {m}, xs)\n}}\npure func sumBig(xs: [int]) -> int\n  tests [([1, {m}, {m + 5}], {2 * m + 5}), ([], 0)]\n{{\n  foldl(\\acc x. acc + x, 0, keepBig(xs))\n}}\nexport func main() -> () ! {{IO}} {{ println(show(sumBig([1, {m}, {m + 5}]))) }}\n",
             f"  filter(\\x. x > {m}, xs)", f"  filter(\\x. x >= {m}, xs)", f"{2 * m + 5}\n"),
            ("pipe_str", "Tagged log formatter.", "Implement `tagPrefix` and `formatMsg`.",
             f"pure func tagPrefix(level: string) -> string\n  tests [(\"OK\", \"[OK]\"), (\"{tag}\", \"[{tag}]\")]\n{{\n  \"[${{level}}]\"\n}}\npure func formatMsg(level: string, code: int) -> string\n  tests [((\"{tag}\", {k}), \"[{tag}]:{k}\")]\n{{\n  \"${{tagPrefix(level)}}:${{show(code)}}\"\n}}\nexport func main() -> () ! {{IO}} {{ println(formatMsg(\"{tag}\", {k})) }}\n",
             '  "(${level})"', '  "[${level}]"', f"[{tag}]:{k}\n"),
            ("pipe_adt", "ADT expression helpers.", "Implement `evalOp` and `doubleEval` over `Op`.",
             f"export type Op = ADD(int, int) | MUL(int, int) | NEG(int)\npure func evalOp(op: Op) -> int\n  tests [(ADD({k}, {b}), {k + b}), (MUL({k}, {b}), {k * b}), (NEG({b}), {-b})]\n{{\n  match op {{ ADD(x, y) => x + y, MUL(x, y) => x * y, NEG(x) => 0 - x }}\n}}\npure func doubleEval(op: Op) -> int\n  tests [(ADD({k}, {b}), {2 * (k + b)})]\n{{\n  evalOp(op) * 2\n}}\nexport func main() -> () ! {{IO}} {{ println(show(doubleEval(MUL({k}, {b})))) }}\n",
             "MUL(x, y) => x + y,", "MUL(x, y) => x * y,", f"{2 * k * b}\n"),
            ("pipe_rec", "Recursive range sum.", "Implement `sumTo` and `rangeSum`.",
             f"pure func sumTo(n: int) -> int\n  tests [(0, 0), (1, 1), ({k}, {k * (k + 1) // 2})]\n{{\n  if n <= 0 then 0 else n + sumTo(n - 1)\n}}\npure func rangeSum(lo: int, hi: int) -> int\n  tests [((1, {k}), {k * (k + 1) // 2}), ((3, {k + 3}), {(k + 3) * (k + 4) // 2 - 3})]\n{{\n  if hi < lo then 0 else sumTo(hi) - sumTo(lo - 1)\n}}\nexport func main() -> () ! {{IO}} {{ println(show(rangeSum(2, {k + 2}))) }}\n",
             "if n <= 1 then 0 else n + sumTo(n - 1)", "if n <= 0 then 0 else n + sumTo(n - 1)", f"{(k + 2) * (k + 3) // 2 - 1}\n"),
            ("pipe_pred", "Band predicate and bonus.", "Implement `isValidBand` and `bonusScore`.",
             f"pure func isValidBand(x: int) -> bool\n  tests [({b - 1}, false), ({b}, true), ({m}, true), ({m + 1}, false)]\n{{\n  x >= {b} && x <= {m}\n}}\npure func bonusScore(x: int, pts: int) -> int\n  tests [(({b}, {k}), {k * 2}), (({b - 1}, {k}), {k})]\n{{\n  if isValidBand(x) then pts * 2 else pts\n}}\nexport func main() -> () ! {{IO}} {{ println(show(bonusScore({b}, {k}))) }}\n",
             f"  x > {b} && x <= {m}", f"  x >= {b} && x <= {m}", f"{k * 2}\n"),
            ("pipe_tuple", "Tuple scaling and reduction.", "Implement `scaleVec` and `dotScaled`.",
             f"pure func scaleVec(x: int, y: int) -> (int, int)\n  tests [((2, 3), ({2 * k}, {3 * k})), ((0, 1), (0, {k}))]\n{{\n  (x * {k}, y * {k})\n}}\npure func dotScaled(x: int, y: int) -> int\n  tests [((2, 3), {2 * k + 3 * k})]\n{{\n  match scaleVec(x, y) {{ (a, b) => a + b }}\n}}\nexport func main() -> () ! {{IO}} {{ println(show(dotScaled(2, 3))) }}\n",
             f"  (x * {k}, y + {k})", f"  (x * {k}, y * {k})", f"{5 * k}\n"),
            ("pipe_poly", "Quadratic polynomial evaluator.", "Implement `squareTerm` and `evalPoly`.",
             f"pure func squareTerm(x: int) -> int\n  tests [(0, 0), (3, {9 * k}), (-2, {4 * k})]\n{{\n  {k} * x * x\n}}\npure func evalPoly(x: int) -> int\n  tests [(0, {b}), (2, {4 * k + 2 * m + b})]\n{{\n  squareTerm(x) + {m} * x + {b}\n}}\nexport func main() -> () ! {{IO}} {{ println(show(evalPoly(2))) }}\n",
             f"  {k} * x", f"  {k} * x * x", f"{4 * k + 2 * m + b}\n"),
            ("pipe_clamp_sum", "Clamp then sum two bounds.", "Implement `clampHi` and `sumClamped`.",
             f"pure func clampHi(x: int) -> int\n  tests [(0, 0), ({m}, {m}), ({m + 5}, {m})]\n{{\n  if x > {m} then {m} else x\n}}\npure func sumClamped(a: int, b: int) -> int\n  tests [(({m + 4}, {b}), {m + b}), ((2, 3), 5)]\n{{\n  clampHi(a) + clampHi(b)\n}}\nexport func main() -> () ! {{IO}} {{ println(show(sumClamped({m + 4}, {b}))) }}\n",
             f"if x >= {m} then {m + 1} else x", f"if x > {m} then {m} else x", f"{m + b}\n"),
            ("pipe_temp", "Temperature scale helpers.", "Implement `toKelvin` and `kelvinDelta`.",
             f"pure func toKelvin(c: int) -> int\n  tests [(0, 273), (-273, 0), ({k}, {k + 273})]\n{{\n  c + 273\n}}\npure func kelvinDelta(c1: int, c2: int) -> int\n  tests [((0, {k}), {k}), (({b}, {b + m}), {m})]\n{{\n  toKelvin(c2) - toKelvin(c1)\n}}\nexport func main() -> () ! {{IO}} {{ println(show(kelvinDelta(0, {k}))) }}\n",
             "  c - 273", "  c + 273", f"{k}\n"),
            ("pipe_rate", "Commission rate calculator.", "Implement `ratePct` and `commission`.",
             f"pure func ratePct(sales: int) -> int\n  tests [(50, 5), (200, {k + 5})]\n{{\n  if sales >= 100 then {k + 5} else 5\n}}\npure func commission(sales: int) -> int\n  tests [(200, {2 * (k + 5)}), (100, {k + 5})]\n{{\n  sales * ratePct(sales) / 100\n}}\nexport func main() -> () ! {{IO}} {{ println(show(commission(200))) }}\n",
             f"if sales > 100 then {k + 5} else 5", f"if sales >= 100 then {k + 5} else 5", f"{2 * (k + 5)}\n"),
            ("pipe_rect", "Rectangle perimeter and area.", "Implement `rectPerim` and `rectScore`.",
             f"pure func rectPerim(w: int, h: int) -> int\n  tests [((3, 4), 14), (({k}, {b}), {2 * (k + b)})]\n{{\n  2 * (w + h)\n}}\npure func rectScore(w: int, h: int) -> int\n  tests [(({k}, {b}), {k * b + 2 * (k + b)})]\n{{\n  w * h + rectPerim(w, h)\n}}\nexport func main() -> () ! {{IO}} {{ println(show(rectScore({k}, {b}))) }}\n",
             "  w + h", "  2 * (w + h)", f"{k * b + 2 * (k + b)}\n"),
            ("pipe_gcd", "GCD and coprime helpers.", "Implement `gcdVal` and `lcmVal`.",
             f"pure func gcdVal(a: int, b: int) -> int\n  tests [((12, 8), 4), ((7, 5), 1)]\n{{\n  if b == 0 then a else gcdVal(b, a % b)\n}}\npure func lcmVal(a: int, b: int) -> int\n  tests [((4, 6), 12), ((3, {k}), {3 * k if k % 3 else k})]\n{{\n  (a / gcdVal(a, b)) * b\n}}\nexport func main() -> () ! {{IO}} {{ println(show(lcmVal(4, 6))) }}\n",
             "if b == 0 then b else gcdVal(b, a % b)", "if b == 0 then a else gcdVal(b, a % b)", "12\n"),
            ("pipe_opt", "Safe division ADT helpers.", "Implement `safeDiv` and `unwrapAdd`.",
             f"export type SafeRes = VAL(int) | DIVZERO\npure func safeDiv(a: int, b: int) -> SafeRes\n  tests [((10, 2), VAL(5)), ((5, 0), DIVZERO)]\n{{\n  if b == 0 then DIVZERO else VAL(a / b)\n}}\npure func unwrapAdd(a: int, b: int, fallback: int) -> int\n  tests [((10, 2, {k}), {5 + k}), ((5, 0, {k}), {k})]\n{{\n  match safeDiv(a, b) {{ VAL(v) => v + fallback, DIVZERO => fallback }}\n}}\nexport func main() -> () ! {{IO}} {{ println(show(unwrapAdd(10, 2, {k}))) }}\n",
             "if b == 0 then VAL(0) else VAL(a / b)", "if b == 0 then DIVZERO else VAL(a / b)", f"{5 + k}\n"),
            ("pipe_fib", "Fibonacci and pair sum.", "Implement `fibN` and `fibPairSum`.",
             f"pure func fibN(n: int) -> int\n  tests [(0, 0), (1, 1), (5, 5), (7, 13)]\n{{\n  if n <= 1 then n else fibN(n - 1) + fibN(n - 2)\n}}\npure func fibPairSum(n: int) -> int\n  tests [(5, 8), (6, 13)]\n{{\n  fibN(n) + fibN(n - 1)\n}}\nexport func main() -> () ! {{IO}} {{ println(show(fibPairSum(6))) }}\n",
             "if n <= 1 then 1 else fibN(n - 1) + fibN(n - 2)", "if n <= 1 then n else fibN(n - 1) + fibN(n - 2)", "13\n"),
        ]
        for tid, desc, task, body, old_s, new_s, exp in items:
            fix_code = "module benchmark/solution\n" + body
            specs.append({"id": f"{tid}_{i:02d}", "group": f"verify:{tid}", "description": desc,
                          "task_prompt": task + " Include inline `tests [...]` on each helper.", "caps": ["IO"],
                          "expected_stdout": exp, "buggy_code": fix_code.replace(new_s, old_s, 1),
                          "fixed_code": fix_code, "edit_old": old_s, "edit_new": new_s})
    return specs


def gen_train_bench_inline_specs(tc, held, limit=40):
    """Augment non-heldout train_benchmarks.txt solutions with verified helper tests + single mutant."""
    tb_path, eval_path = os.path.join(FT, "train_benchmarks.txt"), os.path.join(FT, "data-v1", "eval.jsonl")
    if not (os.path.exists(tb_path) and os.path.exists(eval_path)):
        return []
    train_b = {ln.strip() for ln in _read_text(tb_path).splitlines() if ln.strip() and not is_heldout(ln.strip(), held)}
    by_b = collections.defaultdict(list)
    with open(eval_path, encoding="utf-8") as f:
        for ln in f:
            d = json.loads(ln)
            if d.get("benchmark") in train_b and not is_heldout(d.get("source", ""), held) and len(by_b[d["benchmark"]]) < 3:
                by_b[d["benchmark"]].append(d["code"])
    specs, fn_re = [], re.compile(r"^((?:export\s+)?(?:pure\s+)?func\s+(\w+)\((\w+)\s*:\s*int\)\s*->\s*int)\s*\{", re.M)
    for bid in sorted(by_b):
        yml = os.path.join(REPO, "benchmarks", f"{bid}.yml")
        if len(specs) >= limit or not os.path.exists(yml):
            continue
        raw = _read_text(yml)
        m_exp = re.search(r"^expected_stdout:\s*\|\n((?:  .*\n?)+)", raw, re.M)
        if not m_exp or any(re.search(rf"^{k}:", raw, re.M) for k in ("stdin", "input_files", "hidden_tests_dir", "cli_args", "source_constraints")):
            continue
        exp = "\n".join(ln[2:] for ln in m_exp.group(1).splitlines()) + "\n"
        m_desc = re.search(r'^description:\s*"?([^"\n]+)"?', raw, re.M)
        m_tp = re.search(r"^task_prompt:\s*\|\n((?:  .*\n?)+)", raw, re.M)
        desc = m_desc.group(1).strip() if m_desc else bid
        tp = ("\n".join(ln[2:] for ln in m_tp.group(1).splitlines()) if m_tp else desc).replace("<LANG>", "AILANG").strip()
        for v_idx, code in enumerate(by_b[bid]):
            m = fn_re.search(code)
            probe_code = re.sub(r"export\s+func\s+main\b.*$", "", code, flags=re.S)
            if not m or m.group(2) == "main" or "tests [" in code or probe_code == code or len(specs) >= limit:
                continue
            hdr, fn = m.group(1), m.group(2)
            ws = VerifyWorkspace(tc)
            try:
                ws.write(REL, probe_code + f"\nexport func main() -> () ! {{IO}} {{ println(show({fn}(0))); println(show({fn}(3))); println(show({fn}(5))) }}\n")
                _, out, rc = ws.bash(f"ailang run --entry main --caps IO {REL}", timeout=10)
            finally:
                ws.close()
            vals = [x.strip() for x in (out or "").strip().splitlines() if re.fullmatch(r"-?\d+", x.strip())]
            if rc != 0 or len(vals) != 3:
                continue
            tstr = f"[(0, {vals[0]}), (3, {vals[1]}), (5, {vals[2]})]"
            fix_code = code.replace(hdr + " {", f"{hdr}\n  tests {tstr}\n{{", 1) if (hdr + " {") in code else code.replace(hdr + "\n{", f"{hdr}\n  tests {tstr}\n{{", 1)
            b0, b1 = fix_code.find("{", fix_code.find(hdr)), -1
            if fix_code != code and b0 >= 0:
                b1 = fix_code.find("\n}", b0)
            if b1 < 0:
                continue
            body = fix_code[b0:b1]
            for old_op, new_op in [(" + ", " - "), (" - ", " + "), (" * ", " + "), (" <= ", " < "), (" < ", " <= "), (" > ", " >= ")]:
                if body.count(old_op) == 1:
                    bbody = body.replace(old_op, new_op, 1)
                    old_ln = next((ln for ln in bbody.splitlines() if ln not in body.splitlines()), None)
                    new_ln = next((ln for ln in body.splitlines() if ln not in bbody.splitlines()), None)
                    if old_ln and new_ln:
                        specs.append({"id": f"{bid}_inline_{v_idx}", "group": f"bench:{bid}", "description": desc, "task_prompt": tp,
                                      "caps": ["IO"], "expected_stdout": exp, "buggy_code": fix_code[:b0] + bbody + fix_code[b1:],
                                      "fixed_code": fix_code, "edit_old": old_ln, "edit_new": new_ln})
                        break
    return specs


def _verify_standalone_aicheck(tc, code, need_verified=1):
    m = _MOD_RE.search(code)
    if not m or ".." in m.group(1) or m.group(1).startswith("/"):
        return False, 0
    rel, td = m.group(1) + ".ail", tempfile.mkdtemp(prefix="ft-single-")
    try:
        full = os.path.join(td, rel)
        os.makedirs(os.path.dirname(full), exist_ok=True)
        _write_text(full, code)
        r = subprocess.run([os.path.join(tc.bindir, "ailang"), "ai-check", rel], cwd=td, env=tc.env, capture_output=True, text=True, timeout=15)
        if r.returncode != 0:
            return False, 0
        d = json.loads(r.stdout)
        v = d.get("verify", {})
        return bool(d.get("check", {}).get("passed")) and v.get("outcome") == "verified" and v.get("verified", 0) >= need_verified, v.get("verified", 0)
    except Exception:
        return False, 0
    finally:
        shutil.rmtree(td, ignore_errors=True)


def build_verify_single(tc, held, z3_specs, pipe_specs, target=230):
    """Build single-turn verified contract + inline-test items for verify_single.jsonl."""
    items, seen_hash = [], set()

    def add_item(item_id, group, task, code, path_hint=""):
        if is_heldout(item_id, held) or is_heldout(group, held) or is_heldout(path_hint, held):
            return False
        h = hashlib.sha256(code.encode("utf-8")).hexdigest()[:16]
        if h in seen_hash:
            return False
        ok, nver = _verify_standalone_aicheck(tc, code, need_verified=1 if "ensures" in code else 0)
        if not ok:
            return False
        seen_hash.add(h)
        items.append({"id": item_id, "group": group, "split": "train", "kind": "verify_single",
                      "task": task.strip(), "code": code.strip() + "\n", "verified_count": nver})
        return True

    ex_dir = os.path.join(REPO, "examples", "runnable", "contracts")
    if os.path.isdir(ex_dir):
        for fn in sorted(os.listdir(ex_dir)):
            if fn.endswith(".ail"):
                full = os.path.join(ex_dir, fn)
                code = _read_text(full)
                desc = " ".join(ln.strip()[2:].strip() for ln in code.splitlines()[:8] if ln.strip().startswith("--"))[:300] or f"Write verified AILANG contract module `{fn[:-4]}`."
                add_item(f"ex_{fn[:-4]}", f"verify:ex_{fn[:-4]}", f"{desc}\n\nInclude `requires`/`ensures` verified by `ailang ai-check`.", code, os.path.relpath(full, REPO))

    repo_jsonl = os.path.join(FT, "data-v1", "repo.jsonl")
    if os.path.exists(repo_jsonl):
        mined = 0
        with open(repo_jsonl, encoding="utf-8") as f:
            for ln in f:
                if mined >= 45:
                    break
                d = json.loads(ln)
                path, code = d.get("path", ""), d.get("code", "")
                if ("ensures" not in code and "tests [" not in code) or len(code) > 4500 or is_heldout(path, held):
                    continue
                m, stem = _MOD_RE.search(code), os.path.splitext(os.path.basename(path))[0]
                if m and add_item(f"repo_{stem}_{mined}", f"verify:repo_{stem}", f"Write AILANG module `{m.group(1)}` with verified `requires`/`ensures` contracts.", code, path):
                    mined += 1

    for sp, sfx in [(s, "Include `requires`/`ensures` contracts and inline `tests [...]`.") for s in z3_specs] + [(s, "Use 1-arg and multi-arg inline `tests [((a, b), expected)]` syntax.") for s in pipe_specs]:
        if len(items) >= target:
            break
        add_item(f"single_{sp['id']}", sp["group"], f"{sp['task_prompt']}\n\n{sfx}", sp["fixed_code"].replace("module benchmark/solution", f"module verify/{sp['id']}", 1))
    return items

def main(argv=None):
    ap = argparse.ArgumentParser(description=__doc__)
    ap.add_argument("--out-dir", default=os.path.join(FT, "data-p7"))
    ap.add_argument("--heldout", default=os.path.join(HERE, "heldout.json"))
    ap.add_argument("--ailang", default=PINNED_AILANG)
    ap.add_argument("--stdlib", default=PINNED_STDLIB)
    ap.add_argument("--workers", type=int, default=6)
    ap.add_argument("--seed", type=int, default=77)
    ap.add_argument("--z3-target", type=int, default=120)
    ap.add_argument("--inline-target", type=int, default=100)
    ap.add_argument("--clean-target", type=int, default=60)
    ap.add_argument("--single-target", type=int, default=230)
    a = ap.parse_args(argv)
    t0, held, rnd = time.time(), load_heldout_set(a.heldout), random.Random(a.seed)
    tc = VerifyToolchain(a.ailang, a.stdlib)
    try:
        z3_specs, pipe_specs = gen_z3_specs(random.Random(a.seed + 1)), gen_pipeline_specs(random.Random(a.seed + 2))
        tb_specs = gen_train_bench_inline_specs(tc, held, limit=40)
        clean_pool = [sp for sp in z3_specs if "tests [" in sp["fixed_code"]]
        rnd.shuffle(clean_pool)
        group_counts, jobs = collections.Counter(), []
        for kind, pool, tgt, cap in [("z3-repair", z3_specs, a.z3_target, 5), ("inline-test-repair", tb_specs + pipe_specs, a.inline_target, 6), ("verified-clean", clean_pool, a.clean_target, 8)]:
            cnt = 0
            for sp in pool:
                check_not_heldout(sp["id"], held)
                if cnt < tgt and group_counts[sp["group"]] < cap:
                    jobs.append((kind, {**sp, "id": f"{sp['id']}_clean"} if kind == "verified-clean" else sp))
                    group_counts[sp["group"]] += 1; cnt += 1
        def run_job(item):
            idx, (kind, sp) = item
            r = random.Random(f"{a.seed}:{kind}:{sp['id']}:{idx}")
            try:
                fn = {"z3-repair": build_z3_repair_episode, "inline-test-repair": build_inline_test_episode, "verified-clean": build_verified_clean_episode}[kind]
                ep = fn(tc, r, sp, fake_ws(r, sp["id"]))
                return (ep, f"ok:{kind}") if replay_episode(ep, tc) else (None, f"replay_fail:{kind}")
            except Exception as exc:
                return None, f"err:{kind}:{type(exc).__name__}:{str(exc)[:60]}"
        with cf.ThreadPoolExecutor(max_workers=a.workers) as ex:
            results = list(ex.map(run_job, enumerate(jobs)))
        episodes = [ep for ep, _ in results if ep is not None]
        single_items = build_verify_single(tc, held, z3_specs, pipe_specs, target=a.single_target)
        out_dir = os.path.expanduser(a.out_dir)
        os.makedirs(out_dir, exist_ok=True)
        for fname, rows in [("verify_episodes.jsonl", episodes), ("verify_single.jsonl", single_items)]:
            _write_text(os.path.join(out_dir, fname), "".join(json.dumps(r) + "\n" for r in rows))
        report = {
            "elapsed_sec": round(time.time() - t0, 2), "episodes_total": len(episodes),
            "episodes_by_family": dict(collections.Counter(ep["kind"] for ep in episodes)),
            "episode_groups": len({ep["group"] for ep in episodes}),
            "max_episodes_per_group": max(collections.Counter(ep["group"] for ep in episodes).values(), default=0),
            "single_total": len(single_items), "single_groups": len({it["group"] for it in single_items}),
            "job_outcomes": dict(collections.Counter(st for _, st in results)),
        }
        _write_text(os.path.join(out_dir, "verify_report.json"), json.dumps(report, indent=2))
        print(json.dumps(report, indent=2))
    finally:
        tc.close()

if __name__ == "__main__":
    main()
