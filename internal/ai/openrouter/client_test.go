package openrouter

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/sunholo-data/ailang/internal/ai"
	"github.com/sunholo-data/ailang/internal/ai/openai"
)

// TestClient_Generate_HappyPath exercises the full happy-path flow:
// auth header, endpoint, request body, OpenRouter-extended usage block.
func TestClient_Generate_HappyPath(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "POST" {
			t.Errorf("Method = %s, want POST", r.Method)
		}
		if r.URL.Path != "/chat/completions" {
			t.Errorf("Path = %s, want /chat/completions", r.URL.Path)
		}
		if r.Header.Get("Authorization") != "Bearer test-key" {
			t.Errorf("Authorization = %s, want Bearer test-key", r.Header.Get("Authorization"))
		}
		if r.Header.Get("Content-Type") != "application/json" {
			t.Errorf("Content-Type = %s, want application/json", r.Header.Get("Content-Type"))
		}

		var reqBody chatRequest
		if err := json.NewDecoder(r.Body).Decode(&reqBody); err != nil {
			t.Fatalf("Failed to decode request body: %v", err)
		}
		if reqBody.Model != "anthropic/claude-sonnet-4.5" {
			t.Errorf("Model = %s, want anthropic/claude-sonnet-4.5", reqBody.Model)
		}
		if reqBody.MaxTokens != 2048 {
			t.Errorf("MaxTokens = %d, want 2048", reqBody.MaxTokens)
		}
		if len(reqBody.Messages) != 2 {
			t.Errorf("len(Messages) = %d, want 2", len(reqBody.Messages))
		}
		if reqBody.Messages[0].Role != "system" {
			t.Errorf("Messages[0].Role = %s, want system", reqBody.Messages[0].Role)
		}
		if reqBody.Messages[1].Role != "user" {
			t.Errorf("Messages[1].Role = %s, want user", reqBody.Messages[1].Role)
		}

		// Return response with full OpenRouter-extended usage block
		raw := `{
			"id": "gen-abc123",
			"object": "chat.completion",
			"model": "anthropic/claude-sonnet-4.5",
			"choices": [
				{
					"index": 0,
					"message": {"role": "assistant", "content": "Hello from claude via openrouter!"},
					"finish_reason": "stop"
				}
			],
			"usage": {
				"prompt_tokens": 100,
				"completion_tokens": 25,
				"total_tokens": 125,
				"prompt_tokens_details": {"cached_tokens": 60},
				"cost": 0.000345,
				"cost_details": {"upstream_inference_cost": 0.000300}
			}
		}`
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(raw))
	}))
	defer server.Close()

	client := NewClient("test-key", WithBaseURL(server.URL))

	resp, err := client.Generate(context.Background(), &ai.Request{
		Model:        "anthropic/claude-sonnet-4.5",
		SystemPrompt: "You are helpful.",
		UserPrompt:   "Hello",
		MaxTokens:    2048,
	})
	if err != nil {
		t.Fatalf("Generate() error = %v", err)
	}

	if resp.Text != "Hello from claude via openrouter!" {
		t.Errorf("Text = %q", resp.Text)
	}
	if resp.InputTokens != 100 {
		t.Errorf("InputTokens = %d, want 100", resp.InputTokens)
	}
	if resp.OutputTokens != 25 {
		t.Errorf("OutputTokens = %d, want 25", resp.OutputTokens)
	}
	if resp.TotalTokens != 125 {
		t.Errorf("TotalTokens = %d, want 125", resp.TotalTokens)
	}
	if resp.CachedTokens != 60 {
		t.Errorf("CachedTokens = %d, want 60", resp.CachedTokens)
	}
	if resp.CostUSD != "0.000345" {
		t.Errorf("CostUSD = %q, want %q", resp.CostUSD, "0.000345")
	}
	if resp.Model != "anthropic/claude-sonnet-4.5" {
		t.Errorf("Model = %q", resp.Model)
	}
}

