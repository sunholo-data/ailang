package lsp

import (
	"context"
	"sort"

	"github.com/sunholo-data/ailang/internal/ast"
	"github.com/sunholo-data/ailang/internal/lexer"
	"go.lsp.dev/protocol"
)

// DocumentSymbol implements LSP textDocument/documentSymbol. Returns a
// hierarchical list of top-level symbols in the document: functions,
// algebraic-data types (with constructors as children), record types
// (with fields as children), and type classes.
//
// Imports are intentionally omitted (clutter; LSP outline is meant for
// navigation, not for documenting dependencies — that's what the doc
// header is for).
//
// MVP scope per design doc Decision 1: emits FuncDecl, TypeDecl
// (Algebraic+Record), TypeClass. Top-level let bindings would also be
// emittable but AILANG modules don't conventionally use them; defer if
// needed.
func (s *Server) DocumentSymbol(_ context.Context, params *protocol.DocumentSymbolParams) ([]interface{}, error) {
	if params == nil {
		return nil, nil
	}
	if !s.initialized.Load() {
		return nil, nil
	}

	docURI := params.TextDocument.URI
	v, ok := s.docs.Load(docURI)
	if !ok {
		return nil, nil
	}
	src, _ := v.(string)
	if src == "" {
		return nil, nil
	}

	path := uriToPath(docURI)
	file := parseFileForLSP(path, src)
	if file == nil {
		return nil, nil
	}
	toks := lexTokens(path, src)

	out := make([]interface{}, 0)

	// Functions.
	for _, fd := range file.Funcs {
		if fd == nil {
			continue
		}
		out = append(out, funcDeclSymbol(src, toks, fd))
	}

	// Type decls (ADTs, records) and type classes live on Statements.
	// f.Decls is deprecated and overlaps; skip it to avoid duplication.
	for _, n := range file.Statements {
		switch d := n.(type) {
		case *ast.TypeDecl:
			out = append(out, typeDeclSymbol(src, toks, d))
		case *ast.TypeClass:
			out = append(out, typeClassSymbol(src, toks, d))
		}
	}

	return out, nil
}

func funcDeclSymbol(src string, toks []lexer.Token, fd *ast.FuncDecl) protocol.DocumentSymbol {
	// Relocate from the keyword position (where the parser anchors
	// FuncDecl.Pos) to the actual function name.
	pos := relocateIdentPos(src, toks, fd.Pos, fd.Name)
	rng := nameRange(pos.Line, pos.Column, fd.Name)
	return protocol.DocumentSymbol{
		Name:           fd.Name,
		Kind:           protocol.SymbolKindFunction,
		Range:          rng,
		SelectionRange: rng,
	}
}

func typeDeclSymbol(src string, toks []lexer.Token, td *ast.TypeDecl) protocol.DocumentSymbol {
	pos := relocateIdentPos(src, toks, td.Pos, td.Name)
	rng := nameRange(pos.Line, pos.Column, td.Name)

	sym := protocol.DocumentSymbol{
		Name:           td.Name,
		Kind:           protocol.SymbolKindClass,
		Range:          rng,
		SelectionRange: rng,
	}

	switch def := td.Definition.(type) {
	case *ast.AlgebraicType:
		if def != nil {
			// The parser sets Constructor.Pos to the delimiter after the
			// variant (the `|` after a nullary first variant, or `)` after
			// payload fields) rather than the constructor name token. Scan
			// the token stream after `=` at delimiter depth 0 to get exact
			// constructor name positions without matching payload types or
			// comments.
			candidates := adtConstructorPositions(toks, td.Pos)
			cursor := 0
			for _, ctor := range def.Constructors {
				if ctor == nil {
					continue
				}
				cPos, ok := matchNamedPos(candidates, &cursor, ctor.Name)
				if !ok {
					cPos = relocateIdentPos(src, toks, ctor.Pos, ctor.Name)
				}
				cRng := nameRange(cPos.Line, cPos.Column, ctor.Name)
				sym.Children = append(sym.Children, protocol.DocumentSymbol{
					Name:           ctor.Name,
					Kind:           protocol.SymbolKindConstructor,
					Range:          cRng,
					SelectionRange: cRng,
				})
			}
		}
	case *ast.RecordType:
		if def != nil {
			// The parser sets RecordField.Pos to the end of the field's type
			// rather than the field name token. Scan the token stream inside
			// the record's `{ ... }` at delimiter depth 0 to get exact field
			// name positions.
			candidates := recordFieldPositions(toks, td.Pos)
			cursor := 0
			for _, field := range def.Fields {
				if field == nil {
					continue
				}
				fPos, ok := matchNamedPos(candidates, &cursor, field.Name)
				if !ok {
					fPos = relocateIdentPos(src, toks, field.Pos, field.Name)
				}
				fRng := nameRange(fPos.Line, fPos.Column, field.Name)
				sym.Children = append(sym.Children, protocol.DocumentSymbol{
					Name:           field.Name,
					Kind:           protocol.SymbolKindField,
					Range:          fRng,
					SelectionRange: fRng,
				})
			}
		}
	}
	return sym
}

