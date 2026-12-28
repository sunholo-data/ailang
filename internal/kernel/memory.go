package kernel

import (
	"fmt"

	"github.com/sunholo-data/ailang/internal/gen/stmt"
)

// Every list or array lies in a block: a header, then packed elements up to
// the block's end. A value is the address of its first element, its length and
// its block, so that a view (the tail of a list) finds the header.
//
// A block does not point to younger memory that a collection could move without
// seeing the block: see cons, pin and keepElem.
const (
	hLow    = 0  // the lowest element in use
	hEnd    = 4  // after the last element
	hStart  = 8  // the first slot, used or not
	hMoved  = 12 // while memory is freed: the new address
	hdrSize = 16
)

// freeAfter is how much memory a loop or call uses before it is worth freeing.
const freeAfter = 1 << 16

// helper is a function that no source function stands for.
type helper struct {
	params, results []byte
	code            []byte
}

// helpers are shared by all functions of a module.
type helpers struct {
	base   int // the index of the first
	stress bool
	pins   bool // some function may call pin
	list   []*helper
	index  map[string]int
}

func newHelpers(base int, stress bool) *helpers {
	return &helpers{base: base, stress: stress, index: map[string]int{}}
}

// helper returns the index of the function key names, writing it on first use.
func (c *gen) helper(key string, params, results []byte, body func(h *gen)) int {
	hs := c.hs
	if i, ok := hs.index[key]; ok {
		return hs.base + i
	}
	i := len(hs.list)
	hs.index[key] = i
	h := &helper{params: params, results: results}
	hs.list = append(hs.list, h)
	g := &gen{ts: c.ts, hs: hs, f: &fn{}, env: map[string]local{}, np: len(params)}
	body(g)
	g.op(opEnd)
	h.code = g.finish()
	return hs.base + i
}

func (c *gen) finish() []byte {
	var out buf
	out.u(len(c.locals))
	for _, t := range c.locals {
		out.op(1, t)
	}
	out.op(c.b...)
	return out.b
}

func (c *gen) load32(off int)  { c.op(0x28, 2); c.u(off) }
func (c *gen) store32(off int) { c.op(0x36, 2); c.u(off) }

// ensure grows memory so that it holds the bytes below the i64 local need.
func (c *gen) ensure(need int) {
	c.get(need)
	c.memBytes()
	c.op(opI64GtU)
	c.open(opIf, blockVoid)
	c.get(need)
	c.memBytes()
	c.op(opI64Sub)
	c.i64c(pageBytes - 1)
	c.op(opI64Add)
	c.i64c(16)
	c.op(opI64ShrU, opI32Wrap, opMemGrow, 0)
	c.i32c(-1)
	c.op(opI32Eq)
	c.fail(trapLimit)
	c.end()
}

// header writes the header of the block in b: low, end and start are pushed by
// the functions.
func (c *gen) header(b int, low, end, start func()) {
	for i, f := range []func(){low, end, start, func() { c.i32c(0) }} {
		c.get(b)
		f()
		c.store32(4 * i)
	}
}

// reset frees everything from the address in mark on.
func (c *gen) reset(mark int) {
	c.settle(mark, true)
	if c.hs.stress {
		c.get(mark)
		c.i32c(0xd5)
		c.gget(gHP)
		c.get(mark)
		c.op(opI32Sub)
		c.op(0xfc, 11, 0) // memory.fill
	}
	c.get(mark)
	c.gset(gHP)
}

// seqsIn lists the lists and arrays in a value of type t, by slot.
func seqsIn(t *typ, at int, visit func(slot int, t *typ)) {
	if t.isSeq() {
		if t.elem() != tUnknown {
			visit(at, t)
		}
		return
	}
	if t.k == kADT {
		at++ // the constructor
	}
	for _, e := range t.elems {
		seqsIn(e, at, visit)
		at += len(e.slots)
	}
}

func rootsOf(ls ...local) []local {
	var out []local
	for _, l := range ls {
		seqsIn(l.t, l.i, func(slot int, t *typ) { out = append(out, local{t: t, i: slot}) })
	}
	return out
}

