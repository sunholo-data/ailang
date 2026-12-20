package types

import (
	"github.com/sunholo-data/ailang/internal/core"
	"github.com/sunholo-data/ailang/internal/typedast"
)

// applyLetSub applies a let-boundary substitution to valueType and valueNode
// while re-anchoring written effect-row variables (#2521).
func (tc *CoreTypeChecker) applyLetSub(ctx *InferenceContext, sub Substitution, valueType Type, valueNode typedast.TypedNode, env *TypeEnv) (Type, typedast.TypedNode) {
	safeSub := tc.reanchorWrittenSub(ctx, sub, env)
	return ApplySubstitution(safeSub, valueType), tc.applySubstitutionToTyped(safeSub, valueNode)
}

// applyLetRecSubs applies a letrec-boundary substitution to all binding types
// and nodes while re-anchoring written effect-row variables (#2521).
func (tc *CoreTypeChecker) applyLetRecSubs(ctx *InferenceContext, sub Substitution, valueTypes []Type, valueNodes []typedast.TypedNode, env *TypeEnv) {
	safeSub := tc.reanchorWrittenSub(ctx, sub, env)
	for i := range valueTypes {
		valueTypes[i] = ApplySubstitution(safeSub, valueTypes[i])
		valueNodes[i] = tc.applySubstitutionToTyped(safeSub, valueNodes[i])
	}
}

// reanchorWrittenSub prevents an intermediate let/letrec solve from renaming an
// enclosing environment's effect-row variable (e.g. `e` -> `ρu1` or a concrete
// contract's `ε_annot14` -> `ρu51`) when RowUnifier links it to an annotation's
// implicit tail (#2521, #2404).
//
// When `sub` maps an owned row variable `e` to a bare open tail `{...ρu1}`
// (no added labels), keeping `e` and pointing `ρu1` back to `e` ensures the
// binding's type and its calls retain `e`'s identity even if a later full solve
// re-runs RowUnifier and mints a different `ρu2`. When `sub` adds concrete
// labels (e.g. `e ↦ {FS, ...ρu1}`), the entry is left intact so no label is
// lost.
func (tc *CoreTypeChecker) reanchorWrittenSub(ctx *InferenceContext, sub Substitution, env *TypeEnv) Substitution {
	if len(sub) == 0 {
		return sub
	}
	owned := env.effectRowsAbove(ctx.baseEnv)
	if len(owned) == 0 {
		return sub
	}
	written := tc.writtenRowsAbove(env, ctx.baseEnv)
	var safe Substitution
	rewrites := make(map[string]*Row)
	for _, name := range sortedKeys(owned) {
		row := &Row{Kind: EffectRow, Labels: map[string]Type{}, Tail: &RowVar{Name: name, Kind: EffectRow}}
		resolved := zonkApplicationRow(sub, row)
		if resolved == nil || len(resolved.Labels) != 0 || resolved.Tail == nil || resolved.Tail.Name == name {
			continue
		}
		if safe == nil {
			safe = cloneSubstitution(sub)
		}
		delete(safe, name)
		target := resolved.Tail.Name
		preferTarget := false
		if owned[target] {
			if written[target] && !written[name] {
				preferTarget = true
			} else if written[target] == written[name] && target < name {
				preferTarget = true
			}
		}
		if preferTarget {
			safe[name] = &Row{Kind: EffectRow, Labels: map[string]Type{}, Tail: resolved.Tail}
		} else {
			safe[target] = row
			rewrites[target] = row
		}
	}
	if safe == nil {
		return sub
	}
	// Redirect any other bare tail alias (e.g. ρK ↦ ρu1 where e ↦ ρu1) straight
	// to `e` so single-hop ApplySubstitution preserves `e` across `if` branches
	// and let bindings (#2404, #2521).
	for k, v := range safe {
		r, ok := v.(*Row)
		if !ok || len(r.Labels) != 0 || r.Tail == nil {
			continue
		}
		if target, hit := rewrites[r.Tail.Name]; hit && k != target.Tail.Name {
			safe[k] = target
		}
	}
	return safe
}

// isLocalUnannotatedLambdaBinding reports whether value is an unannotated
// lambda bound by a local (non-declaration-root) let/letrec (#2404).
//
// Top-level declarations (declExpr == ctx.declRoot) still close their effect
// rows per #1091 and #1958 so exported pure functions do not leak open tails.
// Local unannotated lambdas stay effect-polymorphic (∀a ε. a -{ε}-> a) so
// separate uses can unify independently with pure and effectful contexts
// (e.g. `if` branches and list elements).
func (tc *CoreTypeChecker) isLocalUnannotatedLambdaBinding(ctx *InferenceContext, declExpr, value core.CoreExpr) bool {
	if declExpr == nil || ctx.declRoot == declExpr {
		return false
	}
	lam, ok := value.(*core.Lambda)
	if !ok {
		return false
	}
	return !lambdaHasEffectAnnotation(tc, lam)
}

