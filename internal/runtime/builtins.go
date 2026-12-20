package runtime

import (
	"fmt"
	"log"
	"os"
	"sort"
	"sync"
	"sync/atomic"

	"github.com/petermattis/goid"
	"github.com/sunholo-data/ailang/internal/builtins"
	"github.com/sunholo-data/ailang/internal/effects"
	"github.com/sunholo-data/ailang/internal/eval"
	"github.com/sunholo-data/ailang/internal/replay"
	"github.com/sunholo-data/ailang/internal/types"
)

// randTraceOps maps Rand draw builtins to their trace op name. _rand_seed and
// _uuid4 are intentionally excluded: _rand_seed is not a draw (it reseeds the os
// source) and _uuid4 has its own crypto source independent of the mode stack.
var randTraceOps = map[string]string{
	"_rand_int":   "rand_int",
	"_rand_float": "rand_float",
	"_rand_bool":  "rand_bool",
}

// recordModedRandTrace emits a moded-effect trace event for a Rand draw op,
// carrying the resolved mode and its replay-contract label
// (M-EFFECT-REPLAY-CONTRACTS). No-op when tracing is off or the op is not a
// draw. Contract is left empty (omitted) if the (Rand, mode) pair has no
// registered contract — no silent fallback label.
func recordModedRandTrace(ctx *effects.EffContext, builtinName string, args []eval.Value, result eval.Value) {
	op, isDraw := randTraceOps[builtinName]
	if !isDraw {
		return
	}
	mode := ctx.CurrentRandMode()
	contract := ""
	if c, ok := replay.ContractFor("Rand", mode); ok {
		contract = string(c)
	}
	argStrs := make([]string, len(args))
	for i, a := range args {
		argStrs[i] = ctx.RenderTraceValue(a)
	}
	resultStr := ctx.RenderTraceValue(result)
	ctx.RecordModedEffect("Rand", op, argStrs, resultStr, mode, contract)
}

var debugConcurrencyBuiltins = os.Getenv("DEBUG_CONCURRENCY") == "1"

// suppress unused import
var _ = log.Printf

// BuiltinRegistry holds native Go implementations of builtin functions
//
// Builtins are functions implemented in Go that can be called from AILANG modules.
// They are identified by names starting with underscore (e.g., _io_print).
//
// The registry provides:
//   - Type-safe function implementations routed through the effect system
//   - Runtime access via GetBuiltin()
//   - Automatic registration of stdlib functions
//
// Thread-safety: The registry is initialized once and read-only after that,
// so it is safe to use concurrently.
type BuiltinRegistry struct {
	builtins  map[string]eval.Value
	evaluator *eval.CoreEvaluator // Reference to shared evaluator for EffContext access

	// Per-goroutine evaluator overrides for concurrent serve-api requests.
	// When a forked evaluator is active, it registers itself here so builtins
	// use the forked evaluator's EffContext (with correct FnCaller binding)
	// instead of the shared evaluator's.
	goroutineEvals sync.Map // map[int64]*eval.CoreEvaluator

	// goroutineEvalCount tracks how many forked evaluators are active.
	// When 0 (the common case for CLI/REPL), getEffContext skips the
	// sync.Map lookup entirely — no goroutine ID extraction needed.
	goroutineEvalCount atomic.Int64
}

// NewBuiltinRegistry creates a new builtin registry with all stdlib functions registered
//
// Parameters:
//   - evaluator: The evaluator (needed to access EffContext during builtin calls)
//
// Returns:
//   - A fully-initialized BuiltinRegistry
func NewBuiltinRegistry(evaluator *eval.CoreEvaluator) *BuiltinRegistry {
	br := &BuiltinRegistry{
		builtins:  make(map[string]eval.Value),
		evaluator: evaluator,
	}

	// Use new spec-based registry (M-DX1 migration complete in v0.3.10)
	br.registerFromSpecRegistry()

	return br
}

// Get looks up a builtin function by name
//
// Parameters:
//   - name: The builtin function name (e.g., "_io_print")
//
// Returns:
//   - The builtin function value if found
//   - A boolean indicating whether the builtin was found
func (br *BuiltinRegistry) Get(name string) (eval.Value, bool) {
	val, ok := br.builtins[name]
	return val, ok
}

// builtinEnforcedEffects returns every effect capability a builtin must hold
// at runtime: its declared type row labels unioned with spec.Effect (issue #2519).
// spec.Effect (when non-empty) is placed first so primary capability errors stay
// unchanged; any remaining labels follow in sorted order for determinism.
func builtinEnforcedEffects(spec *builtins.BuiltinSpec) []string {
	set := make(map[string]bool)
	if spec.Type != nil {
		if fn, ok := spec.Type().(*types.TFunc2); ok && fn.EffectRow != nil {
			for label := range fn.EffectRow.Labels {
				set[label] = true
			}
		}
	}
	if spec.Effect != "" {
		set[spec.Effect] = true
	}
	if len(set) == 0 {
		return nil
	}
	out := make([]string, 0, len(set))
	if spec.Effect != "" {
		out = append(out, spec.Effect)
		delete(set, spec.Effect)
	}
	rest := make([]string, 0, len(set))
	for label := range set {
		rest = append(rest, label)
	}
	sort.Strings(rest)
	return append(out, rest...)
}

