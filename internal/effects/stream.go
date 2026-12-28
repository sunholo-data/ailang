package effects

import (
	"fmt"
	"net/http"
	"sync"
	"time"

	"github.com/sunholo-data/ailang/internal/eval"
)

// StreamStatus represents the connection state
type StreamStatus int

const (
	StreamStatusConnecting StreamStatus = iota
	StreamStatusOpen
	StreamStatusClosing
	StreamStatusClosed
)

func (s StreamStatus) String() string {
	switch s {
	case StreamStatusConnecting:
		return "Connecting"
	case StreamStatusOpen:
		return "Open"
	case StreamStatusClosing:
		return "Closing"
	case StreamStatusClosed:
		return "StreamClosed"
	default:
		return "Unknown"
	}
}

// StreamConnection holds per-connection state for a WebSocket or SSE connection.
type StreamConnection struct {
	mu           sync.Mutex
	transport    StreamTransport // WebSocket only: registered platform transport (stream_ws.go)
	httpResp     *http.Response  // SSE only: HTTP response for body close
	protocol     string          // "WebSocket" or "SSE"
	lastEventID  string          // SSE only: last received id: field
	status       StreamStatus
	handler      eval.Value // AILANG handler function (StreamEvent -> bool ! {e})
	eventBuffer  chan streamEvent
	done         chan struct{} // Signals read goroutine to stop
	idleTimeout  time.Duration
	maxDuration  time.Duration
	subprotocol  string
	messagesSent int
	messagesRecv int
	bytesSent    int64
	bytesRecv    int64
}

// streamEvent is an internal representation of a stream event before conversion to AILANG ADT.
type streamEvent struct {
	kind         string // "message", "binary", "opened", "closed", "error", "ping", "sse_data", "source_text", "source_bytes"
	text         string
	data         []byte
	code         int
	reason       string
	errType      string // "ConnectionFailed", "Timeout", "BudgetExhausted", "ProtocolError", etc.
	sseEventType string // SSE event: field (e.g. "content_block_delta", "message_stop")
	sseID        string // SSE id: field
	sourceName   string // M-ASYNC-IO: source tag for SourceText/SourceBytes events
}

// Close gracefully shuts down the connection (normal closure).
func (sc *StreamConnection) Close() {
	sc.CloseWithCode(0, "")
}

// CloseWithCode shuts the connection down, sending code and reason in the
// WebSocket close frame (0 = normal closure). SSE ignores the code.
// Idempotent: only the first close sends a frame.
func (sc *StreamConnection) CloseWithCode(code int, reason string) {
	sc.mu.Lock()
	if sc.status == StreamStatusClosed || sc.status == StreamStatusClosing {
		sc.mu.Unlock()
		return
	}
	sc.status = StreamStatusClosing
	sc.mu.Unlock()

	// Protocol-specific close
	if sc.httpResp != nil {
		// HTTP-backed stream (SSE, NDJSON, httpStreamPost): close the response body
		if sc.httpResp.Body != nil {
			_ = sc.httpResp.Body.Close()
		}
	} else {
		sc.closeWS(code, reason)
	}

	// Signal read goroutine to stop
	select {
	case <-sc.done:
	default:
		close(sc.done)
	}

	sc.mu.Lock()
	sc.status = StreamStatusClosed
	sc.mu.Unlock()
}

// Status returns the current connection status.
func (sc *StreamConnection) Status() StreamStatus {
	sc.mu.Lock()
	defer sc.mu.Unlock()
	return sc.status
}

// ResponseHead returns a snapshot of the HTTP status code and response headers
// for an HTTP-backed stream connection (sseConnect, ssePost, ndjsonPost,
// httpStreamPost). Returns (0, nil, false) for non-HTTP connections such as
// WebSocket.
func (sc *StreamConnection) ResponseHead() (int, http.Header, bool) {
	sc.mu.Lock()
	defer sc.mu.Unlock()
	if sc.httpResp == nil {
		return 0, nil, false
	}
	return sc.httpResp.StatusCode, sc.httpResp.Header.Clone(), true
}

