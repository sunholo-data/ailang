package lsp

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/sunholo-data/ailang/internal/ast"
	"go.lsp.dev/protocol"
)

const symbolsFixture = `module fixture

type Color = Red | Green | Blue

export pure func describe(c: Color) -> string =
  match c {
    Red => "warm",
    Green => "natural",
    Blue => "cool"
  }
`

// TestDocumentSymbolReturnsFuncAndADT: the fixture has one FuncDecl and one
// ADT with 3 constructors. The outline should report both top-level
// symbols, with the ADT carrying 3 children.
func TestDocumentSymbolReturnsFuncAndADT(t *testing.T) {
	t.Parallel()
	_, cli, _, cleanup := startTestServer(t)
	defer cleanup()

	docURI, _ := fileURI(t, symbolsFixture)
	ctx := context.Background()

	if err := cli.Notify(ctx, "textDocument/didOpen", &protocol.DidOpenTextDocumentParams{
		TextDocument: protocol.TextDocumentItem{URI: docURI, LanguageID: "ailang", Version: 1, Text: symbolsFixture},
	}); err != nil {
		t.Fatalf("didOpen: %v", err)
	}

	dsCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()

	var raw json.RawMessage
	if _, err := cli.Call(dsCtx, "textDocument/documentSymbol", &protocol.DocumentSymbolParams{
		TextDocument: protocol.TextDocumentIdentifier{URI: docURI},
	}, &raw); err != nil {
		t.Fatalf("textDocument/documentSymbol: %v", err)
	}

	var symbols []protocol.DocumentSymbol
	if err := json.Unmarshal(raw, &symbols); err != nil {
		t.Fatalf("unmarshal symbols: %v\nraw: %s", err, string(raw))
	}

	// Expect 2 top-level symbols: the ADT `Color` and the func `describe`.
	// Order doesn't matter for the test — group by name.
	byName := map[string]protocol.DocumentSymbol{}
	for _, s := range symbols {
		byName[s.Name] = s
	}

	color, hasColor := byName["Color"]
	if !hasColor {
		t.Fatalf("missing top-level symbol 'Color'. Got: %+v", symbols)
	}
	if color.Kind != protocol.SymbolKindClass {
		t.Errorf("Color.Kind: got %v, want Class (we map ADT → Class)", color.Kind)
	}
	if len(color.Children) != 3 {
		t.Errorf("Color should have 3 constructor children, got %d:\n%+v", len(color.Children), color.Children)
	}
	ctorNames := map[string]bool{}
	for _, c := range color.Children {
		ctorNames[c.Name] = true
		if c.Kind != protocol.SymbolKindConstructor {
			t.Errorf("constructor %s: Kind got %v, want Constructor", c.Name, c.Kind)
		}
	}
	for _, want := range []string{"Red", "Green", "Blue"} {
		if !ctorNames[want] {
			t.Errorf("missing constructor child: %s", want)
		}
	}

	describe, hasDescribe := byName["describe"]
	if !hasDescribe {
		t.Fatalf("missing top-level symbol 'describe'. Got: %+v", symbols)
	}
	if describe.Kind != protocol.SymbolKindFunction {
		t.Errorf("describe.Kind: got %v, want Function", describe.Kind)
	}

	// Range sanity: starts must precede ends.
	for _, s := range symbols {
		if !rangeWellFormed(s.Range) {
			t.Errorf("symbol %s: malformed Range %+v", s.Name, s.Range)
		}
		if !rangeWellFormed(s.SelectionRange) {
			t.Errorf("symbol %s: malformed SelectionRange %+v", s.Name, s.SelectionRange)
		}
	}
}

