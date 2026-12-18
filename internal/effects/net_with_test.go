package effects

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/sunholo-data/ailang/internal/eval"
)

func timeoutOpts(ms int) eval.Value {
	return &eval.RecordValue{
		Fields: map[string]eval.Value{
			"timeoutMs": &eval.IntValue{Value: ms},
		},
	}
}

func unwrapErrNetError(t *testing.T, v eval.Value) (ctor string, msg string) {
	t.Helper()
	tagged, ok := v.(*eval.TaggedValue)
	if !ok {
		t.Fatalf("expected TaggedValue, got %T", v)
	}
	if tagged.CtorName != "Err" {
		t.Fatalf("expected Err, got %s(%v)", tagged.CtorName, tagged.Fields)
	}
	if len(tagged.Fields) < 1 {
		t.Fatalf("Err has no fields")
	}
	errVal, ok := tagged.Fields[0].(*eval.TaggedValue)
	if !ok {
		t.Fatalf("expected TaggedValue inside Err, got %T", tagged.Fields[0])
	}
	if len(errVal.Fields) > 0 {
		if sv, ok := errVal.Fields[0].(*eval.StringValue); ok {
			return errVal.CtorName, sv.Value
		}
	}
	return errVal.CtorName, ""
}

func TestNetHTTPRequestWith_PerRequestTimeoutHonored(t *testing.T) {
	unblock := make(chan struct{})
	defer close(unblock)

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		select {
		case <-time.After(350 * time.Millisecond):
		case <-unblock:
			return
		}
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("slow"))
	}))
	defer server.Close()

	ctx := netBytesTestCtx(t)
	ctx.Net.Timeout = 10 * time.Second

	start := time.Now()
	result, err := NetHTTPRequestWith(ctx, []eval.Value{
		&eval.StringValue{Value: "GET"},
		&eval.StringValue{Value: server.URL},
		&eval.ListValue{Elements: []eval.Value{}},
		&eval.StringValue{Value: ""},
		timeoutOpts(80),
	})
	elapsed := time.Since(start)

	if err != nil {
		t.Fatalf("unexpected Go error: %v", err)
	}
	ctor, msg := unwrapErrNetError(t, result)
	if ctor != "Transport" {
		t.Fatalf("expected Transport error, got %s(%q)", ctor, msg)
	}
	if elapsed >= 300*time.Millisecond {
		t.Errorf("expected fast per-request timeout (<300ms), took %v", elapsed)
	}
}

func TestNetHTTPRequestWith_ClampsToProcessCeiling(t *testing.T) {
	unblock := make(chan struct{})
	defer close(unblock)

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		select {
		case <-time.After(350 * time.Millisecond):
		case <-unblock:
			return
		}
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("slow"))
	}))
	defer server.Close()

	ctx := netBytesTestCtx(t)
	ctx.Net.Timeout = 120 * time.Millisecond // process ceiling

	start := time.Now()
	result, err := NetHTTPRequestWith(ctx, []eval.Value{
		&eval.StringValue{Value: "GET"},
		&eval.StringValue{Value: server.URL},
		&eval.ListValue{Elements: []eval.Value{}},
		&eval.StringValue{Value: ""},
		timeoutOpts(10000), // requests 10s, must clamp to 120ms ceiling
	})
	elapsed := time.Since(start)

	if err != nil {
		t.Fatalf("unexpected Go error: %v", err)
	}
	ctor, msg := unwrapErrNetError(t, result)
	if ctor != "Transport" {
		t.Fatalf("expected Transport error after clamp, got %s(%q)", ctor, msg)
	}
	if elapsed >= 320*time.Millisecond {
		t.Errorf("expected clamped ceiling timeout (<320ms), took %v", elapsed)
	}
}

func TestNetHTTPRequestWith_SucceedsWithinTimeout(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Test", "ok")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("hello"))
	}))
	defer server.Close()

	ctx := netBytesTestCtx(t)
	ctx.Net.Timeout = 10 * time.Second

	result, err := NetHTTPRequestWith(ctx, []eval.Value{
		&eval.StringValue{Value: "GET"},
		&eval.StringValue{Value: server.URL},
		&eval.ListValue{Elements: []eval.Value{}},
		&eval.StringValue{Value: ""},
		timeoutOpts(2000),
	})
	if err != nil {
		t.Fatalf("unexpected Go error: %v", err)
	}
	resp := unwrapOkRecord(t, result)
	if status := resp.Fields["status"].(*eval.IntValue).Value; status != 200 {
		t.Errorf("expected status 200, got %d", status)
	}
	if body := resp.Fields["body"].(*eval.StringValue).Value; body != "hello" {
		t.Errorf("expected body 'hello', got %q", body)
	}
}

