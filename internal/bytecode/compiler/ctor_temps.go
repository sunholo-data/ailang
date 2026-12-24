package compiler

import (
	"sort"
	"strings"

	"github.com/sunholo-data/ailang/internal/gen/stmt"
)

// inlineCtorTemps puts single-use compiler temps back into the constructor
// literal that consumes them. Elaboration binds every non-atomic element of a
// list, tuple, record or ADT literal to a `$tmpN` local first, so a literal
// of 128 calls became 128 pinned locals plus the literal: the 64-register
// chunk of a long list then found no room and the function went
// evaluator-only under --strict-bytecode (#1865; constants are atoms, so
// they never hit this). Compiling each value straight into its slot needs
// one transient register instead of one pinned local per element.
//
// The rewrite only fires when it cannot reorder evaluation: the temps moved
// into a statement are the ones declared immediately before it, each is read
// exactly once in the whole block, the read sits in a constructor position
// (reached only through literals, never through a call or operator), and the
// order the compiler evaluates those positions in is the declaration order.
func inlineCtorTemps(stmts []stmt.Stmt) []stmt.Stmt {
	if !hasCtorTempCandidate(stmts) {
		return stmts
	}
	reads := map[string]int{}
	v := &freeVarVisitor{tally: func(name string) { reads[name]++ }}
	for _, s := range stmts {
		v.visitStmt(s)
	}
	out := make([]stmt.Stmt, 0, len(stmts))
	needed := map[string]bool{}
	need := &freeVarVisitor{tally: func(name string) { needed[name] = true }}
	for _, s := range stmts {
		// The pending run: trailing single-use $tmp decls already in out. All
		// of a suffix must move into s together, so the run ends at the first
		// one that neither s nor a later one reads.
		start := len(out)
		if start > 0 && isPendingTemp(out[start-1], reads) && canAbsorbInto(s) {
			clear(needed)
			need.visitStmt(s)
			for start > 0 && isPendingTemp(out[start-1], reads) && needed[out[start-1].(stmt.VarDecl).Name] {
				start--
				need.visitStmt(out[start])
			}
		}
		// If the last one cannot move on its own, no suffix can: a longer one
		// only adds reasons to refuse. Trying them all would cost the square
		// of the run.
		if last := len(out) - 1; start < last {
			if _, ok := absorbTemps(out[last:], s); !ok {
				start = len(out)
			}
		}
		// Try the longest suffix of the run first; a shorter suffix is still
		// order-safe because it is the latest-declared part.
		for lo := start; lo < len(out); lo++ {
			if merged, ok := absorbTemps(out[lo:], s); ok {
				out = append(out[:lo], merged)
				goto next
			}
		}
		out = append(out, s)
	next:
	}
	return out
}

// inlineBodyCtorTemps applies inlineCtorTemps to a function or lambda body
// whose final expression is kept apart from its statements (FuncDecl.Return,
// Lambda.Return), so temps consumed by that expression are covered too.
func inlineBodyCtorTemps(body []stmt.Stmt, ret stmt.Expr) ([]stmt.Stmt, stmt.Expr) {
	if ret == nil || !hasCtorTempCandidate(body) {
		return inlineCtorTemps(body), ret
	}
	all := inlineCtorTemps(append(append([]stmt.Stmt(nil), body...), stmt.ReturnStmt{Value: ret}))
	return all[:len(all)-1], all[len(all)-1].(stmt.ReturnStmt).Value
}

// isPendingTemp reports whether s declares a compiler temp that is read once.
func isPendingTemp(s stmt.Stmt, reads map[string]int) bool {
	d, ok := s.(stmt.VarDecl)
	return ok && strings.HasPrefix(d.Name, "$tmp") && reads[d.Name] == 1
}

// canAbsorbInto reports whether s is of a kind absorbTemps rewrites.
func canAbsorbInto(s stmt.Stmt) bool {
	switch s.(type) {
	case stmt.VarDecl, stmt.ReturnStmt, stmt.ExprStmt, stmt.AssignStmt:
		return true
	}
	return false
}

// hasCtorTempCandidate is a cheap prefilter: any $tmp decl at all.
func hasCtorTempCandidate(stmts []stmt.Stmt) bool {
	for _, s := range stmts {
		if d, ok := s.(stmt.VarDecl); ok && strings.HasPrefix(d.Name, "$tmp") {
			return true
		}
	}
	return false
}

// absorbTemps substitutes every decl in run into s, or reports false.
func absorbTemps(run []stmt.Stmt, s stmt.Stmt) (stmt.Stmt, bool) {
	vals := make(map[string]stmt.Expr, len(run))
	order := make([]string, len(run))
	for i, r := range run {
		d := r.(stmt.VarDecl)
		vals[d.Name] = d.Value
		order[i] = d.Name
	}
	sub := &ctorSubst{vals: vals}
	var out stmt.Stmt
	switch st := s.(type) {
	case stmt.VarDecl:
		st.Value = sub.expr(st.Value)
		out = st
	case stmt.ReturnStmt:
		st.Value = sub.expr(st.Value)
		out = st
	case stmt.ExprStmt:
		st.Value = sub.expr(st.Value)
		out = st
	case stmt.AssignStmt:
		st.Value = sub.expr(st.Value)
		out = st
	default:
		return nil, false
	}
	if sub.bad || len(sub.used) != len(order) {
		return nil, false
	}
	for i, name := range order {
		if sub.used[i] != name {
			return nil, false
		}
	}
	return out, true
}

