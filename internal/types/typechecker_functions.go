package types

import (
	"fmt"
	"os"
	"sort"

	"github.com/sunholo-data/ailang/internal/core"
	"github.com/sunholo-data/ailang/internal/typedast"
)

// inferLambda infers type of lambda with linear capture analysis
func (tc *CoreTypeChecker) inferLambda(ctx *InferenceContext, lam *core.Lambda) (*typedast.TypedLambda, *TypeEnv, error) {
	// Fresh type variables for parameters
	paramTypes := make([]Type, len(lam.Params))
	newEnv := ctx.env

	// M-FIX-FLOAT-OP: Check for explicit parameter type annotations from function declarations
	// This preserves float annotations through elaboration, fixing operator dispatch
	annotations := tc.paramTypeAnnots[lam.ID()]

	// Debug trace
	if os.Getenv("DEBUG_PARAM_ANNOTS") != "" {
		fmt.Fprintf(os.Stderr, "[DEBUG] inferLambda ID %d: annotations=%v, paramTypeAnnots keys=%v\n",
			lam.ID(), annotations, getMapKeys(tc.paramTypeAnnots))
	}

	for i, param := range lam.Params {
		var paramType Type

		// Use annotation if available, otherwise fresh type variable
		if annotations != nil && i < len(annotations) && annotations[i] != nil && tc.literalLambdas[lam.ID()] {
			paramType = tc.literalParamType(ctx, lam, param, annotations[i]) // #2238
		} else if annotations != nil && i < len(annotations) && annotations[i] != nil {
			// Use the annotated type directly - this ensures float params stay float
			paramType = annotations[i]
			if os.Getenv("DEBUG_PARAM_ANNOTS") != "" {
				fmt.Fprintf(os.Stderr, "[DEBUG]   param %s: using annotation %s\n", param, paramType)
			}
		} else {
			paramType = ctx.freshTypeVar()
			if os.Getenv("DEBUG_PARAM_ANNOTS") != "" {
				fmt.Fprintf(os.Stderr, "[DEBUG]   param %s: using fresh var %s\n", param, paramType)
			}
		}

		paramTypes[i] = paramType
		newEnv = newEnv.Extend(param, paramType)
	}

	// Save old env and use new one for body
	oldEnv := ctx.env
	tc.recordWrittenRowOwners(ctx, newEnv, oldEnv)
	newEnv, ownerErr := tc.lambdaRowOwnerEnv(newEnv, lam.ID())
	if ownerErr != nil {
		return nil, oldEnv, ownerErr
	}
	ctx.env = newEnv

	// Infer body type; effect unions in it resolve against this lambda (#1958).
	// The frame stays until return: resolveLambdaRow below reads it.
	popUnionFrame := ctx.pushUnionFrame(ctx.selfLambdas[lam.ID()] > 0)
	defer popUnionFrame()
	bodyNode, _, err := tc.inferCore(ctx, lam.Body)
	if err != nil {
		return nil, oldEnv, err
	}

	// M-FIX-FLOAT-OP: Unify body type with return type annotation if present
	// This is the critical fix - it ensures PI() -> float ACTUALLY returns float
	// Without this, the body's type variable might be defaulted to Int before
	// we check compatibility with the annotation
	if returnAnnot := tc.returnTypeAnnots[lam.ID()]; returnAnnot != nil {
		bodyType := bodyNode.GetType().(Type)
		ctx.addConstraint(TypeEq{
			Left:  bodyType,
			Right: returnAnnot,
			Path:  []string{fmt.Sprintf("return type annotation at %s", lam.Span())},
		})
		if os.Getenv("DEBUG_PARAM_ANNOTS") != "" {
			fmt.Fprintf(os.Stderr, "[DEBUG] inferLambda ID %d: unified body type %s with return annotation %s\n",
				lam.ID(), bodyType, returnAnnot)
		}
	}

	// Check for linear capture violations
	captured := tc.findCapturedVars(lam, oldEnv)
	for _, cap := range captured {
		if tc.isLinearCapability(cap) {
			return nil, oldEnv, fmt.Errorf("lambda at %s captures linear capability %s; pass it as a parameter instead",
				lam.Span(), cap)
		}
	}

	// Restore environment
	ctx.env = oldEnv

	// Lambda type with effect annotation
	var funcEffectRow *Row

	// Check for explicit effect annotation from AST
	// M-CAPABILITY-BUDGETS: First check for full annotations with budgets
	if effectAnnots, explicit := tc.effectAnnotsFull[lam.ID()]; explicit {
		// Use full annotations with budgets (an empty entry is a literal's `! {}`)
		var err error
		funcEffectRow, err = declaredEffectRow(effectAnnots)
		if err != nil {
			return nil, oldEnv, fmt.Errorf("invalid effect annotation at %s: %w", lam.Span(), err)
		}
	} else if effectNames := tc.effectAnnots[lam.ID()]; len(effectNames) > 0 {
		// Fallback to names-only annotations (backward compatibility)
		var err error
		funcEffectRow, err = ElaborateEffectRow(effectNames)
		if err != nil {
			return nil, oldEnv, fmt.Errorf("invalid effect annotation at %s: %w", lam.Span(), err)
		}
	} else {
		// Infer from body (existing behavior)
		if effRow := bodyNode.GetEffectRow(); effRow != nil {
			funcEffectRow = effRow.(*Row)
		}
	}

	// M-EFFECT-ROW-SHOW-INTERP (#386): record the lambda's ORIGINAL explicit
	// effect annotation (the source-declared row) so the post-solve effect
	// validator can check it against the body's actually-required effects.
	// Inference otherwise overwrites the lambda's CoreTI effect row with the
	// resolved effects, erasing the `! {}` a caller wrote — an inline
	// `func(x) -> int ! {} { println(show(x)); x*2 }` passed as a combinator
	// argument would then look effectful in CoreTI and its declared-purity
	// violation would be invisible. We stash the declared row keyed by lambda
	// NodeID; pipeline.ValidateEffects reads it via DeclaredLambdaEffectRow.
	if lambdaHasEffectAnnotation(tc, lam) && funcEffectRow != nil {
		if tc.declaredLambdaEffects == nil {
			tc.declaredLambdaEffects = make(map[uint64]*Row)
		}
		tc.declaredLambdaEffects[lam.ID()] = funcEffectRow
	}
	if !lambdaHasEffectAnnotation(tc, lam) {
		funcEffectRow = ctx.openLambdaRow(ctx.resolveLambdaRow(funcEffectRow)) // #1958 F-B: open on use
	} else {
		ctx.maybeRecordLiteralEffectTail(tc.literalLambdas[lam.ID()], funcEffectRow, oldEnv, paramTypes) // #2324, #2544
	}

	funcType := &TFunc2{
		ImplicitEffectContract: !lambdaHasEffectAnnotation(tc, lam),
		Params:                 paramTypes,
		EffectRow:              funcEffectRow,
		Return:                 bodyNode.GetType().(Type),
	}

	return &typedast.TypedLambda{
		TypedExpr: typedast.TypedExpr{
			NodeID:    lam.ID(),
			Span:      lam.Span(),
			Type:      funcType,
			EffectRow: interface{}(EmptyEffectRow()), // Lambda itself is pure
			Core:      lam,
		},
		Params:     lam.Params,
		ParamTypes: toInterfaceSlice(paramTypes),
		Body:       bodyNode,
	}, ctx.env, nil
}

