package compiler

import "github.com/sunholo-data/ailang/internal/gen/stmt"

// computeDeadAfter computes, for each statement index k in stmts, the list of
// earlier non-RecGroup VarDecl indices whose register is guaranteed dead right
// after stmts[k] finishes executing (and not referenced by ret).
//
// Statement IR has no loop constructs (loops are lowered to tail-recursive
// calls), so execution flows strictly forward through stmts and into ret.
// Any VarDecl whose name is not referenced after statement k (or is shadowed
// by a later VarDecl of the same name at k) can safely release its register
// back to the allocator's free list immediately after statement k.
//
// The result slice is deterministic (ordered by ascending declaration index).
func computeDeadAfter(stmts []stmt.Stmt, ret stmt.Expr) [][]int {
	n := len(stmts)
	if n == 0 {
		return nil
	}

	lastUse := make([]int, n)
	for i := range lastUse {
		lastUse[i] = -1
	}
	liveDecl := make(map[string]int, n)

	for j, s := range stmts {
		markRef := func(name string) {
			if declIdx, ok := liveDecl[name]; ok {
				lastUse[declIdx] = j
			}
		}
		visitStmtRefs(s, markRef)
		if d, ok := s.(stmt.VarDecl); ok {
			if len(d.RecGroup) == 0 {
				liveDecl[d.Name] = j
			} else {
				// Shadowed by a letrec group (not early-released); stop
				// extending any earlier binding of the same name.
				delete(liveDecl, d.Name)
			}
		}
	}

	if ret != nil {
		visitExprRefs(ret, func(name string) {
			if declIdx, ok := liveDecl[name]; ok {
				lastUse[declIdx] = n
			}
		})
	}

	var deadAfter [][]int
	for i, s := range stmts {
		d, ok := s.(stmt.VarDecl)
		if !ok || len(d.RecGroup) > 0 {
			continue
		}
		if lastUse[i] == n {
			continue // still live for ret
		}
		releaseAt := lastUse[i]
		if releaseAt < 0 {
			releaseAt = i // unused after declaration
		}
		if deadAfter == nil {
			deadAfter = make([][]int, n)
		}
		deadAfter[releaseAt] = append(deadAfter[releaseAt], i)
	}
	return deadAfter
}

// visitStmtRefs invokes onRef for every variable name read (or assigned) by s.
// It is intentionally conservative with respect to nested scopes (it does not
// subtract inner shadow bindings), so it can never underestimate liveness.
func visitStmtRefs(s stmt.Stmt, onRef func(string)) {
	switch s := s.(type) {
	case stmt.VarDecl:
		visitExprRefs(s.Value, onRef)
	case stmt.AssignStmt:
		onRef(s.Name)
		visitExprRefs(s.Value, onRef)
	case stmt.ReturnStmt:
		visitExprRefs(s.Value, onRef)
	case stmt.ExprStmt:
		visitExprRefs(s.Value, onRef)
	case stmt.MatchFail:
		visitExprRefs(s.Scrutinee, onRef)
	case stmt.IfStmt:
		visitExprRefs(s.Cond, onRef)
		for _, ts := range s.Then {
			visitStmtRefs(ts, onRef)
		}
		for _, es := range s.Else {
			visitStmtRefs(es, onRef)
		}
	case stmt.SwitchStmt:
		visitExprRefs(s.Scrutinee, onRef)
		for _, c := range s.Cases {
			for _, bs := range c.Body {
				visitStmtRefs(bs, onRef)
			}
		}
		for _, ds := range s.Default {
			visitStmtRefs(ds, onRef)
		}
	}
}

func visitExprRefs(e stmt.Expr, onRef func(string)) {
	if e == nil {
		return
	}
	switch e := e.(type) {
	case stmt.VarRef:
		onRef(e.Name)
	case stmt.BinOp:
		visitExprRefs(e.Left, onRef)
		visitExprRefs(e.Right, onRef)
	case stmt.UnOp:
		visitExprRefs(e.Operand, onRef)
	case stmt.Call:
		visitExprRefs(e.Func, onRef)
		for _, a := range e.Args {
			visitExprRefs(a, onRef)
		}
	case stmt.FieldAccess:
		visitExprRefs(e.Record, onRef)
	case stmt.RecordLit:
		for _, f := range e.Fields {
			visitExprRefs(f.Value, onRef)
		}
	case stmt.RecordUpdate:
		visitExprRefs(e.Base, onRef)
		for _, f := range e.Fields {
			visitExprRefs(f.Value, onRef)
		}
	case stmt.ListLit:
		for _, el := range e.Elems {
			visitExprRefs(el, onRef)
		}
	case stmt.ArrayLit:
		for _, el := range e.Elems {
			visitExprRefs(el, onRef)
		}
	case stmt.TupleLit:
		for _, el := range e.Elems {
			visitExprRefs(el, onRef)
		}
	case stmt.Cons:
		visitExprRefs(e.Head, onRef)
		visitExprRefs(e.Tail, onRef)
	case stmt.ADTConstructor:
		for _, a := range e.Args {
			visitExprRefs(a, onRef)
		}
	case stmt.Lambda:
		for _, s := range e.Body {
			visitStmtRefs(s, onRef)
		}
		visitExprRefs(e.Return, onRef)
	case stmt.TypeAssert:
		visitExprRefs(e.Value, onRef)
	case stmt.IfExpr:
		visitExprRefs(e.Cond, onRef)
		visitExprRefs(e.Then, onRef)
		visitExprRefs(e.Else, onRef)
	case stmt.BuiltinCall:
		for _, a := range e.Args {
			visitExprRefs(a, onRef)
		}
	case stmt.ADTTagEq:
		visitExprRefs(e.Value, onRef)
	}
}
