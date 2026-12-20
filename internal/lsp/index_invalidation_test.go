package lsp

import (
	"context"
	"os"
	"strings"
	"testing"
	"time"

	"go.lsp.dev/protocol"
)

func TestIndexInvalidatedOnDidChangeForHoverDefRefs(t *testing.T) {
	t.Parallel()
	_, cli, _, cleanup := startTestServer(t)
	defer cleanup()

	const before = `module fixture

export pure func add(x: int, y: int) -> int = x + y

export pure func use_add() -> int = add(1, 2)
`
	// Renamed `add` -> `sumInts` and inserted two blank lines before `use_add`
	// so both the identifier name and line/column positions shift.
	const after = `module fixture

export pure func sumInts(x: int, y: int) -> int = x + y


export pure func use_add() -> int = sumInts(1, 2)
`
	docURI, _ := fileURI(t, before)
	ctx := context.Background()

	if err := cli.Notify(ctx, "textDocument/didOpen", &protocol.DidOpenTextDocumentParams{
		TextDocument: protocol.TextDocumentItem{URI: docURI, LanguageID: "ailang", Version: 1, Text: before},
	}); err != nil {
		t.Fatalf("didOpen: %v", err)
	}

	// Pre-edit positions: `add` decl at L2:C17..20, callsite at L4:C36..39.
	oldPos := protocol.Position{Line: 4, Character: 37}
	callCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()

	var hoverBefore protocol.Hover
	if _, err := cli.Call(callCtx, "textDocument/hover", &protocol.HoverParams{
		TextDocumentPositionParams: protocol.TextDocumentPositionParams{
			TextDocument: protocol.TextDocumentIdentifier{URI: docURI},
			Position:     oldPos,
		},
	}, &hoverBefore); err != nil {
		t.Fatalf("hover before: %v", err)
	}
	if body := hoverContentValue(t, hoverBefore.Contents); !strings.Contains(body, "add") {
		t.Fatalf("hover before: expected 'add', got %q", body)
	}
	if hoverBefore.Range == nil || hoverBefore.Range.Start != (protocol.Position{Line: 4, Character: 36}) {
		t.Fatalf("hover before range: got %+v, want start 4:36", hoverBefore.Range)
	}

	var defBefore []protocol.Location
	if _, err := cli.Call(callCtx, "textDocument/definition", &protocol.DefinitionParams{
		TextDocumentPositionParams: protocol.TextDocumentPositionParams{
			TextDocument: protocol.TextDocumentIdentifier{URI: docURI},
			Position:     oldPos,
		},
	}, &defBefore); err != nil {
		t.Fatalf("definition before: %v", err)
	}
	if len(defBefore) != 1 || defBefore[0].Range.Start != (protocol.Position{Line: 2, Character: 17}) {
		t.Fatalf("definition before: got %+v, want start 2:17", defBefore)
	}

	var refsBefore []protocol.Location
	if _, err := cli.Call(callCtx, "textDocument/references", &protocol.ReferenceParams{
		TextDocumentPositionParams: protocol.TextDocumentPositionParams{
			TextDocument: protocol.TextDocumentIdentifier{URI: docURI},
			Position:     oldPos,
		},
		Context: protocol.ReferenceContext{IncludeDeclaration: true},
	}, &refsBefore); err != nil {
		t.Fatalf("references before: %v", err)
	}
	assertHasLocation(t, refsBefore, docURI, 4, 36, 39)
	assertHasLocation(t, refsBefore, docURI, 2, 17, 20)

	// Apply DidChange with renamed function and shifted lines.
	if err := cli.Notify(ctx, "textDocument/didChange", &protocol.DidChangeTextDocumentParams{
		TextDocument: protocol.VersionedTextDocumentIdentifier{
			TextDocumentIdentifier: protocol.TextDocumentIdentifier{URI: docURI},
			Version:                2,
		},
		ContentChanges: []protocol.TextDocumentContentChangeEvent{{Text: after}},
	}); err != nil {
		t.Fatalf("didChange: %v", err)
	}

	// Old pre-edit position is now whitespace — must not return stale `add`.
	var hoverOld protocol.Hover
	if _, err := cli.Call(callCtx, "textDocument/hover", &protocol.HoverParams{
		TextDocumentPositionParams: protocol.TextDocumentPositionParams{
			TextDocument: protocol.TextDocumentIdentifier{URI: docURI},
			Position:     oldPos,
		},
	}, &hoverOld); err != nil {
		t.Fatalf("hover at old position: %v", err)
	}
	if body := hoverContentValue(t, hoverOld.Contents); body != "" {
		t.Fatalf("hover at old pre-edit position returned stale content: %q", body)
	}

	// Post-edit positions: `sumInts` decl at L2:C17..24, callsite at L5:C36..43.
	newPos := protocol.Position{Line: 5, Character: 38}

	var hoverAfter protocol.Hover
	if _, err := cli.Call(callCtx, "textDocument/hover", &protocol.HoverParams{
		TextDocumentPositionParams: protocol.TextDocumentPositionParams{
			TextDocument: protocol.TextDocumentIdentifier{URI: docURI},
			Position:     newPos,
		},
	}, &hoverAfter); err != nil {
		t.Fatalf("hover after: %v", err)
	}
	if body := hoverContentValue(t, hoverAfter.Contents); !strings.Contains(body, "sumInts") {
		t.Fatalf("hover after: expected 'sumInts', got %q", body)
	}
	wantHoverRange := protocol.Range{
		Start: protocol.Position{Line: 5, Character: 36},
		End:   protocol.Position{Line: 5, Character: 43},
	}
	if hoverAfter.Range == nil || *hoverAfter.Range != wantHoverRange {
		t.Fatalf("hover after range: got %+v, want %+v", hoverAfter.Range, wantHoverRange)
	}

	var defAfter []protocol.Location
	if _, err := cli.Call(callCtx, "textDocument/definition", &protocol.DefinitionParams{
		TextDocumentPositionParams: protocol.TextDocumentPositionParams{
			TextDocument: protocol.TextDocumentIdentifier{URI: docURI},
			Position:     newPos,
		},
	}, &defAfter); err != nil {
		t.Fatalf("definition after: %v", err)
	}
	wantDefRange := protocol.Range{
		Start: protocol.Position{Line: 2, Character: 17},
		End:   protocol.Position{Line: 2, Character: 24},
	}
	if len(defAfter) != 1 || defAfter[0].Range != wantDefRange {
		t.Fatalf("definition after: got %+v, want %+v", defAfter, wantDefRange)
	}

	var refsAfter []protocol.Location
	if _, err := cli.Call(callCtx, "textDocument/references", &protocol.ReferenceParams{
		TextDocumentPositionParams: protocol.TextDocumentPositionParams{
			TextDocument: protocol.TextDocumentIdentifier{URI: docURI},
			Position:     newPos,
		},
		Context: protocol.ReferenceContext{IncludeDeclaration: true},
	}, &refsAfter); err != nil {
		t.Fatalf("references after: %v", err)
	}
	assertHasLocation(t, refsAfter, docURI, 5, 36, 43)
	assertHasLocation(t, refsAfter, docURI, 2, 17, 24)
	assertNoLocation(t, refsAfter, docURI, 4, 36, 39)
	assertNoLocation(t, refsAfter, docURI, 2, 17, 20)
}

