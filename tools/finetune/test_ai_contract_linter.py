#!/usr/bin/env python3
"""Unit tests for tools/finetune/ai_contract_linter.py (Symbiosis Mission Z3 Contract Linter)."""
import os
import sys
import unittest

HERE = os.path.dirname(os.path.abspath(__file__))
if HERE not in sys.path:
    sys.path.insert(0, HERE)

import ai_contract_linter as acl  # noqa: E402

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


if __name__ == "__main__":
    unittest.main()
