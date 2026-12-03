#!/usr/bin/env python3
"""Unit tests for Round 7 tooling (TST-FT7-03, TST-FT7-04).

Stdlib only: runs under `python3 -I tools/finetune/test_round7.py`.
"""
import contextlib
import hashlib
import io
import json
import os
import stat
import subprocess
import sys
import tempfile
import unittest
from unittest import mock

HERE = os.path.dirname(os.path.abspath(__file__))
if HERE not in sys.path:
    sys.path.insert(0, HERE)

import build_mix7  # noqa: E402
import distill_gemma4  # noqa: E402

try:
    import extract_lang  # noqa: E402
except ModuleNotFoundError as _e:
    if _e.name != "yaml":
        raise
    import types as _types
    sys.modules["yaml"] = _types.ModuleType("yaml")
    try:
        import extract_lang  # noqa: E402
    finally:
        sys.modules.pop("yaml", None)


def _h(s):
    return hashlib.sha256(str(s).encode()).hexdigest()[:16]


def _good_thought(n=25):
    return " ".join(f"word{i}" for i in range(n))


def _write_text(path, text):
    os.makedirs(os.path.dirname(path), exist_ok=True)
    with open(path, "w", encoding="utf-8") as f:
        f.write(text)


def _write_jsonl(path, rows):
    _write_text(path, "".join(json.dumps(r) + "\n" for r in rows))


def _read_text(path):
    with open(path, encoding="utf-8") as f:
        return f.read()


def _read_json(path):
    with open(path, encoding="utf-8") as f:
        return json.load(f)


class TestDistillGemma4(unittest.TestCase):
    # TST-FT7-03
    def test_heldout_refusal_core_stretch_retired_and_v2(self):
        held = extract_lang.load_heldout()
        hj = _read_json(os.path.join(HERE, "heldout.json"))
        samples = [hj["core"][0], hj["stretch"][0], hj["retired_excluded"][0],
                   f"{hj['core'][0]}_v2", f"{hj['stretch'][0]}_v2"]
        for bid in samples:
            self.assertTrue(distill_gemma4.is_heldout_id(bid, held), bid)
            with self.assertRaises(ValueError):
                distill_gemma4.verify_candidate(
                    bid, {"reasoning": _good_thought(), "content": "module benchmark/solution\n"},
                    "ok\n", lambda _c: (0, "ok\n"), held=held)
        kept, rejected = distill_gemma4.usable_benchmarks(samples + ["adt_option"], held)
        for bid in samples:
            self.assertNotIn(bid, kept)
            self.assertEqual(rejected[bid], "heldout")
        self.assertIn("adt_option", kept)

    # TST-FT7-04
    def test_extract_thought_and_code_variants(self):
        t = _good_thought(20)
        r1, c1, e1 = distill_gemma4.extract_thought_and_code(
            {"reasoning": t, "content": "```ailang\nmodule benchmark/solution\nexport func main() -> () = ()\n```"})
        self.assertEqual((e1, r1), ("", t))
        self.assertTrue(c1.startswith("module benchmark/solution") and "```" not in c1)

        r2, c2, e2 = distill_gemma4.extract_thought_and_code(
            {"reasoning_content": t, "content": "```\nmodule benchmark/solution\n```"})
        self.assertEqual((e2, r2, c2), ("", t, "module benchmark/solution"))

        r3, c3, e3 = distill_gemma4.extract_thought_and_code(
            {"content": f"<|channel>thought\n{t}\n<channel|>```ailang\nmodule benchmark/solution\n```"})
        self.assertEqual((e3, r3, c3), ("", t, "module benchmark/solution"))

        for bad_t, expect in [("", "empty_thought"), ("short thought", "tiny_thought"), (_good_thought(3501), "runaway_thought")]:
            _, _, err = distill_gemma4.extract_thought_and_code({"reasoning": bad_t, "content": "module x"})
            self.assertEqual(err, expect)

    # TST-FT7-04
    def test_verify_and_resumable_distillation(self):
        held = extract_lang.load_heldout()
        msg = {"reasoning": _good_thought(20), "content": "```ailang\nmodule benchmark/solution\n```"}
        self.assertEqual(distill_gemma4.verify_candidate("adt_option", msg, "Root: 4.0\n", lambda _c: (0, "Root: 4.0\n"), held)[1], "ok")
        self.assertEqual(distill_gemma4.verify_candidate("adt_option", msg, "Root: 4.0\n", lambda _c: (1, "Root: 4.0\n"), held)[1], "rc_1")
        self.assertEqual(distill_gemma4.verify_candidate("adt_option", msg, "Root: 4.0\n", lambda _c: (0, "Root: 5.0\n"), held)[1], "stdout_mismatch")

        with tempfile.TemporaryDirectory() as td:
            out_p = os.path.join(td, "distilled.jsonl")
            calls = []
            _write_jsonl(out_p + ".attempts.jsonl", [{"benchmark": "adt_option", "trial": 1, "passed": False, "reason": "rc_1"}])
            rep = distill_gemma4.run_distillation(
                ["adt_option"], {"adt_option": {"caps": ["IO"], "expected": "Root: 4.0\n"}},
                {"adt_option": "desc"}, "FULL", out_p, held,
                lambda p: (calls.append(p) or msg), lambda _c, _caps: (0, "Root: 4.0\n"), trials=2)
            self.assertEqual(len(calls), 1)  # trial 1 skipped on resume!
            self.assertEqual((rep["skipped_existing"], rep["attempted_new"], rep["passed"]), (1, 1, 1))
            rows = [json.loads(l) for l in _read_text(out_p).splitlines()]
            self.assertEqual((len(rows), rows[0]["group"], rows[0]["kind"]), (1, "bench:adt_option", "distill"))


