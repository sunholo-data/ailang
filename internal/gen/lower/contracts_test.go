package lower

import (
	"strings"
	"testing"

	"github.com/sunholo-data/ailang/internal/core"
	"github.com/sunholo-data/ailang/internal/gen/stmt"
)

func contractOf(kind core.ContractKind, e core.CoreExpr) *core.Program {
	name := "f"
	return &core.Program{
		Decls: []core.CoreExpr{&core.Let{Name: name, Value: &core.Lambda{Params: []string{"result"}, Body: &core.Var{Name: "result"}}}},
		Meta:  map[string]*core.DeclMeta{name: {Contracts: []*core.Contract{{Kind: kind, Expr: e, Message: "m", Location: "l"}}}},
	}
}

func TestAddContracts(t *testing.T) {
	yes := &core.Lit{Kind: core.BoolLit, Value: true}
	for _, tc := range []struct {
		kind                      core.ContractKind
		requires, ensures, checks int
	}{{core.RequiresKind, 1, 0, 1}, {core.EnsuresKind, 0, 1, 1}} {
		decls := []stmt.FuncDecl{{Name: "f"}}
		checks := AddContracts(decls, contractOf(tc.kind, yes), nil)
		m := decls[0].FrameMode
		if m == nil || len(m.Requires) != tc.requires || len(m.Ensures) != tc.ensures || len(checks) != tc.checks {
			t.Errorf("%v: %+v, %d functions", tc.kind, m, len(checks))
			continue
		}
		last := checks[len(checks)-1]
		if tc.ensures == 1 && (len(last.Params) != 2 || last.Params[0].Name == "result" || last.Params[1].Name != "result") {
			t.Errorf("%v: parameters %+v", tc.kind, last.Params)
		}
	}
}

// unknownExpr is an expression that lowering does not know, so lowering panics.
// Do not use a nil node for that: recovering from a nil dereference can crash the
// test binary on Windows (golang/go#81238).
type unknownExpr struct{ *core.Lit }

// What cannot be checked on the VM is left to the evaluator, and says why.
func TestContractThatCannotBeLowered(t *testing.T) {
	decls := []stmt.FuncDecl{{Name: "f"}}
	if checks := AddContracts(decls, contractOf(core.EnsuresKind, unknownExpr{&core.Lit{}}), nil); len(checks) != 0 || !strings.Contains(decls[0].LowerError, "unhandled Core expression type") {
		t.Errorf("a broken expression: %d functions, error %q", len(checks), decls[0].LowerError)
	}
	p := contractOf(core.EnsuresKind, &core.Lit{Kind: core.BoolLit, Value: true})
	p.Decls[0].(*core.Let).Value = &core.Lit{Kind: core.IntLit, Value: 1}
	decls = []stmt.FuncDecl{{Name: "f"}}
	if AddContracts(decls, p, nil); decls[0].LowerError != "f has a contract but is not a function" {
		t.Errorf("not a function: error %q", decls[0].LowerError)
	}
}
