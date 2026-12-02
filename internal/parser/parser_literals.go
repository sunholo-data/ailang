package parser

import (
	"fmt"
	"math"
	"strconv"

	"github.com/sunholo-data/ailang/internal/ast"
	"github.com/sunholo-data/ailang/internal/lexer"
)

// Prefix parse functions for literals and identifiers

func (p *Parser) parseIdentifier() ast.Expr {
	pos := p.curPos()
	// M-AI-PREFERRED-LANGUAGE M3: `_?` parses as an anonymous typed hole.
	if p.curToken.Literal == "_" && p.peekTokenIs(lexer.QUESTION) {
		p.nextToken() // consume '?'
		return &ast.Hole{Pos: pos}
	}
	// PAR022: `for x in xs {` / `while cond {` — AILANG has no loops, and the
	// words are ordinary identifiers, so only never-valid shapes match.
	if p.curStartsForeignLoop() {
		return p.foreignLoopError(p.curToken.Literal, pos, p.curToken)
	}
	return &ast.Identifier{
		Name: p.curToken.Literal,
		Pos:  pos,
	}
}

// parseHoleExpression parses `?name` (named typed hole) or bare `?` (anonymous typed hole).
func (p *Parser) parseHoleExpression() ast.Expr {
	pos := p.curPos()
	if p.peekTokenIs(lexer.IDENT) {
		p.nextToken()
		return &ast.Hole{
			Name: p.curToken.Literal,
			Pos:  pos,
		}
	}
	return &ast.Hole{Pos: pos}
}

// parseIntLiteralValue converts an integer-literal token to int64. Hex (0x),
// binary (0b), and octal (0o) prefixes use Go's base-0 auto-detection; everything
// else stays base 10 so leading-zero decimals are NOT reinterpreted as octal.
//
// Base-prefixed literals are 64-bit PATTERNS (#1481): a value in
// [2^63, 2^64-1] wraps to its two's-complement int64, exactly Go's
// int64(uint64(x)), so reference hash constants such as 0x9e3779b97f4a7c15
// are writable verbatim. Decimal literals stay signed and still fail above
// MaxInt64 — reading 18446744073709551615 as -1 would be a trap.
func parseIntLiteralValue(s string) (int64, error) {
	if isBasePrefixedInt(s) {
		u, err := strconv.ParseUint(s, 0, 64)
		if err != nil {
			return 0, err
		}
		return int64(u), nil
	}
	return strconv.ParseInt(s, 10, 64)
}

func isBasePrefixedInt(s string) bool {
	if len(s) < 2 || s[0] != '0' {
		return false
	}
	switch s[1] {
	case 'x', 'X', 'b', 'B', 'o', 'O':
		return true
	}
	return false
}

// intLiteralError builds the PAR021 diagnostic for an integer literal that
// does not fit in 64 bits (#1481). For a decimal that overflows int64 but
// fits in 64 bits, it names both writable forms of the same bit pattern.
func intLiteralError(tok lexer.Token, pos ast.Pos) *ParserError {
	lit := tok.Literal
	var msg string
	var suggestions []string
	if isBasePrefixedInt(lit) {
		msg = fmt.Sprintf("could not parse %q as integer: it does not fit in 64 bits", lit)
		suggestions = []string{
			"`int` is a 64-bit two's-complement integer; a hex/binary/octal literal is read as a 64-bit pattern.",
			"The largest writable pattern is 0xFFFFFFFFFFFFFFFF (which is -1).",
		}
	} else {
		msg = fmt.Sprintf("could not parse %q as integer: decimal literals must be between -9223372036854775808 and 9223372036854775807", lit)
		suggestions = []string{"`int` is a 64-bit two's-complement integer; decimal literals are signed."}
		if u, err := strconv.ParseUint(lit, 10, 64); err == nil {
			if v := int64(u); v == math.MinInt64 {
				// `-9223372036854775808` is unary minus on an out-of-range
				// literal, so it does not parse either; don't suggest it.
				suggestions = append(suggestions, fmt.Sprintf(
					"For the 64-bit pattern, write the hex form 0x%X (the minimum int).", u))
			} else {
				suggestions = append(suggestions, fmt.Sprintf(
					"For the 64-bit pattern, write the hex form 0x%X or the signed decimal %d.", u, v))
			}
		}
	}
	return NewSuggestionError("PAR021", pos, tok, msg, suggestions,
		"https://ailang.sunholo.com/docs/reference/language-syntax")
}

