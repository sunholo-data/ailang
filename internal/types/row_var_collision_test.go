package types

import (
	"strings"
	"testing"

	"github.com/sunholo-data/ailang/internal/core"
)

// #2334: Unifier row-variable counters (ρ_empty_N and ρuN) must persist across
// InferWithConstraints and CheckCoreExpr calls on the same CoreTypeChecker.
// Otherwise a contract clause checking an open-record parameter whose scheme
// carries `ρ_empty_N` from the declaration body collides with the clause
// unifier's own `ρ_empty_N` and fails TC_REC_003 (occurs check).
func TestCoreTypeChecker_PersistsRowVarCounters(t *testing.T) {
	tc := NewCoreTypeChecker()
	env := NewTypeEnvWithBuiltins()

	// Seed the unifier's counters by calling saveFreshCounters after advancing
	// them on a first inference context, matching what happens when a
	// declaration body unifies open records and effect rows.
	ctx1 := NewInferenceContext()
	tc.restoreFreshCounters(ctx1)
	firstRec := ctx1.unifier.freshRowVarName()
	secondRec := ctx1.unifier.freshRowVarName()
	firstEff := ctx1.unifier.rowUnifier.freshRowVar(EffectRow)
	tc.saveFreshCounters(ctx1)

	if firstRec != "ρ_empty_1" || secondRec != "ρ_empty_2" {
		t.Fatalf("unexpected initial record row names: %q, %q", firstRec, secondRec)
	}
	if firstEff.Name != "ρu1" {
		t.Fatalf("unexpected initial unifier row name: %q", firstEff.Name)
	}

	// Running InferWithConstraints must not reset the persisted counters.
	lit := &core.Lit{CoreNode: core.CoreNode{NodeID: 1}, Kind: core.IntLit, Value: 42}
	if _, _, _, _, err := tc.InferWithConstraints(lit, env); err != nil {
		t.Fatalf("InferWithConstraints failed: %v", err)
	}

	ctx2 := NewInferenceContext()
	tc.restoreFreshCounters(ctx2)
	nextRec := ctx2.unifier.freshRowVarName()
	nextEff := ctx2.unifier.rowUnifier.freshRowVar(EffectRow)
	if nextRec == firstRec || nextRec == secondRec {
		t.Fatalf("record row name collided across calls: got %q", nextRec)
	}
	if nextEff.Name == firstEff.Name {
		t.Fatalf("unifier row name collided across calls: got %q", nextEff.Name)
	}

	// CheckCoreExpr must preserve them too.
	tc.saveFreshCounters(ctx2)
	if _, _, err := tc.CheckCoreExpr(lit, env); err != nil {
		t.Fatalf("CheckCoreExpr failed: %v", err)
	}
	ctx3 := NewInferenceContext()
	tc.restoreFreshCounters(ctx3)
	thirdRec := ctx3.unifier.freshRowVarName()
	thirdEff := ctx3.unifier.rowUnifier.freshRowVar(EffectRow)
	if thirdRec == nextRec || !strings.HasPrefix(thirdRec, "ρ_empty_") {
		t.Fatalf("record row counter did not persist across CheckCoreExpr: prev %q, got %q", nextRec, thirdRec)
	}
	if thirdEff.Name == nextEff.Name || !strings.HasPrefix(thirdEff.Name, "ρu") {
		t.Fatalf("unifier row counter did not persist across CheckCoreExpr: prev %q, got %q", nextEff.Name, thirdEff.Name)
	}
}

// Direct regression for the #2334 collision shape: a parameter whose type
// carries `ρ_empty_1` must unify cleanly with a field access in a subsequent
// InferClause call on the same CoreTypeChecker.
func TestInferClause_OpenRecordRowVarNoCollision(t *testing.T) {
	tc := NewCoreTypeChecker()
	base := NewTypeEnvWithBuiltins()

	// Advance record-row counter past ρ_empty_1, as the function body did.
	ctx := NewInferenceContext()
	tc.restoreFreshCounters(ctx)
	collidingRow := ctx.unifier.freshRowVarName()
	tc.saveFreshCounters(ctx)

	paramType := &TRecord{
		Fields: map[string]Type{"n": TInt},
		Row:    &RowVar{Name: collidingRow, Kind: RecordRow},
	}
	env := base.Extend("p", paramType)

	// Contract clause: p.n >= 0
	clause := &core.Intrinsic{
		CoreNode: core.CoreNode{NodeID: 100},
		Op:       core.OpGe,
		Args: []core.CoreExpr{
			&core.RecordAccess{
				CoreNode: core.CoreNode{NodeID: 101},
				Record:   &core.Var{CoreNode: core.CoreNode{NodeID: 102}, Name: "p"},
				Field:    "n",
			},
			&core.Lit{CoreNode: core.CoreNode{NodeID: 103}, Kind: core.IntLit, Value: 0},
		},
	}
	if _, err := tc.InferClause(clause, env, base, nil); err != nil {
		t.Fatalf("InferClause failed on open-record parameter with %s: %v", collidingRow, err)
	}
}
