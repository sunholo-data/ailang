package kernel

import "github.com/sunholo-data/ailang/internal/gen/stmt"

// total reports whether f can neither fail nor run without end, so that it does
// not matter when it runs. It answers no when in doubt.
func (c *gen) total(f stmt.Lambda) bool {
	return c.totalStmts(f.Body) && (f.Return == nil || c.totalExprs(f.Return))
}

func (c *gen) totalStmts(ss []stmt.Stmt) bool {
	for _, s := range ss {
		ok := false
		switch s := s.(type) {
		case stmt.VarDecl:
			ok = s.Value == nil || c.totalExprs(s.Value)
		case stmt.AssignStmt:
			ok = c.totalExprs(s.Value)
		case stmt.IfStmt:
			ok = c.totalExprs(s.Cond) && c.totalStmts(s.Then) && c.totalStmts(s.Else)
		case stmt.ReturnStmt:
			ok = c.totalExprs(s.Value)
		case stmt.SwitchStmt:
			d, _ := c.ts.decls[canon(s.ADTModule, s.ADTName)].(stmt.ADTDecl)
			tags := map[string]bool{}
			ok = c.totalExprs(s.Scrutinee)
			for _, k := range s.Cases {
				tags[k.Tag] = true
				ok = ok && c.totalStmts(k.Body)
			}
			// With an arm for every constructor, the default is never reached.
			ok = ok && (len(d.Variants) > 0 && len(tags) == len(d.Variants) || c.totalStmts(s.Default))
		}
		if !ok {
			return false
		}
	}
	return true
}

func (c *gen) totalExprs(es ...stmt.Expr) bool {
	for _, e := range es {
		if !c.totalExpr(e) {
			return false
		}
	}
	return true
}

func (c *gen) totalExpr(e stmt.Expr) bool {
	switch e := e.(type) {
	case stmt.LitInt, stmt.LitFloat, stmt.LitBool, stmt.LitString, stmt.LitUnit, stmt.VarRef:
		return true
	case stmt.UnOp:
		return c.totalExpr(e.Operand)
	case stmt.IfExpr:
		return c.totalExprs(e.Cond, e.Then, e.Else)
	case stmt.ADTTagEq:
		return c.totalExpr(e.Value)
	case stmt.ADTConstructor:
		return c.totalExprs(e.Args...)
	case stmt.FieldAccess:
		return c.totalExpr(e.Record)
	case stmt.TupleLit:
		return c.totalExprs(e.Elems...)
	case stmt.Cons:
		return c.totalExprs(e.Head, e.Tail)
	case stmt.ListLit:
		return c.totalExprs(e.Elems...)
	case stmt.RecordLit:
		return c.totalFields(e.Fields)
	case stmt.RecordUpdate:
		return c.totalExpr(e.Base) && c.totalFields(e.Fields)
	case stmt.BinOp:
		return c.totalOp(e.Op, e.Left, e.Right)
	case stmt.BuiltinCall:
		if op, ok := operator(e.Name); ok && len(e.Args) == 2 {
			return c.totalOp(op, e.Args[0], e.Args[1])
		}
		return (e.Name == "_not_Bool" || totalFunc(builtinNames[e.Name])) && c.totalExprs(e.Args...)
	case stmt.Call:
		g, ok := e.Func.(stmt.GlobalRef)
		return ok && totalFunc(canon(g.Module, g.Name)) && c.totalExprs(e.Args...)
	}
	return false
}

func (c *gen) totalFields(fs []stmt.FieldInit) bool {
	for _, f := range fs {
		if !c.totalExpr(f.Value) {
			return false
		}
	}
	return true
}

func (c *gen) totalOp(op stmt.BinOpKind, left, right stmt.Expr) bool {
	switch op {
	case stmt.OpDiv, stmt.OpMod:
		_, float := right.(stmt.LitFloat)
		if !float && !safeDivisor(right) {
			return false
		}
	case stmt.OpShl, stmt.OpShr, stmt.OpUshr:
		if !safeShift(right) {
			return false
		}
	}
	return c.totalExprs(left, right)
}

// totalFunc leaves out the forms that take a function: a lambda as an argument
// is not a total expression above, so they would be refused anyway.
func totalFunc(name string) bool {
	switch name {
	case "std/array.length", "std/list.length", "std/list.range", "std/list.zip", "std/array.fromList", "std/array.toList", "std/list.contains", "std/array.sum", "std/array.scale":
		return true
	}
	return isMaths(name)
}
