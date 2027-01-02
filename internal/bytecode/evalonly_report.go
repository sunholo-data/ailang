package bytecode

import "sort"

// EvalOnlyEntry is one evaluator-only prototype in the coverage report:
// what `ailang check --strict-bytecode` reports as BC001, what a strict run
// rejects before dispatch, and what a non-strict run warns it will bridge.
type EvalOnlyEntry struct {
	Name   string // canonical prototype name ("module.func", or bare)
	File   string // source file of the declaration ("" = unknown)
	Line   int    // declaration line (0 = unknown)
	Reason string // the compiler's EvalReason, verbatim
}

// EvalOnlyReachable returns every EvalOnly prototype reachable from roots,
// sorted by name. A root that is itself EvalOnly is included.
//
// Follow bytecode references and contract clauses. For callers moved to the
// evaluator by bridge safety, follow the references saved before their bodies
// were cleared. A function that never compiled has no such references.
func (img *BytecodeImage) EvalOnlyReachable(roots []int) []EvalOnlyEntry {
	seen := make(map[int]bool, len(img.Prototypes))
	stack := append([]int(nil), roots...)
	var out []EvalOnlyEntry
	for len(stack) > 0 {
		idx := stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		if idx < 0 || idx >= len(img.Prototypes) || seen[idx] {
			continue
		}
		seen[idx] = true
		p := img.Prototypes[idx]
		if p.EvalOnly {
			out = append(out, EvalOnlyEntry{Name: p.Name, File: p.File, Line: p.Line, Reason: p.EvalReason})
			stack = append(stack, img.EvalOnlyRefs[idx]...)
			continue
		}
		stack = append(append(stack, p.NestedProtos...), p.Frame.clauses()...)
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out
}

// ProtoIndex returns the image index of p, or -1 when p is not in the image.
func (img *BytecodeImage) ProtoIndex(p *FuncPrototype) int {
	for i, q := range img.Prototypes {
		if q == p {
			return i
		}
	}
	return -1
}
