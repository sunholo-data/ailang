#!/usr/bin/env python3
"""Unit tests for tools/finetune/extract_telemetry.py (TST-CORPUS-03)."""
import json
import os
import sqlite3
import sys
import tempfile
import unittest

HERE = os.path.dirname(os.path.abspath(__file__))
if HERE not in sys.path:
    sys.path.insert(0, HERE)

import extract_telemetry as et  # noqa: E402


def _write_jsonl(path: str, events: list[dict]):
    with open(path, "w", encoding="utf-8") as f:
        for ev in events:
            f.write(json.dumps(ev) + "\n")


class ExtractTelemetryTest(unittest.TestCase):
    # TST-CORPUS-03: Motoko wire log extraction, weight=0/1 credit, reasoning synthesis, host path sanitization
    def test_motoko_wire_repair_credit_and_path_sanitization(self):
        with tempfile.TemporaryDirectory() as td:
            log_p = os.path.join(td, "session_pkg_fix.jsonl")
            ws = "/Users/alice/dev/sunholo-data/my_pkg"
            _write_jsonl(log_p, [
                {"schema_version": "1", "session_id": "sess_1", "type": "session_start",
                 "task": f"Fix parseInt in {ws}/src/parser.ail", "workspace": ws},
                {"schema_version": "1", "session_id": "sess_1", "type": "reasoning_delta", "step": 0, "text_delta": "Inspect "},
                {"schema_version": "1", "session_id": "sess_1", "type": "reasoning_delta", "step": 0, "text_delta": "the module."},
                {"schema_version": "1", "session_id": "sess_1", "type": "thinking", "step": 0, "text": "", "finish_reason": "tool_calls"},
                {"schema_version": "1", "session_id": "sess_1", "type": "native_tool_calls", "step": 0, "tool_calls": [
                    {"id": "c1", "tool": "ReadFile", "arguments": {"path": f"{ws}/src/parser.ail"}},
                ]},
                {"schema_version": "1", "session_id": "sess_1", "type": "native_tool_results", "step": 0, "results": [
                    {"tool_call_id": "c1", "exit_code": 0, "payload": {"tool": "ReadFile", "content": "module pkg/my/parser\nexport pure func parse(x: int) -> int = x"}},
                ]},
                # Step 1: failed WriteFile -> must get weight=0
                {"schema_version": "1", "session_id": "sess_1", "type": "thinking", "step": 1, "text": "Trying bad syntax.", "finish_reason": "tool_calls"},
                {"schema_version": "1", "session_id": "sess_1", "type": "native_tool_calls", "step": 1, "tool_calls": [
                    {"id": "c2", "tool": "WriteFile", "arguments": {"path": f"{ws}/src/parser.ail", "content": "module pkg/my/parser\nexport pure func parse(x: int) -> int = \"oops\""}},
                ]},
                {"schema_version": "1", "session_id": "sess_1", "type": "native_tool_results", "step": 1, "results": [
                    {"tool_call_id": "c2", "exit_code": 1, "stdout": "ailang check: FAILED - TC001 type mismatch string vs int", "stderr": ""},
                ]},
                # Step 2: recovery EditFile with omitted reasoning -> weight=1 and synthesized reasoning_content
                {"schema_version": "1", "session_id": "sess_1", "type": "thinking", "step": 2, "text": "", "finish_reason": "tool_calls"},
                {"schema_version": "1", "session_id": "sess_1", "type": "native_tool_calls", "step": 2, "tool_calls": [
                    {"id": "c3", "tool": "EditFile", "arguments": {"path": f"{ws}/src/parser.ail", "edits": [{"old": "\"oops\"", "new": "x + 1"}]}},
                ]},
                {"schema_version": "1", "session_id": "sess_1", "type": "native_tool_results", "step": 2, "results": [
                    {"tool_call_id": "c3", "exit_code": 0, "stdout": "Wrote 62 bytes to src/parser.ail\n\nailang check: OK", "stderr": ""},
                ]},
                {"schema_version": "1", "session_id": "sess_1", "type": "reasoning_delta", "step": 3, "text_delta": "Check passed."},
                {"schema_version": "1", "session_id": "sess_1", "type": "thinking", "step": 3, "text": "Fixed src/parser.ail.", "finish_reason": "stop"},
                {"schema_version": "1", "session_id": "sess_1", "type": "run_summary", "finish_reason": "stop", "error": ""},
            ])

            spec, norm_fn = et.load_quarantine()
            ep, status = et.extract_motoko_file(log_p, spec, norm_fn)
            self.assertEqual(status, "kept")
            self.assertIsNotNone(ep)
            self.assertEqual(ep["bucket"], "telemetry_motoko")
            self.assertEqual(ep["source_path"], "src/parser.ail")
            self.assertNotIn("benchmark/solution.ail", ep["source_path"])
            self.assertEqual(len(ep["norm_sha256"]), 64)
            dump = json.dumps(ep)
            self.assertNotIn("/Users/alice", dump)

            assts = [m for m in ep["messages"] if m["role"] == "assistant"]
            self.assertEqual(len(assts), 4)
            self.assertEqual(assts[0]["weight"], 1)
            self.assertEqual(assts[0]["reasoning_content"], "Inspect the module.")
            self.assertEqual(assts[1]["weight"], 0)  # failed WriteFile
            self.assertEqual(assts[2]["weight"], 1)  # recovery EditFile
            self.assertTrue(len(assts[2]["reasoning_content"]) > 0)
            self.assertIn("TC001", assts[2]["reasoning_content"])
            self.assertEqual(assts[3]["weight"], 1)
            # arguments must be JSON strings
            self.assertIsInstance(assts[0]["tool_calls"][0]["function"]["arguments"], str)

    # TST-CORPUS-03: Rejects quarantined sessions, truncated tool args, and no-tool sessions
    def test_rejects_quarantined_truncated_and_empty_sessions(self):
        with tempfile.TemporaryDirectory() as td:
            spec, norm_fn = et.load_quarantine()

            # 1. Quarantined benchmark workspace/task
            q_log = os.path.join(td, "session_q.jsonl")
            _write_jsonl(q_log, [
                {"type": "session_start", "session_id": "sq", "task": "Solve merge_sort in /tmp/ailang_eval/merge_sort_v1/ws",
                 "workspace": "/private/var/folders/aa/bb/T/ailang_eval/merge_sort_run/ws"},
                {"type": "thinking", "step": 0, "text": "Read", "finish_reason": "tool_calls"},
                {"type": "native_tool_calls", "step": 0, "tool_calls": [
                    {"id": "c1", "tool": "ReadFile", "arguments": {"path": "benchmark/solution.ail"}},
                ]},
                {"type": "native_tool_results", "step": 0, "results": [{"tool_call_id": "c1", "exit_code": 0, "stdout": "ok"}]},
                {"type": "run_summary", "finish_reason": "stop", "error": ""},
            ])
            ep, reason = et.extract_motoko_file(q_log, spec, norm_fn)
            self.assertIsNone(ep)
            self.assertIn("quarantined", reason)

            # 2. Truncated tool args (`…(+` / `bytes)`)
            t_log = os.path.join(td, "session_trunc.jsonl")
            _write_jsonl(t_log, [
                {"type": "session_start", "session_id": "st", "task": "Implement src/clean.ail"},
                {"type": "thinking", "step": 0, "text": "Write", "finish_reason": "tool_calls"},
                {"type": "native_tool_calls", "step": 0, "tool_calls": [
                    {"id": "c1", "tool": "WriteFile", "arguments": {"path": "src/clean.ail", "content": "module src/clean…(+400 bytes)"}},
                ]},
                {"type": "native_tool_results", "step": 0, "results": [{"tool_call_id": "c1", "exit_code": 0, "stdout": "ok"}]},
                {"type": "run_summary", "finish_reason": "stop", "error": ""},
            ])
            ep2, reason2 = et.extract_motoko_file(t_log, spec, norm_fn)
            self.assertIsNone(ep2)
            self.assertEqual(reason2, "truncated_tool_args")

            # 3. No tool calls
            n_log = os.path.join(td, "session_notools.jsonl")
            _write_jsonl(n_log, [
                {"type": "session_start", "session_id": "sn", "task": "Implement src/clean.ail"},
                {"type": "thinking", "step": 0, "text": "Done.", "finish_reason": "stop"},
                {"type": "run_summary", "finish_reason": "stop", "error": ""},
            ])
            ep3, reason3 = et.extract_motoko_file(n_log, spec, norm_fn)
            self.assertIsNone(ep3)
            self.assertEqual(reason3, "no_tool_calls")

    # TST-CORPUS-03: Observatory SQLite DB extraction + delayed check failure credit assignment
    def test_observatory_db_reconstruction_and_delayed_check_weight_zero(self):
        with tempfile.TemporaryDirectory() as td:
            db_p = os.path.join(td, "observatory.db")
            con = sqlite3.connect(db_p)
            con.executescript("""
                CREATE TABLE execution_chains (id TEXT PRIMARY KEY, source_type TEXT, source_ref TEXT, status TEXT, workspace_path TEXT);
                CREATE TABLE chain_stages (id TEXT PRIMARY KEY, chain_id TEXT, stage_number INT, session_id TEXT, status TEXT);
                CREATE TABLE sessions (session_id TEXT PRIMARY KEY, workspace TEXT, started_at TEXT, ended_at TEXT, turn_count INT, chain_id TEXT, task_id TEXT);
                CREATE TABLE tasks (id TEXT PRIMARY KEY, title TEXT, description TEXT);
                CREATE TABLE chat_messages (id TEXT PRIMARY KEY, session_id TEXT, turn_number INT, role TEXT, content_text TEXT, content_thinking TEXT, content_json TEXT, timestamp TEXT);
                CREATE TABLE session_tools (tool_use_id TEXT PRIMARY KEY, session_id TEXT, tool_name TEXT, tool_input TEXT, tool_response TEXT, start_time TEXT, success INT);
            """)
            ws = "/private/var/folders/xx/yy/T/ailang_eval/custom_run/proj_ws"
            con.execute("INSERT INTO execution_chains VALUES ('ch1', 'motoko', 'custom-pkg', 'completed', ?)", (ws,))
            con.execute("INSERT INTO chain_stages VALUES ('st1', 'ch1', 1, 's_obs_1', 'completed')")
            con.execute("INSERT INTO sessions VALUES ('s_obs_1', ?, '2026-12-17T10:00:00Z', '2026-12-17T10:01:00Z', 4, 'ch1', 't1')", (ws,))
            con.execute("INSERT INTO tasks VALUES ('t1', 'Fix core.ail', 'Add helper in src/core.ail')")

            # Turn 1: EditFile succeeds on disk, then Turn 2 BashExec ailang check fails -> Turn 1 gets weight=0!
            con.execute("INSERT INTO chat_messages VALUES ('m1', 's_obs_1', 1, 'assistant', 'edit 1', 'Draft change', ?, 't1')",
                        (json.dumps([{"type": "tool_use", "tool_use": {"id": "tu1", "name": "EditFile", "input": {"path": f"{ws}/src/core.ail", "edits": [{"old": "1", "new": "\"bad\""}]}}}]),))
            con.execute("INSERT INTO chat_messages VALUES ('m2', 's_obs_1', 2, 'user', 'tool results', '', ?, 't2')",
                        (json.dumps([{"type": "tool_result", "tool_result": {"tool_use_id": "tu1", "content": "Wrote edit", "is_error": False}}]),))
            con.execute("INSERT INTO chat_messages VALUES ('m3', 's_obs_1', 3, 'assistant', 'check', 'Verify build', ?, 't3')",
                        (json.dumps([{"type": "tool_use", "tool_use": {"id": "tu2", "name": "BashExec", "input": {"cmd": "ailang", "args": ["check", "src/core.ail"]}}}]),))
            con.execute("INSERT INTO chat_messages VALUES ('m4', 's_obs_1', 4, 'user', 'tool results', '', ?, 't4')",
                        (json.dumps([{"type": "tool_result", "tool_result": {"tool_use_id": "tu2", "content": "Error: TC001 type mismatch", "is_error": True}}]),))
            con.execute("INSERT INTO chat_messages VALUES ('m5', 's_obs_1', 5, 'assistant', 'fix', '', ?, 't5')",
                        (json.dumps([{"type": "tool_use", "tool_use": {"id": "tu3", "name": "WriteFile", "input": {"path": f"{ws}/src/core.ail", "content": "module src/core\nexport pure func f() -> int = 2"}}}]),))
            con.execute("INSERT INTO chat_messages VALUES ('m6', 's_obs_1', 6, 'user', 'tool results', '', ?, 't6')",
                        (json.dumps([{"type": "tool_result", "tool_result": {"tool_use_id": "tu3", "content": "ailang check: OK", "is_error": False}}]),))
            con.execute("INSERT INTO chat_messages VALUES ('m7', 's_obs_1', 7, 'assistant', 'All verified.', 'Check succeeded.', ?, 't7')",
                        (json.dumps([{"type": "text", "text": "All verified."}]),))

            # Quarantined session in same DB (must be excluded)
            con.execute("INSERT INTO sessions VALUES ('s_ban', '/Users/bob/repo/benchmarks/frontier_refs/foo', '2026-12-17', '2026-12-17', 2, NULL, NULL)")
            con.execute("INSERT INTO chat_messages VALUES ('mb1', 's_ban', 1, 'user', 'Solve frontier ref', '', '[]', 't1')")
            con.execute("INSERT INTO session_tools VALUES ('tb1', 's_ban', 'ReadFile', '{\"path\":\"benchmarks/frontier_refs/x.ail\"}', 'ok', 't1', 1)")
            con.commit()
            con.close()

            spec, norm_fn = et.load_quarantine()
            eps, stats = et.extract_observatory_db(db_p, spec, norm_fn)
            self.assertEqual(len(eps), 1)
            ep = eps[0]
            self.assertEqual(ep["bucket"], "telemetry_observatory")
            self.assertEqual(ep["source_path"], "src/core.ail")
            self.assertNotIn("/private/var/folders", json.dumps(ep))
            assts = [m for m in ep["messages"] if m["role"] == "assistant"]
            self.assertEqual(assts[0]["weight"], 0)  # EditFile followed by failing check
            self.assertEqual(assts[1]["weight"], 1)  # BashExec check
            self.assertEqual(assts[2]["weight"], 1)  # recovery WriteFile
            self.assertTrue(len(assts[2]["reasoning_content"]) > 0)
            self.assertEqual(assts[3]["weight"], 1)

    # TST-CORPUS-03: Windows backslash path sanitization + real Motoko v2 fixture with --verify-compile
    def test_windows_path_normalization_and_real_v2_fixture_compile(self):
        self.assertEqual(et.sanitize_path_str(r"C:\Users\alice\dev\my_pkg\src\vec.ail"), "src/vec.ail")
        self.assertEqual(et.sanitize_path_str(r"pkg\sunholo\core.ail"), "pkg/sunholo/core.ail")
        fixture = os.path.join(os.path.dirname(HERE), "..", "internal", "executor", "motoko", "testdata", "session_motoko_main_success.jsonl")
        if os.path.isfile(fixture) and os.path.isfile(et.DEFAULT_AILANG):
            with tempfile.TemporaryDirectory() as td:
                copied = os.path.join(td, "session_real_v2.jsonl")
                out_jsonl = os.path.join(td, "out.jsonl")
                with open(fixture, encoding="utf-8") as src, open(copied, "w", encoding="utf-8") as dst:
                    dst.write(src.read())
                rc = et.main(["--motoko-glob", copied, "--out", out_jsonl, "--verify-compile"])
                self.assertEqual(rc, 0)
                with open(out_jsonl, encoding="utf-8") as f:
                    rows = [json.loads(ln) for ln in f if ln.strip()]
                self.assertEqual(len(rows), 1)
                self.assertEqual(rows[0]["source_path"], "hello.ail")
                self.assertTrue(all(m.get("reasoning_content") for m in rows[0]["messages"] if m["role"] == "assistant" and m.get("weight", 1) == 1))
                # build_dataset Stage 2 wrapper extract_all_telemetry
                eps2 = et.extract_all_telemetry(motoko_files=[copied], observatory_db=None, system_prompt="sys", qspec=et.load_quarantine()[0])
                self.assertEqual(len(eps2), 1)
                self.assertEqual(eps2[0]["messages"][0]["content"], "sys")


if __name__ == "__main__":
    unittest.main()
