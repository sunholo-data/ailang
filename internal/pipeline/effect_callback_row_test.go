package pipeline

import (
	"strings"
	"testing"

	ailerrors "github.com/sunholo-data/ailang/internal/errors"
)

// #2324, #2314: a callback hand-off whose effects the checker cannot
// determine is rejected with the user-facing TC_CALLBACK_ROW_001, not an
// "internal invariant". The programs stay REJECTED (fail closed): closing the
// undetermined row to {} hid effects in two review rounds of PR #2536, and
// deciding it soundly needs #2542. The registry gives the same verdicts
// (internal/repl/callback_row_registry_test.go).

const cbRowLit = `func(x: int) -> int ! {e} { x + 1 }`

// cbRowLines is the #2314 (stapledons_godot) record of closures.
const cbRowLines = `type Lines = {lower: [float -> float], upper: [float -> float], empty: bool}
pure func noLines() -> Lines = {lower: [], upper: [], empty: false}
func withBand(acc: Lines, lo: float, c: float -> float) -> Lines = {acc | lower: acc.lower ++ [\v. lo - c(v)]}
func total(ln: Lines, v: float) -> float = match ln.lower { [] => 0.0, f :: rest => f(v) }
func twice(rule: int -> float) -> float = rule(1) + rule(2)
`

func cbRowMain(sig, body string) string {
	return "module m\nimport std/io (println)\n" + cbRowLines + "export func main() -> " + sig + " {\n" + body + "\n}\n"
}

// cbRowHide is the PR #2536 review's hider prelude.
const cbRowHide = `import std/io (println)
import std/env (getEnvOr)
func noisy(y: int) -> int ! {IO} { println("leak"); y }
func applyBoth(p: ((int) -> int, (int) -> int), x: int) -> int = match p { (f, g) => f(g(x)) }
func callIt2(f: ((int) -> int ! {IO}, int) -> int) -> int = f(noisy, 1)
`

const cbRowHideLit = `  let hide = func(g: (int) -> int ! {e}, x: int) -> int { applyBoth((\y. y, g), x) };
`

// Residual irreducible case that still reports TC_CALLBACK_ROW_001 (never an
// "internal invariant"): two distinct explicitly declared tails in one argument
// (#616 fwdE).
func TestCallbackRowDiagnostic(t *testing.T) {
	cases := map[string]string{
		"616_two_declared_tails": "module m\nfunc applyBoth(p: ((int) -> int, (int) -> int), x: int) -> int = match p { (f, g) => f(g(x)) }\n" +
			"func fwdE[e1, e2](f: (int) -> int ! {e1}, g: (int) -> int ! {e2}, x: int) -> int ! {e1} = applyBoth((f, g), x)\n",
	}
	for name, src := range cases {
		t.Run(name, func(t *testing.T) {
			err := checkModuleSource(t, "m", src)
			if err == nil {
				t.Fatalf("an undeterminable callback hand-off was accepted:\n%s", src)
			}
			msg := err.Error()
			if !strings.Contains(msg, CodeCallbackRow) || strings.Contains(msg, "internal invariant") {
				t.Fatalf("want %s, got: %v", CodeCallbackRow, err)
			}
			if !strings.Contains(msg, "function ") || !strings.Contains(msg, ".ail:") || !strings.Contains(msg, "Fix:") {
				t.Fatalf("the diagnostic must name the function, the call site and a fix: %v", err)
			}
			// The structured report (check --json) carries the same: the
			// function in its message, the call site as its span, the fix.
			rep, ok := ailerrors.AsReport(err)
			if !ok || rep.Code != CodeCallbackRow || !strings.HasPrefix(rep.Message, "function ") ||
				rep.Span == nil || rep.Span.Start.Line == 0 || rep.Fix == nil || rep.Fix.Suggestion == "" {
				t.Fatalf("want a %s report naming the function, with a span and a fix: %+v", CodeCallbackRow, rep)
			}
		})
	}
}