// TestDocumentSymbolEmptyFile: an empty buffer returns no symbols (and
// doesn't panic).
func TestDocumentSymbolEmptyFile(t *testing.T) {
	t.Parallel()
	_, cli, _, cleanup := startTestServer(t)
	defer cleanup()

	docURI, _ := fileURI(t, "")
	ctx := context.Background()
	if err := cli.Notify(ctx, "textDocument/didOpen", &protocol.DidOpenTextDocumentParams{
		TextDocument: protocol.TextDocumentItem{URI: docURI, LanguageID: "ailang", Version: 1, Text: ""},
	}); err != nil {
		t.Fatalf("didOpen: %v", err)
	}

	var raw json.RawMessage
	if _, err := cli.Call(ctx, "textDocument/documentSymbol", &protocol.DocumentSymbolParams{
		TextDocument: protocol.TextDocumentIdentifier{URI: docURI},
	}, &raw); err != nil {
		t.Fatalf("textDocument/documentSymbol: %v", err)
	}

	var symbols []protocol.DocumentSymbol
	_ = json.Unmarshal(raw, &symbols)
	if len(symbols) != 0 {
		t.Errorf("empty file should return no symbols, got %d", len(symbols))
	}
}

func rangeWellFormed(r protocol.Range) bool {
	if r.Start.Line > r.End.Line {
		return false
	}
	if r.Start.Line == r.End.Line && r.Start.Character > r.End.Character {
		return false
	}
	return true
}

func fetchDocumentSymbols(t *testing.T, src string) []protocol.DocumentSymbol {
	t.Helper()
	_, cli, _, cleanup := startTestServer(t)
	defer cleanup()

	docURI, _ := fileURI(t, src)
	ctx := context.Background()
	if err := cli.Notify(ctx, "textDocument/didOpen", &protocol.DidOpenTextDocumentParams{
		TextDocument: protocol.TextDocumentItem{URI: docURI, LanguageID: "ailang", Version: 1, Text: src},
	}); err != nil {
		t.Fatalf("didOpen: %v", err)
	}

	dsCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()

	var raw json.RawMessage
	if _, err := cli.Call(dsCtx, "textDocument/documentSymbol", &protocol.DocumentSymbolParams{
		TextDocument: protocol.TextDocumentIdentifier{URI: docURI},
	}, &raw); err != nil {
		t.Fatalf("textDocument/documentSymbol: %v", err)
	}

	var symbols []protocol.DocumentSymbol
	if err := json.Unmarshal(raw, &symbols); err != nil {
		t.Fatalf("unmarshal symbols: %v\nraw: %s", err, string(raw))
	}
	return symbols
}

func sliceRange(t *testing.T, src string, r protocol.Range) string {
	t.Helper()
	if r.Start.Line != r.End.Line {
		t.Fatalf("expected single-line range, got %+v", r)
	}
	lines := strings.Split(src, "\n")
	if int(r.Start.Line) >= len(lines) {
		t.Fatalf("range line %d out of bounds (lines=%d)", r.Start.Line, len(lines))
	}
	line := lines[r.Start.Line]
	if int(r.End.Character) > len(line) {
		t.Fatalf("range end col %d out of bounds for line %q (len=%d)", r.End.Character, line, len(line))
	}
	return line[r.Start.Character:r.End.Character]
}

func assertSymbolRange(t *testing.T, src string, sym protocol.DocumentSymbol, wantKind protocol.SymbolKind, wantLine, wantStartCol, wantEndCol uint32) {
	t.Helper()
	if sym.Kind != wantKind {
		t.Errorf("%s.Kind: got %v, want %v", sym.Name, sym.Kind, wantKind)
	}
	want := protocol.Range{
		Start: protocol.Position{Line: wantLine, Character: wantStartCol},
		End:   protocol.Position{Line: wantLine, Character: wantEndCol},
	}
	if sym.Range != want {
		t.Errorf("%s.Range: got %+v, want %+v", sym.Name, sym.Range, want)
	}
	if sym.SelectionRange != want {
		t.Errorf("%s.SelectionRange: got %+v, want %+v", sym.Name, sym.SelectionRange, want)
	}
	if gotText := sliceRange(t, src, sym.Range); gotText != sym.Name {
		t.Errorf("%s text at range %+v: got %q, want %q", sym.Name, sym.Range, gotText, sym.Name)
	}
}

func indexSymbolsByName(syms []protocol.DocumentSymbol) map[string]protocol.DocumentSymbol {
	out := make(map[string]protocol.DocumentSymbol, len(syms))
	for _, s := range syms {
		out[s.Name] = s
	}
	return out
}

