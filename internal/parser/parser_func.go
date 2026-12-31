package parser

import (
	"fmt"
	"strings"

	"github.com/sunholo-data/ailang/internal/ast"
	"github.com/sunholo-data/ailang/internal/lexer"
)

// parseFunctionDeclaration parses a function declaration
func (p *Parser) parseFunctionDeclaration(isPure bool, isExport bool) *ast.FuncDecl {
	startPos := p.curPos()

	// Handle export prefix if not already set
	if !isExport && p.curTokenIs(lexer.EXPORT) {
		isExport = true
		p.nextToken()
	}

	// Handle pure prefix if not already set
	if !isPure && p.curTokenIs(lexer.PURE) {
		isPure = true
		p.nextToken()
	}

	if !p.curTokenIs(lexer.FUNC) {
		p.peekError(lexer.FUNC)
		return nil
	}

	fn := &ast.FuncDecl{
		IsPure:   isPure,
		IsExport: isExport,
		Pos:      startPos,
		Origin:   "func_decl",
	}

	p.expectPeek(lexer.IDENT)
	fn.Name = p.curToken.Literal

	// Validate: cannot export underscore-prefixed (private) names
	if isExport && strings.HasPrefix(fn.Name, "_") {
		p.errors = append(p.errors, NewParserError(
			"MOD006",
			p.curPos(),
			p.curToken,
			fmt.Sprintf("cannot export private (underscore-prefixed) name '%s'", fn.Name),
			nil,
			"Remove leading underscore or drop 'export' keyword"))
		return nil
	}

	// Parse type parameters if present
	if p.peekTokenIs(lexer.LBRACKET) {
		p.nextToken()
		fn.TypeParams = p.parseTypeParams()
		// After parseTypeParams(), we're now AT the token after ]
		// For generic functions: func name[T](params), we're at (
		// No need to peek - we're already positioned correctly
	}
	// The type parameters scope over the signature, contracts, tests and
	// body: there, each one is a type variable whatever its case (#2240).
	p.pushTypeParams(fn.TypeParams)
	defer p.popTypeParams()
	defer p.enterDecl(fn.Name)()

	// Parse parameters
	hasTypeParams := len(fn.TypeParams) > 0

	if hasTypeParams && p.curTokenIs(lexer.UNIT) {
		// Generic function with unit parameter: func name[T]()
		// FIXED (v0.4.2): Add implicit unit parameter for S-CALL0 compatibility
		fn.Params = []*ast.Param{newUnitParam(p.curPos())}
		// Stay AT the UNIT token (don't advance) — matches non-generic branch convention.
		// The return type check (peekTokenIs(ARROW)) expects curToken to be the last param token.
	} else if hasTypeParams && p.curTokenIs(lexer.LPAREN) {
		// Generic function with parameters: func name[T](x: T)
		// Already at LPAREN after parseTypeParams()
		fn.Params = p.parseParams()
		if len(fn.Params) == 0 {
			// #962: `func name[T](   )` lexes LPAREN/RPAREN (interior whitespace
			// prevents the UNIT token) — same convention as the UNIT branch:
			// an empty parameter list is unit-param, regardless of whitespace.
			fn.Params = []*ast.Param{newUnitParam(p.curPos())}
		}
	} else if !hasTypeParams && p.peekTokenIs(lexer.UNIT) {
		// Non-generic function with unit parameter: func name()
		// FIXED (v0.4.2): Add implicit unit parameter for S-CALL0 compatibility
		// Zero-arg syntax func f() is sugar for func f(_: ()) - takes unit parameter
		p.nextToken()
		fn.Params = []*ast.Param{newUnitParam(p.curPos())}
	} else {
		// Non-generic function with parameters: func name(x: int)
		p.expectPeek(lexer.LPAREN)
		fn.Params = p.parseParams()
		if len(fn.Params) == 0 {
			// #962: whitespace inside empty parens must not change the AST —
			// `func f(   )` is the same declaration as `func f()`, and it must
			// be callable as f() (which desugars to f(())). Before this fix the
			// whitespace variant produced a zero-param function that rejected
			// its only sensible call with TC_ARITY_001 and failed fmt round-trip.
			fn.Params = []*ast.Param{newUnitParam(p.curPos())}
		}
	}

	// Parse return type if present
	if p.peekTokenIs(lexer.ARROW) {
		p.nextToken()
		p.nextToken()
		fn.ReturnType = p.parseType()
	}

	// Parse effects if present: ! {IO, FS}
	// Effects can appear after return type (-> T ! {IO}) or without one (func f(x) ! {IO})
	if p.peekTokenIs(lexer.BANG) {
		p.nextToken() // move to BANG
		fn.Effects = p.parseEffectAnnotation()
	}

	// Parse contracts if present: requires { ... } ensures { ... }
	// Contracts appear after effects, before tests/properties/body (M-VERIFY)
	// The syntax is:
	//   func name(params) -> type ! {}
	//   requires { pred1, pred2 }
	//   ensures  { pred3, pred4 }
	//   { body }
	requiresContracts, ensuresContracts := p.parseContractBlocks()
	if len(requiresContracts) > 0 || len(ensuresContracts) > 0 {
		// Append contracts to Properties slice (reusing existing infrastructure)
		fn.Properties = append(fn.Properties, requiresContracts...)
		fn.Properties = append(fn.Properties, ensuresContracts...)
	}

	// Parse tests and properties before body (they appear before opening brace)
	// The syntax is:
	//   func name(params) -> type
	//     tests [...]
	//     properties [...]
	//   {
	//     body
	//   }

	// Parse tests if present (before body)
	// Check for both TESTS token (legacy) and contextual "tests" keyword
	if p.peekTokenIs(lexer.TESTS) || p.peekIsContextualKeyword("tests") {
		p.nextToken() // consume 'tests', now cur=tests, peek=next
		// Now cur should be "tests" identifier
		// Look for [ which should be next (peek)
		if !p.peekTokenIs(lexer.LBRACKET) {
			p.report("PAR_UNEXPECTED_TOKEN", "expected [ after tests keyword", "Check syntax")
		} else {
			p.nextToken() // move to LBRACKET, now cur=[, peek=first_test_token
			fn.Tests = p.parseTestsBlock()
			// parseTestsBlock leaves us at RBRACKET, move past it
			if p.curTokenIs(lexer.RBRACKET) {
				p.nextToken()
			}
		}
	}

	// Parse properties if present (before body)
	// Check for both PROPERTIES token and contextual "properties" keyword
	// Could be in peek (no tests block) or cur (after tests block)
	if p.peekTokenIs(lexer.PROPERTIES) || p.peekIsContextualKeyword("properties") ||
		p.curTokenIs(lexer.PROPERTIES) || (p.curTokenIs(lexer.IDENT) && p.curToken.Literal == "properties") {
		// If in peek, advance to it
		if p.peekTokenIs(lexer.PROPERTIES) || p.peekIsContextualKeyword("properties") {
			p.nextToken() // move to 'properties'
		}
		// Now cur='properties', peek=next (should be [)
		if !p.peekTokenIs(lexer.LBRACKET) {
			p.report("PAR_UNEXPECTED_TOKEN", "expected [ after properties keyword", "Check syntax")
		} else {
			p.nextToken() // move to LBRACKET, now cur=[, peek=first_property_token
			// Append (do NOT assign): contract entries (requires/ensures) were
			// appended to fn.Properties above (lines 124-125). Assignment here would
			// silently clobber them when a function has BOTH contracts and a
			// properties block, causing fmt --write to delete verified contracts.
			fn.Properties = append(fn.Properties, p.parsePropertiesBlock()...)
			// parsePropertiesBlock leaves us at RBRACKET, move past it
			if p.curTokenIs(lexer.RBRACKET) {
				p.nextToken()
			}
		}
	}

	// Parse body: either equation-form (= expr) or block ({ ... })
	// Equation-form: export func f(x: int) -> int = x * 2
	// Block-form: export func f(x: int) -> int { x * 2 }

	// Check if we're already at LBRACE (block-form) or ASSIGN (equation-form)
	if p.peekTokenIs(lexer.ASSIGN) {
		// Equation-form: consume = and parse the body.
		// M-SYNTAX-AI-FORGIVING R1: accept `;`-separated statement sequences in the
		// `=` body (`func f() = s1; s2; e`), the form small models naturally write.
		// This eliminates the PAR017 parse-failure class. A single-expression body
		// is unchanged (still wrapped in a 1-expr Block, identical to before). The
		// sequence stops at a top-level declaration boundary so back-to-back decls
		// (`func f() = e func g() = ...`) split correctly, while an anonymous-func
		// expression (`func (`) stays inside the body (M-TAINT guard).
		p.nextToken() // move to ASSIGN
		p.nextToken() // move past ASSIGN to start of expression

		body := p.parseEquationBody()
		if body == nil {
			// parseExpression already recorded the underlying error (e.g. an
			// unsupported construct such as index access `x[i]` in the body);
			// don't nil-deref on .Position(). Matches the return nil below.
			return nil
		}
		fn.Body = body
	} else {
		// Block-form: expect LBRACE
		if !p.curTokenIs(lexer.LBRACE) {
			if !p.expectPeek(lexer.LBRACE) {
				return nil
			}
		}
		// Parse body as a block (semicolon-separated expressions)
		fn.Body = p.parseFunctionBody()
		// M-AILANG-ERROR-QUALITY (PAR020): a statement-starting token here means
		// the block is missing a ';' separator (mirror of PAR017's extra ';').
		// This is the #1 unactionable thrash-causer on small models —
		// config_file_parser burned 66 agent turns on a bare "expected }, got if".
		if !p.peekTokenIs(lexer.RBRACE) && p.peekStartsBlockStatement() {
			p.errors = append(p.errors, p.missingBlockSemicolonError())
			return nil
		}
		if !p.expectPeek(lexer.RBRACE) {
			return nil
		}
	}

	endPos := p.curPos()
	fn.Span = ast.Span{Start: startPos, End: endPos}
	return fn
}

