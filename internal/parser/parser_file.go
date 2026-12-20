package parser

import (
	"fmt"
	"strings"

	"github.com/sunholo-data/ailang/internal/ast"
	"github.com/sunholo-data/ailang/internal/errors"
	"github.com/sunholo-data/ailang/internal/lexer"
)

// ParseFile parses a complete AILANG source file
func (p *Parser) ParseFile() (file *ast.File) {
	// Add panic recovery to convert panics to parser errors
	defer func() {
		if r := recover(); r != nil {
			// Convert panic to parser error
			var msg string
			if err, ok := r.(error); ok {
				msg = err.Error()
			} else {
				msg = fmt.Sprintf("%v", r)
			}

			p.errors = append(p.errors, NewParserError(
				errors.PAR999, // Generic parser panic code
				p.curPos(),
				p.curToken,
				fmt.Sprintf("parser panic: %s", msg),
				nil,
				"This is an internal parser error. Please report this issue."))

			// Return a minimal valid AST
			if file == nil {
				file = &ast.File{
					Decls:      []ast.Node{},
					Statements: []ast.Node{},
				}
			}
		}
	}()

	file = &ast.File{
		Pos: p.curPos(),
	}
	// Lowercase type declarations, wherever they are in the file, are types
	// at every use (#2211).
	p.declareLowerTypeNames()

	// Optional module declaration
	if p.curTokenIs(lexer.MODULE) {
		modPos := p.curPos()
		file.Module = p.parseModuleDecl()
		// Record the valid leading module so a later (misplaced) module token can
		// be reported as a genuine duplicate (MOD002). This is the ONLY place that
		// sets seenModule/firstModulePos/firstModulePath — the reportMisplacedModule
		// recovery path must never mutate them (state-isolation rule).
		p.seenModule = true
		p.firstModulePos = modPos
		if file.Module != nil {
			p.firstModulePath = file.Module.Path
		}
		p.nextToken()
	}

	// Import declarations, including re-exports (`export import M (names)`,
	// M-PKG-PARALLEL-AGENTS C1): EXPORT followed by IMPORT continues the
	// header; EXPORT followed by anything else ends it, as before.
	for p.curTokenIs(lexer.IMPORT) || (p.curTokenIs(lexer.EXPORT) && p.peekTokenIs(lexer.IMPORT)) {
		var imp *ast.ImportDecl
		if p.curTokenIs(lexer.EXPORT) {
			imp = p.parseReexportDecl()
		} else {
			imp = p.parseImportDecl()
		}
		if imp != nil {
			file.Imports = append(file.Imports, imp)
			p.importLowerTypeNames(imp)
		}
		p.nextToken()
	}

	// Export declarations (standalone export list)
	if p.curTokenIs(lexer.EXPORT) && p.peekTokenIs(lexer.LBRACE) {
		p.parseExportList()
		p.nextToken()
	}

	// Top-level declarations
	for !p.curTokenIs(lexer.EOF) {
		startWasDecl := isTopLevelDeclStart(p.curToken.Type)
		errCountBefore := len(p.errors)
		if decl := p.parseTopLevelDecl(); decl != nil {
			// M-SYNTAX-ERGONOMICS-V2 E6: allow an optional trailing ';' after
			// top-level `let` bindings (e.g. `let MOD = 1000000007;`).
			switch decl.(type) {
			case *ast.Let, *ast.LetPattern, *ast.LetRec:
				if p.peekTokenIs(lexer.SEMICOLON) {
					p.nextToken()
				}
			}
			// Separate functions from other statements
			if funcDecl, ok := decl.(*ast.FuncDecl); ok {
				file.Funcs = append(file.Funcs, funcDecl)
			} else {
				file.Statements = append(file.Statements, decl)
			}
			// Keep in Decls for backward compatibility
			file.Decls = append(file.Decls, decl)
		} else if startWasDecl && len(p.errors) > errCountBefore {
			p.synchronizeTopLevel()
		}
		if !p.curTokenIs(lexer.EOF) {
			p.nextToken()
		}
	}

	file.LowerTypeNames = p.lowerRefs
	return file
}

