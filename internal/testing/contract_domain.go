package testing

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/sunholo-data/ailang/internal/ast"
	"github.com/sunholo-data/ailang/internal/core"
	"github.com/sunholo-data/ailang/internal/eval"
	"github.com/sunholo-data/ailang/internal/gen/lower"
)

// runEnsuresProperty executes an ensures-clause property test.
//
// For each iteration:
//  1. Generate a value for each function parameter (using the existing per-type generators).
//  2. Build a Core harness that calls the function with those values, binds `result`,
//     and evaluates the predicate.
//  3. If the predicate evaluates to false, report a counterexample and stop.
//
// Out of scope here: shrinking the counterexample (existing shrinkCounterexample plumbing
// is wired for forall-binders, not function parameters; follow-up work).
func (r *Runner) runEnsuresProperty(propCase PropertyCase) PropertyResult {
	start := time.Now()

	result := PropertyResult{
		Name:     propCase.Name,
		Location: propCase.Location.String(),
		TestsRun: 0,
		Seed:     r.propertySeed(propCase.Name),
	}

	if propCase.Function == nil {
		result.Status = StatusSkip
		result.SkipKind = SkipKindUnsupported
		result.Error = "ensures property has no function context (top-level ensures not supported)"
		result.Duration = time.Since(start)
		return result
	}

	// #2588: properties run in the pure test harness, which grants no
	// capability, so an effectful function's ensures can never be exercised
	// here. Skip it and name the routes that do work, instead of failing on
	// a runtime hint to `--caps`, which `ailang test` does not have.
	if caps := capabilityEffects(propCase.Function); len(caps) > 0 {
		row := strings.Join(caps, ",")
		result.Status = StatusSkip
		result.SkipKind = SkipKindEffectful
		result.Error = fmt.Sprintf("%s needs capabilities {%s}, and test properties run pure, so this contract cannot be exercised by `ailang test`. Check it statically with `ailang verify`, or exercise %s from an entry run with `ailang run --caps %s`.", propCase.FunctionCtx, row, propCase.FunctionCtx, row)
		result.Duration = time.Since(start)
		return result
	}

	if r.executor.sourceFile == nil {
		result.Status = StatusFail
		result.Error = "source file not set on executor (call SetSourceFile first)"
		result.Duration = time.Since(start)
		return result
	}

	contract, err := r.executor.contractOf(propCase.FunctionCtx)
	if err != nil {
		result.Status = StatusFail
		result.Error = err.Error()
		result.Duration = time.Since(start)
		return result
	}
	clause := clauseIndex(propCase, ast.EnsuresKind)
	if clause < 0 || clause >= contract.ensures {
		result.Status = StatusFail
		result.Error = fmt.Sprintf("could not locate lowered ensures predicate for %s", propCase.FunctionCtx)
		result.Duration = time.Since(start)
		return result
	}

	// Build generators per parameter type. We do NOT use Property.Binders here —
	// ensures has no forall binders; the values flow into the function call.
	params := propCase.Function.Params
	generators := make([]Generator, len(params))
	for i, p := range params {
		gen, _ := r.genForTypeSeam(p.Type)
		if gen == nil {
			result.Status = StatusSkip
			result.SkipKind = SkipKindNoGenerator
			result.Error = r.noGenerator("parameter "+p.Name+":", p.Type)
			result.Duration = time.Since(start)
			return result
		}
		generators[i] = gen
	}

	rng := newRNG(r.propertySeed(propCase.Name))

	for result.TestsRun < requiredAccepted && result.GeneratedInputs < maxAttempts {
		result.GeneratedInputs++
		generatedValues := make([]eval.Value, len(generators))
		for i, gen := range generators {
			generatedValues[i] = gen.Generate(rng)
		}

		requiresHold, err := contract.requiresHold(generatedValues)
		if err != nil {
			result.Status = StatusFail
			result.Error = fmt.Sprintf("test %d: %v", result.GeneratedInputs-1, err)
			result.Duration = time.Since(start)
			return result
		}
		if !requiresHold {
			result.DiscardedInputs++
			continue
		}

		result.TestsRun++
		boolValueRaw, err := contract.clause(core.EnsuresKind, clause, generatedValues)
		if err != nil {
			result.Status = StatusFail
			result.Error = fmt.Sprintf("test %d: %v", result.GeneratedInputs-1, err)
			result.Duration = time.Since(start)
			return result
		}

		boolVal, ok := boolValueRaw.(*eval.BoolValue)
		if !ok {
			result.Status = StatusFail
			result.Error = fmt.Sprintf("test %d: ensures predicate must return bool, got %T", result.GeneratedInputs-1, boolValueRaw)
			result.Duration = time.Since(start)
			return result
		}

		if !boolVal.Value {
			result.Status = StatusFail
			result.Error = fmt.Sprintf("ensures violated for input: %s", formatEnsuresInputs(params, generatedValues))
			result.Duration = time.Since(start)
			return result
		}
	}

	if result.TestsRun < requiredAccepted {
		result.Status = StatusSkip
		result.SkipKind = SkipKindOutOfContract
		result.Error = fmt.Sprintf(
			"unverified: requires filter accepted %d of %d generated inputs; need %d (%d discarded)",
			result.TestsRun, result.GeneratedInputs, requiredAccepted, result.DiscardedInputs)
		result.Duration = time.Since(start)
		return result
	}

	result.Status = StatusPass
	result.Duration = time.Since(start)
	return result
}

