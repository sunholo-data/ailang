package eval

import (
	"fmt"

	ailerrors "github.com/sunholo-data/ailang/internal/errors"

	"github.com/sunholo-data/ailang/internal/typedast"
)

// Helper functions for TypedEvaluator

// valuesEqual checks if two values are equal
func (e *TypedEvaluator) valuesEqual(left, right interface{}) bool {
	switch l := left.(type) {
	case *IntValue:
		if r, ok := right.(*IntValue); ok {
			return l.Value == r.Value
		}
	case *FloatValue:
		if r, ok := right.(*FloatValue); ok {
			return l.Value == r.Value
		}
	case *StringValue:
		if r, ok := right.(*StringValue); ok {
			return l.Value == r.Value
		}
	case *BoolValue:
		if r, ok := right.(*BoolValue); ok {
			return l.Value == r.Value
		}
	case *UnitValue:
		_, ok := right.(*UnitValue)
		return ok
	case int:
		if r, ok := right.(int); ok {
			return l == r
		}
	case float64:
		if r, ok := right.(float64); ok {
			return l == r
		}
	case string:
		if r, ok := right.(string); ok {
			return l == r
		}
	case bool:
		if r, ok := right.(bool); ok {
			return l == r
		}
	}
	return false
}

// tracedValueMaxBytes bounds a value rendered into this evaluator's trace.
//
// Mirrors trace.DefaultMaxValueBytes deliberately rather than importing it: the
// eval package reaches the trace subsystem through interfaces, not a direct
// dependency, and one constant is not worth inverting that. If the collector's
// policy changes, change this with it.
//
// The previous call site passed 10, which boundedShow ignored along with every
// other bound. Honouring 10 as a byte budget would have truncated every traced
// value to ten characters, so the budget is restated here rather than the stub
// simply being made literal.
const tracedValueMaxBytes = 1024

// recordTrace records a function call trace
func (e *TypedEvaluator) recordTrace(app *typedast.TypedApp, fn Value, args []Value) {
	if e.trace == nil || !e.trace.Enabled {
		return
	}

	// TODO: Extract scheme and effects from typed nodes
	// For now, create a placeholder trace
	var inputs []string
	for _, arg := range args {
		inputs = append(inputs, boundedShow(arg, 3, tracedValueMaxBytes))
	}

	entry := TraceEntry{
		CallSiteID:  app.NodeID,
		FnID:        0,   // TODO: Extract from function
		FnScheme:    nil, // TODO: Extract scheme
		CallEffects: nil, // TODO: Type assertion needed
		Inputs:      inputs,
		Seed:        e.seed,
		VirtualTime: e.virtualTime,
		Timestamp:   e.getTimestamp(),
	}

	e.trace.add(entry)
}

// getTimestamp returns current timestamp (virtual or real)
func (e *TypedEvaluator) getTimestamp() int64 {
	if e.virtualTime {
		// TODO: Implement virtual time
		return 0
	}
	// TODO: Get real timestamp
	return 0
}

// boundedShow produces bounded string representation
func boundedShow(v Value, maxDepth, maxWidth int) string {
	// This used to ignore BOTH limits and call showValue unbounded, while its
	// caller (recordTrace) relied on it to keep trace values small — the same
	// defect as M-TRACE-TIER-NOT-ENFORCED, latent in the typed evaluator's
	// tracing path. A helper that takes bounds and discards them is worse than
	// one that does not take them: the caller believes it is protected.
	//
	// maxWidth is honoured as a byte budget on the rendered result, matching the
	// collector's per-value policy (trace.DefaultMaxValueBytes), with an explicit
	// marker so an elided value is distinguishable from a short one. maxDepth is
	// applied by showValue's own depth limiting.
	//
	// Rendered with ShowBounded so the value is never materialised past the
	// budget (M-V1-MEMORY-FOOTPRINT M1). String() semantics replace the
	// showValue quoting this path used before; the training-data consumer of
	// this trace reads the same shape the exported trace carries.
	_ = maxDepth
	return ShowTraceBounded(v, maxWidth)
}

// capRequirer is implemented by effect contexts that gate effects on granted
// capabilities. Declared locally rather than imported from internal/effects,
// to avoid the import cycle — same pattern as budgetChargeScoper.
type capRequirer interface {
	RequireCap(name string) error
}

