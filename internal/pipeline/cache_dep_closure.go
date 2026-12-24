package pipeline

// A module's compile reads its DIRECT imports' interfaces (exports, constructors,
// aliases) and the types and type ALIASES of every module in its transitive import
// closure (M-TRANSITIVE-ALIAS-ENV-IMPORT). Its cache key therefore covers the
// whole closure (moduleKeyInputs), and the alias pull is restricted to the same
// closure: reading every module compiled so far, siblings included, would be
// order-dependent and uncacheable (M-TYPE-NAME-SHADOW M3).

// depClosure returns modID's transitive import closure, excluding modID itself.
func (st *modulePipelineState) depClosure(modID string) map[string]bool {
	seen := make(map[string]bool)
	stack := []string{modID}
	for len(stack) > 0 {
		cur := stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		mod := st.modules[cur]
		if mod == nil {
			continue
		}
		for _, imp := range mod.Imports {
			if !seen[imp] && imp != modID {
				seen[imp] = true
				stack = append(stack, imp)
			}
		}
	}
	return seen
}
