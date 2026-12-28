package testing

import (
	"strings"
	"testing"

	"github.com/sunholo-data/ailang/internal/ast"
	"github.com/sunholo-data/ailang/internal/lexer"
	"github.com/sunholo-data/ailang/internal/parser"
)

// parseTestBodyExpr parses `src` as the body of `export func f() -> T = <src>`
// and returns the expression.
func parseTestBodyExpr(t *testing.T, src string) ast.Expr {
	t.Helper()
	p := parser.New(lexer.New("module m\nexport func f() -> string = "+src+"\n", "hyg"))
	file := p.ParseFile()
	if errs := p.Errors(); len(errs) > 0 {
		t.Fatalf("parse %s: %v", src, errs[0])
	}
	body := file.Funcs[0].Body
	// The parser wraps a function body in a one-expression block.
	if b, ok := body.(*ast.Block); ok && len(b.Exprs) == 1 {
		return b.Exprs[0]
	}
	return body
}

// TestPrintAILANGSource_InterpolationRoundTrips: every interpolation shape
// prints back as an interpolation and re-parses to the same marked show().
func TestPrintAILANGSource_InterpolationRoundTrips(t *testing.T) {
	for _, src := range []string{
		`"${x}"`, `"a${x}b"`, `"${x}${y}"`, `"c: ${show("a${r}")}"`,
		`"${match o { Some(n) => "n=${n}", None => "-" }}"`, `"\${lit} ${x}"`,
	} {
		t.Run(src, func(t *testing.T) {
			printed := PrintAILANGSource(parseTestBodyExpr(t, src))
			if strings.Contains(printed, "show(") && !strings.Contains(src, "show(") {
				t.Fatalf("a synthesized show() was printed as a call: %s", printed)
			}
			again := PrintAILANGSource(parseTestBodyExpr(t, printed))
			if again != printed {
				t.Fatalf("not a fixed point:\n%s\n%s", printed, again)
			}
		})
	}
}

// TestPrintAILANGSource_UnreadableHoleUsesCallForm: a brace or quote spelled
// as an escape in a string two holes deep prints as a bare character the hole
// scanner cannot read back. The printer falls back to the desugared call form
// — which re-parses, so the test still runs — wrapping each hole in show(...)
// (verified with a non-string hole, R14). bodyHygieneError refuses the body
// only when a local binder is in scope at the call
// (TestNestedChecks_UnreadableHoleUnderLocalShow).
func TestPrintAILANGSource_UnreadableHoleUsesCallForm(t *testing.T) {
	for _, src := range []string{
		// Non-string (bool) holes so dropping the show(...) wrapper would fail to type-check.
		`"x${("a${concat_String(r, "\x7d")}b" == "z")}y"`,
		`"x${("a${concat_String(r, "\x22")}b" == "z")}y"`,
		`"x${("a${concat_String(r, "\x7b")}b" == "z")}y"`,
	} {
		expr := parseTestBodyExpr(t, src)
		printed := PrintAILANGSource(expr)
		wantCall := "concat_String(concat_String(\"x\", show("
		if strings.Contains(printed, "<printer-error") || !strings.HasPrefix(printed, wantCall) {
			t.Fatalf("src %s: want call form starting with %q, got %s", src, wantCall, printed)
		}
		again := PrintAILANGSource(parseTestBodyExpr(t, printed))
		if strings.Contains(again, "<printer-error") {
			t.Fatalf("src %s: the call form does not re-print: %s", src, again)
		}
	}
}

