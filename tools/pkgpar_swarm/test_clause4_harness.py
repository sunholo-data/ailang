#!/usr/bin/env python3
"""Offline unit tests for Clause 4 swarm harness extensions (pilotlib.py + pilot.sh).

Runs inside AILANG World via `workspace-exec py-test-file tools/pkgpar_swarm/test_clause4_harness.py`
with zero GPU, zero network, and zero host transcript reads (D-5).
"""
import contextlib
import io
import json
import os
import stat
import subprocess
import tempfile
import unittest

import pilotlib

HERE = os.path.dirname(os.path.abspath(__file__))
CHESS_BASE = os.path.join(HERE, "task-chess", "base")


BOARD_IFACE_JSON = {
    "module": "chess/board/board",
    "schema": "v2",
    "types": [
        {"name": "Position", "alias": "{bb: int, bk: int, white: bool, wp: int}"},
        {"name": "Color", "ctors": ["White", "Black"]},
    ],
    "funcs": [
        {
            "name": "bit",
            "type": "(int)->int",
            "effects": [],
            "pure": True,
            "contracts": [
                "requires (sq >= 0 && sq < 64)",
                "ensures (result != 0 && (result & (result - 1)) == 0)",
            ],
        },
        {
            "name": "coordToSq",
            "type": "(int,int)->int",
            "effects": [],
            "pure": True,
            "contracts": [
                "requires (file >= 0 && file < 8 && rank >= 0 && rank < 8)",
                "ensures (result >= 0 && result < 64)",
            ],
        },
        {"name": "emptyPosition", "type": "(())->Position", "effects": [], "pure": True},
        {"name": "legacySq", "type": "(int)->int", "effects": [], "pure": True, "replaced_by": "coordToSq"},
    ],
}


