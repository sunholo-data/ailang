#!/usr/bin/env python3
"""Unit tests for tools/finetune/split_long_modules.py (# TST-FT7-03)."""
import json
import os
import sys
import tempfile
import unittest

HERE = os.path.dirname(os.path.abspath(__file__))
if HERE not in sys.path:
    sys.path.insert(0, HERE)

import split_long_modules as slm  # noqa: E402


def _make_func(name, body_lines, prefix_kw="pure func", doc=None, ret="int"):
    lines = list(doc or [])
    lines.append(f"{prefix_kw} {name}(x: int) -> {ret} {{")
    lines.extend(f"  let v{i} = x + {i};" for i in range(body_lines))
    lines.extend(["  x", "}"])
    return "\n".join(lines)


def _long_module_code():
    return "\n".join([
        "-- Demo module for splitter tests",
        "module demo/long_mod",
        "",
        "import std/io (println)",
        "import std/list (",
        "  length,",
        "  map",
        ")",
        "",
        "type Pair = { a: int, b: int }",
        "export type Mode = Fast | Safe",
        "",
        "-- Oldest helper that should be windowed out first.",
        _make_func("oldestHelper", 55, prefix_kw="func"),
        "",
        _make_func("middleHelper", 55, prefix_kw="pure func"),
        "",
        "// Recent helper kept in windowed prefix.",
        _make_func("recentHelper", 40, prefix_kw="export func", ret="int ! {IO}"),
        "",
        "-- Target doc line 1",
        "-- Target doc line 2",
        _make_func("targetOne", 18, prefix_kw="export pure func", ret="{ val: int }"),
        "",
        "// Target two doc",
        _make_func("targetTwo", 18, prefix_kw="func"),
        "",
        "let topConst: int = 42",
    ])


def _run_cli(records, extra_args=()):
    with tempfile.TemporaryDirectory() as td:
        in_p = os.path.join(td, "in.jsonl")
        out_p = os.path.join(td, "out.jsonl")
        rep_p = os.path.join(td, "rep.json")
        with open(in_p, "w", encoding="utf-8") as f:
            for r in records:
                f.write(json.dumps(r) + "\n")
        slm.main(["--in", in_p, "--out", out_p, "--report", rep_p, *extra_args])
        with open(out_p, encoding="utf-8") as f:
            out = [json.loads(ln) for ln in f]
        with open(rep_p, encoding="utf-8") as f:
            rep = json.load(f)
        return out, rep


class SplitLongModulesTest(unittest.TestCase):
    def test_declaration_chunking_prefix_windowing_and_verbatim_code(self):
        code = _long_module_code()
        self.assertGreater(len(code.splitlines()), 160)
        slices = slm.slice_module(
            code=code,
            path="/repo/dev/ailang/demo/long_mod.ail",
            group=7,
            split="train",
            min_target_lines=25,
            max_target_lines=110,
            max_prefix_lines=150,
        )
        self.assertGreaterEqual(len(slices), 2)
        last = slices[-1]
        for key in ("id", "hash", "group", "split", "path", "kind", "prompt_mode", "task", "code"):
            self.assertIn(key, last)
        self.assertEqual(last["kind"], "long_split")
        self.assertEqual(last["prompt_mode"], "none")
        self.assertEqual(last["group"], "7")
        self.assertEqual(last["split"], "train")
        self.assertIn(last["code"], code)
        n_target = len(last["code"].splitlines())
        self.assertGreaterEqual(n_target, 25)
        self.assertLessEqual(n_target, 110)
        self.assertIn("-- Target doc line 1", last["code"])
        self.assertIn("export pure func targetOne(x: int) -> { val: int }", last["task"])
        self.assertIn("func targetTwo(x: int) -> int", last["task"])
        self.assertNotIn("```", last["code"])
        self.assertIn("no markdown fences", last["task"].lower())
        prefix = last["task"].split("Module prefix:\n\n", 1)[1]
        self.assertLessEqual(len(prefix.splitlines()), 150)
        for must_keep in ("module demo/long_mod", "import std/list (", "type Pair", "export type Mode", "recentHelper"):
            self.assertIn(must_keep, prefix)
        self.assertNotIn("oldestHelper", prefix)

    def test_group_split_preservation_and_max_per_group_cap(self):
        code_a = _long_module_code() + "\n\n" + _make_func("extraA", 35) + "\n\n" + _make_func("extraB", 35)
        code_b = _long_module_code().replace("demo/long_mod", "demo/long_mod_b")
        code_test = _long_module_code().replace("demo/long_mod", "demo/test_mod")
        records = [
            {"path": "/a/one.ail", "group": 42, "split": "train", "code": code_a},
            {"path": "/a/two.ail", "group": 42, "split": "train", "code": code_b},
            {"path": "/a/test.ail", "group": 99, "split": "test", "code": code_test},
        ]
        out, _ = _run_cli(records, ["--max-per-group", "4", "--seed", "17"])
        g42 = [r for r in out if r["group"] == "42"]
        g99 = [r for r in out if r["group"] == "99"]
        self.assertEqual(len(g42), 4)
        self.assertTrue(all(r["split"] == "train" for r in g42))
        self.assertGreaterEqual(len(g99), 1)
        self.assertTrue(all(r["split"] == "test" for r in g99))

    def test_heldout_safety_paths_groups_and_vN_variants(self):  # TST-FT7-03
        long_code = _long_module_code()
        records = [
            {"path": "/repo/benchmarks/prompt_injection/expected_ailang_safe.ail", "group": 1, "split": "train", "code": long_code},
            {"path": "/repo/pkg/graph_bfs.ail", "group": 2, "split": "train", "code": long_code},
            {"path": "/repo/benchmarks/retired/run_length_encode/sol.ail", "group": 3, "split": "train", "code": long_code},
            {"path": "/repo/pkg/merge_sort_v3.ail", "group": 4, "split": "train", "code": long_code},
            {"path": "/repo/pkg/safe_helper.ail", "group": "bench:pipeline_v2", "split": "train", "code": long_code},
            {"path": "/repo/pkg/merge_sort_helper.ail", "group": 5, "split": "train", "code": long_code},
        ]
        out, rep = _run_cli(records)
        self.assertEqual(rep["heldout_excluded"], 5)
        self.assertTrue(out)
        self.assertEqual({r["path"] for r in out}, {"/repo/pkg/merge_sort_helper.ail"})

    def test_short_modules_are_skipped(self):
        short_150 = "\n".join(f"-- line {i}" for i in range(150))
        short_40 = _make_func("tiny", 35)
        records = [
            {"path": "/a/exact150.ail", "group": 10, "split": "train", "code": short_150},
            {"path": "/a/short40.ail", "group": 11, "split": "train", "code": short_40},
            {"path": "/a/long.ail", "group": 12, "split": "train", "code": _long_module_code()},
        ]
        out, rep = _run_cli(records)
        self.assertEqual(rep["skipped_short"], 2)
        self.assertEqual({r["group"] for r in out}, {"12"})


if __name__ == "__main__":
    unittest.main()
