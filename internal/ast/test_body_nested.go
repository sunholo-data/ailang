package ast

import "fmt"

// test_body_nested.go closes #614: the #604 vacuous pass one level down.
//
// FoldTestBody makes every TOP-LEVEL bare expression of a named test body a
// check, lowered to the int sentinel. Inside a nested block — an `if` arm, a
// match arm, a let value, a lambda body — ordinary Block semantics evaluate
// every expression but the last and throw its value away, so
//
//	test "t" { if c then { add_one(1) == 99; add_one(1) == 2 } else false }
//
// passed. The rule is the same at every depth: in a named test body, a bare
// expression whose value would be discarded is a check, and the test fails
// when it is false.
//
// # Why a different failure channel
//
// The top-level sentinel is an int VALUE, and it only works because the whole
// body's value IS the verdict. A nested block's value flows into its parent
// (`k == 1`, an `if` arm, a function result) and has whatever type the parent
// needs, so there is no value it could return that means "failed". A failing
// nested check therefore stops the test instead: it lowers to
//
//	if <cond> then () else unreachable("test check failed: <cond> (at <pos>)")
//
// `unreachable` is the pure, any-typed builtin that halts with RT010 on every
// engine (internal/builtins/unreachable.go), so the runner reports the test as
// failed with the check's text and original position, whichever engine or
// harness path (batched, per-body, bytecode, `ailang check`) ran it.
//
// # Hygiene
//
// The identifier carries ResolveAsBuiltin, which `ailang check` honours: it
// elaborates this AST directly. A module-level `unreachable` is refused
// anyway (TC_BUILTIN_SHADOW_001). But the harness prints the folded body back
// to source and re-parses it, and `unreachable` has no source spelling that
// survives re-parse, so there a LOCAL binder of that name would capture the
// check: a false check would call the user's function and pass. A test body
// that binds `unreachable` and contains a nested check is therefore refused
// (ReservedBinderInTestBody), on both paths, rather than run with the capture.
//
// The lowered `if` forces the condition to bool, so a non-bool expression
// discarded inside a nested block of a test body is a type error — the same
// rule #604 applies at the top level ("a value worth keeping must be bound with
// let"). Bindings (`let`, `let rec`, pattern lets) are never checks, and a
// block's FINAL expression is its value, not a check.
//
// A check inside a lambda's body fires when the lambda is CALLED, once per
// call: `filter(\x. { x > 2; x < 10 }, xs)` stops at the first element whose
// `x > 2` is false.
//
// effectfulFunctionNote: a function literal that declares a caller-visible
// effect (`! {IO}`) is not lowered. A pure test body can never call it, so a
// check in it could never run; its discarded expressions are sequenced effects
// (`println(...)`); and the purity error the effect checker reports for it is
// the useful one. A GHOST effect (`! {Debug}`, ast.IsGhostEffect) or an effect
// row variable is different: a pure body CAN call that function, so its
// checks are lowered like any other — skipping them would hide a false check.

// NestedCheckFailurePrefix starts the RT010 message of a failing nested check,
// so the harness can tell the check's halt from any other runtime error.
const NestedCheckFailurePrefix = "test check failed: "

// reservedTestBinder is the name a nested check calls; see # Hygiene.
const reservedTestBinder = "unreachable"

// checkLowerer lowers nested-block checks. render spells a check's condition
// for the failure message; the harness passes its AILANG source printer, so
// the message quotes what the user wrote.
type checkLowerer struct {
	render func(Expr) string
	// messages are the failure messages of the halting checks emitted, in
	// order; non-empty means at least one nested check was lowered.
	messages []string
	// watch names the binders to record in bound (first occurrence wins).
	watch map[string]bool
	bound map[string]Pos
	// visit, when set, is called on every expression the lowerer reaches —
	// including the bodies of effectful function literals, which it does not
	// lower (see TestBodyInspect).
	visit func(Expr)
}

// ReservedBinderInTestBody reports a binder named `unreachable` in a named
// test body that also contains a nested check, which the binder could capture
// once the harness re-parses the body (see # Hygiene). The caller turns it
// into a test-body error.
func ReservedBinderInTestBody(exprs []Expr) (Pos, bool) {
	l := &checkLowerer{watch: map[string]bool{reservedTestBinder: true}}
	l.exprs(exprs)
	pos, bound := l.bound[reservedTestBinder]
	if len(l.messages) > 0 && bound {
		return pos, true
	}
	return Pos{}, false
}

