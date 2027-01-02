package testing

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/sunholo-data/ailang/internal/ast"
	"github.com/sunholo-data/ailang/internal/eval"
	"github.com/sunholo-data/ailang/internal/loader"
	"github.com/sunholo-data/ailang/internal/pipeline"
)

// Executor handles evaluation of test expressions through the AILANG pipeline.
type Executor struct {
	modulePath     string
	packageDir     string
	sourceOverride *loader.SourceOverride
	sourceFile     *ast.File // Full source file for context
	// Every harness compile runs the pipeline in ModeCheck, as `ailang run`
	// does for a module file: the pipeline only compiles, and the harness
	// evaluates through newHarnessEvaluator. ModeEval also evaluated the root's
	// first declaration on a second evaluator whose builtins had no resolver,
	// and threw the value away (a value `let` there could hang the compile).
	modules    map[string]*loader.LoadedModule // Cached modules from last pipeline run
	rootModule string                          // Key in modules of the module under test (see cacheModules)
	// maxRecursionDepth is TestConfig.MaxRecursionDepth; 0 = evaluator default.
	maxRecursionDepth int
	// evaluator and strictBytecode are those of TestConfig; engine counts the
	// tests by the engine that ran them.
	evaluator      bool
	strictBytecode bool
	engine         EngineStats
	// interrupt, if not nil, stops what runs on either engine, the loading of a
	// program included (ContractExerciser.startLimit).
	interrupt *eval.Interrupt

	// The tests of a file share one compile (named_batch.go).
	batch                  *namedBatch
	batchFailure           *BatchFailure
	perBodyCompileFailures int    // compiles of one test that failed after a batch failure
	batchModuleError       string // the batch failed in the module itself (module_compile.go)
	pipelineRuns           int    // runNamedTestPipeline calls, for tests

	// contracts is the compile without tests that contracts use if there is no batch.
	contracts    *testCompile
	contractsErr error
}

// newEvaluator returns a fresh evaluator honouring the configured recursion
// limit. Every test-evaluation path builds its evaluator here, so
// `ailang test --max-recursion-depth` reaches all of them.
func (e *Executor) newEvaluator() *eval.CoreEvaluator {
	ev := eval.NewCoreEvaluator()
	ev.SetInterrupt(e.interrupt)
	if e.maxRecursionDepth > 0 {
		ev.SetMaxRecursionDepth(e.maxRecursionDepth)
	}
	return ev
}

// NewExecutor creates a new test executor.
func NewExecutor(modulePath string) *Executor {
	return &Executor{
		modulePath: modulePath,
		modules:    make(map[string]*loader.LoadedModule),
	}
}

// SetSourceFile sets the source file to provide context for test evaluation.
func (e *Executor) SetSourceFile(file *ast.File) {
	e.sourceFile = file
}

// EvaluateNamedTestBodyExprs evaluates the body expressions of a named test block.
//
// The body runs as a function of the file's shared compile, or of its own compile
// when that is unavailable. Returns its value, so the caller can check the bool
// pass/fail contract.
func (e *Executor) EvaluateNamedTestBodyExprs(bodyExprs []ast.Expr) (eval.Value, error) {
	if len(bodyExprs) == 0 {
		return nil, fmt.Errorf("named test block has no body expressions")
	}

	// Fold the body into one expression: the parser gives each `let x = ...;` as
	// an ast.Let without a body. FoldTestBody also lowers the checks, `assert`
	// (#590) and bare non-final expressions (#604), to a chain of `if`s with an
	// int result. checks is empty for a body without any.
	folded, checks := FoldTestBody(bodyExprs)
	if folded == nil {
		return nil, fmt.Errorf("named test block: FoldTestBody returned nil")
	}
	// Refused before it runs, batched or alone: the printed body would let a
	// local binder capture a builtin (body_hygiene.go).
	if err := bodyHygieneError(bodyExprs, folded); err != nil {
		return nil, err
	}
	var c *testCompile
	ent, ok := namedEntry{}, false
	if e.batch != nil {
		c = e.batch.testCompile
		ent, ok = e.batch.entries[bodyExprs[0]]
	}
	if !ok {
		var err error
		c, err = e.compileAlone(func(es *entrySource) namedEntry {
			title, line := e.titleOf(bodyExprs)
			ent = es.addBody("alone", title, line, bodyExprs, folded, checks)
			return ent
		})
		if err != nil {
			return nil, err
		}
	}
	calls, err := e.callers(c, ent)
	if err != nil {
		return nil, fmt.Errorf("evaluation error: %w", err)
	}
	val, err := calls[0](nil)
	if err != nil {
		if failed := nestedCheckFailure(err, ent.nested); failed != nil {
			return nil, failed
		}
		return nil, fmt.Errorf("evaluation error: %w", err)
	}
	return decodeEntry(val, ent)
}

