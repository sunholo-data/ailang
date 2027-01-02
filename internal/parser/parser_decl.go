package parser

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/sunholo-data/ailang/internal/ast"
	"github.com/sunholo-data/ailang/internal/lexer"
)

// parseAnnotation parses a generic @name(...) annotation.
// Expects the parser to be AT the '@' token.
// Returns the parsed annotation, or nil on error.
// Supported annotations: @verify(depth: N), @route("METHOD", "/path"),
// @mcp_name("name"), @optional("param", ...), @allow_empty_ok("why"), @raw,
// @nowrap, @noexpose, @nomcp, @access("public"), @deprecated("replacement"[, "note"]), @experimental
func (p *Parser) parseAnnotation() *ast.Annotation {
	pos := p.curPos()
	// We're at '@', consume it
	p.nextToken() // move past '@' to identifier

	if !p.curTokenIs(lexer.IDENT) {
		p.report("PAR_INVALID_ATTRIBUTE",
			fmt.Sprintf("expected annotation name after '@', got '%s'", p.curToken.Literal),
			"Use @verify(depth: N), @route(\"METHOD\", \"/path\"), @mcp_name(\"name\"), @mcp_title(\"Title\"), @mcp_hints(\"readOnly\", ...), @mcp_auth(\"oauth2\"), @mcp_secret(\"param\"), @mcp_file(\"param\"), @mcp_ui_resource(\"ui://svc/name\", \"self\"), @mcp_ui(\"ui://svc/name\"), @mcp_app_only, @mcp_token_verifier, @mcp_agent_only, @optional(\"param\"), @raw, @nowrap, @noexpose, @nomcp, or @access(\"public\")")
		return nil
	}

	name := p.curToken.Literal

	switch name {
	case "verify":
		return p.parseVerifyAnnotation(pos)
	case "route":
		return p.parseRouteAnnotation(pos)
	case "mcp_name":
		return p.parseMCPNameAnnotation(pos)
	case "mcp_title":
		return p.parseStringListAnnotation(pos, "mcp_title", 1, 1,
			"PAR_MCP_TITLE_ARG", "@mcp_title expects one string literal", "Use @mcp_title(\"Parse document\")")
	case "mcp_hints":
		// Zero hints is a real declaration: the list is complete, so
		// @mcp_hints() means "writes, additively, closed-world, not idempotent".
		return p.parseStringListAnnotation(pos, "mcp_hints", 0, -1,
			"PAR_MCP_HINTS_ARG", "@mcp_hints expects zero or more string-literal hints",
			"Use @mcp_hints(), @mcp_hints(\"readOnly\") or @mcp_hints(\"destructive\", \"openWorld\"); hints: readOnly, destructive, idempotent, openWorld")
	case "optional":
		return p.parseOptionalAnnotation(pos)
	case "allow_empty_ok":
		return p.parseAllowEmptyOkAnnotation(pos)
	case "raw":
		// @raw is a parameterless annotation — no arguments to parse
		return &ast.Annotation{Name: "raw", Pos: pos}
	case "nowrap":
		// @nowrap is a parameterless annotation — skip FunctionCallResponse envelope
		return &ast.Annotation{Name: "nowrap", Pos: pos}
	case "noexpose":
		// @noexpose is a parameterless annotation — hide from HTTP endpoints
		return &ast.Annotation{Name: "noexpose", Pos: pos}
	case "nomcp":
		// @nomcp is a parameterless annotation — hide from the MCP tool surface
		// only (HTTP, OpenAPI, and A2A remain unaffected).
		return &ast.Annotation{Name: "nomcp", Pos: pos}
	case "access":
		ann := p.parseStringListAnnotation(pos, "access", 1, 1,
			"PAR_ACCESS_ARG", "@access expects one string literal: \"public\" or \"handler\"", accessHint)
		if ann != nil {
			if v := ann.Args[0].(*ast.Literal).Value; v != "public" && v != "handler" {
				p.report("PAR_ACCESS_ARG", fmt.Sprintf("unknown access class %q; supported: \"public\", \"handler\"", v), accessHint)
				return nil
			}
		}
		return ann
	case "mcp_auth":
		return p.parseStringListAnnotation(pos, "mcp_auth", 1, 1,
			"PAR_MCP_AUTH_ARG", "@mcp_auth expects one string literal: \"oauth2\" or \"noauth\"",
			"Use @mcp_auth(\"oauth2\") to gate a tool behind OAuth on the listed MCP surface")
	case "mcp_secret":
		return p.parseStringListAnnotation(pos, "mcp_secret", 1, -1,
			"PAR_MCP_SECRET_ARG", "@mcp_secret expects one or more string-literal parameter names",
			"Use @mcp_secret(\"apiKey\") (the param must also be @optional)")
	case "mcp_file":
		// One or more param names; repeatable. Each named param is a file
		// object (OpenAI's openai/fileParams) on the MCP surfaces.
		return p.parseStringListAnnotation(pos, "mcp_file", 1, -1,
			"PAR_MCP_FILE_ARG", "@mcp_file expects one or more string-literal parameter names",
			"Use @mcp_file(\"file\") on a param typed {download_url: string, file_id: string, mime_type: string, file_name: string}")
	case "mcp_ui_resource":
		// MCP Apps (ext-apps): the function returns a widget's HTML, served
		// as resource ui://…; the remaining args are its CSP connectDomains.
		return p.parseStringListAnnotation(pos, "mcp_ui_resource", 1, -1,
			"PAR_MCP_UI_RESOURCE_ARG", "@mcp_ui_resource expects a ui:// URI and optional connect-domain string literals",
			"Use @mcp_ui_resource(\"ui://myservice/upload\", \"self\") on a () -> string function returning HTML")
	case "mcp_ui":
		return p.parseStringListAnnotation(pos, "mcp_ui", 1, 1,
			"PAR_MCP_UI_ARG", "@mcp_ui expects one string literal: the ui:// URI of an @mcp_ui_resource",
			"Use @mcp_ui(\"ui://myservice/upload\") on a tool to render that widget with its results")
	case "mcp_app_only":
		// Parameterless: the tool is callable by the widget, hidden from the model.
		return &ast.Annotation{Name: "mcp_app_only", Pos: pos}
	case "mcp_token_verifier":
		// Parameterless: marks the one (string) -> bool function serve-api calls
		// to verify a Bearer token before an @mcp_auth("oauth2") tool runs.
		return &ast.Annotation{Name: "mcp_token_verifier", Pos: pos}
	case "mcp_agent_only":
		// Parameterless: served on /mcp/ but absent from the listed surface.
		return &ast.Annotation{Name: "mcp_agent_only", Pos: pos}
	case ast.AnnotationDeprecated:
		// @deprecated("replacement") or @deprecated("replacement", "note"):
		// every use of the function from another module warns TC_DEPRECATED_001
		// naming the replacement (M-V1-STDLIB-SURFACE-POLISH §6.1).
		if !p.peekTokenIs(lexer.LPAREN) {
			p.report("PAR_DEPRECATED_ARG", "@deprecated needs the replacement's name: @deprecated(\"newName\")",
				"Use @deprecated(\"headOr\") or @deprecated(\"contains\", \"arguments swap: contains(xs, x)\")")
			return nil
		}
		ann := p.parseStringListAnnotation(pos, ast.AnnotationDeprecated, 1, 2,
			"PAR_DEPRECATED_ARG", "@deprecated expects the replacement's name and an optional note, as string literals",
			"Use @deprecated(\"headOr\") or @deprecated(\"contains\", \"arguments swap: contains(xs, x)\")")
		if ann != nil {
			if lit, ok := ann.Args[0].(*ast.Literal); ok && strings.TrimSpace(fmt.Sprint(lit.Value)) == "" {
				p.report("PAR_DEPRECATED_ARG", "@deprecated needs a non-empty replacement name",
					"Use @deprecated(\"headOr\")")
				return nil
			}
		}
		return ann
	case ast.AnnotationExperimental:
		// Parameterless: the function is tier Experimental in the interface
		// (`"tier": "experimental"`), whatever its module's default tier.
		// It takes no arguments: say so, and skip them so the function after
		// it still parses (the error used to be "must be followed by a
		// function").
		if p.peekTokenIs(lexer.UNIT) || p.peekTokenIs(lexer.LPAREN) {
			p.report("PAR_EXPERIMENTAL_ARG", "@experimental takes no arguments",
				"Write @experimental on its own line before the function")
			if p.peekTokenIs(lexer.UNIT) {
				p.nextToken()
			} else {
				for !p.curTokenIs(lexer.RPAREN) && !p.curTokenIs(lexer.EOF) {
					p.nextToken()
				}
			}
		}
		return &ast.Annotation{Name: ast.AnnotationExperimental, Pos: pos}
	default:
		p.report("PAR_UNKNOWN_ATTRIBUTE",
			fmt.Sprintf("unknown attribute '@%s'; supported: @verify, @route, @mcp_name, @mcp_title, @mcp_hints, @mcp_auth, @mcp_secret, @mcp_file, @mcp_ui_resource, @mcp_ui, @mcp_app_only, @mcp_token_verifier, @mcp_agent_only, @optional, @allow_empty_ok, @raw, @nowrap, @noexpose, @nomcp, @access, @deprecated, @experimental", name),
			"Use @verify(depth: N), @route(\"METHOD\", \"/path\"), @mcp_name(\"name\"), @mcp_title(\"Title\"), @mcp_hints(\"readOnly\", ...), @mcp_auth(\"oauth2\"), @mcp_secret(\"param\"), @mcp_file(\"param\"), @mcp_ui_resource(\"ui://svc/name\", \"self\"), @mcp_ui(\"ui://svc/name\"), @mcp_app_only, @mcp_token_verifier, @mcp_agent_only, @optional(\"param\", ...), @allow_empty_ok(\"rationale\"), @raw, @nowrap, @noexpose, @nomcp, or @access(\"public\")")
		return nil
	}
}

