package types

import (
	"fmt"
	"sort"

	"github.com/sunholo-data/ailang/internal/ast"
)

// Helper functions for type inference

func getParamNames(params []*ast.Param) []string {
	names := make([]string, len(params))
	for i, param := range params {
		names[i] = param.Name
	}
	return names
}

// hasLinearCapabilities checks if a type contains linear capabilities
func hasLinearCapabilities(typ interface{}) bool {
	switch t := typ.(type) {
	case *TFunc2:
		// Check if function effects contain linear capabilities
		return hasLinearEffects(t.EffectRow)
	case *Scheme:
		// Check the underlying type
		if funcType, ok := t.Type.(*TFunc2); ok {
			return hasLinearEffects(funcType.EffectRow)
		}
	}
	return false
}

// hasLinearEffects checks if an effect row contains linear capabilities
func hasLinearEffects(effectRow *Row) bool {
	if effectRow == nil {
		return false
	}

	// Check for known linear capabilities in effect labels
	// In a real implementation, this would be configurable
	linearCapabilities := []string{"FS", "Net", "Time", "Rand", "Console"}

	for _, capName := range linearCapabilities {
		if _, exists := effectRow.Labels[capName]; exists {
			return true
		}
	}

	return false
}

// getLinearCapabilities returns the names of linear capabilities in a type
func getLinearCapabilities(typ interface{}) []string {
	var capabilities []string

	switch t := typ.(type) {
	case *TFunc2:
		capabilities = append(capabilities, getLinearEffectNames(t.EffectRow)...)
	case *Scheme:
		if funcType, ok := t.Type.(*TFunc2); ok {
			capabilities = append(capabilities, getLinearEffectNames(funcType.EffectRow)...)
		}
	}

	return capabilities
}

// getLinearEffectNames extracts linear capability names from an effect row
func getLinearEffectNames(effectRow *Row) []string {
	if effectRow == nil {
		return nil
	}

	var linearCaps []string
	linearCapabilities := []string{"FS", "Net", "Time", "Rand", "Console"}

	for _, capName := range linearCapabilities {
		if _, exists := effectRow.Labels[capName]; exists {
			linearCaps = append(linearCaps, capName)
		}
	}

	return linearCaps
}

// ============================================================================
// Free variable analysis
// ============================================================================

// isValue checks if an expression is a syntactic value (for value restriction)
func isValue(expr ast.Expr) bool {
	switch e := expr.(type) {
	case *ast.Lambda:
		return true
	case *ast.Literal:
		return true
	case *ast.List:
		// List is a value if all elements are values
		for _, elem := range e.Elements {
			if !isValue(elem) {
				return false
			}
		}
		return true
	case *ast.Tuple:
		// Tuple is a value if all elements are values
		for _, elem := range e.Elements {
			if !isValue(elem) {
				return false
			}
		}
		return true
	case *ast.Record:
		// Record is a value if all fields are values
		for _, field := range e.Fields {
			if !isValue(field.Value) {
				return false
			}
		}
		return true
	default:
		return false
	}
}

// generalize creates a type scheme by generalizing free variables
func (ctx *InferenceContext) generalize(typ Type, effects *Row) *Scheme {
	// Find free type variables in type but not in environment
	typeFreeVars := freeTypeVars(typ)
	envFreeVars := ctx.env.ownedVars().types // read-only

	generalizedTypeVars := []string{}
	for v := range typeFreeVars {
		if !envFreeVars[v] {
			generalizedTypeVars = append(generalizedTypeVars, v)
		}
	}

	// Find free row variables in effects but not in environment
	effectFreeVars := freeRowVars(effects)
	envFreeRowVars := ctx.env.ownedVars().rows // read-only

	generalizedRowVars := []string{}
	for v := range effectFreeVars {
		if !envFreeRowVars[v] {
			generalizedRowVars = append(generalizedRowVars, v)
		}
	}

	// Collect the class constraints on generalized variables (see schemeConstraintsFor)
	var classConstraints []ClassConstraint
	for _, c := range ctx.constraints {
		if cc, ok := c.(ClassConstraint); ok {
			classConstraints = append(classConstraints, cc)
		}
	}

	return &Scheme{
		TypeVars:    generalizedTypeVars,
		RowVars:     generalizedRowVars,
		Constraints: schemeConstraintsFor(classConstraints, generalizedTypeVars),
		Type:        typ,
	}
}

