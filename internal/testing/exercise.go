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
// `ailang test`) and concrete Z3-synthesized inputs. Each of these stops after
// timeout (0: never), also in the middle of a call; the evaluation itself ends.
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

// startClock starts the time limit for what the executor runs next. expired
// reports whether the limit was reached, given the error of a call or nil. The
// caller must call done. Compiling the module is not part of the time.
func (ex *ContractExerciser) startClock() (expired func(error) bool, done func()) {
	e := ex.runner.executor
	_, _ = e.contractCompile() // kept, with its error, which contractOf returns
	stop := &eval.Stop{}
	e.stop = stop
	// The top-level values are computed once. If that was stopped, every later
	// function gets the same error, although its own clock has not run out.
	expired = func(err error) bool { return stop.Err() != nil || errors.Is(err, eval.ErrStopped) }
	if ex.timeout <= 0 {
		return expired, func() { e.stop = nil }
	}
	timer := time.AfterFunc(ex.timeout, stop.Ask)
	return expired, func() {
		timer.Stop()
		e.stop = nil
	}
}

// outOfTime is run, which reached the time limit.
func (ex *ContractExerciser) outOfTime(run ExerciseRun) ExerciseRun {
	run.SkipKind = SkipKindTimeLimit
	run.Reason = fmt.Sprintf("running it reached the %v time limit (--timeout)", ex.timeout)
	if run.Accepted > 0 {
		run.Reason += fmt.Sprintf(" after %d inputs passed", run.Accepted)
	}
	return run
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

	expired, done := ex.startClock()
	defer done()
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

	for run.Accepted < target && run.Generated < attempts {
		if expired(nil) {
			return ex.outOfTime(run)
		}
		run.Generated++
		values := make([]eval.Value, len(generators))
		for i, gen := range generators {
			values[i] = gen.Generate(rng)
		}
		holds, err := contract.requiresHold(values)
		if err != nil {
			if expired(err) {
				return ex.outOfTime(run)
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
			if expired(clauseErr) {
				return ex.outOfTime(run)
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
	expired, done := ex.startClock()
	defer done()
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
	for _, args := range inputs {
		if expired(nil) {
			return ex.outOfTime(run)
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
			if expired(err) {
				return ex.outOfTime(run)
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
			if expired(clauseErr) {
				return ex.outOfTime(run)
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