func TestCrossFileReferencesUpdateAfterDidChange(t *testing.T) {
	t.Parallel()
	_, cli, _, cleanup := startTestServer(t)
	defer cleanup()

	const declV1 = `module xref_decl

export pure func add(x: int, y: int) -> int = x + y
`
	const useV1 = `module xref_use

export pure func use_add() -> int = add(1, 2)
`
	const useV2 = `module xref_use

export pure func use_add() -> int =
  add(1, 2) + add(3, 4)
`
	const declV2 = `module xref_decl

export pure func add(x: int, y: int) -> int = x + y

export pure func twice(n: int) -> int = add(n, n)
`
	declURI, _ := fileURI(t, declV1)
	useURI, _ := fileURI(t, useV1)
	ctx := context.Background()

	for _, doc := range []struct {
		uri  protocol.DocumentURI
		text string
	}{
		{declURI, declV1},
		{useURI, useV1},
	} {
		if err := cli.Notify(ctx, "textDocument/didOpen", &protocol.DidOpenTextDocumentParams{
			TextDocument: protocol.TextDocumentItem{URI: doc.uri, LanguageID: "ailang", Version: 1, Text: doc.text},
		}); err != nil {
			t.Fatalf("didOpen %s: %v", doc.uri, err)
		}
	}

	callCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()

	// Warm both documents' PositionIndex entries.
	var refs1 []protocol.Location
	if _, err := cli.Call(callCtx, "textDocument/references", &protocol.ReferenceParams{
		TextDocumentPositionParams: protocol.TextDocumentPositionParams{
			TextDocument: protocol.TextDocumentIdentifier{URI: useURI},
			Position:     protocol.Position{Line: 2, Character: 37},
		},
		Context: protocol.ReferenceContext{IncludeDeclaration: true},
	}, &refs1); err != nil {
		t.Fatalf("references v1: %v", err)
	}
	assertHasLocation(t, refs1, useURI, 2, 36, 39)
	assertHasLocation(t, refs1, declURI, 2, 17, 20)

	// Edit one buffer (useURI): move `add` onto line 3 with two calls.
	if err := cli.Notify(ctx, "textDocument/didChange", &protocol.DidChangeTextDocumentParams{
		TextDocument: protocol.VersionedTextDocumentIdentifier{
			TextDocumentIdentifier: protocol.TextDocumentIdentifier{URI: useURI},
			Version:                2,
		},
		ContentChanges: []protocol.TextDocumentContentChangeEvent{{Text: useV2}},
	}); err != nil {
		t.Fatalf("didChange useURI: %v", err)
	}

	var refs2 []protocol.Location
	if _, err := cli.Call(callCtx, "textDocument/references", &protocol.ReferenceParams{
		TextDocumentPositionParams: protocol.TextDocumentPositionParams{
			TextDocument: protocol.TextDocumentIdentifier{URI: useURI},
			Position:     protocol.Position{Line: 3, Character: 3},
		},
		Context: protocol.ReferenceContext{IncludeDeclaration: true},
	}, &refs2); err != nil {
		t.Fatalf("references v2: %v", err)
	}
	assertHasLocation(t, refs2, useURI, 3, 2, 5)
	assertHasLocation(t, refs2, useURI, 3, 14, 17)
	assertHasLocation(t, refs2, declURI, 2, 17, 20)
	assertNoLocation(t, refs2, useURI, 2, 36, 39)

	// Edit the second buffer (declURI): add another callsite `add(n, n)`.
	if err := cli.Notify(ctx, "textDocument/didChange", &protocol.DidChangeTextDocumentParams{
		TextDocument: protocol.VersionedTextDocumentIdentifier{
			TextDocumentIdentifier: protocol.TextDocumentIdentifier{URI: declURI},
			Version:                2,
		},
		ContentChanges: []protocol.TextDocumentContentChangeEvent{{Text: declV2}},
	}); err != nil {
		t.Fatalf("didChange declURI: %v", err)
	}

	var refs3 []protocol.Location
	if _, err := cli.Call(callCtx, "textDocument/references", &protocol.ReferenceParams{
		TextDocumentPositionParams: protocol.TextDocumentPositionParams{
			TextDocument: protocol.TextDocumentIdentifier{URI: useURI},
			Position:     protocol.Position{Line: 3, Character: 3},
		},
		Context: protocol.ReferenceContext{IncludeDeclaration: true},
	}, &refs3); err != nil {
		t.Fatalf("references v3: %v", err)
	}
	assertHasLocation(t, refs3, useURI, 3, 2, 5)
	assertHasLocation(t, refs3, useURI, 3, 14, 17)
	assertHasLocation(t, refs3, declURI, 2, 17, 20)
	assertHasLocation(t, refs3, declURI, 4, 40, 43)
	assertNoLocation(t, refs3, useURI, 2, 36, 39)
}

