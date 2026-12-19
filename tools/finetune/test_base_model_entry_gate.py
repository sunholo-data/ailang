#!/usr/bin/env python3
"""End-to-end unit tests for Symbiosis Clause 5 runner & probes:
  - tools/finetune/base_model_entry_gate.sh
  - tools/finetune/symbiosis_base_candidates.json

Runs completely offline (`network: none` compatible) using a deterministic mock
`ailang` binary, mock `mlx_lm` Python modules, and file-backed mock Ollama API
payloads (`SYMBIOSIS_OLLAMA_MOCK_DIR`).
"""
import json
import os
import stat
import subprocess
import tempfile
import unittest

FINETUNE_DIR = os.path.dirname(os.path.abspath(__file__))
REPO_ROOT = os.path.abspath(os.path.join(FINETUNE_DIR, "..", ".."))
ENTRY_GATE_SH = os.path.join(FINETUNE_DIR, "base_model_entry_gate.sh")
CANDIDATES_JSON = os.path.join(FINETUNE_DIR, "symbiosis_base_candidates.json")

MOCK_AILANG_PY = r"""#!/usr/bin/env python3
import json
import os
import sys
import time

args = sys.argv[1:]
log_file = os.environ.get("MOCK_AILANG_LOG", "")
if log_file:
    with open(log_file, "a", encoding="utf-8") as lf:
        lf.write(json.dumps({
            "args": args,
            "AILANG_MODELS_PATH": os.environ.get("AILANG_MODELS_PATH", ""),
            "MOTOKO_REPO": os.environ.get("MOTOKO_REPO", ""),
        }) + "\n")

cmd = args[0] if args else ""

if cmd == "eval-suite":
    out_dir = args[args.index("--output") + 1]
    model_arg = args[args.index("--models") + 1]
    parallel_arg = args[args.index("--parallel") + 1]
    assert "," not in model_arg, f"Clause 5 rolling-ELO rule requires solo single-model run, got {model_arg}"
    assert parallel_arg == "1", f"Hardware bandwidth rule requires --parallel 1, got {parallel_arg}"

    os.makedirs(os.path.join(out_dir, "agent"), exist_ok=True)
    benches = args[args.index("--benchmarks") + 1].split(",")
    trials = int(args[args.index("--trials") + 1])
    mk_repo = os.environ["MOTOKO_REPO"]
    mk_logs = os.path.join(mk_repo, ".motoko", "logfile")
    os.makedirs(mk_logs, exist_ok=True)
    time.sleep(0.05)

    is_inkling = "inkling" in model_arg
    idx = 0
    for b_idx, b in enumerate(benches[:3]):
        for t in range(1, trials + 1):
            idx += 1
            passed = True if is_inkling else (b_idx < 2)
            out_tok = 32000 if (is_inkling and b_idx == 2 and os.environ.get("MOCK_HIT_32K") == "1") else 1850
            row = {
                "id": b,
                "lang": "ailang",
                "model": model_arg,
                "trial": t,
                "compile_ok": passed,
                "runtime_ok": passed,
                "stdout_ok": passed,
                "output_tokens": out_tok,
                "eval_mode": "agent",
            }
            with open(os.path.join(out_dir, "agent", f"{b}_ailang_t{t}.json"), "w", encoding="utf-8") as rf:
                json.dump(row, rf)
            sess_path = os.path.join(mk_logs, f"session_20261218_{model_arg}_{b}_t{t}_{idx}.jsonl")
            with open(sess_path, "w", encoding="utf-8") as sf:
                sf.write(json.dumps({"type": "session_start", "model": f"ollama/{model_arg}"}) + "\n")
                sf.write(json.dumps({"type": "run_summary", "output_tokens": out_tok, "finish_reason": "stop"}) + "\n")
    sys.exit(0)

if cmd == "chains" and len(args) >= 3 and args[1] == "import-motoko":
    if not os.path.isfile(args[2]):
        sys.exit(1)
    sys.exit(0)

if cmd == "eval-paired":
    payload = {
        "pairs": [
            {"id": "api_call_json", "lang": "ailang", "trial": 1, "on_pass": True, "off_pass": True},
            {"id": "config_file_parser", "lang": "ailang", "trial": 1, "on_pass": True, "off_pass": False},
            {"id": "contract_bst_validate", "lang": "ailang", "trial": 1, "on_pass": True, "off_pass": False},
        ],
        "on_pass": 3,
        "on_total": 3,
        "off_pass": 1,
        "off_total": 3,
        "delta_pp": 66.67,
        "only_on_passed": 2,
        "only_off_passed": 0,
        "unpaired": 0,
    }
    print(json.dumps(payload))
    sys.exit(0)

if cmd == "run":
    # Minimal mock of tools/symbiosis_base_watch/main.ail for shell orchestration tests
    # (the real AILANG modules are typechecked and verified against Go's FitFromTrialsAnchored
    # in tools/symbiosis_base_watch/watch_test.go).
    def get_opt(flag, default=""):
        return args[args.index(flag) + 1] if flag in args else default

    mode = get_opt("--mode", "report")
    prefix_p = get_opt("--prefix-probe-json")
    mlx_p = get_opt("--mlx-probe-json")
    trials_p = get_opt("--trials-json")
    paired_p = get_opt("--paired-json")
    out_json = get_opt("--out-json")
    out_md = get_opt("--out-md")
    res_gb = float(get_opt("--measured-resident-gb", "22.0") or "22.0")
    cand_sess = int(get_opt("--candidate-sessions-count", "0"))
    inc_sess = int(get_opt("--incumbent-sessions-count", "0"))

    prefix_d = json.load(open(prefix_p, encoding="utf-8")) if prefix_p else {}
    mlx_d = json.load(open(mlx_p, encoding="utf-8")) if mlx_p else {}
    t1 = int(prefix_d.get("turn1_prompt_eval_count") or 1)
    t23 = max(int(prefix_d.get("turn2_prompt_eval_count") or 0), int(prefix_d.get("turn3_prompt_eval_count") or 0))
    prefix_healthy = (not prefix_d.get("error")) and ((t23 / max(t1, 1)) <= 0.25)
    can_serve = bool(mlx_d.get("model_type_supported") and mlx_d.get("lora_switch_linear_present") and mlx_d.get("loop_shared_weight_grad_ok"))

    if trials_p and paired_p:
        decision = "recommend_finetune_trial" if (prefix_healthy and can_serve) else "placed_beats_incumbent_blocked_by_tooling"
        clause5_done = True
    elif not prefix_healthy:
        decision = "blocked_prefix_cache_or_runtime"
        clause5_done = True
    else:
        decision = "awaiting_gpu_motoko_placement"
        clause5_done = False

    rep = {
        "schema": "ailang.symbiosis.clause5_entry_report/v1",
        "decision": decision,
        "clause5_done": clause5_done,
        "hardware_fit": {"fits": res_gb <= 74.0, "tier": "GREEN" if res_gb <= 50.0 else "YELLOW", "resident_gb": res_gb},
        "prefix_cache_probe": {"healthy": prefix_healthy, "raw": prefix_d},
        "mlx_lora_probe": {"can_serve_trained": can_serve, "raw": mlx_d},
        "motoko_sessions_archived": {"candidate": cand_sess, "incumbent": inc_sess},
    }
    if out_json:
        with open(out_json, "w", encoding="utf-8") as f:
            json.dump(rep, f, indent=2)
    if out_md:
        with open(out_md, "w", encoding="utf-8") as f:
            f.write(f"# Symbiosis Clause 5 Base-Model Entry Report\n- **Decision:** `{decision}`\n")
    print(json.dumps(rep) if mode == "preflight" else f"Clause 5 decision: {decision}")
    sys.exit(0)

sys.exit(2)
"""


