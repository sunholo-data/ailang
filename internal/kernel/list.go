package kernel

import (
	"maps"

	"github.com/sunholo-data/ailang/internal/gen/stmt"
)

// seq is a list that a loop can take its elements from: one in memory, or a
// range, map or zip that is not built. Computing an element of one that is not
// built never fails, so it does not matter when, or whether, that happens.
type seq struct {
	kind byte // 'm'emory, 'r'ange, 'f'unction of a, 'z'ip of a and b
	n    int  // i64 local: how many elements
	lo   int  // i64 local: the first of a range
	mem  local
	fn   stmt.Lambda
	env  map[string]local // what fn sees
	a, b *seq
}

// lazy returns the list e when it is a range, map or zip, or a temporary that
// holds one, and nil when it is anything else.
func (c *gen) lazy(e stmt.Expr) *seq {
	switch e := e.(type) {
	case stmt.VarRef:
		return c.env[e.Name].seq
	case stmt.Call:
		return c.listForm(c.callee(e.Func), e.Args)
	case stmt.BuiltinCall:
		return c.listForm(builtinNames[e.Name], e.Args)
	}
	return nil
}

func (c *gen) listForm(name string, args []stmt.Expr) *seq {
	if name == "std/list.zipWith" && len(args) == 3 {
		return c.mapped(c.lambda(args[0], 2), func() *seq { return c.zip(args[1], args[2]) })
	}
	if len(args) != 2 {
		return nil
	}
	switch name {
	case "std/list.range":
		q := &seq{kind: 'r', lo: c.local(i64), n: c.local(i64)}
		hi := c.local(i64)
		c.want(args[0], tInt)
		c.set(q.lo)
		c.want(args[1], tInt)
		c.set(hi)
		c.get(hi)
		c.get(q.lo)
		c.op(opI64Sub)
		c.i64c(0)
		c.get(hi)
		c.get(q.lo)
		c.op(opI64GtS, opSelect)
		c.tee(q.n)
		c.i64c(0)
		c.op(opI64LtS) // more than an int can count
		c.fail(trapLimit)
		return q
	case "std/list.map":
		return c.mapped(c.lambda(args[0], 1), func() *seq { return c.seq(args[1]) })
	case "std/list.zip":
		return c.zip(args[0], args[1])
	}
	return nil
}

// mapped is f of the elements of list. f may take a pair as two arguments.
func (c *gen) mapped(f stmt.Lambda, list func() *seq) *seq {
	a := list()
	q := &seq{kind: 'f', n: a.n, a: a, fn: f, env: maps.Clone(c.env)}
	if !c.total(f) {
		// Every element is computed, also one that nothing asks for: zip with
		// a shorter list would leave out an element that fails.
		return c.inMemory(c.kept(c.build(q, kList)))
	}
	return q
}

func (c *gen) zip(left, right stmt.Expr) *seq {
	a, b := c.seq(left), c.seq(right)
	q := &seq{kind: 'z', n: c.local(i64), a: a, b: b}
	c.get(a.n)
	c.get(b.n)
	c.get(a.n)
	c.get(b.n)
	c.op(opI64LtS, opSelect)
	c.set(q.n)
	return q
}

// seq is lazy for any list or array.
func (c *gen) seq(e stmt.Expr) *seq {
	if q := c.lazy(e); q != nil {
		return q
	}
	return c.inMemory(c.sequence(e))
}

func (c *gen) inMemory(l local) *seq {
	q := &seq{kind: 'm', mem: l, n: c.local(i64)}
	c.get(l.i + 1)
	c.op(opI64ExtendU)
	c.set(q.n)
	return q
}

func (c *gen) sequence(e stmt.Expr) local {
	l := c.value(e)
	if !l.t.isSeq() {
		refuse("%s is not a list", l.t)
	}
	return l
}

// lambda is the function argument e. A named function gets a lambda around it.
func (c *gen) lambda(e stmt.Expr, params int) stmt.Lambda {
	f, ok := e.(stmt.Lambda)
	if !ok {
		c.callee(e) // refuses all but a name
		var args []stmt.Expr
		for i := range params {
			name := []string{"$a", "$b"}[i]
			f.Params = append(f.Params, stmt.Param{Name: name})
			args = append(args, stmt.VarRef{Name: name})
		}
		f.Return = stmt.Call{Func: e, Args: args}
	}
	if f.FrameMode != nil { // inline has no frame to hold it
		refuse("a function argument that declares a budget or an effect mode")
	}
	if len(f.Params) != params {
		refuse("a function argument with %d parameters", len(f.Params))
	}
	return f
}

