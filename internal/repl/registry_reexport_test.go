package repl

import (
	"slices"
	"strings"
	"testing"

	"github.com/sunholo-data/ailang/internal/eval"
)

// Issue #2549: pure `export import` facade modules must load in ModuleRegistry
// (not fail with "module ... has no declarations") and expose re-exported
// functions, ADTs/constructors, and `as` aliases to importers and InvokeExport.
func TestRegistryExportImportFacade(t *testing.T) {
	reg := NewModuleRegistry()
	origin := `module lib/color
export type Color = Red | Blue(int)
export func describe(c: Color) -> string = match c {
  Red => "red",
  Blue(n) => "blue"
}
export func addOne(x: int) -> int = x + 1
`
	if _, err := reg.LoadModule("lib/color", origin); err != nil {
		t.Fatalf("load lib/color: %v", err)
	}

	facade := `module lib/facade
export import lib/color (Color as Hue, Red, Blue as Cerulean, describe as labelColor, addOne as inc)
`
	exported, err := reg.LoadModule("lib/facade", facade)
	if err != nil {
		t.Fatalf("load lib/facade: %v", err)
	}
	for _, want := range []string{"labelColor", "inc"} {
		if !slices.Contains(exported, want) {
			t.Fatalf("facade exports = %v, want %q present", exported, want)
		}
	}

	// InvokeExport directly on the facade's re-exported (and renamed) function.
	got, err := reg.InvokeExport("lib/facade", "inc", []eval.Value{&eval.IntValue{Value: 41}})
	if err != nil {
		t.Fatalf("InvokeExport(lib/facade, inc) failed: %v", err)
	}
	if iv, ok := got.(*eval.IntValue); !ok || iv.Value != 42 {
		t.Fatalf("lib/facade.inc(41) = %#v, want IntValue(42)", got)
	}

	// Downstream module imports selectively from facade (types, constructors,
	// renamed symbols) AND interacts with origin module (verifying nominal
	// identity is preserved!).
	consumer := `module app/main
import lib/facade (Hue, Red, Cerulean, labelColor, inc)
import lib/color (Color, describe)

export func testFacadeRed() -> string = labelColor(Red)
export func testFacadeBlue(n: int) -> string = labelColor(Cerulean(n))
export func testIdentity(n: int) -> string {
  let h: Hue = Cerulean(n);
  let c: Color = h;
  describe(c)
}
export func testInc(n: int) -> int = inc(n)
`
	if _, err := reg.LoadModule("app/main", consumer); err != nil {
		t.Fatalf("load app/main: %v", err)
	}

	for _, tc := range []struct {
		fn   string
		args []eval.Value
		want string
	}{
		{"testFacadeRed", nil, "red"},
		{"testFacadeBlue", []eval.Value{&eval.IntValue{Value: 3}}, "blue"},
		{"testIdentity", []eval.Value{&eval.IntValue{Value: 5}}, "blue"},
	} {
		got, err := reg.InvokeExport("app/main", tc.fn, tc.args)
		if err != nil {
			t.Fatalf("InvokeExport(%s) failed: %v", tc.fn, err)
		}
		if sv, ok := got.(*eval.StringValue); !ok || sv.Value != tc.want {
			t.Fatalf("%s = %#v, want StringValue(%q)", tc.fn, got, tc.want)
		}
	}

	got, err = reg.InvokeExport("app/main", "testInc", []eval.Value{&eval.IntValue{Value: 9}})
	if err != nil {
		t.Fatalf("InvokeExport(testInc) failed: %v", err)
	}
	if iv, ok := got.(*eval.IntValue); !ok || iv.Value != 10 {
		t.Fatalf("testInc(9) = %#v, want IntValue(10)", got)
	}

	// Module alias import against facade (`import lib/facade as F`).
	aliased := `module app/aliased
import lib/facade as F
export func run(n: int) -> int = F.inc(n)
`
	if _, err := reg.LoadModule("app/aliased", aliased); err != nil {
		t.Fatalf("load app/aliased: %v", err)
	}
	got, err = reg.InvokeExport("app/aliased", "run", []eval.Value{&eval.IntValue{Value: 20}})
	if err != nil {
		t.Fatalf("InvokeExport(app/aliased, run) failed: %v", err)
	}
	if iv, ok := got.(*eval.IntValue); !ok || iv.Value != 21 {
		t.Fatalf("app/aliased.run(20) = %#v, want IntValue(21)", got)
	}
}