def _read_json(path: str):
    with open(path, encoding="utf-8") as fh:
        return json.load(fh)


def _read_jsonl(path: str):
    with open(path, encoding="utf-8") as fh:
        return [json.loads(ln) for ln in fh if ln.strip()]


class TestBaseModelEntryGate(unittest.TestCase):
    def _setup_mocks(self, td: str, prefix_cache_hit: bool = True, mlx_has_inkling: bool = True) -> dict:
        mock_ailang = os.path.join(td, "mock_ailang")
        with open(mock_ailang, "w", encoding="utf-8") as f:
            f.write(MOCK_AILANG_PY)
        os.chmod(mock_ailang, os.stat(mock_ailang).st_mode | stat.S_IXUSR)

        # Build mock Ollama JSON directory
        ollama_dir = os.path.join(td, "ollama_mock")
        os.makedirs(ollama_dir, exist_ok=True)
        with open(os.path.join(ollama_dir, "api_version.json"), "w", encoding="utf-8") as f:
            json.dump({"version": "0.42.1" if prefix_cache_hit else "0.40.17"}, f)
        with open(os.path.join(ollama_dir, "api_tags.json"), "w", encoding="utf-8") as f:
            json.dump({"models": [{"name": "inkling-2-mini:26b-a5b"}, {"name": "gemma4:12b-mxfp8"}]}, f)
        with open(os.path.join(ollama_dir, "api_ps.json"), "w", encoding="utf-8") as f:
            json.dump({"models": [{"name": "inkling-2-mini:26b-a5b", "size_vram": 21_900_000_000}]}, f)

        t1_tok = 2400
        follow_tok = 110 if prefix_cache_hit else 2520
        follow_ms = 95_000_000 if prefix_cache_hit else 1_850_000_000
        for idx, p_tok, p_ns in ((1, t1_tok, 1_750_000_000), (2, follow_tok, follow_ms), (3, follow_tok + 20, follow_ms)):
            with open(os.path.join(ollama_dir, f"api_chat_turn{idx}.json"), "w", encoding="utf-8") as f:
                json.dump({
                    "prompt_eval_count": p_tok,
                    "prompt_eval_duration": p_ns,
                    "eval_count": 30,
                    "eval_duration": 500_000_000,
                    "done_reason": "stop",
                    "message": {"role": "assistant", "content": "5"},
                }, f)

        # Build mock Python wrapper exposing stubbed mlx_lm + mlx packages
        site_dir = os.path.join(td, "mock_site")
        os.makedirs(os.path.join(site_dir, "mlx_lm", "models"), exist_ok=True)
        os.makedirs(os.path.join(site_dir, "mlx_lm", "tuner"), exist_ok=True)
        os.makedirs(os.path.join(site_dir, "mlx"), exist_ok=True)
        with open(os.path.join(site_dir, "mlx_lm", "__init__.py"), "w", encoding="utf-8") as f:
            f.write('__version__ = "0.28.4"\n')
        with open(os.path.join(site_dir, "mlx_lm", "models", "__init__.py"), "w", encoding="utf-8") as f:
            f.write("")
        with open(os.path.join(site_dir, "mlx_lm", "models", "gemma4.py"), "w", encoding="utf-8") as f:
            f.write("")
        if mlx_has_inkling:
            with open(os.path.join(site_dir, "mlx_lm", "models", "inkling2.py"), "w", encoding="utf-8") as f:
                f.write("")
        with open(os.path.join(site_dir, "mlx_lm", "tuner", "__init__.py"), "w", encoding="utf-8") as f:
            f.write("")
        with open(os.path.join(site_dir, "mlx_lm", "tuner", "lora.py"), "w", encoding="utf-8") as f:
            f.write("class LoRASwitchLinear:\n    pass\n")
        with open(os.path.join(site_dir, "mlx", "__init__.py"), "w", encoding="utf-8") as f:
            f.write("")
        with open(os.path.join(site_dir, "mlx", "core.py"), "w", encoding="utf-8") as f:
            f.write("def ones(shape):\n    return 1.0\ndef mean(x):\n    return x\ndef eval(*args):\n    return None\n")
        with open(os.path.join(site_dir, "mlx", "nn.py"), "w", encoding="utf-8") as f:
            f.write(
                "class Linear:\n"
                "    def __init__(self, a, b): pass\n"
                "    def __call__(self, x): return x\n"
                "def value_and_grad(model, fn):\n"
                "    return lambda m, x: (fn(m, x), {'weight': 1.0})\n"
            )

        mock_py = os.path.join(td, "mock_mlx_python")
        with open(mock_py, "w", encoding="utf-8") as f:
            f.write(
                "#!/usr/bin/env bash\n"
                f'PYTHONPATH="{site_dir}" exec python3 "$@"\n'
            )
        # Note: strip `-I` inside mock_py so PYTHONPATH is honoured during offline tests
        with open(mock_py, "w", encoding="utf-8") as f:
            f.write(
                "#!/usr/bin/env python3\n"
                "import os, subprocess, sys\n"
                "argv = [a for a in sys.argv[1:] if a != '-I']\n"
                "env = dict(os.environ)\n"
                f"env['PYTHONPATH'] = {site_dir!r}\n"
                "raise SystemExit(subprocess.call([sys.executable] + argv, env=env))\n"
            )
        os.chmod(mock_py, os.stat(mock_py).st_mode | stat.S_IXUSR)

        return {"ailang": mock_ailang, "ollama_dir": ollama_dir, "mlx_python": mock_py}

    def test_manifest_schema_and_d7_draft_fields(self):
        with open(CANDIDATES_JSON, encoding="utf-8") as f:
            data = json.load(f)
        self.assertEqual(data["schema"], "ailang.symbiosis.base_candidates/v1")
        self.assertEqual(data["incumbent_base"]["motoko_model_id"], "motoko-local-gemma4-12b")
        ink = next(c for c in data["candidates"] if c["candidate_id"] == "inkling-2-mini")
        self.assertEqual(ink["motoko_model_id"], "motoko-local-inkling-2-mini")
        self.assertEqual(ink["d7_draft_naming"]["display_name"], "AILANG 26B-A3B")
        self.assertNotIn("inkling", ink["d7_draft_naming"]["display_name"].lower())
        self.assertEqual(ink["d7_draft_naming"]["first_version"], "v1.0.0")

    def test_refuses_ephemeral_tmp_paths_by_default(self):
        for flag, bad_path in (
            ("--out-dir", "/tmp/clause5_bad"),
            ("--incumbent-dir", "/private/tmp/clause5_inc"),
            ("--motoko-repo", "/tmp/mk-12b"),
        ):
            env = dict(os.environ)
            env.pop("SYMBIOSIS_ALLOW_EPHEMERAL_TEST_DIR", None)
            proc = subprocess.run(
                ["bash", ENTRY_GATE_SH, flag, bad_path],
                cwd=REPO_ROOT,
                env=env,
                capture_output=True,
                text=True,
            )
            self.assertNotEqual(proc.returncode, 0, msg=f"{flag}={bad_path} should be refused")
            self.assertIn("ephemeral", proc.stderr.lower() + proc.stdout.lower())

    def test_abort_on_prefix_miss_stops_before_motoko_eval(self):
        with tempfile.TemporaryDirectory() as td:
            mocks = self._setup_mocks(td, prefix_cache_hit=False, mlx_has_inkling=False)
            mk_repo = os.path.join(td, "mk-12b")
            os.makedirs(os.path.join(mk_repo, ".motoko", "logfile"), exist_ok=True)
            out_dir = os.path.join(td, "out_miss")
            inc_dir = os.path.join(td, "inc_base")
            log_file = os.path.join(td, "ailang_calls.jsonl")

            env = dict(os.environ)
            env["SYMBIOSIS_ALLOW_EPHEMERAL_TEST_DIR"] = "1"
            env["SYMBIOSIS_SKIP_RIG_LOCK"] = "1"
            env["SYMBIOSIS_STAMP_SLEEP_SEC"] = "0.02"
            env["SYMBIOSIS_OLLAMA_MOCK_DIR"] = mocks["ollama_dir"]
            env["MOCK_AILANG_LOG"] = log_file

            proc = subprocess.run(
                [
                    "bash",
                    ENTRY_GATE_SH,
                    "--ailang-bin",
                    mocks["ailang"],
                    "--mlx-python",
                    mocks["mlx_python"],
                    "--motoko-repo",
                    mk_repo,
                    "--incumbent-dir",
                    inc_dir,
                    "--out-dir",
                    out_dir,
                    "--abort-on-prefix-miss",
                ],
                cwd=REPO_ROOT,
                env=env,
                capture_output=True,
                text=True,
            )
            self.assertEqual(proc.returncode, 0, msg=proc.stderr + "\n" + proc.stdout)

            # Verify zero eval-suite runs were triggered when --abort-on-prefix-miss fired
            calls = _read_jsonl(log_file)
            self.assertFalse(any(c["args"][0] == "eval-suite" for c in calls))

            mlx_probe = _read_json(os.path.join(out_dir, "probe_mlx_lora.json"))
            self.assertFalse(mlx_probe["model_type_supported"])
            rep = _read_json(os.path.join(out_dir, "clause5_entry_report.json"))
            self.assertEqual(rep["decision"], "blocked_prefix_cache_or_runtime")

    def test_full_solo_motoko_placement_archives_sessions_and_reuses_incumbent(self):
        with tempfile.TemporaryDirectory() as td:
            mocks = self._setup_mocks(td, prefix_cache_hit=True, mlx_has_inkling=True)
            mk_repo = os.path.join(td, "mk-12b")
            os.makedirs(os.path.join(mk_repo, ".motoko", "logfile"), exist_ok=True)
            out_dir1 = os.path.join(td, "out_run1")
            out_dir2 = os.path.join(td, "out_run2")
            inc_dir = os.path.join(td, "inc_base")
            bank_md = os.path.join(td, "banked", "clause5.md")
            bank_json = os.path.join(td, "banked", "clause5.json")
            log_file = os.path.join(td, "ailang_calls.jsonl")

            env = dict(os.environ)
            env["SYMBIOSIS_ALLOW_EPHEMERAL_TEST_DIR"] = "1"
            env["SYMBIOSIS_SKIP_RIG_LOCK"] = "1"
            env["SYMBIOSIS_STAMP_SLEEP_SEC"] = "0.02"
            env["SYMBIOSIS_OLLAMA_MOCK_DIR"] = mocks["ollama_dir"]
            env["MOCK_AILANG_LOG"] = log_file
            env["MOCK_HIT_32K"] = "1"

            proc1 = subprocess.run(
                [
                    "bash",
                    ENTRY_GATE_SH,
                    "--ailang-bin",
                    mocks["ailang"],
                    "--mlx-python",
                    mocks["mlx_python"],
                    "--motoko-repo",
                    mk_repo,
                    "--incumbent-dir",
                    inc_dir,
                    "--out-dir",
                    out_dir1,
                    "--trials",
                    "1",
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
            self.assertEqual(proc1.returncode, 0, msg=proc1.stderr + "\n" + proc1.stdout)

            calls1 = _read_jsonl(log_file)
            eval_calls1 = [c for c in calls1 if c["args"][0] == "eval-suite"]
            self.assertEqual(len(eval_calls1), 2, "Expected 2 sequential solo eval-suite runs (incumbent + candidate)")
            self.assertIn("motoko-local-gemma4-12b", eval_calls1[0]["args"])
            self.assertIn("motoko-local-inkling-2-mini", eval_calls1[1]["args"])
            self.assertTrue(eval_calls1[0]["AILANG_MODELS_PATH"].endswith("internal/modelreg/models.yml"))

            # Verify durable session archival + combined_trials.json 32k cap detection + banked reports
            self.assertTrue(os.path.isfile(os.path.join(inc_dir, "motoko_sessions", "manifest.json")))
            self.assertTrue(os.path.isfile(os.path.join(out_dir1, "candidate", "motoko_sessions", "manifest.json")))
            combined = _read_json(os.path.join(out_dir1, "combined_trials.json"))
            self.assertEqual(len(combined["trials"]), 6)
            self.assertTrue(any(t["hit_length_cap"] for t in combined["trials"]))
            self.assertTrue(os.path.isfile(bank_md))
            rep = _read_json(bank_json)
            self.assertEqual(rep["decision"], "recommend_finetune_trial")
            self.assertAlmostEqual(rep["hardware_fit"]["resident_gb"], 21.9, places=1)

            # Second run should reuse the banked incumbent baseline (only 1 new eval-suite call)
            with open(log_file, "w", encoding="utf-8"):
                pass
            proc2 = subprocess.run(
                [
                    "bash",
                    ENTRY_GATE_SH,
                    "--ailang-bin",
                    mocks["ailang"],
                    "--mlx-python",
                    mocks["mlx_python"],
                    "--motoko-repo",
                    mk_repo,
                    "--incumbent-dir",
                    inc_dir,
                    "--out-dir",
                    out_dir2,
                    "--trials",
                    "1",
                ],
                cwd=REPO_ROOT,
                env=env,
                capture_output=True,
                text=True,
            )
            self.assertEqual(proc2.returncode, 0, msg=proc2.stderr + "\n" + proc2.stdout)
            calls2 = _read_jsonl(log_file)
            eval_calls2 = [c for c in calls2 if c["args"][0] == "eval-suite"]
            self.assertEqual(len(eval_calls2), 1, "Second run must reuse banked incumbent baseline")
            self.assertIn("motoko-local-inkling-2-mini", eval_calls2[0]["args"])


if __name__ == "__main__":
    unittest.main()