// floatLiteralError is PAR021's float sibling (used in pattern position,
// where an overflowing float used to become a silent +Inf pattern).
func floatLiteralError(tok lexer.Token, pos ast.Pos) *ParserError {
	return NewSuggestionError("PAR021", pos, tok,
		fmt.Sprintf("could not parse %q as float: it is outside the float64 range", tok.Literal),
		[]string{"`float` is IEEE 754 binary64; the largest finite value is about 1.7976931348623157e308."},
		"https://ailang.sunholo.com/docs/reference/language-syntax")
}

func (p *Parser) parseIntegerLiteral() ast.Expr {
	value, err := parseIntLiteralValue(p.curToken.Literal)
	if err != nil {
		p.errors = append(p.errors, intLiteralError(p.curToken, p.curPos()))
		return nil
	}

	return &ast.Literal{
		Kind:  ast.IntLit,
		Value: value,
		Pos:   p.curPos(),
	}
}

func (p *Parser) parseFloatLiteral() ast.Expr {
	value, err := strconv.ParseFloat(p.curToken.Literal, 64)
	if err != nil {
		p.errors = append(p.errors, fmt.Errorf("could not parse %q as float", p.curToken.Literal))
		return nil
	}

	return &ast.Literal{
		Kind:  ast.FloatLit,
		Value: value,
		Pos:   p.curPos(),
	}
}

func (p *Parser) parseStringLiteral() ast.Expr {
	return &ast.Literal{
		Kind:  ast.StringLit,
		Value: p.curToken.Literal,
		Pos:   p.curPos(),
	}
}

