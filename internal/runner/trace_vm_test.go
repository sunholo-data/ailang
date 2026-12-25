package runner

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/sunholo-data/ailang/internal/bytecode"
	"github.com/sunholo-data/ailang/internal/effects"
	"github.com/sunholo-data/ailang/internal/trace"
	"github.com/sunholo-data/ailang/internal/vm"
)

// TST-ONEENG-05: traces on the bytecode VM. Each program moves a value labelled
// <secret> in its own way, and runs on both engines. The events must be the same,
// and the value must be in none of them.

const vmTraceHead = `module vm_trace

import std/io (println, exit)
import std/list (map, foldl, sortBy, forEachE, mapE, head, length)
import std/option (Option, Some, None)
import std/fs (writeFile, readFile)

func classify(raw: string) -> string<secret> ! {} = raw
func token() -> string<secret> ! {} = classify("CANARY_FAKE_NOT_A_REAL_SECRET_42")
func keep(s: string) -> string ! {} = s
func plain(n: int) -> int ! {} = n + 1
-- log shows its argument in an effect, so the standard tier sees it too.
func log(s: string) -> string ! {FS} { writeFile("OUT_PATH", s); readFile("OUT_PATH") }
func close(s: string<secret>, n: int) -> int ! {FS} { writeFile("OUT_PATH", s); n }

`

