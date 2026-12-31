package parser

import (
	"fmt"
	"strconv"
	"sync"

	"github.com/sunholo-data/ailang/internal/ast"
	"github.com/sunholo-data/ailang/internal/lexer"
)

var (
	blockContextMu     sync.Mutex
	blockContextDepths = map[*Parser]int{}
)

func (p *Parser) enterBlockContext() func() {
	blockContextMu.Lock()
	blockContextDepths[p]++
	blockContextMu.Unlock()
	return func() {
		blockContextMu.Lock()
		if blockContextDepths[p] <= 1 {
			delete(blockContextDepths, p)
		} else {
			blockContextDepths[p]--
		}
		blockContextMu.Unlock()
	}
}

func (p *Parser) inBlockContext() bool {
	blockContextMu.Lock()
	depth := blockContextDepths[p]
	blockContextMu.Unlock()
	return depth > 0
}

func (p *Parser) constKeywordError(varName string) *ParserError {
	if varName == "" {
		varName = "name"
	}
	useHint := fmt.Sprintf("Use: let %s = value in ...", varName)
	if p.inBlockContext() {
		useHint = fmt.Sprintf("Use: let %s = value; ... (or newline-separated inside { ... } blocks)", varName)
	}
	return NewSuggestionError(
		"PAR014",
		p.curPos(),
		p.curToken,
		"'const' keyword doesn't exist in AILANG (JavaScript/TypeScript pattern detected)",
		[]string{
			useHint,
			"Note: All bindings in AILANG are immutable by default",
		},
		"https://ailang.sunholo.com/docs/reference/language-syntax",
	)
}

func (p *Parser) bareAssignmentError(varName string) *ParserError {
	useHint := "Use: let name = value in ..."
	if varName != "" {
		useHint = fmt.Sprintf("Use: let %s = ... in", varName)
	}
	if p.inBlockContext() {
		target := varName
		if target == "" {
			target = "name"
		}
		useHint = fmt.Sprintf("Use: let %s = value; ... (or newline-separated inside { ... } blocks)", target)
	}
	return NewSuggestionError(
		"PAR015",
		p.curPos(),
		p.curToken,
		"bare assignment not supported (missing 'let' keyword)",
		[]string{
			useHint,
			"AILANG requires 'let' keyword for bindings",
		},
		"https://ailang.sunholo.com/docs/reference/language-syntax",
	)
}

// ParserError represents a structured parser error with fix suggestions
type ParserError struct {
	Code          string
	Message       string
	Pos           ast.Pos
	NearToken     lexer.Token
	Expected      []lexer.TokenType
	Fix           string // Deprecated: use Suggestions instead
	Suggestions   []string
	HelpURL       string
	Confidence    float64
	SourceExcerpt string // Compact 3-line source window attached to primary error only
}

func (e *ParserError) Error() string {
	msg := fmt.Sprintf("%s at %s: %s", e.Code, e.Pos, e.Message)
	if e.SourceExcerpt != "" {
		msg += "\n" + e.SourceExcerpt
	}

	// Add suggestions if available
	if len(e.Suggestions) > 0 {
		msg += "\n\nDid you mean one of these?"
		for _, suggestion := range e.Suggestions {
			msg += "\n  " + suggestion
		}
	} else if e.Fix != "" {
		// Backward compatibility with single Fix field
		msg += "\n\nSuggestion: " + e.Fix
	}

	// Add help URL if available
	if e.HelpURL != "" {
		msg += "\n\nSee: " + e.HelpURL
	}

	return msg
}

// NewParserError creates a structured parser error with fix suggestion
func NewParserError(code string, pos ast.Pos, nearToken lexer.Token, message string, expected []lexer.TokenType, fix string) *ParserError {
	return &ParserError{
		Code:       code,
		Message:    message,
		Pos:        pos,
		NearToken:  nearToken,
		Expected:   expected,
		Fix:        fix,
		Confidence: 0.85, // Default confidence for parser fixes
	}
}

