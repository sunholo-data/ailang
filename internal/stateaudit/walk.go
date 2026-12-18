package stateaudit

import (
	"sort"

	"github.com/sunholo-data/ailang/internal/core"
)

// The walker visits typed Core once and records what the rules need:
// attributed field accesses and how each is used, every record construction
// and update with the value written to each field, every call of a top-level
// function, and every match. ANF lowering let-binds each access to a
// temporary (`let $t1 = st.mode in …`, V18), so a use is found by following
// the temporary through a scoped environment.

// bindKind says what a let-bound or parameter name stands for.
type bindKind int

const (
	bindOther   bindKind = iota
	bindAccess           // a field access: let t = base.field
	bindNot              // the negation of a bool field access
	bindParam            // a parameter of the enclosing top-level function
	bindTopFunc          // a top-level function of the module
)

type binding struct {
	kind bindKind
	acc  *access // bindAccess, bindNot
	fn   string  // bindParam
	idx  int     // bindParam
}

// env is a persistent scope: binding a name never changes an outer scope.
type env struct {
	name string
	b    *binding
	next *env
}

func (e *env) lookup(name string) *binding {
	for ; e != nil; e = e.next {
		if e.name == name {
			return e.b
		}
	}
	return nil
}

// fact is a guard established by an enclosing `if`: base.field == val.
type fact struct {
	base, field string
	val         bool
}

// ctx is the walker's position: scope, guard facts, enclosing match arms.
type ctx struct {
	env   *env
	facts []fact
	arms  []string
}

// bind returns c with name bound to b, dropping the guard facts on a base
// the new binding shadows.
func (c ctx) bind(name string, b *binding) ctx {
	if b == nil {
		b = &binding{}
	}
	out := ctx{env: &env{name: name, b: b, next: c.env}, arms: c.arms}
	for _, f := range c.facts {
		if f.base != name {
			out.facts = append(out.facts, f)
		}
	}
	return out
}

func (c ctx) withFact(f fact) ctx {
	out := c
	out.facts = append(append([]fact(nil), c.facts...), f)
	return out
}

// access is one field access on an attributed record, and its uses.
type access struct {
	rec   string // NominalKey of the record ("" = unattributed)
	field string
	base  string // the base variable's name ("" when not a variable)
	line  int
	// Uses of the accessed value.
	cmpLits map[string][]int // compared (==, !=, match) with a string literal
	cmpOpen []int            // compared with something not a literal
	unrecog []int            // used in a shape the matcher does not recognise
}

func (a *access) unrecognised(line int) {
	if a.rec != "" {
		a.unrecog = append(a.unrecog, line)
	}
}

// valKind classifies a value written to a field.
type valKind int

const (
	valOther valKind = iota
	valLit
	valCopy  // the same field of the same record type, read from src.base
	valParam // a parameter of a top-level function
)

type value struct {
	kind valKind
	lit  interface{} // valLit: bool or string
	src  *access     // valCopy
	fn   string      // valParam
	idx  int         // valParam
}

// write is one construction or update of a record.
type write struct {
	rec      string
	isUpdate bool
	base     string // update base variable ("" when not a variable)
	fields   map[string]value
	facts    map[string]bool // guard facts on base, by field (updates only)
	fn       string
	line     int
}

// call is one call of a top-level function.
type call struct {
	args []core.CoreExpr
	line int
}

// matchSite is one match and where it is.
type matchSite struct {
	fn   string
	m    *core.Match
	arms []string
}

type walker struct {
	in           Input
	fn           string // the top-level function being walked
	topFns       []string
	fnValue      map[string]core.CoreExpr
	accesses     []*access
	writes       []*write
	calls        map[string][]call
	escaped      map[string]bool // top-level functions used other than as a callee
	matches      []*matchSite
	unattributed map[string]int
	unattrWrites map[string]bool              // fields written through unattributed records
	recordKeys   map[string]bool              // nominal types used as records
	fieldTypes   map[string]map[string]string // record -> field -> "string" | "bool" | other
}

func newWalker(in Input) *walker {
	return &walker{
		in:           in,
		fnValue:      map[string]core.CoreExpr{},
		calls:        map[string][]call{},
		escaped:      map[string]bool{},
		unattributed: map[string]int{},
		unattrWrites: map[string]bool{},
		recordKeys:   map[string]bool{},
		fieldTypes:   map[string]map[string]string{},
	}
}

