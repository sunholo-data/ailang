package runner

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/sunholo-data/ailang/internal/effects"
	"github.com/sunholo-data/ailang/internal/eval"
)

// M-VM-FULL-COVERAGE B: a program whose functions run on both engines. Every
// function with evalOnlyMark runs on the evaluator and the others on the VM, so
// that each call between the two carries the values this file is about.

// writeModules writes each source, by module path, below a new directory it
// changes to, and returns the path of the first.
func writeModules(t *testing.T, modules ...string) string {
	t.Helper()
	t.Chdir(t.TempDir())
	first := ""
	for _, src := range modules {
		name := strings.Fields(src)[1] + ".ail"
		if err := os.MkdirAll(filepath.Dir(name), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(name, []byte(forceEvaluator(src)), 0o600); err != nil {
			t.Fatal(err)
		}
		if first == "" {
			first = name
		}
	}
	return first
}

// runOnBoth runs an entry function on the evaluator and with the VM as its
// engine, which must run the entry function itself, and requires the same
// output and exit code. It returns the two runs.
func runOnBoth(t *testing.T, file, entry, caps string) (onEval, onVM engineRun) {
	t.Helper()
	report := filepath.Join(t.TempDir(), "engine")
	t.Setenv("AILANG_ENGINE_REPORT", report)
	opts := Options{Filename: file, Entry: entry, Caps: caps, ArgsJSON: "null", Quiet: true, MaxRecursionDepth: 1000}
	onVM = runWithDefault(t, true, opts)
	if ran, _ := os.ReadFile(report); string(ran) != EngineVM && onVM.code == 0 {
		t.Errorf("%s ran on %q, want the VM", entry, ran)
	}
	opts.Evaluator = true
	onEval = runWithDefault(t, true, opts)
	if onVM.out != onEval.out || onVM.code != onEval.code {
		t.Errorf("%s: the VM gives exit %d and\n%s%s\nthe evaluator exit %d and\n%s%s", entry, onVM.code, onVM.out, onVM.errOut, onEval.code, onEval.out, onEval.errOut)
	}
	return onEval, onVM
}

const crossShapes = `module crossing/shapes
export type Shape = Circle(int) | Square({ side: int, inner: [Shape] }) | Empty
export type Card = { shape: Shape, tags: [string] }
export pure func grow(s: Shape) -> Shape {
  let _ = @EVALUATOR_ONLY@;
  match s { Circle(n) => Square({ side: n + 1, inner: [s, Empty] }), Square(r) => Circle(r.side), Empty => Empty }
}
export pure func card(n: int) -> Card { let _ = @EVALUATOR_ONLY@; { shape: Circle(n), tags: ["a", "b"] } }
export pure func area(s: Shape) -> int = match s { Circle(n) => 3 * n * n, Square(r) => r.side * r.side, Empty => 0 }
`

// The other module's Shape has the same constructors in another order.
const crossOther = `module crossing/other
import std/option (Option, Some, None)
export type Shape = Empty | Square(int) | Circle(string)
export pure func name(s: Shape) -> string = match s { Empty => "empty", Square(n) => "square ${show(n)}", Circle(c) => c }
export pure func flip(s: Shape) -> Option[Shape] {
  let _ = @EVALUATOR_ONLY@;
  match s { Empty => None, Square(n) => Some(Circle(show(n))), Circle(_) => Some(Square(1)) }
}
export pure func start(n: int) -> Shape = Square(n)
`

const crossMain = `module crossing/main
import std/io (println)
import std/list (map, foldl)
import std/map (Map, fromList, toList)
import std/option (Option, Some, None)
import std/result (Result, Ok, Err)
import crossing/shapes (Shape, Card, Circle, Square, Empty, grow, card, area)
import crossing/other (name, flip, start)

type Pair[a, b] = Both(a, b) | Neither

pure func swap[a, b](p: Pair[a, b]) -> Pair[b, a] {
  let _ = @EVALUATOR_ONLY@;
  match p { Both(x, y) => Both(y, x), Neither => Neither }
}
pure func check(s: Shape) -> Result[Shape, [Shape]] { let _ = @EVALUATOR_ONLY@; if area(s) > 3 then Ok(s) else Err([s]) }
pure func keep(m: Map[string, Shape]) -> Map[string, Shape] { let _ = @EVALUATOR_ONLY@; m }
let kept = grow(Circle(7))

export func main() -> () ! {IO} {
  println("start");
  println(show(grow(Circle(1))));
  println(show(grow(grow(Circle(1)))));
  println(show(area(grow(Circle(1)))));
  println(show(map(\s. area(grow(s)), [Circle(2), Empty, grow(Circle(4))])));
  let c = card(5);
  println("${show(area(c.shape))} ${show(c.tags)} ${show(c)}");
  println(match flip(start(4)) { Some(s) => name(s), None => "none" });
  println(show(flip(start(4))));
  println(show(swap(Both(Circle(1), "x"))));
  println(show(match swap(Both(1, Circle(3))) { Both(s, n) => area(s) + n, Neither => 0 }));
  println(show(check(Circle(1))));
  println(show(match check(Empty) { Ok(_) => 0, Err(ss) => foldl(\n s. n + 1 + area(s), 0, ss) }));
  println(show(toList(keep(fromList([("k", Circle(1)), ("l", Empty)])))));
  println(show(area(kept)))
}
`

func TestADTsAndRecordsCrossEngines(t *testing.T) {
	file := writeModules(t, crossMain, crossShapes, crossOther)
	run, _ := runOnBoth(t, file, "main", "IO")
	want := "start\nSquare({inner: [Circle(1), Empty], side: 2})\nCircle(2)\n4\n"
	if run.code != 0 || !strings.HasPrefix(run.out, want) || !strings.Contains(run.out, "\n4\nSome(Circle(\"4\"))\n") {
		t.Errorf("exit %d, output\n%s%s", run.code, run.out, run.errOut)
	}
}

// The two reported programs. Both used to run wholly on the evaluator.
func TestReportedProgramsStayOnTheVM(t *testing.T) {
	for name, modules := range map[string][]string{
		"a main that passes an ADT": {`module rep/adt
import std/io (println)
type Dir = U | D
func step(d: Dir, n: int) -> int { let _ = @EVALUATOR_ONLY@; match d { U => n, D => 0 - n } }
export func main() -> () ! {IO} { println("start"); println(show(step(U, 5))) }
`},
		"a named record of another module": {`module rep/record
import std/io (println)
import rep/lib (Reading, read)
pure func total(r: Reading) -> int = r.value + r.offset
export func main() -> () ! {IO} { println("start"); println(show(total(read(2)))) }
`, `module rep/lib
export type Reading = { value: int, offset: int }
export pure func read(n: int) -> Reading { let _ = @EVALUATOR_ONLY@; { value: n, offset: 3 } }
`},
	} {
		run, _ := runOnBoth(t, writeModules(t, modules...), "main", "IO")
		if run.code != 0 || run.out != "start\n5\n" {
			t.Errorf("%s: exit %d, output %q, stderr %q", name, run.code, run.out, run.errOut)
		}
	}
}

const crossFunctions = `module crossfn
import std/io (println, exit)
import std/fs (readFile)
import std/list (map, foldl)
import std/option (Option, Some, None)

type Op = Op(string, int -> int ! {}) | Stop
type Handler = { run: int -> int ! {}, name: string }

-- On the evaluator.
pure func apply[a, b](f: a -> b, x: a) -> b { let _ = @EVALUATOR_ONLY@; f(x) }
pure func twice(f: int -> int) -> (int -> int ! {}) { let _ = @EVALUATOR_ONLY@; \x. f(f(x)) }
pure func adder(n: int) -> (int -> int ! {}) { let _ = @EVALUATOR_ONLY@; \x. x + n }
pure func same(f: int -> int) -> (int -> int ! {}) { let _ = @EVALUATOR_ONLY@; f }
pure func partial(f: int -> int -> int) -> int { let _ = @EVALUATOR_ONLY@; let g = f(1); g(2) + foldl(f, 0, [1, 2, 3]) }
pure func thunk(f: () -> int) -> (() -> int ! {}) { let _ = @EVALUATOR_ONLY@; let n = f(); \_u. n + 1 }
pure func op(n: int) -> Op { let _ = @EVALUATOR_ONLY@; Op("add", \x. x + n) }
pure func handler(n: int) -> Handler { let _ = @EVALUATOR_ONLY@; { run: \x. x * n, name: "times" } }
pure func useHandler(h: Handler) -> int { let _ = @EVALUATOR_ONLY@; h.run(6) }
pure func mapped(f: int -> int) -> [int] { let _ = @EVALUATOR_ONLY@; map(f, [1, 2, 3]) }
pure func evalDown(n: int) -> int { let _ = @EVALUATOR_ONLY@; if n == 0 then 0 else 1 + vmDown(n - 1) }
func say(f: int -> () ! {IO}, n: int) -> () ! {IO} { let _ = @EVALUATOR_ONLY@; f(n) }
func reader(name: string) -> (() -> string ! {FS}) { let _ = @EVALUATOR_ONLY@; \_u. readFile(name) }
func load(f: () -> string ! {FS}) -> string ! {FS} { let _ = @EVALUATOR_ONLY@; f() }

-- On the VM.
pure func vmDown(n: int) -> int = if n == 0 then 0 else 1 + evalDown(n - 1)
pure func viaCallback(n: int) -> int = if n == 0 then 0 else 1 + apply(viaCallback, n - 1)
pure func runOp(o: Op, n: int) -> int = match o { Op(_, f) => f(n), Stop => 0 }

export func values() -> () ! {IO} {
  println(show(apply(\x. x + 1, 1)));
  println(show(twice(adder(3))(1)));
  println(show(twice(twice(\x. x * 2))(1)));
  println(show(same(same(adder(5)))(1)));
  println(show(map(same(\x. x - 1), [1, 2])));
  println(show(partial(\x. \y. x * 10 + y)));
  println(show(thunk(\_u. 4)()));
  println(show(runOp(op(7), 1)));
  println(show(handler(7).run(6)));
  println(show(useHandler({ run: \x. x - 1, name: "less" })));
  println(show(useHandler(handler(2))));
  println(show(mapped(adder(1))));
  println(show(op(7)));
  say(\n. println("said ${show(n)}"), 3)
}
export func divides() -> () ! {IO} { println("before"); println(show(mapped(\x. 6 / (x - 2)))) }
export func dividesBack() -> () ! {IO} { println("before"); println(show(map(twice(\x. 6 / (x - 2)), [8, 5]))) }
export func exits() -> () ! {IO} { println("before"); say(\n. exit(n), 7); println("after") }
export func deep() -> () ! {IO} { println(show(vmDown(999))) }
export func tooDeep() -> () ! {IO} { println(show(vmDown(1000))) }
export func deepCallback() -> () ! {IO} { println(show(viaCallback(999))) }
export func tooDeepCallback() -> () ! {IO} { println(show(viaCallback(1000))) }
-- Each round adds a call on both engines (both), or on the evaluator only,
-- because hop ends with its call (hop).
pure func plus1(f: int -> int, n: int) -> int { let _ = @EVALUATOR_ONLY@; 1 + f(n) }
pure func both(n: int) -> int = if n == 0 then 0 else 1 + plus1(both, n - 1)
pure func hop(n: int) -> int = if n == 0 then 0 else plus1(hop, n - 1)
export func deepBoth() -> () ! {IO} { println(show(both(499))) }
export func tooDeepBoth() -> () ! {IO} { println(show(both(500))) }
export func deepHop() -> () ! {IO} { println(show(hop(999))) }
export func tooDeepHop() -> () ! {IO} { println(show(hop(1000))) }
-- Tail calls that cross on every round, 30 times the recursion limit.
pure func loop(n: int, acc: int) -> int = if n == 0 then acc else apply(\k. loop(k, acc + 1), n - 1)
pure func evalLoop(f: int -> int, n: int) -> int { let _ = @EVALUATOR_ONLY@; if n == 0 then 0 else f(n - 1) }
pure func loopBack(n: int) -> int = evalLoop(\k. loopBack(k), n)
pure func countOn(n: int, k: int -> int) -> int { let _ = @EVALUATOR_ONLY@; if n == 0 then k(0) else k(n) }
pure func outer(n: int, acc: int) -> int = countOn(n, \m. if m == 0 then acc else outer(m - 1, acc + 1))
export func loops() -> () ! {IO} {
  println(show(loop(30000, 0)));
  println(show(30000 + loopBack(30000)));
  println(show(outer(30000, 0)))
}
export func noFile() -> () ! {IO, FS} { println(load(\_u. readFile("crossfn.txt"))) }
export func noFileBack() -> () ! {IO, FS} { println(reader("crossfn.txt")()) }
`

func TestFunctionsCrossEngines(t *testing.T) {
	file := writeModules(t, crossFunctions)
	if err := os.WriteFile("crossfn.txt", []byte("text"), 0o600); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		entry, caps string
		code        int
		out, errOut string
	}{
		{entry: "values", caps: "IO", out: "2\n7\n16\n6\n[0, 1]\n135\n5\n8\n42\n5\n12\n[2, 3, 4]\nOp(\"add\", <function>)\nsaid 3\n"},
		{entry: "divides", caps: "IO", code: 1, out: "before\n", errOut: "RT001"},
		{entry: "dividesBack", caps: "IO", code: 1, out: "before\n", errOut: "RT001"},
		{entry: "exits", caps: "IO", code: 7, out: "before\n"},
		{entry: "deep", caps: "IO", out: "999\n"},
		{entry: "tooDeep", caps: "IO", code: 1, errOut: "RT_REC_003: max recursion depth 1000 exceeded"},
		{entry: "deepCallback", caps: "IO", out: "999\n"},
		{entry: "deepBoth", caps: "IO", out: "998\n"},
		{entry: "tooDeepBoth", caps: "IO", code: 1, errOut: "RT_REC_003: max recursion depth 1000 exceeded"},
		{entry: "deepHop", caps: "IO", out: "999\n"},
		{entry: "tooDeepHop", caps: "IO", code: 1, errOut: "RT_REC_003: max recursion depth 1000 exceeded"},
		{entry: "loops", caps: "IO", out: "30000\n30000\n30000\n"},
		{entry: "tooDeepCallback", caps: "IO", code: 1, errOut: "RT_REC_003: max recursion depth 1000 exceeded"},
		{entry: "noFile", caps: "IO,FS", out: "text\n"},
		{entry: "noFile", caps: "IO", code: 1, errOut: "effect 'FS' requires capability"},
		{entry: "noFileBack", caps: "IO,FS", out: "text\n"},
		{entry: "noFileBack", caps: "IO", code: 1, errOut: "effect 'FS' requires capability"},
	} {
		onEval, onVM := runOnBoth(t, file, tc.entry, tc.caps)
		for engine, r := range map[string]engineRun{"evaluator": onEval, "VM": onVM} {
			if r.code != tc.code || r.out != tc.out || !strings.Contains(r.errOut, tc.errOut) {
				t.Errorf("%s --caps %s on the %s: %+v, want exit %d, output %q, error %q", tc.entry, tc.caps, engine, r, tc.code, tc.out, tc.errOut)
			}
		}
		if strings.Contains(tc.errOut, "RT_REC") && onEval.errOut != onVM.errOut {
			t.Errorf("%s: the VM says %q, the evaluator %q", tc.entry, onVM.errOut, onEval.errOut)
		}
	}
}