// ReservedBinderMessage is the error text for ReservedBinderInTestBody.
func ReservedBinderMessage(pos Pos) string {
	return fmt.Sprintf("a test body with nested checks may not bind `%s` (bound at %s): a failing nested check "+
		"calls the builtin `%s`, and a binding of that name could capture the call and let a false check pass. "+
		"Rename the binding", reservedTestBinder, pos, reservedTestBinder)
}

// NestedCheckMessages returns the exact failure messages of the nested checks
// FoldTestBodyRendered(exprs, render) emits, so the harness recognises a
// lowered check's halt by its whole message — a user's own
// `unreachable("test check failed: ...")` is not one.
func NestedCheckMessages(exprs []Expr, render func(Expr) string) []string {
	l := &checkLowerer{render: render}
	l.exprs(exprs)
	return l.messages
}

// TestBodyBinders returns the position of the first binder of each of names
// in a named test body: a let, a let rec, a lambda or function parameter, or
// a pattern variable (record puns included).
func TestBodyBinders(exprs []Expr, names ...string) map[string]Pos {
	l := &checkLowerer{watch: map[string]bool{}}
	for _, n := range names {
		l.watch[n] = true
	}
	l.exprs(exprs)
	return l.bound
}

// TestBodyInspect calls fn on every expression of a named test body, at
// every depth.
func TestBodyInspect(exprs []Expr, fn func(Expr)) {
	l := &checkLowerer{visit: fn}
	l.exprs(exprs)
}

func (l *checkLowerer) binds(name string, pos Pos) {
	if !l.watch[name] {
		return
	}
	if _, seen := l.bound[name]; seen {
		return
	}
	if l.bound == nil {
		l.bound = map[string]Pos{}
	}
	l.bound[name] = pos
}

func (l *checkLowerer) params(ps []*Param) {
	for _, p := range ps {
		if p == nil {
			continue
		}
		l.binds(p.Name, p.Pos)
		l.pattern(p.Pattern)
	}
}

// pattern records every variable a pattern binds.
func (l *checkLowerer) pattern(p Pattern) {
	walkPatternBinders(p, l.binds)
}

// walkPatternBinders calls bind for every variable pattern p introduces.
// Shared by checkLowerer and InterpolationHygieneError so no new pattern node
// can hide a capturing binder.
func walkPatternBinders(p Pattern, bind func(string, Pos)) {
	switch n := p.(type) {
	case nil:
	case *Identifier:
		bind(n.Name, n.Pos)
	case *ConsPattern:
		walkPatternBinders(n.Head, bind)
		walkPatternBinders(n.Tail, bind)
	case *ListPattern:
		for _, e := range n.Elements {
			walkPatternBinders(e, bind)
		}
		walkPatternBinders(n.Rest, bind)
	case *TuplePattern:
		for _, e := range n.Elements {
			walkPatternBinders(e, bind)
		}
	case *RecordPattern:
		for _, f := range n.Fields {
			// A pun `{ name }` parses to an Identifier pattern of that name
			// (parser_pattern.go), so it is recorded by the Identifier case.
			walkPatternBinders(f.Pattern, bind)
		}
	case *ConstructorPattern:
		for _, e := range n.Patterns {
			walkPatternBinders(e, bind)
		}
	case *WildcardPattern, *Literal:
		// binds nothing
	default:
		// A new binding pattern must be added above, or a capturing binder
		// would go unseen (see # Hygiene).
		panic(fmt.Sprintf("walkPatternBinders: unhandled pattern node %T", p))
	}
}

