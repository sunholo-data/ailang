package compiler

import (
	"fmt"
	"strings"
	"testing"

	"github.com/sunholo-data/ailang/internal/bytecode"
	"github.com/sunholo-data/ailang/internal/gen/stmt"
	"github.com/sunholo-data/ailang/internal/vm"
)

// TestCompile_StringConcatChain_RightAssociated300 verifies that a 300-part
// right-associated OpConcat chain compiles in O(1) registers instead of
// overflowing the 256-register limit (#2315).
func TestCompile_StringConcatChain_RightAssociated300(t *testing.T) {
	const n = 300
	var expr stmt.Expr = stmt.LitString{Value: fmt.Sprintf("p%d", n-1)}
	for i := n - 2; i >= 0; i-- {
		expr = stmt.BinOp{
			Op:    stmt.OpConcat,
			Left:  stmt.LitString{Value: fmt.Sprintf("p%d,", i)},
			Right: expr,
		}
	}
	prog := &stmt.Program{
		FuncDecls: []stmt.FuncDecl{{
			Name:     "main",
			Return:   expr,
			Exported: true,
		}},
	}
	img, err := Compile(prog)
	if err != nil {
		t.Fatalf("Compile failed: %v", err)
	}
	proto := img.Prototypes[0]
	if proto.EvalOnly {
		t.Fatalf("main became EvalOnly: %s", proto.EvalReason)
	}
	if proto.NumRegs > 8 {
		t.Errorf("NumRegs = %d, want <= 8 for O(1) concat chain", proto.NumRegs)
	}
	got, err := vm.NewVM(img).Run(proto, nil)
	if err != nil {
		t.Fatalf("VM Run failed: %v", err)
	}
	var parts []string
	for i := 0; i < n; i++ {
		parts = append(parts, fmt.Sprintf("p%d", i))
	}
	want := strings.Join(parts, ",")
	if got.AsString() != want {
		t.Errorf("got len %d, want len %d", len(got.AsString()), len(want))
	}
}

// TestCompile_ConcatStringBuiltinChain_LeftAssociated120 verifies that a
// 120-part left-associated _concat_String BuiltinCall chain (which previously
// allocated 3 regs per nesting level = 360 regs) compiles in O(1) regs (#2315).
func TestCompile_ConcatStringBuiltinChain_LeftAssociated120(t *testing.T) {
	const n = 120
	var expr stmt.Expr = stmt.LitString{Value: "s0"}
	for i := 1; i < n; i++ {
		expr = stmt.BuiltinCall{
			Name: "_concat_String",
			Args: []stmt.Expr{expr, stmt.LitString{Value: fmt.Sprintf(",s%d", i)}},
		}
	}
	prog := &stmt.Program{
		FuncDecls: []stmt.FuncDecl{{
			Name:     "main",
			Return:   expr,
			Exported: true,
		}},
	}
	img, err := Compile(prog)
	if err != nil {
		t.Fatalf("Compile failed: %v", err)
	}
	proto := img.Prototypes[0]
	if proto.EvalOnly {
		t.Fatalf("main became EvalOnly: %s", proto.EvalReason)
	}
	if proto.NumRegs > 8 {
		t.Errorf("NumRegs = %d, want <= 8 for O(1) _concat_String chain", proto.NumRegs)
	}
	got, err := vm.NewVM(img).Run(proto, nil)
	if err != nil {
		t.Fatalf("VM Run failed: %v", err)
	}
	var parts []string
	for i := 0; i < n; i++ {
		parts = append(parts, fmt.Sprintf("s%d", i))
	}
	want := strings.Join(parts, ",")
	if got.AsString() != want {
		t.Errorf("got %q..., want %q...", got.AsString()[:20], want[:20])
	}
}