// capBudgetRequirer is capRequirer plus the budget charge (effects.EffContext
// implements it). The prelude println is a real IO operation and must be
// charged like `import std/io (println)` is — against the per-invocation
// frame AND the operator ceiling (M-EXECUTOR-POLICY-HARDENING M4). Gating on
// the capability alone left [budgets] IO = 0 admitting an unbounded number of
// bare printlns.
type capBudgetRequirer interface {
	RequireCapWithBudget(name, position string) error
}

// requireCap enforces a capability for a PRELUDE builtin that performs a real
// effect.
//
// Why this exists: the prelude's println wrote to stdout via fmt directly,
// while `import std/io (println)` routes through _io_println -> effects.Call ->
// RequireCap. Both forms declare the SAME effect (! {IO}) and both pass effect
// checking, but only the imported one was gated — so `--caps` was evadable
// simply by not importing std/io, and a program with NO capabilities at all
// could still perform IO. Found 2026-08-17 via a motoko eval failure where the
// benchmark rewarded the ungated form and failed the imported one.
//
// A nil evaluator, or an effect context that does not implement capRequirer,
// means no capability system is wired for this evaluator (REPL / SimpleEvaluator
// / unit tests) and enforcement is skipped — those paths never granted caps in
// the first place, so failing closed there would break them without closing any
// hole that `ailang run` leaves open.
func requireCap(e *CoreEvaluator, name string) error {
	if e == nil {
		return nil
	}
	if rb, ok := e.effContext.(capBudgetRequirer); ok {
		return rb.RequireCapWithBudget(name, "")
	}
	r, ok := e.effContext.(capRequirer)
	if !ok {
		return nil
	}
	return r.RequireCap(name)
}

// effectCaller performs an effect operation: capability, budget, writer and trace
// event. effects.EffContext implements it. The prelude println goes through it, so
// that it is the same operation as the println of std/io (M-VM-SINGLE-ENGINE).
type effectCaller interface {
	CallEffect(effect, op string, args []Value) (Value, error)
}

// registerBuiltins registers builtin functions.
//
// e may be nil for evaluators with no effect context; see requireCap.
func registerBuiltins(env *Environment, e *CoreEvaluator) {
	// Register println builtin (prelude provides this without import)
	// Note: print (no newline) requires: import std/io (print)
	env.Set("println", &BuiltinFunction{
		Name: "println",
		Fn: func(args []Value) (Value, error) {
			if e != nil && len(args) == 1 {
				if c, ok := e.effContext.(effectCaller); ok {
					return c.CallEffect("IO", "println", []Value{&StringValue{Value: args[0].String()}})
				}
			}
			// No effect system here (REPL, unit tests).
			if err := requireCap(e, "IO"); err != nil {
				return nil, err
			}
			for _, arg := range args {
				fmt.Print(arg.String())
			}
			fmt.Println()
			return &UnitValue{}, nil
		},
	})

	// Register show builtin
	env.Set("show", &BuiltinFunction{
		Name: "show",
		Fn: func(args []Value) (Value, error) {
			if len(args) != 1 {
				return nil, fmt.Errorf("show expects exactly 1 argument, got %d", len(args))
			}
			return &StringValue{Value: Show(args[0])}, nil
		},
	})

	// Register toText builtin
	env.Set("toText", &BuiltinFunction{
		Name: "toText",
		Fn: func(args []Value) (Value, error) {
			if len(args) != 1 {
				return nil, fmt.Errorf("toText expects exactly 1 argument, got %d", len(args))
			}
			return &StringValue{Value: toTextValue(args[0])}, nil
		},
	})

	// unreachable(msg): RT010 (M-V1-MATCH-EXHAUSTIVENESS). Module code reaches
	// the $builtin; this binding serves environments without that resolver
	// (the REPL), which type-check the name from the builtin type env.
	env.Set("unreachable", &BuiltinFunction{
		Name: "unreachable",
		Fn: func(args []Value) (Value, error) {
			if len(args) != 1 {
				return nil, fmt.Errorf("unreachable expects exactly 1 argument, got %d", len(args))
			}
			msg, ok := args[0].(*StringValue)
			if !ok {
				return nil, fmt.Errorf("unreachable: expected a string, got %s", args[0].Type())
			}
			return nil, &ailerrors.UnreachableError{Msg: msg.Value}
		},
	})
}
