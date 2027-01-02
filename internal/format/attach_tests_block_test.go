package format

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/google/go-cmp/cmp"
	"github.com/sunholo-data/ailang/internal/lexer"
)

func TestInlineTestsCommentBoundaries(t *testing.T) {
	src := `module m

pure func add(a: int, b: int) -> int
  tests [
    -- positive [example]
    ((3,5), 8), -- sum
    -- separate group

    -- identity
    ((0,0), 0) -- zero
    -- end of cases
  ]
{ a + b }
`
	out := fmtWithComments(t, src)
	assertMarkerPreserved(t, src, out)
	assertRoundTripAST(t, src, out)
	assertIdempotent(t, out)
	const want = `tests [
    -- positive [example]
    ((3, 5), 8),  -- sum
    -- separate group
    -- identity
    ((0, 0), 0)  -- zero
    -- end of cases
  ]`
	if !strings.Contains(out, want) {
		t.Errorf("test case comments moved or punctuation changed:\n%s", out)
	}
}

func TestInlineTestsMultilineCaseClose(t *testing.T) {
	src := `module m

pure func id(x: string) -> string
  tests [
    ("[", "["
    ), -- first
    ("]", "]")
  ]
{ x }
`
	out := fmtWithComments(t, src)
	assertRoundTripAST(t, src, out)
	assertIdempotent(t, out)
	if !strings.Contains(out, `("[", "["),  -- first`) {
		t.Errorf("trailing comment detached from closing parenthesis:\n%s", out)
	}
}

func TestInlineTestsUnsupportedComments(t *testing.T) {
	for name, block := range map[string]string{
		"inside case":   "tests [(1,\n    -- inside\n    1)]",
		"after bracket": "tests [(1, 1)] -- outside",
	} {
		t.Run(name, func(t *testing.T) {
			src := "module m\npure func id(x: int) -> int\n  " + block + "\n{ x }\n"
			out, err := SourceWithComments(mustParse(t, src), []byte(src), Options{})
			if ee, ok := err.(*EnvelopeError); !ok || ee.Kind != "comment-unattached" || out != nil {
				t.Fatalf("want comment-unattached and no output, got %v and %q", err, out)
			}
		})
	}
}

func TestInlineTestsArithmeticExample(t *testing.T) {
	data, err := os.ReadFile(filepath.Join("..", "..", "examples", "inline_tests_arithmetic.ail"))
	if err != nil {
		t.Fatal(err)
	}
	out := fmtWithComments(t, string(data))
	assertRoundTripAST(t, string(data), out)
	assertIdempotent(t, out)

	texts := func(src []byte) []string {
		comments, _ := lexer.CollectComments(src)
		var result []string
		for _, c := range comments {
			result = append(result, commentText(c))
		}
		return result
	}
	if diff := cmp.Diff(texts(data), texts([]byte(out))); diff != "" {
		t.Errorf("comments changed (-source +formatted):\n%s", diff)
	}
}