// parseExternFunctionDeclaration parses an extern func declaration.
// Syntax: extern [pure] func name[TypeParams](params) [-> ReturnType] [! {Effects}]
//
// Extern functions were implemented only by the removed Go emitter (#2389): no
// engine can run one, so the elaborator rejects every declaration with EXT004
// (#2390). The parser therefore accepts the whole declaration, without the shape
// checks the emitter needed (the retired EXT001-EXT003), so that what an author
// sees is that one clear error at the declaration and not a parse cascade.
func (p *Parser) parseExternFunctionDeclaration(startPos ast.Pos, isPure bool) *ast.FuncDecl {

	if !p.curTokenIs(lexer.FUNC) {
		p.peekError(lexer.FUNC)
		return nil
	}

	fn := &ast.FuncDecl{
		IsExtern: true,
		IsPure:   isPure,
		Pos:      startPos,
		Origin:   "extern_func_decl",
	}

	if !p.expectPeek(lexer.IDENT) {
		return nil
	}
	fn.Name = p.curToken.Literal

	if p.peekTokenIs(lexer.LBRACKET) {
		p.nextToken()
		fn.TypeParams = p.parseTypeParams() // leaves us AT the token after ]
	}
	p.pushTypeParams(fn.TypeParams)
	defer p.popTypeParams()

	// Parameters, with the same unit-param convention as parseFunctionDeclaration.
	hasTypeParams := len(fn.TypeParams) > 0
	switch {
	case hasTypeParams && p.curTokenIs(lexer.UNIT):
		fn.Params = []*ast.Param{newUnitParam(p.curPos())}
	case hasTypeParams && p.curTokenIs(lexer.LPAREN):
		fn.Params = p.parseParams()
	case !hasTypeParams && p.peekTokenIs(lexer.UNIT):
		p.nextToken()
		fn.Params = []*ast.Param{newUnitParam(p.curPos())}
	default:
		if !p.expectPeek(lexer.LPAREN) {
			return nil
		}
		fn.Params = p.parseParams()
	}
	if len(fn.Params) == 0 {
		// #962: `extern func name(   )` is unit-param, like `extern func name()`.
		fn.Params = []*ast.Param{newUnitParam(p.curPos())}
	}

	if p.peekTokenIs(lexer.ARROW) {
		p.nextToken() // move to ARROW
		p.nextToken() // move past ARROW to start of type
		fn.ReturnType = p.parseType()
	}

	// Parse effects if present: ! {IO, FS}
	if p.peekTokenIs(lexer.BANG) {
		p.nextToken() // move to BANG
		fn.Effects = p.parseEffectAnnotation()
	}

	// Extern functions have no body
	fn.Body = nil

	endPos := p.curPos()
	fn.Span = ast.Span{Start: startPos, End: endPos}
	return fn
}