// inferLet infers type of let binding with generalization
func (tc *CoreTypeChecker) inferLet(ctx *InferenceContext, let *core.Let) (*typedast.TypedLet, *TypeEnv, error) {
	// Infer value type
	valueNode, _, err := tc.inferCore(ctx, let.Value)
	if err != nil {
		return nil, ctx.env, err
	}

	// CRITICAL: Apply defaulting BEFORE generalization
	// This is a generalization boundary where defaulting must happen
	valueType := getType(valueNode)
	valueEffects := getEffectRow(valueNode)

	// `let xs: [string] = ...` constrains the value (let_annotations.go).
	tc.constrainLetAnnotation(ctx, let.ID(), valueType, letAnnotationWhat("let", let.Name, let.Span()))

	// M-SCHEME-IMPORT-PRESERVE-ADT-HEAD (v0.22.0): solve constraints AND
	// apply the returned substitution to valueType before defaulting +
	// generalization. Without this, free TVars that have been bound by
	// unification (e.g. the return-type variable of a function whose body
	// pattern-matched against Option) leak into the generalized scheme as
	// `forall α. ... -> α`, corrupting the exported function signature and
	// silently breaking downstream pattern-match cross-checks. See the
	// design doc m-scheme-import-preserve-adt-head.md and bug report
	// msg_20260520_111521_44c38751.
	sub, unsolvedConstraints, err := ctx.solveActiveConstraintsAt(let) // #2239, #2903: settles accesses at decl; active-only at inner lets
	if err != nil {
		return nil, ctx.env, err
	}
	if len(sub) > 0 {
		valueType, valueNode = tc.applyLetSub(ctx, sub, valueType, valueNode, ctx.env)
	}
	ctx.guardLetTypeSize(valueType, let.Name, let.Span())

	// Apply defaulting at this generalization boundary
	var keep map[string]bool
	if tc.defaultingConfig.Enabled && hasConstraintVars(unsolvedConstraints) {
		keep = ctx.envOwnedVars(sub, ctx.env)
	}
	defaultingSub, defaultedType, defaultedConstraints, err := tc.defaultAmbiguitiesKeeping(valueType, unsolvedConstraints, keep, tc.declResultOnlyVars(ctx, let, sub, unsolvedConstraints, valueType))
	if err != nil {
		return nil, ctx.env, fmt.Errorf("defaulting failed for let binding %s: %w", let.Name, err)
	}

	// Apply defaulting substitution everywhere if any defaults were applied
	if len(defaultingSub) > 0 {
		defaultedType, defaultedConstraints, valueNode, _ = tc.ApplySubstEverywhere(
			defaultingSub, defaultedType, defaultedConstraints, valueNode, nil, let.Name)
	}

	// Generalize if value is syntactic value (value restriction)
	var binding interface{}
	if isCoreValue(let.Value) {
		// After defaulting, only non-ground constraints should remain for generalization.
		// Reuse defaultedConstraints' backing array (fresh per SolveConstraints call)
		// to avoid O(N^2) append-doubling allocations on deep chains (#2361).
		nonGroundConstraints := defaultedConstraints[:0]
		for _, c := range defaultedConstraints {
			if !constraintIsGround(c) {
				nonGroundConstraints = append(nonGroundConstraints, c)
			}
		}
		// M-EFFECT-PURE-ROW-OVERGENERALIZATION (#1091): same closure as the LetRec
		// path. A non-recursive binding usually resolves its own row, so this is
		// normally a no-op; it is applied here too so the rule does not depend on
		// which binding form a function happens to elaborate into.
		defaultedType = tc.prepareBindingEffectRows(ctx, let, let.Value, defaultedType, sub, ctx.env) // #1091, #1958, #2404, #2521

		scheme := tc.generalizeCarrying(ctx, defaultingSub, defaultedType, valueEffects, nonGroundConstraints, sub, ctx.env, ctx.baseEnvFreeVars, ctx.baseEnv, tc.literalWithhold(ctx, let, nonGroundConstraints, defaultedType, sub)) // #2239; rigidScheme: #2273
		if binding, err = tc.rigidScheme(ctx, let.Value, scheme, nonGroundConstraints, sub, defaultingSub); err != nil {
			return nil, ctx.env, err
		}
		tc.recordLocalLambdaSchemeRows(ctx, let, let.Value, binding)
		tc.noteNumericDecl(ctx, let, let.Name, binding) // #2378
	} else {
		binding = tc.singleValue(ctx, let, sub, defaultedType) // #2378: an expansive value is one value
	}

	// Extend environment
	var newEnv *TypeEnv
	var scheme *Scheme
	if s, ok := binding.(*Scheme); ok {
		s.origin = aliasOriginOf(let.Value, ctx.env)
		scheme = s
		newEnv = ctx.env.ExtendScheme(let.Name, s)
	} else {
		newEnv = ctx.env.Extend(let.Name, binding.(Type))
		// Create trivial scheme for consistency
		scheme = &Scheme{Type: binding.(Type)}
	}

	// Save env and infer body
	oldEnv := ctx.env
	ctx.env = newEnv
	bodyNode, finalEnv, err := tc.inferCore(ctx, let.Body)
	if err != nil {
		return nil, oldEnv, err
	}
	ctx.env = oldEnv

	return &typedast.TypedLet{
		TypedExpr: typedast.TypedExpr{
			NodeID:    let.ID(),
			Span:      let.Span(),
			Type:      bodyNode.GetType(),
			EffectRow: ctx.unionEffects(valueEffects, getEffectRow(bodyNode)),
			Core:      let,
		},
		Name:   let.Name,
		Scheme: scheme, // Generalized type at binding site
		Value:  valueNode,
		Body:   bodyNode,
	}, finalEnv, nil
}

