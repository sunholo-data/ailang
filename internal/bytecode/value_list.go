package bytecode

import (
	"fmt"
	"sync/atomic"
)

// Lists. A list value is an object plus a start position, kept in the value's
// Int: the tail of xs is the same object one position on, so `h :: t` matching
// allocates nothing (M-VM-LIST-PATTERNS). The object is private, so a reader
// outside this package cannot miss the position; inside it, only this file and
// value_range.go read the object.

// listPrependBuf is a shared backing array that grows backwards toward index 0,
// enabling O(1) amortized persistent Cons without mutating any existing list.
// Each listObj pointing into buf has elems = buf[prepIdx:len(buf):len(buf)]
// (cap == len so appends always reallocate). head claims slot prepIdx-1 via CAS;
// if another branch already claimed it (or the buffer is full), Cons allocates
// a fresh doubled buffer and preserves full immutability.
type listPrependBuf struct {
	buf  []Value
	head atomic.Int64
}

// listObj is slice-backed, for cache locality and O(1) indexing.
type listObj struct {
	elems   []Value
	prep    *listPrependBuf
	prepIdx int // slot of elems[0] in prep.buf; wholeStorage when prep is nil and the list owns its buffer
	rng     *rangeList
}

// wholeStorage in prepIdx marks a list whose elems is all of its backing array,
// so an Array may share it without keeping anything larger alive. Only
// NewWholeList sets it; its absence is always safe and means "copy".
const wholeStorage = -1

// NewList constructs a List value from the given elements. The slice is
// retained as-is — callers must not mutate it after construction.
func NewList(elems []Value) Value {
	return Value{Tag: TagList, Obj: &listObj{elems: elems}}
}

// NewWholeList is NewList for a slice the caller just allocated at exactly this
// length and has not shared. Array.fromList may then reuse the storage: list
// elements and array elements are both immutable, and the capacity is clipped so
// an append can only reallocate. Never pass a sub-slice: a
// small array would keep the whole buffer alive.
func NewWholeList(elems []Value) Value {
	return Value{Tag: TagList, Obj: &listObj{elems: elems[:len(elems):len(elems)], prepIdx: wholeStorage}}
}

func (v *Value) list(caller string) *listObj {
	if v.Tag != TagList {
		panic(fmt.Sprintf("bytecode: %s called on %s", caller, v.Tag))
	}
	return v.Obj.(*listObj)
}

// AsList returns the elements, building an unwritten range on first use.
// Panics if v is not a List. The slice is shared and must not be modified.
func (v Value) AsList() []Value {
	l := v.list("AsList")
	if l.rng != nil {
		return l.rng.force()[v.Int:]
	}
	return l.elems[v.Int:]
}

// WholeList reports whether AsList is an entire backing array nobody else
// writes to (NewWholeList).
func (v Value) WholeList() bool {
	return v.Int == 0 && v.list("WholeList").prepIdx == wholeStorage
}

// ListLen returns the length. v must be a List.
func (v *Value) ListLen() int {
	l := v.Obj.(*listObj)
	if l.rng != nil {
		return l.rng.n - int(v.Int)
	}
	return len(l.elems) - int(v.Int)
}

// ListTail returns the list without its first n elements, sharing its storage.
// n must be between 0 and the length.
func (v *Value) ListTail(n int) Value {
	return Value{Tag: TagList, Int: v.Int + int64(n), Obj: v.Obj}
}

// Cons returns the list with head prepended, in O(1) amortized time. It never
// changes v or any list sharing its storage. Panics if v is not a List.
func (v Value) Cons(head Value) Value {
	l := v.list("Cons")
	if v.Int == 0 && l.prep != nil && l.prepIdx > 0 {
		nextIdx := l.prepIdx - 1
		if l.prep.head.CompareAndSwap(int64(l.prepIdx), int64(nextIdx)) {
			buf := l.prep.buf
			buf[nextIdx] = head
			return Value{
				Tag: TagList,
				Obj: &listObj{
					elems:   buf[nextIdx:len(buf):len(buf)],
					prep:    l.prep,
					prepIdx: nextIdx,
				},
			}
		}
	}
	old := v.AsList()
	newLen := len(old) + 1
	newCap := newLen * 2
	if newCap < 8 {
		newCap = 8
	}
	buf := make([]Value, newCap)
	start := newCap - newLen
	buf[start] = head
	copy(buf[start+1:], old)
	pb := &listPrependBuf{buf: buf}
	pb.head.Store(int64(start))
	return Value{
		Tag: TagList,
		Obj: &listObj{
			elems:   buf[start:newCap:newCap],
			prep:    pb,
			prepIdx: start,
		},
	}
}
