package ollama

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/sunholo-data/ailang/internal/ai"
)

func TestNewClient(t *testing.T) {
	// Save and restore OLLAMA_HOST
	origHost := os.Getenv("OLLAMA_HOST")
	defer os.Setenv("OLLAMA_HOST", origHost)

	tests := []struct {
		name     string
		envHost  string
		opts     []ClientOption
		wantHost string
	}{
		{
			// Must stay 127.0.0.1, never "localhost": on a host where the Ollama.app
			// GUI also serves 11434 over ::1 with no memory caps, "localhost" reaches
			// the uncapped server first. See the comment on defaultEndpoint.
			name:     "default endpoint pins IPv4",
			envHost:  "",
			opts:     nil,
			wantHost: "http://127.0.0.1:11434",
		},
		{
			name:     "env override",
			envHost:  "http://custom:8080",
			opts:     nil,
			wantHost: "http://custom:8080",
		},
		{
			name:     "option override",
			envHost:  "",
			opts:     []ClientOption{WithEndpoint("http://option:9090")},
			wantHost: "http://option:9090",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			os.Setenv("OLLAMA_HOST", tt.envHost)

			client, err := NewClient(tt.opts...)
			if err != nil {
				t.Fatalf("NewClient() error = %v", err)
			}

			if client.endpoint != tt.wantHost {
				t.Errorf("endpoint = %v, want %v", client.endpoint, tt.wantHost)
			}
		})
	}
}

func TestClientName(t *testing.T) {
	client, err := NewClient()
	if err != nil {
		t.Fatalf("NewClient() error = %v", err)
	}

	if got := client.Name(); got != "ollama" {
		t.Errorf("Name() = %v, want ollama", got)
	}
}

func TestGuessProvider(t *testing.T) {
	tests := []struct {
		model string
		want  ai.ProviderType
	}{
		{"ollama:codellama", ai.ProviderOllama},
		{"ollama:llama3.2:3b", ai.ProviderOllama},
		{"OLLAMA:qwen2.5-coder", ai.ProviderOllama},
		{"gpt-5", ai.ProviderOpenAI},
		{"claude-sonnet-4-5", ai.ProviderAnthropic},
		{"gemini-2-5-flash", ai.ProviderGoogle},
	}

	for _, tt := range tests {
		t.Run(tt.model, func(t *testing.T) {
			got := ai.GuessProvider(tt.model)
			if got != tt.want {
				t.Errorf("GuessProvider(%q) = %v, want %v", tt.model, got, tt.want)
			}
		})
	}
}

// TestCheckConnection is an integration test that requires Ollama running.
// Skip if Ollama is not available.
func TestCheckConnection(t *testing.T) {
	client, err := NewClient()
	if err != nil {
		t.Fatalf("NewClient() error = %v", err)
	}

	// This will fail if Ollama isn't running, which is expected in CI
	err = client.CheckConnection(t.Context())
	if err != nil {
		t.Skipf("Ollama not running (expected in CI): %v", err)
	}
}

// TestGenerate_RejectsRoutingPolicy ensures ollama refuses routing policies
// rather than silently ignoring them. Per CLAUDE.md no-silent-fallbacks.
func TestGenerate_RejectsRoutingPolicy(t *testing.T) {
	client, err := NewClient(WithEndpoint("http://localhost:1"))
	if err != nil {
		t.Fatalf("NewClient: %v", err)
	}
	_, err = client.Generate(context.Background(), &ai.Request{
		Model:      "codellama:7b",
		UserPrompt: "hi",
		Routing: &ai.AIRoutingPolicy{
			Order:         []string{"local"},
			AllowFallback: true,
		},
	})
	if err == nil {
		t.Fatal("expected error rejecting routing policy, got nil")
	}
	if !errors.Is(err, ai.ErrRoutingNotSupported) {
		t.Errorf("error %v is not ai.ErrRoutingNotSupported", err)
	}
}

