package types

import (
	"reflect"
	"strings"
	"testing"

	"github.com/sunholo-data/ailang/internal/core"
)

// TestAliasArityAndNominalCtorLookup_2301 covers both parts of #2301:
//  1. Unifying a partially applied type alias (`type IntRes = Result[int]`)
//     against `Result[a, b]` reports "expects 2 args, got 1" (not backwards),
//     and applying a nullary alias (`IntRes[string]`) in a match surfaces
//     TC_ALIAS_ARITY_001 instead of a bogus foreign-constructor error.
//  2. lookupADTConstructors keys constructor lists by nominal (module, name),
//     so colliding ADT names across modules never mix their constructors.
func TestAliasArityAndNominalCtorLookup_2301(t *testing.T) {
	t.Run("partial alias arity direction", func(t *testing.T) {
		resultCon := &TCon{Name: "Result", Module: "std/result"}
		u := NewUnifier()
		u.SetADTTypeParams(map[string]int{
			NominalKey("std/result", "Result"): 2,
		})

		// Order mirrors typechecker_patterns.go: Left = scrutType (Result[int]), Right = adtType (Result[α, β]).
		left := &TApp{Constructor: resultCon, Args: []Type{TInt}}
		right := &TApp{Constructor: resultCon, Args: []Type{&TVar2{Name: "a", Kind: Star}, &TVar2{Name: "b", Kind: Star}}}

		_, err := u.Unify(left, right, make(Substitution))
		if err == nil {
			t.Fatal("expected arity mismatch error, got nil")
		}
		if got := err.Error(); got != "arity mismatch: Result expects 2 args, got 1" {
			t.Fatalf("got %q, want %q", got, "arity mismatch: Result expects 2 args, got 1")
		}

		// Reversed order reports the same direction.
		_, err = u.Unify(right, left, make(Substitution))
		if err == nil {
			t.Fatal("expected arity mismatch error, got nil")
		}
		if got := err.Error(); got != "arity mismatch: Result expects 2 args, got 1" {
			t.Fatalf("reversed: got %q, want %q", got, "arity mismatch: Result expects 2 args, got 1")
		}
	})

	t.Run("applied nullary alias surfaces TC_ALIAS_ARITY_001 in match pattern", func(t *testing.T) {
		tc := NewCoreTypeChecker()
		resultCon := &TCon{Name: "Result", Module: "std/result"}
		tc.RegisterTypeAlias(NominalKey("m", "IntRes"), &TApp{Constructor: resultCon, Args: []Type{TInt}})
		tc.SetConstructorTypes(map[string]string{"Ok": "Result", "Err": "Result"})
		tc.SetConstructorModules(map[string]string{"Ok": "std/result", "Err": "std/result"})
		tc.SetADTTypeParams(map[string]int{NominalKey("std/result", "Result"): 2})
		tc.SetDiagnosticConstructorTypes(map[string]string{"Ok": "Result", "Err": "Result"})

		appliedNullary := &TApp{Constructor: &TCon{Name: "IntRes", Module: "m"}, Args: []Type{TString}}

		// Via scrutineeADTHead directly.
		if _, err := tc.scrutineeADTHead(appliedNullary); err == nil || !strings.Contains(err.Error(), "TC_ALIAS_ARITY_001") {
			t.Fatalf("scrutineeADTHead(IntRes[string]): want TC_ALIAS_ARITY_001, got %v", err)
		}

		// Via checkPattern (Ok in direct scope).
		ctx := NewInferenceContext()
		ctx.unifier = tc.aliasUnifier()
		pat := &core.ConstructorPattern{Name: "Ok", Args: []core.CorePattern{&core.VarPattern{Name: "n"}}}
		_, _, err := tc.checkPattern(pat, appliedNullary, ctx)
		if err == nil {
			t.Fatal("expected error matching Ok against IntRes[string], got nil")
		}
		if !strings.Contains(err.Error(), "TC_ALIAS_ARITY_001") {
			t.Fatalf("expected TC_ALIAS_ARITY_001, got: %v", err)
		}
		if strings.Contains(err.Error(), "belongs to ADT 'Result', not 'IntRes'") {
			t.Fatalf("must not emit misleading foreign-constructor error, got: %v", err)
		}

		// Via checkCtorPatternScope (Ok only in diagnostic scope).
		tc2 := NewCoreTypeChecker()
		tc2.RegisterTypeAlias(NominalKey("m", "IntRes"), &TApp{Constructor: resultCon, Args: []Type{TInt}})
		tc2.SetDiagnosticConstructorTypes(map[string]string{"Ok": "Result", "Err": "Result"})
		err = tc2.checkCtorPatternScope(&core.ConstructorPattern{Name: "Ok"}, appliedNullary)
		if err == nil || !strings.Contains(err.Error(), "TC_ALIAS_ARITY_001") {
			t.Fatalf("checkCtorPatternScope(Ok, IntRes[string]): want TC_ALIAS_ARITY_001, got %v", err)
		}
	})

	t.Run("lookupADTConstructors keys by nominal module and name", func(t *testing.T) {
		tc := NewCoreTypeChecker()
		tc.SetConstructorTypes(map[string]string{
			"Alpha": "Foo",
			"Beta":  "Foo",
			"Gamma": "Foo",
			"Delta": "Foo",
		})
		tc.SetConstructorModules(map[string]string{
			"Alpha": "mod/a",
			"Beta":  "mod/a",
			"Gamma": "mod/b",
			"Delta": "mod/b",
		})

		gotA := tc.lookupADTConstructors("mod/a", "Foo")
		wantA := []string{"Alpha", "Beta"}
		if !reflect.DeepEqual(gotA, wantA) {
			t.Errorf("lookupADTConstructors(mod/a, Foo) = %v, want %v", gotA, wantA)
		}

		gotB := tc.lookupADTConstructors("mod/b", "Foo")
		wantB := []string{"Delta", "Gamma"}
		if !reflect.DeepEqual(gotB, wantB) {
			t.Errorf("lookupADTConstructors(mod/b, Foo) = %v, want %v", gotB, wantB)
		}

		if gotNone := tc.lookupADTConstructors("mod/c", "Foo"); len(gotNone) != 0 {
			t.Errorf("lookupADTConstructors(mod/c, Foo) = %v, want empty", gotNone)
		}
	})
}