// The body of main has the effects IO and FS. Its last value is ignored.
var vmTracePrograms = []struct{ name, funcs, main string }{
	{"direct call", ``, `println(show(close(token(), 1)))`},
	{"direct call of a function without labels", ``, `let s = log(token()); println("ran")`},
	{"call result", `func make(n: int) -> string<secret> ! {} = classify("CANARY_FAKE_NOT_A_REAL_SECRET_42")`,
		`let s = make(3); println(show(plain(3)))`},

	{"tail call from an unlabelled frame", `
func start(n: int) -> int ! {FS} = close(token(), plain(n))`, `println(show(start(1)))`},
	{"tail call chain", `
func third(s: string) -> string ! {FS} = log(s)
func second(s: string) -> string ! {FS} = third(s)
func start(n: int) -> string<secret> ! {FS} = second(token())`, `let s = start(1); println(show(plain(1)))`},
	{"tail call loop", `
func spin(n: int, s: string) -> string ! {FS} = if n == 0 then log(s) else spin(n - 1, s)
func start(n: int) -> string<secret> ! {FS} = spin(n, token())`, `let s = start(4); println(show(plain(1)))`},
	{"labelled tail call loop", `
func spin(n: int, s: string<secret>) -> int ! {FS} = if n == 0 then close(s, n) else spin(n - 1, s)
func start(n: int) -> int ! {FS} = spin(n, token())`, `println(show(start(4))); println(show(plain(6)))`},
	{"tail call loop inside a call without labels", `
func spin(n: int, s: string<secret>) -> int ! {Declassify} = if n == 0 then n else spin(n - 1, s)
func start(n: int) -> int ! {Declassify} = spin(n, token())`, `println(show(start(4))); println(show(plain(6)))`},
	{"mutual tail calls", `
func ping(n: int, s: string<secret>) -> int ! {FS} = if n == 0 then close(s, n) else pong(n - 1, s)
func pong(n: int, s: string<secret>) -> int ! {FS} = if n == 0 then close(s, n) else ping(n - 1, s)`,
		`println(show(ping(5, token()))); println(show(plain(7)))`},
	{"tail call into a function with a budget", `
func framed(s: string) -> string ! {FS @limit=2} { writeFile("OUT_PATH", s); readFile("OUT_PATH") }
func start(n: int) -> string<secret> ! {FS} = framed(token())`, `let s = start(1); println(show(plain(1)))`},
	{"tail call from a function with a budget", `
func start(n: int) -> string<secret> ! {FS @limit=2} = log(token())`, `let s = start(1); println(show(plain(1)))`},
	{"tail call of a built-in as a value", `
func via(f: string -> string ! {FS}, s: string) -> string ! {FS} = f(s)
func start(n: int) -> string<secret> ! {FS} = via(readFile, "OUT_PATH")`,
		`writeFile("OUT_PATH", token()); let s = start(1); let t = via(log, token()); println(show(plain(1)))`},

	{"tail over-application", `func two(s: string<secret>) -> (int -> int ! {FS, Declassify}) ! {Declassify} = \n. { let r = log(s); n }
func start(n: int) -> int ! {FS, Declassify} = two(token())(n)`, `println(show(start(1))); println(show(plain(2)))`},
	{"tail call of an effect as a value", `
func start(n: int) -> () ! {FS} { let w = writeFile; w("OUT_PATH", token()) }`, `start(1); println(show(plain(2)))`},
	// Nothing calls main, so only the call itself can hide the value.
	{"over-application at the end of main", ``, `println(show(plain(2))); let f = \a. \n. { let r = log(a); () }; f(token(), 2)`},
	{"built-in as a value at the end of main", ``, `println(show(plain(2))); let w = _fs_writeFile; w("OUT_PATH", token())`},
	{"labelled built-in in a large function", largeFunc(), `println(show(large(1))); println(show(plain(6)))`},
	{"parameter that is a constructor", `func apply(f: string -> Option[string], s: string) -> Option[string] ! {} = f(s)
func apply2(f: string -> Option[string], s: string) -> int ! {} { let r = f(s); 1 }`,
		`let a = apply(Some, token()); println(show(apply2(Some, "x"))); println(show(apply(Some, "x")))`},

	{"closure over a value", ``, `let t = token(); let f = \u. log(t); let s = f(0); println(show(plain(1)))`},
	{"closure argument", ``, `let f = \s. log(s); let s = f(token()); println(show(plain(1)))`},
	{"returned closure", `func keeper(s: string) -> (int -> string ! {FS}) ! {} = \n. log(s)`,
		`let f = keeper(token()); let s = f(1); println(show(plain(1)))`},
	{"closure in a record", ``, `let r = { get: \u. log(token()) }; let g = r.get; let s = g(0); println(show(plain(1)))`},
	{"recursive closure", ``, `let t = token();
  letrec go = \n. if n == 0 then log(t) else go(n - 1);
  let s = go(3); println(show(plain(1)))`},

	{"callback of map", ``, `let xs = map(\s. keep(s), [token(), token()]); println(show(plain(1)))`},
	{"callback of foldl", ``, `let s = foldl(\acc x. keep("${acc}${x}"), "", [token(), token()]); println(show(plain(1)))`},
	{"callback of sortBy", ``, `let xs = sortBy(\a. \b. if keep(a) == keep(b) then 0 else 1, [token(), "x"]); println(show(plain(1)))`},
	{"callback with effects", ``, `forEachE(\s. { let r = log(s); () }, [token(), "x"]); println(show(plain(1)))`},
	{"callback that captures", ``, `let t = token(); let xs = mapE(\n. log(t), [1, 2]); println(show(plain(1)))`},

	{"partial application", `func two(a: string) -> (int -> string ! {FS}) ! {} = \n. log(a)`,
		`let p = two(token()); let a = p(1); let b = p(2); println(show(plain(1)))`},
	{"over-application", `func two(a: string) -> (int -> string ! {FS}) ! {} = \n. log(a)`,
		`let a = two(token())(1); let f = \a. \n. log(a); let b = f(token(), 2); println(show(plain(1)))`},
	{"constructor in a closure", `type Box = Box(string)
func wrap(f: string -> Box, s: string) -> Box ! {} = f(s)
func open(b: Box) -> string ! {FS} = match b { Box(s) => log(s) }`,
		`let s = open(wrap(\s. Box(s), token())); let t = log(token()); println(show(plain(1)))`},

	{"constructor as a value", ``, `let xs = map(Some, [token(), token()]); let s = match head(xs) { Some(Some(v)) => log(v), _ => "" }; println(show(plain(1)))`},

	{"numeric code", `func classifyInt(n: int) -> int<secret> ! {} = n
func fib(n: int) -> int ! {} = if n < 2 then n else fib(n - 1) + fib(n - 2)
func logInt(n: int) -> () ! {FS} = writeFile("OUT_PATH", show(n))
func start(n: int) -> int<secret> ! {} = fib(classifyInt(7))`,
		`logInt(fib(classifyInt(8))); let n = start(1); println(show(fib(3)))`},
	{"many parameters", paramsOfWide(), `println(show(wide(token(), ` + strings.Repeat("0, ", 299) + `0)))`},

	{"error inside", `func bad(s: string, n: int) -> int ! {FS} { writeFile("OUT_PATH", s); 1 / n }
func start(n: int) -> int<secret> ! {FS} = bad(token(), n)`, `println(show(plain(1))); let n = start(0); println("no")`},
	{"error inside, not in tail position", `func bad(s: string, n: int) -> int ! {FS} { writeFile("OUT_PATH", s); 1 / n }`,
		`println(show(plain(1))); let n = bad(token(), 0); println("no")`},
	{"error in a callback", ``, `let xs = map(\s. { let k = keep(s); 1 / 0 }, [token()]); println("no")`},
	{"error at a refused effect", ``, `let s = readFile("OUT_PATH.missing"); println("no")`},
	{"minimum not used", `func least(s: string) -> string ! {FS @min=3} = keep(s)`, `let s = least(token()); println("no")`},
	{"recursion limit", `func deep(n: int, s: string) -> int ! {} = 1 + deep(n + 1, s)`, `println(show(deep(0, token())))`},
	{"exit", `func stop(s: string) -> () ! {IO, FS} { writeFile("OUT_PATH", s); exit(3) }`,
		`println(show(plain(1))); stop(token()); println("no")`},

	{"top-level value", `func fact(n: int) -> int ! {} = if n == 0 then 1 else n * fact(n - 1)
let table = map(\n. fact(n), [2, 3])`, `println(show(table)); println(show(table))`},
	{"function in a top-level value", `func inner(n: int) -> int ! {} { let s = keep(token()); n }
let holds = [inner, inner]
let made = inner(3)`, `println(show(map(\f. f(1), holds))); println(show(plain(made)))`},
	{"values of every kind", `type Tree = Leaf | Node(Tree, float, Tree)
func id(t: a) -> a ! {} = t`, `let t = id(Node(Leaf, 1.5, Node(Leaf, 2.0, Leaf)));
  let r = id({ name: "x", items: [(1, true), (2, false)], nested: { password: "p", f: \x. x } });
  let u = id(()); let h = id({ name: "Authorization", value: "Bearer abc" });
  let b = id(("cookie", "c")); let long = id(map(\n. n * 1000, [1, 2, 3])); println(show(plain(1)))`},
}

