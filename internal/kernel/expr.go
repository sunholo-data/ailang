package kernel

import (
	"fmt"
	"slices"
	"strings"

	"github.com/sunholo-data/ailang/internal/gen/stmt"
)

// expr leaves the value of e on the stack and returns its type.
func (c *gen) expr(e stmt.Expr) *typ {
	hint := c.hint
	c.hint = nil
	switch e := e.(type) {
	case stmt.LitInt:
		c.i64c(e.Value)
		return tInt
	case stmt.LitFloat:
		c.f64c(e.Value)
		return tFloat
	case stmt.LitString:
		c.i64c(int64(c.ts.text(e.Value)))
		return tString
	case stmt.LitBool:
		if e.Value {
			c.i32c(1)
		} else {
			c.i32c(0)
		}
		return tBool
	case stmt.LitUnit:
		return tUnit
	case stmt.VarRef:
		l := c.lookup(e.Name)
		if l.seq != nil {
			return c.build(l.seq, kList)
		}
		c.load(l)
		return l.t
	case stmt.BinOp:
		if e.Op == stmt.OpConcat {
			return c.concat(e.Left, e.Right, hint)
		}
		return c.binop(e.Op, e.Left, e.Right)
	case stmt.Cons:
		return c.cons(e.Head, e.Tail, hint)
	case stmt.UnOp:
		return c.unop(e)
	case stmt.IfExpr:
		c.want(e.Cond, tBool)
		c.open(opIf, blockVoid)
		c.hint = hint
		out := c.kept(c.expr(e.Then))
		c.op(opElse)
		c.hint = out.t
		out.t = c.ts.join(out.t, c.expr(e.Else))
		c.store(out)
		c.end()
		c.load(out)
		return out.t
	case stmt.Call:
		return c.call(c.callee(e.Func), e.Args, hint)
	case stmt.BuiltinCall:
		return c.builtin(e.Name, e.Args, hint)
	case stmt.FieldAccess:
		l := c.fieldOf(c.value(e.Record), e)
		c.load(l)
		return l.t
	case stmt.RecordLit:
		return c.record(nil, e.Fields, hint)
	case stmt.RecordUpdate:
		base := c.value(e.Base)
		if base.t.k != kRec {
			refuse("an update of %s", base.t)
		}
		return c.record(&base, e.Fields, base.t)
	case stmt.TupleLit:
		var elems []*typ
		for i, x := range e.Elems {
			c.hint = fieldType(hint, fmt.Sprint("_", i))
			elems = append(elems, c.expr(x))
		}
		return must(c.ts.tuple(elems))
	case stmt.ListLit:
		return c.listLit(e, hint)
	case stmt.ADTTagEq:
		c.isTag(c.value(e.Value), e.Tag)
		return tBool
	case stmt.ADTConstructor:
		return c.construct(e, hint)
	}
	refuse("%s", strings.TrimPrefix(fmt.Sprintf("%T", e), "stmt."))
	return nil
}

// absent is thrown where a pattern would use a field or element that no value
// has, because its type is not known: nothing here makes one, or the function is
// written again.
type absent struct{}

// guarded writes code that runs only after a test, which is where the lowering
// of a pattern puts what uses the parts of a value. If one is absent, the test
// never holds, and the code is replaced.
func (c *gen) guarded(write func()) {
	size, depth, env, lam, mark := len(c.b), c.depth, c.env, c.lam, c.mark
	defer func() {
		if r := recover(); r != nil {
			if _, ok := r.(absent); !ok {
				panic(r)
			}
			if c.lam != lam || c.mark != mark { // the test for it would lie nearer
				refuse("a field that no value has")
			}
			c.b, c.depth, c.env, c.hint = c.b[:size], depth, env, nil
			c.op(opUnreachable)
		}
	}()
	write()
}

// fieldOf is a record's field, or a constructor's, which e then names.
func (c *gen) fieldOf(v local, e stmt.FieldAccess) local {
	if v.t.k != kADT {
		return v.field(e.Field)
	}
	tag, ok := v.t.ctor(e.Ctor)
	for i := 0; ok && i < v.t.adt.arity[tag]; i++ {
		if e.Field == fmt.Sprint("_", i) {
			f := v.part(tag, i)
			if f.t.open != nil {
				panic(absent{})
			}
			return f
		}
	}
	refuse("%s has no field %s", v.t, e.Field)
	return local{}
}

