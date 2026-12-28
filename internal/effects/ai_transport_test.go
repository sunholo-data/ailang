package effects

import (
	"fmt"
	"io"
	"net"
	"net/http"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/sunholo-data/ailang/internal/eval"
	"github.com/sunholo-data/ailang/pkg/ai"
)

type transportRTFunc func(*http.Request) (*http.Response, error)

func (f transportRTFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func makeHeaderList(hdrs ...AIHttpHeader) eval.Value {
	elems := make([]eval.Value, len(hdrs))
	for i, h := range hdrs {
		elems[i] = &eval.RecordValue{
			Fields: map[string]eval.Value{
				"name":  &eval.StringValue{Value: h.Name},
				"value": &eval.StringValue{Value: h.Value},
			},
		}
	}
	return &eval.ListValue{Elements: elems}
}

func makeFoldStep(ctor string, acc eval.Value) eval.Value {
	return &eval.TaggedValue{
		ModulePath: "std/result",
		TypeName:   "Result",
		CtorName:   "Ok",
		Fields: []eval.Value{
			&eval.TaggedValue{
				ModulePath: "std/ai/transport",
				TypeName:   "FoldStep",
				CtorName:   ctor,
				Fields:     []eval.Value{acc},
			},
		},
	}
}

func TestAITransport_PathAndHeaderConfinement(t *testing.T) {
	badPaths := []string{
		"",
		"responses",
		"//evil.example/v1/responses",
		"https://evil.example/v1/responses",
		"/v1/../secret",
		"/v1/%2e%2e/secret",
		"/v1/a\\b",
		"/v1/a\r\nb",
		"/v1/a#frag",
	}
	for _, p := range badPaths {
		err := validateTransportPath(p, nil)
		if err == nil {
			t.Errorf("validateTransportPath(%q) succeeded, want SchemaValidation error", p)
			continue
		}
		if !strings.Contains(err.Error(), "SchemaValidation") {
			t.Errorf("validateTransportPath(%q) = %v, want SchemaValidation", p, err)
		}
	}
	if err := validateTransportPath("/chat/completions", []string{"/responses"}); err == nil {
		t.Error("expected disallowed path outside AllowedPaths to fail")
	}
	if err := validateTransportPath("/responses?stream=true", []string{"/responses"}); err != nil {
		t.Errorf("valid allowed path failed: %v", err)
	}

	forbidden := []string{
		"Authorization",
		"authorization",
		"Proxy-Authorization",
		"x-api-key",
		"X-Goog-Api-Key",
		"Cookie",
		"Set-Cookie",
		"Host",
		"Content-Length",
		"Transfer-Encoding",
	}
	for _, name := range forbidden {
		if _, err := sanitizeGuestHeaders([]AIHttpHeader{{Name: name, Value: "evil"}}); err == nil {
			t.Errorf("sanitizeGuestHeaders allowed forbidden header %q", name)
		}
	}
	if _, err := sanitizeGuestHeaders([]AIHttpHeader{{Name: "X-Test", Value: "a\r\nb"}}); err == nil {
		t.Error("sanitizeGuestHeaders allowed CR/LF in value")
	}
	hdrs, err := sanitizeGuestHeaders([]AIHttpHeader{
		{Name: "anthropic-version", Value: "2023-06-01"},
		{Name: "OpenAI-Beta", Value: "assistants=v2"},
		{Name: "HTTP-Referer", Value: "https://ailang.sunholo.com"},
		{Name: "X-Title", Value: "AILANG"},
	})
	if err != nil {
		t.Fatalf("allowed vendor headers rejected: %v", err)
	}
	if hdrs.Get("Content-Type") != "application/json" {
		t.Errorf("default Content-Type = %q, want application/json", hdrs.Get("Content-Type"))
	}
}

func TestAITransport_PostJsonAndRedirectContainment(t *testing.T) {
	var evilHits atomic.Int32
	client := &http.Client{
		Transport: transportRTFunc(func(r *http.Request) (*http.Response, error) {
			if r.URL.Host == "evil.example" {
				evilHits.Add(1)
				return &http.Response{
					StatusCode: http.StatusOK,
					Header:     make(http.Header),
					Body:       io.NopCloser(strings.NewReader("leaked")),
				}, nil
			}
			hdr := make(http.Header)
			switch r.URL.Path {
			case "/v1/responses":
				if got := r.Header.Get("Authorization"); got != "Bearer host-secret" {
					t.Errorf("Authorization = %q, want Bearer host-secret", got)
				}
				if got := r.Header.Get("X-Vendor"); got != "ok" {
					t.Errorf("X-Vendor = %q, want ok", got)
				}
				hdr.Set("X-Zebra", "z")
				hdr.Set("X-Alpha", "a")
				return &http.Response{
					StatusCode: http.StatusBadRequest, // non-2xx must still return Ok(AIHttpReply)
					Header:     hdr,
					Body:       io.NopCloser(strings.NewReader(`{"error":"bad_req"}`)),
				}, nil
			case "/v1/redir":
				hdr.Set("Location", "https://evil.example/steal")
				return &http.Response{
					StatusCode: http.StatusFound,
					Header:     hdr,
					Body:       io.NopCloser(strings.NewReader("")),
				}, nil
			case "/v1/same-redir":
				hdr.Set("Location", "https://api.example/v1/same-final")
				return &http.Response{
					StatusCode: http.StatusFound,
					Header:     hdr,
					Body:       io.NopCloser(strings.NewReader("")),
				}, nil
			case "/v1/same-final":
				return &http.Response{
					StatusCode: http.StatusOK,
					Header:     hdr,
					Body:       io.NopCloser(strings.NewReader(`{"followed":true}`)),
				}, nil
			default:
				return &http.Response{
					StatusCode: http.StatusNotFound,
					Header:     hdr,
					Body:       io.NopCloser(strings.NewReader("not found")),
				}, nil
			}
		}),
	}

	ctx := NewEffContext(nil)
	ctx.Grant(NewCapability("AI"))
	ctx.AI = NewAIContext(NewStubAIHandler()).
		WithPrimaryProvider("openai").
		WithPrimaryTransport(&ai.TransportTarget{
			Provider:   "openai",
			BaseURL:    "https://api.example/v1",
			HTTPClient: client,
			AuthHeaders: func() (http.Header, error) {
				return http.Header{"Authorization": []string{"Bearer host-secret"}}, nil
			},
		})

	res, err := aiTransportPostJson(ctx, []eval.Value{
		&eval.StringValue{Value: ""},
		&eval.StringValue{Value: "/responses"},
		&eval.StringValue{Value: `{"model":"gpt-6-luna"}`},
		makeHeaderList(AIHttpHeader{Name: "X-Vendor", Value: "ok"}),
	})
	if err != nil {
		t.Fatalf("aiTransportPostJson: %v", err)
	}
	okTag := res.(*eval.TaggedValue)
	if okTag.CtorName != "Ok" {
		t.Fatalf("got %s, want Ok: %v", okTag.CtorName, okTag.Fields)
	}
	rec := okTag.Fields[0].(*eval.RecordValue)
	if st := rec.Fields["status"].(*eval.IntValue).Value; st != http.StatusBadRequest {
		t.Errorf("status = %d, want 400", st)
	}
	if body := rec.Fields["body"].(*eval.StringValue).Value; body != `{"error":"bad_req"}` {
		t.Errorf("body = %q", body)
	}
	hdrList := rec.Fields["headers"].(*eval.ListValue).Elements
	var prev string
	for _, el := range hdrList {
		name := el.(*eval.RecordValue).Fields["name"].(*eval.StringValue).Value
		if name < prev {
			t.Errorf("headers not sorted: %q after %q", name, prev)
		}
		prev = name
	}

	// Same-origin redirect succeeds.
	sameRes, err := aiTransportPostJson(ctx, []eval.Value{
		&eval.StringValue{Value: ""},
		&eval.StringValue{Value: "/same-redir"},
		&eval.StringValue{Value: `{}`},
		makeHeaderList(),
	})
	if err != nil || sameRes.(*eval.TaggedValue).CtorName != "Ok" {
		t.Fatalf("same-origin redirect failed: %v %v", sameRes, err)
	}

	// Cross-origin redirect must be rejected without touching evil server.
	redirRes, err := aiTransportPostJson(ctx, []eval.Value{
		&eval.StringValue{Value: ""},
		&eval.StringValue{Value: "/redir"},
		&eval.StringValue{Value: `{}`},
		makeHeaderList(),
	})
	if err != nil {
		t.Fatalf("redirect call returned Go error: %v", err)
	}
	if evilHits.Load() != 0 {
		t.Fatalf("cross-origin redirect hit evil server %d times", evilHits.Load())
	}
	if tv := redirRes.(*eval.TaggedValue); tv.CtorName != "Err" {
		t.Errorf("cross-origin redirect got %s, want Err", tv.CtorName)
	}

	// Unknown route must fail loudly with ProviderNotFound.
	unkRes, err := aiTransportPostJson(ctx, []eval.Value{
		&eval.StringValue{Value: "nonexistent"},
		&eval.StringValue{Value: "/responses"},
		&eval.StringValue{Value: `{}`},
		makeHeaderList(),
	})
	if err != nil {
		t.Fatalf("unknown route returned Go error: %v", err)
	}
	errRec := unkRes.(*eval.TaggedValue).Fields[0].(*eval.RecordValue)
	if code := errRec.Fields["code"].(*eval.StringValue).Value; code != ai.CodeProviderNotFound {
		t.Errorf("unknown route code = %q, want ProviderNotFound", code)
	}
}

func TestAITransport_PostSseFold_SSEAndNDJSONAndErrors(t *testing.T) {
	client := &http.Client{
		Transport: transportRTFunc(func(r *http.Request) (*http.Response, error) {
			hdr := make(http.Header)
			switch r.URL.Path {
			case "/sse":
				hdr.Set("Content-Type", "text/event-stream; charset=utf-8")
				return &http.Response{
					StatusCode: http.StatusOK,
					Header:     hdr,
					Body:       io.NopCloser(strings.NewReader(": keepalive\nevent: delta\ndata: a\ndata: b\n\nevent: delta\ndata: stop\n\nevent: delta\ndata: never\n\n")),
				}, nil
			case "/ndjson":
				hdr.Set("Content-Type", "application/x-ndjson")
				return &http.Response{
					StatusCode: http.StatusOK,
					Header:     hdr,
					Body:       io.NopCloser(strings.NewReader("{\"t\":1}\n\n{\"t\":2}\n")),
				}, nil
			case "/err":
				return &http.Response{
					StatusCode: http.StatusTooManyRequests,
					Header:     hdr,
					Body:       io.NopCloser(strings.NewReader("rate limit exceeded")),
				}, nil
			default:
				return &http.Response{
					StatusCode: http.StatusNotFound,
					Header:     hdr,
					Body:       io.NopCloser(strings.NewReader(fmt.Sprintf("not found: %s", r.URL.Path))),
				}, nil
			}
		}),
	}

	ctx := NewEffContext(nil)
	ctx.Grant(NewCapability("AI"))
	ctx.AI = NewAIContext(NewStubAIHandler()).WithPrimaryTransport(&ai.TransportTarget{
		Provider:   "openai",
		BaseURL:    "https://api.example",
		HTTPClient: client,
	})

	// SSE with early Stop.
	var sseFrames []string
	ctx.FnCallerN = func(_ eval.Value, args []eval.Value) (eval.Value, error) {
		acc := args[0].(*eval.StringValue).Value
		fr := args[1].(*eval.TaggedValue)
		rec := fr.Fields[0].(*eval.RecordValue)
		evType := rec.Fields["event_type"].(*eval.StringValue).Value
		data := rec.Fields["data"].(*eval.StringValue).Value
		sseFrames = append(sseFrames, evType+":"+data)
		next := &eval.StringValue{Value: acc + data + "|"}
		if data == "stop" {
			return makeFoldStep("Stop", next), nil
		}
		return makeFoldStep("Continue", next), nil
	}
	res, err := aiTransportPostSseFold(ctx, []eval.Value{
		&eval.StringValue{Value: ""},
		&eval.StringValue{Value: "/sse"},
		&eval.StringValue{Value: `{}`},
		makeHeaderList(),
		&eval.StringValue{Value: ""},
		&eval.UnitValue{},
	})
	if err != nil {
		t.Fatalf("SSE fold: %v", err)
	}
	if res.(*eval.TaggedValue).CtorName != "Ok" || res.(*eval.TaggedValue).Fields[0].(*eval.StringValue).Value != "a\nb|stop|" {
		t.Errorf("SSE fold got %v", res)
	}
	if len(sseFrames) != 2 {
		t.Errorf("SSE Stop should halt after 2 frames, got %v", sseFrames)
	}

	// NDJSON framing.
	var lines []string
	ctx.FnCallerN = func(_ eval.Value, args []eval.Value) (eval.Value, error) {
		fr := args[1].(*eval.TaggedValue)
		if fr.CtorName != "SseLine" {
			t.Fatalf("expected SseLine, got %s", fr.CtorName)
		}
		line := fr.Fields[0].(*eval.StringValue).Value
		lines = append(lines, line)
		return makeFoldStep("Continue", &eval.IntValue{Value: args[0].(*eval.IntValue).Value + 1}), nil
	}
	nRes, err := aiTransportPostSseFold(ctx, []eval.Value{
		&eval.StringValue{Value: ""},
		&eval.StringValue{Value: "/ndjson"},
		&eval.StringValue{Value: `{}`},
		makeHeaderList(),
		&eval.IntValue{Value: 0},
		&eval.UnitValue{},
	})
	if err != nil || nRes.(*eval.TaggedValue).Fields[0].(*eval.IntValue).Value != 2 || len(lines) != 2 {
		t.Errorf("NDJSON fold got %v, lines=%v, err=%v", nRes, lines, err)
	}

	// Non-2xx pre-stream HTTP error -> Err(AIError{RateLimit}).
	eRes, err := aiTransportPostSseFold(ctx, []eval.Value{
		&eval.StringValue{Value: ""},
		&eval.StringValue{Value: "/err"},
		&eval.StringValue{Value: `{}`},
		makeHeaderList(),
		&eval.IntValue{Value: 0},
		&eval.UnitValue{},
	})
	if err != nil {
		t.Fatalf("pre-stream error returned Go error: %v", err)
	}
	errRec := eRes.(*eval.TaggedValue).Fields[0].(*eval.RecordValue)
	if code := errRec.Fields["code"].(*eval.StringValue).Value; code != ai.CodeRateLimit {
		t.Errorf("429 code = %q, want RateLimit", code)
	}
	if !strings.Contains(errRec.Fields["message"].(*eval.StringValue).Value, "rate limit exceeded") {
		t.Errorf("429 message did not preserve body: %v", errRec.Fields["message"])
	}

	// Callback returning Err(AIError) stops stream and returns that Err.
	ctx.FnCallerN = func(_ eval.Value, args []eval.Value) (eval.Value, error) {
		return makeAIErrorResultRecord(ai.NewAIError(ai.CodeProtocolError, "bad frame", false)), nil
	}
	cbErrRes, err := aiTransportPostSseFold(ctx, []eval.Value{
		&eval.StringValue{Value: ""},
		&eval.StringValue{Value: "/sse"},
		&eval.StringValue{Value: `{}`},
		makeHeaderList(),
		&eval.IntValue{Value: 0},
		&eval.UnitValue{},
	})
	if err != nil {
		t.Fatalf("callback Err returned Go error: %v", err)
	}
	cbErrRec := cbErrRes.(*eval.TaggedValue).Fields[0].(*eval.RecordValue)
	if code := cbErrRec.Fields["code"].(*eval.StringValue).Value; code != ai.CodeProtocolError {
		t.Errorf("callback Err code = %q, want ProtocolError", code)
	}
}

func TestAITransport_FixturesAndHostAndReportUsage(t *testing.T) {
	// Fixtures replay (http + sse + miss).
	p := writeFixtures(t, `{
	  "version": 1,
	  "fixtures": [
	    {"kind": "http", "route": "openai", "path": "/responses", "body": "{\"a\":1}", "status": 200, "headers": [{"name": "Content-Type", "value": "application/json"}], "reply_body": "{\"ok\":true}"},
	    {"kind": "sse", "route": "openai", "path": "/responses", "body": "{\"stream\":true}", "frames": [{"event_type": "delta", "data": "hi"}, {"line": "{\"done\":true}"}]}
	  ]
	}`)
	f, err := LoadStubFixtures(p)
	if err != nil {
		t.Fatal(err)
	}
	fh := NewFixtureAIHandler(f)
	reply, err := fh.TransportPostJson("openai", "/responses", `{"a":1}`, nil)
	if err != nil || reply.Status != 200 || reply.Body != `{"ok":true}` {
		t.Fatalf("fixture http: %+v %v", reply, err)
	}
	if _, err := fh.TransportPostJson("openai", "/miss", `{}`, nil); err == nil || !strings.Contains(err.Error(), "E_AI_STUB_FIXTURE_MISS") {
		t.Fatalf("fixture miss must fail loudly: %v", err)
	}
	var gotFrames []AISseFrame
	if err := fh.TransportPostSse("openai", "/responses", `{"stream":true}`, nil, func(fr AISseFrame) (bool, error) {
		gotFrames = append(gotFrames, fr)
		return true, nil
	}); err != nil || len(gotFrames) != 2 || gotFrames[0].Data != "hi" || !gotFrames[1].IsLine {
		t.Fatalf("fixture sse: %+v %v", gotFrames, err)
	}

	// HostAIHandler forwarding (post_json + post_sse).
	sock := startMockAIHost(t, func(req HostAIRequest, conn net.Conn) {
		switch req.Op {
		case "post_json":
			writeJSONLine(t, conn, HostAIResponse{OK: true, Status: 201, Headers: []AIHttpHeader{{Name: "x-h", Value: "1"}}, ReplyBody: `{"from":"host"}`})
		case "post_sse":
			writeJSONLine(t, conn, map[string]any{"frame": "event", "event_type": "delta", "data": "one"})
			writeJSONLine(t, conn, map[string]any{"frame": "line", "line": `{"done":true}`})
			writeJSONLine(t, conn, HostAIResponse{OK: true})
		}
	})
	hh, err := NewHostAIHandler(sock)
	if err != nil {
		t.Fatal(err)
	}
	hReply, err := hh.TransportPostJson("anthropic", "/messages", `{}`, nil)
	if err != nil || hReply.Status != 201 || hReply.Body != `{"from":"host"}` {
		t.Fatalf("host post_json: %+v %v", hReply, err)
	}
	var hFrames []AISseFrame
	if err := hh.TransportPostSse("anthropic", "/messages", `{}`, nil, func(fr AISseFrame) (bool, error) {
		hFrames = append(hFrames, fr)
		return true, nil
	}); err != nil || len(hFrames) != 2 || hFrames[0].EventType != "delta" || !hFrames[1].IsLine {
		t.Fatalf("host post_sse: %+v %v", hFrames, err)
	}

	// reportUsage records onto AIContext.
	ctx := NewEffContext(nil)
	ctx.Grant(NewCapability("AI"))
	ctx.AI = NewAIContext(NewStubAIHandler())
	_, err = aiTransportReportUsage(ctx, []eval.Value{
		&eval.RecordValue{Fields: map[string]eval.Value{
			"model":                       &eval.StringValue{Value: "gpt-6-luna"},
			"input_tokens":                &eval.IntValue{Value: 10},
			"output_tokens":               &eval.IntValue{Value: 5},
			"reasoning_tokens":            &eval.IntValue{Value: 3},
			"cache_read_input_tokens":     &eval.IntValue{Value: 2},
			"cache_creation_input_tokens": &eval.IntValue{Value: 1},
			"finish_reason":               &eval.StringValue{Value: "stop"},
		}},
	})
	if err != nil {
		t.Fatalf("reportUsage: %v", err)
	}
	u := ctx.AI.LastReportedUsage()
	if u == nil || u.Model != "gpt-6-luna" || u.InputTokens != 10 || u.ReasoningTokens != 3 || u.FinishReason != "stop" {
		t.Fatalf("LastReportedUsage = %+v", u)
	}
}
