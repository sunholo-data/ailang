package smt

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/sunholo-data/ailang/internal/ast"
	"github.com/sunholo-data/ailang/internal/pipeline"
)

// TestRecogniseInductionShapes pins the recogniser on every fixture, near
// misses included: a plan for a shape that does not strictly decrease would
// make the induction hypothesis unsound (non-termination), so this test is the
// one a broken decrease check must fail (mutation-tested).
func TestRecogniseInductionShapes(t *testing.T) {
	path := filepath.Join("testdata", "recursion", "induction.ail")
	src, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	result, err := pipeline.Run(pipeline.Config{DryLink: true, RelaxModules: true}, pipeline.Source{Code: string(src), Filename: path})
	if err != nil || len(result.Errors) > 0 {
		t.Fatalf("compile: %v %v", err, result.Errors)
	}
	prog := result.Artifacts.Core
	surface := make(map[string]*ast.FuncDecl)
	for _, f := range result.Artifacts.AST.Funcs {
		surface[f.Name] = f
	}
	// "" = no plan (bounded unrolling stands).
	want := map[string]map[string]string{
		InductionModeStructural: {
			"okLen": "structural on xs", "okSumPos": "structural on xs", "okTake": "structural on hs",
			"okReq": "structural on xs", "okPairs": "structural on xs",
			"badLen": "structural on xs", "badLenLt3": "structural on xs", "badReq": "structural on xs",
			"nearSame": "", "nearOther": "", "nearRebuilt": "", "nearMixed": "",
			"nearMutual": "", "nearWhole": "", "cdSumTo": "", "cdBad": "", "cdNoFloor": "", "cdUp": "",
		},
		InductionModeStructCountdown: {
			"okLen": "structural on xs", "nearSame": "", "nearOther": "", "nearRebuilt": "", "nearMixed": "",
			"cdSumTo": "countdown on n", "cdBad": "countdown on n", "cdNoFloor": "countdown on n", "cdUp": "",
		},
		InductionOff: {"okLen": "", "cdSumTo": ""},
	}
	for mode, cases := range want {
		for name, label := range cases {
			body := FindFunctionBody(prog, name)
			if body == nil {
				t.Fatalf("%s: no body", name)
			}
			params, inner := UnwrapLambdaParams(name, surface, body)
			plan := recogniseInduction(mode, name, params, inner, prog.Meta[name], prog, nil)
			got := ""
			if plan != nil {
				got = plan.Label()
			}
			if got != label {
				t.Errorf("mode %s, %s: plan %q, want %q", mode, name, got, label)
			}
		}
	}
}

// A bounded-verified row is only replaced by an inductive one that adds no new
// caveat kind: the hypothesis can invent a spurious int_overflow model.
func TestAddsCaveatKind(t *testing.T) {
	ov := Caveat{Kind: CaveatIntOverflow}
	if !addsCaveatKind(VerifyResult{Caveats: []Caveat{ov}}, VerifyResult{}) {
		t.Fatal("a new int_overflow caveat must count as added")
	}
	if addsCaveatKind(VerifyResult{Caveats: []Caveat{ov}}, VerifyResult{Caveats: []Caveat{ov}}) {
		t.Fatal("a caveat the bounded row already had is not added")
	}
	if addsCaveatKind(VerifyResult{}, VerifyResult{Caveats: []Caveat{ov}}) {
		t.Fatal("dropping a caveat is not adding one")
	}
}
