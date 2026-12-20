package effects

import (
	"fmt"

	"github.com/sunholo-data/ailang/internal/eval"
)

func init() {
	RegisterOp("Process", "timeoutNs", processTimeoutNs)
}

// processTimeoutNs implements Process.timeoutNs() -> int ! {Process}.
// Returns the configured --process-timeout limit (pc.Timeout) in nanoseconds
// before any process starts, preserving sub-millisecond precision (e.g. 1500us
// -> 1_500_000) as well as 0 and negative values faithfully.
func processTimeoutNs(ctx *EffContext, args []eval.Value) (eval.Value, error) {
	if len(args) != 1 {
		return nil, fmt.Errorf("timeoutNs: expected 1 argument (unit), got %d", len(args))
	}
	if _, ok := args[0].(*eval.UnitValue); !ok {
		return nil, fmt.Errorf("timeoutNs: expected unit argument, got %T", args[0])
	}
	pc := ctx.Process
	if pc == nil {
		pc = NewProcessContext()
	}
	return &eval.IntValue{Value: int(pc.Timeout.Nanoseconds())}, nil
}
