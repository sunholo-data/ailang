package kernel

import (
	"fmt"
	"maps"
	"sort"
	"strings"

	"github.com/sunholo-data/ailang/internal/bytecode"
	"github.com/sunholo-data/ailang/internal/gen/stmt"
)

// fn is one function: its signature, and what compiling it found out.
type fn struct {
	name   string
	fd     *stmt.FuncDecl
	params []*typ
	res    *typ
	idx    int // in the module

	code  []byte
	calls map[string]bool // functions it calls
	tails map[string]bool // those it calls in tail position
	loops bool            // it has a loop or calls itself
	heavy bool            // it, or something it calls, loops
	grows bool            // it takes memory of its own
	plain bool            // neither it nor its result needs memory
	moves int             // the parameter its self tail calls replace, or -1
}

// refusal is why a function is not compiled. It is thrown inside this package.
type refusal string

func refuse(format string, a ...any) { panic(refusal(fmt.Sprintf(format, a...))) }

func must(t *typ, err error) *typ {
	if err != nil {
		refuse("%s", err)
	}
	return t
}

// selectFuncs compiles every eligible function of p that keep accepts, sorted by
// name, and says why the others are not eligible.
func selectFuncs(p *stmt.Program, keep func(name string) bool, adts func(module, name string) *bytecode.ADTType) ([]*fn, map[string]string) {
	ts, all, why := newTypeSet(p, adts), map[string]*fn{}, map[string]string{}
	for i := range p.FuncDecls {
		fd := &p.FuncDecls[i]
		name := canon(fd.Module, fd.Name)
		if !keep(name) || intrinsic[name] || isMaths(name) {
			continue
		}
		f := &fn{name: name, fd: fd, moves: -1}
		if err := f.signature(ts); err != nil {
			why[name] = err.Error()
			continue
		}
		all[name] = f
	}
	drop := func(f *fn, err error) {
		why[f.name] = err.Error()
		delete(all, f.name)
	}
	for _, f := range sorted(all) {
		if err := compileFunc(ts, all, f); err != nil {
			drop(f, err)
		}
	}
	// What calls a refused function is refused. So is a tail call that can come
	// back: the VM replaces the frame, and a WebAssembly call would add one.
	for changed := true; changed; {
		changed = false
		for _, f := range sorted(all) {
			for _, callee := range sortedKeys(f.calls) {
				if all[callee] == nil {
					drop(f, fmt.Errorf("line %d: calls %s", f.fd.Line, callee))
				} else if f.tails[callee] && reaches(all, callee, f.name, map[string]bool{}) {
					drop(f, fmt.Errorf("line %d: %s and %s call each other in tail position", f.fd.Line, f.name, callee))
				} else {
					continue
				}
				changed = true
				break
			}
		}
	}
	fs := sorted(all)
	for i, f := range fs {
		f.idx, f.heavy = i, f.loops
		f.plain = !f.grows && f.res.seqs == 0
	}
	for changed := true; changed; {
		changed = false
		for _, f := range fs {
			for callee := range f.calls {
				if all[callee].heavy && !f.heavy {
					f.heavy, changed = true, true
				}
			}
		}
	}
	for _, f := range fs {
		if err := compileFunc(ts, all, f); err != nil {
			panic(fmt.Sprintf("kernel: %s compiled once and then not: %v", f.name, err))
		}
	}
	return fs, why
}

func sorted(all map[string]*fn) []*fn {
	fs := make([]*fn, 0, len(all))
	for _, f := range all {
		fs = append(fs, f)
	}
	sort.Slice(fs, func(i, j int) bool { return fs[i].name < fs[j].name })
	return fs
}

func sortedKeys[V any](m map[string]V) []string {
	var ks []string
	for k := range m {
		ks = append(ks, k)
	}
	sort.Strings(ks)
	return ks
}

func reaches(all map[string]*fn, from, to string, seen map[string]bool) bool {
	f := all[from]
	if from == to || f == nil || seen[from] {
		return from == to
	}
	seen[from] = true
	for callee := range f.calls {
		if reaches(all, callee, to, seen) {
			return true
		}
	}
	return false
}

