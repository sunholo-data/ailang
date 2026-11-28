#!/usr/bin/env python3
"""Unit tests for the fine-tune round 6 tooling: build_mix5.py --prompt/--reference/--tokenizer,
gate6.py and stdlib_reference.py (design_docs/planned/v1_1_0/m-finetune-round6-useful-12b.md,
TST-FT6-03/04/05). Stdlib only: runs under python3 and the fine-tune venv alike."""
import collections
import contextlib
import hashlib
import io
import json
import os
import random
import sys
import tempfile
import unittest
from unittest import mock

HERE = os.path.dirname(os.path.abspath(__file__))
if HERE not in sys.path:
    sys.path.insert(0, HERE)

import build_mix5  # noqa: E402
import gate6  # noqa: E402
import stdlib_reference as sr  # noqa: E402

COMPACT = "## Compact\nUse `module ...`."


def _hash(i):
    return hashlib.sha256(str(i).encode()).hexdigest()[:16]


def _desc(path, n=40, extra=()):
    rows = [{"hash": _hash(i), "path": f"/r/examples/p{i}.ail", "group": i // 2, "split": "train",
             "lines": 3, "task": f"task {i}", "code": f"module examples/p{i}\n\nexport func f() -> int = {i}\n"}
            for i in range(n)]
    rows.append({"hash": _hash("t"), "path": "/r/t.ail", "group": 999, "split": "test", "lines": 1, "task": "t", "code": "x"})
    rows += list(extra)
    with open(path, "w") as f:
        for r in rows:
            f.write(json.dumps(r) + "\n")
    return rows


def _prompts(d):
    os.makedirs(d, exist_ok=True)
    for fn, text in (("ft-none.md", "NONE"), ("ft-slim-v1.md", "SLIM card"), ("ft-compact-v1.md", COMPACT)):
        with open(os.path.join(d, fn), "w") as f:
            f.write(text + "\n")
    return d


def _read(out, split):
    return [json.loads(line) for line in open(os.path.join(out, f"{split}.jsonl"))]


def _run(argv):
    with contextlib.redirect_stdout(io.StringIO()):
        build_mix5.main(argv)


