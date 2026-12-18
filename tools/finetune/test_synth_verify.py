#!/usr/bin/env python3
"""TDD tests for tools/finetune/synth_verify.py (Round 7 g2 self-verification).

Stdlib only: runs under `python3 -I tools/finetune/test_synth_verify.py`.
"""
import json
import os
import random
import sys
import unittest

HERE = os.path.dirname(os.path.abspath(__file__))
if HERE not in sys.path:
    sys.path.insert(0, HERE)

import build_mix2  # noqa: E402
import synth_verify  # noqa: E402
import thoughts  # noqa: E402

CLAMP_TASK = {
    "id": "z3_clamp_test",
    "group": "verify:z3_clamp_test",
    "description": "Clamp integers to positive values.",
    "task_prompt": "Write `clampPos(x: int) -> int` returning 1 for x <= 0 else x, and print clampPos(0) and clampPos(7).",
    "caps": ["IO"],
    "expected_stdout": "1\n7\n",
    "buggy_code": (
        "module benchmark/solution\n\n"
        "export pure func clampPos(x: int) -> int\n"
        "  requires { x >= -100 }\n"
        "  ensures { result > 0 }\n"
        "  tests [(-5, 1), (0, 1), (7, 7)]\n"
        "{\n"
        "  if x < 0 then 1 else x\n"
        "}\n\n"
        "export func main() -> () ! {IO} {\n"
        "  println(show(clampPos(0)));\n"
        "  println(show(clampPos(7)))\n"
        "}\n"
    ),
    "fixed_code": (
        "module benchmark/solution\n\n"
        "export pure func clampPos(x: int) -> int\n"
        "  requires { x >= -100 }\n"
        "  ensures { result > 0 }\n"
        "  tests [(-5, 1), (0, 1), (7, 7)]\n"
        "{\n"
        "  if x <= 0 then 1 else x\n"
        "}\n\n"
        "export func main() -> () ! {IO} {\n"
        "  println(show(clampPos(0)));\n"
        "  println(show(clampPos(7)))\n"
        "}\n"
    ),
    "edit_old": "  if x < 0 then 1 else x",
    "edit_new": "  if x <= 0 then 1 else x",
}

INLINE_TASK = {
    "id": "inline_pipeline_test",
    "group": "verify:inline_pipeline_test",
    "description": "Multi-helper pipeline with inline tests.",
    "task_prompt": "Implement `stepTax(x: int) -> int` and `netTotal(base: int, x: int) -> int` with inline tests.",
    "caps": ["IO"],
    "expected_stdout": "115\n",
    "buggy_code": (
        "module benchmark/solution\n\n"
        "pure func stepTax(x: int) -> int\n"
        "  tests [(0, 0), (10, 15), (20, 30)]\n"
        "{\n"
        "  if x <= 0 then 0 else x + x / 3\n"
        "}\n\n"
        "pure func netTotal(base: int, x: int) -> int\n"
        "  tests [((100, 10), 115), ((50, 0), 50)]\n"
        "{\n"
        "  base + stepTax(x)\n"
        "}\n\n"
        "export func main() -> () ! {IO} {\n"
        "  println(show(netTotal(100, 10)))\n"
        "}\n"
    ),
    "fixed_code": (
        "module benchmark/solution\n\n"
        "pure func stepTax(x: int) -> int\n"
        "  tests [(0, 0), (10, 15), (20, 30)]\n"
        "{\n"
        "  if x <= 0 then 0 else x + x / 2\n"
        "}\n\n"
        "pure func netTotal(base: int, x: int) -> int\n"
        "  tests [((100, 10), 115), ((50, 0), 50)]\n"
        "{\n"
        "  base + stepTax(x)\n"
        "}\n\n"
        "export func main() -> () ! {IO} {\n"
        "  println(show(netTotal(100, 10)))\n"
        "}\n"
    ),
    "edit_old": "  if x <= 0 then 0 else x + x / 3",
    "edit_new": "  if x <= 0 then 0 else x + x / 2",
}

LEAN_HEAD = "LeanSystemPrompt"
LEAN_TAIL = "\nShell limits."
LEAN_TOOLS = [{"type": "function", "function": {"name": n, "parameters": {}}} for n in ("read", "bash", "edit", "write")]


