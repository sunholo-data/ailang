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

	idleTimeout, maxDuration, err := parseSelectOptions("_stream_select_events_with", args[1], ctx.Stream.IdleTimeout, ctx.Stream.MaxDuration)
	if err != nil {
		return nil, err
	}

	handler := args[2]

	reason, err := selectEventsLoop(sources, handler, ctx.FnCaller, idleTimeout, maxDuration)
	if err != nil {
		return nil, fmt.Errorf("_stream_select_events_with: %w", err)
	}

	return reason.toADT(), nil
}

// StreamSelectEventsFold runs the deterministic multi-source event loop,
// threading an accumulator value through handler(acc, event) -> (nextAcc, keepGoing)
// and returning (finalAcc, SelectStopReason).
//
// Args: [sources: [StreamSource], opts: {idleTimeoutMs: int, maxDurationMs: int}, init: s, handler: (s, StreamEvent) -> (s, bool)]
// Returns: (s, SelectStopReason)
func StreamSelectEventsFold(ctx *EffContext, args []eval.Value) (eval.Value, error) {
	if len(args) != 4 {
		return nil, fmt.Errorf("_stream_select_events_fold: expected 4 arguments (sources, opts, init, handler), got %d", len(args))
	}

	if ctx.Stream == nil {
		return nil, fmt.Errorf("E_STREAM_NO_CONTEXT: Stream effect not configured (missing --caps Stream)")
	}

	if ctx.FnCallerN == nil {
		return nil, fmt.Errorf("_stream_select_events_fold: FnCallerN not set on EffContext (evaluator not wired)")
	}

	sources, err := extractStreamSources(ctx, "_stream_select_events_fold", args[0])
	if err != nil {
		return nil, err
	}

	idleTimeout, maxDuration, err := parseSelectOptions("_stream_select_events_fold", args[1], ctx.Stream.IdleTimeout, ctx.Stream.MaxDuration)
	if err != nil {
		return nil, err
	}

	acc := args[2]
	handler := args[3]

	dispatch := func(adtVal eval.Value) (bool, error) {
		next, keep, err := callFoldHandlerSafe(ctx.FnCallerN, handler, acc, adtVal)
		if err != nil {
			return false, err
		}
		acc = next
		return keep, nil
	}
	onTimeout := func(msg string) {
		errEvt := eventToADT(streamEvent{
			kind:    "error",
			errType: "Timeout",
			text:    msg,
		})
		if next, _, err := callFoldHandlerSafe(ctx.FnCallerN, handler, acc, errEvt); err == nil {
			acc = next
		}
	}

	reason, err := selectEventsLoopWithDispatch(sources, idleTimeout, maxDuration, dispatch, onTimeout, nil)
	if err != nil {
		return nil, fmt.Errorf("_stream_select_events_fold: %w", err)
	}

	return &eval.TupleValue{Elements: []eval.Value{acc, reason.toADT()}}, nil
}

func callFoldHandlerSafe(fnCallerN func(eval.Value, []eval.Value) (eval.Value, error), handler, acc, event eval.Value) (eval.Value, bool, error) {
	var result eval.Value
	var callErr error

	func() {
		defer func() {
			if r := recover(); r != nil {
				if exit, ok := r.(*eval.EvalExitCode); ok {
					panic(exit)
				}
				callErr = fmt.Errorf("handler panic: %v", r)
			}
		}()
		result, callErr = fnCallerN(handler, []eval.Value{acc, event})
	}()

	if callErr != nil {
		return nil, false, callErr
	}
	tup, ok := result.(*eval.TupleValue)
	if !ok || len(tup.Elements) != 2 {
		return nil, false, fmt.Errorf("selectEventsFold handler must return (s, bool) tuple, got %T", result)
	}
	bv, ok := tup.Elements[1].(*eval.BoolValue)
	if !ok {
		return nil, false, fmt.Errorf("selectEventsFold handler second tuple element must be bool, got %T", tup.Elements[1])
	}
	return tup.Elements[0], bv.Value, nil
}

func parseSelectOptions(opName string, arg eval.Value, defaultIdle, defaultMax time.Duration) (time.Duration, time.Duration, error) {
	optsRec, ok := arg.(*eval.RecordValue)
	if !ok {
		return 0, 0, fmt.Errorf("%s: expected SelectOptions record for opts, got %T", opName, arg)
	}

	idleTimeout := defaultIdle
	maxDuration := defaultMax

	idleRaw, ok := optsRec.Fields["idleTimeoutMs"]
	if !ok {
		return 0, 0, fmt.Errorf("%s: opts missing required field idleTimeoutMs", opName)
	}
	idleMs, ok := idleRaw.(*eval.IntValue)
	if !ok {
		return 0, 0, fmt.Errorf("%s: opts.idleTimeoutMs expected int, got %T", opName, idleRaw)
	}
	if idleMs.Value < 0 {
		return 0, 0, fmt.Errorf("%s: opts.idleTimeoutMs must be >= 0, got %d", opName, idleMs.Value)
	}
	if idleMs.Value > 0 {
		idleTimeout = time.Duration(idleMs.Value) * time.Millisecond
	}

	maxRaw, ok := optsRec.Fields["maxDurationMs"]
	if !ok {
		return 0, 0, fmt.Errorf("%s: opts missing required field maxDurationMs", opName)
	}
	maxMs, ok := maxRaw.(*eval.IntValue)
	if !ok {
		return 0, 0, fmt.Errorf("%s: opts.maxDurationMs expected int, got %T", opName, maxRaw)
	}
	if maxMs.Value < 0 {
		return 0, 0, fmt.Errorf("%s: opts.maxDurationMs must be >= 0, got %d", opName, maxMs.Value)
	}
	if maxMs.Value > 0 {
		maxDuration = time.Duration(maxMs.Value) * time.Millisecond
	}

	return idleTimeout, maxDuration, nil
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
