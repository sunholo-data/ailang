"""Capture strict-VM timings and profiles from the repository root."""

import argparse
import json
import os
import platform
import statistics
import subprocess
import tempfile
from pathlib import Path
from time import perf_counter

parser = argparse.ArgumentParser(description=__doc__)
parser.add_argument("base", type=Path)
parser.add_argument("--head", type=Path)
parser.add_argument("--native", type=Path)
parser.add_argument("--base-root", type=Path, default=Path.cwd())
parser.add_argument("--repeats", default=5, type=int)
parser.add_argument("--resume", action="store_true")
args = parser.parse_args()
state = Path(__file__).resolve().parent
position3 = Path("bench/vm_chess_perft/position3.ail").resolve()
perft = "examples/chess/perft.ail"
env = dict(os.environ, GOMAXPROCS="2", AILANG_NO_TRACE="1")
workloads = {
    "arithmetic": (["--relax-modules", "--entry", "arithmetic", "--args-json", "5000000", str(state / "opcost.ail")], ""),
    "bitwise": (["--relax-modules", "--entry", "bitwise", "--args-json", "5000000", str(state / "opcost.ail")], ""),
    "perft4": (["--entry", "startCount", "--args-json", "4", perft], "197281"),
    "perft5": (["--entry", "startCount", "--args-json", "5", perft], "4865609"),
    "position3": (["--relax-modules", "--entry", "count", str(position3)], "43238"),
    "search3": (["--caps", "IO", "--no-print", "examples/chess/uci.ail"], "bestmove"),
    "search4": (["--caps", "IO", "--no-print", "examples/chess/uci.ail"], "bestmove"),
}
binaries = {"base": args.base.resolve()}
if args.head:
    binaries["head"] = args.head.resolve()
if args.native:
    binaries["native"] = args.native.resolve()
cache_root = tempfile.TemporaryDirectory(prefix="ailang-bitops-timing-")


def run(key, name, profile=None):
    binary = binaries[key]
    options, expected = workloads[name]
    cwd = args.base_root if binary in (binaries.get("base"), binaries.get("native")) else Path.cwd()
    cmd = [binary, "run", "--quiet", "--strict-bytecode"]
    if profile:
        cmd += ["--cpuprofile", profile]
    stdin = f"position startpos\ngo depth {name[-1]}\nquit\n" if name.startswith("search") else ""
    run_env = dict(env, AILANG_CACHE_DIR=str(Path(cache_root.name) / key))
    start = perf_counter()
    result = subprocess.run(cmd + options, input=stdin, capture_output=True, text=True, env=run_env, cwd=cwd)
    elapsed = perf_counter() - start
    output = result.stdout.strip()
    if name.startswith("perft") or name == "position3":
        output_ok = output == f"Ok({expected})"
    else:
        output_ok = bool(output) and expected in output
    if result.returncode or not output_ok:
        raise RuntimeError(f"{name}: {result.stdout}\n{result.stderr}")
    return elapsed


cpuinfo = Path("/proc/cpuinfo")
cpu = platform.processor()
if cpuinfo.is_file():
    cpu = next((line.split(":", 1)[1].strip() for line in cpuinfo.read_text().splitlines()
                if line.startswith("model name")), cpu)

report = {
    "host": platform.platform(),
    "cpu": cpu,
    "go": subprocess.check_output(["go", "version"], text=True).strip(),
    "gomaxprocs": env["GOMAXPROCS"],
    "repeats": args.repeats,
    "cache": "separate for each binary",
    "binaries": {key: subprocess.check_output([path, "version"], text=True).strip()
                 for key, path in binaries.items()},
    "workloads": {},
}
report_path = state / ("comparison.json" if args.head else "baseline.json")
if args.resume:
    previous = json.loads(report_path.read_text())
    if previous["binaries"] != report["binaries"]:
        raise RuntimeError("Cannot resume with different binaries")
    report["workloads"] = previous["workloads"]

for name in workloads:
    if args.head and name not in {"arithmetic", "bitwise", "perft4"}:
        continue
    if name in report["workloads"]:
        continue
    runs = {key: [] for key in binaries if key != "native" or name in {"arithmetic", "bitwise"}}
    # Macro workload baselines are diagnostic. Repeated A/B gates are
    # the opcode microbenchmarks and the start-position depth-4 KPI.
    repeats = args.repeats if name in {"arithmetic", "bitwise", "perft4"} else 1
    for repeat in range(repeats):
        order = list(runs)
        offset = repeat % len(order)
        order = order[offset:] + order[:offset]
        for key in order:
            runs[key].append(run(key, name))
    report["workloads"][name] = {
        key: {"samples": samples, "median": statistics.median(samples)}
        for key, samples in runs.items()
    }
    print(name, report["workloads"][name], flush=True)
    report_path.write_text(json.dumps(report, indent=2) + "\n")

for key, binary in binaries.items():
    for name in (("perft4",) if args.head else ("perft4", "search4")):
        if key == "native":
            continue
        tag = f"comparison-{key}" if args.head else key
        profile = state / f"{tag}-{name}.pprof"
        run(key, name, profile)
        with (state / f"{tag}-{name}-top30.txt").open("w") as output:
            subprocess.run(["go", "tool", "pprof", "-top", "-nodecount=30", binary, profile],
                           stdout=output, check=True)
        profile.unlink()
    report.setdefault("opcost_ratio", {})[key] = (
        report["workloads"]["bitwise"][key]["median"]
        / report["workloads"]["arithmetic"][key]["median"]
    )
if args.head:
    report["perft4_speedup"] = (
        report["workloads"]["perft4"]["base"]["median"]
        / report["workloads"]["perft4"]["head"]["median"]
    )
report_path.write_text(
    json.dumps(report, indent=2) + "\n"
)