// maxCtorInlineCallDepth bounds how many nested call/op layers inside a
// constructor element inlineCtorTemps will inline. Keeping it small lets
// large list/record/ADT literals of nested calls (e.g. wrap(add2(a, b), ...))
// inline all element temps into O(1) registers (#2310) without turning a
// 100-deep call chain into a 200-register call-frame stack.
const maxCtorInlineCallDepth = 6

// ctorSubst replaces temp reads in constructor positions. used records the
// substituted temps in evaluation-completion order (a temp nested inside
// another temp's value completes first, as it did when declared first). Any
// temp read outside a supported position, or moved across an opaque
// non-atomic expression, marks the substitution bad.
type ctorSubst struct {
	vals          map[string]stmt.Expr
	used          []string
	bad           bool
	inCtor        bool
	callDepth     int
	sawSideEffect bool
}

// expr walks the constructor spine of e (and bounded call/op trees inside a
// constructor element). Leaves that are not supported are kept as written;
// they must not read a temp of the run.
func (c *ctorSubst) expr(e stmt.Expr) stmt.Expr {
	return c.exprWithOrigin(e, false)
}

func (c *ctorSubst) exprWithOrigin(e stmt.Expr, fromSubst bool) stmt.Expr {
	switch x := e.(type) {
	case stmt.VarRef:
		if val, ok := c.vals[x.Name]; ok {
			if c.sawSideEffect {
				c.bad = true
				return x
			}
			delete(c.vals, x.Name)
			inner := c.exprWithOrigin(val, true)
			c.used = append(c.used, x.Name)
			return inner
		}
		return x
	case stmt.LitInt, stmt.LitFloat, stmt.LitBool, stmt.LitString, stmt.LitUnit, stmt.GlobalRef:
		return x
	case stmt.ListLit:
		prev := c.inCtor
		c.inCtor = true
		x.Elems = c.exprs(x.Elems)
		c.inCtor = prev
		return x
	case stmt.ArrayLit:
		prev := c.inCtor
		c.inCtor = true
		x.Elems = c.exprs(x.Elems)
		c.inCtor = prev
		return x
	case stmt.TupleLit:
		prev := c.inCtor
		c.inCtor = true
		x.Elems = c.exprs(x.Elems)
		c.inCtor = prev
		return x
	case stmt.ADTConstructor:
		prev := c.inCtor
		c.inCtor = true
		x.Args = c.exprs(x.Args)
		c.inCtor = prev
		return x
	case stmt.RecordLit:
		prev := c.inCtor
		c.inCtor = true
		// compileRecordLit evaluates fields in sorted name order.
		idx := make([]int, len(x.Fields))
		for i := range idx {
			idx[i] = i
		}
		sort.SliceStable(idx, func(a, b int) bool { return x.Fields[idx[a]].Name < x.Fields[idx[b]].Name })
		fields := append([]stmt.FieldInit(nil), x.Fields...)
		for _, i := range idx {
			fields[i].Value = c.expr(fields[i].Value)
		}
		x.Fields = fields
		c.inCtor = prev
		return x
	case stmt.Call:
		if c.inCtor && c.callDepth < maxCtorInlineCallDepth {
			c.callDepth++
			x.Func = c.expr(x.Func)
			x.Args = c.exprs(x.Args)
			c.callDepth--
			if !fromSubst {
				c.sawSideEffect = true
			}
			return x
		}
	case stmt.BuiltinCall:
		if c.inCtor && c.callDepth < maxCtorInlineCallDepth {
			c.callDepth++
			x.Args = c.exprs(x.Args)
			c.callDepth--
			if !fromSubst {
				c.sawSideEffect = true
			}
			return x
		}
	case stmt.BinOp:
		// Short-circuit ops skip Right; OpGt/OpGte swap operands in compileCmp.
		if c.inCtor && c.callDepth < maxCtorInlineCallDepth &&
			x.Op != stmt.OpAnd && x.Op != stmt.OpOr &&
			x.Op != stmt.OpGt && x.Op != stmt.OpGte {
			c.callDepth++
			x.Left = c.expr(x.Left)
			x.Right = c.expr(x.Right)
			c.callDepth--
			if !fromSubst {
				c.sawSideEffect = true
			}
			return x
		}
	case stmt.UnOp:
		if c.inCtor && c.callDepth < maxCtorInlineCallDepth {
			c.callDepth++
			x.Operand = c.expr(x.Operand)
			c.callDepth--
			if !fromSubst {
				c.sawSideEffect = true
			}
			return x
		}
	case stmt.FieldAccess:
		if c.inCtor && c.callDepth < maxCtorInlineCallDepth {
			c.callDepth++
			x.Record = c.expr(x.Record)
			c.callDepth--
			if !fromSubst {
				c.sawSideEffect = true
			}
			return x
		}
	case stmt.Cons:
		if c.inCtor && c.callDepth < maxCtorInlineCallDepth {
			c.callDepth++
			x.Head = c.expr(x.Head)
			x.Tail = c.expr(x.Tail)
			c.callDepth--
			if !fromSubst {
				c.sawSideEffect = true
			}
			return x
		}
	}
	if !fromSubst {
		c.sawSideEffect = true
	}
	if c.readsRun(e) {
		c.bad = true
	}
	return e
}

func (c *ctorSubst) exprs(es []stmt.Expr) []stmt.Expr {
	out := make([]stmt.Expr, len(es))
	for i, e := range es {
		out[i] = c.expr(e)
	}
	return out
}

// readsRun reports whether an opaque expression reads a not-yet-used temp.
func (c *ctorSubst) readsRun(e stmt.Expr) bool {
	if len(c.vals) == 0 {
		return false
	}
	found := false
	v := &freeVarVisitor{tally: func(name string) {
		if _, ok := c.vals[name]; ok {
			found = true
		}
	}}
	v.visitExpr(e)
	return found
}