func TestIndexInvalidatedOnDidSaveWithUpdatedText(t *testing.T) {
	t.Parallel()
	_, cli, _, cleanup := startTestServer(t)
	defer cleanup()

	const v1 = `module fixture

export pure func add(x: int, y: int) -> int = x + y

export pure func use_add() -> int = add(1, 2)
`
	const v2 = `module fixture

export pure func add(x: int, y: int) -> int = x + y

export pure func use_add() -> int =
  add(10, 20)
`
	docURI, _ := fileURI(t, v1)
	ctx := context.Background()

	if err := cli.Notify(ctx, "textDocument/didOpen", &protocol.DidOpenTextDocumentParams{
		TextDocument: protocol.TextDocumentItem{URI: docURI, LanguageID: "ailang", Version: 1, Text: v1},
	}); err != nil {
		t.Fatalf("didOpen: %v", err)
	}

	callCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()

	// Populate cache on v1.
	var refs1 []protocol.Location
	if _, err := cli.Call(callCtx, "textDocument/references", &protocol.ReferenceParams{
		TextDocumentPositionParams: protocol.TextDocumentPositionParams{
			TextDocument: protocol.TextDocumentIdentifier{URI: docURI},
			Position:     protocol.Position{Line: 4, Character: 37},
		},
		Context: protocol.ReferenceContext{IncludeDeclaration: false},
	}, &refs1); err != nil {
		t.Fatalf("references v1: %v", err)
	}
	assertHasLocation(t, refs1, docURI, 4, 36, 39)

	// Send DidSave with updated text (no prior DidChange).
	if err := cli.Notify(ctx, "textDocument/didSave", &protocol.DidSaveTextDocumentParams{
		TextDocument: protocol.TextDocumentIdentifier{URI: docURI},
		Text:         v2,
	}); err != nil {
		t.Fatalf("didSave: %v", err)
	}

	// Old position must no longer resolve; new position must return updated range.
	var refsOld []protocol.Location
	if _, err := cli.Call(callCtx, "textDocument/references", &protocol.ReferenceParams{
		TextDocumentPositionParams: protocol.TextDocumentPositionParams{
			TextDocument: protocol.TextDocumentIdentifier{URI: docURI},
			Position:     protocol.Position{Line: 4, Character: 37},
		},
		Context: protocol.ReferenceContext{IncludeDeclaration: false},
	}, &refsOld); err != nil {
		t.Fatalf("references at old pos after didSave: %v", err)
	}
	if len(refsOld) != 0 {
		t.Fatalf("expected no references at old pos after didSave, got %+v", refsOld)
	}

	var refs2 []protocol.Location
	if _, err := cli.Call(callCtx, "textDocument/references", &protocol.ReferenceParams{
		TextDocumentPositionParams: protocol.TextDocumentPositionParams{
			TextDocument: protocol.TextDocumentIdentifier{URI: docURI},
			Position:     protocol.Position{Line: 5, Character: 3},
		},
		Context: protocol.ReferenceContext{IncludeDeclaration: false},
	}, &refs2); err != nil {
		t.Fatalf("references v2: %v", err)
	}
	assertHasLocation(t, refs2, docURI, 5, 2, 5)
	assertNoLocation(t, refs2, docURI, 4, 36, 39)
}