// parseFunctionBody parses a function body as a block of semicolon-separated expressions
// Assumes we're currently AT the LBRACE token
// Returns either a single expression or a Block containing multiple expressions
// newUnitParam returns the implicit unit parameter for zero-arg declarations
// (S-CALL0 convention, v0.4.2): `func f()` is sugar for `func f(_: ())`.
// Since #962 it is applied to ANY empty parameter list, so interior whitespace
// (`func f(   )`) cannot change the AST.
func newUnitParam(pos ast.Pos) *ast.Param {
	return &ast.Param{
		Name: "_", // Unnamed parameter (convention for ignored params)
		Type: &ast.SimpleType{Name: "()", Pos: pos},
		Pos:  pos,
	}
}

func (p *Parser) parseFunctionBody() ast.Expr {
	startPos := p.curPos()
	defer p.enterBlockContext()()
	p.nextToken() // move past LBRACE

	// Empty body: {}
	if p.curTokenIs(lexer.RBRACE) {
		return &ast.Block{
			Exprs: []ast.Expr{},
			Pos:   startPos,
		}
	}

	// Parse first expression
	var exprs []ast.Expr
	expr := p.parseBlockStatement()
	if expr != nil {
		exprs = append(exprs, expr)
	}

	// Continue parsing while statements are separated by `;` OR (R2) by a newline
	// before a statement-starting token. See peekStartsNewlineBlockStatement.
	for p.peekTokenIs(lexer.SEMICOLON) || p.peekStartsNewlineBlockStatement() {
		if p.peekTokenIs(lexer.SEMICOLON) {
			p.nextToken() // move to SEMICOLON

			// Check for trailing semicolon (next token is RBRACE)
			// Don't advance past it so caller can consume the RBRACE
			if p.peekTokenIs(lexer.RBRACE) {
				break
			}

			p.nextToken() // move past SEMICOLON
		} else {
			// R2 soft separator: no `;` to consume — the newline before the next
			// statement-starter IS the separator. Advance onto that starter.
			p.nextToken()
		}

		expr = p.parseBlockStatement()
		if expr != nil {
			exprs = append(exprs, expr)
		}
	}

	// If we only have one expression, return it directly (not wrapped in a Block)
	if len(exprs) == 1 {
		return exprs[0]
	}

	// Multiple expressions: return as a Block
	return &ast.Block{
		Exprs: exprs,
		Pos:   startPos,
	}
}

