package compiler

import (
	"strings"
	"testing"

	"github.com/sunholo-data/ailang/internal/bytecode"
	"github.com/sunholo-data/ailang/internal/gen/stmt"
)

func TestBuiltinGlobalRef_UnaryInMap(t *testing.T) {
	// main() = __list_map($builtin.intToFloat, [1, 2, 3])
	prog := &stmt.Program{
		FuncDecls: []stmt.FuncDecl{{
			Name:     "main",
			Exported: true,
			Return: stmt.BuiltinCall{
				Name: "__list_map",
				Args: []stmt.Expr{
					stmt.GlobalRef{Module: "$builtin", Name: "intToFloat"},
					stmt.ListLit{Elems: []stmt.Expr{
						stmt.LitInt{Value: 1},
						stmt.LitInt{Value: 2},
						stmt.LitInt{Value: 3},
					}},
				},
			},
		}},
	}
	got := runProgram(t, prog, "main", nil)
	elems := got.AsList()
	want := []float64{1.0, 2.0, 3.0}
	if len(elems) != len(want) {
		t.Fatalf("got %d elems, want %d", len(elems), len(want))
	}
	for i, w := range want {
		if elems[i].Tag != bytecode.TagFloat || elems[i].Float() != w {
			t.Fatalf("elem[%d] = %v, want %v", i, elems[i], w)
		}
	}
}

func TestBuiltinGlobalRef_BinaryInFoldl(t *testing.T) {
	// main() = __list_foldl($builtin.concat_String, "", ["a", "b", "c"])
	prog := &stmt.Program{
		FuncDecls: []stmt.FuncDecl{{
			Name:     "main",
			Exported: true,
			Return: stmt.BuiltinCall{
				Name: "__list_foldl",
				Args: []stmt.Expr{
					stmt.GlobalRef{Module: "$builtin", Name: "concat_String"},
					stmt.LitString{Value: ""},
					stmt.ListLit{Elems: []stmt.Expr{
						stmt.LitString{Value: "a"},
						stmt.LitString{Value: "b"},
						stmt.LitString{Value: "c"},
					}},
				},
			},
		}},
	}
	got := runProgram(t, prog, "main", nil)
	if got.Tag != bytecode.TagString || got.AsString() != "abc" {
		t.Fatalf("got %v, want \"abc\"", got)
	}
}

func TestBuiltinGlobalRef_AdaptedBinaryInFoldl(t *testing.T) {
	// bitwiseAnd_Int is an adapted pure builtin (not in native BuiltinNames).
	// main() = __list_foldl($builtin.bitwiseAnd_Int, 15, [7, 3]) => 3
	prog := &stmt.Program{
		FuncDecls: []stmt.FuncDecl{{
			Name:     "main",
			Exported: true,
			Return: stmt.BuiltinCall{
				Name: "__list_foldl",
				Args: []stmt.Expr{
					stmt.GlobalRef{Module: "$builtin", Name: "bitwiseAnd_Int"},
					stmt.LitInt{Value: 15},
					stmt.ListLit{Elems: []stmt.Expr{
						stmt.LitInt{Value: 7},
						stmt.LitInt{Value: 3},
					}},
				},
			},
		}},
	}
	got := runProgram(t, prog, "main", nil)
	if got.Tag != bytecode.TagInt || got.Int != 3 {
		t.Fatalf("got %v, want 3", got)
	}
}

