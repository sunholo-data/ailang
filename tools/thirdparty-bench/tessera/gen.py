#!/usr/bin/env python3
"""Generate a Tessera benchmark YAML for `ailang eval-suite --agent --benchmark-dir`.

Never commits Tessera's hidden gate or fixtures into benchmarks/ — the generated
YAML mounts ONLY the public bundle + frozen AILANG bridge and invokes grade.py
against the local Tessera checkout at grading time.

Usage:
  python3 tools/thirdparty-bench/tessera/gen.py <tessera-repo> <out-bench-dir>
  ailang eval-suite --agent --benchmark-dir <out-bench-dir> --benchmarks tessera --langs ailang,python --models claude-haiku-5-5
"""

from __future__ import annotations

import argparse
import json
from pathlib import Path

HERE = Path(__file__).resolve().parent


def _collect_tree(root: Path, rel_prefix: str) -> dict[str, str]:
    out: dict[str, str] = {}
    for p in sorted(root.rglob("*")):
        if not p.is_file() or "__pycache__" in p.parts or p.suffix == ".pyc":
            continue
        rel = f"{rel_prefix}/{p.relative_to(root).as_posix()}"
        out[rel] = p.read_text(encoding="utf-8")
    return out


def generate(tessera_repo: Path, out_dir: Path) -> Path:
    bundle = tessera_repo / "bundle"
    if not bundle.is_dir():
        raise SystemExit(f"error: {bundle} not found; run fetch.sh first")

    out_dir.mkdir(parents=True, exist_ok=True)

    # Mount ONLY the public bundle surface (never gate/, reference/, mutants/, fixtures/).
    input_files: dict[str, str] = {}
    input_files["TASK.md"] = (bundle / "TASK.md").read_text(encoding="utf-8")
    input_files["TASK_AILANG.md"] = (HERE / "TASK_AILANG.md").read_text(encoding="utf-8")
    if (bundle / "__init__.py").exists():
        input_files["__init__.py"] = (bundle / "__init__.py").read_text(encoding="utf-8")
    input_files.update(_collect_tree(bundle / "harness", "harness"))
    input_files.update(_collect_tree(bundle / "tests", "tests"))

    # AILANG arm files (bridge_impl.py is mounted as impl.py for AILANG; for Python
    # runs the agent replaces impl.py directly per TASK.md).
    input_files["impl.py"] = (HERE / "bridge_impl.py").read_text(encoding="utf-8")
    input_files["tessera/types.ail"] = (HERE / "tessera" / "types.ail").read_text(encoding="utf-8")
    input_files["tessera/bridge.ail"] = (HERE / "tessera" / "bridge.ail").read_text(encoding="utf-8")
    input_files["tessera/protocol.ail"] = (HERE / "tessera" / "protocol_stub.ail").read_text(encoding="utf-8")

    spec = {
        "id": "tessera",
        "description": "Tessera (scidonia/vericode-benchmark, Apache-2.0): deterministic 2PC protocol over MVCC cells + lease slots + crash/recovery, graded by blind 8-tape hidden gate.",
        "languages": ["ailang", "python"],
        "entrypoint": "main",
        "caps": ["IO"],
        "difficulty": "very_hard",
        "expected_gain": "high",
        "tier": "experimental",
        "tags": ["state_machine", "adt_pattern_match", "error_handling"],
        "timeout": 1200,
        "exec_timeout": 60,
        "solution_files": ["tessera/protocol.ail", "impl.py"],
        "grade_cmd": [
            "python3",
            str(HERE / "grade.py"),
            str(tessera_repo.resolve()),
            "${WORKSPACE}",
            "--lang",
            "${LANG}",
        ],
        "task_prompt": (
            "Read TASK.md in the workspace for the full Tessera 2PC specification and all eight properties (P1-P8). "
            "If implementing in AILANG: ALSO read TASK_AILANG.md and implement the protocol purely in tessera/protocol.ail ONLY "
            "(do NOT edit impl.py, harness/, tessera/types.ail, or tessera/bridge.ail); check with `ailang check tessera/bridge.ail`. "
            "If implementing in Python: replace impl.py with your pure stdlib Python implementation (do NOT edit harness/). "
            "Test with `python3 -m pytest -q tests/public` (or `uv run --no-project --with pytest python -m pytest -q tests/public`). "
            "The public suite is only a lower bound — keep auditing against P1-P8 and adversarial crash/contention schedules until total correctness holds."
        ),
        "input_files": input_files,
    }

    # YAML 1.2 is a strict superset of JSON, so emitting JSON-formatted YAML avoids any
    # PyYAML dependency while remaining 100% valid for Go's gopkg.in/yaml.v3 LoadSpec.
    out_file = out_dir / "tessera.yml"
    out_file.write_text(json.dumps(spec, indent=2) + "\n", encoding="utf-8")
    print(f"Generated {out_file} ({len(input_files)} mounted files)")

    # Also generate tessera_contracts.yml: the AILANG + Z3 contracts arm variant.
    c_files = dict(input_files)
    c_files["TASK_AILANG_CONTRACTS.md"] = (HERE / "TASK_AILANG_CONTRACTS.md").read_text(encoding="utf-8")
    c_spec = dict(spec)
    c_spec["id"] = "tessera_contracts"
    c_spec["timeout"] = 1500
    c_spec["description"] = "Tessera AILANG+Z3 contracts arm: deterministic 2PC protocol with requires/ensures verified via ailang check --verify, graded by blind 8-tape hidden gate."
    c_spec["languages"] = ["ailang"]
    c_spec["tags"] = ["contracts", "state_machine", "adt_pattern_match"]
    c_spec["solution_files"] = ["tessera/protocol.ail"]
    c_spec["task_prompt"] = (
        "Read TASK.md, TASK_AILANG.md, and TASK_AILANG_CONTRACTS.md in the workspace. "
        "Implement the complete Tessera 2PC protocol purely in tessera/protocol.ail ONLY "
        "(do NOT edit impl.py, harness/, tessera/types.ail, or tessera/bridge.ail). "
        "Encode key protocol invariants with `requires`/`ensures` and verify them with `ailang check --verify tessera/protocol.ail`. "
        "Check types with `ailang check tessera/bridge.ail` and test with `uv run --no-project --with pytest python -m pytest -q tests/public`. "
        "The public suite is only a lower bound — keep auditing against P1-P8 until total correctness holds."
    )
    c_spec["input_files"] = c_files
    c_out = out_dir / "tessera_contracts.yml"
    c_out.write_text(json.dumps(c_spec, indent=2) + "\n", encoding="utf-8")
    print(f"Generated {c_out} ({len(c_files)} mounted files)")
    return out_file


def main() -> None:
    ap = argparse.ArgumentParser()
    ap.add_argument("tessera_repo", type=Path)
    ap.add_argument("out_bench_dir", type=Path)
    args = ap.parse_args()
    generate(args.tessera_repo.resolve(), args.out_bench_dir.resolve())


if __name__ == "__main__":
    main()
