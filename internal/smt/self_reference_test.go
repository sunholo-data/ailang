package smt

import (
	"testing"

	"github.com/sunholo-data/ailang/internal/core"
)

func TestRefersToFunction(t *testing.T) {
	for _, tc := range []struct {
		module, name string
		want         bool
	}{
		{"pkg/m", "absInt", true},
		{"pkg/m", "other", false},
		{"std/math", "absInt", false},
		{"std/list", "map", false},
		{"$builtin", "add_Int", false},
		{"$adt", "make_Option_Some", false},
	} {
		self := tc.name
		if tc.name == "other" {
			self = "absInt"
		}
		if got := refersToFunction(core.GlobalRef{Module: tc.module, Name: tc.name}, self); got != tc.want {
			t.Errorf("%s.%s as %s: got %v", tc.module, tc.name, self, got)
		}
	}
}

// `match o { Some(f) => f }` inside f reads the pattern variable, not f.
func TestPatternVariableShadowsTheFunction(t *testing.T) {
	arm := core.MatchArm{Pattern: &core.ConstructorPattern{Name: "Some", Args: []core.CorePattern{&core.VarPattern{Name: "f"}}}, Body: &core.Var{Name: "f"}}
	body := &core.Match{Scrutinee: &core.Var{Name: "o"}, Arms: []core.MatchArm{arm}}
	if containsRef(body, "f") {
		t.Error("counted as recursion")
	}
	if ReplaceSelfCalls(body, "f", "f_1") != core.CoreExpr(body) {
		t.Error("the pattern variable was replaced")
	}
}