// solveLocalEqualities solves ONLY the TypeEq/RowEq constraints in the suffix
// ctx.constraints[from:], starting from a fresh substitution, using the SAME
// Unifier/RowUnifier as SolveConstraints. It returns the accumulated
// substitution WITHOUT mutating ctx.constraints.
//
// M-EFFECT-ROW-SHOW-INTERP (#386) Section A: inferApp uses this to resolve the
// equality constraints an application subtree just added (notably the callee's
// funcType ~ expectedFuncType equality that binds the callee's effect row)
// BEFORE combining effect rows. This makes `show` resolve to closed {} and
// `println` to closed {IO} so their union is {IO}, instead of combineEffects
// prematurely dropping an unresolved open-row tail to closed {}.
//
// Class constraints are NOT solved here (they are handled at the normal
// generalization boundary); only equality constraints are processed so that no
// join representation is ever created and RowUnifier.UnifyRows only sees
// ordinary *Row values.
func (ctx *InferenceContext) solveLocalEqualities(from int) (Substitution, error) {
	if from < 0 {
		from = 0
	}
	return ctx.solveEqualitiesInto(make(Substitution), ctx.constraints[from:])
}

// solveEqualitiesInto folds the equality constraints of cs, in order, into sub.
// Folding a suffix into the result of its prefix equals folding the whole, so
// callers may extend a cached solve incrementally (#1958 unionEffects).
func (ctx *InferenceContext) solveEqualitiesInto(sub Substitution, cs []TypeConstraint) (Substitution, error) {
	sub, _, err := ctx.solveEqualitiesPending(sub, cs)
	return sub, err
}

// solveEqualitiesPending is solveEqualitiesInto that also folds every field
// access (field_access_deferred.go) whose receiver the equalities decide, and
// returns the accesses still undecided.
func (ctx *InferenceContext) solveEqualitiesPending(sub Substitution, cs []TypeConstraint) (Substitution, []*fieldAccess, error) {
	var pending []*fieldAccess
	for _, c := range cs {
		switch constraint := c.(type) {
		case TypeEq:
			var err error
			sub, err = ctx.unifier.Unify(
				ApplySubstitution(sub, constraint.Left),
				ApplySubstitution(sub, constraint.Right),
				sub,
			)
			if err != nil {
				return nil, nil, ctx.unifyFailure(constraint, sub, err)
			}
		case RowEq:
			var err error
			sub, err = ctx.unifier.rowUnifier.UnifyRows(
				constraint.Left,
				constraint.Right,
				sub,
			)
			if err != nil {
				return nil, nil, fmt.Errorf("row unification failed at %v: %w", constraint.Path, err)
			}
		case *fieldAccess:
			next, decided, err := ctx.solveFieldAccess(constraint, sub)
			if err != nil {
				return nil, nil, err
			}
			if !decided {
				pending = append(pending, constraint)
				continue
			}
			sub = next
		}
	}
	// A later equality may have decided a receiver an earlier access met unknown.
	return ctx.retryFieldAccesses(sub, pending)
}

func cloneSubstitution(src Substitution) Substitution {
	dst := make(Substitution, len(src))
	for k, v := range src {
		dst[k] = v
	}
	return dst
}

// SolveConstraints solves all collected constraints incrementally.
// Because ctx.constraints is append-only, equalities and decided deferred
// constraints in ctx.constraints[:ctx.solvedIdx] are already folded into
// ctx.solvedSub; each call only unifies ctx.constraints[ctx.solvedIdx:] and
// retries undecided deferred constraints.
func (ctx *InferenceContext) SolveConstraints() (Substitution, []ClassConstraint, error) {
	return ctx.solveConstraints(false)
}

// solveActiveConstraints is SolveConstraints that returns only class
// constraints still containing a type or row variable (hasConstraintVar).
// Used at inner let boundaries where variable-free ground constraints cannot
// participate in defaulting or generalization and would otherwise be scanned
// O(L * C) = O(L^2) times across deep ANF let chains (#2903).
func (ctx *InferenceContext) solveActiveConstraints() (Substitution, []ClassConstraint, error) {
	return ctx.solveConstraints(true)
}

