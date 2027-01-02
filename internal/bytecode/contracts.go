package bytecode

// ContractClause is a requires or ensures clause that the VM checks.
type ContractClause struct {
	// Proto is the image index of the function that computes the predicate. It
	// takes the arguments of the checked function, and for ensures its result too.
	Proto                       int
	Function, Message, Location string
}

// Replaceable reports whether another function may take over a frame with these
// modes in a tail call: only if nothing is left to do when it returns
// (eval.CoreEvaluator.replaceable). A requires clause is done by then.
func (m *FrameMode) Replaceable() bool {
	return m == nil || !m.HasBudgets() &&
		m.RandMode == "" && m.ClockMode == "" && m.FSMode == "" &&
		m.NetMode == "" && m.NetScope == "" && len(m.Ensures) == 0
}

// clauses returns the prototypes of all contract clauses.
func (m *FrameMode) clauses() []int {
	if m == nil {
		return nil
	}
	var out []int
	for _, cs := range [][]ContractClause{m.Requires, m.Ensures} {
		for _, c := range cs {
			out = append(out, c.Proto)
		}
	}
	return out
}
