package parser

import (
	"fmt"

	"github.com/sunholo-data/ailang/internal/ast"
	"github.com/sunholo-data/ailang/internal/lexer"
)

// PAR023 (#539): wrong-dialect keywords that lex as ordinary IDENT tokens:
//
//   - `case <expr> { ... }` / `switch <expr> { ... }` -> use `match <expr> { ... }`
//   - `return <expr>` -> AILANG returns the last expression in a block directly
//   - top-level `data <Name>` / `enum <Name>` / `struct <Name>` -> use `type <Name> = ...`
//
// Because none of these words are reserved keywords, programs may still use
// them as variable, field, parameter, and function names (`let data = 1`,
// `let case = 2`, `r.data`, `func case(...)`, `data(1)`). Each check therefore
// fires only on a token sequence that is already invalid syntax and on the same
// line as the word, and then skips the rest of the construct so no cascade
// follows.

const dialectSyntaxDocURL = "https://ailang.sunholo.com/docs/reference/language-syntax"

// curStartsDialectSwitch reports whether the current IDENT begins a wrong-
// dialect `case <expr> { ... }` or `switch <expr> { ... }` expression.
func (p *Parser) curStartsDialectSwitch() bool {
	if !p.curTokenIs(lexer.IDENT) || p.peekToken.Line != p.curToken.Line {
		return false
	}
	if p.curToken.Literal != "case" && p.curToken.Literal != "switch" {
		return false
	}
	return p.peekStartsDialectOperand()
}

// curStartsDialectReturn reports whether the current IDENT begins a wrong-
// dialect `return <expr>` expression.
func (p *Parser) curStartsDialectReturn() bool {
	if !p.curTokenIs(lexer.IDENT) || p.peekToken.Line != p.curToken.Line {
		return false
	}
	if p.curToken.Literal != "return" {
		return false
	}
	return p.peekStartsDialectOperand()
}

// peekStartsDialectOperand reports tokens that can never follow a bare
// identifier on the same line in AILANG (which has no juxtaposition call
// syntax), excluding operators, delimiters, `(`, `[`, `{`, and `UNIT`.
func (p *Parser) peekStartsDialectOperand() bool {
	switch p.peekToken.Type {
	case lexer.IDENT, lexer.INT, lexer.FLOAT, lexer.STRING, lexer.STRING_PART,
		lexer.TRUE, lexer.FALSE, lexer.CHAR, lexer.BANG, lexer.NOT:
		return true
	}
	return false
}

// blockStatementDialectReturn reports `return { ... }` in statement position,
// where a bare identifier followed on the same line by `{` is never valid.
func (p *Parser) blockStatementDialectReturn() bool {
	return p.curTokenIs(lexer.IDENT) &&
		p.curToken.Literal == "return" &&
		p.peekTokenIs(lexer.LBRACE) &&
		p.peekToken.Line == p.curToken.Line
}

// isDialectSwitchCallStatement reports whether a just-parsed block statement is
// `case(expr)` or `switch(expr)` immediately followed by a same-line `{`.
// Plain calls without a trailing `{` remain valid.
func (p *Parser) isDialectSwitchCallStatement(expr ast.Expr) (string, ast.Pos, bool) {
	call, ok := expr.(*ast.FuncCall)
	if !ok || !p.peekTokenIs(lexer.LBRACE) || p.peekToken.Line != p.curToken.Line {
		return "", ast.Pos{}, false
	}
	id, ok := call.Func.(*ast.Identifier)
	if !ok || (id.Name != "case" && id.Name != "switch") {
		return "", ast.Pos{}, false
	}
	return id.Name, id.Pos, true
}

// curStartsDialectTypeDecl reports a top-level `data <Name>`, `enum <Name>`, or
// `struct <Name>` declaration where `<Name>` is an uppercase type identifier on
// the same line.
func (p *Parser) curStartsDialectTypeDecl() bool {
	if !p.curTokenIs(lexer.IDENT) || p.peekToken.Line != p.curToken.Line {
		return false
	}
	switch p.curToken.Literal {
	case "data", "enum", "struct":
	default:
		return false
	}
	return p.peekTokenIs(lexer.IDENT) &&
		len(p.peekToken.Literal) > 0 &&
		p.peekToken.Literal[0] >= 'A' && p.peekToken.Literal[0] <= 'Z'
}

