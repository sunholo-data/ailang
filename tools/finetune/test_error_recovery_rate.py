#!/usr/bin/env python3
"""Unit tests for tools/finetune/error_recovery_rate.py (Symbiosis Clause 3)."""
import json
import os
import tempfile
import unittest

import error_recovery_rate as err


def _write_call(cid, path="benchmark/solution.ail", content="module benchmark/solution\n"):
    return {"id": cid, "name": "write", "args": {"path": path, "content": content}}


def _edit_call(cid, path="benchmark/solution.ail", old="a", new="b"):
    return {"id": cid, "name": "edit", "args": {"path": path, "edits": [{"oldText": old, "newText": new}]}}


def _verify_call(cid, cmd="ailang check benchmark/solution.ail"):
    return {"id": cid, "name": "bash", "args": {"command": cmd}}


class TestErrorRecoveryRate(unittest.TestCase):
    def test_all_14_prefixes_and_uncoded_fallback(self):
        samples = [
            ("TST001", "typecheck"),
            ("PAR022", "parser"),
            ("MOD010", "module"),
            ("EXT004", "elaborate"),
            ("BC001", "bytecode"),
            ("CTR004", "runtime"),
            ("LDR001", "loader"),
            ("IMP010", "import"),
            ("DSG003", "desugar"),
            ("TC001", "typecheck"),
            ("ELB004", "elaborate"),
            ("LNK001", "link"),
            ("EVA002", "eval"),
            ("RT001", "runtime"),
        ]
        self.assertEqual(len(samples), len(err.PREFIX_TO_PHASE))
        for code, expected_phase in samples:
            passed, codes, counts, uncoded_sig = err.extract_codes_from_output(
                f"Error [{code}]: synthetic diagnostic", is_error=True
            )
            self.assertFalse(passed)
            self.assertEqual(codes, [code])
            self.assertEqual(counts[code], 1)
            self.assertIsNone(uncoded_sig)
            self.assertEqual(err.phase_for_code(code), expected_phase)

        # UNCODED fallback (real fst/snd bare diagnostic shape)
        passed, codes, counts, sig = err.extract_codes_from_output(
            "Error: type error at /Users/alice/dev/benchmark/solution.ail:14:9: undefined variable: fst",
            is_error=False,  # exit 0 false-negative harness case
        )
        self.assertFalse(passed)
        self.assertEqual(codes, ["UNCODED"])
        self.assertEqual(counts["UNCODED"], 1)
        self.assertEqual(err.phase_for_code("UNCODED"), "fallback")
        self.assertIn("undefined variable: fst", sig)
        self.assertNotIn("/Users/alice", sig)
        self.assertIn("<file>:<loc>", sig)

        # Clean pass
        passed, codes, counts, sig = err.extract_codes_from_output("OK: typechecked 1 module", is_error=False)
        self.assertTrue(passed)
        self.assertEqual(codes, [])
        self.assertEqual(len(counts), 0)
        self.assertIsNone(sig)

    def test_deduplication_within_single_verification_turn(self):
        steps = [
            ("user", "solve task"),
            ("assistant", "", [_write_call("w1")]),
            ("tool", "w1", "ok", False),
            ("assistant", "", [_verify_call("v1")]),
            ("tool", "v1", "TC001 line 1\nTC001 line 2\nTC001 line 3", True),
            ("assistant", "", [_edit_call("e1")]),
            ("tool", "e1", "ok", False),
            ("assistant", "", [_verify_call("v2")]),
            ("tool", "v2", "OK", False),
        ]
        report = err.aggregate_sessions([("ailang-12b-v1.1.0", "s1", steps)], min_exposures=1)
        row = report["strata"]["ailang-12b-v1.1.0"]["eligible"][0]
        self.assertEqual(row["code"], "TC001")
        self.assertEqual(row["exposures"], 1)
        self.assertEqual(row["raw_occurrences"], 3)
        self.assertEqual(row["recovered_next"], 1)
        self.assertEqual(row["passed_next"], 1)
        self.assertEqual(row["recovered_episode"], 1)

    def test_failing_and_abandoned_episodes_no_survivorship_bias(self):
        # Episode 1 passes after 1 fix; Episode 2 gets stuck on PAR022 and abandons.
        ep1 = [
            ("user", "task 1"),
            ("assistant", "", [_write_call("w1"), _verify_call("v1")]),
            ("tool", "w1", "ok", False),
            ("tool", "v1", "PAR022: no for loops", True),
            ("assistant", "", [_edit_call("e1"), _verify_call("v2")]),
            ("tool", "e1", "ok", False),
            ("tool", "v2", "OK", False),
        ]
        ep2 = [
            ("user", "task 2"),
            ("assistant", "", [_write_call("w2"), _verify_call("v3")]),
            ("tool", "w2", "ok", False),
            ("tool", "v3", "PAR022: no while loops", True),
            # Model gives up with no subsequent edit+verify
        ]
        report = err.aggregate_sessions([("ailang-12b-v1.1.0", "s1", ep1 + ep2)], min_exposures=1)
        st = report["strata"]["ailang-12b-v1.1.0"]
        self.assertEqual(st["episodes"], 2)
        self.assertEqual(st["passing_episodes"], 1)
        self.assertEqual(st["failing_episodes"], 1)
        row = st["eligible"][0]
        self.assertEqual(row["code"], "PAR022")
        self.assertEqual(row["exposures"], 2)
        self.assertEqual(row["recovered_next"], 1)
        self.assertEqual(row["abandoned"], 1)
        self.assertAlmostEqual(row["next_attempt_recovery_rate"], 0.5)
        self.assertEqual(len(row["excerpts"]), 1)
        self.assertTrue(row["excerpts"][0]["abandoned"])

    def test_multi_code_partial_recovery_and_edit_requirement(self):
        # Verify 1 emits IMP010 + TC001.
        # Verify 2 re-runs without an edit (should be ignored as "next attempt" for verify 1).
        # Edit 1 + Verify 3 clears IMP010, keeps TC001 (so IMP010: recovered_next=1, passed_next=0;
        # TC001: recovered_next=0, passed_next=0).
        # Edit 2 + Verify 4 passes cleanly (so both have recovered_episode=1).
        steps = [
            ("user", "multi-code task"),
            ("assistant", "", [_write_call("w1"), _verify_call("v1")]),
            ("tool", "w1", "ok", False),
            ("tool", "v1", "IMP010: bad import\nTC001: type mismatch", True),
            # Re-verify without editing .ail
            ("assistant", "", [_verify_call("v1b")]),
            ("tool", "v1b", "IMP010: bad import\nTC001: type mismatch", True),
            # Edit + verify: IMP010 fixed, TC001 persists
            ("assistant", "", [_edit_call("e1"), _verify_call("v2")]),
            ("tool", "e1", "ok", False),
            ("tool", "v2", "TC001: type mismatch", True),
            # Edit + verify: full pass
            ("assistant", "", [_edit_call("e2"), _verify_call("v3")]),
            ("tool", "e2", "ok", False),
            ("tool", "v3", "OK", False),
        ]
        outcome = err.analyze_episode(steps, 0, len(steps), session_label="multi")
        # From v1 (first fail): IMP010 recovered_next=1, passed_next=0, recovered_episode=1;
        # TC001 recovered_next=0, passed_next=0, recovered_episode=1.
        v1_imp = outcome.exposures[0]
        v1_tc = outcome.exposures[1]
        self.assertEqual(v1_imp["code"], "IMP010")
        self.assertEqual(v1_imp["recovered_next"], 1)
        self.assertEqual(v1_imp["passed_next"], 0)
        self.assertEqual(v1_imp["recovered_episode"], 1)

        self.assertEqual(v1_tc["code"], "TC001")
        self.assertEqual(v1_tc["recovered_next"], 0)
        self.assertEqual(v1_tc["passed_next"], 0)
        self.assertEqual(v1_tc["recovered_episode"], 1)

    def test_wilson_ci_and_min_exposures_routing_cutoff(self):
        self.assertEqual(err.wilson_ci(0, 0), (0.0, 0.0))
        lo, hi = err.wilson_ci(5, 10)
        self.assertAlmostEqual(lo, 0.2366, places=3)
        self.assertAlmostEqual(hi, 0.7634, places=3)
        lo0, hi0 = err.wilson_ci(0, 5)
        self.assertEqual(lo0, 0.0)
        self.assertGreater(hi0, 0.4)
        self.assertLess(hi0, 0.5)

        # Build synthetic sessions:
        # PAR001: 0/1 (below min_exposures=5 -> appendix, must NOT enter top5)
        # TC001: 2/6 (33.3%, eligible -> rank 1)
        # IMP010: 5/5 (100%, eligible -> rank 2)
        sessions = []
        # 1 unrecovered PAR001
        sessions.append(("ailang-12b-v1.1.0", "par1", [
            ("user", "u"), ("assistant", "", [_verify_call("v")]), ("tool", "v", "PAR001", True)
        ]))
        # 6 exposures of TC001 (2 recovered, 4 unrecovered)
        for i in range(6):
            st = [("user", f"tc{i}"), ("assistant", "", [_verify_call("v1")]), ("tool", "v1", "TC001", True)]
            if i < 2:
                st += [("assistant", "", [_edit_call("e1"), _verify_call("v2")]),
                       ("tool", "e1", "ok", False), ("tool", "v2", "OK", False)]
            sessions.append(("ailang-12b-v1.1.0", f"tc{i}", st))
        # 5 exposures of IMP010 (all 5 recovered)
        for i in range(5):
            st = [
                ("user", f"imp{i}"),
                ("assistant", "", [_verify_call("v1")]),
                ("tool", "v1", "IMP010", True),
                ("assistant", "", [_edit_call("e1"), _verify_call("v2")]),
                ("tool", "e1", "ok", False),
                ("tool", "v2", "OK", False),
            ]
            sessions.append(("ailang-12b-v1.1.0", f"imp{i}", st))

        report = err.aggregate_sessions(sessions, min_exposures=5)
        st = report["strata"]["ailang-12b-v1.1.0"]
        self.assertEqual([r["code"] for r in st["eligible"]], ["TC001", "IMP010"])
        self.assertEqual(st["top5_lowest_recovery"], ["TC001", "IMP010"])
        self.assertEqual([r["code"] for r in st["appendix"]], ["PAR001"])

    def test_stratum_normalization_and_d_ft_23(self):
        self.assertEqual(err.normalize_stratum("gemma4-12b-ailang-p5g2d", ""), "ailang-12b-v1.1.0")
        self.assertEqual(err.normalize_stratum("gemma4-12b-ailang-p5g2c", ""), "ailang-12b-v1.0.0")
        self.assertEqual(err.normalize_stratum("claude-opus-4-6", ""), "claude-opus")
        self.assertNotIn("gemma", err.normalize_stratum("ollama/gemma4:12b", ""))

    def test_end_to_end_cli_across_all_sources(self):
        with tempfile.TemporaryDirectory() as td:
            # 1. Motoko JSONL fixture (non-benchmark chess session with g2d in path)
            motoko_dir = os.path.join(td, "mk-g2d", ".motoko", "logfile")
            os.makedirs(motoko_dir)
            motoko_path = os.path.join(motoko_dir, "session_chess_pkg_1234abcd.jsonl")
            with open(motoko_path, "w") as fh:
                fh.write(json.dumps({
                    "type": "native_tool_calls",
                    "tool_calls": [{"id": "c1", "tool": "ailang_check", "arguments": {"path": "pkg/board.ail"}}],
                }) + "\n")
                fh.write(json.dumps({
                    "type": "native_tool_results",
                    "results": [{"tool_call_id": "c1", "stderr": "MOD010: module path mismatch", "exit_code": 1}],
                }) + "\n")
                fh.write(json.dumps({
                    "type": "native_tool_calls",
                    "tool_calls": [
                        {"id": "c2", "tool": "ailang_edit", "arguments": {"path": "pkg/board.ail", "old_text": "a", "new_text": "b"}},
                        {"id": "c3", "tool": "ailang_check", "arguments": {"path": "pkg/board.ail"}},
                    ],
                }) + "\n")
                fh.write(json.dumps({
                    "type": "native_tool_results",
                    "results": [
                        {"tool_call_id": "c2", "stdout": "ok", "exit_code": 0},
                        {"tool_call_id": "c3", "stdout": "OK", "exit_code": 0},
                    ],
                }) + "\n")

            # 2. Claude Code JSONL fixture (claude-opus)
            claude_path = os.path.join(td, "claude_session.jsonl")
            with open(claude_path, "w") as fh:
                fh.write(json.dumps({"type": "user", "message": {"content": "Fix solution.ail"}}) + "\n")
                fh.write(json.dumps({
                    "type": "assistant",
                    "message": {
                        "model": "claude-opus-4-6",
                        "content": [{"type": "tool_use", "id": "u1", "name": "Bash", "input": {"command": "ailang check benchmark/solution.ail"}}],
                    },
                }) + "\n")
                fh.write(json.dumps({
                    "type": "user",
                    "message": {"content": [{"type": "tool_result", "tool_use_id": "u1", "content": "MOD010: mismatch", "is_error": True}]},
                }) + "\n")
                fh.write(json.dumps({
                    "type": "assistant",
                    "message": {
                        "model": "claude-opus-4-6",
                        "content": [
                            {"type": "tool_use", "id": "u2", "name": "Edit", "input": {"file_path": "/tmp/benchmark/solution.ail", "old_string": "x", "new_string": "y"}},
                            {"type": "tool_use", "id": "u3", "name": "Bash", "input": {"command": "ailang check benchmark/solution.ail"}},
                        ],
                    },
                }) + "\n")
                fh.write(json.dumps({
                    "type": "user",
                    "message": {"content": [
                        {"type": "tool_result", "tool_use_id": "u2", "content": "ok", "is_error": False},
                        {"type": "tool_result", "tool_use_id": "u3", "content": "OK", "is_error": False},
                    ]},
                }) + "\n")

            # 3. Eval-suite JSON with embedded pi transcript
            eval_dir = os.path.join(td, "eval_results")
            os.makedirs(eval_dir)
            pi_lines = "\n".join([
                json.dumps({"message": {"role": "user", "content": "Solve"}}),
                json.dumps({"message": {"role": "assistant", "content": [{"type": "toolCall", "id": "p1", "name": "ailang_check", "arguments": {"path": "benchmark/solution.ail"}}]}}),
                json.dumps({"message": {"role": "toolResult", "toolCallId": "p1", "content": [{"type": "text", "text": "ELB004: non-exhaustive pattern"}], "isError": True}}),
            ])
            with open(os.path.join(eval_dir, "task1.json"), "w") as fh:
                json.dump({"id": "task1", "model": "gemma4-12b-ailang-p5g2d", "agent_transcript": pi_lines}, fh)

            # 4. Chains JSON export
            chains_path = os.path.join(td, "chains.json")
            with open(chains_path, "w") as fh:
                json.dump({"chains": [{"id": "ch1", "model": "ailang-12b-v1.1.0", "transcript": pi_lines}]}, fh)

            out_md = os.path.join(td, "out.md")
            out_json = os.path.join(td, "out.json")
            rc = err.main([
                "--eval-dir", eval_dir,
                "--chains-json", chains_path,
                "--motoko-glob", os.path.join(td, "mk-*", ".motoko", "logfile", "*.jsonl"),
                "--claude-glob", claude_path,
                "--min-exposures", "1",
                "--out-md", out_md,
                "--out-json", out_json,
            ])
            self.assertEqual(rc, 0)
            with open(out_json) as fh:
                data = json.load(fh)
            self.assertIn("ailang-12b-v1.1.0", data["strata"])
            self.assertIn("claude-opus", data["strata"])
            # 12B has MOD010 (1/1) and ELB004 (0/2, from eval_dir + chains)
            codes_12b = {r["code"]: r for r in data["strata"]["ailang-12b-v1.1.0"]["eligible"]}
            self.assertEqual(codes_12b["MOD010"]["recovered_next"], 1)
            self.assertEqual(codes_12b["ELB004"]["exposures"], 2)
            self.assertEqual(codes_12b["ELB004"]["recovered_next"], 0)
            # Markdown includes Opus comparator column populated for MOD010
            with open(out_md) as fh:
                md = fh.read()
            self.assertIn("| Rank | Code | Phase | Exposures | Next-attempt recovery | 95% Wilson CI | Full-pass next | Episode recovery | Opus next-attempt |", md)
            self.assertIn("100.0% (1/1)", md)

    def test_codes_go_taxonomy_in_sync(self):
        repo_root = os.path.abspath(os.path.join(os.path.dirname(__file__), "..", ".."))
        codes_go = os.path.join(repo_root, "internal", "errors", "codes.go")
        with open(codes_go) as fh:
            src = fh.read()
        import re
        go_codes = set(re.findall(r'"([A-Z]{2,3}\d{3})"', src))
        self.assertGreater(len(go_codes), 50)
        for code in sorted(go_codes):
            self.assertTrue(err.CODE_RE.fullmatch(code), f"CODE_RE missed {code} from internal/errors/codes.go")
            self.assertNotEqual(err.phase_for_code(code), "unknown", f"PREFIX_TO_PHASE missed {code}")

    def test_pi_glob_ailang_verify_and_uncoded_subgroups(self):
        with tempfile.TemporaryDirectory() as td:
            pi_path = os.path.join(td, "pi_g2d_session.jsonl")
            with open(pi_path, "w") as fh:
                fh.write(json.dumps({"model": "gemma4-12b-ailang-p5g2d", "message": {"role": "user", "content": "Verify"}}) + "\n")
                fh.write(json.dumps({"message": {"role": "assistant", "content": [
                    {"type": "toolCall", "id": "b1", "name": "bash", "arguments": {"command": "ailang verify benchmark/solution.ail"}},
                ]}}) + "\n")
                fh.write(json.dumps({"message": {"role": "toolResult", "toolCallId": "b1", "content": [
                    {"type": "text", "text": "Error: type error at benchmark/solution.ail:10:3: undefined variable: fst"},
                ], "isError": True}}) + "\n")
            out_md = os.path.join(td, "pi.md")
            out_json = os.path.join(td, "pi.json")
            rc = err.main([
                "--pi-glob", pi_path,
                "--min-exposures", "1",
                "--out-md", out_md,
                "--out-json", out_json,
            ])
            self.assertEqual(rc, 0)
            with open(out_json) as fh:
                data = json.load(fh)
            st = data["strata"]["ailang-12b-v1.1.0"]
            self.assertEqual(st["eligible"][0]["code"], "UNCODED")
            self.assertEqual(st["uncoded_subgroups"][0]["exposures"], 1)
            self.assertIn("undefined variable: fst", st["uncoded_subgroups"][0]["signature"])
            with open(out_md) as fh:
                md = fh.read()
            self.assertIn("`UNCODED` Error Sub-Groups", md)


if __name__ == "__main__":
    unittest.main()
