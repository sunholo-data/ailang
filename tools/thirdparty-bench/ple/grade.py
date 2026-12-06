#!/usr/bin/env python3
"""Grade a PLE submission with the task's own, unmodified grader (M-EVAL-LONG-HORIZON-PLE).

Reproduces Harbor 0.20's *separate* verifier contract (read from Harbor's source,
not from any grader):

  * the verifier image is built from the task's ``tests/`` directory
    (``tests/Dockerfile``, build context ``tests/``), which carries ``/tests``;
  * every ``artifacts`` path in ``task.toml`` is re-materialised at its ORIGINAL
    absolute path inside the verifier container;
  * ``/tests/test.sh`` runs with stdout+stderr to ``/logs/verifier/test-stdout.txt``,
    network off, under ``[verifier] timeout_sec``;
  * the reward is read from ``/logs/verifier/reward.json``, else ``reward.txt``.

Backend: Cloud Build (no local Docker). Fair play (PLE docs/rules.md): the grader
directory is downloaded into a private directory, uploaded to the build, and never
opened, printed or logged by this script. The build log is filtered for this
script's own GRADE_* lines only; nothing else from it is printed.

Output: prints ``GRADE_REWARD: <float>`` and appends one JSON row to
``--results-jsonl``. Exit 0 when a reward was produced, whatever its value;
non-zero (with no reward line) when grading itself failed.
"""
from __future__ import annotations

import argparse
import json
import os
import shutil
import subprocess
import sys
import tempfile
import time
import tomllib
from pathlib import Path, PurePosixPath

REPO = "google/physical-engineerings-last-exam"
REV = "9ca4de831267dd81750f958c6c6c58df6407104b"
DEFAULT_GRADERS_DIR = Path.home() / ".ailang" / "state" / "ple-graders"
BUILD_MARGIN_S = 1800  # image build + upload on top of the verifier timeout


# ---------- pure helpers (unit-tested in test_grade.py) ----------

def parse_task_toml(text: str) -> dict:
    """The verifier facts grade.py needs from task.toml. Fails loudly on anything unexpected."""
    cfg = tomllib.loads(text)
    artifacts = cfg.get("artifacts")
    if not artifacts or not all(isinstance(a, str) and a.startswith("/") for a in artifacts):
        raise ValueError("task.toml: `artifacts` must be a non-empty list of absolute paths")
    ver = cfg.get("verifier") or {}
    if ver.get("environment_mode") != "separate":
        raise ValueError(f"task.toml: verifier.environment_mode is {ver.get('environment_mode')!r}; only 'separate' is supported")
    timeout = float(ver.get("timeout_sec") or 0)
    if timeout <= 0:
        raise ValueError("task.toml: verifier.timeout_sec missing")
    venv = ver.get("environment") or {}
    meta = cfg.get("metadata") or {}
    return {
        "artifacts": list(artifacts),
        "timeout_sec": timeout,
        "cpus": int(venv.get("cpus") or 1),
        "memory_mb": int(venv.get("memory_mb") or 2048),
        "verifier_env": dict(ver.get("env") or {}),
        "grading": meta.get("grading", ""),
        "verifier_image": meta.get("verifier_image", ""),
    }


def check_supported(facts: dict) -> None:
    """Judge-graded and task-image verifiers are out of scope for the pilot (SELECTION.md)."""
    if facts["verifier_image"] == "task":
        raise ValueError("verifier_image = 'task' needs the task's own image plus tests/; not supported by grade.py")
    if facts["verifier_env"]:
        raise ValueError("verifier.env is set (a judge-graded task); grade.py runs no judge — not supported")


def parse_reward(reward_json: str | None, reward_txt: str | None) -> tuple[float, dict]:
    """Harbor precedence: reward.json first, then reward.txt. No silent default."""
    if reward_json is not None and reward_json.strip():
        data = json.loads(reward_json)
        if not isinstance(data, dict) or "reward" not in data:
            raise ValueError("reward.json has no top-level 'reward'")
        return float(data["reward"]), data
    if reward_txt is not None and reward_txt.strip():
        r = float(reward_txt.strip())
        return r, {"reward": r}
    raise ValueError("no reward file produced")