// Issue #2549: chained facades and facade with local declarations (local wins).
func TestRegistryExportImportFacade_ChainedAndMixed(t *testing.T) {
	reg := NewModuleRegistry()
	base := `module lib/base
export type Tag = Alpha | Beta
export func score(t: Tag) -> int = match t { Alpha => 1, Beta => 2 }
export func double(x: int) -> int = x * 2
`
	mid := `module lib/mid
export import lib/base (Tag as Kind, Alpha, Beta, score, double)
`
	top := `module lib/top
export import lib/mid (Kind, Alpha as First, Beta, score as rank, double)
export func triple(x: int) -> int = x * 3
export func useLocalAndReexport() -> int = rank(First) + double(2)
`
	for _, m := range []struct{ name, src string }{
		{"lib/base", base},
		{"lib/mid", mid},
		{"lib/top", top},
	} {
		if _, err := reg.LoadModule(m.name, m.src); err != nil {
			t.Fatalf("load %s: %v", m.name, err)
		}
	}

	got, err := reg.InvokeExport("lib/top", "useLocalAndReexport", nil)
	if err != nil {
		t.Fatalf("InvokeExport(useLocalAndReexport) failed: %v", err)
	}
	if iv, ok := got.(*eval.IntValue); !ok || iv.Value != 5 {
		t.Fatalf("useLocalAndReexport() = %#v, want IntValue(5)", got)
	}

	// Local declaration shadows re-export of the same name.
	shadow := `module lib/shadow
export import lib/base (double)
export func double(x: int) -> int = x * 10
`
	if _, err := reg.LoadModule("lib/shadow", shadow); err != nil {
		t.Fatalf("load lib/shadow: %v", err)
	}
	got, err = reg.InvokeExport("lib/shadow", "double", []eval.Value{&eval.IntValue{Value: 3}})
	if err != nil {
		t.Fatalf("InvokeExport(lib/shadow, double) failed: %v", err)
	}
	if iv, ok := got.(*eval.IntValue); !ok || iv.Value != 30 {
		t.Fatalf("lib/shadow.double(3) = %#v, want IntValue(30)", got)
	}
}

// Issue #2549: type-only facade, missing module/symbol, cycle, and truly empty module.
func TestRegistryExportImportFacade_EdgeCases(t *testing.T) {
	reg := NewModuleRegistry()
	base := `module lib/onlytype
export type Flag = On | Off
export func unused() -> int = 0
`
	if _, err := reg.LoadModule("lib/onlytype", base); err != nil {
		t.Fatalf("load lib/onlytype: %v", err)
	}

	// Type-only facade has 0 value exports and must still load cleanly.
	typeFacade := `module lib/type_facade
export import lib/onlytype (Flag)
`
	exports, err := reg.LoadModule("lib/type_facade", typeFacade)
	if err != nil {
		t.Fatalf("load type-only facade: %v", err)
	}
	if len(exports) != 0 {
		t.Fatalf("type-only facade exports = %v, want empty", exports)
	}

	// Downstream module importing only the type can still match its constructors.
	matchMod := `module app/flag_user
import lib/type_facade (Flag)
export func toInt(f: Flag) -> int = match f { On => 1, Off => 0 }
export func test() -> int = toInt(On)
`
	if _, err := reg.LoadModule("app/flag_user", matchMod); err != nil {
		t.Fatalf("load app/flag_user: %v", err)
	}
	got, err := reg.InvokeExport("app/flag_user", "test", nil)
	if err != nil {
		t.Fatalf("InvokeExport(test) failed: %v", err)
	}
	if iv, ok := got.(*eval.IntValue); !ok || iv.Value != 1 {
		t.Fatalf("test() = %#v, want IntValue(1)", got)
	}

	// Truly empty module (no decls and no export import) is still rejected.
	if _, err := reg.LoadModule("lib/empty", "module lib/empty\n"); err == nil || !strings.Contains(err.Error(), "has no declarations") {
		t.Fatalf("expected 'has no declarations', got: %v", err)
	}

	// Re-exporting from an unloaded module fails.
	if _, err := reg.LoadModule("lib/bad_mod", "module lib/bad_mod\nexport import lib/missing (Foo)\n"); err == nil || !strings.Contains(err.Error(), "not loaded") {
		t.Fatalf("expected 'not loaded', got: %v", err)
	}

	// Re-exporting a missing symbol fails with IMP010.
	if _, err := reg.LoadModule("lib/bad_sym", "module lib/bad_sym\nexport import lib/onlytype (NoSuch)\n"); err == nil || !strings.Contains(err.Error(), "IMP010") {
		t.Fatalf("expected IMP010, got: %v", err)
	}

	// Reloading to form a re-export cycle fails with MOD016.
	if _, err := reg.LoadModule("lib/cyc_a", "module lib/cyc_a\nexport func ping() -> int = 1\n"); err != nil {
		t.Fatalf("load lib/cyc_a: %v", err)
	}
	if _, err := reg.LoadModule("lib/cyc_b", "module lib/cyc_b\nexport import lib/cyc_a (ping)\n"); err != nil {
		t.Fatalf("load lib/cyc_b: %v", err)
	}
	if _, err := reg.LoadModule("lib/cyc_a", "module lib/cyc_a\nexport import lib/cyc_b (ping)\n"); err == nil || !strings.Contains(err.Error(), "MOD016") {
		t.Fatalf("expected MOD016 cycle error, got: %v", err)
	}
}