func fieldType(t *typ, name string) *typ {
	if t != nil && t.k == kRec {
		for i, n := range t.names {
			if n == name {
				return t.elems[i]
			}
		}
	}
	return nil
}

// construct makes a value of a type with constructors. The type arguments come
// from the fields, and where those do not tell, as for None, from hint, or from
// where the value turned out to go when the function was written before.
func (c *gen) construct(e stmt.ADTConstructor, hint *typ) *typ {
	d, ok := c.ts.decls[canon(e.TypeModule, e.TypeName)].(stmt.ADTDecl)
	if !ok {
		refuse("the constructor %s", e.Tag)
	}
	at := slices.IndexFunc(d.Variants, func(v stmt.ADTVariant) bool { return v.Tag == e.Tag })
	if at < 0 || len(d.Variants[at].Fields) != len(e.Args) {
		refuse("the constructor %s", e.Tag)
	}
	if hint != nil && (hint.k != kADT || !hint.adt.is(e.TypeModule, e.TypeName)) {
		hint = nil
	}
	site := c.sites
	c.sites++
	params := make([]*typ, d.Params)
	if hint != nil {
		copy(params, hint.adt.args)
	}
	var args []local
	for i, a := range e.Args {
		if hint != nil {
			c.hint = hint.elems[hint.adt.place[at][i]]
		}
		args = append(args, c.value(a))
		if p := d.Variants[at].Param(i); p >= 0 {
			if params[p] == nil {
				params[p] = args[i].t
			}
			params[p] = c.ts.join(params[p], args[i].t)
		}
	}
	for p, t := range params {
		if t == nil {
			if t = c.f.learned[open{site, p}]; t == nil {
				t = openArg(site, p)
			}
			params[p] = t
		}
	}
	t := must(c.ts.adt(e.TypeModule, e.TypeName, d, params, 0))
	for i, a := range args {
		c.same(t.elems[t.adt.place[at][i]], a.t)
	}
	c.i32c(at)
	for k, x := range t.elems {
		if i := t.adt.fieldAt(at, k); i >= 0 {
			c.load(args[i])
		} else {
			c.zero(x) // a field that only others have
		}
	}
	return t
}

// zero leaves a value of type t on the stack that only sameFields reads.
func (c *gen) zero(t *typ) {
	for _, slot := range t.slots {
		switch slot {
		case i64:
			c.i64c(0)
		case f64:
			c.f64c(0)
		default:
			c.i32c(0)
		}
	}
}

// value puts e in a local, or finds the one it is in.
func (c *gen) value(e stmt.Expr) local {
	if v, ok := e.(stmt.VarRef); ok {
		if l := c.lookup(v.Name); l.seq == nil {
			c.hint = nil
			return l
		}
	}
	return c.kept(c.expr(e))
}

// record makes a record of base's fields, if there is a base, and fields. The
// fields are computed in the order they are written, and stored by name.
func (c *gen) record(base *local, fields []stmt.FieldInit, hint *typ) *typ {
	at := map[string]local{}
	if base != nil {
		for _, n := range base.t.names {
			at[n] = base.field(n)
		}
	}
	for _, f := range fields {
		c.hint = fieldType(hint, f.Name)
		at[f.Name] = c.value(f.Value)
	}
	types := map[string]*typ{}
	for n, l := range at {
		types[n] = l.t
	}
	t := must(c.ts.record(types))
	if base != nil {
		c.same(base.t, t)
	}
	for _, n := range t.names {
		c.load(at[n])
	}
	return t
}

func (c *gen) unop(e stmt.UnOp) *typ {
	switch e.Op {
	case stmt.OpNot:
		c.want(e.Operand, tBool)
		c.op(opI32Eqz)
		return tBool
	case stmt.OpBitNot:
		c.want(e.Operand, tInt)
		c.i64c(-1)
		c.op(opI64Xor)
		return tInt
	case stmt.OpNeg:
		t := c.expr(e.Operand)
		switch t {
		case tInt:
			c.i64c(-1)
			c.op(opI64Mul)
		case tFloat:
			c.op(opF64Neg)
		default:
			refuse("minus %s", t)
		}
		return t
	}
	refuse("a unary operator")
	return nil
}