// TestClient_Generate_ReasoningTokens covers the reasoning-token subtraction
// path (mirrors openai's behaviour for reasoning models routed through OR).
func TestClient_Generate_ReasoningTokens(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		resp := chatResponse{
			ChatResponse: openai.ChatResponse{
				Model: "openai/gpt-5",
				Choices: []chatChoice{
					{Message: chatMessage{Content: "Thinking..."}},
				},
			},
			Usage: chatUsage{ChatUsage: openai.ChatUsage{
				PromptTokens:     10,
				CompletionTokens: 100,
				TotalTokens:      110,
				CompletionTokensDetails: struct {
					ReasoningTokens int `json:"reasoning_tokens"`
				}{ReasoningTokens: 80},
			}},
		}
		_ = json.NewEncoder(w).Encode(resp)
	}))
	defer server.Close()

	client := NewClient("test-key", WithBaseURL(server.URL))

	resp, err := client.Generate(context.Background(), &ai.Request{
		Model:      "openai/gpt-5",
		UserPrompt: "test",
	})
	if err != nil {
		t.Fatalf("Generate() error = %v", err)
	}
	if resp.OutputTokens != 20 {
		t.Errorf("OutputTokens = %d, want 20 (100 - 80 reasoning)", resp.OutputTokens)
	}
	if resp.ReasonTokens != 80 {
		t.Errorf("ReasonTokens = %d, want 80", resp.ReasonTokens)
	}
}

// TestClient_Generate_Errors covers 401 auth, 5xx server, and rate-limit
// error paths — the typical failure modes from OpenRouter.
func TestClient_Generate_Errors(t *testing.T) {
	tests := []struct {
		name       string
		statusCode int
		body       string
		wantMsg    string
	}{
		{
			name:       "auth error",
			statusCode: 401,
			body:       `{"error":{"message":"Invalid API key","type":"authentication_error"}}`,
			wantMsg:    "Invalid API key",
		},
		{
			name:       "rate limit",
			statusCode: 429,
			body:       `{"error":{"message":"Rate limit exceeded","type":"rate_limit_error"}}`,
			wantMsg:    "Rate limit exceeded",
		},
		{
			name:       "server error plain text",
			statusCode: 502,
			body:       `Bad Gateway`,
			wantMsg:    "Bad Gateway",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.WriteHeader(tt.statusCode)
				_, _ = w.Write([]byte(tt.body))
			}))
			defer server.Close()

			client := NewClient("test-key", WithBaseURL(server.URL))
			_, err := client.Generate(context.Background(), &ai.Request{
				Model:      "anthropic/claude-sonnet-4.5",
				UserPrompt: "test",
			})
			if err == nil {
				t.Fatal("Generate() expected error, got nil")
			}
			providerErr, ok := err.(*ai.ProviderError)
			if !ok {
				t.Fatalf("err type = %T, want *ai.ProviderError", err)
			}
			if providerErr.StatusCode != tt.statusCode {
				t.Errorf("StatusCode = %d, want %d", providerErr.StatusCode, tt.statusCode)
			}
			if providerErr.Message != tt.wantMsg {
				t.Errorf("Message = %q, want %q", providerErr.Message, tt.wantMsg)
			}
			if providerErr.Provider != "openrouter" {
				t.Errorf("Provider = %q, want openrouter", providerErr.Provider)
			}
		})
	}
}

