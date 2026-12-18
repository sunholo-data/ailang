#!/usr/bin/env python3
"""Unit tests for tools/finetune/synth_pkg_cli.py (TST-CORPUS-04)."""
import json
import os
import sys
import tempfile
import unittest

HERE = os.path.dirname(os.path.abspath(__file__))
REPO = os.path.abspath(os.path.join(HERE, "..", ".."))
if HERE not in sys.path:
    sys.path.insert(0, HERE)

import extract_telemetry as et  # noqa: E402
import synth_pkg_cli as spc  # noqa: E402


def _make_clean_package(root: str, pkg_name: str = "acme/greeter"):
    pkg = os.path.join(root, "greeter")
    os.makedirs(os.path.join(pkg, "src"), exist_ok=True)
    with open(os.path.join(pkg, "ailang.toml"), "w", encoding="utf-8") as f:
        f.write(
            f'[package]\nname = "{pkg_name}"\nversion = "0.1.0"\nedition = "1"\n\n'
            f'[exports]\nmodules = ["{pkg_name}/types", "{pkg_name}/service"]\n\n'
            f'[effects]\nmax = []\n'
        )
    with open(os.path.join(pkg, "ailang.lock"), "w", encoding="utf-8") as f:
        json.dump({"schema": "ailang.lock/v1", "schema_version": "1.0.0", "packages": []}, f)
    with open(os.path.join(pkg, "types.ail"), "w", encoding="utf-8") as f:
        f.write(f"module {pkg_name}/types\n\nexport pure func greeting() -> string = \"Hello\"\n")
    with open(os.path.join(pkg, "service.ail"), "w", encoding="utf-8") as f:
        f.write(
            f"module {pkg_name}/service\n\n"
            "import ./types (greeting)\n\n"
            "export pure func greet(name: string) -> string {\n"
            "  \"${greeting()}, ${name}!\"\n"
            "}\n\n"
            "export pure func countScore(x: int) -> int {\n"
            "  x * 2 + 1\n"
            "}\n"
        )
    return pkg


class SynthPkgCliTest(unittest.TestCase):
    # TST-CORPUS-04: Multi-package ReadFile(dep) -> ReadFile(target) -> EditFile -> ailang check --package
    def test_synth_pkg_edit_with_sibling_dep_and_zero_benchmark_paths(self):
        if not os.path.isfile(et.DEFAULT_AILANG):
            self.skipTest("ailang binary unavailable")
        with tempfile.TemporaryDirectory() as td:
            _make_clean_package(td)
            # Also plant a quarantined benchmark package that MUST be skipped
            ban_pkg = os.path.join(td, "benchmarks", "frontier_refs")
            os.makedirs(ban_pkg, exist_ok=True)
            with open(os.path.join(ban_pkg, "ailang.toml"), "w", encoding="utf-8") as f:
                f.write('[package]\nname = "benchmarks/frontier_refs"\nversion = "0.1.0"\nedition = "1"\n')
            with open(os.path.join(ban_pkg, "sol.ail"), "w", encoding="utf-8") as f:
                f.write("module benchmarks/frontier_refs/sol\nexport pure func f() -> int = 1\n")

            spec, norm_fn = et.load_quarantine()
            eps = spc.synthesize_pkg_episodes([td], spec, norm_fn, et.DEFAULT_SYSTEM_PROMPT, et.DEFAULT_AILANG, max_per_pkg=4)
            self.assertGreaterEqual(len(eps), 2)
            for ep in eps:
                self.assertEqual(ep["bucket"], "synth_pkg_edit")
                self.assertEqual(ep["family_group"], "pkg:acme/greeter")
                self.assertNotIn("benchmark/solution.ail", json.dumps(ep))
                self.assertNotIn("frontier_refs", json.dumps(ep))
                # Verify sibling types.ail was read when editing service.ail
                tool_args = [
                    tc["function"]["arguments"]
                    for m in ep["messages"] if m["role"] == "assistant"
                    for tc in (m.get("tool_calls") or [])
                ]
                tool_names = [
                    tc["function"]["name"]
                    for m in ep["messages"] if m["role"] == "assistant"
                    for tc in (m.get("tool_calls") or [])
                ]
                self.assertIn("ReadFile", tool_names)
                self.assertIn("EditFile", tool_names)
                self.assertIn("BashExec", tool_names)
                if ep["source_path"] == "service.ail":
                    self.assertTrue(any("types.ail" in a for a in tool_args))
                # Last check tool output must have exit_code: 0
                tool_msgs = [m for m in ep["messages"] if m["role"] == "tool"]
                self.assertIn('"exit_code": 0', tool_msgs[-1]["content"])
                # Verify weight=0 on intermediate fault edit if present, weight=1 on final fix
                assts = [m for m in ep["messages"] if m["role"] == "assistant"]
                self.assertEqual(assts[-1]["weight"], 1)
                self.assertTrue(all(m["reasoning_content"] for m in assts if m["weight"] == 1))

    # TST-CORPUS-04: CLI discovery episodes grounded in real ailang docs / iface -compact + zero solution.ail
    def test_synth_cli_discovery_grounded_outputs_and_no_solution_path(self):
        if not os.path.isfile(et.DEFAULT_AILANG):
            self.skipTest("ailang binary unavailable")
        with tempfile.TemporaryDirectory() as td:
            _make_clean_package(td)
            out_jsonl = os.path.join(td, "synth.jsonl")
            rc = spc.main([
                "--pkg-roots", td,
                "--std-dir", os.path.join(REPO, "std"),
                "--out", out_jsonl,
                "--max-per-pkg", "2",
                "--max-cli-episodes", "6",
            ])
            self.assertEqual(rc, 0)
            with open(out_jsonl, encoding="utf-8") as f:
                rows = [json.loads(ln) for ln in f if ln.strip()]
            cli_rows = [r for r in rows if r["bucket"] == "synth_cli_discovery"]
            self.assertGreaterEqual(len(cli_rows), 4)
            for ep in cli_rows:
                self.assertNotIn("benchmark/solution.ail", json.dumps(ep))
                self.assertEqual(len(ep["norm_sha256"]), 64)
                first_asst = next(m for m in ep["messages"] if m["role"] == "assistant")
                first_call = first_asst["tool_calls"][0]["function"]
                self.assertEqual(first_call["name"], "BashExec")
                args_d = json.loads(first_call["arguments"])
                self.assertEqual(args_d["cmd"], "ailang")
                self.assertTrue(args_d["args"][0] in ("docs", "iface"))
                first_tool = next(m for m in ep["messages"] if m["role"] == "tool")
                self.assertIn('"exit_code": 0', first_tool["content"])
                self.assertTrue(len(json.loads(first_tool["content"])["stdout"].strip()) > 0)

            # build_dataset Stage 3 wrapper synthesize_all
            all_eps = spc.synthesize_all(pkg_roots=[td], std_dir=os.path.join(REPO, "std"), examples_dir="", system_prompt="sys", qspec=et.load_quarantine()[0], max_per_pkg=1, max_cli_episodes=4)
            self.assertTrue(any(r["bucket"] == "synth_pkg_edit" for r in all_eps))
            self.assertTrue(any(r["bucket"] == "synth_cli_discovery" for r in all_eps))

        # Verify synth_pkg_cli.py source itself contains zero occurrences of benchmark/solution.ail
        with open(os.path.join(HERE, "synth_pkg_cli.py"), encoding="utf-8") as f:
            self.assertNotIn("benchmark/solution.ail", f.read())


if __name__ == "__main__":
    unittest.main()