// isTopLevelDeclStart reports whether t can begin a top-level declaration.
// Used by synchronizeTopLevel to skip cascading debris after a failed decl.
func isTopLevelDeclStart(t lexer.TokenType) bool {
	switch t {
	case lexer.EXPORT, lexer.FUNC, lexer.PURE, lexer.TYPE,
		lexer.CLASS, lexer.INSTANCE, lexer.TEST, lexer.PROPERTY,
		lexer.EXTERN, lexer.IMPORT, lexer.MODULE, lexer.LET, lexer.LETREC:
		return true
	default:
		return false
	}
}

// synchronizeTopLevel advances until peekToken starts the next top-level
// declaration (or EOF), so the ParseFile loop's nextToken() lands directly on
// it instead of reporting cascading errors on every token in a broken decl.
func (p *Parser) synchronizeTopLevel() {
	for !p.curTokenIs(lexer.EOF) && !p.peekTokenIs(lexer.EOF) {
		if isTopLevelDeclStart(p.peekToken.Type) {
			return
		}
		p.nextToken()
	}
}

// parseModuleDecl parses a module declaration
func (p *Parser) parseModuleDecl() *ast.ModuleDecl {
	startPos := p.curPos()
	p.expectPeek(lexer.IDENT)

	// Build module path (e.g., "foo/bar")
	path := p.curToken.Literal
	for p.peekTokenIs(lexer.SLASH) {
		p.nextToken() // consume slash
		if !p.expectPeek(lexer.IDENT) {
			return nil
		}
		path += "/" + p.curToken.Literal
	}

	// Detect hyphens in module paths — common mistake since '-' is the subtraction operator.
	// e.g., "module sunholo/billing-entitlements" parses "billing" then hits MINUS.
	if p.peekTokenIs(lexer.MINUS) {
		// Consume the minus and the next ident to build the suggested fix
		suggested := path
		for p.peekTokenIs(lexer.MINUS) {
			p.nextToken() // consume MINUS
			if p.peekTokenIs(lexer.IDENT) {
				p.nextToken() // consume the ident after hyphen
				suggested += "_" + p.curToken.Literal
			}
			// Continue consuming slash/ident segments after the hyphenated part
			for p.peekTokenIs(lexer.SLASH) {
				p.nextToken() // consume slash
				if p.peekTokenIs(lexer.IDENT) {
					p.nextToken()
					suggested += "/" + p.curToken.Literal
				}
			}
		}
		err := NewSuggestionError(
			"PAR_HYPHEN_IN_MODULE",
			p.curPos(),
			p.curToken,
			fmt.Sprintf("hyphens in module paths are parsed as subtraction (in '%s')", path),
			[]string{
				fmt.Sprintf("Use underscores instead: module %s", suggested),
				"Hyphens are OK in directory names, just not in module declarations",
			},
			"https://ailang.sunholo.com/docs/reference/language-syntax",
		)
		p.errors = append(p.errors, err)
		return nil
	}

	endPos := p.curPos()
	return &ast.ModuleDecl{
		Path: path,
		Pos:  startPos,
		Span: ast.Span{Start: startPos, End: endPos},
	}
}