// TestClient_Generate_MalformedJSON covers the response-parse failure path.
func TestClient_Generate_MalformedJSON(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{this is not valid json`))
	}))
	defer server.Close()

	client := NewClient("test-key", WithBaseURL(server.URL))
	_, err := client.Generate(context.Background(), &ai.Request{
		Model:      "anthropic/claude-sonnet-4.5",
		UserPrompt: "test",
	})
	if err == nil {
		t.Fatal("Generate() expected error for malformed JSON, got nil")
	}
	if !strings.Contains(err.Error(), "failed to parse response") {
		t.Errorf("err = %v, want 'failed to parse response'", err)
	}
}

// TestClient_Generate_EmptyChoices covers the empty-choices error path.
func TestClient_Generate_EmptyChoices(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		resp := chatResponse{ChatResponse: openai.ChatResponse{Choices: []chatChoice{}}}
		_ = json.NewEncoder(w).Encode(resp)
	}))
	defer server.Close()

	client := NewClient("test-key", WithBaseURL(server.URL))
	_, err := client.Generate(context.Background(), &ai.Request{
		Model:      "anthropic/claude-sonnet-4.5",
		UserPrompt: "test",
	})
	if err == nil {
		t.Fatal("Generate() expected error for empty choices, got nil")
	}
	providerErr, ok := err.(*ai.ProviderError)
	if !ok {
		t.Fatalf("err type = %T, want *ai.ProviderError", err)
	}
	if providerErr.Message != "no choices in response" {
		t.Errorf("Message = %q", providerErr.Message)
	}
}

// TestClient_Generate_NoCostNoCachedTokens verifies that a response without
// the OpenRouter extension fields leaves CachedTokens=0 and CostUSD="".
func TestClient_Generate_NoCostNoCachedTokens(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		resp := chatResponse{
			ChatResponse: openai.ChatResponse{
				Model: "openrouter/auto",
				Choices: []chatChoice{
					{Message: chatMessage{Content: "ok"}},
				},
			},
			Usage: chatUsage{ChatUsage: openai.ChatUsage{
				PromptTokens: 5, CompletionTokens: 3, TotalTokens: 8,
			}},
		}
		_ = json.NewEncoder(w).Encode(resp)
	}))
	defer server.Close()

	client := NewClient("test-key", WithBaseURL(server.URL))
	resp, err := client.Generate(context.Background(), &ai.Request{
		Model:      "openrouter/auto",
		UserPrompt: "ping",
	})
	if err != nil {
		t.Fatalf("Generate() error = %v", err)
	}
	if resp.CachedTokens != 0 {
		t.Errorf("CachedTokens = %d, want 0", resp.CachedTokens)
	}
	if resp.CostUSD != "" {
		t.Errorf("CostUSD = %q, want empty", resp.CostUSD)
	}
}

// TestClient_Generate_DispatchesImageRequests covers the M-OPENROUTER-IMAGE-OUTPUT
// flip (#1500): image requests are no longer refused client-side — they reach
// the API as a chat completion with modalities ["image","text"], and the
// returned data-URL image lands in ImageData. (Wire details: images_test.go.)
func TestClient_Generate_DispatchesImageRequests(t *testing.T) {
	called := false
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		called = true
		body, _ := io.ReadAll(r.Body)
		if !strings.Contains(string(body), `"modalities":["image","text"]`) {
			t.Errorf("body missing modalities: %s", body)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"model":"openai/gpt-5-image","choices":[{"message":{"role":"assistant","content":"","images":[{"type":"image_url","image_url":{"url":"data:image/png;base64,Y2F0"}}]},"finish_reason":"stop"}],"usage":{}}`))
	}))
	defer server.Close()

	client := NewClient("test-key", WithBaseURL(server.URL))
	resp, err := client.Generate(context.Background(), &ai.Request{
		Model:              "openai/gpt-5-image",
		UserPrompt:         "draw a cat",
		ResponseModalities: []string{"IMAGE"},
	})
	if err != nil {
		t.Fatalf("Generate() error = %v", err)
	}
	if !called {
		t.Fatal("server was not called for an image request")
	}
	if string(resp.ImageData) != "cat" || resp.ImageMIME != "image/png" {
		t.Errorf("ImageData = %q (%s), want \"cat\" (image/png)", resp.ImageData, resp.ImageMIME)
	}
}

// TestClient_Generate_StructuredOutput verifies that a json_schema response_format
// is sent through correctly.
func TestClient_Generate_StructuredOutput(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var reqBody chatRequest
		_ = json.NewDecoder(r.Body).Decode(&reqBody)
		if reqBody.ResponseFormat == nil {
			t.Fatal("ResponseFormat is nil, want json_schema")
		}
		if reqBody.ResponseFormat.Type != "json_schema" {
			t.Errorf("ResponseFormat.Type = %q, want json_schema", reqBody.ResponseFormat.Type)
		}
		if reqBody.ResponseFormat.JSONSchema == nil {
			t.Fatal("JSONSchema is nil")
		}
		if !reqBody.ResponseFormat.JSONSchema.Strict {
			t.Error("JSONSchema.Strict = false, want true")
		}

		resp := chatResponse{ChatResponse: openai.ChatResponse{
			Choices: []chatChoice{{Message: chatMessage{Content: `{"answer": 42}`}}},
		}}
		_ = json.NewEncoder(w).Encode(resp)
	}))
	defer server.Close()

	client := NewClient("test-key", WithBaseURL(server.URL))
	_, err := client.Generate(context.Background(), &ai.Request{
		Model:          "openai/gpt-5",
		UserPrompt:     "answer",
		ResponseFormat: "json",
		ResponseSchema: `{"type":"object","properties":{"answer":{"type":"number"}}}`,
	})
	if err != nil {
		t.Fatalf("Generate() error = %v", err)
	}
}

