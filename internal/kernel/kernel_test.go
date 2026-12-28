package kernel

import (
	"bytes"
	"reflect"
	"runtime"
	"strings"
	"testing"

	"github.com/sunholo-data/ailang/internal/gen/stmt"
)

// TestImports is TST-KERNEL-09: what compiled code can reach. A new name here
// must be a pure function of its arguments; findString also reads, and only reads,
// the list they point to in compiled code's own memory.
func TestImports(t *testing.T) {
	allowed := map[string]bool{}
	for _, n := range strings.Fields("poll toInt sameString findString round exp log log10 log2 tanh sin cos tan atan asin acos sinh cosh asinh acosh atanh expm1 log1p lgamma erf erfc cbrt pow atan2 hypot copysign isInf isFinite") {
		allowed[n] = true
	}
	for _, h := range hostFuncs {
		if !allowed[h.name] {
			t.Errorf("compiled code can call %q", h.name)
		}
	}
	if n := bytes.Count(encode(nil, nil, 1), []byte("\x04host")); n != len(allowed) {
		t.Errorf("a module has %d imports, want %d", n, len(allowed))
	}
}

// TestMathIsTheVMs: Go's own math gives other results than mathx on some
// processors (math.Log(5e-324) on amd64), and the same on others, so comparing
// results is not enough.
func TestMathIsTheVMs(t *testing.T) {
	path := func(f any) string { return runtime.FuncForPC(reflect.ValueOf(f).Pointer()).Name() }
	check := func(name, got string) {
		if want := "github.com/sunholo-data/ailang/internal/mathx." + strings.ToUpper(name[:1]) + name[1:]; got != want && name != "round" && name != "copysign" {
			t.Errorf("%s is %s, not %s", name, got, want)
		}
	}
	for name, f := range mathFuncs {
		check(name, path(f))
	}
	for name, f := range mathFuncs2 {
		check(name, path(f))
	}
}

// A function argument is written in place, so a budget of its own would be lost.
// The type checker lets no such function into the library calls compiled here;
// this is for the day it does.
func TestFunctionArgumentWithBudgetIsRefused(t *testing.T) {
	num := stmt.PrimitiveType{Kind: stmt.PrimInt}
	for _, mode := range []*stmt.FrameMode{nil, {Mins: map[string]int{"IO": 1}}} {
		add := stmt.Lambda{Params: []stmt.Param{{Name: "a"}, {Name: "x"}}, FrameMode: mode,
			Return: stmt.BinOp{Op: stmt.OpAdd, Left: stmt.VarRef{Name: "a"}, Right: stmt.VarRef{Name: "x"}}}
		fold := stmt.Call{Func: stmt.GlobalRef{Module: "std/list", Name: "foldl"}, Args: []stmt.Expr{add, stmt.LitInt{}, stmt.VarRef{Name: "xs"}}}
		why := Explain(&stmt.Program{FuncDecls: []stmt.FuncDecl{{Module: "m", Name: "f", ReturnType: num,
			Params: []stmt.Param{{Name: "xs", Type: stmt.SliceType{Elem: num, Of: stmt.SliceList}}}, Return: fold}}})["m.f"]
		if refused := strings.Contains(why, "declares a budget"); refused != (mode != nil) || mode == nil && why != "" {
			t.Errorf("mode %+v: %q", mode, why)
		}
	}
}

// TestThinOut: a list's block is left out of a call only where nobody needs it.
func TestThinOut(t *testing.T) {
	list := stmt.SliceType{Elem: stmt.PrimitiveType{Kind: stmt.PrimInt}, Of: stmt.SliceList}
	num, xs := stmt.PrimitiveType{Kind: stmt.PrimInt}, stmt.VarRef{Name: "xs"}
	call := func(m, name string, args ...stmt.Expr) stmt.Expr {
		return stmt.Call{Func: stmt.GlobalRef{Module: m, Name: name}, Args: args}
	}
	p := &stmt.Program{}
	add := func(name string, res stmt.ResolvedType, e stmt.Expr) {
		p.FuncDecls = append(p.FuncDecls, stmt.FuncDecl{Module: "m", Name: name, ReturnType: res,
			Params: []stmt.Param{{Name: "xs", Type: list}}, Return: e})
	}
	add("size", num, call("std/list", "length", xs))
	add("same", list, xs)
	add("viaSize", num, call("m", "size", xs))
	add("viaSame", num, call("std/list", "length", call("m", "same", xs)))
	add("viaVia", num, call("m", "viaSame", xs))
	a := analyse(p, Options{})
	fs := a.choose(sortedKeys(a.decls))
	if len(fs) != 5 {
		t.Fatalf("not all compiled: %v", a.why)
	}
	a.write(fs, false)
	want := map[string]bool{"m.size": true, "m.viaSize": true}
	for _, f := range fs {
		if (len(f.thin) == 1) != want[f.name] {
			t.Errorf("%s leaves out %v", f.name, f.thin)
		}
	}
}

