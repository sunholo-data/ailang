package parser

import (
	"testing"

	"github.com/sunholo-data/ailang/internal/ast"
	"github.com/sunholo-data/ailang/internal/lexer"
)

func TestNewlineBlockDelimiterStarters(t *testing.T) {
	cases := []struct {
		name      string
		src       string
		wantExprs int
	}{
		{
			name: "block_ending_tuple_after_let",
			src: `module test
pure func pair(n: int) -> (int, int) {
  let a = n + 1
  let b = n * 2
  (a, b)
}`,
			wantExprs: 3,
		},
		{
			name: "block_ending_record_update_after_let",
			src: `module test
pure func bump(r: {a: int}) -> {a: int} {
  let x = 1
  {r | a: x}
}`,
			wantExprs: 2,
		},
		{
			name: "block_ending_record_literal_after_let",
			src: `module test
pure func mk(x: int) -> {a: int, b: int} {
  let y = x + 1
  {a: x, b: y}
}`,
			wantExprs: 2,
		},
		{
			name: "block_ending_list_after_let",
			src: `module test
pure func two(x: int) -> [int] {
  let y = x + 1
  [x, y]
}`,
			wantExprs: 2,
		},
		{
			name: "block_ending_array_after_let_newline",
			src: `module test
pure func pairArr(x: int) -> Array[int] {
  let a = x + 1
  let b = x * 2
  #[a, b]
}`,
			wantExprs: 3,
		},
		{
			name: "block_ending_array_after_let_semicolon",
			src: `module test
pure func pairArrSemi(x: int) -> Array[int] {
  let a = x + 1; let b = x * 2; #[a, b]
}`,
			wantExprs: 3,
		},
		{
			name: "equation_body_ending_array_after_let",
			src: `module test
pure func pairArrEq(x: int) -> Array[int] = let a = x + 1; let b = x * 2; #[a, b]`,
			wantExprs: 3,
		},
		{
			name: "block_ending_unit_after_call",
			src: `module test
func log(s: string) -> () ! {IO} {
  println(s)
  ()
}`,
			wantExprs: 2,
		},
		{
			name: "block_ending_parenthesized_expr",
			src: `module test
pure func calc(a: int) -> int {
  let b = a + 1
  (b + 2) * 3
}`,
			wantExprs: 2,
		},
		{
			name: "same_line_curried_call_still_works",
			src: `module test
pure func f(x: int) -> int {
  let add = \a. \b. a + b
  add(x)(1)
}`,
			wantExprs: 2,
		},
		{
			name: "multiline_operator_continuation_not_split",
			src: `module test
pure func f(x: int) -> int {
  let y = x +
    (1 + 2)
  y
}`,
			wantExprs: 2,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			p := New(lexer.New(tc.src, "test.ail"))
			prog := p.Parse()
			if len(p.Errors()) > 0 {
				t.Fatalf("unexpected parse errors: %v", p.Errors())
			}
			if prog == nil || prog.File == nil || len(prog.File.Funcs) != 1 {
				t.Fatalf("expected 1 func decl")
			}
			blk, ok := prog.File.Funcs[0].Body.(*ast.Block)
			if !ok {
				t.Fatalf("expected *ast.Block body, got %T", prog.File.Funcs[0].Body)
			}
			if len(blk.Exprs) != tc.wantExprs {
				t.Errorf("got %d block exprs, want %d", len(blk.Exprs), tc.wantExprs)
			}
		})
	}
}