const accessHint = "Use @access(\"public\") when anyone may call the function over HTTP, or @access(\"handler\") when it checks the request itself; for a signed-in caller take an _auth parameter instead"

// parseAllowEmptyOkAnnotation parses @allow_empty_ok("rationale") into an
// Annotation. It suppresses STRICT_FALLBACK_001 on the annotated function.
// A non-empty string-literal rationale is REQUIRED — it is the audit record
// for why an empty-Ok is legitimate at the publish boundary.
// Expects the parser to be AT the 'allow_empty_ok' identifier.
func (p *Parser) parseAllowEmptyOkAnnotation(pos ast.Pos) *ast.Annotation {
	// Consume 'allow_empty_ok', expect '('
	if !p.expectPeek(lexer.LPAREN) {
		return nil
	}

	// Expect a string literal for the rationale
	if !p.expectPeek(lexer.STRING) {
		p.report("PAR_ALLOW_EMPTY_OK_ARG",
			"@allow_empty_ok requires a string-literal rationale",
			"Use @allow_empty_ok(\"why empty-Ok is correct here\")")
		return nil
	}
	rationale := p.curToken.Literal

	// Reject an empty rationale — the whole point is an auditable reason.
	if rationale == "" {
		p.report("PAR_ALLOW_EMPTY_OK_EMPTY",
			"@allow_empty_ok rationale must not be empty",
			"Use @allow_empty_ok(\"why empty-Ok is correct here\")")
		return nil
	}

	// Expect ')'
	if !p.expectPeek(lexer.RPAREN) {
		return nil
	}

	return &ast.Annotation{
		Name: "allow_empty_ok",
		Args: []ast.Expr{
			&ast.Literal{Kind: ast.StringLit, Value: rationale, Pos: pos},
		},
		Pos: pos,
	}
}

