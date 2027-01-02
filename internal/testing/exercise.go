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
type ContractExerciser struct {
	runner *Runner
	file   *ast.File
	funcs  map[string]*ast.FuncDecl
}

// defaultExerciseTimeout stands in for a timeout that is not positive, as in
// smt.SatisfyingInputs.
const defaultExerciseTimeout = 5 * time.Second

// NewContractExerciser prepares contract exercising for modulePath and its
// parsed surface file, reusing `ailang test`'s derived-seed configuration.
// timeout bounds each ExerciseRandom and each ExerciseConcrete, for all their
// inputs together, and the loading of the module. What takes longer is stopped and
// has SkipKindTimeLimit.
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
	if timeout <= 0 {
		timeout = defaultExerciseTimeout
	}
	runner.executor.limit = &timeLimit{after: timeout}

	funcs := make(map[string]*ast.FuncDecl, len(file.Funcs))
	for _, fd := range file.Funcs {
		funcs[fd.Name] = fd
	}
	return &ContractExerciser{
		runner: runner,
		file:   file,
		funcs:  funcs,
	}, nil
}

// overTime ends run if err comes from the time limit, which was reached on input.
// A built-in may report a stopped callback in its own words, so every error after
// the limit counts.
func (ex *ContractExerciser) overTime(run *ExerciseRun, err error, input string) bool {
	if err == nil || !errors.Is(err, eval.ErrStopped) && !ex.runner.executor.limit.flag().Load() {
		return false
	}
	run.SkipKind = SkipKindTimeLimit
	run.Reason = fmt.Sprintf("time limit of %s reached", ex.runner.executor.limit.after)
	if errors.Is(err, errLoadStopped) {
		run.Reason += " while computing the module's top-level values"
		return true
	}
	run.Reason += fmt.Sprintf(" on input %s (%d passed before it)", input, run.Accepted)
	return true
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

	before := ex.runner.executor.engine
	contract, err := ex.runner.executor.contractOf(funcName)
	engine := engineDelta(before, ex.runner.executor.engine)
	run := ExerciseRun{Engine: engine}
	if ex.overTime(&run, err, "") {
		return run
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
	defer ex.runner.executor.limit.start()()

	for run.Accepted < target && run.Generated < attempts {
		run.Generated++
		values := make([]eval.Value, len(generators))
		for i, gen := range generators {
			values[i] = gen.Generate(rng)
		}
		inputStr := formatInputValues(params, values)
		holds, err := contract.requiresHold(values)
		if ex.overTime(&run, err, inputStr) {
			return run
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
		if ex.overTime(&run, clauseErr, inputStr) {
			return run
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
	before := ex.runner.executor.engine
	contract, err := ex.runner.executor.contractOf(funcName)
	engine := engineDelta(before, ex.runner.executor.engine)
	run := ExerciseRun{Engine: engine}
	if ex.overTime(&run, err, "") {
		return run
	}
	if err != nil {
		return ExerciseRun{Engine: engine, SkipKind: SkipKindUnsupported, Reason: fmt.Sprintf("could not load %s: %v", funcName, err)}
	}
	if contract.ensures == 0 {
		return ExerciseRun{Engine: engine, SkipKind: SkipKindUnsupported, Reason: "no ensures clauses found at runtime"}
	}

	defer ex.runner.executor.limit.start()()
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
		if ex.overTime(&run, err, inputStr) {
			return run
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
		if ex.overTime(&run, clauseErr, inputStr) {
			return run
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
