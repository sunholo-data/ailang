#!/usr/bin/env python3
"""Unit tests for tools/finetune/ai_contract_linter.py (Symbiosis Mission Z3 Contract Linter)."""
import json
import os
import sys
import tempfile
import unittest

HERE = os.path.dirname(os.path.abspath(__file__))
if HERE not in sys.path:
    sys.path.insert(0, HERE)

import ai_contract_linter as acl  # noqa: E402
import extract_telemetry as et  # noqa: E402

SAMPLE = """module demo/math

export pure func clamp100(x: int) -> int {
  if x < 0 then 0
  else if x > 100 then 100
  else x
}

export pure func alreadyContracted(x: int) -> int
  ensures { result >= 0 }
{
  if x < 0 then 0 else x
}
"""

OFFLINE_CONTRACT_SAMPLE = """module demo/contracts

export func clampBounded(x: int, lo: int, hi: int) -> int ! {}
requires { lo <= hi }
ensures { result >= lo && result <= hi } {
  if x < lo then lo else if x > hi then hi else x
}

export func vacuousTrivial(x: int) -> int ! {}
ensures { true } {
  x + 1
}
"""


class AIContractLinterTest(unittest.TestCase):
    def test_discover_skips_already_contracted_exports(self):
        fns = acl.discover_uncontracted_pure_funcs(SAMPLE)
        self.assertEqual(fns, ["clamp100"])

    def test_tautology_filter_rejects_adt_wildcard_tautologies(self):
        self.assertFalse(acl.is_syntactically_nontrivial("true"))
        self.assertFalse(acl.is_syntactically_nontrivial("result == result"))
        self.assertFalse(acl.is_syntactically_nontrivial("match result { Ok(_) => true, Err(_) => true }"))
        self.assertTrue(acl.is_syntactically_nontrivial("result >= 0 && result <= 100"))
        self.assertTrue(
            acl.is_syntactically_nontrivial('match result { Ok(u) => length(u) >= 6, Err(_) => true }')
        )

    def test_splice_and_mutations_preserve_function_structure(self):
        loc = acl.locate_function(SAMPLE, "clamp100")
        spliced = acl.splice_clauses(
            SAMPLE, loc["body_open"], ens="result >= 0 && result <= 100", tests="[(50, 50), (-1, 0)]"
        )
        self.assertIn("ensures { result >= 0 && result <= 100 }", spliced)
        self.assertIn("tests [(50, 50), (-1, 0)]", spliced)
        muts = acl.generate_body_mutations(loc["body"])
        self.assertGreaterEqual(len(muts), 2)
        self.assertTrue(any(m != loc["body"] for m in muts))

    # TST-CORPUS-05: Strict gate rejecting vacuous, counterexample, and unverified records
    def test_audit_record_to_sft_episodes_strict_non_vacuity_gate(self):
        base_rec = {
            "package": "demo/math", "file": "demo/math.ail", "function": "clamp100",
            "verified": 1, "counterexample": 0, "non_vacuous": True,
            "requires": "", "ensures": "result >= 0 && result <= 100", "tests": "[(50, 50), (-1, 0)]",
        }
        self.assertEqual(acl.audit_record_to_sft_episodes({**base_rec, "verified": 0}, SAMPLE), [])
        self.assertEqual(acl.audit_record_to_sft_episodes({**base_rec, "counterexample": 1}, SAMPLE), [])
        self.assertEqual(acl.audit_record_to_sft_episodes({**base_rec, "non_vacuous": False}, SAMPLE), [])
        self.assertEqual(acl.audit_record_to_sft_episodes({**base_rec, "ensures": "true"}, SAMPLE), [])
        # Quarantined path must be rejected
        self.assertEqual(acl.audit_record_to_sft_episodes({**base_rec, "file": "benchmarks/frontier_refs/x.ail"}, SAMPLE), [])

        eps = acl.audit_record_to_sft_episodes(base_rec, SAMPLE)
        self.assertEqual(len(eps), 1)
        self.assertEqual(eps[0]["bucket"], "z3_contract_pair")
        self.assertEqual(len(eps[0]["norm_sha256"]), 64)
        self.assertEqual(eps[0]["messages"][-1]["weight"], 1)
        self.assertTrue(eps[0]["messages"][-1]["reasoning_content"])

    # TST-CORPUS-05: Offline CPU-only Z3 verification + mutation witness repair SFT emission
    def test_offline_existing_contracts_emits_pair_and_counterexample_repair(self):
        if not os.path.isfile(acl.AILANG_BIN):
            self.skipTest("ailang binary unavailable")
        with tempfile.TemporaryDirectory() as td:
            pkg_sub = os.path.join(td, "demo")
            os.makedirs(pkg_sub, exist_ok=True)
            ail_p = os.path.join(pkg_sub, "contracts.ail")
            with open(ail_p, "w", encoding="utf-8") as f:
                f.write(OFFLINE_CONTRACT_SAMPLE)
            out_jsonl = os.path.join(td, "z3_sft.jsonl")
            rc = acl.main([
                "--from-existing-contracts", "--scan-dirs", td, "--emit-sft-jsonl", out_jsonl,
            ])
            self.assertEqual(rc, 0)
            with open(out_jsonl, encoding="utf-8") as f:
                rows = [json.loads(ln) for ln in f if ln.strip()]
            buckets = {r["bucket"] for r in rows}
            # Only clampBounded is non-trivial & non-vacuous; vacuousTrivial must be excluded
            self.assertEqual({r["id"].split(":")[-1] for r in rows}, {"clampBounded"})
            self.assertEqual(buckets, {"z3_contract_pair", "z3_contract_repair"})
            repair = next(r for r in rows if r["bucket"] == "z3_contract_repair")
            assts = [m for m in repair["messages"] if m["role"] == "assistant"]
            self.assertTrue(any(m.get("weight") == 0 for m in assts))
            self.assertEqual(assts[-1]["weight"], 1)
            self.assertTrue(all(m["reasoning_content"] for m in assts if m["weight"] == 1))
            pass_payload = json.loads(repair["messages"][-2]["content"])
            self.assertEqual(pass_payload["exit_code"], 0)
            self.assertEqual(json.loads(pass_payload["stdout"])["verify"]["counterexample"], 0)

            # build_dataset Stage 4 wrapper extract_existing_contract_sft + nested contract path normalization
            stage4_eps = acl.extract_existing_contract_sft(roots=[td], system_prompt="sys", qspec=et.load_quarantine()[0], max_functions=2)
            self.assertEqual({r["bucket"] for r in stage4_eps}, {"z3_contract_pair", "z3_contract_repair"})
            self.assertEqual(stage4_eps[0]["source_path"], "demo/contracts.ail")
            self.assertEqual(stage4_eps[0]["messages"][0]["content"], "sys")


if __name__ == "__main__":
    unittest.main()
