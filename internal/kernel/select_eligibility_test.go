package kernel

import (
	"slices"
	"testing"

	"github.com/sunholo-data/ailang/internal/gen/stmt"
)

func TestInspectEligibility_SeparatesEligibleAndRefused(t *testing.T) {
	// One pure numeric function (eligible), one helper called by it (eligible),
	// and one function using an unsupported closure (refused).
	prog := &stmt.Program{
		Package: "testpkg",
		FuncDecls: []stmt.FuncDecl{
			{
				Module:     "pkg/m",
				Name:       "helper",
				Params:     []stmt.Param{{Name: "x", Type: stmt.PrimitiveType{Kind: stmt.PrimInt}}},
				ReturnType: stmt.PrimitiveType{Kind: stmt.PrimInt},
				Return:     stmt.BinOp{Op: stmt.OpAdd, Left: stmt.VarRef{Name: "x"}, Right: stmt.LitInt{Value: 1}},
			},
			{
				Module:     "pkg/m",
				Name:       "incTwice",
				Params:     []stmt.Param{{Name: "x", Type: stmt.PrimitiveType{Kind: stmt.PrimInt}}},
				ReturnType: stmt.PrimitiveType{Kind: stmt.PrimInt},
				Return: stmt.Call{
					Func: stmt.GlobalRef{Module: "pkg/m", Name: "helper"},
					Args: []stmt.Expr{
						stmt.Call{
							Func: stmt.GlobalRef{Module: "pkg/m", Name: "helper"},
							Args: []stmt.Expr{stmt.VarRef{Name: "x"}},
						},
					},
				},
			},
			{
				Module:     "pkg/m",
				Name:       "makesClosure",
				Params:     []stmt.Param{{Name: "x", Type: stmt.PrimitiveType{Kind: stmt.PrimInt}}},
				ReturnType: stmt.PrimitiveType{Kind: stmt.PrimInt},
				Return: stmt.Lambda{
					Params: []stmt.Param{{Name: "y", Type: stmt.PrimitiveType{Kind: stmt.PrimInt}}},
					Return: stmt.VarRef{Name: "y"},
				},
			},
			{
				Module:     "pkg/dep",
				Name:       "depHelper",
				Params:     []stmt.Param{{Name: "x", Type: stmt.PrimitiveType{Kind: stmt.PrimInt}}},
				ReturnType: stmt.PrimitiveType{Kind: stmt.PrimInt},
				Return:     stmt.BinOp{Op: stmt.OpMul, Left: stmt.VarRef{Name: "x"}, Right: stmt.LitInt{Value: 2}},
			},
			{
				Module:     "pkg/m",
				Name:       "usesDep",
				Params:     []stmt.Param{{Name: "x", Type: stmt.PrimitiveType{Kind: stmt.PrimInt}}},
				ReturnType: stmt.PrimitiveType{Kind: stmt.PrimInt},
				Return: stmt.Call{
					Func: stmt.GlobalRef{Module: "pkg/dep", Name: "depHelper"},
					Args: []stmt.Expr{stmt.VarRef{Name: "x"}},
				},
			},
		},
	}

	// Keep only functions in pkg/m; depHelper must still be visible as a callee
	// so usesDep is classified eligible, while depHelper itself is not counted.
	rep := InspectEligibility(prog, Options{
		Keep: func(name string) bool {
			return len(name) >= len("pkg/m.") && name[:len("pkg/m.")] == "pkg/m."
		},
	})

	wantEligible := []string{"pkg/m.helper", "pkg/m.incTwice", "pkg/m.usesDep"}
	if !slices.Equal(rep.Eligible, wantEligible) {
		t.Fatalf("Eligible = %v, want %v (Refused = %v)", rep.Eligible, wantEligible, rep.Refused)
	}
	if len(rep.Refused) != 1 {
		t.Fatalf("len(Refused) = %d, want 1 (%v)", len(rep.Refused), rep.Refused)
	}
	if reason, ok := rep.Refused["pkg/m.makesClosure"]; !ok || reason == "" {
		t.Fatalf("expected refusal reason for pkg/m.makesClosure, got %v", rep.Refused)
	}
}
