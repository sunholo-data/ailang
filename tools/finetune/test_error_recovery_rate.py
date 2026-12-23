#!/usr/bin/env python3
"""Unit tests for tools/finetune/error_recovery_rate.py (Symbiosis Clause 3)."""
import json
import os
import shutil
import tempfile
import unittest

import error_recovery_rate as err


HERE = os.path.dirname(os.path.abspath(__file__))
TESTDATA_DIR = os.path.join(HERE, "testdata")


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

        sessions = []
        sessions.append(("ailang-12b-v1.1.0", "par1", [
            ("user", "u"), ("assistant", "", [_verify_call("v")]), ("tool", "v", "PAR001", True)
        ]))
        for i in range(6):
            st = [("user", f"tc{i}"), ("assistant", "", [_verify_call("v1")]), ("tool", "v1", "TC001", True)]
            if i < 2:
                st += [("assistant", "", [_edit_call("e1"), _verify_call("v2")]),
                       ("tool", "e1", "ok", False), ("tool", "v2", "OK", False)]
            sessions.append(("ailang-12b-v1.1.0", f"tc{i}", st))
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

    def test_stratum_normalization_real_published_tags_and_d_ft_23(self):
        # Fault 1 regression suite: real published Ollama Hub & Hugging Face tags + internal round tags.
        cases = [
            ("ollama/marked/ailang-gemma-4-12b:v1.1.0", "", "ailang-12b-v1.1.0"),
            ("marked/ailang-gemma-4-12b:v1.1.0", "", "ailang-12b-v1.1.0"),
            ("ollama-rig/marked/ailang-gemma-4-12b:v1.1.0", "", "ailang-12b-v1.1.0"),
            ("ollama/marked/ailang-gemma-4-12b:v1.0.0", "", "ailang-12b-v1.0.0"),
            ("marked/ailang-gemma-4-12b:v1.0.0", "", "ailang-12b-v1.0.0"),
            ("ollama/marked/ailang-gemma-4-12b:latest", "", "ailang-12b-v1.1.0"),
            ("marked/ailang-gemma-4-12b", "", "ailang-12b-v1.1.0"),
            ("pi:marked/ailang-gemma-4-12b", "", "ailang-12b-v1.1.0"),
            ("ollama/marked/ailang-gemma-4-12b:nvfp4", "", "ailang-12b-v1.1.0-nvfp4"),
            ("ollama/marked/ailang-gemma-4-12b:v1.1.0-nvfp4", "", "ailang-12b-v1.1.0-nvfp4"),
            ("ollama/marked/ailang-gemma-4-12b:v1.2.0", "", "ailang-12b-v1.2.0"),
            ("Sunholo/ailang-gemma-4-12b", "", "ailang-12b-v1.1.0"),
            ("Sunholo/ailang-gemma-4-12b-mlx-4bit", "", "ailang-12b-v1.1.0-mlx-4bit"),
            ("marked/ailang-inkling-2-mini-26b-a3b:v1.0.0", "", "ailang-26b-a3b-v1.0.0"),
            ("gemma4-12b-ailang-p5g2d", "", "ailang-12b-v1.1.0"),
            ("motoko-g2d-mxfp8", "", "ailang-12b-v1.1.0"),
            ("pi-g2d-mxfp8", "", "ailang-12b-v1.1.0"),
            ("ollama-g2d-mxfp8", "", "ailang-12b-v1.1.0"),
            ("motoko-g2d-nvfp4", "", "ailang-12b-v1.1.0-nvfp4"),
            ("gemma4-12b-ailang-p5g2d-nvfp4", "", "ailang-12b-v1.1.0-nvfp4"),
            ("gemma4-12b-ailang-p5g2c", "", "ailang-12b-v1.0.0"),
            ("ollama/gemma4-12b-ailang-p5g2e", "", "ailang-12b-g2e"),
            ("ollama/gemma4-12b-ailang-p5g2e-nvfp4", "", "ailang-12b-g2e-nvfp4"),
            # Explicit non-12B model inside a g2d/12b path must NOT be overridden by path
            ("claude-opus-4-6", "/Users/alice/dev/mk-g2d/session.jsonl", "claude-opus"),
            ("anthropic/claude-haiku-4-5", "/Users/alice/dev/mk-12b/session.jsonl", "claude-haiku"),
            # Untrained base models still map to base-*-untrained with zero "gemma" brand leak (D-FT-23)
            ("ollama/gemma4:12b", "", "base-12b-untrained"),
            ("ollama/gemma4:12b-mxfp8", "", "base-12b-untrained"),
            ("google/gemma-4-31b-it", "", "base-31b-untrained"),
        ]
        for raw_model, path, expected in cases:
            got = err.normalize_stratum(raw_model, path)
            self.assertEqual(got, expected, f"normalize_stratum({raw_model!r}, {path!r}) -> {got!r} != {expected!r}")
            self.assertNotIn("gemma", got.lower(), f"D-FT-23 violation on {raw_model!r}: {got!r}")

    def test_motoko_v2_committed_fixture_ext_tool_checks_and_writefile_refusal(self):
        # Fault 2 regression test against committed motoko v2 fixture:
        # - Step 0: WriteFile refused (`require_read_before_overwrite`) embeds `Error [PAR999]` in
        #   existing file comments -> MUST NOT count as verify or emit PAR999.
        # - Step 2: EditFile ext_tool inline `ailang check: FAILED` emits TC001.
        # - Step 3: EditFile failed substring match (`old` matched 0 occurrences) -> NOT a verify or edit.
        # - Step 4: WriteFile ext_tool inline `ailang check: OK` (+ trailing μRAG mentioning IMP010)
        #   -> clean pass; TC001 recovered_next=1, passed_next=1, and IMP010 NOT emitted.
        # - Step 5: BashExec `{cmd: "ailang", args: ["pkg", "checkpoint", ...]}` fails with MOD010.
        # - Step 6: ailang_edit + ailang_check structured JSON `{ok: true, ...}` -> clean pass; MOD010 recovered.
        fixture = os.path.join(TESTDATA_DIR, "session_motoko_v2_12b_pkg.jsonl")
        self.assertTrue(os.path.isfile(fixture))

        steps, model = err.parse_motoko_all(fixture)
        self.assertEqual(model, "ollama/marked/ailang-gemma-4-12b:v1.1.0")
        stratum = err.normalize_stratum(model, fixture)
        self.assertEqual(stratum, "ailang-12b-v1.1.0")

        report = err.aggregate_sessions([(stratum, fixture, steps)], min_exposures=1)
        st = report["strata"]["ailang-12b-v1.1.0"]
        self.assertEqual(st["sessions"], 1)
        self.assertEqual(st["episodes"], 1)
        self.assertEqual(st["passing_episodes"], 1)
        # Exact 4 verify calls: Step 2 (fail TC001), Step 4 (pass OK), Step 5 (fail MOD010), Step 6 (pass OK).
        # Step 0 WriteFile refusal and Step 3 failed EditFile match are excluded.
        self.assertEqual(st["verify_calls"], 4)
        self.assertEqual(st["failing_verify_calls"], 2)
        self.assertEqual(st["total_exposures"], 2)

        by_code = {r["code"]: r for r in st["eligible"]}
        self.assertEqual(set(by_code.keys()), {"TC001", "MOD010"})
        self.assertNotIn("PAR999", by_code)
        self.assertNotIn("IMP010", by_code)
        self.assertEqual(by_code["TC001"]["recovered_next"], 1)
        self.assertEqual(by_code["TC001"]["passed_next"], 1)
        self.assertEqual(by_code["MOD010"]["recovered_next"], 1)
        self.assertEqual(by_code["MOD010"]["passed_next"], 1)

    def test_motoko_payload_typecheck_structured_ailang_check_policy_denial_and_dp7(self):
        # Covers payload.typecheck (when stdout only reports bytes written), structured ailang_check
        # `{ok: false, diagnostics: [...]}` with exit_code=0, denied_by_policy=True, and dp7_verifier_rejected.
        events = [
            {"type": "session_start", "model": "ollama/marked/ailang-gemma-4-12b:latest"},
            # 1. Policy-denied BashExec must not be counted as a verify
            {
                "type": "native_tool_calls",
                "tool_calls": [{"id": "d1", "tool": "BashExec", "arguments": {"cmd": "ailang", "args": ["check", "a.ail"]}}],
            },
            {
                "type": "native_tool_results",
                "results": [{"tool_call_id": "d1", "exit_code": 1, "payload": {"denied_by_policy": True, "tool": "BashExec"}}],
            },
            # 2. WriteFile carrying compiler error only in payload.typecheck
            {
                "type": "ext_tool_calls",
                "tool_calls": [{"id": "w1", "tool": "WriteFile", "arguments": {"path": "a.ail", "content": "module a"}}],
            },
            {
                "type": "ext_tool_results",
                "results": [{
                    "tool_call_id": "w1",
                    "exit_code": 0,
                    "stdout": "Wrote 8 bytes to a.ail",
                    "payload": {"tool": "WriteFile", "typecheck": "ailang check: FAILED - fix these errors:\nError [IMP010]: unknown symbol"},
                }],
            },
            # 3. EditDecl + structured ailang_check returning ok=False with exit_code=0 (pi/policy-tool shape)
            {
                "type": "native_tool_calls",
                "tool_calls": [
                    {"id": "e1", "tool": "EditDecl", "arguments": {"path": "a.ail", "decl": "f", "new_body": "export pure func f() -> int = 1"}},
                    {"id": "c1", "tool": "ailang_check", "arguments": {"path": "a.ail"}},
                ],
            },
            {
                "type": "native_tool_results",
                "results": [
                    {"tool_call_id": "e1", "exit_code": 0, "stdout": "replaced decl f"},
                    {
                        "tool_call_id": "c1",
                        "exit_code": 0,
                        "stdout": json.dumps({"ok": False, "diagnostics": [{"code": "ELB004", "message": "non-exhaustive match"}]}),
                    },
                ],
            },
            # 4. Refused WriteFile between ELB004 and a re-check must NOT count as an edit!
            {
                "type": "native_tool_calls",
                "tool_calls": [{"id": "w_ref", "tool": "WriteFile", "arguments": {"path": "a.ail", "content": "module a"}}],
            },
            {
                "type": "native_tool_results",
                "results": [{"tool_call_id": "w_ref", "exit_code": 1, "stdout": "WriteFile refused: a.ail already exists and has not been read yet."}],
            },
            # 5. dp7_verifier_rejected followed by real EditFile + terminal done
            {"type": "dp7_verifier_rejected", "step": 4, "errors": "PAR015 at a.ail:3:1: unexpected token"},
            {
                "type": "native_tool_calls",
                "tool_calls": [{"id": "e2", "tool": "EditFile", "arguments": {"path": "a.ail", "edits": [{"old": "1", "new": "2"}]}}],
            },
            {
                "type": "native_tool_results",
                "results": [{"tool_call_id": "e2", "exit_code": 0, "stdout": "edited a.ail"}],
            },
            {"type": "done", "step": 6, "output": "Fixed and verified."},
        ]
        lines = [json.dumps(ev) for ev in events]
        steps, inferred = err.parse_jsonl_lines_auto(lines)
        stratum = err.normalize_stratum(inferred, "")
        self.assertEqual(stratum, "ailang-12b-v1.1.0")

        report = err.aggregate_sessions([(stratum, "s_ext", steps)], min_exposures=1)
        st = report["strata"]["ailang-12b-v1.1.0"]
        by_code = {r["code"]: r for r in st["eligible"]}
        # IMP010 cleared on next check (which emitted ELB004 instead): recovered_next=1, passed_next=0
        self.assertEqual(by_code["IMP010"]["recovered_next"], 1)
        self.assertEqual(by_code["IMP010"]["passed_next"], 0)
        # ELB004 saw w_ref (refused, NOT an applied edit), then dp7_verifier_rejected (ignored as next attempt
        # because no valid edit preceded it), then e2 (valid edit) + terminal done (verifier_accepted): recovered!
        self.assertEqual(by_code["ELB004"]["recovered_next"], 1)
        self.assertEqual(by_code["PAR015"]["recovered_next"], 1)

    def test_pilot7d_call_only_eval_rows_and_multiple_eval_dirs(self):
        # Fault 3 regression test: pilot7d held-out eval rows hold tool calls only (no tool results).
        # Verify call-level counts are summarized cleanly per stratum/arm WITHOUT fabricating verify outcomes.
        fixture_row = os.path.join(TESTDATA_DIR, "pilot7d_motoko_call_only_row.json")
        self.assertTrue(os.path.isfile(fixture_row))

        with tempfile.TemporaryDirectory() as td:
            p7d = os.path.join(td, "pilot7d")
            mk_dir = os.path.join(p7d, "eval_g2d_motoko_ollama12b", "agent")
            nv_dir = os.path.join(p7d, "eval_g2d_motoko_nvfp4", "agent")
            pi_dir = os.path.join(p7d, "eval_g2d_pi_core", "agent")
            st_dir = os.path.join(p7d, "eval_g2d_standard_core", "standard")
            for d in (mk_dir, nv_dir, pi_dir, st_dir):
                os.makedirs(d)

            shutil.copyfile(fixture_row, os.path.join(mk_dir, "merge_sort_ailang_motoko-g2d-mxfp8_1.json"))

            # Failing nvfp4 row (separate 4-bit stratum)
            with open(os.path.join(nv_dir, "api_call_ailang_motoko-g2d-nvfp4_1.json"), "w") as fh:
                json.dump({
                    "id": "api_call_json",
                    "lang": "ailang",
                    "model": "motoko-g2d-nvfp4",
                    "executor": "motoko",
                    "eval_mode": "agent",
                    "compile_ok": False,
                    "runtime_ok": False,
                    "stdout_ok": False,
                    "agent_turns": 6,
                    "agent_tool_calls": 4,
                    "agent_tool_histogram": {"WriteFile": 3, "ReadFile": 1},
                    "agent_transcript": (
                        "tool_call: ReadFile {\"path\":\"benchmark/solution.ail\"}\n"
                        "tool_call: WriteFile {\"content\":\"module benchmark/solution...…(+500 bytes)\n"
                        "tool_call: WriteFile {\"content\":\"module benchmark/solution...…(+520 bytes)\n"
                        "tool_call: WriteFile {\"content\":\"module benchmark/solution...…(+530 bytes)\n"
                    ),
                }, fh)

            # Pi call-only row (assistant prose only in agent_transcript; histogram carries tool counts)
            with open(os.path.join(pi_dir, "bst_ailang_pi-g2d-mxfp8_1.json"), "w") as fh:
                json.dump({
                    "id": "bst_ops",
                    "lang": "ailang",
                    "model": "pi-g2d-mxfp8",
                    "executor": "pi",
                    "eval_mode": "agent",
                    "compile_ok": True,
                    "runtime_ok": True,
                    "stdout_ok": True,
                    "agent_turns": 3,
                    "agent_tool_calls": 3,
                    "agent_tool_histogram": {"write": 2, "bash": 1},
                    "agent_transcript": "Implemented bst_ops and verified output.",
                }, fh)

            # Standard single-shot row + non-AILANG python row + non-eval quant bench JSON + summary.jsonl
            with open(os.path.join(st_dir, "bst_ailang_ollama-g2d-mxfp8_1.json"), "w") as fh:
                json.dump({
                    "id": "bst_ops",
                    "lang": "ailang",
                    "model": "ollama-g2d-mxfp8",
                    "eval_mode": "standard",
                    "compile_ok": True,
                    "runtime_ok": False,
                    "stdout_ok": True,  # Ruling D2: runtime_ok=False => must count as failing row!
                }, fh)
            with open(os.path.join(st_dir, "bst_python_ollama-g2d-mxfp8_1.json"), "w") as fh:
                json.dump({"id": "bst_ops", "lang": "python", "model": "ollama-g2d-mxfp8", "compile_ok": True, "runtime_ok": True, "stdout_ok": True}, fh)
            with open(os.path.join(p7d, "ollama_quant_bench.json"), "w") as fh:
                json.dump({"mxfp8": [{"decode_tps": 33.5}], "nvfp4": [{"decode_tps": 48.9}]}, fh)
            with open(os.path.join(p7d, "summary.jsonl"), "w") as fh:
                fh.write(json.dumps({"id": "merge_sort", "model": "motoko-g2d-mxfp8"}) + "\n")

            # Second --eval-dir holding a full-result session
            eval_dir2 = os.path.join(td, "eval_full")
            os.makedirs(eval_dir2)
            pi_lines = "\n".join([
                json.dumps({"message": {"role": "user", "content": "Solve"}}),
                json.dumps({"message": {"role": "assistant", "content": [{"type": "toolCall", "id": "p1", "name": "ailang_check", "arguments": {"path": "benchmark/solution.ail"}}]}}),
                json.dumps({"message": {"role": "toolResult", "toolCallId": "p1", "content": [{"type": "text", "text": "TC001: mismatch"}], "isError": True}}),
            ])
            with open(os.path.join(eval_dir2, "full_row.json"), "w") as fh:
                json.dump({"id": "full_row", "model": "ollama/marked/ailang-gemma-4-12b:v1.1.0", "agent_transcript": pi_lines}, fh)

            out_md = os.path.join(td, "p7d.md")
            out_json = os.path.join(td, "p7d.json")
            rc = err.main([
                "--eval-dir", p7d,
                "--eval-dir", eval_dir2,
                "--min-exposures", "1",
                "--out-md", out_md,
                "--out-json", out_json,
            ])
            self.assertEqual(rc, 0)
            with open(out_json) as fh:
                data = json.load(fh)

            st_v11 = data["strata"]["ailang-12b-v1.1.0"]
            # Only the 1 full-result row contributes to recovery denominators!
            self.assertEqual(st_v11["sessions"], 1)
            self.assertEqual(st_v11["episodes"], 1)
            self.assertEqual(st_v11["total_exposures"], 1)

            co_v11 = st_v11["call_only_eval"]
            self.assertFalse(co_v11["verify_outcomes_banked"])
            # 3 AILANG call-only rows (motoko + pi + standard); python row & quant_bench excluded
            self.assertEqual(co_v11["rows"], 3)
            self.assertEqual(co_v11["passing_rows"], 2)
            self.assertEqual(co_v11["failing_rows"], 1)
            self.assertEqual(co_v11["tool_calls"], 6)  # 3 motoko + 3 pi + 0 standard
            self.assertEqual(co_v11["est_edit_calls"], 4)  # 2 WriteFile + 2 write
            self.assertEqual(co_v11["est_verify_calls"], 3)  # 2 inline WriteFile + 1 BashExec ailang run

            st_nv = data["strata"]["ailang-12b-v1.1.0-nvfp4"]
            self.assertEqual(st_nv["sessions"], 0)
            self.assertEqual(st_nv["episodes"], 0)
            self.assertEqual(st_nv["total_exposures"], 0)
            self.assertEqual(st_nv["call_only_eval"]["rows"], 1)
            self.assertEqual(st_nv["call_only_eval"]["failing_rows"], 1)
            self.assertEqual(st_nv["call_only_eval"]["est_edit_calls"], 3)
            self.assertEqual(st_nv["call_only_eval"]["est_verify_calls"], 3)

            with open(out_md) as fh:
                md = fh.read()
            self.assertIn("Call-Only Eval Rows (Tool Results Not Banked", md)
            self.assertIn("`eval_g2d_motoko_ollama12b`", md)
            self.assertIn("`eval_g2d_motoko_nvfp4`", md)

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
            codes_12b = {r["code"]: r for r in data["strata"]["ailang-12b-v1.1.0"]["eligible"]}
            self.assertEqual(codes_12b["MOD010"]["recovered_next"], 1)
            self.assertEqual(codes_12b["ELB004"]["exposures"], 2)
            self.assertEqual(codes_12b["ELB004"]["recovered_next"], 0)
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

    def test_real_motoko_executor_testdata_session(self):
        real_session = os.path.abspath(os.path.join(
            HERE, "..", "..", "internal", "ops", "executor", "motoko", "testdata", "session_motoko_main_success.jsonl"
        ))
        self.assertTrue(os.path.isfile(real_session))
        steps, model = err.parse_motoko_all(real_session)
        self.assertEqual(model, "openrouter/deepseek/deepseek-v4-flash")
        stratum = err.normalize_stratum(model, real_session)
        report = err.aggregate_sessions([(stratum, real_session, steps)], min_exposures=1)
        st = report["strata"][stratum]
        self.assertEqual(st["episodes"], 1)
        self.assertEqual(st["passing_episodes"], 1)
        # Step 4 WriteFile ext_tool inline `ailang check: OK` + Step 5 BashExec `ailang run`;
        # Step 1 failed `docs_search` and `ailang examples search` are NOT verifies.
        self.assertEqual(st["verify_calls"], 2)
        self.assertEqual(st["failing_verify_calls"], 0)
        self.assertEqual(st["total_exposures"], 0)

    def test_world_acp_opencode_12b_streaming_coalescing_and_world_envelopes(self):
        acp_fixture = os.path.join(HERE, "testdata", "world_acp_opencode_12b.transcript.jsonl")
        self.assertTrue(os.path.isfile(acp_fixture))
        steps, info = err.parse_acp_all(acp_fixture)
        self.assertEqual(info["episode"], "pkgpar-w2-s1")
        self.assertEqual(info["preset"], "pkgpar-chess-12b")
        self.assertEqual(info["model"], "ollama/marked/ailang-gemma-4-12b:v1.1.0")
        stratum = err.normalize_stratum(info["model"], acp_fixture)
        self.assertEqual(stratum, "ailang-12b-v1.1.0")

        report = err.aggregate_sessions([(stratum, acp_fixture, steps)], min_exposures=1)
        st = report["strata"]["ailang-12b-v1.1.0"]
        self.assertEqual(st["episodes"], 1)
        self.assertEqual(st["passing_episodes"], 1)
        # Verifies: tc_2_check_fail (IMP010), tc_5_check_ok (OK), tc_6_verify_ce (UNCODED), tc_8_verify_ok (OK).
        # Excluded: tc_0_prompt (`ailang-cli {op: "prompt"}`) and tc_3_refused_edit (`refused`).
        self.assertEqual(st["verify_calls"], 4)
        self.assertEqual(st["failing_verify_calls"], 2)
        self.assertEqual(st["total_exposures"], 2)

        by_code = {r["code"]: r for r in st["eligible"]}
        self.assertEqual(by_code["IMP010"]["exposures"], 1)
        self.assertEqual(by_code["IMP010"]["recovered_next"], 1)
        self.assertEqual(by_code["IMP010"]["passed_next"], 1)
        self.assertEqual(by_code["UNCODED"]["exposures"], 1)
        self.assertEqual(by_code["UNCODED"]["recovered_next"], 1)
        self.assertEqual(by_code["UNCODED"]["passed_next"], 1)
        self.assertIn("contract counterexample in parseSan", st["uncoded_subgroups"][0]["signature"])

    def test_world_acp_agy_call_mcp_tool_and_abandoned_episode(self):
        agy_fixture = os.path.join(HERE, "testdata", "world_acp_agy_abandoned.transcript.jsonl")
        self.assertTrue(os.path.isfile(agy_fixture))
        with open(agy_fixture) as fh:
            auto_steps, auto_model = err.parse_jsonl_lines_auto(fh)
        self.assertEqual(err.normalize_stratum(auto_model, agy_fixture), "claude-opus")

        report = err.aggregate_sessions([("claude-opus", agy_fixture, auto_steps)], min_exposures=1)
        st = report["strata"]["claude-opus"]
        self.assertEqual(st["episodes"], 1)
        self.assertEqual(st["passing_episodes"], 0)
        self.assertEqual(st["failing_episodes"], 1)
        self.assertEqual(st["verify_calls"], 1)
        self.assertEqual(st["failing_verify_calls"], 1)
        row = st["eligible"][0]
        self.assertEqual(row["code"], "MOD006")
        self.assertEqual(row["recovered_next"], 0)
        self.assertEqual(row["abandoned"], 1)

    def test_world_acp_attended_launch_quarantine_and_override(self):
        gov_fixture = os.path.join(HERE, "testdata", "world_acp_opencode_12b.transcript.jsonl")
        with tempfile.TemporaryDirectory() as td:
            with open(gov_fixture) as src, open(os.path.join(td, "pkgpar-w2-s1.transcript.jsonl"), "w") as dst:
                dst.write(src.read())

            attended_path = os.path.join(td, "launch-20261223-private.transcript.jsonl")
            with open(attended_path, "w") as fh:
                fh.write(json.dumps({
                    "type": "episode_start",
                    "episode": "launch-20261223-private",
                    "model": "claude-opus-4-6",
                    "preset": "interactive",
                    "attended": True,
                }) + "\n")
                fh.write(json.dumps({
                    "jsonrpc": "2.0",
                    "id": 1,
                    "method": "session/prompt",
                    "params": {"sessionId": "s_priv", "prompt": [{"type": "text", "text": "Private session"}]},
                }) + "\n")
                fh.write(json.dumps({
                    "jsonrpc": "2.0",
                    "method": "session/update",
                    "params": {"sessionId": "s_priv", "update": {
                        "sessionUpdate": "tool_call",
                        "toolCallId": "p1",
                        "name": "ailang-check",
                        "status": "completed",
                        "rawInput": {"path": "private.ail"},
                        "rawOutput": {
                            "error_count": 1,
                            "errors": [{"code": "TC007", "file": "private.ail", "message": "SECRET_PRIVATE_EXCERPT_TOKEN"}],
                            "ok": True,
                            "passed": False,
                            "world": {"plan": "sha256:priv"},
                        },
                    }},
                }) + "\n")

            out_md = os.path.join(td, "quarantined.md")
            out_json = os.path.join(td, "quarantined.json")
            rc = err.main([
                "--acp-glob", os.path.join(td, "*.transcript.jsonl"),
                "--min-exposures", "1",
                "--out-md", out_md,
                "--out-json", out_json,
            ])
            self.assertEqual(rc, 0)
            with open(out_json) as fh:
                q_data = json.load(fh)
            self.assertEqual(q_data["skipped_attended_episodes"], 1)
            self.assertNotIn("claude-opus", q_data["strata"])
            self.assertNotIn("SECRET_PRIVATE_EXCERPT_TOKEN", json.dumps(q_data))
            with open(out_md) as fh:
                q_md = fh.read()
            self.assertIn("Attended World episodes quarantined", q_md)

            out_inc_json = os.path.join(td, "included.json")
            rc2 = err.main([
                "--acp-glob", os.path.join(td, "*.transcript.jsonl"),
                "--include-attended-episodes",
                "--min-exposures", "1",
                "--out-md", os.path.join(td, "included.md"),
                "--out-json", out_inc_json,
            ])
            self.assertEqual(rc2, 0)
            with open(out_inc_json) as fh:
                inc_data = json.load(fh)
            self.assertNotIn("skipped_attended_episodes", inc_data)
            self.assertIn("claude-opus", inc_data["strata"])
            self.assertEqual(inc_data["strata"]["claude-opus"]["eligible"][0]["code"], "TC007")

    def test_claude_world_pilot_mcp_tools(self):
        with tempfile.TemporaryDirectory() as td:
            cl_path = os.path.join(td, "world_pilot_claude.jsonl")
            with open(cl_path, "w") as fh:
                fh.write(json.dumps({
                    "type": "user",
                    "message": {"role": "user", "content": "Implement game/game.ail through World MCP"},
                }) + "\n")
                fh.write(json.dumps({
                    "type": "assistant",
                    "message": {"model": "claude-opus-4-6", "content": [
                        {"type": "tool_use", "id": "w1", "name": "mcp__world__ailang-write", "input": {
                            "path": "game/game.ail",
                            "content": "module chess/game/game\nexport pure func f() -> int = \"bad\"\n",
                        }},
                        {"type": "tool_use", "id": "c1", "name": "mcp__world__ailang-check", "input": {
                            "path": "game/game.ail",
                        }},
                    ]},
                }) + "\n")
                fh.write(json.dumps({
                    "type": "user",
                    "message": {"content": [
                        {"type": "tool_result", "tool_use_id": "w1", "content": "{\"ok\":true,\"world\":{\"plan\":\"sha256:1\"}}"},
                        {"type": "tool_result", "tool_use_id": "c1", "content": json.dumps({
                            "error_count": 1,
                            "errors": [{"code": "TC001", "file": "game/game.ail", "message": "type mismatch: int vs string"}],
                            "ok": True,
                            "passed": False,
                            "world": {"plan": "sha256:2"},
                        })},
                    ]},
                }) + "\n")
                fh.write(json.dumps({
                    "type": "assistant",
                    "message": {"model": "claude-opus-4-6", "content": [
                        {"type": "tool_use", "id": "e1", "name": "mcp__world__ailang-edit", "input": {
                            "path": "game/game.ail",
                            "old_text": "\"bad\"",
                            "new_text": "1",
                        }},
                        {"type": "tool_use", "id": "c2", "name": "mcp__world__ailang-check", "input": {
                            "path": "game/game.ail",
                        }},
                    ]},
                }) + "\n")
                fh.write(json.dumps({
                    "type": "user",
                    "message": {"content": [
                        {"type": "tool_result", "tool_use_id": "e1", "content": "{\"ok\":true,\"world\":{\"plan\":\"sha256:3\"}}"},
                        {"type": "tool_result", "tool_use_id": "c2", "content": json.dumps({
                            "error_count": 0,
                            "errors": [],
                            "ok": True,
                            "passed": True,
                            "world": {"plan": "sha256:4"},
                        })},
                    ]},
                }) + "\n")

            steps = err.parse_claude(cl_path)
            report = err.aggregate_sessions([("claude-opus", cl_path, steps)], min_exposures=1)
            st = report["strata"]["claude-opus"]
            self.assertEqual(st["episodes"], 1)
            self.assertEqual(st["verify_calls"], 2)
            self.assertEqual(st["eligible"][0]["code"], "TC001")
            self.assertEqual(st["eligible"][0]["recovered_next"], 1)


if __name__ == "__main__":
    unittest.main()
