package types

import (
	"github.com/sunholo-data/ailang/internal/core"
)

// LatentParamMask publishes callback openness BEFORE application unification.
// A present all-false mask differs from absent metadata (a compiler invariant failure).
// #616 can extend this single publication with the resolved call row.
func (tc *CoreTypeChecker) LatentParamMask(appID uint64) ([]bool, bool) {
	record, ok := tc.applicationEffects[appID]
	return append([]bool(nil), record.LatentParamMask...), ok
}

func callbackMask(t Type) []bool {
	fn, ok := t.(*TFunc2)
	if !ok {
		return nil
	}
	mask := make([]bool, len(fn.Params))
	for i, param := range fn.Params {
		if callback, ok := param.(*TFunc2); ok {
			mask[i] = callback.EffectRow != nil && callback.EffectRow.Tail != nil && !callback.ConcreteEffectContract
		}
	}
	return mask
}

// Capture the scheme before instantiation; other callee expressions use their
// inferred type before arguments add application constraints.
func (tc *CoreTypeChecker) preApplicationMask(ctx *InferenceContext, expr core.CoreExpr, inferred Type) []bool {
	var binding interface{}
	switch e := expr.(type) {
	case *core.Var:
		binding, _ = ctx.env.Lookup(e.Name)
	case *core.VarGlobal:
		binding = tc.globalTypes[e.Ref.Module+"."+e.Ref.Name]
	}
	if scheme, ok := binding.(*Scheme); ok && scheme != nil {
		return tc.resolvedCallbackMask(scheme.Type)
	}
	if t, ok := binding.(Type); ok {
		return tc.resolvedCallbackMask(t)
	}
	return tc.resolvedCallbackMask(inferred)
}

func (tc *CoreTypeChecker) publishLatentMask(id uint64, mask []bool) {
	if tc.applicationEffects == nil {
		tc.applicationEffects = make(map[uint64]ApplicationEffects)
	}
	record, exists := tc.applicationEffects[id]
	if !exists {
		tc.pendingAppEffects = append(tc.pendingAppEffects, id)
	}
	record.LatentParamMask = append([]bool(nil), mask...)
	tc.applicationEffects[id] = record
}

// EffectValueType resolves alias heads for the post-inference effect validator.
// Structural CoreTI keeps aliases for lowering; a function alias must still
// expose its latent row when applied or passed as a callback.
func (tc *CoreTypeChecker) EffectValueType(id uint64) (Type, bool) {
	typ, ok := tc.CoreTI.Get(id)
	if !ok {
		return nil, false
	}
	return tc.effectAliasHead(typ), true
}

func (tc *CoreTypeChecker) effectAliasHead(typ Type) Type {
	if typ == nil || (len(tc.aliasEnv) == 0 && len(tc.aliasCaptures) == 0) {
		return typ
	}
	switch t := typ.(type) {
	case *TCon:
		key := t.KeyOf()
		if _, isAlias := tc.aliasEnv[key]; !isAlias || tc.newtypes[key] {
			return typ
		}
	case *TApp:
		head, _ := decomposeApp(t)
		if con, ok := head.(*TCon); !ok {
			return typ
		} else if _, isAlias := tc.aliasEnv[con.KeyOf()]; !isAlias {
			return typ
		}
	default:
		return typ
	}
	u := NewUnifier()
	u.aliasEnv, u.aliasParams, u.aliasCaptures, u.newtypes = tc.aliasEnv, tc.aliasParams, tc.aliasCaptures, tc.newtypes
	return u.expandAlias(typ)
}

func (tc *CoreTypeChecker) resolvedCallbackMask(typ Type) []bool {
	fn, ok := tc.effectAliasHead(typ).(*TFunc2)
	if !ok {
		return nil
	}
	resolved := *fn
	resolved.Params = make([]Type, len(fn.Params))
	for i, p := range fn.Params {
		resolved.Params[i] = tc.effectAliasHead(p)
	}
	mask := callbackMask(&resolved)
	// #1718: a parameter that nests an open arrow in a data position (list,
	// tuple, Option, record, alias) is a hand-off just like a top-level one.
	for i, p := range resolved.Params {
		if !mask[i] && tc.nestedLatentMask(p) {
			mask[i] = true
		}
	}
	return mask
}
