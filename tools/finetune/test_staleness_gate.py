#!/usr/bin/env python3
"""End-to-end unit tests for Symbiosis Clause 1 runner scripts:
  - tools/finetune/staleness_gate.sh
  - tools/finetune/run_g2d_motoko.sh (--lib-only durable-path + archival helpers)
  - tools/ci/symbiosis_staleness_advisory.sh

Uses a deterministic mock `ailang` binary so zero GPU/Ollama or network access is needed.
"""
import json
import os
import stat
import subprocess
import tempfile
import time
import unittest

FINETUNE_DIR = os.path.dirname(os.path.abspath(__file__))
REPO_ROOT = os.path.abspath(os.path.join(FINETUNE_DIR, "..", ".."))
STALENESS_GATE_SH = os.path.join(FINETUNE_DIR, "staleness_gate.sh")
RUN_G2D_SH = os.path.join(FINETUNE_DIR, "run_g2d_motoko.sh")
CI_ADVISORY_SH = os.path.join(REPO_ROOT, "tools", "ci", "symbiosis_staleness_advisory.sh")


MOCK_AILANG_PY = r"""#!/usr/bin/env python3
import json
import os
import sys
import time

args = sys.argv[1:]
log_file = os.environ.get("MOCK_AILANG_LOG", "")
if log_file:
    with open(log_file, "a", encoding="utf-8") as lf:
        lf.write(json.dumps(args) + "\n")

cmd = args[0] if args else ""

if cmd == "eval-suite":
    out_dir = args[args.index("--output") + 1]
    os.makedirs(os.path.join(out_dir, "agent"), exist_ok=True)
    benches = args[args.index("--benchmarks") + 1].split(",")
    trials = int(args[args.index("--trials") + 1])
    mk_repo = os.environ["MOTOKO_REPO"]
    mk_logs = os.path.join(mk_repo, ".motoko", "logfile")
    os.makedirs(mk_logs, exist_ok=True)
    time.sleep(0.05)
    idx = 0
    for b in benches[:2]:
        for t in range(1, trials + 1):
            idx += 1
            row = {
                "id": b,
                "lang": "ailang",
                "model": "motoko-ailang-12b",
                "trial": t,
                "compile_ok": True,
                "runtime_ok": True,
                "stdout_ok": True,
                "prompt_version": "ft-compact-v1",
                "eval_mode": "agent",
            }
            with open(os.path.join(out_dir, "agent", f"{b}_ailang_t{t}.json"), "w", encoding="utf-8") as rf:
                json.dump(row, rf)
            sess_path = os.path.join(mk_logs, f"session_20261218_{b}_t{t}_{idx}.jsonl")
            with open(sess_path, "w", encoding="utf-8") as sf:
                sf.write(json.dumps({"type": "session_start", "model": "ollama/marked/ailang-gemma-4-12b:v1.1.0"}) + "\n")
                sf.write(json.dumps({
                    "type": "step_complete",
                    "step": 1,
                    "native_tool_calls": [{"id": "c1", "name": "WriteFile", "input": {"path": "solution.ail", "content": "module solution"}}],
                    "native_tool_results": [{"call_id": "c1", "name": "WriteFile", "is_error": False, "content": "wrote solution.ail\nailang check: OK"}],
                }) + "\n")
    sys.exit(0)

if cmd == "chains" and len(args) >= 3 and args[1] == "import-motoko":
    target = args[2]
    if not os.path.isfile(target):
        sys.exit(1)
    sys.exit(0)

if cmd == "eval-paired":
    mode = os.environ.get("MOCK_PAIRED_MODE", "stale_regression")
    if mode == "stale_regression":
        payload = {
            "pairs": [
                {"id": "api_call_json", "lang": "ailang", "trial": 1, "on_pass": True, "off_pass": True},
                {"id": "config_file_parser", "lang": "ailang", "trial": 1, "on_pass": False, "off_pass": True},
            ],
            "on_pass": 17,
            "on_total": 24,
            "off_pass": 18,
            "off_total": 24,
            "delta_pp": -4.166667,
            "only_on_passed": 0,
            "only_off_passed": 1,
            "unpaired": 0,
            "mcnemar": {"reportable": False, "note": "1 discordant pair (<10 floor)"},
        }
    else:
        payload = {
            "pairs": [{"id": "api_call_json", "lang": "ailang", "trial": 1, "on_pass": True, "off_pass": True}],
            "on_pass": 18,
            "on_total": 24,
            "off_pass": 18,
            "off_total": 24,
            "delta_pp": 0.0,
            "only_on_passed": 0,
            "only_off_passed": 0,
            "unpaired": 0,
            "mcnemar": {"reportable": False, "note": "0 discordant pairs"},
        }
    print(json.dumps(payload))
    sys.exit(0)

if cmd == "run":
    # Mock minimal CLI execution of tools/symbiosis_staleness/main.ail for shell orchestration tests
    # (the real AILANG modules are typechecked and executed directly in Go via tools/symbiosis_staleness/gate_test.go).
    def get_opt(flag, default=""):
        return args[args.index(flag) + 1] if flag in args else default

    mode = get_opt("--mode", "classify")
    manifest_p = get_opt("--manifest")
    diff_p = get_opt("--diff-file")
    out_json = get_opt("--out-json")
    out_md = get_opt("--out-md")
    paired_p = get_opt("--paired-json")
    base_ref = get_opt("--base-ref", "origin/dev")
    head_ref = get_opt("--head-ref", "HEAD")
    gh_summary = get_opt("--github-step-summary")
    sessions_n = int(get_opt("--motoko-sessions-count", "0"))
    imported_n = int(get_opt("--chains-imported-count", "0"))
    forced = "--force" in args

    with open(manifest_p, encoding="utf-8") as mf:
        manifest = json.load(mf)
    cur = manifest["current_release"]
    rel = next(r for r in manifest["releases"] if r["model_version"] == cur)
    tv = rel["three_versions"]

    raw_paths = []
    if diff_p and os.path.exists(diff_p):
        with open(diff_p, encoding="utf-8") as df:
            raw_paths = [ln.strip() for ln in df if ln.strip()]

    surfaces = []
    if any(p.startswith("internal/parser/") and not p.endswith("_test.go") for p in raw_paths):
        surfaces.append("syntax")
    if any(p.startswith("std/") and p.endswith(".ail") and not p.endswith("_test.ail") for p in raw_paths):
        surfaces.append("stdlib")
    if any(p.startswith("prompts/") for p in raw_paths):
        surfaces.append("prompt")
    if forced and not surfaces:
        surfaces.append("forced")

    should_run = len(surfaces) > 0
    if mode == "classify":
        res = {"schema": "ailang.symbiosis.staleness_classify/v1", "should_run": should_run, "surfaces_touched": surfaces}
        txt = json.dumps(res)
        if out_json:
            with open(out_json, "w", encoding="utf-8") as f:
                f.write(txt + "\n")
        print(txt)
        sys.exit(0)
    if mode == "ci-advisory":
        if should_run:
            print(f"::notice title=Symbiosis Clause 1 Staleness Advisory::Language surface ({', '.join(surfaces)}) touched")
            if gh_summary:
                with open(gh_summary, "a", encoding="utf-8") as sf:
                    sf.write(f"### Symbiosis Clause 1 Advisory\ntools/finetune/staleness_gate.sh --base {base_ref} --head {head_ref}\n")
        else:
            print("symbiosis-staleness: no language-surface files touched")
        sys.exit(0)
    if mode == "report":
        if not should_run and not paired_p:
            status = "skipped_no_surface_change"
            paired_obj = {"available": False}
        else:
            pr = json.load(open(paired_p, encoding="utf-8"))
            status = "stale_warning" if pr["delta_pp"] < 0 else "clean"
            paired_obj = dict(pr, available=True)
        rep = {
            "schema": "ailang.symbiosis.staleness_report/v1",
            "status": status,
            "report_only": True,
            "blocking": False,
            "pinned_three_versions": tv,
            "durable_archival": {"motoko_sessions_archived": sessions_n, "chains_imported": imported_n},
            "paired_eval": paired_obj,
        }
        md = f"# Symbiosis Clause 1 Staleness Report\n- **Verdict:** `{status}` *(report-only, non-blocking)*\n"
        if out_json:
            with open(out_json, "w", encoding="utf-8") as f:
                json.dump(rep, f, indent=2)
        if out_md:
            with open(out_md, "w", encoding="utf-8") as f:
                f.write(md)
        print(md.strip())
        sys.exit(0)

sys.exit(2)
"""


