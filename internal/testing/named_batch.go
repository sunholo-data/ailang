package testing

// The tests of a file compile ONCE (M-TEST-RUNNER-COMPILE-ONCE,
// design_docs/implemented/v0_52_2/m-test-runner-compile-once.md).
//
// prepareTests compiles the module under test, without its test blocks, with
// functions for the tests behind it:
//
//	pure func __namedtest_<k>() { <body k> }
//	pure func __namedtest_got_<k>() { <function>(<inputs of row k>) }
//	pure func __namedtest_want_<k>() { <expected value of row k> }
//	pure func __namedtest_prop_<k>(<binder>: <type>, ...) { <predicate> }
//
// They have no return type, since a body need not type as bool. Every test calls
// its functions on a fresh VM (vm_program.go) or evaluator over that one result.
//
// D1 (ratified 2026-10-06): if this compile fails, the run says so and every test
// is compiled by itself, so that one that does not type-check fails alone, with
// its own message. The notice is never silent: if every test then compiles alone,
// the harness has a bug, and the notice says to report it.

import (
	"context"
	"fmt"
	"github.com/sunholo-data/ailang/internal/strutil"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/sunholo-data/ailang/internal/ast"
	"github.com/sunholo-data/ailang/internal/eval"
	"github.com/sunholo-data/ailang/internal/loader"
	"github.com/sunholo-data/ailang/internal/pipeline"
)

// namedBatchPrefix starts the names of the functions for tests. It is reserved.
const namedBatchPrefix = "__namedtest_"

// testCompile is a compile of the module under test and of functions for tests.
type testCompile struct {
	res       pipeline.Result
	modules   map[string]*loader.LoadedModule
	root      string
	lineMap   []int    // line i+1 of the compiled source → line of the user's file
	functions []string // the functions for tests

	// The program for the VM, made on first use.
	program    *vmProgram
	programErr error
	loaded     bool
}

// vm loads the functions for tests, and the functions with a contract, on the VM.
func (c *testCompile) vm(maxDepth int) (*vmProgram, error) {
	return c.vmCtx(context.Background(), maxDepth)
}

// vmCtx is vm bounded by ctx for top-level value loading. Context cancellations
// are not cached so a later call with a fresh deadline can still load.
func (c *testCompile) vmCtx(ctx context.Context, maxDepth int) (*vmProgram, error) {
	if !c.loaded {
		functions := c.functions
		for name, meta := range c.res.Artifacts.Core.Meta {
			if clauses := clauseNames(name, meta); len(clauses) > 0 {
				functions = append(functions, name)
				for _, names := range clauses {
					functions = append(functions, names...)
				}
			}
		}
		prog, err := loadVMProgram(ctx, c.res, maxDepth, functions)
		if isContextErr(err) {
			return nil, err
		}
		c.loaded = true
		c.program, c.programErr = prog, err
	}
	return c.program, c.programErr
}

// newCompile keeps a pipeline result for tests, and makes its modules the current ones.
func (e *Executor) newCompile(res pipeline.Result, lineMap []int, functions ...string) *testCompile {
	e.cacheModules(&res)
	return &testCompile{res: res, modules: e.modules, root: e.rootModule, lineMap: lineMap, functions: functions}
}

// namedBatch is the one compile that the tests of a file share.
type namedBatch struct {
	*testCompile
	entries map[ast.Expr]namedEntry      // named tests, by the first expression of the body
	rows    map[ast.Expr]rowEntries      // inline rows, by their (input, expected) tuple
	props   map[*ast.Property]namedEntry // forall properties (property_batch.go)
}

// rowEntries are the functions for the actual and the expected value of a row.
type rowEntries struct{ got, want namedEntry }

type namedEntry struct {
	title  string
	name   string
	checks []CheckInfo
	// nested are the body's nested-check failure messages (#614), so a halt
	// is recognised as this body's own check (body_hygiene.go).
	nested []string
	// Lines [first, last] of this entry in the batched source, and the test's
	// own line in the user's file, for mapping runtime-error positions (D5).
	first, last, testLine int
	// what reports a position inside the entry: "test body", "inline test" or "property"
	label string
}