// NewSuggestionError creates a parser error with multiple suggestions and optional help URL
func NewSuggestionError(code string, pos ast.Pos, nearToken lexer.Token, message string, suggestions []string, helpURL string) *ParserError {
	return &ParserError{
		Code:        code,
		Message:     message,
		Pos:         pos,
		NearToken:   nearToken,
		Suggestions: suggestions,
		HelpURL:     helpURL,
		Confidence:  0.85,
	}
}

// report is a convenience helper for adding structured errors to the parser
func (p *Parser) report(code string, message string, fix string) {
	err := NewParserError(code, p.curPos(), p.curToken, message, nil, fix)
	p.errors = append(p.errors, err)
}

// reportExpected is a convenience helper for "expected X, got Y" errors
func (p *Parser) reportExpected(expected lexer.TokenType, fix string) {
	message := fmt.Sprintf("expected %s, got %s", expected, p.curToken.Type)
	err := NewParserError(
		"PAR_UNEXPECTED_TOKEN",
		p.curPos(),
		p.curToken,
		message,
		[]lexer.TokenType{expected},
		fix,
	)
	p.errors = append(p.errors, err)
}

func (p *Parser) peekError(t lexer.TokenType) {
	pos := ast.Pos{Line: p.peekToken.Line, Column: p.peekToken.Column, File: p.peekToken.File}

	// Check if peekToken is a reserved keyword when we expected IDENT
	if t == lexer.IDENT && lexer.IsReservedKeyword(p.peekToken.Literal) {
		p.errors = append(p.errors, reservedKeywordError(p.peekToken, "PAR_RESERVED_KEYWORD"))
		return
	}

	msg := fmt.Sprintf("expected next token to be %s, got %s instead",
		t, p.peekToken.Type)
	err := NewParserError(
		"PAR_UNEXPECTED_TOKEN",
		pos,
		p.peekToken,
		msg,
		[]lexer.TokenType{t},
		fmt.Sprintf("Add or correct the %s token", t),
	)
	p.errors = append(p.errors, err)
}

