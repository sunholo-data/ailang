package format

import (
	"strings"
	"testing"

	"github.com/google/go-cmp/cmp"
	"github.com/sunholo-data/ailang/internal/ast"
	"github.com/sunholo-data/ailang/internal/lexer"
	"github.com/sunholo-data/ailang/internal/parser"
)

// fmtWithCommentsRoundTrip runs the CLI's formatting path (SourceWithComments)
// twice and asserts the two properties `ailang fmt` promises: the output
// re-parses to the same AST as the input, and formatting it again is a byte
// no-op. It returns the formatted source.
func fmtWithCommentsRoundTrip(t *testing.T, src string) string {
	t.Helper()
	parse := func(s string) *parserResult {
		p := parser.New(lexer.New(s, "interp_roundtrip_test"))
		prog := p.Parse()
		return &parserResult{prog: prog, errs: p.Errors()}
	}
	in := parse(src)
	if len(in.errs) > 0 {
		t.Fatalf("input does not parse: %v", in.errs[0])
	}
	out1, err := SourceWithComments(in.prog, []byte(src), Options{})
	if err != nil {
		t.Fatalf("format: %v\n--- input ---\n%s", err, src)
	}
	re := parse(string(out1))
	if len(re.errs) > 0 {
		t.Fatalf("output does not re-parse: %v\n--- output ---\n%s", re.errs[0], out1)
	}
	if d := cmp.Diff(in.prog.File, re.prog.File, ignorePosSpan); d != "" {
		t.Fatalf("round-trip changed the AST:\n%s\n--- output ---\n%s", d, out1)
	}
	out2, err := SourceWithComments(re.prog, out1, Options{})
	if err != nil {
		t.Fatalf("second format: %v\n--- output ---\n%s", err, out1)
	}
	if string(out1) != string(out2) {
		t.Fatalf("fmt is not idempotent:\n--- fmt(x) ---\n%s\n--- fmt(fmt(x)) ---\n%s", out1, out2)
	}
	return string(out1)
}

type parserResult struct {
	prog *ast.Program
	errs []error
}

// TestInterpolationShapesRoundTrip_2144 covers every shape from #2144. Each one
// checks and runs, and `ailang fmt` refused it with "round-trip verification
// failed (formatter defect); AST changed": the hole's synthesized show() carries
// ResolveAsBuiltin, `"${...}"` is its only source spelling, and the formatter
// printed it as a plain show() call whenever re-sugaring "gave up".
func TestInterpolationShapesRoundTrip_2144(t *testing.T) {
	cases := []struct {
		name string
		body string
		want string // a substring the output must contain ("" = round-trip only)
	}{
		// 1. nested interpolation
		{"nested interpolation in a call", `println("c: ${show("a${r}")}")`, `"c: ${show("a${r}")}"`},
		{"nested interpolation, hole first", `println("outer ${show("${x}/b")}")`, `"outer ${show("${x}/b")}"`},
		{"nested three deep", `println("a${show("b${show("c${x}")}")}")`, `"a${show("b${show("c${x}")}")}"`},
		// 2. a string that is entirely one ${...}
		{"lone hole", `println("${x}")`, `"${x}"`},
		{"lone hole with a string literal", `println("${"x"}")`, `"${"x"}"`},
		{"lone hole with a comparison", `println("${r == "x"}")`, `"${r == "x"}"`},
		{"lone hole with a call", `println("${join("", [r])}")`, `"${join("", [r])}"`},
		{"lone hole as a let value", `let s = "${x}"` + "\n  println(s)", `let s = "${x}"`},
		{"lone hole as an argument to a hand-written concat", `println(concat_String(r, "${x}"))`, `concat_String(r, "${x}")`},
		// 3. match inside an interpolation
		{"match in a hole", `println("v: ${match o { Some(n) => show(n), None => "none" }}")`, `"v: ${match o {`},
		{"match in a lone hole", `println("${match o { Some(n) => show(n), None => "none" }}")`, `println("${match o {`},
		{"interpolation inside a match arm inside a hole", `println("v: ${match o { Some(n) => "n=${show(n)}", None => "none" }}")`, `Some(n) => "n=${show(n)}"`},
		{"match in a lambda in a hole", `println("v: ${(\n. match n { Some(k) => show(k), None => "-" })(o)}")`, `"v: ${(\n. match n {`},
		// A block in a hole prints multi-line, which the old newline guard
		// refused (reported by a sibling fix agent; same root cause).
		{"block in a hole", `println(let r = 1 in "${show({ let r = 2; r })}${show(r)}")`, `"${show({`},
		// Text the old guard refused: `--` is not a comment inside a string.
		{"double dash in a nested string", `println("a${show("--")}")`, `"a${show("--")}"`},
		// Escapes survive in both text and nested strings.
		{"escaped quote in nested string", `println("a${show("q\"${x}")}")`, `"a${show("q\"${x}")}"`},
		{"escaped marker in text next to a hole", `println("\${lit} ${x}")`, `"\${lit} ${x}"`},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			src := "module m\nimport std/io (println)\nimport std/string (join)\n\nexport func main() -> () ! {IO} {\n  let r = \"abc\"\n  let x = 5\n  let o = Some(3)\n  " + tc.body + "\n}\n"
			out := fmtWithCommentsRoundTrip(t, src)
			if !strings.Contains(out, tc.want) {
				t.Errorf("want output to contain %s\ngot:\n%s", tc.want, out)
			}
			if strings.Contains(out, "show(x)") || strings.Contains(out, "show(r ==") {
				t.Errorf("a synthesized show() was printed as a call:\n%s", out)
			}
		})
	}
}

