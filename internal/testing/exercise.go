package testing

import (
	"errors"
	"fmt"
	"path/filepath"
	"strings"
	"time"

	"github.com/sunholo-data/ailang/internal/ast"
	"github.com/sunholo-data/ailang/internal/core"
	"github.com/sunholo-data/ailang/internal/eval"
)

// ExerciseRun is the result of exercising one verified function's contracts at
// runtime against generated or concrete inputs (M-VERIFY-RUNTIME-AGREEMENT M3).
type ExerciseRun struct {
	Accepted        int
	Generated       int
	Discarded       int
	RuntimeErrors   int
	Violated        bool
	TimedOut        bool   // stopped at the time limit: says nothing about the contract
	Input           string // when Violated or TimedOut: the input that was running
	Reason          string
	SkipKind        string
	Engine          string // "vm", "evaluator", or "vm+evaluator"
	FirstRuntimeErr string
}

// ContractExerciser compiles a module once and runs its functions' contracts
// against random inputs (using the same generators and derived seeds as
// `ailang test`) and concrete Z3-synthesized inputs.
type ContractExerciser struct {
	runner  *Runner
	file    *ast.File
	timeout time.Duration // for each function (startLimit)
	funcs   map[string]*ast.FuncDecl
}

// NewContractExerciser prepares contract exercising for modulePath and its
// parsed surface file, reusing `ailang test`'s derived-seed configuration.
// timeout limits the time that each function may run.
func NewContractExerciser(modulePath string, file *ast.File, timeout time.Duration) (*ContractExerciser, error) {
	if modulePath == "" || file == nil {
		return nil, fmt.Errorf("missing module path or parsed AST")
	}
	abs, err := filepath.Abs(modulePath)
	if err != nil {
		return nil, err
	}
	cfg := TestConfig{
		WorkspaceRoot: filepath.Dir(abs),
		SeedMode:      SeedModeDerived,
		MasterSeed:    0,
	}
	declared := ""
	if file.Module != nil {
		declared = file.Module.Path
	}
	identity, err := ResolveModuleIdentity(cfg.WorkspaceRoot, modulePath, declared)
	if err != nil {
		return nil, err
	}
	runner := NewRunnerWithConfig(modulePath, cfg, identity)
	runner.executor.SetSourceFile(file)
	runner.executor.interrupt = &eval.Interrupt{}
	if timeout <= 0 {
		timeout = defaultExerciseLimit
	}

	funcs := make(map[string]*ast.FuncDecl, len(file.Funcs))
	for _, fd := range file.Funcs {
		funcs[fd.Name] = fd
	}
	return &ContractExerciser{
		runner:  runner,
		file:    file,
		timeout: timeout,
		funcs:   funcs,
	}, nil
}

// EngineName returns the aggregate runtime engine used across all exercised
// functions: "vm", "evaluator", or "vm+evaluator" (empty if nothing ran).
func (ex *ContractExerciser) EngineName() string {
	return engineLabel(ex.runner.executor.engine)
}

func engineLabel(s EngineStats) string {
	switch {
	case s.OnVM > 0 && s.OnEvaluator > 0:
		return "vm+evaluator"
	case s.OnVM > 0:
		return "vm"
	case s.OnEvaluator > 0:
		return "evaluator"
	default:
		return ""
	}
}

func engineDelta(before, after EngineStats) string {
	return engineLabel(EngineStats{
		OnVM:        after.OnVM - before.OnVM,
		OnEvaluator: after.OnEvaluator - before.OnEvaluator,
	})
}

func isUnitOnlyParams(params []*ast.Param) bool {
	if len(params) == 0 {
		return true
	}
	for _, p := range params {
		st, ok := p.Type.(*ast.SimpleType)
		if !ok || st.Name != "()" {
			return false
		}
	}
	return true
}