// parseImportDecl parses an import declaration
func (p *Parser) parseImportDecl() *ast.ImportDecl {
	startPos := p.curPos()
	imp := &ast.ImportDecl{
		Pos: startPos,
	}

	p.nextToken() // consume 'import'

	// Detect JavaScript/ES6 pattern: "import X from 'Y'"
	if p.curTokenIs(lexer.IDENT) && p.peekTokenIs(lexer.IDENT) {
		// Check if next identifier is "from" (common JS pattern)
		if p.peekToken.Literal == "from" {
			p.errors = append(p.errors, NewSuggestionError(
				"IMP012_UNSUPPORTED_NAMESPACE",
				p.curPos(),
				p.curToken,
				"namespace imports not yet supported (JavaScript-style 'import X from Y' syntax)",
				[]string{
					"import std/net (httpRequest)     -- For HTTP requests",
					"import std/json (encode, decode) -- For JSON parsing",
					"import std/io (println)          -- For I/O operations",
				},
				"https://ailang.sunholo.com/docs/guides/module_execution",
			))
			return nil
		}
	}

	// Parse import path - can be string or path segments: ./relative, ../parent, std/io
	if p.curTokenIs(lexer.STRING) {
		imp.Path = p.curToken.Literal
	} else {
		// Build path from segments: segment ("/" segment)*
		// segment = IDENT | "." | ".."
		path := ""

		// Handle leading dots for relative paths (./ and ../)
		if p.curTokenIs(lexer.DOTDOT) {
			path = ".."
			if p.peekTokenIs(lexer.SLASH) {
				p.nextToken() // consume slash
				path += "/"
				p.nextToken() // move to next segment
			}
		} else if p.curTokenIs(lexer.DOT) {
			path = "."
			// Check for ./ or ../
			if p.peekTokenIs(lexer.DOT) {
				p.nextToken()
				path = ".."
			}
			if p.peekTokenIs(lexer.SLASH) {
				p.nextToken() // consume slash
				path += "/"
				p.nextToken() // move to next segment
			}
		}

		// Parse path segments
		if p.curTokenIs(lexer.IDENT) {
			if path != "" && !strings.HasSuffix(path, "/") {
				path += "/"
			}
			path += p.curToken.Literal

			for p.peekTokenIs(lexer.SLASH) {
				p.nextToken() // consume slash
				p.nextToken() // move to next segment

				if p.curTokenIs(lexer.IDENT) {
					path += "/" + p.curToken.Literal
				} else if p.curTokenIs(lexer.DOTDOT) {
					path += "/.."
				} else if p.curTokenIs(lexer.DOT) {
					// Handle .. in middle of path
					if p.peekTokenIs(lexer.DOT) {
						p.nextToken()
						path += "/.."
					} else {
						path += "/."
					}
				} else {
					p.errors = append(p.errors, NewParserError(errors.IMP010, p.curPos(), p.curToken,
						"expected path segment after /",
						[]lexer.TokenType{lexer.IDENT},
						"Add path segment or remove trailing /"))
					return nil
				}
			}
		} else if path == "" {
			// No valid path found
			p.errors = append(p.errors, NewParserError(errors.IMP001, p.curPos(), p.curToken,
				"expected import path",
				[]lexer.TokenType{lexer.STRING, lexer.IDENT, lexer.DOT},
				"Provide a valid import path"))
			return nil
		}

		// Detect hyphens in import paths — common mistake since '-' is the subtraction operator.
		// e.g., "import pkg/sunholo/billing-store/core" stops at "billing" then hits MINUS.
		if p.peekTokenIs(lexer.MINUS) {
			suggested := path
			for p.peekTokenIs(lexer.MINUS) {
				p.nextToken() // consume MINUS
				if p.peekTokenIs(lexer.IDENT) {
					p.nextToken()
					suggested += "_" + p.curToken.Literal
				}
				for p.peekTokenIs(lexer.SLASH) {
					p.nextToken()
					if p.peekTokenIs(lexer.IDENT) {
						p.nextToken()
						suggested += "/" + p.curToken.Literal
					}
				}
			}
			err := NewSuggestionError(
				"PAR_HYPHEN_IN_IMPORT",
				p.curPos(),
				p.curToken,
				fmt.Sprintf("hyphens in import paths are parsed as subtraction (in '%s')", path),
				[]string{
					fmt.Sprintf("Use underscores instead: import %s", suggested),
					"Hyphens are OK in directory names, just not in import paths",
				},
				"https://ailang.sunholo.com/docs/reference/language-syntax",
			)
			p.errors = append(p.errors, err)
			return nil
		}

		imp.Path = path
	}

	// Detect pkg/ prefix for external package imports
	if strings.HasPrefix(imp.Path, "pkg/") {
		imp.IsPackage = true
		// Extract package name (first two segments after pkg/): pkg/vendor/name/module → vendor/name
		rest := strings.TrimPrefix(imp.Path, "pkg/")
		parts := strings.SplitN(rest, "/", 3)
		if len(parts) >= 2 {
			imp.PackageName = parts[0] + "/" + parts[1]
		}
		// Keep pkg/ prefix in path — the loader uses it to route to PackageLoader
	}

	// Detect ./ prefix for intra-package relative imports
	if strings.HasPrefix(imp.Path, "./") {
		imp.IsRelative = true
		imp.RelativePath = strings.TrimPrefix(imp.Path, "./")
	}

	// Check for module aliasing: import std/list as List
	if p.peekTokenIs(lexer.AS) {
		p.nextToken() // consume 'as'
		p.nextToken() // move to alias identifier

		if !p.curTokenIs(lexer.IDENT) {
			p.errors = append(p.errors, NewParserError(errors.IMP001, p.curPos(), p.curToken,
				"expected module alias identifier after 'as'",
				[]lexer.TokenType{lexer.IDENT},
				"Provide a module alias: import std/list as List"))
			return nil
		}
		imp.ModuleAlias = p.curToken.Literal
	}

	// Check for selective imports: import module (symbol1, symbol2)
	// or: import module as Alias (symbol1, symbol2)
	if p.peekTokenIs(lexer.LPAREN) {
		p.nextToken() // consume (
		p.nextToken() // move to first symbol

		// Initialize SymbolAliases map if needed
		imp.SymbolAliases = make(map[string]string)

		for !p.curTokenIs(lexer.RPAREN) && !p.curTokenIs(lexer.EOF) {
			if p.curTokenIs(lexer.IDENT) {
				symbolName := p.curToken.Literal
				imp.Symbols = append(imp.Symbols, symbolName)
				imp.SymbolPos = append(imp.SymbolPos, p.curPos())

				// Check for symbol aliasing: symbol as alias
				if p.peekTokenIs(lexer.AS) {
					p.nextToken() // consume 'as'
					p.nextToken() // move to alias identifier

					if !p.curTokenIs(lexer.IDENT) {
						p.errors = append(p.errors, NewParserError(errors.IMP001, p.curPos(), p.curToken,
							"expected symbol alias identifier after 'as'",
							[]lexer.TokenType{lexer.IDENT},
							"Provide a symbol alias: import std/string (length as stringLength)"))
						return nil
					}
					imp.SymbolAliases[symbolName] = p.curToken.Literal
				}
			}

			if p.peekTokenIs(lexer.COMMA) {
				p.nextToken() // consume comma
				p.nextToken() // move to next symbol
			} else {
				break
			}
		}

		if !p.expectPeek(lexer.RPAREN) {
			return nil
		}
	} else if imp.ModuleAlias == "" {
		// No module alias and no selective imports - require one or the other
		p.errors = append(p.errors, NewParserError("IMP012_UNSUPPORTED_NAMESPACE", p.curPos(), p.curToken,
			"namespace imports not yet supported",
			[]lexer.TokenType{lexer.LPAREN, lexer.AS},
			"Use selective import: import module/path (symbol1, symbol2)\nOr module alias: import std/list as List"))
		return nil
	}
	// If ModuleAlias is set but no selective imports, that's valid (creates qualified namespace)

	endPos := p.curPos()
	imp.Span = ast.Span{Start: startPos, End: endPos}
	return imp
}

