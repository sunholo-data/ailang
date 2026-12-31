package parser

import (
	"strings"
	"testing"

	"github.com/sunholo-data/ailang/internal/lexer"
)

// TestInvariantContractPositionReportsReserved pins #2298: `invariant` is a
// reserved keyword that is never parsed into a contract. Using it in contract
// position must emit exactly one PAR_INVARIANT_RESERVED diagnostic positioned
// at the keyword, telling the writer to use requires/ensures, and recover so
// the function body still parses without cascade errors.
func TestInvariantContractPositionReportsReserved(t *testing.T) {
	src := `module r3
export func k(x: int) -> int ! {}
invariant { x >= 0 }
{
  x
}
`
	p := New(lexer.New(src, "r3.ail"))
	file := p.ParseFile()
	errs := p.Errors()
	if len(errs) != 1 {
		t.Fatalf("want exactly 1 diagnostic, got %d: %v", len(errs), errs)
	}
	pe, ok := errs[0].(*ParserError)
	if !ok {
		t.Fatalf("want *ParserError, got %T: %v", errs[0], errs[0])
	}
	if pe.Code != "PAR_INVARIANT_RESERVED" {
		t.Errorf("code = %q, want PAR_INVARIANT_RESERVED", pe.Code)
	}
	if pe.Pos.Line != 3 || pe.Pos.Column != 1 {
		t.Errorf("pos = %d:%d, want 3:1", pe.Pos.Line, pe.Pos.Column)
	}
	msg := strings.ToLower(pe.Message)
	if !strings.Contains(msg, "reserved") || !strings.Contains(msg, "not implemented") {
		t.Errorf("message %q must state reserved and not implemented", pe.Message)
	}
	fix := strings.ToLower(pe.Fix)
	if !strings.Contains(fix, "requires") || !strings.Contains(fix, "ensures") {
		t.Errorf("fix %q must point to requires/ensures", pe.Fix)
	}
	if file == nil || len(file.Funcs) != 1 || file.Funcs[0] == nil || file.Funcs[0].Body == nil {
		t.Fatalf("function body should still parse cleanly after invariant recovery")
	}
}

func TestInvariantContractRepeatedAndInterleavedBlocks(t *testing.T) {
	src := `module r3_multi
export func k(x: int) -> int ! {}
requires { x >= 0 }
invariant { x < 100 }
invariant { x > -1 }
ensures { result == x }
{
  x
}
`
	p := New(lexer.New(src, "r3_multi.ail"))
	file := p.ParseFile()
	errs := p.Errors()
	if len(errs) != 2 {
		t.Fatalf("want exactly 2 PAR_INVARIANT_RESERVED diagnostics, got %d: %v", len(errs), errs)
	}
	for i, err := range errs {
		pe, ok := err.(*ParserError)
		if !ok || pe.Code != "PAR_INVARIANT_RESERVED" {
			t.Errorf("err[%d] = %v, want PAR_INVARIANT_RESERVED", i, err)
		}
	}
	if file == nil || len(file.Funcs) != 1 || file.Funcs[0] == nil || len(file.Funcs[0].Properties) != 2 {
		t.Fatalf("requires and ensures clauses should both be preserved alongside invariant recovery")
	}
}

func TestInvariantWithoutBraceDoesNotPanic(t *testing.T) {
	src := `module r3_malformed
export func k(x: int) -> int ! {}
invariant = x
`
	p := New(lexer.New(src, "r3_malformed.ail"))
	_ = p.ParseFile()
	errs := p.Errors()
	if len(errs) == 0 {
		t.Fatal("expected PAR_INVARIANT_RESERVED error")
	}
	pe, ok := errs[0].(*ParserError)
	if !ok || pe.Code != "PAR_INVARIANT_RESERVED" {
		t.Fatalf("first err = %v, want PAR_INVARIANT_RESERVED", errs[0])
	}
}

func TestInvariantAsNameStillReservedWithTailoredSuggestion(t *testing.T) {
	src := `module r3_name
export func main() -> int ! {} {
  let invariant = 5;
  invariant
}
`
	p := New(lexer.New(src, "r3_name.ail"))
	_ = p.ParseFile()
	errs := p.Errors()
	if len(errs) == 0 {
		t.Fatal("expected PAR_RESERVED_KEYWORD error")
	}
	pe, ok := errs[0].(*ParserError)
	if !ok || pe.Code != "PAR_RESERVED_KEYWORD" {
		t.Fatalf("first err = %v, want PAR_RESERVED_KEYWORD", errs[0])
	}
	joined := strings.ToLower(strings.Join(pe.Suggestions, " "))
	if !strings.Contains(joined, "not implemented") || !strings.Contains(joined, "requires") || !strings.Contains(joined, "ensures") {
		t.Errorf("suggestions %q should mention not implemented and requires/ensures", joined)
	}
}

func TestInvariantAsRecordFieldStillParses(t *testing.T) {
	src := `module r3_field
export type T = { invariant: int, y: int }
export func main() -> int ! {} =
  let r : T = { invariant: 1, y: 2 } in
  r.invariant + r.y
`
	p := New(lexer.New(src, "r3_field.ail"))
	_ = p.ParseFile()
	if errs := p.Errors(); len(errs) != 0 {
		t.Fatalf("record-field uses of invariant must still parse cleanly, got: %v", errs)
	}
}
