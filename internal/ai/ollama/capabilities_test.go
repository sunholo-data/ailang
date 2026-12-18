package ollama

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"

	"github.com/sunholo-data/ailang/internal/ai"
)

func TestSupportsVision_CapabilitiesMatrix(t *testing.T) {
	tagsJSON := `{
		"models": [
			{"name":"gemma4:e4b","model":"gemma4:e4b","digest":"sha256:aaa","capabilities":["completion","vision","audio","tools","thinking"]},
			{"name":"qwen3:8b","model":"qwen3:8b","digest":"sha256:bbb","capabilities":["completion","tools","thinking"]},
			{"name":"embeddinggemma-2:latest","model":"embeddinggemma-2:latest","digest":"sha256:ccc","capabilities":["embedding","vision","audio"]},
			{"name":"legacy:7b","model":"legacy:7b","digest":"sha256:ddd"},
			{"name":"llava:latest","model":"llava:latest","digest":"sha256:eee","capabilities":["completion","vision"]}
		]
	}`

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/tags" || r.Method != http.MethodGet {
			http.Error(w, "unexpected path", http.StatusNotFound)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(tagsJSON))
	}))
	defer srv.Close()

	c, err := NewClient(WithFrozenEndpoint(srv.URL))
	if err != nil {
		t.Fatalf("NewClient: %v", err)
	}

	cases := []struct {
		name  string
		model string
		want  bool
	}{
		{name: "vision and completion tag", model: "gemma4:e4b", want: true},
		{name: "slash-prefixed vision tag", model: "ollama/gemma4:e4b", want: true},
		{name: "colon-prefixed vision tag", model: "ollama:gemma4:e4b", want: true},
		{name: "uppercase-prefixed vision tag", model: "OLLAMA/gemma4:e4b", want: true},
		{name: "default latest tag resolution", model: "ollama/llava", want: true},
		{name: "text-only tag", model: "ollama/qwen3:8b", want: false},
		{name: "embedding plus vision without completion", model: "ollama/embeddinggemma-2:latest", want: false},
		{name: "missing capabilities field", model: "ollama/legacy:7b", want: false},
		{name: "unknown model tag", model: "ollama/does-not-exist:1b", want: false},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, err := c.supportsVision(context.Background(), tc.model)
			if err != nil {
				t.Fatalf("supportsVision(%q) unexpected error: %v", tc.model, err)
			}
			if got != tc.want {
				t.Errorf("supportsVision(%q) = %v, want %v", tc.model, got, tc.want)
			}
		})
	}
}

func TestSupportsVision_ObservesChangedTagCapabilities(t *testing.T) {
	var calls atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if calls.Add(1) == 1 {
			_, _ = w.Write([]byte(`{"models":[{"name":"custom:latest","model":"custom:latest","digest":"sha256:v1","capabilities":["completion","tools"]}]}`))
			return
		}
		_, _ = w.Write([]byte(`{"models":[{"name":"custom:latest","model":"custom:latest","digest":"sha256:v2","capabilities":["completion","vision","tools"]}]}`))
	}))
	defer srv.Close()

	c, err := NewClient(WithFrozenEndpoint(srv.URL))
	if err != nil {
		t.Fatalf("NewClient: %v", err)
	}

	first, err := c.supportsVision(context.Background(), "ollama/custom:latest")
	if err != nil {
		t.Fatalf("first probe error: %v", err)
	}
	if first {
		t.Fatal("first probe = true, want false before tag re-pull")
	}

	second, err := c.supportsVision(context.Background(), "ollama/custom:latest")
	if err != nil {
		t.Fatalf("second probe error: %v", err)
	}
	if !second {
		t.Fatal("second probe = false, want true after tag re-pull adds vision")
	}
}

func TestSupportsVision_ListErrorsReturnTypedInternalAIError(t *testing.T) {
	cases := []struct {
		name    string
		status  int
		body    string
		refused bool
	}{
		{name: "HTTP 500", status: http.StatusInternalServerError, body: `{"error":"boom"}`},
		{name: "malformed JSON", status: http.StatusOK, body: `not valid json`},
		{name: "connection refused", refused: true},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.WriteHeader(tc.status)
				_, _ = w.Write([]byte(tc.body))
			}))
			if tc.refused {
				srv.Close()
			} else {
				defer srv.Close()
			}

			c, err := NewClient(WithFrozenEndpoint(srv.URL))
			if err != nil {
				t.Fatalf("NewClient: %v", err)
			}

			ok, err := c.supportsVision(context.Background(), "ollama/gemma4:e4b")
			if ok {
				t.Errorf("supportsVision returned true on error case %q", tc.name)
			}
			if err == nil {
				t.Fatalf("expected error for %q, got nil", tc.name)
			}
			var aiErr *ai.AIError
			if !errors.As(err, &aiErr) {
				t.Fatalf("expected *ai.AIError, got %T: %v", err, err)
			}
			if aiErr.Code != ai.CodeInternal {
				t.Errorf("Code = %q, want %q", aiErr.Code, ai.CodeInternal)
			}
			if aiErr.Retryable {
				t.Errorf("Retryable = true, want false")
			}
		})
	}
}
