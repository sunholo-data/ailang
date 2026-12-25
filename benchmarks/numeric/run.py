#!/usr/bin/env python3
"""Time the numeric programs from start to finish, AILANG against Python.

    python3 benchmarks/numeric/run.py [--runs 5] [--ailang PATH] [--compiled PATH]

--compiled names an experimental binary; it runs with SPIKE=on. Runs alternate,
the first of each is dropped, and the median is reported. Every engine must
print the same answer.
"""
import argparse
import os
import statistics
import subprocess
import sys
import time

HERE = os.path.dirname(os.path.abspath(__file__))
ROOT = os.path.dirname(os.path.dirname(HERE))
NAMES = ["nbody", "blur", "montecarlo", "similarity", "align"]


def timed(cmd, env):
    start = time.perf_counter()
    r = subprocess.run(cmd, cwd=ROOT, env=env, capture_output=True, text=True)
    ms = (time.perf_counter() - start) * 1000
    if r.returncode != 0:
        sys.exit(f"{' '.join(cmd)} failed:\n{r.stderr}")
    return ms, r.stdout.strip()


def main():
    ap = argparse.ArgumentParser()
    ap.add_argument("--runs", type=int, default=5)
    ap.add_argument("--ailang", default="ailang")
    ap.add_argument("--compiled")
    ap.add_argument("names", nargs="*", default=NAMES)
    o = ap.parse_args()
    env = dict(os.environ, AILANG_TRACE="off")
    print(f"{'program':12}{'VM ms':>9}{'Python ms':>11}" + (f"{'compiled ms':>13}{'vs VM':>8}{'vs Python':>11}" if o.compiled else ""))
    for n in o.names:
        run = ["run", "--quiet", "--strict-bytecode", "--caps", "IO", "--entry", "main", f"benchmarks/numeric/{n}.ail"]
        arms = {"vm": ([o.ailang] + run, env), "py": ([sys.executable, f"benchmarks/numeric/{n}.py"], env)}
        if o.compiled:
            arms["compiled"] = ([o.compiled] + run, dict(env, SPIKE="on"))
        ms, out = {k: [] for k in arms}, {}
        for i in range(o.runs + 1):
            for k in (list(arms) if i % 2 else list(arms)[::-1]):
                t, out[k] = timed(*arms[k])
                if i:
                    ms[k].append(t)
        if len(set(out.values())) != 1:
            sys.exit(f"{n}: answers differ: {out}")
        m = {k: statistics.median(v) for k, v in ms.items()}
        line = f"{n:12}{m['vm']:9.0f}{m['py']:11.0f}"
        if o.compiled:
            c = m["compiled"]
            line += f"{c:13.0f}{m['vm'] / c:7.1f}x{m['py'] / c:10.1f}x"
        print(line, flush=True)


if __name__ == "__main__":
    main()