// TestClient_Generate_WireShape pins the tool-less path to /api/generate with
// the schema passed through as `format`. fb_2dbfd79dbe2d1d3c: a report claimed
// the schema never reached the wire; the capture showed it did, but on
// /api/chat — which on ollama 0.33.1 costs 15-26s per call vs ~0.6s on
// /api/generate for the identical body. This test fails if the endpoint or the
// format passthrough regresses.
func TestClient_Generate_WireShape(t *testing.T) {
	var path, body string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		path = r.URL.Path
		body = string(b)
		w.Header().Set("Content-Type", "application/x-ndjson")
		_, _ = w.Write([]byte(`{"model":"gemma4:e4b","created_at":"2026-08-28T10:00:00Z","response":"{\"category\":\"fyi\"}","done":true,"prompt_eval_count":33,"eval_count":6}` + "\n"))
	}))
	defer srv.Close()
	// NewClient lets OLLAMA_HOST override WithEndpoint, and other tests in this
	// package leave it set process-wide — pin it or the request leaks to the
	// real server on localhost:11434.
	t.Setenv("OLLAMA_HOST", srv.URL)
	c, err := NewClient(WithEndpoint(srv.URL))
	if err != nil {
		t.Fatalf("NewClient: %v", err)
	}
	schema := `{"type":"object","properties":{"category":{"type":"string","enum":["a","b"]}},"required":["category"]}`
	resp, err := c.Generate(context.Background(), &ai.Request{
		Model:          "ollama/gemma4:e4b",
		SystemPrompt:   "be brief",
		UserPrompt:     "classify this",
		ResponseFormat: "json",
		ResponseSchema: schema,
	})
	if err != nil {
		t.Fatalf("Generate: %v", err)
	}
	if resp.Text != `{"category":"fyi"}` {
		t.Errorf("Text = %q, want schema-constrained reply", resp.Text)
	}
	if path != "/api/generate" {
		t.Errorf("endpoint = %q, want /api/generate (chat endpoint schedules 15-26s per call on the rig)", path)
	}
	if !strings.Contains(body, `"format":`+schema) {
		t.Errorf("schema must pass through verbatim as format; body: %s", body)
	}
	if strings.Contains(body, `"messages"`) {
		t.Errorf("Generate must not send a messages array; body: %s", body)
	}
	for _, want := range []string{`"prompt":"classify this"`, `"system":"be brief"`, `"model":"gemma4:e4b"`} {
		if !strings.Contains(body, want) {
			t.Errorf("body missing %s; body: %s", want, body)
		}
	}
	if strings.Contains(body, "ollama/") {
		t.Errorf("routing prefix must be stripped from the model name; body: %s", body)
	}
	if resp.InputTokens != 33 || resp.OutputTokens != 6 {
		t.Errorf("token tally = (%d, %d), want (33, 6)", resp.InputTokens, resp.OutputTokens)
	}
}

// TestClient_Generate_ThinkingOnlyPopulatesReasonTokens verifies that when a
// hybrid thinking model (e.g. Gemma 4) emits all tokens inside resp.Thinking
// without closing <channel|> into resp.Response, ReasonTokens is populated so
// downstream eval_harness.IsReasoningStall classifies the empty reply accurately
// instead of passing 0-byte code to `ailang run` (Round 7 Field Notes 30-31).
func TestClient_Generate_ThinkingOnlyPopulatesReasonTokens(t *testing.T) {
	restore := ai.OverrideReasoningCapabilitiesForTest(map[string]map[string]map[string]bool{
		"ollama": {
			"gemma4-12b": {ai.ReasoningEffortOff: true},
		},
	})
	defer restore()

	var body string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		body = string(b)
		w.Header().Set("Content-Type", "application/x-ndjson")
		_, _ = w.Write([]byte(`{"model":"gemma4-12b","created_at":"2026-12-03T04:00:00Z","response":"","thinking":"module benchmark/solution","done":false}` + "\n"))
		_, _ = w.Write([]byte(`{"model":"gemma4-12b","created_at":"2026-12-03T04:00:01Z","response":"","thinking":"\nexport func main() -> int = 1","done":true,"done_reason":"stop","prompt_eval_count":120,"eval_count":144}` + "\n"))
	}))
	defer srv.Close()
	t.Setenv("OLLAMA_HOST", srv.URL)
	c, err := NewClient(WithEndpoint(srv.URL))
	if err != nil {
		t.Fatalf("NewClient: %v", err)
	}
	resp, err := c.Generate(context.Background(), &ai.Request{
		Model:      "gemma4-12b",
		UserPrompt: "solve task",
		Options:    map[string]any{"reasoning_effort": "off"},
	})
	if err != nil {
		t.Fatalf("Generate: %v", err)
	}
	if !strings.Contains(body, `"think":false`) {
		t.Errorf("expected think:false on wire when reasoning_effort=off; body=%s", body)
	}
	if resp.Text != "" {
		t.Errorf("Text = %q, want empty", resp.Text)
	}
	if resp.OutputTokens != 144 || resp.ReasonTokens != 144 {
		t.Errorf("OutputTokens=%d ReasonTokens=%d, want (144, 144)", resp.OutputTokens, resp.ReasonTokens)
	}
}