func (p *Parser) dialectSwitchError(word string, pos ast.Pos, tok lexer.Token) ast.Expr {
	p.errors = append(p.errors, NewSuggestionError(
		"PAR023",
		pos,
		tok,
		fmt.Sprintf("AILANG uses `match` instead of `%s`", word),
		[]string{
			"Replace with:  match <expr> { Pattern1 => result1, Pattern2 => result2 }",
			"Example:       match c { Red => \"red\", Green => \"green\", Blue => \"blue\" }",
		},
		dialectSyntaxDocURL,
	))
	p.skipLoopConstruct(word)
	return &ast.Error{Pos: pos, Msg: "wrong-dialect switch/case"}
}

func (p *Parser) dialectReturnError(pos ast.Pos, tok lexer.Token) ast.Expr {
	p.errors = append(p.errors, NewSuggestionError(
		"PAR023",
		pos,
		tok,
		"AILANG has no `return` keyword; functions and blocks return their last expression",
		[]string{
			"Remove `return` and leave the value as the last expression in the block:",
			"    let y = x + 1",
			"    y",
			"For early branches, use `if cond then e1 else e2` or `match`.",
		},
		dialectSyntaxDocURL,
	))
	p.skipDialectReturn()
	return &ast.Error{Pos: pos, Msg: "wrong-dialect return"}
}

func (p *Parser) dialectTypeDeclError(word, typeName string, pos ast.Pos, tok lexer.Token) ast.Node {
	var example string
	switch word {
	case "struct":
		example = fmt.Sprintf("type %s = { field: Type }", typeName)
	default:
		example = fmt.Sprintf("type %s = Variant1 | Variant2", typeName)
	}
	p.errors = append(p.errors, NewSuggestionError(
		"PAR023",
		pos,
		tok,
		fmt.Sprintf("AILANG uses `type` instead of `%s` to declare types", word),
		[]string{
			fmt.Sprintf("Replace `%s %s` with:  %s", word, typeName, example),
		},
		dialectSyntaxDocURL,
	))
	p.skipDialectTypeDecl()
	return &ast.Error{Pos: pos, Msg: "wrong-dialect type declaration"}
}

// skipDialectReturn advances past the expression following `return` without
// consuming an enclosing delimiter or statement separator.
func (p *Parser) skipDialectReturn() {
	startLine := p.curToken.Line
	depth := 0
	for {
		next := p.peekToken
		if next.Type == lexer.EOF {
			return
		}
		if depth == 0 && (next.Type == lexer.RBRACE || next.Type == lexer.SEMICOLON ||
			next.Type == lexer.ELSE || next.Type == lexer.COMMA ||
			next.Type == lexer.RPAREN || next.Type == lexer.RBRACKET) {
			return
		}
		if depth == 0 && next.Line != startLine {
			return
		}
		p.nextToken()
		switch p.curToken.Type {
		case lexer.LPAREN, lexer.LBRACKET, lexer.LBRACE:
			depth++
		case lexer.RPAREN, lexer.RBRACKET, lexer.RBRACE:
			if depth > 0 {
				depth--
			}
		}
	}
}

// skipDialectTypeDecl advances past a wrong-dialect `data`/`enum`/`struct`
// declaration so its body does not cascade into follow-on parse errors.
func (p *Parser) skipDialectTypeDecl() {
	startLine := p.curToken.Line
	depth := 0
	for {
		next := p.peekToken
		if next.Type == lexer.EOF {
			return
		}
		if depth == 0 && next.Line != startLine {
			if next.Type != lexer.PIPE && next.Type != lexer.ASSIGN && next.Type != lexer.LBRACE {
				return
			}
			startLine = next.Line
		}
		p.nextToken()
		switch p.curToken.Type {
		case lexer.LPAREN, lexer.LBRACKET, lexer.LBRACE:
			depth++
		case lexer.RPAREN, lexer.RBRACKET, lexer.RBRACE:
			if depth > 0 {
				depth--
				if depth == 0 && p.curTokenIs(lexer.RBRACE) {
					return
				}
			}
		}
	}
}