class TestStalenessGateRunners(unittest.TestCase):
    def _make_mock_ailang(self, td: str) -> str:
        bin_path = os.path.join(td, "mock_ailang")
        with open(bin_path, "w", encoding="utf-8") as f:
            f.write(MOCK_AILANG_PY)
        os.chmod(bin_path, os.stat(bin_path).st_mode | stat.S_IXUSR)
        return bin_path

    def test_staleness_gate_refuses_ephemeral_tmp_paths_by_default(self):
        for flag, bad_path in (
            ("--out-dir", "/tmp/symbiosis_bad_out"),
            ("--baseline-dir", "/private/tmp/symbiosis_bad_base"),
            ("--motoko-repo", "/tmp/mk-ollama-12b"),
        ):
            env = dict(os.environ)
            env.pop("SYMBIOSIS_ALLOW_EPHEMERAL_TEST_DIR", None)
            proc = subprocess.run(
                ["/bin/bash", STALENESS_GATE_SH, flag, bad_path, "--classify-only"],
                cwd=REPO_ROOT,
                env=env,
                capture_output=True,
                text=True,
            )
            self.assertNotEqual(proc.returncode, 0, f"expected refusal for {flag}={bad_path}")
            self.assertIn("ephemeral", proc.stderr + proc.stdout)

    def test_run_g2d_motoko_has_no_tmp_defaults_and_refuses_tmp_motoko_repo(self):
        with open(RUN_G2D_SH, encoding="utf-8") as f:
            script_text = f.read()
        self.assertNotIn("/tmp/mk-ollama-12b", script_text)

        with tempfile.TemporaryDirectory() as td:
            env = dict(
                os.environ,
                REPO=REPO_ROOT,
                FT=td,
                P7D=os.path.join(td, "p7d"),
                MOTOKO_REPO="/tmp/mk-ephemeral",
            )
            env.pop("SYMBIOSIS_ALLOW_EPHEMERAL_TEST_DIR", None)
            proc = subprocess.run(
                [
                    "/bin/bash",
                    "-c",
                    f'source "{RUN_G2D_SH}" --lib-only && assert_durable_path "MOTOKO_REPO" "$MOTOKO_REPO"',
                ],
                cwd=REPO_ROOT,
                env=env,
                capture_output=True,
                text=True,
            )
            self.assertNotEqual(proc.returncode, 0)
            self.assertIn("ephemeral", proc.stdout + proc.stderr)

            # Also verify archive_and_import_motoko_sessions in run_g2d_motoko.sh copies new sessions + writes manifest.json
            mock_bin = self._make_mock_ailang(td)
            bin_dir = os.path.join(td, "bin")
            os.makedirs(bin_dir, exist_ok=True)
            os.symlink(mock_bin, os.path.join(bin_dir, "ailang"))
            mk_repo = os.path.join(td, "mk_durable")
            os.makedirs(os.path.join(mk_repo, ".motoko", "logfile"), exist_ok=True)
            out_dir = os.path.join(td, "g2d_out")
            os.makedirs(out_dir, exist_ok=True)
            stamp = os.path.join(out_dir, ".stamp")
            with open(stamp, "w", encoding="utf-8") as sf:
                sf.write("")
            old_t = time.time() - 30
            os.utime(stamp, (old_t, old_t))
            new_sess = os.path.join(mk_repo, ".motoko", "logfile", "session_new_1.jsonl")
            with open(new_sess, "w", encoding="utf-8") as nf:
                nf.write('{"type":"session_start"}\n')

            env2 = dict(
                os.environ,
                PATH=f"{bin_dir}:{os.environ.get('PATH', '')}",
                REPO=REPO_ROOT,
                FT=td,
                P7D=os.path.join(td, "p7d"),
                MOTOKO_REPO=mk_repo,
                SYMBIOSIS_ALLOW_EPHEMERAL_TEST_DIR="1",
            )
            subprocess.run(
                [
                    "/bin/bash",
                    "-c",
                    f'source "{RUN_G2D_SH}" --lib-only && archive_and_import_motoko_sessions "{out_dir}" "{stamp}"',
                ],
                cwd=REPO_ROOT,
                env=env2,
                capture_output=True,
                text=True,
                check=True,
            )
            with open(os.path.join(out_dir, "motoko_sessions", "manifest.json"), encoding="utf-8") as mf:
                man = json.load(mf)
            self.assertEqual(man["new_sessions_archived"], 1)
            self.assertEqual(man["chains_imported"], 1)

    def test_skip_when_no_surface_files_touched_without_acquiring_gpu_or_eval(self):
        with tempfile.TemporaryDirectory() as td:
            mock_bin = self._make_mock_ailang(td)
            log_file = os.path.join(td, "calls.jsonl")
            diff_file = os.path.join(td, "diff.txt")
            with open(diff_file, "w", encoding="utf-8") as df:
                df.write("design_docs/symbiosis-mission.md\ninternal/parser/parser_test.go\n")

            out_dir = os.path.join(td, "out_skip")
            base_dir = os.path.join(td, "baseline_unused")
            mk_dir = os.path.join(td, "mk_repo")
            os.makedirs(mk_dir, exist_ok=True)

            env = dict(
                os.environ,
                SYMBIOSIS_ALLOW_EPHEMERAL_TEST_DIR="1",
                MOCK_AILANG_LOG=log_file,
            )
            proc = subprocess.run(
                [
                    "/bin/bash",
                    STALENESS_GATE_SH,
                    "--ailang-bin",
                    mock_bin,
                    "--diff-file",
                    diff_file,
                    "--out-dir",
                    out_dir,
                    "--baseline-dir",
                    base_dir,
                    "--motoko-repo",
                    mk_dir,
                ],
                cwd=REPO_ROOT,
                env=env,
                capture_output=True,
                text=True,
                check=True,
            )
            self.assertEqual(proc.returncode, 0)
            with open(os.path.join(out_dir, "staleness_report.json"), encoding="utf-8") as rf:
                rep = json.load(rf)
            self.assertEqual(rep["status"], "skipped_no_surface_change")
            self.assertTrue(rep["report_only"])
            self.assertFalse(rep["blocking"])

            with open(log_file, encoding="utf-8") as lf:
                calls = [json.loads(line)[0] for line in lf if line.strip()]
            self.assertNotIn("eval-suite", calls)
            self.assertNotIn("eval-paired", calls)

    def test_init_baseline_and_surface_change_archives_motoko_sessions_and_exits_0_on_regression(self):
        with tempfile.TemporaryDirectory() as td:
            mock_bin = self._make_mock_ailang(td)
            log_file = os.path.join(td, "calls.jsonl")
            base_dir = os.path.join(td, "baseline_v1_1_0")
            mk_dir = os.path.join(td, "mk_repo")
            os.makedirs(os.path.join(mk_dir, ".motoko", "logfile"), exist_ok=True)
            # Pre-existing old session that must NOT be copied into the new run
            old_sess = os.path.join(mk_dir, ".motoko", "logfile", "session_old.jsonl")
            with open(old_sess, "w", encoding="utf-8") as f:
                f.write("{}\n")
            old_mtime = time.time() - 120
            os.utime(old_sess, (old_mtime, old_mtime))

            env = dict(
                os.environ,
                SYMBIOSIS_ALLOW_EPHEMERAL_TEST_DIR="1",
                SYMBIOSIS_SKIP_RIG_LOCK="1",
                MOCK_AILANG_LOG=log_file,
                MOCK_PAIRED_MODE="stale_regression",
            )

            # 1. Initialize baseline (archives motoko_sessions + runs error_recovery_rate.py)
            subprocess.run(
                [
                    "/bin/bash",
                    STALENESS_GATE_SH,
                    "--init-baseline",
                    "--ailang-bin",
                    mock_bin,
                    "--trials",
                    "1",
                    "--baseline-dir",
                    base_dir,
                    "--motoko-repo",
                    mk_dir,
                ],
                cwd=REPO_ROOT,
                env=env,
                capture_output=True,
                text=True,
                check=True,
            )
            with open(os.path.join(base_dir, "motoko_sessions", "manifest.json"), encoding="utf-8") as bmf:
                base_manifest = json.load(bmf)
            self.assertEqual(base_manifest["new_sessions_archived"], 2)
            self.assertEqual(base_manifest["chains_imported"], 2)
            self.assertFalse(
                os.path.exists(os.path.join(base_dir, "motoko_sessions", "session_old.jsonl"))
            )
            self.assertTrue(os.path.isfile(os.path.join(base_dir, "error_recovery_heldout_core.json")))

            # 2. Run staleness gate on a stdlib surface diff (even with negative delta_pp, exits 0!)
            diff_file = os.path.join(td, "stdlib_diff.txt")
            with open(diff_file, "w", encoding="utf-8") as df:
                df.write("std/string.ail\n.stdlib-golden/string.json\n")
            out_dir = os.path.join(td, "gate_run_1")
            bank_md = os.path.join(td, "banked", "report.md")
            bank_json = os.path.join(td, "banked", "report.json")

            proc = subprocess.run(
                [
                    "/bin/bash",
                    STALENESS_GATE_SH,
                    "--ailang-bin",
                    mock_bin,
                    "--trials",
                    "1",
                    "--diff-file",
                    diff_file,
                    "--base",
                    "v1.0.0",
                    "--head",
                    "v1.0.2",
                    "--baseline-dir",
                    base_dir,
                    "--out-dir",
                    out_dir,
                    "--motoko-repo",
                    mk_dir,
                    "--bank-md",
                    bank_md,
                    "--bank-json",
                    bank_json,
                ],
                cwd=REPO_ROOT,
                env=env,
                capture_output=True,
                text=True,
            )
            self.assertEqual(proc.returncode, 0, f"gate must report-only (exit 0), stderr={proc.stderr}")
            with open(bank_json, encoding="utf-8") as brf:
                rep = json.load(brf)
            self.assertEqual(rep["status"], "stale_warning")
            self.assertTrue(rep["report_only"])
            self.assertFalse(rep["blocking"])
            self.assertEqual(rep["durable_archival"]["motoko_sessions_archived"], 2)
            self.assertEqual(rep["durable_archival"]["chains_imported"], 2)
            self.assertTrue(os.path.isfile(bank_md))

    def test_ci_advisory_wrapper_writes_step_summary_and_exits_0(self):
        with tempfile.TemporaryDirectory() as td:
            mock_bin = self._make_mock_ailang(td)
            diff_file = os.path.join(td, "pr_diff.txt")
            with open(diff_file, "w", encoding="utf-8") as df:
                df.write("prompts/ft-compact-v1.md\n")
            step_summary = os.path.join(td, "step_summary.md")
            env = dict(
                os.environ,
                AILANG_BIN=mock_bin,
                SYMBIOSIS_DIFF_FILE=diff_file,
                SYMBIOSIS_BASE_REF="v1.0.0",
                SYMBIOSIS_HEAD_REF="HEAD",
                GITHUB_STEP_SUMMARY=step_summary,
                RUNNER_TEMP=td,
            )
            proc = subprocess.run(
                ["/bin/bash", CI_ADVISORY_SH],
                cwd=REPO_ROOT,
                env=env,
                capture_output=True,
                text=True,
                check=True,
            )
            self.assertIn("::notice", proc.stdout)
            with open(step_summary, encoding="utf-8") as sf:
                summary_md = sf.read()
            self.assertIn("tools/finetune/staleness_gate.sh --base v1.0.0 --head HEAD", summary_md)


if __name__ == "__main__":
    unittest.main()
