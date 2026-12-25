package runner

import (
	"fmt"
	"path/filepath"
	"strings"
	"testing"

	"github.com/sunholo-data/ailang/internal/eval"
)

// loadRun writes files to a new directory and returns a function that runs
// main.ail there and gives everything a user sees.
func loadRun(t *testing.T, files map[string]string) func(set func(*Options)) string {
	t.Helper()
	dir := t.TempDir()
	t.Chdir(dir)
	t.Setenv("AILANG_CACHE_DIR", t.TempDir())
	writeTree(t, dir, files)
	return func(set func(*Options)) string {
		opts := Options{Filename: "main.ail", Entry: "main", ArgsJSON: "null", Caps: "IO,Debug", Print: true, Quiet: true}
		set(&opts)
		code, errOut := 0, ""
		out := captureStdout(t, func() { errOut = captureStderr(t, func() { code = Run(t.Context(), opts) }) })
		return fmt.Sprintf("%s--stderr--\n%sexit %d", traceNoise.ReplaceAllString(out, ""), errOut, code)
	}
}

func theEvaluator(o *Options) { o.Evaluator = true }
func theDefault(*Options)     {}
func strictly(o *Options)     { o.BytecodeMode, o.StrictBytecode = true, true }

// deepTrace is engine with a deep trace in the output.
func deepTrace(engine func(*Options)) func(*Options) {
	return func(o *Options) { engine(o); o.EmitTrace, o.TraceTier = "jsonl", "deep" }
}

const valuesInTwoModules = `module main
import std/io (println)
import std/list (map, foldl)
import std/debug (log)
import lib/dep (scale, sizes)
let table = { log("table"); map(\x. x * scale(2), [1, 2, 3]) }
let total = { log("total"); foldl(\a b. a + b, 0, table) }
let ops = [\x. x + total, \x. x * total]
func use(n: int) -> int = if n == 0 then total else use(n - 1)
func each(fs: [int -> int]) -> [int] = map(\f. f(2), fs)
export func main() -> () ! {IO, Debug} { println(show(table)); println(show(use(3))); println(show(each(ops))); println(show(sizes())) }
`

const depWithValues = `module lib/dep
import std/debug (log)
let factor = { log("factor"); 10 }
let unread = { log("unread"); [factor, factor + 1] }
export func scale(n: int) -> int = n * factor
export func sizes() -> [int] = unread
`

// TST-ONEENG-04: a strict run makes no evaluator, and so cannot call one. It
// computes each top-level value once, in the order of the modules.
func TestStrictRunMakesNoEvaluator(t *testing.T) {
	run := loadRun(t, map[string]string{"main.ail": valuesInTwoModules, "lib/dep.ail": depWithValues})
	want := run(theEvaluator)
	last := -1
	for _, name := range []string{"factor", "unread", "table", "total"} {
		at := strings.Index(want, name+"\n")
		if strings.Count(want, name+"\n") != 1 || at < last {
			t.Fatalf("%s is not computed once and in order:\n%s", name, want)
		}
		last = at
	}
	for _, compile := range []string{"off", "on", "always"} {
		t.Setenv("AILANG_COMPILE", compile)
		for name, engine := range map[string]func(*Options){"default": theDefault, "strict": strictly} {
			before := eval.Made()
			got := run(engine)
			if n := eval.Made() - before; n != 0 {
				t.Errorf("%s, AILANG_COMPILE=%s: made %d evaluators", name, compile, n)
			}
			if got != want {
				t.Errorf("%s, AILANG_COMPILE=%s:\n%s\nwant\n%s", name, compile, got, want)
			}
		}
	}
	before := eval.Made()
	if run(theEvaluator); eval.Made() == before {
		t.Error("the count does not see an evaluator run")
	}
}