// expr returns e with every nested block's discarded expressions lowered to
// halting checks. It never mutates its input: a node whose subtree changes is
// copied, and an unchanged subtree is returned as is.
func (l *checkLowerer) expr(e Expr) Expr {
	if l.visit != nil && e != nil {
		l.visit(e)
	}
	switch n := e.(type) {
	case nil:
		return nil
	case *Identifier, *Hole, *Literal, *Error:
		return e
	case *Block:
		return l.block(n)
	case *BinaryOp:
		left, right := l.expr(n.Left), l.expr(n.Right)
		if left == n.Left && right == n.Right {
			return e
		}
		cp := *n
		cp.Left, cp.Right = left, right
		return &cp
	case *UnaryOp:
		x := l.expr(n.Expr)
		if x == n.Expr {
			return e
		}
		cp := *n
		cp.Expr = x
		return &cp
	case *Lambda:
		if HasCallerVisibleEffect(n.Effects) && l.visit == nil {
			return e // see effectfulFunctionNote
		}
		l.params(n.Params)
		b := l.expr(n.Body)
		if b == n.Body {
			return e
		}
		cp := *n
		cp.Body = b
		return &cp
	case *FuncLit:
		if HasCallerVisibleEffect(n.Effects) && l.visit == nil {
			return e // see effectfulFunctionNote
		}
		l.params(n.Params)
		b := l.expr(n.Body)
		if b == n.Body {
			return e
		}
		cp := *n
		cp.Body = b
		return &cp
	case *FuncCall:
		f := l.expr(n.Func)
		args, changed := l.exprs(n.Args)
		if f == n.Func && !changed {
			return e
		}
		cp := *n
		cp.Func, cp.Args = f, args
		return &cp
	case *Let:
		l.binds(n.Name, n.Pos)
		v, b := l.expr(n.Value), l.expr(n.Body)
		if v == n.Value && b == n.Body {
			return e
		}
		cp := *n
		cp.Value, cp.Body = v, b
		return &cp
	case *LetPattern:
		l.pattern(n.Pattern)
		v, b := l.expr(n.Value), l.expr(n.Body)
		if v == n.Value && b == n.Body {
			return e
		}
		cp := *n
		cp.Value, cp.Body = v, b
		return &cp
	case *LetRec:
		l.binds(n.Name, n.Pos)
		v, b := l.expr(n.Value), l.expr(n.Body)
		if v == n.Value && b == n.Body {
			return e
		}
		cp := *n
		cp.Value, cp.Body = v, b
		return &cp
	case *If:
		c, t, f := l.expr(n.Condition), l.expr(n.Then), l.expr(n.Else)
		if c == n.Condition && t == n.Then && f == n.Else {
			return e
		}
		cp := *n
		cp.Condition, cp.Then, cp.Else = c, t, f
		return &cp
	case *Match:
		return l.match(n)
	case *List:
		elems, changed := l.exprs(n.Elements)
		if !changed {
			return e
		}
		cp := *n
		cp.Elements = elems
		return &cp
	case *Array:
		elems, changed := l.exprs(n.Elements)
		if !changed {
			return e
		}
		cp := *n
		cp.Elements = elems
		return &cp
	case *Tuple:
		elems, changed := l.exprs(n.Elements)
		if !changed {
			return e
		}
		cp := *n
		cp.Elements = elems
		return &cp
	case *Record:
		fields, changed := l.fields(n.Fields)
		if !changed {
			return e
		}
		cp := *n
		cp.Fields = fields
		return &cp
	case *RecordAccess:
		r := l.expr(n.Record)
		if r == n.Record {
			return e
		}
		cp := *n
		cp.Record = r
		return &cp
	case *RecordUpdate:
		base := l.expr(n.Base)
		fields, changed := l.fields(n.Fields)
		if base == n.Base && !changed {
			return e
		}
		cp := *n
		cp.Base, cp.Fields = base, fields
		return &cp
	case *QuasiQuote:
		return l.quasiQuote(n)
	case *Send:
		ch, v := l.expr(n.Channel), l.expr(n.Value)
		if ch == n.Channel && v == n.Value {
			return e
		}
		cp := *n
		cp.Channel, cp.Value = ch, v
		return &cp
	case *Recv:
		ch := l.expr(n.Channel)
		if ch == n.Channel {
			return e
		}
		cp := *n
		cp.Channel = ch
		return &cp
	case *ForallExpr:
		l.binds(n.Var, n.Pos)
		lo, hi, b := l.expr(n.Lo), l.expr(n.Hi), l.expr(n.Body)
		if lo == n.Lo && hi == n.Hi && b == n.Body {
			return e
		}
		cp := *n
		cp.Lo, cp.Hi, cp.Body = lo, hi, b
		return &cp
	case *AssertStmt:
		c := l.expr(n.Condition)
		if c == n.Condition {
			return e
		}
		cp := *n
		cp.Condition = c
		return &cp
	default:
		// A new expression node must be added above. Passing it through would
		// leave every block beneath it unlowered — the silent vacuous pass this
		// file exists to close.
		panic(fmt.Sprintf("checkLowerer.expr: unhandled expression node %T", e))
	}
}

