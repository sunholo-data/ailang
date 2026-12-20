package repl

import (
	"bytes"
	"io"
	"strings"
	"testing"
)

// Issue #2558(a): the interactive REPL enforces TC_CALLBACK_ROW_001 on the
// irreducible multi-tail conflict (#616) and matches the CLI and module
// registry on callback hand-offs now accepted by M-EFFECT-CALLBACK-TAIL-OWNERSHIP.
func TestREPLCallbackRowParity(t *testing.T) {
	r := New()
	r.initBuiltins()
	r.importModule("std/prelude", io.Discard)

	run := func(src string) string {
		var out bytes.Buffer
		r.ProcessExpression(src, &out)
		return out.String()
	}

	// Accepted parity (#2324 after Wave 7 M-EFFECT-CALLBACK-TAIL-OWNERSHIP):
	_ = run(`let ap = \g. g(41)`)
	if got := run(`ap(func(x: int) -> int ! {e} { x + 1 })`); !strings.Contains(got, "42 ::") {
		t.Fatalf("expected parity with CLI/registry (42 :: Int), got: %q", got)
	}

	// Residual irreducible TC_CALLBACK_ROW_001 (#616): rejected in REPL.
	_ = run(`let applyBoth = \p. \x. match p { (f, g) => f(g(x)) }`)
	got := run(`let h = func(f: (int) -> int ! {e1}, g: (int) -> int ! {e2}, x: int) -> int ! {e1} { applyBoth((f, g))(x) }`)
	if !strings.Contains(got, "TC_CALLBACK_ROW_001") {
		t.Fatalf("expected TC_CALLBACK_ROW_001 for let-bound irreducible callback row, got: %q", got)
	}

	_ = run(`let f = func(x: int) -> int ! {e1} { x }`)
	_ = run(`let g = func(x: int) -> int ! {e2} { x }`)
	gotBare := run(`applyBoth((f, g))(1)`)
	if !strings.Contains(gotBare, "TC_CALLBACK_ROW_001") {
		t.Fatalf("expected TC_CALLBACK_ROW_001 for bare expression irreducible callback row, got: %q", gotBare)
	}
}
