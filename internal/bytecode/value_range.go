package bytecode

import "sync"

// rangeList is a list of consecutive integers that has not been written out
// (M-VM-PACKED-INT-ARRAYS P2). map, foldl and friends count through it with
// ListView; anything that needs real storage calls AsList, which builds it once.
type rangeList struct {
	start int64
	n     int
	once  sync.Once // two goroutines may hold the same value
	elems []Value
}

func (r *rangeList) force() []Value {
	r.once.Do(func() {
		r.elems = make([]Value, r.n)
		for i := range r.elems {
			r.elems[i] = NewInt(r.start + int64(i))
		}
	})
	return r.elems
}

// NewRangeList returns the list [start, start+1, ..., start+n-1] without
// building it. n must be positive.
func NewRangeList(start int64, n int) Value {
	return Value{Tag: TagList, Obj: &listObj{rng: &rangeList{start: start, n: n}}}
}

// ListView reads a list by index without building an unwritten range.
type ListView struct {
	elems []Value // empty for an unwritten range
	n     int
	start int64 // the range's first integer
	rng   bool
}

// View returns a read-only view of the list. Panics if v is not a List.
func (v Value) View() ListView {
	l := v.list("View")
	if l.rng != nil {
		return ListView{rng: true, start: l.rng.start + v.Int, n: l.rng.n - int(v.Int)}
	}
	return ListView{elems: l.elems[v.Int:], n: len(l.elems) - int(v.Int)}
}

// Len returns the number of elements.
func (w ListView) Len() int { return w.n }

// At returns element i. The caller checks bounds against Len.
func (w ListView) At(i int) Value {
	if w.rng {
		return NewInt(w.start + int64(i))
	}
	return w.elems[i]
}
