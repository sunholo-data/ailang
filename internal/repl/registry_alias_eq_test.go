package repl

import (
	"strings"
	"testing"

	"github.com/sunholo-data/ailang/internal/eval"
)

// #2318 through the module registry the wasm playground and the REPL's
// imports use: `deriving (Eq)` on a record alias, an alias of it, and an
// alias of an imported one compare as the CLI's evaluator and VM do.
func TestRegistryRecordAliasDerivedEq2318(t *testing.T) {
	reg := NewModuleRegistry()
	base := `module aliaseq/base
export type P = {x: int} deriving (Eq)
export pure func mk(n: int) -> P = {x: n}
`
	local := `module aliaseq/local
type P = {x: int} deriving (Eq)
type Q = P
type R = Q
pure func eqP(a: P, b: P) -> bool = a == b
pure func eqQ(a: Q, b: Q) -> bool = a == b
pure func eqR(a: R, b: R) -> bool = a == b && [a] == [b]
export func recordAlias() -> string = "${show(eqP({x: 1}, {x: 1}))},${show(eqP({x: 1}, {x: 2}))}"
export func aliasOfAlias() -> string = "${show(eqQ({x: 1}, {x: 1}))},${show(eqQ({x: 1}, {x: 2}))}"
export func aliasChain() -> string = "${show(eqR({x: 1}, {x: 1}))},${show(eqR({x: 1}, {x: 2}))}"
type W = W(Q) | Ws([R]) deriving (Eq)
type H = {q: Q, w: W} deriving (Eq)
pure func eqH(a: H, b: H) -> bool = a == b
export func aliasField() -> string = "${show(eqH({q: {x: 1}, w: Ws([{x: 1}])}, {q: {x: 1}, w: Ws([{x: 1}])}))},${show(eqH({q: {x: 1}, w: W({x: 1})}, {q: {x: 1}, w: W({x: 2})}))}"
`
	imported := `module aliaseq/imported
import aliaseq/base (P)
type Q = P
pure func eqQ(a: Q, b: Q) -> bool = a == b
export func importedAlias() -> string = "${show(eqQ({x: 1}, {x: 1}))},${show(eqQ({x: 1}, {x: 2}))}"
type Wrap = Wrap(Q) deriving (Eq)
pure func eqWrap(a: Wrap, b: Wrap) -> bool = a == b
export func importedField() -> string = "${show(eqWrap(Wrap({x: 1}), Wrap({x: 1})))},${show(eqWrap(Wrap({x: 1}), Wrap({x: 2})))}"
`
	for _, m := range [][2]string{{"aliaseq/base", base}, {"aliaseq/local", local}, {"aliaseq/imported", imported}} {
		if _, err := reg.LoadModule(m[0], m[1]); err != nil {
			t.Fatalf("load %s: %v", m[0], err)
		}
	}
	for _, c := range []struct{ mod, fn string }{
		{"aliaseq/local", "recordAlias"},
		{"aliaseq/local", "aliasOfAlias"},
		{"aliaseq/local", "aliasChain"},
		{"aliaseq/local", "aliasField"},
		{"aliaseq/imported", "importedAlias"},
		{"aliaseq/imported", "importedField"},
	} {
		v, err := reg.InvokeExport(c.mod, c.fn, nil)
		if err != nil {
			t.Errorf("%s.%s: %v", c.mod, c.fn, err)
			continue
		}
		if s, ok := v.(*eval.StringValue); !ok || s.Value != "true,false" {
			t.Errorf("%s.%s = %v, want true,false", c.mod, c.fn, v)
		}
	}
}

// An alias of a record that never derived Eq has no == in the registry
// either, and a deriving declaration cannot reach a function field through an
// alias.
func TestRegistryRecordAliasWithoutEqRejected2318(t *testing.T) {
	reg := NewModuleRegistry()
	code := `module aliaseq/noeq
type P = {x: int}
type Q = P
export pure func eqQ(a: Q, b: Q) -> bool = a == b
`
	_, err := reg.LoadModule("aliaseq/noeq", code)
	if err == nil || !strings.Contains(err.Error(), "No instance for Eq[Q]") {
		t.Fatalf("want \"No instance for Eq[Q]\", got %v", err)
	}
	fn := `module aliaseq/fnfield
type F = {f: int -> int}
type G = F
type H = H(G) | N deriving (Eq)
export pure func one() -> int = 1
`
	_, err = reg.LoadModule("aliaseq/fnfield", fn)
	if err == nil || !strings.Contains(err.Error(), "cannot derive Eq for H") {
		t.Fatalf("want \"cannot derive Eq for H\", got %v", err)
	}
}
