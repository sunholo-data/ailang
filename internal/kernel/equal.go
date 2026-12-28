package kernel

import (
	"fmt"

	"github.com/sunholo-data/ailang/internal/gen/stmt"
)

// contains is whether an element of list equals e, by the VM's equality.
func (c *gen) contains(list, e stmt.Expr) *typ {
	q := c.seq(list)
	if q.kind == 'm' && q.mem.t.elem() != tUnknown {
		c.hint = q.mem.t.elem()
	}
	want := c.value(e)
	if q.kind == 'm' && q.mem.t.elem() == tUnknown { // [], or a fold's accumulator before its type is known
		c.i32c(0)
		return tBool
	}
	if q.kind == 'm' && q.mem.t.elem() == tString {
		c.same(tString, want.t)
		c.get(q.mem.i)
		c.get(q.mem.i + 1)
		c.get(want.i)
		c.host("findString")
		return tBool
	}
	i, out := c.local(i64), c.local(i32)
	done := c.depth + 1 // the block of each
	body, before := c.region(func() {
		x := c.element(q, i)
		c.equal(c.ts.join(x.t, want.t), x.i, want.i)
		c.open(opIf, blockVoid)
		c.i32c(1)
		c.set(out)
		c.br(opBr, done)
		c.end()
	}, c.reset)
	c.i32c(0)
	c.set(out)
	before()
	c.each(q, i, body)
	if q.kind == 'm' { // the elements of a map are work
		c.cheap(i)
	}
	c.get(out)
	return tBool
}

// cheap takes as many loop turns as the i64 local n says off the work done.
func (c *gen) cheap(n int) {
	c.gget(gCheap)
	c.get(n)
	c.op(opI64Add)
	c.gset(gCheap)
}

// equal leaves whether the values of type t in the locals from a and from b on
// are equal, as runtimeEqChecked in internal/vm says: floats by IEEE 754, so NaN
// equals nothing and -0.0 equals 0.0, everything else by its parts.
func (c *gen) equal(t *typ, a, b int) {
	switch t.k {
	case kInt:
		c.get(a)
		c.get(b)
		c.op(opI64Eq)
	case kFloat:
		c.get(a)
		c.get(b)
		c.op(floatCompares[stmt.OpEq])
	case kBool:
		c.get(a)
		c.get(b)
		c.op(opI32Eq)
	case kString:
		c.get(a)
		c.get(b)
		c.host("sameString")
	case kList:
		c.get(a + 1)
		c.get(b + 1)
		c.op(opI32Eq)
		if t.elem() == tUnknown { // both are empty
			return
		}
		c.open(opIf, i32)
		c.get(a)
		c.get(b)
		c.get(a + 1)
		c.op(opCall)
		c.u(c.sameElems(t.elem()))
		c.op(opElse)
		c.i32c(0)
		c.end()
	case kRec, kADT:
		c.sameFields(t, a, b)
	case kUnknown: // there is no such value, see construct
		c.i32c(1)
	default: // an Array has no ==, so the type checker lets none get here
		refuse("a comparison of %s", t)
	}
}

// sameFields compares records, tuples and constructors. A field that only other
// constructors have is zero, see zero, so all may be compared. The cheap ones go
// first: comparing cannot fail, so the order does not show.
func (c *gen) sameFields(t *typ, a, b int) {
	if t.k == kADT {
		c.get(a)
		c.get(b)
		c.op(opI32Eq)
		a, b = a+1, b+1
	} else {
		c.i32c(1)
	}
	for _, cheap := range []bool{true, false} {
		at := 0
		for _, f := range t.elems {
			if cheap == (f.k == kInt || f.k == kFloat || f.k == kBool) {
				c.open(opIf, i32)
				c.equal(f, a+at, b+at)
				c.op(opElse)
				c.i32c(0)
				c.end()
			}
			at += len(f.slots)
		}
	}
}

// sameElems is the function (address, address, n) that compares n elements.
func (c *gen) sameElems(elem *typ) int {
	return c.helper(fmt.Sprintf("same %p", elem), []byte{i32, i32, i32}, []byte{i32}, func(c *gen) {
		a, b, n, one := 0, 1, 2, c.local(i64)
		c.i64c(1)
		c.set(one)
		c.open(opBlock, blockVoid)
		c.open(opLoop, blockVoid)
		c.poll()
		c.cheap(one)
		c.get(n)
		c.op(opI32Eqz, opBrIf, 1)
		c.equal(elem, c.fetchAt(elem, a).i, c.fetchAt(elem, b).i)
		c.op(opI32Eqz)
		c.open(opIf, blockVoid)
		c.i32c(0)
		c.op(opReturn)
		c.end()
		c.add(a, a, elem.stride())
		c.add(b, b, elem.stride())
		c.add(n, n, -1)
		c.op(opBr, 0)
		c.end()
		c.end()
		c.i32c(1)
	})
}
