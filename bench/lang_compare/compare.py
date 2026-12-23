#!/usr/bin/env python3
"""AILANG on the VM against CPython, same algorithm, same answer.

    bench/lang_compare/compare.py [ailang-binary] [runs]

Prints the best CPU seconds and peak memory of each, startup included. Exits 1
if any pair of answers differs or an AILANG program leaves the VM.
"""
import os, pathlib, subprocess, sys

os.chdir(pathlib.Path(__file__).resolve().parent)
binary = sys.argv[1] if len(sys.argv) > 1 else "ailang"
runs = int(sys.argv[2]) if len(sys.argv) > 2 else 3
scale = 1e6 if sys.platform == "darwin" else 1e3


def best(cmd):
    cpu, mem, out = [], [], None
    for _ in range(runs):
        p = subprocess.Popen(cmd, stdout=subprocess.PIPE, stderr=subprocess.PIPE)
        out = p.stdout.read().strip()
        err = p.stderr.read()
        _, status, used = os.wait4(p.pid, 0)
        if status != 0:
            return None, None, err.decode()[-300:]
        cpu.append(used.ru_utime + used.ru_stime)
        mem.append(used.ru_maxrss / scale)
    return min(cpu), min(mem), out


failed = False
print(f"{'program':12} {'AILANG s':>9} {'Python s':>9} {'ratio':>6} {'AILANG MB':>10} {'Python MB':>10}")
for src in sorted(pathlib.Path(".").glob("*.ail")):
    a = best([binary, "run", "--quiet", "--strict-bytecode", "--caps", "IO", src.name])
    p = best([sys.executable, "-I", src.with_suffix(".py").name])
    if a[0] is None or p[0] is None or a[2] != p[2]:
        failed = True
        print(f"{src.stem:12} FAILED: AILANG {a[2]!r}, Python {p[2]!r}")
        continue
    print(f"{src.stem:12} {a[0]:9.2f} {p[0]:9.2f} {a[0]/p[0]:6.1f} {a[1]:10.0f} {p[1]:10.0f}")
sys.exit(failed)
