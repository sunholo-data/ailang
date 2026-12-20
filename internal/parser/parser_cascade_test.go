package parser

import (
	"fmt"
	"strings"
	"testing"

	"github.com/sunholo-data/ailang/internal/ast"
	"github.com/sunholo-data/ailang/internal/lexer"
)

// TestParseErrorCascade_LargeFileSingleBadToken ensures a single bad token inside
// a large file does not produce a 100+ error cascade and preserves the real first error.
func TestParseErrorCascade_LargeFileSingleBadToken(t *testing.T) {
	var b strings.Builder
	b.WriteString("module cascade_repro\n\n")
	b.WriteString("func broken(x: int) -> int {\n")
	b.WriteString("  let a = @bad\n")
	for i := 0; i < 150; i++ {
		fmt.Fprintf(&b, "  let v%d = x + %d\n", i, i)
	}
	b.WriteString("}\n\n")
	b.WriteString("export func ok(y: int) -> int = y + 1\n")

	p := New(lexer.New(b.String(), "cascade_repro.ail"))
	_ = p.ParseFile()
	errs := p.Errors()

	if len(errs) == 0 {
		t.Fatal("expected parse error for @bad token")
	}
	if len(errs) > DefaultMaxErrors+1 {
		t.Fatalf("expected at most %d errors (bounded cascade), got %d:\n%v",
			DefaultMaxErrors+1, len(errs), errs)
	}
	pe, ok := errs[0].(*ParserError)
	if !ok {
		t.Fatalf("expected first error to be *ParserError, got %T: %v", errs[0], errs[0])
	}
	if pe.Pos.Line != 4 {
		t.Errorf("expected first error on line 4 (where @bad appears), got line %d: %v", pe.Pos.Line, pe)
	}
}

// TestParseErrorCascade_ManyDistinctErrorsCapped verifies that when many distinct
// parse errors occur across declarations, Errors() caps real errors at DefaultMaxErrors
// and appends a single concise suppression summary line.
func TestParseErrorCascade_ManyDistinctErrorsCapped(t *testing.T) {
	var b strings.Builder
	b.WriteString("module many_errs\n")
	for i := 0; i < 30; i++ {
		fmt.Fprintf(&b, "func f%d(x: int) -> int = @\n", i)
	}

	p := New(lexer.New(b.String(), "many_errs.ail"))
	_ = p.ParseFile()
	errs := p.Errors()

	if len(errs) != DefaultMaxErrors+1 {
		t.Fatalf("expected %d errors (%d real + 1 summary), got %d: %v",
			DefaultMaxErrors+1, DefaultMaxErrors, len(errs), errs)
	}
	summary := errs[len(errs)-1].Error()
	if !strings.Contains(summary, "more parse error(s) suppressed") {
		t.Errorf("expected suppression summary line, got %q", summary)
	}
	// First error must remain a structured ParserError pointing at line 2.
	pe, ok := errs[0].(*ParserError)
	if !ok || pe.Pos.Line != 2 {
		t.Errorf("expected first error to be *ParserError at line 2, got %T: %v", errs[0], errs[0])
	}
	// Calling Errors() again must be idempotent.
	errs2 := p.Errors()
	if len(errs2) != len(errs) || errs2[len(errs2)-1].Error() != summary {
		t.Errorf("Errors() not idempotent: first=%d second=%d", len(errs), len(errs2))
	}
}

// TestParseErrorCascade_SmallMultiErrorPreserved verifies that small files with
// 2–5 distinct errors across different declarations still report all of them
// without any suppression message.
func TestParseErrorCascade_SmallMultiErrorPreserved(t *testing.T) {
	input := `module small_multi
func a() -> int = @
func b() -> int = #
func c() -> int = $
`
	p := New(lexer.New(input, "small_multi.ail"))
	_ = p.ParseFile()
	errs := p.Errors()

	if len(errs) != 3 {
		t.Fatalf("expected all 3 distinct errors to be reported, got %d: %v", len(errs), errs)
	}
	for _, e := range errs {
		if strings.Contains(e.Error(), "suppressed") {
			t.Errorf("unexpected suppression summary in small multi-error file: %v", e)
		}
	}
}

// TestCompactErrors_DedupSamePosition keeps only the first error at an identical
// File:Line:Column while preserving distinct columns on the same line.
func TestCompactErrors_DedupSamePosition(t *testing.T) {
	e1 := NewParserError("E1", ast.Pos{File: "a.ail", Line: 3, Column: 5}, lexer.Token{}, "first at 3:5", nil, "")
	e2 := NewParserError("E2", ast.Pos{File: "a.ail", Line: 3, Column: 5}, lexer.Token{}, "duplicate at 3:5", nil, "")
	e3 := NewParserError("E3", ast.Pos{File: "a.ail", Line: 3, Column: 12}, lexer.Token{}, "distinct col at 3:12", nil, "")
	raw := []error{e1, e2, e3}

	got := compactErrors(raw, DefaultMaxErrors)
	if len(got) != 2 {
		t.Fatalf("expected 2 errors after same-pos dedup, got %d: %v", len(got), got)
	}
	if got[0].Error() != e1.Error() {
		t.Errorf("expected first error %q to be kept, got %q", e1, got[0])
	}
	if got[1].Error() != e3.Error() {
		t.Errorf("expected distinct-col error %q to be kept, got %q", e3, got[1])
	}
}
