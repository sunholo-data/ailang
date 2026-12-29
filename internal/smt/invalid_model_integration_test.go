package smt_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/sunholo-data/ailang/internal/smt"
	"github.com/sunholo-data/ailang/internal/verification"
)

// Regression test for m-verify-validate-counterexample (design_docs/v1-mission.md):
// Z3 returns an invalid model for this (Seq String) query on Z3 4.8.12 and 4.16.0.
// Without model_validate / counterexample validation, ailang verify falsely reports
// VIOLATION (counterexample) on a contract that holds for all inputs.
func TestVerify_SeqStringInvalidModelIsNotCounterexample(t *testing.T) {
	source := `module repro/splice

import std/list (length, drop)

export pure func splice(before: [string], added: [string], after: [string]) -> [string]
  ensures { drop(length(before) + length(added), result) == after }
{
  (before ++ added) ++ after
}

export pure func spliceBroken(before: [string], added: [string], after: [string]) -> [string]
  ensures { drop(length(before) + length(added), result) == after }
{
  before ++ added
}
`
	path := filepath.Join(t.TempDir(), "splice.ail")
	if err := os.WriteFile(path, []byte(source), 0o600); err != nil {
		t.Fatal(err)
	}
	report, _ := verifySourceWith(t, path, source, smt.VerifyOptions{Verbose: true})

	byFunc := make(map[string]smt.VerifyResult, len(report.Results))
	for _, r := range report.Results {
		byFunc[r.Function] = r
	}

	splice, ok := byFunc["splice"]
	if !ok {
		t.Fatalf("missing result for splice in %+v", report.Results)
	}
	if splice.Status == "counterexample" {
		t.Fatalf("splice falsely reported as counterexample (model=%+v, reason=%q)", splice.Model, splice.Reason)
	}
	if splice.Status != "verified" && splice.Status != "inconclusive" {
		t.Fatalf("splice status = %q, want verified or inconclusive (reason=%q)", splice.Status, splice.Reason)
	}
	if splice.Status == "inconclusive" && splice.ReasonCode != verification.InvalidModel {
		t.Fatalf("splice inconclusive reason_code = %q, want %q (reason=%q)", splice.ReasonCode, verification.InvalidModel, splice.Reason)
	}

	// Positive control: a genuinely broken contract on the same (Seq String)
	// signature must still be reported as a counterexample.
	broken, ok := byFunc["spliceBroken"]
	if !ok {
		t.Fatalf("missing result for spliceBroken in %+v", report.Results)
	}
	if broken.Status != "counterexample" || broken.ReasonCode != verification.Counterexample {
		t.Fatalf("spliceBroken = %s (%s, %q), want counterexample (%s)",
			broken.Status, broken.ReasonCode, broken.Reason, verification.Counterexample)
	}
}

// Verifies Layer 2 end-to-end through smt.Verify: even when Z3 returns a
// model_validate-passing counterexample, if opts.Replay reports that the
// contract holds at runtime on those inputs, smt.Verify demotes the verdict
// to inconclusive (verification.InvalidModel).
func TestVerify_CounterexampleDemotedWhenReplayReportsHeld(t *testing.T) {
	source := `module repro/replay_demote

export pure func bad(x: int) -> int
  ensures { result > 0 }
{
  x - 1
}
`
	path := filepath.Join(t.TempDir(), "replay_demote.ail")
	if err := os.WriteFile(path, []byte(source), 0o600); err != nil {
		t.Fatal(err)
	}

	called := false
	report, _ := verifySourceWith(t, path, source, smt.VerifyOptions{
		Replay: func(funcName string, args []smt.WitnessArg) smt.ReplayOutcome {
			called = true
			return smt.ReplayOutcome{Held: true, Detail: "contracts hold at runtime (synthetic)"}
		},
	})
	if !called {
		t.Fatal("expected opts.Replay to be invoked to validate counterexample")
	}
	if report.Counterexample != 0 || report.Inconclusive != 1 {
		t.Fatalf("tally = (counterexample=%d, inconclusive=%d), want (0, 1)", report.Counterexample, report.Inconclusive)
	}
	if len(report.Results) != 1 || report.Results[0].ReasonCode != verification.InvalidModel {
		t.Fatalf("results = %+v, want single inconclusive with %q", report.Results, verification.InvalidModel)
	}
	tally := report.Tally()
	if got := verification.Classify(tally); got != verification.OutcomeInconclusive {
		t.Fatalf("Classify = %q, want %q", got, verification.OutcomeInconclusive)
	}
	if verification.ExitCode(tally, verification.ExitPolicy{}) != 1 {
		t.Fatal("default exit policy must fail on inconclusive")
	}
	if verification.ExitCode(tally, verification.ExitPolicy{AllowInconclusive: true}) != 0 {
		t.Fatal("--allow-inconclusive must accept inconclusive")
	}
}