// SSEEventInfo is the exported, Go-callable representation of one stream
// event. Used by Go-side consumers like the AI call-stream accumulator
// (M-AI-CALL-STREAM-HELPER) which drain events directly without going
// through the AILANG handler dispatch path.
//
// Field semantics mirror the unexported streamEvent struct one-for-one
// so existing AILANG-side ADT mapping in this file stays the source of
// truth. Kind values: "sse_data", "message", "binary", "opened",
// "closed", "error", "ping", "source_text", "source_bytes".
type SSEEventInfo struct {
	Kind        string // event tag — see field doc above
	EventType   string // SSE event: field (sse_data only)
	Data        string // text body (sse_data, message, error)
	BinaryData  []byte // raw bytes (binary, source_bytes)
	CloseCode   int    // close code (closed only)
	CloseReason string // close reason (closed only)
	ErrType     string // error type tag (error only)
	SourceName  string // M-ASYNC-IO source tag
}

// DrainEventsToFunc drains events from the connection into a Go-side
// callback. The callback returns true to continue, false to stop the
// loop. Returns nil on clean termination (callback returned false or
// channel closed) or a timeout error if no events arrive within the
// connection's idleTimeout.
//
// Used by Go-side accumulator helpers (e.g. _ai_call_stream) that
// implement their own loop logic in Go rather than dispatching to an
// AILANG handler. AILANG-facing consumers should still use
// runEventLoop + onEvent for the standard event-loop pattern.
//
// Threading: the read goroutine continues writing to the event buffer
// independently. This method is safe to call once per connection;
// concurrent drains on the same connection are not supported.
func (sc *StreamConnection) DrainEventsToFunc(cb func(SSEEventInfo) bool) error {
	for {
		select {
		case evt, ok := <-sc.eventBuffer:
			if !ok {
				return nil
			}
			info := SSEEventInfo{
				Kind:        evt.kind,
				EventType:   evt.sseEventType,
				Data:        evt.text,
				BinaryData:  evt.data,
				CloseCode:   evt.code,
				CloseReason: evt.reason,
				ErrType:     evt.errType,
				SourceName:  evt.sourceName,
			}
			if !cb(info) {
				return nil
			}
		case <-time.After(sc.idleTimeout):
			return fmt.Errorf("E_STREAM_IDLE_TIMEOUT: no events for %v", sc.idleTimeout)
		case <-sc.done:
			return nil
		}
	}
}

func init() {
	RegisterOp("Stream", "connect", StreamConnect)
	RegisterOp("Stream", "send", StreamSend)
	RegisterOp("Stream", "onEvent", StreamOnEvent)
	RegisterOp("Stream", "runEventLoop", StreamRunEventLoop)
	RegisterOp("Stream", "close", StreamClose)
	RegisterOp("Stream", "status", StreamGetStatus)
	RegisterOp("Stream", "sse_response", StreamSSEResponse)

	// M-ASYNC-IO: Multi-source event multiplexing
	RegisterOp("Stream", "sourceOfConn", StreamSourceOfConn)
	RegisterOp("Stream", "asyncReadStdinLines", StreamAsyncReadStdinLines)
	RegisterOp("Stream", "selectEvents", StreamSelectEvents)
	RegisterOp("Stream", "selectEventsWith", StreamSelectEventsWith)
	RegisterOp("Stream", "selectEventsFold", StreamSelectEventsFold)
	RegisterOp("Stream", "asyncExecProcess", StreamAsyncExecProcess)
	RegisterOp("Stream", "asyncExecProcessLines", StreamAsyncExecProcessLines)
	RegisterOp("Stream", "asyncExecProcessStream", StreamAsyncExecProcessStream)
}