// BatchFailure records a file whose named tests could not share one compile.
type BatchFailure struct {
	Module string `json:"module"`
	Reason string `json:"reason"`
	// HarnessBug is set when every body then compiled on its own: the batch,
	// not the user's code, was at fault.
	HarnessBug bool `json:"harness_bug"`
	// userCause: the failure is explained without a harness bug (a reserved
	// name), so HarnessBug is never inferred.
	userCause bool
}

// Notice is the one-line stderr report for this failure.
func (f BatchFailure) Notice() string {
	msg := fmt.Sprintf("tests in %s: could not share one compile (%s); compiled each test separately",
		f.Module, firstLine(f.Reason))
	if f.HarnessBug {
		msg += " — every body compiles on its own, so this is an ailang test harness bug; please report it"
	}
	return msg
}

// prepareTests compiles the tests of the file in one pipeline run. It is a no-op
// when there is nothing to compile; on failure it records a BatchFailure, and
// each test is compiled by itself.
func (e *Executor) prepareTests(cases []TestCase, properties []PropertyCase) {
	e.batch, e.batchFailure, e.perBodyCompileFailures, e.batchModuleError = nil, nil, 0, ""
	if e.sourceFile == nil {
		return
	}
	src, err := os.ReadFile(e.modulePath)
	if err != nil {
		return // each test reports the unreadable source itself
	}
	for _, f := range e.sourceFile.Funcs {
		if strings.HasPrefix(f.Name, namedBatchPrefix) {
			e.batchFailure = &BatchFailure{Module: e.modulePath, userCause: true,
				Reason: fmt.Sprintf("the module declares %s, a name reserved for the test harness", f.Name)}
			return
		}
	}

	base, lineMap := e.stripTestBlocks(string(src), e.sourceFile)
	es := newEntrySource(base)
	b := &namedBatch{entries: map[ast.Expr]namedEntry{}, rows: map[ast.Expr]rowEntries{}, props: map[*ast.Property]namedEntry{}}
	moduleAlone := false // compile also if there is no function for a test
	for _, tc := range cases {
		if len(tc.Body) == 0 {
			continue
		}
		if tc.IsInline {
			moduleAlone = true // report an error of the module, not that a row cannot run
			if e.rowProblem(tc) == nil {
				b.rows[tc.Body[0]] = es.addRow(strconv.Itoa(len(b.rows)), tc)
			}
			continue
		}
		// A body bodyHygieneError refuses still compiles here harmlessly: the
		// executor refuses it before looking up its batched entry.
		if folded, checks := FoldTestBody(tc.Body); folded != nil { // or the test reports it
			b.entries[tc.Body[0]] = es.addBody(strconv.Itoa(len(b.entries)), tc.Name, tc.Location.Line, tc.Body, folded, checks)
		}
	}
	for _, pc := range properties {
		if isForall(pc.Property) {
			b.props[pc.Property] = es.addProperty(strconv.Itoa(len(b.props)), pc.Name, pc.Property)
		} else if pc.Function != nil && len(capabilityEffects(pc.Function)) == 0 {
			moduleAlone = true
		}
	}
	if len(es.functions) == 0 && !moduleAlone {
		return
	}

	res, err := e.runNamedTestPipeline(es.String(), e.sourceFile.Module != nil)
	if err != nil {
		reason := e.mapPositions(err.Error(), namedEntry{}, lineMap)
		for _, ent := range es.entries {
			if strings.Contains(err.Error(), "Effect checking failed for function '"+ent.name+"'\n") {
				reason = e.mapEntryEffectError(reason, ent)
				break
			}
		}
		e.batchFailure = &BatchFailure{Module: e.modulePath, Reason: reason}
		if moduleErrorOutsideEntries(err.Error(), len(lineMap)) { // module_compile.go
			e.batchModuleError = reason
		}
		return
	}
	b.testCompile = e.newCompile(res, lineMap, es.functions...)
	e.batch = b
}

