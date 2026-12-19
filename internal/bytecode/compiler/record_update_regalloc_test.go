package compiler

import (
	"fmt"
	"testing"

	"github.com/sunholo-data/ailang/internal/bytecode"
	"github.com/sunholo-data/ailang/internal/gen/stmt"
	"github.com/sunholo-data/ailang/internal/vm"
)

// TestCompile_WideRecordUpdate_ManyLets verifies that updating 1–2 fields of a
// 38-field record inside a function with 115+ lets succeeds without exceeding
// the 256-register limit, uses OpUpdateRecord (O(updated_fields) registers),
// and preserves immutability of the original record.
func TestCompile_WideRecordUpdate_ManyLets(t *testing.T) {
	const numFields = 38
	const numLets = 115

	recFields := make([]stmt.RecordField, numFields)
	recInit := make([]stmt.FieldInit, numFields)
	for i := 0; i < numFields; i++ {
		name := fmt.Sprintf("f%02d", i)
		recFields[i] = stmt.RecordField{Name: name, Type: stmt.PrimitiveType{Kind: stmt.PrimInt}}
		recInit[i] = stmt.FieldInit{Name: name, Value: stmt.LitInt{Value: int64(i * 10)}}
	}

	// Build 115 sequential lets where each depends on the previous let and a
	// field read, plus an explicit immutability check returning a tuple of
	// (updated.f00, updated.f19, updated.f37, orig.f00, orig.f37).
	body := make([]stmt.Stmt, 0, numLets+2)
	body = append(body, stmt.VarDecl{
		Name:  "v0",
		Value: stmt.BinOp{Op: stmt.OpAdd, Left: stmt.FieldAccess{Record: stmt.VarRef{Name: "s"}, Field: "f00", RecordType: "BigState"}, Right: stmt.LitInt{Value: 1}},
	})
	for i := 1; i < numLets; i++ {
		prev := fmt.Sprintf("v%d", i-1)
		body = append(body, stmt.VarDecl{
			Name: fmt.Sprintf("v%d", i),
			Value: stmt.BinOp{
				Op:    stmt.OpAdd,
				Left:  stmt.VarRef{Name: prev},
				Right: stmt.LitInt{Value: 1},
			},
		})
	}
	lastVar := fmt.Sprintf("v%d", numLets-1)
	body = append(body, stmt.VarDecl{
		Name: "updated",
		Value: stmt.RecordUpdate{
			Base:       stmt.VarRef{Name: "s"},
			RecordType: "BigState",
			Fields: []stmt.FieldInit{
				{Name: "f00", Value: stmt.VarRef{Name: lastVar}},
				{Name: "f37", Value: stmt.LitInt{Value: 9999}},
			},
		},
	})

	prog := &stmt.Program{
		TypeDecls: []stmt.TypeDecl{
			{
				Name: "BigState",
				Kind: stmt.RecordDecl{Fields: recFields},
			},
		},
		FuncDecls: []stmt.FuncDecl{
			{
				Name: "mkState",
				Return: stmt.RecordLit{
					TypeName: "BigState",
					Fields:   recInit,
				},
			},
			{
				Name:   "step",
				Params: []stmt.Param{{Name: "s", Type: stmt.NamedType{Name: "BigState"}}},
				Body:   body,
				Return: stmt.TupleLit{Elems: []stmt.Expr{
					stmt.FieldAccess{Record: stmt.VarRef{Name: "updated"}, Field: "f00", RecordType: "BigState"},
					stmt.FieldAccess{Record: stmt.VarRef{Name: "updated"}, Field: "f19", RecordType: "BigState"},
					stmt.FieldAccess{Record: stmt.VarRef{Name: "updated"}, Field: "f37", RecordType: "BigState"},
					stmt.FieldAccess{Record: stmt.VarRef{Name: "s"}, Field: "f00", RecordType: "BigState"},
					stmt.FieldAccess{Record: stmt.VarRef{Name: "s"}, Field: "f37", RecordType: "BigState"},
				}},
			},
			{
				Name: "main",
				Return: stmt.Call{
					Func: stmt.VarRef{Name: "step"},
					Args: []stmt.Expr{stmt.Call{Func: stmt.VarRef{Name: "mkState"}}},
				},
				Exported: true,
			},
		},
	}

	img, err := Compile(prog)
	if err != nil {
		t.Fatalf("Compile failed: %v", err)
	}
	for _, p := range img.Prototypes {
		if p.EvalOnly {
			t.Fatalf("function %s fell back to EvalOnly: %s", p.Name, p.EvalReason)
		}
		if p.Name == "step" {
			// Dead-local reclamation + OpUpdateRecord should keep step well
			// below 38 registers (no 38-reg contiguous block, no 115 leaked locals).
			if p.NumRegs > 20 {
				t.Errorf("step NumRegs = %d, expected <= 20 with OpUpdateRecord + dead-local reclamation", p.NumRegs)
			}
			hasUpdate := false
			for _, inst := range p.Instructions {
				if inst.Op() == bytecode.OpUpdateRecord {
					hasUpdate = true
					break
				}
			}
			if !hasUpdate {
				t.Errorf("expected step to emit OpUpdateRecord")
			}
		}
	}

	m := vm.NewVM(img)
	got, err := m.Run(img.Prototypes[img.EntryPoint], nil)
	if err != nil {
		t.Fatalf("VM Run failed: %v", err)
	}
	tup := got.AsTuple()
	want := []int64{int64(numLets), 190, 9999, 0, 370}
	for i, w := range want {
		if tup[i].Int != w {
			t.Errorf("result[%d] = %d, want %d", i, tup[i].Int, w)
		}
	}
}

