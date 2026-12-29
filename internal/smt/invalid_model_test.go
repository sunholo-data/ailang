//go:build !windows

package smt

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/sunholo-data/ailang/internal/types"
	"github.com/sunholo-data/ailang/internal/verification"
)

func writeFakeSolver(t *testing.T, body string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "fake-z3")
	script := "#!/bin/sh\n" + body + "\n"
	if err := os.WriteFile(path, []byte(script), 0o700); err != nil {
		t.Fatalf("write fake solver: %v", err)
	}
	return path
}

func TestSolve_PassesModelValidateFlag(t *testing.T) {
	argsFile := filepath.Join(t.TempDir(), "args.txt")
	fake := writeFakeSolver(t, fmt.Sprintf(`printf '%%s\n' "$@" > %q
echo unsat`, argsFile))

	res, err := Solve("(check-sat)\n", SolverConfig{Z3Path: fake, Timeout: 5 * time.Second})
	if err != nil {
		t.Fatalf("Solve: %v", err)
	}
	if res.Status != StatusVerified {
		t.Fatalf("status = %v, want StatusVerified", res.Status)
	}
	raw, err := os.ReadFile(argsFile)
	if err != nil {
		t.Fatalf("read args: %v", err)
	}
	if !strings.Contains(string(raw), "model_validate=true") {
		t.Fatalf("Z3 args %q missing model_validate=true", string(raw))
	}
}

func TestSolve_InvalidModelOutputClassifiedAsInvalidModel(t *testing.T) {
	fake := writeFakeSolver(t, `cat <<'EOF'
sat
(error "line 12 column 10: an invalid model was generated")
(
  (define-fun $p_x () Int
    0)
)
EOF
exit 1`)

	res, err := Solve("(declare-const $p_x Int)\n(check-sat)\n(get-model)\n", SolverConfig{Z3Path: fake, Timeout: 5 * time.Second})
	if err != nil {
		t.Fatalf("Solve: %v", err)
	}
	if res.Status != StatusUnknown {
		t.Fatalf("status = %v, want StatusUnknown", res.Status)
	}
	if res.ReasonCode != verification.InvalidModel {
		t.Fatalf("reason_code = %q, want %q", res.ReasonCode, verification.InvalidModel)
	}
	if !strings.Contains(res.Error, "an invalid model was generated") {
		t.Fatalf("error = %q, want invalid-model diagnostic", res.Error)
	}
	if len(res.Model) != 1 || res.Model[0].Name != "$p_x" {
		t.Fatalf("parsed model = %+v, want [$p_x]", res.Model)
	}
}

func TestSolveOutcome_InvalidModelIsInconclusive(t *testing.T) {
	model := []ModelBinding{{Name: "$p_x", Sort: "Int", Value: "0"}}
	res := &SolverResult{
		Status:     StatusUnknown,
		ReasonCode: verification.InvalidModel,
		Error:      `(error "line 12 column 10: an invalid model was generated")`,
		Model:      model,
	}

	vr := solverVerifyResult("splice", res, 0, false)
	if vr.Status != "inconclusive" {
		t.Fatalf("status = %q, want inconclusive", vr.Status)
	}
	if vr.ReasonCode != verification.InvalidModel {
		t.Fatalf("reason_code = %q, want %q", vr.ReasonCode, verification.InvalidModel)
	}
	if !strings.Contains(vr.Reason, "invalid model") {
		t.Fatalf("reason %q does not mention invalid model", vr.Reason)
	}
	if len(vr.Model) != 0 {
		t.Fatalf("non-verbose invalid model should withhold model bindings, got %+v", vr.Model)
	}

	verbose := solverVerifyResult("splice", res, 0, true)
	if len(verbose.Model) != 1 {
		t.Fatalf("verbose invalid model should retain model for debugging, got %+v", verbose.Model)
	}

	report := &VerifyReport{}
	report.tally(vr)
	if report.Inconclusive != 1 || report.Counterexample != 0 || report.Errors != 0 || report.Verified != 0 {
		t.Fatalf("unexpected tally: %+v", report)
	}
}

