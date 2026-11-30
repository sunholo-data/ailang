package types

import "fmt"

// RecBindingAnnotKey is the let-annotation key of a letrec binding whose
// bound value has node ID valueID (`letrec f: T = v`, #2372). A letrec may
// bind several names, so its annotations are keyed by value, in a key space
// (top bit set) disjoint from the core.Let node IDs a let annotation uses: a
// value that is itself an annotated let keeps its own annotation.
func RecBindingAnnotKey(valueID uint64) uint64 { return valueID | 1<<63 }

// constrainLetAnnotation unifies a binding's inferred value type with its
// annotation, recorded by the elaborator under key (a core.Let node ID, or
// RecBindingAnnotKey of a letrec binding's value), BEFORE solving,
// defaulting and generalization (M-TYPE-LIST-ELEMENT-SOUNDNESS). Without it
// `let xs: [string] = [42]` type-checked: the int element's `Num` constraint
// never met `string`; with it the ground `Num[string]` is rejected. what
// names the binding in the error path ("let annotation xs at ...").
func (tc *CoreTypeChecker) constrainLetAnnotation(ctx *InferenceContext, key uint64, valueType Type, what string) {
	if annot, ok := tc.letTypeAnnots[key]; ok && annot != nil {
		ctx.addConstraint(TypeEq{Left: valueType, Right: annot, Path: []string{what}})
	}
}

// letAnnotationWhat renders the error-path label of an annotated binding.
func letAnnotationWhat(kind, name string, span interface{}) string {
	return fmt.Sprintf("%s annotation %s at %v", kind, name, span)
}
