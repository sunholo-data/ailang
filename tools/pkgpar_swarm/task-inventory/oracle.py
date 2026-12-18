#!/usr/bin/env python3
"""Reference oracle for the swarm pilot's inventory task (requests r1-r3).

  oracle.py selftest                       the request files' examples match this reference
  oracle.py grade <stage> <report-dir>     run the program on hidden inputs; JSON verdict, exit 0 = pass
  oracle.py visible <stage> <report-dir>   run the request's own example; prints a diff, exit 0 = match
      env AILANG_BIN (default ailang), AILANG_CHECKPOINT_ROOT as the run needs

Stage 0 is the base program; stage k includes requests 1..k. Hidden inputs are generated
from fixed seeds, so every arm is graded on the same cases, and they use only cases whose
meaning is unambiguous at that stage (before r3, no negative numbers or empty SKUs).
"""
import json
import os
import random
import re
import subprocess
import sys

HERE = os.path.dirname(os.path.abspath(__file__))
DISCOUNT = {"bulk": 10, "clearance": 50}
INT_RE = re.compile(r"^-?[0-9]+$")


def money(c):
    return f"{c // 100}.{c % 100:02d}"


def parse(line, stage):
    """-> ('item', (sku, qty, price, cat)) | ('skip',) | ('reject',)"""
    if line.strip() == "":
        return ("skip",)
    f = line.strip().split(",")
    n_ok = (3, 4) if stage >= 1 else (3,)
    bad = ("reject",) if stage >= 3 else ("skip",)
    if len(f) not in n_ok:
        return bad
    sku, q, p = f[0].strip(), f[1].strip(), f[2].strip()
    if not (INT_RE.match(q) and INT_RE.match(p)):
        return bad
    qty, price = int(q), int(p)
    if stage >= 3 and (sku == "" or qty < 0 or price < 0):
        return bad
    cat = "misc"
    if stage >= 1 and len(f) == 4 and f[3].strip() != "":
        cat = f[3].strip()
    return ("item", (sku, qty, price, cat))