// The PR #2536 review's hiders: each runs an IO/Env callback from an entry
// declared without it, so each must stay rejected.
func TestCallbackRowHidersStayRejected(t *testing.T) {
	cases := map[string]string{
		"h10_tuple_handoff": "module m\n" + cbRowHide + "export func main() -> int {\n" + cbRowHideLit + "  callIt2(hide)\n}\n",
		"h11_env": "module m\n" + cbRowHide + `func envy(y: int) -> int ! {Env} { let _ = getEnvOr("HOME", "u"); y }
func callEnv(f: ((int) -> int ! {Env}, int) -> int) -> int = f(envy, 1)
export func main() -> () ! {IO} {
` + cbRowHideLit + "  println(show(callEnv(hide)))\n}\n",
		"h14_returned_hider": "module m\n" + cbRowHide + "func mkHide() -> ((int) -> int ! {IO}, int) -> int {\n" + cbRowHideLit + "  hide\n}\n" +
			"export func main() -> int = callIt2(mkHide())\n",
		"h17_record_of_closures": "module m\n" + cbRowHide + `type Lines = {lower: [float -> float], upper: [float -> float], empty: bool}
func noisyF(v: float) -> float ! {IO} { println("leak"); v }
func total(ln: Lines, v: float) -> float = match ln.lower { [] => 0.0, f :: rest => f(v) }
func callIt(f: (float -> float ! {IO}) -> float) -> float = f(noisyF)
export func main() -> float {
  let hide = func(c: float -> float ! {e}) -> float { total({lower: [c], upper: [], empty: false}, 1.0) };
  callIt(hide)
}
`,
		"n18_two_literals_one_e": "module m\n" + cbRowHide + "export func main() -> int {\n  let ap = \\g. g(41);\n" +
			"  let _u = ap(" + cbRowLit + ");\n" + cbRowHideLit + "  callIt2(hide)\n}\n",
		"n01_inner_literal": "module m\n" + cbRowHide + `export func main() -> int {
  let hide = func(g: (int) -> int ! {e}, x: int) -> int {
    let inner = func(y: int) -> int ! {e} { g(y) };
    applyBoth((\y. y, inner), x)
  };
  callIt2(hide)
}
`,
		"letrec_hider": "module m\n" + cbRowHide + `export func main() -> int {
  letrec hide = func(g: (int) -> int ! {e}, x: int) -> int { if x > 3 then applyBoth((\y. y, g), x) else hide(g, x + 1) };
  callIt2(hide)
}
`,
		"returned_closure": "module m\n" + cbRowHide + `export func main() -> int {
  let mk = func(g: (int) -> int ! {e}) -> ((int) -> int) { \x. applyBoth((\y. y, g), x) };
  mk(noisy)(1)
}
`,
		// The review's a10: the literal's body does Env without declaring it.
		"2324_a10_env_body": "module m\n" + cbRowHide + "export func main() -> () ! {IO} {\n  let ap = \\g. g(41);\n" +
			"  println(show(ap(func(x: int) -> int ! {e} { println(getEnvOr(\"HOME\", \"u\")); x })))\n}\n",
	}
	for name, src := range cases {
		t.Run(name, func(t *testing.T) {
			err := checkModuleSource(t, "m", src)
			if err == nil {
				t.Fatalf("accepted:\n%s", src)
			}
			if strings.Contains(err.Error(), "internal invariant") {
				t.Fatalf("want a user-facing error, got: %v", err)
			}
		})
	}
	hiderLib := "module lib/hider\nfunc applyBoth(p: ((int) -> int, (int) -> int), x: int) -> int = match p { (f, g) => f(g(x)) }\n" +
		"export func mkHide() -> ((int) -> int ! {IO}, int) -> int {\n" + cbRowHideLit + "  hide\n}\n"
	for name, lib := range map[string]string{
		"h15_across_an_import": hiderLib,
		// n17: the n18 shape inside the library.
		"n17_across_an_import": "module lib/hider\nfunc applyBoth(p: ((int) -> int, (int) -> int), x: int) -> int = match p { (f, g) => f(g(x)) }\n" +
			"export func mkHide() -> ((int) -> int ! {IO}, int) -> int {\n  let ap = \\g. g(41);\n  let _u = ap(" + cbRowLit + ");\n" +
			cbRowHideLit + "  hide\n}\n",
	} {
		t.Run(name, func(t *testing.T) {
			err := checkModules(t, map[string]string{"lib/hider.ail": lib, "main.ail": `module main
import std/io (println)
import lib/hider (mkHide)
func noisy(y: int) -> int ! {IO} { println("leak"); y }
export func main() -> int {
  let f = mkHide();
  f(noisy, 1)
}
`})
			if err == nil || strings.Contains(err.Error(), "internal invariant") {
				t.Fatalf("an imported hider must be rejected with a user-facing error, got: %v", err)
			}
		})
	}
}

