package builtins

import (
	"time"

	"github.com/sunholo-data/ailang/internal/effects"
	"github.com/sunholo-data/ailang/internal/eval"
	"github.com/sunholo-data/ailang/internal/types"
)

func init() {
	registerClockNow()
	registerClockSleep()
}

// _clock_now: Get current Unix timestamp in milliseconds
func registerClockNow() {
	err := RegisterEffectBuiltin(BuiltinSpec{
		Module:  "std/clock",
		Name:    "_clock_now",
		NumArgs: 1, // Unit-argument model: expects one argument (unit)
		Effect:  "Clock",
		Type:    makeClockNowType,
		Impl:    clockNowImpl,
		Metadata: &BuiltinMetadata{
			Description: "Get current Unix timestamp in milliseconds",
			Params:      []ParamDoc{},
			Returns:     "Unix timestamp in milliseconds",
			Examples: []Example{
				{Code: "_clock_now()", Description: "Returns current timestamp (e.g., 1698765432123)"},
			},
			Since:     "v0.3.0",
			Stability: StabilityStable,
			Tags:      []string{"time", "clock", "timestamp"},
			Category:  "clock",
		},
	})
	if err != nil {
		panic("failed to register _clock_now builtin: " + err.Error())
	}
}

func makeClockNowType() types.Type {
	T := types.NewBuilder()
	// Unit-argument model: () -> int ! {Clock}
	return T.Func(T.Unit()).Returns(T.Int()).Effects("Clock")
}

func clockNowImpl(ctx *effects.EffContext, args []eval.Value) (eval.Value, error) {
	// Validate unit argument (defense against type system bugs)
	if len(args) != 1 {
		panic("internal invariant violation: _clock_now expects exactly 1 argument (unit)")
	}
	if _, ok := args[0].(*eval.UnitValue); !ok {
		panic("internal invariant violation: _clock_now expected unit argument")
	}

	// Check Clock capability + budget
	if err := ctx.RequireCapWithBudget("Clock", ""); err != nil {
		return nil, err
	}

	if ctx.CurrentClockMode() == effects.ClockModePinned {
		if !ctx.SeedProvided() {
			return nil, &effects.ClockPinnedModeError{Op: "_clock_now"}
		}
		return &eval.IntValue{Value: ctx.VirtualClockNow()}, nil
	}
	if ctx.SeedProvided() {
		return &eval.IntValue{Value: ctx.VirtualClockNow()}, nil
	}

	// Get current time in milliseconds since Unix epoch
	now := time.Now().UnixMilli()
	return &eval.IntValue{Value: int(now)}, nil
}

// _clock_sleep: Sleep for specified milliseconds
func registerClockSleep() {
	err := RegisterEffectBuiltin(BuiltinSpec{
		Module:  "std/clock",
		Name:    "_clock_sleep",
		NumArgs: 1,
		Effect:  "Clock",
		Type:    makeClockSleepType,
		Impl:    clockSleepImpl,
		Metadata: &BuiltinMetadata{
			Description: "Sleep for specified milliseconds",
			Params: []ParamDoc{
				{Name: "ms", Description: "Number of milliseconds to sleep"},
			},
			Returns: "Unit (no return value)",
			Examples: []Example{
				{Code: "_clock_sleep(1000)", Description: "Sleep for 1 second (1000ms)"},
				{Code: "_clock_sleep(100)", Description: "Sleep for 100 milliseconds"},
			},
			Since:     "v0.3.20",
			Stability: StabilityStable,
			Tags:      []string{"time", "clock", "sleep", "delay"},
			Category:  "clock",
		},
	})
	if err != nil {
		panic("failed to register _clock_sleep builtin: " + err.Error())
	}
}

func makeClockSleepType() types.Type {
	T := types.NewBuilder()
	return T.Func(T.Int()).Returns(T.Unit()).Effects("Clock")
}

func clockSleepImpl(ctx *effects.EffContext, args []eval.Value) (eval.Value, error) {
	// Check Clock capability + budget
	if err := ctx.RequireCapWithBudget("Clock", ""); err != nil {
		return nil, err
	}

	// Extract milliseconds argument
	ms := args[0].(*eval.IntValue).Value
	if ms < 0 {
		ms = 0 // Treat negative values as 0 (no sleep)
	}

	if ctx.CurrentClockMode() == effects.ClockModePinned {
		if !ctx.SeedProvided() {
			return nil, &effects.ClockPinnedModeError{Op: "_clock_sleep"}
		}
		ctx.AdvanceVirtualClock(ms)
		return &eval.UnitValue{}, nil
	}
	if ctx.SeedProvided() {
		ctx.AdvanceVirtualClock(ms)
		return &eval.UnitValue{}, nil
	}

	// Sleep for the specified duration
	time.Sleep(time.Duration(ms) * time.Millisecond)

	// Return unit value
	return &eval.UnitValue{}, nil
}