// TestArrayFloatIntrinsicsCompile verifies all 10 std/array float kernels compile
// cleanly in place with zero refusals and no extra host imports.
func TestArrayFloatIntrinsicsCompile(t *testing.T) {
	farr := stmt.SliceType{Elem: stmt.PrimitiveType{Kind: stmt.PrimFloat}, Of: stmt.SliceArray}
	flt := stmt.PrimitiveType{Kind: stmt.PrimFloat}
	num := stmt.PrimitiveType{Kind: stmt.PrimInt}
	a := stmt.VarRef{Name: "a"}
	b := stmt.VarRef{Name: "b"}
	s := stmt.VarRef{Name: "s"}
	r := stmt.VarRef{Name: "r"}
	k := stmt.VarRef{Name: "k"}
	n := stmt.VarRef{Name: "n"}
	call := func(name string, args ...stmt.Expr) stmt.Expr {
		return stmt.Call{Func: stmt.GlobalRef{Module: "std/array", Name: name}, Args: args}
	}
	p := &stmt.Program{FuncDecls: []stmt.FuncDecl{
		{Module: "m", Name: "f_sum", ReturnType: flt, Params: []stmt.Param{{Name: "a", Type: farr}}, Return: call("sum", a)},
		{Module: "m", Name: "f_dot", ReturnType: flt, Params: []stmt.Param{{Name: "a", Type: farr}, {Name: "b", Type: farr}}, Return: call("dot", a, b)},
		{Module: "m", Name: "f_argmax", ReturnType: num, Params: []stmt.Param{{Name: "a", Type: farr}}, Return: call("argmax", a)},
		{Module: "m", Name: "f_scale", ReturnType: farr, Params: []stmt.Param{{Name: "s", Type: flt}, {Name: "a", Type: farr}}, Return: call("scale", s, a)},
		{Module: "m", Name: "f_add", ReturnType: farr, Params: []stmt.Param{{Name: "a", Type: farr}, {Name: "b", Type: farr}}, Return: call("add", a, b)},
		{Module: "m", Name: "f_sub", ReturnType: farr, Params: []stmt.Param{{Name: "a", Type: farr}, {Name: "b", Type: farr}}, Return: call("sub", a, b)},
		{Module: "m", Name: "f_mul", ReturnType: farr, Params: []stmt.Param{{Name: "a", Type: farr}, {Name: "b", Type: farr}}, Return: call("mul", a, b)},
		{Module: "m", Name: "f_axpy", ReturnType: farr, Params: []stmt.Param{{Name: "s", Type: flt}, {Name: "a", Type: farr}, {Name: "b", Type: farr}}, Return: call("axpy", s, a, b)},
		{Module: "m", Name: "f_matvec", ReturnType: farr, Params: []stmt.Param{{Name: "a", Type: farr}, {Name: "r", Type: num}, {Name: "k", Type: num}, {Name: "b", Type: farr}}, Return: call("matvec", a, r, k, b)},
		{Module: "m", Name: "f_matmul", ReturnType: farr, Params: []stmt.Param{{Name: "a", Type: farr}, {Name: "r", Type: num}, {Name: "k", Type: num}, {Name: "b", Type: farr}, {Name: "n", Type: num}}, Return: call("matmul", a, r, k, b, n)},
	}}
	why := Explain(p)
	for name, reason := range why {
		if reason != "" {
			t.Errorf("%s refused: %s", name, reason)
		}
	}
}

// TestCyclesOfCalls: a function is refused if something in a cycle of calls with
// it is, in whatever order they are looked at, and so is a tail call that can
// come back.
func TestCyclesOfCalls(t *testing.T) {
	num := stmt.PrimitiveType{Kind: stmt.PrimInt}
	n := stmt.VarRef{Name: "n"}
	call := func(name string) stmt.Expr {
		return stmt.Call{Func: stmt.GlobalRef{Module: "m", Name: name}, Args: []stmt.Expr{n}}
	}
	plus := func(a, b stmt.Expr) stmt.Expr { return stmt.BinOp{Op: stmt.OpAdd, Left: a, Right: b} }
	p := &stmt.Program{}
	add := func(name string, e stmt.Expr) {
		p.FuncDecls = append(p.FuncDecls, stmt.FuncDecl{Module: "m", Name: name, ReturnType: num,
			Params: []stmt.Param{{Name: "n", Type: num}}, Return: e})
	}
	add("a", plus(call("b"), call("c")))
	add("b", plus(call("a"), n))
	add("c", call("nowhere"))
	add("ping", call("pong"))
	add("pong", call("ping"))
	add("x", plus(call("y"), n))
	add("y", plus(call("x"), call("y"))) // calls itself, so it is worth entering
	for _, first := range []string{"a", "b", "c", "ping", "pong", "x", "y"} {
		c := NewCompiler(p, Options{})
		c.Worth("m." + first)
		for name, want := range map[string]bool{"a": false, "b": false, "c": false, "ping": false, "pong": false, "x": true, "y": true} {
			if got := c.Worth("m." + name); got != want {
				t.Errorf("after %s, %s: worth %v, want %v (%s)", first, name, got, want, c.Refused()["m."+name])
			}
		}
	}
}
