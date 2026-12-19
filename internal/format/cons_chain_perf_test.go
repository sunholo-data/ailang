package format

import (
	"strings"
	"testing"
	"time"

	"github.com/sunholo-data/ailang/internal/ast"
	"github.com/sunholo-data/ailang/internal/lexer"
	"github.com/sunholo-data/ailang/internal/parser"
)

// TestConsChain_LinearTimeAndIdempotent verifies that formatting, round-trip
// AST comparison (ASTEqualIgnoringPos), and re-formatting a 48-term
// right-associated `::` chain completes well under 500ms and is idempotent.
// Regression test for #2594.
func TestConsChain_LinearTimeAndIdempotent(t *testing.T) {
	parts := make([]string, 49)
	for i := 0; i < 48; i++ {
		parts[i] = "x"
	}
	parts[48] = "xs"
	chain := strings.Join(parts, " :: ")
	src := "module cons\n\npure func f(x: float, xs: [float]) -> [float] = " + chain + "\n"

	start := time.Now()
	p1 := parser.New(lexer.New(src, "cons.ail"))
	prog1 := p1.Parse()
	if errs := p1.Errors(); len(errs) > 0 {
		t.Fatalf("parse failed: %v", errs[0])
	}
	out1, err := SourceWithComments(prog1, []byte(src), Options{})
	if err != nil {
		t.Fatalf("SourceWithComments failed: %v", err)
	}
	p2 := parser.New(lexer.New(string(out1), "cons.ail"))
	prog2 := p2.Parse()
	if errs := p2.Errors(); len(errs) > 0 {
		t.Fatalf("re-parse failed: %v", errs[0])
	}
	if !ASTEqualIgnoringPos(prog1.File, prog2.File) {
		t.Fatalf("round-trip AST mismatch")
	}
	elapsed := time.Since(start)
	t.Logf("48-term cons chain parse+fmt+reparse+equal: %v", elapsed)
	if elapsed > 500*time.Millisecond {
		t.Fatalf("took %v on 48-term cons chain, want < 500ms", elapsed)
	}

	// Formatted output should contain the full cons chain (not ::() prefix calls).
	if strings.Contains(string(out1), "::(") {
		t.Fatalf("unexpected prefix cons call in output: %s", out1)
	}
	if !strings.Contains(string(out1), chain) {
		t.Fatalf("expected cons chain preserved in output:\n%s", out1)
	}

	// Idempotency.
	out2, err := SourceWithComments(prog2, out1, Options{})
	if err != nil {
		t.Fatalf("second SourceWithComments failed: %v", err)
	}
	if string(out1) != string(out2) {
		t.Fatalf("not idempotent:\nfirst:  %q\nsecond: %q", out1, out2)
	}
}

func TestConsChain_ShortOutputUnchanged(t *testing.T) {
	src := "module cons\n\npure func f(x: float, xs: [float]) -> [float] = x :: x :: xs\n"
	out := fmtWithComments(t, src)
	if out != src {
		t.Fatalf("short cons chain output changed:\n got: %q\nwant: %q", out, src)
	}
}

func TestASTEqualIgnoringPos(t *testing.T) {
	a := &ast.FuncCall{
		Func: &ast.Identifier{Name: "::", Pos: ast.Pos{Line: 1, Column: 1}},
		Args: []ast.Expr{
			&ast.Identifier{Name: "x", Pos: ast.Pos{Line: 1, Column: 1}},
			&ast.Identifier{Name: "xs", Pos: ast.Pos{Line: 1, Column: 5}},
		},
		Pos: ast.Pos{Line: 1, Column: 3},
	}
	b := &ast.FuncCall{
		Func: &ast.Identifier{Name: "::", Pos: ast.Pos{Line: 9, Column: 2}},
		Args: []ast.Expr{
			&ast.Identifier{Name: "x", Pos: ast.Pos{Line: 9, Column: 2}},
			&ast.Identifier{Name: "xs", Pos: ast.Pos{Line: 9, Column: 9}},
		},
		Pos: ast.Pos{Line: 9, Column: 5},
	}
	if !ASTEqualIgnoringPos(a, b) {
		t.Fatalf("expected equal ignoring Pos")
	}

	// Different identifier name.
	c := &ast.FuncCall{
		Func: a.Func,
		Args: []ast.Expr{
			&ast.Identifier{Name: "y"},
			&ast.Identifier{Name: "xs"},
		},
	}
	if ASTEqualIgnoringPos(a, c) {
		t.Fatalf("expected mismatch on different arg identifier")
	}

	// Different slice length.
	d := &ast.FuncCall{Func: a.Func, Args: []ast.Expr{a.Args[0]}}
	if ASTEqualIgnoringPos(a, d) {
		t.Fatalf("expected mismatch on different Args length")
	}

	// Nil vs empty slice.
	if ASTEqualIgnoringPos([]int(nil), []int{}) {
		t.Fatalf("expected mismatch between nil and empty slice")
	}

	// Equal spans ignored.
	s1 := struct {
		Name string
		Span ast.Span
	}{Name: "ok", Span: ast.Span{Start: ast.Pos{Line: 1}, End: ast.Pos{Line: 2}}}
	s2 := struct {
		Name string
		Span ast.Span
	}{Name: "ok", Span: ast.Span{Start: ast.Pos{Line: 5}, End: ast.Pos{Line: 6}}}
	if !ASTEqualIgnoringPos(s1, s2) {
		t.Fatalf("expected equal ignoring Span")
	}
}