def _old_build(desc, prompts_dir, max_chars=24000, seed=17):
    """Oracle: the mix c algorithm (build_mix5.py before round 6) without --eval."""
    prompts = {k: open(os.path.join(prompts_dir, f)).read().strip() for k, f in build_mix5.PROMPTS.items()}
    recs = [json.loads(line) for line in open(desc)]
    rep = collections.Counter()
    rep["heldback_test"] = sum(r["split"] != "train" for r in recs)
    recs = [r for r in recs if r["split"] == "train"]
    rnd = random.Random(seed)
    rnd.shuffle(recs)
    groups = sorted({str(r["group"]) for r in recs})
    rnd.shuffle(groups)
    valid_groups = set(groups[:max(1, len(groups) // 20)])
    out = {"train": [], "valid": []}
    chars = collections.Counter()
    for r in recs:
        kind = "none" if int(r["hash"], 16) % 2 == 0 else "slim"
        user = f"{prompts[kind]}\n\n## Task\n\n{r['task']}"
        if len(user) + len(r["code"]) > max_chars:
            rep["too_long"] += 1
            continue
        split = "valid" if str(r["group"]) in valid_groups else "train"
        out[split].append(json.dumps({"messages": [{"role": "user", "content": user},
                                                   {"role": "assistant", "content": r["code"].strip()}]}) + "\n")
        rep[f"{split}:{kind}"] += 1
        chars[split] += len(user) + len(r["code"])
    return out, {"samples": dict(rep), "approx_tokens": {k: v // 3 for k, v in chars.items()}}


class BuildMix5Round6(unittest.TestCase):
    def setUp(self):
        self.td = tempfile.TemporaryDirectory()
        self.d = self.td.name
        self.desc = os.path.join(self.d, "desc.jsonl")
        self.prompts = _prompts(os.path.join(self.d, "prompts"))
        self.out = os.path.join(self.d, "out")

    def tearDown(self):
        self.td.cleanup()

    def test_default_mode_unchanged(self):
        _desc(self.desc, extra=[{"hash": _hash("long"), "path": "/r/l.ail", "group": 500, "split": "train",
                                 "lines": 1, "task": "L" * 30000, "code": "module l\n"}])
        _run(["--desc", self.desc, "--prompts", self.prompts, "--out", self.out])
        want, want_rep = _old_build(self.desc, self.prompts)
        for split in ("train", "valid"):
            self.assertEqual(open(os.path.join(self.out, f"{split}.jsonl")).read(), "".join(want[split]))
        self.assertEqual(json.load(open(os.path.join(self.out, "mix_report.json"))), want_rep)
        self.assertEqual(want_rep["samples"]["too_long"], 1)

    def test_prompt_renders_every_example_under_one_prompt(self):
        _desc(self.desc)
        _run(["--desc", self.desc, "--prompts", self.prompts, "--out", self.out, "--prompt", "ft-compact-v1", "--max-chars", "100000"])
        rows = _read(self.out, "train") + _read(self.out, "valid")
        self.assertEqual(len(rows), 40)
        for r in rows:
            self.assertTrue(r["messages"][0]["content"].startswith(COMPACT + "\n\n## Task\n\n"))
            self.assertNotIn("SLIM", r["messages"][0]["content"])
        rep = json.load(open(os.path.join(self.out, "mix_report.json")))
        self.assertEqual(rep["kinds"], {"ft-compact-v1": 40})

    def test_prompt_mode_keeps_default_split(self):
        _desc(self.desc)
        _run(["--desc", self.desc, "--prompts", self.prompts, "--out", self.out])
        old = {r["messages"][1]["content"]: s for s in ("train", "valid") for r in _read(self.out, s)}
        _run(["--desc", self.desc, "--prompts", self.prompts, "--out", self.out, "--prompt", "ft-compact-v1", "--max-chars", "100000"])
        new = {r["messages"][1]["content"]: s for s in ("train", "valid") for r in _read(self.out, s)}
        self.assertEqual(old, new)

    def test_prompt_mode_drops_heldout_paths(self):
        bad = {"hash": _hash("pi"), "path": "/r/benchmarks/prompt_injection/expected_ailang_safe.ail", "group": 700,
               "split": "train", "lines": 3, "task": "leak", "code": "module benchmarks/prompt_injection/x\n"}
        _desc(self.desc, extra=[bad])
        _run(["--desc", self.desc, "--prompts", self.prompts, "--out", self.out, "--prompt", "ft-compact-v1", "--max-chars", "100000"])
        rows = _read(self.out, "train") + _read(self.out, "valid")
        self.assertFalse(any("leak" in r["messages"][0]["content"] for r in rows))
        rep = json.load(open(os.path.join(self.out, "mix_report.json")))
        self.assertEqual(rep["dropped"]["heldout_path_excluded"], 1)

    def test_prompt_mode_refuses_without_length_rule(self):
        _desc(self.desc)
        with self.assertRaises(SystemExit), contextlib.redirect_stderr(io.StringIO()):
            build_mix5.main(["--desc", self.desc, "--prompts", self.prompts, "--out", self.out, "--prompt", "ft-compact-v1"])

    def test_reference_entries_never_split_and_under_prompt(self):
        rows = _desc(self.desc)
        refs = os.path.join(self.d, "ref.jsonl")
        ents = [{"module": "std/list", "name": f"f{i}", "signature": f"f{i}(int) -> int", "program": f"module r/p{i}\n",
                 "source": "mined", "source_path": f"/r/x{i}.ail", "source_hash": f"nohash{i}"} for i in range(60)]
        # follows its source program's split; a duplicate key is dropped; a held-out source is dropped
        # "follow" cites a VALID-side program and its own stable hash says train: it must go to valid
        _run(["--desc", self.desc, "--prompts", self.prompts, "--out", self.out, "--prompt", "ft-compact-v1", "--max-chars", "100000"])
        vcode = _read(self.out, "valid")[0]["messages"][1]["content"]
        vrow = next(r for r in rows if r["code"].strip() == vcode)
        self.assertEqual(build_mix5.reference_split({"module": "std/list", "name": "follow"}, {}), "train")
        ents.append({"module": "std/list", "name": "follow", "signature": "s", "program": "module r/q\n",
                     "source": "mined", "source_path": vrow["path"], "source_hash": vrow["hash"]})
        ents.append(dict(ents[0]))
        ents.append({"module": "std/list", "name": "held", "signature": "s", "program": "module r/h\n", "source": "mined",
                     "source_path": "/r/benchmarks/merge_sort/sol.ail", "source_hash": "h"})
        with open(refs, "w") as f:
            for e in ents:
                f.write(json.dumps(e) + "\n")
        _run(["--desc", self.desc, "--prompts", self.prompts, "--out", self.out, "--prompt", "ft-compact-v1",
              "--reference", refs, "--max-chars", "100000"])
        seen = collections.defaultdict(list)
        for split in ("train", "valid"):
            for r in _read(self.out, split):
                u = r["messages"][0]["content"]
                self.assertTrue(u.startswith(COMPACT + "\n\n## Task\n\n"))
                if "Show the signature of" in u:
                    name = u.split("## Task\n\n")[1].split("`")[1]
                    seen[name].append(split)
                    self.assertTrue(r["messages"][1]["content"].startswith("-- std/list: "))
        self.assertEqual(len(seen), 61)
        self.assertTrue(all(len(v) == 1 for v in seen.values()), "an entry appeared more than once")
        self.assertNotIn("held", seen)
        self.assertIn("valid", {v[0] for v in seen.values()})
        self.assertIn("train", {v[0] for v in seen.values()})
        self.assertEqual(seen["follow"], ["valid"])
        rep = json.load(open(os.path.join(self.out, "mix_report.json")))
        self.assertEqual(rep["dropped"]["reference_duplicate"], 1)
        self.assertEqual(rep["dropped"]["reference_heldout_excluded"], 1)
        # stable: a second build puts every entry on the same side
        _run(["--desc", self.desc, "--prompts", self.prompts, "--out", self.out, "--prompt", "ft-compact-v1",
              "--reference", refs, "--max-chars", "100000"])
        again = {r["messages"][0]["content"].split("## Task\n\n")[1].split("`")[1]: s for s in ("train", "valid") for r in _read(self.out, s)
                 if "Show the signature of" in r["messages"][0]["content"]}
        self.assertEqual(again, {k: v[0] for k, v in seen.items()})

    def test_reference_needs_prompt(self):
        _desc(self.desc)
        with self.assertRaises(SystemExit), contextlib.redirect_stderr(io.StringIO()):
            build_mix5.main(["--desc", self.desc, "--prompts", self.prompts, "--out", self.out, "--reference", self.desc, "--max-chars", "9"])

    def test_over_length_is_dropped_and_counted(self):
        long = {"hash": _hash("big"), "path": "/r/big.ail", "group": 800, "split": "train", "lines": 3,
                "task": "B" * 5000, "code": "module big\n"}
        _desc(self.desc, extra=[long])
        fake = lambda msgs: sum(len(m["content"]) for m in msgs)  # noqa: E731  one "token" per char
        with mock.patch.object(build_mix5, "token_counter", return_value=fake):
            _run(["--desc", self.desc, "--prompts", self.prompts, "--out", self.out, "--prompt", "ft-compact-v1",
                  "--tokenizer", "fake", "--max-tokens", "1000"])
        rows = _read(self.out, "train") + _read(self.out, "valid")
        self.assertEqual(len(rows), 40)
        self.assertFalse(any("BBBB" in r["messages"][0]["content"] for r in rows))
        rep = json.load(open(os.path.join(self.out, "mix_report.json")))
        self.assertEqual(rep["dropped"]["over_max_tokens"], 1)
        self.assertEqual(rep["max_tokens"], 1000)
        self.assertEqual(rep["tokens"]["all"]["n"], 40)
        self.assertEqual(rep["tokens"]["all"]["total"], sum(fake(r["messages"]) for r in rows))
        self.assertLessEqual(rep["tokens"]["all"]["max"], 1000)


def _write_arm(d, passes, n_tasks=24, trials=3, pv="ft-compact-v1", at_limit=0, limit=12000):
    """N_TASKS x TRIALS samples; the first PASSES (task-major) pass; AT_LIMIT samples hit the limit."""
    os.makedirs(os.path.join(d, "standard"), exist_ok=True)
    k = 0
    for t in range(n_tasks):
        for tr in range(1, trials + 1):
            ok = k < passes
            row = {"id": f"task{t:02d}", "trial": tr, "compile_ok": ok, "runtime_ok": ok, "stdout_ok": ok,
                   "output_tokens": limit if k >= n_tasks * trials - at_limit else 100, "prompt_version": pv,
                   "timestamp": "2026-11-28T00:00:00Z"}
            with open(os.path.join(d, "standard", f"task{t:02d}_trial{tr}.json"), "w") as f:
                json.dump(row, f)
            k += 1
    with open(os.path.join(d, "summary.json"), "w") as f:
        json.dump({"total_result_files": k}, f)


class Gate6(unittest.TestCase):
    def setUp(self):
        self.td = tempfile.TemporaryDirectory()

    def tearDown(self):
        self.td.cleanup()

    def _gate(self, pa, pb, **kw):
        a, b = os.path.join(self.td.name, f"a{pa}{pb}"), os.path.join(self.td.name, f"b{pa}{pb}")
        _write_arm(a, pa, **kw.get("a", {}))
        _write_arm(b, pb, **kw.get("b", {}))
        with contextlib.redirect_stdout(io.StringIO()) as out, self.assertRaises(SystemExit) as cm:
            gate6.main([a, b])
        return cm.exception.code, out.getvalue(), gate6.compare(gate6.load(a), gate6.load(b), 12000)

    def test_thresholds(self):
        for margin, want, code in ((4, "FAIL", 1), (5, "RERUN", 2), (7, "RERUN", 2), (8, "PASS", 0), (-3, "FAIL", 1)):
            rc, text, res = self._gate(10 + margin, 10)
            self.assertEqual(res["margin"], margin)
            self.assertEqual(res["verdict"], want, f"margin {margin}")
            self.assertEqual(rc, code, f"margin {margin}")
            self.assertIn(want, text)
            self.assertEqual(res["rerun_band"], want == "RERUN")

    def test_paired_table_and_truncation(self):
        rc, text, res = self._gate(18, 10, a={"at_limit": 4}, b={"at_limit": 7})
        self.assertEqual(res["a"]["at_limit"], 4)
        self.assertEqual(res["b"]["at_limit"], 7)
        self.assertEqual(res["paired_total"], {"both": 10, "only_a": 8, "neither": 54})
        self.assertIn("at output limit 4", text)
        self.assertEqual(sum(sum(c.values()) for c in res["per_task"].values()), 72)

    def test_prompt_mismatch_is_void(self):
        rc, text, res = self._gate(20, 10, b={"pv": "ft-mid-v1"})
        self.assertEqual(rc, 3)
        self.assertIn("VOID", text)


def _page(names):
    lines = ["# std/m", "intro", "", "## Types", "", "  export type T = A | B", "", "## Exports", ""]
    for n in names:
        lines += [f"  {n}[a](list[a]) -> int", "    doc line", ""]
    return "\n".join(lines + ["## Usage", "", "  import std/m (x)"])


class StdlibReference(unittest.TestCase):
    FUNCS = [{"module": "std/list", "name": "nth", "signature": "nth[a](list[a], int) -> Option[a]"},
             {"module": "std/string", "name": "trim", "signature": "trim(string) -> string"}]

    @staticmethod
    def _rec(i, code, path=None, split="train"):
        return {"hash": _hash(i), "path": path or f"/r/examples/p{i}.ail", "split": split, "code": code}

    def test_parse_exports(self):
        got = sr.parse_exports(_page(["alpha", "beta"]))
        self.assertEqual(got, [("alpha", "alpha[a](list[a]) -> int"), ("beta", "beta[a](list[a]) -> int")])

    def test_calls(self):
        self.assertTrue(sr.calls("import std/list (map, nth)\nlet x = nth(xs, 1)", "std/list", "nth"))
        self.assertTrue(sr.calls("import std/list as L\nlet x = L.nth(xs, 1)", "std/list", "nth"))
        self.assertTrue(sr.calls("import std/list (nth as at)\nlet x = at(xs, 1)", "std/list", "nth"))
        self.assertFalse(sr.calls("import std/list (nth)\n-- nth(xs, 1)\n", "std/list", "nth"))
        self.assertFalse(sr.calls("import std/option (nth)\nnth(xs, 1)", "std/list", "nth"))
        self.assertFalse(sr.calls("import std/list (nth_or)\nnth_or(xs, 1, 0)", "std/list", "nth"))

    def test_heldout_path(self):
        ids = {"prompt_injection", "merge_sort"}
        self.assertTrue(sr.heldout_path("/a/benchmarks/prompt_injection/expected_ailang_safe.ail", ids))
        self.assertTrue(sr.heldout_path("/a/x/merge_sort.ail", ids))
        self.assertFalse(sr.heldout_path("/a/x/merge_sort_helper.ail", ids))

    def test_never_emits_failing_or_heldout_program(self):
        use = "module m/{i}\nimport std/list (nth)\nexport func f() = nth([1], 0)\n"
        held = self._rec(0, use.format(i=0), path="/r/benchmarks/merge_sort/solution.ail")      # shortest, held out
        failing = self._rec(1, use.format(i=1) + "-- 1\n")                                       # fails the checker
        test_split = self._rec(2, use.format(i=2), split="test")                                 # not training
        too_long = self._rec(3, use.format(i=3) + "-- x\n" * 50)                                 # > 40 lines
        good = self._rec(4, use.format(i=4) + "-- 1\n-- 2\n")
        recs = [good, too_long, test_split, failing, held]
        checked = []

        def check(code):
            checked.append(code)
            return ("module m/1" not in code, "")

        ents, stats, skipped = sr.mine(self.FUNCS, recs, check, {"merge_sort"}, max_lines=40, workers=1)
        self.assertEqual([(e["module"], e["name"], e["source_hash"]) for e in ents], [("std/list", "nth", good["hash"])])
        self.assertEqual(skipped, ["/r/benchmarks/merge_sort/solution.ail"])
        self.assertFalse(any("m/0" in c or "m/2" in c or "m/3" in c for c in checked))
        e = ents[0]
        self.assertEqual(e["source"], "mined")
        self.assertTrue(e["target"].startswith("-- std/list: nth[a](list[a], int) -> Option[a]\n"))
        self.assertIn(e["target"], checked, "the rendered target itself was not checked")
        self.assertEqual(stats["no_entry"], 1)  # std/string.trim has no call site
        rep = sr.report(self.FUNCS, {}, ents, stats, skipped)
        self.assertEqual(rep["no_entry"], ["std/string.trim"])
        self.assertEqual(rep["entries"], 1)

    def test_program_must_check_on_its_own(self):
        # the bare program fails; the commented target would pass: no entry may be emitted
        a = self._rec(7, "module m/a\nimport std/list (nth)\nexport func f() = nth([1], 0)\n")
        ents, stats, _ = sr.mine(self.FUNCS[:1], [a], lambda c: (c.startswith("--"), ""), set(), workers=1)
        self.assertEqual(ents, [])
        self.assertEqual(stats["candidate_programs_failing_check"], 1)

    def test_target_failing_check_falls_through(self):
        a = self._rec(5, "module m/a\nimport std/list (nth)\nexport func f() = nth([1], 0)\n")
        b = self._rec(6, "module m/b\nimport std/list (nth)\nexport func f() = nth([2], 0)\n-- longer\n")
        ents, stats, _ = sr.mine(self.FUNCS[:1], [a, b], lambda c: (not (c.startswith("--") and "m/a" in c), ""), set(), workers=1)
        self.assertEqual(ents[0]["source_hash"], b["hash"])
        self.assertEqual(stats["target_fails_check"], 1)


if __name__ == "__main__":
    unittest.main()
