package repl

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/sunholo-data/ailang/internal/eval"
	"github.com/sunholo-data/ailang/internal/lexer"
	"github.com/sunholo-data/ailang/internal/parser"
	"github.com/sunholo-data/ailang/internal/pipeline"
)

// #2530: verify the REPL/WASM ModuleRegistry wires the three CoreTypeChecker
// setters that the CLI pipeline sets:
//   - SetDiagnosticConstructorTypes (TC_MATCH_001 + foreign-ctor diagnostics)
//   - SetModuleFuncNames (#366 / #327 interim local-resolution diagnostic)
//   - SetNumericVariants (+ PlanNumericVariants / Install)

func TestRegistryParity2530_SetDiagnosticConstructorTypes(t *testing.T) {
	t.Run("unknown_ctor_matches_cli", func(t *testing.T) {
		code := `module m_unknown_ctor
type Color = Red | Green
export pure func name(c: Color) -> string = match c {
  Red => "red",
  Bogus => "bogus"
}
`
		reg := NewModuleRegistry()
		_, regErr := reg.LoadModule("m_unknown_ctor", code)
		if regErr == nil {
			t.Fatal("LoadModule accepted unknown constructor pattern Bogus; CLI rejects with TC_MATCH_001")
		}
		if !strings.Contains(regErr.Error(), "TC_MATCH_001") {
			t.Errorf("LoadModule error missing TC_MATCH_001: %v", regErr)
		}

		dir := t.TempDir()
		file := filepath.Join(dir, "m_unknown_ctor.ail")
		if err := os.WriteFile(file, []byte(code), 0o644); err != nil {
			t.Fatal(err)
		}
		_, cliErr := pipeline.Run(pipeline.Config{Mode: pipeline.ModeCheck, NoCache: true, RelaxModules: true},
			pipeline.Source{Filename: file})
		if cliErr == nil || !strings.Contains(cliErr.Error(), "TC_MATCH_001") {
			t.Fatalf("expected CLI TC_MATCH_001 parity baseline, got: %v", cliErr)
		}
	})

	t.Run("empty_and_collision_semantics", func(t *testing.T) {
		reg := NewModuleRegistry()
		gotEmpty := reg.diagnosticCtorTypes("self")
		if gotEmpty == nil || len(gotEmpty) != 0 {
			t.Fatalf("diagnosticCtorTypes with no loaded modules = %#v, want non-nil empty map", gotEmpty)
		}
		reg.constructors[ctorKey("a", "Same")] = &CachedConstructor{Module: "a", CtorName: "Same", TypeName: "TypeA"}
		reg.constructors[ctorKey("b", "Same")] = &CachedConstructor{Module: "b", CtorName: "Same", TypeName: "TypeB"}
		reg.constructors[ctorKey("a", "OnlyA")] = &CachedConstructor{Module: "a", CtorName: "OnlyA", TypeName: "TypeA"}
		reg.constructors[ctorKey("self", "Local")] = &CachedConstructor{Module: "self", CtorName: "Local", TypeName: "LocalT"}

		got := reg.diagnosticCtorTypes("self")
		if got["Same"] != "" {
			t.Errorf("colliding ctor Same = %q, want empty string", got["Same"])
		}
		if got["OnlyA"] != "TypeA" {
			t.Errorf("OnlyA = %q, want TypeA", got["OnlyA"])
		}
		if _, exists := got["Local"]; exists {
			t.Errorf("module's own ctor Local must be excluded from diagnosticCtorTypes")
		}
	})
}

func TestRegistryParity2530_SetModuleFuncNames(t *testing.T) {
	code := `module m_funcs
pure func alpha(x: int) -> int = x + 1
export pure func beta(x: int) -> int = alpha(x)
`
	p := parser.New(lexer.New(code, "m_funcs.ail"))
	prog := p.Parse()
	if len(p.Errors()) > 0 {
		t.Fatalf("parse error: %s", p.Errors()[0])
	}
	names := moduleFuncNames(prog.File)
	if len(names) != 2 || !names["alpha"] || !names["beta"] {
		t.Fatalf("moduleFuncNames = %#v, want alpha and beta", names)
	}
	if moduleFuncNames(nil) != nil {
		t.Fatal("moduleFuncNames(nil) must return nil")
	}

	// Verify diagnostic parity when a module function triggers the #366 hint.
	hintCode := `module m_hint
let bad = helper(1)
pure func helper(x: int) -> int = x + 1
`
	reg := NewModuleRegistry()
	_, regErr := reg.LoadModule("m_hint", hintCode)

	dir := t.TempDir()
	file := filepath.Join(dir, "m_hint.ail")
	if err := os.WriteFile(file, []byte(hintCode), 0o644); err != nil {
		t.Fatal(err)
	}
	_, cliErr := pipeline.Run(pipeline.Config{Mode: pipeline.ModeCheck, NoCache: true, RelaxModules: true},
		pipeline.Source{Filename: file})

	if cliErr != nil && strings.Contains(cliErr.Error(), "#366") {
		if regErr == nil || !strings.Contains(regErr.Error(), "#366") {
			t.Fatalf("CLI emitted #366 local-func hint (%v), but LoadModule got: %v", cliErr, regErr)
		}
	}
}