func TestBuiltinGlobalRef_DirectCallAndLocalBinding(t *testing.T) {
	// main() = { let f = $builtin.intToFloat; f(7) + ($builtin.intToFloat)(5) }
	prog := &stmt.Program{
		FuncDecls: []stmt.FuncDecl{{
			Name:     "main",
			Exported: true,
			Body: []stmt.Stmt{
				stmt.VarDecl{
					Name:  "f",
					Value: stmt.GlobalRef{Module: "$builtin", Name: "intToFloat"},
				},
			},
			Return: stmt.BinOp{
				Op: stmt.OpAdd,
				Left: stmt.Call{
					Func: stmt.VarRef{Name: "f"},
					Args: []stmt.Expr{stmt.LitInt{Value: 7}},
				},
				Right: stmt.Call{
					Func: stmt.GlobalRef{Module: "$builtin", Name: "intToFloat"},
					Args: []stmt.Expr{stmt.LitInt{Value: 5}},
				},
			},
		}},
	}
	img, err := Compile(prog)
	if err != nil {
		t.Fatalf("Compile: %v", err)
	}
	// Synthetic wrapper must be deduplicated across multiple references.
	count := 0
	for _, p := range img.Prototypes {
		if p.Name == "$builtin.intToFloat" {
			count++
		}
	}
	if count != 1 {
		t.Fatalf("expected 1 $builtin.intToFloat proto, got %d", count)
	}
	got := runProgram(t, prog, "main", nil)
	if got.Tag != bytecode.TagFloat || got.Float() != 12.0 {
		t.Fatalf("got %v, want 12.0", got)
	}
}

func TestBuiltinGlobalRef_RollbackOnFailedCaller(t *testing.T) {
	// broken() references $builtin.intToFloat and then fails on an unknown global.
	// good() later references $builtin.intToFloat and must still compile cleanly.
	prog := &stmt.Program{
		FuncDecls: []stmt.FuncDecl{
			{
				Name: "broken",
				Body: []stmt.Stmt{
					stmt.VarDecl{
						Name:  "f",
						Value: stmt.GlobalRef{Module: "$builtin", Name: "intToFloat"},
					},
				},
				Return: stmt.GlobalRef{Module: "no/such", Name: "missing"},
			},
			{
				Name:     "good",
				Exported: true,
				Return: stmt.Call{
					Func: stmt.GlobalRef{Module: "$builtin", Name: "intToFloat"},
					Args: []stmt.Expr{stmt.LitInt{Value: 9}},
				},
			},
		},
	}
	img, err := Compile(prog)
	if err != nil {
		t.Fatalf("Compile: %v", err)
	}
	if !img.Prototypes[0].EvalOnly {
		t.Fatal("expected broken to be EvalOnly")
	}
	if img.Prototypes[1].EvalOnly {
		t.Fatalf("expected good to compile natively, got EvalOnly: %s", img.Prototypes[1].EvalReason)
	}
	got := runProgram(t, prog, "good", nil)
	if got.Tag != bytecode.TagFloat || got.Float() != 9.0 {
		t.Fatalf("got %v, want 9.0", got)
	}
}

func TestBuiltinGlobalRef_UnknownAndUnwiredMarkEvalOnly(t *testing.T) {
	unwireEffect(t, "__uuid4")
	prog := &stmt.Program{
		FuncDecls: []stmt.FuncDecl{
			{
				Name:   "unknown",
				Return: stmt.GlobalRef{Module: "$builtin", Name: "no_such_builtin"},
			},
			{
				Name:   "unwired",
				Return: stmt.GlobalRef{Module: "$builtin", Name: "_uuid4"},
			},
		},
	}
	img, err := Compile(prog)
	if err != nil {
		t.Fatalf("Compile: %v", err)
	}
	if !img.Prototypes[0].EvalOnly || !strings.Contains(img.Prototypes[0].EvalReason, `unknown global "$builtin.no_such_builtin"`) {
		t.Fatalf("unknown: EvalOnly=%v reason=%q", img.Prototypes[0].EvalOnly, img.Prototypes[0].EvalReason)
	}
	if !img.Prototypes[1].EvalOnly || !strings.Contains(img.Prototypes[1].EvalReason, "effectful builtin") {
		t.Fatalf("unwired: EvalOnly=%v reason=%q", img.Prototypes[1].EvalOnly, img.Prototypes[1].EvalReason)
	}
}