func TestIndexInvalidatedOnDidOpenSaveAndClose(t *testing.T) {
	t.Parallel()
	const src = `module fixture

export pure func add(x: int, y: int) -> int = x + y

export pure func use_add() -> int = add(1, 2)
`
	docURI, path := fileURI(t, src)
	srv := NewServer(nil)
	ctx := context.Background()

	if err := srv.Initialized(ctx, &protocol.InitializedParams{}); err != nil {
		t.Fatalf("Initialized: %v", err)
	}

	populate := func(step string) {
		t.Helper()
		h, err := srv.Hover(ctx, &protocol.HoverParams{
			TextDocumentPositionParams: protocol.TextDocumentPositionParams{
				TextDocument: protocol.TextDocumentIdentifier{URI: docURI},
				Position:     protocol.Position{Line: 4, Character: 37},
			},
		})
		if err != nil || h == nil {
			t.Fatalf("%s: Hover failed: hover=%v err=%v", step, h, err)
		}
		if srv.indexes.get(path) == nil {
			t.Fatalf("%s: expected PositionIndex cached for %s", step, path)
		}
	}

	if err := srv.DidOpen(ctx, &protocol.DidOpenTextDocumentParams{
		TextDocument: protocol.TextDocumentItem{URI: docURI, LanguageID: "ailang", Version: 1, Text: src},
	}); err != nil {
		t.Fatalf("DidOpen: %v", err)
	}
	populate("initial DidOpen")

	// DidOpen on an already-cached URI must evict the stale entry.
	if err := srv.DidOpen(ctx, &protocol.DidOpenTextDocumentParams{
		TextDocument: protocol.TextDocumentItem{URI: docURI, LanguageID: "ailang", Version: 2, Text: src},
	}); err != nil {
		t.Fatalf("re-DidOpen: %v", err)
	}
	if srv.indexes.get(path) != nil {
		t.Fatalf("expected DidOpen to evict cached PositionIndex for %s", path)
	}
	populate("after re-DidOpen")

	// DidSave without Text must still evict the cache entry.
	if err := srv.DidSave(ctx, &protocol.DidSaveTextDocumentParams{
		TextDocument: protocol.TextDocumentIdentifier{URI: docURI},
	}); err != nil {
		t.Fatalf("DidSave: %v", err)
	}
	if srv.indexes.get(path) != nil {
		t.Fatalf("expected DidSave to evict cached PositionIndex for %s", path)
	}
	populate("after DidSave")

	// DidClose must evict both docs and cached PositionIndex.
	if err := srv.DidClose(ctx, &protocol.DidCloseTextDocumentParams{
		TextDocument: protocol.TextDocumentIdentifier{URI: docURI},
	}); err != nil {
		t.Fatalf("DidClose: %v", err)
	}
	if srv.indexes.get(path) != nil {
		t.Fatalf("expected DidClose to evict cached PositionIndex for %s", path)
	}
	if _, ok := srv.docs.Load(docURI); ok {
		t.Fatalf("expected DidClose to delete doc buffer for %s", docURI)
	}
}

