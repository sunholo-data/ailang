package types

import (
	"fmt"

	"github.com/sunholo-data/ailang/internal/core"
	"github.com/sunholo-data/ailang/internal/typedast"
)

// M-TYPECHECK-ANNOTATED-SCC-BUDGET (Milestone 1):
// Split fully-annotated mutually-recursive LetRec SCCs into per-member child
// InferenceContexts. When every binding in a multi-member LetRec is a lambda
// carrying a complete, monomorphic explicit signature (all parameter types,
// return type, and closed/pure effect row), we pre-seed all N member types up
// front and infer each member body in its own isolated InferenceContext.
//
// Soundness invariants:
//   - Only triggers for multi-member LetRecs with no free outer-scope type vars
//     (e.g. top-level module declarations).
//   - Only triggers when every member has concrete monomorphic param & return
//     annotations (no type vars, record row vars, or effect row vars) and a
//     closed effect row (or omitted effect annotation optimistically assumed
//     pure and verified after inference).
//   - If any optimistically-pure member infers a non-empty effect row, or if
//     any member generalizes unexpected vars/constraints, or if an error occurs
//     under an optimistic pure assumption, we discard the buffered child state
//     and fall back to the joint inferLetRec path without side-effecting ctx.
//   - Disjoint child substitutions are merged into ctx.extraSub (applied once
//     at declaration finalization) and child ClassConstraints are forwarded to
//     ctx so ground dictionary resolution (tc.resolvedConstraints) is identical.

func isMonomorphicType(t Type) bool {
	if t == nil {
		return false
	}
	tvs, rrs := generalizableVars(t)
	return len(tvs) == 0 && len(rrs) == 0 && len(freeEffectRowVarsInType(t)) == 0
}

type splitLetRecSpec struct {
	preSeeded      []*TFunc2
	assumedPure    []bool
	anyAssumedPure bool
}

// buildSplitLetRecSpec checks whether letrec is eligible for per-member
// isolated checking and builds the pre-seeded monomorphic TFunc2 for each
// member. Returns nil if any binding does not qualify.
func (tc *CoreTypeChecker) buildSplitLetRecSpec(ctx *InferenceContext, letrec *core.LetRec, oldEnv *TypeEnv) *splitLetRecSpec {
	if len(letrec.Bindings) <= 1 {
		return nil
	}
	if len(ctx.envOwnedVars(nil, oldEnv)) > 0 {
		return nil
	}

	n := len(letrec.Bindings)
	spec := &splitLetRecSpec{
		preSeeded:   make([]*TFunc2, n),
		assumedPure: make([]bool, n),
	}

	for i, binding := range letrec.Bindings {
		lam, ok := binding.Value.(*core.Lambda)
		if !ok {
			return nil
		}
		if tc.literalLambdas[lam.ID()] {
			return nil
		}
		if sig := tc.rigidSigs[lam.ID()]; sig != nil && len(sig.Vars) > 0 {
			return nil
		}

		params := tc.paramTypeAnnots[lam.ID()]
		if len(params) != len(lam.Params) {
			return nil
		}
		paramCopy := make([]Type, len(params))
		for j, p := range params {
			if !isMonomorphicType(p) {
				return nil
			}
			paramCopy[j] = p
		}

		ret := tc.returnTypeAnnots[lam.ID()]
		if !isMonomorphicType(ret) {
			return nil
		}

		var declaredRow *Row
		if effectAnnots, explicit := tc.effectAnnotsFull[lam.ID()]; explicit {
			row, err := declaredEffectRow(effectAnnots)
			if err != nil || row == nil || row.Tail != nil {
				return nil
			}
			declaredRow = row
		} else if effectNames := tc.effectAnnots[lam.ID()]; len(effectNames) > 0 {
			row, err := ElaborateEffectRow(effectNames)
			if err != nil || row == nil || row.Tail != nil {
				return nil
			}
			declaredRow = row
		} else {
			declaredRow = EmptyEffectRow()
			spec.assumedPure[i] = true
			spec.anyAssumedPure = true
		}

		spec.preSeeded[i] = &TFunc2{
			Params:    paramCopy,
			EffectRow: declaredRow,
			Return:    ret,
		}
	}

	return spec
}

