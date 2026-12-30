package eval

import "iter"

// Len returns the cached length in O(1) for slices and cons cells.
func (l *ListValue) Len() int { return len(l.Elements) }

// At looks up a zero-based index in O(1) for slices or O(i) for cons cells.
func (l *ListValue) At(i int) (Value, bool) {
	if i < 0 || i >= l.Len() {
		return nil, false
	}
	return l.Elements[i], true
}

// All yields elements in order in O(n) for slices and cons cells.
func (l *ListValue) All() iter.Seq[Value] {
	return func(yield func(Value) bool) {
		for _, v := range l.Elements {
			if !yield(v) {
				return
			}
		}
	}
}

// ToSlice returns an independent shallow copy in O(n) for slices and cons cells.
func (l *ListValue) ToSlice() []Value {
	out := make([]Value, l.Len())
	copy(out, l.Elements)
	return out
}

// Uncons splits off the head in O(1) for slices and cons cells.
func (l *ListValue) Uncons() (Value, *ListValue, bool) {
	if l.Len() == 0 {
		return nil, nil, false
	}
	tail, _ := l.DropPrefix(1)
	return l.Elements[0], tail, true
}

// DropPrefix shares the suffix after k elements in O(1) for slices or O(k) for cons cells.
func (l *ListValue) DropPrefix(k int) (*ListValue, bool) {
	if k < 0 || k > l.Len() {
		return nil, false
	}
	return &ListValue{Elements: l.Elements[k:]}, true
}

// NewList takes ownership of elems; callers must not access or mutate it afterward.
// The implementation may wrap or materialize the input, so LC-4 can build cells
// without an observable contract change. Costs O(1) for slices or O(n) for cells.
func NewList(elems []Value) *ListValue { return &ListValue{Elements: elems} }

// EmptyList returns a fresh empty list in O(1) for slices and cons cells.
func EmptyList() *ListValue { return &ListValue{} }

// Cons prepends head in amortized O(1) on linear slice builds, O(n) on
// buffer exhaustion or contention, and O(1) with cons cells.
func Cons(head Value, tail *ListValue) *ListValue { return tail.Cons(head) }