// collect frees everything from mark on, except what the roots reach, which it
// moves down to mark. The roots are changed to the new addresses.
func (c *gen) collect(mark int, roots []local) {
	top, delta, size := c.local(i32), c.local(i32), c.local(i32)
	c.settle(mark, true)
	c.gget(gHP)
	c.tee(top)
	c.get(mark)
	c.op(opI32Sub)
	c.set(delta)
	for _, l := range roots {
		c.relocate(l.t, l.i, l.i+2, mark, delta)
	}
	c.gget(gHP)
	c.get(top)
	c.op(opI32Sub)
	c.set(size)
	c.get(mark)
	c.get(top)
	c.get(size)
	c.op(0xfc, 10, 0, 0) // memory.copy
	if c.hs.stress {
		c.get(mark)
		c.get(size)
		c.op(opI32Add)
		c.i32c(0xd5)
		c.gget(gHP)
		c.get(mark)
		c.get(size)
		c.op(opI32Add, opI32Sub)
		c.op(0xfc, 11, 0)
	}
	c.get(mark)
	c.get(size)
	c.op(opI32Add)
	c.gset(gHP)
}

// relocate moves the block in local b, if it is not older than mark, and
// changes the address in local a, which points into it.
func (c *gen) relocate(t *typ, a, b, mark, delta int) {
	c.get(b)
	c.get(mark)
	c.op(opI32GeU)
	c.open(opIf, blockVoid)
	c.get(a)
	c.get(b)
	c.load32(hLow)
	c.op(opI32Sub)
	c.get(b)
	c.get(mark)
	c.get(delta)
	c.op(opCall)
	c.u(c.mover(t.elem()))
	c.tee(b)
	c.get(delta)
	c.op(opI32Add)
	c.load32(hLow)
	c.op(opI32Add)
	c.set(a)
	c.end()
}

// mover is the function (block, mark, delta) -> new address, which copies a
// block of elem to the end of memory. The addresses it writes are those that
// hold after collect has moved the copies down by delta.
func (c *gen) mover(elem *typ) int {
	key := "move"
	if elem.seqs > 0 {
		key = fmt.Sprintf("move %p", elem)
	}
	return c.helper(key, []byte{i32, i32, i32}, []byte{i32}, func(c *gen) {
		b, mark, delta := 0, 1, 2
		used, spare, to, final := c.local(i32), c.local(i32), c.local(i32), c.local(i32)
		need, at, end := c.local(i64), c.local(i32), c.local(i32)
		c.get(b)
		c.load32(hMoved)
		c.tee(final)
		c.open(opIf, blockVoid)
		c.get(final)
		c.op(opReturn)
		c.end()
		c.get(b)
		c.load32(hEnd)
		c.get(b)
		c.load32(hLow)
		c.op(opI32Sub)
		c.set(used)
		// Free slots below, no more than what is used.
		c.get(b)
		c.load32(hLow)
		c.get(b)
		c.load32(hStart)
		c.op(opI32Sub)
		c.tee(spare)
		c.get(used)
		c.get(spare)
		c.get(used)
		c.op(opI32LtU, opSelect)
		c.set(spare)
		c.gget(gHP)
		c.tee(to)
		c.op(opI64ExtendU)
		c.get(used)
		c.op(opI64ExtendU, opI64Add)
		c.get(spare)
		c.op(opI64ExtendU, opI64Add)
		c.i64c(hdrSize)
		c.op(opI64Add)
		c.set(need)
		c.ensure(need)
		c.get(need)
		c.op(opI32Wrap)
		c.gset(gHP)
		c.get(to)
		c.get(delta)
		c.op(opI32Sub)
		c.set(final)
		start := func() { c.get(final); c.i32c(hdrSize); c.op(opI32Add) }
		low := func() { start(); c.get(spare); c.op(opI32Add) }
		c.header(to, low, func() { low(); c.get(used); c.op(opI32Add) }, start)
		c.get(to)
		c.i32c(hdrSize)
		c.op(opI32Add)
		c.get(spare)
		c.op(opI32Add)
		c.tee(at)
		c.get(b)
		c.load32(hLow)
		c.get(used)
		c.op(0xfc, 10, 0, 0)
		c.get(b)
		c.get(final)
		c.store32(hMoved)
		if elem.seqs > 0 {
			c.get(at)
			c.get(used)
			c.op(opI32Add)
			c.set(end)
			a, inner := c.local(i32), c.local(i32)
			c.open(opBlock, blockVoid)
			c.open(opLoop, blockVoid)
			c.poll()
			c.get(at)
			c.get(end)
			c.op(opI32GeU, opBrIf, 1)
			seqsIn(elem, 0, func(slot int, t *typ) {
				c.get(at)
				c.load32(8 * slot)
				c.set(a)
				c.get(at)
				c.load32(8 * (slot + 2))
				c.set(inner)
				c.relocate(t, a, inner, mark, delta)
				c.get(at)
				c.get(a)
				c.store32(8 * slot)
				c.get(at)
				c.get(inner)
				c.store32(8 * (slot + 2))
			})
			c.get(at)
			c.i32c(elem.stride())
			c.op(opI32Add)
			c.set(at)
			c.op(opBr, 0)
			c.end()
			c.end()
		}
		c.get(final)
	})
}