// inferLetRec infers type of recursive bindings
func (tc *CoreTypeChecker) inferLetRec(ctx *InferenceContext, letrec *core.LetRec) (*typedast.TypedLetRec, *TypeEnv, error) {
	if node, env, ok, err := tc.tryInferSplitLetRec(ctx, letrec); ok {
		return node, env, err
	}
	// Create initial binding types (seeding closed declared effect rows; see
	// initialLetRecBindingType in typechecker_effect_union.go).
	bindingTypes := make(map[string]Type)
	for _, binding := range letrec.Bindings {
		bindingTypes[binding.Name] = tc.initialLetRecBindingType(ctx, binding.Value)
	}
	selfLambdaIDs := collectLetRecLambdaIDs(letrec.Bindings)

	// Extend environment with all bindings
	newEnv := ctx.env
	for name, typ := range bindingTypes {
		newEnv = newEnv.Extend(name, typ)
	}

	// Save and update environment
	oldEnv := ctx.env
	ctx.env = newEnv

	// Infer types of all values and collect constraints. Self-calls inside them
	// are absorbed by effect unions (#1958 F-A2) ONLY on the binding lambda spine,
	// never inside nested callback lambdas.
	selfTypes := make([]Type, 0, len(letrec.Bindings))
	for _, binding := range letrec.Bindings {
		selfTypes = append(selfTypes, bindingTypes[binding.Name])
	}
	popSelfTypes := ctx.pushSelfTypes(selfTypes, selfLambdaIDs)
	defer popSelfTypes()
	defer ctx.pushRigidGroup(letrec)() // #2273
	var allValueNodes []typedast.TypedNode
	var allValueTypes []Type
	for _, binding := range letrec.Bindings {
		valueNode, _, err := tc.inferCore(ctx, binding.Value)
		if err != nil {
			return nil, oldEnv, err
		}

		allValueNodes = append(allValueNodes, valueNode)
		allValueTypes = append(allValueTypes, getType(valueNode))

		// Unify with expected type
		ctx.addConstraint(TypeEq{
			Left:  bindingTypes[binding.Name],
			Right: getType(valueNode),
			Path:  []string{binding.Name},
		})
		// `letrec f: T = v` (and an annotated module-level let in a recursive
		// group) constrains the binding, as for a let (#2372).
		tc.constrainLetAnnotation(ctx, RecBindingAnnotKey(binding.Value.ID()), getType(valueNode),
			letAnnotationWhat("letrec", binding.Name, letrec.Span()))
	}

	// CRITICAL: Apply defaulting ONCE for the entire SCC after solving mutual block
	//
	// M-SCHEME-IMPORT-PRESERVE-ADT-HEAD (v0.22.0): apply the unification
	// substitution to every binding's valueType and typed node before
	// defaulting + generalization. See sibling fix in inferLet above and
	// the design doc m-scheme-import-preserve-adt-head.md for context.
	sub, unsolvedConstraints, err := ctx.solveConstraintsAt(letrec) // #2239: settles accesses at the declaration
	if err != nil {
		return nil, oldEnv, err
	}
	if len(sub) > 0 {
		tc.applyLetRecSubs(ctx, sub, allValueTypes, allValueNodes, oldEnv)
	}

	// Apply defaulting to the entire mutual block (once per SCC). Each binding's
	// defaulting also reaches its carried field accesses, as in inferLet (#2239).
	defaulting := make([]Substitution, len(letrec.Bindings))
	for i, binding := range letrec.Bindings {
		valueType := allValueTypes[i]
		valueNode := allValueNodes[i]

		// Apply defaulting at this generalization boundary
		defaultingSub, defaultedType, defaultedConstraints, err := tc.defaultAmbiguitiesKeeping(valueType, unsolvedConstraints, ctx.envOwnedVars(sub, oldEnv), tc.declResultOnlyVars(ctx, letrec, sub, unsolvedConstraints, allValueTypes...))
		if err != nil {
			return nil, oldEnv, fmt.Errorf("defaulting failed for letrec binding %s: %w", binding.Name, err)
		}

		defaulting[i] = defaultingSub
		if len(defaultingSub) > 0 {
			defaultedType, _, valueNode, _ = tc.ApplySubstEverywhere(
				defaultingSub, defaultedType, defaultedConstraints, valueNode, nil, binding.Name)

			// Update the stored values
			allValueTypes[i] = defaultedType
			allValueNodes[i] = valueNode
		}
	}

	// Now generalize each binding after defaulting
	typedBindings := make([]typedast.TypedRecBinding, len(letrec.Bindings))
	reSub, remainingConstraints := sub, unsolvedConstraints
	for i, binding := range letrec.Bindings {
		valueType := allValueTypes[i]
		valueNode := allValueNodes[i]
		if len(defaulting[i]) > 0 {
			reSub, remainingConstraints, err = ctx.SolveConstraints()
			if err != nil {
				return nil, oldEnv, err
			}
			if len(reSub) > 0 {
				valueType = ApplySubstitution(reSub, valueType)
				valueNode = tc.applySubstitutionToTyped(reSub, valueNode)
			}
		}

		nonGroundConstraints := []ClassConstraint{}
		for _, c := range remainingConstraints {
			if !constraintIsGround(c) {
				nonGroundConstraints = append(nonGroundConstraints, c)
			}
		}

		// M-EFFECT-PURE-ROW-OVERGENERALIZATION (#1091): close an unresolved effect
		// row against the DECLARED row before generalizing. This is the recursive
		// path, and recursion is exactly what leaves the row open: the self-call
		// shares the enclosing row variable without binding it, so a `pure` function
		// has nothing to close against and would otherwise export `! {...ρN}`.
		valueType = tc.prepareBindingEffectRows(ctx, letrec, binding.Value, valueType, reSub, oldEnv) // #1091, #1958, #2404, #2521

		// Generalize for recursion with the *outer* env (oldEnv) as currentEnv:
		// the bindings' own fresh vars live only in newEnv, so they remain
		// generalizable; enclosing lambda params (free in oldEnv) are withheld.
		scheme, err := tc.rigidScheme(ctx, binding.Value, tc.generalizeCarrying(ctx, defaulting[i], valueType, getEffectRow(valueNode), nonGroundConstraints, reSub, oldEnv, ctx.baseEnvFreeVars, ctx.baseEnv, tc.literalWithhold(ctx, letrec, nonGroundConstraints, valueType, composeSubstitutions(reSub, sub))), nonGroundConstraints, sub, defaulting[i], reSub) // #2239, #2273
		if err != nil {
			return nil, oldEnv, err
		}
		tc.recordLocalLambdaSchemeRows(ctx, letrec, binding.Value, scheme)
		tc.noteNumericDecl(ctx, letrec, binding.Name, scheme) // #2378
		typedBindings[i] = typedast.TypedRecBinding{
			Name:   binding.Name,
			Scheme: scheme,
			Value:  valueNode,
		}

		// Update environment with generalized type
		newEnv = newEnv.ExtendScheme(binding.Name, scheme)
	}

	// Update context environment for body
	ctx.env = newEnv

	// Infer body type
	bodyNode, finalEnv, err := tc.inferCore(ctx, letrec.Body)
	if err != nil {
		return nil, oldEnv, err
	}

	// Restore environment
	ctx.env = oldEnv

	// Combine effects from all bindings and body
	var allEffects []*Row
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
	}, finalEnv, nil
}

