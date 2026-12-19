package smt

import (
	"testing"

	"github.com/sunholo-data/ailang/internal/ast"
)

func TestResolveASTTypeAliases_CycleGuard(t *testing.T) {
	aliases := map[string]ast.Type{
		"A": &ast.SimpleType{Name: "B"},
		"B": &ast.SimpleType{Name: "A"},
	}
	got := resolveASTTypeAliases(&ast.SimpleType{Name: "A"}, aliases)
	st, ok := got.(*ast.SimpleType)
	if !ok {
		t.Fatalf("expected *ast.SimpleType, got %T", got)
	}
	if st.Name != "A" {
		t.Fatalf("expected cycle to terminate back at A, got %q", st.Name)
	}
}

func TestResolveASTTypeAliases_MultiHop(t *testing.T) {
	aliases := map[string]ast.Type{
		"Q": &ast.SimpleType{Name: "P"},
		"R": &ast.SimpleType{Name: "Q"},
	}
	got := resolveASTTypeAliases(&ast.SimpleType{Name: "R"}, aliases)
	st, ok := got.(*ast.SimpleType)
	if !ok || st.Name != "P" {
		t.Fatalf("expected R to resolve to P, got %#v", got)
	}
	// Lists and TypeApps recurse into element/arg types.
	listGot := resolveASTTypeAliases(&ast.ListType{Element: &ast.SimpleType{Name: "R"}}, aliases)
	lt, ok := listGot.(*ast.ListType)
	if !ok {
		t.Fatalf("expected *ast.ListType, got %T", listGot)
	}
	if el, ok := lt.Element.(*ast.SimpleType); !ok || el.Name != "P" {
		t.Fatalf("expected [R] to resolve to [P], got %#v", lt.Element)
	}
}
