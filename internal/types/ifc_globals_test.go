package types_test

import (
	"strings"
	"testing"

	"github.com/sunholo-data/ailang/internal/types"
)

// Every program has the same leak: a <secret> value reaches a parameter that
// forbids it. What differs is where it is kept on the way.
func TestIFCTopLevelValues_Leaks(t *testing.T) {
	const head = `module m
func token() -> string<secret> ! {} = "CANARY"
func sink(x: string{not secret}) -> string ! {} = x
func forward(x: string) -> string ! {} = sink(x)
`
	for name, body := range map[string]string{
		"value":                  "let h = token()\nfunc f() -> string ! {} = sink(h)",
		"annotated":              "let h: string<secret> = token()\nfunc f() -> string ! {} = sink(h)",
		"only the annotation":    "let h: string<secret> = \"x\"\nfunc f() -> string ! {} = sink(h)",
		"through two values":     "let g = token()\nlet h = g ++ \"!\"\nfunc f() -> string ! {} = sink(h)",
		"inside a list":          "let h = [token()]\nfunc f() -> string ! {} = match h { [x] => sink(x), _ => \"\" }",
		"through a function":     "let h = token()\nfunc get() -> string ! {} = h\nfunc f() -> string ! {} = sink(get())",
		"function first":         "func f() -> string ! {} = sink(get())\nfunc get() -> string ! {} = h\nlet h = mk()\nfunc mk() -> string ! {} = token()",
		"inferred sink":          "let h = token()\nfunc f() -> string ! {} = forward(h)",
		"sink in a value":        "let h = sink(token())",
		"sink is a value":        "let s = sink\nfunc f() -> string ! {} = s(token())",
		"sink in a lambda":       "let s = \\x. forward(x)\nfunc f() -> string ! {} = s(token())",
		"source is a value":      "let get = \\u. token()\nfunc f() -> string ! {} = sink(get(0))",
		"letrec":                 "letrec h = token()\nfunc f() -> string ! {} = sink(h)",
		"used in a lambda":       "let h = token()\nfunc f() -> string ! {} = { let g = \\u. h; sink(g(0)) }",
		"pattern let":            "func f() -> string ! {} = { let (h, n) = (token(), 1); sink(h) }",
		"pattern let in":         "func f() -> string ! {} = let (h, n) = (token(), 1) in sink(h)",
		"pattern let, record":    "func f() -> string ! {} = { let {a: h} = {a: token()}; sink(h) }",
		"value, function, value": "let g = get()\nfunc get() -> string ! {} = h\nlet h = token()\nfunc f() -> string ! {} = sink(g)",
		"annotated pattern let":  "func f() -> string ! {} = { let (h, n): (string<secret>, int) = (\"x\", 1); sink(h) }",
		"declared return":        "let h = token()\nfunc f() -> string<public> ! {} = h",
	} {
		errs := types.CheckModuleIFC(parseIFC(t, head+body+"\n"))
		if len(errs) == 0 || !strings.Contains(errs[0].Error(), "secret") {
			t.Errorf("%s: %v", name, errs)
		}
	}
}

func TestIFCTopLevelValues_Allowed(t *testing.T) {
	const head = `module m
func token() -> string<secret> ! {} = "CANARY"
func sink(x: string{not secret}) -> string ! {} = x
let hidden = token()
let plain = "ok"
`
	for name, body := range map[string]string{
		"another value":       "func f() -> string ! {} = sink(plain)",
		"a parameter":         "func f(hidden: string) -> string ! {} = sink(hidden)",
		"a lambda parameter":  "func f() -> string ! {} = { let g = \\hidden. sink(hidden); g(plain) }",
		"a local value":       "func f() -> string ! {} = { let hidden = plain; sink(hidden) }",
		"a pattern":           "func f() -> string ! {} = match [plain] { [hidden] => sink(hidden), _ => plain }",
		"labelled on the way": "func f() -> string<secret> ! {} = hidden",
		"pattern let":         "func f() -> string ! {} = { let (a, b) = (plain, 1); sink(a) }",
		"recursive values":    "let even = \\k. if k == 0 then true else odd(k - 1)\nlet odd = \\k. if k == 0 then false else even(k - 1)\nfunc f() -> bool ! {} = even(4)",
		"values that call":    "letrec go = \\k. if k == 0 then plain else go(k - 1)\nfunc f() -> string ! {} = sink(go(3))",
	} {
		if errs := types.CheckModuleIFC(parseIFC(t, head+body+"\n")); len(errs) != 0 {
			t.Errorf("%s: %v", name, errs)
		}
	}
}

// A module that writes no label in any function still has the flows of its
// top-level values and pattern lets.
func TestIFCTopLevelValues_NoLabelInFunctions(t *testing.T) {
	const head = `module m
import std/secret (secret)
func f() -> string ! {Secret} = wrap(secret("K"))
`
	for name, body := range map[string]string{
		"label in a value":       "let s = func(x: string{not secret}) -> string { x }\nfunc wrap(y: string) -> string ! {} = s(y)",
		"label in a type":        "let s: string{not secret} -> string = \\x. x\nfunc wrap(y: string) -> string ! {} = s(y)",
		"label in a pattern let": "func wrap(y: string) -> string ! {} = { let (s, n) = (func(x: string{not secret}) -> string { x }, 1); s(y) }",
	} {
		if errs := types.CheckModuleIFC(parseIFC(t, head+body+"\n")); len(errs) == 0 {
			t.Errorf("%s: accepted", name)
		}
	}
}

func TestIFCTopLevelValues_TraceSites(t *testing.T) {
	const src = `module m
import std/secret (secret)
let g = get()
func get() -> string ! {} = h
let h = secret("K")
func show1(x: string) -> string ! {} = x
func f() -> string ! {} = show1(g)
`
	errs, sites := types.CheckModuleIFCWithTraceSites(parseIFC(t, src))
	if len(errs) != 0 {
		t.Fatal(errs)
	}
	lines := map[int]string{}
	for pos, label := range sites {
		lines[pos.Line] = label
	}
	for _, line := range []int{3, 5, 7} {
		if lines[line] != "secret" {
			t.Errorf("line %d: label %q, want secret (%v)", line, lines[line], lines)
		}
	}
}

// What an importer learns about a function covers the top-level values it reads.
func TestIFCTopLevelValues_ExportSummary(t *testing.T) {
	const src = `module m
import std/secret (secret)
export func outer() -> string ! {} = g
let g = get()
func get() -> string ! {} = h
let h = secret("K")
export func plain() -> string ! {} = p
let p = "ok"
`
	sums, err := types.AnalyzeModuleIFC(parseIFC(t, src), nil)
	if err != nil {
		t.Fatal(err)
	}
	if got := sums["outer"].Intrinsic.Decode(); !types.LabelEqual(got, types.LabelConst("secret")) {
		t.Errorf("outer: %v, want secret", got)
	}
	if got := sums["plain"].Intrinsic.Decode(); !types.LabelEqual(got, types.LabelBottom()) {
		t.Errorf("plain: %v, want no label", got)
	}
}