// streamSend sends a message on a connection.
//
// Args: [conn: StreamConn(int), msg: StreamMessage(Text(string)|Bin(bytes))]
// Returns: Result[unit, StreamError]
func StreamSend(ctx *EffContext, args []eval.Value) (eval.Value, error) {
	if len(args) != 2 {
		return nil, fmt.Errorf("_stream_send: expected 2 arguments, got %d", len(args))
	}

	connID, err := extractConnID(args[0])
	if err != nil {
		return nil, err
	}

	conn, ok := ctx.Stream.GetConnection(connID)
	if !ok {
		return makeStreamErr("ConnectionFailed", "connection not found"), nil
	}

	if conn.Status() != StreamStatusOpen {
		return makeStreamErr("ConnectionFailed", "connection not open"), nil
	}

	// HTTP-backed stream connections (SSE, NDJSON, httpStreamPost) are read-only — no silent fallback
	if conn.protocol == "SSE" || conn.protocol == "NDJSON" || conn.httpResp != nil {
		return makeStreamErr("ProtocolError", "SSE connections are read-only; use WebSocket for bidirectional messaging"), nil
	}

	// Budget check: Stream.send consumes one budget unit (after connection validation)
	if err := ctx.RequireCapWithBudget("Stream", "stream.send"); err != nil {
		return makeStreamErr("BudgetExhausted", err.Error()), nil
	}

	// Extract message variant — auto-wrap plain strings as Text(string)
	var adt *eval.TaggedValue
	if sv, ok := args[1].(*eval.StringValue); ok {
		adt = &eval.TaggedValue{
			ModulePath: "std/stream",
			TypeName:   "StreamMessage",
			CtorName:   "Text",
			Fields:     []eval.Value{sv},
		}
	} else if tagged, ok := args[1].(*eval.TaggedValue); ok {
		adt = tagged
	} else {
		return nil, fmt.Errorf("_stream_send: expected string or StreamMessage ADT (Text/Bin), got %T", args[1])
	}

	conn.mu.Lock()
	defer conn.mu.Unlock()

	switch adt.CtorName {
	case "Text":
		if len(adt.Fields) < 1 {
			return nil, fmt.Errorf("_stream_send: Text requires 1 field")
		}
		sv, ok := adt.Fields[0].(*eval.StringValue)
		if !ok {
			return nil, fmt.Errorf("_stream_send: Text field must be string")
		}
		data := []byte(sv.Value)
		if int64(len(data)) > ctx.Stream.MaxMessageSize {
			return makeStreamErr("MessageTooLarge",
				fmt.Sprintf("message size %d exceeds limit %d", len(data), ctx.Stream.MaxMessageSize)), nil
		}
		if err := conn.writeWS(true, data); err != nil {
			return makeStreamErr("ProtocolError", err.Error()), nil
		}
		conn.messagesSent++
		conn.bytesSent += int64(len(data))

	case "Bin":
		if len(adt.Fields) < 1 {
			return nil, fmt.Errorf("_stream_send: Bin requires 1 field")
		}
		bv, ok := adt.Fields[0].(*eval.BytesValue)
		if !ok {
			return nil, fmt.Errorf("_stream_send: Bin field must be bytes")
		}
		if int64(len(bv.Value)) > ctx.Stream.MaxMessageSize {
			return makeStreamErr("MessageTooLarge",
				fmt.Sprintf("message size %d exceeds limit %d", len(bv.Value), ctx.Stream.MaxMessageSize)), nil
		}
		if err := conn.writeWS(false, bv.Value); err != nil {
			return makeStreamErr("ProtocolError", err.Error()), nil
		}
		conn.messagesSent++
		conn.bytesSent += int64(len(bv.Value))

	default:
		return nil, fmt.Errorf("_stream_send: unknown StreamMessage variant: %s", adt.CtorName)
	}

	return makeStreamOkUnit(), nil
}

// streamOnEvent registers an event handler.
//
// Args: [conn: StreamConn(int), handler: StreamEvent -> bool]
// Returns: unit
func StreamOnEvent(ctx *EffContext, args []eval.Value) (eval.Value, error) {
	if len(args) != 2 {
		return nil, fmt.Errorf("_stream_onEvent: expected 2 arguments, got %d", len(args))
	}

	connID, err := extractConnID(args[0])
	if err != nil {
		return nil, err
	}

	conn, ok := ctx.Stream.GetConnection(connID)
	if !ok {
		return nil, fmt.Errorf("_stream_onEvent: connection %d not found", connID)
	}

	conn.mu.Lock()
	conn.handler = args[1]
	conn.mu.Unlock()

	return &eval.UnitValue{}, nil
}