// pin makes a block, which is older than the innermost mark, safe to point to
// any memory in use now. A mark between the two would free or move that memory
// without seeing the block, so such marks count as the end of it from now on.
// What is not freed for that waits for a collection from a mark below the block.
func (c *gen) pin(block int) {
	c.get(block)
	c.gget(gPinLow)
	c.get(block)
	c.gget(gPinLow)
	c.op(opI32LtU, opSelect)
	c.gset(gPinLow)
	c.gget(gHP)
	c.gset(gPinHigh)
}

// settle moves the mark past pinned memory. When the caller goes on to free
// from a mark below the pinned block, all it points to is seen: the pin ends.
func (c *gen) settle(mark int, frees bool) {
	if !c.hs.pins {
		return
	}
	c.gget(gPinHigh)
	c.open(opIf, blockVoid)
	c.get(mark)
	c.gget(gPinLow)
	c.op(opI32GtU)
	c.open(opIf, blockVoid)
	c.get(mark)
	c.gget(gPinHigh)
	c.op(opI32LtU)
	c.open(opIf, blockVoid)
	c.gget(gPinHigh)
	c.set(mark)
	c.end()
	if frees {
		c.op(opElse)
		c.i32c(-1)
		c.gset(gPinLow)
		c.i32c(0)
		c.gset(gPinHigh)
	}
	c.end()
	c.end()
}

// used leaves on the stack how much memory lies above mark.
func (c *gen) used(mark int) {
	c.gget(gHP)
	c.get(mark)
	c.op(opI32Sub)
}

// freeLoop ends a loop turn that keeps roots. limit is a local with the use
// that is allowed until the next collection: it doubles what was live, so the
// copying is paid for by the memory used since.
func (c *gen) freeLoop(mark, limit int, roots []local) {
	if len(roots) == 0 {
		c.reset(mark)
		return
	}
	if !c.hs.stress {
		c.settle(mark, false)
		c.used(mark)
		c.get(limit)
		c.op(opI32GtU)
		c.open(opIf, blockVoid)
	}
	c.collect(mark, roots)
	if c.hs.stress {
		return
	}
	live := c.local(i32)
	c.used(mark)
	c.tee(live)
	c.i32c(freeAfter)
	c.get(live)
	c.i32c(freeAfter)
	c.op(opI32GtU, opSelect)
	c.get(live)
	c.op(opI32Add)
	c.set(limit)
	c.end()
}

