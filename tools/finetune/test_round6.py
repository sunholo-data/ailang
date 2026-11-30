#!/usr/bin/env python3
"""Unit tests for the fine-tune round 6 tooling: build_mix5.py --prompt/--reference/--tokenizer,
gate6.py, stdlib_reference.py (incl. --written) and build_mid_prompt.py (design_docs/planned/v1_1_0/m-finetune-round6-useful-12b.md,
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

import build_mid_prompt  # noqa: E402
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


class MidPromptSignatures(unittest.TestCase):
    """build_mid_prompt.annotation_form: printed `(b, a -> b)` becomes `((b, a) -> b)`."""

    def test_annotation_form(self):
        af = build_mid_prompt.annotation_form
        cases = {
            "foldl[a, b]((b, a -> b), b, list[a]) -> b": "foldl[a, b](((b, a) -> b), b, list[a]) -> b",
            "mapAccumL[a, b, s]((s, a -> (b, s)), s, list[a]) -> (list[b], s)":
                "mapAccumL[a, b, s](((s, a) -> (b, s)), s, list[a]) -> (list[b], s)",
            "foldlE[a, b, e]((b, a -> b ! {e}), b, list[a]) -> b ! {e}": "foldlE[a, b, e](((b, a) -> b ! {e}), b, list[a]) -> b ! {e}",
            # a parameter LIST that contains a function type is not itself a function type
            "foldSlices(string, string, a, (a, string -> a)) -> a": "foldSlices(string, string, a, ((a, string) -> a)) -> a",
            # valid as printed: one-parameter function types, tuples, records, unit
            "map[a, b]((a -> b), list[a]) -> list[b]": "map[a, b]((a -> b), list[a]) -> list[b]",
            "mapE[a, b, e]((a -> b ! {e}), list[a]) -> list[b] ! {e}": "mapE[a, b, e]((a -> b ! {e}), list[a]) -> list[b] ! {e}",
            "zip[a, b](list[a], list[b]) -> list[(a, b)]": "zip[a, b](list[a], list[b]) -> list[(a, b)]",
            "kv(string, Json) -> { key: string, value: Json }": "kv(string, Json) -> { key: string, value: Json }",
            "jn(()) -> Json": "jn(()) -> Json",
        }
        for printed, want in cases.items():
            self.assertEqual(af(printed), want, printed)
            self.assertEqual(af(want), want, "not idempotent: " + want)

    def test_probe_module(self):
        types = {"Json": "std/json"}
        got = build_mid_prompt.probe_module("std/list", "foldl[a, b](((b, a) -> b), b, list[a]) -> b", types)
        self.assertIn("import std/list (foldl as target)\n", got)
        self.assertIn("export func probe[a, b](p0: ((b, a) -> b), p1: b, p2: list[a]) -> b = target(p0, p1, p2)\n", got)
        got = build_mid_prompt.probe_module("std/json", "getOr(Json, string, Json) -> Json", types)
        self.assertIn("import std/json (Json)\n", got)
        self.assertIn("export func probe(p0: Json, p1: string, p2: Json) -> Json = target(p0, p1, p2)\n", got)


class WrittenReference(unittest.TestCase):
    """stdlib_reference.py --written: re-verification, merge (mined wins), yield by source."""
    FUNCS = StdlibReference.FUNCS + [{"module": "std/string", "name": "trimEnd", "signature": "trimEnd(string) -> string"}]

    @staticmethod
    def _w(module, name, sig, program, **kw):
        return dict({"module": module, "name": name, "signature": sig, "program": program, "source": "written",
                     "source_path": "", "source_hash": _hash(program), "writer": "w", "written_at": "2026-11-28"}, **kw)

    NTH = "module w/nth\nimport std/list (nth)\nexport func f() = nth([1], 0)\n"
    TRIM = "module w/trim\nimport std/string (trim)\nexport func f() = trim(\" a \")\n"

    def test_failing_written_entry_is_dropped_and_counted(self):
        bad = self._w("std/list", "nth", self.FUNCS[0]["signature"], self.NTH)
        good = self._w("std/string", "trim", self.FUNCS[1]["signature"], self.TRIM)
        checked = []

        def check(code):
            checked.append(code)
            return ("w/nth" not in code, "")

        kept, stats, dropped = sr.verify_written(self.FUNCS, [bad, good], check, workers=1)
        self.assertEqual([(e["module"], e["name"]) for e in kept], [("std/string", "trim")])
        self.assertEqual(stats["fails_check"], 1)
        self.assertEqual(stats["read"], 2)
        self.assertEqual(stats["verified"], 1)
        self.assertEqual(dropped, [{"module": "std/list", "name": "nth", "reason": "fails_check"}])
        # the kept target is re-rendered here and was itself checked
        self.assertEqual(kept[0]["target"], sr.target_text(kept[0]))
        self.assertIn(kept[0]["target"], checked)

    def test_target_failure_is_dropped_too(self):
        good = self._w("std/string", "trim", self.FUNCS[1]["signature"], self.TRIM, target="stale, ignored")
        kept, stats, dropped = sr.verify_written(self.FUNCS, [good], lambda c: (not c.startswith("--"), ""), workers=1)
        self.assertEqual(kept, [])
        self.assertEqual(stats["target_fails_check"], 1)

    def test_written_without_a_call_is_rejected(self):
        ok = lambda c: (True, "")  # noqa: E731  the checker would accept it: rejection must not depend on it
        no_ref = self._w("std/list", "nth", self.FUNCS[0]["signature"],
                         "module w/x\nimport std/list (head)\nexport func f() = head([1])\n")
        comment_only = self._w("std/string", "trim", self.FUNCS[1]["signature"],
                               "module w/y\nimport std/string (trim)\n-- trim(s)\nexport func f() = 1\n")
        prefix = self._w("std/string", "trim", self.FUNCS[1]["signature"],
                         "module w/z\nimport std/string (trimEnd)\nexport func f() = trimEnd(\"a \")\n")
        kept, stats, dropped = sr.verify_written(self.FUNCS, [no_ref, comment_only, prefix], ok, workers=1)
        self.assertEqual(kept, [])
        self.assertEqual(stats["no_call"], 3)
        self.assertEqual({d["reason"] for d in dropped}, {"no_call"})

    def test_other_rejections(self):
        ok = lambda c: (True, "")  # noqa: E731
        sig = self.FUNCS[1]["signature"]
        rows = [self._w("std/string", "trim", "trim(int) -> string", self.TRIM),             # signature differs
                self._w("std/string", "nope", "nope() -> int", self.TRIM),                   # not an export
                self._w("std/string", "trim", sig, self.TRIM, source="mined"),               # wrong source tag
                self._w("std/string", "trim", sig, self.TRIM + "-- x\n" * 45),               # > 40 lines
                self._w("std/string", "trim", sig, self.TRIM),
                self._w("std/string", "trim", sig, self.TRIM.replace("w/trim", "w/trim2"))]  # duplicate key
        kept, stats, _ = sr.verify_written(self.FUNCS, rows, ok, workers=1)
        self.assertEqual(len(kept), 1)
        for k in ("signature_mismatch", "not_exported", "not_source_written", "too_long", "duplicate"):
            self.assertEqual(stats[k], 1, k)

    def test_mined_wins_on_conflict(self):
        mined = [{"module": "std/list", "name": "nth", "signature": "s", "program": "M", "source": "mined"}]
        written = [self._w("std/list", "nth", "s", "W"), self._w("std/string", "trimEnd", "s", "W2"),
                   self._w("std/string", "trim", "s", "W3")]
        merged, superseded = sr.merge_entries(self.FUNCS, mined, written)
        self.assertEqual([(e["name"], e["source"]) for e in merged],
                         [("nth", "mined"), ("trim", "written"), ("trimEnd", "written")])  # enumeration order
        self.assertEqual(merged[0]["program"], "M")
        self.assertEqual(superseded, ["std/list.nth"])

    def test_yield_by_source_arithmetic(self):
        ents = [{"source": "mined"}] * 264 + [{"source": "written"}] * 88
        y = sr.yield_by_source(ents, 502)
        self.assertEqual(y["mined"], {"entries": 264, "yield": 0.526})
        self.assertEqual(y["written"], {"entries": 88, "yield": 0.175})
        self.assertEqual(y["total"]["entries"], 352)
        self.assertEqual(y["total"]["yield"], 0.701)
        self.assertEqual(y["total"]["floor_entries"], 352)
        self.assertTrue(y["total"]["floor_met"])
        self.assertFalse(sr.yield_by_source(ents[:-1], 502)["total"]["floor_met"])  # 351 < 352
        self.assertEqual(sr.yield_by_source([], 502)["total"], {"entries": 0, "yield": 0.0, "n": 502, "floor": 0.7,
                                                                "floor_entries": 352, "floor_met": False})

    def test_main_merges_and_reports_by_source(self):
        td = tempfile.TemporaryDirectory()
        self.addCleanup(td.cleanup)
        desc = os.path.join(td.name, "desc.jsonl")
        mined_code = "module m/a\nimport std/list (nth)\nexport func f() = nth([1], 0)\n"
        with open(desc, "w") as f:
            f.write(json.dumps({"hash": _hash("a"), "path": "/r/a.ail", "split": "train", "code": mined_code}) + "\n")
        wfile = os.path.join(td.name, "written.jsonl")
        with open(wfile, "w") as f:
            for e in (self._w("std/list", "nth", self.FUNCS[0]["signature"], self.NTH),
                      self._w("std/string", "trim", self.FUNCS[1]["signature"], self.TRIM),
                      self._w("std/string", "trimEnd", self.FUNCS[2]["signature"], "module w/q\nexport func f() = 1\n")):
                f.write(json.dumps(e) + "\n")
        fake_check = mock.MagicMock(return_value=(True, ""))
        fake_indist = mock.MagicMock(check=fake_check)
        out = os.path.join(td.name, "out")
        with mock.patch.object(sr, "enumerate_functions", return_value=(self.FUNCS, {})), \
                mock.patch.dict(sys.modules, {"indist_test": fake_indist}), contextlib.redirect_stdout(io.StringIO()):
            sr.main(["--desc", desc, "--out", out, "--workers", "1", "--written", wfile])
        ents = [json.loads(line) for line in open(os.path.join(out, "reference.jsonl"))]
        self.assertEqual([(e["name"], e["source"]) for e in ents], [("nth", "mined"), ("trim", "written")])
        rep = json.load(open(os.path.join(out, "reference_report.json")))
        self.assertEqual(rep["by_source"], {"mined": 1, "written": 1})
        self.assertEqual(rep["yield_by_source"]["total"]["entries"], 2)
        self.assertEqual(rep["written"]["stats"]["no_call"], 1)
        self.assertEqual(rep["written"]["superseded_by_mined"], ["std/list.nth"])
        self.assertEqual(rep["no_entry"], ["std/string.trimEnd"])


FAKE_AILANG = r"""#!/bin/bash
# A stand-in toolchain for synth_compare tests: `run` prints every println("...") literal of the
# solution; `check`/`run` fail on a dropped import, an invented name or swapped arguments; `docs`
# prints three signatures.
f=benchmark/solution.ail
case "$1" in
  docs) printf '# std/list\n\n## Exports\n\n  foldl[a, b]((b, a) -> b, b, list[a]) -> b\n\n  map[a, b]((a) -> b, list[a]) -> list[b]\n\n  take[a](list[a], int) -> list[a]\n' ;;
  check|run)
    echo "Warning: stdlib version mismatch: expected dev, found v0 at /std" >&2
    if grep -q '^import std/list (map, take)$' "$f"; then
      echo "Error: undefined variable: foldl at $f:7:11 — add \`import std/list (foldl)\`"; exit 1
    fi
    if grep -qE '\b(fold|reduce|getFoldl|foldlOf)\b' "$f"; then
      echo "Error: IMP010: std/list does not export $(grep -oE '\b(fold|reduce|getFoldl|foldlOf)\b' "$f" | head -1)"; exit 1
    fi
    if grep -q 'take(2, xs)' "$f"; then
      echo "Error: type error: type unification failed in function application of take at $f:8:12"; exit 1
    fi
    if [ "$1" = check ]; then echo "No errors found!"; exit 0; fi
    sed -n 's/^ *println("\(.*\)")$/\1/p' "$f" ;;