// inline writes f's body in place and returns the local that gets its result.
func (c *gen) inline(f stmt.Lambda, env map[string]local, args ...local) local {
	if c.lambdas++; c.lambdas > 500 {
		refuse("it is too large")
	}
	outer, lam, res := c.env, c.lam, c.lamRes
	c.env, c.lamRes = maps.Clone(env), &local{}
	for i, p := range f.Params {
		c.env[p.Name] = args[i]
	}
	c.lam = c.open(opBlock, blockVoid)
	c.stmts(f.Body)
	if f.Return != nil {
		c.ret(f.Return)
	}
	c.op(opUnreachable)
	c.end()
	out := *c.lamRes
	if out.t == nil {
		refuse("a function argument without a result")
	}
	c.env, c.lam, c.lamRes = outer, lam, res
	return out
}

// element computes element i of q.
func (c *gen) element(q *seq, i int) local {
	switch q.kind {
	case 'm':
		return c.fetch(q.mem, func() { c.get(i) })
	case 'r':
		c.get(q.lo)
		c.get(i)
		c.op(opI64Add)
		return c.kept(tInt)
	case 'z':
		a, b := c.element(q.a, i), c.element(q.b, i)
		t := must(c.ts.tuple([]*typ{a.t, b.t}))
		c.load(a)
		c.load(b)
		return c.kept(t)
	}
	x := c.element(q.a, i)
	if len(q.fn.Params) == 2 {
		return c.inline(q.fn, q.env, x.field("_0"), x.field("_1"))
	}
	return c.inline(q.fn, q.env, x)
}

var loadOps = map[byte]byte{i64: 0x29, f64: 0x2b, i32: 0x28}
var storeOps = map[byte]byte{i64: 0x37, f64: 0x39, i32: 0x36}

// fetch reads the element of l whose index the i64 that index pushes gives.
func (c *gen) fetch(l local, index func()) local {
	at, out := c.local(i32), c.fresh(l.t.elem())
	c.get(l.i)
	index()
	c.op(opI32Wrap)
	c.i32c(out.t.stride())
	c.op(opI32Mul, opI32Add)
	c.set(at)
	for i, slot := range out.t.slots {
		c.get(at)
		c.op(loadOps[slot], 2)
		c.u(8 * i)
		c.set(out.i + i)
	}
	return out
}

// put writes v at the address in the local at, and moves at on.
func (c *gen) put(at int, v local) {
	for i, slot := range v.t.slots {
		c.get(at)
		c.get(v.i + i)
		c.op(storeOps[slot], 2)
		c.u(8 * i)
	}
	c.get(at)
	c.i32c(v.t.stride())
	c.op(opI32Add)
	c.set(at)
}

// alloc makes room for as many elements as the i64 local n says, and sets the
// local at to the first one.
func (c *gen) alloc(n int, t *typ, at int) local {
	c.grew++
	out, need := c.fresh(t), c.local(i64)
	stride := t.elem().stride()
	c.get(n)
	c.i64c(int64((1 << 32) / stride))
	c.op(opI64GtU)
	c.fail(trapLimit)
	c.gget(gHP)
	c.tee(out.i)
	c.tee(at)
	c.op(opI64ExtendU)
	c.get(n)
	c.i64c(int64(stride))
	c.op(opI64Mul, opI64Add)
	c.tee(need)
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
	c.get(need)
	c.op(opI32Wrap)
	c.gset(gHP)
	c.get(n)
	c.op(opI32Wrap)
	c.set(out.i + 1)
	return out
}

func (c *gen) memBytes() {
	c.op(opMemSize, 0, opI64ExtendU)
	c.i64c(16)
	c.op(opI64Shl)
}

// aside writes a loop body to a buffer of its own, for each to insert. The body
// is needed first where it decides what comes before the loop.
func (c *gen) aside(body func()) (code []byte, grew bool) {
	outer, before := c.buf, c.grew
	c.buf = buf{}
	c.depth += 2 // the block and loop of each
	body()
	c.depth -= 2
	code = c.b
	c.buf = outer
	return code, c.grew > before
}

// each runs body for every i below q.n.
func (c *gen) each(q *seq, i int, body []byte) {
	c.f.loops = true
	c.i64c(0)
	c.set(i)
	done := c.open(opBlock, blockVoid)
	top := c.open(opLoop, blockVoid)
	c.poll()
	c.get(i)
	c.get(q.n)
	c.op(opI64GeS)
	c.br(opBrIf, done)
	c.op(body...)
	c.get(i)
	c.i64c(1)
	c.op(opI64Add)
	c.set(i)
	c.br(opBr, top)
	c.end()
	c.end()
}

