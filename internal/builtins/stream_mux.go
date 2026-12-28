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

// registerStreamSelectEventsWith registers the _stream_select_events_with builtin
func registerStreamSelectEventsWith() {
	err := RegisterEffectBuiltin(BuiltinSpec{
		Module:  "std/stream",
		Name:    "_stream_select_events_with",
		NumArgs: 3,
		IsPure:  false,
		Effect:  "Stream",
		Type:    makeStreamSelectEventsWithType,
		Impl: func(ctx *effects.EffContext, args []eval.Value) (eval.Value, error) {
			return effects.Call(ctx, "Stream", "selectEventsWith", args)
		},

		Metadata: &BuiltinMetadata{
			Description: "Run deterministic priority-ordered event loop with per-call timeout options and explicit stop reason",
			LongDesc: `Runs the multi-source event loop with optional per-call idleTimeoutMs and
maxDurationMs overrides (0 inherits StreamContext defaults; < 0 errors) and returns a
SelectStopReason ADT (AllSourcesClosed, HandlerStopped, IdleTimedOut, MaxDurationReached,
or HandlerError(string)).`,
			Params: []ParamDoc{
				{Name: "sources", Description: "List of StreamSource handles"},
				{Name: "opts", Description: "SelectOptions record {idleTimeoutMs: int, maxDurationMs: int}"},
				{Name: "handler", Description: "Function: StreamEvent -> bool (true=continue, false=stop)"},
			},
			Returns:   "SelectStopReason",
			Since:     "v1.1.0",
			Stability: StabilityExperimental,
			Tags:      []string{"stream", "async", "select", "multiplexer", "event-loop"},
			Category:  "stream",
		},
	})
	if err != nil {
		panic(fmt.Sprintf("failed to register _stream_select_events_with: %v", err))
	}
}

// makeStreamSelectEventsWithType builds the type signature for _stream_select_events_with
// Type: ([StreamSource], {idleTimeoutMs: int, maxDurationMs: int}, (StreamEvent -> bool ! {e})) -> SelectStopReason ! {Stream, e}
func makeStreamSelectEventsWithType() types.Type {
	T := types.NewBuilder()
	optsType := T.Record(
		types.Field("idleTimeoutMs", T.Int()),
		types.Field("maxDurationMs", T.Int()),
	)
	handlerType := T.Func(T.Con("StreamEvent")).Returns(T.Bool()).RowTail("e").Effects()
	return T.Func(
		T.List(T.Con("StreamSource")), // sources
		optsType,                      // opts
		handlerType,                   // handler
	).Returns(
		T.Con("SelectStopReason"),
	).RowTail("e").Effects("Stream")
}

// registerStreamSelectEventsFold registers the _stream_select_events_fold builtin
func registerStreamSelectEventsFold() {
	err := RegisterEffectBuiltin(BuiltinSpec{
		Module:  "std/stream",
		Name:    "_stream_select_events_fold",
		NumArgs: 4,
		IsPure:  false,
		Effect:  "Stream",
		Type:    makeStreamSelectEventsFoldType,
		Impl: func(ctx *effects.EffContext, args []eval.Value) (eval.Value, error) {
			return effects.Call(ctx, "Stream", "selectEventsFold", args)
		},

		Metadata: &BuiltinMetadata{
			Description: "Run deterministic priority-ordered event loop threading an accumulator value",
			LongDesc: `Runs the multi-source event loop threading an accumulator value through
handler(acc, event) -> (nextAcc, keepGoing) and returning (finalAcc, SelectStopReason).
On HandlerError(msg), returns the last committed accumulator alongside HandlerError(msg).`,
			Params: []ParamDoc{
				{Name: "sources", Description: "List of StreamSource handles"},
				{Name: "opts", Description: "SelectOptions record {idleTimeoutMs: int, maxDurationMs: int}"},
				{Name: "init", Description: "Initial accumulator value"},
				{Name: "handler", Description: "Function: (s, StreamEvent) -> (s, bool) ! {e}"},
			},
			Returns:   "(s, SelectStopReason)",
			Since:     "v1.7.0",
			Stability: StabilityExperimental,
			Tags:      []string{"stream", "async", "select", "fold", "multiplexer", "event-loop"},
			Category:  "stream",
		},
	})
	if err != nil {
		panic(fmt.Sprintf("failed to register _stream_select_events_fold: %v", err))
	}
}

// makeStreamSelectEventsFoldType builds the type signature for _stream_select_events_fold
// Type: ([StreamSource], {idleTimeoutMs: int, maxDurationMs: int}, s, ((s, StreamEvent) -> (s, bool) ! {e})) -> (s, SelectStopReason) ! {Stream, e}
func makeStreamSelectEventsFoldType() types.Type {
	T := types.NewBuilder()
	optsType := T.Record(
		types.Field("idleTimeoutMs", T.Int()),
		types.Field("maxDurationMs", T.Int()),
	)
	s := T.Var("s")
	handlerRet := &types.TTuple{Elements: []types.Type{s, T.Bool()}}
	handlerType := T.Func(s, T.Con("StreamEvent")).Returns(handlerRet).RowTail("e").Effects()
	return T.Func(
		T.List(T.Con("StreamSource")), // sources
		optsType,                      // opts
		s,                             // init
		handlerType,                   // handler
	).Returns(
		&types.TTuple{Elements: []types.Type{s, T.Con("SelectStopReason")}},
	).RowTail("e").Effects("Stream")
}