// streamRunEventLoop blocks, dispatching events to the registered handler.
//
// M-ASYNC-IO: Now delegates to selectEventsLoop with a single connSource.
// This makes runEventLoop sugar over the general-purpose multiplexer,
// preserving backward compatibility while sharing the same implementation.
//
// Args: [conn: StreamConn(int)]
// Returns: unit
func StreamRunEventLoop(ctx *EffContext, args []eval.Value) (eval.Value, error) {
	if len(args) != 1 {
		return nil, fmt.Errorf("_stream_runEventLoop: expected 1 argument, got %d", len(args))
	}

	connID, err := extractConnID(args[0])
	if err != nil {
		return nil, err
	}

	conn, ok := ctx.Stream.GetConnection(connID)
	if !ok {
		return nil, fmt.Errorf("_stream_runEventLoop: connection %d not found", connID)
	}

	conn.mu.Lock()
	handler := conn.handler
	conn.mu.Unlock()

	if handler == nil {
		return nil, fmt.Errorf("_stream_runEventLoop: no handler registered (call onEvent first)")
	}

	if ctx.FnCaller == nil {
		return nil, fmt.Errorf("_stream_runEventLoop: FnCaller not set on EffContext (evaluator not wired)")
	}

	// Wrap the connection as a single EventSource and delegate to selectEventsLoop
	source := NewConnSource(conn, fmt.Sprintf("conn:%d", connID), 0)
	sources := []EventSource{source}

	_, err = selectEventsLoop(sources, handler, ctx.FnCaller, conn.idleTimeout, conn.maxDuration)
	if err != nil {
		return nil, fmt.Errorf("_stream_runEventLoop: %w", err)
	}

	return &eval.UnitValue{}, nil
}

// streamClose closes a connection.
func StreamClose(ctx *EffContext, args []eval.Value) (eval.Value, error) {
	if len(args) != 1 {
		return nil, fmt.Errorf("_stream_close: expected 1 argument, got %d", len(args))
	}

	connID, err := extractConnID(args[0])
	if err != nil {
		return nil, err
	}

	conn, ok := ctx.Stream.GetConnection(connID)
	if !ok {
		return &eval.UnitValue{}, nil // Already closed
	}

	conn.Close()
	ctx.Stream.ReleaseConnection(connID)

	return &eval.UnitValue{}, nil
}

// StreamGetStatus returns connection status as a StreamStatus ADT value.
func StreamGetStatus(ctx *EffContext, args []eval.Value) (eval.Value, error) {
	if len(args) != 1 {
		return nil, fmt.Errorf("_stream_status: expected 1 argument, got %d", len(args))
	}

	connID, err := extractConnID(args[0])
	if err != nil {
		return nil, err
	}

	conn, ok := ctx.Stream.GetConnection(connID)
	if !ok {
		return &eval.TaggedValue{ModulePath: "std/stream", TypeName: "StreamStatus", CtorName: "StreamClosed"}, nil
	}

	status := conn.Status()
	return &eval.TaggedValue{ModulePath: "std/stream", TypeName: "StreamStatus", CtorName: status.String()}, nil
}

// StreamSSEResponse returns the HTTP status code and response headers of a live
// HTTP-backed stream connection (sseConnect, ssePost, ndjsonPost, httpStreamPost).
//
// Charges no budget unit (mirrors StreamGetStatus: a pure state read on an
// already-established connection).
//
// Args: [conn: StreamConn(int)]
// Returns: Result[{status: int, headers: List[{name: string, value: string}]}, StreamErrorKind]
func StreamSSEResponse(ctx *EffContext, args []eval.Value) (eval.Value, error) {
	if len(args) != 1 {
		return nil, fmt.Errorf("_stream_sseResponse: expected 1 argument, got %d", len(args))
	}

	if ctx.Stream == nil {
		return nil, fmt.Errorf("E_STREAM_NO_CONTEXT: Stream effect not configured (missing --caps Stream)")
	}

	connID, err := extractConnID(args[0])
	if err != nil {
		return nil, err
	}

	conn, ok := ctx.Stream.GetConnection(connID)
	if !ok {
		return makeStreamErr("ProtocolError", fmt.Sprintf("stream connection %d not found or already closed", connID)), nil
	}

	statusCode, headers, ok := conn.ResponseHead()
	if !ok {
		return makeStreamErr("ProtocolError", "sseResponse is only available for HTTP-backed stream connections"), nil
	}

	rec := &eval.RecordValue{
		Fields: map[string]eval.Value{
			"status":  &eval.IntValue{Value: statusCode},
			"headers": makeHeadersList(headers),
		},
	}
	return makeStreamOk(rec), nil
}

// --- Helper functions ---