// registerFromSpecRegistry registers builtins from the new spec-based registry
// This is the new centralized registration path (enabled with AILANG_BUILTINS_REGISTRY=1)
func (br *BuiltinRegistry) registerFromSpecRegistry() {
	specs := builtins.AllSpecs()

	for name, spec := range specs {
		// Capture spec and its full declared effect set for closure
		builtinSpec := spec
		enforcedEffects := builtinEnforcedEffects(spec)

		br.builtins[name] = &eval.BuiltinFunction{
			Name: name,
			Fn: func(args []eval.Value) (eval.Value, error) {
				if debugConcurrencyBuiltins {
					log.Printf("[BUILTIN] %s enter (goroutine %d)", builtinSpec.Name, goid.Get())
				}
				ctx := br.getEffContext()
				if ctx == nil && !builtinSpec.IsPure {
					return nil, fmt.Errorf("%s: no effect context available", builtinSpec.Name)
				}

				// M-CAPABILITY-BUDGETS / #2519: Check every declared capability before
				// charging any budget so a missing secondary capability cannot consume
				// the primary effect's budget, then charge each declared effect once.
				if ctx != nil && len(enforcedEffects) > 0 {
					for _, eff := range enforcedEffects {
						if err := ctx.RequireCap(eff); err != nil {
							return nil, err
						}
					}
					for _, eff := range enforcedEffects {
						if err := ctx.RequireCapWithBudget(eff, ""); err != nil {
							return nil, err
						}
					}
					// M-BUDGET-SCOPING-BUG: the wrapper is the single budget-charge
					// point. Open a charge scope so any nested RequireCapWithBudget
					// inside the Impl (direct or via effects.Call) does a capability
					// check only and does not double-charge the per-invocation frame.
					ctx.BeginBudgetChargeScope()
					defer ctx.EndBudgetChargeScope()
				}

				result, err := builtinSpec.Impl(ctx, args)
				if debugConcurrencyBuiltins {
					log.Printf("[BUILTIN] %s done (goroutine %d, err=%v)", builtinSpec.Name, goid.Get(), err)
				}
				// M-EFFECT-REPLAY-CONTRACTS: record a moded effect trace event for
				// Rand draw ops, carrying the resolved mode + its replay-contract
				// label. Additive — Rand ops previously emitted no effect events.
				if err == nil && ctx != nil && builtinSpec.Effect == "Rand" {
					recordModedRandTrace(ctx, builtinSpec.Name, args, result)
				}
				return result, err
			},
		}
	}
}

// SetGoroutineEvaluator registers a forked evaluator for the current goroutine.
// Builtins will use this evaluator's EffContext instead of the shared one.
// Must be paired with ClearGoroutineEvaluator when the request completes.
func (br *BuiltinRegistry) SetGoroutineEvaluator(e *eval.CoreEvaluator) {
	br.goroutineEvals.Store(goid.Get(), e)
	br.goroutineEvalCount.Add(1)
}

// ClearGoroutineEvaluator removes the goroutine-local evaluator override.
func (br *BuiltinRegistry) ClearGoroutineEvaluator() {
	br.goroutineEvals.Delete(goid.Get())
	br.goroutineEvalCount.Add(-1)
}

// getEffContext retrieves the EffContext for the current goroutine.
//
// Resolution order:
//  1. Check goroutine-local evaluator override (set by Fork for concurrent requests)
//  2. Fall back to shared evaluator (single-threaded CLI, REPL, module eval)
//
// M-ITERATIVE-LIST: If no EffContext exists but evaluator is available,
// creates a minimal default EffContext with FnCaller/FnCallerN wired.
func (br *BuiltinRegistry) getEffContext() *effects.EffContext {
	// Fast path: no forked evaluators registered (CLI, REPL, single-goroutine).
	// Skips goid.Get() and sync.Map lookup entirely.
	evaluator := br.evaluator
	if br.goroutineEvalCount.Load() > 0 {
		// Slow path: concurrent serve-api — look up per-goroutine evaluator
		if goroutineEval, ok := br.goroutineEvals.Load(goid.Get()); ok {
			evaluator = goroutineEval.(*eval.CoreEvaluator)
		}
	}

	if evaluator == nil {
		return nil
	}
	ctx := evaluator.GetEffContext()
	if ctx == nil {
		// M-ITERATIVE-LIST: Create a minimal default EffContext with FnCallers wired
		// so pure iterative builtins (_list_map, etc.) can call AILANG callbacks.
		defaultCtx := effects.NewEffContext(nil)
		defaultCtx.FnCaller = evaluator.CallValue
		defaultCtx.FnCallerN = evaluator.CallValueN
		evaluator.SetEffContext(defaultCtx)
		return defaultCtx
	}
	effCtx, ok := ctx.(*effects.EffContext)
	if !ok {
		return nil
	}
	return effCtx
}