def expected(text, stage):
    items, rejected = [], 0
    for line in text.split("\n"):
        r = parse(line, stage)
        if r[0] == "item":
            items.append(r[1])
        elif r[0] == "reject":
            rejected += 1
    out = [f"items: {len(items)}"]
    if stage >= 3:
        out.append(f"rejected: {rejected}")
    out.append(f"units: {sum(i[1] for i in items)}")
    out.append(f"value: {money(sum(i[1] * i[2] for i in items))}")
    if stage >= 1:
        by = {}
        for _, q, p, c in items:
            by[c] = by.get(c, 0) + q * p
        for c in sorted(by, key=lambda s: s.encode()):
            out.append(f"category {c}: {money(by[c])}")
    if stage >= 2:
        d = sum(q * p * (100 - DISCOUNT.get(c, 0)) // 100 for _, q, p, c in items)
        out.append(f"discounted: {money(d)}")
    return "\n".join(out) + "\n"


def gen(stage, seed):
    rnd = random.Random(seed * 1000 + stage)
    cats = ["tools", "bulk", "clearance", "garden", "Bulk", "a-z", "misc"]
    lines = []
    for i in range(rnd.randint(5, 14)):
        sku = f"S{rnd.randint(1, 999)}"
        q, p = rnd.randint(0, 50), rnd.randint(0, 5000)
        kind = rnd.random()
        if kind < 0.55:
            f = [sku, str(q), str(p)]
            if stage >= 1 and rnd.random() < 0.8:
                f.append(rnd.choice(cats))
            line = ",".join(f)
            if rnd.random() < 0.25:  # stray spaces around fields
                line = " , ".join(f) + "  "
        elif kind < 0.65:
            line = "" if rnd.random() < 0.5 else "   "
        elif kind < 0.75:
            line = f"{sku},{q}x,{p}"  # non-numeric quantity
        elif kind < 0.85:
            line = f"{sku},{q},{p},{rnd.choice(cats)},extra"  # five fields
        elif kind < 0.92:
            line = f"{sku},{q}" if stage >= 3 else f"{sku}"  # too few fields
        else:
            line = f"{sku},{q},{p}," if stage >= 1 else f"{sku},{q},{p}"  # empty category
        if stage >= 3 and rnd.random() < 0.15:
            line = rnd.choice([f"{sku},-{q + 1},{p},tools", f",{q},{p}", f"{sku},{q},-{p + 1}"])
        lines.append(line)
    return "\n".join(lines) + "\n"


def grade(stage, report_dir):
    ailang = os.environ.get("AILANG_BIN", "ailang")
    env = dict(os.environ, AILANG_QUIET_WARNINGS="1")
    inp = os.path.join(report_dir, "input.csv")
    saved = open(inp).read() if os.path.exists(inp) else None
    failures, cases = [], 0
    try:
        for seed in range(1, 9):
            text = gen(stage, seed)
            open(inp, "w").write(text)
            cases += 1
            try:
                r = subprocess.run([ailang, "run", "--caps", "IO,FS", "--entry", "main", "main.ail"],
                                   cwd=report_dir, env=env, capture_output=True, text=True, timeout=60)
                got = r.stdout
            except subprocess.TimeoutExpired:
                got, r = "<timeout>", None
            want = expected(text, stage)
            if got != want:
                failures.append({"seed": seed, "rc": r.returncode if r else None, "want": want,
                                 "got": got[-600:], "stderr": (r.stderr[-400:] if r else "")})
    finally:
        if saved is None:
            os.remove(inp)
        else:
            open(inp, "w").write(saved)
    return {"stage": stage, "cases": cases, "failed": len(failures), "pass": not failures,
            "failures": failures[:2]}


def example(stage):
    md = open(os.path.join(HERE, "requests", f"r{stage}.md")).read()
    blocks = re.findall(r"```\n(.*?)```", md, re.S)
    return blocks[-2], blocks[-1]


def run_program(report_dir, text):
    ailang = os.environ.get("AILANG_BIN", "ailang")
    env = dict(os.environ, AILANG_QUIET_WARNINGS="1")
    inp = os.path.join(report_dir, "input.csv")
    saved = open(inp).read() if os.path.exists(inp) else None
    try:
        open(inp, "w").write(text)
        r = subprocess.run([ailang, "run", "--caps", "IO,FS", "--entry", "main", "main.ail"],
                           cwd=report_dir, env=env, capture_output=True, text=True, timeout=60)
        return r.stdout, r.stderr
    except subprocess.TimeoutExpired:
        return "<timeout>", ""
    finally:
        if saved is None:
            os.remove(inp)
        else:
            open(inp, "w").write(saved)


def visible(stage, report_dir):
    import difflib
    inp, want = example(stage)
    got, err = run_program(report_dir, inp)
    if got == want:
        print("example output matches")
        return True
    print("example output differs (- expected, + actual):")
    sys.stdout.writelines(difflib.unified_diff(want.splitlines(True), got.splitlines(True), n=0))
    if err.strip():
        print("stderr:\n" + "\n".join(err.strip().splitlines()[-12:]))
    return False


def selftest():
    ok = True
    for k in (1, 2, 3):
        md = open(os.path.join(HERE, "requests", f"r{k}.md")).read()
        blocks = re.findall(r"```\n(.*?)```", md, re.S)
        inp, want = blocks[-2], blocks[-1]
        got = expected(inp, k)
        print(f"r{k}: {'ok' if got == want else 'MISMATCH'}")
        if got != want:
            print(got)
            ok = False
    return ok


if __name__ == "__main__":
    if sys.argv[1:2] == ["selftest"]:
        sys.exit(0 if selftest() else 1)
    if sys.argv[1:2] == ["visible"]:
        sys.exit(0 if visible(int(sys.argv[2]), os.path.abspath(sys.argv[3])) else 1)
    if sys.argv[1:2] == ["grade"]:
        v = grade(int(sys.argv[2]), os.path.abspath(sys.argv[3]))
        print(json.dumps(v, indent=2))
        sys.exit(0 if v["pass"] else 1)
    print(__doc__)
    sys.exit(2)
