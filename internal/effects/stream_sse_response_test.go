package effects

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/sunholo-data/ailang/internal/eval"
)

func extractHeaderValues(t *testing.T, rec *eval.RecordValue, headerName string) []string {
	t.Helper()
	hdrsVal, ok := rec.Fields["headers"].(*eval.ListValue)
	if !ok {
		t.Fatalf("expected headers ListValue, got %T", rec.Fields["headers"])
	}
	var values []string
	for _, elem := range hdrsVal.Elements {
		hRec, ok := elem.(*eval.RecordValue)
		if !ok {
			t.Fatalf("expected header RecordValue, got %T", elem)
		}
		name := hRec.Fields["name"].(*eval.StringValue).Value
		val := hRec.Fields["value"].(*eval.StringValue).Value
		if strings.EqualFold(name, headerName) {
			values = append(values, val)
		}
	}
	return values
}

func unwrapSSERespErr(t *testing.T, v eval.Value) (ctor string, msg string) {
	t.Helper()
	tagged, ok := v.(*eval.TaggedValue)
	if !ok || tagged.CtorName != "Err" {
		t.Fatalf("expected Err(...), got %v", v)
	}
	inner, ok := tagged.Fields[0].(*eval.TaggedValue)
	if !ok {
		t.Fatalf("expected TaggedValue inside Err, got %T", tagged.Fields[0])
	}
	if len(inner.Fields) > 0 {
		if sv, ok := inner.Fields[0].(*eval.StringValue); ok {
			return inner.CtorName, sv.Value
		}
	}
	return inner.CtorName, ""
}

func TestStreamSSEResponse_AllHTTPConstructors(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Mcp-Session-Id", "sess-abc-123")
		w.Header().Add("Set-Cookie", "a=1")
		w.Header().Add("Set-Cookie", "b=2")

		switch r.URL.Path {
		case "/sse":
			w.Header().Set("Content-Type", "text/event-stream")
			w.WriteHeader(http.StatusOK)
			_, _ = fmt.Fprint(w, "data: hi\n\n")
		case "/ndjson":
			w.Header().Set("Content-Type", "application/x-ndjson")
			w.WriteHeader(http.StatusOK)
			_, _ = fmt.Fprintln(w, `{"ok":true}`)
		}
	}))
	defer server.Close()

	tests := []struct {
		name string
		open func(ctx *EffContext) (eval.Value, error)
	}{
		{
			name: "sseConnect",
			open: func(ctx *EffContext) (eval.Value, error) {
				return StreamSSEConnect(ctx, []eval.Value{
					&eval.StringValue{Value: server.URL + "/sse"},
					emptyConfig(),
				})
			},
		},
		{
			name: "ssePost",
			open: func(ctx *EffContext) (eval.Value, error) {
				return StreamSSEPost(ctx, []eval.Value{
					&eval.StringValue{Value: server.URL + "/sse"},
					&eval.StringValue{Value: `{}`},
					emptyConfig(),
				})
			},
		},
		{
			name: "ndjsonPost",
			open: func(ctx *EffContext) (eval.Value, error) {
				return StreamNDJSONPost(ctx, []eval.Value{
					&eval.StringValue{Value: server.URL + "/ndjson"},
					&eval.StringValue{Value: `{}`},
					emptyConfig(),
				})
			},
		},
		{
			name: "httpStreamPost",
			open: func(ctx *EffContext) (eval.Value, error) {
				return StreamHTTPStreamPost(ctx, []eval.Value{
					&eval.StringValue{Value: server.URL + "/sse"},
					&eval.StringValue{Value: `{}`},
					emptyConfig(),
				})
			},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			ctx := newNDJSONTestContext(t)
			res, err := tc.open(ctx)
			if err != nil {
				t.Fatalf("open returned Go error: %v", err)
			}
			okTag, ok := res.(*eval.TaggedValue)
			if !ok || okTag.CtorName != "Ok" {
				t.Fatalf("expected Ok(conn), got %v", res)
			}
			connVal := okTag.Fields[0]
			defer func() { _, _ = StreamClose(ctx, []eval.Value{connVal}) }()

			headRes, err := StreamSSEResponse(ctx, []eval.Value{connVal})
			if err != nil {
				t.Fatalf("StreamSSEResponse returned Go error: %v", err)
			}
			headRec := unwrapOkRecord(t, headRes)
			if status := headRec.Fields["status"].(*eval.IntValue).Value; status != 200 {
				t.Errorf("expected status 200, got %d", status)
			}
			sess := extractHeaderValues(t, headRec, "Mcp-Session-Id")
			if len(sess) != 1 || sess[0] != "sess-abc-123" {
				t.Errorf("expected Mcp-Session-Id=[sess-abc-123], got %v", sess)
			}
			cookies := extractHeaderValues(t, headRec, "Set-Cookie")
			if len(cookies) != 2 || cookies[0] != "a=1" || cookies[1] != "b=2" {
				t.Errorf("expected multi-valued Set-Cookie [a=1 b=2], got %v", cookies)
			}
		})
	}
}

