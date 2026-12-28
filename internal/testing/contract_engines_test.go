package testing

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/sunholo-data/ailang/internal/ast"
	"github.com/sunholo-data/ailang/internal/lexer"
	"github.com/sunholo-data/ailang/internal/parser"
)

// The properties of a contract take values of every kind to the VM and back, and
// report the same on both engines (M-VM-SINGLE-ENGINE phase 4).
func TestContractProperties_SameOnBothEngines(t *testing.T) {
	path := writeEngineSource(t, "contracts.ail", `module contracts

import std/list (length)

test "a block above the contracts moves their lines" {
  true
}

type Shape = Dot | Box(int, int) | Named(string, (int, bool)) deriving (Eq)
type Bag = Full(list[int]) | Empty

export func flip(s: Shape) -> Shape ! {}
  ensures { match result { Dot => s == Dot, Box(a, b) => s == Box(b, a), Named(l, r) => s == Named(l, r) } }
{ match s { Dot => Dot, Box(a, b) => Box(b, a), Named(l, r) => Named(l, r) } }

export func size(o: Bag) -> int ! {}
  ensures { result >= 0, result < 1 }
{ match o { Full(xs) => length(xs), Empty => 0 } }

export func loop(n: int, acc: int) -> int ! {}
  requires { n >= 0, acc >= 0 }
  ensures { result >= acc }
{ if n == 0 then acc else loop(n - 1, acc + n) }

export func broken(n: int) -> int ! {}
  ensures { 10 / (n - n) == result }
{ n }

export func shifted(n: int) -> int ! {}
  ensures { result == 1 << (n - n - 1) }
{ n }

export func nonNegative(n: int) -> int ! {}
  requires { n > 2000 }
  ensures { result > 0 }
{ n }
`)
	want := map[string]struct {
		status TestStatus
		error  string
	}{
		"flip_property_1":        {StatusPass, ""},
		"size_property_1":        {StatusPass, ""},
		"size_property_2":        {StatusFail, "Full(["},
		"loop_property_3":        {StatusPass, ""},
		"broken_property_1":      {StatusFail, "ensures harness evaluation failed: RT001: integer division by zero at " + path + ":26:"},
		"shifted_property_1":     {StatusFail, "[RT_SHIFT] negative shift amount"},
		"nonNegative_property_1": {StatusSkip, "requires filter accepted 0 of 1000"},
		"nonNegative_property_2": {StatusSkip, "requires filter accepted 0 of 1000"},
	}
	var reports []string
	for _, on := range []testEngine{onEvaluator, onlyVM} {
		res := runEngine(t, path, on, 0)
		got := propsByName(res)
		for name, w := range want {
			if p := got[name]; p.Status != w.status || !strings.Contains(p.Error, w.error) {
				t.Errorf("%s: %s: %s %q, want %s with %q", on, name, p.Status, p.Error, w.status, w.error)
			}
		}
		if res.Engine.OnVM == 0 && on == onlyVM {
			t.Errorf("nothing ran on the VM")
		}
		reports = append(reports, fmt.Sprintf("%+v", outcomes(res)))
	}
	if reports[0] != reports[1] {
		t.Errorf("reports differ\nevaluator: %s\nvm:        %s", reports[0], reports[1])
	}
}

// A function with more parameters than a call instruction can count.
func TestContractProperties_WideFunction(t *testing.T) {
	path := engineFixtureFrom(t, "../../tests/vm_corpus/contracts/with_251_parameters.ail")
	onEval, vm := runEngine(t, path, onEvaluator, 0), runEngine(t, path, onlyVM, 0)
	if a, b := fmt.Sprintf("%+v", outcomes(onEval)), fmt.Sprintf("%+v", outcomes(vm)); a != b || len(vm.Properties) == 0 {
		t.Errorf("reports differ\nevaluator: %s\nvm:        %s", a, b)
	}
}

// The function of a contract keeps its tail calls: the depth of the recursion is
// no limit, unlike in `ailang run` with contracts checked at every call.
func TestContractProperties_DeepTailCalls(t *testing.T) {
	path := writeEngineSource(t, "deep.ail", `module deep
export func count(n: int, acc: int) -> int ! {}
  requires { acc == acc }
  ensures { result == 50000 }
{ if acc >= 50000 then 50000 else count(n, acc + 1) }
`)
	res := runEngine(t, path, onlyVM, 0)
	if p := propsByName(res)["count_property_2"]; p.Status != StatusPass || p.TestsRun != 100 {
		t.Errorf("%s after %d: %s", p.Status, p.TestsRun, p.Error)
	}
}

// A replay takes the inputs of the verifier to the VM: here a constructor of an
// imported type, one of the module's own, and values inside a list and a record.
func TestWitnessReplay_ValuesOfEveryKind(t *testing.T) {
	dir := t.TempDir()
	write := func(name, src string) string {
		path := filepath.Join(dir, name)
		if err := os.WriteFile(path, []byte(src), 0o644); err != nil {
			t.Fatal(err)
		}
		return path
	}
	write("color.ail", "module color\n\nexport type Color = Red | Green deriving (Eq)\nexport type Size = Tiny | Huge\n")
	src := `module replayed

import color (Color, Red, Green)

type Size = Small | Large deriving (Eq)

export func pick(c: Color, s: Size, xs: list[Color], r: { n: int, f: float }) -> bool ! {}
  requires { r.n < 0, r.f == -2.5 }
  ensures { result == false }
{ c == Green && s == Large && xs == [Red, Green] }
`
	path := write("replayed.ail", src)
	t.Chdir(dir)
	p := parser.New(lexer.New(src, path))
	file := p.ParseFile()
	if errs := p.Errors(); len(errs) != 0 {
		t.Fatal(errs)
	}
	id := func(name string) ast.Expr { return &ast.Identifier{Name: name} }
	args := func(size string, n int) []ReplayArg {
		return []ReplayArg{
			{"c", id("Green")}, {"s", id(size)}, {"xs", &ast.List{Elements: []ast.Expr{id("Red"), id("Green")}}},
			{"r", &ast.Record{Fields: []*ast.Field{
				{Name: "n", Value: &ast.Literal{Kind: ast.IntLit, Value: n}},
				{Name: "f", Value: &ast.Literal{Kind: ast.FloatLit, Value: -2.5}}}}},
		}
	}
	w := NewWitnessReplayer(path, file, time.Minute)
	for _, tc := range []struct {
		args     []ReplayArg
		violated bool
		detail   string
	}{
		{args("Large", -1), true, "ensures clause 1 is false for c = Green, s = Large, xs = [Red, Green]"},
		{args("Small", -1), false, "contracts hold at runtime"},
		{args("Large", 1), false, "does not satisfy requires"},
		{args("Huge", -1), false, "input s: Huge is not a constructor"},
	} {
		violated, detail := w.Replay("pick", tc.args)
		if violated != tc.violated || !strings.Contains(detail, tc.detail) {
			t.Errorf("violated=%t: %s; want %t with %q", violated, detail, tc.violated, tc.detail)
		}
	}
	if w.exec.engine.OnVM == 0 || w.exec.engine.OnEvaluator != 0 {
		t.Errorf("replay did not run on the VM: %s", w.exec.engine.Summary())
	}
}