def build_config(facts: dict, machine_type: str = "E2_HIGHCPU_32") -> dict:
    """The Cloud Build config: build the verifier from tests/, run test.sh with network off."""
    # Harbor uploads each artifact to its original path, creating parents and leaving
    # whatever else the image keeps there in place. Mirror that: stage a tree rooted
    # at /workspace/root and `docker cp` it into the created container, then start it.
    staging = []
    for art in facts["artifacts"]:
        p = PurePosixPath(art)
        staging.append(f"mkdir -p /workspace/root{p.parent} && cp /workspace/submission.zip /workspace/root{p}")
    run = (
        "set -u; mkdir -p /workspace/out/verifier /workspace/out/artifacts && "
        + " && ".join(staging)
        + " && cid=$(docker create --network none"
        + f" --cpus {facts['cpus']} --memory {facts['memory_mb']}m"
        + " -v /workspace/out/verifier:/logs/verifier -v /workspace/out/artifacts:/logs/artifacts"
        + " ple-verifier bash -c 'bash /tests/test.sh > /logs/verifier/test-stdout.txt 2>&1')"
        + " && docker cp -q /workspace/root/. \"$cid\":/"
        + f" && timeout {int(facts['timeout_sec'])} docker start -a \"$cid\""
        + "; echo \"GRADE_TEST_RC: $?\""
        + "; if [ -s /workspace/out/verifier/reward.json ]; then echo \"GRADE_REWARD_JSON: $(tr -d '\\n' < /workspace/out/verifier/reward.json)\"; fi"
        + "; if [ -s /workspace/out/verifier/reward.txt ]; then echo \"GRADE_REWARD_TXT: $(tr -d '\\n' < /workspace/out/verifier/reward.txt)\"; fi"
    )
    return {
        "steps": [
            # -q: print only the image id, so the grader's Dockerfile steps never reach the log.
            {"name": "gcr.io/cloud-builders/docker", "args": ["build", "-q", "-t", "ple-verifier", "-f", "tests/Dockerfile", "tests"]},
            {"name": "gcr.io/cloud-builders/docker", "entrypoint": "bash", "args": ["-c", run]},
        ],
        "timeout": f"{int(facts['timeout_sec']) + BUILD_MARGIN_S}s",
        "options": {"machineType": machine_type, "logging": "CLOUD_LOGGING_ONLY"},
    }


def extract_grade_lines(log: str) -> dict:
    """Pull only this script's GRADE_* lines out of a build log."""
    out = {}
    for line in log.splitlines():
        for key in ("GRADE_TEST_RC", "GRADE_REWARD_JSON", "GRADE_REWARD_TXT"):
            tag = f"{key}: "
            i = line.find(tag)
            if i >= 0:
                out[key] = line[i + len(tag):].strip()
    return out


# ---------- effectful shell ----------

def fetch_grader(task: str, graders_dir: Path) -> Path:
    """Download tests/ and task.toml for one task into the private graders dir. Never reads tests/."""
    dest = graders_dir / REV[:12]
    tdir = dest / "tasks" / task
    if not (tdir / "tests" / "Dockerfile").exists():
        subprocess.run(
            ["uvx", "--from", "huggingface_hub", "python", "-I", "-c",
             "import sys; from huggingface_hub import snapshot_download as s; "
             "s(sys.argv[1], repo_type='dataset', revision=sys.argv[2], local_dir=sys.argv[3], "
             "allow_patterns=[f'tasks/{sys.argv[4]}/task.toml', f'tasks/{sys.argv[4]}/tests/*', f'tasks/{sys.argv[4]}/tests/**'])",
             REPO, REV, str(dest), task],
            check=True, stdout=subprocess.DEVNULL)
    if not (tdir / "tests" / "Dockerfile").exists():
        raise SystemExit(f"grade.py: grader for {task} has no tests/Dockerfile")
    return tdir


def submit(stage: Path, args) -> str:
    cmd = ["gcloud", "builds", "submit", str(stage), "--config", str(stage / "cloudbuild.json"),
           "--project", args.project, "--region", args.region, "--async", "--format", "value(id)"]
    if args.service_account:
        cmd += ["--service-account", args.service_account]
    if args.source_bucket:
        cmd += ["--gcs-source-staging-dir", f"gs://{args.source_bucket}/source"]
    res = subprocess.run(cmd, check=True, capture_output=True, text=True)
    return res.stdout.strip().splitlines()[-1]