// largeFunc is a function that needs the wide form, and hides a value itself.
func largeFunc() string {
	fields := make([]string, 300)
	for i := range fields {
		fields[i] = fmt.Sprintf("f%d: n", i)
	}
	return "func large(n: int) -> int ! {FS, Declassify} { let r = { " + strings.Join(fields, ", ") + " }; _fs_writeFile(\"OUT_PATH\", token()); r.f299 }"
}

func paramsOfWide() string {
	params, sum := make([]string, 300), make([]string, 300)
	for i := range params {
		params[i], sum[i] = fmt.Sprintf("p%d: int", i), fmt.Sprintf("p%d", i)
	}
	return "func wide(s: string, " + strings.Join(params, ", ") + ") -> int ! {FS} = close(s, " + strings.Join(sum[:5], " + ") + ")"
}

type tracedRun struct {
	engineRun
	events []trace.TraceEvent
	raw    string
}

// runTraced runs source with a trace, and takes the trace out of the output.
func runTraced(t *testing.T, file, tier string, onVM bool, depth int) tracedRun {
	t.Helper()
	r := tracedRun{engineRun: runWithDefault(t, true, Options{
		Filename: file, Entry: "main", ArgsJSON: "null", Caps: "IO,FS,Declassify", EmitTrace: "jsonl", TraceTier: tier,
		Quiet: true, Evaluator: !onVM, StrictBytecode: onVM, MaxRecursionDepth: depth,
	})}
	for _, line := range strings.Split(r.out, "\n") {
		var ev trace.TraceEvent
		if json.Unmarshal([]byte(line), &ev) == nil && ev.Event != "" {
			r.events = append(r.events, ev)
			r.raw += traceNoise.ReplaceAllString(line, "") + "\n"
		}
	}
	return r
}

