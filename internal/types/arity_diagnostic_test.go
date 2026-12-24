package types

import (
	"strings"
	"testing"

	"github.com/sunholo-data/ailang/internal/core"
)

// M-ARITY-STYLE golden tests for the TC_ARITY_001 coded, directional,
// style-aware arity diagnostic. See design_docs/planned/v1_0_0/m-arity-style-diagnostic.md.
//
// Two layers:
//   1. Unit tests over arityMismatchMsg (the exact rendered text).
//   2. Integration tests through Unify using the concrete App-path orientation
//      (Left = declared callee = EXPECTED arity, Right = call-site func type =
//      ACTUAL args), matching how inferApp builds the TypeEq constraint at
//      typechecker_functions.go and how it is solved at inference_helpers.go.

// funcType builds a flat (non-curried) function type with n Star-kinded params.
func funcType(n int) *TFunc2 {
	params := make([]Type, n)
	for i := range params {
		params[i] = &TVar2{Name: "p", Kind: Star}
	}
	return &TFunc2{Params: params, Return: &TVar2{Name: "r", Kind: Star}}
}

// unifyAppArity mirrors the App path: Left=declared callee (expected arity),
// Right=call-site func type built from the supplied args (actual arity).
func unifyAppArity(t *testing.T, expected, actual int) error {
	t.Helper()
	u := NewUnifier()
	_, err := u.Unify(funcType(expected), funcType(actual), Substitution{})
	return err
}

func TestArityDiagnostic_TooFew_Partial(t *testing.T) {
	// add(1) where add is arity-2: expected 2, actual 1 (partial application).
	msg := arityMismatchMsg(2, 1)

	for _, want := range []string{
		"TC_ARITY_001",
		"expects 2 argument(s)",
		"but 1 provided",
		"Suggestion:",
		"no partial application",
		"call with all 2 arguments",
	} {
		if !strings.Contains(msg, want) {
			t.Errorf("too-few/partial message missing %q\ngot:\n%s", want, msg)
		}
	}

	// End-to-end through Unify with the App orientation.
	err := unifyAppArity(t, 2, 1)
	if err == nil {
		t.Fatal("arity 2 vs 1 must fail to unify")
	}
	if !strings.Contains(err.Error(), "TC_ARITY_001") || !strings.Contains(err.Error(), "but 1 provided") {
		t.Errorf("Unify App-path error missing code/direction\ngot: %v", err)
	}
}

func TestArityDiagnostic_TooMany(t *testing.T) {
	// add(1, 2, 3) where add is arity-2: expected 2, actual 3 (over-supply).
	msg := arityMismatchMsg(2, 3)

	for _, want := range []string{
		"TC_ARITY_001",
		"expects 2 argument(s)",
		"but 3 provided",
		"Suggestion:",
		"Remove the extra 1 argument(s)",
		"this function takes 2",
	} {
		if !strings.Contains(msg, want) {
			t.Errorf("too-many message missing %q\ngot:\n%s", want, msg)
		}
	}

	// The too-many hint must NOT mention partial application.
	if strings.Contains(msg, "partial application") {
		t.Errorf("too-many message should not mention partial application\ngot:\n%s", msg)
	}

	// End-to-end through Unify with the App orientation.
	err := unifyAppArity(t, 2, 3)
	if err == nil {
		t.Fatal("arity 2 vs 3 must fail to unify")
	}
	if !strings.Contains(err.Error(), "TC_ARITY_001") || !strings.Contains(err.Error(), "but 3 provided") {
		t.Errorf("Unify App-path error missing code/direction\ngot: %v", err)
	}
}

func TestArityDiagnostic_TooFew(t *testing.T) {
	// Same family as partial: add(1) where add is arity-2.
	msg := arityMismatchMsg(2, 1)

	if !strings.Contains(msg, "TC_ARITY_001") {
		t.Errorf("too-few message missing code\ngot:\n%s", msg)
	}
	if !strings.Contains(msg, "but 1 provided") {
		t.Errorf("too-few message missing direction\ngot:\n%s", msg)
	}
	if !strings.Contains(msg, "no partial application") {
		t.Errorf("too-few (under-supply) hint must name the no-partial-application rule\ngot:\n%s", msg)
	}
}