// ExerciseRandom runs funcName's ensures clauses on random inputs drawn with
// `ailang test`'s generators and derived seed.
func (ex *ContractExerciser) ExerciseRandom(funcName string) ExerciseRun {
	fd, ok := ex.funcs[funcName]
	if !ok {
		return ExerciseRun{SkipKind: SkipKindUnsupported, Reason: fmt.Sprintf("function %s not found in surface AST", funcName)}
	}
	if caps := capabilityEffects(fd); len(caps) > 0 {
		return ExerciseRun{
			SkipKind: SkipKindEffectful,
			Reason:   fmt.Sprintf("effectful ({%s})", strings.Join(caps, ",")),
		}
	}

	params := fd.Params
	generators := make([]Generator, len(params))
	for i, p := range params {
		gen, _ := ex.runner.genForTypeSeam(p.Type)
		if gen == nil {
			return ExerciseRun{
				SkipKind: SkipKindNoGenerator,
				Reason:   fmt.Sprintf("no generator for parameter %s: %v", p.Name, p.Type),
			}
		}
		generators[i] = gen
	}

	defer ex.startLimit()()
	before := ex.runner.executor.engine
	contract, err := ex.runner.executor.contractOf(funcName)
	engine := engineDelta(before, ex.runner.executor.engine)
	if err != nil {
		return ExerciseRun{Engine: engine, SkipKind: SkipKindUnsupported, Reason: fmt.Sprintf("could not load %s: %v", funcName, err)}
	}
	if contract.ensures == 0 {
		return ExerciseRun{Engine: engine, SkipKind: SkipKindUnsupported, Reason: "no ensures clauses found at runtime"}
	}

	target := requiredAccepted
	attempts := maxAttempts
	if isUnitOnlyParams(params) {
		target = 1
		attempts = 1
	}

	rng := newRNG(ex.runner.propertySeed(funcName + "_property_1"))
	var run ExerciseRun
	run.Engine = engine
	if ex.loadLimitReached(&run, contract) {
		return run
	}

	for run.Accepted < target && run.Generated < attempts {
		if ex.limitReached(&run, nil, "") {
			return run
		}
		run.Generated++
		values := make([]eval.Value, len(generators))
		for i, gen := range generators {
			values[i] = gen.Generate(rng)
		}
		holds, err := contract.requiresHold(values)
		if err != nil {
			if ex.limitReached(&run, err, formatInputValues(params, values)) {
				return run
			}
			run.RuntimeErrors++
			if run.FirstRuntimeErr == "" {
				run.FirstRuntimeErr = err.Error()
			}
			continue
		}
		if !holds {
			run.Discarded++
			continue
		}

		inputStr := formatInputValues(params, values)
		violated, clauseIdx, clauseErr := checkAllEnsures(contract, values)
		if clauseErr != nil {
			if ex.limitReached(&run, clauseErr, inputStr) {
				return run
			}
			// Under partial correctness (e.g. a % 0, out-of-range charAt), a
			// runtime error is not a postcondition contradiction.
			run.RuntimeErrors++
			if run.FirstRuntimeErr == "" {
				run.FirstRuntimeErr = clauseErr.Error()
			}
			continue
		}
		if violated {
			run.Violated = true
			run.Input = inputStr
			run.Reason = fmt.Sprintf("ensures clause %d is false for %s", clauseIdx+1, inputStr)
			return run
		}
		run.Accepted++
	}

	if run.Accepted == 0 {
		if run.RuntimeErrors > 0 && run.Discarded == 0 {
			run.SkipKind = SkipKindUnsupported
			run.Reason = fmt.Sprintf("runtime error on generated inputs: %s", run.FirstRuntimeErr)
		} else {
			run.SkipKind = SkipKindOutOfContract
			run.Reason = fmt.Sprintf("requires rejected all %d generated inputs", run.Generated)
		}
	}
	return run
}

