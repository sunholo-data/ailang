package main

import (
	"fmt"
	"path/filepath"
	"strings"
	"testing"
)

// Regression test for stapledons_godot BC001: updating a 38-field record inside
// a function with 115 lets failed --bytecode --strict-bytecode with
// "register allocator: contiguous block of 38 would exceed 256".
// Verifies strict VM execution, evaluator parity, and base record immutability.
func TestWideRecordUpdateWithManyLetsRunsOnStrictVM(t *testing.T) {
	bin := buildAilang(t)

	const numFields = 38
	const numLets = 115

	fieldDecls := make([]string, numFields)
	fieldInits := make([]string, numFields)
	for i := 0; i < numFields; i++ {
		fieldDecls[i] = fmt.Sprintf("f%02d: int", i)
		fieldInits[i] = fmt.Sprintf("f%02d: %d", i, i*10)
	}

	var letLines strings.Builder
	fmt.Fprintf(&letLines, "  let v0 = s.f00 + 1;\n")
	for i := 1; i < numLets; i++ {
		fmt.Fprintf(&letLines, "  let v%d = v%d + s.f%02d + 1;\n", i, i-1, i%numFields)
	}

	src := filepath.Join(t.TempDir(), "wide_record_update.ail")
	writeFile(t, src, fmt.Sprintf(`module wide_record_update

type BigState = { %s }

pure func mkState() -> BigState = { %s }

pure func step(s: BigState) -> [int] {
%s  let updated = { s | f00: v%d, f37: 9999 };
  [updated.f00, updated.f01, updated.f19, updated.f37, s.f00, s.f37]
}

export pure func main() -> [int] = step(mkState())
`, strings.Join(fieldDecls, ", "), strings.Join(fieldInits, ", "), letLines.String(), numLets-1))

	var outs []string
	for _, args := range [][]string{
		{"run", "--evaluator", "--relax-modules", "--quiet", "--entry", "main", src},
		{"run", "--relax-modules", "--quiet", "--bytecode", "--strict-bytecode", "--entry", "main", src},
	} {
		out, stderr, code := runWithStdin(t, bin, "", args...)
		if code != 0 {
			t.Fatalf("%v: exit=%d stderr=%s", args, code, stderr)
		}
		outs = append(outs, strings.TrimSpace(out))
	}

	if outs[0] != outs[1] {
		t.Fatalf("interpreter and strict VM differ:\ninterpreter: %s\nstrict VM:   %s", outs[0], outs[1])
	}
	// Verify immutability of original record s (s.f00 == 0, s.f37 == 370) and
	// updated fields (updated.f01 == 10, updated.f19 == 190, updated.f37 == 9999).
	if !strings.HasSuffix(outs[1], ", 10, 190, 9999, 0, 370]") {
		t.Errorf("unexpected output (immutability or field value mismatch): %s", outs[1])
	}
}
