package types

// CloneForRowProbe returns an isolated checker sharing tc's read-only module
// context (instance env, constructors, aliases, numeric declaration schemes)
// with fresh mutable inference tables, so probing an inline test row for its
// numeric variant (#2392) never mutates tc on a failing row.
func (tc *CoreTypeChecker) CloneForRowProbe() *CoreTypeChecker {
	cp := *tc
	cp.errors = nil
	cp.resolvedConstraints = make(map[uint64]*ResolvedConstraint)
	cp.instantiations = nil
	cp.CoreTI = make(CoreTypeInfo)
	cp.pendingCoreTISub = nil
	cp.deferredFieldAccesses = nil
	cp.declaredLambdaEffects = make(map[uint64]*Row)
	cp.applicationEffects = make(map[uint64]ApplicationEffects)
	cp.contractRefs = contractRefState{}
	cp.numericVariantState = numericVariantState{
		numSchemes: tc.numSchemes,
		numDecls:   tc.numDecls,
		numRefs:    make(map[uint64]NumericRef),
	}
	return &cp
}