// parseBlockStatement parses a single statement inside a `{ ... }` block,
// intercepting JS/Python `const x = ...` (PAR014), bare `x = ...` (PAR015)
// and statement-only loop shapes (PAR022) so block diagnostics carry the fix.
func (p *Parser) parseBlockStatement() ast.Expr {
	pos := p.curPos()
	if p.curTokenIs(lexer.IDENT) && p.curToken.Literal == "const" && p.peekTokenIs(lexer.IDENT) {
		varName := p.peekToken.Literal
		p.errors = append(p.errors, p.constKeywordError(varName))
		p.nextToken() // move onto varName
		if p.peekTokenIs(lexer.ASSIGN) {
			p.nextToken() // move onto '='
			p.nextToken() // move onto RHS
			_ = p.parseExpression(LOWEST)
		}
		return &ast.Error{Pos: pos}
	}
	if p.curTokenIs(lexer.IDENT) && p.peekTokenIs(lexer.ASSIGN) {
		varName := p.curToken.Literal
		p.errors = append(p.errors, p.bareAssignmentError(varName))
		p.nextToken() // move onto '='
		p.nextToken() // move onto RHS
		_ = p.parseExpression(LOWEST)
		return &ast.Error{Pos: pos}
	}
	// PAR022 (parser_no_loops.go): `loop {` / `do {`, and the C-style
	// `while (cond) {` whose header parses as a call before the `{`.
	if p.blockStatementLoopPrefix() {
		return p.foreignLoopError(p.curToken.Literal, pos, p.curToken)
	}
	// PAR023 (parser_dialect.go): `return { ... }` and `case (c) {` / `switch (c) {`.
	if p.blockStatementDialectReturn() {
		return p.dialectReturnError(pos, p.curToken)
	}
	startTok := p.curToken
	expr := p.parseExpression(LOWEST)
	if word, wordPos, ok := p.isLoopCallStatement(expr); ok {
		return p.foreignLoopError(word, wordPos, startTok)
	}
	if word, wordPos, ok := p.isDialectSwitchCallStatement(expr); ok {
		return p.dialectSwitchError(word, wordPos, startTok)
	}
	return expr
}