func (f *fn) signature(ts *typeSet) (err error) {
	fd := f.fd
	switch {
	case fd.LowerError != "" || fd.StubSignature:
		return fmt.Errorf("it does not lower to bytecode")
	case fd.Value:
		return fmt.Errorf("it is a value, not a function")
	case fd.FrameMode != nil:
		return fmt.Errorf("it declares a budget or an effect mode")
	}
	if f.res, err = ts.resolve(fd.Module, fd.ReturnType, 0); err != nil {
		return fmt.Errorf("it returns %w", err)
	}
	width := 0
	for _, p := range fd.Params {
		t, err := ts.resolve(fd.Module, p.Type, 0)
		if err != nil {
			return fmt.Errorf("parameter %s is %w", p.Name, err)
		}
		f.params, width = append(f.params, t), width+len(t.slots)
	}
	if width > 4*maxWidth {
		return fmt.Errorf("its parameters hold %d numbers", width)
	}
	return nil
}

// local is a value in WebAssembly locals: t.slots of them, starting at i.
type local struct {
	t    *typ
	i    int
	seq  *seq   // instead, a list not built yet
	late *local // instead, a variable that is assigned later
}

func (l local) field(name string) local {
	if l.t.k == kRec || l.t.k == kADT {
		at := l.i
		if l.t.k == kADT {
			at++ // the constructor
		}
		for i, n := range l.t.names {
			if n == name {
				return local{t: l.t.elems[i], i: at}
			}
			at += len(l.t.elems[i].slots)
		}
	}
	refuse("%s has no field %s", l.t, name)
	return local{}
}

// inner is the one list or array inside l.
func (l local) inner() local {
	for l.t.k == kRec {
		for i, e := range l.t.elems {
			if e.seqs > 0 {
				l = l.field(l.t.names[i])
				break
			}
		}
	}
	return l
}

// gen writes the body of one function.
type gen struct {
	buf
	ts      *typeSet
	all     map[string]*fn
	f       *fn
	env     map[string]local
	locals  []byte // types of the locals after the parameters
	np      int    // slots of the parameters
	depth   int    // open blocks
	start   int    // the block a self tail call goes back to
	base    int    // local: gHP at entry
	lam     int    // the block of the enclosing lambda, 0 outside one
	lamRes  *local // where that lambda's result goes
	grew    int    // how often code that takes memory was written
	lambdas int    // lambdas written, to bound the size of the code
	line    int
}

func compileFunc(ts *typeSet, all map[string]*fn, f *fn) (err error) {
	c := &gen{ts: ts, all: all, f: f, env: map[string]local{}, line: f.fd.Line}
	defer func() {
		if r := recover(); r != nil {
			why, ok := r.(refusal)
			if !ok {
				panic(r)
			}
			err = fmt.Errorf("line %d: %s", c.line, string(why))
		}
	}()
	f.calls, f.tails = map[string]bool{}, map[string]bool{}
	for i, p := range f.fd.Params {
		c.env[p.Name] = local{t: f.params[i], i: c.np}
		c.np += len(f.params[i].slots)
	}
	if !f.plain {
		c.base = c.local(i32)
		c.gget(gHP)
		c.set(c.base)
	}
	c.start = c.open(opLoop, blockVoid)
	c.poll()
	c.stmts(f.fd.Body)
	if f.fd.Return != nil {
		c.ret(f.fd.Return)
	}
	c.end()
	c.op(opUnreachable, opEnd)
	if len(c.locals) > 20_000 || len(c.b) > 1<<20 {
		refuse("it is too large")
	}
	f.grows = c.grew > 0
	var out buf
	out.u(len(c.locals))
	for _, t := range c.locals {
		out.op(1, t)
	}
	out.op(c.b...)
	f.code = out.b
	return nil
}

func (c *gen) local(slots ...byte) int {
	i := c.np + len(c.locals)
	c.locals = append(c.locals, slots...)
	return i
}
func (c *gen) fresh(t *typ) local { return local{t: t, i: c.local(t.slots...)} }

func (c *gen) open(op, result byte) int {
	c.op(op, result)
	c.depth++
	return c.depth
}
func (c *gen) end()               { c.op(opEnd); c.depth-- }
func (c *gen) br(op byte, to int) { c.op(op); c.u(c.depth - to) }

// store takes a value off the stack, and load puts one on it.
func (c *gen) store(l local) {
	for i := len(l.t.slots) - 1; i >= 0; i-- {
		c.set(l.i + i)
	}
}
func (c *gen) load(l local) {
	for i := range l.t.slots {
		c.get(l.i + i)
	}
}

// fail traps when the i32 on the stack is not zero.
func (c *gen) fail(why int) {
	c.open(opIf, blockVoid)
	c.i32c(why)
	c.gset(gCode)
	c.i32c(c.line)
	c.gset(gSite)
	c.op(opUnreachable)
	c.end()
}

// pollEvery is how many loop turns and calls pass between two trips to Go. A
// power of two.
const pollEvery = 1 << 16

