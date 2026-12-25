package lower

import (
	"testing"

	"github.com/sunholo-data/ailang/internal/core"
	"github.com/sunholo-data/ailang/internal/gen/stmt"
	"github.com/sunholo-data/ailang/internal/types"
)

// M-VM-COVERAGE G1b: every VarDecl of a local letrec carries the whole
// group, so the bytecode compiler can bind the names before the values.
// Covers both lowering sites: FlattenBlock and flattenValue (a letrec as the
// value of a let).
func TestFlattenBlock_LetRecCarriesGroup(t *testing.T) {
	cti := makeCTI(map[uint64]types.Type{})
	fn := func(id uint64) core.CoreExpr {
		return &core.Lambda{CoreNode: core.CoreNode{NodeID: id}, Params: []string{"n"}, Body: litInt(id+100, 1)}
	}
	letrec := func(id uint64) *core.LetRec {
		return &core.LetRec{
			CoreNode: core.CoreNode{NodeID: id},
			Bindings: []core.RecBinding{
				{Name: "f", Value: fn(id + 1)},
				{Name: "g", Value: fn(id + 2)},
			},
			Body: coreVar(id+3, "f"),
		}
	}
	check := func(t *testing.T, stmts []stmt.Stmt) {
		t.Helper()
		seen := 0
		for _, s := range stmts {
			vd, ok := s.(stmt.VarDecl)
			if !ok || (vd.Name != "f" && vd.Name != "g") {
				continue
			}
			seen++
			if len(vd.RecGroup) != 2 || vd.RecGroup[0] != "f" || vd.RecGroup[1] != "g" {
				t.Errorf("VarDecl %q RecGroup = %v, want [f g]", vd.Name, vd.RecGroup)
			}
		}
		if seen != 2 {
			t.Fatalf("found %d letrec VarDecls, want 2: %#v", seen, stmts)
		}
	}
	t.Run("block", func(t *testing.T) {
		stmts, _ := FlattenBlock(letrec(10), cti)
		check(t, stmts)
	})
	t.Run("let_value", func(t *testing.T) {
		e := &core.Let{CoreNode: core.CoreNode{NodeID: 1}, Name: "x", Value: letrec(20), Body: coreVar(2, "x")}
		stmts, _ := FlattenBlock(e, cti)
		check(t, stmts)
	})
}

// A let, letrec or match where one expression is needed keeps its bindings: it
// becomes a function called on the spot. Dropping them let the body's names bind
// to whatever else carried them.
func TestBlockInExpressionPosition_KeepsBindings(t *testing.T) {
	cti := makeCTI(map[uint64]types.Type{})
	node := func(id uint64) core.CoreNode { return core.CoreNode{NodeID: id} }
	for name, e := range map[string]core.CoreExpr{
		"let":    &core.Let{CoreNode: node(1), Name: "go", Value: litInt(2, 1), Body: coreVar(3, "go")},
		"letrec": &core.LetRec{CoreNode: node(1), Bindings: []core.RecBinding{{Name: "go", Value: litInt(2, 1)}}, Body: coreVar(3, "go")},
	} {
		sum := &core.BinOp{CoreNode: node(4), Op: "+", Left: e, Right: litInt(5, 1)}
		call, ok := lowerExpr(sum, cti).(stmt.BinOp).Left.(stmt.Call)
		if !ok {
			t.Fatalf("%s: not a call", name)
		}
		lam := call.Func.(stmt.Lambda)
		last, ok := lam.Body[len(lam.Body)-1].(stmt.VarDecl)
		if !ok || last.Name != "go" || lam.Return != (stmt.VarRef{Name: "go"}) || len(call.Args) != 0 {
			t.Errorf("%s: lowered to %#v", name, call)
		}
	}
	match := &core.Match{CoreNode: node(1), Scrutinee: litInt(2, 1), Arms: []core.MatchArm{
		{Pattern: &core.VarPattern{Name: "go"}, Body: coreVar(3, "go")},
	}}
	if _, ok := lowerExpr(match, cti).(stmt.Call); !ok {
		t.Error("match: not a call")
	}
}

// A recursive value that is not a function literal reads itself through a cell,
// also inside a function that its own definition holds.
func TestLetRecValue_ReadsItsCell(t *testing.T) {
	cti := makeCTI(map[uint64]types.Type{})
	node := func(id uint64) core.CoreNode { return core.CoreNode{NodeID: id} }
	e := &core.LetRec{
		CoreNode: node(1),
		Bindings: []core.RecBinding{{Name: "f", Value: &core.Let{
			CoreNode: node(2), Name: "k", Value: litInt(3, 3),
			Body: &core.Lambda{CoreNode: node(4), Params: []string{"n"}, Body: coreVar(5, "f")},
		}}},
		Body: coreVar(6, "f"),
	}
	stmts, ret := FlattenBlock(e, cti)
	if len(stmts) != 3 || ret != (stmt.VarRef{Name: "f"}) {
		t.Fatalf("lowered to %#v, %#v", stmts, ret)
	}
	cell := stmts[0].(stmt.VarDecl)
	if v := cell.Value.(stmt.BuiltinCall); v.Name != stmt.CellNew {
		t.Errorf("first statement makes %q", v.Name)
	}
	if k := stmts[1].(stmt.VarDecl); k.Name != "k" {
		t.Errorf("the let inside the value was dropped: %#v", k)
	}
	set := stmts[2].(stmt.VarDecl).Value.(stmt.BuiltinCall)
	read, ok := set.Args[1].(stmt.Lambda).Return.(stmt.BuiltinCall)
	if set.Name != stmt.CellSet || !ok || read.Name != stmt.CellGet || read.Args[0] != (stmt.VarRef{Name: cell.Name}) {
		t.Errorf("value = %#v", set)
	}
}