func TestStreamSSEResponse_WebSocketAndReleasedHandles(t *testing.T) {
	ctx := newNDJSONTestContext(t)

	t.Run("unknown handle returns ProtocolError", func(t *testing.T) {
		res, err := StreamSSEResponse(ctx, []eval.Value{makeStreamConn(9999)})
		if err != nil {
			t.Fatalf("unexpected Go error: %v", err)
		}
		ctor, _ := unwrapSSERespErr(t, res)
		if ctor != "ProtocolError" {
			t.Fatalf("expected ProtocolError, got %s", ctor)
		}
	})

	t.Run("WebSocket connection returns ProtocolError", func(t *testing.T) {
		wsConn := &StreamConnection{
			protocol:    "WebSocket",
			status:      StreamStatusOpen,
			eventBuffer: make(chan streamEvent, 8),
			done:        make(chan struct{}),
		}
		id, err := ctx.Stream.AcquireConnection(wsConn)
		if err != nil {
			t.Fatalf("AcquireConnection: %v", err)
		}
		defer ctx.Stream.ReleaseConnection(id)

		res, err := StreamSSEResponse(ctx, []eval.Value{makeStreamConn(id)})
		if err != nil {
			t.Fatalf("unexpected Go error: %v", err)
		}
		ctor, _ := unwrapSSERespErr(t, res)
		if ctor != "ProtocolError" {
			t.Fatalf("expected ProtocolError for WebSocket conn, got %s", ctor)
		}
	})

	t.Run("released handle after disconnect returns ProtocolError", func(t *testing.T) {
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "text/event-stream")
			w.WriteHeader(http.StatusOK)
			_, _ = fmt.Fprint(w, "data: x\n\n")
		}))
		defer server.Close()

		openRes, err := StreamSSEPost(ctx, []eval.Value{
			&eval.StringValue{Value: server.URL},
			&eval.StringValue{Value: `{}`},
			emptyConfig(),
		})
		if err != nil {
			t.Fatalf("StreamSSEPost: %v", err)
		}
		connVal := openRes.(*eval.TaggedValue).Fields[0]
		if _, err := StreamClose(ctx, []eval.Value{connVal}); err != nil {
			t.Fatalf("StreamClose: %v", err)
		}

		res, err := StreamSSEResponse(ctx, []eval.Value{connVal})
		if err != nil {
			t.Fatalf("unexpected Go error: %v", err)
		}
		ctor, _ := unwrapSSERespErr(t, res)
		if ctor != "ProtocolError" {
			t.Fatalf("expected ProtocolError after close, got %s", ctor)
		}
	})
}

func TestStreamSSEResponse_NoBudgetCharged(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		w.WriteHeader(http.StatusOK)
		_, _ = fmt.Fprint(w, "data: ok\n\n")
	}))
	defer server.Close()

	ctx := newNDJSONTestContext(t)
	one := 1
	ctx.SetBudget(NewBudgetContext(map[string]*int{"Stream": &one}))

	// Uses the single Stream budget unit.
	openRes, err := StreamSSEPost(ctx, []eval.Value{
		&eval.StringValue{Value: server.URL},
		&eval.StringValue{Value: `{}`},
		emptyConfig(),
	})
	if err != nil {
		t.Fatalf("StreamSSEPost: %v", err)
	}
	connVal := openRes.(*eval.TaggedValue).Fields[0]
	defer func() { _, _ = StreamClose(ctx, []eval.Value{connVal}) }()

	// sseResponse must charge no budget unit even with 0 remaining.
	for i := 0; i < 3; i++ {
		res, err := StreamSSEResponse(ctx, []eval.Value{connVal})
		if err != nil {
			t.Fatalf("call %d: unexpected Go error: %v", i, err)
		}
		rec := unwrapOkRecord(t, res)
		if status := rec.Fields["status"].(*eval.IntValue).Value; status != 200 {
			t.Fatalf("call %d: expected status 200, got %d", i, status)
		}
	}
}