func TestValidateCounterexample(t *testing.T) {
	params := []FunctionParam{{Name: "x", Type: &types.TCon{Name: "int"}}}
	term, err := ParseSExprs("0")
	if err != nil || len(term) != 1 {
		t.Fatalf("parse term: %v", err)
	}
	model := []ModelBinding{{Name: "$p_x", Sort: "Int", Value: "0", Term: term[0]}}
	base := VerifyResult{
		Function:   "f",
		Status:     "counterexample",
		ReasonCode: verification.Counterexample,
		Model:      model,
	}

	t.Run("demotes when contract holds at runtime", func(t *testing.T) {
		got := validateCounterexample(base, "f", params, model, "", func(fn string, args []WitnessArg) ReplayOutcome {
			return ReplayOutcome{Held: true, Detail: "contracts hold at runtime for x = 0"}
		}, false)
		if got.Status != "inconclusive" || got.ReasonCode != verification.InvalidModel {
			t.Fatalf("got %s (%s), want inconclusive (%s)", got.Status, got.ReasonCode, verification.InvalidModel)
		}
		if len(got.Model) != 0 {
			t.Fatalf("non-verbose demoted result should withhold model, got %+v", got.Model)
		}
		if !strings.Contains(got.Reason, "contracts hold at runtime") {
			t.Fatalf("reason %q should carry replay detail", got.Reason)
		}

		gotVerbose := validateCounterexample(base, "f", params, model, "", func(fn string, args []WitnessArg) ReplayOutcome {
			return ReplayOutcome{Held: true, Detail: "contracts hold at runtime for x = 0"}
		}, true)
		if len(gotVerbose.Model) != 1 {
			t.Fatalf("verbose demoted result should keep model, got %+v", gotVerbose.Model)
		}
	})

	t.Run("keeps counterexample when runtime confirms violation", func(t *testing.T) {
		got := validateCounterexample(base, "f", params, model, "", func(fn string, args []WitnessArg) ReplayOutcome {
			return ReplayOutcome{Violated: true, Detail: "ensures clause 1 is false for x = 0"}
		}, false)
		if got.Status != "counterexample" || got.ReasonCode != verification.Counterexample || len(got.Model) != 1 {
			t.Fatalf("confirmed violation changed: %+v", got)
		}
	})

	t.Run("keeps counterexample when replay is undecided", func(t *testing.T) {
		got := validateCounterexample(base, "f", params, model, "", func(fn string, args []WitnessArg) ReplayOutcome {
			return ReplayOutcome{Detail: "running f raised division by zero"}
		}, false)
		if got.Status != "counterexample" || got.ReasonCode != verification.Counterexample {
			t.Fatalf("undecided replay silently demoted counterexample: %+v", got)
		}
	})

	t.Run("keeps counterexample when model cannot convert to witness args", func(t *testing.T) {
		got := validateCounterexample(base, "f", params, nil, "", func(fn string, args []WitnessArg) ReplayOutcome {
			t.Fatal("replay must not be called when witnessArgs fails")
			return ReplayOutcome{}
		}, false)
		if got.Status != "counterexample" || got.ReasonCode != verification.Counterexample {
			t.Fatalf("unconvertible model silently demoted counterexample: %+v", got)
		}
	})
}

func TestCheckCallObligations_InvalidModelHandling(t *testing.T) {
	fake := writeFakeSolver(t, `cat <<'EOF'
sat
(error "line 4 column 1: an invalid model was generated")
(
  (define-fun $p_x () Int 0)
)
EOF
exit 1`)
	cfg := SolverConfig{Z3Path: fake, Timeout: 5 * time.Second}

	t.Run("int64 overflow obligation becomes undecided caveat, not overflow caveat", func(t *testing.T) {
		enc := &EncodeResult{
			Obligations: []CallObligation{{Callee: obligationInt64, SMTLib: "(check-sat)\n"}},
		}
		vr := checkCallObligations(VerifyResult{Function: "f", Status: "verified"}, "f", enc, cfg, 0, VerifyOptions{})
		if vr.Status != "verified" {
			t.Fatalf("status = %q, want verified with caveat", vr.Status)
		}
		if len(vr.Caveats) != 1 || vr.Caveats[0].Kind != CaveatIntOverflowUndecided {
			t.Fatalf("caveats = %+v, want single %q", vr.Caveats, CaveatIntOverflowUndecided)
		}
	})

	t.Run("callee requires obligation does not blame bounded unrolling", func(t *testing.T) {
		enc := &EncodeResult{
			Obligations: []CallObligation{{Callee: "helper", SMTLib: "(check-sat)\n"}},
		}
		vr := checkCallObligations(VerifyResult{Function: "f", Status: "verified"}, "f", enc, cfg, 0, VerifyOptions{})
		if vr.Status != "inconclusive" || vr.ReasonCode != verification.InvalidModel {
			t.Fatalf("got %s (%s), want inconclusive (%s)", vr.Status, vr.ReasonCode, verification.InvalidModel)
		}
		if strings.Contains(vr.Reason, "bounded unrolling") {
			t.Fatalf("reason %q must not blame bounded unrolling for invalid model", vr.Reason)
		}
	})
}
