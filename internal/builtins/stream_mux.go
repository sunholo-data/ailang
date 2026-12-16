package builtins

import (
	"fmt"

	"github.com/sunholo-data/ailang/internal/effects"
	"github.com/sunholo-data/ailang/internal/eval"
	"github.com/sunholo-data/ailang/internal/types"
)

// registerStreamSelectEvents registers the _stream_select_events builtin
func registerStreamSelectEvents() {
	err := RegisterEffectBuiltin(BuiltinSpec{
		Module:  "std/stream",
		Name:    "_stream_select_events",
		NumArgs: 2,
		IsPure:  false,
		Effect:  "Stream",
		Type:    makeStreamSelectEventsType,
		Impl: func(ctx *effects.EffContext, args []eval.Value) (eval.Value, error) {
			return effects.Call(ctx, "Stream", "selectEvents", args)
		},

		Metadata: &BuiltinMetadata{
			Description: "Run deterministic priority-ordered event loop over multiple sources",
			LongDesc: `The primary multi-source event loop. Blocks, dispatching events from
multiple sources to a handler. Highest-priority sources are checked first (deterministic).
Same-priority sources use round-robin to prevent starvation. Stops when handler returns
false, idle timeout expires, or max duration ceiling is reached.`,
			Params: []ParamDoc{
				{Name: "sources", Description: "List of StreamSource handles"},
				{Name: "handler", Description: "Function: StreamEvent -> bool (true=continue, false=stop)"},
			},
			Returns:   "unit",
			Since:     "v0.9.0",
			Stability: StabilityExperimental,
			Tags:      []string{"stream", "async", "select", "multiplexer", "event-loop"},
			Category:  "stream",
		},
	})
	if err != nil {
		panic(fmt.Sprintf("failed to register _stream_select_events: %v", err))
	}
}

// makeStreamSelectEventsType builds the type signature for _stream_select_events
// Type: ([StreamSource], (StreamEvent -> bool ! {e})) -> unit ! {Stream, e}
// (open handler row, as makeStreamOnEventType and std/stream's selectEvents).
func makeStreamSelectEventsType() types.Type {
	T := types.NewBuilder()
	handlerType := T.Func(T.Con("StreamEvent")).Returns(T.Bool()).RowTail("e").Effects()
	return T.Func(
		T.List(T.Con("StreamSource")), // sources
		handlerType,                   // handler: (StreamEvent -> bool ! {e})
	).Returns(
		T.Unit(),
	).RowTail("e").Effects("Stream")
}

// registerStreamAsyncExecProcess registers the _stream_async_exec_process builtin
func registerStreamAsyncExecProcess() {
	err := RegisterEffectBuiltin(BuiltinSpec{
		Module:  "std/stream",
		Name:    "_stream_async_exec_process",
		NumArgs: 5,
		IsPure:  false,
		Effect:  "Stream",
		Type:    makeStreamAsyncExecProcessType,
		Impl: func(ctx *effects.EffContext, args []eval.Value) (eval.Value, error) {
			return effects.Call(ctx, "Stream", "asyncExecProcess", args)
		},

		Metadata: &BuiltinMetadata{
			Description: "Spawn a subprocess and deliver its stdout as SourceBytes events",
			LongDesc: `Spawns a subprocess and reads its stdout in fixed-size chunks,
delivering each chunk as a SourceBytes(name, bytes) event into selectEvents.
The execution owns subprocess shutdown. selectEvents borrows sources;
returning false does not cancel them. Use cancelProcessSource for explicit stop/join.
Requires both Process (for spawning) and Stream (for source creation) capabilities.
Reuses ProcessContext allowlist and security settings from std/process.`,
			Params: []ParamDoc{
				{Name: "cmd", Description: "Command name (resolved via allowlist/PATH)"},
				{Name: "args", Description: "List of string arguments (no shell expansion)"},
				{Name: "name", Description: "Source name for SourceBytes(name, data) matching"},
				{Name: "priority", Description: "Dispatch priority (higher = checked first)"},
				{Name: "chunkSize", Description: "Bytes per SourceBytes event (determines streaming latency)"},
			},
			Returns:   "StreamSource",
			Since:     "v0.9.0",
			Stability: StabilityExperimental,
			Tags:      []string{"stream", "async", "process", "subprocess", "source"},
			Category:  "stream",
		},
	})
	if err != nil {
		panic(fmt.Sprintf("failed to register _stream_async_exec_process: %v", err))
	}
}

// makeStreamAsyncExecProcessType builds the type signature for _stream_async_exec_process
// Type: (string, [string], string, int, int) -> StreamSource ! {Stream}
func makeStreamAsyncExecProcessType() types.Type {
	T := types.NewBuilder()
	return T.Func(
		T.String(),         // cmd
		T.List(T.String()), // args
		T.String(),         // name
		T.Int(),            // priority
		T.Int(),            // chunkSize
	).Returns(
		T.Con("StreamSource"),
	).Effects("Stream", "Process")
}
