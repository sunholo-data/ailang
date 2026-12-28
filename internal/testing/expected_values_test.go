package testing

import (
	"os"
	"strings"
	"testing"

	"github.com/sunholo-data/ailang/internal/ast"
)

func TestInlineExpectedValuesFixture(t *testing.T) {
	source, err := os.ReadFile("testdata/inline_expected_values.ail")
	if err != nil {
		t.Fatal(err)
	}
	res := runInlineTestsOnSource(t, string(source))
	if res.TotalTests != 10 {
		t.Fatalf("expected 10 rows, got %d", res.TotalTests)
	}
	for _, result := range res.Tests {
		if result.Status != StatusPass {
			t.Fatalf("%s: %s", result.Name, result.Error)
		}
	}
}

func TestUnsupportedRowsFailBeforeCompilation(t *testing.T) {
	for _, tc := range []struct{ file, code string }{{"inline_rows_binary.ail", "TST002"}, {"inline_rows_unsupported.ail", "TST001"}} {
		source, err := os.ReadFile("testdata/" + tc.file)
		if err != nil {
			t.Fatal(err)
		}
		res := runInlineTestsOnSource(t, string(source))
		for _, result := range res.Tests {
			if result.Status != StatusFail || !strings.Contains(result.Error, tc.code) {
				t.Fatalf("%+v", result)
			}
		}
	}
	// No source file or function binding exists: syntax rejection must precede both.
	result := NewRunner("").runTest(TestCase{IsInline: true, Body: []ast.Expr{&ast.Lambda{}}})
	if !strings.Contains(result.Error, "TST001") {
		t.Fatalf("%+v", result)
	}
}

func TestCompositeExpectedMismatchFailsRow(t *testing.T) {
	res := runInlineTestsOnSource(t, `module mismatch
export func values(x: int) -> list[int] ! {}
tests [ (2, [3]) ]
{ [x] }
`)
	if res.TotalTests != 1 || res.FailedTests != 1 || !strings.Contains(res.Tests[0].Error, "expected") {
		t.Fatalf("%+v", res)
	}
}

func TestInvalidRowDoesNotContaminateNeighbors(t *testing.T) {
	res := runInlineTestsOnSource(t, `module mixed_rows
export func id(x: int) -> int ! {}
tests [ (1, 1), (2, 1 + 1) ]
{ x }
test "neighbor" { id(3) == 3 }
`)
	if res.TotalTests != 3 || res.PassedTests != 2 || res.FailedTests != 1 {
		t.Fatalf("invalid row contaminated neighbors: %+v", res)
	}
}

// Every form that the grammar of rows accepts can be evaluated, on both engines:
// as an argument and as an expected value.
func TestRowGrammarEvaluationParity(t *testing.T) {
	path := writeEngineSource(t, "forms.ail", `module forms

type Season = SPRING | AUTUMN
type Block = Para(string) | Pair(int, Season)

pure func same[a](x: a) -> a
  tests [
    (2, 2), (-2, -2), (2.5, 2.5), (-2.5, -2.5), ("hi", "hi"), (true, true),
    (SPRING, SPRING), (Para("hi"), Para("hi")), (Pair(1, AUTUMN), Pair(1, AUTUMN)),
    ([2], [2]), ([[1], [2, 3]], [[1], [2, 3]]), ({value: 2, at: [SPRING]}, {value: 2, at: [SPRING]})
  ]
{ x }

pure func first(p: (int, string)) -> int
  tests [ ((1, "a"), 1) ]
{ match p { (n, _) => n } }

pure func unit(u: ()) -> () tests [ ((), ()) ] { u }

pure func seven() -> int tests [ ((), 7) ] { 7 }
`)
	for _, on := range []testEngine{onEvaluator, onlyVM} {
		res := runEngine(t, path, on, 0)
		if res.TotalTests != 15 || res.PassedTests != 15 {
			for _, tr := range res.Tests {
				if tr.Status != StatusPass {
					t.Errorf("%s: %s: %s", on, tr.Name, tr.Error)
				}
			}
			t.Errorf("%s: %d of %d rows passed, want 15 of 15", on, res.PassedTests, res.TotalTests)
		}
	}
}