// ExerciseConcrete runs funcName's ensures clauses on concrete Z3-synthesized
// inputs, checking requiresHold and every ensures clause on each input.
func (ex *ContractExerciser) ExerciseConcrete(funcName string, inputs [][]ReplayArg) ExerciseRun {
	defer ex.startLimit()()
	before := ex.runner.executor.engine
	contract, err := ex.runner.executor.contractOf(funcName)
	engine := engineDelta(before, ex.runner.executor.engine)
	if err != nil {
		return ExerciseRun{Engine: engine, SkipKind: SkipKindUnsupported, Reason: fmt.Sprintf("could not load %s: %v", funcName, err)}
	}
	if contract.ensures == 0 {
		return ExerciseRun{Engine: engine, SkipKind: SkipKindUnsupported, Reason: "no ensures clauses found at runtime"}
	}

	var run ExerciseRun
	run.Engine = engine
	if ex.loadLimitReached(&run, contract) {
		return run
	}
	for _, args := range inputs {
		if ex.limitReached(&run, nil, "") {
			return run
		}
		run.Generated++
		values := make([]eval.Value, len(args))
		shown := make([]string, len(args))
		convFailed := false
		for i, a := range args {
			v, err := ex.runner.executor.literalValue(a.Literal)
			if err != nil {
				run.RuntimeErrors++
				if run.FirstRuntimeErr == "" {
					run.FirstRuntimeErr = fmt.Sprintf("input %s: %v", a.Name, err)
				}
				convFailed = true
				break
			}
			values[i] = v
			shown[i] = fmt.Sprintf("%s = %s", a.Name, PrintAILANGSource(a.Literal))
		}
		if convFailed {
			continue
		}
		inputStr := "()"
		if len(shown) > 0 {
			inputStr = strings.Join(shown, ", ")
		}

		holds, err := contract.requiresHold(values)
		if err != nil {
			if ex.limitReached(&run, err, inputStr) {
				return run
			}
			run.RuntimeErrors++
			if run.FirstRuntimeErr == "" {
				run.FirstRuntimeErr = err.Error()
			}
			continue
		}
		if !holds {
			run.Discarded++
			continue
		}

		violated, clauseIdx, clauseErr := checkAllEnsures(contract, values)
		if clauseErr != nil {
			if ex.limitReached(&run, clauseErr, inputStr) {
				return run
			}
			run.RuntimeErrors++
			if run.FirstRuntimeErr == "" {
				run.FirstRuntimeErr = clauseErr.Error()
			}
			continue
		}
		if violated {
			run.Violated = true
			run.Input = inputStr
			run.Reason = fmt.Sprintf("ensures clause %d is false for %s", clauseIdx+1, inputStr)
			return run
		}
		run.Accepted++
	}
	return run
}

// The time limit. A verified function need not return: the proof is about the
// results it gives. The limit covers all the inputs of one ExerciseRandom or
// ExerciseConcrete, and stops the evaluation itself (eval.Interrupt), on
// whichever engine runs it.

// defaultExerciseLimit is the limit for a timeout of 0 or less, which the solver
// also takes as 5 seconds (smt.Solve, smt.SatisfyingInputs). There is no "no limit".
const defaultExerciseLimit = 5 * time.Second

// startLimit starts the time of one function. The caller must call stop when it
// has read the result. Compiling the module is not part of that time, as it is
// done once for all functions; its error comes back from contractOf.
func (ex *ContractExerciser) startLimit() (stop func()) {
	_, _ = ex.runner.executor.contractCompile()
	interrupt := ex.runner.executor.interrupt
	interrupt.Clear()
	fired := make(chan struct{})
	timer := time.AfterFunc(ex.timeout, func() {
		interrupt.Raise()
		close(fired)
	})
	return func() {
		if !timer.Stop() {
			<-fired // or it could stop the next function
		}
		interrupt.Clear()
	}
}

// limitReached reports whether the time is up: err, if any, says that a call was
// stopped, or there is no time for another one. It then ends run. input is what
// the stopped call ran on, "" between two calls.
func (ex *ContractExerciser) limitReached(run *ExerciseRun, err error, input string) bool {
	if !errors.Is(err, eval.ErrInterrupted) && (err != nil || !ex.runner.executor.interrupt.Raised()) {
		return false
	}
	run.TimedOut = true
	run.Input = input
	run.Reason = fmt.Sprintf("time limit of %s reached after %d completed inputs", ex.timeout, run.Accepted)
	return true
}

// loadLimitReached is limitReached for the top-level values of the module, which
// are computed before the first call.
func (ex *ContractExerciser) loadLimitReached(run *ExerciseRun, contract *contractUnderTest) bool {
	if !errors.Is(contract.notReady, eval.ErrInterrupted) {
		return false
	}
	run.TimedOut = true
	run.Reason = fmt.Sprintf("time limit of %s reached while computing the module's top-level values", ex.timeout)
	return true
}

func checkAllEnsures(contract *contractUnderTest, values []eval.Value) (violated bool, clauseIdx int, err error) {
	for i := range contract.ensures {
		raw, err := contract.clause(core.EnsuresKind, i, values)
		if err != nil {
			return false, i, err
		}
		b, ok := raw.(*eval.BoolValue)
		if !ok {
			return false, i, fmt.Errorf("ensures clause %d returned %T, want bool", i+1, raw)
		}
		if !b.Value {
			return true, i, nil
		}
	}
	return false, -1, nil
}

func formatInputValues(params []*ast.Param, values []eval.Value) string {
	if isUnitOnlyParams(params) {
		return "()"
	}
	return formatEnsuresInputs(params, values)
}