// freeReturn ends a call whose result holds lists. A deep recursion that
// builds a list would copy it once a level, so all calls together may copy only
// as much as has been allocated.
func (c *gen) freeReturn(mark int, roots []local) {
	if !c.hs.stress {
		c.settle(mark, false)
		c.used(mark)
		c.i32c(freeAfter)
		c.op(opI32GtU)
		c.gget(gAlloc)
		c.gget(gDue)
		c.op(opI64GeS, 0x71)
		c.open(opIf, blockVoid)
	}
	c.collect(mark, roots)
	if !c.hs.stress {
		c.gget(gAlloc)
		c.used(mark)
		c.op(opI64ExtendU, opI64Add)
		c.i64c(freeAfter)
		c.op(opI64Add)
		c.gset(gDue)
		c.end()
	}
}

// cons is x :: list. As on the VM, a list whose first element is the lowest in
// its block grows down in place; any other is copied to a block with room.
func (c *gen) cons(head, tail stmt.Expr, hint *typ) *typ {
	if hint != nil && hint.isSeq() {
		c.hint = hint.elem()
	}
	x := c.value(head)
	want := must(c.ts.seq(kList, x.t))
	c.hint = want
	t := c.ts.join(want, c.expr(tail))
	l := c.kept(t)
	c.grew++
	stride := t.elem().stride()
	c.get(l.i)
	c.get(l.i + 2)
	c.load32(hLow)
	c.op(opI32Eq)
	c.get(l.i)
	c.get(l.i + 2)
	c.load32(hStart)
	c.op(opI32Sub)
	c.i32c(stride)
	c.op(opI32GeU, 0x71)
	if t.elem().seqs > 0 {
		c.olderBlock(l, stride)
	}
	c.op(opI32Eqz)
	c.open(opIf, blockVoid)
	c.get(l.i)
	c.get(l.i + 1)
	c.i32c(stride)
	c.op(opCall)
	c.u(c.roomier())
	c.set(l.i + 2)
	c.set(l.i)
	if t.elem().seqs > 0 {
		c.gget(gAlloc)
		c.gset(gPaid)
	}
	c.end()
	c.get(l.i)
	c.i32c(stride)
	c.op(opI32Sub)
	c.set(l.i)
	at := c.local(i32)
	c.get(l.i)
	c.set(at)
	c.put(at, x)
	c.get(l.i + 2)
	c.get(l.i)
	c.store32(hLow)
	c.get(l.i + 1)
	c.i32c(1)
	c.op(opI32Add)
	c.set(l.i + 1)
	c.load(l)
	return t
}

// olderBlock decides what :: does with elements that hold lists when the block
// has room but is older than the innermost mark. It takes whether there is room
// off the stack and leaves whether to grow in place. A copy to new memory lets
// the garbage since the mark be freed, but costs the length of the list, so it
// must be paid for by what was allocated since the last. If not, pin the block.
func (c *gen) olderBlock(l local, stride int) {
	c.hs.pins = true
	room := c.kept(tBool)
	c.settle(c.mark, false)
	c.get(room.i)
	c.get(l.i + 2)
	c.get(c.mark)
	c.op(opI32LtU, 0x71)
	c.open(opIf, blockVoid)
	c.gget(gAlloc)
	c.gget(gPaid)
	c.op(opI64Sub)
	c.get(l.i + 1)
	c.op(opI64ExtendU)
	c.i64c(int64(stride))
	c.op(opI64Mul, opI64GeS)
	c.open(opIf, blockVoid)
	c.i32c(0)
	c.set(room.i)
	c.op(opElse)
	c.pin(l.i + 2)
	c.end()
	c.end()
	c.get(room.i)
}