// peekStartsNewlineBlockStatement reports whether the peek token begins a new block
// statement that is separated from the current statement by a NEWLINE (rather than a
// `;`). This is M-SYNTAX-AI-FORGIVING R2: a newline is accepted as a soft statement
// separator inside `{ }` blocks, the form small models naturally write.
//
// It is deliberately conservative — it requires BOTH:
//   - peek is on a LATER line than cur (`p.peekToken.Line > p.curToken.Line`), the
//     same line-awareness the M-GAP2 LPAREN fix uses; AND
//   - peek is an unambiguous statement-starter: the PAR020 set
//     (let/letrec/if/match/not/identifier), a LITERAL (peekIsLiteralStatementStart),
//     a composite/grouping delimiter (peekIsDelimiterStatementStart), or a
//     prefix-only operator/lambda (peekIsPrefixStatementStart).
//
// Because infix operators (including `-`) are NOT statement-starters, a
// multi-line expression (`= 1\n+ 2`, `{ 1\n- 2 }`) is never split. Same-line
// adjacency (`{ let x = 1 let y = 2 }`) fails the line check and still yields
// the PAR020 "missing ;" error at the guard sites.
func (p *Parser) peekStartsNewlineBlockStatement() bool {
	if p.peekToken.Line <= p.curToken.Line {
		return false
	}
	return p.peekStartsBlockStatement() || p.peekIsLiteralStatementStart() || p.peekIsDelimiterStatementStart() || p.peekIsPrefixStatementStart()
}

// peekIsPrefixStatementStart reports whether the peek token is a prefix-only
// operator or lambda introducer that can never continue the previous expression
// across a newline:
//   - `not`, `~`, `\` — strictly prefix (never infix or postfix).
//   - `!` — strictly prefix when not followed by `{` (`! {Effects}` is an
//     effect annotation, rejected by parsePrefixExpression).
//
// `-` is deliberately excluded because it is also infix (`a\n- b` is subtraction).
func (p *Parser) peekIsPrefixStatementStart() bool {
	switch p.peekToken.Type {
	case lexer.NOT, lexer.TILDE, lexer.BACKSLASH:
		return true
	case lexer.BANG:
		return !p.peek2TokenIs(lexer.LBRACE)
	default:
		return false
	}
}

