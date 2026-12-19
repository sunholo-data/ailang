package repl

import (
	"strings"
	"testing"
)

// #2324, #2314 through the REPL/WASM module registry: the same verdicts as the
// CLI (internal/pipeline/effect_callback_row_test.go). Before #2542 the
// registry never passed the elaborator's written effect rows to the checker,
// so a literal's `! {e}` was inferred: the #2324 repro loaded (the CLI rejects
// it) and so did the PR #2536 review's n01, which runs an IO callback from a
// main declared pure. No std imports here (println is a builtin).
func TestRegistryCallbackRowVerdicts(t *testing.T) {
	lit := "func(x: int) -> int ! {e} { x + 1 }"
	hidePre := "func noisy(y: int) -> int ! {IO} { println(\"leak\"); y }\n" +
		"func applyBoth(p: ((int) -> int, (int) -> int), x: int) -> int = match p { (f, g) => f(g(x)) }\n" +
		"func callIt2(f: ((int) -> int ! {IO}, int) -> int) -> int = f(noisy, 1)\n"
	hide := "  let hide = func(g: (int) -> int ! {e}, x: int) -> int { applyBoth((\\y. y, g), x) };\n"
	lines := "type Lines = {lower: [float -> float], upper: [float -> float], empty: bool}\n" +
		"pure func noLines() -> Lines = {lower: [], upper: [], empty: false}\n" +
		"pure func withBand(acc: Lines, lo: float, c: float -> float) -> Lines = {acc | lower: acc.lower ++ [\\v. lo - c(v)]}\n" +
		"pure func total(ln: Lines, v: float) -> float = match ln.lower { [] => 0.0, f :: rest => f(v) }\n" +
		"pure func twice(rule: int -> float) -> float = rule(1) + rule(2)\n"

	// TC_CALLBACK_ROW_001: residual irreducible multi-tail conflict (#616).
	diagnosed := map[string]string{
		"m/fwdE": "module m/fwdE\nfunc applyBoth(p: ((int) -> int, (int) -> int), x: int) -> int = match p { (f, g) => f(g(x)) }\n" +
			"func fwdE[e1, e2](f: (int) -> int ! {e1}, g: (int) -> int ! {e2}, x: int) -> int ! {e1} = applyBoth((f, g), x)\n",
	}
	// Rejected (any user-facing error): the review's hiders.
	rejected := map[string]string{
		"h/h10": "module h/h10\n" + hidePre + "export func main() -> int {\n" + hide + "  callIt2(hide)\n}\n",
		"h/h14": "module h/h14\n" + hidePre + "func mkHide() -> ((int) -> int ! {IO}, int) -> int {\n" + hide + "  hide\n}\n" +
			"export func main() -> int = callIt2(mkHide())\n",
		"h/h17": "module h/h17\n" +
			"type Lines = {lower: [float -> float], upper: [float -> float], empty: bool}\n" +
			"func noisyF(v: float) -> float ! {IO} { println(\"leak\"); v }\n" +
			"func total(ln: Lines, v: float) -> float = match ln.lower { [] => 0.0, f :: rest => f(v) }\n" +
			"func callIt(f: (float -> float ! {IO}) -> float) -> float = f(noisyF)\n" +
			"export func main() -> float {\n  let hide = func(c: float -> float ! {e}) -> float { total({lower: [c], upper: [], empty: false}, 1.0) };\n  callIt(hide)\n}\n",
		"h/n18": "module h/n18\n" + hidePre + "export func main() -> int {\n  let ap = \\g. g(41);\n  let _u = ap(" + lit + ");\n" + hide + "  callIt2(hide)\n}\n",
		"h/n01": "module h/n01\n" + hidePre + "export func main() -> int {\n" +
			"  let hide = func(g: (int) -> int ! {e}, x: int) -> int {\n    let inner = func(y: int) -> int ! {e} { g(y) };\n" +
			"    applyBoth((\\y. y, inner), x)\n  };\n  callIt2(hide)\n}\n",
		// The let annotations travel with the effect rows (the CLI rejects this).
		"m/letann": "module m/letann\nexport func main() -> int {\n  let xs: [string] = [42];\n  0\n}\n",
		"lib/hider": "module lib/hider\nfunc applyBoth(p: ((int) -> int, (int) -> int), x: int) -> int = match p { (f, g) => f(g(x)) }\n" +
			"export func mkHide() -> ((int) -> int ! {IO}, int) -> int {\n" + hide + "  hide\n}\n",
	}
	// Accepted: #2324/#2314/#2544 now check clean under M-EFFECT-CALLBACK-TAIL-OWNERSHIP.
	accepted := map[string]string{
		"m/closed": "module m/closed\nexport func main() -> () ! {IO} {\n  let ap = \\g. g(41);\n" +
			"  println(show(ap(func(x: int) -> int ! {} { x + 1 })))\n}\n",
		"m/r2324": "module m/r2324\nexport func main() -> () ! {IO} {\n  let ap = \\g. g(41);\n  println(show(ap(" + lit + ")))\n}\n",
		"m/r2314": "module m/r2314\n" + lines + "export pure func run(x: float) -> float {\n  let found = \\v. v + x;\n" +
			"  let ln = withBand(noLines(), 1.0, found);\n  twice(\\n. total(ln, 1.0))\n}\n",
		"m/n23": "module m/n23\n" + hidePre + "export func main() -> () ! {IO} {\n  let ap = \\g. g(41);\n  println(show(ap(" + lit + ")));\n" +
			hide + "  println(show(callIt2(hide)))\n}\n",
		"m/r2": "module m/r2\nexport func main() -> () ! {IO} {\n  let ap = \\p. match p { (g, n) => g(n) };\n  println(show(ap((" + lit + ", 41))))\n}\n",
	}
	for name, code := range diagnosed {
		_, err := NewModuleRegistry().LoadModule(name, code)
		if err == nil || !strings.Contains(err.Error(), "TC_CALLBACK_ROW_001") {
			t.Errorf("%s: want TC_CALLBACK_ROW_001 as on the CLI, got: %v", name, err)
		}
	}
	for name, code := range rejected {
		_, err := NewModuleRegistry().LoadModule(name, code)
		if err == nil || strings.Contains(err.Error(), "internal invariant") {
			t.Errorf("%s: a module hiding a callback's effects must be rejected with a user-facing error, got: %v", name, err)
		}
	}
	for name, code := range accepted {
		if _, err := NewModuleRegistry().LoadModule(name, code); err != nil {
			t.Errorf("%s: %v", name, err)
		}
	}
}