// TestArityDiagnostic_EqualDefensive: the else branch never emits this in
// practice (it runs only when arities differ), but the helper must stay coded
// and not emit a nonsense directional hint if ever called with expected==actual.
func TestArityDiagnostic_EqualDefensive(t *testing.T) {
	msg := arityMismatchMsg(2, 2)
	if !strings.Contains(msg, "TC_ARITY_001") {
		t.Errorf("defensive equal-arity message must still be coded\ngot:\n%s", msg)
	}
	if strings.Contains(msg, "partial application") || strings.Contains(msg, "Remove the extra") {
		t.Errorf("defensive equal-arity message must not emit a directional hint\ngot:\n%s", msg)
	}
}

// TestArityDiagnostic_CurriedFlattenStillReconciles is a regression guard: the
// new message lives ONLY in the post-flatten else branch, so curried↔tupled
// forms with equal FLATTENED arity must still unify (no diagnostic emitted).
func TestArityDiagnostic_CurriedFlattenStillReconciles(t *testing.T) {
	u := NewUnifier()

	// a -> (b -> c) (curried, flattened arity 2)
	curried := &TFunc2{
		Params: []Type{&TVar2{Name: "a", Kind: Star}},
		Return: &TFunc2{
			Params: []Type{&TVar2{Name: "b", Kind: Star}},
			Return: &TVar2{Name: "c", Kind: Star},
		},
	}
	// (x, y) -> z (tupled, arity 2)
	tupled := &TFunc2{
		Params: []Type{&TVar2{Name: "x", Kind: Star}, &TVar2{Name: "y", Kind: Star}},
		Return: &TVar2{Name: "z", Kind: Star},
	}

	if _, err := u.Unify(curried, tupled, Substitution{}); err != nil {
		t.Fatalf("curried↔tupled (equal flattened arity) must still unify, got: %v", err)
	}
}

// TestArityDiagnostic_TuplePassedToMultiParamFunc covers #2891: `(A, B) -> C`
// parses as a 2-argument function type in AILANG, not a 1-tuple-parameter
// function type `((A, B)) -> C`. When called with 1 tuple `(A, B)` (including
// after a curried first application `f(i)(x)`), TC_ARITY_001 must explain the
// tuple-vs-multi-arg syntax and show `((A, B)) -> C` rather than blaming
// partial application.
func TestArityDiagnostic_TuplePassedToMultiParamFunc(t *testing.T) {
	strPair := &TTuple{Elements: []Type{TString, TString}}

	// Exact #2891 shape: `f: int -> (string, string) -> string`, `x: (string, string)`,
	// call `f(i)(x)`.
	tc := NewCoreTypeChecker()
	ctx := NewInferenceContext()
	fType := &TFunc2{
		Params: []Type{TInt},
		Return: &TFunc2{
			Params:    []Type{TString, TString},
			Return:    TString,
			EffectRow: EmptyEffectRow(),
		},
		EffectRow: EmptyEffectRow(),
	}
	ctx.env.BindType("f", fType)
	ctx.env.BindType("i", TInt)
	ctx.env.BindType("x", strPair)

	app := &core.App{
		Func: &core.App{
			Func: &core.Var{Name: "f"},
			Args: []core.CoreExpr{&core.Var{Name: "i"}},
		},
		Args: []core.CoreExpr{&core.Var{Name: "x"}},
	}

	_, _, err := tc.inferApp(ctx, app)
	if err == nil {
		t.Fatal("expected TC_ARITY_001 when passing 1 tuple to (string, string) -> string")
	}
	msg := err.Error()
	for _, want := range []string{
		"TC_ARITY_001",
		"expects 2 argument(s), but 1 provided",
		"Suggestion:",
		"`(string, string) -> string`",
		"`((string, string)) -> string`",
	} {
		if !strings.Contains(msg, want) {
			t.Errorf("tuple-to-multi-param diagnostic missing %q\ngot:\n%s", want, msg)
		}
	}
	if strings.Contains(msg, "partial application") {
		t.Errorf("tuple-to-multi-param diagnostic must not blame partial application\ngot:\n%s", msg)
	}
}