class TestSynthVerify(unittest.TestCase):
    @classmethod
    def setUpClass(cls):
        cls.tc = synth_verify.VerifyToolchain()

    @classmethod
    def tearDownClass(cls):
        cls.tc.close()

    def test_heldout_safety_rejects_core_stretch_retired_and_versions(self):
        held = synth_verify.load_heldout_set()
        with open(os.path.join(HERE, "heldout.json"), encoding="utf-8") as f:
            hj = json.load(f)
        bad_ids = [
            hj["core"][0],
            hj["stretch"][0],
            hj["retired_excluded"][0],
            f"{hj['core'][0]}_v2",
            f"{hj['stretch'][0]}_v3",
            f"examples/{hj['core'][0]}.ail",
            f"/tmp/ws/{hj['stretch'][0]}_v2/benchmark/solution.ail",
        ]
        for item in bad_ids:
            self.assertTrue(synth_verify.is_heldout(item, held), item)
            with self.assertRaises(ValueError):
                synth_verify.check_not_heldout(item, held)
        for ok in ("adt_option", "contract_leap_year", "verify:z3_clamp_01", "examples/runnable/contracts/basic.ail"):
            self.assertFalse(synth_verify.is_heldout(ok, held), ok)

    def test_z3_counterexample_episode_and_render_weight_zero(self):
        rnd = random.Random(42)
        ws_path = "/tmp/fake_ws/z3_clamp_test"
        ep = synth_verify.build_z3_repair_episode(self.tc, rnd, CLAMP_TASK, ws_path)
        self.assertEqual(ep["kind"], "z3-repair")
        self.assertEqual(ep["split"], "train")
        steps = ep["steps"]

        write_idx = next(i for i, s in enumerate(steps) if s["call"]["name"] == "write")
        self.assertTrue(steps[write_idx].get("no_loss"), "buggy write must carry no_loss=True")

        aicheck_fail_idx = next(
            i for i, s in enumerate(steps)
            if s["call"]["name"] == "bash" and "ailang ai-check" in s["call"]["args"]["command"]
            and "Command exited with code 1" in s["result"]
        )
        fail_json = json.loads(steps[aicheck_fail_idx]["result"].split("\n\nCommand exited")[0])
        self.assertTrue(fail_json["check"]["passed"])
        self.assertEqual(fail_json["verify"]["outcome"], "counterexample")

        edit_idx = next(i for i, s in enumerate(steps) if s["call"]["name"] == "edit")
        self.assertGreater(edit_idx, aicheck_fail_idx)
        self.assertIn("clampPos", steps[edit_idx]["thought"])
        self.assertIn("0", steps[edit_idx]["thought"])
        self.assertIn("$p_x", steps[edit_idx]["thought"])

        aicheck_ok_idx = next(
            i for i, s in enumerate(steps)
            if i > edit_idx and s["call"]["name"] == "bash"
            and "ailang ai-check" in s["call"]["args"]["command"]
            and "Command exited with code" not in s["result"]
        )
        ok_json = json.loads(steps[aicheck_ok_idx]["result"])
        self.assertEqual(ok_json["verify"]["outcome"], "verified")

        run_idx = next(
            i for i, s in enumerate(steps)
            if i > edit_idx and s["call"]["name"] == "bash" and "ailang run" in s["call"]["args"]["command"]
        )
        self.assertNotIn("Command exited with code", steps[run_idx]["result"])
        self.assertIn("1\n7", steps[run_idx]["result"])

        rendered = build_mix2.render(ep, LEAN_HEAD, LEAN_TAIL, LEAN_TOOLS, "Prefix\n\n")
        self.assertIsNotNone(rendered)
        asst_msgs = [m for m in rendered["messages"] if m["role"] == "assistant"]
        self.assertEqual(asst_msgs[write_idx].get("weight"), 0)
        self.assertIsNone(asst_msgs[edit_idx].get("weight"))
        self.assertIsNone(asst_msgs[-1].get("weight"))
        for bad in thoughts.DONE:
            self.assertNotIn(bad, ep["final_thought"])

        self.assertTrue(synth_verify.replay_episode(ep, self.tc))

    def test_inline_test_episode_and_replay(self):
        rnd = random.Random(7)
        ws_path = "/tmp/fake_ws/inline_pipeline_test"
        ep = synth_verify.build_inline_test_episode(self.tc, rnd, INLINE_TASK, ws_path)
        self.assertEqual(ep["kind"], "inline-test-repair")
        steps = ep["steps"]

        write_idx = next(i for i, s in enumerate(steps) if s["call"]["name"] == "write")
        self.assertTrue(steps[write_idx].get("no_loss"))

        fail_idx = next(
            i for i, s in enumerate(steps)
            if s["call"]["name"] == "bash" and "ailang test" in s["call"]["args"]["command"]
            and "Command exited with code 1" in s["result"]
        )
        self.assertIn("✗", steps[fail_idx]["result"])
        self.assertIn("expected", steps[fail_idx]["result"])

        edit_idx = next(i for i, s in enumerate(steps) if s["call"]["name"] == "edit")
        self.assertIn("stepTax", steps[edit_idx]["thought"])

        pass_idx = next(
            i for i, s in enumerate(steps)
            if i > edit_idx and s["call"]["name"] == "bash"
            and "ailang test" in s["call"]["args"]["command"]
            and "Command exited with code" not in s["result"]
        )
        self.assertIn("All tests passed!", steps[pass_idx]["result"])

        run_idx = next(
            i for i, s in enumerate(steps)
            if i > edit_idx and s["call"]["name"] == "bash" and "ailang run" in s["call"]["args"]["command"]
        )
        self.assertIn("115", steps[run_idx]["result"])

        rendered = build_mix2.render(ep, LEAN_HEAD, LEAN_TAIL, LEAN_TOOLS, "Prefix\n\n")
        self.assertIsNotNone(rendered)
        self.assertTrue(synth_verify.replay_episode(ep, self.tc))

        tampered = json.loads(json.dumps(ep))
        tampered["steps"][fail_idx]["result"] = tampered["steps"][fail_idx]["result"].replace("code 1", "code 0")
        self.assertFalse(synth_verify.replay_episode(tampered, self.tc))


if __name__ == "__main__":
    unittest.main()
