#!/usr/bin/env python3
"""Unit tests for tools/finetune/preflight_gate.py covering every failure mode."""
from __future__ import annotations

import json
import os
import sys
import tempfile
import unittest

HERE = os.path.dirname(os.path.abspath(__file__))
if HERE not in sys.path:
    sys.path.insert(0, HERE)

import preflight_gate as pg  # noqa: E402

TOOLS = [
    {
        "type": "function",
        "function": {
            "name": "WriteFile",
            "parameters": {"type": "object", "properties": {"path": {"type": "string"}, "content": {"type": "string"}}, "required": ["path", "content"]},
        },
    },
    {
        "type": "function",
        "function": {
            "name": "BashExec",
            "parameters": {"type": "object", "properties": {"cmd": {"type": "string"}}, "required": ["cmd"]},
        },
    },
]


def _make_clean_episode(idx: int, group: str) -> dict:
    return {
        "id": f"ep_{idx}",
        "bucket": "qwen4_distilled_motoko",
        "family_group": group,
        "source_path": f"distill_qwen4.jsonl:train_task_{idx}",
        "teacher_model": "Qwen/Qwen4-35B-A3B",
        "tools": TOOLS,
        "messages": [
            {"role": "system", "content": "Compact prompt"},
            {"role": "user", "content": f"Solve training task {idx}"},
            {
                "role": "assistant",
                "reasoning_content": f"Task {idx} requires parsing integers and summing them recursively with pure list helpers.",
                "content": "",
                "tool_calls": [
                    {
                        "id": f"c1_{idx}",
                        "type": "function",
                        "function": {"name": "WriteFile", "arguments": json.dumps({"path": "solution.ail", "content": f"module m{idx}\nexport pure func f(x: int) -> int = x + {idx}\n"})},
                    }
                ],
                "weight": 1,
            },
            {"role": "tool", "tool_call_id": f"c1_{idx}", "name": "WriteFile", "content": "Wrote solution.ail\nailang check: OK"},
            {
                "role": "assistant",
                "reasoning_content": f"Typecheck succeeded for task {idx}; now execute `ailang test` via BashExec to verify runtime behavior.",
                "content": "",
                "tool_calls": [
                    {
                        "id": f"c2_{idx}",
                        "type": "function",
                        "function": {"name": "BashExec", "arguments": json.dumps({"cmd": "ailang test solution.ail"})},
                    }
                ],
                "weight": 1,
            },
            {"role": "tool", "tool_call_id": f"c2_{idx}", "name": "BashExec", "content": '{"exit_code": 0, "stdout": "1 passed"}'},
            {
                "role": "assistant",
                "reasoning_content": f"Runtime test passed for task {idx}; report completion concisely.",
                "content": "Verified `solution.ail`.",
                "tool_calls": [],
                "weight": 1,
            },
        ],
    }


def _write_controls(td: str, n: int = 4) -> tuple[str, str]:
    c_dir = os.path.join(td, "ctrl_compact")
    f_dir = os.path.join(td, "ctrl_full")
    os.makedirs(c_dir, exist_ok=True)
    os.makedirs(f_dir, exist_ok=True)
    for i in range(n):
        with open(os.path.join(c_dir, f"b{i}.json"), "w", encoding="utf-8") as fh:
            json.dump({"id": f"b{i}", "model": "motoko-qwen4-35b-a3b-base", "prompt_version": "ft-compact-v1", "stdout_ok": i % 2 == 0}, fh)
        with open(os.path.join(f_dir, f"b{i}.json"), "w", encoding="utf-8") as fh:
            json.dump({"id": f"b{i}", "model": "motoko-qwen4-35b-a3b-base", "prompt_version": "v0.16.21", "stdout_ok": True}, fh)
    return c_dir, f_dir


class TestPreflightGate(unittest.TestCase):
    def test_clean_dataset_passes_and_writes_receipt(self) -> None:
        with tempfile.TemporaryDirectory() as td:
            ds = os.path.join(td, "ds")
            os.makedirs(ds)
            with open(os.path.join(ds, "train.jsonl"), "w", encoding="utf-8") as fh:
                for i in range(6):
                    fh.write(json.dumps(_make_clean_episode(i, f"grp_train_{i}")) + "\n")
            with open(os.path.join(ds, "valid.jsonl"), "w", encoding="utf-8") as fh:
                for i in range(100, 102):
                    fh.write(json.dumps(_make_clean_episode(i, f"grp_valid_{i}")) + "\n")
            c_dir, f_dir = _write_controls(td, n=4)

            rep = pg.run_all_gates(
                dataset_dir=ds,
                base_family="qwen4",
                control_compact_dir=c_dir,
                control_full_dir=f_dir,
                min_control_benchmarks=4,
                lr=2.0e-5,
                epochs=1.0,
            )
            self.assertTrue(rep["overall_pass"], rep)
            rec = pg.verify_existing_receipt(ds)
            self.assertTrue(rec["overall_pass"])

            # Mutating train.jsonl invalidates receipt SHA-256
            with open(os.path.join(ds, "train.jsonl"), "a", encoding="utf-8") as fh:
                fh.write("\n")
            with self.assertRaises(ValueError):
                pg.verify_existing_receipt(ds)

    def test_catches_all_v2_1_mistakes(self) -> None:
        ep = _make_clean_episode(1, "grp_overlap")
        # Inject off-family Gemma-4 / Pilot-5 source (G3)
        ep["source_path"] = "reasoned_repairs.jsonl:foo"
        # Inject boilerplate thought (G4)
        ep["messages"][2]["reasoning_content"] = "Call WriteFile to inspect or verify the AILANG solution."
        # Inject leaked machine path (G6)
        ep["messages"][4]["tool_calls"][0]["function"]["arguments"] = json.dumps(
            {"cmd": "cd /home/kim_lutz/workspace/benchmarks && ailang check x.ail"}
        )
        # Remove runtime verification so episode stops after WriteFile (G5)
        ep["messages"] = ep["messages"][:4] + [ep["messages"][-1]]

        g1 = pg.check_g1_control_zero(None, None, "qwen4", min_benchmarks=12)
        self.assertFalse(g1["pass"])

        g3 = pg.check_g3_teacher_parity([ep], "qwen4")
        self.assertFalse(g3["pass"])
        self.assertEqual(g3["off_family_row_count"], 1)

        g4 = pg.check_g4_thoughts([ep])
        self.assertFalse(g4["pass"])
        self.assertGreater(g4["boilerplate_turn_count"], 0)

        g5 = pg.check_g5_no_premature_check_ok_stop([ep])
        self.assertFalse(g5["pass"])
        self.assertEqual(g5["premature_stop_count"], 1)

        g6 = pg.check_g6_schema_and_paths([_make_clean_episode(2, "g2") | {"messages": [{"role": "user", "content": "check /home/kim_lutz/foo.ail"}]}])
        self.assertFalse(g6["pass"])
        self.assertEqual(g6["leaked_path_row_count"], 1)

        g7 = pg.check_g7_hyperparams(lr=8.0e-5, epochs=2.0, lora_rank=32, lora_alpha=64)
        self.assertFalse(g7["pass"])


if __name__ == "__main__":
    unittest.main()
