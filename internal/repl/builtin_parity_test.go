package repl

import (
	"io"
	"sort"
	"strings"
	"testing"

	"github.com/sunholo-data/ailang/internal/builtins"
	"github.com/sunholo-data/ailang/internal/core"
	"github.com/sunholo-data/ailang/internal/runtime"
)

// replBuiltinExclusions lists builtins the prompt intentionally cannot name
// as a bare identifier, each with its reason. Every other entry of the
// builtin registry the CLI pipeline links against (builtins.AllSpecs) must
// elaborate, type-check and resolve at the REPL and wasm prompt (#2409).
var replBuiltinExclusions = map[string]string{
	"::": "an operator, not an identifier; covered by the cons rows of replBuiltinExprs",
}

// replNewSetups are the two ways a prompt is set up: the native REPL and the
// wasm playground (cmd/wasm: NewWithVersion, SetRegistry, the prelude import).
func replNewSetups() map[string]func() *REPL {
	return map[string]func() *REPL{
		"native": newPreludeREPL,
		"wasm": func() *REPL {
			r := NewWithVersion("test", "now")
			reg := NewModuleRegistry()
			r.SetRegistry(reg)
			reg.SetEffContext(r.GetEffContext())
			r.HandleCommand(":import std/prelude", io.Discard)
			return r
		},
	}
}

// Every builtin of the CLI's registry reaches the prompt: naming it alone
// elaborates it to $builtin, types it and resolves it to a function value,
// with no hand-kept second list in between.
func TestREPLBuiltinRegistryParity(t *testing.T) {
	names := make([]string, 0, len(builtins.AllSpecs()))
	for name := range builtins.AllSpecs() {
		if _, skip := replBuiltinExclusions[name]; !skip {
			names = append(names, name)
		}
	}
	sort.Strings(names)
	if len(names) < 100 {
		t.Fatalf("only %d builtins enumerated; the registry did not load", len(names))
	}
	for setup, mk := range replNewSetups() {
		r := mk()
		var failed []string
		for _, name := range names {
			if got := replValue(r, name); got != "<function>" {
				failed = append(failed, name+": "+got)
			}
		}
		if len(failed) > 0 {
			t.Errorf("%s prompt: %d of %d registry builtins do not resolve:\n  %s",
				setup, len(failed), len(names), strings.Join(failed, "\n  "))
		}
	}
}

// Every exclusion names a builtin that still exists: a stale entry would
// silently hide a builtin added later under the same name.
func TestREPLBuiltinExclusionsAreRegistered(t *testing.T) {
	for name := range replBuiltinExclusions {
		if _, ok := builtins.GetSpec(name); !ok {
			t.Errorf("exclusion %q is not a registered builtin; delete it", name)
		}
	}
}

// The resolver a registry module's code runs with (the wasm playground's
// ailangLoadModule) resolves every registry builtin too.
func TestRegistryResolverBuiltinParity(t *testing.T) {
	r := New()
	resolver := NewRegistryResolver(NewModuleRegistry(), runtime.NewBuiltinRegistry(r.evaluator))
	for name := range builtins.AllSpecs() {
		v, err := resolver.ResolveValue(core.GlobalRef{Module: "$builtin", Name: name})
		if err != nil || v == nil {
			t.Errorf("$builtin.%s: %v, %v", name, v, err)
		}
	}
}

// replBuiltinExprs: the desugars and operators that emit builtin references
// (#2409). Expected values are `ailang run`'s.
var replBuiltinExprs = []struct{ in, want string }{
	{`let x = 2 in "v=${show(x)}"`, "v=2"},
	{`"${show(1)}"`, "1"},
	{`"a${1}b${true}c"`, "a1btruec"},
	{`1 :: [2, 3]`, "[1, 2, 3]"},
	{`1 :: 2 :: []`, "[1, 2]"},
	{`let xs = [2] in 0 :: xs`, "[0, 2]"},
	{`"a" < "b"`, "true"},
	{`"b" <= "a"`, "false"},
	{`"a" == "a"`, "true"},
	{`(1, "a") == (1, "a")`, "true"},
	{`concat_String("a", "b")`, "ab"},
	// Through a polymorphic helper, so the instance is chosen at the call.
	{`let eq = \x. \y. x == y in eq("a")("a")`, "true"},
	{`let lt = \x. \y. x < y in lt("a")("b")`, "true"},
	{`let eq = \x. \y. x == y in eq(true)(false)`, "false"},
}

func TestREPLBuiltinDesugars(t *testing.T) {
	for setup, mk := range replNewSetups() {
		r := mk()
		for _, c := range replBuiltinExprs {
			if got := replValue(r, c.in); got != c.want {
				t.Errorf("%s: %s\n  got  %s\n  want %s", setup, c.in, got, c.want)
			}
		}
	}
}

// A name the session binds shadows a builtin of the same name, as a module's
// own binding does; a desugar's builtin reference is hygienic and still
// reaches the builtin.
func TestREPLSessionBindingShadowsBuiltin(t *testing.T) {
	r := newPreludeREPL()
	replValue(r, `let show = \x. "mine"`)
	if got := replValue(r, `show(5)`); got != "mine" {
		t.Errorf("show(5) after `let show`: %s, want mine", got)
	}
	if got := replValue(r, `"${5}"`); got != "5" {
		t.Errorf(`"${5}" after `+"`let show`"+`: %s, want 5 (interpolation's show is the builtin)`, got)
	}
	r.HandleCommand(":reset", io.Discard)
	if got := replValue(r, `show(5)`); got != "5" {
		t.Errorf("show(5) after :reset: %s, want the builtin's 5", got)
	}
}

// :type checks with the same builtins as evaluation.
func TestREPLTypeCommandSeesBuiltins(t *testing.T) {
	for _, in := range []string{`"${show(1)}"`, `1 :: []`, `"a" < "b"`} {
		var out strings.Builder
		newPreludeREPL().HandleCommand(":type "+in, &out)
		if s := stripANSI(out.String()); strings.Contains(s, "error") || strings.Contains(s, "undefined") {
			t.Errorf(":type %s: %s", in, s)
		}
	}
}
