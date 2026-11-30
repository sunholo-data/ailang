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

// TestPrintAILANGSource_UnreadableHoleIsLoud: a brace spelled as an escape in a
// string two holes deep prints as a bare brace the hole scanner cannot read
// back; the printer says so instead of falling back to the capturable call.
func TestPrintAILANGSource_UnreadableHoleIsLoud(t *testing.T) {
	printed := PrintAILANGSource(parseTestBodyExpr(t, `"${show("a${show("\x7d")}")}"`))
	if !strings.Contains(printed, "<printer-error: interpolation hole") {
		t.Fatalf("want a printer error, got %s", printed)
	}
}
