package types

import (
	"errors"
	"strings"
	"testing"
)

func TestPlainPatternUnifyHint_ListPatternOnString(t *testing.T) {
	ctx := NewInferenceContext()
	eq := TypeEq{
		Left:  &TCon{Name: "string"},
		Right: &TList{Element: &TVar2{Name: "a2", Kind: Star}},
		Path:  []string{"list pattern"},
	}
	err := ctx.unifyFailure(eq, Substitution{}, errors.New("cannot unify string with [a2]"))
	got := err.Error()
	if !strings.Contains(got, "strings are not lists") || !strings.Contains(got, "import std/string (chars)") {
		t.Fatalf("expected chars hint on string list pattern, got: %s", got)
	}
}

func TestPlainPatternUnifyHint_ListPatternOnIntNoCharsHint(t *testing.T) {
	ctx := NewInferenceContext()
	eq := TypeEq{
		Left:  &TCon{Name: "int"},
		Right: &TList{Element: &TVar2{Name: "a2", Kind: Star}},
		Path:  []string{"list pattern"},
	}
	err := ctx.unifyFailure(eq, Substitution{}, errors.New("cannot unify int with [a2]"))
	if strings.Contains(err.Error(), "strings are not lists") {
		t.Fatalf("int list pattern should not get string chars hint, got: %s", err.Error())
	}
}

func TestPlainPatternUnifyHint_OptionResultOnPlainScrutinee(t *testing.T) {
	ctx := NewInferenceContext()

	cases := []struct {
		name      string
		scrutType Type
		path      string
		wantType  string
	}{
		{
			name:      "Ok on string (e.g. readLine)",
			scrutType: &TCon{Name: "string"},
			path:      "constructor pattern Ok (ADT type Result)",
			wantType:  "string",
		},
		{
			name:      "Some on int (e.g. find)",
			scrutType: &TCon{Name: "int"},
			path:      "constructor pattern Some (ADT type Option)",
			wantType:  "int",
		},
		{
			name:      "Some on list",
			scrutType: &TList{Element: &TCon{Name: "int"}},
			path:      "constructor pattern Some (ADT type Option)",
			wantType:  "[int]",
		},
		{
			name:      "Ok on inferred TVar resolved to string via substitution",
			scrutType: &TVar2{Name: "a1", Kind: Star},
			path:      "constructor pattern Ok (ADT type Result)",
			wantType:  "string",
		},
	}

	sub := Substitution{"a1": &TCon{Name: "string"}}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			eq := TypeEq{
				Left:  tc.scrutType,
				Right: &TApp{Constructor: &TCon{Name: "Result"}, Args: []Type{&TVar2{Name: "a4", Kind: Star}, &TVar2{Name: "a5", Kind: Star}}},
				Path:  []string{tc.path},
			}
			err := ctx.unifyFailure(eq, sub, errors.New("cannot unify Result[a4, a5] with "+tc.wantType))
			got := err.Error()
			if !strings.Contains(got, "already has plain type "+tc.wantType) || !strings.Contains(got, "without Ok(...)/Some(...) wrapping") {
				t.Fatalf("expected plain-scrutinee hint for %s, got: %s", tc.wantType, got)
			}
		})
	}
}

func TestPlainPatternUnifyHint_DoesNotFireOnUnresolvedTVarOrCustomADT(t *testing.T) {
	ctx := NewInferenceContext()

	for _, scrut := range []Type{
		&TVar2{Name: "a9", Kind: Star},
		&TCon{Name: "Color"},
	} {
		eq := TypeEq{
			Left:  scrut,
			Right: &TApp{Constructor: &TCon{Name: "Option"}, Args: []Type{&TVar2{Name: "a1", Kind: Star}}},
			Path:  []string{"constructor pattern Some (ADT type Option)"},
		}
		err := ctx.unifyFailure(eq, Substitution{}, errors.New("cannot unify"))
		if strings.Contains(err.Error(), "already has plain type") {
			t.Fatalf("should not emit plain-scrutinee hint for %v, got: %s", scrut, err.Error())
		}
	}
}
