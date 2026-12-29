//go:build !windows

package smt

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/sunholo-data/ailang/internal/verification"
)

// rejectedModelOutput is what Z3 prints when model_validate rejects its model.
const rejectedModelOutput = `sat
(error "line 4 column 10: an invalid model was generated")
(
  (define-fun $p_x () Int
    7)
)`

// fakeSolver writes a solver that prints output when it is asked to validate
// its model, and a plain sat otherwise, so a dropped flag fails these tests.
func fakeSolver(t *testing.T, output string) SolverConfig {
	t.Helper()
	path := filepath.Join(t.TempDir(), "fake-z3")
	script := fmt.Sprintf("#!/bin/sh\ncase \" $* \" in\n*\" model_validate=true \"*) cat <<'EOF'\n%s\nEOF\n;;\n*) echo sat ;;\nesac\n", output)
	if err := os.WriteFile(path, []byte(script), 0o700); err != nil {
		t.Fatal(err)
	}
	return SolverConfig{Z3Path: path, Timeout: 20 * time.Second}
}

func TestSolve_MarksAModelTheSolverRejects(t *testing.T) {
	for name, tc := range map[string]struct {
		output  string
		invalid bool
	}{
		"rejected": {rejectedModelOutput, true},
		"accepted": {"sat\n(\n  (define-fun $p_x () Int\n    7)\n)", false},
		// The phrase inside a model value is data, not a verdict on the model.
		"in a value": {"sat\n(\n  (define-fun $p_s () String\n    \"an invalid model was generated\")\n)", false},
	} {
		t.Run(name, func(t *testing.T) {
			res, err := Solve("(check-sat)\n(get-model)\n", fakeSolver(t, tc.output))
			if err != nil {
				t.Fatal(err)
			}
			if res.Status != StatusCounterexample || res.InvalidModel != tc.invalid || len(res.Model) != 1 {
				t.Fatalf("status %v, invalid %v, model %+v; want sat, invalid %v, one binding", res.Status, res.InvalidModel, res.Model, tc.invalid)
			}
		})
	}
}

func TestSolverVerifyResult_InvalidModelIsInconclusive(t *testing.T) {
	model := []ModelBinding{{Name: "$p_x", Sort: "Int", Value: "7"}}
	sat := &SolverResult{Status: StatusCounterexample, Model: model, InvalidModel: true}

	vr := solverVerifyResult("f", sat, 0, false)
	if vr.Status != "inconclusive" || vr.ReasonCode != verification.SolverInvalidModel || len(vr.Model) != 0 {
		t.Fatalf("invalid model reported as %+v", vr)
	}
	if v := solverVerifyResult("f", sat, 0, true); len(v.Model) != 1 {
		t.Fatalf("verbose must keep the rejected model for debugging: %+v", v)
	}
	if v := solverVerifyResult("f", sat, 2, false); v.ReasonCode != verification.BoundedInconclusive {
		t.Fatalf("a bounded sat keeps its own reason: %+v", v)
	}
}

// TestCheckCallObligations_InvalidModel: an obligation query whose model Z3
// rejects is undecided. It is not a violation, and the default int64 caveat
// must not show the rejected input as an overflow witness.
func TestCheckCallObligations_InvalidModel(t *testing.T) {
	cfg := fakeSolver(t, rejectedModelOutput)
	verified := VerifyResult{Function: "f", Status: "verified"}

	call := &EncodeResult{Obligations: []CallObligation{{Callee: "pos", SMTLib: "(check-sat)"}}}
	r := checkCallObligations(verified, "f", call, cfg, 0, VerifyOptions{})
	if r.Status != "inconclusive" || r.ReasonCode != verification.SolverInvalidModel {
		t.Errorf("call obligation: %+v", r)
	}
	if !strings.Contains(r.Reason, "call to pos") || strings.Contains(r.Reason, "bounded unrolling") {
		t.Errorf("call obligation reason: %q", r.Reason)
	}

	overflow := &EncodeResult{Obligations: []CallObligation{{Callee: obligationInt64, SMTLib: "(check-sat)"}}}
	for _, depth := range []int{0, 2} {
		r = checkCallObligations(verified, "f", overflow, cfg, depth, VerifyOptions{})
		if r.Status != "verified" || len(r.Caveats) != 1 {
			t.Fatalf("depth %d: overflow obligation: %+v", depth, r)
		}
		if c := r.Caveats[0]; c.Kind != CaveatIntOverflowUndecided || len(c.Model) != 0 {
			t.Errorf("depth %d: overflow caveat: %+v", depth, c)
		}
	}
}

// TestReplayInconclusive_InvalidModel: replay may still confirm the input at
// runtime; if the contract holds there, the result stays inconclusive.
func TestReplayInconclusive_InvalidModel(t *testing.T) {
	term := func(s string) *SExpr {
		exprs, err := ParseSExprs(s)
		if err != nil || len(exprs) != 1 {
			t.Fatalf("parse %q: %v", s, err)
		}
		return exprs[0]
	}
	model := []ModelBinding{{Name: "$p_x", Sort: "Int", Value: "7", Term: term("7")}}
	params := []FunctionParam{{Name: "x"}}
	for _, violated := range []bool{true, false} {
		vr := solverVerifyResult("f", &SolverResult{Status: StatusCounterexample, Model: model, InvalidModel: true}, 0, false)
		got := replayInconclusive(vr, "f", params, model, "", func(string, []WitnessArg) ReplayOutcome {
			return ReplayOutcome{Violated: violated, Detail: "ran"}
		})
		want := "inconclusive"
		if violated {
			want = "counterexample"
		}
		if got.Status != want || got.WitnessReplayed != violated {
			t.Errorf("violated=%v: %+v, want status %s", violated, got, want)
		}
	}
}