def wait_and_read(build_id: str, args, deadline_s: float) -> dict:
    t0 = time.time()
    status = ""
    while time.time() - t0 < deadline_s:
        status = subprocess.run(["gcloud", "builds", "describe", build_id, "--project", args.project,
                                 "--region", args.region, "--format", "value(status)"],
                                check=True, capture_output=True, text=True).stdout.strip()
        if status in ("SUCCESS", "FAILURE", "INTERNAL_ERROR", "TIMEOUT", "CANCELLED", "EXPIRED"):
            break
        time.sleep(20)
    log = subprocess.run(["gcloud", "builds", "log", build_id, "--project", args.project, "--region", args.region],
                         capture_output=True, text=True).stdout
    found = extract_grade_lines(log)  # the rest of the log is discarded unread
    found["status"] = status
    return found


def main() -> int:
    ap = argparse.ArgumentParser(description=__doc__.split("\n")[0])
    ap.add_argument("task")
    src = ap.add_mutually_exclusive_group(required=True)
    src.add_argument("--submission", type=Path, help="path to submission.zip")
    src.add_argument("--workspace", type=Path, help="worktree containing output/submission.zip")
    src.add_argument("--empty", action="store_true", help="grade an empty zip (Phase 0 proof)")
    ap.add_argument("--graders-dir", type=Path, default=DEFAULT_GRADERS_DIR)
    ap.add_argument("--project", default="ailang-dev")
    ap.add_argument("--region", default="europe-west3")
    ap.add_argument("--service-account", default=os.environ.get("PLE_GRADER_SA", ""),
                    help="dedicated build SA (never the default compute SA)")
    ap.add_argument("--source-bucket", default=os.environ.get("PLE_GRADER_BUCKET", ""))
    ap.add_argument("--results-jsonl", type=Path, default=Path.home() / ".ailang" / "state" / "ple-grades.jsonl")
    ap.add_argument("--label", default="", help="free-form run label recorded in the JSONL (e.g. arm/run id)")
    ap.add_argument("--dry-run", action="store_true", help="stage and print the build config; submit nothing")
    args = ap.parse_args()

    if not args.dry_run and (not args.service_account or "-compute@" in args.service_account):
        print("grade.py: refusing — pass a dedicated --service-account (PLE_GRADER_SA); never the default compute SA", file=sys.stderr)
        return 2

    tdir = fetch_grader(args.task, args.graders_dir)
    facts = parse_task_toml((tdir / "task.toml").read_text())
    check_supported(facts)

    with tempfile.TemporaryDirectory(prefix="ple-grade-") as tmp:
        stage = Path(tmp)
        shutil.copytree(tdir / "tests", stage / "tests")  # copied as bytes, never opened
        zpath = stage / "submission.zip"
        if args.empty:
            import zipfile
            with zipfile.ZipFile(zpath, "w"):
                pass
        else:
            sub = args.submission or (args.workspace / "output" / "submission.zip")
            if not sub.is_file():
                print(f"grade.py: no submission at {sub}", file=sys.stderr)
                return 2
            shutil.copyfile(sub, zpath)
        cfg = build_config(facts)
        (stage / "cloudbuild.json").write_text(json.dumps(cfg, indent=1))

        if args.dry_run:
            print(json.dumps({"task": args.task, "artifacts": facts["artifacts"], "timeout_sec": facts["timeout_sec"],
                              "build": cfg}, indent=1))
            return 0

        t0 = time.time()
        build_id = submit(stage, args)
    found = wait_and_read(build_id, args, facts["timeout_sec"] + BUILD_MARGIN_S + 600)
    row = {"task": args.task, "label": args.label, "dataset_rev": REV, "build_id": build_id,
           "build_status": found.get("status"), "test_rc": found.get("GRADE_TEST_RC"),
           "duration_s": round(time.time() - t0, 1), "ts": time.strftime("%Y-%m-%dT%H:%M:%SZ", time.gmtime())}
    try:
        reward, detail = parse_reward(found.get("GRADE_REWARD_JSON"), found.get("GRADE_REWARD_TXT"))
    except ValueError as e:
        row.update({"reward": None, "error": str(e)})
        _append(args.results_jsonl, row)
        print(f"grade.py: no reward — {e} (build {build_id}, status {found.get('status')})", file=sys.stderr)
        return 1
    row.update({"reward": reward, "reward_detail": detail})
    _append(args.results_jsonl, row)
    print(f"GRADE_REWARD: {reward}")
    return 0


def _append(path: Path, row: dict) -> None:
    path.parent.mkdir(parents=True, exist_ok=True)
    with path.open("a") as f:
        f.write(json.dumps(row) + "\n")


if __name__ == "__main__":
    sys.exit(main())