func typeClassSymbol(src string, toks []lexer.Token, tc *ast.TypeClass) protocol.DocumentSymbol {
	// Relocate from the keyword position (if anchored at `class`) to the
	// actual type class name.
	pos := relocateIdentPos(src, toks, tc.Pos, tc.Name)
	rng := nameRange(pos.Line, pos.Column, tc.Name)
	return protocol.DocumentSymbol{
		Name:           tc.Name,
		Kind:           protocol.SymbolKindInterface,
		Range:          rng,
		SelectionRange: rng,
	}
}

type namedTokenPos struct {
	name string
	pos  ast.Pos
}

// lexTokens tokenizes src using AILANG's lexer, which skips whitespace and
// comments and reports 1-indexed Line/Column matching ast.Pos.
func lexTokens(path, src string) []lexer.Token {
	l := lexer.New(src, path)
	var toks []lexer.Token
	for {
		tok := l.NextToken()
		if tok.Type == lexer.EOF {
			break
		}
		toks = append(toks, tok)
	}
	return toks
}

func tokenIndexAt(toks []lexer.Token, pos ast.Pos) int {
	if pos.Line <= 0 || pos.Column <= 0 || len(toks) == 0 {
		return -1
	}
	i := sort.Search(len(toks), func(i int) bool {
		return toks[i].Line > pos.Line || (toks[i].Line == pos.Line && toks[i].Column >= pos.Column)
	})
	if i >= len(toks) {
		return -1
	}
	return i
}

func findTokenTypeAfter(toks []lexer.Token, start int, typ lexer.TokenType) int {
	if start < 0 {
		return -1
	}
	for i := start; i < len(toks); i++ {
		if toks[i].Type == typ {
			return i
		}
	}
	return -1
}

func findIdentTokenAfter(toks []lexer.Token, pos ast.Pos, name string) (ast.Pos, bool) {
	start := tokenIndexAt(toks, pos)
	if start < 0 {
		return ast.Pos{}, false
	}
	for i := start; i < len(toks); i++ {
		if toks[i].Type == lexer.IDENT && toks[i].Literal == name {
			return ast.Pos{Line: toks[i].Line, Column: toks[i].Column}, true
		}
	}
	return ast.Pos{}, false
}

func relocateIdentPos(src string, toks []lexer.Token, pos ast.Pos, name string) ast.Pos {
	if name == "" {
		return pos
	}
	if found, ok := findIdentTokenAfter(toks, pos, name); ok {
		return found
	}
	if line, col, ok := findIdentAfter(src, pos.Line, pos.Column, name); ok {
		return ast.Pos{Line: line, Column: col}
	}
	return pos
}

func matchNamedPos(candidates []namedTokenPos, cursor *int, name string) (ast.Pos, bool) {
	for i := *cursor; i < len(candidates); i++ {
		if candidates[i].name == name {
			*cursor = i + 1
			return candidates[i].pos, true
		}
	}
	return ast.Pos{}, false
}