func (ctx *InferenceContext) solveConstraints(activeOnly bool) (Substitution, []ClassConstraint, error) {
	resetIncrementalClassAndChains := func() {
		ctx.solvedClassAll = ctx.solvedClassAll[:0]
		ctx.solvedActivePos = ctx.solvedActivePos[:0]
		ctx.varChainKeys = ctx.varChainKeys[:0]
		if ctx.varChainSeen != nil {
			clear(ctx.varChainSeen)
		}
		ctx.lastTVarWrites = 0
		if ctx.unifier != nil {
			ctx.unifier.trackVarChains = true
			ctx.unifier.pendingVarChainKeys = ctx.unifier.pendingVarChainKeys[:0]
		}
	}

	// Reset cache if uninitialized, truncated externally, or on the final
	// declaration settle pass (settleFieldAccesses) so in-place TRecord.TypeName
	// propagation from return/param annotations reaches earlier branch records.
	if ctx.solvedSub == nil || ctx.solvedIdx > len(ctx.constraints) || ctx.settleFieldAccesses {
		ctx.solvedSub = make(Substitution)
		ctx.solvedIdx = 0
		ctx.solvedPending = nil
		ctx.classIndices = ctx.classIndices[:0]
		ctx.classScanIdx = 0
		resetIncrementalClassAndChains()
	}

	var sub Substitution
	subAdvanced := false
	needWork := ctx.solvedIdx < len(ctx.constraints) || (ctx.settleFieldAccesses && len(ctx.solvedPending) > 0)
	if !needWork {
		sub = ctx.solvedSub
		ctx.pendingAccesses = ctx.solvedPending
	} else {
		// Extend solvedSub in place on the happy path to avoid O(N^2) map cloning
		// on deep let chains (#2361). Any error or fresh row-variable mint resets
		// the cache so a subsequent retry never observes partially mutated state.
		sub = ctx.solvedSub
		if ctx.unifier != nil {
			ctx.unifier.trackVarChains = true
		}

		// Track whether RowUnifier mints any fresh ρu variables during this
		// solve. Fresh ρu names can escape into generalized let-binding types;
		// only caching prefixes that minted zero ρu variables preserves exact
		// row-variable identity semantics for higher-order callback rows
		// (#2314, #2324).
		beforeRowFresh := 0
		if ctx.unifier != nil && ctx.unifier.rowUnifier != nil {
			beforeRowFresh = ctx.unifier.rowUnifier.freshCounter
		}
		beforeSubLen := len(sub)

		resetCache := func() {
			ctx.solvedSub = nil
			ctx.solvedIdx = 0
			ctx.solvedPending = nil
			ctx.classIndices = ctx.classIndices[:0]
			ctx.classScanIdx = 0
			resetIncrementalClassAndChains()
		}

		// Phase 1: Solve only the newly appended equality constraints and field
		// accesses since the last successful solve.
		var newPending []*fieldAccess
		var err error
		if ctx.solvedIdx < len(ctx.constraints) {
			sub, newPending, err = ctx.solveEqualitiesPending(sub, ctx.constraints[ctx.solvedIdx:])
			if err != nil {
				resetCache()
				return nil, nil, err
			}
		}

		// Combine previously undecided field accesses with newly added ones.
		var pending []*fieldAccess
		if len(ctx.solvedPending) > 0 || len(newPending) > 0 {
			pending = make([]*fieldAccess, 0, len(ctx.solvedPending)+len(newPending))
			pending = append(pending, ctx.solvedPending...)
			pending = append(pending, newPending...)
			if len(ctx.solvedPending) > 0 && ctx.solvedIdx < len(ctx.constraints) {
				sub, pending, err = ctx.retryFieldAccesses(sub, pending)
				if err != nil {
					resetCache()
					return nil, nil, err
				}
			}
		}

		// Phase 1b (M-V1-NOMINAL-TYPE-IDENTITY, #2239): resolve the deferred
		// constructor choices and field accesses the equalities now decide
		// (ambiguous_ctor.go, field_access_deferred.go).
		sub, err = ctx.solveDeferred(sub, pending)
		if err != nil {
			resetCache()
			return nil, nil, err
		}

		// Path-compress TVar/TVar2 chains incrementally using tracked var-to-var
		// keys (#2903) so each let step visits O(active chains) instead of O(|sub|).
		if ctx.unifier != nil && ctx.unifier.trackVarChains {
			if len(ctx.unifier.pendingVarChainKeys) > 0 {
				if ctx.varChainSeen == nil {
					ctx.varChainSeen = make(map[string]bool, len(ctx.unifier.pendingVarChainKeys))
				}
				for _, k := range ctx.unifier.pendingVarChainKeys {
					if !ctx.varChainSeen[k] {
						if _, ok := sub[k]; ok {
							ctx.varChainSeen[k] = true
							ctx.varChainKeys = append(ctx.varChainKeys, k)
						}
					}
				}
				ctx.unifier.pendingVarChainKeys = ctx.unifier.pendingVarChainKeys[:0]
			}
			if ctx.unifier.tvarWrites != ctx.lastTVarWrites {
				ctx.varChainKeys = compressVarChainsTracked(sub, ctx.varChainKeys, ctx.varChainSeen)
				ctx.lastTVarWrites = ctx.unifier.tvarWrites
				subAdvanced = true
			}
		} else {
			compressVarChains(sub)
			subAdvanced = true
		}
		if len(sub) != beforeSubLen {
			subAdvanced = true
		}

		afterRowFresh := 0
		if ctx.unifier != nil && ctx.unifier.rowUnifier != nil {
			afterRowFresh = ctx.unifier.rowUnifier.freshCounter
		}

		// Cache the post-solveDeferred state when no fresh ρu row variables
		// were minted. Any derived TypeEqs appended to ctx.constraints by
		// resolveCtorChoices were already unified into sub, so advancing
		// solvedIdx to len(ctx.constraints) skips re-unifying them.
		if afterRowFresh == beforeRowFresh {
			ctx.solvedSub = sub
			ctx.solvedIdx = len(ctx.constraints)
			ctx.solvedPending = ctx.pendingAccesses
		} else {
			resetCache()
		}
	}

	// Merge disjoint child-context substitutions (from split annotated LetRecs)
	// into a copy so solvedSub is never mutated.
	if len(ctx.extraSub) > 0 {
		merged := cloneSubstitution(sub)
		for k, v := range ctx.extraSub {
			if _, exists := merged[k]; !exists {
				merged[k] = v
			}
		}
		sub = merged
	}

	// Phase 2: Apply final substitution to class constraints.
	// Fast incremental path when solvedSub is cached and no extraSub overlay is active (#2903):
	// already-ground constraints in solvedClassAll never need re-substitution.
	if ctx.solvedSub != nil && len(ctx.extraSub) == 0 {
		if subAdvanced && len(ctx.solvedActivePos) > 0 {
			keptPos := ctx.solvedActivePos[:0]
			for _, pos := range ctx.solvedActivePos {
				c := ctx.solvedClassAll[pos]
				c.Type = ApplySubstitution(sub, c.Type)
				ctx.solvedClassAll[pos] = c
				if hasConstraintVar(c.Type) {
					keptPos = append(keptPos, pos)
				}
			}
			ctx.solvedActivePos = keptPos
		}
		for i := ctx.classScanIdx; i < len(ctx.constraints); i++ {
			if c, ok := ctx.constraints[i].(ClassConstraint); ok {
				ctx.classIndices = append(ctx.classIndices, i)
				if hasConstraintVar(c.Type) {
					c.Type = ApplySubstitution(sub, c.Type)
				}
				pos := len(ctx.solvedClassAll)
				ctx.solvedClassAll = append(ctx.solvedClassAll, c)
				if hasConstraintVar(c.Type) {
					ctx.solvedActivePos = append(ctx.solvedActivePos, pos)
				}
			}
		}
		ctx.classScanIdx = len(ctx.constraints)

		unsolvedClass := ctx.unsolvedClassBuf[:0]
		if activeOnly {
			for _, pos := range ctx.solvedActivePos {
				unsolvedClass = append(unsolvedClass, ctx.solvedClassAll[pos])
			}
		} else {
			unsolvedClass = append(unsolvedClass, ctx.solvedClassAll...)
		}
		ctx.unsolvedClassBuf = unsolvedClass
		return sub, unsolvedClass, nil
	}

	// Fallback path when incremental cache was reset by fresh ρu row vars or extraSub.
	for i := ctx.classScanIdx; i < len(ctx.constraints); i++ {
		if _, ok := ctx.constraints[i].(ClassConstraint); ok {
			ctx.classIndices = append(ctx.classIndices, i)
		}
	}
	ctx.classScanIdx = len(ctx.constraints)
	unsolvedClass := ctx.unsolvedClassBuf[:0]
	for _, idx := range ctx.classIndices {
		constraint := ctx.constraints[idx].(ClassConstraint)
		if hasConstraintVar(constraint.Type) {
			constraint.Type = ApplySubstitution(sub, constraint.Type)
		}
		if activeOnly && !hasConstraintVar(constraint.Type) {
			continue
		}
		unsolvedClass = append(unsolvedClass, constraint)
	}
	ctx.unsolvedClassBuf = unsolvedClass

	return sub, unsolvedClass, nil
}

