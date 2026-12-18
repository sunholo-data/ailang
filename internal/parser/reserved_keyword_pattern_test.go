package parser

import (
	"fmt"
	"testing"

	"github.com/sunholo-data/ailang/internal/lexer"
)

// #2751: a reserved keyword where a pattern binder is expected reported the
// generic PAR_LET_PATTERN ("only irrefutable tuple/record patterns..."), which
// sends the writer after the pattern's shape instead of the name. It must be
// PAR_RESERVED_KEYWORD, as it already is for parameters and plain `let`, and
// it must be the only diagnostic.
func TestReservedKeywordInPatternBinder(t *testing.T) {
	for _, c := range []struct{ name, body string }{
		{"let tuple", "let (a, exists, c) = (1, 2, 3); a"},
		{"let nested tuple", "let (a, (forall, c)) = (1, (2, 3)); a"},
		{"lambda tuple", "(\\(a, recv). a)((1, 2))"},
		{"match arm tuple", "match (1, 2) { (a, send) => a }"},
	} {
		t.Run(c.name, func(t *testing.T) {
			src := fmt.Sprintf("module probe\n\nexport func f() -> int {\n  %s\n}\n", c.body)
			p := New(lexer.New(src, "probe.ail"))
			p.ParseFile()
			errs := p.Errors()
			if len(errs) != 1 {
				t.Fatalf("want exactly one diagnostic, got %d: %v", len(errs), errs)
			}
			if pe, ok := errs[0].(*ParserError); !ok || pe.Code != "PAR_RESERVED_KEYWORD" || pe.Pos.Line != 4 {
				t.Fatalf("want PAR_RESERVED_KEYWORD on line 4, got %v", errs[0])
			}
		})
	}
}
