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
// harness path (batched, per-body, bytecode, `ailang check`) ran it. The
// identifier carries ResolveAsBuiltin so a module-level `unreachable` cannot
// capture it where the AST is elaborated directly (`ailang check`).
//
// The lowered `if` forces the condition to bool, so a non-bool expression
// discarded inside a nested block of a test body is a type error — the same
// rule #604 applies at the top level ("a value worth keeping must be bound with
// let"). Bindings (`let`, `let rec`, pattern lets) are never checks, and a
// block's FINAL expression is its value, not a check.

// checkLowerer lowers nested-block checks. render spells a check's condition
// for the failure message; the harness passes its AILANG source printer, so
// the message quotes what the user wrote.
type checkLowerer struct {
	render func(Expr) string
}

// expr returns e with every nested block's discarded expressions lowered to
// halting checks. It never mutates its input: a node whose subtree changes is
// copied, and an unchanged subtree is returned as is.
func (l checkLowerer) expr(e Expr) Expr {
	switch n := e.(type) {
	case nil:
		return nil
	case *Identifier, *Hole, *Literal, *Error:
		return e
	case *Block:
		return l.block(n)
	case *BinaryOp:
		l, r := l.expr(n.Left), l.expr(n.Right)
		if l == n.Left && r == n.Right {
			return e
		}
		cp := *n
		cp.Left, cp.Right = l, r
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
		b := l.expr(n.Body)
		if b == n.Body {
			return e
		}
		cp := *n
		cp.Body = b
		return &cp
	case *FuncLit:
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
		v, b := l.expr(n.Value), l.expr(n.Body)
		if v == n.Value && b == n.Body {
			return e
		}
		cp := *n
		cp.Value, cp.Body = v, b
		return &cp
	case *LetPattern:
		v, b := l.expr(n.Value), l.expr(n.Body)
		if v == n.Value && b == n.Body {
			return e
		}
		cp := *n
		cp.Value, cp.Body = v, b
		return &cp
	case *LetRec:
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
func (l checkLowerer) block(b *Block) Expr {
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
func (l checkLowerer) haltingCheck(e Expr) Expr {
	cond := checkCondition(e)
	pos := e.Position()
	text := cond.String()
	if l.render != nil {
		text = l.render(cond)
	}
	msg := fmt.Sprintf("test check failed: `%s` (at %s)", text, pos.String())
	return &If{
		Condition: cond,
		Then:      &Literal{Kind: UnitLit, Value: nil, Pos: pos},
		Else: &FuncCall{
			Func: &Identifier{Name: "unreachable", Pos: pos, ResolveAsBuiltin: true},
			Args: []Expr{&Literal{Kind: StringLit, Value: msg, Pos: pos}},
			Pos:  pos,
		},
		Pos: pos,
	}
}

func (l checkLowerer) match(n *Match) Expr {
	scrut := l.expr(n.Expr)
	changed := scrut != n.Expr
	cases := make([]*Case, len(n.Cases))
	for i, c := range n.Cases {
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

func (l checkLowerer) quasiQuote(n *QuasiQuote) Expr {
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

func (l checkLowerer) exprs(xs []Expr) ([]Expr, bool) {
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

func (l checkLowerer) fields(fs []*Field) ([]*Field, bool) {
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
