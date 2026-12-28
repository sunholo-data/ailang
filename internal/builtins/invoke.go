package builtins

import (
	"fmt"
	"sort"
	"sync"

	"github.com/sunholo-data/ailang/internal/effects"
	"github.com/sunholo-data/ailang/internal/eval"
	"github.com/sunholo-data/ailang/internal/replay"
	"github.com/sunholo-data/ailang/internal/types"
)

// InvokeEffect runs a builtin the way every engine must: it checks each declared
// capability, charges each declared effect once, runs Impl, and records the
// moded trace event of a Rand draw. Many Impls contain no check of their own,
// so an engine that called spec.Impl directly would skip the capability gate.
func InvokeEffect(ctx *effects.EffContext, spec *BuiltinSpec, args []eval.Value) (eval.Value, error) {
	if ctx == nil && !spec.IsPure {
		return nil, fmt.Errorf("%s: no effect context available", spec.Name)
	}
	if enforced := EnforcedEffects(spec); ctx != nil && len(enforced) > 0 {
		// Every capability is checked before any budget is charged, so a
		// missing secondary capability cannot consume the primary effect's
		// budget (#2519).
		for _, eff := range enforced {
			if err := ctx.RequireCap(eff); err != nil {
				return nil, err
			}
		}
		if !spec.SkipBudget {
			for _, eff := range enforced {
				if err := ctx.RequireCapWithBudget(eff, ""); err != nil {
					return nil, err
				}
			}
		}
		// This is the single charge point (M-BUDGET-SCOPING-BUG). Inside the
		// scope a nested RequireCapWithBudget, direct or through effects.Call,
		// checks the capability only.
		ctx.BeginBudgetChargeScope()
		defer ctx.EndBudgetChargeScope()
	}
	result, err := spec.Impl(ctx, args)
	if err == nil && ctx != nil && spec.Effect == "Rand" {
		recordModedRandTrace(ctx, spec.Name, args, result)
	}
	return result, err
}

// enforcedEffects caches EnforcedEffects: building a spec's type on every
// effect call would be slow. Key *BuiltinSpec, value []string.
var enforcedEffects sync.Map

// EnforcedEffects returns every effect capability a builtin must hold at
// runtime: its declared type row labels and spec.Effect (#2519). spec.Effect
// comes first so that it is the one a capability error names; the rest are
// sorted. Callers must not change the result.
func EnforcedEffects(spec *BuiltinSpec) []string {
	if cached, ok := enforcedEffects.Load(spec); ok {
		return cached.([]string)
	}
	set := make(map[string]bool)
	if spec.Type != nil {
		if fn, ok := spec.Type().(*types.TFunc2); ok && fn.EffectRow != nil {
			for label := range fn.EffectRow.Labels {
				set[label] = true
			}
		}
	}
	delete(set, spec.Effect)
	out := make([]string, 0, len(set)+1)
	for label := range set {
		out = append(out, label)
	}
	sort.Strings(out)
	if spec.Effect != "" {
		out = append([]string{spec.Effect}, out...)
	}
	enforcedEffects.Store(spec, out)
	return out
}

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
// registered contract: no silent fallback label.
func recordModedRandTrace(ctx *effects.EffContext, builtinName string, args []eval.Value, result eval.Value) {
	op, isDraw := randTraceOps[builtinName]
	if !isDraw || !ctx.HasTraceCollector() {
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
	ctx.RecordModedEffect("Rand", op, argStrs, ctx.RenderTraceValue(result), mode, contract)
}
