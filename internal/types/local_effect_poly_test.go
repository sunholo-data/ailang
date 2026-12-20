package types

import (
	"testing"

	"github.com/sunholo-data/ailang/internal/core"
)

func TestReanchorWrittenSub_PreservesWrittenTail(t *testing.T) {
	tc := NewCoreTypeChecker()
	ctx := NewInferenceContext()
	base := NewTypeEnvWithBuiltins()
	ctx.baseEnv = base

	// g: (int) -> int ! {e} (explicit written effect row variable)
	gType := &TFunc2{
		Params:    []Type{TInt},
		EffectRow: &Row{Kind: EffectRow, Labels: map[string]Type{}, Tail: &RowVar{Name: "e", Kind: EffectRow}},
		Return:    TInt,
	}
	env := base.Extend("g", gType)

	// Simulate RowUnifier unifying e and ρK into ρu1.
	sub := Substitution{
		"e":  &Row{Kind: EffectRow, Labels: map[string]Type{}, Tail: &RowVar{Name: "ρu1", Kind: EffectRow}},
		"ρK": &Row{Kind: EffectRow, Labels: map[string]Type{}, Tail: &RowVar{Name: "ρu1", Kind: EffectRow}},
	}
	safe := tc.reanchorWrittenSub(ctx, sub, env)

	if _, bound := safe["e"]; bound {
		t.Fatalf("expected written row var e to be left unbound in safe sub, got %v", safe["e"])
	}
	gotK, ok := safe["ρK"].(*Row)
	if !ok || gotK.Tail == nil || gotK.Tail.Name != "e" {
		t.Fatalf("expected ρK to redirect straight to e, got %v", safe["ρK"])
	}
	gotU, ok := safe["ρu1"].(*Row)
	if !ok || gotU.Tail == nil || gotU.Tail.Name != "e" {
		t.Fatalf("expected ρu1 to point back to e, got %v", safe["ρu1"])
	}
}

func TestReanchorWrittenSub_KeepsAddedLabels(t *testing.T) {
	tc := NewCoreTypeChecker()
	ctx := NewInferenceContext()
	base := NewTypeEnvWithBuiltins()
	ctx.baseEnv = base

	gType := &TFunc2{
		Params:    []Type{TInt},
		EffectRow: &Row{Kind: EffectRow, Labels: map[string]Type{}, Tail: &RowVar{Name: "e", Kind: EffectRow}},
		Return:    TInt,
	}
	env := base.Extend("g", gType)

	// When e gains a concrete label (FS), reanchorWrittenSub must keep it.
	sub := Substitution{
		"e": &Row{Kind: EffectRow, Labels: map[string]Type{"FS": TUnit}, Tail: &RowVar{Name: "ρu1", Kind: EffectRow}},
	}
	safe := tc.reanchorWrittenSub(ctx, sub, env)
	got, ok := safe["e"].(*Row)
	if !ok || len(got.Labels) != 1 || got.Labels["FS"] == nil {
		t.Fatalf("expected FS label to be preserved on e, got %v", safe["e"])
	}
}

func TestIsLocalUnannotatedLambdaBinding(t *testing.T) {
	tc := NewCoreTypeChecker()
	ctx := NewInferenceContext()

	lam := &core.Lambda{CoreNode: core.CoreNode{NodeID: 10}, Params: []string{"x"}, Body: &core.Var{CoreNode: core.CoreNode{NodeID: 11}, Name: "x"}}
	rootLet := &core.Let{CoreNode: core.CoreNode{NodeID: 1}, Name: "top", Value: lam}
	innerLet := &core.Let{CoreNode: core.CoreNode{NodeID: 2}, Name: "h", Value: lam}
	ctx.declRoot = rootLet

	if tc.isLocalUnannotatedLambdaBinding(ctx, rootLet, lam) {
		t.Fatalf("top-level declRoot lambda must still close its effect row (#1091)")
	}
	if !tc.isLocalUnannotatedLambdaBinding(ctx, innerLet, lam) {
		t.Fatalf("local unannotated lambda must stay effect-polymorphic (#2404)")
	}
	if tc.isLocalUnannotatedLambdaBinding(ctx, innerLet, &core.Var{CoreNode: core.CoreNode{NodeID: 12}, Name: "g"}) {
		t.Fatalf("non-lambda alias must not be treated as a local unannotated lambda (#2521)")
	}

	// Explicitly annotated lambda (! {}) must close even when local.
	annotLam := &core.Lambda{CoreNode: core.CoreNode{NodeID: 20}, Params: []string{"x"}, Body: &core.Var{CoreNode: core.CoreNode{NodeID: 21}, Name: "x"}}
	tc.effectAnnots[20] = []string{}
	tc.effectAnnotsFull[20] = nil
	if tc.isLocalUnannotatedLambdaBinding(ctx, innerLet, annotLam) {
		t.Fatalf("explicitly annotated local lambda must close to its declared row")
	}
}

func TestOpenedSchemeRows_PropagateOnInstantiation(t *testing.T) {
	ctx := NewInferenceContext()
	ctx.openedLambdaTails = map[string]bool{"ρ1": true}
	scheme := &Scheme{
		TypeVars: []string{"α1"},
		RowVars:  []string{"ρ1"},
		Type: &TFunc2{
			ImplicitEffectContract: true,
			Params:                 []Type{&TVar2{Name: "α1", Kind: Star}},
			EffectRow:              &Row{Kind: EffectRow, Labels: map[string]Type{}, Tail: &RowVar{Name: "ρ1", Kind: EffectRow}},
			Return:                 &TVar2{Name: "α1", Kind: Star},
		},
	}
	ctx.recordOpenedSchemeRows(scheme)
	if !ctx.openedSchemeRows[scheme]["ρ1"] {
		t.Fatalf("expected ρ1 to be recorded as opened scheme row")
	}

	_, _, _, subs := scheme.instantiateWithSubs(ctx.freshType, nil)
	ctx.trackOpenedInstantiation(scheme, subs)
	freshRow, ok := subs["ρ1"].(*RowVar)
	if !ok {
		t.Fatalf("expected fresh RowVar for ρ1, got %T", subs["ρ1"])
	}
	if !ctx.openedLambdaTails[freshRow.Name] {
		t.Fatalf("expected instantiated row %q to be tracked in openedLambdaTails", freshRow.Name)
	}
}
