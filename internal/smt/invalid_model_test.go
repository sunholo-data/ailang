package smt_test

import (
	"os"
	"strings"
	"testing"

	"github.com/sunholo-data/ailang/internal/smt"
	"github.com/sunholo-data/ailang/internal/verification"
)

// invalidModelSource: Z3 (4.8.12 to 4.16.0) answers sat for the negated
// contract of splice over (Seq String), with a model that satisfies the
// contract (before = [], new = [], after = [""]). bad is really wrong.
const invalidModelSource = `module splice
import std/list (drop, length)

export pure func splice(before: [string], new: [string], after: [string]) -> [string]
  ensures { drop(length(before) + length(new), result) == after }
{ (before ++ new) ++ after }

export pure func bad(before: [string], after: [string]) -> [string]
  ensures { length(result) == length(before) }
{ before ++ after }
`

func resultOf(t *testing.T, report *smt.VerifyReport, name string) smt.VerifyResult {
	t.Helper()
	for _, r := range report.Results {
		if r.Function == name {
			return r
		}
	}
	t.Fatalf("no result for %s in %+v", name, report.Results)
	return smt.VerifyResult{}
}

// TestVerify_InvalidSolverModelIsNotAViolation: a contract that holds is never
// reported as violated on the strength of a model Z3 itself rejects, while a
// genuine violation in the same module still is one.
func TestVerify_InvalidSolverModelIsNotAViolation(t *testing.T) {
	t.Chdir(t.TempDir()) // the loader resolves the module from the working directory
	if err := os.WriteFile("splice.ail", []byte(invalidModelSource), 0o600); err != nil {
		t.Fatal(err)
	}
	report, _ := verifySource(t, "splice.ail", invalidModelSource)

	// A later Z3 may prove splice; no version may refute it.
	switch r := resultOf(t, report, "splice"); r.Status {
	case "verified":
	case "inconclusive":
		if r.ReasonCode != verification.SolverInvalidModel || len(r.Model) != 0 {
			t.Errorf("splice: reason_code %q, model %+v; want %q and no model", r.ReasonCode, r.Model, verification.SolverInvalidModel)
		}
		if !strings.Contains(r.Reason, "own check") {
			t.Errorf("splice: reason does not say the model was rejected: %q", r.Reason)
		}
	default:
		t.Errorf("splice holds, but its status is %q (%s)", r.Status, r.Reason)
	}

	if r := resultOf(t, report, "bad"); r.Status != "counterexample" || len(r.Model) == 0 {
		t.Errorf("bad: genuine violation lost: %+v", r)
	}
}
