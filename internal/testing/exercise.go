package testing

import (
	"context"
	"fmt"
	"path/filepath"
	"strings"
	"time"

	"github.com/sunholo-data/ailang/internal/ast"
	"github.com/sunholo-data/ailang/internal/core"
	"github.com/sunholo-data/ailang/internal/eval"
)

// SkipKindTimeout: exercising hit its configured time limit (M-INTENT-ASSURANCE S1).
const SkipKindTimeout = "timeout"

// ExerciseRun is the result of exercising one verified function's contracts at
// runtime against generated or concrete inputs (M-VERIFY-RUNTIME-AGREEMENT M3).
type ExerciseRun struct {
	Accepted        int
	Generated       int
	Discarded       int
	RuntimeErrors   int
	Violated        bool
	TimedOut        bool
	Input           string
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

func (ex *ContractExerciser) exerciseContext() (context.Context, context.CancelFunc) {
	if ex.timeout > 0 {
		return context.WithTimeout(context.Background(), ex.timeout)
	}
	return context.Background(), func() {}
}

func (ex *ContractExerciser) timeoutReason(accepted int) string {
	if accepted == 1 {
		return fmt.Sprintf("timed out after %s (1 input completed before limit)", ex.timeout)
	}
	if accepted > 1 {
		return fmt.Sprintf("timed out after %s (%d inputs completed before limit)", ex.timeout, accepted)
	}
	return fmt.Sprintf("timed out after %s", ex.timeout)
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

	ctx, cancel := ex.exerciseContext()
	defer cancel()

	before := ex.runner.executor.engine
	contract, err := ex.runner.executor.contractOfCtx(ctx, funcName)
	engine := engineDelta(before, ex.runner.executor.engine)
	if err != nil {
		if isContextErr(err) {
			return ExerciseRun{Engine: engine, TimedOut: true, SkipKind: SkipKindTimeout, Reason: ex.timeoutReason(0)}
		}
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
		if ctx.Err() != nil {
			run.TimedOut = true
			run.SkipKind = SkipKindTimeout
			run.Reason = ex.timeoutReason(run.Accepted)
			return run
		}
		run.Generated++
		values := make([]eval.Value, len(generators))
		for i, gen := range generators {
			values[i] = gen.Generate(rng)
		}
		holds, err := contract.requiresHoldCtx(ctx, values)
		if err != nil {
			if isContextErr(err) {
				run.TimedOut = true
				run.SkipKind = SkipKindTimeout
				run.Reason = ex.timeoutReason(run.Accepted)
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
		violated, clauseIdx, clauseErr := checkAllEnsuresCtx(ctx, contract, values)
		if clauseErr != nil {
			if isContextErr(clauseErr) {
				run.TimedOut = true
				run.SkipKind = SkipKindTimeout
				run.Reason = ex.timeoutReason(run.Accepted)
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
	ctx, cancel := ex.exerciseContext()
	defer cancel()

	before := ex.runner.executor.engine
	contract, err := ex.runner.executor.contractOfCtx(ctx, funcName)
	engine := engineDelta(before, ex.runner.executor.engine)
	if err != nil {
		if isContextErr(err) {
			return ExerciseRun{Engine: engine, TimedOut: true, SkipKind: SkipKindTimeout, Reason: ex.timeoutReason(0)}
		}
		return ExerciseRun{Engine: engine, SkipKind: SkipKindUnsupported, Reason: fmt.Sprintf("could not load %s: %v", funcName, err)}
	}
	if contract.ensures == 0 {
		return ExerciseRun{Engine: engine, SkipKind: SkipKindUnsupported, Reason: "no ensures clauses found at runtime"}
	}

	var run ExerciseRun
	run.Engine = engine
	for _, args := range inputs {
		if ctx.Err() != nil {
			run.TimedOut = true
			run.SkipKind = SkipKindTimeout
			run.Reason = ex.timeoutReason(run.Accepted)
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

		holds, err := contract.requiresHoldCtx(ctx, values)
		if err != nil {
			if isContextErr(err) {
				run.TimedOut = true
				run.SkipKind = SkipKindTimeout
				run.Reason = ex.timeoutReason(run.Accepted)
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

		violated, clauseIdx, clauseErr := checkAllEnsuresCtx(ctx, contract, values)
		if clauseErr != nil {
			if isContextErr(clauseErr) {
				run.TimedOut = true
				run.SkipKind = SkipKindTimeout
				run.Reason = ex.timeoutReason(run.Accepted)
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

func checkAllEnsuresCtx(ctx context.Context, contract *contractUnderTest, values []eval.Value) (violated bool, clauseIdx int, err error) {
	for i := range contract.ensures {
		raw, err := contract.clauseCtx(ctx, core.EnsuresKind, i, values)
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
