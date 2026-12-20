package vm

import (
	"testing"
	"time"

	"github.com/sunholo-data/ailang/internal/bytecode"
	"github.com/sunholo-data/ailang/internal/bytecode/compiler"
	"github.com/sunholo-data/ailang/internal/effects"
	"github.com/sunholo-data/ailang/internal/gen/stmt"
)

func TestProcessTimeoutNsNativeVM(t *testing.T) {
	img, err := compiler.Compile(&stmt.Program{FuncDecls: []stmt.FuncDecl{{
		Name:   "get_timeout",
		Return: stmt.BuiltinCall{Name: "__process_timeout_ns", Args: []stmt.Expr{stmt.LitUnit{}}},
	}}})
	if err != nil {
		t.Fatalf("compile __process_timeout_ns: %v", err)
	}
	if img.Prototypes[0].EvalOnly {
		t.Fatal("__process_timeout_ns requires evaluator fallback")
	}

	idx := terminalEffectIndex(t, "__process_timeout_ns")
	m := NewVM(bytecode.NewImage())
	m.Effects = effects.NewEffContext(nil)
	m.Effects.Grant(effects.NewCapability("Process"))
	m.Effects.Process = effects.NewProcessContext()

	cases := []struct {
		timeout time.Duration
		want    int64
	}{
		{30 * time.Second, (30 * time.Second).Nanoseconds()},
		{1500 * time.Microsecond, 1_500_000},
		{0, 0},
		{-1 * time.Second, -1_000_000_000},
	}
	for _, tc := range cases {
		m.Effects.Process.Timeout = tc.timeout
		got, err := m.callEffectBuiltin(idx, []bytecode.Value{bytecode.Unit()})
		if err != nil {
			t.Fatalf("callEffectBuiltin(%v): %v", tc.timeout, err)
		}
		if got.Tag != bytecode.TagInt || got.Int != tc.want {
			t.Errorf("timeout=%v: got %v, want %d", tc.timeout, got, tc.want)
		}
	}
}
