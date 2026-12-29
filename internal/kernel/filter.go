package kernel

import (
	"maps"

	"github.com/sunholo-data/ailang/internal/gen/stmt"
)

// The list functions that ask a yes-or-no question of each element.

// filter keeps the elements that f accepts.
func (c *gen) filter(f, list stmt.Expr) *typ {
	pred := c.lambda(f, 1)
	return c.filtered(c.seq(list), func(_ int, x local) {
		ok := c.inline(pred, c.env, x)
		c.same(tBool, ok.t)
		c.get(ok.i)
	})
}

// filtered keeps the elements of q for which keep leaves true on the stack. Its
// arguments are the local with the index, and the element.
func (c *gen) filtered(q *seq, keep func(i int, x local)) *typ {
	i, at, n := c.local(i64), c.local(i32), c.local(i64)
	var elem *typ
	body, before := c.region(func() {
		x := c.kept(c.loaded(c.element(q, i)))
		elem = x.t
		keep(i, x)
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

// partition is the elements that f accepts, and the others. It asks f once for
// each: if f calls this function again, asking twice doubles the time per level.
func (c *gen) partition(f, list stmt.Expr) *typ {
	pred := c.lambda(f, 1)
	q := c.inMemory(c.sequence(list))
	answers := c.kept(c.build(&seq{kind: 'f', n: q.n, a: q, fn: pred, env: maps.Clone(c.env)}, kList))
	c.same(tBool, answers.t.elem())
	accepted := c.inMemory(answers)
	yes := c.kept(c.filtered(q, func(i int, _ local) { c.load(c.element(accepted, i)) }))
	no := c.kept(c.filtered(q, func(i int, _ local) { c.load(c.element(accepted, i)); c.op(opI32Eqz) }))
	c.load(yes)
	c.load(no)
	return must(c.ts.tuple([]*typ{yes.t, no.t}))
}