// parseVerifyAnnotation parses @verify(depth: N) into an Annotation.
// Expects the parser to be AT the 'verify' identifier.
func (p *Parser) parseVerifyAnnotation(pos ast.Pos) *ast.Annotation {
	// Consume 'verify', expect '('
	if !p.expectPeek(lexer.LPAREN) {
		return nil
	}

	p.nextToken() // move past '(' to key

	// Expect 'depth' identifier
	if !p.curTokenIs(lexer.IDENT) || p.curToken.Literal != "depth" {
		p.report("PAR_VERIFY_ATTR_KEY",
			fmt.Sprintf("expected 'depth' key in @verify attribute, got '%s'", p.curToken.Literal),
			"Use @verify(depth: N) where N is a positive integer")
		return nil
	}

	// Expect ':'
	if !p.expectPeek(lexer.COLON) {
		return nil
	}

	// Expect integer literal
	if !p.expectPeek(lexer.INT) {
		return nil
	}

	// Parse the integer value
	depth, err := strconv.Atoi(p.curToken.Literal)
	if err != nil {
		p.report("PAR_VERIFY_ATTR_VALUE",
			fmt.Sprintf("invalid depth value '%s': must be a positive integer", p.curToken.Literal),
			"Use @verify(depth: N) where N is 1-10")
		return nil
	}

	if depth < 0 || depth > 10 {
		p.report("PAR_VERIFY_ATTR_RANGE",
			fmt.Sprintf("depth %d out of range; must be 0-10", depth),
			"Use @verify(depth: N) where N is 0-10")
		return nil
	}

	// Expect ')'
	if !p.expectPeek(lexer.RPAREN) {
		return nil
	}

	return &ast.Annotation{
		Name: "verify",
		Args: []ast.Expr{&ast.Literal{Kind: ast.IntLit, Value: int64(depth), Pos: p.curPos()}},
		Pos:  pos,
	}
}