// generalizeWithConstraints creates a type scheme with explicit constraints,
// applying the Hindley-Milner generalization side-condition precisely.
//
// M-TYPE-LIST-SOUND round 3: a type variable must NOT be generalized if it is
// bound by an enclosing binder *inside the current declaration* (e.g. an
// enclosing lambda's parameter). Generalizing such a var is unsound. The bug it
// caused: a non-atomic argument such as the list literal `[b]` inside a wrapper
// `func f(b) { g([b]) }` is ANF-lifted to `let $tmp = [b] in g($tmp)`. `[b]` has
// element type α (the enclosing param `b`'s type). Generalizing `$tmp : [α]` to
// `∀α. [α]` and re-instantiating it at the use site mints a FRESH element var,
// severing the link back to `b` — so `b` itself never gets constrained and `f`
// over-generalizes to `∀α. α -> string`, dropping the `[string]` element
// obligation of join/concat/++/needStr-style callees.
//
// The vars to withhold are exactly freeVars(currentEnv) \ baseEnvFreeVars,
// where baseEnvFreeVars is the snapshot of the *declaration's* base env taken
// in InferWithConstraints. The subtraction is essential: AILANG's shared module
// env carries spurious "free" rigid type-parameter names (a, b, k, v, …) leaked
// from other bindings' schemes; those must STILL be generalizable by the binding
// that owns them (otherwise `map`'s own `a` fails to generalize and downstream
// uses hit occurs-check cycles). For a top-level decl currentEnv == baseEnv, so
// nothing is withheld and full generalization is preserved. baseEnvFreeVars==nil
// disables the restriction entirely (legacy generalize-everything behavior).
//
// baseEnv (may be nil) adds a second, name-independent withhold: every var free
// in a binding pushed above baseEnv by this declaration. Without it a parameter
// typed with the declaration's own `a` was generalized whenever a leaked `a`
// also sat in the base env, re-opening exactly the ANF `[b]` hole above.
func (tc *CoreTypeChecker) generalizeWithConstraints(typ Type, effects *Row, constraints []ClassConstraint, sub Substitution, currentEnv *TypeEnv, baseEnvFreeVars map[string]bool, baseEnv *TypeEnv, literalWithhold map[string]bool) *Scheme {
	// Find free type variables in the type being generalized, in first-appearance
	// order. M-V1-TYVAR-HYGIENE (#2157): this walk descends into open records and
	// record rows, and its order is deterministic (the old map range fed
	// Instantiate a different order every run, #2076). The environment side below
	// is built from the same traversal (free_vars.go).
	typeFreeVars, typeFreeRecordRows := generalizableVars(typ)
	typeFreeEffectRows := freeEffectRowVarsInType(typ)
	if len(typeFreeVars) == 0 && len(typeFreeRecordRows) == 0 && len(typeFreeEffectRows) == 0 {
		// Nothing to generalize: skip environment free-var scans and substitution (#2361).
		return &Scheme{TypeVars: []string{}, RowVars: []string{}, Constraints: schemeConstraintsFor(constraints, nil), Type: typ}
	}

	// Compute the vars introduced by binders inside this declaration:
	// free in the current env but NOT in the declaration's base env.
	withhold := withholdTypeVars(currentEnv, baseEnv, baseEnvFreeVars)

	// M-EFFECT-ROW-SHOW-INTERP (#386) Section B: generalize every free EffectRow
	// variable of the WHOLE type (outer + nested callback effect rows, rows
	// nested in collections/tuples/records/ADTs) that is NOT free in the
	// environment. This mirrors the type-variable HM side condition above:
	// enclosing-binder-owned rows must not be generalized. Without this, a
	// mapE-shaped scheme left its callback/outer row var `e` unquantified, so
	// Scheme.InstantiateWithConstraints could not freshen it and separate
	// imported uses shared one row identity — the second half of #386.
	var envFreeRowVars map[string]bool
	if currentEnv != nil {
		envFreeRowVars = currentEnv.effectRowsAbove(baseEnv)
	}
	// Record rows owned by an enclosing binder (the tail of a `{name: a, ...}`
	// parameter) are withheld like type variables (PR #2209 review).
	recordRowWithhold := currentEnv.recordRowsToWithhold(baseEnv)

	// The side condition is "not free in the SUBSTITUTED environment". The
	// environment still holds a lambda parameter as its unsolved variable α
	// while sub already says α ↦ {name: β | r}; β and r belong to the parameter
	// just as much as α does. Without this, `\p. let g = \u. {name: p.name} in …`
	// generalised β and let g's result be used at two field types (PR #2209
	// review; the closed-record form predates that PR).
	ownedUnderSub := varsUnderSubstitution(sub, withhold, envFreeRowVars, recordRowWithhold)
	if len(withhold) > 0 && len(sub) < 15 {
		fmt.Printf("DEBUG GEN: typ=%v free=%v withhold=%v ownedUnderSub=%v sub=%v litWithhold=%v\n", typ, typeFreeVars, withhold, ownedUnderSub, sub, literalWithhold)
	}

	generalizedTypeVars := []string{}
	for _, v := range typeFreeVars {
		if literalWithhold[v] {
			// Constrained by an integer literal (see literalWithhold) —
			// stays monomorphic so its use sites decide the literal's type.
			continue
		}
		if withhold[v] || ownedUnderSub[v] {
			// Bound by an enclosing binder in this decl — not generalizable.
			continue
		}
		generalizedTypeVars = append(generalizedTypeVars, v)
	}

	generalizedRowVars := []string{}
	for v := range typeFreeEffectRows {
		if envFreeRowVars[v] || ownedUnderSub[v] {
			// Free in the environment (owned by an enclosing binder) — withhold.
			continue
		}
		generalizedRowVars = append(generalizedRowVars, v)
	}
	// M-V1-TYVAR-HYGIENE (#2157): record rows (field-access shims, `{f: t | r}`
	// annotations) are generalised by the same side condition. Unquantified, one
	// declaration's row was shared by every use of its scheme, and across a module
	// boundary it met the importer's variables of the same name.
	for _, v := range typeFreeRecordRows {
		if withhold[v] || envFreeRowVars[v] || recordRowWithhold[v] || ownedUnderSub[v] {
			continue
		}
		generalizedRowVars = append(generalizedRowVars, v)
	}
	sort.Strings(generalizedRowVars) // deterministic order

	return &Scheme{
		TypeVars:    generalizedTypeVars,
		RowVars:     generalizedRowVars,
		Constraints: schemeConstraintsFor(constraints, generalizedTypeVars),
		Type:        typ,
	}
}