// TestCompile_WideRecordUpdate_220LiveLocals verifies that even when 220 locals
// are simultaneously live across a 38-field record update (so dead-local
// reclamation cannot free them), OpUpdateRecord still compiles cleanly because
// it only needs O(updated_fields) contiguous registers instead of 38.
func TestCompile_WideRecordUpdate_220LiveLocals(t *testing.T) {
	const numFields = 38
	const numLive = 220

	recFields := make([]stmt.RecordField, numFields)
	recInit := make([]stmt.FieldInit, numFields)
	for i := 0; i < numFields; i++ {
		name := fmt.Sprintf("f%02d", i)
		recFields[i] = stmt.RecordField{Name: name, Type: stmt.PrimitiveType{Kind: stmt.PrimInt}}
		recInit[i] = stmt.FieldInit{Name: name, Value: stmt.LitInt{Value: int64(i)}}
	}

	body := make([]stmt.Stmt, 0, numLive+2)
	for i := 0; i < numLive; i++ {
		body = append(body, stmt.VarDecl{
			Name:  fmt.Sprintf("live%d", i),
			Value: stmt.LitInt{Value: 1},
		})
	}
	body = append(body, stmt.VarDecl{
		Name: "updated",
		Value: stmt.RecordUpdate{
			Base:       stmt.VarRef{Name: "s"},
			RecordType: "BigState",
			Fields:     []stmt.FieldInit{{Name: "f00", Value: stmt.LitInt{Value: 42}}},
		},
	})
	// Keep all 220 locals live past the record update by summing them in Return.
	var sum stmt.Expr = stmt.FieldAccess{Record: stmt.VarRef{Name: "updated"}, Field: "f00", RecordType: "BigState"}
	for i := 0; i < numLive; i++ {
		sum = stmt.BinOp{Op: stmt.OpAdd, Left: sum, Right: stmt.VarRef{Name: fmt.Sprintf("live%d", i)}}
	}

	prog := &stmt.Program{
		TypeDecls: []stmt.TypeDecl{{Name: "BigState", Kind: stmt.RecordDecl{Fields: recFields}}},
		FuncDecls: []stmt.FuncDecl{
			{Name: "mkState", Return: stmt.RecordLit{TypeName: "BigState", Fields: recInit}},
			{Name: "step", Params: []stmt.Param{{Name: "s", Type: stmt.NamedType{Name: "BigState"}}}, Body: body, Return: sum},
			{Name: "main", Return: stmt.Call{Func: stmt.VarRef{Name: "step"}, Args: []stmt.Expr{stmt.Call{Func: stmt.VarRef{Name: "mkState"}}}}, Exported: true},
		},
	}

	img, err := Compile(prog)
	if err != nil {
		t.Fatalf("Compile failed: %v", err)
	}
	for _, p := range img.Prototypes {
		if p.EvalOnly {
			t.Fatalf("function %s fell back to EvalOnly: %s", p.Name, p.EvalReason)
		}
	}
	m := vm.NewVM(img)
	got, err := m.Run(img.Prototypes[img.EntryPoint], nil)
	if err != nil {
		t.Fatalf("VM Run failed: %v", err)
	}
	if want := int64(42 + numLive); got.Int != want {
		t.Errorf("got %d, want %d", got.Int, want)
	}
}

// TestCompile_DeadLocalReclamation_Shadowing verifies that shadowing a local
// variable releases the old register once dead without clobbering the new one.
func TestCompile_DeadLocalReclamation_Shadowing(t *testing.T) {
	body := []stmt.Stmt{
		stmt.VarDecl{Name: "x", Value: stmt.LitInt{Value: 10}},
		stmt.VarDecl{Name: "x", Value: stmt.BinOp{Op: stmt.OpAdd, Left: stmt.VarRef{Name: "x"}, Right: stmt.LitInt{Value: 5}}},
		stmt.VarDecl{Name: "_unused", Value: stmt.LitInt{Value: 999}},
		stmt.VarDecl{Name: "x", Value: stmt.BinOp{Op: stmt.OpMul, Left: stmt.VarRef{Name: "x"}, Right: stmt.LitInt{Value: 2}}},
	}
	got := runCompiled(t, nil, body, stmt.VarRef{Name: "x"}, nil)
	if got.Int != 30 {
		t.Errorf("got %d, want 30", got.Int)
	}
}
