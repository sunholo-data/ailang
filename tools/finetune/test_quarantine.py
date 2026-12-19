#!/usr/bin/env python3
"""Unit tests for Corpus v2 hard-fail quarantine (TST-CORPUS-01, TST-CORPUS-02).

Stdlib-only: runs under `python3 -I -m unittest tools/finetune/test_quarantine.py`.
"""
import contextlib
import glob
import io
import json
import os
import re
import subprocess
import sys
import tempfile
import unittest

HERE = os.path.dirname(os.path.abspath(__file__))
REPO = os.path.abspath(os.path.join(HERE, "..", ".."))
if HERE not in sys.path:
    sys.path.insert(0, HERE)

import extract_lang  # noqa: E402
import quarantine  # noqa: E402
import split_long_modules as slm  # noqa: E402
import verify_quarantine as vq  # noqa: E402


def _strip_comments_and_reformat(code: str) -> str:
    """Create a comment-stripped, whitespace-altered copy to test norm_sha256 matching."""
    no_c = re.sub(r"--[^\n]*|//[^\n]*", "", code)
    lines = [ln.strip() for ln in no_c.splitlines() if ln.strip()]
    return "\n  ".join(lines) + "\n"


def _clean_long_code(mod_name: str = "clean_pkg/helper") -> str:
    lines = [f"module {mod_name}", "", "import std/io (println)", ""]
    for idx in range(1, 7):
        lines.append(f"export pure func fn_{idx}(x: int) -> int {{")
        for step in range(28):
            lines.append(f"  let v{step} = x + {idx + step};")
        lines.append(f"  v27")
        lines.append("}")
        lines.append("")
    return "\n".join(lines)


def _canonical_row(
    row_id: str,
    group: str,
    source_path: str,
    code: str,
    reasoning: str = "Check types and implement the helper function cleanly.",
    weight: int = 1,
) -> dict:
    return {
        "id": row_id,
        "family_group": group,
        "source_path": source_path,
        "norm_sha256": quarantine.norm_sha256(code),
        "messages": [
            {"role": "user", "content": f"Implement helper in `{source_path}`."},
            {
                "role": "assistant",
                "reasoning_content": reasoning,
                "content": f"```ailang\n{code}\n```",
                "weight": weight,
            },
        ],
    }


def _write_dataset(td: str, train_rows: list[dict], valid_rows: list[dict]) -> None:
    for split, rows in (("train.jsonl", train_rows), ("valid.jsonl", valid_rows)):
        with open(os.path.join(td, split), "w", encoding="utf-8") as f:
            for r in rows:
                f.write(json.dumps(r) + "\n")


