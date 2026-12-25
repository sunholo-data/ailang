package runner

import (
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"sort"
	"strings"
	"testing"

	"github.com/sunholo-data/ailang/internal/bytecode"
	"github.com/sunholo-data/ailang/internal/bytecode/compiler"
	"github.com/sunholo-data/ailang/internal/pipeline"
	"github.com/sunholo-data/ailang/internal/runtime"
)

// reachedCode returns the code of every prototype that root names, directly or
// through others, by name.
func reachedCode(img *bytecode.BytecodeImage, root *bytecode.FuncPrototype) map[string]string {
	code := map[string]string{}
	seen := map[*bytecode.FuncPrototype]bool{}
	var visit func(p *bytecode.FuncPrototype)
	visit = func(p *bytecode.FuncPrototype) {
		if seen[p] {
			return
		}
		seen[p] = true
		text := fmt.Sprintf("%d params, %d registers, %d captures, frame %v, evaluator %v %q, lines %v %s:%d, divisions %v\n",
			p.NumParams, p.NumRegs, p.NumCaptures, p.Frame, p.EvalOnly, p.EvalReason, p.LineInfo, p.File, p.Line, p.DivPos)
		for _, i := range p.Instructions {
			text += fmt.Sprintf("%08x ", uint32(i))
		}
		for _, c := range p.Constants { // positions in the pool differ, the values may not
			text += img.Constants[c].String() + " "
		}
		for _, n := range p.NestedProtos {
			text += "-> " + img.Prototypes[n].Name + " "
		}
		code[p.Name] += text + "\n"
		for _, n := range p.NestedProtos {
			visit(img.Prototypes[n])
		}
	}
	visit(root)
	return code
}

// preloaded returns a runtime that has the modules of res.
func preloaded(res pipeline.Result) *runtime.ModuleRuntime {
	rt := runtime.NewModuleRuntime(".")
	for path, m := range res.Modules {
		rt.PreloadModule(path, m)
	}
	return rt
}

// Compiling from the entry function gives the code that compiling everything
// gives, for each function the entry reaches, and leaves none of them out; the
// evaluator-only report, which strict mode refuses on, is the same one. Checked
// for every function of every runnable example as the entry.
func TestCompileReachableIsCompile(t *testing.T) {
	root, err := filepath.Abs(filepath.Join("..", ".."))
	if err != nil {
		t.Fatal(err)
	}
	t.Chdir(root)
	files, err := filepath.Glob("examples/runnable/*.ail")
	if err != nil {
		t.Fatal(err)
	}
	more, _ := filepath.Glob("examples/chess/*.ail")
	entries, left := 0, 0
	for _, f := range append(files, more...) {
		res, err := pipeline.Run(pipeline.Config{Mode: pipeline.ModeCheck}, pipeline.Source{Filename: f})
		if err != nil || len(res.Errors) > 0 || res.Interface == nil {
			continue // examples that need flags or packages
		}
		all, err := CompileBytecodeFromResult(res, "test")
		if err != nil {
			t.Fatalf("%s: %v", f, err)
		}
		module := EntryModuleID(res)
		names := make([]string, 0, len(res.Interface.Exports))
		for name := range res.Interface.Exports {
			names = append(names, name)
		}
		sort.Strings(names)
		for _, name := range names {
			want := FindEntryProto(all, module, name)
			got, err := compileEntry(preloaded(res), res, name)
			if want == nil {
				if err == nil {
					t.Errorf("%s %s: compiled from its entry only", f, name)
				}
				continue
			}
			if err != nil {
				t.Errorf("%s %s: %v", f, name, err)
				continue
			}
			entries++
			gotCode, wantCode := reachedCode(got.Image, got.proto), reachedCode(all, want)
			if !reflect.DeepEqual(gotCode, wantCode) {
				for fn := range wantCode {
					if gotCode[fn] != wantCode[fn] {
						t.Errorf("%s %s: %s\n got %s\nwant %s", f, name, fn, gotCode[fn], wantCode[fn])
						break
					}
				}
			}
			if report := all.EvalOnlyReachable([]int{all.ProtoIndex(want)}); !reflect.DeepEqual(got.evalOnly, report) {
				t.Errorf("%s %s: evaluator-only %v, want %v", f, name, got.evalOnly, report)
			}
			for _, p := range got.Image.Prototypes {
				if p.EvalReason == compiler.NotCompiled {
					left++
				}
			}
		}
	}
	if entries < 300 || left < 10*entries {
		t.Errorf("checked %d entries that left out %d functions: the examples did not load", entries, left)
	}
}

// TST-STARTUP-24: a function that main does not reach costs no compiling.
func TestStartCompilesOnlyWhatIsReached(t *testing.T) {
	compiled := func(unused int) int {
		t.Helper()
		var src strings.Builder
		src.WriteString("module m\nimport std/list (map)\nlet step = 2\nfunc inc(x: int) -> int = x + step\n")
		for i := range unused {
			fmt.Fprintf(&src, "export func unused%d(x: int) -> [int] = map(\\y. y + x * %d, [x, inc(x), %d])\n", i, i, i)
		}
		src.WriteString("export func main() -> [int] = map(inc, [1, 2])\n")
		file := filepath.Join(t.TempDir(), "m.ail")
		if err := os.WriteFile(file, []byte(src.String()), 0o600); err != nil {
			t.Fatal(err)
		}
		res, err := pipeline.Run(pipeline.Config{Mode: pipeline.ModeCheck, NoCache: true, RelaxModules: true}, pipeline.Source{Filename: file})
		if err != nil || len(res.Errors) > 0 {
			t.Fatal(err, res.Errors)
		}
		image, err := compileEntry(preloaded(res), res, "main")
		if err != nil {
			t.Fatal(err)
		}
		if err := image.Image.Validate(); err != nil {
			t.Fatal(err)
		}
		n := 0
		for _, p := range image.Image.Prototypes {
			if len(p.Instructions) > 0 {
				n++
			}
		}
		return n
	}
	if few, many := compiled(1), compiled(200); few < 3 || many != few {
		t.Errorf("%d functions compiled with 1 unused function, %d with 200", few, many)
	}
}
