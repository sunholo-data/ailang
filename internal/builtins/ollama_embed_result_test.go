package builtins

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/sunholo-data/ailang/internal/ai"
	"github.com/sunholo-data/ailang/internal/config"
	"github.com/sunholo-data/ailang/internal/eval"
)

func TestOllamaEmbedResult_Variants(t *testing.T) {
	// Empty media inputs return Err(SchemaValidation) without touching network.
	res, err := ollamaEmbedMediaResultImpl(nil, []eval.Value{
		&eval.StringValue{Value: "m"},
		&eval.StringValue{Value: ""},
		&eval.BytesValue{Value: nil},
		&eval.BytesValue{Value: nil},
	})
	if err != nil {
		t.Fatalf("empty media returned Go error: %v", err)
	}
	errRec := res.(*eval.TaggedValue).Fields[0].(*eval.RecordValue)
	if errRec.Fields["code"].(*eval.StringValue).Value != ai.CodeSchemaValidation || errRec.Fields["retryable"].(*eval.BoolValue).Value {
		t.Fatalf("empty media errRec = %+v", errRec.Fields)
	}

	// Stopped/unreachable Ollama returns Err(ConnectionFailed, retryable=true).
	t.Setenv(config.EnvRigLease, "")
	t.Setenv(config.EnvOllamaHost, "http://127.0.0.1:1")
	res, err = ollamaEmbedResultImpl(nil, []eval.Value{
		&eval.StringValue{Value: "nomic-embed-text"},
		&eval.StringValue{Value: "hello"},
	})
	if err != nil {
		t.Fatalf("unreachable returned Go error: %v", err)
	}
	errRec = res.(*eval.TaggedValue).Fields[0].(*eval.RecordValue)
	if errRec.Fields["code"].(*eval.StringValue).Value != ai.CodeConnectionFailed || !errRec.Fields["retryable"].(*eval.BoolValue).Value {
		t.Fatalf("unreachable errRec = %+v, want ConnectionFailed/retryable=true", errRec.Fields)
	}

	// Error classifier unit checks (work even when sandbox blocks httptest).
	cases := []struct {
		name      string
		err       error
		wantCode  string
		retryable bool
	}{
		{"empty_embeddings", errString("no embeddings returned"), ai.CodeProtocolError, false},
		{"bad_json", errString("invalid character '<' looking for beginning of value"), ai.CodeProtocolError, false},
		{"missing_model", errString(`model "x" not found, try pulling it first`), ai.CodeModelNotFound, false},
		{"timeout", errString("context deadline exceeded"), ai.CodeTimeout, true},
		{"conn_refused", errString("dial tcp 127.0.0.1:11434: connect: connection refused"), ai.CodeConnectionFailed, true},
	}
	for _, tc := range cases {
		got := classifyOllamaEmbedError(tc.err)
		if got.Code != tc.wantCode || got.Retryable != tc.retryable {
			t.Errorf("%s: got (%s, %v), want (%s, %v)", tc.name, got.Code, got.Retryable, tc.wantCode, tc.retryable)
		}
	}
}

func TestOllamaEmbedResult_HTTPOKAndErrors(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.Header.Get("X-Test-Case") {
		default:
			_, _ = w.Write([]byte(`{"embeddings":[[0.5,1.5]]}`))
		}
	}))
	defer srv.Close()

	t.Setenv(config.EnvRigLease, "")
	t.Setenv(config.EnvOllamaHost, srv.URL)
	res, err := ollamaEmbedResultImpl(nil, []eval.Value{
		&eval.StringValue{Value: "nomic-embed-text"},
		&eval.StringValue{Value: "hello"},
	})
	if err != nil {
		t.Fatalf("unexpected Go error: %v", err)
	}
	tagged := res.(*eval.TaggedValue)
	if tagged.CtorName == "Err" {
		errRec := tagged.Fields[0].(*eval.RecordValue)
		if msg := errRec.Fields["message"].(*eval.StringValue).Value; msg != "" && errRec.Fields["code"].(*eval.StringValue).Value == ai.CodeConnectionFailed {
			t.Skipf("loopback blocked in sandbox: %s", msg)
		}
		t.Fatalf("unexpected Err: %+v", errRec.Fields)
	}
	elems := tagged.Fields[0].(*eval.ListValue).Elements
	if len(elems) != 2 || elems[0].(*eval.FloatValue).Value != 0.5 || elems[1].(*eval.FloatValue).Value != 1.5 {
		t.Fatalf("unexpected floats: %+v", elems)
	}
}
