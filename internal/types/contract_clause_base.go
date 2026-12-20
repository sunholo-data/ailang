package types

import "github.com/sunholo-data/ailang/internal/core"

// #2297: a contract clause is checked as the body of a `pure func` would be,
// so its parameters must be ITS binders, as a lambda's parameters are its
// body's: bound in a frame above the inference's base environment. Bound in
// the base (as InferPredicate alone does), they own nothing — an application
// of an unannotated callback parameter publishes no implicit ownership (the
// effect check then tripped its ApplicationEffects invariant), and a callback
// parameter's explicit `! {e}` row was taken for a return-only row and closed
// to empty (defaultReturnOnlyRow), so `requires { g(x) > 0 }` required no
// effect at all.

// clauseBase is the base environment of one clause's inference.
type clauseBase struct {
	root core.CoreExpr
	env  *TypeEnv
}

// baseFor is the base environment of an inference started on expr in env:
// env itself, or below a clause's parameters (InferClause).
func (tc *CoreTypeChecker) baseFor(expr core.CoreExpr, env *TypeEnv) *TypeEnv {
	if tc.clauseBase.root != nil && tc.clauseBase.root == expr && tc.clauseBase.env != nil {
		return tc.clauseBase.env
	}
	return env
}

// inClause reports an inference inside InferClause: the clause-only effect
// row rules (writtenRowsAbove, ApplicationEffects.inClause) apply.
func (tc *CoreTypeChecker) inClause() bool { return tc.clauseBase.root != nil }

// InferClause is InferPredicateRigid for a contract clause whose env binds
// the function's parameters (and `result`) above base, the module
// environment: the parameters' type and effect row variables belong to the
// clause, as a lambda's belong to its body.
func (tc *CoreTypeChecker) InferClause(expr core.CoreExpr, env, base *TypeEnv, sig *RigidSig) (Type, error) {
	prev := tc.clauseBase
	tc.clauseBase = clauseBase{root: expr, env: base}
	defer func() { tc.clauseBase = prev }()
	return tc.InferPredicateRigid(expr, env, sig)
}

// InferClauseConstraints probes a contract clause on an isolated clone of tc
// and returns the non-ground class constraints introduced before top-level
// defaulting (#2337), so callers can propagate required Eq/Ord/Num/Fractional/
// Show bounds onto the function's scheme without mutating tc's CoreTI,
// applicationEffects, resolvedConstraints, or diagnostic state.
func (tc *CoreTypeChecker) InferClauseConstraints(expr core.CoreExpr, env, base *TypeEnv, sig *RigidSig) (Type, []Constraint, error) {
	probe := tc.cloneForClauseProbe()
	probe.clauseBase = clauseBase{root: expr, env: base}
	probe.collectClauseConstraints = true
	typ, err := probe.InferPredicateRigid(expr, env, sig)
	if err != nil {
		return nil, nil, err
	}
	return typ, probe.clauseConstraints, nil
}

// cloneForClauseProbe copies tc's read-only environments and configuration with
// fresh per-inference mutable maps so probing a contract clause leaves tc
// untouched.
func (tc *CoreTypeChecker) cloneForClauseProbe() *CoreTypeChecker {
	return &CoreTypeChecker{
		instanceEnv:            tc.instanceEnv,
		defaultingConfig:       tc.defaultingConfig,
		debugMode:              tc.debugMode,
		useRecordsV2:           tc.useRecordsV2,
		globalTypes:            tc.globalTypes,
		varCounter:             tc.varCounter,
		inferFreshCounter:      tc.inferFreshCounter,
		inferRowCounters:       tc.inferRowCounters,
		effectAnnots:           tc.effectAnnots,
		effectAnnotsFull:       tc.effectAnnotsFull,
		returnTypeAnnots:       tc.returnTypeAnnots,
		CoreTI:                 NewCoreTypeInfo(),
		resolvedConstraints:    make(map[uint64]*ResolvedConstraint),
		constructorTypes:       tc.constructorTypes,
		diagnosticCtorTypes:    tc.diagnosticCtorTypes,
		adtTypeParams:          tc.adtTypeParams,
		ctorADTModule:          tc.ctorADTModule,
		newtypes:               tc.newtypes,
		ambiguousCtors:         tc.ambiguousCtors,
		aliasEnv:               tc.aliasEnv,
		aliasParams:            tc.aliasParams,
		aliasCaptures:          tc.aliasCaptures,
		paramTypeAnnots:        tc.paramTypeAnnots,
		literalLambdas:         tc.literalLambdas,
		letTypeAnnots:          tc.letTypeAnnots,
		rigidState:             rigidState{rigidSigs: tc.rigidSigs},
		DebugSink:              NoOpDebugSink{},
		allowUnsafeFieldAccess: tc.allowUnsafeFieldAccess,
		moduleFuncNames:        tc.moduleFuncNames,
	}
}