func TestClient_Generate_VisionInputSuccess(t *testing.T) {
	var tagsCalls, genCalls atomic.Int32
	var gotBody struct {
		Model  string   `json:"model"`
		Prompt string   `json:"prompt"`
		Images []string `json:"images"`
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/tags":
			tagsCalls.Add(1)
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"models":[{"name":"gemma4:e4b","model":"gemma4:e4b","digest":"sha256:aaa","capabilities":["completion","vision","audio","tools","thinking"]}]}`))
		case "/api/generate":
			genCalls.Add(1)
			b, _ := io.ReadAll(r.Body)
			if err := json.Unmarshal(b, &gotBody); err != nil {
				t.Errorf("unmarshal generate body: %v", err)
			}
			w.Header().Set("Content-Type", "application/x-ndjson")
			_, _ = w.Write([]byte(`{"model":"gemma4:e4b","created_at":"2026-12-03T04:00:00Z","response":"TOTAL $42.00","done":true,"done_reason":"stop","prompt_eval_count":180,"eval_count":9}` + "\n"))
		default:
			http.Error(w, "unexpected path "+r.URL.Path, http.StatusNotFound)
		}
	}))
	defer srv.Close()

	c, err := NewClient(WithFrozenEndpoint(srv.URL))
	if err != nil {
		t.Fatalf("NewClient: %v", err)
	}

	h := c.NewHandler("ollama/gemma4:e4b")
	resp, err := h.CallMediaResult("OCR this receipt", []ai.MediaPart{
		{Kind: ai.MediaKindImage, Source: "UE5HLUJZVEVT", Mime: "image/png"},
		{Kind: ai.MediaKindImage, Source: "data:image/jpeg;base64,SlBFRy1CWVRFUw==", Mime: "image/jpeg"},
	}, "")
	if err != nil {
		t.Fatalf("CallMediaResult: %v", err)
	}
	if tagsCalls.Load() != 1 || genCalls.Load() != 1 {
		t.Fatalf("calls = (tags:%d, gen:%d), want (1, 1)", tagsCalls.Load(), genCalls.Load())
	}
	if gotBody.Model != "gemma4:e4b" {
		t.Errorf("wire model = %q, want gemma4:e4b", gotBody.Model)
	}
	if len(gotBody.Images) != 2 || gotBody.Images[0] != "UE5HLUJZVEVT" || gotBody.Images[1] != "SlBFRy1CWVRFUw==" {
		t.Errorf("wire images = %#v, want [UE5HLUJZVEVT SlBFRy1CWVRFUw==]", gotBody.Images)
	}
	if resp.Text != "TOTAL $42.00" || resp.InputTokens != 180 || resp.OutputTokens != 9 || resp.TotalTokens != 189 {
		t.Errorf("resp = %+v, want text=TOTAL $42.00 tokens=(180,9,189)", resp)
	}
}

func TestClient_Generate_MalformedImageAbortsBeforeGenerate(t *testing.T) {
	var genCalls atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/tags":
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"models":[{"name":"gemma4:e4b","model":"gemma4:e4b","capabilities":["completion","vision"]}]}`))
		case "/api/generate":
			genCalls.Add(1)
			http.Error(w, "generate must not be called", http.StatusInternalServerError)
		}
	}))
	defer srv.Close()

	c, err := NewClient(WithFrozenEndpoint(srv.URL))
	if err != nil {
		t.Fatalf("NewClient: %v", err)
	}

	_, err = c.Generate(context.Background(), &ai.Request{
		Model:      "ollama/gemma4:e4b",
		UserPrompt: "describe both",
		InputMedia: []ai.MediaPart{
			{Kind: ai.MediaKindImage, Source: "UE5HLUJZVEVT", Mime: "image/png"},
			{Kind: ai.MediaKindImage, Source: "!!!not-base64!!!", Mime: "image/png"},
		},
	})
	if err == nil {
		t.Fatal("expected error for malformed base64 image, got nil")
	}
	var aiErr *ai.AIError
	if !errors.As(err, &aiErr) || aiErr.Code != ai.CodeSchemaValidation || aiErr.Retryable {
		t.Errorf("got err = %#v, want non-retryable SchemaValidation AIError", err)
	}
	if genCalls.Load() != 0 {
		t.Errorf("generate was called %d times, want 0", genCalls.Load())
	}
}