func (c *gen) poll() {
	c.gget(gTick)
	c.i64c(1)
	c.op(opI64Add)
	c.gset(gTick)
	c.gget(gTick)
	c.i64c(pollEvery - 1)
	c.op(opI64And, opI64Eqz)
	c.open(opIf, blockVoid)
	c.host("poll")
	c.fail(trapStop)
	c.end()
}

func (c *gen) host(name string) {
	for i, h := range hostFuncs {
		if h.name == name {
			c.op(opCall)
			c.u(i)
			return
		}
	}
	panic("kernel: no host function " + name)
}

// lookup finds a variable that has a value.
func (c *gen) lookup(name string) local {
	l, ok := c.env[name]
	if l.late != nil {
		l = *l.late
	}
	if !ok || l.t == nil && l.seq == nil {
		refuse("%s is not a local value", name)
	}
	return l
}

func (c *gen) stmts(ss []stmt.Stmt) {
	for _, s := range ss {
		switch s := s.(type) {
		case stmt.VarDecl:
			c.at(s.Line)
			switch {
			case len(s.RecGroup) > 0:
				refuse("a local recursive function")
			case s.Value == nil || s.Value == stmt.Expr(stmt.LitUnit{}):
				// A place for the result of a match, assigned in its arms.
				c.env[s.Name] = local{late: &local{}}
			default:
				c.declare(s.Name, s.Value)
			}
		case stmt.AssignStmt:
			c.at(s.Line)
			late := c.env[s.Name].late
			if l := c.env[s.Name]; late == nil && l.t != nil && strings.HasPrefix(s.Name, "$matched") {
				late = &l // set to false first, so it has a local of its own
			}
			if late == nil {
				refuse("assignment to %s", s.Name)
			}
			t := c.expr(s.Value)
			if late.t == nil {
				*late = c.fresh(t)
			}
			c.same(late.t, t)
			c.store(*late)
		case stmt.IfStmt:
			c.at(s.Line)
			outer := c.env
			// The last arm of a match has no condition.
			if k, ok := s.Cond.(stmt.LitBool); ok && k.Value {
				c.env = maps.Clone(outer)
				c.stmts(s.Then)
				c.env = outer
				continue
			}
			c.want(s.Cond, tBool)
			c.open(opIf, blockVoid)
			c.env = maps.Clone(outer)
			c.stmts(s.Then)
			c.op(opElse)
			c.env = maps.Clone(outer)
			c.stmts(s.Else)
			c.env = outer
			c.end()
		case stmt.SwitchStmt:
			c.at(s.Line)
			c.cases(c.value(s.Scrutinee), s.Cases, s.Default)
		case stmt.ReturnStmt:
			c.at(s.Line)
			c.ret(s.Value)
		case stmt.MatchFail:
			c.at(s.Line)
			c.i32c(1)
			c.fail(trapFault)
			c.op(opUnreachable)
		default:
			refuse("%s", strings.TrimPrefix(fmt.Sprintf("%T", s), "stmt."))
		}
	}
}

// cases runs the first of cs that v fits, or else other.
func (c *gen) cases(v local, cs []stmt.SwitchCase, other []stmt.Stmt) {
	outer := c.env
	c.env = maps.Clone(outer)
	defer func() { c.env = outer }()
	if len(cs) == 0 {
		c.stmts(other)
		return
	}
	c.isTag(v, cs[0].Tag)
	c.open(opIf, blockVoid)
	for _, b := range cs[0].Bindings {
		c.env[b.Name] = v.field(fmt.Sprint("_", b.FieldIndex))
	}
	c.stmts(cs[0].Body)
	c.op(opElse)
	c.env = maps.Clone(outer)
	c.cases(v, cs[1:], other)
	c.end()
}

// isTag leaves on the stack whether tag made v.
func (c *gen) isTag(v local, tag string) {
	i, ok := v.t.ctor(tag)
	if !ok {
		refuse("%s has no constructor %s", v.t, tag)
	}
	c.get(v.i)
	c.i32c(i)
	c.op(opI32Eq)
}

func (c *gen) at(line int) {
	if line > 0 {
		c.line = line
	}
}

// declare binds name. A list that only a temporary holds is used once, so it
// need not be built.
func (c *gen) declare(name string, value stmt.Expr) {
	q := c.lazy(value)
	switch {
	case q == nil:
		c.env[name] = c.value(value)
	case strings.HasPrefix(name, "$tmp"):
		c.env[name] = local{seq: q}
	default:
		c.env[name] = c.kept(c.build(q, kList))
	}
}