// contractUnderTest is the contract of one function, ready to be computed for inputs.
type contractUnderTest struct {
	call              contractCall
	requires, ensures int // clauses
}

// isContextErr reports whether err is (or wraps) a context deadline or cancellation.
func isContextErr(err error) bool {
	return errors.Is(err, context.DeadlineExceeded) || errors.Is(err, context.Canceled)
}

// contractOf finds the contract of a function of the module under test.
func (e *Executor) contractOf(name string) (*contractUnderTest, error) {
	return e.contractOfCtx(context.Background(), name)
}

// contractOfCtx is contractOf bounded by ctx during module loading.
func (e *Executor) contractOfCtx(ctx context.Context, name string) (*contractUnderTest, error) {
	in, err := e.contractCompile()
	if err != nil {
		return nil, fmt.Errorf("failed to compile the module of %s: %w", name, err)
	}
	e.modules, e.rootModule = in.modules, in.root
	c := &contractUnderTest{}
	predicates := map[core.ContractKind][]core.CoreExpr{}
	if meta := in.res.Artifacts.Core.Meta[name]; meta != nil {
		for _, contract := range meta.Contracts {
			predicates[contract.Kind] = append(predicates[contract.Kind], contract.Expr)
		}
	}
	c.requires, c.ensures = len(predicates[core.RequiresKind]), len(predicates[core.EnsuresKind])
	if c.requires+c.ensures == 0 {
		return c, nil
	}
	var call contractCall
	onEvaluator, err := e.choose(func() error {
		program, err := in.vmCtx(ctx, e.maxRecursionDepth)
		if err == nil {
			call, err = program.vmContractCall(name, clauseNames(name, in.res.Artifacts.Core.Meta[name]))
		}
		return err
	})
	if isContextErr(err) {
		return nil, err
	}
	if onEvaluator {
		call, err = e.evaluatorContract(in, name, predicates)
	}
	c.call = func(callCtx context.Context, kind core.ContractKind, index int, args []eval.Value) (eval.Value, error) {
		if err != nil {
			return nil, e.mappedTo(in, namedEntry{}, err)
		}
		v, err := call(callCtx, kind, index, args)
		if err != nil {
			return nil, e.mappedTo(in, namedEntry{}, err)
		}
		return v, nil
	}
	return c, nil
}

// clause computes a clause, for ensures after calling the function.
func (c *contractUnderTest) clause(kind core.ContractKind, index int, args []eval.Value) (eval.Value, error) {
	return c.clauseCtx(context.Background(), kind, index, args)
}

// clauseCtx computes a clause bounded cooperatively by ctx.
func (c *contractUnderTest) clauseCtx(ctx context.Context, kind core.ContractKind, index int, args []eval.Value) (eval.Value, error) {
	v, err := c.call(ctx, kind, index, args)
	if err != nil {
		return nil, fmt.Errorf("ensures harness evaluation failed: %w", err)
	}
	return v, nil
}

// requiresHold computes the requires clauses in source order and stops at the
// first that is false. An error, or a result that is no bool, fails loudly.
func (c *contractUnderTest) requiresHold(args []eval.Value) (bool, error) {
	return c.requiresHoldCtx(context.Background(), args)
}