func TestNetHTTPRequestWith_NonPositiveTimeoutRejected(t *testing.T) {
	for _, ms := range []int{0, -1, -500} {
		ctx := netBytesTestCtx(t)
		result, err := NetHTTPRequestWith(ctx, []eval.Value{
			&eval.StringValue{Value: "GET"},
			&eval.StringValue{Value: "http://127.0.0.1:1/unused"},
			&eval.ListValue{Elements: []eval.Value{}},
			&eval.StringValue{Value: ""},
			timeoutOpts(ms),
		})
		if err != nil {
			t.Fatalf("ms=%d: unexpected Go error: %v", ms, err)
		}
		ctor, msg := unwrapErrNetError(t, result)
		if ctor != "Transport" {
			t.Fatalf("ms=%d: expected Transport, got %s(%q)", ms, ctor, msg)
		}
		if !strings.Contains(msg, "timeoutMs must be a positive number of milliseconds") {
			t.Errorf("ms=%d: unexpected message: %q", ms, msg)
		}
	}
}

func TestNetHTTPRequestWith_SecurityParity(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("0123456789abcdef"))
	}))
	defer server.Close()

	t.Run("DisallowedHost", func(t *testing.T) {
		ctx := netBytesTestCtx(t)
		ctx.Net.AllowedDomains = []string{"allowed.example.com"}

		result, err := NetHTTPRequestWith(ctx, []eval.Value{
			&eval.StringValue{Value: "GET"},
			&eval.StringValue{Value: "https://blocked.example.com/path"},
			&eval.ListValue{Elements: []eval.Value{}},
			&eval.StringValue{Value: ""},
			timeoutOpts(1000),
		})
		if err != nil {
			t.Fatalf("unexpected Go error: %v", err)
		}
		ctor, msg := unwrapErrNetError(t, result)
		if ctor != "DisallowedHost" {
			t.Fatalf("expected DisallowedHost, got %s(%q)", ctor, msg)
		}
	})

	t.Run("InvalidHeader", func(t *testing.T) {
		ctx := netBytesTestCtx(t)
		badHeaders := &eval.ListValue{
			Elements: []eval.Value{
				&eval.RecordValue{
					Fields: map[string]eval.Value{
						"name":  &eval.StringValue{Value: "Host"},
						"value": &eval.StringValue{Value: "evil.example.com"},
					},
				},
			},
		}
		result, err := NetHTTPRequestWith(ctx, []eval.Value{
			&eval.StringValue{Value: "GET"},
			&eval.StringValue{Value: server.URL},
			badHeaders,
			&eval.StringValue{Value: ""},
			timeoutOpts(1000),
		})
		if err != nil {
			t.Fatalf("unexpected Go error: %v", err)
		}
		ctor, msg := unwrapErrNetError(t, result)
		if ctor != "InvalidHeader" {
			t.Fatalf("expected InvalidHeader, got %s(%q)", ctor, msg)
		}
	})

	t.Run("BodyTooLarge", func(t *testing.T) {
		ctx := netBytesTestCtx(t)
		ctx.Net.MaxBytes = 4
		result, err := NetHTTPRequestWith(ctx, []eval.Value{
			&eval.StringValue{Value: "GET"},
			&eval.StringValue{Value: server.URL},
			&eval.ListValue{Elements: []eval.Value{}},
			&eval.StringValue{Value: ""},
			timeoutOpts(1000),
		})
		if err != nil {
			t.Fatalf("unexpected Go error: %v", err)
		}
		ctor, msg := unwrapErrNetError(t, result)
		if ctor != "BodyTooLarge" {
			t.Fatalf("expected BodyTooLarge, got %s(%q)", ctor, msg)
		}
	})
}