// parseInterpolatedString desugars an interpolated string literal
// (a token sequence STRING_PART, INTERP_START, expr, INTERP_END, STRING_PART, ...)
// into a chain of `concat_String` calls with each interpolated expression wrapped
// in `show(...)`. Empty STRING_PART segments at the head or tail are elided so
// `"${x}"` desugars to `show(x)` instead of `concat_String(concat_String("", show(x)), "")`.
//
// M2_PARSER_TYPECHECK_INTERP: Phase 1 of M-CONCAT-DISAMBIG. Evaluator and
// codegen see only existing nodes (FuncCall, Literal), so no runtime changes are required.
func (p *Parser) parseInterpolatedString() ast.Expr {
	startPos := p.curPos()

	// Collect the ordered segments: alternating string literal parts and
	// interpolated expressions (wrapped in show()).
	parts := []ast.Expr{}

	// Current token is the first STRING_PART.
	if lit := p.curToken.Literal; lit != "" {
		parts = append(parts, &ast.Literal{
			Kind:  ast.StringLit,
			Value: lit,
			Pos:   p.curPos(),
		})
	}

	for p.peekTokenIs(lexer.INTERP_START) {
		p.nextToken()           // consume STRING_PART → INTERP_START
		interpPos := p.curPos() // position of the `${` marker
		p.nextToken()           // move past INTERP_START to start of expression

		expr := p.parseExpression(LOWEST)
		if expr == nil {
			return nil
		}

		// Wrap in show(expr).
		//
		// NOTE: this happens at PARSE time, before any type is known, so the
		// wrapper lands on every hole — including holes that are already
		// `string`, where `show` is the identity. There is NO elaboration-time
		// dispatch to a monomorphic show_Int/show_String: `show` is a single
		// polymorphic $builtin (internal/builtins/show.go), and show_Int and
		// friends exist only in the frozen interface table
		// (internal/iface/builtin_freeze.go). An earlier version of this comment
		// claimed otherwise and sent readers looking for a dispatch that does
		// not exist.
		//
		// The redundant wrapper is removed later, by type, in
		// internal/pipeline/show_normalize.go (M-SMT-INTERP-SHOW) — which is
		// what puts string-building functions back inside the Z3-decidable
		// fragment.
		//
		// The synthesized `show` identifier carries the `${` position, NOT the
		// inner expression's — otherwise it collides with the user's own
		// identifier (e.g. `${basicReplace()}` would put `show` and
		// `basicReplace` at the same line:col), which breaks LSP cursor→symbol
		// resolution and the position-fidelity probe.
		showCall := &ast.FuncCall{
			Func: &ast.Identifier{
				Name: "show",
				Pos:  interpPos,
				// HYGIENE: this identifier is synthesized, not written by the
				// user, so it must reach $builtin.show whatever the module
				// binds. Without the marker, the day module-local definitions
				// win over builtins, a user's own `show` captures every hole in
				// the program — silently, since `string -> string` type-checks.
				// See internal/elaborate/builtin_hygiene_test.go.
				ResolveAsBuiltin: true,
			},
			Args: []ast.Expr{expr},
			Pos:  interpPos,
		}
		parts = append(parts, showCall)

		if !p.expectPeek(lexer.INTERP_END) {
			return nil
		}
		if !p.expectPeek(lexer.STRING_PART) {
			return nil
		}
		if lit := p.curToken.Literal; lit != "" {
			parts = append(parts, &ast.Literal{
				Kind:  ast.StringLit,
				Value: lit,
				Pos:   p.curPos(),
			})
		}
	}

	// Fold into a left-associative chain of concat_String(a, b).
	// Invariant: parts has at least one element (a `${x}` alone still yields show(x)).
	if len(parts) == 0 {
		// Pathological case: both surrounding STRING_PARTs were empty and no
		// interpolation occurred — emit an empty string literal.
		return &ast.Literal{Kind: ast.StringLit, Value: "", Pos: startPos}
	}

	result := parts[0]
	for i := 1; i < len(parts); i++ {
		result = &ast.FuncCall{
			// HYGIENE, as for the `show` wrapper above: a binding the user
			// makes (`let concat_String = ...`, a top-level func, a REPL
			// `let`) must not capture the interpolation's join (#2409 review).
			Func: &ast.Identifier{Name: "concat_String", Pos: result.Position(), ResolveAsBuiltin: true},
			Args: []ast.Expr{result, parts[i]},
			Pos:  result.Position(),
		}
	}
	return result
}

func (p *Parser) parseCharLiteral() ast.Expr {
	return &ast.Literal{
		Kind:  ast.StringLit, // Treat chars as single-char strings for now
		Value: p.curToken.Literal,
		Pos:   p.curPos(),
	}
}

func (p *Parser) parseBooleanLiteral() ast.Expr {
	return &ast.Literal{
		Kind:  ast.BoolLit,
		Value: p.curTokenIs(lexer.TRUE),
		Pos:   p.curPos(),
	}
}

func (p *Parser) parseUnitLiteral() ast.Expr {
	return &ast.Literal{
		Kind:  ast.UnitLit,
		Value: nil,
		Pos:   p.curPos(),
	}
}