// peekIsDelimiterStatementStart reports whether the peek token is a composite
// literal / grouping opener that cannot continue the previous expression across
// a newline (M-SYNTAX-ERGONOMICS-V1 E3):
//   - `(` / `()` — parseInfixTail breaks on newline LPAREN/UNIT, so a new-line
//     `(a, b)`, `(a + b) * c`, or `()` is unambiguously a new statement.
//   - `{` / `[` / `#[` — none is an infix operator in AILANG, so a new-line
//     record literal `{a: 1}`, record update `{r | a: x}`, block, list `[1, 2]`,
//     or array literal `#[1, 2]` unambiguously starts a new statement.
func (p *Parser) peekIsDelimiterStatementStart() bool {
	switch p.peekToken.Type {
	case lexer.LPAREN, lexer.UNIT, lexer.LBRACE, lexer.LBRACKET, lexer.HASH:
		return true
	default:
		return false
	}
}

// peekIsLiteralStatementStart reports whether the peek token is a literal that can
// only begin a new statement, never continue the previous one.
//
// # WHY THIS IS SEPARATE FROM peekStartsBlockStatement
//
// R2 originally excluded every literal, on the reasoning that a literal after a
// newline is more likely a mid-expression parse error than a dropped `;`. For the
// SAME-LINE PAR020 hint that still holds, so peekStartsBlockStatement keeps the
// narrow set. Across a newline it does not, and the omission was a real gap: a
// block whose last statement begins with a literal simply did not parse.
//
//	export func f() -> string {
//	  let a = "x"
//	  "${a} y"        -- PAR_UNEXPECTED_TOKEN: expected }, got STRING_PART
//	}
//
// That is the exact shape `ailang fmt` emits (it drops `;`, and re-sugars
// interpolation as of M-FMT-DIALECT-ALIGNMENT), and the exact shape a model writes
// when the prompt teaches both newline separators and `"${x}"`. It failed for every
// literal kind — string, interpolated string, char, int, float, bool — not just strings.
//
// # WHY THIS IS SAFE
//
// AILANG has no juxtaposition application, so no literal can ever appear in infix
// or postfix position: `expr "s"` and `expr 42` are not expressions. A newline
// followed by one of these is therefore unambiguously a new statement. Composite
// delimiters and prefix-only operators are handled by peekIsDelimiterStatementStart
// and peekIsPrefixStatementStart; infix-capable operators (like `-`) stay excluded.
func (p *Parser) peekIsLiteralStatementStart() bool {
	switch p.peekToken.Type {
	case lexer.STRING, lexer.STRING_PART, lexer.CHAR, lexer.INT, lexer.FLOAT, lexer.TRUE, lexer.FALSE, lexer.QUESTION:
		return true
	default:
		return false
	}
}

// parseEquationBody parses the body of an equation-form function (`func f() = ...`).
//
// M-SYNTAX-AI-FORGIVING R1: the body is a `;`-separated statement sequence
// (`s1; s2; e`), not just a single expression. The result is ALWAYS wrapped in an
// ast.Block — identical to the pre-R1 single-expression wrapping and to what a
// braced `{ ... }` body produces — so elaboration and typing are unchanged.
//
// The sequence continues past a `;` unless the following token begins a new
// top-level declaration (peekIsDeclBoundary). This makes back-to-back decls
// (`func f() = e; func g() = ...`, or without the `;`) split at `func g`, while an
// anonymous-function expression `func ( ... )` in the body is never treated as a
// boundary. Assumes cursor is AT the first token of the body.
func (p *Parser) parseEquationBody() ast.Expr {
	first := p.parseExpression(LOWEST)
	if first == nil {
		return nil
	}
	exprs := []ast.Expr{first}
	startPos := first.Position()

	// Continue while we see `;` (R1) — or a newline after a dangling let
	// (M-LET-CHAIN-EQUATION-BODY) — and the next statement is not a declaration.
	for {
		if p.peekTokenIs(lexer.SEMICOLON) {
			p.nextToken() // move to SEMICOLON

			// Trailing `;` before a real declaration boundary (or EOF): stop, leaving the
			// boundary token in peek so the top-level loop picks up the next declaration.
			if p.peekIsDeclBoundary() {
				break
			}
		} else if isDanglingLet(exprs[len(exprs)-1]) && p.peekToken.Line > p.curToken.Line && !p.peekIsTopLevelDeclStart() {
			// `= let x = … ⏎ let y = … ⏎ e`: a `let` with no `in` cannot end an `=`
			// body (it has no value), so a newline after it separates statements,
			// exactly as `;` does here (R1) and as a newline does in `{ }` (R2).
			if !p.peekStartsNewlineBlockStatement() {
				p.nextToken()
				p.report("PAR_LET_NEEDS_IN",
					"this line follows a `let` with no `in` in an `=` function body, but cannot continue it",
					"drop the `=` and wrap the body in `{ … }` (one `let` per line), or end each `let` with `in`")
				return nil
			}
		} else {
			break
		}

		p.nextToken() // move to the first token of the next statement

		next := p.parseExpression(LOWEST)
		if next == nil {
			return nil
		}
		exprs = append(exprs, next)
	}

	return &ast.Block{
		Exprs: exprs,
		Pos:   startPos,
	}
}