esac
"""
FAKE_PROGRAM = """module benchmark/solution

import std/list (foldl, map, take)

export func main() -> () ! {IO} {
  let xs = map(\\x. x * 2, [1, 2, 3])
  let s = foldl(\\a x. a + x, 0, xs)
  let ys = take(xs, 2)
  println("total: 12")
  println("count = 3")
  println("Done")
}
"""
FAKE_TASK = {"id": "fake_task", "caps": ["IO"], "expected": "total: 12\ncount = 3\nDone\n",
             "task_prompt": "You are solving an AILANG benchmark.\n\n**IMPORTANT: Write your complete solution to: "
                            "/W/fake_ws/benchmark/solution.ail**\n\nExpected output:\ntotal: 12\ncount = 3\nDone\n"}


class SynthCompare(unittest.TestCase):
    """synth_compare.py: f3's agent episodes end on a real comparison (pilot-5 log, 2026-11-29)."""

    @classmethod
    def setUpClass(cls):
        import synth_compare
        cls.sc = synth_compare

    def test_agent_prefix_is_prompt_delivery_blank_line(self):
        p = self.sc.agent_prefix("CARD\n")
        self.assertTrue(p.startswith("CARD\n\n\n---\n\n## Output delivery (AGENT MODE)\n"))
        self.assertTrue(p.endswith("runs correctly.\n\n"))
        with self.assertRaises(ValueError):
            self.sc.agent_prefix("{{VERSION}}")

    def test_pi_bash_result(self):
        self.assertEqual(self.sc.pi_bash_result("out\n", 0), "out\n")
        self.assertEqual(self.sc.pi_bash_result("err\n", 1), "err\n\n\nCommand exited with code 1")

    def test_compare(self):
        c = self.sc.compare("a\nb\n", "a\nb")
        self.assertTrue(c["match"])
        c = self.sc.compare("a\nX\nc\n", "a\nb\nc\n")
        self.assertEqual((c["match"], c["first"], c["ndiff"]), (False, 1, 1))
        c = self.sc.compare("a\n", "a\nb\nc\n")
        self.assertEqual((c["first"], c["n_got"], c["n_exp"], c["ndiff"]), (1, 1, 3, 2))

    def test_char_classes(self):
        cls = self.sc.char_classes('  println("n=${show(x + 1)}") -- 2')
        self.assertEqual(cls[-1], "x")
        self.assertIn("i", cls)
        self.assertIsNone(self.sc.char_classes('  println("open'))
        self.assertIsNone(self.sc.char_classes('  f("${g("x")}")'))

    def test_mutants_touch_one_code_line_only(self):
        code = ('module benchmark/solution\nimport std/list (map)\n-- 5 comment\n'
                'func f(x: int) -> bool = x <= 10 && true\n'
                'export func main() -> () ! {IO} { println("Total: ${show(f(3))}") }\n')
        ms = self.sc.mutants(code)
        kinds = {m[0] for m in ms}
        self.assertTrue({"int", "cmp", "bool", "logic", "str"} <= kinds)
        for kind, ln, old, new, a, b in ms:
            self.assertNotIn(ln, (1, 2, 3))  # module, import and comment lines are never touched
            self.assertNotEqual(old, new)
            self.assertEqual(code.split("\n")[ln - 1], old)
        # the only number on line 5 is the code inside the interpolation, f(3)
        self.assertEqual({(m[4], m[5]) for m in ms if m[0] == "int" and m[1] == 5}, {("3", "4"), ("3", "2")})
        self.assertEqual({(m[4], m[5]) for m in ms if m[0] == "int" and m[1] == 4}, {("10", "11"), ("10", "9")})
        self.assertIn(("str", 5, "Total: ", "total: "), {(m[0], m[1], m[4], m[5]) for m in ms})

    def test_import_drops(self):
        d = self.sc.import_drops(FAKE_PROGRAM)
        self.assertEqual({x[4] for x in d}, {"foldl", "map", "take"})
        self.assertIn((3, "import std/list (foldl, map, take)", "import std/list (map, take)", "std/list", "foldl"), d)

    def test_unique_edit_widens_until_unique(self):
        cur = "a\n  }\nb\n  }\n"
        old, new = self.sc.unique_edit(cur, 2, "  )")
        self.assertEqual(cur.count(old), 1)
        self.assertEqual(cur.replace(old, new), "a\n  )\nb\n  }\n")

    def test_fmt_only_uses_templates_with_given_fields(self):
        rnd = random.Random(1)
        for _ in range(50):
            t = self.sc.fmt(rnd, self.sc.FIXED_END, at="line 2", e="`x`", g="`y`", n=2, nl="2 lines", first="`a`", last="`x`")
            self.assertNotIn("{", t)
            self.assertFalse(t.startswith("line"))

    def test_closing_thoughts_vary_and_never_use_the_done_lines(self):
        rnd = random.Random(3)
        ends = collections.Counter()
        for i in range(400):
            n = 1 + i % 9
            exp = "\n".join(f"row {i}-{k}" for k in range(n)) + "\n"
            t = self.sc.end_text(rnd, self.sc.compare(exp, exp), True)
            for bad in self.sc.BANNED:
                self.assertNotIn(bad, t)
            self.assertFalse(self.sc.closing_sentence(t).startswith(("The `Warning", "(The stdlib", "Ignoring the", "The warning")))
            ends[self.sc.closing_sentence(t)] += 1
        self.assertLessEqual(ends.most_common(1)[0][1] / 400, 0.05)
        pools = [self.sc.CLEAN_END, self.sc.FIXED_END, self.sc.REPLY, self.sc.REPLY_FIX, self.sc.OBS_SAME, self.sc.CAUSE]
        for pool in pools:
            self.assertGreaterEqual(len(pool), 4)
            for t in pool:
                for bad in self.sc.BANNED:
                    self.assertNotIn(bad, t)

    def test_mismatch_text_names_the_line(self):
        rnd = random.Random(0)
        t = self.sc.mismatch_text(rnd, self.sc.compare("a\nB\nc\n", "a\nb\nc\n"))
        self.assertIn("line 2", t.lower())
        self.assertIn("`b`", t)
        self.assertIn("`B`", t)
        t = self.sc.mismatch_text(rnd, self.sc.compare("a\n", "a\nb\n"))
        self.assertIn("`b`", t)

    def _toolchain(self, td):
        exe = os.path.join(td, "fake-ailang")
        with open(exe, "w") as f:
            f.write(FAKE_AILANG)
        os.chmod(exe, 0o755)
        return self.sc.Toolchain(exe, td)

    def test_wrong_output_episode_is_real_and_replays(self):
        td = tempfile.TemporaryDirectory()
        tc = self._toolchain(td.name)
        try:
            rnd = random.Random(5)
            ms = self.sc.find_wrong(tc, FAKE_PROGRAM, "IO", FAKE_TASK["expected"], rnd, 40)
            self.assertTrue(ms)
            self.assertTrue(all(m[0] == "str" for m in ms))  # only the printed strings change the output
            ep = self.sc.build_episode(tc, rnd, FAKE_TASK, FAKE_PROGRAM, ("wrong", ms[:1]), "/W/fake_ws", False, True)
            names = [s["call"]["name"] for s in ep["steps"]]
            self.assertEqual(names, ["read", "bash", "write", "bash", "edit", "bash"])
            self.assertTrue(ep["steps"][2].get("no_loss"))  # the wrong program is context, never a target
            first_run, last_run = ep["steps"][3]["result"], ep["steps"][5]["result"]
            self.assertTrue(first_run.startswith("Warning: stdlib version mismatch"))
            self.assertNotEqual(first_run.split("\n", 1)[1], FAKE_TASK["expected"])
            self.assertEqual(last_run.split("\n", 1)[1], FAKE_TASK["expected"])
            self.assertEqual(ep["meta"]["wrong_runs"], 1)
            self.assertTrue(ep["meta"]["docs"])
            self.assertIn("foldl[a, b]", ep["steps"][2]["thought"])  # the docs signature, quoted
            for bad in self.sc.BANNED:
                self.assertNotIn(bad, json.dumps(ep))
            self.assertTrue(self.sc.replay(ep, tc))
            ep["steps"][3]["result"] = ep["steps"][5]["result"]  # a claimed output that never ran
            self.assertFalse(self.sc.replay(ep, tc))
        finally:
            tc.close()
            td.cleanup()

    def test_import_episode_follows_the_real_error(self):
        td = tempfile.TemporaryDirectory()
        tc = self._toolchain(td.name)
        try:
            rnd = random.Random(2)
            d = [x for x in self.sc.import_drops(FAKE_PROGRAM) if x[4] == "foldl"][0]
            ep = self.sc.build_episode(tc, rnd, FAKE_TASK, FAKE_PROGRAM, ("import", d), "/W/fake_ws", False, False)
            self.assertEqual(ep["kind"], "import")
            err_step = next(s for s in ep["steps"] if "Command exited with code 1" in s["result"])
            self.assertIn("undefined variable: foldl", err_step["result"])
            edit = next(s for s in ep["steps"] if s["call"]["name"] == "edit")
            self.assertEqual(edit["call"]["args"]["edits"][0]["newText"], "import std/list (foldl, map, take)")
            self.assertTrue(self.sc.replay(ep, tc))
        finally:
            tc.close()
            td.cleanup()

    def test_docs_modules_and_signatures(self):
        code = ("module m\nimport std/io (println)\nimport std/io (readLine, println)\nimport std/string (split, length as slen)\n"
                "import std/map as M\nfunc f() = M.insert(M.empty(), 1, 2)\n")
        self.assertEqual(self.sc.docs_modules(code),
                         [("std/io", ["readLine", "println"]), ("std/string", ["split", "length"]), ("std/map", ["insert", "empty"])])
        self.assertEqual(self.sc.docs_modules("module m\nimport std/io (println, print)\n"), [])  # print only: no lookup
        self.assertEqual(self.sc.sig_params("nth[a](list[a], int) -> Option[a]"), ["list[a]", "int"])
        self.assertEqual(self.sc.sig_params("foldl[a, b]((b, a) -> b, b, list[a]) -> b"), ["(b, a) -> b", "b", "list[a]"])

    def test_multi_edit(self):
        cur = "import x (fold)\na\n  fold(1)\nb\n  }\n  }\n"
        tgt = "import x (foldl)\na\n  foldl(1)\nb\n  }\n  }\n"
        eds = self.sc.multi_edit(cur, tgt)
        self.assertEqual(len(eds), 2)
        new = cur
        for e in eds:
            self.assertEqual(cur.count(e["oldText"]), 1)
            new = new.replace(e["oldText"], e["newText"])
        self.assertEqual(new, tgt)

    def test_library_repair_episodes_look_up_docs_then_edit(self):
        td = tempfile.TemporaryDirectory()
        tc = self._toolchain(td.name)
        try:
            faults = self.sc.lib_faults(FAKE_PROGRAM, lambda m: self.sc.docs_text(tc, m)[0])
            kinds = {(f[0], f[2]) for f in faults}
            self.assertIn(("name", "foldl"), kinds)
            self.assertIn(("order", "take"), kinds)
            for f in faults:
                if (f[0], f[2]) not in (("name", "foldl"), ("order", "take")):
                    continue
                ep = self.sc.build_episode(tc, random.Random(4), FAKE_TASK, FAKE_PROGRAM, ("lib", f), "/W/fake_ws", False, True)
                self.assertEqual(ep["kind"], "lib-" + f[0])
                names = [s["call"]["name"] for s in ep["steps"]]
                cmds = [s["call"]["args"].get("command", "") for s in ep["steps"]]
                w = names.index("write")
                self.assertIn("ailang docs std/list", cmds[:w])  # looked up before the first write
                err = next(i for i, s in enumerate(ep["steps"]) if "Command exited with code 1" in s["result"])
                self.assertEqual(cmds[err + 1], "ailang docs std/list")  # after the error: docs, not a guess
                self.assertEqual(names[err + 2], "edit")
                if f[0] == "name":
                    self.assertEqual(len(ep["steps"][err + 2]["call"]["args"]["edits"]), 2)  # import + call
                self.assertIn("take[a](list[a], int)" if f[0] == "order" else "foldl[a, b]", ep["steps"][err + 2]["thought"])
                self.assertTrue(self.sc.replay(ep, tc))
                ep["meta"]["modules"] = ["std/list"]
                need, seen, extra = self.sc.docs_before_write(ep)
                self.assertTrue(need <= seen and not extra)
        finally:
            tc.close()
            td.cleanup()

    def test_no_lookup_without_a_library_module(self):
        td = tempfile.TemporaryDirectory()
        tc = self._toolchain(td.name)
        try:
            prog = 'module benchmark/solution\n\nexport func main() -> () ! {IO} {\n  println("total: 12")\n  println("count = 3")\n  println("Done")\n}\n'
            ep = self.sc.build_episode(tc, random.Random(1), FAKE_TASK, prog, None, "/W/fake_ws", False, False)
            self.assertFalse(any("ailang docs" in s["call"]["args"].get("command", "") for s in ep["steps"]))
        finally:
            tc.close()
            td.cleanup()

    def test_clean_episode_renders_in_lean_shape(self):
        import build_mix2
        td = tempfile.TemporaryDirectory()
        tc = self._toolchain(td.name)
        try:
            rnd = random.Random(9)
            ep = self.sc.build_episode(tc, rnd, FAKE_TASK, FAKE_PROGRAM, None, "/W/fake_ws", True, True)
            self.assertEqual(ep["kind"], "clean")
            r = build_mix2.render(ep, "HEAD", "\nTAIL", [{"type": "function"}], self.sc.agent_prefix("CARD\n"))
            self.assertEqual(r["messages"][0]["content"], "HEAD\nCurrent working directory: /private/W/fake_ws\nTAIL")
            self.assertTrue(r["messages"][1]["content"].startswith("CARD\n"))
            self.assertTrue(r["messages"][1]["content"].endswith(FAKE_TASK["task_prompt"]))
            self.assertEqual(r["messages"][-1]["content"], ep["final"])
            self.assertEqual(sum(1 for m in r["messages"] if m["role"] == "tool"), len(ep["steps"]))
        finally:
            tc.close()
            td.cleanup()


if __name__ == "__main__":
    unittest.main()