// parseGroupedExpression parses grouped expressions and tuples
// EBNF:
//
//	tuple_expr := "(" expr "," expr ("," expr)* ","? ")"
//	grouped    := "(" expr ")"
//
// Disambiguation: A comma is required to form a tuple. (e) is grouping, (e,) is a tuple.
func (p *Parser) parseGroupedExpression() ast.Expr {
	startPos := p.curPos()
	p.nextToken() // consume LPAREN

	// Handle empty tuple/unit: ()
	if p.curTokenIs(lexer.RPAREN) {
		return &ast.Literal{
			Kind:  ast.UnitLit,
			Value: nil,
			Pos:   startPos,
		}
	}

	// Parse first expression
	expr := p.parseExpression(LOWEST)

	// After parsing expression, we're at the last token of that expression
	// Need to advance to see what comes next
	if !p.peekTokenIs(lexer.COMMA) {
		// Just a grouped expression - no comma
		if !p.expectPeek(lexer.RPAREN) {
			p.reportExpected(lexer.RPAREN, "Add ')' to close grouped expression")
		}
		return expr
	}

	// It's a tuple - comma is required
	elements := []ast.Expr{expr}

	for p.peekTokenIs(lexer.COMMA) {
		p.nextToken() // move to COMMA
		p.nextToken() // move past COMMA to next element

		// Check for trailing comma
		if p.curTokenIs(lexer.RPAREN) {
			return &ast.Tuple{
				Elements: elements,
				Pos:      startPos,
			}
		}

		elem := p.parseExpression(LOWEST)
		elements = append(elements, elem)
	}

	// Expect closing paren
	if !p.expectPeek(lexer.RPAREN) {
		p.reportExpected(lexer.RPAREN, "Add ')' to close tuple")
	}

	return &ast.Tuple{
		Elements: elements,
		Pos:      startPos,
	}
}

func (p *Parser) parseListLiteral() ast.Expr {
	list := &ast.List{
		Pos: p.curPos(),
	}

	p.nextToken()

	for !p.curTokenIs(lexer.RBRACKET) && !p.curTokenIs(lexer.EOF) {
		list.Elements = append(list.Elements, p.parseExpression(LOWEST))

		if p.peekTokenIs(lexer.RBRACKET) {
			p.nextToken()
			break
		}

		if !p.expectPeek(lexer.COMMA) {
			break
		}
		p.nextToken()
	}

	if !p.curTokenIs(lexer.RBRACKET) {
		p.expectPeek(lexer.RBRACKET)
	}

	return list
}

// parseArrayLiteral parses array literals: #[1, 2, 3]
func (p *Parser) parseArrayLiteral() ast.Expr {
	arr := &ast.Array{
		Pos: p.curPos(),
	}

	// Current token is HASH, expect LBRACKET next for array literal #[...]
	if !p.peekTokenIs(lexer.LBRACKET) {
		p.errors = append(p.errors, NewSuggestionError(
			"PAR_HASH_COMMENT",
			p.curPos(),
			p.curToken,
			"'#' starts array literals '#[...]', not comments",
			[]string{
				"Use '--' (or '//') for line comments in AILANG",
				"For array literals, write '#[1, 2, 3]' with '[' immediately after '#'",
			},
			"https://ailang.sunholo.com/docs/reference/language-syntax",
		))
		return nil
	}
	p.nextToken() // move onto LBRACKET

	p.nextToken() // move past LBRACKET

	for !p.curTokenIs(lexer.RBRACKET) && !p.curTokenIs(lexer.EOF) {
		arr.Elements = append(arr.Elements, p.parseExpression(LOWEST))

		if p.peekTokenIs(lexer.RBRACKET) {
			p.nextToken()
			break
		}

		if !p.expectPeek(lexer.COMMA) {
			break
		}
		p.nextToken()
	}

	if !p.curTokenIs(lexer.RBRACKET) {
		p.expectPeek(lexer.RBRACKET)
	}

	return arr
}

