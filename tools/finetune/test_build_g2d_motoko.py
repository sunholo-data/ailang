#!/usr/bin/env python3
"""Unit tests for tools/finetune/build_g2d_motoko_mix.py."""
import json
import os
import random
import sys
import unittest

HERE = os.path.dirname(os.path.abspath(__file__))
if HERE not in sys.path:
    sys.path.insert(0, HERE)

import build_g2d_motoko_mix as g2d  # noqa: E402
import distill_gemma4  # noqa: E402


class TestBuildG2dMotokoMix(unittest.TestCase):
    def setUp(self):
        self.task = {
            "id": "fizzbuzz",
            "caps": ["IO"],
            "expected": "1\n2\nFizz\n",
            "task_prompt": (
                "Write your complete solution to: /__WS__/benchmark/solution.ail\n"
                "Expected output:\n1\n2\nFizz\n\n## Constraints\nRun your solution with: ailang run"
            ),
        }
        self.pass_row = {
            "benchmark": "fizzbuzz",
            "status": "pass",
            "reasoning": "Write clean fizzbuzz printing 3 lines.",
            "code": (
                "module benchmark/solution\n"
                "export func main() -> () ! {IO} {\n"
                "  println(\"1\");\n"
                "  println(\"2\");\n"
                "  println(\"Fizz\")\n"
                "}\n"
            ),
            "check_result": "OK",
            "run_result": "1\n2\nFizz\n",
            "stdout": "1\n2\nFizz\n",
        }
        self.fail_row = {
            "benchmark": "fizzbuzz",
            "status": "compile_error",
            "reasoning": "Draft fizzbuzz.",
            "code": "module benchmark/solution\nlet x = 1\nlet x = 1\nfunc main() = 1 +\n",
            "check_result": "PAR_NO_PREFIX_PARSE at benchmark/solution.ail:4:19: unexpected EOF\n\nCommand exited with code 1",
            "run_result": "",
            "stdout": "",
            "run_rc": 1,
        }

    def test_motoko_3step_fast_solve_wire_fidelity(self):
        rnd = random.Random(17)
        item = g2d.build_motoko_solve_episode(rnd, self.task, self.pass_row, "COMPACT_PROMPT", fast_3step=True)
        msgs = item["messages"]
        self.assertEqual(msgs[0]["role"], "system")
        self.assertTrue(msgs[0]["content"].startswith("## Motoko Agent Execution Rules\n"))
        self.assertIn("COMPACT_PROMPT", msgs[0]["content"])
        self.assertNotIn("COMPACT_PROMPT", msgs[1]["content"])

        tool_names = [t["function"]["name"] for t in item["tools"]]
        self.assertEqual(
            tool_names,
            ["ReadFile", "WriteFile", "EditFile", "BashExec", "RunTests", "Search", "MotokoRuntimeStatus"],
        )

        asst = [m for m in msgs if m["role"] == "assistant"]
        # 3-step fast solve = WriteFile -> BashExec -> Final reply (3 assistant turns total, zero redundant check)
        self.assertEqual(len(asst), 3)
        for m in asst:
            self.assertTrue((m.get("reasoning") or "").strip())

        self.assertEqual(asst[0]["tool_calls"][0]["function"]["name"], "WriteFile")
        self.assertEqual(asst[1]["tool_calls"][0]["function"]["name"], "BashExec")
        bash_args = asst[1]["tool_calls"][0]["function"]["arguments"]
        self.assertEqual(bash_args["cmd"], "ailang")
        self.assertEqual(bash_args["args"], ["run", "--caps", "IO", "--entry", "main", "benchmark/solution.ail"])

        tool_msgs = [m for m in msgs if m["role"] == "tool"]
        self.assertIn("ailang check: OK - file type-checks.", tool_msgs[0]["content"])
        bash_payload = json.loads(tool_msgs[1]["content"])
        self.assertEqual(bash_payload["tool"], "BashExec")
        self.assertEqual(bash_payload["exit_code"], 0)
        self.assertEqual(bash_payload["stdout"], "1\n2\nFizz\n")

    def test_motoko_inline_repair_and_editfile_recovery_weights(self):
        rnd = random.Random(19)
        item = g2d.build_motoko_repair_episode(
            rnd, self.task, self.fail_row, self.pass_row, "COMPACT_PROMPT", with_failed_edit="nonunique"
        )
        asst = [m for m in item["messages"] if m["role"] == "assistant"]
        for m in asst:
            self.assertTrue((m.get("reasoning") or "").strip())

        zero_calls = [
            m["tool_calls"][0]["function"]["name"]
            for m in asst
            if m.get("weight") == 0 and m.get("tool_calls")
        ]
        self.assertEqual(zero_calls, ["WriteFile", "EditFile"])

        trained_calls = [
            m["tool_calls"][0]["function"]["name"]
            for m in asst
            if m.get("weight") != 0 and m.get("tool_calls")
        ]
        self.assertEqual(trained_calls, ["WriteFile", "BashExec"])

        tool_msgs = [m for m in item["messages"] if m["role"] == "tool"]
        self.assertIn("ailang check: FAILED - fix these errors before continuing:", tool_msgs[0]["content"])
        self.assertIn("EditFile: `old` matched 2 places", tool_msgs[1]["content"])

    def test_shared_ailang_only_lane_wire_fidelity(self):
        rnd = random.Random(23)
        item = g2d.build_ailang_only_lane_episode(
            rnd, self.task, self.pass_row, "COMPACT_PROMPT", fail_row=self.fail_row
        )
        msgs = item["messages"]
        self.assertIn("## Execution lane: ailang_only", msgs[0]["content"])
        # Static root "." for KV prefix cache reuse across tasks
        self.assertIn("FS SANDBOX ROOT .", msgs[0]["content"])

        asst = [m for m in msgs if m["role"] == "assistant"]
        zero_calls = [
            m["tool_calls"][0]["function"]["name"]
            for m in asst
            if m.get("weight") == 0 and m.get("tool_calls")
        ]
        self.assertEqual(zero_calls, ["ailang_write"])
        trained_calls = [
            m["tool_calls"][0]["function"]["name"]
            for m in asst
            if m.get("weight") != 0 and m.get("tool_calls")
        ]
        self.assertEqual(trained_calls, ["ailang_check", "ailang_write", "ailang_check", "ailang_run"])

    def test_heldout_guard_blocks_all_25_heldout_ids_and_versions(self):
        with open(os.path.join(HERE, "heldout.json"), encoding="utf-8") as f:
            h = json.load(f)
        held = set(h["core"] + h["stretch"] + h.get("retired_excluded", []))
        self.assertEqual(len(held), 25)
        for hid in held:
            self.assertTrue(distill_gemma4.is_heldout_id(hid, held))
            self.assertTrue(distill_gemma4.is_heldout_id(f"{hid}_v3", held))


if __name__ == "__main__":
    unittest.main()