// reportMisplacedImport emits PAR_IMPORT_PLACEMENT for an `import` encountered at
// declaration level (i.e. after a non-import top-level declaration has been
// parsed). See #325: the message states the placement rule and carries the
// concrete fix, replacing the old opaque PAR_NO_PREFIX_PARSE cascade for this
// token. It then consumes the whole import statement so parsing can continue
// cleanly — exactly one placement error per misplaced import, and no cascading
// no-prefix-parse errors.
//
// Design choice (documented in m-diagnostic-coverage): one placement error per
// misplaced import (not a single collapsed error), so each offending line is
// pointed at individually — matching how models read per-line compiler output.
func (p *Parser) reportMisplacedImport() ast.Node {
	err := NewSuggestionError(
		"PAR_IMPORT_PLACEMENT",
		p.curPos(),
		p.curToken,
		"imports must appear immediately after the module declaration",
		[]string{
			"move this import above the first type/func declaration",
		},
		"https://ailang.sunholo.com/docs/guides/module_execution",
	)
	p.errors = append(p.errors, err)

	// Consume the whole import statement using the existing import parser, but
	// discard any errors it emits internally — we've already reported the one
	// diagnostic that matters, and we don't want the placement error to turn into
	// a cascade of import-internal complaints. parseImportDecl leaves the cursor
	// AT the last token of the import (parser convention), so the ParseFile loop's
	// nextToken() advances correctly to the following declaration.
	errCountBefore := len(p.errors)
	_ = p.parseImportDecl()
	if len(p.errors) > errCountBefore {
		p.errors = p.errors[:errCountBefore]
	}

	return nil
}