// TestUnspellableHoleIsAnErrorNotARespelling pins the fail-closed path. The
// source spells a `}` as the escape `\x7d` inside a string that sits in a hole
// of a string that is itself in a hole; the printer canonicalizes the escape to
// a literal `}`. The hole scanner ends that nested string at the innermost
// literal's opening quote, so the bare `}` would close the OUTER hole. The
// formatter must refuse rather than emit text that re-lexes to a different
// program.
func TestUnspellableHoleIsAnErrorNotARespelling(t *testing.T) {
	src := "module m\nexport func main() -> string {\n  \"${show(\"a${show(\"\\x7d\")}\")}\"\n}\n"
	p := parser.New(lexer.New(src, "interp_roundtrip_test"))
	prog := p.Parse()
	if errs := p.Errors(); len(errs) > 0 {
		t.Fatalf("the escaped source spelling must parse: %v", errs[0])
	}
	_, err := Source(prog, Options{})
	if err == nil || !strings.Contains(err.Error(), "interpolation hole") {
		t.Fatalf("want an interpolation-hole formatter error, got %v", err)
	}
}

// TestInterpolationHoleRoundTripsMatchesTheScanner is the control for the lexer
// predicate the formatter relies on: it must accept what the hole scanner reads
// back and reject what it does not.
func TestInterpolationHoleRoundTripsMatchesTheScanner(t *testing.T) {
	accept := []string{`x`, `show("a${r}")`, `f("a${"q"}")`, `match o {` + "\n  Some(n) => n,\n  None => 0\n}", `{ x: 1 }.x`, `f("}")`, `f("a\"b")`}
	reject := []string{`f("a${g("}")}")`, `f("a${g("{")}")`, `x }`, `{`, `"unterminated`,
		// The lexer normalizes its input (NFC, BOM strip): such text is read
		// back as something other than what was written.
		"f(\"e" + string(rune(0x301)) + "\")", string(rune(0xFEFF)) + "x"}
	for _, s := range accept {
		if !lexer.InterpolationHoleRoundTrips(s) {
			t.Errorf("rejected %q, which the hole scanner reads back", s)
		}
	}
	for _, s := range reject {
		if lexer.InterpolationHoleRoundTrips(s) {
			t.Errorf("accepted %q, which the hole scanner does not read back", s)
		}
	}
}