var (
	intOps = map[stmt.BinOpKind]byte{
		stmt.OpAdd: opI64Add, stmt.OpSub: opI64Sub, stmt.OpMul: opI64Mul,
		stmt.OpBitAnd: opI64And, stmt.OpBitOr: 0x84, stmt.OpBitXor: opI64Xor,
	}
	intCompares = map[stmt.BinOpKind]byte{
		stmt.OpEq: opI64Eq, stmt.OpNeq: 0x52, stmt.OpLt: opI64LtS, stmt.OpGt: opI64GtS, stmt.OpLte: 0x57, stmt.OpGte: opI64GeS,
	}
	floatOps      = map[stmt.BinOpKind]byte{stmt.OpAdd: 0xa0, stmt.OpSub: 0xa1, stmt.OpMul: 0xa2, stmt.OpDiv: 0xa3}
	floatCompares = map[stmt.BinOpKind]byte{
		stmt.OpEq: 0x61, stmt.OpNeq: 0x62, stmt.OpLt: opF64Lt, stmt.OpGt: 0x64, stmt.OpLte: 0x65, stmt.OpGte: opF64Ge,
	}
	boolCompares = map[stmt.BinOpKind]byte{stmt.OpEq: opI32Eq, stmt.OpNeq: opI32Ne}
	shifts       = map[stmt.BinOpKind]byte{stmt.OpShl: opI64Shl, stmt.OpShr: opI64ShrS, stmt.OpUshr: opI64ShrU}
)

func (c *gen) binop(op stmt.BinOpKind, left, right stmt.Expr) *typ {
	if op == stmt.OpAnd || op == stmt.OpOr {
		c.want(left, tBool)
		c.open(opIf, i32)
		if op == stmt.OpOr {
			c.i32c(1)
		} else {
			c.guarded(func() { c.want(right, tBool) })
		}
		c.op(opElse)
		if op == stmt.OpOr {
			c.want(right, tBool)
		} else {
			c.i32c(0)
		}
		c.end()
		return tBool
	}
	t := c.expr(left)
	if t.k == kADT && len(t.slots) == 1 { // no fields: only the constructor counts
		if o, ok := boolCompares[op]; ok {
			c.want(right, t)
			c.op(o)
			return tBool
		}
	}
	if t == tString && (op == stmt.OpEq || op == stmt.OpNeq) {
		c.want(right, tString)
		c.host("sameString")
		if op == stmt.OpNeq {
			c.op(opI32Eqz)
		}
		return tBool
	}
	var ops, compares map[stmt.BinOpKind]byte
	switch t {
	case tInt:
		ops, compares = intOps, intCompares
	case tFloat:
		ops, compares = floatOps, floatCompares
	case tBool:
		compares = boolCompares
	default:
		refuse("an operator on %s", t)
	}
	if o, ok := compares[op]; ok {
		c.want(right, t)
		c.op(o)
		return tBool
	}
	if o, ok := ops[op]; ok {
		c.want(right, t)
		c.op(o)
		if op == stmt.OpBitAnd {
			// Or with zero changes nothing, but keeps wazero from joining the
			// and with a comparison to zero: it gets 0 < (a & b) wrong, on
			// arm64 and amd64 (wazero issue 2620, open on 2026-12-28).
			c.i64c(0)
			c.op(intOps[stmt.OpBitOr])
		}
		return t
	}
	c.same(tInt, t)
	switch op {
	case stmt.OpDiv, stmt.OpMod:
		c.divide(op, right)
	case stmt.OpShl, stmt.OpShr, stmt.OpUshr:
		c.shift(op, right)
	default:
		refuse("an operator on ints")
	}
	return tInt
}

