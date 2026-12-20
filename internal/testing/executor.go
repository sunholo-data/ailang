package testing

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/sunholo-data/ailang/internal/ast"
	"github.com/sunholo-data/ailang/internal/core"
	"github.com/sunholo-data/ailang/internal/eval"
	"github.com/sunholo-data/ailang/internal/loader"
	"github.com/sunholo-data/ailang/internal/pipeline"
)

// Executor handles evaluation of test expressions through the AILANG pipeline.
type Executor struct {
	modulePath string
	sourceFile *ast.File // Full source file for context
	// Every harness compile runs the pipeline in ModeCheck, as `ailang run`
	// does for a module file: the pipeline only compiles, and the harness
	// evaluates through newHarnessEvaluator. ModeEval also evaluated the root's
	// first declaration on a second evaluator whose builtins had no resolver,
	// and threw the value away (a value `let` there could hang the compile).
	modules    map[string]*loader.LoadedModule // Cached modules from last pipeline run
	rootModule string                          // Key in modules of the module under test (see cacheModules)
	lastMeta   map[string]*core.DeclMeta       // Cached Core.Meta from last pipeline run (lowered contracts)
	// lastRowVariants maps inline test names ("<func>_test_<n>") to the
	// numeric variant binding each row instantiates (#2392).
	lastRowVariants map[string]string
	// maxRecursionDepth is TestConfig.MaxRecursionDepth; 0 = evaluator default.
	maxRecursionDepth int
	// bytecode / strictBytecode are TestConfig.Bytecode / StrictBytecode
	// (#1487); engine counts where named-test bodies actually ran.
	bytecode       bool
	strictBytecode bool
	engine         EngineStats

	// Named tests share one compile per file (named_batch.go).
	batch                  *namedBatch
	batchResult            pipeline.Result
	batchFailure           *BatchFailure
	perBodyCompileFailures int    // per-body compiles that failed after a batch failure
	batchModuleError       string // the batch failed in the module itself (module_compile.go)
	pipelineRuns           int    // runNamedTestPipeline calls, for tests

	// Inline-test compiles, memoized per file (#1328): every inline test used
	// to compile the module twice (binding + cluster), so a 41-test file paid
	// 82 compiles. The input is the same file each time, so the result is too.
	inlineCompiles map[string]inlineCompile
	inlineRuns     int // pipeline.Run calls made by inline tests, for tests
}

type inlineCompile struct {
	res pipeline.Result
	err error
}

// runInlineCompile runs the pipeline once per key and replays the result
// (or the error: the same input fails the same way) for every later inline
// test of the file. Callers cache modules from the result as before, so the
// evaluator setup that follows each call is unchanged.
func (e *Executor) runInlineCompile(key string, cfg pipeline.Config, src pipeline.Source) (pipeline.Result, error) {
	if c, ok := e.inlineCompiles[key]; ok {
		return c.res, c.err
	}
	e.inlineRuns++
	res, err := pipeline.Run(cfg, src)
	if e.inlineCompiles == nil {
		e.inlineCompiles = make(map[string]inlineCompile)
	}
	e.inlineCompiles[key] = inlineCompile{res: res, err: err}
	return res, err
}

