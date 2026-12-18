package types

import "testing"

// A list crosses the module boundary in one form. Inference still builds the
// deprecated TList for a list literal or `++`, while a declared [T] and the
// stdlib build TApp("list", T); an export took whichever its body produced, so
// one declared `-> [int]` exported as `[int]` or `list[int]` and the interface
// hash moved when a todo body was filled in (package swarm pilot, 2026-12-06).
//
// Red mutation (measured): restore the TList case in renameSchemeVars to copy
// a TList; both schemes keep their own spelling and the assertion fails.
func TestCanonicalizeScheme_OneListForm(t *testing.T) {
	scheme := func(ret Type) *Scheme {
		return &Scheme{TypeVars: []string{"a"}, Type: &TFunc2{
			Params:    []Type{&TApp{Constructor: &TCon{Name: "list"}, Args: []Type{&TVar2{Name: "a", Kind: Star}}}},
			Return:    ret,
			EffectRow: &Row{Kind: EffectRow, Labels: map[string]Type{}},
		}}
	}
	nested := func(elem func(Type) Type) Type { return elem(elem(&TVar2{Name: "a", Kind: Star})) }
	literal, _ := CanonicalizeScheme(scheme(nested(func(e Type) Type { return &TList{Element: e} })))
	declared, _ := CanonicalizeScheme(scheme(nested(func(e Type) Type {
		return &TApp{Constructor: &TCon{Name: "list"}, Args: []Type{e}}
	})))
	if literal.String() != declared.String() {
		t.Fatalf("one list type exports in two forms:\n  %s\n  %s", literal, declared)
	}
	if _, isOld := literal.Type.(*TFunc2).Return.(*TList); isOld {
		t.Fatal("the deprecated TList crossed the module boundary")
	}
}