// TestDocumentSymbolADTConstructorRanges verifies that
// `type Choice = Ready | Done` reports exact constructor ranges (previously
// Ready was reported at columns [20, 25) ("| Don") because the parser anchors
// the first nullary variant's Pos on the following `|`).
func TestDocumentSymbolADTConstructorRanges(t *testing.T) {
	t.Parallel()
	const src = "type Choice = Ready | Done\n"
	symbols := fetchDocumentSymbols(t, src)
	byName := indexSymbolsByName(symbols)

	choice, ok := byName["Choice"]
	if !ok {
		t.Fatalf("missing top-level symbol 'Choice'; got %+v", symbols)
	}
	assertSymbolRange(t, src, choice, protocol.SymbolKindClass, 0, 5, 11)

	if len(choice.Children) != 2 {
		t.Fatalf("Choice should have 2 constructor children, got %d: %+v", len(choice.Children), choice.Children)
	}
	assertSymbolRange(t, src, choice.Children[0], protocol.SymbolKindConstructor, 0, 14, 19)
	assertSymbolRange(t, src, choice.Children[1], protocol.SymbolKindConstructor, 0, 22, 26)
}

// TestDocumentSymbolADTMultiLineAndPayloads covers constructors with
// payloads, multi-line leading-pipe ADTs, comments mentioning constructor
// names, a constructor matching an earlier payload type name, a constructor
// matching the enclosing type name, record payloads, and deriving clauses.
func TestDocumentSymbolADTMultiLineAndPayloads(t *testing.T) {
	t.Parallel()
	const src = `module adt_ranges

type Option[a] = Some(a) | None

type Tree[a] =
  -- Leaf holds one value
  | Leaf(a)
  -- Node joins two subtrees
  | Node(Tree[a], a, Tree[a])

type Lit = Num(int)
type Expr = Wrap(Lit) | Lit(int)

type Box[a] = Box(a)

type Mode = Fast | Safe deriving (Eq)

type Event = Click({ x: int, y: int }) | Key(string)
`
	symbols := fetchDocumentSymbols(t, src)
	byName := indexSymbolsByName(symbols)

	// Option[a] = Some(a) | None (line 2)
	opt, ok := byName["Option"]
	if !ok {
		t.Fatalf("missing 'Option'; got %+v", symbols)
	}
	assertSymbolRange(t, src, opt, protocol.SymbolKindClass, 2, 5, 11)
	if len(opt.Children) != 2 {
		t.Fatalf("Option children: got %d, want 2", len(opt.Children))
	}
	assertSymbolRange(t, src, opt.Children[0], protocol.SymbolKindConstructor, 2, 17, 21) // Some
	assertSymbolRange(t, src, opt.Children[1], protocol.SymbolKindConstructor, 2, 27, 31) // None

	// Multi-line Tree[a] with comments and payloads (lines 4..8)
	tree, ok := byName["Tree"]
	if !ok {
		t.Fatalf("missing 'Tree'; got %+v", symbols)
	}
	assertSymbolRange(t, src, tree, protocol.SymbolKindClass, 4, 5, 9)
	if len(tree.Children) != 2 {
		t.Fatalf("Tree children: got %d, want 2", len(tree.Children))
	}
	assertSymbolRange(t, src, tree.Children[0], protocol.SymbolKindConstructor, 6, 4, 8) // Leaf
	assertSymbolRange(t, src, tree.Children[1], protocol.SymbolKindConstructor, 8, 4, 8) // Node

	// Expr: constructor Lit must point at `| Lit`, NOT inside `Wrap(Lit)` (line 11)
	expr, ok := byName["Expr"]
	if !ok {
		t.Fatalf("missing 'Expr'; got %+v", symbols)
	}
	assertSymbolRange(t, src, expr, protocol.SymbolKindClass, 11, 5, 9)
	if len(expr.Children) != 2 {
		t.Fatalf("Expr children: got %d, want 2", len(expr.Children))
	}
	assertSymbolRange(t, src, expr.Children[0], protocol.SymbolKindConstructor, 11, 12, 16) // Wrap
	assertSymbolRange(t, src, expr.Children[1], protocol.SymbolKindConstructor, 11, 24, 27) // Lit

	// Box: constructor Box must point after `=`, NOT at the type name (line 13)
	box, ok := byName["Box"]
	if !ok {
		t.Fatalf("missing 'Box'; got %+v", symbols)
	}
	assertSymbolRange(t, src, box, protocol.SymbolKindClass, 13, 5, 8)
	if len(box.Children) != 1 {
		t.Fatalf("Box children: got %d, want 1", len(box.Children))
	}
	assertSymbolRange(t, src, box.Children[0], protocol.SymbolKindConstructor, 13, 14, 17) // Box

	// Mode with deriving (Eq) (line 15)
	mode, ok := byName["Mode"]
	if !ok {
		t.Fatalf("missing 'Mode'; got %+v", symbols)
	}
	assertSymbolRange(t, src, mode, protocol.SymbolKindClass, 15, 5, 9)
	if len(mode.Children) != 2 {
		t.Fatalf("Mode children: got %d, want 2", len(mode.Children))
	}
	assertSymbolRange(t, src, mode.Children[0], protocol.SymbolKindConstructor, 15, 12, 16) // Fast
	assertSymbolRange(t, src, mode.Children[1], protocol.SymbolKindConstructor, 15, 19, 23) // Safe

	// Event with inline record payload (line 17)
	ev, ok := byName["Event"]
	if !ok {
		t.Fatalf("missing 'Event'; got %+v", symbols)
	}
	assertSymbolRange(t, src, ev, protocol.SymbolKindClass, 17, 5, 10)
	if len(ev.Children) != 2 {
		t.Fatalf("Event children: got %d, want 2", len(ev.Children))
	}
	assertSymbolRange(t, src, ev.Children[0], protocol.SymbolKindConstructor, 17, 13, 18) // Click
	assertSymbolRange(t, src, ev.Children[1], protocol.SymbolKindConstructor, 17, 41, 44) // Key
}