// isDanglingLet reports whether a statement is a `let` / `letrec` / pattern `let`
// with no `in` body (M-LET-CHAIN-EQUATION-BODY). Only the statement itself is
// inspected, not its Body: in `let x = … in let y = …` the `in`-scoped x is not
// visible to a following statement in any body form, so that shape is left alone.
func isDanglingLet(e ast.Expr) bool {
	switch l := e.(type) {
	case *ast.Let:
		return l.Body == nil
	case *ast.LetRec:
		return l.Body == nil
	case *ast.LetPattern:
		return l.Body == nil
	default:
		return false
	}
}

// peekIsTopLevelDeclStart is peekIsDeclBoundary widened to every token the
// top-level loop dispatches as a declaration (parseTopLevelDecl): also `module`,
// `class`, `instance`, `test`, `property`, and `test`/`property` lexed as IDENT
// before a string name. A dangling-let continuation never swallows one of these.
func (p *Parser) peekIsTopLevelDeclStart() bool {
	if p.peekIsDeclBoundary() {
		return true
	}
	switch p.peekToken.Type {
	case lexer.MODULE, lexer.CLASS, lexer.INSTANCE, lexer.TEST, lexer.PROPERTY:
		return true
	case lexer.IDENT:
		return (p.peekToken.Literal == "test" || p.peekToken.Literal == "property") && p.peek2TokenIs(lexer.STRING)
	default:
		return false
	}
}

// peekIsDeclBoundary reports whether the peek token begins a new top-level
// declaration, which ends the current equation-form body (M-SYNTAX-AI-FORGIVING R1).
//
// Boundary = `export | type | import | extern | @ (annotation) | EOF`, or `func` /
// `pure` that begins a NAMED declaration (`func IDENT` / `pure func`). A bare
// `func (` (or `func [`) is an anonymous-function EXPRESSION and is NOT a boundary
// — it stays inside the body (M-TAINT guard against cutting a funclit argument).
func (p *Parser) peekIsDeclBoundary() bool {
	switch p.peekToken.Type {
	case lexer.EXPORT, lexer.TYPE, lexer.IMPORT, lexer.EXTERN, lexer.AT, lexer.EOF:
		return true
	case lexer.PURE:
		// `pure func ...` is a declaration; a bare `pure` is not a valid expr start
		// here, so treating it as a boundary is safe and matches top-level dispatch.
		return true
	case lexer.FUNC:
		// `func IDENT ...` is a named declaration boundary; `func (`/`func [` is an
		// anonymous-function expression that must remain inside the body.
		return p.peek2TokenIs(lexer.IDENT)
	default:
		return false
	}
}

func (p *Parser) parseClassDeclaration() ast.Node {
	// TODO: Implement class declaration parsing
	return nil
}

func (p *Parser) parseInstanceDeclaration() ast.Node {
	// TODO: Implement instance declaration parsing
	return nil
}
