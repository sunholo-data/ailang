package compiler

import (
	"slices"
	"testing"

	"github.com/sunholo-data/ailang/internal/bytecode"
	"github.com/sunholo-data/ailang/internal/gen/stmt"
)

// checked is f(n) = f(n) with one requires and one ensures clause.
func checked(ensures stmt.FuncDecl) *stmt.Program {
	n := []stmt.Param{{Name: "n"}}
	ensures.Name, ensures.Params = "f$ensures0", []stmt.Param{{Name: "n"}, {Name: "result"}}
	return &stmt.Program{FuncDecls: []stmt.FuncDecl{
		{Name: "f", Params: n, Return: stmt.Call{Func: stmt.VarRef{Name: "f"}, Args: []stmt.Expr{stmt.VarRef{Name: "n"}}}, FrameMode: &stmt.FrameMode{
			Requires: []stmt.ContractClause{{Check: "f$requires0", Function: "f", Message: "n > 0", Location: "a.ail:2:3"}},
			Ensures:  []stmt.ContractClause{{Check: "f$ensures0", Function: "f", Message: "ok", Location: "a.ail:3:3"}},
		}},
		{Name: "f$requires0", Params: n, Return: stmt.LitBool{Value: true}},
		ensures,
	}}
}

func proto(t *testing.T, img *bytecode.BytecodeImage, name string) *bytecode.FuncPrototype {
	t.Helper()
	i := slices.IndexFunc(img.Prototypes, func(p *bytecode.FuncPrototype) bool { return p.Name == name })
	if i < 0 {
		t.Fatalf("no %s", name)
	}
	return img.Prototypes[i]
}

func TestContractClausesAreResolved(t *testing.T) {
	img, err := Compile(checked(stmt.FuncDecl{Return: stmt.LitBool{Value: true}}))
	if err != nil {
		t.Fatal(err)
	}
	f := proto(t, img, "f")
	if len(f.Frame.Requires) != 1 || len(f.Frame.Ensures) != 1 {
		t.Fatalf("clauses: %+v", f.Frame)
	}
	if c := f.Frame.Requires[0]; img.Prototypes[c.Proto].Name != "f$requires0" || c.Location != "a.ail:2:3" {
		t.Errorf("requires: %+v", c)
	}
	if c := f.Frame.Ensures[0]; img.Prototypes[c.Proto].Name != "f$ensures0" {
		t.Errorf("ensures: %+v", c)
	}
	for _, inst := range f.Instructions {
		if inst.Op() == bytecode.OpTailCall {
			t.Error("a function with an ensures clause makes a tail call")
		}
	}
	if f.Frame.Ensures = nil; !f.Frame.Replaceable() {
		t.Error("a requires clause keeps the frame")
	}
}

// If a clause does not compile, the evaluator runs the function and checks it.
// Running it on the VM without the clause would hide a violation.
func TestUncompiledClauseLeavesTheFunctionToTheEvaluator(t *testing.T) {
	img, err := Compile(checked(stmt.FuncDecl{LowerError: "no way"}))
	if err != nil {
		t.Fatal(err)
	}
	if f := proto(t, img, "f"); !f.EvalOnly || f.EvalReason != "contract: no way" || len(f.Instructions) > 0 {
		t.Errorf("f: evaluator-only %v (%q), %d instructions", f.EvalOnly, f.EvalReason, len(f.Instructions))
	}
}