// TestDocumentSymbolRecordFields verifies that record TypeDecls emit their
// fields as SymbolKindField children with exact name ranges, including
// single-line, multi-line with comments/trailing comma, nested records,
// exported records, empty records, and field names appearing in prior field
// types.
func TestDocumentSymbolRecordFields(t *testing.T) {
	t.Parallel()
	const src = `module record_fields

type Item = { value: int, flag: bool }

export type Exported = { id: int, label: string }

type User = {
  -- display name
  name: string,
  addr: { street: string, zip: string },
  active: bool,
}

type Pair = { item: Item, value: int }

type Empty = {}
`
	symbols := fetchDocumentSymbols(t, src)
	byName := indexSymbolsByName(symbols)

	// Item = { value: int, flag: bool } (line 2)
	item, ok := byName["Item"]
	if !ok {
		t.Fatalf("missing 'Item'; got %+v", symbols)
	}
	assertSymbolRange(t, src, item, protocol.SymbolKindClass, 2, 5, 9)
	if len(item.Children) != 2 {
		t.Fatalf("Item children: got %d, want 2: %+v", len(item.Children), item.Children)
	}
	assertSymbolRange(t, src, item.Children[0], protocol.SymbolKindField, 2, 14, 19) // value
	assertSymbolRange(t, src, item.Children[1], protocol.SymbolKindField, 2, 26, 30) // flag

	// export type Exported = { id: int, label: string } (line 4)
	exp, ok := byName["Exported"]
	if !ok {
		t.Fatalf("missing 'Exported'; got %+v", symbols)
	}
	assertSymbolRange(t, src, exp, protocol.SymbolKindClass, 4, 12, 20)
	if len(exp.Children) != 2 {
		t.Fatalf("Exported children: got %d, want 2: %+v", len(exp.Children), exp.Children)
	}
	assertSymbolRange(t, src, exp.Children[0], protocol.SymbolKindField, 4, 25, 27) // id
	assertSymbolRange(t, src, exp.Children[1], protocol.SymbolKindField, 4, 34, 39) // label

	// Multi-line User with nested record (lines 6..11) — street/zip excluded
	user, ok := byName["User"]
	if !ok {
		t.Fatalf("missing 'User'; got %+v", symbols)
	}
	assertSymbolRange(t, src, user, protocol.SymbolKindClass, 6, 5, 9)
	if len(user.Children) != 3 {
		t.Fatalf("User children: got %d, want 3: %+v", len(user.Children), user.Children)
	}
	assertSymbolRange(t, src, user.Children[0], protocol.SymbolKindField, 8, 2, 6)  // name
	assertSymbolRange(t, src, user.Children[1], protocol.SymbolKindField, 9, 2, 6)  // addr
	assertSymbolRange(t, src, user.Children[2], protocol.SymbolKindField, 10, 2, 8) // active

	// Pair = { item: Item, value: int } (line 13)
	pair, ok := byName["Pair"]
	if !ok {
		t.Fatalf("missing 'Pair'; got %+v", symbols)
	}
	assertSymbolRange(t, src, pair, protocol.SymbolKindClass, 13, 5, 9)
	if len(pair.Children) != 2 {
		t.Fatalf("Pair children: got %d, want 2: %+v", len(pair.Children), pair.Children)
	}
	assertSymbolRange(t, src, pair.Children[0], protocol.SymbolKindField, 13, 14, 18) // item
	assertSymbolRange(t, src, pair.Children[1], protocol.SymbolKindField, 13, 26, 31) // value

	// Empty = {} (line 15)
	empty, ok := byName["Empty"]
	if !ok {
		t.Fatalf("missing 'Empty'; got %+v", symbols)
	}
	assertSymbolRange(t, src, empty, protocol.SymbolKindClass, 15, 5, 10)
	if len(empty.Children) != 0 {
		t.Errorf("Empty should have 0 children, got %d: %+v", len(empty.Children), empty.Children)
	}
}