// run walks every top-level declaration.
func (w *walker) run() {
	if w.in.Core == nil {
		return
	}
	type decl struct {
		name  string
		value core.CoreExpr
	}
	var decls []decl
	var rest []core.CoreExpr
	for _, d := range w.in.Core.Decls {
		for d != nil {
			switch x := d.(type) {
			case *core.Let:
				decls = append(decls, decl{x.Name, x.Value})
				d = x.Body
				continue
			case *core.LetRec:
				for _, b := range x.Bindings {
					decls = append(decls, decl{b.Name, b.Value})
				}
				d = x.Body
				continue
			case *core.Var:
				// The declaration's own name, closing the binding chain.
			default:
				rest = append(rest, x)
			}
			d = nil
		}
	}
	root := ctx{}
	for _, d := range decls {
		root = root.bind(d.name, &binding{kind: bindTopFunc})
		w.topFns = append(w.topFns, d.name)
		w.fnValue[d.name] = d.value
	}
	sort.Strings(w.topFns)
	for _, d := range decls {
		w.fn = d.name
		lam := topLambda(d.value)
		if lam == nil {
			w.walk(d.value, root)
			continue
		}
		c := root
		for i, p := range lam.Params {
			c = c.bind(p, &binding{kind: bindParam, fn: d.name, idx: i})
		}
		w.walk(lam.Body, c)
	}
	w.fn = ""
	for _, e := range rest {
		w.walk(e, root)
	}
}

// topLambda is the function a top-level declaration binds, through a
// dictionary abstraction; nil when it is not a function.
func topLambda(e core.CoreExpr) *core.Lambda {
	switch x := e.(type) {
	case *core.Lambda:
		return x
	case *core.DictAbs:
		return topLambda(x.Body)
	}
	return nil
}

func line(e core.CoreExpr) int {
	if e == nil {
		return 0
	}
	if p := e.OriginalSpan(); p.Line > 0 {
		return p.Line
	}
	return e.Span().Line
}

// walk visits e. A tracked temporary reached here, rather than through a
// shape the walker recognises, is an unrecognised use.
func (w *walker) walk(e core.CoreExpr, c ctx) {
	switch x := e.(type) {
	case nil:
	case *core.Var:
		w.use(x, c)
	case *core.VarGlobal, *core.Lit, *core.DictRef:
	case *core.Let:
		b := w.letValue(x, c)
		w.walk(x.Body, c.bind(x.Name, b))
	case *core.LetRec:
		for _, b := range x.Bindings {
			c = c.bind(b.Name, nil)
		}
		for _, b := range x.Bindings {
			w.walk(b.Value, c)
		}
		w.walk(x.Body, c)
	case *core.Lambda:
		for _, p := range x.Params {
			c = c.bind(p, nil)
		}
		w.walk(x.Body, c)
	case *core.If:
		w.cond(x, c)
	case *core.Match:
		w.match(x, c)
	case *core.App:
		w.app(x, c)
	case *core.DictApp:
		w.dictApp(x, c)
	case *core.RecordAccess:
		// Not let-bound: the value flows on, somewhere the matcher cannot see.
		w.access(x, c).unrecognised(line(x))
	case *core.RecordUpdate:
		w.update(x, c)
	case *core.Record:
		w.construct(x, w.nominal(x), c)
	default:
		for _, ch := range children(e) {
			w.walk(ch, c)
		}
	}
}

// children lists the sub-expressions of the node kinds walk does not
// handle itself.
func children(e core.CoreExpr) []core.CoreExpr {
	switch x := e.(type) {
	case *core.BinOp:
		return []core.CoreExpr{x.Left, x.Right}
	case *core.UnOp:
		return []core.CoreExpr{x.Operand}
	case *core.Intrinsic:
		return x.Args
	case *core.List:
		return x.Elements
	case *core.Array:
		return x.Elements
	case *core.Tuple:
		return x.Elements
	case *core.DictAbs:
		return []core.CoreExpr{x.Body}
	case *core.Forall:
		return []core.CoreExpr{x.Lo, x.Hi, x.Body}
	}
	return nil
}

// use handles a variable reached in an unrecognised position.
func (w *walker) use(v *core.Var, c ctx) {
	b := c.env.lookup(v.Name)
	if b == nil {
		return
	}
	switch b.kind {
	case bindAccess, bindNot:
		b.acc.unrecognised(line(v))
	case bindTopFunc:
		w.escaped[v.Name] = true
	}
}

// letValue walks a let's value and returns what its name stands for.
func (w *walker) letValue(x *core.Let, c ctx) *binding {
	switch v := x.Value.(type) {
	case *core.RecordAccess:
		return &binding{kind: bindAccess, acc: w.access(v, c)}
	case *core.App:
		if a := notOf(v, c); a != nil {
			return &binding{kind: bindNot, acc: a}
		}
	case *core.Record:
		rec := w.nominal(v)
		if rec == "" {
			rec = w.attributeByUse(x.Name, x.Body)
		}
		w.construct(v, rec, c)
		return nil
	}
	w.walk(x.Value, c)
	return nil
}

