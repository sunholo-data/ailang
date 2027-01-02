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
	TimedOut        bool // stopped at the time limit; Reason says where
}

// ContractExerciser compiles a module once and runs its functions' contracts
// against random inputs (using the same generators and derived seeds as
// `ailang test`) and concrete Z3-synthesized inputs.
type ContractExerciser struct {
	runner  *Runner
	file    *ast.File
	timeout time.Duration
	funcs   map[string]*ast.FuncDecl
	// loadTimedOut: a top-level value did not finish, so no function can run.
	loadTimedOut bool
}

// NewContractExerciser prepares contract exercising for modulePath and its
// parsed surface file, reusing `ailang test`'s derived-seed configuration.
// timeout bounds each ExerciseRandom and ExerciseConcrete (0 = no limit). It is
// for all the inputs of one call together, and not for compiling the module.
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

// limit makes what the executor evaluates from now on end after the timeout, and
// returns the function that lifts the limit. The evaluation itself ends, on the
// goroutine that runs it, so nothing is left running (eval.Stop).
func (ex *ContractExerciser) limit() (lift func()) {
	if ex.timeout <= 0 {
		return func() {}
	}
	stop := &eval.Stop{}
	timer := time.AfterFunc(ex.timeout, stop.Ask)
	ex.runner.executor.stop = stop
	return func() {
		timer.Stop()
		ex.runner.executor.stop = nil
	}
}

// startLimit is limit for the inputs of one function. The module is compiled and
// loaded before, once for all functions: the first must not pay for it. Loading
// computes the top-level values, so it has a limit of its own.
func (ex *ContractExerciser) startLimit() (lift func()) {
	e := ex.runner.executor
	// contract reports the errors.
	if in, err := e.contractCompile(); err == nil && !e.evaluator {
		lift := ex.limit()
		_, err := in.vm(e.maxRecursionDepth, e.stop)
		lift()
		ex.loadTimedOut = errors.Is(err, eval.ErrStopped)
	}
	return ex.limit()
}

// timedOut ends a run at the time limit, which was reached on input, if not "".
func (ex *ContractExerciser) timedOut(run ExerciseRun, input string) ExerciseRun {
	run.TimedOut = true
	run.Reason = fmt.Sprintf("time limit of %v reached", ex.timeout)
	if input != "" {
		run.Reason += " on " + input
	}
	if run.Accepted > 0 {
		run.Reason += fmt.Sprintf(" (%d passed before)", run.Accepted)
	}
	return run
}

// contract returns the contract of funcName and a run without inputs. If there
// is nothing to exercise the contract is nil, and the run says why.
func (ex *ContractExerciser) contract(funcName string) (*contractUnderTest, ExerciseRun) {
	if ex.loadTimedOut {
		return nil, ex.timedOut(ExerciseRun{}, "a top-level value of the module or its imports")
	}
	before := ex.runner.executor.engine
	contract, err := ex.runner.executor.contractOf(funcName)
	run := ExerciseRun{Engine: engineDelta(before, ex.runner.executor.engine)}
	if err != nil {
		run.SkipKind, run.Reason = SkipKindUnsupported, fmt.Sprintf("could not load %s: %v", funcName, err)
		return nil, run
	}
	if contract.ensures == 0 {
		run.SkipKind, run.Reason = SkipKindUnsupported, "no ensures clauses found at runtime"
		return nil, run
	}
	return contract, run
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
	contract, run := ex.contract(funcName)
	if contract == nil {
		return run
	}

	target := requiredAccepted
	attempts := maxAttempts
	if isUnitOnlyParams(params) {
		target = 1
		attempts = 1
	}

	rng := newRNG(ex.runner.propertySeed(funcName + "_property_1"))

	for run.Accepted < target && run.Generated < attempts {
		if ex.runner.executor.stop.Err() != nil {
			return ex.timedOut(run, "")
		}
		run.Generated++
		values := make([]eval.Value, len(generators))
		for i, gen := range generators {
			values[i] = gen.Generate(rng)
		}
		holds, err := contract.requiresHold(values)
		if errors.Is(err, eval.ErrStopped) {
			return ex.timedOut(run, formatInputValues(params, values))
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
		if errors.Is(clauseErr, eval.ErrStopped) {
			return ex.timedOut(run, inputStr)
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
	defer ex.startLimit()()
	contract, run := ex.contract(funcName)
	if contract == nil {
		return run
	}

	for _, args := range inputs {
		if ex.runner.executor.stop.Err() != nil {
			return ex.timedOut(run, "")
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
		if errors.Is(err, eval.ErrStopped) {
			return ex.timedOut(run, inputStr)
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
		if errors.Is(clauseErr, eval.ErrStopped) {
			return ex.timedOut(run, inputStr)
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