// parseRouteAnnotation parses @route("METHOD", "/path") into an Annotation.
// Expects the parser to be AT the 'route' identifier.
func (p *Parser) parseRouteAnnotation(pos ast.Pos) *ast.Annotation {
	// Consume 'route', expect '('
	if !p.expectPeek(lexer.LPAREN) {
		return nil
	}

	// Expect string literal for HTTP method
	if !p.expectPeek(lexer.STRING) {
		p.report("PAR_ROUTE_METHOD",
			"@route expects a string literal for HTTP method",
			"Use @route(\"POST\", \"/path\")")
		return nil
	}
	method := p.curToken.Literal

	// Validate HTTP method
	switch method {
	case "GET", "POST", "PUT", "DELETE", "PATCH", "HEAD", "OPTIONS":
		// valid
	case "WS":
		// valid: a WebSocket route — serve-api accepts the upgrade and calls
		// the handler once per connection (M-SERVEAPI-WS-BRIDGE)
	default:
		p.report("PAR_ROUTE_INVALID_METHOD",
			fmt.Sprintf("invalid HTTP method %q in @route; expected GET, POST, PUT, DELETE, PATCH, HEAD, OPTIONS, or WS", method),
			"Use @route(\"POST\", \"/path\")")
		return nil
	}

	// Expect ','
	if !p.expectPeek(lexer.COMMA) {
		p.report("PAR_ROUTE_COMMA",
			"@route expects two arguments: method and path",
			"Use @route(\"POST\", \"/path\")")
		return nil
	}

	// Expect string literal for path
	if !p.expectPeek(lexer.STRING) {
		p.report("PAR_ROUTE_PATH",
			"@route expects a string literal for path",
			"Use @route(\"POST\", \"/path\")")
		return nil
	}
	path := p.curToken.Literal

	// Validate path starts with /
	if len(path) == 0 || path[0] != '/' {
		p.report("PAR_ROUTE_PATH_SLASH",
			fmt.Sprintf("route path must start with '/', got %q", path),
			"Use @route(\"POST\", \"/api/v1/endpoint\")")
		return nil
	}

	// Expect ')'
	if !p.expectPeek(lexer.RPAREN) {
		return nil
	}

	return &ast.Annotation{
		Name: "route",
		Args: []ast.Expr{
			&ast.Literal{Kind: ast.StringLit, Value: method, Pos: pos},
			&ast.Literal{Kind: ast.StringLit, Value: path, Pos: pos},
		},
		Pos: pos,
	}
}

// parseMCPNameAnnotation parses @mcp_name("toolName") into an Annotation.
// Expects the parser to be AT the 'mcp_name' identifier.
func (p *Parser) parseMCPNameAnnotation(pos ast.Pos) *ast.Annotation {
	// Consume 'mcp_name', expect '('
	if !p.expectPeek(lexer.LPAREN) {
		return nil
	}

	// Expect string literal for tool name
	if !p.expectPeek(lexer.STRING) {
		p.report("PAR_MCP_NAME_ARG",
			"@mcp_name expects a string literal",
			"Use @mcp_name(\"toolName\")")
		return nil
	}
	toolName := p.curToken.Literal

	// Expect ')'
	if !p.expectPeek(lexer.RPAREN) {
		return nil
	}

	return &ast.Annotation{
		Name: "mcp_name",
		Args: []ast.Expr{
			&ast.Literal{Kind: ast.StringLit, Value: toolName, Pos: pos},
		},
		Pos: pos,
	}
}

