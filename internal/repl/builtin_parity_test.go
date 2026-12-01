package repl

import (
	"fmt"
	"io"
	"sort"
	"strings"
	"testing"

	"github.com/sunholo-data/ailang/internal/builtins"
	"github.com/sunholo-data/ailang/internal/core"
	"github.com/sunholo-data/ailang/internal/lexer"
	"github.com/sunholo-data/ailang/internal/parser"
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

// resolveAtPrompt checks that name, typed at the prompt, IS the registry
// builtin: the prompt's elaborator turns it into $builtin.<name>, the prompt's
// checker types that, and the prompt's evaluator resolves it to the very
// value runtime.BuiltinRegistry holds. Resolving to some value is not enough:
// eval.registerBuiltins keeps hand-written fallbacks for show, println,
// toText and unreachable, which answer a plain Var of those names.
func resolveAtPrompt(r *REPL, name string) error {
	p := parser.New(lexer.New(name, "<parity>"))
	prog := p.Parse()
	if len(p.Errors()) > 0 {
		return fmt.Errorf("parse: %v", p.Errors()[0])
	}
	coreProg, err := r.newElaborator().Elaborate(prog)
	if err != nil {
		return fmt.Errorf("elaborate: %w", err)
	}
	if len(coreProg.Decls) != 1 {
		return fmt.Errorf("elaborated to %d declarations", len(coreProg.Decls))
	}
	vg, ok := coreProg.Decls[0].(*core.VarGlobal)
	if !ok || vg.Ref != (core.GlobalRef{Module: "$builtin", Name: name}) {
		return fmt.Errorf("elaborated to %T, not $builtin.%s", coreProg.Decls[0], name)
	}
	if _, _, _, _, err := r.newTypeChecker().InferWithConstraints(vg, r.typeEnv); err != nil {
		return fmt.Errorf("type: %w", err)
	}
	got, err := r.evaluator.Eval(vg)
	if err != nil {
		return fmt.Errorf("eval: %w", err)
	}
	want, ok := r.builtinRegistry.Get(name)
	if !ok || got != want {
		return fmt.Errorf("resolved to %T %p, not the registry's %p", got, got, want)
	}
	return nil
}

// Every builtin of the CLI's registry reaches the prompt as that registry
// entry, with no hand-kept second list in between, and printing it at the
// prompt gives a function value end to end.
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
			if err := resolveAtPrompt(r, name); err != nil {
				failed = append(failed, name+": "+err.Error())
			} else if got := replValue(r, name); got != "<function>" {
				failed = append(failed, name+": prints "+got)
			}
		}
		if len(failed) > 0 {
			t.Errorf("%s prompt: %d of %d registry builtins do not resolve to the registry entry:\n  %s",
				setup, len(failed), len(names), strings.Join(failed, "\n  "))
		}
	}
}

// Every exclusion names a registered builtin that really does not resolve at
// the prompt: a stale entry would silently hide a builtin added later under
// that name, and an entry that does resolve hides a working builtin from the
// parity check.
func TestREPLBuiltinExclusionsAreRegistered(t *testing.T) {
	for name := range replBuiltinExclusions {
		if _, ok := builtins.GetSpec(name); !ok {
			t.Errorf("exclusion %q is not a registered builtin; delete it", name)
		}
		for setup, mk := range replNewSetups() {
			r := mk()
			if err := resolveAtPrompt(r, name); err == nil {
				t.Errorf("%s prompt: exclusion %q resolves to the registry builtin; delete the exclusion", setup, name)
			}
			if got := replValue(r, name); got == "<function>" {
				t.Errorf("%s prompt: exclusion %q prints a function value; delete the exclusion", setup, name)
			}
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

// A name the session binds shadows a builtin of the same name, as a local
// `let` does; a desugar's builtin reference is hygienic and still reaches the
// builtin.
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

// An export imported from the registry (the playground's ailangLoadModule,
// then `:import`) shadows a builtin of the same name, as a session `let` does.
func TestREPLRegistryImportShadowsBuiltin(t *testing.T) {
	r := replNewSetups()["wasm"]()
	code := "module shadow/mod\nexport pure func show(x: int) -> string = \"mine\"\n"
	if _, err := r.GetRegistry().LoadModule("shadow/mod", code); err != nil {
		t.Fatalf("load: %v", err)
	}
	r.HandleCommand(":import shadow/mod", io.Discard)
	if got := replValue(r, `show(5)`); got != "mine" {
		t.Errorf("show(5) after importing a module's show: %s, want mine", got)
	}
	if got := replValue(r, `"${5}"`); got != "5" {
		t.Errorf(`"${5}" after importing a module's show: %s, want 5`, got)
	}
}

// The interpolation desugar's join is hygienic at the prompt: a session
// binding named concat_String does not capture "${...}" (#2533 review), and
// a call the user writes still reaches that binding.
func TestREPLInterpolationJoinIsHygienic(t *testing.T) {
	for setup, mk := range replNewSetups() {
		r := mk()
		replValue(r, `let concat_String = \a. \b. "HIJACK"`)
		if got := replValue(r, `"a${5}b"`); got != "a5b" {
			t.Errorf(`%s: "a${5}b" with a session concat_String: %s, want a5b`, setup, got)
		}
		if got := replValue(r, `let r = 1 in "x${r}y"`); got != "x1y" {
			t.Errorf(`%s: let-in interpolation with a session concat_String: %s, want x1y`, setup, got)
		}
		if got := replValue(r, `concat_String("p")("q")`); got != "HIJACK" {
			t.Errorf("%s: a written concat_String call: %s, want the session binding's HIJACK", setup, got)
		}
	}
}
