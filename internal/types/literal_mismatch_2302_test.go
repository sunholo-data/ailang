package types

import (
	"strings"
	"testing"

	"github.com/sunholo-data/ailang/internal/ast"
	"github.com/sunholo-data/ailang/internal/core"
)

// TestLiteralMismatch_2302 verifies that a Num/Fractional constraint originating
// from a numeric literal that resolves to a non-numeric ground type (string,
// bool, ()) reports a clear type-mismatch diagnostic instead of blaming
// arithmetic operators (+, -, *, /), while actual arithmetic operators such as
// `"a" + 1` still emit the arithmetic-operator diagnostic.
func TestLiteralMismatch_2302(t *testing.T) {
	t.Run("int literal where string expected", func(t *testing.T) {
		tc := NewCoreTypeChecker()
		c := ClassConstraint{
			Class:      "Num",
			Type:       TString,
			Path:       []string{"literal at test.ail:2:10"},
			IntLiteral: true,
		}
		err := tc.resolveGroundConstraints([]ClassConstraint{c}, nil)
		if err == nil {
			t.Fatal("expected error, got nil")
		}
		msg := err.Error()
		if strings.Contains(msg, "Arithmetic operators") || strings.Contains(msg, "No instance for Num[string]") {
			t.Fatalf("expected type mismatch diagnostic instead of Num instance error, got: %s", msg)
		}
		if !strings.Contains(msg, "expected string, got int literal") {
			t.Fatalf("expected 'expected string, got int literal', got: %s", msg)
		}
	})

	t.Run("int literal where bool expected", func(t *testing.T) {
		tc := NewCoreTypeChecker()
		c := ClassConstraint{
			Class:      "Num",
			Type:       TBool,
			Path:       []string{"literal at test.ail:2:6"},
			IntLiteral: true,
		}
		err := tc.resolveGroundConstraints([]ClassConstraint{c}, nil)
		if err == nil {
			t.Fatal("expected error, got nil")
		}
		msg := err.Error()
		if strings.Contains(msg, "Arithmetic operators") || strings.Contains(msg, "No instance for Num[bool]") {
			t.Fatalf("expected type mismatch diagnostic instead of Num instance error, got: %s", msg)
		}
		if !strings.Contains(msg, "expected bool, got int literal") {
			t.Fatalf("expected 'expected bool, got int literal', got: %s", msg)
		}
	})

	t.Run("int literal where unit expected", func(t *testing.T) {
		tc := NewCoreTypeChecker()
		c := ClassConstraint{
			Class:      "Num",
			Type:       TUnit,
			Path:       []string{"literal at test.ail:3:4"},
			IntLiteral: true,
		}
		err := tc.resolveGroundConstraints([]ClassConstraint{c}, nil)
		if err == nil {
			t.Fatal("expected error, got nil")
		}
		msg := err.Error()
		if !strings.Contains(msg, "expected (), got int literal") {
			t.Fatalf("expected 'expected (), got int literal', got: %s", msg)
		}
	})

	t.Run("float literal where string expected", func(t *testing.T) {
		tc := NewCoreTypeChecker()
		c := ClassConstraint{
			Class: "Fractional",
			Type:  TString,
			Path:  []string{"literal at test.ail:4:4"},
		}
		err := tc.resolveGroundConstraints([]ClassConstraint{c}, nil)
		if err == nil {
			t.Fatal("expected error, got nil")
		}
		msg := err.Error()
		if !strings.Contains(msg, "expected string, got float literal") {
			t.Fatalf("expected 'expected string, got float literal', got: %s", msg)
		}
	})

	t.Run("repro record field name expects string got int literal", func(t *testing.T) {
		tc := NewCoreTypeChecker()
		env := NewTypeEnv()
		// func f(r: {name: string | rest}) -> string
		fType := &TFunc2{
			Params: []Type{
				&TRecordOpen{
					Fields: map[string]Type{"name": TString},
					Row:    &Row{Kind: RecordRow, Labels: map[string]Type{"name": TString}, Tail: &RowVar{Name: "rest", Kind: RecordRow}},
				},
			},
			Return:    TString,
			EffectRow: EmptyEffectRow(),
		}
		env = env.ExtendScheme("f", &Scheme{TypeVars: []string{}, RowVars: []string{"rest"}, Type: fType})

		call := &core.App{
			CoreNode: core.CoreNode{NodeID: 1, OrigSpan: ast.Pos{File: "repro.ail", Line: 2, Column: 1}},
			Func:     &core.Var{CoreNode: core.CoreNode{NodeID: 2, OrigSpan: ast.Pos{File: "repro.ail", Line: 2, Column: 1}}, Name: "f"},
			Args: []core.CoreExpr{
				&core.Record{
					CoreNode: core.CoreNode{NodeID: 3, OrigSpan: ast.Pos{File: "repro.ail", Line: 2, Column: 3}},
					Fields: map[string]core.CoreExpr{
						"name": &core.Lit{CoreNode: core.CoreNode{NodeID: 4, OrigSpan: ast.Pos{File: "repro.ail", Line: 2, Column: 10}}, Kind: core.IntLit, Value: int64(1)},
						"k":    &core.Lit{CoreNode: core.CoreNode{NodeID: 5, OrigSpan: ast.Pos{File: "repro.ail", Line: 2, Column: 16}}, Kind: core.IntLit, Value: int64(2)},
					},
				},
			},
		}

		_, _, _, _, err := tc.InferWithConstraints(call, env)
		if err == nil {
			t.Fatal("expected type error, got nil")
		}
		msg := err.Error()
		if strings.Contains(msg, "Arithmetic operators") || strings.Contains(msg, "No instance for Num[string]") {
			t.Fatalf("expected literal mismatch diagnostic, got: %s", msg)
		}
		if !strings.Contains(msg, "expected string, got int literal") {
			t.Fatalf("expected 'expected string, got int literal', got: %s", msg)
		}
	})

	t.Run("repro curried call expects bool got int literal", func(t *testing.T) {
		tc := NewCoreTypeChecker()
		env := NewTypeEnv()
		// func f(x: int) -> (bool) -> int
		fType := &TFunc2{
			Params: []Type{TInt},
			Return: &TFunc2{
				Params:    []Type{TBool},
				Return:    TInt,
				EffectRow: EmptyEffectRow(),
			},
			EffectRow: EmptyEffectRow(),
		}
		env = env.ExtendScheme("f", &Scheme{Type: fType})

		call := &core.App{
			CoreNode: core.CoreNode{NodeID: 1, OrigSpan: ast.Pos{File: "repro.ail", Line: 2, Column: 1}},
			Func: &core.App{
				CoreNode: core.CoreNode{NodeID: 2, OrigSpan: ast.Pos{File: "repro.ail", Line: 2, Column: 1}},
				Func:     &core.Var{CoreNode: core.CoreNode{NodeID: 3, OrigSpan: ast.Pos{File: "repro.ail", Line: 2, Column: 1}}, Name: "f"},
				Args: []core.CoreExpr{
					&core.Lit{CoreNode: core.CoreNode{NodeID: 4, OrigSpan: ast.Pos{File: "repro.ail", Line: 2, Column: 3}}, Kind: core.IntLit, Value: int64(1)},
				},
			},
			Args: []core.CoreExpr{
				&core.Lit{CoreNode: core.CoreNode{NodeID: 5, OrigSpan: ast.Pos{File: "repro.ail", Line: 2, Column: 6}}, Kind: core.IntLit, Value: int64(2)},
			},
		}

		_, _, _, _, err := tc.InferWithConstraints(call, env)
		if err == nil {
			t.Fatal("expected type error, got nil")
		}
		msg := err.Error()
		if strings.Contains(msg, "Arithmetic operators") || strings.Contains(msg, "No instance for Num[bool]") {
			t.Fatalf("expected literal mismatch diagnostic, got: %s", msg)
		}
		if !strings.Contains(msg, "expected bool, got int literal") {
			t.Fatalf("expected 'expected bool, got int literal', got: %s", msg)
		}
	})

	t.Run("arithmetic operator on string and int keeps operator diagnostic", func(t *testing.T) {
		tc := NewCoreTypeChecker()
		env := NewTypeEnv()
		add := &core.BinOp{
			CoreNode: core.CoreNode{NodeID: 1, OrigSpan: ast.Pos{File: "op.ail", Line: 1, Column: 1}},
			Op:       "+",
			Left:     &core.Lit{CoreNode: core.CoreNode{NodeID: 2, OrigSpan: ast.Pos{File: "op.ail", Line: 1, Column: 1}}, Kind: core.StringLit, Value: "a"},
			Right:    &core.Lit{CoreNode: core.CoreNode{NodeID: 3, OrigSpan: ast.Pos{File: "op.ail", Line: 1, Column: 7}}, Kind: core.IntLit, Value: int64(1)},
		}

		_, _, _, _, err := tc.InferWithConstraints(add, env)
		if err == nil {
			t.Fatal("expected type error, got nil")
		}
		msg := err.Error()
		if !strings.Contains(msg, "No instance for Num[string]") || !strings.Contains(msg, "Arithmetic operators (+, -, *, /)") {
			t.Fatalf("expected arithmetic operator diagnostic for \"a\" + 1, got: %s", msg)
		}
	})
}
