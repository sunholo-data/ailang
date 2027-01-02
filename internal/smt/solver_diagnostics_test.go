package smt

import (
	"strings"
	"testing"

	"github.com/sunholo-data/ailang/internal/verification"
)

// A check-sat answer does not excuse a later encoding error (#2942).
func TestSolveTrailingEncodingError(t *testing.T) {
	if !Z3Available() {
		t.Skip("Z3 not installed")
	}
	for _, assertion := range []string{"false", "true"} {
		t.Run(assertion, func(t *testing.T) {
			script := "(assert " + assertion + ")\n(check-sat)\n(get-model)\n(assert missing_symbol)\n"
			res, err := Solve(script, DefaultSolverConfig())
			if err != nil {
				t.Fatal(err)
			}
			row := solverVerifyResult("broken", res, 0, false)
			if row.Status != "error" || row.ReasonCode != verification.VerifierError || !strings.Contains(row.Reason, "missing_symbol") {
				t.Errorf("expected verifier error preserving the diagnostic, got %+v (Z3: %s)", row, res.RawOutput)
			}
			tally := TallyResults([]VerifyResult{{Function: "good", Status: "verified"}, row})
			if verification.ExitCode(tally, verification.ExitPolicy{}) == 0 {
				t.Error("verify would exit successfully despite the encoding error")
			}
		})
	}
}

func TestUnsatDiagnostics(t *testing.T) {
	const noModel = `(error "line 3 column 48: model is not available")`
	if !validUnsatOutput(noModel+"\n"+noModel, nil) {
		t.Error("get-model and get-value both fail after unsat")
	}
	if validUnsatOutput(noModel+"\n"+`(error "unexpected command")`, nil) {
		t.Error("accepted a second, unrelated error")
	}
}

func TestSatDiagnostics(t *testing.T) {
	model := `((define-fun msg () String "(error an invalid model was generated)"))`
	if invalid, failed := satDiagnostics(model); invalid != "" || failed {
		t.Error("misread a string in a model as a diagnostic")
	}
	if _, failed := satDiagnostics(model + "\n" + `(error "unknown constant")`); !failed {
		t.Error("ignored a diagnostic after a model")
	}
}