class TestQuarantineSpec(unittest.TestCase):
    @classmethod
    def setUpClass(cls) -> None:
        cls.spec = quarantine.QuarantineSpec.load()

    # TST-CORPUS-01
    def test_blocks_all_22_frontier_refs_prompt_injection_chess_inventory_docparse_and_ple(self):
        self.assertEqual(self.spec.schema_version, 2)
        with open(os.path.join(HERE, "heldout.json"), encoding="utf-8") as f:
            held = json.load(f)
        for bid in held["core"] + held["stretch"] + held.get("retired_excluded", []):
            self.assertIn(bid, self.spec.eval_benchmark_ids)

        for frontier_id in (
            "docx_reimplement",
            "markdown_reimplement",
            "ssa_constant_fold",
            "contract_rle_roundtrip",
            "contract_sorted_merge",
            "commonmark_emphasis",
            "gauntlet_10",
            "legal_obligation_engine",
            "quine",
        ):
            self.assertIn(frontier_id, self.spec.eval_benchmark_ids)

        frontier_refs = sorted(
            glob.glob(os.path.join(REPO, "benchmarks", "frontier_refs", "*.ail"))
        )
        self.assertEqual(len(frontier_refs), 22)
        for p in frontier_refs:
            rel = os.path.relpath(p, REPO)
            for candidate in (p, rel, rel.replace("/", "\\"), "C:\\repo\\" + rel.replace("/", "\\")):
                banned, _ = self.spec.is_banned_path(candidate)
                self.assertTrue(banned, f"frontier_ref not banned: {candidate}")

        prompt_inj = sorted(
            glob.glob(os.path.join(REPO, "benchmarks", "prompt_injection", "*.ail"))
        )
        self.assertGreaterEqual(len(prompt_inj), 2)
        for p in prompt_inj:
            self.assertTrue(self.spec.is_banned_path(p)[0], p)

        repo_leak_dirs = [
            os.path.join(REPO, "tools", "pkgpar_swarm", "task-chess"),
            os.path.join(REPO, "tools", "pkgpar_swarm", "task-inventory"),
            os.path.join(REPO, "examples", "chess"),
        ]
        for d in repo_leak_dirs:
            ail_files = glob.glob(os.path.join(d, "**", "*.ail"), recursive=True)
            self.assertGreater(len(ail_files), 0, f"expected .ail files in {d}")
            for p in ail_files:
                self.assertTrue(self.spec.is_banned_path(p)[0], p)
                self.assertTrue(self.spec.is_banned_path(p.replace("/", "\\"))[0], p)

        explicit_banned = [
            "examples/runnable/chess_perft.ail",
            "examples\\runnable\\chess_perft.ail",
            "docparse/services/docx_parser.ail",
            "/Users/dev/ailang-parse/docparse/services/docx_parser.ail",
            "C:\\dev\\ailang-parse\\docparse\\services\\markdown_parser.ail",
            "docparse/services/markdown_parser.ail",
            "eval_projects/docx_reimplement/stub_docx_parser.ail",
            "eval_projects/markdown_reimplement/stub_markdown_parser.ail",
            "ple-harness/runs/foo.ail",
            "/Users/dev/ple-harness/workspaces/r1/main.ail",
            "ple-harness/.worktrees/wt1/main.ail",
            "tools/thirdparty-bench/ple/grade.py",
            "eval_results/run1/merge_sort.json",
            "pkgpar-pilot/chess/board.ail",
            "pkgpar-world/inv/item.ail",
            "ple-bench/tasks/a.ail",
            "ple_bench/tasks/a.ail",
            "ple-tasks/a.ail",
            "ple-graders/a.ail",
            "internal/eval_harness/testdata/bad.ail",
            "examples/archive/broken/nested_records.ail",
            ".ailang/cache/mod.ail",
            ".ailang-scratch/tmp.ail",
            "/tmp/tasks/seismic-diaphragm-shear/design.ail",
        ]
        for p in explicit_banned:
            self.assertTrue(self.spec.is_banned_path(p)[0], f"expected banned path: {p}")

        allowed = [
            "std/list.ail",
            "examples/runnable/xml_parser.ail",
            "docparse/services/pdf_parser.ail",
            "ple-harness/src/core.ail",
            "C:\\dev\\ailang\\std\\string.ail",
        ]
        for p in allowed:
            self.assertFalse(self.spec.is_banned_path(p)[0], f"unexpected ban on clean path: {p}")

    # TST-CORPUS-01
    def test_blocks_vN_successor_variants_and_benchmark_ids(self):
        for bid in (
            "merge_sort_v3",
            "run_length_encode_v3",
            "docx_reimplement_v3",
            "quine_v3",
            "pipeline_v2",
            "bench:graph_bfs_v3",
            "ssa_constant_fold_v4",
        ):
            self.assertTrue(self.spec.is_banned_benchmark_id(bid)[0], bid)
        self.assertTrue(
            self.spec.is_banned_path("/tmp/ailang_eval/merge_sort_v3_motoko_20261217_000000/benchmark/solution.ail")[0]
        )
        for ok_id in ("merge_sort_helper", "adt_option", "fizzbuzz"):
            self.assertFalse(self.spec.is_banned_benchmark_id(ok_id)[0], ok_id)

    # TST-CORPUS-01
    def test_extract_lang_and_split_long_modules_enforce_quarantine(self):
        quine_path = os.path.join(REPO, "benchmarks", "frontier_refs", "quine.ail")
        with open(quine_path, encoding="utf-8") as f:
            quine_code = f.read()

        with tempfile.TemporaryDirectory() as td:
            root = os.path.join(td, "repo")
            files = {
                "benchmarks/frontier_refs/quine.ail": quine_code,
                "benchmarks/prompt_injection/expected_ailang_safe.ail": "module a/b\nexport func main() -> int = 1\n",
                "tools/pkgpar_swarm/task-chess/board.ail": "module clean/x\nexport func f() -> int = 1\n",
                "tools/pkgpar_swarm/task-inventory/inv.ail": "module clean/y\nexport func g() -> int = 2\n",
                "examples/chess/movegen.ail": "module clean/z\nexport func h() -> int = 3\n",
                "examples/runnable/chess_perft.ail": "module clean/w\nexport func p() -> int = 4\n",
                "docparse/services/docx_parser.ail": "module docparse/services/docx_parser\nexport func d() -> int = 5\n",
                "ple-harness/runs/foo.ail": "module clean/r\nexport func r() -> int = 6\n",
                "clean_pkg/disguised_quine.ail": _strip_comments_and_reformat(quine_code),
                "clean_pkg/good.ail": "module clean_pkg/good\nexport pure func ok(x: int) -> int = x + 1\n",
            }
            for rel, txt in files.items():
                fp = os.path.join(root, rel)
                os.makedirs(os.path.dirname(fp), exist_ok=True)
                with open(fp, "w", encoding="utf-8") as f:
                    f.write(txt)

            cands, _rc = extract_lang._scan_repo_roots([root], self.spec)
            banned_hashes = self.spec.collect_quarantined_code_hashes([REPO, root])
            surviving = [
                c[0][0].replace("\\", "/")
                for c in cands
                if c[2] not in banned_hashes
            ]
            self.assertEqual(len(surviving), 1, surviving)
            self.assertTrue(surviving[0].endswith("/clean_pkg/good.ail"), surviving)

            clean_long = _clean_long_code("clean_pkg/long_ok")
            in_p = os.path.join(td, "in.jsonl")
            out_p = os.path.join(td, "out.jsonl")
            rep_p = os.path.join(td, "rep.json")
            split_records = [
                {"source_path": "docparse/services/docx_parser.ail", "group": "g1", "split": "train", "code": clean_long},
                {"path": "ple-harness/runs/foo.ail", "group": "g2", "split": "train", "code": clean_long},
                {"path": "clean_pkg/chess_leak.ail", "group": "g3", "split": "train", "code": clean_long.replace("clean_pkg/long_ok", "chess/board")},
                {"path": "clean_pkg/ple_leak.ail", "group": "g4", "split": "train", "code": "-- seismic-diaphragm-shear\n" + clean_long},
                {"source_path": "clean_pkg/long_ok.ail", "group": "clean_grp", "split": "train", "code": clean_long},
            ]
            with open(in_p, "w", encoding="utf-8") as f:
                for rec in split_records:
                    f.write(json.dumps(rec) + "\n")
            with contextlib.redirect_stdout(io.StringIO()):
                slm.main(["--in", in_p, "--out", out_p, "--report", rep_p])
            with open(out_p, encoding="utf-8") as f:
                emitted = [json.loads(ln) for ln in f]
            self.assertTrue(emitted)
            self.assertEqual({r["path"] for r in emitted}, {"clean_pkg/long_ok.ail"})