func TestClient_Generate_RefusesNonVisionTags(t *testing.T) {
	tagsJSON := `{
		"models": [
			{"name":"qwen3:8b","model":"qwen3:8b","capabilities":["completion","tools","thinking"]},
			{"name":"embeddinggemma-2:latest","model":"embeddinggemma-2:latest","capabilities":["embedding","vision","audio"]},
			{"name":"legacy:7b","model":"legacy:7b"}
		]
	}`
	var genCalls atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/tags":
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(tagsJSON))
		case "/api/generate":
			genCalls.Add(1)
			http.Error(w, "generate must not be called", http.StatusInternalServerError)
		}
	}))
	defer srv.Close()

	c, err := NewClient(WithFrozenEndpoint(srv.URL))
	if err != nil {
		t.Fatalf("NewClient: %v", err)
	}

	models := []string{
		"ollama/qwen3:8b",
		"ollama/embeddinggemma-2:latest",
		"ollama/legacy:7b",
		"ollama/unknown-tag:1b",
	}
	for _, model := range models {
		t.Run(model, func(t *testing.T) {
			_, err := c.Generate(context.Background(), &ai.Request{
				Model:      model,
				UserPrompt: "describe this",
				InputMedia: []ai.MediaPart{
					{Kind: ai.MediaKindImage, Source: "UE5HLUJZVEVT", Mime: "image/png"},
				},
			})
			if err == nil {
				t.Fatalf("expected ModelNoVision error for %q, got nil", model)
			}
			var aiErr *ai.AIError
			if !errors.As(err, &aiErr) {
				t.Fatalf("expected *ai.AIError, got %T: %v", err, err)
			}
			if aiErr.Code != ai.CodeModelNoVision || aiErr.Retryable {
				t.Errorf("got AIError{Code:%q, Retryable:%v}, want non-retryable ModelNoVision", aiErr.Code, aiErr.Retryable)
			}
		})
	}
	if genCalls.Load() != 0 {
		t.Errorf("generate was called %d times, want 0", genCalls.Load())
	}
}

