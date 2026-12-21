package executor

import "testing"

func TestCapSignal(t *testing.T) {
	for _, c := range []struct {
		r    *Result
		want string
	}{
		{&Result{FinishReason: FinishLength}, CapSignalLength},
		{&Result{FinishReason: "max_turns"}, CapSignalStepExhausted}, // claude error_max_turns
		{&Result{FinishReason: "max_steps"}, CapSignalStepExhausted},
		{&Result{FinishReason: FinishStepExhausted}, CapSignalStepExhausted},
		{&Result{FinishReason: FinishCostExhausted}, CapSignalCostKilled},
		{&Result{CostKilledAt: 2.1, FinishReason: FinishStop}, CapSignalCostKilled}, // the kill, not the last wire stop
		{&Result{ThrashKilledAt: 900000}, CapSignalTokenCap},
		{&Result{FinishReason: FinishThrashAborted}, CapSignalTokenCap},
	} {
		if got, ok := CapSignal(c.r); !ok || got != c.want {
			t.Errorf("%+v: got %q %v, want %q", c.r, got, ok, c.want)
		}
	}
	for _, r := range []*Result{nil, {FinishReason: FinishStop}, {FinishReason: FinishTimeout}, {FinishReason: FinishIdleKilled}, {FinishReason: FinishError}, {}} {
		if got, ok := CapSignal(r); ok {
			t.Errorf("%+v is not a cap, got %q", r, got)
		}
	}
}
