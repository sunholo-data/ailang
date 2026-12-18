package effects

import (
	"fmt"
	"time"

	"github.com/sunholo-data/ailang/internal/eval"
)

// M-ASYNC-IO: New Stream effect operations for multi-source event multiplexing.
//
// These operations extend the Stream effect with:
//   - sourceOfConn: wraps a StreamConnection as an EventSource
//   - asyncReadStdinLines: creates a line-buffered stdin reader source
//   - selectEvents: runs the deterministic multi-source event loop

// StreamSourceOfConn wraps an existing StreamConnection as an EventSource.
//
// Args: [conn: StreamConn(int), name: string, priority: int]
// Returns: StreamSource(int) — opaque handle stored in StreamContext.sources
func StreamSourceOfConn(ctx *EffContext, args []eval.Value) (eval.Value, error) {
	if len(args) != 3 {
		return nil, fmt.Errorf("_stream_source_of_conn: expected 3 arguments (conn, name, priority), got %d", len(args))
	}

	connID, err := extractConnID(args[0])
	if err != nil {
		return nil, fmt.Errorf("_stream_source_of_conn: %w", err)
	}

	nameVal, ok := args[1].(*eval.StringValue)
	if !ok {
		return nil, fmt.Errorf("_stream_source_of_conn: expected string for name, got %T", args[1])
	}

	priorityVal, ok := args[2].(*eval.IntValue)
	if !ok {
		return nil, fmt.Errorf("_stream_source_of_conn: expected int for priority, got %T", args[2])
	}

	if ctx.Stream == nil {
		return nil, fmt.Errorf("E_STREAM_NO_CONTEXT: Stream effect not configured (missing --caps Stream)")
	}

	conn, ok := ctx.Stream.GetConnection(connID)
	if !ok {
		return nil, fmt.Errorf("_stream_source_of_conn: connection %d not found", connID)
	}

	source := NewConnSource(conn, nameVal.Value, int(priorityVal.Value))
	sourceID := ctx.Stream.AcquireSource(source)

	return makeStreamSource(sourceID), nil
}

// StreamAsyncReadStdinLines creates an EventSource that reads lines from stdin.
//
// Args: [name: string, priority: int]
// Returns: StreamSource(int) — opaque handle stored in StreamContext.sources
func StreamAsyncReadStdinLines(ctx *EffContext, args []eval.Value) (eval.Value, error) {
	if len(args) != 2 {
		return nil, fmt.Errorf("_stream_async_read_stdin_lines: expected 2 arguments (name, priority), got %d", len(args))
	}

	nameVal, ok := args[0].(*eval.StringValue)
	if !ok {
		return nil, fmt.Errorf("_stream_async_read_stdin_lines: expected string for name, got %T", args[0])
	}

	priorityVal, ok := args[1].(*eval.IntValue)
	if !ok {
		return nil, fmt.Errorf("_stream_async_read_stdin_lines: expected int for priority, got %T", args[1])
	}

	if ctx.Stream == nil {
		return nil, fmt.Errorf("E_STREAM_NO_CONTEXT: Stream effect not configured (missing --caps Stream)")
	}

	release, err := ctx.beginInputRead()
	if err != nil {
		return nil, fmt.Errorf("asyncReadStdinLines: %w", err)
	}
	source := newOwnedStdinSource(ctx.GetIOReader(), nameVal.Value, int(priorityVal.Value), release, ctx.prependIOInput)
	sourceID := ctx.Stream.AcquireSource(source)

	return makeStreamSource(sourceID), nil
}

// StreamSelectEvents runs the deterministic multi-source event loop.
//
// Args: [sources: list of StreamSource(int), handler: StreamEvent -> bool]
// Returns: unit
func StreamSelectEvents(ctx *EffContext, args []eval.Value) (eval.Value, error) {
	if len(args) != 2 {
		return nil, fmt.Errorf("_stream_select_events: expected 2 arguments (sources, handler), got %d", len(args))
	}

	if ctx.Stream == nil {
		return nil, fmt.Errorf("E_STREAM_NO_CONTEXT: Stream effect not configured (missing --caps Stream)")
	}

	if ctx.FnCaller == nil {
		return nil, fmt.Errorf("_stream_select_events: FnCaller not set on EffContext (evaluator not wired)")
	}

	sources, err := extractStreamSources(ctx, "_stream_select_events", args[0])
	if err != nil {
		return nil, err
	}

	handler := args[1]

	// Use stream context timeouts
	idleTimeout := ctx.Stream.IdleTimeout
	maxDuration := ctx.Stream.MaxDuration

	_, err = selectEventsLoop(sources, handler, ctx.FnCaller, idleTimeout, maxDuration)
	if err != nil {
		return nil, fmt.Errorf("_stream_select_events: %w", err)
	}

	return &eval.UnitValue{}, nil
}