// compileAlone compiles the module with the functions that add, if any, makes for one test.
func (e *Executor) compileAlone(add func(es *entrySource) namedEntry) (*testCompile, error) {
	var base string
	var lineMap []int
	if e.sourceFile != nil {
		src, err := os.ReadFile(e.modulePath)
		if err != nil {
			return nil, fmt.Errorf("failed to read source file: %w", err)
		}
		base, lineMap = e.stripTestBlocks(string(src), e.sourceFile)
	}
	es := newEntrySource(base)
	var ent namedEntry
	if add != nil {
		ent = add(es)
	}
	res, err := e.runNamedTestPipeline(es.String(), e.sourceFile != nil && e.sourceFile.Module != nil)
	if err != nil {
		if e.batchFailure != nil {
			e.perBodyCompileFailures++
		}
		// The error names the private temp file; point it at the user's file and
		// the test's own line instead (D5).
		return nil, &mappedError{msg: e.mapEntryCompileError(err.Error(), ent, lineMap), err: err}
	}
	return e.newCompile(res, lineMap, es.functions...), nil
}

// finishTests completes the failure record once every test has run.
func (e *Executor) finishTests() *BatchFailure {
	if e.batchFailure != nil && e.perBodyCompileFailures == 0 && !e.batchFailure.userCause {
		e.batchFailure.HarnessBug = true
	}
	return e.batchFailure
}

// callers returns the functions of one test in c. They all run on the same engine:
// the VM if it can, and the run did not ask for the evaluator. Positions in their
// errors are those of the user's file.
func (e *Executor) callers(c *testCompile, ents ...namedEntry) ([]propertyCall, error) {
	// Each compile has modules of its own.
	e.modules, e.rootModule = c.modules, c.root
	calls := make([]propertyCall, len(ents))
	all := func(find func(*testCompile, string) (propertyCall, error)) error {
		for i, ent := range ents {
			call, err := find(c, ent.name)
			if err != nil {
				return e.mappedTo(c, ent, err)
			}
			calls[i] = func(args []eval.Value) (eval.Value, error) {
				v, err := call(args)
				if err != nil {
					return nil, e.mappedTo(c, ent, err)
				}
				return v, nil
			}
		}
		return nil
	}
	onEvaluator, err := e.choose(func() error { return all(e.vmCall) })
	if onEvaluator {
		err = all(e.evaluatorCall)
	}
	return calls, err
}

func (e *Executor) mappedTo(c *testCompile, ent namedEntry, err error) error {
	return &mappedError{msg: e.mapEntryCompileError(err.Error(), ent, c.lineMap), err: err}
}

func (e *Executor) vmCall(c *testCompile, name string) (propertyCall, error) {
	program, err := c.vm(e.maxRecursionDepth)
	if err != nil {
		return nil, err
	}
	return program.vmCall(name)
}

// evaluatorCall binds the function on a fresh evaluator, which serves every call.
func (e *Executor) evaluatorCall(c *testCompile, name string) (propertyCall, error) {
	ev, err := e.newHarnessEvaluator()
	if err != nil {
		return nil, err
	}
	fn, ok := ev.Env().Get(c.root + "." + name)
	if !ok {
		return nil, fmt.Errorf("test function %s is not bound in the test harness", name)
	}
	return func(args []eval.Value) (eval.Value, error) { return ev.CallValueN(fn, args) }, nil
}

// mappedError carries the position-mapped message and keeps the original
// error reachable for errors.Is / errors.As.
type mappedError struct {
	msg string
	err error
}

func (m *mappedError) Error() string { return m.msg }
func (m *mappedError) Unwrap() error { return m.err }