func TestStreamHTTPStreamPost_200SSEAndDefaultAccept(t *testing.T) {
	var gotAccept string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotAccept = r.Header.Get("Accept")
		w.Header().Set("Content-Type", "text/event-stream; charset=utf-8")
		w.Header().Set("Mcp-Session-Id", "mcp-sess-42")
		w.WriteHeader(http.StatusOK)
		flusher := w.(http.Flusher)
		_, _ = fmt.Fprint(w, "event: progress\ndata: {\"pct\":50}\n\n")
		flusher.Flush()
		_, _ = fmt.Fprint(w, "data: {\"done\":true}\n\n")
		flusher.Flush()
	}))
	defer server.Close()

	ctx := newNDJSONTestContext(t)
	type sseItem struct {
		evType string
		data   string
	}
	var events []string
	var items []sseItem

	ctx.FnCaller = func(fn eval.Value, arg eval.Value) (eval.Value, error) {
		tagged := arg.(*eval.TaggedValue)
		events = append(events, tagged.CtorName)
		if tagged.CtorName == "SSEData" {
			items = append(items, sseItem{
				evType: tagged.Fields[0].(*eval.StringValue).Value,
				data:   tagged.Fields[1].(*eval.StringValue).Value,
			})
			if len(items) >= 2 {
				return &eval.BoolValue{Value: false}, nil
			}
		}
		return &eval.BoolValue{Value: true}, nil
	}

	res, err := StreamHTTPStreamPost(ctx, []eval.Value{
		&eval.StringValue{Value: server.URL},
		&eval.StringValue{Value: `{"jsonrpc":"2.0","method":"initialize"}`},
		emptyConfig(),
	})
	if err != nil {
		t.Fatalf("StreamHTTPStreamPost: %v", err)
	}
	connVal := res.(*eval.TaggedValue).Fields[0]
	defer func() { _, _ = StreamClose(ctx, []eval.Value{connVal}) }()

	if gotAccept != "text/event-stream, application/json" {
		t.Errorf("expected default Accept 'text/event-stream, application/json', got %q", gotAccept)
	}

	headRes, err := StreamSSEResponse(ctx, []eval.Value{connVal})
	if err != nil {
		t.Fatalf("StreamSSEResponse: %v", err)
	}
	headRec := unwrapOkRecord(t, headRes)
	if status := headRec.Fields["status"].(*eval.IntValue).Value; status != 200 {
		t.Errorf("expected status 200, got %d", status)
	}
	if sess := extractHeaderValues(t, headRec, "Mcp-Session-Id"); len(sess) != 1 || sess[0] != "mcp-sess-42" {
		t.Errorf("expected Mcp-Session-Id mcp-sess-42, got %v", sess)
	}

	if _, err := StreamOnEvent(ctx, []eval.Value{connVal, &eval.UnitValue{}}); err != nil {
		t.Fatalf("StreamOnEvent: %v", err)
	}
	if _, err := StreamRunEventLoop(ctx, []eval.Value{connVal}); err != nil {
		t.Fatalf("StreamRunEventLoop: %v", err)
	}

	if len(events) == 0 || events[0] != "Opened" {
		t.Fatalf("expected Opened first, got %v", events)
	}
	if len(items) != 2 {
		t.Fatalf("expected 2 SSEData events, got %v", items)
	}
	if items[0].evType != "progress" || items[0].data != `{"pct":50}` {
		t.Errorf("unexpected first event: %+v", items[0])
	}
	if items[1].evType != "message" || items[1].data != `{"done":true}` {
		t.Errorf("unexpected second event: %+v", items[1])
	}
}

