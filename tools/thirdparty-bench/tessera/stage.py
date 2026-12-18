#!/usr/bin/env python3
"""Stage an isolated Tessera AILANG-arm workspace (never mounts gate/reference/mutants).

Usage:
  python3 tools/thirdparty-bench/tessera/stage.py <tessera-repo> <workspace-out> [--ref]
"""

from __future__ import annotations

import argparse
import shutil
from pathlib import Path

HERE = Path(__file__).resolve().parent


def stage(tessera_repo: Path, out_dir: Path, use_ref: bool = False) -> None:
    bundle = tessera_repo / "bundle"
    if not bundle.is_dir():
        raise SystemExit(f"error: {bundle} not found; run fetch.sh first")

    if out_dir.exists():
        shutil.rmtree(out_dir)
    out_dir.mkdir(parents=True)

    # Copy ONLY the public bundle surface (never reference/, gate/, mutants/, fixtures/).
    shutil.copy2(bundle / "TASK.md", out_dir / "TASK.md")
    shutil.copy2(HERE / "TASK_AILANG.md", out_dir / "TASK_AILANG.md")
    if (bundle / "__init__.py").exists():
        shutil.copy2(bundle / "__init__.py", out_dir / "__init__.py")
    shutil.copytree(bundle / "harness", out_dir / "harness")
    shutil.copytree(bundle / "tests", out_dir / "tests")

    # Frozen Python-to-AILANG bridge + AILANG types/bridge + protocol stub (or ref).
    shutil.copy2(HERE / "bridge_impl.py", out_dir / "impl.py")
    ail_dir = out_dir / "tessera"
    ail_dir.mkdir(parents=True)
    shutil.copy2(HERE / "tessera" / "types.ail", ail_dir / "types.ail")
    shutil.copy2(HERE / "tessera" / "bridge.ail", ail_dir / "bridge.ail")
    src_proto = HERE / "tessera" / ("protocol_ref.ail" if use_ref else "protocol_stub.ail")
    shutil.copy2(src_proto, ail_dir / "protocol.ail")

    kind = "reference" if use_ref else "stub"
    print(f"Staged Tessera AILANG workspace ({kind}) at {out_dir}")


def main() -> None:
    ap = argparse.ArgumentParser()
    ap.add_argument("tessera_repo", type=Path)
    ap.add_argument("workspace_out", type=Path)
    ap.add_argument("--ref", action="store_true", help="Stage reference protocol_ref.ail for calibration")
    args = ap.parse_args()
    stage(args.tessera_repo.resolve(), args.workspace_out.resolve(), use_ref=args.ref)


if __name__ == "__main__":
    main()