var (
	// A position in the private temp file a batch is compiled in. The dir is
	// random per compile, so today's messages already differ run to run.
	// Either separator: Windows reports C:\...\ailang-namedtest-N\file.ail.
	batchTempPos = strutil.NewLazyRegexp(`[/\\]?[^\s(]*ailang-namedtest-\d+[/\\][^\s:/\\]+\.ail:(\d+)(:\d+)?`)
	batchTempDir = strutil.NewLazyRegexp(`[/\\]?[^\s(]*ailang-namedtest-\d+[/\\]`)
)

// mapPositions rewrites temp-file positions in an error to the user's file (D5):
// a line of the stripped module maps through the strip line map, and a line inside
// the entry becomes the test's own line. The message then names a file the user can
// open, and is the same on every run.
func (e *Executor) mapPositions(msg string, ent namedEntry, lineMap []int) string {
	msg = batchTempPos.Get().ReplaceAllStringFunc(msg, func(m string) string {
		sub := batchTempPos.Get().FindStringSubmatch(m)
		line, _ := strconv.Atoi(sub[1])
		switch {
		case line >= 1 && line <= len(lineMap):
			return fmt.Sprintf("%s:%d%s", e.modulePath, lineMap[line-1], sub[2])
		case line >= ent.first && line <= ent.last:
			return fmt.Sprintf("%s:%d (%s)", e.modulePath, ent.testLine, ent.label)
		}
		return m
	})
	msg = batchTempDir.Get().ReplaceAllLiteralString(msg, filepath.Dir(e.modulePath)+string(filepath.Separator))
	// The effect checker reports a function heading without a source span.
	// Retained invalid helpers must still identify their original declaration.
	if e.sourceFile != nil {
		for _, f := range e.sourceFile.Funcs {
			heading := "Effect checking failed for function '" + f.Name + "'\n"
			if strings.Contains(msg, heading) {
				msg = strings.Replace(msg, heading, fmt.Sprintf("Effect checking failed for function '%s' (%s:%d:%d)\n", f.Name, e.modulePath, f.Pos.Line, f.Pos.Column), 1)
				break
			}
		}
	}
	return msg
}

func decodeEntry(val eval.Value, ent namedEntry) (eval.Value, error) {
	if len(ent.checks) > 0 {
		return decodeCheckSentinel(val, ent.checks)
	}
	return val, nil
}

// entrySource builds the source of a compile: the stripped module, then the
// functions for tests, each with its lines for position mapping.
type entrySource struct {
	sb        strings.Builder
	functions []string
	entries   []namedEntry
}

func newEntrySource(base string) *entrySource {
	es := &entrySource{}
	es.sb.WriteString(base)
	es.sb.WriteString("\n")
	return es
}

// add appends `pure func <prefix><name>(<params>) { <body> }`.
func (es *entrySource) add(name, params, body string, ent namedEntry) namedEntry {
	ent.name = namedBatchPrefix + name
	ent.first = strings.Count(es.sb.String(), "\n") + 1
	fmt.Fprintf(&es.sb, "\npure func %s(%s) {\n  %s\n}\n", ent.name, params, body)
	ent.last = strings.Count(es.sb.String(), "\n")
	es.functions = append(es.functions, ent.name)
	es.entries = append(es.entries, ent)
	return ent
}

func (es *entrySource) addBody(key, title string, line int, body []ast.Expr, folded ast.Expr, checks []CheckInfo) namedEntry {
	return es.add(key, "", PrintAILANGSource(folded), namedEntry{
		title: title, testLine: line, label: "test body",
		checks: checks, nested: ast.NestedCheckMessages(body, PrintAILANGSource),
	})
}

func (es *entrySource) addProperty(key, title string, p *ast.Property) namedEntry {
	return es.add("prop_"+key, binderParams(p), PrintAILANGSource(p.Expr),
		namedEntry{title: title, testLine: p.Pos.Line, label: "property"})
}

func (es *entrySource) String() string { return es.sb.String() }