// writeTraced writes a program that passes labelled values, and returns its name.
func writeTraced(t *testing.T, funcs, main string) string {
	t.Helper()
	src := vmTraceHead + funcs + "\nexport func main() -> () ! {IO, FS, Declassify} {\n  " + main + "\n}\n"
	dir := t.TempDir()
	file := filepath.Join(dir, "vm_trace.ail")
	src = strings.ReplaceAll(src, "OUT_PATH", filepath.ToSlash(filepath.Join(dir, "out.txt")))
	if err := os.WriteFile(file, []byte(src), 0o600); err != nil {
		t.Fatal(err)
	}
	return file
}

func TestTracesOfTheVM(t *testing.T) {
	for _, compile := range []string{"off", "always"} {
		for _, tier := range []string{"standard", "deep"} {
			for _, p := range vmTracePrograms {
				t.Run(compile+"/"+tier+"/"+p.name, func(t *testing.T) {
					if compile == "always" && !strings.Contains(p.funcs, "fib") {
						t.Skip("it has no function that becomes machine code")
					}
					t.Setenv("AILANG_COMPILE", compile)
					file := writeTraced(t, p.funcs, p.main)
					want := runTraced(t, file, tier, false, 500)
					got := runTraced(t, file, tier, true, 500)
					if len(want.events) < 2 || tier == "deep" && len(want.events) < 3 {
						t.Fatalf("control: the evaluator recorded %d events\n%s%s", len(want.events), want.out, want.errOut)
					}
					if got.raw != want.raw {
						t.Errorf("the traces differ\nevaluator:\n%s\nVM:\n%s", want.raw, got.raw)
					}
					if got.code != want.code {
						t.Errorf("exit code %d, want %d\n%s", got.code, want.code, got.errOut)
					}
					for name, r := range map[string]tracedRun{"evaluator": want, "VM": got} {
						if strings.Contains(r.raw, traceLabelCanary[:12]) {
							t.Errorf("the %s's trace shows the value:\n%s", name, r.raw)
						}
					}
				})
			}
		}
	}
}

// A function that only the evaluator can run hides and passes the same values. The
// two engines share the label scopes, whichever of them makes the labelled call.
func TestTracesAcrossEngines(t *testing.T) {
	funcs := `
func evalLog(s: string) -> string ! {FS} { let _ = MARK; log(s) }
func evalTail(s: string<secret>) -> int ! {FS} { let _ = MARK; close(s, 1) }
func evalCalls(f: string -> string ! {FS}, s: string) -> string ! {FS} { let _ = MARK; f(s) }
func evalMakes(n: int) -> string<secret> ! {} { let _ = MARK; token() }
func evalFails(s: string, n: int) -> int ! {FS} { let _ = MARK; writeFile("OUT_PATH", s); 1 / n }
func start(n: int) -> string<secret> ! {FS} = evalLog(evalMakes(n))
func startCalls(n: int) -> string<secret> ! {FS} = evalCalls(log, token())
func startFails(n: int) -> int<secret> ! {FS} = evalFails(token(), n)`
	main := `println(show(evalTail(token()))); let a = start(1); let b = startCalls(1);
  let t = evalMakes(1); let c = evalCalls(\s. log(t), t); let xs = map(\s. keep(s), [t]);
  println(show(plain(40))); let d = startFails(0); println("no")`
	file := writeTraced(t, strings.ReplaceAll(funcs, "MARK", forceEvaluator(evalOnlyMark)), main)
	for _, tier := range []string{"standard", "deep"} {
		report := filepath.Join(t.TempDir(), "engine")
		t.Setenv("AILANG_ENGINE_REPORT", report)
		r := runWithDefault(t, true, Options{Filename: file, Entry: "main", ArgsJSON: "null", Caps: "IO,FS,Declassify", EmitTrace: "jsonl", TraceTier: tier, Quiet: true})
		if ran, _ := os.ReadFile(report); string(ran) != EngineVM || !strings.Contains(r.out, "function(s) on the evaluator") {
			t.Fatalf("control: ran on %q\n%s%s", ran, r.out, r.errOut)
		}
		if strings.Contains(r.out, traceLabelCanary[:12]) {
			t.Errorf("the %s trace shows the value:\n%s", tier, r.out)
		}
		if r.code != 1 || !strings.Contains(r.out, "<redacted:secret>") && !strings.Contains(r.out, `\u003credacted:secret`) {
			t.Errorf("control: exit code %d, nothing hidden?\n%s%s", r.code, r.out, r.errOut)
		}
		if tier == "deep" && !strings.Contains(r.out, `"name":"plain","args":["40"]`) {
			t.Errorf("a call without a label must keep its values:\n%s", r.out)
		}
	}
}