func TestNewlineBlockPrefixStarters(t *testing.T) {
	cases := []struct {
		name      string
		src       string
		wantExprs int
	}{
		{
			name: "issue_3000_not_after_call_in_func_body",
			src: `module notbug
import std/io (println)
func f(b: bool) -> bool ! {IO} {
  println("x")
  not b
}`,
			wantExprs: 2,
		},
		{
			name: "not_after_let_in_func_body",
			src: `module test
pure func f(b: bool) -> bool {
  let x = b
  not x
}`,
			wantExprs: 2,
		},
		{
			name: "not_in_if_then_braced_block",
			src: `module test
func f(c: bool, b: bool) -> bool ! {IO} {
  if c then {
    println("x")
    not b
  } else {
    b
  }
}`,
			wantExprs: 1,
		},
		{
			name: "not_in_typed_funclit_body",
			src: `module test
pure func f() -> (bool) -> bool {
  func(b: bool) -> bool {
    let x = b
    not x
  }
}`,
			wantExprs: 1,
		},
		{
			name: "not_after_dangling_let_in_equation_body",
			src: `module test
pure func f(b: bool) -> bool =
  let x = b
  not x`,
			wantExprs: 2,
		},
		{
			name: "not_in_unbraced_if_then_and_else_bare_let",
			src: `module test
pure func f(c: bool, b: bool) -> bool {
  if c then
    let x = b
    not x
  else
    let y = b
    not y
}`,
			wantExprs: 1,
		},
		{
			name: "not_in_match_arm_bare_let",
			src: `module test
pure func f(m: Option[bool]) -> bool {
  match m {
    Some(b) =>
      let x = b
      not x,
    None => false
  }
}`,
			wantExprs: 1,
		},
		{
			name: "bang_not_after_call",
			src: `module test
func f(b: bool) -> bool ! {IO} {
  println("x")
  !b
}`,
			wantExprs: 2,
		},
		{
			name: "tilde_bitwise_not_after_let",
			src: `module test
pure func f(n: int) -> int {
  let x = n + 1
  ~x
}`,
			wantExprs: 2,
		},
		{
			name: "backslash_lambda_after_let",
			src: `module test
pure func makeAdder(k: int) -> int -> int {
  let step = k + 1
  \x. x + step
}`,
			wantExprs: 2,
		},
		{
			name: "char_literal_after_let",
			src: `module test
pure func f() -> char {
  let x = 1
  'a'
}`,
			wantExprs: 2,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			p := New(lexer.New(tc.src, "test.ail"))
			prog := p.Parse()
			if len(p.Errors()) > 0 {
				for _, err := range p.Errors() {
					t.Errorf("  parse error: %v", err)
				}
				t.Fatalf("unexpected %d parse error(s)", len(p.Errors()))
			}
			if prog == nil || prog.File == nil || len(prog.File.Funcs) != 1 {
				t.Fatalf("expected 1 func decl")
			}
			body := prog.File.Funcs[0].Body
			if tc.wantExprs == 1 {
				if blk, ok := body.(*ast.Block); ok && len(blk.Exprs) != 1 {
					t.Errorf("got %d block exprs, want 1", len(blk.Exprs))
				}
				return
			}
			blk, ok := body.(*ast.Block)
			if !ok {
				t.Fatalf("expected *ast.Block body, got %T", body)
			}
			if len(blk.Exprs) != tc.wantExprs {
				t.Errorf("got %d block exprs, want %d", len(blk.Exprs), tc.wantExprs)
			}
		})
	}
}

func TestNewlineBlockMinusStillContinuation(t *testing.T) {
	// `-` is both prefix and infix, so a newline before `-` must stay a binary
	// subtraction continuation, NOT split into two statements.
	src := `module test
pure func f(a: int, b: int) -> int {
  a
  - b
}`
	p := New(lexer.New(src, "test.ail"))
	prog := p.Parse()
	if len(p.Errors()) > 0 {
		for _, err := range p.Errors() {
			t.Errorf("  parse error: %v", err)
		}
		t.Fatalf("unexpected parse errors")
	}
	bin, ok := prog.File.Funcs[0].Body.(*ast.BinaryOp)
	if !ok || bin.Op != "-" {
		t.Fatalf("expected single BinaryOp(-), got %T (%v)", prog.File.Funcs[0].Body, prog.File.Funcs[0].Body)
	}
}

func TestSameLineNotInBlockGivesPAR020(t *testing.T) {
	cases := []string{
		"func f(b: bool) -> bool ! {IO} { println(\"x\") not b }",
		"func f() { g(func(b: bool) -> bool { println(\"x\") not b }) }",
	}
	for _, src := range cases {
		p := New(lexer.New(src, "test.ail"))
		p.Parse()
		if !errsHaveCode(p.Errors(), "PAR020") {
			t.Errorf("expected PAR020 for same-line missing separator before not in %q, got: %v", src, p.Errors())
		}
	}
}

func TestNewlineBlockBangLBraceNotPrefixStarter(t *testing.T) {
	// `! {IO}` is an effect-row token pair, not a unary negation expression.
	// A stray `! {IO}` on a new line inside a block must fail to parse rather
	// than silently returning a nil statement from parsePrefixExpression.
	src := `module test
func f() -> int {
  let x = 1
  ! {IO}
}`
	p := New(lexer.New(src, "test.ail"))
	p.Parse()
	if len(p.Errors()) == 0 {
		t.Fatal("expected parse error for stray `! {IO}` inside block")
	}
}