func (p *Parser) noPrefixParseFnError(t lexer.TokenType) {
	msg := fmt.Sprintf("unexpected token in expression: %s", t)
	fix := "This token cannot start an expression"

	// Detect "const" keyword (JavaScript/TypeScript pattern)
	if t == lexer.IDENT && p.curToken.Literal == "const" {
		p.errors = append(p.errors, p.constKeywordError(""))
		return
	}

	// Detect bare assignment (Python pattern): IDENT followed by ASSIGN
	if t == lexer.ASSIGN {
		p.errors = append(p.errors, p.bareAssignmentError(""))
		return
	}

	// Detect `;` in unexpected expression start position.
	if t == lexer.SEMICOLON {
		if p.inBlockContext() {
			err := NewSuggestionError(
				"PAR017",
				p.curPos(),
				p.curToken,
				"unexpected ';' where an expression was expected inside `{ ... }` block",
				[]string{
					"Provide a value expression before `;`, e.g. `{ let x = 1; x + 1 }`",
					"Statements inside `{ ... }` blocks are separated by `;` or newlines",
				},
				"https://ailang.sunholo.com/docs/reference/language-syntax",
			)
			p.errors = append(p.errors, err)
			return
		}
		err := NewSuggestionError(
			"PAR017",
			p.curPos(),
			p.curToken,
			"';' is only valid inside `{ ... }` block bodies, not in expression-body functions",
			[]string{
				"For expression-body functions, use `let .. in ..` chains (no `;`):",
				"    pure func f() -> int = let x = 1 in let y = 2 in x + y",
				"For block-body functions, wrap the body in `{ }` (uses `;`):",
				"    pure func f() -> int = { let x = 1; let y = 2; x + y }",
				"Pick ONE style per function — never mix `;` and `in`.",
			},
			"https://ailang.sunholo.com/docs/reference/language-syntax",
		)
		p.errors = append(p.errors, err)
		return
	}

	// Detect `|` in expression context — common confusion with bitwise OR.
	// M-AILANG-ERROR-QUALITY 2026-05-24 (iter 4): empirically observed that
	// LLM agents (especially gemma4:26b on dense_operator_program) write
	// `a | b` expecting bitwise OR, then thrash for 17+ turns. AILANG's `|`
	// is reserved for pattern alternatives in `match` only.
	if t == lexer.PIPE {
		err := NewSuggestionError(
			"PAR016",
			p.curPos(),
			p.curToken,
			"'|' is reserved for pattern alternatives in `match`, not a binary operator",
			[]string{
				"AILANG bitwise operators: & (AND), ^ (XOR), ~ (NOT), << (left shift), >> (right shift)",
				"AILANG has NO bitwise OR token — use De Morgan's law: ~(~a & ~b) computes (a | b)",
				"For logical OR on booleans: use ||",
				"For pattern alternatives: use inside a `match` arm, e.g. match x { 1 | 2 => ... }",
			},
			"https://ailang.sunholo.com/docs/reference/language-syntax",
		)
		p.errors = append(p.errors, err)
		return
	}

	// Enhanced context-aware hints for common delimiter issues
	if t == lexer.RBRACE || t == lexer.RPAREN || t == lexer.RBRACKET {
		fix = "Check for unmatched delimiters or missing expression"

		// Provide specific hints based on context
		if t == lexer.RBRACE {
			// Check if we're in a deeply nested construct
			delimDepth := len(globalDelimiterTracer.stack)
			if delimDepth > 0 {
				fix += fmt.Sprintf("\n\nContext: Inside nested construct (depth=%d)", delimDepth)
				fix += "\nHint: This may indicate a parser issue with deeply nested match expressions in blocks."
				fix += "\n      Try enabling DEBUG_DELIMITERS=1 to trace delimiter matching."
			} else {
				fix += "\n\nHint: Unexpected closing brace '}'."
				fix += "\n      - Check that all opening braces '{' have matching closing braces"
				fix += "\n      - Verify match expressions and block statements are properly closed"
			}
		} else if t == lexer.RPAREN {
			fix += "\n\nHint: Unexpected closing parenthesis ')'."
			fix += "\n      - Check that all opening parentheses '(' have matching closing ones"
			fix += "\n      - Verify function calls and tuple patterns are properly closed"
		} else if t == lexer.RBRACKET {
			fix += "\n\nHint: Unexpected closing bracket ']'."
			fix += "\n      - Check that all opening brackets '[' have matching closing ones"
			fix += "\n      - Verify list literals are properly closed"
		}

		fix += "\n\nSuggested workaround: Try simplifying nested constructs or using let bindings."
	} else if t == lexer.COMMA || t == lexer.FARROW {
		fix = `Unexpected "," or "=>" outside a match/call/list — check whether an extra "}" on the preceding line closed an outer match or block early.`
	}

	err := NewParserError(
		"PAR_NO_PREFIX_PARSE",
		p.curPos(),
		p.curToken,
		msg,
		nil,
		fix,
	)
	p.errors = append(p.errors, err)
}

// DefaultMaxErrors caps the number of real parse errors returned by Errors().
// Additional errors are collapsed into a single summary entry so the primary
// error is never drowned in a cascade.
const DefaultMaxErrors = 10

// compactErrors deduplicates repeated errors at the same source position
// (keeping the first root-cause error) and caps the slice at max real errors
// plus a concise summary entry when more were suppressed.
func compactErrors(raw []error, max int) []error {
	if len(raw) == 0 {
		return raw
	}
	type posKey struct {
		file string
		line int
		col  int
	}
	seenPos := make(map[posKey]bool, len(raw))
	deduped := make([]error, 0, len(raw))
	lastUnpos := ""
	for _, err := range raw {
		if err == nil {
			continue
		}
		if pe, ok := err.(*ParserError); ok && pe.Pos.Line > 0 {
			k := posKey{file: pe.Pos.File, line: pe.Pos.Line, col: pe.Pos.Column}
			if seenPos[k] {
				continue
			}
			seenPos[k] = true
			lastUnpos = ""
			deduped = append(deduped, err)
			continue
		}
		msg := err.Error()
		if msg != "" && msg == lastUnpos {
			continue
		}
		lastUnpos = msg
		deduped = append(deduped, err)
	}
	if max > 0 && len(deduped) > max {
		suppressed := len(deduped) - max
		out := make([]error, max+1)
		copy(out, deduped[:max])
		out[max] = fmt.Errorf("... and %d more parse error(s) suppressed", suppressed)
		return out
	}
	return deduped
}

