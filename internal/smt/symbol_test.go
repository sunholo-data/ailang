package smt

import (
	"testing"

	"github.com/sunholo-data/ailang/internal/core"
)

func TestSymbolConstructors(t *testing.T) {
	if got := funcSymbol("", "clamp0").String(); got != "$f_clamp0" {
		t.Errorf("root funcSymbol = %q, want $f_clamp0", got)
	}
	if got := funcSymbol("std/list", "map").String(); got != "$f_std/list.map" {
		t.Errorf("imported funcSymbol = %q, want $f_std/list.map", got)
	}
	if got := funcSymbol("std/list", "$req_foo").String(); got != "$req_foo" {
		t.Errorf("already-marked funcSymbol = %q, want $req_foo", got)
	}
	if got := specSymbol("a/good", "clamp0").String(); got != "$spec_a/good.clamp0" {
		t.Errorf("specSymbol = %q, want $spec_a/good.clamp0", got)
	}
	if got := specSymbol("", "clamp0").String(); got != "$spec_clamp0" {
		t.Errorf("root specSymbol = %q, want $spec_clamp0", got)
	}
	if got := reqSymbol("a/good", "clamp0").String(); got != "$req_a/good.clamp0" {
		t.Errorf("reqSymbol = %q, want $req_a/good.clamp0", got)
	}
	if got := factsSymbol("a/good", "clamp0").String(); got != "$facts_a/good.clamp0" {
		t.Errorf("factsSymbol = %q, want $facts_a/good.clamp0", got)
	}
	if got := fieldSymbol("x").String(); got != "$fld_x" {
		t.Errorf("fieldSymbol = %q, want $fld_x", got)
	}
	if got := ctorSymbol("Some").String(); got != "Some" {
		t.Errorf("ctorSymbol = %q, want Some", got)
	}
	if !(Symbol{}).IsZero() || funcSymbol("", "a").IsZero() {
		t.Errorf("Symbol.IsZero mismatch")
	}
}

func TestNormalizeCallKeyAndStrictBodyLookup(t *testing.T) {
	bodyRoot := &core.Lit{Kind: core.IntLit, Value: int64(1)}
	bodyA := &core.Lit{Kind: core.IntLit, Value: int64(2)}
	root := &core.Program{Decls: []core.CoreExpr{&core.Let{Name: "f", Value: bodyRoot, Body: bodyRoot}}}
	modA := &core.Program{Decls: []core.CoreExpr{&core.Let{Name: "f", Value: bodyA, Body: bodyA}}}
	imported := map[string]*core.Program{"m/a": modA}

	// Root owner matches root; imported module stays qualified.
	if k := normalizeCallKey("m/top", "f", "m/top", imported); k != (funcKey{Name: "f"}) {
		t.Fatalf("root key = %+v, want {Name:f}", k)
	}
	if k := normalizeCallKey("m/a", "f", "m/top", imported); k != (funcKey{Module: "m/a", Name: "f"}) {
		t.Fatalf("imported key = %+v, want {Module:m/a Name:f}", k)
	}

	// findFuncBodyByKey never falls back across modules.
	if got, prog := findFuncBodyByKey(funcKey{Name: "f"}, root, imported); got != bodyRoot || prog != root {
		t.Fatalf("root lookup returned %v, %v", got, prog)
	}
	if got, prog := findFuncBodyByKey(funcKey{Module: "m/a", Name: "f"}, root, imported); got != bodyA || prog != modA {
		t.Fatalf("m/a lookup returned %v, %v", got, prog)
	}
	if got, prog := findFuncBodyByKey(funcKey{Module: "m/missing", Name: "f"}, root, imported); got != nil || prog != nil {
		t.Fatalf("missing module lookup must return nil, got %v, %v", got, prog)
	}

	// Synthetic Var names from HOF specialization or unrolling already embed
	// the module qualifier and must not be double-prefixed under currentModule.
	if k, ok := resolveCallKey(&core.Var{Name: "_findIndex_spec_std/json.findInList_0_0"}, "std/json", "m/top", imported); !ok || k.String() != "_findIndex_spec_std/json.findInList_0_0" {
		t.Fatalf("synthetic HOF var key = %+v (ok=%v), want _findIndex_spec_std/json.findInList_0_0", k, ok)
	}
	if k, ok := resolveCallKey(&core.Var{Name: "std/json.findInList_0"}, "std/json", "m/top", imported); !ok || k.String() != "std/json.findInList_0" {
		t.Fatalf("synthetic unroll var key = %+v (ok=%v), want std/json.findInList_0", k, ok)
	}
	if k, ok := resolveCallKey(&core.Var{Name: "helper"}, "std/json", "m/top", imported); !ok || k.String() != "std/json.helper" {
		t.Fatalf("plain local call inside imported module = %+v (ok=%v), want std/json.helper", k, ok)
	}
}

func TestNeedsSymbolQuotes_SimpleAndSpecialChars(t *testing.T) {
	if needsSymbolQuotes("$f_std/list.map") {
		t.Errorf("standard qualified symbol should not require quoting")
	}
	if !needsSymbolQuotes("$f_q/uni.hé") {
		t.Errorf("non-ASCII qualified symbol must require quoting")
	}
	if !needsSymbolQuotes("$f_mod:v1.foo") {
		t.Errorf("colon in qualified symbol must require quoting")
	}
}