const callbackBudget = `module budgets
import std/io (println)
import std/fs (readFile)
import std/terminal (withTerminal)

func scope(n: int, body: int -> () ! {IO, FS}) -> string ! {IO, FS} =
  match withTerminal({ alternate_screen: false, hide_cursor: false }, \_s. { body(n); body(n) }) { Ok(_) => "ok", Err(_) => "err" }
func eachOnEvaluator(body: int -> () ! {IO}) -> () ! {IO} { let _ = @EVALUATOR_ONLY@; body(1); body(2); body(3) }

func three() -> string ! {IO @limit=3, FS} = scope(1, \n. println("n=${show(n)}"))
func two() -> string ! {IO @limit=2, FS} = scope(1, \n. println("n=${show(n)}"))
func min4() -> string ! {IO @min=4, FS} = scope(1, \n. println("n=${show(n)}"))
func each3() -> () ! {IO @limit=3} = eachOnEvaluator(\n. println("n=${show(n)}"))
func each2() -> () ! {IO @limit=2} = eachOnEvaluator(\n. println("n=${show(n)}"))
func nest(n: int) -> int ! {IO, FS} =
  if n == 0 then 0 else match withTerminal({ alternate_screen: false, hide_cursor: false }, \_s. nest(n - 1)) { Ok(k) => k + 1, Err(_) => 0 - 1 }
func own(n: int) -> () ! {IO @limit=1, FS} { println("own"); println("own") }

export func withinLimit() -> () ! {IO, FS} { let r = three(); println(r) }
export func overLimit() -> () ! {IO, FS} { let r = two(); println(r) }
export func underMin() -> () ! {IO, FS} { let r = min4(); println(r) }
export func bridgeWithin() -> () ! {IO, FS} { each3(); println("ok") }
export func bridgeOver() -> () ! {IO, FS} { each2(); println("ok") }
export func ownLimit() -> () ! {IO, FS} { let r = scope(1, own); println(r) }
export func nestedScopes() -> () ! {IO, FS} { let n = nest(999); println(show(n)) }
export func tooManyScopes() -> () ! {IO, FS} { let n = nest(1000); println(show(n)) }
export func readsInCallback() -> () ! {IO, FS} { let r = scope(1, \_n. println(readFile("budgets.txt"))); println(r) }
`