// M-EFFECT-CALLBACK-TAIL-OWNERSHIP (#2324, #2314, #2544): these previously
// false-rejected callback hand-offs now resolve their tails cleanly and pass.
func TestCallbackRowNowAccepted(t *testing.T) {
	io := "() ! {IO}"
	cases := map[string]string{
		"2324_as_filed": `module m
import std/string (length)
export func main() -> () ! {IO} {
  let ap = \g. g(41);
  println(show(ap(func(x: int) -> int ! {e} { x + 1 })))
}
`,
		"2324_second_applier": cbRowMain(io, "  let ap = \\g. g(41);\n  let ap2 = \\h. ap(h);\n  println(show(ap2("+cbRowLit+")))"),
		"2324_toplevel_poly_applier": "module m\nimport std/io (println)\nfunc ap[e](g: (int) -> int ! {e}) -> int ! {e} = g(41)\n" +
			"export func main() -> () ! {IO} = println(show(ap(" + cbRowLit + ")))\n",
		"2324_toplevel_unannotated_applier": "module m\nimport std/io (println)\nfunc ap(g: (int) -> int) -> int = g(41)\n" +
			"export func main() -> () ! {IO} = println(show(ap(" + cbRowLit + ")))\n",
		"2324_io_literal": cbRowMain(io, "  let ap = \\g. g(41);\n  println(show(ap(func(x: int) -> int ! {IO, e} { println(\"hi\"); x + 1 })))"),
		"2324_n23_with_hider_declared_io": "module m\n" + cbRowHide + "export func main() -> () ! {IO} {\n  let ap = \\g. g(41);\n" +
			"  println(show(ap(" + cbRowLit + ")));\n" + cbRowHideLit + "  println(show(callIt2(hide)))\n}\n",
		"2544_r1_option": "module m\nimport std/io (println)\nexport func main() -> () ! {IO} {\n" +
			"  let ap = \\o. match o { Some(g) => g(41), None => 0 };\n  println(show(ap(Some(" + cbRowLit + "))))\n}\n",
		"2544_r2_tuple": "module m\nimport std/io (println)\nexport func main() -> () ! {IO} {\n" +
			"  let ap = \\p. match p { (g, n) => g(n) };\n  println(show(ap((" + cbRowLit + ", 41))))\n}\n",
		// #2404: keeping local unannotated let-bound lambdas effect-polymorphic
		// resolves the list-wrapped ! {e} literal cleanly (effectful variants
		// remain rejected with Missing effects: IO).
		"2324_literal_in_list": cbRowMain(io, "  let ap = \\gs. match gs { [] => 0, g :: rest => g(41) };\n  println(show(ap(["+cbRowLit+"])))"),
		"2314_as_filed": `module m
type Lines = {lower:[float -> float],upper:[float -> float],empty:bool}
pure func noLines() -> Lines = {lower:[],upper:[],empty:false}
pure func withBand(acc:Lines,lo:float,c:float -> float) -> Lines = {acc|lower:acc.lower++[\v. lo-c(v)]}
pure func total(ln:Lines,v:float) -> float = match ln.lower { [] => 0.0, f::rest => f(v) }
pure func twice(rule:int -> float) -> float = rule(1)+rule(2)
export pure func run(x:float) -> float {
 let found=\v. v+x;
 let ln=withBand(noLines(),1.0,found);
 twice(\n. total(ln,1.0))
}
`,
		"2314_direct_call":    cbRowMain("float", "  let ln = withBand(noLines(), 1.0, \\v. v + 2.0);\n  total(ln, 1.0)"),
		"2314_nested_lambda":  cbRowMain("float", "  let ln = withBand(noLines(), 1.0, \\v. v + 2.0);\n  twice(\\n. twice(\\m. total(ln, 1.0)))"),
		"2314_second_applier": cbRowMain("float", "  let ln = withBand(noLines(), 1.0, \\v. v + 2.0);\n  let k = \\n. total(ln, 1.0);\n  twice(\\m. k(m))"),
		"2314_related_inline": cbRowMain("float", "  let ln = withBand({lower: [], upper: [], empty: false}, 1.0, \\v. v + 2.0);\n  total(ln, 1.0)"),
		"2314_io_closure":     cbRowMain("float ! {IO}", "  let ln = withBand(noLines(), 1.0, \\v. { println(\"io\"); v });\n  twice(\\n. total(ln, 1.0))"),
		"2314_poly_callback":  "module m\nimport std/io (println)\n" + cbRowLines + "func run[e](cb: float -> float ! {e}) -> float ! {e} {\n  let ln = withBand(noLines(), 1.0, cb);\n  twice(\\n. total(ln, 1.0))\n}\n",
	}
	for name, src := range cases {
		t.Run(name, func(t *testing.T) {
			if err := checkModuleSource(t, "m", src); err != nil {
				t.Fatalf("must check clean: %v\n%s", err, src)
			}
		})
	}
}