// TestClient_Generate_JSONObjectFormat verifies the json_object fallback
// when no schema is supplied.
func TestClient_Generate_JSONObjectFormat(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var reqBody chatRequest
		_ = json.NewDecoder(r.Body).Decode(&reqBody)
		if reqBody.ResponseFormat == nil || reqBody.ResponseFormat.Type != "json_object" {
			t.Errorf("ResponseFormat.Type = %v, want json_object", reqBody.ResponseFormat)
		}

		resp := chatResponse{ChatResponse: openai.ChatResponse{
			Choices: []chatChoice{{Message: chatMessage{Content: `{}`}}},
		}}
		_ = json.NewEncoder(w).Encode(resp)
	}))
	defer server.Close()

	client := NewClient("test-key", WithBaseURL(server.URL))
	_, err := client.Generate(context.Background(), &ai.Request{
		Model:          "openai/gpt-5",
		UserPrompt:     "ping",
		ResponseFormat: "json",
	})
	if err != nil {
		t.Fatalf("Generate() error = %v", err)
	}
}

// TestClient_Generate_DefaultMaxTokens verifies that omitting MaxTokens
// omits max_tokens on the wire so the upstream model uses its native limit.
func TestClient_Generate_DefaultMaxTokens(t *testing.T) {
	var receivedMaxTokens int
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var reqBody chatRequest
		_ = json.NewDecoder(r.Body).Decode(&reqBody)
		receivedMaxTokens = reqBody.MaxTokens

		resp := chatResponse{ChatResponse: openai.ChatResponse{Choices: []chatChoice{{Message: chatMessage{Content: "ok"}}}}}
		_ = json.NewEncoder(w).Encode(resp)
	}))
	defer server.Close()

	client := NewClient("test-key", WithBaseURL(server.URL))
	_, _ = client.Generate(context.Background(), &ai.Request{
		Model:      "openai/gpt-5",
		UserPrompt: "test",
	})
	if receivedMaxTokens != 0 {
		t.Errorf("default MaxTokens = %d, want 0 (omitted)", receivedMaxTokens)
	}
}

// TestClient_Generate_SeedOption verifies that an int64 seed in Options
// is forwarded as the seed field.
func TestClient_Generate_SeedOption(t *testing.T) {
	var receivedSeed *int64
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var reqBody chatRequest
		_ = json.NewDecoder(r.Body).Decode(&reqBody)
		receivedSeed = reqBody.Seed

		resp := chatResponse{ChatResponse: openai.ChatResponse{Choices: []chatChoice{{Message: chatMessage{Content: "ok"}}}}}
		_ = json.NewEncoder(w).Encode(resp)
	}))
	defer server.Close()

	client := NewClient("test-key", WithBaseURL(server.URL))
	_, _ = client.Generate(context.Background(), &ai.Request{
		Model:      "openai/gpt-5",
		UserPrompt: "test",
		Options:    map[string]any{"seed": int64(7)},
	})
	if receivedSeed == nil || *receivedSeed != 7 {
		t.Errorf("Seed not passed correctly, got %v", receivedSeed)
	}
}

// TestClient_Generate_OptionalAttributionHeaders verifies that HTTP-Referer and
// X-Title headers are sent when the env vars are set, and omitted otherwise.
func TestClient_Generate_OptionalAttributionHeaders(t *testing.T) {
	var seenReferer, seenTitle string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		seenReferer = r.Header.Get("HTTP-Referer")
		seenTitle = r.Header.Get("X-Title")

		resp := chatResponse{ChatResponse: openai.ChatResponse{Choices: []chatChoice{{Message: chatMessage{Content: "ok"}}}}}
		_ = json.NewEncoder(w).Encode(resp)
	}))
	defer server.Close()

	t.Setenv("OPENROUTER_HTTP_REFERER", "https://ailang.dev")
	t.Setenv("OPENROUTER_X_TITLE", "AILANG")

	client := NewClient("test-key", WithBaseURL(server.URL))
	_, _ = client.Generate(context.Background(), &ai.Request{
		Model:      "openai/gpt-5",
		UserPrompt: "test",
	})

	if seenReferer != "https://ailang.dev" {
		t.Errorf("HTTP-Referer = %q, want https://ailang.dev", seenReferer)
	}
	if seenTitle != "AILANG" {
		t.Errorf("X-Title = %q, want AILANG", seenTitle)
	}
}