// The functions in the top-level values of a loaded program bring their code. A
// program that was loaded without a trace must not run with one.
func TestTraceNeedsATracedLoad(t *testing.T) {
	file := writeTraced(t, `func inner(n: int) -> int ! {} { let s = keep(token()); n }
let holds = [inner]
export func start(n: int) -> int ! {} = length(map(\f. f(n), holds))`, `println(show(start(1)))`)
	src, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	_, res := terminalFixtureRuntime(t, file, string(src), strings.NewReader(""), &strings.Builder{})
	rt := preloaded(res)
	rt.SetEffContext(effects.NewEffContext(nil))
	compiled, err := compileEntry(rt, res, "start")
	if err != nil {
		t.Fatal(err)
	}
	ctx := rt.EffContext()
	for _, tc := range []struct {
		load, run trace.Tier
		ok        bool
	}{
		{trace.TierOff, trace.TierOff, true}, {trace.TierOff, trace.TierStandard, false}, {trace.TierOff, trace.TierDeep, false},
		{trace.TierStandard, trace.TierOff, true}, {trace.TierStandard, trace.TierStandard, true}, {trace.TierStandard, trace.TierDeep, false},
		{trace.TierDeep, trace.TierOff, true}, {trace.TierDeep, trace.TierStandard, true}, {trace.TierDeep, trace.TierDeep, true},
	} {
		collect := func(tier trace.Tier) *trace.Collector {
			c := trace.NewCollectorWithTier(tier)
			if ctx.Trace = c; tier == trace.TierOff {
				ctx.Trace = nil
			}
			return c
		}
		loading := collect(tc.load)
		program, err := rt.LoadProgram(compiled.Code, nil)
		if err != nil {
			t.Fatal(err)
		}
		if program.Effects != (tc.load == trace.TierDeep) {
			t.Errorf("loaded with %s: Effects is %v", tc.load, program.Effects)
		}
		running := collect(tc.run)
		_, err = program.NewVM(ctx, 0).Run(compiled.proto, []bytecode.Value{bytecode.NewInt(1)})
		if (err == nil) != tc.ok || err != nil && !strings.Contains(err.Error(), "loaded for a run without this trace") {
			t.Errorf("loaded with %s, run with %s: %v", tc.load, tc.run, err)
		}
		raw, err := json.Marshal([][]trace.TraceEvent{loading.Events(), running.Events()})
		if err != nil {
			t.Fatal(err)
		}
		if strings.Contains(string(raw), traceLabelCanary[:12]) || strings.Contains(string(raw), `"keep"`) != (tc.ok && tc.run == trace.TierDeep) {
			t.Errorf("loaded with %s, run with %s: %s", tc.load, tc.run, raw)
		}
	}
}