// runNamedTestPipeline compiles a named-test body source (the stripped test
// module plus the body) through the full pipeline.
//
// The source is materialised as the pipeline's root file in a PRIVATE temp
// dir, never in the package dir (#1502): a copy next to the source was
// removed only by a defer, so any interrupted run (CI timeout SIGTERM,
// Ctrl-C, SIGKILL) left it behind for `pkg quality`, `publish` and the next
// `ailang test` to pick up as a real module. Sibling imports and the
// manifest still resolve against the package: the pipeline's loader base and
// package search both use PackageDir (below), not the root file's directory.
// TransientRoot tells the pipeline the root's path is not a module location
// (no MOD010 warning naming the temp file, no cache entry).
func (e *Executor) runNamedTestPipeline(combinedSource string, hasModule bool) (pipeline.Result, error) {
	baseName := "body"
	if e.modulePath != "" {
		baseName = strings.TrimSuffix(filepath.Base(e.modulePath), ".ail")
	}
	e.pipelineRuns++
	tmpDir, err := os.MkdirTemp("", "ailang-namedtest-*")
	if err != nil {
		return pipeline.Result{}, fmt.Errorf("failed to create temp dir for named test body: %w", err)
	}
	defer os.RemoveAll(tmpDir)
	pipelineFilename := filepath.Join(tmpDir, baseName+".ail")
	if !hasModule {
		// No module declaration — prepend a synthetic one.
		combinedSource = fmt.Sprintf("module _test/%s\n\n%s", baseName, combinedSource)
	}
	if err := os.WriteFile(pipelineFilename, []byte(combinedSource), 0o600); err != nil {
		return pipeline.Result{}, fmt.Errorf("failed to write named test body: %w", err)
	}

	// Derive the package directory from the source file path so the pipeline's
	// package resolver finds ailang.toml/ailang.lock next to the source file
	// (not in the process CWD, which differs when running `go test`).
	pkgDir := e.packageDir
	if pkgDir == "" && e.modulePath != "" {
		pkgDir = namedTestLoaderDir(e.modulePath, e.sourceFile)
	}

	cfg := pipeline.Config{
		SkipTestRowValidation: true,
		Mode:                  pipeline.ModeCheck,
		RelaxModules:          true,
		PackageDir:            pkgDir,
		TransientRoot:         true,
	}
	pipelineSrc := pipeline.Source{
		Code:           combinedSource,
		Filename:       pipelineFilename,
		SourceOverride: e.sourceOverride,
		IsREPL:         false,
	}

	res, err := pipeline.Run(cfg, pipelineSrc)
	if err != nil {
		return pipeline.Result{}, fmt.Errorf("pipeline error: %w", err)
	}
	if res.Artifacts.Core == nil {
		return pipeline.Result{}, fmt.Errorf("pipeline produced no Core program")
	}
	if len(res.Artifacts.Core.Decls) == 0 {
		return pipeline.Result{}, fmt.Errorf("Core program has no declarations")
	}
	return res, nil
}

// decodeCheckSentinel converts the int sentinel produced by FoldTestBody's
// assert lowering back into the runner's pass/fail contract (#590).
//
//	0     → *eval.BoolValue{true} — every check passed
//	k ≥ 1 → error naming check k, the FIRST check to evaluate false
//
// The runner surfaces the returned error text verbatim as result.Error
// (runner.go, runNamedTest), so a failing assert reports which assertion failed,
// its source text and its ORIGINAL position — not a bare "expected true, got
// false", and not a position inside the internal round-trip temp file.
func decodeCheckSentinel(val eval.Value, checks []CheckInfo) (eval.Value, error) {
	intVal, ok := val.(*eval.IntValue)
	if !ok {
		return nil, fmt.Errorf("named test assert lowering: expected int sentinel, got %T", val)
	}
	if intVal.Value == 0 {
		return &eval.BoolValue{Value: true}, nil
	}
	for _, c := range checks {
		if c.Ordinal == intVal.Value {
			// Quote back exactly what the user wrote.  A trailing bare expression in
			// an assert-bearing body is a check too, but it is not an `assert`, and
			// showing it as one puts source in the diagnostic that is not in the file.
			if c.IsAssert {
				return nil, fmt.Errorf("assertion %d failed: `assert %s` (at %s)",
					c.Ordinal, c.Source, c.Pos.String())
			}
			return nil, fmt.Errorf("check %d failed: `%s` (at %s)",
				c.Ordinal, c.Source, c.Pos.String())
		}
	}
	// Unreachable unless the sentinel and the CheckInfo table disagree — report
	// loudly rather than silently passing the test.
	return nil, fmt.Errorf("assertion %d failed (no source recorded for check %d of %d)",
		intVal.Value, intVal.Value, len(checks))
}