// requiresHoldCtx is requiresHold bounded cooperatively by ctx.
func (c *contractUnderTest) requiresHoldCtx(ctx context.Context, args []eval.Value) (bool, error) {
	for i := range c.requires {
		value, err := c.clauseCtx(ctx, core.RequiresKind, i, args)
		if err != nil {
			return false, fmt.Errorf("requires predicate evaluation failed: %w", err)
		}
		boolValue, ok := value.(*eval.BoolValue)
		if !ok {
			return false, fmt.Errorf("requires predicate must return bool, got %T", value)
		}
		if !boolValue.Value {
			return false, nil
		}
	}
	return true, nil
}

// clauseIndex is the position of a contract property among the clauses of its kind.
// The elaborator keeps their order, and leaves out only forall properties.
func clauseIndex(propCase PropertyCase, kind ast.ContractKind) int {
	n := 0
	for _, p := range propCase.Function.Properties {
		if p == propCase.Property {
			return n
		}
		if p.Kind == kind {
			n++
		}
	}
	return -1
}

// contractCompile is the compile that the tests of the file share, or one of the
// module alone. A replay has no tests (witness_replay.go).
func (e *Executor) contractCompile() (*testCompile, error) {
	if e.batch != nil {
		return e.batch.testCompile, nil
	}
	if e.contracts == nil && e.contractsErr == nil {
		e.contracts, e.contractsErr = e.compileAlone(nil)
	}
	return e.contracts, e.contractsErr
}

// clauseNames are the functions for the clauses of a contract (lower.ContractClauses).
func clauseNames(owner string, meta *core.DeclMeta) map[core.ContractKind][]string {
	if meta == nil {
		return nil
	}
	names := map[core.ContractKind][]string{}
	for i, c := range meta.Contracts {
		names[c.Kind] = append(names[c.Kind], lower.ClauseName(owner, c.Kind, i))
	}
	return names
}

// bindingOf finds a top-level function in Core.
func bindingOf(prog *core.Program, name string) (core.RecBinding, bool) {
	for _, decl := range prog.Decls {
		switch d := decl.(type) {
		case *core.LetRec:
			for _, b := range d.Bindings {
				if b.Name == name {
					return b, true
				}
			}
		case *core.Let:
			if d.Name == name {
				return core.RecBinding{Name: name, Value: d.Value}, true
			}
		}
	}
	return core.RecBinding{}, false
}

// evaluatorContract computes clauses as Core expressions around the function.
func (e *Executor) evaluatorContract(c *testCompile, name string, predicates map[core.ContractKind][]core.CoreExpr) (contractCall, error) {
	binding, ok := bindingOf(c.res.Artifacts.Core, name)
	if !ok {
		return nil, fmt.Errorf("function '%s' not found in Core program", name)
	}
	var names []string
	for _, f := range e.sourceFile.Funcs {
		if f.Name == binding.Name {
			for _, p := range f.Params {
				names = append(names, p.Name)
			}
			break
		}
	}
	return func(ctx context.Context, kind core.ContractKind, index int, args []eval.Value) (eval.Value, error) {
		params := make([]EnsuresParam, len(args))
		for i, v := range args {
			lit, err := valueToLiteral(v)
			if err != nil {
				return nil, err
			}
			value, err := astExprToCore(lit)
			if err != nil {
				return nil, err
			}
			params[i] = EnsuresParam{Name: names[i], Value: value}
		}
		harness := BuildRequiresPropertyHarnessFromCore(params, predicates[kind][index])
		if kind == core.EnsuresKind {
			harness = BuildEnsuresPropertyHarnessFromCore(binding, params, predicates[kind][index])
		}
		ev, err := e.newHarnessEvaluatorCtx(ctx)
		if err != nil {
			return nil, err
		}
		return ev.EvalCoreProgram(&core.Program{Decls: []core.CoreExpr{harness}})
	}, nil
}

// capabilityEffects lists the effects in fd's declared row that need a granted
// capability: concrete effects other than ghost ones (Debug). Row variables
// are polymorphic, not a demand, and a pure function has none.
func capabilityEffects(fd *ast.FuncDecl) []string {
	if fd == nil {
		return nil
	}
	var caps []string
	for _, eff := range fd.Effects {
		if eff.IsRowVar || ast.IsGhostEffect(eff.Name) {
			continue
		}
		caps = append(caps, eff.Name)
	}
	return caps
}
