package parser

import (
	"testing"

	"github.com/sunholo-data/ailang/internal/ast"
	"github.com/sunholo-data/ailang/internal/lexer"
)

// TestRecordUpdateExpressionBases verifies that record update syntax
// `{base | field: val}` accepts arbitrary expressions as `base`, including
// parenthesized expressions `{(f(x)) | b: 0}`, calls `{f(x) | b: 0}`, and
// nested record literals `{{a: 1, b: 2} | b: 0}`, in both expression and
// block-or-expression positions.
func TestRecordUpdateExpressionBases(t *testing.T) {
	tests := []struct {
		name string
		code string
	}{
		{
			name: "parenthesized call base in =-body",
			code: `module record_update_call_base
type R = {a: int, b: int}
pure func bump(r: R) -> R = {r | a: r.a + 1}
pure func f(r: R) -> R = {(bump(r)) | b: 0}
`,
		},
		{
			name: "unparenthesized call base in =-body",
			code: `module record_update_call_base
type R = {a: int, b: int}
pure func bump(r: R) -> R = {r | a: r.a + 1}
pure func f(r: R) -> R = {bump(r) | b: 0}
`,
		},
		{
			name: "record literal base in =-body",
			code: `module record_update_lit_base
type R = {a: int, b: int}
pure func f() -> R = {{a: 1, b: 2} | b: 0}
`,
		},
		{
			name: "parenthesized call base in if-branch block position",
			code: `module record_update_if_branch
type R = {a: int, b: int}
pure func bump(r: R) -> R = {r | a: r.a + 1}
pure func f(flag: bool, r: R) -> R = if flag then {(bump(r)) | b: 0} else {bump(r) | a: 0}
`,
		},
		{
			name: "parenthesized call base in match arm block position",
			code: `module record_update_match_arm
type R = {a: int, b: int}
pure func bump(r: R) -> R = {r | a: r.a + 1}
pure func f(x: int, r: R) -> R = match x {
  0 => {(bump(r)) | b: 0},
  _ => {bump(r) | a: 0}
}
`,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			l := lexer.New(tt.code, "test.ail")
			p := New(l)
			prog := p.Parse()
			if len(p.Errors()) > 0 {
				t.Fatalf("unexpected parse errors: %v", p.Errors())
			}
			if prog == nil || prog.File == nil || len(prog.File.Funcs) == 0 {
				t.Fatalf("expected parsed functions, got %+v", prog)
			}
			lastFn := prog.File.Funcs[len(prog.File.Funcs)-1]
			if lastFn.Body == nil {
				t.Fatalf("expected non-nil body on %s", lastFn.Name)
			}
			// For =-body tests, verify the body is a *ast.RecordUpdate (unwrapping single-expr Block).
			if tt.name == "parenthesized call base in =-body" ||
				tt.name == "unparenthesized call base in =-body" ||
				tt.name == "record literal base in =-body" {
				body := lastFn.Body
				if blk, ok := body.(*ast.Block); ok && len(blk.Exprs) == 1 {
					body = blk.Exprs[0]
				}
				if _, ok := body.(*ast.RecordUpdate); !ok {
					t.Fatalf("expected *ast.RecordUpdate body, got %T", body)
				}
			}
		})
	}
}
