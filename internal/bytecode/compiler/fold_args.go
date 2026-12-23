package compiler

import "github.com/sunholo-data/ailang/internal/gen/stmt"

// foldArgTemps puts a one-use arithmetic temporary back into the call that
// uses it (M-VM-OPERAND-FORMS). `f(n - 1)` arrives as `let t = n - 1` and
// `f(t)`, which costs a MOVE into the argument slot; written as one expression
// the result goes there directly.
//
// Only + - * over names and literals moves. Those cannot fail, so moving them
// later cannot change which error a program reports. The name must be bound
// once and read once in the block, and nothing the expression reads may be
// rebound before the call.
func foldArgTemps(stmts []stmt.Stmt, ret stmt.Expr) ([]stmt.Stmt, stmt.Expr) {
	decl := map[string]int{} // foldable temporary -> statement index
	for i, s := range stmts {
		if d, ok := s.(stmt.VarDecl); ok && len(d.RecGroup) == 0 && isMovable(d.Value) {
			decl[d.Name] = i
		}
	}
	if len(decl) == 0 {
		return stmts, ret
	}
	reads, bound := map[string]int{}, map[string][]int{}
	read := func(name string) { reads[name]++ }
	for i, s := range stmts {
		visitStmtRefs(s, read)
		switch s := s.(type) {
		case stmt.VarDecl:
			bound[s.Name] = append(bound[s.Name], i)
		case stmt.AssignStmt:
			bound[s.Name] = append(bound[s.Name], i)
		}
	}
	visitExprRefs(ret, read)

	folded := map[int]bool{}
	fold := func(e stmt.Expr, at int) stmt.Expr {
		return mapCallArgs(e, func(arg stmt.Expr) stmt.Expr {
			ref, ok := arg.(stmt.VarRef)
			if !ok {
				return arg
			}
			i, ok := decl[ref.Name]
			if !ok || i >= at || reads[ref.Name] != 1 || len(bound[ref.Name]) != 1 {
				return arg
			}
			value := stmts[i].(stmt.VarDecl).Value
			safe := true
			visitExprRefs(value, func(name string) {
				for _, b := range bound[name] {
					safe = safe && (b < i || b >= at)
				}
			})
			if !safe {
				return arg
			}
			folded[i] = true
			return value
		})
	}
	rewritten := make([]stmt.Stmt, len(stmts))
	for i, s := range stmts {
		switch d := s.(type) {
		case stmt.VarDecl:
			if len(d.RecGroup) == 0 {
				d.Value = fold(d.Value, i)
			}
			s = d
		case stmt.ReturnStmt:
			d.Value = fold(d.Value, i)
			s = d
		}
		rewritten[i] = s
	}
	ret = fold(ret, len(stmts))
	if len(folded) == 0 {
		return stmts, ret
	}
	kept := rewritten[:0]
	for i, s := range rewritten {
		if !folded[i] {
			kept = append(kept, s)
		}
	}
	return kept, ret
}

// isMovable reports whether e is + - * over names and literals.
func isMovable(e stmt.Expr) bool {
	b, ok := e.(stmt.BinOp)
	if !ok || (b.Op != stmt.OpAdd && b.Op != stmt.OpSub && b.Op != stmt.OpMul) {
		return false
	}
	return isAtom(b.Left) && isAtom(b.Right)
}

func isAtom(e stmt.Expr) bool {
	switch e.(type) {
	case stmt.VarRef, stmt.LitInt, stmt.LitFloat:
		return true
	}
	return false
}

// mapCallArgs applies f to each argument when e is a call, copying the
// argument list. The Statement IR is shared, so it is never edited in place.
func mapCallArgs(e stmt.Expr, f func(stmt.Expr) stmt.Expr) stmt.Expr {
	apply := func(args []stmt.Expr) []stmt.Expr {
		out := make([]stmt.Expr, len(args))
		for i, a := range args {
			out[i] = f(a)
		}
		return out
	}
	switch c := e.(type) {
	case stmt.Call:
		c.Args = apply(c.Args)
		return c
	case stmt.BuiltinCall:
		c.Args = apply(c.Args)
		return c
	}
	return e
}
