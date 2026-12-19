package format

import (
	"fmt"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/sunholo-data/ailang/internal/lexer"
	"github.com/sunholo-data/ailang/internal/parser"
)

// TestInterpolation_LinearTimeAndIdempotent is the regression test for #2550:
// interpolated strings desugar into left-associated concat_String(concat_String(...), ...)
// chains whose nested FuncCall.Args previously triggered exponential O(2^n) AST
// comparison in go-cmp (fixed by ASTEqualIgnoringPos in #2594). Both the real
// 12-hole arith.ail fixture and a synthetic 20-hole interpolation must parse,
// format, round-trip compare, and re-format identically well under 500ms.
func TestInterpolation_LinearTimeAndIdempotent(t *testing.T) {
	arithBytes, err := os.ReadFile("../../cmd/ailang/testdata/generic_matrix/mx/arith.ail")
	if err != nil {
		t.Fatalf("read arith.ail: %v", err)
	}

	var b strings.Builder
	b.WriteString(`module interp20

export pure func summary(x: int) -> string = "`)
	for i := 0; i < 20; i++ {
		fmt.Fprintf(&b, "h%d=${show(x + %d)}\\n", i, i)
	}
	b.WriteString("\"\n")

	cases := []struct {
		name string
		src  string
	}{
		{name: "arith_12_holes", src: string(arithBytes)},
		{name: "synthetic_20_holes", src: b.String()},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			start := time.Now()
			p1 := parser.New(lexer.New(tc.src, tc.name+".ail"))
			prog1 := p1.Parse()
			if errs := p1.Errors(); len(errs) > 0 {
				t.Fatalf("parse failed: %v", errs[0])
			}
			out1, err := SourceWithComments(prog1, []byte(tc.src), Options{})
			if err != nil {
				t.Fatalf("SourceWithComments failed: %v", err)
			}
			p2 := parser.New(lexer.New(string(out1), tc.name+".ail"))
			prog2 := p2.Parse()
			if errs := p2.Errors(); len(errs) > 0 {
				t.Fatalf("re-parse failed: %v", errs[0])
			}
			if !ASTEqualIgnoringPos(prog1.File, prog2.File) {
				t.Fatalf("round-trip AST mismatch")
			}
			elapsed := time.Since(start)
			t.Logf("%s parse+fmt+reparse+equal: %v", tc.name, elapsed)
			if elapsed > 500*time.Millisecond {
				t.Fatalf("took %v, want < 500ms", elapsed)
			}

			// Verify idempotency.
			out2, err := SourceWithComments(prog2, out1, Options{})
			if err != nil {
				t.Fatalf("second SourceWithComments failed: %v", err)
			}
			if string(out1) != string(out2) {
				t.Fatalf("not idempotent:\nfirst:  %q\nsecond: %q", out1, out2)
			}
		})
	}
}
