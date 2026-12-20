package testing

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/sunholo-data/ailang/internal/ast"
	"github.com/sunholo-data/ailang/internal/core"
	"github.com/sunholo-data/ailang/internal/lexer"
	"github.com/sunholo-data/ailang/internal/parser"
)

// #2392: inline test rows of a generic Num function must call the numeric
// variant matching each row's argument types (`inc$numF` for float rows) in
// both BuildInlineTestHarness and BuildClusterTestHarness.

func TestInlineNumericVariant_Repro2392(t *testing.T) {
	src := `module tr
pure func inc(x) tests [(1, 2), (2.5, 3.5)] { x + 1 }
export func main() -> () ! {IO} = println(show(inc(1)))
`
	dir := t.TempDir()
	path := filepath.Join(dir, "tr.ail")
	if err := os.WriteFile(path, []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	suite, exec := runWithExecutor(t, path, false, false)
	if exec.inlineRuns != 2 {
		t.Errorf("inline compiles = %d, want 2 (no extra compile for variants)", exec.inlineRuns)
	}
	if suite.TotalTests != 2 || suite.PassedTests != 2 || suite.FailedTests != 0 {
		t.Fatalf("passed=%d failed=%d total=%d, want 2/0/2: %+v",
			suite.PassedTests, suite.FailedTests, suite.TotalTests, suite.Tests)
	}
}

func TestInlineNumericVariant_Exported(t *testing.T) {
	src := `module tr_exp
export pure func inc(x) tests [(1, 2), (2.5, 3.5)] { x + 1 }
`
	dir := t.TempDir()
	path := filepath.Join(dir, "tr_exp.ail")
	if err := os.WriteFile(path, []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	res := runInlineTestsOnFile(t, path)
	if res.TotalTests != 2 || res.PassedTests != 2 || res.FailedTests != 0 {
		t.Fatalf("passed=%d failed=%d total=%d, want 2/0/2: %+v",
			res.PassedTests, res.FailedTests, res.TotalTests, res.Tests)
	}
}

func TestInlineNumericVariant_MultiParam(t *testing.T) {
	src := `module tr_multi
pure func pairInc(x, y)
  tests [
    ((1, 2), (2, 3)),
    ((1, 2.5), (2, 3.5)),
    ((1.5, 2), (2.5, 3)),
    ((1.5, 2.5), (2.5, 3.5))
  ]
{
  (x + 1, y + 1)
}
`
	dir := t.TempDir()
	path := filepath.Join(dir, "tr_multi.ail")
	if err := os.WriteFile(path, []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	res := runInlineTestsOnFile(t, path)
	if res.TotalTests != 4 || res.PassedTests != 4 || res.FailedTests != 0 {
		t.Fatalf("passed=%d failed=%d total=%d, want 4/0/4: %+v",
			res.PassedTests, res.FailedTests, res.TotalTests, res.Tests)
	}
}

func TestInlineNumericVariant_Cluster(t *testing.T) {
	src := `module tr_cluster
pure func helper(x) { x + 1 }
pure func inc2(x) tests [(1, 3), (2.5, 4.5)] { helper(helper(x)) }
export func main() -> () ! {IO} = println(show(inc2(1)))
`
	dir := t.TempDir()
	path := filepath.Join(dir, "tr_cluster.ail")
	if err := os.WriteFile(path, []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	res := runInlineTestsOnFile(t, path)
	if res.TotalTests != 2 || res.PassedTests != 2 || res.FailedTests != 0 {
		t.Fatalf("passed=%d failed=%d total=%d, want 2/0/2: %+v",
			res.PassedTests, res.FailedTests, res.TotalTests, res.Tests)
	}
}

func TestInlineNumericVariant_Moduleless(t *testing.T) {
	src := `pure func inc(x) tests [(1, 2), (2.5, 3.5)] { x + 1 }
`
	res := runInlineTestsOnSource(t, src)
	if res.TotalTests != 2 || res.PassedTests != 2 || res.FailedTests != 0 {
		t.Fatalf("passed=%d failed=%d total=%d, want 2/0/2: %+v",
			res.PassedTests, res.FailedTests, res.TotalTests, res.Tests)
	}
}

func TestInlineNumericVariant_BadNeighborDoesNotPoison(t *testing.T) {
	src := `module tr_bad_neighbor
pure func inc(x) tests [(1, 2), (2.5, 3.5)] { x + 1 }
pure func incBad(x) tests [("oops", 1), (2.5, 3.5)] { x + 1 }
`
	dir := t.TempDir()
	path := filepath.Join(dir, "tr_bad_neighbor.ail")
	if err := os.WriteFile(path, []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	res := runInlineTestsOnFile(t, path)
	byName := make(map[string]TestResult, len(res.Tests))
	for _, tc := range res.Tests {
		byName[tc.Name] = tc
	}
	for _, pass := range []string{"inc_test_1", "inc_test_2", "incBad_test_2"} {
		if r := byName[pass]; r.Status != StatusPass {
			t.Errorf("%s status = %v (err: %s), want PASS", pass, r.Status, r.Error)
		}
	}
	if r := byName["incBad_test_1"]; r.Status != StatusFail {
		t.Errorf("incBad_test_1 status = %v, want FAIL", r.Status)
	}
}

func TestBuildHarness_UsesVariantName(t *testing.T) {
	row := TestCase{
		Name: "inc_test_2",
		Body: []ast.Expr{&ast.Tuple{Elements: []ast.Expr{
			&ast.Literal{Kind: ast.FloatLit, Value: 2.5},
			&ast.Literal{Kind: ast.FloatLit, Value: 3.5},
		}}},
		IsInline:    true,
		FunctionCtx: "inc",
		ParamCount:  1,
		VariantName: "inc$numF",
	}

	assertCalls := func(t *testing.T, expr core.CoreExpr, want string) {
		t.Helper()
		letRec, ok := expr.(*core.LetRec)
		if !ok {
			t.Fatalf("expected *core.LetRec, got %T", expr)
		}
		letExpr, ok := letRec.Body.(*core.Let)
		if !ok {
			t.Fatalf("expected *core.Let, got %T", letRec.Body)
		}
		app, ok := letExpr.Value.(*core.App)
		if !ok {
			t.Fatalf("expected *core.App, got %T", letExpr.Value)
		}
		v, ok := app.Func.(*core.Var)
		if !ok || v.Name != want {
			t.Fatalf("harness called %v, want %q", app.Func, want)
		}
	}

	t.Run("inline_harness", func(t *testing.T) {
		h, err := BuildInlineTestHarness(core.RecBinding{Name: "inc"}, []TestCase{row})
		if err != nil {
			t.Fatal(err)
		}
		assertCalls(t, h, "inc$numF")
	})

	t.Run("cluster_harness", func(t *testing.T) {
		h, err := BuildClusterTestHarness(&PureCluster{FuncName: "inc"}, []TestCase{row})
		if err != nil {
			t.Fatal(err)
		}
		assertCalls(t, h, "inc$numF")
	})
}

func runInlineTestsOnFile(t *testing.T, path string) *SuiteResult {
	t.Helper()
	src, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	p := parser.New(lexer.New(string(src), path))
	file := p.ParseFile()
	if len(p.Errors()) > 0 {
		t.Fatalf("parse errors in %s: %v", path, p.Errors())
	}
	res, err := RunTestsFromFile(path, file)
	if err != nil {
		t.Fatalf("RunTestsFromFile(%s): %v", path, err)
	}
	return res
}
