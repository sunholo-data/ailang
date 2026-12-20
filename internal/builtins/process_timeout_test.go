package builtins

import (
	"testing"
	"time"

	"github.com/sunholo-data/ailang/internal/effects"
	"github.com/sunholo-data/ailang/internal/eval"
	"github.com/sunholo-data/ailang/internal/types"
)

func TestProcessTimeoutNsRegistrationAndValues(t *testing.T) {
	spec, ok := GetSpec("_process_timeout_ns")
	if !ok {
		t.Fatal("missing _process_timeout_ns builtin")
	}
	if spec.NumArgs != 1 || spec.IsPure || spec.Effect != "Process" || spec.Module != "std/process" || spec.Metadata == nil {
		t.Fatalf("invalid builtin metadata: %+v", spec)
	}
	typ := spec.Type().(*types.TFunc2)
	if _, ok := typ.EffectRow.Labels["Process"]; !ok {
		t.Fatalf("Process effect absent: %v", typ)
	}
	if typ.Return.String() != "int" {
		t.Fatalf("return type = %v, want int", typ.Return)
	}

	cases := []struct {
		name    string
		timeout time.Duration
		want    int64
	}{
		{"default 30s", effects.NewProcessContext().Timeout, (30 * time.Second).Nanoseconds()},
		{"1500us", 1500 * time.Microsecond, 1_500_000},
		{"zero", 0, 0},
		{"negative -1s", -1 * time.Second, -1_000_000_000},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			ctx := effects.NewEffContext(nil)
			ctx.Grant(effects.NewCapability("Process"))
			pc := effects.NewProcessContext()
			pc.Timeout = tc.timeout
			ctx.Process = pc

			got, err := spec.Impl(ctx, []eval.Value{&eval.UnitValue{}})
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			iv, ok := got.(*eval.IntValue)
			if !ok {
				t.Fatalf("expected IntValue, got %T", got)
			}
			if int64(iv.Value) != tc.want {
				t.Errorf("got %d, want %d", iv.Value, tc.want)
			}
		})
	}
}
