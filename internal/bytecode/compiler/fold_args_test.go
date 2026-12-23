package compiler

import (
	"reflect"
	"testing"

	"github.com/sunholo-data/ailang/internal/gen/stmt"
)

func TestFoldArgTemps(t *testing.T) {
	v := func(n string) stmt.Expr { return stmt.VarRef{Name: n} }
	op := func(k stmt.BinOpKind, l string) stmt.Expr {
		return stmt.BinOp{Op: k, Left: v(l), Right: stmt.LitInt{Value: 1}}
	}
	let := func(n string, e stmt.Expr) stmt.Stmt { return stmt.VarDecl{Name: n, Value: e} }
	call := func(args ...stmt.Expr) stmt.Expr { return stmt.Call{Func: v("f"), Args: args} }
	sub := op(stmt.OpSub, "n")

	for name, c := range map[string]struct {
		in      []stmt.Stmt
		ret     stmt.Expr
		wantIn  []stmt.Stmt
		wantRet stmt.Expr
	}{
		"one use":             {[]stmt.Stmt{let("t", sub)}, call(v("t")), []stmt.Stmt{}, call(sub)},
		"inside a binding":    {[]stmt.Stmt{let("t", sub), let("r", call(v("t")))}, v("r"), []stmt.Stmt{let("r", call(sub))}, v("r")},
		"used twice":          {[]stmt.Stmt{let("t", sub)}, call(v("t"), v("t")), nil, nil},
		"used after the call": {[]stmt.Stmt{let("t", sub), let("r", call(v("t")))}, op(stmt.OpAdd, "t"), nil, nil},
		"used by a lambda":    {[]stmt.Stmt{let("t", sub), let("g", stmt.Lambda{Return: v("t")})}, call(v("t")), nil, nil},
		"can fail":            {[]stmt.Stmt{let("t", op(stmt.OpDiv, "n"))}, call(v("t")), nil, nil},
		"operand rebound":     {[]stmt.Stmt{let("t", sub), let("n", stmt.LitInt{Value: 5})}, call(v("t")), nil, nil},
		"operand assigned":    {[]stmt.Stmt{let("t", sub), stmt.AssignStmt{Name: "n", Value: stmt.LitInt{Value: 5}}}, call(v("t")), nil, nil},
		"bound twice":         {[]stmt.Stmt{let("t", sub), let("t", op(stmt.OpAdd, "m"))}, call(v("t")), nil, nil},
		"not a call":          {[]stmt.Stmt{let("t", sub)}, v("t"), nil, nil},
	} {
		if c.wantRet == nil {
			c.wantIn, c.wantRet = c.in, c.ret
		}
		before := append([]stmt.Stmt(nil), c.in...)
		in, ret := foldArgTemps(c.in, c.ret)
		if !reflect.DeepEqual(append([]stmt.Stmt{}, in...), append([]stmt.Stmt{}, c.wantIn...)) || !reflect.DeepEqual(ret, c.wantRet) {
			t.Errorf("%s: got %+v; %+v", name, in, ret)
		}
		if !reflect.DeepEqual(c.in, before) {
			t.Errorf("%s: the shared statement list was edited", name)
		}
	}
}
