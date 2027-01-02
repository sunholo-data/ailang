package format

import (
	"strings"
	"testing"

	"github.com/sunholo-data/ailang/internal/lexer"
	"github.com/sunholo-data/ailang/internal/parser"
)

func TestCommentsBeforeInlineTests(t *testing.T) {
	for _, tc := range []struct{ name, gap, want string }{
		{"leading", "\n  -- examples\n", "int\n  -- examples\n  tests ["},
		{"trailing", " // sum\n", "int  // sum\n  tests ["},
		{"grouped", " -- sum\n// group\n\n-- tests [ fake ]\n// α\n", "int  -- sum\n  // group\n\n  -- tests [ fake ]\n  // α\n  tests ["},
	} {
		t.Run(tc.name, func(t *testing.T) {
			src := "module m\n\npure func add(a: int, b: int) -> int" + tc.gap + " tests [ ((3,5), 8) ]\n{ a + b }\n"
			out := fmtWithComments(t, src)
			if !strings.Contains(out, tc.want) {
				t.Errorf("want %q in:\n%s", tc.want, out)
			}
			assertMarkerPreserved(t, src, out)
			assertRoundTripAST(t, src, out)
			assertIdempotent(t, out)
		})
	}
}

func TestTestsGapExcludesParameterComments(t *testing.T) {
	src := "module m\npure func add(a: int,\n -- parameter\n b: int) -> int\n tests [ ((3,5), 8) ]\n{ a + b }\n"
	p := parser.New(lexer.New(src, "test"))
	prog := p.Parse()
	if len(p.Errors()) != 0 {
		t.Fatal(p.Errors())
	}
	out, err := SourceWithComments(prog, []byte(src), Options{})
	if ee, ok := err.(*EnvelopeError); !ok || ee.Kind != "comment-unattached" || out != nil {
		t.Fatalf("expected refusal, got %q, %v", out, err)
	}
}

func TestTestsGapPerFunction(t *testing.T) {
	src := `module m

pure func inc(n: int) -> int
  ensures { result > n } -- postcondition
  -- positive
  tests [(1, 2)]
{ n + 1 }

pure func dec(n: int) -> int
  // negative
  tests [(0, -1)]
{ n - 1 }
`
	out := fmtWithComments(t, src)
	assertMarkerPreserved(t, src, out)
	assertRoundTripAST(t, src, out)
	assertIdempotent(t, out)
	for _, want := range []string{"}  -- postcondition\n  -- positive\n  tests [\n    (1, 2)", "int\n  // negative\n  tests [\n    (0, -1)"} {
		if !strings.Contains(out, want) {
			t.Errorf("want %q in:\n%s", want, out)
		}
	}
}
