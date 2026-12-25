package runner

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/sunholo-data/ailang/internal/bytecode"
	"github.com/sunholo-data/ailang/internal/effects"
	"github.com/sunholo-data/ailang/internal/pipeline"
	"github.com/sunholo-data/ailang/internal/vm"
)

// One program whose main does what its argument says: succeed, fail in each way
// a run can, or show state that an earlier item could have left behind.
const batchImageProgram = `module batch_image
import std/io (println, exit)
import std/env (getArgs)
import std/rand (randInt, randSeed)
import std/fs (writeFile)
import std/list (map, foldl, length)
import std/debug (log, check)

let table = { log("table built"); map(\x. x * 3, [1, 2, 3]) }

func ticks(n: int) -> () ! {IO} = if n == 0 then () else { println("tick ${show(n)}"); ticks(n - 1) }
func limited(n: int) -> () ! {IO @limit=3} { ticks(n); () }
func atLeast(n: int) -> () ! {IO @min=2} { ticks(n); () }
pure func bridged(xs: [int], f: int -> int) -> [int] { let _ = @EVALUATOR_ONLY@; map(f, xs) }
func deep(n: int) -> int = if n == 0 then 0 else 1 + deep(n - 1)
func draw() -> int ! {Rand[mode=seeded]} = randInt(1, 1000000)

func act(what: string) -> () ! {IO, Rand, FS, Debug} = match what {
  "reseed" => { randSeed(7); println("rand ${show(draw())}") },
  "draw" => println("rand ${show(draw())} ${show(draw())}"),
  "limit" => limited(5),
  "within" => limited(3),
  "min" => atLeast(1),
  "deep" => println(show(deep(1000000))),
  "depth" => println(show(deep(900))),
  "divide" => println(show(foldl(\a x. a + 1 / (x - 2), 0, [1, 2, 3]))),
  "exit3" => { log("leaving"); exit(3) },
  "exit0" => exit(0),
  "check" => check(false, "checked"),
  "bridge" => println(show(bridged(table, \x. x + length(table)))),
  "bridgefail" => println(show(bridged([1, 0], \x. 6 / x))),
  "denied" => writeFile("nowhere.txt", "y"),
  _ => println("plain ${show(table)}")
}

export func main() -> () ! {IO, Env, Rand, FS, Debug} = match getArgs() {
  w :: _ => { println("item ${w}"); act(w); println("end ${w}") },
  [] => println("none")
}

export func unusedByMain() -> int = length(table)
`

var batchImageItems = []string{"plain", "draw", "reseed", "limit", "within", "min", "deep", "depth", "divide",
	"exit3", "exit0", "check", "bridge", "bridgefail", "denied"}

// batchImageRun writes the program and returns a function that runs a batch of
// items on it, without the FS capability.
func batchImageRun(t *testing.T) func(set func(*Options), items ...string) (code int, out string) {
	t.Helper()
	dir := t.TempDir()
	t.Chdir(dir)
	t.Setenv("AILANG_CACHE_DIR", t.TempDir())
	t.Setenv("AILANG_SEED", "11")
	if err := os.WriteFile(filepath.Join(dir, "batch_image.ail"), []byte(forceEvaluator(batchImageProgram)), 0o600); err != nil {
		t.Fatal(err)
	}
	return func(set func(*Options), items ...string) (code int, out string) {
		opts := Options{Filename: "batch_image.ail", Entry: "main", ArgsJSON: "null", Caps: "IO,Env,Rand,Debug",
			Print: true, Quiet: true, Batch: true, ProgramArgs: items, MaxRecursionDepth: 1000}
		set(&opts)
		var errOut string
		stdout := captureStdout(t, func() { errOut = captureStderr(t, func() { code = Run(t.Context(), opts) }) })
		// The capability note is about the program, so a batch prints it once.
		if note, rest, ok := strings.Cut(errOut, "\n"); ok && strings.HasPrefix(note, "Note: entrypoint") {
			errOut = rest
		}
		return code, stdout + "\n--stderr--\n" + errOut
	}
}