func TestReferencesFromDeclarationSite(t *testing.T) {
	t.Parallel()
	_, cli, _, cleanup := startTestServer(t)
	defer cleanup()

	const before = `module fixture

export pure func add(x: int, y: int) -> int = x + y

export pure func use_add() -> int = add(1, 2)
`
	const after = `module fixture

export pure func sumInts(x: int, y: int) -> int = x + y


export pure func use_add() -> int = sumInts(1, 2)
`
	docURI, _ := fileURI(t, before)
	ctx := context.Background()

	if err := cli.Notify(ctx, "textDocument/didOpen", &protocol.DidOpenTextDocumentParams{
		TextDocument: protocol.TextDocumentItem{URI: docURI, LanguageID: "ailang", Version: 1, Text: before},
	}); err != nil {
		t.Fatalf("didOpen: %v", err)
	}

	callCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()

	// Cursor on `add` declaration name at L2:C17..20.
	declPos := protocol.Position{Line: 2, Character: 18}

	var refsIncl []protocol.Location
	if _, err := cli.Call(callCtx, "textDocument/references", &protocol.ReferenceParams{
		TextDocumentPositionParams: protocol.TextDocumentPositionParams{
			TextDocument: protocol.TextDocumentIdentifier{URI: docURI},
			Position:     declPos,
		},
		Context: protocol.ReferenceContext{IncludeDeclaration: true},
	}, &refsIncl); err != nil {
		t.Fatalf("references from decl (include=true): %v", err)
	}
	assertHasLocation(t, refsIncl, docURI, 2, 17, 20)
	assertHasLocation(t, refsIncl, docURI, 4, 36, 39)

	var refsExcl []protocol.Location
	if _, err := cli.Call(callCtx, "textDocument/references", &protocol.ReferenceParams{
		TextDocumentPositionParams: protocol.TextDocumentPositionParams{
			TextDocument: protocol.TextDocumentIdentifier{URI: docURI},
			Position:     declPos,
		},
		Context: protocol.ReferenceContext{IncludeDeclaration: false},
	}, &refsExcl); err != nil {
		t.Fatalf("references from decl (include=false): %v", err)
	}
	assertNoLocation(t, refsExcl, docURI, 2, 17, 20)
	assertHasLocation(t, refsExcl, docURI, 4, 36, 39)

	// Rename & shift positions; declaration-origin references must track the edit.
	if err := cli.Notify(ctx, "textDocument/didChange", &protocol.DidChangeTextDocumentParams{
		TextDocument: protocol.VersionedTextDocumentIdentifier{
			TextDocumentIdentifier: protocol.TextDocumentIdentifier{URI: docURI},
			Version:                2,
		},
		ContentChanges: []protocol.TextDocumentContentChangeEvent{{Text: after}},
	}); err != nil {
		t.Fatalf("didChange: %v", err)
	}

	var refsAfter []protocol.Location
	if _, err := cli.Call(callCtx, "textDocument/references", &protocol.ReferenceParams{
		TextDocumentPositionParams: protocol.TextDocumentPositionParams{
			TextDocument: protocol.TextDocumentIdentifier{URI: docURI},
			Position:     protocol.Position{Line: 2, Character: 20},
		},
		Context: protocol.ReferenceContext{IncludeDeclaration: true},
	}, &refsAfter); err != nil {
		t.Fatalf("references from decl after didChange: %v", err)
	}
	assertHasLocation(t, refsAfter, docURI, 2, 17, 24)
	assertHasLocation(t, refsAfter, docURI, 5, 36, 43)
	assertNoLocation(t, refsAfter, docURI, 2, 17, 20)
	assertNoLocation(t, refsAfter, docURI, 4, 36, 39)
}

