package parser

import (
	"fmt"
	"strings"
	"testing"

	"github.com/sunholo-data/ailang/internal/ast"
	"github.com/sunholo-data/ailang/internal/lexer"
)

// #2794: a non-pattern token inside a match-arm pattern (or tuple/list/constructor
// sub-pattern) used to return nil silently from parseBasePattern, causing parsing
// to succeed and elaboration to fail with "pattern elaboration not implemented for <nil>".
func TestInvalidTokenInPatternReportsParseError(t *testing.T) {
	cases := []struct {
		name      string
		body      string
		wantSub   string
		wantCount int
	}{
		{
			name:      "tuple element plus",
			body:      "match (1, 2) { (a, +) => a }",
			wantSub:   "expected a pattern",
			wantCount: 1,
		},
		{
			name:      "match arm plus",
			body:      "match 1 { + => 1 }",
			wantSub:   "expected a pattern",
			wantCount: 1,
		},
		{
			name:      "list element plus",
			body:      "match [1, 2] { [a, +] => a }",
			wantSub:   "expected a pattern",
			wantCount: 1,
		},
		{
			name:      "constructor arg plus",
			body:      "match Some(1) { Some(+) => 1 }",
			wantSub:   "expected a pattern",
			wantCount: 1,
		},
		{
			name:      "unexpected closing paren in arm",
			body:      "match 1 { ) => 1 }",
			wantSub:   "expected a pattern",
			wantCount: 1,
		},
		{
			name:      "trailing comma in constructor",
			body:      "match Some(1) { Some(a, ) => a }",
			wantSub:   "expected a pattern",
			wantCount: 1,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			src := fmt.Sprintf("module m\nexport func f() -> int {\n  %s\n}\n", tc.body)
			p := New(lexer.New(src, "m.ail"))
			prog := p.Parse()
			errs := p.Errors()
			if len(errs) != tc.wantCount {
				t.Fatalf("want %d parse error(s), got %d: %v", tc.wantCount, len(errs), errs)
			}
			pe, ok := errs[0].(*ParserError)
			if !ok {
				t.Fatalf("want *ParserError, got %T: %v", errs[0], errs[0])
			}
			if pe.Code != "PAR_UNEXPECTED_TOKEN" {
				t.Errorf("want code PAR_UNEXPECTED_TOKEN, got %q (%v)", pe.Code, pe)
			}
			if pe.Pos.Line != 3 {
				t.Errorf("want error on line 3, got line %d (%v)", pe.Pos.Line, pe)
			}
			if !strings.Contains(pe.Message, tc.wantSub) {
				t.Errorf("want message containing %q, got %q", tc.wantSub, pe.Message)
			}
			// Verify no nil pattern leaked into the parsed AST.
			assertNoNilPatterns(t, prog)
		})
	}
}

func assertNoNilPatterns(t *testing.T, prog *ast.Program) {
	t.Helper()
	if prog == nil || prog.File == nil {
		return
	}
	var walkPattern func(pat ast.Pattern)
	walkPattern = func(pat ast.Pattern) {
		if pat == nil {
			t.Fatal("AST contains a nil pattern")
		}
		switch p := pat.(type) {
		case *ast.TuplePattern:
			for _, el := range p.Elements {
				walkPattern(el)
			}
		case *ast.ListPattern:
			for _, el := range p.Elements {
				walkPattern(el)
			}
			if p.Rest != nil {
				walkPattern(p.Rest)
			}
		case *ast.ConstructorPattern:
			for _, el := range p.Patterns {
				walkPattern(el)
			}
		case *ast.RecordPattern:
			for _, f := range p.Fields {
				walkPattern(f.Pattern)
			}
		}
	}
	for _, fn := range prog.File.Funcs {
		if m, ok := fn.Body.(*ast.Match); ok {
			for _, c := range m.Cases {
				walkPattern(c.Pattern)
			}
		}
	}
}

func TestValidPatternsStillParse(t *testing.T) {
	cases := []struct {
		name string
		body string
	}{
		{"wildcard and ident", "match 1 { x => x, _ => 0 }"},
		{"tuple with trailing comma", "match (1, 2) { (a, b,) => a + b }"},
		{"list with rest", "match [1, 2] { [a, ...rest] => a, [] => 0 }"},
		{"cons pattern", "match [1, 2] { a :: rest => a, [] => 0 }"},
		{"constructor pattern", "match Some(1) { Some(x) => x, None => 0 }"},
		{"record pattern", "match {x: 1, y: 2} { {x, y: z} => x + z }"},
		{"literal patterns", "match 1 { 0 => 0, 1 => 1, _ => 2 }"},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			src := fmt.Sprintf("module m\nexport func f() -> int {\n  %s\n}\n", tc.body)
			p := New(lexer.New(src, "m.ail"))
			prog := p.Parse()
			if errs := p.Errors(); len(errs) > 0 {
				t.Fatalf("unexpected parse errors: %v", errs)
			}
			assertNoNilPatterns(t, prog)
		})
	}
}