func (c *gen) same(want, got *typ) {
	if want != got {
		refuse("expected %s, got %s", want, got)
	}
}

func (c *gen) want(e stmt.Expr, t *typ) { c.same(t, c.expr(e)) }

// callee names the function a call goes to.
func (c *gen) callee(e stmt.Expr) string {
	switch e := e.(type) {
	case stmt.VarRef:
		if _, ok := c.env[e.Name]; ok {
			refuse("call of the local function %s", e.Name)
		}
		return canon(c.f.fd.Module, e.Name)
	case stmt.GlobalRef:
		return canon(e.Module, e.Name)
	}
	refuse("call of a computed function")
	return ""
}

func (c *gen) ret(e stmt.Expr) {
	if x, ok := e.(stmt.IfExpr); ok {
		c.want(x.Cond, tBool)
		c.open(opIf, blockVoid)
		c.ret(x.Then)
		c.op(opElse)
		c.ret(x.Else)
		c.end()
		return
	}
	if c.lam != 0 {
		t := c.expr(e)
		if c.lamRes.t == nil {
			*c.lamRes = c.fresh(t)
		}
		c.same(c.lamRes.t, t)
		c.store(*c.lamRes)
		c.br(opBr, c.lam)
		return
	}
	if x, ok := e.(stmt.Call); ok {
		name := c.callee(x.Func)
		if name == c.f.name {
			c.selfTail(x.Args)
			return
		}
		c.f.tails[name] = true
	}
	c.want(e, c.f.res)
	c.release(c.f.res)
	c.op(opReturn)
}

// release frees what this call took from memory, except the list or array in
// the value on the stack.
func (c *gen) release(t *typ) {
	if c.f.plain {
		return
	}
	if t.seqs == 0 {
		c.get(c.base)
		c.gset(gHP)
		return
	}
	l := c.kept(t)
	c.compact(l.inner(), c.base)
	c.load(l)
}

// kept moves the value on the stack to a new local.
func (c *gen) kept(t *typ) local {
	l := c.fresh(t)
	c.store(l)
	return l
}

// compact frees everything from the address in mark on, except l. It moves l
// down when the space below it is at least its own size: each byte moved then
// frees one, and never more than half of the memory is waste.
func (c *gen) compact(l local, mark int) {
	size := c.local(i32)
	c.get(l.i + 1)
	c.i32c(l.t.elem().stride())
	c.op(opI32Mul)
	c.set(size)
	c.get(l.i)
	c.get(mark)
	c.op(opI32GeU)
	c.open(opIf, blockVoid)
	c.get(l.i)
	c.get(mark)
	c.op(opI32Sub)
	c.get(size)
	c.op(opI32GeU)
	c.open(opIf, blockVoid)
	c.get(mark)
	c.get(l.i)
	c.get(size)
	c.op(0xfc, 10, 0, 0) // memory.copy
	c.get(mark)
	c.set(l.i)
	c.end()
	c.get(l.i)
	c.get(size)
	c.op(opI32Add)
	c.gset(gHP)
	c.op(opElse) // l is older than mark
	c.get(mark)
	c.gset(gHP)
	c.end()
}

// selfTail goes back to the start with new arguments. Only one parameter that
// holds a list may ever change: the memory of two could not both be compacted.
func (c *gen) selfTail(args []stmt.Expr) {
	c.f.loops = true
	c.arity(c.f, args)
	next := make([]local, len(args))
	for i, a := range args {
		param := c.param(i)
		c.want(a, param.t)
		next[i] = c.kept(param.t)
		if param.t.seqs == 0 {
			continue
		}
		if v, ok := a.(stmt.VarRef); ok {
			if l := c.env[v.Name]; l.t != nil && l.i == param.i {
				continue
			}
		}
		if c.f.moves >= 0 && c.f.moves != i {
			refuse("a tail call that replaces two lists")
		}
		c.f.moves = i
	}
	if !c.f.plain {
		if c.f.moves >= 0 {
			c.compact(next[c.f.moves].inner(), c.base)
		} else {
			c.get(c.base)
			c.gset(gHP)
		}
	}
	for i, l := range next {
		c.load(l)
		c.store(c.param(i))
	}
	c.br(opBr, c.start)
}

func (c *gen) param(i int) local {
	at := 0
	for _, t := range c.f.params[:i] {
		at += len(t.slots)
	}
	return local{t: c.f.params[i], i: at}
}

func (c *gen) arity(f *fn, args []stmt.Expr) {
	if len(args) != len(f.params) {
		refuse("%s with %d of %d arguments", f.name, len(args), len(f.params))
	}
}