// TestUnreadableInterpolationHole_MatchesPrintHole verifies that the AST-only
// predicate used by `ailang check` agrees with the test harness's
// PrintAILANGSource + lexer.InterpolationHoleRoundTrips predicate on both
// unreadable and safe interpolation shapes.
func TestUnreadableInterpolationHole_MatchesPrintHole(t *testing.T) {
	cases := []struct {
		src        string
		unreadable bool
	}{
		{`"x${show("a${concat_String(r, "\x7d")}b")}y"`, true},
		{`"x${show("a${concat_String(r, "\x22")}b")}y"`, true},
		{`"x${show("a${concat_String(r, "\x7b")}b")}y"`, true},
		{`"x${("a${concat_String(r, "\x7d")}b" == "z")}y"`, true},
		{`"x${(1, "a${concat_String(r, "\x7d")}b")}y"`, true},
		{`"x${show("a${r}b")}y"`, false},
		{`"x${"}"}y"`, false},
		{`"x${show("a${show("hi")}b")}y"`, false},
		{`"x${show("a${show(42)}b")}y"`, false},
		{`"x${show("a${concat_String(r, "q\n")}b")}y"`, false},
	}
	for _, tc := range cases {
		t.Run(tc.src, func(t *testing.T) {
			call := parseTestBodyExpr(t, tc.src).(*ast.FuncCall)
			parts, ok := ast.InterpolationParts(call)
			if !ok {
				t.Fatalf("expected interpolation parts for %s", tc.src)
			}
			var harnessBad, astBad bool
			for _, p := range parts {
				if _, isLit := p.(*ast.Literal); isLit {
					continue
				}
				if _, ok := printHole(p); !ok {
					harnessBad = true
				}
				if _, ok := ast.UnreadableInterpolationHole(p, nil); !ok {
					astBad = true
				}
			}
			if harnessBad != tc.unreadable {
				t.Fatalf("printHole unreadable=%v, want %v", harnessBad, tc.unreadable)
			}
			if astBad != tc.unreadable {
				t.Fatalf("ast.UnreadableInterpolationHole unreadable=%v, want %v", astBad, tc.unreadable)
			}
		})
	}
}

// TestPrintAILANGSource_EscapesDollar: a literal `${` in a string must print
// as `\${`, or the re-parse turns text into an interpolation hole.
func TestPrintAILANGSource_EscapesDollar(t *testing.T) {
	for src, want := range map[string]string{
		`"lit \${r}"`:      `"lit \${r}"`,
		`"a${x} \${r} b"`:  `"a${x} \${r} b"`,
		`"${"\${inner}"}"`: `"${"\${inner}"}"`,
	} {
		if got := PrintAILANGSource(parseTestBodyExpr(t, src)); got != want {
			t.Errorf("%s printed as %s, want %s", src, got, want)
		}
	}
}

// TestPrintAILANGSource_EscapesControlBytes: NUL and other control/non-graphic
// bytes must be emitted as \u{X} escapes rather than raw bytes in generated
// __namedtest_entry() source, and round-trip back to the original string.
func TestPrintAILANGSource_EscapesControlBytes(t *testing.T) {
	cases := []struct {
		name string
		raw  string
		want string
	}{
		{"nul", "\x00", `"\u{0}"`},
		{"nul_embedded", "a\x00b", `"a\u{0}b"`},
		{"c0_and_del", "\x01\x1b\x7f", `"\u{1}\u{1B}\u{7F}"`},
		{"c1_and_zwsp", "\u0085\u200b", `"\u{85}\u{200B}"`},
		{"keeps_common_escapes", "a\nb\tc\rd", `"a\nb\tc\rd"`},
		{"invalid_utf8", "x\xffy", `"x\xFFy"`},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := PrintAILANGSource(&ast.Literal{Kind: ast.StringLit, Value: tc.raw})
			if got != tc.want {
				t.Fatalf("got %q, want %q", got, tc.want)
			}
			if strings.ContainsRune(got, 0) {
				t.Fatalf("serialized source contains raw NUL byte: %q", got)
			}
			if tc.name != "invalid_utf8" {
				reparsed := parseTestBodyExpr(t, got)
				lit, ok := reparsed.(*ast.Literal)
				if !ok || lit.Kind != ast.StringLit || lit.Value != tc.raw {
					t.Fatalf("round-trip failed: got %#v, want %q", reparsed, tc.raw)
				}
			}
		})
	}
}