// tryInferSplitLetRec attempts to type-check a fully-annotated LetRec SCC by
// isolating each member in its own child InferenceContext.
// Returns (node, env, handled, err). When handled is false, the caller falls
// back to the standard joint inferLetRec path.
func (tc *CoreTypeChecker) tryInferSplitLetRec(ctx *InferenceContext, letrec *core.LetRec) (*typedast.TypedLetRec, *TypeEnv, bool, error) {
	oldEnv := ctx.env
	spec := tc.buildSplitLetRecSpec(ctx, letrec, oldEnv)
	if spec == nil {
		return nil, oldEnv, false, nil
	}

	// Pre-seed all N member signatures in seedEnv up front.
	seedEnv := oldEnv
	for i, binding := range letrec.Bindings {
		seedEnv = seedEnv.Extend(binding.Name, spec.preSeeded[i])
	}

	n := len(letrec.Bindings)
	typedBindings := make([]typedast.TypedRecBinding, n)
	schemes := make([]*Scheme, n)
	memberSubs := make([]Substitution, 0, n)
	memberClasses := make([]ClassConstraint, 0)

	for i, binding := range letrec.Bindings {
		childCtx := &InferenceContext{
			env:                  seedEnv,
			unifier:              ctx.unifier,
			constraints:          []TypeConstraint{},
			freshCounter:         ctx.freshCounter,
			path:                 ctx.path,
			qualifiedConstraints: []ClassConstraint{},
			debugSink:            ctx.debugSink,
			baseEnvFreeVars:      ctx.baseEnvFreeVars,
			baseEnv:              ctx.baseEnv,
			declRoot:             nil,
		}

		popSelf := childCtx.pushSelfTypes(
			[]Type{spec.preSeeded[i]},
			collectLetRecLambdaIDs([]core.RecBinding{binding}),
		)
		popRigid := childCtx.pushRigidGroup(letrec)

		valueNode, _, err := tc.inferCore(childCtx, binding.Value)
		popRigid()
		popSelf()
		if err != nil {
			ctx.freshCounter = childCtx.freshCounter
			if spec.anyAssumedPure {
				return nil, oldEnv, false, nil
			}
			return nil, oldEnv, true, err
		}

		valueType := getType(valueNode)
		childCtx.addConstraint(TypeEq{
			Left:  spec.preSeeded[i],
			Right: valueType,
			Path:  []string{binding.Name},
		})
		tc.constrainLetAnnotation(childCtx, RecBindingAnnotKey(binding.Value.ID()), valueType,
			letAnnotationWhat("letrec", binding.Name, letrec.Span()))

		childSub, childUnsolved, err := childCtx.solveDeclConstraints()
		if err != nil {
			ctx.freshCounter = childCtx.freshCounter
			if spec.anyAssumedPure {
				return nil, oldEnv, false, nil
			}
			return nil, oldEnv, true, err
		}
		if len(childSub) > 0 {
			valueType = ApplySubstitution(childSub, valueType)
			valueNode = tc.applySubstitutionToTyped(childSub, valueNode)
		}

		defaultingSub, defaultedType, defaultedConstraints, err := tc.defaultAmbiguitiesKeeping(
			valueType,
			childUnsolved,
			childCtx.envOwnedVars(childSub, oldEnv),
			tc.declResultOnlyVars(childCtx, letrec, childSub, childUnsolved, valueType),
		)
		if err != nil {
			ctx.freshCounter = childCtx.freshCounter
			if spec.anyAssumedPure {
				return nil, oldEnv, false, nil
			}
			return nil, oldEnv, true, fmt.Errorf("defaulting failed for letrec binding %s: %w", binding.Name, err)
		}
		if len(defaultingSub) > 0 {
			defaultedType, defaultedConstraints, valueNode, _ = tc.ApplySubstEverywhere(
				defaultingSub, defaultedType, defaultedConstraints, valueNode, nil, binding.Name)
		}

		nonGroundConstraints := []ClassConstraint{}
		for _, c := range defaultedConstraints {
			if !constraintIsGround(c) {
				nonGroundConstraints = append(nonGroundConstraints, c)
			}
		}

		defaultedType = tc.closeDeclaredEffectRowForBinding(
			binding.Value.ID(),
			defaultedType,
			varsUnderSubstitution(childSub, tc.writtenRowsAbove(oldEnv, childCtx.baseEnv)),
		)
		defaultedType = childCtx.closeOpenedTailsForGeneralization(childSub, defaultedType, oldEnv, childCtx.baseEnv)

		scheme, err := tc.rigidScheme(
			childCtx,
			binding.Value,
			tc.generalizeCarrying(
				childCtx,
				defaultingSub,
				defaultedType,
				getEffectRow(valueNode),
				nonGroundConstraints,
				childSub,
				oldEnv,
				childCtx.baseEnvFreeVars,
				childCtx.baseEnv,
				tc.literalWithhold(childCtx, letrec, nonGroundConstraints, defaultedType, childSub),
			),
			nonGroundConstraints,
			childSub,
			defaultingSub,
		)
		ctx.freshCounter = childCtx.freshCounter
		if err != nil {
			if spec.anyAssumedPure {
				return nil, oldEnv, false, nil
			}
			return nil, oldEnv, true, err
		}

		// Soundness post-conditions: verify the inferred scheme matches our
		// monomorphic pre-seeded binding (and purity assumption if applicable).
		if len(scheme.TypeVars) > 0 || len(scheme.RowVars) > 0 || len(scheme.Constraints) > 0 {
			return nil, oldEnv, false, nil
		}
		if spec.assumedPure[i] {
			fn, ok := scheme.Type.(*TFunc2)
			if !ok || (fn.EffectRow != nil && (len(fn.EffectRow.Labels) > 0 || fn.EffectRow.Tail != nil)) {
				return nil, oldEnv, false, nil
			}
		}

		childFinalSub := childSub
		if len(defaultingSub) > 0 {
			childFinalSub = composeSubstitutions(defaultingSub, childSub)
		}
		childFinalSub = childCtx.closeOpenedLambdaTails(childFinalSub)

		memberSubs = append(memberSubs, childFinalSub)
		memberClasses = append(memberClasses, defaultedConstraints...)
		schemes[i] = scheme
		typedBindings[i] = typedast.TypedRecBinding{
			Name:   binding.Name,
			Scheme: scheme,
			Value:  valueNode,
		}
	}

	// Commit buffered child substitutions and class constraints to parent ctx.
	if ctx.extraSub == nil {
		ctx.extraSub = make(Substitution)
	}
	for _, mSub := range memberSubs {
		for k, v := range mSub {
			ctx.extraSub[k] = v
		}
	}
	for _, cc := range memberClasses {
		ctx.addConstraint(cc)
	}

	newEnv := oldEnv
	for i, binding := range letrec.Bindings {
		tc.noteNumericDecl(ctx, letrec, binding.Name, schemes[i])
		newEnv = newEnv.ExtendScheme(binding.Name, schemes[i])
	}

	ctx.env = newEnv
	bodyNode, finalEnv, err := tc.inferCore(ctx, letrec.Body)
	if err != nil {
		ctx.env = oldEnv
		return nil, oldEnv, true, err
	}
	ctx.env = oldEnv

	allEffects := make([]*Row, 0, n+1)
	for _, binding := range typedBindings {
		allEffects = append(allEffects, getEffectRow(binding.Value))
	}
	allEffects = append(allEffects, getEffectRow(bodyNode))

	return &typedast.TypedLetRec{
		TypedExpr: typedast.TypedExpr{
			NodeID:    letrec.ID(),
			Span:      letrec.Span(),
			Type:      bodyNode.GetType(),
			EffectRow: ctx.unionEffectList(allEffects),
			Core:      letrec,
		},
		Bindings: typedBindings,
		Body:     bodyNode,
	}, finalEnv, true, nil
}
