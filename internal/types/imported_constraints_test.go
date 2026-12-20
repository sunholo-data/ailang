package types

import (
	"regexp"
	"strings"
	"testing"

	"github.com/sunholo-data/ailang/internal/core"
)

var leakedInferVarRE = regexp.MustCompile(`α\d+`)

// #2290: a constraint re-emitted at a use of another module's function is
// TC_CONSTRAINT_001 naming that function and module; a builtin's keeps the
// plain path (the builtin is not something the caller imported).
func TestGlobalUsePath(t *testing.T) {
	imported := globalUsePath(&core.VarGlobal{Ref: core.GlobalRef{Module: "q/lib", Name: "eqq"}}, "Eq")
	if !strings.Contains(imported, TC_CONSTRAINT_001+": `eqq` from q/lib requires Eq") {
		t.Errorf("imported use: %q", imported)
	}
	builtin := globalUsePath(&core.VarGlobal{Ref: core.GlobalRef{Module: "$builtin", Name: "_list_contains"}}, "Eq")
	if !strings.HasPrefix(builtin, "use of _list_contains at ") || strings.Contains(builtin, TC_CONSTRAINT_001) {
		t.Errorf("builtin use: %q", builtin)
	}
}

// #2377 Gap 2: internal inference variables (α3, α4, ...) must not leak into
// MissingInstanceError diagnostics; author-written names are preserved and
// fresh names avoid colliding with them.
func TestMissingInstanceCanonicalizesInferVars(t *testing.T) {
	env := LoadBuiltinInstances()
	a3 := &TVar2{Name: "α3", Kind: Star}
	a4 := &TVar2{Name: "α4", Kind: Star}

	t.Run("self_function_eq", func(t *testing.T) {
		_, err := env.Lookup("Eq", &TFunc2{Params: []Type{a3}, Return: a3})
		if err == nil {
			t.Fatal("expected MissingInstanceError")
		}
		msg := err.Error()
		if !strings.Contains(msg, "No instance for Eq[a -> a]") || !strings.Contains(msg, "not defined on a -> a.") {
			t.Errorf("want canonical a -> a, got: %s", msg)
		}
		if leakedInferVarRE.MatchString(msg) {
			t.Errorf("raw inference variable leaked: %s", msg)
		}
	})

	t.Run("two_var_function_eq", func(t *testing.T) {
		_, err := env.Lookup("Eq", &TFunc2{Params: []Type{a3}, Return: &TFunc2{Params: []Type{a4}, Return: a3}})
		if err == nil {
			t.Fatal("expected MissingInstanceError")
		}
		msg := err.Error()
		if leakedInferVarRE.MatchString(msg) {
			t.Errorf("raw inference variable leaked: %s", msg)
		}
		if !strings.Contains(msg, "a -> b -> a") && !strings.Contains(msg, "a -> (b -> a)") {
			t.Errorf("want canonical a and b, got: %s", msg)
		}
	})

	t.Run("preserves_written_var_and_avoids_collision", func(t *testing.T) {
		written := &TVar2{Name: "a", Kind: Star}
		_, err := env.Lookup("Ord", &TApp{Constructor: &TCon{Name: "Pair"}, Args: []Type{written, a3}})
		if err == nil {
			t.Fatal("expected MissingInstanceError")
		}
		msg := err.Error()
		if !strings.Contains(msg, "No instance for Ord[Pair[a, b]]") {
			t.Errorf("want Pair[a, b], got: %s", msg)
		}
		if leakedInferVarRE.MatchString(msg) {
			t.Errorf("raw inference variable leaked: %s", msg)
		}
	})

	t.Run("container_leaf_consistent", func(t *testing.T) {
		fn := &TFunc2{Params: []Type{a3}, Return: a3}
		_, err := env.Lookup("Eq", &TList{Element: fn})
		if err == nil {
			t.Fatal("expected MissingInstanceError")
		}
		msg := err.Error()
		if !strings.Contains(msg, "needs == on a -> a") || !strings.Contains(msg, "not defined on a -> a.") {
			t.Errorf("want consistent a -> a across outer and leaf, got: %s", msg)
		}
		if leakedInferVarRE.MatchString(msg) {
			t.Errorf("raw inference variable leaked: %s", msg)
		}
	})
}
