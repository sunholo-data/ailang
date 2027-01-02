package format

import (
	"strings"
	"testing"
)

func TestIfArmComments(t *testing.T) {
	for _, tc := range []struct {
		name, expr string
		order      []string
	}{
		{"else", "if x > 0 then x else\n  -- zero\n  0", []string{"then", "x", "else", "-- zero\n", "0"}},
		{"both", "if x > 0 then -- positive\n x else\n -- first\n\n // second\n (0 - x)", []string{"then", "-- positive\n", "x", "else", "-- first\n", "// second\n", "0 - x"}},
		{"match case", "match x { 1 => if x > 0 then x else\n -- zero\n 0,\n -- fallback\n _ => 2 }", []string{"else", "-- zero\n", "0", "-- fallback\n", "_ => 2"}},
		{"trailing only", "if x > 0 then x else 0 -- result", []string{"then x else 0", "-- result\n"}},
		{"nested", "if x > 0 then\n -- outer\n if x > 1 then 2 else\n -- inner\n 1 else 0", []string{"then", "-- outer\n", "if x", "then", "2", "else", "-- inner\n", "1", "else", "0"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			src := "module test/arms\n\nfunc f(x: int) -> int {\n  " + tc.expr + "\n}\n"
			got := fmtWithComments(t, src)
			assertMarkerPreserved(t, src, got)
			assertIdempotent(t, got)
			assertRoundTripAST(t, src, got)
			rest := got
			for _, part := range tc.order {
				var ok bool
				_, rest, ok = strings.Cut(rest, part)
				if !ok {
					t.Fatalf("missing or misplaced %q in:\n%s", part, got)
				}
			}
		})
	}
}