// build leaves q on the stack as a list or array in memory. The two look the
// same there.
func (c *gen) build(q *seq, k kind) *typ {
	if q.kind == 'm' {
		c.load(q.mem)
		return must(c.ts.seq(k, q.mem.t.elem()))
	}
	i, at, free := c.local(i64), c.local(i32), c.local(i32)
	var elem local
	body, grew := c.aside(func() {
		elem = c.element(q, i)
		c.put(at, elem)
	})
	t := must(c.ts.seq(k, elem.t))
	out := c.alloc(q.n, t, at)
	c.each(q, i, c.freeing(body, free, grew))
	c.load(out)
	return t
}

// freeing sets free to the end of memory before a loop, and gives back after
// each turn of body what that took.
func (c *gen) freeing(body []byte, free int, grew bool) []byte {
	if !grew {
		return body
	}
	c.gget(gHP)
	c.set(free)
	var end buf
	end.get(free)
	end.gset(gHP)
	return append(body, end.b...)
}

func (c *gen) listLit(elems []stmt.Expr) *typ {
	if len(elems) == 0 {
		refuse("an empty list") // its type is not known here
	}
	vs := make([]local, len(elems))
	for i, x := range elems {
		vs[i] = c.value(x)
		c.same(vs[0].t, vs[i].t)
	}
	n, at := c.local(i64), c.local(i32)
	c.i64c(int64(len(vs)))
	c.set(n)
	out := c.alloc(n, must(c.ts.seq(kList, vs[0].t)), at)
	for _, v := range vs {
		c.put(at, v)
	}
	c.load(out)
	return out.t
}

func (c *gen) index(list, index stmt.Expr) *typ {
	l := c.sequence(list)
	c.want(index, tInt)
	i := c.kept(tInt)
	c.get(i.i)
	c.get(l.i + 1)
	c.op(opI64ExtendU, opI64GeU) // unsigned: a negative index is out of range too
	c.fail(trapFault)
	out := c.fetch(l, func() { c.get(i.i) })
	c.load(out)
	return out.t
}

// tail is a list without its first elements. It is a view: nothing is copied.
func (c *gen) tail(list, count stmt.Expr) *typ {
	l := c.sequence(list)
	k, ok := count.(stmt.LitInt)
	if !ok || k.Value < 0 || k.Value > 1000 {
		refuse("a list tail of computed length")
	}
	c.i32c(int(k.Value))
	c.get(l.i + 1)
	c.op(opI32GtS + 1) // gt_u
	c.fail(trapFault)
	c.get(l.i)
	c.i32c(int(k.Value) * l.t.elem().stride())
	c.op(opI32Add)
	c.get(l.i + 1)
	c.i32c(int(k.Value))
	c.op(opI32Sub)
	return l.t
}

func (c *gen) fold(step, init, list stmt.Expr) *typ {
	f := c.lambda(step, 2)
	acc := c.kept(c.expr(init))
	q := c.seq(list)
	i, free := c.local(i64), c.local(i32)
	body, grew := c.aside(func() {
		r := c.inline(f, c.env, acc, c.element(q, i))
		c.same(acc.t, r.t)
		c.load(r)
		c.store(acc)
		if acc.t.seqs > 0 {
			c.compact(acc.inner(), free)
		}
	})
	if acc.t.seqs > 0 {
		c.gget(gHP)
		c.set(free)
	} else {
		body = c.freeing(body, free, grew)
	}
	c.each(q, i, body)
	c.load(acc)
	return acc.t
}

func (c *gen) mapAccum(step, init, list stmt.Expr) *typ {
	f := c.lambda(step, 2)
	st := c.kept(c.expr(init))
	if st.t.seqs > 0 {
		refuse("mapAccumL with a list in its state")
	}
	q := c.seq(list)
	i, at, free := c.local(i64), c.local(i32), c.local(i32)
	var elem *typ
	body, grew := c.aside(func() {
		r := c.inline(f, c.env, st, c.element(q, i))
		if !r.t.isTuple() || len(r.t.elems) != 2 {
			refuse("a mapAccumL step that returns %s", r.t)
		}
		c.same(st.t, r.field("_1").t)
		c.load(r.field("_1"))
		c.store(st)
		elem = r.field("_0").t
		c.put(at, r.field("_0"))
	})
	out := c.alloc(q.n, must(c.ts.seq(kList, elem)), at)
	c.each(q, i, c.freeing(body, free, grew))
	c.load(out)
	c.load(st)
	return must(c.ts.tuple([]*typ{out.t, st.t}))
}