// What an item prints and how it ends is what the same item does alone, whatever
// ran before it: its effect context, budgets, capabilities, Rand state, recursion
// depth, top-level values and debug output are its own.
func TestBatchItemsDoNotSeeEachOther(t *testing.T) {
	run := batchImageRun(t)
	engines := map[string]func(*Options){
		"vm":        func(*Options) {},
		"evaluator": func(o *Options) { o.Evaluator = true },
	}
	for name, engine := range engines {
		t.Run(name, func(t *testing.T) {
			alone := map[string][2]string{}
			failed := map[string]bool{}
			for _, item := range batchImageItems {
				code, out := run(engine, item)
				stdout, errOut, _ := strings.Cut(out, "\n--stderr--\n")
				if !strings.HasPrefix(stdout, "item "+item+"\n") || !strings.Contains(errOut, "["+item+"] table built") {
					t.Fatalf("%s alone: stdout %q, stderr %q", item, stdout, errOut)
				}
				alone[item], failed[item] = [2]string{stdout, errOut}, code != 0
			}
			for _, item := range []string{"limit", "min", "deep", "divide", "exit3", "bridgefail", "denied"} {
				if !failed[item] {
					t.Errorf("%s should fail, but printed %q", item, alone[item])
				}
			}
			check := func(items ...string) {
				t.Helper()
				var want [2]string
				wantCode := 0
				for _, item := range items {
					want[0] += alone[item][0]
					want[1] += alone[item][1]
					if failed[item] {
						wantCode = 1
					}
				}
				code, out := run(engine, items...)
				if w := want[0] + "\n--stderr--\n" + want[1]; out != w || code != wantCode {
					t.Errorf("batch %v: exit %d, want %d\n--- got\n%s\n--- want\n%s", items, code, wantCode, out, w)
				}
			}
			for _, first := range batchImageItems {
				check(append([]string{first}, batchImageItems...)...) // each item after every other kind
				check(first, first, "draw", "within", "depth", "plain")
			}
		})
	}
}

// TST-STARTUP-01: a batch compiles its program once on the VM, also when items
// fail, and never on the evaluator.
func TestBatchCompilesOnce(t *testing.T) {
	run := batchImageRun(t)
	for _, tc := range []struct {
		name string
		set  func(*Options)
		want int
	}{
		{"default", func(*Options) {}, 1},
		{"--bytecode", func(o *Options) { o.BytecodeMode = true }, 1},
		{"--strict-bytecode", func(o *Options) { o.BytecodeMode, o.StrictBytecode = true, true }, 1}, // refused, each time
		{"--evaluator", func(o *Options) { o.Evaluator = true }, 0},
	} {
		shared := newBatchShared()
		_, out := run(func(o *Options) { tc.set(o); o.batch = shared }, "plain", "divide", "exit3", "plain")
		if shared.program.compiles != tc.want {
			t.Errorf("%s: compiled %d times, want %d", tc.name, shared.program.compiles, tc.want)
		}
		if refused := strings.Count(out, "evaluator-only function(s) reachable from main;"); tc.name == "--strict-bytecode" && refused != 4 {
			t.Errorf("--strict-bytecode refused %d of 4 items:\n%s", refused, out)
		}
	}
}

// A compile error is kept like an image: every item gets it.
func TestProgramOnceKeepsAnError(t *testing.T) {
	once, calls := &programOnce{}, 0
	for range 3 {
		if _, err := once.compile(func() (*entryImage, error) { calls++; return nil, fmt.Errorf("no") }); err == nil || calls != 1 {
			t.Fatalf("err %v after %d compiles", err, calls)
		}
	}
	var own *programOnce // outside a batch
	for range 2 {
		_, _ = own.compile(func() (*entryImage, error) { calls++; return nil, nil })
	}
	if calls != 3 {
		t.Errorf("a run without a batch did not compile its own image")
	}
}

// A run does not write to its image: the image is the same afterwards, and runs
// can share one at the same time (go test -race).
func TestRunsDoNotChangeTheirImage(t *testing.T) {
	batchImageRun(t)
	src, err := os.ReadFile("batch_image.ail")
	if err != nil {
		t.Fatal(err)
	}
	res, err := pipeline.Run(pipeline.Config{Mode: pipeline.ModeCheck}, pipeline.Source{Filename: "batch_image.ail", Code: string(src)})
	if err != nil {
		t.Fatal(err)
	}
	compiled, err := compileEntry(preloaded(res), res, "main")
	if err != nil {
		t.Fatal(err)
	}
	print := func() string {
		all, err := json.Marshal([]any{compiled.Image.Prototypes, compiled.Image.Constants, compiled.Image.ADTTypes, compiled.Image.Globals, compiled.evalOnly})
		if err != nil {
			t.Fatal(err)
		}
		return bytecode.Disassemble(compiled.Image) + string(all)
	}
	before := print()
	var wg sync.WaitGroup
	for range 4 {
		for _, item := range batchImageItems {
			if strings.HasPrefix(item, "exit") || strings.HasPrefix(item, "bridge") {
				continue // exit panics, and the bridge needs a runtime of its own
			}
			wg.Go(func() {
				ctx := effects.NewEffContext([]string{item})
				ctx.IOWriter = &strings.Builder{}
				for _, c := range []string{"IO", "Env", "Rand", "Debug"} {
					ctx.Grant(effects.NewCapability(c))
				}
				m := vm.NewVM(compiled.Image)
				m.Effects, m.MaxStack = ctx, 1000
				args := make([]bytecode.Value, compiled.proto.NumParams)
				for i := range args {
					args[i] = bytecode.Unit()
				}
				_, _ = m.Run(compiled.proto, args)
				if out := ctx.IOWriter.(*strings.Builder).String(); !strings.HasPrefix(out, "item "+item+"\n") {
					t.Errorf("%s printed %q", item, out)
				}
			})
		}
	}
	wg.Wait()
	if print() != before {
		t.Error("running a program changed its image")
	}
}