func TestArityDiagnostic_TupleViaAliasAndPriorConstraint(t *testing.T) {
	t.Run("alias_tuple_argument", func(t *testing.T) {
		pairCon := &TCon{Name: "Pair"}
		aliases := map[string]Type{
			pairCon.KeyOf(): &TTuple{Elements: []Type{TInt, TString}},
		}
		u := NewUnifierWithAliasesAndParams(aliases, nil)
		expected := &TFunc2{Params: []Type{TInt, TString}, Return: TBool}
		actual := &TFunc2{Params: []Type{pairCon}, Return: &TVar2{Name: "α1", Kind: Star}}

		_, err := u.Unify(expected, actual, Substitution{})
		if err == nil {
			t.Fatal("expected arity mismatch")
		}
		msg := err.Error()
		if !strings.Contains(msg, "`((int, string)) -> bool`") {
			t.Errorf("alias-tuple arity diagnostic missing `((int, string)) -> bool`\ngot:\n%s", msg)
		}
		if strings.Contains(msg, "partial application") {
			t.Errorf("alias-tuple arity diagnostic must not mention partial application\ngot:\n%s", msg)
		}
	})

	t.Run("prior_constraint_before_app_checkpoint", func(t *testing.T) {
		// Mirrors `match optPair { Some(x) => f(x) }` where x is a fresh TVar
		// constrained to `(string, string)` by an equality added BEFORE inferApp's
		// local checkpoint.
		tc := NewCoreTypeChecker()
		ctx := NewInferenceContext()
		xVar := ctx.freshTypeVar()
		optCon := &TCon{Name: "Option"}
		ctx.addConstraint(TypeEq{
			Left:  &TApp{Constructor: optCon, Args: []Type{&TTuple{Elements: []Type{TString, TString}}}},
			Right: &TApp{Constructor: optCon, Args: []Type{xVar}},
			Path:  []string{"constructor pattern Some result"},
		})

		ctx.env.BindType("f", &TFunc2{Params: []Type{TString, TString}, Return: TString, EffectRow: EmptyEffectRow()})
		ctx.env.BindType("x", xVar)

		_, _, err := tc.inferApp(ctx, &core.App{
			Func: &core.Var{Name: "f"},
			Args: []core.CoreExpr{&core.Var{Name: "x"}},
		})
		if err == nil {
			t.Fatal("expected TC_ARITY_001")
		}
		msg := err.Error()
		if !strings.Contains(msg, "`((string, string)) -> string`") {
			t.Errorf("prior-constraint tuple diagnostic missing `((string, string)) -> string`\ngot:\n%s", msg)
		}
		if strings.Contains(msg, "partial application") {
			t.Errorf("prior-constraint tuple diagnostic must not mention partial application\ngot:\n%s", msg)
		}
	})
}

func TestArityDiagnostic_SeparateArgsPassedToTupleParamFunc(t *testing.T) {
	// Reverse direction: `sumPair: ((int, int)) -> int` called as `sumPair(1, 2)`.
	u := NewUnifier()
	expected := &TFunc2{
		Params: []Type{&TTuple{Elements: []Type{TInt, TInt}}},
		Return: TInt,
	}
	actual := &TFunc2{
		Params: []Type{TInt, TInt},
		Return: &TVar2{Name: "α1", Kind: Star},
	}

	_, err := u.Unify(expected, actual, Substitution{})
	if err == nil {
		t.Fatal("expected TC_ARITY_001 when passing 2 args to ((int, int)) -> int")
	}
	msg := err.Error()
	for _, want := range []string{
		"TC_ARITY_001",
		"expects 1 argument(s), but 2 provided",
		"Suggestion:",
		"`((int, int)) -> int`",
		"`(int, int) -> int`",
	} {
		if !strings.Contains(msg, want) {
			t.Errorf("separate-args-to-tuple diagnostic missing %q\ngot:\n%s", want, msg)
		}
	}
	if strings.Contains(msg, "Remove the extra") {
		t.Errorf("separate-args-to-tuple diagnostic must not suggest removing an argument\ngot:\n%s", msg)
	}
}

func TestArityDiagnostic_NonMatchingTupleStillHintsPartialApplication(t *testing.T) {
	// Genuine partial application: `g: ((int, string), bool) -> int` takes 2
	// arguments (first a 2-tuple, second a bool). Calling `g((1, "hi"))` is
	// missing the 2nd `bool` argument, NOT a `(int, string) -> int` typo.
	u := NewUnifier()
	expected := &TFunc2{
		Params: []Type{&TTuple{Elements: []Type{TInt, TString}}, TBool},
		Return: TInt,
	}
	actual := &TFunc2{
		Params: []Type{&TTuple{Elements: []Type{TInt, TString}}},
		Return: &TVar2{Name: "α1", Kind: Star},
	}

	_, err := u.Unify(expected, actual, Substitution{})
	if err == nil {
		t.Fatal("expected TC_ARITY_001")
	}
	msg := err.Error()
	if !strings.Contains(msg, "no partial application") {
		t.Errorf("genuine partial application with tuple first arg must still hint no partial application\ngot:\n%s", msg)
	}
}