// The same for every program of the parity corpus, also those that fail.
func TestCorpusMakesNoEvaluator(t *testing.T) {
	files, err := filepath.Glob("../../tests/vm_corpus/*/*.ail")
	if err != nil {
		t.Fatal(err)
	}
	if len(files) < 100 {
		t.Fatalf("found only %d programs", len(files))
	}
	for i := range files {
		if files[i], err = filepath.Abs(files[i]); err != nil {
			t.Fatal(err)
		}
	}
	run := loadRun(t, nil)
	started := 0
	for _, file := range files {
		before := eval.Made()
		out := run(func(o *Options) {
			strictly(o)
			o.Filename, o.RelaxModules, o.Caps = file, true, "IO,FS,Clock,Rand,Env,Debug,SharedMem"
		})
		if strings.Contains(out, "bytecode execution failed") {
			t.Errorf("%s does not run on the VM alone:\n%s", file, out)
		}
		if !strings.HasPrefix(out, "--stderr--") {
			started++
		}
		if n := eval.Made() - before; n != 0 {
			t.Errorf("%s made %d evaluators", file, n)
		}
	}
	if started < 100 {
		t.Errorf("only %d programs printed something", started)
	}
}

// A program whose top-level values fail ends in the same way on both engines,
// and before anything that is wrong with its entry function.
func TestLoadErrorsMatchTheEvaluator(t *testing.T) {
	deep := func(n int) string {
		return fmt.Sprintf("func deep(n: int) -> int = if n == 0 then 0 else 1 + deep(n - 1)\nlet d = deep(%d)\n", n)
	}
	const main = "export func main() -> () ! {IO} = println(\"ran\")\n"
	fields := func(n int, value string) string { // more than a frame has registers
		all := make([]string, n)
		for i := range all {
			all[i] = fmt.Sprintf("k%d: %s", i, value)
		}
		return strings.Join(all, ", ")
	}
	cases := []struct {
		name, body, want string
		dep              string
		args             string
	}{
		{name: "error", body: "let bad = 1 / 0\n" + main, want: "failed to evaluate let bad in module main: RT001: integer division by zero at main.ail:"},
		{name: "in a function", body: "func half(n: int) -> int = 1 / n\nlet bad = half(0)\n" + main, want: "let bad in module main: RT001"},
		{name: "first of two", body: "let one = 1 % 0\nlet two = 1 / 0\n" + main, want: "let one in"},
		{name: "in an import first", body: "import lib/dep (get)\nlet bad = 1 % 0\n" + main, dep: "let hidden = [1 / 0]\nexport func get() -> [int] = hidden\n",
			want: "failed to load dependency lib/dep: failed to evaluate let hidden in module lib/dep: RT001"},
		{name: "before a missing entry", body: "let bad = 1 / 0\nexport func other(n: int) -> int = n\n", want: "let bad"},
		{name: "before bad arguments", body: "let bad = 1 / 0\n" + main, args: "{", want: "let bad"},
		{name: "missing entry", body: "let good = 1\nexport func other(n: int) -> int = n\n", want: "entrypoint 'main' not found in module"},
		{name: "bad arguments", body: "let good = 1\n" + main, args: "{", want: "failed to decode arguments"},
		{name: "values that need each other", body: "let a = b + 1\nlet b = a + 1\n" + main, want: "failed to evaluate let rec in module main: RT_REC_002"},
		{name: "function called too early", body: "let a = f(2)\nfunc f(n: int) -> int = if n > 5 then a else n\n" + main, want: "RT_REC_002"},
		{name: "function reached too early", body: "let a = g(2)\nfunc g(n: int) -> int = if n == 0 then 0 else h(n - 1)\nfunc h(n: int) -> int = if n > 5 then a else g(n)\n" + main, want: "RT_REC_002"},
		{name: "function passed too early", body: "let a = [f, f]\nfunc f(n: int) -> int = match a { g :: _ => n, [] => 0 }\n" + main, want: "RT_REC_002"},
		{name: "function passed too early in a wide function", body: "let a = {" + fields(300, "f") + "}\nfunc f(n: int) -> int = a.k0(n)\n" + main, want: "RT_REC_002"},
		{name: "function named too early in a lambda", body: "let a = [\\x. f(x)]\nfunc f(n: int) -> int = match a { g :: _ => n, [] => 0 }\n" + main, want: "ran\n"},
		{name: "functions defined before the value", body: "func a(n: int) -> int = if n > 5 then z else b(n)\nfunc b(n: int) -> int = if n > 7 then a(n) else n\nlet z = b(2)\n" + main, want: "ran\n"},
		{name: "value that needs itself", body: "func a(n: int) -> int = if n > 5 then z else b(n)\nfunc b(n: int) -> int = if n > 9 then a(n) else if n > 7 then z else n\nlet z = b(8)\n" + main, want: "RT_REC_001"},
		{name: "function between two values", body: "let a = [\\x. z + x]\nfunc f(n: int) -> int = match a { g :: _ => n, [] => 0 }\nlet z = f(2)\n" + main, want: "RT_REC_002"},
		{name: "deepest", body: deep(499) + main, want: "ran\n"},
		{name: "too deep", body: deep(500) + main, want: "let d in module main: RT_REC_003: max recursion depth 500 exceeded"},
		{name: "too deep with a call around it", body: strings.Replace(deep(500), "= deep(500)", "= 1 + deep(500)", 1) + main, want: "RT_REC_003"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			files := map[string]string{"main.ail": "module main\nimport std/io (println)\n" + tc.body}
			if tc.dep != "" {
				files["lib/dep.ail"] = "module lib/dep\n" + tc.dep
			}
			run := loadRun(t, files)
			with := func(engine func(*Options)) string {
				return run(func(o *Options) {
					o.MaxRecursionDepth = 500
					if tc.args != "" {
						o.ArgsJSON = tc.args
					}
					engine(o)
				})
			}
			want := with(theEvaluator)
			if !strings.Contains(want, tc.want) {
				t.Fatalf("evaluator: %s\nwant %q", want, tc.want)
			}
			for _, compile := range []string{"on", "always"} {
				t.Setenv("AILANG_COMPILE", compile)
				for name, engine := range map[string]func(*Options){"default": theDefault, "strict": strictly} {
					if got := with(engine); got != want {
						t.Errorf("%s, AILANG_COMPILE=%s: %s\nwant %s", name, compile, got, want)
					}
				}
			}
			if got, want := with(deepTrace(strictly)), with(deepTrace(theEvaluator)); got != want {
				t.Errorf("deep trace: %.3000s\nwant %.3000s", got, want)
			}
		})
	}
}