// roomier is the function (address, length, stride) -> (address, block), which
// copies a list to the end of a block twice its size.
func (c *gen) roomier() int {
	return c.helper("roomier", []byte{i32, i32, i32}, []byte{i32, i32}, func(c *gen) {
		a, n, stride := 0, 1, 2
		slots, need, b, to, size := c.local(i64), c.local(i64), c.local(i32), c.local(i32), c.local(i32)
		// 2n + 2 slots, at least 4.
		c.get(n)
		c.op(opI64ExtendU)
		c.i64c(1)
		c.op(opI64Shl)
		c.i64c(2)
		c.op(opI64Add)
		c.tee(slots)
		c.i64c(4)
		c.get(slots)
		c.i64c(4)
		c.op(opI64GtU, opSelect)
		c.get(stride)
		c.op(opI64ExtendU, opI64Mul)
		c.i64c(hdrSize)
		c.op(opI64Add)
		c.tee(need)
		c.gget(gAlloc)
		c.op(opI64Add)
		c.gset(gAlloc)
		c.gget(gHP)
		c.tee(b)
		c.op(opI64ExtendU)
		c.get(need)
		c.op(opI64Add)
		c.set(need)
		c.ensure(need)
		c.get(need)
		c.op(opI32Wrap)
		c.gset(gHP)
		c.get(n)
		c.get(stride)
		c.op(opI32Mul)
		c.set(size)
		c.gget(gHP)
		c.get(size)
		c.op(opI32Sub)
		c.set(to)
		c.header(b, func() { c.get(to) }, func() { c.gget(gHP) }, func() { c.get(b); c.i32c(hdrSize); c.op(opI32Add) })
		c.get(to)
		c.get(a)
		c.get(size)
		c.op(0xfc, 10, 0, 0)
		c.get(to)
		c.get(b)
	})
}

// empty is [] of type t.
func (c *gen) empty(t *typ) *typ {
	c.i32c(0)
	c.i32c(0)
	c.i32c(0)
	return t
}

// concat joins two lists.
func (c *gen) concat(left, right stmt.Expr, hint *typ) *typ {
	c.hint = hint
	a := c.sequence(left)
	c.hint = a.t
	a.t = c.ts.join(a.t, c.expr(right))
	if !a.t.isSeq() {
		refuse("%s is not a list", a.t)
	}
	b := c.kept(a.t)
	n, at := c.local(i64), c.local(i32)
	c.get(a.i + 1)
	c.op(opI64ExtendU)
	c.get(b.i + 1)
	c.op(opI64ExtendU, opI64Add)
	c.set(n)
	out := c.alloc(n, a.t, at)
	c.blit(at, a)
	c.blit(at, b)
	c.load(out)
	return a.t
}

// blit copies the elements of l to the address in at, and moves at on.
func (c *gen) blit(at int, l local) {
	size := c.local(i32)
	c.get(at)
	c.get(l.i)
	c.get(l.i + 1)
	c.i32c(l.t.elem().stride())
	c.op(opI32Mul)
	c.tee(size)
	c.op(0xfc, 10, 0, 0)
	c.get(at)
	c.get(size)
	c.op(opI32Add)
	c.set(at)
}

// region writes a loop body that has its own memory: whatever it takes is freed
// by the code that end adds. It returns the body and what to do before the loop.
func (c *gen) region(body func(), end func(mark int)) (code []byte, before func()) {
	mark, outer := c.local(i32), c.mark
	c.mark = mark
	code, _ = c.aside(func() {
		was := c.grew
		body()
		if c.grew > was {
			end(mark)
		}
	})
	c.mark = outer
	return code, func() { c.gget(gHP); c.set(mark) }
}

// filter keeps the elements that f accepts.
func (c *gen) filter(f, list stmt.Expr) *typ {
	pred := c.lambda(f, 1)
	q := c.seq(list)
	i, at, n := c.local(i64), c.local(i32), c.local(i64)
	var elem *typ
	body, before := c.region(func() {
		x := c.kept(c.loaded(c.element(q, i)))
		elem = x.t
		ok := c.inline(pred, c.env, x)
		c.same(tBool, ok.t)
		c.get(ok.i)
		c.open(opIf, blockVoid)
		c.keepElem(x)
		c.put(at, x)
		c.end()
	}, c.reset)
	t := must(c.ts.seq(kList, elem))
	c.get(q.n)
	c.set(n)
	out := c.alloc(n, t, at)
	before()
	c.each(q, i, body)
	c.get(at)
	c.get(out.i)
	c.op(opI32Sub)
	c.i32c(t.elem().stride())
	c.op(0x6e) // i32.div_u
	c.set(out.i + 1)
	c.get(out.i + 2)
	c.get(at)
	c.store32(hEnd)
	c.load(out)
	return t
}

func (c *gen) loaded(l local) *typ { c.load(l); return l.t }