// What a callback does is charged to the budget around the built-in that calls
// it, and needs its own capability, on both engines.
func TestCallbackEffectsAreChargedAlike(t *testing.T) {
	previous := effects.Registry["IO"]["withTerminal"]
	defer func() { effects.Registry["IO"]["withTerminal"] = previous }()
	effects.RegisterOp("IO", "withTerminal", func(ctx *effects.EffContext, args []eval.Value) (eval.Value, error) {
		session := &eval.TaggedValue{ModulePath: "std/terminal", TypeName: "TerminalSession", CtorName: "TerminalSession", Fields: []eval.Value{&eval.IntValue{Value: 1}}}
		v, err := ctx.FnCaller(args[1], session)
		if err != nil {
			return nil, err
		}
		return &eval.TaggedValue{ModulePath: "std/result", TypeName: "Result", CtorName: "Ok", Fields: []eval.Value{v}}, nil
	})
	file := writeModules(t, callbackBudget)
	if err := os.WriteFile("budgets.txt", []byte("text"), 0o600); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		entry, caps, out, errOut string
	}{
		{"withinLimit", "IO,FS", "n=1\nn=1\nok\n", ""},
		{"overLimit", "IO,FS", "n=1\n", "effect 'IO' budget exhausted"},
		{"underMin", "IO,FS", "n=1\nn=1\n", "IO"},
		{"bridgeWithin", "IO,FS", "n=1\nn=2\nn=3\nok\n", ""},
		{"bridgeOver", "IO,FS", "n=1\nn=2\n", "effect 'IO' budget exhausted"},
		{"ownLimit", "IO,FS", "own\n", "effect 'IO' budget exhausted"},
		{"nestedScopes", "IO,FS", "999\n", ""},
		{"tooManyScopes", "IO,FS", "", "RT_REC_003: max recursion depth 1000 exceeded"},
		{"readsInCallback", "IO,FS", "text\ntext\nok\n", ""},
		{"readsInCallback", "IO", "", "effect 'FS' requires capability"},
	} {
		onEval, onVM := runOnBoth(t, file, tc.entry, tc.caps)
		for engine, r := range map[string]engineRun{"evaluator": onEval, "VM": onVM} {
			if r.out != tc.out || !strings.Contains(r.errOut, tc.errOut) || (r.code == 0) != (tc.errOut == "") {
				t.Errorf("%s --caps %s on the %s: %+v, want output %q and error %q", tc.entry, tc.caps, engine, r, tc.out, tc.errOut)
			}
		}
	}
}