// TestClient_Generate_PopulatesResolutionMetadata verifies that the
// OpenRouter response top-level "provider" field, the requested model from
// the request, and the resolved model from the response all flow into the
// new ai.Response routing fields. This is the substance behind the M3
// trace ResolvedRoute payload.
func TestClient_Generate_PopulatesResolutionMetadata(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		raw := `{
			"id": "gen-xyz",
			"model": "anthropic/claude-sonnet-4.5",
			"provider": "Anthropic",
			"choices": [
				{"index": 0, "message": {"role": "assistant", "content": "ok"}, "finish_reason": "stop"}
			],
			"usage": {"prompt_tokens": 5, "completion_tokens": 3, "total_tokens": 8}
		}`
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(raw))
	}))
	defer server.Close()

	client := NewClient("test-key", WithBaseURL(server.URL))

	resp, err := client.Generate(context.Background(), &ai.Request{
		Model:      "openrouter/auto",
		UserPrompt: "ping",
	})
	if err != nil {
		t.Fatalf("Generate() error = %v", err)
	}

	if resp.RequestedModel != "openrouter/auto" {
		t.Errorf("RequestedModel = %q, want openrouter/auto", resp.RequestedModel)
	}
	if resp.Model != "anthropic/claude-sonnet-4.5" {
		t.Errorf("Model = %q, want anthropic/claude-sonnet-4.5", resp.Model)
	}
	if resp.ResolvedProvider != "Anthropic" {
		t.Errorf("ResolvedProvider = %q, want Anthropic", resp.ResolvedProvider)
	}
	if len(resp.FallbackChain) != 1 || resp.FallbackChain[0] != "anthropic/claude-sonnet-4.5" {
		t.Errorf("FallbackChain = %v, want [anthropic/claude-sonnet-4.5]", resp.FallbackChain)
	}
}

// TestClient_Generate_EmptyProviderFieldLeavesResolvedProviderEmpty
// verifies that when OpenRouter omits the top-level "provider" field
// (which is what happens for many routes), ResolvedProvider stays empty
// rather than being fabricated from the model string.
func TestClient_Generate_EmptyProviderFieldLeavesResolvedProviderEmpty(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// No "provider" field
		raw := `{
			"id": "gen-1",
			"model": "openai/gpt-5",
			"choices": [{"message": {"content": "hi"}}],
			"usage": {"prompt_tokens": 1, "completion_tokens": 1, "total_tokens": 2}
		}`
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(raw))
	}))
	defer server.Close()

	client := NewClient("test-key", WithBaseURL(server.URL))
	resp, err := client.Generate(context.Background(), &ai.Request{
		Model:      "openai/gpt-5",
		UserPrompt: "ping",
	})
	if err != nil {
		t.Fatalf("Generate() error = %v", err)
	}
	if resp.ResolvedProvider != "" {
		t.Errorf("ResolvedProvider = %q, want empty when upstream omits provider field", resp.ResolvedProvider)
	}
	if resp.RequestedModel != "openai/gpt-5" {
		t.Errorf("RequestedModel = %q", resp.RequestedModel)
	}
	// FallbackChain should always include the resolved model for a successful call.
	if len(resp.FallbackChain) != 1 || resp.FallbackChain[0] != "openai/gpt-5" {
		t.Errorf("FallbackChain = %v, want [openai/gpt-5]", resp.FallbackChain)
	}
}

func TestClient_Name(t *testing.T) {
	client := NewClient("test-key")
	if client.Name() != "openrouter" {
		t.Errorf("Name() = %q, want openrouter", client.Name())
	}
}

func TestClient_NewHandler(t *testing.T) {
	client := NewClient("test-key")
	handler := client.NewHandler("anthropic/claude-sonnet-4.5",
		ai.WithSystemPrompt("Be helpful"),
		ai.WithMaxTokens(1000),
	)
	if handler.Provider() != client {
		t.Error("Handler.Provider() did not return expected client")
	}
	if handler.Model() != "anthropic/claude-sonnet-4.5" {
		t.Errorf("Handler.Model() = %q", handler.Model())
	}
}

