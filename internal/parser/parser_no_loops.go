package parser

import (
	"fmt"

	"github.com/sunholo-data/ailang/internal/ast"
	"github.com/sunholo-data/ailang/internal/lexer"
)

// PAR022: a statement or expression that starts like a `for` / `while` /
// `loop` / `do` loop. AILANG has no loops (docs/docs/reference/no-loops.md),
// but the four words are NOT keywords — they lex as IDENT, and programs may
// use them as variable, field and function names (`let for = 1`,
// `r.while`, `func while(n: int)`). So detection is shape-based: each rule
// below fires only on a token sequence that can never be a valid use of the
// word as a name, and only when the following token is on the SAME line (a
// newline is a statement separator, so `let x = for` + newline + `foo()` is
// two valid statements).
//
// Before this diagnostic, `for x in xs {` reported PAR020 ("missing ';'
// between block statements") on `x`, then PAR_NO_PREFIX_PARSE on `in` and on
// the closing brace — three errors, none of which said the construct does not
// exist.

const noLoopsDocURL = "https://ailang.sunholo.com/docs/reference/no-loops"

// curStartsForeignLoop reports whether the current IDENT begins a `for` or
// `while` loop in any expression position (called from parseIdentifier).
//
//   - `for x ...`            two adjacent identifiers are never an expression
//   - `for (x in xs)`        `x in` cannot appear in a call argument
//   - `for (const x of xs)`  `const x` / `int i`: adjacent identifiers again
//   - `while cond ...`       an identifier / literal / `!` / `not` directly
//     after the name is never an expression
//
// `while (cond) {` and `for(x)` are valid calls up to the `{`, so those are
// recognised after the call parses, in statement position only
// (blockStatementForeignLoop).
func (p *Parser) curStartsForeignLoop() bool {
	if !p.curTokenIs(lexer.IDENT) || p.peekToken.Line != p.curToken.Line {
		return false
	}
	switch p.curToken.Literal {
	case "for":
		if p.peekTokenIs(lexer.IDENT) {
			return true
		}
		return p.peekTokenIs(lexer.LPAREN) && p.peek2TokenIs(lexer.IDENT) &&
			(p.peek3TokenIs(lexer.IN) || p.peek3TokenIs(lexer.IDENT))
	case "while":
		switch p.peekToken.Type {
		case lexer.IDENT, lexer.INT, lexer.FLOAT, lexer.STRING, lexer.TRUE, lexer.FALSE, lexer.BANG, lexer.NOT:
			return true
		}
	}
	return false
}

// blockStatementLoopPrefix reports whether the current token begins a
// `loop {` (Rust) or `do {` (C do-while) statement. Restricted to statement
// position because `match loop { ... }` is a valid scrutinee elsewhere.
func (p *Parser) blockStatementLoopPrefix() bool {
	if !p.curTokenIs(lexer.IDENT) || !p.peekTokenIs(lexer.LBRACE) || p.peekToken.Line != p.curToken.Line {
		return false
	}
	return p.curToken.Literal == "loop" || p.curToken.Literal == "do"
}

// isLoopCallStatement reports whether a just-parsed block statement is
// `while(cond)` / `for(...)` immediately followed by a same-line `{` — the
// C-style `while (cond) {` header. A call followed by `{` is never a valid
// statement, so a function genuinely named `while` is unaffected.
func (p *Parser) isLoopCallStatement(expr ast.Expr) (string, ast.Pos, bool) {
	call, ok := expr.(*ast.FuncCall)
	if !ok || !p.peekTokenIs(lexer.LBRACE) || p.peekToken.Line != p.curToken.Line {
		return "", ast.Pos{}, false
	}
	id, ok := call.Func.(*ast.Identifier)
	if !ok || (id.Name != "while" && id.Name != "for") {
		return "", ast.Pos{}, false
	}
	return id.Name, id.Pos, true
}

