package kernel

import "github.com/sunholo-data/ailang/internal/gen/stmt"

// The functions of std/array that make a changed copy. An index out of range
// traps with trapFault, and the VM gives the error. So it does for a negative
// size, which alloc takes for one that is too large.

// arrayMake is make(size, x). It writes one element and doubles that, so filling
// takes no loop turn an element: the VM fills in Go, and to count it as work
// would keep a function in use that does nothing else, see Worthwhile.
func (c *gen) arrayMake(size, x stmt.Expr, hint *typ) *typ {
	c.want(size, tInt)
	n := c.kept(tInt)
	if hint != nil && hint.isSeq() {
		c.hint = hint.elem()
	}
	v := c.value(x)
	at, done, all, more := c.local(i32), c.local(i32), c.local(i32), c.local(i32)
	out := c.alloc(n.i, must(c.ts.seq(kArray, v.t)), at)
	stride := v.t.stride()
	c.get(out.i + 1)
	c.open(opIf, blockVoid)
	c.put(at, v)
	c.i32c(stride)
	c.set(done)
	c.get(out.i + 1)
	c.i32c(stride)
	c.op(opI32Mul)
	c.set(all)
	c.open(opBlock, blockVoid)
	c.open(opLoop, blockVoid)
	c.get(done)
	c.get(all)
	c.op(opI32GeU, opBrIf, 1)
	// more = min(done, all - done)
	c.get(done)
	c.get(all)
	c.get(done)
	c.op(opI32Sub)
	c.get(done)
	c.get(all)
	c.get(done)
	c.op(opI32Sub, opI32LtU, opSelect)
	c.set(more)
	c.get(out.i)
	c.get(done)
	c.op(opI32Add)
	c.get(out.i)
	c.get(more)
	c.op(0xfc, 10, 0, 0) // memory.copy
	c.get(done)
	c.get(more)
	c.op(opI32Add)
	c.set(done)
	c.op(opBr, 0)
	c.end()
	c.end()
	c.end()
	c.load(out)
	return out.t
}

// arraySet is set(array, index, x).
func (c *gen) arraySet(array, index, x stmt.Expr) *typ {
	a := c.arrayOf(array)
	c.want(index, tInt)
	i := c.kept(tInt)
	c.hint = a.t.elem()
	v := c.value(x)
	a.t = c.ts.join(a.t, must(c.ts.seq(kArray, v.t)))
	c.inRange(i.i, a)
	out := c.copyOf(a)
	c.write(out, i.i, v)
	c.load(out)
	return out.t
}

// arrayUpdateMany is updateMany(array, writes). The writes are made in order, so
// the last one to an index counts.
func (c *gen) arrayUpdateMany(array, writes stmt.Expr) *typ {
	a := c.arrayOf(array)
	q := c.lazy(writes)
	if q == nil {
		if a.t.elem() != tUnknown {
			c.hint = must(c.ts.seq(kList, must(c.ts.tuple([]*typ{tInt, a.t.elem()}))))
		}
		q = c.inMemory(c.sequence(writes))
	}
	if q.kind == 'm' && q.mem.t.elem() == tUnknown { // []
		c.load(a)
		return a.t
	}
	i, out := c.local(i64), local{t: a.t, i: c.local(a.t.slots...)}
	body, before := c.region(func() {
		w := c.element(q, i)
		if !w.t.isTuple() || len(w.t.elems) != 2 {
			refuse("a write of %s", w.t)
		}
		at, v := w.field("_0"), w.field("_1")
		c.same(tInt, at.t)
		out.t = c.ts.join(out.t, must(c.ts.seq(kArray, v.t)))
		c.inRange(at.i, out)
		c.keepElem(v)
		c.write(out, at.i, v)
	}, c.reset)
	a.t = out.t
	c.load(c.copyOf(a))
	c.store(out)
	before()
	c.each(q, i, body)
	c.load(out)
	return out.t
}

func (c *gen) arrayOf(e stmt.Expr) local {
	a := c.sequence(e)
	if a.t.k != kArray {
		refuse("%s is not an array", a.t)
	}
	return a
}

// inRange traps when the i64 local i is no index of a. As an unsigned number, a
// negative one is too large.
func (c *gen) inRange(i int, a local) {
	c.get(i)
	c.get(a.i + 1)
	c.op(opI64ExtendU, opI64GeU)
	c.fail(trapFault)
}

// copyOf is a list or array like a in a block of its own.
func (c *gen) copyOf(a local) local {
	n, at := c.arrayLenI64(a), c.local(i32)
	out := c.alloc(n, a.t, at)
	c.blit(at, a)
	return out
}

// write puts v in place i, an i64 local, of a.
func (c *gen) write(a local, i int, v local) {
	at := c.local(i32)
	c.get(a.i)
	c.get(i)
	c.op(opI32Wrap)
	c.i32c(v.t.stride())
	c.op(opI32Mul, opI32Add)
	c.set(at)
	c.put(at, v)
}
