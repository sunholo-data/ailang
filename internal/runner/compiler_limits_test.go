package runner

import (
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

// TST-ONEENG-03 (M-VM-SINGLE-ENGINE, phase 1): every shape of program that the
// bytecode compiler used to refuse runs on the strict VM as on the evaluator.

// each joins n copies of format, in which %d is the index.
func each(n int, sep, format string) string {
	parts := make([]string, n)
	for i := range parts {
		parts[i] = strings.ReplaceAll(format, "%d", strconv.Itoa(i))
	}
	return strings.Join(parts, sep)
}

// limitPrograms are complete but for the module line and the import of println.
// More than 255 of anything did not fit an instruction, nor 256 registers a
// function, nor 32767 instructions a jump.
var limitPrograms = []struct{ name, source, out string }{
	{"record", `func mk(a: int) -> int { let r = {` + each(300, ", ", "f%d: a + %d") + `}; r.f299 * 1000 + r.f0 }
export func main() -> () ! {IO} = println(show(mk(5)))`, "304005\n"},
	{"record update", `func mk(a: int) -> string { let r = {` + each(300, ", ", "f%d: %d") + `}; show({r | ` + each(290, ", ", "f%d: a * %d") + `}) }
export func main() -> () ! {IO} = println(mk(5))`, ""},
	{"variables", `func g(x: int) -> int = x * 3 % 1000
func mk(a: int) -> int { ` + each(300, "", "let v%d = g(a + %d); ") + each(300, " + ", "v%d * %d") + ` }
export func main() -> () ! {IO} = println(show(mk(5)))`, ""},
	{"parameters", manyParams(250) + manyParams(251) + manyParams(256) + manyParams(300) + `
export func main() -> () ! {IO} { println(show(call250())); println(show(call251())); println(show(call256())); println(show(call300())) }`,
		"747249\n750250\n765255\n897299\n"},
	{"tail call with parameters", `func p(n: int, ` + each(300, ", ", "a%d: int") + `) -> int = if n == 0 then a0 * 1000 + a299 else p(n - 1, ` + each(299, ", ", "a%d + 1") + `, a0)
export func main() -> () ! {IO} = println(show(p(2000, ` + each(300, ", ", "%d") + `)))`, ""},
	{"recursion with parameters", `func p(n: int, ` + each(300, ", ", "a%d: int") + `) -> int = if n == 0 then a299 else 1 + p(n - 1, ` + each(300, ", ", "a%d") + `)
export func main() -> () ! {IO} = println(show(p(500, ` + each(300, ", ", "%d") + `)))`, "799\n"},
	{"function value with parameters", `func p(` + each(300, ", ", "a%d: int") + `) -> int = a0 + a299 * 7
func ap(f: (` + each(300, ", ", "int") + `) -> int) -> int = f(` + each(300, ", ", "%d") + `)
export func main() -> () ! {IO} { let k = 5; println(show(ap(p))); println(show(ap(\` + each(300, " ", "b%d") + `. k + b1 + b299))) }`, "2093\n305\n"},
	{"constructor", `type T = Big(` + each(300, ", ", "int") + `) | Small
func mk(a: int) -> T = Big(` + each(300, ", ", "a + %d") + `)
func rd(t: T) -> int = match t { Big(` + each(300, ", ", "x%d") + `) => x0 + x255 * 2 + x299 * 3, Small => 0 }
export func main() -> () ! {IO} { println(show(rd(mk(5)))); println(show(rd(Small))); println(show(mk(1))) }`, ""},
	{"constructors", `type E = ` + each(300, " | ", "C%d") + ` deriving (Eq)
func n(e: E) -> int = match e { ` + each(300, ", ", "C%d => %d * 2") + ` }
func q(o: Option[E]) -> int = match o { Some(C299) => 1, Some(C43) => 2, _ => 3 }
export func main() -> () ! {IO} { println(show((n(C299), n(C43), q(Some(C299)), q(Some(C43)), q(None), C299, C299 == C43, C299 == C299))) }`,
		"(598, 86, 1, 2, 3, C299, false, true)\n"},
	{"tuple", `func mk(a: int) -> string { let t = (` + each(300, ", ", "a + %d") + `); let (` + each(300, ", ", "x%d") + `) = t; show((x0 + x255 + x299, t)) }
