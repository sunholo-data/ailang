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
// — which re-parses, so the test still runs — and bodyHygieneError refuses the
// body only when a local binder could capture that call
// (TestNestedChecks_UnreadableHoleUnderLocalShow).
func TestPrintAILANGSource_UnreadableHoleUsesCallForm(t *testing.T) {
	for _, src := range []string{
		`"x${show("a${concat_String(r, "\x7d")}b")}y"`,
		`"x${show("a${concat_String(r, "\x22")}b")}y"`,
	} {
		printed := PrintAILANGSource(parseTestBodyExpr(t, src))
		if strings.Contains(printed, "<printer-error") || !strings.HasPrefix(printed, "concat_String(") {
			t.Fatalf("want the call form, got %s", printed)
		}
		again := PrintAILANGSource(parseTestBodyExpr(t, printed))
		if strings.Contains(again, "<printer-error") {
			t.Fatalf("the call form does not re-print: %s", again)
		}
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