// registerStreamAsyncExecProcessLines registers the _stream_async_exec_process_lines builtin
func registerStreamAsyncExecProcessLines() {
	err := RegisterEffectBuiltin(BuiltinSpec{
		Module:  "std/stream",
		Name:    "_stream_async_exec_process_lines",
		NumArgs: 4,
		IsPure:  false,
		Effect:  "Stream",
		Type:    makeStreamAsyncExecProcessLinesType,
		Impl: func(ctx *effects.EffContext, args []eval.Value) (eval.Value, error) {
			return effects.Call(ctx, "Stream", "asyncExecProcessLines", args)
		},

		Metadata: &BuiltinMetadata{
			Description: "Spawn a subprocess and deliver its stdout line-by-line as SourceText events",
			LongDesc: `Spawns a subprocess and reads its stdout line-by-line (emitting SourceText(name, line)
immediately on each newline with trailing \r\n or \n stripped, capped at StreamContext.MaxMessageSize),
followed by ProcessExited(name, exitCode) when the subprocess terminates.
Requires both Process and Stream capabilities.`,
			Params: []ParamDoc{
				{Name: "cmd", Description: "Command name (resolved via allowlist/PATH)"},
				{Name: "args", Description: "List of string arguments (no shell expansion)"},
				{Name: "name", Description: "Source name for SourceText/ProcessExited matching"},
				{Name: "priority", Description: "Dispatch priority (higher = checked first)"},
			},
			Returns:   "StreamSource",
			Since:     "v1.1.0",
			Stability: StabilityExperimental,
			Tags:      []string{"stream", "async", "process", "subprocess", "lines", "source"},
			Category:  "stream",
		},
	})
	if err != nil {
		panic(fmt.Sprintf("failed to register _stream_async_exec_process_lines: %v", err))
	}
}

// makeStreamAsyncExecProcessLinesType builds the type signature for _stream_async_exec_process_lines
// Type: (string, [string], string, int) -> StreamSource ! {Stream, Process}
func makeStreamAsyncExecProcessLinesType() types.Type {
	T := types.NewBuilder()
	return T.Func(
		T.String(),         // cmd
		T.List(T.String()), // args
		T.String(),         // name
		T.Int(),            // priority
	).Returns(
		T.Con("StreamSource"),
	).Effects("Stream", "Process")
}

// registerStreamAsyncExecProcessStream registers the _stream_async_exec_process_stream builtin
func registerStreamAsyncExecProcessStream() {
	err := RegisterEffectBuiltin(BuiltinSpec{
		Module:  "std/stream",
		Name:    "_stream_async_exec_process_stream",
		NumArgs: 5,
		IsPure:  false,
		Effect:  "Stream",
		Type:    makeStreamAsyncExecProcessStreamType,
		Impl: func(ctx *effects.EffContext, args []eval.Value) (eval.Value, error) {
			return effects.Call(ctx, "Stream", "asyncExecProcessStream", args)
		},

		Metadata: &BuiltinMetadata{
			Description: "Spawn a subprocess and deliver its stdout bytes immediately as OS pipe reads return",
			LongDesc: `Spawns a subprocess and delivers stdout bytes as soon as the OS pipe returns
(single Read up to maxChunkSize per SourceBytes(name, data) event, without waiting to fill maxChunkSize),
followed by ProcessExited(name, exitCode) when the subprocess terminates.
Requires both Process and Stream capabilities.`,
			Params: []ParamDoc{
				{Name: "cmd", Description: "Command name (resolved via allowlist/PATH)"},
				{Name: "args", Description: "List of string arguments (no shell expansion)"},
				{Name: "name", Description: "Source name for SourceBytes/ProcessExited matching"},
				{Name: "priority", Description: "Dispatch priority (higher = checked first)"},
				{Name: "maxChunkSize", Description: "Maximum bytes per SourceBytes event"},
			},
			Returns:   "StreamSource",
			Since:     "v1.1.0",
			Stability: StabilityExperimental,
			Tags:      []string{"stream", "async", "process", "subprocess", "unbuffered", "source"},
			Category:  "stream",
		},
	})
	if err != nil {
		panic(fmt.Sprintf("failed to register _stream_async_exec_process_stream: %v", err))
	}
}

// makeStreamAsyncExecProcessStreamType builds the type signature for _stream_async_exec_process_stream
// Type: (string, [string], string, int, int) -> StreamSource ! {Stream, Process}
func makeStreamAsyncExecProcessStreamType() types.Type {
	T := types.NewBuilder()
	return T.Func(
		T.String(),         // cmd
		T.List(T.String()), // args
		T.String(),         // name
		T.Int(),            // priority
		T.Int(),            // maxChunkSize
	).Returns(
		T.Con("StreamSource"),
	).Effects("Stream", "Process")
}