// A batch computes the top-level values once for all its items, unless computing
// them prints something: then each item prints it, as when it runs alone.
func TestBatchLoadsOnce(t *testing.T) {
	quiet := "module main\nimport std/io (println)\nlet t = [1, 2]\nexport func main() -> () ! {IO} = println(show(t))\n"
	for _, tc := range []struct {
		name, src     string
		loads, logged int
	}{
		{"pure", quiet, 1, 0},
		{"with Debug", strings.NewReplacer("std/io (println)", "std/io (println)\nimport std/debug (log)", "[1, 2]", "{ log(\"made\"); [1, 2] }").Replace(quiet), 3, 3},
		{"failing", strings.Replace(quiet, "[1, 2]", "[1 / 0]", 1), 3, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			run := loadRun(t, map[string]string{"main.ail": tc.src})
			batch := func(engine func(*Options), shared *batchShared) string {
				return run(func(o *Options) {
					o.Batch, o.ProgramArgs, o.batch = true, []string{"a", "b", "c"}, shared
					engine(o)
				})
			}
			shared := newBatchShared()
			got, want := batch(strictly, shared), batch(theEvaluator, newBatchShared())
			if got != want || strings.Count(got, "made\n") != tc.logged {
				t.Errorf("got %s\nwant %s", got, want)
			}
			if p := shared.program; p.compiles != 1 || p.loads != tc.loads {
				t.Errorf("%d compiles and %d loads, want 1 and %d", p.compiles, p.loads, tc.loads)
			}
		})
	}
}

// If a value needs a function that the compiler could not compile, a strict run
// says so and stops, and any other run gives the evaluator's result.
func TestValueThatNeedsTheEvaluator(t *testing.T) {
	for _, tc := range []struct{ main, out string }{{"show(v)", "2\n"}, {"\"main does not read v\"", "main does not read v\n"}} {
		src := forceEvaluator("module main\nimport std/io (println)\nfunc f(n: int) -> int { let _ = @EVALUATOR_ONLY@; n + 1 }\nlet v = f(1)\nexport func main() -> () ! {IO} = println(" + tc.main + ")\n")
		run := loadRun(t, map[string]string{"main.ail": src})
		if got, want := run(theDefault), run(theEvaluator); got != want || !strings.HasPrefix(got, tc.out) {
			t.Errorf("got %s\nwant %s", got, want)
		}
		if got := run(strictly); !strings.Contains(got, "evaluator-only function(s) reachable from main") || strings.HasPrefix(got, tc.out) {
			t.Errorf("strict: %s", got)
		}
	}
}