// Every fix the TC_CALLBACK_ROW_001 messages suggest, applied to the issues'
// repros, checks.
func TestCallbackRowSuggestedFixesCheck(t *testing.T) {
	lines := func(row string) string {
		return "type Lines = {lower: [float -> float" + row + "], upper: [float -> float" + row + "], empty: bool}\n" +
			"pure func noLines() -> Lines = {lower: [], upper: [], empty: false}\n"
	}
	cases := map[string]string{
		"closed_literal_row": "module m\nimport std/io (println)\nexport func main() -> () ! {IO} {\n  let ap = \\g. g(41);\n" +
			"  println(show(ap(func(x: int) -> int ! {} { x + 1 })))\n}\n",
		"literal_performs_IO": "module m\nimport std/io (println)\nexport func main() -> () ! {IO} {\n  let ap = \\g. g(41);\n" +
			"  println(show(ap(func(x: int) -> int ! {IO} { println(\"hi\"); x + 1 })))\n}\n",
		"unannotated_literal": "module m\nimport std/io (println)\nexport func main() -> () ! {IO} {\n  let ap = \\g. g(41);\n" +
			"  println(show(ap(func(x: int) -> int { x + 1 })))\n}\n",
		"closed_rows_in_the_type": "module m\n" + lines(" ! {}") +
			"pure func withBand(acc: Lines, lo: float, c: float -> float) -> Lines = {acc | lower: acc.lower ++ [\\v. lo - c(v)]}\n" +
			"pure func total(ln: Lines, v: float) -> float = match ln.lower { [] => 0.0, f :: rest => f(v) }\n" +
			"pure func twice(rule: int -> float) -> float = rule(1) + rule(2)\n" +
			"export pure func run(x: float) -> float {\n  let found = \\v. v + x;\n  let ln = withBand(noLines(), 1.0, found);\n  twice(\\n. total(ln, 1.0))\n}\n",
		"IO_rows_in_the_type": "module m\nimport std/io (println)\n" + lines(" ! {IO}") +
			"func withBand(acc: Lines, lo: float, c: float -> float) -> Lines = {acc | lower: acc.lower ++ [\\v. lo - c(v)]}\n" +
			"func total(ln: Lines, v: float) -> float ! {IO} = match ln.lower { [] => 0.0, f :: rest => f(v) }\n" +
			"func twice(rule: int -> float ! {IO}) -> float ! {IO} = rule(1) + rule(2)\n" +
			"export func run(x: float) -> float ! {IO} {\n  let found = \\v. { println(\"io\"); v + x };\n  let ln = withBand(noLines(), 1.0, found);\n  twice(\\n. total(ln, 1.0))\n}\n",
	}
	for name, src := range cases {
		t.Run(name, func(t *testing.T) {
			if err := checkModuleSource(t, "m", src); err != nil {
				t.Fatalf("a fix the diagnostic suggests does not check: %v\n%s", err, src)
			}
		})
	}
}