func TestClient_Generate_UnsupportedMediaPreservesLegacyErrorAndMakesNoHTTPRequest(t *testing.T) {
	var totalCalls atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		totalCalls.Add(1)
		http.Error(w, "no HTTP call expected", http.StatusInternalServerError)
	}))
	defer srv.Close()

	c, err := NewClient(WithFrozenEndpoint(srv.URL))
	if err != nil {
		t.Fatalf("NewClient: %v", err)
	}

	wantMsg := "ollama: callMediaResult / typed media input is not supported (use Gemini)"
	cases := []struct {
		name  string
		media []ai.MediaPart
	}{
		{
			name:  "file without slicing",
			media: []ai.MediaPart{{Kind: ai.MediaKindFile, Source: "gs://eu-bucket/report.pdf", Mime: "application/pdf"}},
		},
		{
			name:  "file with slicing",
			media: []ai.MediaPart{{Kind: ai.MediaKindFile, Source: "https://example.com/x.xlsx", Mime: "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet", Options: `{"sheet_index":0}`}},
		},
		{
			name:  "image with explicit resolution",
			media: []ai.MediaPart{{Kind: ai.MediaKindImage, Source: "UE5HLUJZVEVT", Mime: "image/png", Resolution: "high"}},
		},
		{
			name: "mixed image and file",
			media: []ai.MediaPart{
				{Kind: ai.MediaKindImage, Source: "UE5HLUJZVEVT", Mime: "image/png"},
				{Kind: ai.MediaKindFile, Source: "gs://eu-bucket/report.pdf", Mime: "application/pdf"},
			},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := c.Generate(context.Background(), &ai.Request{
				Model:      "ollama/gemma4:e4b",
				UserPrompt: "summarize",
				InputMedia: tc.media,
			})
			if err == nil {
				t.Fatal("expected CapabilityNotSupported error, got nil")
			}
			var aiErr *ai.AIError
			if !errors.As(err, &aiErr) {
				t.Fatalf("expected *ai.AIError, got %T: %v", err, err)
			}
			if aiErr.Code != ai.CodeCapabilityNotSupported || aiErr.Retryable {
				t.Errorf("got AIError{Code:%q, Retryable:%v}, want non-retryable CapabilityNotSupported", aiErr.Code, aiErr.Retryable)
			}
			if aiErr.Message != wantMsg {
				t.Errorf("Message = %q, want exact legacy %q", aiErr.Message, wantMsg)
			}
		})
	}
	if totalCalls.Load() != 0 {
		t.Errorf("expected 0 HTTP requests, got %d", totalCalls.Load())
	}
}

func TestClient_Generate_PlainTextMakesNoTagsProbeAndOmitsImages(t *testing.T) {
	var tagsCalls atomic.Int32
	var gotBody string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/tags":
			tagsCalls.Add(1)
			http.Error(w, "tags must not be called for plain text", http.StatusInternalServerError)
		case "/api/generate":
			b, _ := io.ReadAll(r.Body)
			gotBody = string(b)
			w.Header().Set("Content-Type", "application/x-ndjson")
			_, _ = w.Write([]byte(`{"model":"qwen3:8b","created_at":"2026-12-03T04:00:00Z","response":"ok","done":true,"prompt_eval_count":5,"eval_count":1}` + "\n"))
		}
	}))
	defer srv.Close()

	c, err := NewClient(WithFrozenEndpoint(srv.URL))
	if err != nil {
		t.Fatalf("NewClient: %v", err)
	}
	resp, err := c.Generate(context.Background(), &ai.Request{
		Model:      "ollama/qwen3:8b",
		UserPrompt: "hi",
	})
	if err != nil {
		t.Fatalf("Generate: %v", err)
	}
	if resp.Text != "ok" {
		t.Errorf("Text = %q, want ok", resp.Text)
	}
	if tagsCalls.Load() != 0 {
		t.Errorf("tagsCalls = %d, want 0", tagsCalls.Load())
	}
	if strings.Contains(gotBody, `"images"`) {
		t.Errorf("plain-text Generate body should omit images field; body = %s", gotBody)
	}
}

func TestClient_Generate_ProbeTransportErrorSurfacesInternalAIError(t *testing.T) {
	var genCalls atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/tags":
			http.Error(w, `{"error":"tags unavailable"}`, http.StatusInternalServerError)
		case "/api/generate":
			genCalls.Add(1)
			http.Error(w, "generate must not be called", http.StatusInternalServerError)
		}
	}))
	defer srv.Close()

	c, err := NewClient(WithFrozenEndpoint(srv.URL))
	if err != nil {
		t.Fatalf("NewClient: %v", err)
	}
	_, err = c.Generate(context.Background(), &ai.Request{
		Model:      "ollama/gemma4:e4b",
		UserPrompt: "describe",
		InputMedia: []ai.MediaPart{{Kind: ai.MediaKindImage, Source: "UE5HLUJZVEVT", Mime: "image/png"}},
	})
	if err == nil {
		t.Fatal("expected Internal error from probe failure, got nil")
	}
	var aiErr *ai.AIError
	if !errors.As(err, &aiErr) || aiErr.Code != ai.CodeInternal || aiErr.Retryable {
		t.Errorf("got err = %#v, want non-retryable Internal AIError", err)
	}
	if genCalls.Load() != 0 {
		t.Errorf("generate was called %d times, want 0", genCalls.Load())
	}
}