// parseStringListAnnotation parses @name("a", "b", ...) with between min and
// max string-literal args (max < 0 = unbounded) into an Annotation. The parser
// stays syntactic: what the strings mean (MCP hint vocabulary, title rules) is
// checked at MCP registration, the same posture as @optional.
// Expects the parser to be AT the annotation identifier.
func (p *Parser) parseStringListAnnotation(pos ast.Pos, name string, min, max int, code, msg, hint string) *ast.Annotation {
	// The lexer reads "()" as one UNIT token, so an empty argument list never
	// arrives as LPAREN RPAREN.
	if min == 0 && p.peekTokenIs(lexer.UNIT) {
		p.nextToken() // at "()": an explicitly empty list
		return &ast.Annotation{Name: name, Pos: pos}
	}
	if !p.expectPeek(lexer.LPAREN) {
		return nil
	}
	var args []ast.Expr
	for {
		if !p.expectPeek(lexer.STRING) {
			p.report(code, msg, hint)
			return nil
		}
		args = append(args, &ast.Literal{Kind: ast.StringLit, Value: p.curToken.Literal, Pos: p.curPos()})
		if !p.peekTokenIs(lexer.COMMA) {
			break
		}
		p.nextToken() // at ','
	}
	if !p.expectPeek(lexer.RPAREN) {
		return nil
	}
	if len(args) < min || (max >= 0 && len(args) > max) {
		p.report(code, msg, hint)
		return nil
	}
	return &ast.Annotation{Name: name, Args: args, Pos: pos}
}

// parseOptionalAnnotation parses @optional("param", ...) into an Annotation
// with one string-literal arg per named parameter. It marks those params as
// not required on the MCP tool surface: an absent or null argument binds to
// the param type's zero value instead of being rejected. Whether each name is
// a real, zero-valuable param is checked at MCP registration, where the
// signature is known.
// Expects the parser to be AT the 'optional' identifier.
func (p *Parser) parseOptionalAnnotation(pos ast.Pos) *ast.Annotation {
	if !p.expectPeek(lexer.LPAREN) {
		return nil
	}
	var args []ast.Expr
	for {
		if !p.expectPeek(lexer.STRING) {
			p.report("PAR_OPTIONAL_ARG",
				"@optional expects one or more string-literal parameter names",
				"Use @optional(\"apiKey\") or @optional(\"apiKey\", \"requestId\")")
			return nil
		}
		args = append(args, &ast.Literal{Kind: ast.StringLit, Value: p.curToken.Literal, Pos: p.curPos()})
		if !p.peekTokenIs(lexer.COMMA) {
			break
		}
		p.nextToken() // at ','
	}
	if !p.expectPeek(lexer.RPAREN) {
		return nil
	}
	return &ast.Annotation{Name: "optional", Args: args, Pos: pos}
}