class Clause4HarnessTests(unittest.TestCase):
    maxDiff = 300

    def _run_summary(self, td):
        buf = io.StringIO()
        with contextlib.redirect_stdout(buf):
            pilotlib.summary(td)
        return buf.getvalue().strip()

    def test_compact_iface_preserves_contracts(self):
        out = pilotlib.compact_iface_from_obj(BOARD_IFACE_JSON)
        for needle in (
            "module chess/board/board\n",
            "type Position = {bb: int, bk: int, white: bool, wp: int}\n",
            "type Color = White | Black\n",
            "bit : (int)->int\n  requires (sq >= 0 && sq < 64)\n  ensures (result != 0 && (result & (result - 1)) == 0)\n",
            "coordToSq : (int,int)->int\n  requires (file >= 0 && file < 8 && rank >= 0 && rank < 8)\n  ensures (result >= 0 && result < 64)\n",
            "emptyPosition : (())->Position\n",
            "legacySq : (int)->int  -- deprecated: use coordToSq\n",
        ):
            self.assertTrue(needle in out, f"missing {needle!r} in {out[:200]!r}")

    def test_dep_ifaces_chess_and_truncation(self):
        with tempfile.TemporaryDirectory() as td:
            fake_bin = os.path.join(td, "fake-ailang")
            fixture_json = os.path.join(td, "board_iface.json")
            with open(fixture_json, "w") as f:
                json.dump(BOARD_IFACE_JSON, f)
            with open(fake_bin, "w") as f:
                f.write(
                    "#!/bin/sh\n"
                    "if [ \"$1\" = iface ] && [ \"$2\" = --compact ]; then echo 'module fallback'; exit 0; fi\n"
                    f"if [ \"$1\" = iface ]; then cat '{fixture_json}'; exit 0; fi\n"
                    "exit 1\n"
                )
            os.chmod(fake_bin, stat.S_IRWXU)

            self.assertEqual(pilotlib.dep_ifaces(CHESS_BASE, "board", fake_bin), "")
            fen_deps = pilotlib.dep_ifaces(CHESS_BASE, "fen", fake_bin, max_chars=8000)
            self.assertTrue("-- dependency: chess/board (board/board.ail)" in fen_deps, fen_deps[:200])
            self.assertTrue("requires (sq >= 0 && sq < 64)" in fen_deps, fen_deps[:200])
            self.assertTrue("ensures (result >= 0 && result < 64)" in fen_deps, fen_deps[:200])

            short = pilotlib.dep_ifaces(CHESS_BASE, "fen", fake_bin, max_chars=120)
            self.assertTrue("truncated to 120 chars" in short, short[:200])
            self.assertLess(len(short), 260)

    def test_self_stubs_and_truncation(self):
        out = pilotlib.self_stubs(CHESS_BASE, "board", max_chars=20000)
        self.assertTrue("-- file: board/board.ail\n" in out, out[:120])
        self.assertTrue("requires { sq >= 0 && sq < 64 }" in out, out[:120])
        short = pilotlib.self_stubs(CHESS_BASE, "board", max_chars=200)
        self.assertTrue("truncated to 200 chars" in short, short[:120])

    def test_clause4_summary_best_of_n_and_provenance(self):
        with tempfile.TemporaryDirectory() as td:
            prov_path = os.path.join(td, "run_provenance.json")
            pilotlib.write_provenance(
                prov_path,
                "language_version=AILANG v1.6.3",
                "prompt_version=ft-compact-v1",
                "harness_profile=motoko:ollama_12b",
                "best_of_n=2",
                "inline_iface=1",
                "inline_self=1",
            )
            os.makedirs(os.path.join(td, "stage1"))
            with open(os.path.join(td, "stage1", "stage.json"), "w") as f:
                json.dump({"stage": 1, "seconds": 180, "rounds": 1, "visible_pass": True, "hidden_pass": True}, f)

            receipts = [
                {"stage": 1, "round": 1, "role": "lead", "model": "claude-opus-5-5",
                 "fresh_input": 1000, "cache_write": 200, "cache_read": 500, "output": 400,
                 "reported_cost_usd": 0.42, "seconds": 45, "outcome": "success"},
                {"stage": 1, "round": 1, "role": "worker", "package": "san", "tier": 0, "candidate": 1, "best_of_n": 2,
                 "model": "marked/ailang-gemma-4-12b:v1.1.0", "fresh_input": 500, "cache_write": 0, "cache_read": 0,
                 "output": 300, "reported_cost_usd": 0.0, "seconds": 30, "outcome": "success"},
                {"stage": 1, "round": 1, "role": "worker", "package": "san", "tier": 0, "candidate": 2, "best_of_n": 2,
                 "model": "marked/ailang-gemma-4-12b:v1.1.0", "fresh_input": 500, "cache_write": 0, "cache_read": 0,
                 "output": 310, "reported_cost_usd": 0.0, "seconds": 28, "outcome": "success"},
                {"stage": 1, "round": 1, "role": "worker", "package": "fen", "tier": 0, "candidate": 1, "best_of_n": 2,
                 "model": "marked/ailang-gemma-4-12b:v1.1.0", "fresh_input": 450, "cache_write": 0, "cache_read": 0,
                 "output": 200, "reported_cost_usd": 0.0, "seconds": 22, "outcome": "success"},
                {"stage": 1, "round": 1, "role": "worker", "package": "cli", "tier": 1, "candidate": 1, "best_of_n": 1,
                 "model": "claude-haiku-5-5", "fresh_input": 800, "cache_write": 0, "cache_read": 0,
                 "output": 250, "reported_cost_usd": 0.08, "seconds": 35, "outcome": "success"},
            ]
            with open(os.path.join(td, "receipts.jsonl"), "w") as f:
                for r in receipts:
                    f.write(json.dumps(r) + "\n")

            escalations = [
                {"stage": 1, "round": 1, "package": "san", "tier": 0, "candidate": 1, "best_of_n": 2, "result": "contract refuted by Z3"},
                {"stage": 1, "round": 1, "package": "san", "tier": 0, "candidate": 2, "best_of_n": 2, "result": "ok"},
                {"stage": 1, "round": 1, "package": "fen", "tier": 0, "candidate": 1, "best_of_n": 2, "result": "ok"},
                {"stage": 1, "round": 1, "package": "cli", "tier": 0, "candidate": 1, "best_of_n": 2, "result": "no green checkpoint"},
                {"stage": 1, "round": 1, "package": "cli", "tier": 0, "candidate": 2, "best_of_n": 2, "result": "left todo bodies"},
                {"stage": 1, "round": 1, "package": "cli", "tier": 1, "candidate": 1, "best_of_n": 1, "result": "ok"},
                {"stage": 1, "round": 1, "package": "board", "tier": 0, "candidate": 1, "best_of_n": 2, "result": "unapproved breaking change (class C)"},
            ]
            with open(os.path.join(td, "escalations.jsonl"), "w") as f:
                for e in escalations:
                    f.write(json.dumps(e) + "\n")

            self._run_summary(td)
            with open(os.path.join(td, "summary.json")) as fh:
                s = json.load(fh)
            self.assertEqual(s["passed_stages"], 1)
            self.assertEqual(s["wall_seconds"], 180)
            c4 = s["clause4"]
            self.assertEqual(c4["tier0_packages_attempted"], 4)
            self.assertEqual(c4["tier0_packages_filled"], 2)
            self.assertEqual(c4["tier0_fill_rate_bps"], 5000)
            self.assertEqual(c4["escalated_packages"], 1)
            self.assertEqual(c4["escalation_rate_bps"], 2500)
            self.assertEqual(c4["disputed_packages"], 1)
            self.assertEqual(c4["best_of_n_attempts"], 6)
            self.assertEqual(c4["best_of_n_first_try_wins"], 1)
            self.assertEqual(c4["best_of_n_retry_wins"], 1)
            self.assertAlmostEqual(c4["lead_cost_usd"], 0.42)
            self.assertAlmostEqual(c4["worker_cost_usd"], 0.08)
            self.assertEqual(c4["outcome_class"], "improved_over_run9")
            self.assertEqual(c4["provenance"]["prompt_version"], "ft-compact-v1")

    def test_clause4_summary_run9_zero_fill(self):
        with tempfile.TemporaryDirectory() as td:
            os.makedirs(os.path.join(td, "stage1"))
            with open(os.path.join(td, "stage1", "stage.json"), "w") as f:
                json.dump({"stage": 1, "seconds": 900, "rounds": 1, "visible_pass": True, "hidden_pass": True}, f)
            open(os.path.join(td, "receipts.jsonl"), "w").close()
            with open(os.path.join(td, "escalations.jsonl"), "w") as f:
                for pkg in ("board", "fen", "movegen", "san"):
                    f.write(json.dumps({"stage": 1, "round": 1, "package": pkg, "tier": 0, "result": "no green checkpoint"}) + "\n")
                    f.write(json.dumps({"stage": 1, "round": 1, "package": pkg, "tier": 1, "result": "ok"}) + "\n")
            self._run_summary(td)
            with open(os.path.join(td, "summary.json")) as fh:
                c4 = json.load(fh)["clause4"]
            self.assertEqual(c4["tier0_fill_rate_bps"], 0)
            self.assertEqual(c4["escalation_rate_bps"], 10000)
            self.assertEqual(c4["outcome_class"], "no_tier0_fill")

    def test_pilot_sh_syntax_and_best_of_n_escalate(self):
        pilot_sh = os.path.join(HERE, "pilot.sh")
        r = subprocess.run(["/bin/bash", "-n", pilot_sh], capture_output=True, text=True, check=False)
        self.assertEqual(r.returncode, 0, r.stderr[:200])

        # Extract escalate() verbatim from pilot.sh and test all 4 control-flow paths.
        with open(pilot_sh) as fh:
            src = fh.read()
        start = src.index("escalate() {")
        end = src.index("\n}\n", start) + 3
        escalate_fn = src[start:end]

        with tempfile.TemporaryDirectory() as td:
            os.makedirs(os.path.join(td, "stage1"))
            os.makedirs(os.path.join(td, "agents"))
            driver = os.path.join(td, "driver.sh")
            with open(driver, "w") as f:
                f.write(
                    "#!/bin/bash\n"
                    f"OUT='{td}'\nRUN=rtest\nNS=chess\nMODE=parallel\n"
                    "LADDER='motoko:m12b claude:haiku'\nBEST_OF_N=2\n"
                    "log() { :; }\n"
                    "attempt() {\n"
                    "  local pkg=$3 tier=$4 cand=$5\n"
                    "  case \"$pkg:$tier:$cand\" in\n"
                    "    san:0:1) echo 'contract refuted by Z3' ;;\n"
                    "    san:0:2) echo 'ok' ;;\n"
                    "    cli:0:1) echo 'no green checkpoint' ;;\n"
                    "    cli:0:2) echo 'left todo bodies' ;;\n"
                    "    cli:1:1) echo 'ok' ;;\n"
                    "    brd:0:1) echo 'unapproved breaking change (class C)' ;;\n"
                    "    err:0:1) echo 'harness_error: boom' ;;\n"
                    "    *) echo 'unexpected' ;;\n"
                    "  esac\n"
                    "}\n"
                    + escalate_fn
                    + "\nescalate 1 1 san 0\n"
                    + "escalate 1 1 cli 0\n"
                    + "escalate 1 1 brd 0 || true\n"
                    + "escalate 1 1 err 0 || true\n"
                )
            res = subprocess.run(["/bin/bash", driver], capture_output=True, text=True, check=False)
            self.assertEqual(res.returncode, 0, res.stderr[:200])
            for pkg, want in (("san", "0"), ("cli", "1"), ("brd", "DISPUTE"), ("err", "FAIL")):
                with open(os.path.join(td, "stage1", f"tier-{pkg}.txt")) as fh:
                    self.assertEqual(fh.read().strip(), want)
            with open(os.path.join(td, "escalations.jsonl")) as fh:
                rows = [json.loads(l) for l in fh]
            # san: 2 attempts (t0 c1 fail, t0 c2 ok); cli: 3 (t0 c1, t0 c2, t1 c1 ok);
            # brd: 1 (dispute stops without c2); err: 1 (harness_error stops without c2).
            self.assertEqual(len(rows), 7)
            self.assertEqual([(x["package"], x["tier"], x["candidate"], x["result"] == "ok") for x in rows], [
                ("san", 0, 1, False),
                ("san", 0, 2, True),
                ("cli", 0, 1, False),
                ("cli", 0, 2, False),
                ("cli", 1, 1, True),
                ("brd", 0, 1, False),
                ("err", 0, 1, False),
            ])

    def test_sample_all_g_preserves_zero_variance_group_and_promotes_first_win(self):
        pilot_sh = os.path.join(HERE, "pilot.sh")
        with open(pilot_sh) as fh:
            src = fh.read()
        start = src.index("escalate() {")
        end = src.index("\n}\n", start) + 3
        escalate_fn = src[start:end]

        with tempfile.TemporaryDirectory() as td:
            os.makedirs(os.path.join(td, "stage1"))
            os.makedirs(os.path.join(td, "agents"))
            os.makedirs(os.path.join(td, "heads"))
            for pkg in ("easy", "front", "hard"):
                with open(os.path.join(td, "heads", pkg), "w") as f:
                    f.write("sha256:base_" + pkg)

            driver = os.path.join(td, "driver_g4.sh")
            with open(driver, "w") as f:
                f.write(
                    "#!/bin/bash\n"
                    f"OUT='{td}'\nRUN=c2g4\nNS=inv\nMODE=parallel\n"
                    "LADDER='motoko:m12b claude:haiku'\nBEST_OF_N=4\nSAMPLE_ALL_G=1\n"
                    "log() { :; }\n"
                    "head_digest() { cat \"$OUT/heads/$1\"; }\n"
                    "revert() { printf '%s' \"$2\" >\"$OUT/heads/$1\"; echo \"$1:$2\" >>\"$OUT/reverts.log\"; return 0; }\n"
                    "attempt() {\n"
                    "  local pkg=$3 tier=$4 cand=$5 cur\n"
                    "  cur=$(head_digest \"$pkg\")\n"
                    "  echo \"$pkg:$tier:$cand:$cur\" >>\"$OUT/starts.log\"\n"
                    "  case \"$pkg:$tier:$cand\" in\n"
                    "    easy:0:*) printf 'sha256:easy_c%s' \"$cand\" >\"$OUT/heads/$pkg\"; echo 'ok' ;;\n"
                    "    front:0:1) echo 'no green checkpoint' ;;\n"
                    "    front:0:2) printf 'sha256:front_c2' >\"$OUT/heads/$pkg\"; echo 'ok' ;;\n"
                    "    front:0:3) echo 'contract refuted by Z3' ;;\n"
                    "    front:0:4) printf 'sha256:front_c4' >\"$OUT/heads/$pkg\"; echo 'ok' ;;\n"
                    "    hard:0:*) echo 'no green checkpoint' ;;\n"
                    "    hard:1:1) printf 'sha256:hard_t1' >\"$OUT/heads/$pkg\"; echo 'ok' ;;\n"
                    "    *) echo 'unexpected' ;;\n"
                    "  esac\n"
                    "}\n"
                    + escalate_fn
                    + "\nescalate 1 1 easy 0\n"
                    + "escalate 1 1 front 0\n"
                    + "escalate 1 1 hard 0\n"
                )
            res = subprocess.run(["/bin/bash", driver], capture_output=True, text=True, check=False)
            self.assertEqual(res.returncode, 0, res.stderr[:300])

            # Every tier-0 candidate must start from the identical base checkpoint,
            # and all G=4 candidates must run even when candidate 1 passes (`easy`).
            with open(os.path.join(td, "starts.log")) as fh:
                starts = [l.strip() for l in fh if l.strip()]
            self.assertEqual(starts, [
                "easy:0:1:sha256:base_easy",
                "easy:0:2:sha256:base_easy",
                "easy:0:3:sha256:base_easy",
                "easy:0:4:sha256:base_easy",
                "front:0:1:sha256:base_front",
                "front:0:2:sha256:base_front",
                "front:0:3:sha256:base_front",
                "front:0:4:sha256:base_front",
                "hard:0:1:sha256:base_hard",
                "hard:0:2:sha256:base_hard",
                "hard:0:3:sha256:base_hard",
                "hard:0:4:sha256:base_hard",
                "hard:1:1:sha256:base_hard",
            ])
            # Final promoted HEADs must equal the first passing candidate in each group.
            for pkg, want_tier, want_head in (
                ("easy", "0", "sha256:easy_c1"),
                ("front", "0", "sha256:front_c2"),
                ("hard", "1", "sha256:hard_t1"),
            ):
                with open(os.path.join(td, "stage1", f"tier-{pkg}.txt")) as fh:
                    self.assertEqual(fh.read().strip(), want_tier)
                with open(os.path.join(td, "heads", pkg)) as fh:
                    self.assertEqual(fh.read().strip(), want_head)

            # Verify summary() deduplicates first-try + retry wins when multiple candidates pass in SAMPLE_ALL_G=1
            # and index_rollout appends typed JSONL records.
            open(os.path.join(td, "receipts.jsonl"), "w").close()
            with open(os.path.join(td, "stage1", "stage.json"), "w") as f:
                json.dump({"stage": 1, "seconds": 120, "rounds": 1, "visible_pass": True, "hidden_pass": True}, f)
            self._run_summary(td)
            with open(os.path.join(td, "summary.json")) as fh:
                c4 = json.load(fh)["clause4"]
            self.assertEqual(c4["tier0_packages_attempted"], 3)
            self.assertEqual(c4["tier0_packages_filled"], 2)
            self.assertEqual(c4["best_of_n_attempts"], 12)
            self.assertEqual(c4["best_of_n_first_try_wins"], 1)  # `easy` won on cand 1 (cands 2..4 also ok, not double-counted)
            self.assertEqual(c4["best_of_n_retry_wins"], 1)      # `front` won on cand 2 (cand 4 also ok, not double-counted)

            idx_path = os.path.join(td, "rollouts_index.jsonl")
            pilotlib.index_rollout(idx_path, "task_id=pkgpar_inv_s1_r1_easy", "rollout_id=r1", "tier=0", "check_passed=true")
            with open(idx_path) as fh:
                idx_row = json.loads(fh.readline())
            self.assertEqual(idx_row["tier"], 0)
            self.assertTrue(idx_row["check_passed"])


if __name__ == "__main__":
    unittest.main()