class TestBuildMix7(unittest.TestCase):
    def setUp(self):
        self.td = tempfile.TemporaryDirectory()
        self.d = self.td.name
        self.prompts = os.path.join(self.d, "prompts")
        _write_text(os.path.join(self.prompts, "ft-none.md"), "You are writing code in AILANG.\n")
        _write_text(os.path.join(self.prompts, "ft-compact-v1.md"), "## Compact\nUse `module ...`.\n")
        hj = _read_json(os.path.join(HERE, "heldout.json"))
        self.held_core, self.held_ret = hj["core"][0], hj["retired_excluded"][0]

    def tearDown(self):
        self.td.cleanup()

    def _fixtures(self):
        desc_p = os.path.join(self.d, "desc.jsonl")
        desc = [{"hash": _h(i), "path": f"/r/mod_{i}.ail", "group": i // 2, "split": "train",
                 "lines": 10, "task": f"mod {i}", "code": f"module r/mod_{i}\nexport func f() -> int = {i}\n"} for i in range(20)]
        desc.append({"hash": _h("hc"), "path": f"/r/{self.held_core}/sol.ail", "group": 901, "split": "train", "lines": 5, "task": "x", "code": "m"})
        desc.append({"hash": _h("ht"), "path": "/r/test.ail", "group": 902, "split": "test", "lines": 5, "task": "t", "code": "m"})
        _write_jsonl(desc_p, desc)

        eval_p = os.path.join(self.d, "eval.jsonl")
        _write_jsonl(eval_p, [
            {"benchmark": "adt_option", "model": "m1", "task": "opt", "code": "module benchmark/solution\n"},
            {"benchmark": "binary_tree_sum", "model": "m1", "task": "tree", "code": "module benchmark/solution\n"},
            {"benchmark": self.held_core, "model": "m1", "task": "h", "code": "module benchmark/solution\n"},
            {"benchmark": f"{self.held_core}_v2", "model": "m1", "task": "h2", "code": "module benchmark/solution\n"},
        ])
        ref_p = os.path.join(self.d, "ref.jsonl")
        _write_jsonl(ref_p, [
            {"module": "std/io", "name": "println", "signature": "println(string) -> () ! {IO}", "program": "module r/io\n", "source_path": ""},
            {"module": "std/bad", "name": "leak", "signature": "leak() -> ()", "program": "module r/l\n", "source_path": f"/x/{self.held_ret}/a.ail"},
        ])
        dist_p = os.path.join(self.d, "distill.jsonl")
        _write_jsonl(dist_p, [
            {"id": "d1", "benchmark": "adt_option", "group": "bench:adt_option", "split": "train", "kind": "distill",
             "task": "opt", "reasoning": _good_thought(20), "code": "module benchmark/solution\n", "model": "gemma4:12b-mxfp8"},
            {"id": "d2", "benchmark": self.held_ret, "group": f"bench:{self.held_ret}", "split": "train", "kind": "distill",
             "task": "held", "reasoning": _good_thought(20), "code": "module benchmark/solution\n", "model": "gemma4:12b-mxfp8"},
        ])
        long_p = os.path.join(self.d, "long.jsonl")
        _write_jsonl(long_p, [
            {"group": 0, "split": "train", "path": "/r/mod_0.ail", "task": "complete g", "code": "export func g() -> int = 1\n"},
            {"group": 903, "split": "train", "path": f"/r/{self.held_core}_v2.ail", "task": "held", "code": "x\n"},
            {"group": 904, "split": "test", "path": "/r/t2.ail", "task": "test", "code": "x\n"},
        ])
        ex_dir = os.path.join(self.d, "examples")
        _write_text(os.path.join(ex_dir, "good.ail"), "-- Task: greet\nmodule examples/good\nexport func main() -> int = 1\n")
        _write_text(os.path.join(ex_dir, f"{self.held_core}.ail"), "module examples/held\n")
        rep_p = os.path.join(self.d, "repairs.jsonl")
        _write_jsonl(rep_p, [
            {"ok": True, "benchmark": "balanced_parens", "old": "bad", "error": "err", "fixed": "module benchmark/solution\n"},
            {"ok": True, "benchmark": self.held_core, "old": "bad", "error": "err", "fixed": "module benchmark/solution\n"},
        ])
        fmt_p = os.path.join(self.d, "pi_format_lean.json")
        _write_text(fmt_p, json.dumps({"system": "LeanSys\nCurrent working directory: /private/tmp/ws\nLimits", "tools": [{"name": "bash"}]}))
        ep_p = os.path.join(self.d, "episodes.jsonl")
        _write_jsonl(ep_p, [
            {"kind": "clean", "benchmark": "balanced_parens",
             "task_prompt": "Write your complete solution to: /tmp/ws1/benchmark/solution.ail\n",
             "steps": [{"call": {"name": "read", "args": {"path": "/tmp/ws1/benchmark/solution.ail"}}, "result": "t", "thought": "Read first."}],
             "final": "Done.", "final_thought": "All lines match."},
            {"kind": "clean", "benchmark": self.held_core,
             "task_prompt": "Write your complete solution to: /tmp/ws2/benchmark/solution.ail\n", "steps": [], "final": "Done.", "final_thought": "x"},
        ])
        return dict(desc=desc_p, eval=eval_p, reference=ref_p, distilled=dist_p,
                    long_splits=long_p, examples_dir=ex_dir, repairs=rep_p, episodes=ep_p, fmt=fmt_p)

    # TST-FT7-03
    def test_g1_and_g2_heldout_and_group_overlap(self):
        fx = self._fixtures()
        for mode in ("g1", "g2"):
            out = os.path.join(self.d, f"out_{mode}")
            argv = ["--mode", mode, "--prompts", self.prompts, "--out", out, "--desc", fx["desc"],
                    "--eval", fx["eval"], "--reference", fx["reference"], "--distilled", fx["distilled"],
                    "--distill-repeat", "2", "--none-frac", "0.15", "--max-tokens", "10"]
            if mode == "g2":
                argv += ["--long-splits", fx["long_splits"], "--examples-dir", fx["examples_dir"], "--examples-repeat", "2",
                         "--repairs", fx["repairs"], "--episodes", fx["episodes"], "--format", fx["fmt"],
                         "--verify-episodes", "", "--verify-single", ""]
            proc = lambda it: ([1] * (12 if "tools" in it else 3), [0, 1, 1])  # drops overlong episodes at max_tokens=10 when >10
            with contextlib.redirect_stdout(io.StringIO()):
                build_mix7.main(argv, check_fn=lambda _c: (True, ""),
                                token_proc=(lambda _it: ([1, 2, 3], [0, 1, 1])) if mode == "g2" else proc)
            rep = _read_json(os.path.join(out, "mix_report.json"))
            self.assertEqual(rep["group_overlap"], 0)
            self.assertGreater(rep["tokens"]["all"]["total"], 0)
            self.assertGreater(rep["target_tokens"]["all"]["total"], 0)
            for split in ("train", "valid"):
                text = _read_text(os.path.join(out, f"{split}.jsonl"))
                self.assertNotIn(self.held_core, text)
                self.assertNotIn(self.held_ret, text)
            if mode == "g1":
                self.assertEqual(rep["kinds"]["distill"], 2)
                reasoned = [json.loads(l) for l in _read_text(os.path.join(out, "train.jsonl")).splitlines()
                            if json.loads(l)["messages"][-1].get("reasoning")]
                self.assertGreaterEqual(len(reasoned), 1)
            else:
                self.assertIn("long-ft-none", rep["kinds"])
                self.assertEqual(rep["kinds"]["example"], 2)
                self.assertIn("repair", rep["kinds"])
                self.assertIn("episode", rep["kinds"])
                self.assertNotIn("verify-single", rep["kinds"])
                self.assertNotIn("verify-episode", rep["kinds"])

    def _write_verify_fixtures(self, base_dir):
        vs_p = os.path.join(base_dir, "verify_single.jsonl")
        _write_jsonl(vs_p, [
            {"id": "vs1", "group": "verify:good_1", "split": "train", "kind": "verify_single",
             "task": "Verify single ok1", "code": "module v/ok1\nexport func f() -> int = 1\n"},
            {"id": "vs2", "group": "verify:good_2", "split": "train", "kind": "verify_single",
             "task": "Verify single ok2", "code": "module v/ok2\nexport func f() -> int = 2\n"},
            {"id": "vs_bad", "group": "verify:bad_code", "split": "train", "kind": "verify_single",
             "task": "Verify bad", "code": "BAD_CODE"},
            {"id": "vs_test", "group": "verify:non_train", "split": "test", "kind": "verify_single",
             "task": "NON_TRAIN_VS", "code": "module v/nt\n"},
            {"id": "vs_h1", "benchmark": f"{self.held_core}_v2", "group": "verify:ok", "split": "train",
             "kind": "verify_single", "task": "held1", "code": "module v/h1\n"},
            {"id": "vs_h2", "group": f"verify:{self.held_core}_v2", "split": "train",
             "kind": "verify_single", "task": "held2", "code": "module v/h2\n"},
            {"id": "vs_h3", "group": f"bench:{self.held_ret}", "split": "train",
             "kind": "verify_single", "task": "held3", "code": "module v/h3\n"},
            {"id": "vs_h4", "group": "verify:okp", "path": f"/x/{self.held_core}/sol.ail", "split": "train",
             "kind": "verify_single", "task": "held4", "code": "module v/h4\n"},
        ])
        ve_p = os.path.join(base_dir, "verify_episodes.jsonl")
        ep_base = {"kind": "clean", "steps": [{"call": {"name": "read", "args": {"path": "/tmp/ws1/benchmark/solution.ail"}},
                                               "result": "t", "thought": "Check z3."}],
                   "final": "Done.", "final_thought": "Verified."}
        _write_jsonl(ve_p, [
            dict(ep_base, benchmark="z3_prop_1", group="verify:custom_ep",
                 task_prompt="Write your complete solution to: /tmp/ws1/benchmark/solution.ail\nVE_OK_1\n"),
            dict(ep_base, benchmark="z3_prop_2",
                 task_prompt="Write your complete solution to: /tmp/ws1/benchmark/solution.ail\nVE_OK_2\n"),
            dict(ep_base, benchmark="z3_nt", split="test",
                 task_prompt="Write your complete solution to: /tmp/ws1/benchmark/solution.ail\nNON_TRAIN_VE\n"),
            dict(ep_base, benchmark=f"{self.held_core}_v2",
                 task_prompt="Write your complete solution to: /tmp/ws1/benchmark/solution.ail\nVE_H1\n"),
            dict(ep_base, benchmark="z3_h2", group=f"verify:{self.held_core}",
                 task_prompt="Write your complete solution to: /tmp/ws1/benchmark/solution.ail\nVE_H2\n"),
            dict(ep_base, benchmark="z3_h3", group=f"bench:{self.held_ret}_v2",
                 task_prompt="Write your complete solution to: /tmp/ws1/benchmark/solution.ail\nVE_H3\n"),
            dict(ep_base, benchmark="z3_h4", path=f"/ws/{self.held_core}/solution.ail",
                 task_prompt="Write your complete solution to: /tmp/ws1/benchmark/solution.ail\nVE_H4\n"),
        ])
        return vs_p, ve_p

    def test_verify_slice_in_g2_and_excluded_in_g1(self):
        fx = self._fixtures()
        fake_ft = os.path.join(self.d, "fake_ft")
        vs_p, ve_p = self._write_verify_fixtures(os.path.join(fake_ft, "data-p7"))
        with mock.patch.object(build_mix7, "FT", fake_ft):
            for mode, src in (("g1", "default"), ("g2", "empty"), ("g2", "explicit"), ("g2", "default")):
                out = os.path.join(self.d, f"out_{mode}_{src}")
                argv = ["--mode", mode, "--prompts", self.prompts, "--out", out, "--desc", fx["desc"],
                        "--eval", fx["eval"], "--reference", fx["reference"], "--distilled", fx["distilled"],
                        "--format", fx["fmt"], "--max-tokens", "100"]
                if src == "explicit":
                    argv += ["--verify-episodes", ve_p, "--verify-single", vs_p]
                elif src == "empty":
                    argv += ["--verify-episodes", "", "--verify-single", ""]
                with contextlib.redirect_stdout(io.StringIO()):
                    build_mix7.main(argv, check_fn=lambda c: ("BAD_CODE" not in c, ""),
                                    token_proc=lambda _it: ([1, 2, 3], [0, 1, 1]))
                rep = _read_json(os.path.join(out, "mix_report.json"))
                self.assertEqual(rep["group_overlap"], 0)
                combined = _read_text(os.path.join(out, "train.jsonl")) + _read_text(os.path.join(out, "valid.jsonl"))
                for forbidden in (self.held_core, self.held_ret, "BAD_CODE", "NON_TRAIN_VS", "NON_TRAIN_VE"):
                    self.assertNotIn(forbidden, combined)
                if mode == "g1" or src == "empty":
                    self.assertNotIn("verify-single", rep["kinds"])
                    self.assertNotIn("verify-episode", rep["kinds"])
                else:
                    self.assertEqual(rep["kinds"].get("verify-single"), 2)
                    self.assertEqual(rep["kinds"].get("verify-episode"), 2)
                    rows = [json.loads(l) for l in combined.splitlines() if l.strip()]
                    vs_rows = [r for r in rows if "Verify single ok" in r["messages"][0]["content"]]
                    self.assertEqual(len(vs_rows), 2)
                    for r in vs_rows:
                        self.assertTrue(r["messages"][0]["content"].startswith("## Compact"))
                        # Field Note 30: every single-turn item now carries a concise structural plan
                        # so train2.py renders 100% of items under enable_thinking=True with <channel|> in mask=1
                        self.assertTrue((r["messages"][-1].get("reasoning") or "").strip())
                        self.assertIn("v/ok", r["messages"][-1]["reasoning"])
                    ve_rows = [r for r in rows if "tools" in r and any("VE_OK_" in (m.get("content") or "") for m in r["messages"])]
                    self.assertEqual(len(ve_rows), 2)
                    self.assertEqual(rep["samples"].get("verify_single_fails_check"), 1)
                    self.assertEqual(rep["samples"].get("verify_single_heldout_excluded"), 4)
                    self.assertEqual(rep["samples"].get("verify_episodes_heldout_excluded"), 4)


