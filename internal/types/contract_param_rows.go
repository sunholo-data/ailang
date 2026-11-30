package types

import "fmt"

// BinderRowOwnership is what a binder of type t owns, by the rule a lambda
// parameter owns it (publishApplicationWithCallee, resolveOwnedTypes): every
// effect row variable of t (owned), and among them the tails of the
// unannotated arrows in t's data positions (implicit), whose calls the
// binder's CALLERS pay for at the hand-off.
//
// A contract clause (#2297) is inferred with its function's parameters in its
// base environment, so its applications publish no ownership for them; the
// effect check reads it from here to treat the clause exactly as the
// function's body is treated.
//
// Cycle-safety: FreeEffectRowVarNames and dataArrowsWith are cycle-safe; a
// data nesting deeper than maxDataArrowDepth is returned as an error.
func (tc *CoreTypeChecker) BinderRowOwnership(t Type) (owned, implicit map[string]bool, err error) {
	defer func() {
		if r := recover(); r != nil {
			if _, ok := r.(latentDataDepthExceeded); !ok {
				panic(r)
			}
			owned, implicit, err = nil, nil, fmt.Errorf("type %s nests callbacks deeper than %d levels", t, maxDataArrowDepth)
		}
	}()
	owned, implicit = make(map[string]bool), make(map[string]bool)
	for _, name := range FreeEffectRowVarNames(t) {
		owned[name] = true
	}
	for _, fn := range tc.dataArrows(t) {
		if fn.ImplicitEffectContract && fn.EffectRow != nil && fn.EffectRow.Tail != nil {
			implicit[fn.EffectRow.Tail.Name] = true
			owned[fn.EffectRow.Tail.Name] = true
		}
	}
	return owned, implicit, nil
}