// StreamSelectEventsWith runs the deterministic multi-source event loop with
// per-call timeout overrides and returns the explicit SelectStopReason ADT.
//
// Args: [sources: [StreamSource], opts: {idleTimeoutMs: int, maxDurationMs: int}, handler: StreamEvent -> bool]
// Returns: SelectStopReason
func StreamSelectEventsWith(ctx *EffContext, args []eval.Value) (eval.Value, error) {
	if len(args) != 3 {
		return nil, fmt.Errorf("_stream_select_events_with: expected 3 arguments (sources, opts, handler), got %d", len(args))
	}

	if ctx.Stream == nil {
		return nil, fmt.Errorf("E_STREAM_NO_CONTEXT: Stream effect not configured (missing --caps Stream)")
	}

	if ctx.FnCaller == nil {
		return nil, fmt.Errorf("_stream_select_events_with: FnCaller not set on EffContext (evaluator not wired)")
	}

	sources, err := extractStreamSources(ctx, "_stream_select_events_with", args[0])
	if err != nil {
		return nil, err
	}

	optsRec, ok := args[1].(*eval.RecordValue)
	if !ok {
		return nil, fmt.Errorf("_stream_select_events_with: expected SelectOptions record for opts, got %T", args[1])
	}

	idleTimeout := ctx.Stream.IdleTimeout
	maxDuration := ctx.Stream.MaxDuration

	idleRaw, ok := optsRec.Fields["idleTimeoutMs"]
	if !ok {
		return nil, fmt.Errorf("_stream_select_events_with: opts missing required field idleTimeoutMs")
	}
	idleMs, ok := idleRaw.(*eval.IntValue)
	if !ok {
		return nil, fmt.Errorf("_stream_select_events_with: opts.idleTimeoutMs expected int, got %T", idleRaw)
	}
	if idleMs.Value < 0 {
		return nil, fmt.Errorf("_stream_select_events_with: opts.idleTimeoutMs must be >= 0, got %d", idleMs.Value)
	}
	if idleMs.Value > 0 {
		idleTimeout = time.Duration(idleMs.Value) * time.Millisecond
	}

	maxRaw, ok := optsRec.Fields["maxDurationMs"]
	if !ok {
		return nil, fmt.Errorf("_stream_select_events_with: opts missing required field maxDurationMs")
	}
	maxMs, ok := maxRaw.(*eval.IntValue)
	if !ok {
		return nil, fmt.Errorf("_stream_select_events_with: opts.maxDurationMs expected int, got %T", maxRaw)
	}
	if maxMs.Value < 0 {
		return nil, fmt.Errorf("_stream_select_events_with: opts.maxDurationMs must be >= 0, got %d", maxMs.Value)
	}
	if maxMs.Value > 0 {
		maxDuration = time.Duration(maxMs.Value) * time.Millisecond
	}

	handler := args[2]

	reason, err := selectEventsLoop(sources, handler, ctx.FnCaller, idleTimeout, maxDuration)
	if err != nil {
		return nil, fmt.Errorf("_stream_select_events_with: %w", err)
	}

	return reason.toADT(), nil
}

func extractStreamSources(ctx *EffContext, opName string, arg eval.Value) ([]EventSource, error) {
	listVal, ok := arg.(*eval.ListValue)
	if !ok {
		return nil, fmt.Errorf("%s: expected list of StreamSource for sources, got %T", opName, arg)
	}

	sources := make([]EventSource, 0, len(listVal.Elements))
	for i, elem := range listVal.Elements {
		sourceID, err := extractSourceID(elem)
		if err != nil {
			return nil, fmt.Errorf("%s: source[%d]: %w", opName, i, err)
		}

		source, ok := ctx.Stream.GetSource(sourceID)
		if !ok {
			return nil, fmt.Errorf("%s: source[%d]: source %d not found", opName, i, sourceID)
		}
		sources = append(sources, source)
	}
	return sources, nil
}

// --- Helper functions ---

// makeStreamSource creates a StreamSource(id) ADT value.
func makeStreamSource(id int) eval.Value {
	return &eval.TaggedValue{
		ModulePath: "std/stream",
		TypeName:   "StreamSource",
		CtorName:   "StreamSource",
		Fields:     []eval.Value{&eval.IntValue{Value: id}},
	}
}

// extractSourceID extracts the integer ID from a StreamSource(int) ADT value.
func extractSourceID(v eval.Value) (int, error) {
	adt, ok := v.(*eval.TaggedValue)
	if !ok {
		return 0, fmt.Errorf("expected StreamSource(int), got %T", v)
	}

	if adt.CtorName != "StreamSource" || len(adt.Fields) < 1 {
		return 0, fmt.Errorf("expected StreamSource(int), got %s", adt.CtorName)
	}

	intVal, ok := adt.Fields[0].(*eval.IntValue)
	if !ok {
		return 0, fmt.Errorf("expected StreamSource(int), got StreamSource(%T)", adt.Fields[0])
	}

	return int(intVal.Value), nil
}
