package parser

// M-LET-CHAIN-EQUATION-BODY (design_docs/planned/v1_0_0/m-let-chain-equation-body.md, option A):
// a newline after a `let` with no `in` continues an `=` function body, exactly as `;` does (R1).

import (
	"strings"
	"testing"

	"github.com/google/go-cmp/cmp"
	"github.com/sunholo-data/ailang/internal/ast"
	"github.com/sunholo-data/ailang/internal/lexer"
)

// TST-LETCHAIN-01, -02: the newline form parses to the same AST as the `;` form.
func TestLetChain_NewlineMatchesSemicolon(t *testing.T) {
	cases := []struct{ name, nl, semi string }{
		{"two_lets", "func f(a: int, b: int) -> int =\n  let x = a + 1\n  let y = b * 2\n  x - y",
			"func f(a: int, b: int) -> int = let x = a + 1; let y = b * 2; x - y"},
		{"single_let", "func f(a: int) -> int =\n  let x = a + 1\n  x * 2",
			"func f(a: int) -> int = let x = a + 1; x * 2"},
		{"call_last", "func f(a: int) -> int =\n  let x = a\n  g(x, 1)",
			"func f(a: int) -> int = let x = a; g(x, 1)"},
		{"tuple_let", "func f(a: int, b: int) -> int =\n  let (x, y) = (a, b)\n  x - y",
			"func f(a: int, b: int) -> int = let (x, y) = (a, b); x - y"},
		{"letrec", "func f(a: int) -> int =\n  letrec g = \\n. if n == 0 then 0 else g(n - 1)\n  g(a)",
			"func f(a: int) -> int = letrec g = \\n. if n == 0 then 0 else g(n - 1); g(a)"},
		{"try_let", "func f(a: Result[int, string]) -> Result[int, string] =\n  let x = a?\n  Ok(x + 1)",
			"func f(a: Result[int, string]) -> Result[int, string] = let x = a?; Ok(x + 1)"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			nl := funcBody(t, parseOK(t, tc.nl))
			semi := funcBody(t, parseOK(t, tc.semi))
			if diff := cmp.Diff(semi, nl, ignorePos); diff != "" {
				t.Errorf("newline-form AST differs from ;-form (-semi +nl):\n%s", diff)
			}
		})
	}
}

// TST-LETCHAIN-03: Conflict Surface rows 1, 3, 6 and 7 are unchanged.
func TestLetChain_UnchangedPositions(t *testing.T) {
	cases := []struct {
		name  string
		src   string
		funcs int
	}{
		{"row1_next_decl_after_dangling", "func f() -> () =\n  let x = 1\nfunc g() -> int = 2", 2},
		{"row1_test_after_chain", "func f() -> int =\n  let x = 1\n  x\ntest \"t\" { assert(f() == 1) }", 1},
		{"row3_module_let_after_plain_body", "func f() -> int = 1\nlet k = 5", 1},
		{"row6_operator_continuation", "func f() -> int = 1\n  + 2", 1},
		{"row7_let_in_else_branch", "func f(a: int) -> int =\n  if a > 0 then a else let y = a\n  y", 1},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			f := parseOK(t, tc.src)
			if len(f.Funcs) != tc.funcs {
				t.Fatalf("got %d funcs, want %d", len(f.Funcs), tc.funcs)
			}
		})
	}
	// Row 3: `k` stays a module-level binding (not swallowed by f's body).
	f := parseOK(t, "func f() -> int = 1\nlet k = 5")
	if b, ok := f.Funcs[0].Body.(*ast.Block); ok && len(b.Exprs) != 1 {
		t.Fatalf("row 3: module let was pulled into f's body (%d exprs)", len(b.Exprs))
	}
	if len(f.Statements) != 1 {
		t.Fatalf("row 3: module-level let k missing (%d top-level statements)", len(f.Statements))
	}
}

// TST-LETCHAIN-04: a dangling let followed by a line that cannot continue the body
// (Conflict Surface row 5) reports PAR_LET_NEEDS_IN first.
func TestLetChain_CannotContinueReportsLetNeedsIn(t *testing.T) {
	p := New(lexer.New("func f(a: int) -> int =\n  let x = a + 1\n  func (y: int) -> int { y }", "test://unit"))
	p.Parse()
	errs := p.Errors()
	if len(errs) == 0 {
		t.Fatal("expected a parse error")
	}
	if first := errs[0].Error(); !strings.Contains(first, "PAR_LET_NEEDS_IN") {
		t.Fatalf("first error = %q, want PAR_LET_NEEDS_IN", first)
	}
}
