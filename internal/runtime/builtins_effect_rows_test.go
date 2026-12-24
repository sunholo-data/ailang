package runtime

import (
	"reflect"
	"sort"
	"strings"
	"testing"

	"github.com/sunholo-data/ailang/internal/builtins"
	"github.com/sunholo-data/ailang/internal/effects"
	"github.com/sunholo-data/ailang/internal/eval"
	"github.com/sunholo-data/ailang/internal/types"
)

func declaredEffectsOfSpec(spec *builtins.BuiltinSpec) []string {
	if spec.Type == nil {
		return nil
	}
	fn, ok := spec.Type().(*types.TFunc2)
	if !ok || fn.EffectRow == nil || len(fn.EffectRow.Labels) == 0 {
		return nil
	}
	out := make([]string, 0, len(fn.EffectRow.Labels))
	for label := range fn.EffectRow.Labels {
		out = append(out, label)
	}
	sort.Strings(out)
	return out
}

// TestBuiltinRegistry_DeclaredEffectsEnforcedByWrapper guards issue #2519:
// for every registered builtin, the runtime wrapper must enforce the exact set
// of effects declared in the builtin's type row (not only the single spec.Effect).
func TestBuiltinRegistry_DeclaredEffectsEnforcedByWrapper(t *testing.T) {
	specs := builtins.AllSpecs()
	if len(specs) == 0 {
		t.Fatal("expected registered builtins")
	}

	names := make([]string, 0, len(specs))
	for name := range specs {
		names = append(names, name)
	}
	sort.Strings(names)

	ev := eval.NewCoreEvaluator()
	br := NewBuiltinRegistry(ev)

	for _, name := range names {
		spec := specs[name]
		declared := declaredEffectsOfSpec(spec)
		enforced := append([]string(nil), builtins.EnforcedEffects(spec)...)
		sort.Strings(enforced)

		if !reflect.DeepEqual(declared, enforced) {
			t.Errorf("%s: declared effects %v != wrapper-enforced effects %v", name, declared, enforced)
			continue
		}

		// Consistency checks on spec metadata vs type row.
		if len(declared) == 0 {
			if spec.Effect != "" {
				t.Errorf("%s: spec.Effect=%q but type row has no effects", name, spec.Effect)
			}
			continue
		}
		if spec.IsPure {
			t.Errorf("%s: spec.IsPure=true but type row declares effects %v", name, declared)
		}
		foundPrimary := false
		for _, eff := range declared {
			if eff == spec.Effect {
				foundPrimary = true
				break
			}
		}
		if !foundPrimary {
			t.Errorf("%s: spec.Effect=%q is not in declared effect row %v", name, spec.Effect, declared)
		}

		// Exercise the real runtime wrapper: omitting any single declared effect
		// must fail with a capability error naming that effect before Impl runs.
		val, ok := br.Get(name)
		if !ok {
			t.Fatalf("%s: missing from BuiltinRegistry", name)
		}
		bf, ok := val.(*eval.BuiltinFunction)
		if !ok {
			t.Fatalf("%s: expected *eval.BuiltinFunction, got %T", name, val)
		}

		for _, missing := range declared {
			ctx := effects.NewEffContext(nil)
			// Remove all caps (including auto-granted ghost effects like Debug),
			// then grant every declared effect except missing.
			delete(ctx.Caps, missing)
			for _, eff := range declared {
				if eff != missing {
					ctx.Grant(effects.NewCapability(eff))
				}
			}
			ev.SetEffContext(ctx)

			_, err := bf.Fn(nil)
			if err == nil {
				t.Errorf("%s: expected capability error when %q is missing (granted all others from %v)", name, missing, declared)
				continue
			}
			if !strings.Contains(err.Error(), missing) {
				t.Errorf("%s: missing %q returned %q, want error mentioning %q", name, missing, err.Error(), missing)
			}
		}
	}
}

// TestBuiltinRegistry_MissingSecondaryCapDoesNotChargePrimaryBudget verifies
// that when a multi-effect builtin is denied for a missing secondary capability,
// no budget unit is consumed from the granted primary capability.
func TestBuiltinRegistry_MissingSecondaryCapDoesNotChargePrimaryBudget(t *testing.T) {
	ev := eval.NewCoreEvaluator()
	ctx := effects.NewEffContext(nil)
	ctx.Grant(effects.NewCapability("AI"))
	ctx.Grant(effects.NewCapability("Stream"))
	// Intentionally omit Net.
	limit := 1
	ctx.Budget = effects.NewBudgetContext(map[string]*int{"AI": &limit})
	ev.SetEffContext(ctx)

	br := NewBuiltinRegistry(ev)
	val, ok := br.Get("_ai_stream_call")
	if !ok {
		t.Fatal("_ai_stream_call missing from BuiltinRegistry")
	}
	bf := val.(*eval.BuiltinFunction)

	_, err := bf.Fn(nil)
	if err == nil || !strings.Contains(err.Error(), "Net") {
		t.Fatalf("expected missing Net capability error, got: %v", err)
	}
	if used := ctx.Budget.Used("AI"); used != 0 {
		t.Fatalf("expected 0 AI budget used after denied call, got %d", used)
	}
}