// notOf recognises `not t` with t a tracked bool access.
func notOf(a *core.App, c ctx) *access {
	g, ok := a.Func.(*core.VarGlobal)
	if !ok || g.Ref.Module != "$builtin" || g.Ref.Name != "not_Bool" || len(a.Args) != 1 {
		return nil
	}
	v, ok := a.Args[0].(*core.Var)
	if !ok {
		return nil
	}
	if b := c.env.lookup(v.Name); b != nil && b.kind == bindAccess {
		return b.acc
	}
	return nil
}

// access records a field access and returns it.
func (w *walker) access(x *core.RecordAccess, c ctx) *access {
	a := &access{field: x.Field, line: line(x)}
	if t, ok := w.in.CoreTI.Get(x.Record.ID()); ok {
		a.rec = w.nominalType(t)
	}
	if bv, ok := x.Record.(*core.Var); ok {
		a.base = bv.Name
	}
	w.walk(x.Record, c)
	if a.rec == "" {
		w.unattributed[x.Field]++
		return a
	}
	w.recordKeys[a.rec] = true
	if t, ok := w.in.CoreTI.Get(x.ID()); ok {
		w.noteField(a.rec, x.Field, t)
	}
	w.accesses = append(w.accesses, a)
	return a
}

// cond handles `if`, recording the guard a tracked bool access sets up.
func (w *walker) cond(x *core.If, c ctx) {
	thenC, elseC := c, c
	b := (*binding)(nil)
	if v, ok := x.Cond.(*core.Var); ok {
		b = c.env.lookup(v.Name)
	}
	switch {
	case b != nil && b.kind == bindAccess && b.acc.rec != "" && b.acc.base != "":
		thenC = c.withFact(fact{b.acc.base, b.acc.field, true})
		elseC = c.withFact(fact{b.acc.base, b.acc.field, false})
	case b != nil && b.kind == bindNot && b.acc.rec != "" && b.acc.base != "":
		thenC = c.withFact(fact{b.acc.base, b.acc.field, false})
		elseC = c.withFact(fact{b.acc.base, b.acc.field, true})
	default:
		w.walk(x.Cond, c)
	}
	w.walk(x.Then, thenC)
	w.walk(x.Else, elseC)
}

// app records a call of a top-level function and walks the arguments: a
// tracked access passed to any function is an unrecognised use (V18 lists
// no such shape; TST-STATEM-16).
func (w *walker) app(x *core.App, c ctx) {
	if v, ok := x.Func.(*core.Var); ok {
		if b := c.env.lookup(v.Name); b != nil && b.kind == bindTopFunc {
			w.calls[v.Name] = append(w.calls[v.Name], call{args: x.Args, line: line(x)})
		} else {
			w.walk(x.Func, c)
		}
	} else {
		w.walk(x.Func, c)
	}
	for _, a := range x.Args {
		w.walk(a, c)
	}
}

// dictApp recognises `t == "lit"` / `t != "lit"` on strings (V18:
// DictApp(dict_Eq_String.eq|neq, [t, lit])).
func (w *walker) dictApp(x *core.DictApp, c ctx) {
	if !isEqString(x) {
		w.walk(x.Dict, c)
		for _, a := range x.Args {
			w.walk(a, c)
		}
		return
	}
	for i, arg := range x.Args {
		v, ok := arg.(*core.Var)
		var b *binding
		if ok {
			b = c.env.lookup(v.Name)
		}
		if b == nil || b.kind != bindAccess {
			w.walk(arg, c)
			continue
		}
		other := x.Args[1-i]
		if lit, ok := other.(*core.Lit); ok && lit.Kind == core.StringLit {
			s, _ := lit.Value.(string)
			if b.acc.cmpLits == nil {
				b.acc.cmpLits = map[string][]int{}
			}
			b.acc.cmpLits[s] = append(b.acc.cmpLits[s], line(x))
			continue
		}
		b.acc.cmpOpen = append(b.acc.cmpOpen, line(x))
	}
}

func isEqString(x *core.DictApp) bool {
	if len(x.Args) != 2 || (x.Method != "eq" && x.Method != "neq") {
		return false
	}
	d, ok := x.Dict.(*core.DictRef)
	return ok && d.ClassName == "Eq" && d.TypeName == "String"
}