// FreeEffectRowVarNames returns the sorted set of free EffectRow-kinded
// row-variable names in a complete type. Exported for the interface builder,
// which recomputes a scheme's quantified row vars after restoring source-level
// effect rows from the AST. M-EFFECT-ROW-SHOW-INTERP (#386).
func FreeEffectRowVarNames(t Type) []string {
	free := freeEffectRowVarsInType(t)
	names := make([]string, 0, len(free))
	for v := range free {
		names = append(names, v)
	}
	sort.Strings(names)
	return names
}

// checkLinearCapture analyzes lambda for linear value capture violations
func (ctx *InferenceContext) checkLinearCapture(lambda *ast.Lambda, _ []Type) error {
	// Find all free variables in the lambda body
	freeVars := findFreeVariables(lambda.Body, getParamNames(lambda.Params))

	// Check if any captured variables have linear capabilities
	for varName := range freeVars {
		varType, err := ctx.env.Lookup(varName)
		if err != nil {
			continue // Variable not in scope, will be caught by type inference
		}

		// Check if the variable type contains linear capabilities
		if hasLinearCapabilities(varType) {
			// Get the linear capability names for error reporting
			linearCaps := getLinearCapabilities(varType)
			for _, capName := range linearCaps {
				return fmt.Errorf("lambda captures linear value %s; pass it as a parameter instead", capName)
			}
		}
	}

	return nil
}