// Every call instruction has its CallSite, or a trace would miss the call.
func TestEveryCallHasASite(t *testing.T) {
	for _, p := range vmTracePrograms {
		file := writeTraced(t, p.funcs, p.main)
		src, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		_, res := terminalFixtureRuntime(t, file, string(src), strings.NewReader(""), &strings.Builder{})
		img, err := CompileBytecodeFromResult(res, "main")
		if err != nil {
			t.Fatal(err)
		}
		calls := 0
		for _, proto := range img.Prototypes {
			sites := map[int]bool{}
			for _, s := range proto.CallSites {
				sites[s.IP] = true
			}
			for ip, inst := range proto.Instructions {
				call := false
				switch inst.Op() {
				case bytecode.OpCall, bytecode.OpCallDirect, bytecode.OpTailCall, bytecode.OpTailCallDirect:
					call = true
				case bytecode.OpWide:
					kind := bytecode.WideKind(inst.B())
					call = kind == bytecode.WideCall || kind == bytecode.WideTailCall
				}
				if call {
					calls++
					if !sites[ip] {
						t.Errorf("%s: %s at %d of %s has no CallSite", p.name, inst.Op(), ip, proto.Name)
					}
				}
			}
		}
		if calls == 0 {
			t.Errorf("control: %s has no call", p.name)
		}
	}
}

// A tail call that goes to the evaluator and back does not count towards the
// recursion limit, also when the trace holds its frame.
func TestTracedTailLoopAcrossEngines(t *testing.T) {
	file := writeTraced(t, strings.ReplaceAll(`
func loop(n: int, s: string) -> int ! {} = if n == 0 then 0 else hop(\m. loop(m, s), n - 1)
func hop(f: int -> int, n: int) -> int ! {} { let _ = MARK; f(n) }`, "MARK", forceEvaluator(evalOnlyMark)),
		`println(show(loop(2000, token())))`)
	for _, tier := range []string{"standard", "deep"} {
		r := runWithDefault(t, true, Options{Filename: file, Entry: "main", ArgsJSON: "null", Caps: "IO,FS,Declassify", EmitTrace: "jsonl", TraceTier: tier, Quiet: true, MaxRecursionDepth: 100})
		if r.code != 0 || strings.Contains(r.out, traceLabelCanary[:12]) {
			t.Errorf("%s: exit code %d\n%s\n%.2000s", tier, r.code, r.errOut, r.out)
		}
	}
}

// One VM that ran without a trace must not keep code that hides nothing.
func TestTraceAfterAnUntracedRun(t *testing.T) {
	file := writeTraced(t, `func use(s: string) -> int ! {} = 1
func outer(n: int) -> int ! {} = use(token())
func call(f: int -> int, n: int) -> int ! {} = f(n)
let holds = [outer]
func start(n: int) -> int ! {} = call(outer, n) + length(map(\f. f(n), holds))`, `println(show(start(1)))`)
	src, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	_, res := terminalFixtureRuntime(t, file, string(src), strings.NewReader(""), &strings.Builder{})
	img, err := CompileBytecodeFromResult(res, "main")
	if err != nil {
		t.Fatal(err)
	}
	var out strings.Builder
	ctx := effects.NewEffContext(nil)
	ctx.Grant(effects.Capability{Name: "IO"})
	ctx.IOWriter = &out
	machine := vm.NewVM(img)
	machine.Effects = ctx
	start := FindEntryProto(img, EntryModuleID(res), "start")
	for _, tier := range []trace.Tier{trace.TierOff, trace.TierDeep, trace.TierStandard, trace.TierDeep} {
		collector := trace.NewCollectorWithTier(tier)
		if ctx.Trace = collector; tier == trace.TierOff {
			ctx.Trace = nil
		}
		if _, err := machine.Run(start, []bytecode.Value{bytecode.NewInt(1)}); err != nil {
			t.Fatal(err)
		}
		raw, err := json.Marshal(collector.Events())
		if err != nil {
			t.Fatal(err)
		}
		if strings.Contains(string(raw), traceLabelCanary[:12]) || strings.Count(string(raw), `"function_enter"`) != map[trace.Tier]int{trace.TierDeep: 11}[tier] {
			t.Errorf("%s: %s", tier, raw)
		}
	}
}
