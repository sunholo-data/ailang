package types

import (
	"fmt"
	"testing"

	"github.com/sunholo-data/ailang/internal/core"
)

// M-TYPECHECK-ANNOTATED-SCC-BUDGET unit tests in internal/types.

// buildSyntheticLetChain builds `let v0 = x + 1 in let v1 = v0 + 1 in ... in v{n-1}`
// inside a lambda `\x. ...` to directly test incremental SolveConstraints linearity.
func buildSyntheticLetChain(n int) core.CoreExpr {
	id := uint64(1)
	nextID := func() uint64 {
		cur := id
		id++
		return cur
	}
	var body core.CoreExpr = &core.Var{CoreNode: core.CoreNode{NodeID: nextID()}, Name: fmt.Sprintf("v%d", n-1)}
	for i := n - 1; i >= 0; i-- {
		prevName := "x"
		if i > 0 {
			prevName = fmt.Sprintf("v%d", i-1)
		}
		rhs := &core.App{
			CoreNode: core.CoreNode{NodeID: nextID()},
			Func:     &core.Var{CoreNode: core.CoreNode{NodeID: nextID()}, Name: "add_Int"},
			Args: []core.CoreExpr{
				&core.Var{CoreNode: core.CoreNode{NodeID: nextID()}, Name: prevName},
				&core.Lit{CoreNode: core.CoreNode{NodeID: nextID()}, Kind: core.IntLit, Value: int64(i + 1)},
			},
		}
		body = &core.Let{
			CoreNode: core.CoreNode{NodeID: nextID()},
			Name:     fmt.Sprintf("v%d", i),
			Value:    rhs,
			Body:     body,
		}
	}
	return &core.Lambda{
		CoreNode: core.CoreNode{NodeID: nextID()},
		Params:   []string{"x"},
		Body:     body,
	}
}

func TestIncrementalSolveConstraintsLinearSteps(t *testing.T) {
	measure := func(n int) uint64 {
		tc := NewCoreTypeChecker()
		env := NewTypeEnvWithBuiltins()
		expr := buildSyntheticLetChain(n)
		var checkErr error
		steps := CountTypeCheckSteps(fmt.Sprintf("let_%d", n), func() {
			_, _, _, _, checkErr = tc.InferWithConstraints(expr, env)
		})
		if checkErr != nil {
			t.Fatalf("InferWithConstraints(%d-let) failed: %v", n, checkErr)
		}
		return steps
	}

	s10 := measure(10)
	s40 := measure(40)
	ratio := float64(s40) / float64(s10)
	t.Logf("synthetic let chain: 10-let=%d 40-let=%d ratio=%.2fx", s10, s40, ratio)
	if ratio >= 5.5 {
		t.Fatalf("40-let / 10-let step ratio = %.2fx (s40=%d, s10=%d); want < 5.5x", ratio, s40, s10)
	}
}

