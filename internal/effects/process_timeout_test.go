package effects

import (
	"testing"
	"time"

	"github.com/sunholo-data/ailang/internal/eval"
)

func TestProcessTimeoutNs(t *testing.T) {
	cases := []struct {
		name    string
		timeout time.Duration
		nilPC   bool
		want    int64
	}{
		{"default", 0, true, (30 * time.Second).Nanoseconds()},
		{"default context", NewProcessContext().Timeout, false, (30 * time.Second).Nanoseconds()},
		{"sub-millisecond 1500us", 1500 * time.Microsecond, false, 1_500_000},
		{"zero", 0, false, 0},
		{"negative -1s", -1 * time.Second, false, -1_000_000_000},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			ctx := NewEffContext(nil)
			ctx.Grant(NewCapability("Process"))
			if !tc.nilPC {
				pc := NewProcessContext()
				pc.Timeout = tc.timeout
				ctx.Process = pc
			}
			got, err := Call(ctx, "Process", "timeoutNs", []eval.Value{&eval.UnitValue{}})
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			iv, ok := got.(*eval.IntValue)
			if !ok {
				t.Fatalf("expected IntValue, got %T", got)
			}
			if int64(iv.Value) != tc.want {
				t.Errorf("timeoutNs = %d, want %d", iv.Value, tc.want)
			}
		})
	}

	t.Run("missing capability", func(t *testing.T) {
		ctx := NewEffContext(nil)
		_, err := Call(ctx, "Process", "timeoutNs", []eval.Value{&eval.UnitValue{}})
		if _, ok := err.(*CapabilityError); !ok {
			t.Fatalf("expected *CapabilityError, got %T: %v", err, err)
		}
	})

	t.Run("bad arity", func(t *testing.T) {
		ctx := NewEffContext(nil)
		ctx.Grant(NewCapability("Process"))
		if _, err := Call(ctx, "Process", "timeoutNs", nil); err == nil {
			t.Fatal("expected error for missing unit argument")
		}
	})

	t.Run("bad arg type", func(t *testing.T) {
		ctx := NewEffContext(nil)
		ctx.Grant(NewCapability("Process"))
		if _, err := Call(ctx, "Process", "timeoutNs", []eval.Value{&eval.IntValue{Value: 1}}); err == nil {
			t.Fatal("expected error for non-unit argument")
		}
	})
}
