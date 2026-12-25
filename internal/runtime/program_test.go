package runtime_test

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/sunholo-data/ailang/internal/bytecode"
	"github.com/sunholo-data/ailang/internal/effects"
	"github.com/sunholo-data/ailang/internal/eval"
	"github.com/sunholo-data/ailang/internal/pipeline"
	"github.com/sunholo-data/ailang/internal/runtime"
)

// compileFiles runs the pipeline on main.ail and gives a runtime for its result.
func compileFiles(t *testing.T, files map[string]string) (*runtime.ModuleRuntime, pipeline.Result) {
	t.Helper()
	dir := t.TempDir()
	t.Chdir(dir)
	for name, src := range files {
		if err := os.MkdirAll(filepath.Dir(name), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(name, []byte(src), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	res, err := pipeline.Run(pipeline.Config{Mode: pipeline.ModeCheck, NoCache: true}, pipeline.Source{Filename: "main.ail"})
	if err != nil || len(res.Errors) > 0 {
		t.Fatal(err, res.Errors)
	}
	rt := runtime.NewModuleRuntime(".")
	for path, m := range res.Modules {
		rt.PreloadModule(path, m)
	}
	return rt, res
}

// One value of each kind that a VM keeps on the heap, with functions that read
// them in every way that could write to them by mistake.
const sharedValues = `module main
import std/io (println)
import std/list (map, foldl)
import std/map as M
import std/string (join)
import lib/words (words)
type Tree = Leaf | Node(Tree, int, Tree)
let nums = [3, 1, 2]
let more = 9 :: nums
let table = M.fromList([("a", 1), ("b", 2)])
let tree = Node(Node(Leaf, 1, Leaf), 2, Leaf)
let rec = { name: "r", xs: nums }
let fns = [\x. x + foldl(\a b. a + b, 0, more), \x. x * 2]
let base = map(\w. "<${w}", words())
func sum(t: Tree) -> int = match t { Leaf => 0, Node(l, n, r) => sum(l) + n + sum(r) }
func grow(n: int, xs: [int]) -> [int] = if n == 0 then xs else grow(n - 1, n :: xs)
export func main() -> () ! {IO} {
  println(show(grow(3, more)));
  println(show({ rec | xs: 0 :: rec.xs }));
  println(show(map(\f. f(1), fns)));
  println(show(M.size(M.insert(table, "c", 3)) + M.size(table) + sum(tree)));
  println(join(",", "z" :: base))
}
`

func loadShared(t *testing.T) (*runtime.ModuleRuntime, *runtime.Program) {
	t.Helper()
	rt, res := compileFiles(t, map[string]string{
		"main.ail":      sharedValues,
		"lib/words.ail": "module lib/words\nlet all = [\"x\", \"y\"]\nexport func words() -> [string] = all\n",
	})
	code, err := rt.CompileProgram(res.Interface.Module, res.Modules, "main")
	if err != nil {
		t.Fatal(err)
	}
	p, err := rt.LoadProgram(code, nil)
	if err != nil {
		t.Fatal(err)
	}
	return rt, p
}

func runMain(p *runtime.Program) (string, error) {
	var out strings.Builder
	ctx := effects.NewEffContext(nil)
	ctx.IOWriter = &out
	ctx.Grant(effects.NewCapability("IO"))
	_, err := p.NewVM(ctx, 0).Run(p.Export("main"), []bytecode.Value{bytecode.Unit()})
	return out.String(), err
}

// A loaded program is one object for any number of runs at the same time, each
// in its own effect context (go test -race).
func TestProgramIsShared(t *testing.T) {
	before := eval.Made()
	_, p := loadShared(t)
	want, err := runMain(p)
	if err != nil || strings.Count(want, "\n") != 5 || !strings.HasPrefix(want, "[1, 2, 3, 9, 3, 1, 2]\n") {
		t.Fatalf("%v\n%s", err, want)
	}
	var wg sync.WaitGroup
	for range 16 {
		wg.Go(func() {
			for range 20 {
				if got, err := runMain(p); err != nil || got != want {
					t.Errorf("%v\n%s\nwant\n%s", err, got, want)
					return
				}
			}
		})
	}
	wg.Wait()
	if eval.Made() != before {
		t.Error("a program on the VM made an evaluator")
	}
	for _, module := range []string{"main", "lib/words", "std/list"} {
		if p.Interfaces[module] == nil {
			t.Errorf("no interface for %s in %d", module, len(p.Interfaces))
		}
	}
	if p.Effects || p.Export("grow") == nil || p.Export("absent") != nil {
		t.Errorf("effects %v, grow %v, absent %v", p.Effects, p.Export("grow"), p.Export("absent"))
	}
}

// A module that was not compiled is not the program's error: the caller can then
// use the evaluator.
func TestLoadProgramWithoutAModule(t *testing.T) {
	rt, res := compileFiles(t, map[string]string{
		"main.ail":      sharedValues,
		"lib/words.ail": "module lib/words\nexport func words() -> [string] = []\n",
	})
	delete(res.Modules, "lib/words")
	code, err := rt.CompileProgram(res.Interface.Module, res.Modules, "main")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := rt.LoadProgram(code, nil); !errors.Is(err, runtime.ErrNotCompiled) {
		t.Errorf("load: %v", err)
	}
	delete(res.Modules, res.Interface.Module)
	if _, err := rt.CompileProgram(res.Interface.Module, res.Modules, "main"); !errors.Is(err, runtime.ErrNotCompiled) {
		t.Errorf("compile: %v", err)
	}
}

// Go code calls the functions it holds through the effect context, which a run on
// the VM serves without an evaluator.
func TestHostCallsWithoutAnEvaluator(t *testing.T) {
	_, p := loadShared(t)
	ctx := effects.NewEffContext(nil)
	p.NewVM(ctx, 0)
	double := &eval.BuiltinFunction{Name: "double", Fn: func(args []eval.Value) (eval.Value, error) {
		return &eval.IntValue{Value: 2 * args[0].(*eval.IntValue).Value}, nil
	}}
	if v, err := ctx.FnCaller(double, &eval.IntValue{Value: 4}); err != nil || eval.Show(v) != "8" {
		t.Errorf("FnCaller: %v %v", v, err)
	}
	if v, err := ctx.FnCallerN(double, []eval.Value{&eval.IntValue{Value: 5}}); err != nil || eval.Show(v) != "10" {
		t.Errorf("FnCallerN: %v %v", v, err)
	}
	if _, err := ctx.FnCaller(&eval.IntValue{}, nil); err == nil {
		t.Error("an int is not a function")
	}
}