// inferApp infers type of function application
func (tc *CoreTypeChecker) inferApp(ctx *InferenceContext, app *core.App) (*typedast.TypedApp, *TypeEnv, error) {
	// M-EFFECT-ROW-SHOW-INTERP (#386) Section A: checkpoint the constraint set
	// BEFORE inferring the callee and arguments, so the checkpoint covers the
	// WHOLE application subtree. After adding this application's
	// funcType ~ expectedFuncType equality we solve the equality constraints in
	// this suffix LOCALLY and substitute the operand effect rows before combining
	// them — this prevents combineEffects from prematurely closing an
	// as-yet-unresolved open effect row to {}.
	constraintCheckpoint := len(ctx.constraints)

	// Snapshot the type/row variables owned by the ENCLOSING scope (environment)
	// before inferring this application. The application-local solver must not
	// bind these: a recursive self-call shares the enclosing function's effect-row
	// variable, and binding it here leaks a premature/partial resolution into the
	// enclosing inference ("same row variable with different extensions"). The
	// local solve is restricted to variables fresh to this application subtree.
	outerVars := ctx.env.ownedVars().all() // memoised per frame; read-only

	// Infer function type
	funcNode, _, err := tc.inferCore(ctx, app.Func)
	if err != nil {
		return nil, ctx.env, err
	}

	latentMask := tc.preApplicationMask(ctx, app.Func, getType(funcNode))

	// Infer argument types
	var argNodes []typedast.TypedNode
	var argTypes []Type
	var argEffects []*Row

	for _, arg := range app.Args {
		argNode, _, err := tc.inferCore(ctx, arg)
		if err != nil {
			return nil, ctx.env, err
		}
		argNodes = append(argNodes, argNode)
		argTypes = append(argTypes, getType(argNode))
		argEffects = append(argEffects, getEffectRow(argNode))
	}

	// Create result type variable and fresh effect row for the function's effects
	resultType := ctx.freshTypeVar()
	effectRow := ctx.applicationEffectRow(tc.effectAliasHead(getType(funcNode)))

	// Unify function type with expected type
	// The effectRow variable will be unified with the function's actual effect row
	expectedFuncType := &TFunc2{
		ImplicitEffectContract: true,
		Params:                 argTypes,
		EffectRow:              effectRow,
		Return:                 resultType,
	}

	ctx.addConstraint(TypeEq{
		Left:   getType(funcNode),
		Right:  expectedFuncType,
		Path:   applicationDiagnosticPath(app),
		callee: applicationCallee(app),
	})

	// M-EFFECT-ROW-SHOW-INTERP (#386) Section A: solve the equality constraints
	// this application subtree added, LOCALLY, before combining effect rows.
	// Reuses the same Unifier/RowUnifier as SolveConstraints; adds no new
	// constraint kind and no join representation, so RowUnifier.UnifyRows only
	// ever observes ordinary *Row values.
	localSub, err := ctx.solveLocalEqualities(constraintCheckpoint)
	if err != nil {
		return nil, ctx.env, err
	}

	callRow := applicationCallRow(tc.effectAliasHead(getType(funcNode)), effectRow)

	// Drop any binding of an enclosing-scope variable: those are owned by an outer
	// binder (e.g. the recursive function's own effect row) and must be resolved
	// by the enclosing SolveConstraints, not fixed here. Keeping only
	// application-fresh bindings makes the local solve a pure, side-effect-free
	// refinement of THIS application's effect operands.
	for v := range localSub {
		if outerVars[v] {
			delete(localSub, v)
		}
	}

	// Apply the accumulated substitution to the operands that determine THIS
	// application's effect — every argEffect and the callee effect row — so the
	// combined row reflects resolved effects (for known callees this makes
	// `show`'s row closed {} and `println`'s row closed {IO}, union {IO}).
	//
	// REPLACE-NOT-DELETE realised by NON-DELETION: the original equality
	// constraints that back these bindings are LEFT IN PLACE in ctx.constraints
	// (we neither delete nor rewrite them). The enclosing/let-boundary
	// SolveConstraints therefore replays them from its fresh substitution and
	// re-derives the identical facts, propagating the unification to OUTER AST
	// nodes and the type environment. This is strictly stronger than replacing
	// with flattened `a ~ T` forms (nothing is dropped) and, crucially, does NOT
	// prematurely bind type/row variables that generalization, defaulting, or a
	// recursive self-call's shared effect row depend on — rewriting the constraint
	// suffix or substituting the shared funcNode/resultType regressed the
	// M-TYPE-LIST-SOUND fixtures and recursive multi-effect stdlib functions
	// (std/sem) with "same row variable with different extensions".
	if len(localSub) > 0 {
		for i := range argNodes {
			argEffects[i] = closeIfResolved(argEffects[i], applySubToEffectRow(localSub, argEffects[i]))
		}
		// NOTE: the callee effectRow is intentionally NOT eagerly substituted here.
		// The #386 defect is that a nested pure ARGUMENT application (e.g. `show(x)`
		// inside `println(show(x))`) had its open row dropped to closed {} before
		// its constraint resolved; resolving the ARG effects (above) is what the fix
		// needs. Eagerly closing the CALLEE row additionally regressed recursive
		// multi-arm effectful stdlib functions (their self-call effect row is closed
		// to {SharedMem} in one arm and conflicts with a sibling arm), so the callee
		// row is left for the whole-program SolveConstraints as before.
	}

	// CRITICAL FIX: Application effects come from:
	// 1. Argument evaluation effects (argEffects)
	// 2. The function's effect row (effectRow, after unification with function type)
	// DO NOT include getEffectRow(funcNode) - function values themselves are pure!
	// The effectRow variable has been resolved by the local solver above.
	// #1826: a concrete-contract callee costs its published callRow (compatibility
	// tail closed); the unified effectRow would leak ε_annot into enclosing rows.
	calleeRow := effectRow
	if fn, ok := tc.effectAliasHead(getType(funcNode)).(*TFunc2); ok && fn.ConcreteEffectContract {
		calleeRow = callRow
	}
	appEffects := append(argEffects, calleeRow)

	// M-EFFECT-ROW-SHOW-INTERP (#386) distinct-tail invariant (AC5/AC6): after
	// the application-local solve, the effect-determining operands must reduce to
	// closed rows or ONE shared tail. Two distinct unresolved tails here mean a
	// determining equality was not solved before publishing — fail loudly rather
	// than let combineEffects silently pick one or invent an implicit join.
	assertSingleTailAfterAppSolve(appEffects, app)

	appEffectRow := ctx.unionEffectList(appEffects)

	tc.publishApplicationWithCallee(app.ID(), latentMask, callRow, ctx, argNodes)
	return &typedast.TypedApp{
		TypedExpr: typedast.TypedExpr{
			NodeID:    app.ID(),
			Span:      app.Span(),
			Type:      resultType,
			EffectRow: appEffectRow,
			Core:      app,
		},
		Func: funcNode,
		Args: argNodes,
	}, ctx.env, nil
}