func TestNetHTTPRequestBytesWith_TimeoutClampAndRoundTrip(t *testing.T) {
	t.Run("per-request timeout honored", func(t *testing.T) {
		unblock := make(chan struct{})
		defer close(unblock)

		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			select {
			case <-time.After(350 * time.Millisecond):
			case <-unblock:
				return
			}
			w.WriteHeader(http.StatusOK)
		}))
		defer server.Close()

		ctx := netBytesTestCtx(t)
		ctx.Net.Timeout = 10 * time.Second

		start := time.Now()
		result, err := NetHTTPRequestBytesWith(ctx, []eval.Value{
			&eval.StringValue{Value: "PUT"},
			&eval.StringValue{Value: server.URL},
			&eval.ListValue{Elements: []eval.Value{}},
			bytesArg([]byte{1, 2, 3, 4}),
			timeoutOpts(80),
		})
		elapsed := time.Since(start)
		if err != nil {
			t.Fatalf("unexpected Go error: %v", err)
		}
		ctor, msg := unwrapErrNetError(t, result)
		if ctor != "Transport" {
			t.Fatalf("expected Transport, got %s(%q)", ctor, msg)
		}
		if elapsed >= 300*time.Millisecond {
			t.Errorf("expected fast timeout (<300ms), took %v", elapsed)
		}
	})

	t.Run("clamped to process ceiling", func(t *testing.T) {
		unblock := make(chan struct{})
		defer close(unblock)

		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			select {
			case <-time.After(350 * time.Millisecond):
			case <-unblock:
				return
			}
			w.WriteHeader(http.StatusOK)
		}))
		defer server.Close()

		ctx := netBytesTestCtx(t)
		ctx.Net.Timeout = 120 * time.Millisecond

		result, err := NetHTTPRequestBytesWith(ctx, []eval.Value{
			&eval.StringValue{Value: "PUT"},
			&eval.StringValue{Value: server.URL},
			&eval.ListValue{Elements: []eval.Value{}},
			bytesArg([]byte{9, 8, 7}),
			timeoutOpts(10000),
		})
		if err != nil {
			t.Fatalf("unexpected Go error: %v", err)
		}
		ctor, msg := unwrapErrNetError(t, result)
		if ctor != "Transport" {
			t.Fatalf("expected Transport, got %s(%q)", ctor, msg)
		}
	})

	t.Run("non-positive timeoutMs rejected", func(t *testing.T) {
		ctx := netBytesTestCtx(t)
		result, err := NetHTTPRequestBytesWith(ctx, []eval.Value{
			&eval.StringValue{Value: "PUT"},
			&eval.StringValue{Value: "http://127.0.0.1:1/unused"},
			&eval.ListValue{Elements: []eval.Value{}},
			bytesArg([]byte{1}),
			timeoutOpts(0),
		})
		if err != nil {
			t.Fatalf("unexpected Go error: %v", err)
		}
		ctor, msg := unwrapErrNetError(t, result)
		if ctor != "Transport" || !strings.Contains(msg, "httpRequestBytesWith") {
			t.Fatalf("expected Transport mentioning httpRequestBytesWith, got %s(%q)", ctor, msg)
		}
	})

	t.Run("default octet-stream and explicit Content-Length", func(t *testing.T) {
		var gotCT string
		var gotCL int64
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			gotCT = r.Header.Get("Content-Type")
			gotCL = r.ContentLength
			w.WriteHeader(http.StatusCreated)
			_, _ = w.Write([]byte("stored"))
		}))
		defer server.Close()

		ctx := netBytesTestCtx(t)
		result, err := NetHTTPRequestBytesWith(ctx, []eval.Value{
			&eval.StringValue{Value: "PUT"},
			&eval.StringValue{Value: server.URL},
			&eval.ListValue{Elements: []eval.Value{}},
			bytesArg([]byte{10, 20, 30, 40, 50}),
			timeoutOpts(2000),
		})
		if err != nil {
			t.Fatalf("unexpected Go error: %v", err)
		}
		resp := unwrapOkRecord(t, result)
		if status := resp.Fields["status"].(*eval.IntValue).Value; status != 201 {
			t.Errorf("expected status 201, got %d", status)
		}
		if gotCT != "application/octet-stream" {
			t.Errorf("expected Content-Type application/octet-stream, got %q", gotCT)
		}
		if gotCL != 5 {
			t.Errorf("expected Content-Length 5, got %d", gotCL)
		}
	})

	t.Run("security parity DisallowedHost", func(t *testing.T) {
		ctx := netBytesTestCtx(t)
		ctx.Net.AllowedDomains = []string{"allowed.example.com"}

		result, err := NetHTTPRequestBytesWith(ctx, []eval.Value{
			&eval.StringValue{Value: "PUT"},
			&eval.StringValue{Value: "https://blocked.example.com/upload"},
			&eval.ListValue{Elements: []eval.Value{}},
			bytesArg([]byte{1, 2}),
			timeoutOpts(1000),
		})
		if err != nil {
			t.Fatalf("unexpected Go error: %v", err)
		}
		ctor, msg := unwrapErrNetError(t, result)
		if ctor != "DisallowedHost" {
			t.Fatalf("expected DisallowedHost, got %s(%q)", ctor, msg)
		}
	})
}