// divide finishes left / right or left % right, with left on the stack.
//
// A remainder is left - left / right * right and not i64.rem_s, which wazero
// 1.12.0 compiles wrongly on arm64: when registers run out it can lose the
// quotient (wazero issue 2588, fixed after that release in 2508).
func (c *gen) divide(op stmt.BinOpKind, right stmt.Expr) {
	l, r := c.local(i64), c.local(i64)
	quotient := func() {
		c.get(l)
		c.get(r)
		c.op(opI64DivS)
	}
	if op == stmt.OpMod {
		div := quotient
		quotient = func() {
			c.get(l)
			div()
			c.get(r)
			c.op(opI64Mul, opI64Sub)
		}
	}
	c.set(l)
	c.want(right, tInt)
	c.set(r)
	if safeDivisor(right) {
		quotient()
		return
	}
	c.get(r)
	c.op(opI64Eqz)
	c.fail(trapFault)
	// MinInt64 / -1 traps in WebAssembly and wraps in AILANG, as 0 - x does.
	c.get(r)
	c.i64c(-1)
	c.op(opI64Eq)
	c.open(opIf, i64)
	c.i64c(0)
	if op == stmt.OpDiv {
		c.get(l)
		c.op(opI64Sub)
	}
	c.op(opElse)
	quotient()
	c.end()
}

func safeDivisor(e stmt.Expr) bool {
	k, ok := e.(stmt.LitInt)
	return ok && k.Value != 0 && k.Value != -1
}

func safeShift(e stmt.Expr) bool {
	k, ok := e.(stmt.LitInt)
	return ok && k.Value >= 0 && k.Value < 64
}

// shift finishes a shift with the left side on the stack. WebAssembly uses only
// the low 6 bits of the amount; AILANG shifts everything out.
func (c *gen) shift(op stmt.BinOpKind, right stmt.Expr) {
	if safeShift(right) {
		c.want(right, tInt)
		c.op(shifts[op])
		return
	}
	l, r := c.local(i64), c.local(i64)
	c.set(l)
	c.want(right, tInt)
	c.tee(r)
	c.i64c(0)
	c.op(opI64LtS)
	c.fail(trapFault)
	c.get(r)
	c.i64c(63)
	c.op(opI64GtS)
	c.open(opIf, i64)
	if op == stmt.OpShr {
		c.get(l)
		c.i64c(63)
		c.op(opI64ShrS)
	} else {
		c.i64c(0)
	}
	c.op(opElse)
	c.get(l)
	c.get(r)
	c.op(shifts[op])
	c.end()
}

// pass leaves argument i of a call of g on the stack, whose slots start at at,
// without those that g leaves out. Handing on a parameter does not read it.
func (c *gen) pass(e stmt.Expr, g *fn, i, at int) {
	t := g.params[i]
	var l local
	if v, ok := e.(stmt.VarRef); ok {
		l = c.env[v.Name]
	}
	if l.t != t || l.seq != nil || l.late != nil {
		c.want(e, t)
		if len(g.thin) == 0 {
			return
		}
		l = c.kept(t)
	}
	for k := range t.slots {
		if g.thin[at+k] {
			continue
		}
		if slot, ok := c.paramSlot(l.i + k); ok && !c.f.thin[slot] {
			c.f.passed = append(c.f.passed, pass{slot, at + k, g.name})
			c.buf.get(l.i + k)
			continue
		}
		c.get(l.i + k)
	}
}

// call writes a call that is not a self tail call.
func (c *gen) call(name string, args []stmt.Expr, hint *typ) *typ {
	if t := c.library(name, args, hint); t != nil {
		return t
	}
	g := c.find(name)
	if g == nil {
		refuse("calls %s", name)
	}
	c.arity(g, args)
	at := 0
	for i, a := range args {
		c.pass(a, g, i, at)
		at += len(g.params[i].slots)
	}
	c.f.calls[name] = true
	if name == c.f.name {
		c.f.loops = true
	}
	if g.res.seqs > 0 {
		c.grew++ // the result
	}
	frames := 1 + framesInPlace*c.inPlace
	c.gget(gDepth)
	if frames > 1 {
		c.i32c(frames - 1)
		c.op(opI32Add)
	}
	c.gget(gLimit)
	c.op(opI32GtS)
	c.fail(trapLimit)
	c.gget(gDepth)
	c.i32c(frames)
	c.op(opI32Add)
	c.gset(gDepth)
	c.op(opCall)
	c.u(len(hostFuncs) + g.idx)
	c.gget(gDepth)
	c.i32c(frames)
	c.op(opI32Sub)
	c.gset(gDepth)
	return g.res
}
