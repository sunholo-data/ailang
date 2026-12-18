#!/usr/bin/env python3
"""Unit tests for tools/finetune/build_g2c_onpolicy.py."""
import json
import os
import random
import sys
import tempfile
import unittest

HERE = os.path.dirname(os.path.abspath(__file__))
if HERE not in sys.path:
    sys.path.insert(0, HERE)

import build_g2c_onpolicy as g2c  # noqa: E402
import build_mix2  # noqa: E402
import synth_compare  # noqa: E402


class TestBuildG2cOnPolicy(unittest.TestCase):
    def test_failed_edit_messages_match_pi_verbatim(self):
        rnd = random.Random(7)
        broken = "module benchmark/solution\nlet a = 1\nlet a = 1\nfunc main() -> () ! {IO} { println(\"bad\") }\n"
        fixed = "module benchmark/solution\nfunc main() -> () ! {IO} { println(\"ok\") }\n"

        c_noop, r_noop, _ = g2c.synthesize_failed_edit_call(rnd, "benchmark/solution.ail", broken, fixed, "noop")
        self.assertEqual(c_noop["name"], "edit")
        ed0 = c_noop["args"]["edits"][0]
        self.assertEqual(ed0["oldText"], ed0["newText"])
        self.assertTrue(r_noop.startswith("No changes made to benchmark/solution.ail. The replacement produced identical content."))

        c_nf, r_nf, _ = g2c.synthesize_failed_edit_call(rnd, "benchmark/solution.ail", broken, fixed, "notfound")
        self.assertNotIn(c_nf["args"]["edits"][0]["oldText"], broken)
        self.assertEqual(
            r_nf,
            "Could not find the exact text in benchmark/solution.ail. The old text must match exactly including all whitespace and newlines.",
        )

        c_nu, r_nu, _ = g2c.synthesize_failed_edit_call(rnd, "benchmark/solution.ail", broken, fixed, "nonunique")
        self.assertGreaterEqual(broken.count(c_nu["args"]["edits"][0]["oldText"]), 2)
        self.assertIn("Found 2 occurrences of the text in benchmark/solution.ail.", r_nu)

    def test_repair_and_edit_recovery_masking_weights(self):
        rnd = random.Random(11)
        task = {
            "id": "fizzbuzz",
            "caps": ["IO"],
            "expected": "1\n2\nFizz\n",
            "task_prompt": "Write your complete solution to: /__WS__/benchmark/solution.ail\nExpected output:\n1\n2\nFizz\n\n## Constraints\nRun your solution with: ailang run",
        }
        fail_row = {
            "benchmark": "fizzbuzz",
            "status": "compile_error",
            "reasoning": "Try writing fizzbuzz.",
            "code": "module benchmark/solution\nfunc main() = 1 +\n",
            "check_result": "PAR_NO_PREFIX_PARSE at benchmark/solution.ail:2:19: unexpected EOF\n\nCommand exited with code 1",
            "run_result": "",
            "stdout": "",
        }
        pass_row = {
            "benchmark": "fizzbuzz",
            "status": "pass",
            "reasoning": "Write clean fizzbuzz printing 3 lines.",
            "code": "module benchmark/solution\nfunc main() -> () ! {IO} {\n  println(\"1\");\n  println(\"2\");\n  println(\"Fizz\")\n}\n",
            "check_result": "OK",
            "run_result": "1\n2\nFizz\n",
            "stdout": "1\n2\nFizz\n",
        }

        ep = g2c.build_repair_episode(rnd, task, fail_row, pass_row, with_failed_edit="noop")
        self.assertEqual(ep["kind"], "onpolicy-edit-recovery-noop")
        head = "You are a coding agent."
        tail = "\nShell limits apply."
        tools = [{"type": "function", "function": {"name": "write"}}]
        rendered = build_mix2.render(ep, head, tail, tools, synth_compare.agent_prefix("Compact prompt"))
        self.assertIsNotNone(rendered)

        asst_turns = [m for m in rendered["messages"] if m["role"] == "assistant"]
        # Every assistant turn has non-empty reasoning (required by train2.py enable_thinking=True)
        for m in asst_turns:
            self.assertTrue((m.get("reasoning") or "").strip())

        # Mistakes (bad initial write + failed noop edit) MUST carry weight=0; recovery write + run + done carry loss
        zero_weight_calls = [
            m["tool_calls"][0]["function"]["name"]
            for m in asst_turns
            if m.get("weight") == 0 and m.get("tool_calls")
        ]
        self.assertEqual(zero_weight_calls, ["write", "edit"])

        trained_calls = [
            m["tool_calls"][0]["function"]["name"]
            for m in asst_turns
            if m.get("weight") != 0 and m.get("tool_calls")
        ]
        self.assertNotIn("edit", trained_calls)
        self.assertIn("write", trained_calls)
        self.assertEqual(trained_calls[-1], "bash")

    def test_harvest_rejects_heldout_benchmark(self):
        with tempfile.TemporaryDirectory() as td:
            out_p = os.path.join(td, "rollouts.jsonl")
            with self.assertRaises(ValueError):
                g2c.run_harvest(
                    bids=["api_call_json"],
                    tasks={"api_call_json": {"caps": ["IO"], "expected": "ok\n"}},
                    task_descs={"api_call_json": "heldout task"},
                    compact_prompt="prompt",
                    out_path=out_p,
                    held={"api_call_json"},
                    ask_fn=lambda _: {"reasoning": "a " * 20, "content": "module benchmark/solution"},
                    eval_fn=lambda c, caps, e: {"status": "pass", "stdout": "ok\n", "run_result": "ok\n", "check_result": "ok", "check_rc": 0, "run_rc": 0},
                    model="gemma4-12b-ailang-p5g2b",
                    trials=1,
                )


if __name__ == "__main__":
    unittest.main()