// inferIf infers type of conditional
func (tc *CoreTypeChecker) inferIf(ctx *InferenceContext, ifExpr *core.If) (*typedast.TypedIf, *TypeEnv, error) {
	// Infer condition type
	condNode, _, err := tc.inferCore(ctx, ifExpr.Cond)
	if err != nil {
		return nil, ctx.env, err
	}

	// Condition must be bool
	condPath := "if condition at " + ifExpr.Span().String()
	if ifExpr.TestCheck {
		condPath = "non-final expression in test body at " + ifExpr.Span().String()
	}
	ctx.addConstraint(TypeEq{
		Left:  getType(condNode),
		Right: TBool,
		Path:  []string{condPath},
	})

	// Infer branch types
	thenNode, _, err := tc.inferCore(ctx, ifExpr.Then)
	if err != nil {
		return nil, ctx.env, err
	}

	elseNode, _, err := tc.inferCore(ctx, ifExpr.Else)
	if err != nil {
		return nil, ctx.env, err
	}

	// Branches must have same type
	ctx.addConstraint(TypeEq{
		Left:  getType(thenNode),
		Right: getType(elseNode),
		Path:  []string{"if branches at " + ifExpr.Span().String()},
	})

	// Combine effects from all parts
	effects := ctx.unionEffectList([]*Row{
		getEffectRow(condNode),
		getEffectRow(thenNode),
		getEffectRow(elseNode),
	})

	return &typedast.TypedIf{
		TypedExpr: typedast.TypedExpr{
			NodeID:    ifExpr.ID(),
			Span:      ifExpr.Span(),
			Type:      getType(thenNode),
			EffectRow: effects,
			Core:      ifExpr,
		},
		Cond: condNode,
		Then: thenNode,
		Else: elseNode,
	}, ctx.env, nil
}

// Helper functions

// findCapturedVars finds variables captured by a lambda
func (tc *CoreTypeChecker) findCapturedVars(lam *core.Lambda, outerEnv *TypeEnv) []string {
	// This is simplified - full implementation would traverse body
	// and check which variables are from outer scope
	var captured []string
	// TODO: Implement proper free variable analysis
	return captured
}

// isLinearCapability checks if a variable is a linear capability
func (tc *CoreTypeChecker) isLinearCapability(name string) bool {
	// Check if name is a known capability like FS, Net, etc
	capabilities := []string{"FS", "Net", "IO", "Async"}
	for _, cap := range capabilities {
		if name == cap {
			return true
		}
	}
	return false
}