// Errors returns deduplicated, capped parser errors, attaching a compact 3-line
// source excerpt to the primary (first) ParserError when lexer source is available.
func (p *Parser) Errors() []error {
	out := compactErrors(p.errors, DefaultMaxErrors)
	if p.l != nil {
		for _, err := range out {
			if pe, ok := err.(*ParserError); ok {
				if pe.SourceExcerpt == "" && pe.Pos.Line > 0 {
					pe.SourceExcerpt = p.l.FormatSourceWindow(pe.Pos.Line, pe.Pos.Column)
				}
				break
			}
		}
	}
	return out
}

// reservedKeywordError shares cause, alternatives and position across name sites.
// paramNameError is PAR_PARAM_NAME: a function or lambda parameter that is not
// `name` or `name: Type` (M-V1-VERIFICATION-HONESTY M4).
func paramNameError(token lexer.Token) *ParserError {
	pos := ast.Pos{Line: token.Line, Column: token.Column, File: token.File}
	shown := token.Literal
	if token.Type == lexer.STRING {
		shown = strconv.Quote(shown) // the token holds the unquoted text, which reads like a name
	}
	return NewSuggestionError("PAR_PARAM_NAME", pos, token,
		fmt.Sprintf("parameter must be a name, got `%s`", shown),
		[]string{
			"Write the parameter as `name` or `name: Type`",
			"Write `_: ()` (or `()`) for an ignored unit parameter",
			"AILANG has no pattern parameters: match on the argument in the body instead",
		}, "")
}

func reservedKeywordError(token lexer.Token, code string) *ParserError {
	suggestions := []string{
		fmt.Sprintf("Use a different name instead of '%s'", token.Literal),
		fmt.Sprintf("'%s' is a reserved keyword in AILANG", token.Literal),
	}
	switch token.Type {
	case lexer.EXISTS:
		suggestions = append(suggestions, "'exists' is reserved for existential types (future feature)", "Try: let found = ... or let doesExist = ...")
	case lexer.FORALL:
		suggestions = append(suggestions, "'forall' is reserved for universal type quantification")
	case lexer.IF, lexer.THEN, lexer.ELSE:
		suggestions = append(suggestions, "Control flow keywords cannot be used as names")
	case lexer.MATCH:
		suggestions = append(suggestions, "Pattern matching keywords cannot be used as names")
	case lexer.WITH:
		suggestions = append(suggestions, "'with' supports PAR019 dialect detection and is reserved for planned effect-handler syntax (design_docs/planned/v1_1_0/m-effect-handlers.md)", "Try: using, given, or w")
	case lexer.SEND, lexer.RECV, lexer.TIMEOUT:
		suggestions = append(suggestions, "Reserved for the planned CSP/session-types lane (design_docs/planned/v1_1_0/m-csp-session-types.md)", "Try: tx, rx, deadline, or expires")
	case lexer.CHANNEL, lexer.SPAWN, lexer.PARALLEL, lexer.SELECT:
		suggestions = append(suggestions, "Reserved for the planned concurrency lane", "Try: chan, fork, concurrent, or pick")
	case lexer.ASSERT:
		suggestions = append(suggestions, "Reserved for the planned assertion builtin", "Try: check or verify")
	case lexer.INVARIANT:
		suggestions = append(suggestions,
			"'invariant' is reserved and not implemented",
			"For contracts, use requires (entry) or ensures (exit) instead")
	}
	pos := ast.Pos{Line: token.Line, Column: token.Column, File: token.File}
	return NewSuggestionError(code, pos, token,
		fmt.Sprintf("expected identifier, got reserved keyword '%s'", token.Literal),
		suggestions, "https://ailang.sunholo.com/docs/reference/reserved-keywords")
}