// extractConnID extracts the integer ID from a StreamConn(int) ADT value.
// Handles both direct StreamConn(int) and Result-wrapped Ok(StreamConn(int)).
// Returns a descriptive error if Err(...) is passed.
func extractConnID(v eval.Value) (int, error) {
	adt, ok := v.(*eval.TaggedValue)
	if !ok {
		return 0, fmt.Errorf("expected StreamConn(int) or Ok(StreamConn(int)), got %T", v)
	}

	// Layer 1: Direct StreamConn(int)
	if adt.CtorName == "StreamConn" && len(adt.Fields) >= 1 {
		return extractIntFromStreamConn(adt)
	}

	// Layer 2: Ok(StreamConn(int)) — auto-unwrap Result
	if adt.CtorName == "Ok" && len(adt.Fields) >= 1 {
		inner, ok := adt.Fields[0].(*eval.TaggedValue)
		if !ok {
			return 0, fmt.Errorf("expected Ok(StreamConn(int)), got Ok(%T)", adt.Fields[0])
		}
		if inner.CtorName == "StreamConn" && len(inner.Fields) >= 1 {
			return extractIntFromStreamConn(inner)
		}
		return 0, fmt.Errorf("expected Ok(StreamConn(int)), got Ok(%s(...))", inner.CtorName)
	}

	// Layer 3: Err(...) — provide a descriptive error
	if adt.CtorName == "Err" && len(adt.Fields) >= 1 {
		if errAdt, ok := adt.Fields[0].(*eval.TaggedValue); ok {
			errMsg := errAdt.CtorName
			if len(errAdt.Fields) > 0 {
				if sv, ok := errAdt.Fields[0].(*eval.StringValue); ok {
					errMsg = fmt.Sprintf("%s(%s)", errAdt.CtorName, sv.Value)
				}
			}
			return 0, fmt.Errorf("stream connection failed: %s", errMsg)
		}
		return 0, fmt.Errorf("stream connection failed: Err(%v)", adt.Fields[0])
	}

	return 0, fmt.Errorf("expected StreamConn(int) or Ok(StreamConn(int)), got %s", adt.CtorName)
}

// extractIntFromStreamConn extracts the int ID from a StreamConn(int) TaggedValue.
func extractIntFromStreamConn(adt *eval.TaggedValue) (int, error) {
	intVal, ok := adt.Fields[0].(*eval.IntValue)
	if !ok {
		return 0, fmt.Errorf("expected StreamConn(int), got StreamConn(%T)", adt.Fields[0])
	}
	return int(intVal.Value), nil
}

// makeStreamConn creates a StreamConn(id) ADT value.
func makeStreamConn(id int) eval.Value {
	return &eval.TaggedValue{
		ModulePath: "std/stream",
		TypeName:   "StreamConn",
		CtorName:   "StreamConn",
		Fields:     []eval.Value{&eval.IntValue{Value: id}},
	}
}

// makeStreamErr creates an Err(StreamError) Result value.
func makeStreamErr(variant, msg string) eval.Value {
	return &eval.TaggedValue{
		ModulePath: "std/result",
		TypeName:   "Result",
		CtorName:   "Err",
		Fields: []eval.Value{
			&eval.TaggedValue{
				ModulePath: "std/stream",
				TypeName:   "StreamErrorKind",
				CtorName:   variant,
				Fields:     []eval.Value{&eval.StringValue{Value: msg}},
			},
		},
	}
}

// makeStreamOk creates an Ok(value) Result value.
func makeStreamOk(val eval.Value) eval.Value {
	return &eval.TaggedValue{
		ModulePath: "std/result",
		TypeName:   "Result",
		CtorName:   "Ok",
		Fields:     []eval.Value{val},
	}
}

// makeStreamOkUnit creates an Ok(()) Result value.
func makeStreamOkUnit() eval.Value {
	return &eval.TaggedValue{
		ModulePath: "std/result",
		TypeName:   "Result",
		CtorName:   "Ok",
		Fields:     []eval.Value{&eval.UnitValue{}},
	}
}