func TestPublishDiagnosticsIncludesDocumentVersion(t *testing.T) {
	t.Parallel()
	_, cli, sink, cleanup := startTestServer(t)
	defer cleanup()

	docURI, path := fileURI(t, wellTypedAilang)
	ctx := context.Background()

	if err := cli.Notify(ctx, "textDocument/didOpen", &protocol.DidOpenTextDocumentParams{
		TextDocument: protocol.TextDocumentItem{
			URI:        docURI,
			LanguageID: "ailang",
			Version:    3,
			Text:       wellTypedAilang,
		},
	}); err != nil {
		t.Fatalf("didOpen: %v", err)
	}
	first, ok := sink.wait(docURI, diagWaitTimeout())
	if !ok {
		t.Fatal("no publishDiagnostics arrived after didOpen")
	}
	if first.Version != 3 {
		t.Fatalf("didOpen publishDiagnostics Version: got %d, want 3", first.Version)
	}

	// Clear prior publish before triggering didChange + didSave.
	sink.mu.Lock()
	delete(sink.byURI, docURI)
	sink.mu.Unlock()

	// Per LSP contract (and because pipeline.LoadAll reads st.src.Filename from
	// disk when present), flush the updated content to disk before didSave.
	if err := os.WriteFile(path, []byte(typeErrorAilang), 0o644); err != nil {
		t.Fatalf("rewrite fixture: %v", err)
	}
	if err := cli.Notify(ctx, "textDocument/didChange", &protocol.DidChangeTextDocumentParams{
		TextDocument: protocol.VersionedTextDocumentIdentifier{
			TextDocumentIdentifier: protocol.TextDocumentIdentifier{URI: docURI},
			Version:                7,
		},
		ContentChanges: []protocol.TextDocumentContentChangeEvent{{Text: typeErrorAilang}},
	}); err != nil {
		t.Fatalf("didChange: %v", err)
	}
	if err := cli.Notify(ctx, "textDocument/didSave", &protocol.DidSaveTextDocumentParams{
		TextDocument: protocol.TextDocumentIdentifier{URI: docURI},
	}); err != nil {
		t.Fatalf("didSave: %v", err)
	}
	second, ok := sink.wait(docURI, diagWaitTimeout())
	if !ok {
		t.Fatal("no publishDiagnostics arrived after didSave")
	}
	if second.Version != 7 {
		t.Fatalf("didSave publishDiagnostics Version: got %d, want 7", second.Version)
	}
	if len(second.Diagnostics) == 0 {
		t.Fatalf("expected diagnostics for updated type-error buffer after didSave")
	}

	// Closing must delete the tracked version so subsequent checks don't retain it.
	sink.mu.Lock()
	delete(sink.byURI, docURI)
	sink.mu.Unlock()

	if err := cli.Notify(ctx, "textDocument/didClose", &protocol.DidCloseTextDocumentParams{
		TextDocument: protocol.TextDocumentIdentifier{URI: docURI},
	}); err != nil {
		t.Fatalf("didClose: %v", err)
	}
	closed, ok := sink.wait(docURI, diagWaitTimeout())
	if !ok {
		t.Fatal("no publishDiagnostics clear arrived after didClose")
	}
	if closed.Version != 0 {
		t.Fatalf("didClose clearing publishDiagnostics Version: got %d, want 0", closed.Version)
	}
}

func assertHasLocation(t *testing.T, locs []protocol.Location, uri protocol.DocumentURI, line, startChar, endChar uint32) {
	t.Helper()
	want := protocol.Location{
		URI: uri,
		Range: protocol.Range{
			Start: protocol.Position{Line: line, Character: startChar},
			End:   protocol.Position{Line: line, Character: endChar},
		},
	}
	if !containsLocation(locs, want) {
		t.Errorf("missing expected location %+v in %+v", want, locs)
	}
}

func assertNoLocation(t *testing.T, locs []protocol.Location, uri protocol.DocumentURI, line, startChar, endChar uint32) {
	t.Helper()
	stale := protocol.Location{
		URI: uri,
		Range: protocol.Range{
			Start: protocol.Position{Line: line, Character: startChar},
			End:   protocol.Position{Line: line, Character: endChar},
		},
	}
	if containsLocation(locs, stale) {
		t.Errorf("unexpected stale location %+v in %+v", stale, locs)
	}
}
