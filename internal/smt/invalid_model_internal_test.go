package smt

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/sunholo-data/ailang/internal/verification"
)

// validatingFakeSolver is a solver that answers sat with a model, and disowns
// that model only when it was asked to validate models, as Z3 does.
func validatingFakeSolver(t *testing.T, modelValue string) string {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("the fake solver is a sh script")
	}
	path := filepath.Join(t.TempDir(), "validating-solver")
	script := `#!/bin/sh
echo sat
case "$*" in *model_validate=true*) echo '(error "line 12 column 10: an invalid model was generated")' ;; esac
echo '((define-fun $p_s () String ` + modelValue + `))'
exit 1
`
	if err := os.WriteFile(path, []byte(script), 0o700); err != nil {
		t.Fatal(err)
	}
	return path
}

// TestSolve_DetectsInvalidModel: Solve asks the solver to validate its model
// and records that it was disowned, keeping the model for witness replay.
func TestSolve_DetectsInvalidModel(t *testing.T) {
	res, err := Solve("(check-sat)\n", SolverConfig{Z3Path: validatingFakeSolver(t, `"a"`)})
	if err != nil {
		t.Fatal(err)
	}
	if res.Status != StatusCounterexample || !res.InvalidModel {
		t.Fatalf("status %v, InvalidModel %v, want sat with an invalid model (output %q)", res.Status, res.InvalidModel, res.RawOutput)
	}
	if len(res.Model) != 1 || res.Model[0].Name != "$p_s" {
		t.Fatalf("model %+v, want the $p_s binding", res.Model)
	}
}

// TestModelDisowned: only the solver's own error line counts, not a model
// value that happens to hold the same text.
func TestModelDisowned(t *testing.T) {
	const msg = "an invalid model was generated"
	for _, tc := range []struct {
		name, output string
		want         bool
	}{
		{"error line", "sat\n(error \"line 12 column 10: " + msg + "\")\n()", true},
		{"valid model", "sat\n()", false},
		{"text in a string value", "sat\n(\n  (define-fun $p_s () String\n    \"" + msg + "\")\n)", false},
		{"another error", "sat\n(error \"line 3 column 1: model is not available\")", false},
	} {
		if got := modelDisowned(tc.output); got != tc.want {
			t.Errorf("%s: modelDisowned = %v, want %v", tc.name, got, tc.want)
		}
	}
}

// TestSolveOutcome_InvalidModelIsInconclusive: a disowned model is neither a
// violation nor a solver failure, and the reason says why.
func TestSolveOutcome_InvalidModelIsInconclusive(t *testing.T) {
	model := []ModelBinding{{Name: "$p_s", Sort: "String", Value: `"a"`}}
	sat := &SolverResult{Status: StatusCounterexample, InvalidModel: true, Model: model}
	vr := solverVerifyResult("f", sat, 0, false)
	if vr.Status != "inconclusive" || vr.ReasonCode != verification.SolverUnknown || vr.BoundedDepth != 0 {
		t.Fatalf("invalid model -> %+v, want inconclusive/solver_unknown", vr)
	}
	if !strings.Contains(vr.Reason, "invalid model") || !strings.Contains(vr.Reason, "neither a proof nor a confirmed violation") {
		t.Errorf("reason %q does not explain the invalid model", vr.Reason)
	}
	if len(vr.Model) != 0 {
		t.Errorf("disowned model surfaced by default: %+v", vr.Model)
	}
	if v := solverVerifyResult("f", sat, 0, true); len(v.Model) != 1 {
		t.Errorf("verbose must keep the model for debugging, got %+v", v.Model)
	}
}

// TestInvalidModel_ReplayStillConfirms: the runtime outranks the disowned
// model, so inputs that really break the contract are still a violation.
func TestInvalidModel_ReplayStillConfirms(t *testing.T) {
	model := []ModelBinding{{Name: ParamRenamePrefix + "b", Sort: "Bool", Value: "true", Term: &SExpr{Atom: "true"}}}
	params := []FunctionParam{{Name: "b"}}
	vr := solverVerifyResult("f", &SolverResult{Status: StatusCounterexample, InvalidModel: true, Model: model}, 0, false)
	for _, violated := range []bool{true, false} {
		got := replayInconclusive(vr, "f", params, model, "", func(string, []WitnessArg) ReplayOutcome {
			return ReplayOutcome{Violated: violated, Detail: "detail"}
		})
		want := "inconclusive"
		if violated {
			want = "counterexample"
		}
		if got.Status != want || got.WitnessReplayed != violated {
			t.Errorf("violated=%v: status %q replayed %v, want %q", violated, got.Status, got.WitnessReplayed, want)
		}
	}
}

// TestCallObligation_InvalidModel: a call obligation whose model is disowned is
// undecided. It is not a violation, no unrolling is blamed for it, and an
// overflow query does not offer the model as an overflowing input.
func TestCallObligation_InvalidModel(t *testing.T) {
	cfg := SolverConfig{Z3Path: validatingFakeSolver(t, `"a"`)}
	verified := VerifyResult{Function: "f", Status: "verified"}
	run := func(callee string) VerifyResult {
		enc := &EncodeResult{Obligations: []CallObligation{{Callee: callee, SMTLib: "(check-sat)\n"}}}
		return checkCallObligations(verified, "f", enc, cfg, 0, VerifyOptions{})
	}

	vr := run("callee")
	if vr.Status != "inconclusive" || strings.Contains(vr.Reason, "bounded unrolling") || !strings.Contains(vr.Reason, "callee") {
		t.Errorf("requires obligation: %q %q, want inconclusive naming callee without blaming unrolling", vr.Status, vr.Reason)
	}

	vr = run(obligationInt64)
	if vr.Status != "verified" || len(vr.Caveats) != 1 {
		t.Fatalf("int64 obligation: %+v, want verified with one caveat", vr)
	}
	if c := vr.Caveats[0]; c.Kind != CaveatIntOverflowUndecided || len(c.Model) != 0 {
		t.Errorf("int64 caveat %+v, want %s without a model", c, CaveatIntOverflowUndecided)
	}
}