// TestDocumentSymbolFunctionsAndTypeClasses covers function name relocation
// (including across modifiers and comments containing the function name) and
// typeClassSymbol relocation from the `class` keyword or directly on the name.
func TestDocumentSymbolFunctionsAndTypeClasses(t *testing.T) {
	t.Parallel()
	const src = `module funcs_and_classes

export pure func add(x: int, y: int) -> int = x + y

pure func helper(x: int) -> int = x

func plain() -> int = 1
`
	symbols := fetchDocumentSymbols(t, src)
	byName := indexSymbolsByName(symbols)

	add, ok := byName["add"]
	if !ok {
		t.Fatalf("missing 'add'; got %+v", symbols)
	}
	assertSymbolRange(t, src, add, protocol.SymbolKindFunction, 2, 17, 20)

	helper, ok := byName["helper"]
	if !ok {
		t.Fatalf("missing 'helper'; got %+v", symbols)
	}
	assertSymbolRange(t, src, helper, protocol.SymbolKindFunction, 4, 10, 16)

	plain, ok := byName["plain"]
	if !ok {
		t.Fatalf("missing 'plain'; got %+v", symbols)
	}
	assertSymbolRange(t, src, plain, protocol.SymbolKindFunction, 6, 5, 10)

	// Comment between modifier and func name must not confuse relocation.
	const commentSrc = "export -- add comment\nfunc add(x: int) -> int = x\n"
	commentSyms := fetchDocumentSymbols(t, commentSrc)
	if len(commentSyms) != 1 {
		t.Fatalf("commentSrc symbols: got %d, want 1: %+v", len(commentSyms), commentSyms)
	}
	assertSymbolRange(t, commentSrc, commentSyms[0], protocol.SymbolKindFunction, 1, 5, 8)

	// Unit-test typeClassSymbol directly (the parser does not yet emit
	// *ast.TypeClass nodes).
	const tcSrc = "class Show[a] {\n  -- Show comment\n}\n"
	tcToks := lexTokens("tc.ail", tcSrc)
	tcKeywordPos := &ast.TypeClass{
		Name: "Show",
		Pos:  ast.Pos{Line: 1, Column: 1}, // anchored at `class`
	}
	tcSym := typeClassSymbol(tcSrc, tcToks, tcKeywordPos)
	assertSymbolRange(t, tcSrc, tcSym, protocol.SymbolKindInterface, 0, 6, 10)

	tcNamePos := &ast.TypeClass{
		Name: "Show",
		Pos:  ast.Pos{Line: 1, Column: 7}, // anchored directly at `Show`
	}
	tcSym2 := typeClassSymbol(tcSrc, tcToks, tcNamePos)
	assertSymbolRange(t, tcSrc, tcSym2, protocol.SymbolKindInterface, 0, 6, 10)
}