// reportMisplacedModule emits a coded, fix-carrying diagnostic for a `module`
// token encountered at declaration level (i.e. anywhere other than the file's
// first declaration, which ParseFile consumes directly). Today such a token
// falls through parseTopLevelDecl's switch into expression parsing, producing
// the opaque PAR_NO_PREFIX_PARSE + PAR_UNEXPECTED_TOKEN cascade with no rule
// statement — mirroring the pre-#325 misplaced-import footgun.
//
// Two variants, mirroring the module system's registry semantics:
//   - a VALID leading module was already seen  → this is a genuine DUPLICATE →
//     errors.MOD002 ("multiple module declarations in single file"), naming both
//     paths and the first module's position.
//   - no leading module was seen (module-less file with a late module) → the
//     module is MISPLACED, not duplicated → PAR_MODULE_PLACEMENT.
//
// State-isolation rule (gemini's error-recovery fix): this recovery path MUST
// NOT set seenModule/firstModulePos/firstModulePath. Only ParseFile's valid
// leading-module branch sets them. Otherwise a module-less file with two late
// modules would flip seenModule on the first recovery and emit a false MOD002
// (referencing a non-existent "first module") for the second — instead of the
// correct PAR_MODULE_PLACEMENT for BOTH.
//
// Design choice (documented in m-diagnostic-coverage, mirrored from
// reportMisplacedImport): one diagnostic per offending declaration, so each
// offending line is pointed at individually — matching how models read per-line
// compiler output. The message text still states the "exactly one module per
// file" rule (the teaching payload).
func (p *Parser) reportMisplacedModule() ast.Node {
	pos := p.curPos()
	tok := p.curToken

	// Recover the offending module's path WITHOUT mutating module state, so we
	// can name it in the diagnostic and consume it for clean continuation.
	errCountBefore := len(p.errors)
	late := p.parseModuleDecl()
	// Truncate any errors parseModuleDecl appended — we've already reported (or
	// will report) the single diagnostic that matters; we don't want the
	// placement/duplicate error to cascade into module-internal complaints.
	if len(p.errors) > errCountBefore {
		p.errors = p.errors[:errCountBefore]
	}
	latePath := "<module>"
	if late != nil {
		latePath = late.Path
	}

	var err *ParserError
	if p.seenModule {
		// Genuine duplicate: a valid leading module already exists.
		err = NewSuggestionError(
			errors.MOD002,
			pos,
			tok,
			fmt.Sprintf("duplicate module declaration '%s' — AILANG requires exactly one module declaration per file (first module '%s' declared at %s)",
				latePath, p.firstModulePath, p.firstModulePos),
			[]string{
				"keep the single module declaration at the top and define all functions inside it (module-per-file, like Go packages — not Python modules)",
				"to model multiple namespaces, split into separate .ail files, one module declaration each",
			},
			"https://ailang.sunholo.com/docs/guides/module_execution",
		)
	} else {
		// Misplaced (module-less file with a late module).
		err = NewSuggestionError(
			"PAR_MODULE_PLACEMENT",
			pos,
			tok,
			"the module declaration must be the first declaration in the file",
			[]string{
				fmt.Sprintf("move 'module %s' above the other declarations at the top of the file", latePath),
			},
			"https://ailang.sunholo.com/docs/guides/module_execution",
		)
	}
	p.errors = append(p.errors, err)

	// parseModuleDecl leaves the cursor AT its last token (parser convention), so
	// the ParseFile loop's nextToken() advances correctly to the next declaration.
	return nil
}

// parseExportList parses a standalone export list: export { name1, name2 }
func (p *Parser) parseExportList() []string {
	var exports []string

	if !p.expectPeek(lexer.LBRACE) {
		return exports
	}
	p.nextToken() // move to first export

	for !p.curTokenIs(lexer.RBRACE) && !p.curTokenIs(lexer.EOF) {
		if p.curTokenIs(lexer.IDENT) {
			exports = append(exports, p.curToken.Literal)
		}

		if p.peekTokenIs(lexer.COMMA) {
			p.nextToken() // consume comma
			p.nextToken() // move to next export
		} else {
			break
		}
	}

	if !p.expectPeek(lexer.RBRACE) {
		return exports
	}

	// Store exports in File's metadata (we'll need to extend the File struct later)
	return exports
}