export func main() -> () ! {IO} = println(mk(5))`, ""},
	{"captures", `func g(x: int) -> int = x * 3 % 1000
func mk(a: int) -> int -> int { ` + each(300, "", "let v%d = g(a + %d); ") + `\z. z + ` + each(300, " + ", "v%d * %d") + ` }
export func main() -> () ! {IO} { println(show(mk(5)(7))); println(show(mk(6)(7))) }`, ""},
	{"captures of a recursive function", `func g(x: int) -> int = x * 3 % 1000
func mk(a: int) -> int { ` + each(300, "", "let v%d = g(a + %d); ") + `
  letrec go = \n. \acc. if n == 0 then acc else { let again = go; again(n - 1)(acc + ` + each(300, " + ", "v%d * %d") + `) };
  go(50)(1) }
export func main() -> () ! {IO} = println(show(mk(5)))`, ""},
	{"long branch", `func mk(b: bool) -> [int] = if b then [` + each(20000, ", ", "%d") + `] else [7]
export func main() -> () ! {IO} { println(show(mk(false))); println(show(match mk(true) { [a, b, ..._] => a + b, _ => 0 })) }`, "[7]\n1\n"},
	{"constants", `import std/list (foldl)
func mk() -> [int] = [` + each(70000, ", ", "%d") + `]
export func main() -> () ! {IO} = println(show(foldl(\p q. p + q, 0, mk())))`, "2449965000\n"},
	{"recursive values", `let k = 1000
