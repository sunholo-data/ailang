package lower

import (
	"testing"

	"github.com/sunholo-data/ailang/internal/core"
	"github.com/sunholo-data/ailang/internal/gen/stmt"
	"github.com/sunholo-data/ailang/internal/types"
)

// #1545, #2797: a function whose type declares a dynamic frame mode
// (Rand[mode=seeded|crypto], @limit/@min budgets, Net[scope=public]) must
// carry it in FuncDecl.FrameMode so the VM pushes the frame. Lowering it
// without the mode silently drops it: crypto draws come from math/rand and
// budgets are not enforced. A NESTED lambda with a mode still sends the
// enclosing function to the evaluator.

func intFn(row *types.Row) *types.TFunc2 {
	return &types.TFunc2{Params: []types.Type{types.TInt}, Return: types.TInt, EffectRow: row}
}

func randRow(mode string) *types.Row {
	row := &types.Row{Kind: types.EffectRow, Labels: map[string]types.Type{"Rand": types.Unit()}}
	if mode != "" {
		row.Params = map[string]map[string]string{"Rand": {"mode": mode}}
	}
	return row
}

// singleFnProgram is `export func f(x) = x` with lambda type fnType.
func singleFnProgram(fnType types.Type) (*core.Program, types.CoreTypeInfo) {
	cti := makeCTI(map[uint64]types.Type{100: fnType, 101: types.TInt})
	prog := &core.Program{
		Decls: []core.CoreExpr{&core.Let{
			CoreNode: core.CoreNode{NodeID: 1},
			Name:     "f",
			Value: &core.Lambda{
				CoreNode: core.CoreNode{NodeID: 100},
				Params:   []string{"x"},
				Body:     coreVar(101, "x"),
			},
			Body: &core.Lit{CoreNode: core.CoreNode{NodeID: 2}, Kind: core.UnitLit},
		}},
		Meta: map[string]*core.DeclMeta{"f": {Name: "f", IsExport: true}},
	}
	return prog, cti
}

func lowerOne(t *testing.T, prog *core.Program, cti types.CoreTypeInfo) stmt.FuncDecl {
	t.Helper()
	out, err := LowerProgram(prog, cti, nil, "main")
	if err != nil {
		t.Fatal(err)
	}
	if len(out.FuncDecls) != 1 {
		t.Fatalf("want 1 func, got %d", len(out.FuncDecls))
	}
	if len(out.FuncDecls[0].Params) != 1 {
		t.Fatalf("stub/function must keep arity 1, got %d", len(out.FuncDecls[0].Params))
	}
	return out.FuncDecls[0]
}

// frameOf lowers prog and requires a normal (non-stub) function, returning
// the rendering of its frame ("" for none).
func frameOf(t *testing.T, prog *core.Program, cti types.CoreTypeInfo) string {
	t.Helper()
	fd := lowerOne(t, prog, cti)
	if fd.LowerError != "" {
		t.Fatalf("a top-level moded function must lower normally, LowerError=%q", fd.LowerError)
	}
	if fd.FrameMode == nil {
		return ""
	}
	return frameModeString(fd.FrameMode)
}

func TestFrameMode_RandModesCarried(t *testing.T) {
	for _, mode := range []string{"seeded", "crypto"} {
		prog, cti := singleFnProgram(intFn(randRow(mode)))
		if got, want := frameOf(t, prog, cti), "Rand[mode="+mode+"]"; got != want {
			t.Errorf("Rand[mode=%s]: frame = %q, want %q", mode, got, want)
		}
	}
}

func TestFrameMode_OsRandHasNoFrame(t *testing.T) {
	for _, mode := range []string{"", "os"} {
		prog, cti := singleFnProgram(intFn(randRow(mode)))
		if got := frameOf(t, prog, cti); got != "" {
			t.Errorf("Rand (mode %q) must carry no frame, got %q", mode, got)
		}
	}
}

func TestFrameMode_ClockFSNetModesCarriedAndDefaultsOmitted(t *testing.T) {
	effectRow := func(effect, mode string) *types.Row {
		row := &types.Row{Kind: types.EffectRow, Labels: map[string]types.Type{effect: types.Unit()}}
		if mode != "" {
			row.Params = map[string]map[string]string{effect: {"mode": mode}}
		}
		return row
	}
	for _, tc := range []struct {
		effect, mode, want string
	}{
		{"Clock", "pinned", "Clock[mode=pinned]"},
		{"Clock", "wall", ""},
		{"Clock", "", ""},
		{"FS", "fixture", "FS[mode=fixture]"},
		{"FS", "real", ""},
		{"FS", "", ""},
		{"Net", "recorded", "Net[mode=recorded]"},
		{"Net", "live", ""},
		{"Net", "", ""},
	} {
		prog, cti := singleFnProgram(intFn(effectRow(tc.effect, tc.mode)))
		if got := frameOf(t, prog, cti); got != tc.want {
			t.Errorf("%s[mode=%q]: frame = %q, want %q", tc.effect, tc.mode, got, tc.want)
		}
	}
}

func TestFrameMode_BudgetsCarried(t *testing.T) {
	two, one := 2, 1
	cases := map[string]*types.Row{
		"IO @limit=2": {Kind: types.EffectRow, Labels: map[string]types.Type{"IO": types.Unit()}, Budgets: map[string]*int{"IO": &two}},
		"IO @min=1":   {Kind: types.EffectRow, Labels: map[string]types.Type{"IO": types.Unit()}, MinBudgets: map[string]*int{"IO": &one}},
	}
	for want, row := range cases {
		prog, cti := singleFnProgram(intFn(row))
		if got := frameOf(t, prog, cti); got != want {
			t.Errorf("frame = %q, want %q", got, want)
		}
	}
}

// A nested lambda carries its own mode, and the enclosing function none.
func TestFrameMode_NestedLambdaCarriesIt(t *testing.T) {
	inner := &types.TFunc2{Params: []types.Type{types.TInt}, Return: types.TInt, EffectRow: randRow("crypto")}
	outer := &types.TFunc2{Params: []types.Type{types.TInt}, Return: inner}
	cti := makeCTI(map[uint64]types.Type{100: outer, 200: inner, 201: types.TInt})
	prog := &core.Program{
		Decls: []core.CoreExpr{&core.Let{
			CoreNode: core.CoreNode{NodeID: 1},
			Name:     "mk",
			Value: &core.Lambda{
				CoreNode: core.CoreNode{NodeID: 100},
				Params:   []string{"x"},
				Body: &core.Lambda{
					CoreNode: core.CoreNode{NodeID: 200},
					Params:   []string{"y"},
					Body:     coreVar(201, "y"),
				},
			},
			Body: &core.Lit{CoreNode: core.CoreNode{NodeID: 2}, Kind: core.UnitLit},
		}},
		Meta: map[string]*core.DeclMeta{"mk": {Name: "mk", IsExport: true}},
	}
	fd := lowerOne(t, prog, cti)
	if fd.LowerError != "" || fd.FrameMode != nil {
		t.Fatalf("LowerError = %q, frame = %v", fd.LowerError, fd.FrameMode)
	}
	if m := fd.Return.(stmt.Lambda).FrameMode; m == nil || frameModeString(m) != "Rand[mode=crypto]" {
		t.Fatalf("nested lambda's frame = %v", m)
	}
}
