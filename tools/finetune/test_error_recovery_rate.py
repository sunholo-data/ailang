#!/usr/bin/env python3
"""Unit tests for tools/finetune/error_recovery_rate.py (Symbiosis Clause 3)."""
import json
import os
import shutil
import subprocess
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

    def test_real_ollama_and_hf_tag_normalization_fault1(self):
        cases = [
            ("ollama/marked/ailang-gemma-4-12b:v1.1.0", "ailang-12b-v1.1.0"),
            ("marked/ailang-gemma-4-12b:v1.1.0", "ailang-12b-v1.1.0"),
            ("ollama-rig/marked/ailang-gemma-4-12b:v1.1.0", "ailang-12b-v1.1.0"),
            ("ollama/marked/ailang-gemma-4-12b:v1.0.0", "ailang-12b-v1.0.0"),
            ("marked/ailang-gemma-4-12b:v1.0.0", "ailang-12b-v1.0.0"),
            ("ollama/marked/ailang-gemma-4-12b:latest", "ailang-12b-v1.1.0"),
            ("ollama/marked/ailang-gemma-4-12b", "ailang-12b-v1.1.0"),
            ("pi:marked/ailang-gemma-4-12b", "ailang-12b-v1.1.0"),
            ("ollama/marked/ailang-gemma-4-12b:nvfp4", "ailang-12b-v1.1.0-nvfp4"),
            ("ollama/marked/ailang-gemma-4-12b:v1.1.0-nvfp4", "ailang-12b-v1.1.0-nvfp4"),
            ("marked/ailang-gemma-4-12b:v1.2.0", "ailang-12b-v1.2.0"),
            ("marked/ailang-gemma-4-12b:v1.2.0-nvfp4", "ailang-12b-v1.2.0-nvfp4"),
            ("Sunholo/ailang-gemma-4-12b", "ailang-12b-v1.1.0"),
            ("Sunholo/ailang-gemma-4-12b-mlx-4bit", "ailang-12b-v1.1.0-mlx-4bit"),
            ("motoko-g2d-mxfp8", "ailang-12b-v1.1.0"),
            ("motoko-g2d-nvfp4", "ailang-12b-v1.1.0-nvfp4"),
            ("gemma4-12b-ailang-p5g2d-nvfp4", "ailang-12b-v1.1.0-nvfp4"),
            ("ollama/gemma4:12b", "base-12b-untrained"),
            ("google/gemma-4-12b-it", "base-12b-untrained"),
        ]
        for raw_tag, expected in cases:
            got = err.normalize_stratum(raw_tag, "/Users/voightkampff/dev/mk-12b/.motoko/logfile/s.jsonl")
            self.assertEqual(got, expected, f"normalize_stratum({raw_tag!r}) -> {got!r}, want {expected!r}")
            self.assertNotIn("gemma", got, f"D-FT-23 violation for {raw_tag!r}: {got!r}")

    def test_committed_motoko_v2_fixtures_inline_checks_and_refusals_fault2(self):
        fix_dir = os.path.join(os.path.dirname(os.path.abspath(__file__)), "testdata", "error_recovery")
        with tempfile.TemporaryDirectory() as td:
            out_md = os.path.join(td, "fixtures.md")
            out_json = os.path.join(td, "fixtures.json")
            rc = err.main([
                "--eval-dir", os.path.join(fix_dir, "pilot7d_call_only"),
                "--motoko-glob", os.path.join(fix_dir, "motoko_v2_*.jsonl"),
                "--claude-glob", os.path.join(fix_dir, "claude_opus_comparator.jsonl"),
                "--min-exposures", "1",
                "--out-md", out_md,
                "--out-json", out_json,
            ])
            self.assertEqual(rc, 0)
            with open(out_json) as fh:
                data = json.load(fh)

            self.assertIn("ailang-12b-v1.1.0", data["strata"])
            st_12b = data["strata"]["ailang-12b-v1.1.0"]
            self.assertEqual(st_12b["sessions"], 2)
            self.assertEqual(st_12b["episodes"], 2)
            self.assertEqual(st_12b["passing_episodes"], 2)
            # 4 real verifies in motoko_v2_chess_pkg (w0 inline fail, e1 inline fail, e2 inline ok, b1 BashExec args)
            # + 2 real verifies in motoko_v2_ailang_only (l_c1 JSON fail, l_c2 JSON pass) = 6.
            # None of the 4 refusals (EPERM sandbox, WriteFile refused guard, EditFile 0-match, denied_by_policy) counted!
            self.assertEqual(st_12b["verify_calls"], 6)
            self.assertEqual(st_12b["failing_verify_calls"], 3)
            by_code = {r["code"]: r for r in st_12b["eligible"]}
            self.assertEqual(set(by_code.keys()), {"IMP010", "LDR001", "TC001"})
            self.assertEqual(by_code["LDR001"]["recovered_next"], 1)
            self.assertEqual(by_code["LDR001"]["passed_next"], 0)
            self.assertEqual(by_code["LDR001"]["recovered_episode"], 1)
            self.assertEqual(by_code["TC001"]["recovered_next"], 1)
            self.assertEqual(by_code["TC001"]["passed_next"], 1)
            self.assertEqual(by_code["IMP010"]["recovered_next"], 1)
            self.assertEqual(by_code["IMP010"]["passed_next"], 1)

            # Verify dp7_verifier_rejected compiler diagnostics vs non-compiler bounces
            dp7_lines = [
                json.dumps({"type": "session_start", "model": "ollama/marked/ailang-gemma-4-12b:v1.1.0"}),
                json.dumps({"type": "native_tool_calls", "tool_calls": [
                    {"id": "w1", "tool": "WriteFile", "arguments": {"path": "p.ail", "content": "module p\n"}}
                ]}),
                json.dumps({"type": "native_tool_results", "results": [
                    {"tool_call_id": "w1", "exit_code": 0, "stdout": "Wrote 9 bytes"}
                ]}),
                # Task-level todo bounce (NOT a compiler error -> ignored)
                json.dumps({"type": "dp7_verifier_rejected", "step": 1, "errors": "Not done: package p still has todo bodies."}),
                # Real compiler failure from SolverJudge -> counted!
                json.dumps({"type": "dp7_verifier_rejected", "step": 2, "errors": "Not done: ailang check --package . fails:\nPAR015: unexpected token"}),
            ]
            steps, inferred = err.parse_jsonl_lines_auto(dp7_lines)
            self.assertEqual(err.normalize_stratum(inferred, ""), "ailang-12b-v1.1.0")
            ep_out = err.analyze_episode(steps, 0, len(steps), "dp7")
            self.assertEqual(ep_out.verify_count, 1)
            self.assertEqual([e["code"] for e in ep_out.exposures], ["PAR015"])

    def test_pilot7d_call_only_rows_and_session_dedup_fault3a(self):
        fix_dir = os.path.join(os.path.dirname(os.path.abspath(__file__)), "testdata", "error_recovery")
        p7d_dir = os.path.join(fix_dir, "pilot7d_call_only")
        with tempfile.TemporaryDirectory() as td:
            out_md = os.path.join(td, "call_only.md")
            out_json = os.path.join(td, "call_only.json")
            rc = err.main([
                "--eval-dir", p7d_dir,
                "--min-exposures", "1",
                "--out-md", out_md,
                "--out-json", out_json,
            ])
            self.assertEqual(rc, 0)
            with open(out_json) as fh:
                data = json.load(fh)
            # Call-only rows must NEVER fabricate error-code recovery exposures
            self.assertEqual(data["strata"], {})
            self.assertIn("call_only_strata", data)
            c12b = data["call_only_strata"]["ailang-12b-v1.1.0"]
            self.assertEqual(c12b["rows"], 2)
            self.assertEqual(c12b["passed_rows"], 1)
            self.assertAlmostEqual(c12b["pass_rate"], 0.5)
            self.assertEqual(c12b["turns"], 9)
            self.assertEqual(c12b["tool_calls"], 6)
            self.assertEqual(c12b["edit_calls"], 4)
            self.assertEqual(c12b["verify_capable_calls"], 6)
            self.assertFalse(c12b["tool_results_kept"])

            cnv = data["call_only_strata"]["ailang-12b-v1.1.0-nvfp4"]
            self.assertEqual(cnv["rows"], 1)
            self.assertEqual(cnv["passed_rows"], 1)

            with open(out_md) as fh:
                md = fh.read()
            self.assertIn("Call-Only Eval Summary (Tool Results Not Kept", md)
            self.assertIn("`eval_g2d_motoko_ollama12b`", md)

            # Now simulate a fresh banked run (`<suite>/sessions/session_*.jsonl` present) AND duplicate
            # copy under `--motoko-glob`: suite upgrades to full recovery strata with zero double-counting.
            banked_eval = os.path.join(td, "banked_eval")
            suite_dir = os.path.join(banked_eval, "eval_g2d_motoko_ollama12b")
            sess_dir = os.path.join(suite_dir, "sessions")
            os.makedirs(sess_dir)
            shutil.copy2(
                os.path.join(p7d_dir, "eval_g2d_motoko_ollama12b", "bst_operations_ailang_1.json"),
                os.path.join(suite_dir, "bst_operations_ailang_1.json"),
            )
            src_jsonl = os.path.join(fix_dir, "motoko_v2_chess_pkg.jsonl")
            shutil.copy2(src_jsonl, os.path.join(sess_dir, "session_c9m2_cli_0001.jsonl"))

            dup_out = os.path.join(td, "dedup.json")
            rc2 = err.main([
                "--eval-dir", banked_eval,
                "--motoko-glob", src_jsonl,
                "--min-exposures", "1",
                "--out-md", os.path.join(td, "dedup.md"),
                "--out-json", dup_out,
            ])
            self.assertEqual(rc2, 0)
            with open(dup_out) as fh:
                d2 = json.load(fh)
            self.assertNotIn("call_only_strata", d2)
            self.assertEqual(d2["strata"]["ailang-12b-v1.1.0"]["sessions"], 1)

    def test_run_g2d_motoko_durable_session_banking_fault3b(self):
        repo_root = os.path.abspath(os.path.join(os.path.dirname(__file__), "..", ".."))
        script_path = os.path.join(repo_root, "tools", "finetune", "run_g2d_motoko.sh")
        fix_jsonl = os.path.join(
            os.path.dirname(os.path.abspath(__file__)),
            "testdata",
            "error_recovery",
            "motoko_v2_chess_pkg.jsonl",
        )
        with tempfile.TemporaryDirectory() as td:
            p7d = os.path.join(td, "p7d")
            ft = os.path.join(td, "ft")
            os.makedirs(p7d)
            os.makedirs(ft)

            # 1. /tmp MOTOKO_REPO is refused loudly (prevents losing tool results on /tmp wipe)
            bad = subprocess.run(
                [
                    "/bin/bash",
                    "-c",
                    f'export REPO="{repo_root}" FT="{ft}" P7D="{p7d}" MOTOKO_REPO="/tmp/mk-ollama-12b"; '
                    f'source "{script_path}" --lib-only && ensure_motoko_shim',
                ],
                capture_output=True,
                text=True,
            )
            self.assertNotEqual(bad.returncode, 0)
            self.assertIn("durable directory (never /tmp", bad.stdout + bad.stderr)

            # 2. Durable MOTOKO_REPO configures catalog cleanly for versioned tags and banks + imports sessions
            mk_repo = os.path.join(td, "mk-12b")
            os.makedirs(os.path.join(mk_repo, "scripts"))
            os.makedirs(os.path.join(mk_repo, ".motoko", "logfile"))
            os.makedirs(os.path.join(mk_repo, ".motoko", "config", "ollama_12b"))
            run_agent = os.path.join(mk_repo, "scripts", "run-agent.sh")
            with open(run_agent, "w") as fh:
                fh.write("#!/bin/bash\necho motoko-stub\n")
            os.chmod(run_agent, 0o755)
            with open(os.path.join(mk_repo, ".motoko", "model-catalog.json"), "w") as fh:
                json.dump({"context_limits": {}}, fh)
            with open(os.path.join(mk_repo, ".motoko", "config", "ollama_12b", "compaction_ai.json"), "w") as fh:
                json.dump({}, fh)

            # Stub `ailang` binary recording `chains import-motoko` calls
            bin_dir = os.path.join(td, "bin")
            os.makedirs(bin_dir)
            imports_log = os.path.join(td, "imported.log")
            stub_ailang = os.path.join(bin_dir, "ailang")
            with open(stub_ailang, "w") as fh:
                fh.write(f'#!/bin/bash\necho "$@" >> "{imports_log}"\n')
            os.chmod(stub_ailang, 0o755)

            out_dir = os.path.join(p7d, "eval_g2d_motoko_ollama12b")
            os.makedirs(out_dir)
            marker = os.path.join(out_dir, ".motoko_run_snapshot.json")
            # Pre-existing unrelated chess session in mk-12b must NOT be copied into held-out eval dir
            shutil.copy2(fix_jsonl, os.path.join(mk_repo, ".motoko", "logfile", "session_old_c9m.jsonl"))

            ok = subprocess.run(
                [
                    "/bin/bash",
                    "-c",
                    f'export PATH="{bin_dir}:$PATH" MOTOKO_ALLOW_TMP_FOR_TEST=1 '
                    f'REPO="{repo_root}" FT="{ft}" P7D="{p7d}" '
                    f'MOTOKO_REPO="{mk_repo}" MOTOKO_SHIM_DIR="{p7d}/motoko-bin" '
                    f'NAME_MXFP8="marked/ailang-gemma-4-12b:v1.1.0"; '
                    f'source "{script_path}" --lib-only && '
                    f'ensure_motoko_shim && ensure_motoko_catalog "$NAME_MXFP8" && '
                    f'snapshot_motoko_sessions "{marker}" && '
                    f'cp "{fix_jsonl}" "{mk_repo}/.motoko/logfile/session_heldout_01.jsonl" && '
                    f'bank_motoko_sessions "{out_dir}" "{marker}"',
                ],
                capture_output=True,
                text=True,
            )
            self.assertEqual(ok.returncode, 0, ok.stdout + ok.stderr)

            # Verify model-catalog did not produce malformed `:v1.1.0:latest`
            with open(os.path.join(mk_repo, ".motoko", "model-catalog.json")) as fh:
                cat = json.load(fh)
            self.assertIn("ollama/marked/ailang-gemma-4-12b:v1.1.0", cat["context_limits"])
            self.assertNotIn("ollama/marked/ailang-gemma-4-12b:v1.1.0:latest", cat["context_limits"])

            # Verify ONLY the new session JSONL was banked under $out_dir/sessions/ AND imported into chains
            banked_file = os.path.join(out_dir, "sessions", "session_heldout_01.jsonl")
            self.assertTrue(os.path.isfile(banked_file))
            self.assertFalse(os.path.exists(os.path.join(out_dir, "sessions", "session_old_c9m.jsonl")))
            with open(imports_log) as fh:
                imp_lines = fh.read().strip().splitlines()
            self.assertEqual(imp_lines, [f"chains import-motoko {banked_file}"])


if __name__ == "__main__":
    unittest.main()
