package smt_test

import (
	"testing"

	"github.com/sunholo-data/ailang/internal/smt"
)

// invalidModelSrc holds one contract that is true for every input and one that
// is false. On the first, Z3 (measured 4.8.12 and 4.16.0) answers sat with a
// model that satisfies the contract: before=[], new=[], after=[""], result=[""].
const invalidModelSrc = `module invalid_model

import std/list (drop, length)

export pure func joined(before: [string], new: [string], after: [string]) -> [string]
  ensures { drop(length(before) + length(new), result) == after }
{
  (before ++ new) ++ after
}

export pure func dropsNew(before: [string], new: [string]) -> [string]
  ensures { length(result) == length(before) + length(new) }
{
  before
}
`

func invalidModelRows(t *testing.T, opts smt.VerifyOptions) map[string]smt.VerifyResult {
	t.Helper()
	report, _ := verifySourceWith(t, writeTempAIL(t, "invalid_model.ail", invalidModelSrc), invalidModelSrc, opts)
	rows := make(map[string]smt.VerifyResult)
	for _, r := range report.Results {
		rows[r.Function] = r
	}
	return rows
}

// TestVerify_InvalidModelIsNotAViolation: a contract that holds is never
// reported as a counterexample because Z3 produced a model it cannot validate.
// A Z3 that decides the query may verify it. The false contract keeps its
// counterexample, so model validation does not hide real violations.
func TestVerify_InvalidModelIsNotAViolation(t *testing.T) {
	rows := invalidModelRows(t, smt.VerifyOptions{})
	if r := rows["joined"]; r.Status != "inconclusive" && r.Status != "verified" {
		t.Errorf("joined: status %q (model %+v), want inconclusive or verified: the contract holds", r.Status, r.Model)
	}
	if r := rows["dropsNew"]; r.Status != "counterexample" || len(r.Model) == 0 {
		t.Errorf("dropsNew: status %q (%s) model %+v, want a counterexample with its inputs", r.Status, r.Reason, r.Model)
	}
}
