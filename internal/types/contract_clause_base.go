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
