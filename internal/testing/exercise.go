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
	Input           string
	Reason          string
	SkipKind        string
	Engine          string // "vm", "evaluator", or "vm+evaluator"
	FirstRuntimeErr string
}

// ContractExerciser compiles a module once and runs its functions' contracts
// against random inputs (using the same generators and derived seeds as
// `ailang test`) and concrete Z3-synthesized inputs.
//
// Each ExerciseRandom and ExerciseConcrete may run the program for timeout (0 =
// no limit). Loading the module, which the first of them does, has the same limit.
type ContractExerciser struct {
	runner  *Runner
	file    *ast.File
	timeout time.Duration
	funcs   map[string]*ast.FuncDecl
}

// NewContractExerciser prepares contract exercising for modulePath and its
// parsed surface file, reusing `ailang test`'s derived-seed configuration.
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

// startLimit starts the time limit of what the executor runs next. The function
// it returns ends it.
func (ex *ContractExerciser) startLimit() func() {
	if ex.timeout <= 0 {
		return func() {}
	}
	stop := &eval.StopSignal{}
	timer := time.AfterFunc(ex.timeout, stop.Stop)
	ex.runner.executor.stop = stop
	return func() {
		timer.Stop()
		ex.runner.executor.stop = nil
	}
}

// withinLimit returns run's result. The program runs on this goroutine, so when
// the limit ends it nothing is left running.
func (ex *ContractExerciser) withinLimit(run func() ExerciseRun) ExerciseRun {
	e := ex.runner.executor
	// A compile error is left to run, which reports it.
	if in, err := e.contractCompile(); err == nil {
		if !in.loaded {
			end := ex.startLimit()
			_, _ = in.vm(e.maxRecursionDepth, e.stop) // in keeps the error
			end()
		}
		if errors.Is(in.programErr, eval.ErrStopped) {
			return ExerciseRun{
				SkipKind: SkipKindTimeLimit,
				Reason:   fmt.Sprintf("time limit of %v reached (--timeout) while computing the module's top-level values", ex.timeout),
			}
		}
	}
	defer ex.startLimit()()
	return run()
}

// limitReached reports whether the time limit has ended the program. What it
// computed last then means nothing: a built-in may have taken the error of a
// function that was stopped for a result.
func (ex *ContractExerciser) limitReached() bool { return ex.runner.executor.stop.Stopped() }

// stopped is run as it ends at the time limit.
func (ex *ContractExerciser) stopped(run ExerciseRun) ExerciseRun {
	run.SkipKind = SkipKindTimeLimit
	run.Reason = fmt.Sprintf("time limit of %v reached (--timeout)", ex.timeout)
	if run.Accepted > 0 {
		run.Reason += fmt.Sprintf(" after %d passing inputs", run.Accepted)
	}
	return run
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
	return ex.withinLimit(func() ExerciseRun { return ex.runRandom(funcName, params, generators) })
}

func (ex *ContractExerciser) runRandom(funcName string, params []*ast.Param, generators []Generator) ExerciseRun {
	before := ex.runner.executor.engine
	contract, err := ex.runner.executor.contractOf(funcName)
	engine := engineDelta(before, ex.runner.executor.engine)
	if ex.limitReached() {
		return ex.stopped(ExerciseRun{Engine: engine})
	}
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

	for run.Accepted < target && run.Generated < attempts {
		run.Generated++
		values := make([]eval.Value, len(generators))
		for i, gen := range generators {
			values[i] = gen.Generate(rng)
		}
		holds, err := contract.requiresHold(values)
		if ex.limitReached() {
			return ex.stopped(run)
		}
		if err != nil {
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
		if ex.limitReached() {
			return ex.stopped(run)
		}
		if clauseErr != nil {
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
	return ex.withinLimit(func() ExerciseRun { return ex.runConcrete(funcName, inputs) })
}

func (ex *ContractExerciser) runConcrete(funcName string, inputs [][]ReplayArg) ExerciseRun {
	before := ex.runner.executor.engine
	contract, err := ex.runner.executor.contractOf(funcName)
	engine := engineDelta(before, ex.runner.executor.engine)
	if ex.limitReached() {
		return ex.stopped(ExerciseRun{Engine: engine})
	}
	if err != nil {
		return ExerciseRun{Engine: engine, SkipKind: SkipKindUnsupported, Reason: fmt.Sprintf("could not load %s: %v", funcName, err)}
	}
	if contract.ensures == 0 {
		return ExerciseRun{Engine: engine, SkipKind: SkipKindUnsupported, Reason: "no ensures clauses found at runtime"}
	}

	var run ExerciseRun
	run.Engine = engine
	for _, args := range inputs {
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
		if ex.limitReached() {
			return ex.stopped(run)
		}
		if err != nil {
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
		if ex.limitReached() {
			return ex.stopped(run)
		}
		if clauseErr != nil {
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
