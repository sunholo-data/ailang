package quickfix

import (
	"strings"
	"testing"
)

func TestComputeEdits_IMP010TypedRankedMessage(t *testing.T) {
	src := "module m\nimport std/json (ji)\nexport pure func f(n: int) -> int = n\n"
	msg := "symbol 'ji' not exported by 'std/json' — did you mean 'jint'? (jint: int -> Json; also close: JInt: int -> Json, ja: [Json] -> Json, jb: bool -> Json)"

	edits := ComputeEdits(Diagnostic{
		Code:    "IMP010",
		Message: msg,
	}, "m.ail", src)
	if len(edits) != 1 {
		t.Fatalf("got %d edits, want 1: %+v", len(edits), edits)
	}
	got, n := ApplyEdits(src, edits)
	if n != 1 || !strings.Contains(got, "import std/json (jint)") {
		t.Fatalf("ranked IMP010 rename failed: n=%d got:\n%s", n, got)
	}
}

func TestComputeEdits_IMP010SingleTypedMessage(t *testing.T) {
	src := "module m\nimport mylib (widg)\nexport pure func f(n: int) -> int = n\n"
	msg := "symbol 'widg' not exported by 'mylib' — did you mean 'widget'? (widget: int -> int)"

	edits := ComputeEdits(Diagnostic{
		Code:    "IMP010",
		Message: msg,
	}, "m.ail", src)
	if len(edits) != 1 {
		t.Fatalf("got %d edits, want 1: %+v", len(edits), edits)
	}
	got, n := ApplyEdits(src, edits)
	if n != 1 || !strings.Contains(got, "import mylib (widget)") {
		t.Fatalf("single typed IMP010 rename failed: n=%d got:\n%s", n, got)
	}
}