func TestRegistryParity2530_NumericVariantsIntraAndCrossModule(t *testing.T) {
	t.Run("intra_module_int_and_float", func(t *testing.T) {
		reg := NewModuleRegistry()
		code := `module num_intra
export pure func inc(x) = x + 1
export pure func both() -> (int, float) = (inc(1), inc(2.5))
`
		exported, err := reg.LoadModule("num_intra", code)
		if err != nil {
			t.Fatalf("LoadModule failed: %v", err)
		}
		for _, name := range exported {
			if strings.Contains(name, "$num") {
				t.Errorf("numeric variant %q leaked into exported names %v", name, exported)
			}
		}
		if _, err := reg.GetExport("num_intra", "inc$numF"); err == nil {
			t.Error("numeric variant inc$numF must not be exposed via GetExport")
		}
		got, err := reg.InvokeExport("num_intra", "both", []eval.Value{})
		if err != nil {
			t.Fatalf("InvokeExport(both) failed: %v", err)
		}
		assertIntFloatTuple(t, got, 2, 3.5)
	})

	t.Run("cross_module_int_and_float", func(t *testing.T) {
		reg := NewModuleRegistry()
		libCode := `module num_lib
export pure func inc(x) = x + 1
`
		libExports, err := reg.LoadModule("num_lib", libCode)
		if err != nil {
			t.Fatalf("LoadModule(num_lib) failed: %v", err)
		}
		for _, name := range libExports {
			if strings.Contains(name, "$num") {
				t.Errorf("numeric variant %q leaked into lib exports %v", name, libExports)
			}
		}
		appCode := `module num_app
import num_lib (inc)
export pure func both() -> (int, float) = (inc(1), inc(2.5))
`
		if _, err := reg.LoadModule("num_app", appCode); err != nil {
			t.Fatalf("LoadModule(num_app) failed: %v", err)
		}
		got, err := reg.InvokeExport("num_app", "both", []eval.Value{})
		if err != nil {
			t.Fatalf("InvokeExport(both) failed: %v", err)
		}
		assertIntFloatTuple(t, got, 2, 3.5)
	})

	t.Run("let_bound_generic_copied_per_use", func(t *testing.T) {
		reg := NewModuleRegistry()
		code := `module num_let_poly
export pure func both() -> (int, float) {
  let f = \x. x + 1
  (f(1), f(2.5))
}
`
		if _, err := reg.LoadModule("num_let_poly", code); err != nil {
			t.Fatalf("LoadModule failed: %v", err)
		}
		got, err := reg.InvokeExport("num_let_poly", "both", []eval.Value{})
		if err != nil {
			t.Fatalf("InvokeExport(both) failed: %v", err)
		}
		assertIntFloatTuple(t, got, 2, 3.5)
	})

	t.Run("cli_parity_numeric_variants", func(t *testing.T) {
		code := `module num_parity
export pure func inc(x) = x + 1
export pure func both() -> (int, float) = (inc(1), inc(2.5))
`
		dir := t.TempDir()
		file := filepath.Join(dir, "num_parity.ail")
		if err := os.WriteFile(file, []byte(code), 0o644); err != nil {
			t.Fatal(err)
		}
		res, cliErr := pipeline.Run(pipeline.Config{Mode: pipeline.ModeCheck, NoCache: true, RelaxModules: true},
			pipeline.Source{Filename: file})
		if cliErr != nil {
			t.Fatalf("CLI check failed: %v", cliErr)
		}
		if res.Artifacts.Core == nil || res.Artifacts.Core.Meta["inc$numF"] == nil {
			t.Fatalf("expected CLI pipeline to compile inc$numF variant")
		}

		reg := NewModuleRegistry()
		if _, regErr := reg.LoadModule("num_parity", code); regErr != nil {
			t.Fatalf("ModuleRegistry LoadModule failed while CLI passed: %v", regErr)
		}
		mod, ok := reg.GetModule("num_parity")
		if !ok || mod.InternalValues["inc$numF"] == nil {
			t.Fatalf("expected ModuleRegistry to compile inc$numF into InternalValues")
		}
	})
}

func assertIntFloatTuple(t *testing.T, v eval.Value, wantInt int, wantFloat float64) {
	t.Helper()
	tup, ok := v.(*eval.TupleValue)
	if !ok || len(tup.Elements) != 2 {
		t.Fatalf("got %T (%v), want 2-tuple", v, v)
	}
	iv, ok := tup.Elements[0].(*eval.IntValue)
	if !ok || iv.Value != wantInt {
		t.Errorf("tuple[0] = %v, want %d", tup.Elements[0], wantInt)
	}
	fv, ok := tup.Elements[1].(*eval.FloatValue)
	if !ok || fv.Value != wantFloat {
		t.Errorf("tuple[1] = %v, want %v", tup.Elements[1], wantFloat)
	}
}