// TestCompile_ListLit_Pure300UsesConsO1Regs verifies that a 300-element pure
// list literal compiles via right-to-left OpCons in O(1) registers (#2310).
func TestCompile_ListLit_Pure300UsesConsO1Regs(t *testing.T) {
	const n = 300
	elems := make([]stmt.Expr, n)
	for i := 0; i < n; i++ {
		elems[i] = stmt.LitInt{Value: int64(i)}
	}
	prog := &stmt.Program{
		FuncDecls: []stmt.FuncDecl{{
			Name:     "main",
			Return:   stmt.ListLit{Elems: elems},
			Exported: true,
		}},
	}
	img, err := Compile(prog)
	if err != nil {
		t.Fatalf("Compile failed: %v", err)
	}
	proto := img.Prototypes[0]
	if proto.EvalOnly {
		t.Fatalf("main became EvalOnly: %s", proto.EvalReason)
	}
	if proto.NumRegs > 8 {
		t.Errorf("NumRegs = %d, want <= 8 for pure OpCons list", proto.NumRegs)
	}
	got, err := vm.NewVM(img).Run(proto, nil)
	if err != nil {
		t.Fatalf("VM Run failed: %v", err)
	}
	list := got.AsList()
	if len(list) != n {
		t.Fatalf("got %d elems, want %d", len(list), n)
	}
	for i := 0; i < n; i++ {
		if list[i].Int != int64(i) {
			t.Fatalf("elem %d: got %d, want %d", i, list[i].Int, i)
		}
	}
}

// TestCompile_ListLit_NestedCalls100_ANFTemps verifies that a 100-element list
// literal of ANF-lowered nested calls inlines element temps and chunks the
// list so register usage stays small (< 40 regs) instead of overflowing 256 (#2310).
func TestCompile_ListLit_NestedCalls100_ANFTemps(t *testing.T) {
	const n = 100
	var body []stmt.Stmt
	var listElems []stmt.Expr
	for i := 0; i < n; i++ {
		t1 := fmt.Sprintf("$tmp%d", i*3+1)
		t2 := fmt.Sprintf("$tmp%d", i*3+2)
		t3 := fmt.Sprintf("$tmp%d", i*3+3)
		body = append(body,
			stmt.VarDecl{
				Name: t1,
				Value: stmt.Call{
					Func: stmt.VarRef{Name: "add2"},
					Args: []stmt.Expr{stmt.VarRef{Name: "base"}, stmt.LitInt{Value: int64(i)}},
				},
			},
			stmt.VarDecl{
				Name: t2,
				Value: stmt.Call{
					Func: stmt.VarRef{Name: "add2"},
					Args: []stmt.Expr{stmt.LitInt{Value: int64(i)}, stmt.LitInt{Value: int64(i * 2)}},
				},
			},
			stmt.VarDecl{
				Name: t3,
				Value: stmt.Call{
					Func: stmt.VarRef{Name: "add2"},
					Args: []stmt.Expr{stmt.VarRef{Name: t1}, stmt.VarRef{Name: t2}},
				},
			},
		)
		listElems = append(listElems, stmt.VarRef{Name: t3})
	}
	prog := &stmt.Program{
		FuncDecls: []stmt.FuncDecl{
			{
				Name: "add2",
				Params: []stmt.Param{
					{Name: "a", Type: stmt.PrimitiveType{Kind: stmt.PrimInt}},
					{Name: "b", Type: stmt.PrimitiveType{Kind: stmt.PrimInt}},
				},
				Return: stmt.BinOp{Op: stmt.OpAdd, Left: stmt.VarRef{Name: "a"}, Right: stmt.VarRef{Name: "b"}},
			},
			{
				Name:     "build",
				Params:   []stmt.Param{{Name: "base", Type: stmt.PrimitiveType{Kind: stmt.PrimInt}}},
				Body:     body,
				Return:   stmt.ListLit{Elems: listElems},
				Exported: true,
			},
		},
	}
	img, err := Compile(prog)
	if err != nil {
		t.Fatalf("Compile failed: %v", err)
	}
	proto := img.Prototypes[1]
	if proto.EvalOnly {
		t.Fatalf("build became EvalOnly: %s", proto.EvalReason)
	}
	if proto.NumRegs > 40 {
		t.Errorf("NumRegs = %d, want <= 40 for chunked nested-call list", proto.NumRegs)
	}
	got, err := vm.NewVM(img).Run(proto, []bytecode.Value{bytecode.NewInt(10)})
	if err != nil {
		t.Fatalf("VM Run failed: %v", err)
	}
	list := got.AsList()
	if len(list) != n {
		t.Fatalf("got %d elems, want %d", len(list), n)
	}
	for i := 0; i < n; i++ {
		want := int64(10 + i + i + i*2)
		if list[i].Int != want {
			t.Fatalf("elem %d: got %d, want %d", i, list[i].Int, want)
		}
	}
}