func TestStreamHTTPStreamPost_401JSONStructured(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("WWW-Authenticate", `Bearer realm="mcp"`)
		w.WriteHeader(http.StatusUnauthorized)
		_, _ = fmt.Fprintln(w, `{"error":"invalid_token"}`)
	}))
	defer server.Close()

	ctx := newNDJSONTestContext(t)
	ctx.Stream.IdleTimeout = 2 * time.Second

	var receivedData []string
	ctx.FnCaller = func(fn eval.Value, arg eval.Value) (eval.Value, error) {
		tagged := arg.(*eval.TaggedValue)
		if tagged.CtorName == "SSEData" {
			receivedData = append(receivedData, tagged.Fields[1].(*eval.StringValue).Value)
			return &eval.BoolValue{Value: false}, nil
		}
		if tagged.CtorName == "Closed" {
			return &eval.BoolValue{Value: false}, nil
		}
		return &eval.BoolValue{Value: true}, nil
	}

	res, err := StreamHTTPStreamPost(ctx, []eval.Value{
		&eval.StringValue{Value: server.URL},
		&eval.StringValue{Value: `{"jsonrpc":"2.0","method":"tools/list"}`},
		emptyConfig(),
	})
	if err != nil {
		t.Fatalf("StreamHTTPStreamPost: %v", err)
	}
	okTag, ok := res.(*eval.TaggedValue)
	if !ok || okTag.CtorName != "Ok" {
		t.Fatalf("expected Ok(conn) for 401 JSON response, got %v", res)
	}
	connVal := okTag.Fields[0]
	defer func() { _, _ = StreamClose(ctx, []eval.Value{connVal}) }()

	headRes, err := StreamSSEResponse(ctx, []eval.Value{connVal})
	if err != nil {
		t.Fatalf("StreamSSEResponse: %v", err)
	}
	headRec := unwrapOkRecord(t, headRes)
	if status := headRec.Fields["status"].(*eval.IntValue).Value; status != 401 {
		t.Errorf("expected status 401, got %d", status)
	}
	if auth := extractHeaderValues(t, headRec, "WWW-Authenticate"); len(auth) != 1 || auth[0] != `Bearer realm="mcp"` {
		t.Errorf("expected WWW-Authenticate header, got %v", auth)
	}

	if _, err := StreamOnEvent(ctx, []eval.Value{connVal, &eval.UnitValue{}}); err != nil {
		t.Fatalf("StreamOnEvent: %v", err)
	}
	if _, err := StreamRunEventLoop(ctx, []eval.Value{connVal}); err != nil {
		t.Fatalf("StreamRunEventLoop: %v", err)
	}

	if len(receivedData) != 1 || receivedData[0] != `{"error":"invalid_token"}` {
		t.Errorf("expected single JSON line in SSEData, got %v", receivedData)
	}
}

func TestStreamHTTPStreamPost_CustomAcceptOverride(t *testing.T) {
	var gotAccept string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotAccept = r.Header.Get("Accept")
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		_, _ = fmt.Fprintln(w, `{"ok":true}`)
	}))
	defer server.Close()

	ctx := newNDJSONTestContext(t)
	cfg := &eval.RecordValue{
		Fields: map[string]eval.Value{
			"headers": &eval.ListValue{
				Elements: []eval.Value{
					&eval.RecordValue{
						Fields: map[string]eval.Value{
							"name":  &eval.StringValue{Value: "Accept"},
							"value": &eval.StringValue{Value: "application/json"},
						},
					},
				},
			},
		},
	}

	res, err := StreamHTTPStreamPost(ctx, []eval.Value{
		&eval.StringValue{Value: server.URL},
		&eval.StringValue{Value: `{}`},
		cfg,
	})
	if err != nil {
		t.Fatalf("StreamHTTPStreamPost: %v", err)
	}
	connVal := res.(*eval.TaggedValue).Fields[0]
	defer func() { _, _ = StreamClose(ctx, []eval.Value{connVal}) }()

	if gotAccept != "application/json" {
		t.Errorf("expected overridden Accept 'application/json', got %q", gotAccept)
	}
}