// keepElem frees what a loop turn took, except x, which becomes an element of a
// list that the loop builds. That list is older, so the mark moves past x.
func (c *gen) keepElem(x local) {
	if x.t.seqs == 0 {
		return
	}
	c.collect(c.mark, rootsOf(x))
	c.gget(gHP)
	c.set(c.mark)
}

// some is whether f accepts an element, and with all, whether it accepts each.
// It stops at the first that decides.
func (c *gen) some(f, list stmt.Expr, all bool) *typ {
	pred := c.lambda(f, 1)
	q := c.seq(list)
	i, out := c.local(i64), c.local(i32)
	done := c.depth + 1 // the block of each
	body, before := c.region(func() {
		ok := c.inline(pred, c.env, c.element(q, i))
		c.same(tBool, ok.t)
		c.get(ok.i)
		if all {
			c.op(opI32Eqz)
		}
		c.open(opIf, blockVoid)
		c.get(ok.i)
		c.set(out)
		c.br(opBr, done)
		c.end()
	}, c.reset)
	if all {
		c.i32c(1)
	} else {
		c.i32c(0)
	}
	c.set(out)
	before()
	c.each(q, i, body)
	c.get(out)
	return tBool
}

// flatMap builds the lists first and then joins them.
func (c *gen) flatMap(f, list stmt.Expr) *typ {
	parts := c.kept(c.build(c.mapped(c.lambda(f, 1), func() *seq { return c.seq(list) }), kList))
	if parts.t.elem().k != kList {
		refuse("flatMap to %s", parts.t.elem())
	}
	q := c.inMemory(parts)
	i, n, at := c.local(i64), c.local(i64), c.local(i32)
	sum, _ := c.aside(func() {
		p := c.element(q, i)
		c.get(n)
		c.get(p.i + 1)
		c.op(opI64ExtendU, opI64Add)
		c.set(n)
	})
	c.i64c(0)
	c.set(n)
	c.each(q, i, sum)
	out := c.alloc(n, parts.t.elem(), at)
	join, _ := c.aside(func() { c.blit(at, c.element(q, i)) })
	c.each(q, i, join)
	c.load(out)
	return out.t
}

// pick is element index of list, or other where there is none.
func (c *gen) pick(list stmt.Expr, index func(l local), other stmt.Expr) *typ {
	l := c.sequence(list)
	index(l)
	i := c.kept(tInt)
	c.hint = l.t.elem()
	l.t = c.ts.join(l.t, must(c.ts.seq(l.t.k, c.expr(other))))
	out := c.kept(l.t.elem())
	c.get(i.i)
	c.get(l.i + 1)
	c.op(opI64ExtendU, 0x54) // i64.lt_u: a negative index is out of range too
	c.open(opIf, blockVoid)
	x := c.fetch(l, func() { c.get(i.i) })
	c.load(x)
	c.store(out)
	c.end()
	c.load(out)
	return out.t
}

// slice is take or drop: a view.
func (c *gen) slice(count, list stmt.Expr, drop bool) *typ {
	c.want(count, tInt)
	k := c.kept(tInt)
	l := c.sequence(list)
	n := c.local(i64)
	c.get(l.i + 1)
	c.op(opI64ExtendU)
	c.set(n)
	// k = min(max(k, 0), n)
	c.get(k.i)
	c.i64c(0)
	c.get(k.i)
	c.i64c(0)
	c.op(opI64GtS, opSelect)
	c.set(k.i)
	c.get(k.i)
	c.get(n)
	c.get(k.i)
	c.get(n)
	c.op(opI64LtS, opSelect)
	c.set(k.i)
	c.get(l.i)
	if drop {
		c.get(k.i)
		c.op(opI32Wrap)
		c.i32c(l.t.elem().stride())
		c.op(opI32Mul, opI32Add)
		c.get(l.i + 1)
		c.get(k.i)
		c.op(opI32Wrap, opI32Sub)
	} else {
		c.get(k.i)
		c.op(opI32Wrap)
	}
	c.get(l.i + 2)
	return l.t
}