func twice(g: int -> int) -> int -> int = \x. g(g(x))
export func main() -> () ! {IO} {
  letrec a = { let k = 3; \n. if n == 0 then k else a(n - 1) + k };
  letrec b = { let h = \x. if x == 0 then 0 else b(x - 1); \n. if n == 0 then 7 else h(n) };
  letrec c = if k == 1000 then \n. if n == 0 then 7 else c(n - 1) else \n. 3;
  letrec d = twice(\n. if n <= 0 then 0 - n else d(n - 1));
  letrec r = { go: \n. if n == 0 then 1 else n * r.go(n - 1), k: 4 };
  letrec m = match Some(3) { Some(q) => \n. if n == 0 then q else m(n - 1), None => \n. 0 };
  letrec x = 1 + 2;
  println(show((a(5), b(5), c(5), d(5), r.go(r.k), m(9), x)))
}`, "(18, 7, 7, 0, 24, 3, 3)\n"},
	{"every construct", everyConstruct, ""},
}

func manyParams(n int) string {
	return fmt.Sprintf("func p%[1]d(%[2]s) -> int = a0 + a1 * 2 + a%[3]d * 3 * 1000 + a%[3]d\nfunc call%[1]d() -> int = p%[1]d(%[4]s) - 2\n",
		n, each(n, ", ", "a%d: int"), n-1, each(n, ", ", "%d"))
}

// everyConstruct has a function that is too large for the ordinary form and uses
// every kind of statement and expression the compiler knows.
var everyConstruct = `import std/array as A
import std/list (map)
import std/math (bitwiseOr, shiftRightLogical)
type Shape = Dot | Circle(int) | Box(int, Shape)
func say(s: string, r: int) -> int ! {IO} { println(s); r }
func at[r](x: {k: int | r}) -> int = x.k
func add(x: int, y: int) -> int = x + y
func area(s: Shape) -> int = match s { Dot => 0, Circle(n) => n, Box(n, s) => n + area(s) }
func all(a: int, f: float, s: string, b: bool, shape: Shape, xs: [int]) -> string ! {IO} {
` + each(260, "", "  let v%d = a * %d;\n") + `
  let arith = (a + v3, a - v3, a * v3, v9 / a, v9 % (a + 1), v3 / 2, v3 % 2, 0 - a, a & v3, a ^ v3, bitwiseOr(a, v3), a << 2, v9 >> 1, shiftRightLogical(v9, 1), ~a);
  let floats = (f + 1.5, f - 0.5, f * 2.0, f / 4.0, -f);
  let compared = (a == v1, a != v2, a < v2, a <= v1, a > v2, a >= v2, a > 1, a >= 9, a < 1, a <= 9, a == 3, a != 3, s == "s", s != "s", f < 2.0, not b);
  let shorted = (b || say("skipped", 1) == 1, not b && say("skipped", 1) == 1, b && say("and", 1) == 1, not b || say("or", 1) == 2);
  let nb = not b;
  let plain = (b || nb, nb || b, nb || nb, b && nb, b && b);
  let nested = if b then { let q = v5 + 1; if q > 1000 then "far" else { let w = q * 2; "near ${show(w)} ${s}" } } else "none";
  let text = "${s}-${show(v2)}-${s}";
  let shaped = match shape { Dot => "dot", Circle(n) => "circle ${show(n + v1)}", Box(n, inner) => { let m = area(inner); "box ${show(n * m)}" } };
  let deep = match (shape, xs) { (Box(2, Circle(k)), [x, ...rest]) if k > 100 => k, (Box(_, Circle(k)), [x, y, ...rest]) if y > x => k * 100 + x * 10 + y + A.length(#[x, y, k]), (_, []) => 0, _ => 0 - 1 };
  let rec = { k: a, name: s, v: v7 };
  let moved = { rec | v: rec.v + 1, name: "n${rec.name}" };
  letrec down = \n. if n <= 0 then v4 else down(n - a);
  letrec even = { let step = v1 - v1 + 1; \n. if n == 0 then true else not even(n - step) };
  let boxed = Box(v1, Box(v2, Dot));
  let sum = \p. \q. p + q + v6;
  say("effect ${show(v8)}", 0);
  let last = say("bound", v2) + add(v1, add(v2, sum(1)(2)));
  let list = (0 - 1) :: map(\x. x * v1, xs);
  println(show((arith, floats, compared, shorted, plain)));
  println(show((nested, text, shaped, deep, at(rec), at(moved), moved, down(10), even(7), even(8))));
  println(show((boxed, area(boxed), last, list, #[v1, v2], ` + each(260, " + ", "v%d") + `)));
  if v1 > 1000 then "big" else match xs { [] => "empty", [_] => "one", _ => "${s}!" }
}
export func main() -> () ! {IO} {
  println(all(3, 1.25, "s", true, Box(2, Circle(4)), [5, 6, 7]));
  println(all(4, -1.0, "t", false, Circle(8), []));
  println(all(9, 2.0, "u", true, Dot, [1]))
}`

func TestCompilerLimits(t *testing.T) {
	for _, p := range limitPrograms {
		t.Run(p.name, func(t *testing.T) {
			vm, ev := runLimitProgram(t, p.source, strictVM), runLimitProgram(t, p.source, onEvaluator)
			if vm != ev || ev.code != 0 || ev.out == "" || p.out != "" && ev.out != p.out {
				t.Errorf("VM: %s\nevaluator: %s\nwant output %q", clip(vm), clip(ev), p.out)
			}
		})
	}
}

// Errors keep their text and their place in the wide form.
func TestCompilerLimits_Errors(t *testing.T) {
	vars := each(300, "", "  let v%d = a + %d;\n")
	for _, tc := range []struct{ name, source, want string }{
		{"division", "func mk(a: int) -> int {\n" + vars + "  let z = v0 / (v1 - v1);\n  z + " + each(300, " + ", "v%d") + "\n}\nexport func main() -> () ! {IO} = println(show(mk(3)))",
			"RT001: integer division by zero at limit.ail:304:14"},
		{"recursion", "func p(n: int, " + each(300, ", ", "a%d: int") + ") -> int = 1 + p(n + 1, " + each(300, ", ", "a%d") + ")\nexport func main() -> () ! {IO} = println(show(p(" + each(301, ", ", "%d") + ")))",
			"RT_REC_003"},
		{"recursive value", "export func main() -> () ! {IO} { letrec xs = 1 :: xs; println(show(xs)) }",
			"RT_REC_001: recursive value used before initialization (non-function RHS)"},
	} {
		for engine, opts := range map[string]Options{"VM": strictVM, "evaluator": onEvaluator} {
			opts.MaxRecursionDepth = 1000
			if r := runLimitProgram(t, tc.source, opts); r.code != 1 || r.out != "" || !strings.Contains(r.errOut, tc.want) {
				t.Errorf("%s on the %s: exit %d, output %q, stderr %.600q, want %q", tc.name, engine, r.code, r.out, r.errOut, tc.want)
			}
		}
	}
}

// A function literal's own budget holds for each of its calls, however it is
// called. It used to send the function around it to the evaluator, where the
// budget held or not depending on which function that was.
func TestNestedFunctionBudget(t *testing.T) {
	const program = `func ap(f: int -> () ! {IO}, n: int) -> () ! {IO} = f(n)
func inside(n: int) -> () ! {IO} {
  let f = func(k: int) -> () ! {IO %s} { println("a"); if k > 1 then println("b") else () };
  f(1); ap(f, n); println("end")
}
export func main() -> () ! {IO} = inside(%d)`
	for _, tc := range []struct {
		budget    string
		n, code   int
		out, want string
	}{
		{"@limit=2", 2, 0, "a\na\nb\nend\n", ""},
		{"@limit=1", 1, 0, "a\na\nend\n", ""},
		{"@limit=1", 2, 1, "a\na\n", "effect 'IO' budget exhausted: semantic limit=1, used=1"},
		{"@min=1", 1, 0, "a\na\nend\n", ""},
		{"@min=2", 2, 1, "a\n", "effect 'IO' budget underrun: min=2, actual=1"},
	} {
		source := fmt.Sprintf(program, tc.budget, tc.n)
		if r := runLimitProgram(t, source, strictVM); r.code != tc.code || r.out != tc.out || !strings.Contains(r.errOut, tc.want) {
			t.Errorf("%s, %d: %+v, want exit %d, output %q, error %q", tc.budget, tc.n, r, tc.code, tc.out, tc.want)
		}
	}
}

// The budget of a function in the wide form lasts to the end of its last call.
func TestCompilerLimits_Budget(t *testing.T) {
	for limit, want := range map[int]engineRun{2: {code: 1, out: "1\n2\n"}, 3: {out: "1\n2\n44865\n"}} {
		source := fmt.Sprintf("func big(a: int) -> () ! {IO @limit=%d} {\n", limit) + each(300, "", "  let v%d = a + %d;\n") +
			"  println(show(v0)); println(show(v1)); println(show(" + each(300, " + ", "v%d") + " - 285))\n}\nexport func main() -> () ! {IO} = big(1)"
		vm, ev := runLimitProgram(t, source, strictVM), runLimitProgram(t, source, onEvaluator)
		if ev.code != want.code || ev.out != want.out || vm.code != ev.code || vm.out != ev.out || strings.Contains(vm.errOut, "budget exhausted") != (want.code == 1) {
			t.Errorf("@limit=%d\nVM: %s\nevaluator: %s", limit, clip(vm), clip(ev))
		}
	}
}

func clip(r engineRun) string {
	return fmt.Sprintf("exit %d\n%.1500s\n%.1500s", r.code, r.out, r.errOut)
}

func runLimitProgram(t *testing.T, source string, opts Options) engineRun {
	t.Helper()
	t.Chdir(t.TempDir())
	if err := os.WriteFile("limit.ail", []byte("module limit\nimport std/io (println)\n"+source+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	opts.Filename, opts.Entry, opts.Caps, opts.ArgsJSON, opts.Quiet = filepath.Join(".", "limit.ail"), "main", "IO", "null", true
	return runWithDefault(t, false, opts)
}
