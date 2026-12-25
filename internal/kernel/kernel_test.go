package kernel

import (
	"bytes"
	"reflect"
	"strings"
	"testing"

	"github.com/sunholo-data/ailang/internal/gen/stmt"
	"github.com/sunholo-data/ailang/internal/mathx"
)

// TestImports is TST-KERNEL-09: what compiled code can reach. A new name here
// must be a pure function of its arguments.
func TestImports(t *testing.T) {
	allowed := map[string]bool{
		"poll": true, "toInt": true, "round": true, "exp": true, "log": true, "log10": true,
		"tanh": true, "sin": true, "cos": true, "tan": true, "atan": true,
	}
	for _, h := range hostFuncs {
		if !allowed[h.name] {
			t.Errorf("compiled code can call %q", h.name)
		}
	}
	if n := bytes.Count(encode(nil, 1), []byte("\x04host")); n != len(allowed) {
		t.Errorf("a module has %d imports, want %d", n, len(allowed))
	}
}

// TestMathIsTheVMs: Go's own math gives other results than mathx on some
// processors (math.Log(5e-324) on amd64), and the same on others, so comparing
// results is not enough.
func TestMathIsTheVMs(t *testing.T) {
	for name, want := range map[string]func(float64) float64{
		"exp": mathx.Exp, "log": mathx.Log, "log10": mathx.Log10, "tanh": mathx.Tanh,
		"sin": mathx.Sin, "cos": mathx.Cos, "tan": mathx.Tan, "atan": mathx.Atan,
	} {
		if reflect.ValueOf(mathFuncs[name]).Pointer() != reflect.ValueOf(want).Pointer() {
			t.Errorf("%s is not the function of internal/mathx", name)
		}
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