// adtConstructorPositions scans the token stream of a TypeDecl starting at
// tdPos, finds `=`, skips an optional leading `|`, and records each
// top-level constructor identifier separated by `|` at delimiter depth 0.
func adtConstructorPositions(toks []lexer.Token, tdPos ast.Pos) []namedTokenPos {
	start := tokenIndexAt(toks, tdPos)
	eq := findTokenTypeAfter(toks, start, lexer.ASSIGN)
	if eq < 0 {
		return nil
	}
	i := eq + 1
	if i < len(toks) && toks[i].Type == lexer.PIPE {
		i++
	}

	var out []namedTokenPos
	parenDepth, bracketDepth, braceDepth := 0, 0, 0
	wantVariant := true

	for ; i < len(toks); i++ {
		tok := toks[i]
		if parenDepth > 0 || bracketDepth > 0 || braceDepth > 0 {
			switch tok.Type {
			case lexer.LPAREN:
				parenDepth++
			case lexer.RPAREN:
				if parenDepth > 0 {
					parenDepth--
				}
			case lexer.LBRACKET:
				bracketDepth++
			case lexer.RBRACKET:
				if bracketDepth > 0 {
					bracketDepth--
				}
			case lexer.LBRACE:
				braceDepth++
			case lexer.RBRACE:
				if braceDepth > 0 {
					braceDepth--
				}
			}
			continue
		}

		if wantVariant {
			if tok.Type == lexer.IDENT {
				out = append(out, namedTokenPos{
					name: tok.Literal,
					pos:  ast.Pos{Line: tok.Line, Column: tok.Column},
				})
				wantVariant = false
			} else if tok.Type != lexer.PIPE {
				break
			}
			continue
		}

		switch tok.Type {
		case lexer.PIPE:
			wantVariant = true
		case lexer.LPAREN:
			parenDepth++
		case lexer.LBRACKET:
			bracketDepth++
		case lexer.LBRACE:
			braceDepth++
		default:
			return out
		}
	}
	return out
}

// recordFieldPositions scans the token stream of a record TypeDecl starting
// at tdPos, finds `=` followed by `{`, and records each top-level field name
// (any token immediately preceding `:`) at delimiter depth 0 inside `{ ... }`.
func recordFieldPositions(toks []lexer.Token, tdPos ast.Pos) []namedTokenPos {
	start := tokenIndexAt(toks, tdPos)
	eq := findTokenTypeAfter(toks, start, lexer.ASSIGN)
	if eq < 0 {
		return nil
	}
	lbrace := findTokenTypeAfter(toks, eq+1, lexer.LBRACE)
	if lbrace < 0 {
		return nil
	}

	var out []namedTokenPos
	parenDepth, bracketDepth, braceDepth := 0, 0, 0
	wantField := true

	for i := lbrace + 1; i < len(toks); i++ {
		tok := toks[i]
		if parenDepth > 0 || bracketDepth > 0 || braceDepth > 0 {
			switch tok.Type {
			case lexer.LPAREN:
				parenDepth++
			case lexer.RPAREN:
				if parenDepth > 0 {
					parenDepth--
				}
			case lexer.LBRACKET:
				bracketDepth++
			case lexer.RBRACKET:
				if bracketDepth > 0 {
					bracketDepth--
				}
			case lexer.LBRACE:
				braceDepth++
			case lexer.RBRACE:
				if braceDepth > 0 {
					braceDepth--
				}
			}
			continue
		}

		if tok.Type == lexer.RBRACE {
			break
		}

		if wantField {
			if tok.Type == lexer.COMMA {
				continue
			}
			if i+1 < len(toks) && toks[i+1].Type == lexer.COLON {
				out = append(out, namedTokenPos{
					name: tok.Literal,
					pos:  ast.Pos{Line: tok.Line, Column: tok.Column},
				})
				wantField = false
				i++ // skip ':'
			}
			continue
		}

		switch tok.Type {
		case lexer.COMMA:
			wantField = true
		case lexer.LPAREN:
			parenDepth++
		case lexer.LBRACKET:
			bracketDepth++
		case lexer.LBRACE:
			braceDepth++
		}
	}
	return out
}

// nameRange builds a Range that covers a 1-indexed line/col + name length,
// translated to LSP's 0-indexed positions.
func nameRange(line, col int, name string) protocol.Range {
	startLine := uint32(max0(line - 1))
	startCol := uint32(max0(col - 1))
	endCol := startCol + uint32(len(name))
	return protocol.Range{
		Start: protocol.Position{Line: startLine, Character: startCol},
		End:   protocol.Position{Line: startLine, Character: endCol},
	}
}