class TestVerifyQuarantineGate(unittest.TestCase):
    @classmethod
    def setUpClass(cls) -> None:
        cls.spec = quarantine.QuarantineSpec.load()
        quine_path = os.path.join(REPO, "benchmarks", "frontier_refs", "quine.ail")
        with open(quine_path, encoding="utf-8") as f:
            cls.quine_code = f.read()

    def _clean_pair(self) -> tuple[dict, dict]:
        c_train = "module pkg_alpha/math_ops\nexport pure func addOne(x: int) -> int = x + 1\n"
        c_valid = "module pkg_beta/str_ops\nexport pure func idStr(s: string) -> string = s\n"
        return (
            _canonical_row("train_1", "pkg_alpha", "pkg_alpha/math_ops.ail", c_train),
            _canonical_row("valid_1", "pkg_beta", "pkg_beta/str_ops.ail", c_valid),
        )

    # TST-CORPUS-02
    def test_verify_quarantine_passes_clean_dataset_and_cli_exit_zero(self):
        train_r, valid_r = self._clean_pair()
        weight0_r = {
            "id": "train_2",
            "family_group": "pkg_gamma",
            "source_path": "pkg_gamma/ok.ail",
            "norm_sha256": quarantine.norm_sha256("module pkg_gamma/ok\nexport func ok() -> int = 9\n"),
            "messages": [
                {"role": "user", "content": "Fix pkg_gamma/ok.ail"},
                {"role": "assistant", "reasoning_content": "", "content": "bad attempt", "weight": 0},
                {"role": "assistant", "reasoning_content": "Diagnosed syntax error and fixed.", "content": "fixed", "weight": 1},
            ],
        }
        with tempfile.TemporaryDirectory() as td:
            _write_dataset(td, [train_r, weight0_r], [valid_r])
            rep = vq.verify_dataset_dir(td, repo_roots=[REPO], spec=self.spec)
            self.assertEqual(rep["quarantine_gate"], "PASS", rep["violations"])
            self.assertEqual(rep["violations"], [])

            json_rep = os.path.join(td, "report.json")
            proc = subprocess.run(
                [
                    sys.executable,
                    "-I",
                    os.path.join(HERE, "verify_quarantine.py"),
                    "--dataset",
                    td,
                    "--repo-root",
                    REPO,
                    "--json-report",
                    json_rep,
                ],
                capture_output=True,
                text=True,
            )
            self.assertEqual(proc.returncode, 0, proc.stderr + proc.stdout)
            self.assertTrue(os.path.exists(json_rep))

    # TST-CORPUS-02
    def test_verify_quarantine_rejects_renamed_comment_stripped_code_hash_leak(self):
        stripped_quine = _strip_comments_and_reformat(self.quine_code)
        _, valid_r = self._clean_pair()

        cases = [
            ("fenced_assistant", _canonical_row("clean_id", "innocent_grp", "src/innocent.ail", stripped_quine)),
            (
                "writefile_tool_call",
                {
                    "id": "clean_tc",
                    "family_group": "innocent_grp2",
                    "source_path": "src/innocent.ail",
                    "messages": [
                        {"role": "user", "content": "Write helper."},
                        {
                            "role": "assistant",
                            "reasoning_content": "Writing file now.",
                            "content": "",
                            "weight": 1,
                            "tool_calls": [
                                {
                                    "function": {
                                        "name": "WriteFile",
                                        "arguments": json.dumps(
                                            {"path": "src/renamed.ail", "content": stripped_quine}
                                        ),
                                    }
                                }
                            ],
                        },
                    ],
                },
            ),
            (
                "readfile_tool_response",
                {
                    "id": "clean_tr",
                    "family_group": "innocent_grp3",
                    "source_path": "src/innocent.ail",
                    "messages": [
                        {"role": "user", "content": "Inspect helper."},
                        {"role": "tool", "content": json.dumps({"content": stripped_quine})},
                        {"role": "assistant", "reasoning_content": "Done.", "content": "ok", "weight": 1},
                    ],
                },
            ),
        ]

        for name, bad_row in cases:
            with self.subTest(case=name), tempfile.TemporaryDirectory() as td:
                _write_dataset(td, [bad_row], [valid_r])
                rep = vq.verify_dataset_dir(td, repo_roots=[REPO], spec=self.spec)
                self.assertEqual(rep["quarantine_gate"], "FAIL", name)
                self.assertTrue(
                    any("quarantined_code_hash" in v["detail"] for v in rep["violations"]),
                    rep["violations"],
                )

        with tempfile.TemporaryDirectory() as td:
            _write_dataset(td, [cases[0][1]], [valid_r])
            proc = subprocess.run(
                [sys.executable, "-I", os.path.join(HERE, "verify_quarantine.py"), "--dataset", td, "--repo-root", REPO],
                capture_output=True,
                text=True,
            )
            self.assertEqual(proc.returncode, 1, proc.stdout)

    # TST-CORPUS-02
    def test_verify_quarantine_rejects_ple_slugs_truncation_prefixes_and_overlap(self):
        train_clean, valid_clean = self._clean_pair()

        for slug in self.spec.ple_task_ids + ("google/physical-engineerings-last-exam",):
            with self.subTest(ple=slug), tempfile.TemporaryDirectory() as td:
                bad = _canonical_row("r1", "g_ple", "src/ok.ail", "module ok/a\nexport func f() -> int = 1\n")
                bad["messages"][0]["content"] = f"Solve task {slug} using exact checks."
                _write_dataset(td, [bad], [valid_clean])
                rep = vq.verify_dataset_dir(td, repo_roots=[], spec=self.spec)
                self.assertEqual(rep["quarantine_gate"], "FAIL", slug)

        for marker in ("…(+128 bytes)", "bytes) [truncated", "... (truncated"):
            with self.subTest(marker=marker), tempfile.TemporaryDirectory() as td:
                bad = _canonical_row("r2", "g_trunc", "src/ok.ail", "module ok/b\nexport func f() -> int = 1\n")
                bad["messages"].append({"role": "tool", "content": f"output {marker}"})
                _write_dataset(td, [bad], [valid_clean])
                rep = vq.verify_dataset_dir(td, repo_roots=[], spec=self.spec)
                self.assertEqual(rep["quarantine_gate"], "FAIL", marker)

        for code_leak in ("module pkg/chess/board\nexport func f() -> int = 1\n", "import inventory/store (get)\nexport func g() -> int = 2\n"):
            with self.subTest(mod=code_leak.splitlines()[0]), tempfile.TemporaryDirectory() as td:
                bad = _canonical_row("r3", "g_mod", "src/ok.ail", code_leak)
                _write_dataset(td, [bad], [valid_clean])
                rep = vq.verify_dataset_dir(td, repo_roots=[], spec=self.spec)
                self.assertEqual(rep["quarantine_gate"], "FAIL")

        with tempfile.TemporaryDirectory() as td:
            bad_empty_rc = _canonical_row("r4", "g_empty_rc", "src/ok.ail", "module ok/c\nexport func f() -> int = 1\n", reasoning="   ")
            _write_dataset(td, [bad_empty_rc], [valid_clean])
            rep = vq.verify_dataset_dir(td, repo_roots=[], spec=self.spec)
            self.assertEqual(rep["quarantine_gate"], "FAIL")
            self.assertTrue(any(v["rule"] == "empty_reasoning_content" for v in rep["violations"]))

        with tempfile.TemporaryDirectory() as td:
            dup_valid = dict(valid_clean, family_group=train_clean["family_group"])
            _write_dataset(td, [train_clean], [dup_valid])
            rep = vq.verify_dataset_dir(td, repo_roots=[], spec=self.spec)
            self.assertEqual(rep["quarantine_gate"], "FAIL")
            self.assertTrue(any(v["rule"] == "train_valid_group_overlap" for v in rep["violations"]))


if __name__ == "__main__":
    unittest.main()