// foreignLoopError records PAR022 for the loop keyword `word` at pos, then
// skips the rest of the loop (header and balanced `{ ... }` body) so no
// cascade follows. The cursor is left AT the last consumed token, per the
// parser convention.
func (p *Parser) foreignLoopError(word string, pos ast.Pos, tok lexer.Token) ast.Expr {
	p.errors = append(p.errors, NewSuggestionError("PAR022", pos, tok,
		noLoopsMessage(word), noLoopsSuggestions(word), noLoopsDocURL))
	p.skipLoopConstruct(word)
	return &ast.Error{Pos: pos, Msg: "loop construct"}
}

func noLoopsMessage(word string) string {
	if word == "do" {
		return "AILANG has no `do` block or do-while loop: a `{ }` block already runs its statements in order; repeat work with recursion or a std/list function"
	}
	return fmt.Sprintf("AILANG has no loops (found `%s` starting one): iterate with recursion or a std/list function such as map, foldl or forEachE", word)
}

func noLoopsSuggestions(word string) []string {
	s := []string{
		"An effect per element:  forEachE(\\x. println(show(x)), xs)   -- import std/list (forEachE)",
		"Transform / accumulate:  map(\\x. x * 2, xs)  ·  foldl(\\acc x. acc + x, 0, xs)   -- import std/list (map, foldl)",
		"Count from 0 to n-1:  range(0, n) gives the list to map or fold over   -- import std/list (range)",
	}
	if word != "for" {
		s = append(s, "A loop with state is a recursive func whose parameters are the state:",
			"    func go(i: int, n: int) -> () ! {IO} = if i >= n then () else { println(show(i)); go(i + 1, n) }")
	}
	return s
}

// skipLoopConstruct advances past a loop header and its `{ ... }` body. It
// stops early — without consuming it — at EOF or at a `}` that would close an
// enclosing block, so an unbraced (Python-style) loop cannot swallow the rest
// of the file: the header scan ends at the end of the keyword's line.
func (p *Parser) skipLoopConstruct(word string) {
	headerLine := p.curToken.Line
	depth := 0 // ( and [ nesting inside the header
	for !(depth == 0 && p.curTokenIs(lexer.LBRACE)) {
		next := p.peekToken
		if next.Type == lexer.EOF || (depth == 0 && next.Type == lexer.RBRACE) {
			return
		}
		// An Allman-style `{` on the next line still opens the body.
		if depth == 0 && next.Line != headerLine && next.Type != lexer.LBRACE {
			return
		}
		p.nextToken()
		switch p.curToken.Type {
		case lexer.LPAREN, lexer.LBRACKET:
			depth++
		case lexer.RPAREN, lexer.RBRACKET:
			if depth > 0 {
				depth--
			}
		case lexer.LBRACE:
			if depth > 0 { // a record literal inside a parenthesised header
				p.skipBalancedBraces()
			}
		}
	}
	p.skipBalancedBraces()
	// C do-while: `do { ... } while (cond)` — consume the trailing condition.
	if word == "do" && p.peekTokenIs(lexer.IDENT) && p.peekToken.Literal == "while" &&
		p.peekToken.Line == p.curToken.Line {
		p.nextToken()
		if p.peekTokenIs(lexer.LPAREN) {
			p.nextToken()
			for parens := 1; parens > 0 && !p.peekTokenIs(lexer.EOF); {
				p.nextToken()
				switch p.curToken.Type {
				case lexer.LPAREN:
					parens++
				case lexer.RPAREN:
					parens--
				}
			}
		}
	}
}

// skipBalancedBraces moves the cursor from a `{` to its matching `}` (or to
// the last token before EOF).
func (p *Parser) skipBalancedBraces() {
	for braces := 1; braces > 0 && !p.peekTokenIs(lexer.EOF); {
		p.nextToken()
		switch p.curToken.Type {
		case lexer.LBRACE:
			braces++
		case lexer.RBRACE:
			braces--
		}
	}
}