// newEvaluator returns a fresh evaluator honouring the configured recursion
// limit. Every test-evaluation path builds its evaluator here, so
// `ailang test --max-recursion-depth` reaches all of them.
func (e *Executor) newEvaluator() *eval.CoreEvaluator {
	ev := eval.NewCoreEvaluator()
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

// LastDeclMeta returns the cached DeclMeta for the given function from the most
// recent pipeline run (populated by ExtractFunctionBinding). Nil if not present.
//
// M-DX26 Phase 5.1: used to access the *already-lowered* ensures predicate
// (i.e. with arithmetic ops resolved to typed dictionary calls), avoiding the
// need to re-implement OpLowering on the surface AST in the test harness.
func (e *Executor) LastDeclMeta(funcName string) *core.DeclMeta {
	if e.lastMeta == nil {
		return nil
	}
	return e.lastMeta[funcName]
}

// SetSourceFile sets the source file to provide context for test evaluation.
func (e *Executor) SetSourceFile(file *ast.File) {
	e.sourceFile = file
}

// EvaluateEnsuresHarnessFromCore is the lowered-Core variant — accepts a predicate
// that has already been through OpLowering (typically pulled from
// `result.Artifacts.Core.Meta[funcName].Contracts[i].Expr`).
//
// M-DX26 Phase 5.1: this is the path the runner uses so arithmetic operators
// in ensures predicates work without re-implementing OpLowering on the AST side.
func (e *Executor) EvaluateEnsuresHarnessFromCore(binding core.RecBinding, params []EnsuresParam, predicateCore core.CoreExpr) (eval.Value, error) {
	return e.evaluateEnsuresHarnessCore(BuildEnsuresPropertyHarnessFromCore(binding, params, predicateCore))
}

// EvaluateRequiresHarnessFromCore evaluates a requires-clause predicate against
// generated parameter values. M-DX26 Phase 5.2.
//
// `requires` does NOT need a function binding — the predicate runs before the
// function would be called and references parameters only. Returns the predicate's
// BoolValue: true = requires holds (inputs are in-contract), false = requires
// violated (test discarded).
func (e *Executor) EvaluateRequiresHarnessFromCore(params []EnsuresParam, predicateCore core.CoreExpr) (eval.Value, error) {
	return e.evaluateEnsuresHarnessCore(BuildRequiresPropertyHarnessFromCore(params, predicateCore))
}

// evaluateEnsuresHarnessCore is the shared evaluation step for both AST and Core entry points.
func (e *Executor) evaluateEnsuresHarnessCore(harnessExpr core.CoreExpr) (eval.Value, error) {

	coreProg := &core.Program{
		Decls: []core.CoreExpr{harnessExpr},
	}

	evaluator, err := e.newHarnessEvaluator()
	if err != nil {
		return nil, fmt.Errorf("ensures harness evaluation failed: %w", err)
	}

	result, err := evaluator.EvalCoreProgram(coreProg)
	if err != nil {
		return nil, fmt.Errorf("ensures harness evaluation failed: %w", err)
	}
	return result, nil
}

// EvaluateNamedTestBodyExprs evaluates the body expressions of a named test block.
//
// This is the execution path for `test "name" { <exprs> }` blocks.
// It retains module declarations, removes test/property blocks, and compiles
// the folded body as a pure entry through the full pipeline. The evaluator
// calls that entry with module-scoped bindings, just as the batch and VM do.
//
// Returns the final evaluated value so the caller can check the bool pass/fail contract.
func (e *Executor) EvaluateNamedTestBodyExprs(bodyExprs []ast.Expr) (eval.Value, error) {
	if len(bodyExprs) == 0 {
		return nil, fmt.Errorf("named test block has no body expressions")
	}

	// Build source: stripped file content + body expressions appended.
	// Try to read the source file; fall back to empty if unavailable (unit tests with fake paths).
	var baseSource string
	var lineMap []int
	ent := e.entryForBody(bodyExprs)
	var hasModule bool
	if e.sourceFile != nil {
		hasModule = e.sourceFile.Module != nil
		src, err := os.ReadFile(e.modulePath)
		if err == nil {
			baseSource, lineMap = e.stripTestBlocks(string(src), e.sourceFile)
		}
		// If read fails, baseSource stays empty — we'll wrap in a synthetic module below.
	}

	// Fold body expressions into a single nested expression.
	// Named test blocks use semicolons to separate bindings (let x = ...; let y = ...)
	// which the parser emits as separate ast.Let nodes with Body==nil.  We must
	// chain them before printing so we produce valid AILANG ("let x = ... in ...").
	//
	// FoldTestBody additionally lowers top-level checks — `assert` statements
	// (#590) and bare non-final expressions (#604) — into a short-circuiting
	// `if` chain over an int sentinel. `checks` is empty for bodies with
	// neither (one expression, or lets + a final expression), which keep the
	// legacy bool path unchanged.
	folded, checks := FoldTestBody(bodyExprs)
	if folded == nil {
		return nil, fmt.Errorf("named test block: FoldTestBody returned nil")
	}
	// Refused before either path runs it, batched or per-body: the printed
	// body would let a local binder capture a builtin (body_hygiene.go).
	if err := bodyHygieneError(bodyExprs, folded); err != nil {
		return nil, err
	}
	if ent, ok := e.batchedEntry(bodyExprs); ok {
		if val, handled, err := e.evaluateBatched(ent); handled {
			return val, err
		}
	}
	nested := ast.NestedCheckMessages(bodyExprs, PrintAILANGSource)

	// --bytecode (#1487): run the body on the VM when it compiles; otherwise
	// fall back to the evaluator below, unless --strict-bytecode.
	if e.bytecode {
		val, vmErr := e.evalNamedTestBodyOnVM(baseSource, hasModule, folded, len(checks) > 0)
		if vmErr != nil {
			vmErr = &mappedError{msg: e.mapEntryCompileError(vmErr.Error(), ent, lineMap), err: vmErr}
		}
		switch {
		case vmErr == nil:
			e.engine.VMBodies++
			if len(checks) > 0 {
				return decodeCheckSentinel(val, checks)
			}
			return val, nil
		case nestedCheckFailure(vmErr, nested) != nil:
			// The body ran on the VM and a nested check failed (#614).
			e.engine.VMBodies++
			return nil, nestedCheckFailure(vmErr, nested)
		case e.strictBytecode:
			e.engine.StrictFailures++
			return nil, fmt.Errorf("--strict-bytecode: %w", vmErr)
		default:
			e.engine.noteFallback(vmErr)
		}
	}

	// Use a pure function on the evaluator fallback too. A free top-level
	// expression does not enforce the named-test purity contract when it
	// calls a retained effectful helper.
	es := newEntrySource(baseSource)
	generated := es.add(namedTestEntry, "", PrintAILANGSource(folded), ent.testLine)
	ent.first, ent.last = generated.first, generated.last

	pipelineResult, err := e.runNamedTestPipeline(es.String(), hasModule)
	if err != nil {
		if e.batchFailure != nil {
			e.perBodyCompileFailures++
		}
		return nil, &mappedError{msg: e.mapEntryCompileError(err.Error(), ent, lineMap), err: err}
	}

	// Cache modules for future use.
	e.cacheModules(&pipelineResult)

	// Evaluate all decls; EvalCoreProgram returns the last value.
	// This ensures function bindings are in scope when the body expression is evaluated.
	evaluator, err := e.newHarnessEvaluator()
	if err != nil {
		return nil, fmt.Errorf("evaluation error: %w", err)
	}

	fn, ok := evaluator.Env().Get(e.rootModule + "." + namedTestEntry)
	if !ok {
		return nil, fmt.Errorf("test body entry is not bound in the test harness")
	}
	val, err := evaluator.CallValueN(fn, nil)
	if err != nil {
		if failed := nestedCheckFailure(err, nested); failed != nil {
			return nil, failed
		}
		return nil, fmt.Errorf("evaluation error: %w", err)
	}

	// Assert-bearing bodies evaluate to an int sentinel rather than a bool;
	// translate it back into the runner's bool pass/fail contract.
	if len(checks) > 0 {
		return decodeCheckSentinel(val, checks)
	}
	return val, nil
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
	pkgDir := ""
	if e.modulePath != "" {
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
		Code:     combinedSource,
		Filename: pipelineFilename,
		IsREPL:   false,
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

// EvaluateInlineTestsWithHarness evaluates inline tests using the test harness builder.
// This is the PREFERRED method for inline tests.
func (e *Executor) EvaluateInlineTestsWithHarness(binding core.RecBinding, tests []TestCase) (*eval.TupleValue, error) {
	// Build test harness using the harness builder
	harnessExpr, err := buildInlineTestHarness(binding, tests, e.inlineRowImportRefs())
	if err != nil {
		return nil, err
	}

	// Wrap harness in a Core program for evaluation
	coreProg := &core.Program{
		Decls: []core.CoreExpr{harnessExpr},
	}

	// Evaluate the harness
	evaluator, err := e.newHarnessEvaluator()
	if err != nil {
		return nil, fmt.Errorf("harness evaluation failed: %w", err)
	}

	result, err := evaluator.EvalCoreProgram(coreProg)
	if err != nil {
		return nil, fmt.Errorf("harness evaluation failed: %w", err)
	}

	// Result should be a tuple of actual values
	tupleResult, ok := result.(*eval.TupleValue)
	if !ok {
		return nil, fmt.Errorf("harness should return tuple, got %T", result)
	}

	return tupleResult, nil
}

// ExtractFunctionBinding extracts a Core LetRec binding for a function from source code.
func (e *Executor) ExtractFunctionBinding(functionName string, sourceFile *ast.File) (*core.RecBinding, error) {
	return e.extractFunctionBinding(functionName, functionName, sourceFile)
}

// inlineRowVariant returns the numeric variant binding name for inline test
// testName (e.g. "inc_test_2" -> "inc$numF"), or "" when the row calls the
// base function (#2392).
func (e *Executor) inlineRowVariant(testName string) string {
	if e.lastRowVariants == nil {
		return ""
	}
	return e.lastRowVariants[testName]
}

// extractFunctionBinding extracts targetFunc's Core binding from the compiled
// module containing sourceFunc (which may differ when targetFunc is a numeric
// variant such as "inc$numF", #2392).
func (e *Executor) extractFunctionBinding(sourceFunc, targetFunc string, sourceFile *ast.File) (*core.RecBinding, error) {
	// Find the function declaration in the AST
	var funcDecl *ast.FuncDecl
	for _, f := range sourceFile.Funcs {
		if f.Name == sourceFunc {
			funcDecl = f
			break
		}
	}

	if funcDecl == nil {
		return nil, fmt.Errorf("function '%s' not found in source file", sourceFunc)
	}

	// Read original source file to get actual source code
	sourceCode, err := os.ReadFile(e.modulePath)
	if err != nil {
		return nil, fmt.Errorf("failed to read source file: %w", err)
	}

	// Strip out non-pure functions. Only the module-less branch below compiles
	// this text: with a module file the pipeline reloads source from disk, so
	// every function of a module file shares one compile (memo key "binding").
	strippedSource := e.stripNonPureFunctions(string(sourceCode), sourceFile, sourceFunc)

	pipelineFilename := e.modulePath
	memoKey := "binding"
	if sourceFile.Module == nil {
		memoKey = "binding:" + sourceFunc
		// Write temp file with synthetic module so the module pipeline can load it
		tmpDir, tmpErr := os.MkdirTemp("", "ailang-test-*")
		if tmpErr != nil {
			return nil, fmt.Errorf("failed to create temp dir for module-less test: %w", tmpErr)
		}
		defer os.RemoveAll(tmpDir)
		baseName := strings.TrimSuffix(filepath.Base(e.modulePath), ".ail")
		tmpFile := filepath.Join(tmpDir, filepath.Base(e.modulePath))
		syntheticSource := fmt.Sprintf("module _test/%s\n\n%s", baseName, strippedSource)
		if writeErr := os.WriteFile(tmpFile, []byte(syntheticSource), 0644); writeErr != nil {
			return nil, fmt.Errorf("failed to write temp file for module-less test: %w", writeErr)
		}
		pipelineFilename = tmpFile
	}
	cfg := e.inlineModuleConfig()
	src := pipeline.Source{
		Code:     strippedSource,
		Filename: pipelineFilename,
		IsREPL:   false,
	}

	result, err := e.runInlineCompile(memoKey, cfg, src)
	if err != nil {
		return nil, fmt.Errorf("failed to elaborate source: %w", err)
	}

	// Cache the modules from the pipeline result for use in test harness evaluation
	e.cacheModules(&result)

	// Extract the LetRec binding from the Core program
	if result.Artifacts.Core == nil {
		return nil, fmt.Errorf("pipeline did not produce Core program")
	}

	// M-DX26 Phase 5.1: Cache the elaborated + lowered Meta so runEnsuresProperty
	// can pull the already-lowered ensures predicate (arithmetic ops resolved).
	e.lastMeta = result.Artifacts.Core.Meta
	e.lastRowVariants = result.Artifacts.Core.InlineRowVariants

	// Search for the function binding in Core.Decls
	for _, decl := range result.Artifacts.Core.Decls {
		if letRec, ok := decl.(*core.LetRec); ok {
			for _, binding := range letRec.Bindings {
				if binding.Name == targetFunc {
					return &binding, nil
				}
			}
		}

		if let, ok := decl.(*core.Let); ok {
			if let.Name == targetFunc {
				binding := core.RecBinding{
					Name:  let.Name,
					Value: let.Value,
				}
				return &binding, nil
			}
		}
	}

	return nil, fmt.Errorf("function '%s' not found in Core program", targetFunc)
}

// EvaluateExpectedExpr shares conversion and the module-scoped evaluator with inputs.
func (e *Executor) EvaluateExpectedExpr(expr ast.Expr) (eval.Value, error) {
	if problem := ast.RowExprSupported(expr); problem != nil {
		return nil, problem
	}
	c, err := astExprToCoreWithImports(expr, e.inlineRowImportRefs())
	if err != nil {
		return nil, err
	}
	ev, err := e.newHarnessEvaluator()
	if err != nil {
		return nil, err
	}
	return ev.EvalCoreProgram(&core.Program{Decls: []core.CoreExpr{c}})
}

// CompareValues checks if two values are equal.
func (e *Executor) CompareValues(actual, expected eval.Value) bool {
	return equalValues(actual, expected)
}

// EvaluateInlineTestsWithCluster evaluates inline tests for a function with
// cross-function dependencies. The cluster must come from
// ExtractPureClusterForFunction, which is where purity is enforced.
func (e *Executor) EvaluateInlineTestsWithCluster(
	cluster *PureCluster,
	tests []TestCase,
) (*eval.TupleValue, error) {
	harnessExpr, err := buildClusterTestHarness(cluster, tests, e.inlineRowImportRefs())
	if err != nil {
		return nil, err
	}
	harnessProgram := &core.Program{
		Decls: []core.CoreExpr{harnessExpr},
	}

	evaluator, err := e.newHarnessEvaluator()
	if err != nil {
		return nil, fmt.Errorf("cluster harness evaluation failed: %w", err)
	}

	result, err := evaluator.EvalCoreProgram(harnessProgram)
	if err != nil {
		return nil, fmt.Errorf("cluster harness evaluation failed: %w", err)
	}

	tupleResult, ok := result.(*eval.TupleValue)
	if !ok {
		return nil, fmt.Errorf("harness should return tuple, got %T", result)
	}

	return tupleResult, nil
}

// ExtractPureClusterForFunction compiles the module and extracts the pure
// dependency cluster for functionName via ExtractPureCluster, the single
// implementation of the purity gate. A *PurityError means the function under
// test is effectful: inline tests run without capabilities, so the caller must
// report it rather than fall back to another harness.
func (e *Executor) ExtractPureClusterForFunction(functionName string) (*PureCluster, error) {
	sourceCode, err := os.ReadFile(e.modulePath)
	if err != nil {
		return nil, fmt.Errorf("failed to read source file: %w", err)
	}

	cfg := pipeline.Config{
		SkipTestRowValidation: true,
		Mode:                  pipeline.ModeCheck,
	}
	src := pipeline.Source{
		// With a filename, the module pipeline reloads source from disk
		// (internal/pipeline/pipeline.go), so an in-memory strip here would be dead.
		// Keep Code truthful for the file.size_bytes telemetry attribute.
		Code:     string(sourceCode),
		Filename: e.modulePath,
		IsREPL:   false,
	}

	// One compile per file: the input is the file on disk whatever the
	// function (memo key "cluster"; it stays separate from "binding" because
	// it runs without RelaxModules, and its failure routes to the binding
	// harness).
	result, err := e.runInlineCompile("cluster", cfg, src)
	if err != nil {
		return nil, fmt.Errorf("failed to elaborate source: %w", err)
	}

	if result.Artifacts.Core == nil {
		return nil, fmt.Errorf("pipeline did not produce Core program")
	}

	e.cacheModules(&result)

	if result.Artifacts.CoreTI == nil {
		// Without type info every binding would read as pure (IsPure).
		return nil, fmt.Errorf("pipeline did not produce Core type info; cannot check purity of '%s'", functionName)
	}

	coreProg := result.Artifacts.Core
	g := BuildCallGraph(coreProg)
	sccs := ComputeSCCs(g)
	return ExtractPureCluster(functionName, g, sccs, result.Artifacts.CoreTI)
}
