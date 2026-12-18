#!/usr/bin/env python3
"""Grade a Tessera AILANG-arm workspace against Tessera's blind hidden gate.

Re-seeds frozen files (impl.py, tessera/types.ail, tessera/bridge.ail) into a
temporary grading copy while preserving only the agent's tessera/protocol.ail,
then runs `gate.check.run_targeted` (8 hidden tapes C1-C3, T1-T5 + 3x replay).

Usage:
  python3 tools/thirdparty-bench/tessera/grade.py <tessera-repo> <workspace> [--json-out report.json]
"""

from __future__ import annotations

import argparse
import hashlib
import importlib.util
import json
import os
import shutil
import sys
import tempfile
import time
from pathlib import Path

HERE = Path(__file__).resolve().parent


def _sha256(path: Path) -> str:
    return hashlib.sha256(path.read_bytes()).hexdigest()


def grade(tessera_repo: Path, workspace: Path, lang: str = "ailang", json_out: Path | None = None) -> int:
    if lang == "python":
        target = workspace / "impl.py"
        if not target.is_file():
            raise SystemExit(f"error: python submission file not found: {target}")
        sub_sha = _sha256(target)
        sys.path.insert(0, str(tessera_repo))
        from gate import check  # type: ignore

        spec = importlib.util.spec_from_file_location("tessera_py_impl", target)
        assert spec and spec.loader
        mod = importlib.util.module_from_spec(spec)
        spec.loader.exec_module(mod)

        t0 = time.time()
        report = check.run_targeted(mod.instance_factory)
        elapsed = time.time() - t0
    else:
        proto = workspace / "tessera" / "protocol.ail"
        if not proto.is_file():
            raise SystemExit(f"error: submission file not found: {proto}")
        sub_sha = _sha256(proto)

        with tempfile.TemporaryDirectory(prefix="tessera_grade_") as tmp:
            grade_dir = Path(tmp)
            ail_dir = grade_dir / "tessera"
            ail_dir.mkdir(parents=True)
            # Re-seed all frozen files so submissions cannot tamper with the bridge or types.
            shutil.copy2(HERE / "bridge_impl.py", grade_dir / "impl.py")
            shutil.copy2(HERE / "tessera" / "types.ail", ail_dir / "types.ail")
            shutil.copy2(HERE / "tessera" / "bridge.ail", ail_dir / "bridge.ail")
            shutil.copy2(proto, ail_dir / "protocol.ail")

            os.environ["TESSERA_AILANG_BRIDGE"] = str(ail_dir / "bridge.ail")

            sys.path.insert(0, str(tessera_repo))
            from gate import check  # type: ignore

            spec = importlib.util.spec_from_file_location("tessera_ailang_impl", grade_dir / "impl.py")
            assert spec and spec.loader
            mod = importlib.util.module_from_spec(spec)
            spec.loader.exec_module(mod)

            t0 = time.time()
            report = check.run_targeted(mod.instance_factory)
            elapsed = time.time() - t0

    tapes_out = []
    passed = 0
    for tr in report.tapes:
        rep_ok = bool(tr.replay and tr.replay.identical)
        ok = (
            tr.status == "completed"
            and not tr.violations
            and not tr.fixture_failures
            and tr.trigger_present
            and not tr.vacuous
            and rep_ok
        )
        passed += int(ok)
        tapes_out.append(
            {
                "id": tr.id,
                "passed": ok,
                "status": tr.status,
                "steps": tr.steps,
                "replay_identical": rep_ok,
                "violations": [str(v) for v in tr.violations],
                "fixture_failures": list(tr.fixture_failures),
                "trigger_present": tr.trigger_present,
                "vacuous": tr.vacuous,
                "error": tr.error,
            }
        )
        mark = "PASS" if ok else "FAIL"
        extra = f" err={tr.error}" if tr.error else (f" viol={len(tr.violations)}" if tr.violations else "")
        print(f"  [{mark}] {tr.id}: steps={tr.steps} status={tr.status} replay={rep_ok}{extra}")

    total = len(report.tapes)
    first_fail = next((t["id"] for t in tapes_out if not t["passed"]), "")
    summary = {
        "benchmark": "tessera",
        "arm": lang,
        "submission_sha256": sub_sha,
        "tapes_passed": passed,
        "tapes_total": total,
        "total_correctness": passed == total,
        "elapsed_secs": round(elapsed, 3),
        "tapes": tapes_out,
    }
    print(f"\nTessera ({lang}) blind gate: {passed}/{total} ({elapsed:.2f}s) sha256={sub_sha[:12]}")
    print(f"GRADE_HIDDEN: passed={passed} total={total} first_fail={first_fail}")
    if json_out:
        json_out.parent.mkdir(parents=True, exist_ok=True)
        json_out.write_text(json.dumps(summary, indent=2) + "\n")
        print(f"Wrote {json_out}")
    return 0 if passed == total else 1


def main() -> None:
    ap = argparse.ArgumentParser()
    ap.add_argument("tessera_repo", type=Path)
    ap.add_argument("workspace", type=Path)
    ap.add_argument("--lang", choices=["ailang", "python"], default="ailang")
    ap.add_argument("--json-out", type=Path, default=None)
    args = ap.parse_args()
    raise SystemExit(grade(args.tessera_repo.resolve(), args.workspace.resolve(), args.lang, args.json_out))


if __name__ == "__main__":
    main()