func TestClient_WithOptions(t *testing.T) {
	customHTTP := &http.Client{}
	client := NewClient("test-key",
		WithBaseURL("https://custom.api.com"),
		WithHTTPClient(customHTTP),
	)
	if client.baseURL != "https://custom.api.com" {
		t.Errorf("baseURL = %q", client.baseURL)
	}
	if client.httpClient != customHTTP {
		t.Error("httpClient not set correctly")
	}
}

func TestClient_DefaultBaseURL(t *testing.T) {
	client := NewClient("test-key")
	if client.baseURL != defaultBaseURL {
		t.Errorf("baseURL = %q, want %q", client.baseURL, defaultBaseURL)
	}
}

// Every OpenRouter request carries an x-session-id so OpenRouter keeps a
// conversation on one upstream host: stable across calls in a process, and
// OPENROUTER_SESSION_ID wins when an executor sets it.
func TestAttributionHeaders_SessionAffinity(t *testing.T) {
	t.Setenv("OPENROUTER_SESSION_ID", "")
	a := attributionHeaders(nil).Get("X-Session-Id")
	b := attributionHeaders(nil).Get("X-Session-Id")
	if a == "" || a != b {
		t.Fatalf("x-session-id must be set and stable within a process: %q then %q", a, b)
	}
	t.Setenv("OPENROUTER_SESSION_ID", "session_task-1-motoko")
	if got := attributionHeaders(nil).Get("X-Session-Id"); got != "session_task-1-motoko" {
		t.Fatalf("OPENROUTER_SESSION_ID must override the process id, got %q", got)
	}
}

// routeFor layers registry defaults < caller policy < AILANG_OPENROUTER_PROVIDER,
// unions "ignore", and sends nothing for a model with no layer set.
func TestRouteFor_Layers(t *testing.T) {
	SetProviderDefaults(map[string]map[string]any{"z-ai/glm-5.3-flash": {"only": []any{"crusoe", "together"}, "ignore": []any{"inference-net"}, "sort": "price"}})
	defer SetProviderDefaults(nil)
	t.Setenv("AILANG_OPENROUTER_PROVIDER", "")
	pf, err := routeFor(&ai.Request{Model: "openrouter/z-ai/glm-5.3-flash"})
	if err != nil || pf["sort"] != "price" || pf["only"] == nil {
		t.Fatalf("registry defaults must reach the wire, got %v %v", pf, err)
	}
	pf, _ = routeFor(&ai.Request{Model: "z-ai/glm-5.3-flash", Routing: &ai.AIRoutingPolicy{Order: []string{"friendli"}}})
	if o, _ := pf["order"].([]any); len(o) != 1 || pf["only"] == nil {
		t.Fatalf("caller policy must merge over the defaults, got %v", pf)
	}
	t.Setenv("AILANG_OPENROUTER_PROVIDER", `{"sort":"throughput","ignore":["morph"]}`)
	pf, _ = routeFor(&ai.Request{Model: "z-ai/glm-5.3-flash"})
	if pf["sort"] != "throughput" || len(pf["ignore"].([]string)) != 2 {
		t.Fatalf("the env override must win and union ignore, got %v", pf)
	}
	t.Setenv("AILANG_OPENROUTER_PROVIDER", `not json`)
	if _, err := routeFor(&ai.Request{Model: "z-ai/glm-5.3-flash"}); err == nil {
		t.Fatal("a malformed override must fail loudly")
	}
	t.Setenv("AILANG_OPENROUTER_PROVIDER", "")
	if pf, _ := routeFor(&ai.Request{Model: "deepseek/deepseek-v4-flash"}); len(pf) != 1 || pf["sort"] != "throughput" {
		t.Fatalf("a model with no routing must get only the fastest-host default, got %v", pf)
	}
	// A layer that chose a sort or an explicit order keeps it.
	t.Setenv("AILANG_OPENROUTER_PROVIDER", `{"sort":"price"}`)
	if pf, _ := routeFor(&ai.Request{Model: "deepseek/deepseek-v4-flash"}); pf["sort"] != "price" {
		t.Fatalf("an explicit sort must win over the default, got %v", pf)
	}
	t.Setenv("AILANG_OPENROUTER_PROVIDER", `{"order":["crusoe"]}`)
	if pf, _ := routeFor(&ai.Request{Model: "deepseek/deepseek-v4-flash"}); pf["sort"] != nil {
		t.Fatalf("an explicit host order must not get a sort added, got %v", pf)
	}
}