func (p *Parser) parseRecordLiteral() ast.Expr {
	startPos := p.curPos()
	p.nextToken() // move past LBRACE

	// Empty block: {}
	if p.curTokenIs(lexer.RBRACE) {
		return &ast.Block{
			Exprs: []ast.Expr{},
			Pos:   startPos,
		}
	}

	// Detect {field = value} pattern (ML/Haskell/Python dict syntax)
	// and suggest using ':' instead of '='
	if p.curTokenIs(lexer.IDENT) && p.peekTokenIs(lexer.ASSIGN) {
		fieldName := p.curToken.Literal
		p.errors = append(p.errors, NewSuggestionError(
			"PAR016",
			p.curPos(),
			p.curToken,
			fmt.Sprintf("record field '%s' uses '=' but AILANG records use ':'", fieldName),
			[]string{
				fmt.Sprintf("Use: {%s: value} instead of {%s = value}", fieldName, fieldName),
				"AILANG record syntax: {field1: value1, field2: value2}",
			},
			"https://ailang.sunholo.com/docs/reference/language-syntax",
		))
		return nil
	}

	// Peek ahead to determine if this is a record literal, record update, or a block
	// Record literals: IDENT COLON ...
	// Record updates: IDENT PIPE ...
	// Blocks: anything else
	isRecordLiteral := (p.curIsFieldName() || p.curTokenIs(lexer.STRING)) && p.peekTokenIs(lexer.COLON)
	isRecordUpdate := p.curTokenIs(lexer.IDENT) && p.peekTokenIs(lexer.PIPE)

	if isRecordUpdate {
		// Record update: {base | field: value, ...}
		base := p.parseExpression(LOWEST)

		if !p.expectPeek(lexer.PIPE) {
			return nil
		}
		p.nextToken() // move past PIPE

		update := &ast.RecordUpdate{
			Base: base,
			Pos:  startPos,
		}

		// Parse updated fields
		for !p.curTokenIs(lexer.RBRACE) && !p.curTokenIs(lexer.EOF) {
			field := &ast.Field{
				Pos: p.curPos(),
			}

			if !p.curIsFieldName() {
				p.errors = append(p.errors, fmt.Errorf("expected field name in record update, got %s", p.curToken.Type))
				return nil
			}

			field.Name = p.curToken.Literal

			if !p.expectPeek(lexer.COLON) {
				return nil
			}
			p.nextToken()

			field.Value = p.parseExpression(LOWEST)
			update.Fields = append(update.Fields, field)

			if p.peekTokenIs(lexer.RBRACE) {
				p.nextToken()
				break
			}

			if !p.expectPeek(lexer.COMMA) {
				return nil
			}
			p.nextToken()
		}

		if !p.curTokenIs(lexer.RBRACE) {
			p.errors = append(p.errors, fmt.Errorf("expected } in record update, got %s", p.curToken.Type))
			return nil
		}

		return update
	} else if isRecordLiteral {
		// Regular record literal: {field: value, ...}
		record := &ast.Record{
			Pos: startPos,
		}

		for !p.curTokenIs(lexer.RBRACE) && !p.curTokenIs(lexer.EOF) {
			field := &ast.Field{
				Pos: p.curPos(),
			}

			if p.curIsFieldName() || p.curTokenIs(lexer.STRING) {
				field.Name = p.curToken.Literal
			} else {
				p.errors = append(p.errors, fmt.Errorf("expected field name (identifier or quoted string), got %s", p.curToken.Type))
				return nil
			}

			if !p.expectPeek(lexer.COLON) {
				return nil
			}
			p.nextToken()

			field.Value = p.parseExpression(LOWEST)
			record.Fields = append(record.Fields, field)

			if p.peekTokenIs(lexer.RBRACE) {
				p.nextToken()
				break
			}

			if !p.expectPeek(lexer.COMMA) {
				return nil
			}
			p.nextToken()
		}

		if !p.curTokenIs(lexer.RBRACE) {
			p.errors = append(p.errors, fmt.Errorf("expected }, got %s", p.curToken.Type))
			return nil
		}

		return record
	} else if p.curTokenIs(lexer.IDENT) {
		// Could still be a record update with a more complex base expression
		// Like {foo.bar | x: 1} or {f() | x: 1}
		// Try to parse as expression and check for PIPE
		startExpr := p.parseExpression(LOWEST)

		if p.peekTokenIs(lexer.PIPE) {
			// This is a record update with complex base
			p.nextToken() // move to PIPE
			p.nextToken() // move past PIPE

			update := &ast.RecordUpdate{
				Base: startExpr,
				Pos:  startPos,
			}

			// Parse updated fields
			for !p.curTokenIs(lexer.RBRACE) && !p.curTokenIs(lexer.EOF) {
				field := &ast.Field{
					Pos: p.curPos(),
				}

				if !p.curIsFieldName() {
					p.errors = append(p.errors, fmt.Errorf("expected field name in record update, got %s", p.curToken.Type))
					return nil
				}

				field.Name = p.curToken.Literal

				if !p.expectPeek(lexer.COLON) {
					return nil
				}
				p.nextToken()

				field.Value = p.parseExpression(LOWEST)
				update.Fields = append(update.Fields, field)

				if p.peekTokenIs(lexer.RBRACE) {
					p.nextToken()
					break
				}

				if !p.expectPeek(lexer.COMMA) {
					return nil
				}
				p.nextToken()
			}

			if !p.curTokenIs(lexer.RBRACE) {
				p.errors = append(p.errors, fmt.Errorf("expected } in record update, got %s", p.curToken.Type))
				return nil
			}

			return update
		}

		// Not a record update, must be a block starting with an expression
		// Create a block with the parsed expression as the first element
		block := &ast.Block{
			Pos:   startPos,
			Exprs: []ast.Expr{startExpr},
		}

		// Parse remaining `;`-separated expressions in the block.
		// IMPORTANT (M-PARSER-BLOCK-TR): use PEEK-based termination, mirroring
		// parseBlockOrExpression. The previous CUR-based loop incorrectly exited
		// when the just-parsed expression was a record literal — it confused the
		// inner record's closing `}` (where parseExpression leaves the cursor)
		// for the outer block's `}`. Resulting bug: `{ stmt; {a:1} }` parsed as
		// the inner record-only block, leaving the outer `}` unconsumed and the
		// caller (e.g. if-then-else) failing to find its `else` token.
		// R2 (M-SYNTAX-AI-FORGIVING): a newline before a statement-starter is a soft
		// separator too, not only `;` (peekStartsNewlineBlockStatement, parser_func.go).
		for p.peekTokenIs(lexer.SEMICOLON) || p.peekStartsNewlineBlockStatement() {
			if p.peekTokenIs(lexer.SEMICOLON) {
				p.nextToken() // move to SEMICOLON
				// Trailing semicolon support: `{ a; b; }`
				if p.peekTokenIs(lexer.RBRACE) {
					break
				}
				p.nextToken() // move past SEMICOLON to the next expression
			} else {
				p.nextToken() // R2: newline separator — advance onto the next statement
			}
			expr := p.parseExpression(LOWEST)
			block.Exprs = append(block.Exprs, expr)
		}

		if !p.expectPeek(lexer.RBRACE) {
			p.errors = append(p.errors, fmt.Errorf("expected }, got %s", p.peekToken.Type))
			return nil
		}

		return block
	} else {
		// Parse as block (semicolon-separated expressions)
		block := &ast.Block{
			Pos: startPos,
		}

		for !p.curTokenIs(lexer.RBRACE) && !p.curTokenIs(lexer.EOF) {
			expr := p.parseExpression(LOWEST)
			if expr != nil {
				block.Exprs = append(block.Exprs, expr)
			}

			// If we see a semicolon, consume it and continue
			if p.peekTokenIs(lexer.SEMICOLON) {
				p.nextToken() // move to SEMICOLON
				p.nextToken() // move past SEMICOLON
				continue
			}

			// R2 (M-SYNTAX-AI-FORGIVING): a newline before a statement-starter is a
			// soft separator — advance onto the next statement and continue.
			if p.peekStartsNewlineBlockStatement() {
				p.nextToken()
				continue
			}

			// If we see RBRACE next, we're done
			if p.peekTokenIs(lexer.RBRACE) {
				p.nextToken() // move to RBRACE
				break
			}

			// Otherwise we expect a semicolon or RBRACE
			if !p.curTokenIs(lexer.RBRACE) {
				p.errors = append(p.errors, fmt.Errorf("expected ; or }, got %s", p.peekToken.Type))
				return nil
			}
			break
		}

		if !p.curTokenIs(lexer.RBRACE) {
			p.errors = append(p.errors, fmt.Errorf("expected }, got %s", p.curToken.Type))
			return nil
		}

		return block
	}
}