// findFreeVariables finds free variables in an expression, excluding bound parameters
func findFreeVariables(expr ast.Expr, boundParams []string) map[string]bool {
	freeVars := make(map[string]bool)
	boundSet := make(map[string]bool)
	for _, param := range boundParams {
		boundSet[param] = true
	}
	findFreeVarsHelper(expr, freeVars, boundSet)
	return freeVars
}

// findFreeVarsHelper recursively finds free variables
func findFreeVarsHelper(expr ast.Expr, freeVars map[string]bool, bound map[string]bool) {
	if expr == nil {
		return
	}

	switch e := expr.(type) {
	case *ast.Identifier:
		if !bound[e.Name] {
			freeVars[e.Name] = true
		}
	case *ast.Lambda:
		newBound := make(map[string]bool)
		for k, v := range bound {
			newBound[k] = v
		}
		for _, param := range e.Params {
			newBound[param.Name] = true
		}
		findFreeVarsHelper(e.Body, freeVars, newBound)
	case *ast.Let:
		findFreeVarsHelper(e.Value, freeVars, bound)
		newBound := make(map[string]bool)
		for k, v := range bound {
			newBound[k] = v
		}
		newBound[e.Name] = true
		findFreeVarsHelper(e.Body, freeVars, newBound)
	case *ast.BinaryOp:
		findFreeVarsHelper(e.Left, freeVars, bound)
		findFreeVarsHelper(e.Right, freeVars, bound)
	case *ast.UnaryOp:
		findFreeVarsHelper(e.Expr, freeVars, bound)
	case *ast.FuncCall:
		findFreeVarsHelper(e.Func, freeVars, bound)
		for _, arg := range e.Args {
			findFreeVarsHelper(arg, freeVars, bound)
		}
	case *ast.If:
		findFreeVarsHelper(e.Condition, freeVars, bound)
		findFreeVarsHelper(e.Then, freeVars, bound)
		if e.Else != nil {
			findFreeVarsHelper(e.Else, freeVars, bound)
		}
	case *ast.List:
		for _, elem := range e.Elements {
			findFreeVarsHelper(elem, freeVars, bound)
		}
	case *ast.Record:
		for _, field := range e.Fields {
			findFreeVarsHelper(field.Value, freeVars, bound)
		}
	case *ast.RecordAccess:
		findFreeVarsHelper(e.Record, freeVars, bound)
	case *ast.Literal: // no-op
	default: // conservatively assume no free variables
	}
}

// getMapKeys returns the keys of a map for debugging
func getMapKeys(m map[uint64][]Type) []uint64 {
	keys := make([]uint64, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	return keys
}