// parseTopLevelDecl parses a top-level declaration
func (p *Parser) parseTopLevelDecl() ast.Node {
	switch p.curToken.Type {
	case lexer.AT:
		// Parse annotations (may be multiple: @verify, @route, etc.)
		var annotations []*ast.Annotation
		for p.curTokenIs(lexer.AT) {
			ann := p.parseAnnotation()
			if ann != nil {
				annotations = append(annotations, ann)
			}
			p.nextToken() // move past ')' to next token (or next '@')
		}

		// The next token must begin a function declaration (export, pure, func)
		var fn *ast.FuncDecl
		switch p.curToken.Type {
		case lexer.EXPORT:
			p.nextToken()
			if p.curTokenIs(lexer.FUNC) || p.curTokenIs(lexer.PURE) {
				fn = p.parseFunctionDeclaration(false, true)
			} else {
				p.report("PAR_ATTR_REQUIRES_FUNC",
					"annotations must be followed by a function declaration",
					"Use @route(\"POST\", \"/path\") or @verify(depth: N) before 'func', 'export func', or 'pure func'")
				return nil
			}
		case lexer.PURE:
			if p.peekTokenIs(lexer.FUNC) {
				p.nextToken()
				fn = p.parseFunctionDeclaration(true, false)
			} else {
				p.report("PAR_ATTR_REQUIRES_FUNC",
					"annotations must be followed by a function declaration",
					"Use @route(\"POST\", \"/path\") or @verify(depth: N) before 'func', 'export func', or 'pure func'")
				return nil
			}
		case lexer.FUNC:
			fn = p.parseFunctionDeclaration(false, false)
		default:
			p.report("PAR_ATTR_REQUIRES_FUNC",
				"annotations must be followed by a function declaration",
				"Use @route(\"POST\", \"/path\") or @verify(depth: N) before 'func', 'export func', or 'pure func'")
			return nil
		}

		if fn != nil {
			fn.Annotations = annotations
			// Backward compat: extract VerifyDepth from @verify annotation
			if vAnn := fn.GetAnnotation("verify"); vAnn != nil && len(vAnn.Args) > 0 {
				if lit, ok := vAnn.Args[0].(*ast.Literal); ok && lit.Kind == ast.IntLit {
					depth := int(lit.Value.(int64))
					fn.VerifyDepth = &depth
				}
			}
		}
		return fn

	case lexer.EXPORT:
		// Handle export prefix
		p.nextToken()
		if p.curTokenIs(lexer.FUNC) || p.curTokenIs(lexer.PURE) {
			return p.parseFunctionDeclaration(false, true) // not pure yet, is export
		}
		if p.curTokenIs(lexer.TYPE) {
			return p.parseTypeDeclaration(true) // exported=true
		}
		if p.curStartsDialectTypeDecl() {
			return p.dialectTypeDeclError(p.curToken.Literal, p.peekToken.Literal, p.curPos(), p.curToken)
		}
		if p.curTokenIs(lexer.IMPORT) {
			// `export import` after the header: the same placement rule as a
			// plain import (re-exports are header lines, M-PKG-PARALLEL-AGENTS C1).
			node := p.reportMisplacedImport()
			p.skipTrailingAnnotations()
			return node
		}
		if p.curTokenIs(lexer.LET) {
			// Error: export let not supported
			err := NewParserError(
				"PAR_UNSUPPORTED_EXPORT_LET",
				p.curPos(),
				p.curToken,
				"export let is not supported; use export func instead",
				[]lexer.TokenType{lexer.FUNC},
				"Change 'export let' to 'export func' with explicit parameters",
			)
			p.errors = append(p.errors, err)
			return nil
		}
		// Error: export must be followed by func, type, or pure
		err := NewParserError(
			"PAR_EXPORT_REQUIRES_FUNC",
			p.curPos(),
			p.curToken,
			fmt.Sprintf("export must be followed by 'func', 'type' or (in the import header) 'import', got '%s'", p.curToken.Literal),
			[]lexer.TokenType{lexer.FUNC, lexer.PURE, lexer.TYPE, lexer.IMPORT},
			"Use 'export func name(...) { ... }', 'export type Name = ...' or 'export import module/path (Name)'",
		)
		p.errors = append(p.errors, err)
		return nil
	case lexer.EXTERN:
		// `extern [pure] func` parses so the elaborator can reject it with
		// EXT004 at the declaration (#2390): no engine runs extern functions.
		externPos := p.curPos() // EXT004 points at the 'extern' keyword
		if p.peekTokenIs(lexer.FUNC) {
			p.nextToken() // consume 'extern'
			return p.parseExternFunctionDeclaration(externPos, false)
		}
		if p.peekTokenIs(lexer.PURE) {
			p.nextToken() // consume 'extern'
			if p.peekTokenIs(lexer.FUNC) {
				p.nextToken() // consume 'pure'
				return p.parseExternFunctionDeclaration(externPos, true)
			}
		}
		// Error: extern must be followed by func
		err := NewParserError(
			"PAR_EXTERN_REQUIRES_FUNC",
			p.curPos(),
			p.curToken,
			"extern must be followed by 'func'",
			[]lexer.TokenType{lexer.FUNC},
			"extern functions are not supported (no engine runs them): write the function in AILANG with 'func', or use a std function or an effect",
		)
		p.errors = append(p.errors, err)
		return nil
	case lexer.PURE:
		// Check if it's a pure function declaration
		if p.peekTokenIs(lexer.FUNC) {
			p.nextToken()                                  // consume 'pure'
			return p.parseFunctionDeclaration(true, false) // is pure, not export yet
		}
		// Otherwise treat as expression
		return p.parseExpression(LOWEST)
	case lexer.FUNC:
		return p.parseFunctionDeclaration(false, false) // not pure, not export
	case lexer.TYPE:
		return p.parseTypeDeclaration(false) // exported=false
	case lexer.IMPORT:
		// #325: An `import` at declaration level means imports were placed AFTER
		// a non-import declaration (the ParseFile import loop only consumes a
		// leading run of imports). The old behaviour fell through to
		// parseExpression → PAR_NO_PREFIX_PARSE ("unexpected token in expression:
		// import"), which never stated the rule and cost whole benchmark cells to
		// failed self-repair. Emit a single fix-carrying placement diagnostic and
		// consume the whole import so we don't cascade into further errors.
		return p.reportMisplacedImport()
	case lexer.MODULE:
		// M-PROMPT-FOOTGUNS: A `module` token at declaration level means the file
		// has a second/misplaced module declaration (the valid leading module is
		// consumed directly by ParseFile). The old behaviour fell through to
		// parseExpression → PAR_NO_PREFIX_PARSE ("unexpected token in expression:
		// module") + a PAR_UNEXPECTED_TOKEN cascade, which never stated the
		// one-module-per-file rule. Emit a single coded, fix-carrying diagnostic
		// (MOD002 duplicate / PAR_MODULE_PLACEMENT misplaced) and consume the whole
		// module declaration so we don't cascade into further errors.
		return p.reportMisplacedModule()
	case lexer.CLASS:
		return p.parseClassDeclaration()
	case lexer.INSTANCE:
		return p.parseInstanceDeclaration()
	case lexer.TEST:
		return p.parseTestDecl()
	case lexer.PROPERTY:
		return p.parsePropertyDecl()
	case lexer.IDENT:
		// Check for contextual keywords that look like identifiers
		if p.curToken.Literal == "test" {
			return p.parseTestDecl()
		}
		if p.curToken.Literal == "property" {
			return p.parsePropertyDecl()
		}
		// Otherwise continue with normal IDENT handling
		// Detect JavaScript/Python patterns that AIs commonly generate
		if p.curToken.Literal == "const" {
			p.errors = append(p.errors, p.constKeywordError(""))
			return nil
		}
		// PAR023 (#539): wrong-dialect top-level `data`/`enum`/`struct` type declarations.
		if p.curStartsDialectTypeDecl() {
			return p.dialectTypeDeclError(p.curToken.Literal, p.peekToken.Literal, p.curPos(), p.curToken)
		}
		// Check for bare assignment (Python-style: x = y without let)
		if p.peekTokenIs(lexer.ASSIGN) {
			p.errors = append(p.errors, p.bareAssignmentError(p.curToken.Literal))
			return nil
		}
		// Otherwise treat as expression
		expr := p.parseExpression(LOWEST)

		// S-CALL0: Check for statement-level zero-arg call pattern: f()
		// The lexer tokenizes () as a single UNIT token when there's no space.
		// If we just parsed an identifier and peekToken is UNIT, this is f()
		if ident, ok := expr.(*ast.Identifier); ok {
			if p.peekTokenIs(lexer.UNIT) {
				// Detected f() pattern: identifier followed by () unit literal
				// This should be a zero-arg function call, not an identifier followed by unit
				p.nextToken() // advance to UNIT token

				// Check strict mode
				if p.strictSyntaxMode {
					p.reportSugarError("CALL0", "f()", "f (())")
					return expr // Return identifier unchanged
				}

				// Create call expression with unit argument
				p.sugarUsed = true
				call := &ast.FuncCall{
					Func: ident,
					Args: []ast.Expr{
						&ast.Literal{
							Kind:  ast.UnitLit,
							Value: nil,
							Pos:   p.curPos(),
						},
					},
					Pos: ident.Pos,
				}
				return call
			}
		}

		return expr
	default:
		// Try to parse as an expression (for script-style files)
		expr := p.parseExpression(LOWEST)

		// S-CALL0: Check for statement-level zero-arg call pattern: f()
		if ident, ok := expr.(*ast.Identifier); ok {
			if p.peekTokenIs(lexer.UNIT) {
				p.nextToken() // advance to UNIT token

				if p.strictSyntaxMode {
					p.reportSugarError("CALL0", "f()", "f (())")
					return expr
				}

				p.sugarUsed = true
				call := &ast.FuncCall{
					Func: ident,
					Args: []ast.Expr{
						&ast.Literal{
							Kind:  ast.UnitLit,
							Value: nil,
							Pos:   p.curPos(),
						},
					},
					Pos: ident.Pos,
				}
				return call
			}
		}

		return expr
	}
}
