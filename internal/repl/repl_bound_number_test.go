package repl

import (
	"bytes"
	"io"
	"strings"
	"testing"
)

func TestBoundNumberDisplay(t *testing.T) {
	r := New()
	r.initBuiltins()
	r.importModule("std/prelude", io.Discard)
	r.ProcessExpression("let x = 99", io.Discard)
	var out bytes.Buffer
	r.ProcessExpression("x", &out)
	if !strings.Contains(out.String(), "Int") {
		t.Fatalf("expected integer type for x, got %q", out.String())
	}
}