// eventToADT converts an internal streamEvent to an AILANG StreamEvent ADT value.
func eventToADT(evt streamEvent) eval.Value {
	switch evt.kind {
	case "message":
		return &eval.TaggedValue{
			ModulePath: "std/stream",
			TypeName:   "StreamEvent",
			CtorName:   "Message",
			Fields:     []eval.Value{&eval.StringValue{Value: evt.text}},
		}
	case "binary":
		return &eval.TaggedValue{
			ModulePath: "std/stream",
			TypeName:   "StreamEvent",
			CtorName:   "Binary",
			Fields:     []eval.Value{&eval.StringValue{Value: string(evt.data)}},
		}
	case "opened":
		return &eval.TaggedValue{
			ModulePath: "std/stream",
			TypeName:   "StreamEvent",
			CtorName:   "Opened",
			Fields:     []eval.Value{&eval.StringValue{Value: evt.text}},
		}
	case "closed":
		return &eval.TaggedValue{
			ModulePath: "std/stream",
			TypeName:   "StreamEvent",
			CtorName:   "Closed",
			Fields: []eval.Value{
				&eval.IntValue{Value: evt.code},
				&eval.StringValue{Value: evt.reason},
			},
		}
	case "error":
		return &eval.TaggedValue{
			ModulePath: "std/stream",
			TypeName:   "StreamEvent",
			CtorName:   "StreamError",
			Fields: []eval.Value{
				&eval.TaggedValue{
					ModulePath: "std/stream",
					TypeName:   "StreamErrorKind",
					CtorName:   evt.errType,
					Fields:     []eval.Value{&eval.StringValue{Value: evt.text}},
				},
			},
		}
	case "ping":
		return &eval.TaggedValue{
			ModulePath: "std/stream",
			TypeName:   "StreamEvent",
			CtorName:   "Ping",
			Fields:     []eval.Value{&eval.StringValue{Value: string(evt.data)}},
		}
	case "sse_data":
		// SSE data event: SSEData(eventType, data)
		// eventType carries the SSE event: field (e.g. "content_block_delta")
		return &eval.TaggedValue{
			ModulePath: "std/stream",
			TypeName:   "StreamEvent",
			CtorName:   "SSEData",
			Fields: []eval.Value{
				&eval.StringValue{Value: evt.sseEventType},
				&eval.StringValue{Value: evt.text},
			},
		}
	case "source_text":
		// M-ASYNC-IO: SourceText(sourceName, text)
		return &eval.TaggedValue{
			ModulePath: "std/stream",
			TypeName:   "StreamEvent",
			CtorName:   "SourceText",
			Fields: []eval.Value{
				&eval.StringValue{Value: evt.sourceName},
				&eval.StringValue{Value: evt.text},
			},
		}
	case "source_bytes":
		// M-ASYNC-IO: SourceBytes(sourceName, bytes)
		return &eval.TaggedValue{
			ModulePath: "std/stream",
			TypeName:   "StreamEvent",
			CtorName:   "SourceBytes",
			Fields: []eval.Value{
				&eval.StringValue{Value: evt.sourceName},
				&eval.BytesValue{Value: evt.data},
			},
		}
	case "process_exited":
		// M-STD-STREAM-PROCESS-LIFECYCLE: ProcessExited(sourceName, exitCode)
		return &eval.TaggedValue{
			ModulePath: "std/stream",
			TypeName:   "StreamEvent",
			CtorName:   "ProcessExited",
			Fields: []eval.Value{
				&eval.StringValue{Value: evt.sourceName},
				&eval.IntValue{Value: evt.code},
			},
		}
	default:
		return &eval.TaggedValue{
			ModulePath: "std/stream",
			TypeName:   "StreamEvent",
			CtorName:   "StreamError",
			Fields: []eval.Value{
				&eval.TaggedValue{
					ModulePath: "std/stream",
					TypeName:   "StreamErrorKind",
					CtorName:   "ProtocolError",
					Fields:     []eval.Value{&eval.StringValue{Value: "unknown event: " + evt.kind}},
				},
			},
		}
	}
}

// callHandlerSafe calls an AILANG handler with panic recovery.
// Uses the FnCaller callback set on EffContext to invoke the handler function.
// Returns (shouldContinue, error).
func callHandlerSafe(fnCaller func(eval.Value, eval.Value) (eval.Value, error), handler eval.Value, event eval.Value) (bool, error) {
	var result eval.Value
	var callErr error

	func() {
		defer func() {
			if r := recover(); r != nil {
				if exit, ok := r.(*eval.EvalExitCode); ok {
					panic(exit) // exit() ends the program, not only the loop
				}
				callErr = fmt.Errorf("handler panic: %v", r)
			}
		}()
		result, callErr = fnCaller(handler, event)
	}()

	if callErr != nil {
		return false, callErr
	}

	// Check if handler returned true (continue) or false (stop)
	if bv, ok := result.(*eval.BoolValue); ok {
		return bv.Value, nil
	}

	// If not a bool, treat as continue
	return true, nil
}
