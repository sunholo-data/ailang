package vm

import (
	"strings"
	"testing"

	"github.com/sunholo-data/ailang/internal/bytecode"
	"github.com/sunholo-data/ailang/internal/bytecode/compiler"
	"github.com/sunholo-data/ailang/internal/effects"
	"github.com/sunholo-data/ailang/internal/gen/stmt"
)

// tests/vm_corpus/contracts compares the engines. These tests are about what no
// program can see.

// contractVM runs f(b) = b, which ensures result.
func contractVM(t *testing.T, clause stmt.Expr) (*VM, *effects.EffContext, func(bool) error) {
	t.Helper()
	img, err := compiler.Compile(&stmt.Program{FuncDecls: []stmt.FuncDecl{
		{Name: "f", Params: []stmt.Param{{Name: "b"}}, Return: stmt.VarRef{Name: "b"}, FrameMode: &stmt.FrameMode{
			Ensures: []stmt.ContractClause{{Check: "f$ensures0", Function: "f", Message: "result", Location: "a.ail:3:3"}},
		}},
		{Name: "f$ensures0", Params: []stmt.Param{{Name: "b"}, {Name: "result"}}, Return: clause},
	}})
	if err != nil {
		t.Fatal(err)
	}
	ctx := effects.NewEffContext(nil)
	ctx.Contracts = effects.NewContractContextWithMode(effects.ContractModePanic)
	m := NewVM(img)
	m.Effects = ctx
	return m, ctx, func(b bool) error {
		_, err := m.Run(img.Prototypes[0], []bytecode.Value{bytecode.NewBool(b)})
		return err
	}
}

// A VM can be used again after a violation, and keeps no argument alive.
func TestAfterAViolation(t *testing.T) {
	m, ctx, run := contractVM(t, stmt.VarRef{Name: "result"})
	for range 3 {
		if err := run(true); err != nil {
			t.Fatal(err)
		}
		if err := run(false); err == nil || !strings.Contains(err.Error(), "contract violation: ensures failed in f at a.ail:3:3: result") {
			t.Fatalf("error %v", err)
		}
		if len(m.contractArgs) != 0 {
			t.Fatalf("%d arguments left", len(m.contractArgs))
		}
	}
	if n := ctx.Contracts.Collect().TotalCount; n != 0 {
		t.Errorf("%d checks are kept in memory", n)
	}
	ctx.Contracts = nil
	if err := run(false); err != nil {
		t.Errorf("checked although the run does not ask for it: %v", err)
	}
}

func TestContractClauseMustGiveABool(t *testing.T) {
	_, _, run := contractVM(t, stmt.LitInt{Value: 1})
	if err := run(true); err == nil || !strings.Contains(err.Error(), "postcondition at a.ail:3:3 must return bool, got ") {
		t.Errorf("error %v", err)
	}
}