// prepareBindingEffectRows applies declared/opened effect-row closure before
// generalization, skipping closure for local unannotated lambdas (#2404) while
// preserving #1091/#1958 for top-level declarations and #2521 for written rows.
func (tc *CoreTypeChecker) prepareBindingEffectRows(ctx *InferenceContext, declExpr, value core.CoreExpr, typ Type, sub Substitution, env *TypeEnv) Type {
	if tc.isLocalUnannotatedLambdaBinding(ctx, declExpr, value) {
		ctx.markUnownedLambdaTailOpened(typ, env)
		return typ
	}
	typ = tc.closeDeclaredEffectRowForBinding(value.ID(), typ, varsUnderSubstitution(sub, tc.writtenRowsAbove(env, ctx.baseEnv)))
	return ctx.closeOpenedTailsForGeneralization(sub, typ, env, ctx.baseEnv)
}

// markUnownedLambdaTailOpened records a local unannotated lambda's own
// unowned effect-row tail in ctx.openedLambdaTails. Non-recursive lambdas
// already get opened tails from openLambdaRow; recursive letrec lambdas get
// their self-row tail from initialLetRecBindingType / inferApp instead (#2404).
func (ctx *InferenceContext) markUnownedLambdaTailOpened(typ Type, env *TypeEnv) {
	fn, ok := typ.(*TFunc2)
	if !ok || fn.EffectRow == nil || fn.EffectRow.Tail == nil {
		return
	}
	name := fn.EffectRow.Tail.Name
	if env.effectRowsAbove(ctx.baseEnv)[name] {
		return
	}
	if ctx.openedLambdaTails == nil {
		ctx.openedLambdaTails = make(map[string]bool)
	}
	ctx.openedLambdaTails[name] = true
}

// recordLocalLambdaSchemeRows records opened-lambda provenance when binding is
// a generalized local unannotated lambda scheme (#2404).
func (tc *CoreTypeChecker) recordLocalLambdaSchemeRows(ctx *InferenceContext, declExpr, value core.CoreExpr, binding interface{}) {
	s, ok := binding.(*Scheme)
	if !ok || !tc.isLocalUnannotatedLambdaBinding(ctx, declExpr, value) {
		return
	}
	ctx.recordOpenedSchemeRows(s)
}

// recordOpenedSchemeRows records which quantified RowVars of a local scheme
// came from ctx.openedLambdaTails so each instantiation registers its fresh
// row variable as an opened lambda tail too (#2404).
func (ctx *InferenceContext) recordOpenedSchemeRows(scheme *Scheme) {
	if scheme == nil || len(scheme.RowVars) == 0 || len(ctx.openedLambdaTails) == 0 {
		return
	}
	var opened map[string]bool
	for _, rv := range scheme.RowVars {
		if ctx.openedLambdaTails[rv] {
			if opened == nil {
				opened = make(map[string]bool)
			}
			opened[rv] = true
		}
	}
	if len(opened) == 0 {
		return
	}
	if ctx.openedSchemeRows == nil {
		ctx.openedSchemeRows = make(map[*Scheme]map[string]bool)
	}
	ctx.openedSchemeRows[scheme] = opened
}

// recordWrittenRowOwners remembers non-implicit effect-row variables written in
// a lambda's own parameter frame (between outerEnv and paramEnv, called before
// lambdaRowOwnerEnv adds any literal's own effect-row owner) so
// closeOpenedLambdaTails never closes them when an opened local lambda tail
// unifies with them (#2404, #2521). Checking only the lambda's own parameters
// avoids mistaking inferred nested row variables from enclosing let bindings
// (such as `let $tmp = compose(addOne)`) for written `! {e}` annotations.
func (tc *CoreTypeChecker) recordWrittenRowOwners(ctx *InferenceContext, paramEnv, outerEnv *TypeEnv) {
	written := tc.writtenRowsAbove(paramEnv, outerEnv)
	if len(written) == 0 {
		return
	}
	if ctx.writtenRowOwners == nil {
		ctx.writtenRowOwners = make(map[string]bool)
	}
	for name := range written {
		ctx.writtenRowOwners[name] = true
	}
}

// trackOpenedInstantiation propagates opened-lambda provenance from a local
// scheme's quantified row variables to the fresh row variables minted at a use
// site (#2404). Without this, a direct call `h(1)` on `let h = \x. x` would
// leave an unowned tail and trigger TC_CALLBACK_ROW_001.
func (ctx *InferenceContext) trackOpenedInstantiation(scheme *Scheme, subs map[string]Type) {
	opened := ctx.openedSchemeRows[scheme]
	if len(opened) == 0 {
		return
	}
	if ctx.openedLambdaTails == nil {
		ctx.openedLambdaTails = make(map[string]bool)
	}
	for rv := range opened {
		if freshRow, ok := subs[rv].(*RowVar); ok {
			ctx.openedLambdaTails[freshRow.Name] = true
		}
	}
}
