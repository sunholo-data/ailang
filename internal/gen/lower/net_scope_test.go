package lower

import (
	"testing"

	"github.com/sunholo-data/ailang/internal/core"
	"github.com/sunholo-data/ailang/internal/types"
)

// M-NET-SCOPE-PUBLIC design D-C, #2797: a function declaring
// ! {Net[scope=public]} lowers normally and carries the scope in its
// FrameMode, which the VM pushes on entry. Dropping the scope silently on the
// VM path would be a silent fallback.
func netScopeProgram(params map[string]string) (*core.Program, types.CoreTypeInfo) {
	lamID := uint64(100)
	row := &types.Row{Kind: types.EffectRow, Labels: map[string]types.Type{"Net": types.Unit()}}
	if params != nil {
		row.Params = map[string]map[string]string{"Net": params}
	}
	cti := makeCTI(map[uint64]types.Type{
		lamID: &types.TFunc2{Params: []types.Type{types.TString}, Return: types.TString, EffectRow: row},
		101:   types.TString,
	})
	prog := &core.Program{
		Decls: []core.CoreExpr{&core.Let{
			CoreNode: core.CoreNode{NodeID: 1},
			Name:     "fetch",
			Value: &core.Lambda{
				CoreNode: core.CoreNode{NodeID: lamID},
				Params:   []string{"u"},
				Body:     coreVar(101, "u"),
			},
			Body: &core.Lit{CoreNode: core.CoreNode{NodeID: 2}, Kind: core.UnitLit},
		}},
		Meta: map[string]*core.DeclMeta{"fetch": {Name: "fetch", IsExport: true}},
	}
	return prog, cti
}

func TestNetScopePublic_CarriesFrameMode(t *testing.T) {
	prog, cti := netScopeProgram(map[string]string{"scope": "public"})
	out, err := LowerProgram(prog, cti, nil, "main")
	if err != nil {
		t.Fatal(err)
	}
	if len(out.FuncDecls) != 1 {
		t.Fatalf("want 1 func, got %d", len(out.FuncDecls))
	}
	fd := out.FuncDecls[0]
	if fd.LowerError != "" {
		t.Fatalf("a Net[scope=public] function must lower normally, LowerError=%q", fd.LowerError)
	}
	if fd.FrameMode == nil || fd.FrameMode.NetScope != "public" {
		t.Fatalf("a Net[scope=public] function must carry the scope for the VM to push, FrameMode=%+v", fd.FrameMode)
	}
}

func TestNetScopeBare_LoweredNormally(t *testing.T) {
	prog, cti := netScopeProgram(nil)
	out, err := LowerProgram(prog, cti, nil, "main")
	if err != nil {
		t.Fatal(err)
	}
	if fd := out.FuncDecls[0]; fd.LowerError != "" || fd.FrameMode != nil {
		t.Fatalf("bare Net must lower normally with no frame, got LowerError=%q FrameMode=%+v", fd.LowerError, fd.FrameMode)
	}
}