// block lowers one nested block: each non-final, non-binding expression
// becomes a halting check, and every child is lowered recursively.
func (l *checkLowerer) block(b *Block) Expr {
	out := make([]Expr, len(b.Exprs))
	changed := false
	last := len(b.Exprs) - 1
	for i, x := range b.Exprs {
		y := l.expr(x)
		if i < last && !isBinding(y) {
			y = l.haltingCheck(y)
		}
		if y != x {
			changed = true
		}
		out[i] = y
	}
	if !changed {
		return b
	}
	cp := *b
	cp.Exprs = out
	return &cp
}

// isBinding reports whether a block statement binds a name rather than
// producing a value: such a statement scopes the rest of the block and is
// never a check.
func isBinding(e Expr) bool {
	switch e.(type) {
	case *Let, *LetPattern, *LetRec:
		return true
	}
	return false
}

// haltingCheck lowers a discarded expression (or a nested `assert`) to
// `if cond then () else unreachable("test check failed: ...")`.
func (l *checkLowerer) haltingCheck(e Expr) Expr {
	_, isAssert := e.(*AssertStmt)
	cond := checkCondition(e)
	pos := e.Position()
	text := cond.String()
	if l.render != nil {
		text = l.render(cond)
	}
	msg := fmt.Sprintf("%s`%s` (at %s)", NestedCheckFailurePrefix, text, pos.String())
	l.messages = append(l.messages, msg)
	return &If{
		Condition: cond,
		Then:      &Literal{Kind: UnitLit, Value: nil, Pos: pos},
		Else: &FuncCall{
			Func: &Identifier{Name: "unreachable", Pos: pos, ResolveAsBuiltin: true},
			Args: []Expr{&Literal{Kind: StringLit, Value: msg, Pos: pos}},
			Pos:  pos,
		},
		Pos:       pos,
		TestCheck: !isAssert,
	}
}

func (l *checkLowerer) match(n *Match) Expr {
	scrut := l.expr(n.Expr)
	changed := scrut != n.Expr
	cases := make([]*Case, len(n.Cases))
	for i, c := range n.Cases {
		l.pattern(c.Pattern)
		g, b := l.expr(c.Guard), l.expr(c.Body)
		if g == c.Guard && b == c.Body {
			cases[i] = c
			continue
		}
		cc := *c
		cc.Guard, cc.Body = g, b
		cases[i] = &cc
		changed = true
	}
	if !changed {
		return n
	}
	cp := *n
	cp.Expr, cp.Cases = scrut, cases
	return &cp
}

func (l *checkLowerer) quasiQuote(n *QuasiQuote) Expr {
	interps := make([]*Interpolation, len(n.Interpolations))
	changed := false
	for i, in := range n.Interpolations {
		x := l.expr(in.Expr)
		if x == in.Expr {
			interps[i] = in
			continue
		}
		ci := *in
		ci.Expr = x
		interps[i] = &ci
		changed = true
	}
	if !changed {
		return n
	}
	cp := *n
	cp.Interpolations = interps
	return &cp
}

func (l *checkLowerer) exprs(xs []Expr) ([]Expr, bool) {
	out := make([]Expr, len(xs))
	changed := false
	for i, x := range xs {
		out[i] = l.expr(x)
		if out[i] != x {
			changed = true
		}
	}
	return out, changed
}

func (l *checkLowerer) fields(fs []*Field) ([]*Field, bool) {
	out := make([]*Field, len(fs))
	changed := false
	for i, f := range fs {
		v := l.expr(f.Value)
		if v == f.Value {
			out[i] = f
			continue
		}
		cf := *f
		cf.Value = v
		out[i] = &cf
		changed = true
	}
	return out, changed
}