class TestRound7Runner(unittest.TestCase):
    def _run_with_gate(self, rc_code):
        with tempfile.TemporaryDirectory() as td:
            p7 = os.path.join(td, "pilot7")
            gate = os.path.join(td, "gate.sh")
            _write_text(gate, f"#!/bin/bash\necho 'gate rc={rc_code}'\nexit {rc_code}\n")
            os.chmod(gate, stat.S_IRWXU)
            env = dict(os.environ, DRY_RUN="1", P7=p7, GATE6_CMD=gate)
            r = subprocess.run(["/bin/bash", os.path.join(HERE, "round7_run.sh")], env=env, capture_output=True, text=True)
            log = _read_text(os.path.join(p7, "run.log"))
            states = set(os.listdir(os.path.join(p7, "state")))
            return r.returncode, r.stdout + r.stderr + log, states

    # TST-FT7-04
    def test_gate6_failure_halts_before_g2(self):
        rc, combined, states = self._run_with_gate(1)
        self.assertNotEqual(rc, 0)
        self.assertIn("CHAIN STOPPED: g1 failed gate6", combined)
        self.assertNotIn("mix_g2.done", states)
        self.assertNotIn("train_g2.done", states)

    def test_gate6_rerun_band_retries_once_then_halts(self):
        rc, combined, states = self._run_with_gate(2)
        self.assertNotEqual(rc, 0)
        self.assertIn("gate_g1_rerun.done", states)
        self.assertIn("CHAIN STOPPED: g1 failed gate6 after rerun", combined)
        self.assertNotIn("mix_g2.done", states)

    def test_gate6_pass_continues_to_g2(self):
        rc, _, states = self._run_with_gate(0)
        self.assertEqual(rc, 0)
        self.assertIn("gate_g1.done", states)
        self.assertIn("agent_g2.done", states)


if __name__ == "__main__":
    unittest.main()