// buildSyntheticAnnotatedCycle builds a 6-binding LetRec where each binding
// has explicit param/return annotations (int -> int) and a body with local lets
// calling the next binding in the cycle.
func buildSyntheticAnnotatedCycle(cyclic, annotateAll bool) (*core.LetRec, map[uint64][]Type, map[uint64]Type) {
	id := uint64(100)
	nextID := func() uint64 {
		cur := id
		id++
		return cur
	}
	paramAnnots := make(map[uint64][]Type)
	retAnnots := make(map[uint64]Type)
	bindings := make([]core.RecBinding, 6)

	for i := 0; i < 6; i++ {
		next := (i + 1) % 6
		var tail core.CoreExpr
		if i == 5 && !cyclic {
			tail = &core.Var{CoreNode: core.CoreNode{NodeID: nextID()}, Name: "t4"}
		} else {
			tail = &core.App{
				CoreNode: core.CoreNode{NodeID: nextID()},
				Func:     &core.Var{CoreNode: core.CoreNode{NodeID: nextID()}, Name: fmt.Sprintf("f%d", next)},
				Args:     []core.CoreExpr{&core.Var{CoreNode: core.CoreNode{NodeID: nextID()}, Name: "t4"}},
			}
		}
		body := tail
		for k := 4; k >= 0; k-- {
			prev := "n"
			if k > 0 {
				prev = fmt.Sprintf("t%d", k-1)
			}
			rhs := &core.App{
				CoreNode: core.CoreNode{NodeID: nextID()},
				Func:     &core.Var{CoreNode: core.CoreNode{NodeID: nextID()}, Name: "add_Int"},
				Args: []core.CoreExpr{
					&core.Var{CoreNode: core.CoreNode{NodeID: nextID()}, Name: prev},
					&core.Lit{CoreNode: core.CoreNode{NodeID: nextID()}, Kind: core.IntLit, Value: int64(k + 1)},
				},
			}
			body = &core.Let{
				CoreNode: core.CoreNode{NodeID: nextID()},
				Name:     fmt.Sprintf("t%d", k),
				Value:    rhs,
				Body:     body,
			}
		}
		lamID := nextID()
		lam := &core.Lambda{
			CoreNode: core.CoreNode{NodeID: lamID},
			Params:   []string{"n"},
			Body:     body,
		}
		if annotateAll || i > 0 {
			paramAnnots[lamID] = []Type{TInt}
			retAnnots[lamID] = TInt
		}
		bindings[i] = core.RecBinding{
			Name:  fmt.Sprintf("f%d", i),
			Value: lam,
		}
	}

	letrec := &core.LetRec{
		CoreNode: core.CoreNode{NodeID: nextID()},
		Bindings: bindings,
		Body: &core.App{
			CoreNode: core.CoreNode{NodeID: nextID()},
			Func:     &core.Var{CoreNode: core.CoreNode{NodeID: nextID()}, Name: "f0"},
			Args:     []core.CoreExpr{&core.Lit{CoreNode: core.CoreNode{NodeID: nextID()}, Kind: core.IntLit, Value: int64(1)}},
		},
	}
	return letrec, paramAnnots, retAnnots
}

func TestSplitAnnotatedLetRecUnit(t *testing.T) {
	t.Run("fully_annotated_scc_splits_cleanly", func(t *testing.T) {
		letrec, pAnnots, rAnnots := buildSyntheticAnnotatedCycle(true, true)
		tc := NewCoreTypeChecker()
		tc.SetParamTypeAnnotations(pAnnots)
		tc.SetReturnTypeAnnotations(rAnnots)
		env := NewTypeEnvWithBuiltins()

		var err error
		steps := CountTypeCheckSteps("split_scc_6", func() {
			_, _, _, _, err = tc.InferWithConstraints(letrec, env)
		})
		if err != nil {
			t.Fatalf("fully annotated 6-binding LetRec failed: %v", err)
		}
		finalType, ok := tc.CoreTI.Get(letrec.Body.ID())
		if !ok || !finalType.Equals(TInt) {
			t.Fatalf("got CoreTI[body] = %v (ok=%v), want int", finalType, ok)
		}
		t.Logf("synthetic 6-binding annotated LetRec: steps=%d", steps)
		if steps > 1200 {
			t.Fatalf("synthetic 6-binding annotated LetRec steps = %d; want <= 1200", steps)
		}
	})

	t.Run("partially_annotated_scc_falls_back_cleanly", func(t *testing.T) {
		letrec, pAnnots, rAnnots := buildSyntheticAnnotatedCycle(true, false)
		tc := NewCoreTypeChecker()
		tc.SetParamTypeAnnotations(pAnnots)
		tc.SetReturnTypeAnnotations(rAnnots)
		env := NewTypeEnvWithBuiltins()

		_, _, _, _, err := tc.InferWithConstraints(letrec, env)
		if err != nil {
			t.Fatalf("partially annotated 6-binding LetRec failed: %v", err)
		}
		finalType, ok := tc.CoreTI.Get(letrec.Body.ID())
		if !ok || !finalType.Equals(TInt) {
			t.Fatalf("got CoreTI[body] = %v (ok=%v), want int", finalType, ok)
		}
	})

	t.Run("annotated_scc_type_error_still_reported", func(t *testing.T) {
		letrec, pAnnots, rAnnots := buildSyntheticAnnotatedCycle(true, true)
		// Break binding 0's return annotation to string while body returns int.
		lam0 := letrec.Bindings[0].Value.(*core.Lambda)
		rAnnots[lam0.ID()] = TString

		tc := NewCoreTypeChecker()
		tc.SetParamTypeAnnotations(pAnnots)
		tc.SetReturnTypeAnnotations(rAnnots)
		env := NewTypeEnvWithBuiltins()

		_, _, _, _, err := tc.InferWithConstraints(letrec, env)
		if err == nil {
			t.Fatal("expected type error for mismatched return annotation in annotated LetRec, got nil")
		}
	})
}
