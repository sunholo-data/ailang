package openai

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/sunholo-data/ailang/pkg/ai"
)

func captureBody(t *testing.T, captured *string, respJSON any) *httptest.Server {
	t.Helper()
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		*captured = string(b)
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(respJSON)
	}))
}

// TestOpenAI_Responses_Golden_PreservesImplicitMedium (AC14 + design table):
// with no reasoning control, the Responses body preserves its historical
// implicit reasoning.effort:"medium" block exactly.
func TestOpenAI_Responses_Golden_PreservesImplicitMedium(t *testing.T) {
	var body string
	resp := responsesResponse{
		Output: []responsesOutputItem{{Type: "message", Role: "assistant", Content: []responsesContent{{Type: "output_text", Text: "ok"}}}},
	}
	srv := captureBody(t, &body, resp)
	defer srv.Close()

	c := NewClient("k", WithBaseURL(srv.URL), WithAPIType(APIResponses))
	_, err := c.Generate(context.Background(), &ai.Request{Model: "codex", UserPrompt: "hi"})
	if err != nil {
		t.Fatalf("Generate error = %v", err)
	}
	if !strings.Contains(body, `"reasoning":{"effort":"medium"}`) {
		t.Fatalf("Responses body must preserve implicit medium block, got %s", body)
	}
}

// TestOpenAI_Chat_Golden_NoReasoningField (AC14): with no reasoning control the
// Chat body carries NO reasoning_effort key (byte-identical; omitempty).
func TestOpenAI_Chat_Golden_NoReasoningField(t *testing.T) {
	var body string
	resp := ChatResponse{Choices: []ChatChoice{{Message: ChatMessage{Content: "ok"}, FinishReason: "stop"}}}
	srv := captureBody(t, &body, resp)
	defer srv.Close()

	c := NewClient("k", WithBaseURL(srv.URL), WithAPIType(APIChatCompletions))
	_, err := c.Generate(context.Background(), &ai.Request{Model: "gpt-4", UserPrompt: "hi"})
	if err != nil {
		t.Fatalf("Generate error = %v", err)
	}
	if strings.Contains(body, "reasoning_effort") {
		t.Fatalf("unset Chat body leaked reasoning_effort: %s", body)
	}
}

// TestOpenAI_Off_Rejected (AC3): OpenAI "off" is rejected, never mapped to
// "minimal" or omitted, and no request is dispatched.
func TestOpenAI_Off_Rejected(t *testing.T) {
	for _, apiType := range []APIType{APIResponses, APIChatCompletions} {
		hit := false
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { hit = true }))
		c := NewClient("k", WithBaseURL(srv.URL), WithAPIType(apiType))
		_, err := c.Generate(context.Background(), &ai.Request{Model: "gpt-x", UserPrompt: "hi", ReasoningEffort: "off"})
		if !errors.Is(err, ai.ErrUnsupportedReasoningEffort) {
			t.Fatalf("apiType %s: off must be ErrUnsupportedReasoningEffort, got %v", apiType, err)
		}
		if hit {
			t.Fatalf("apiType %s: request dispatched for rejected off", apiType)
		}
		srv.Close()
	}
}

// TestOpenAI_Chat_NativeField_Applied (AC12): a resolved qualitative effort
// becomes the native top-level reasoning_effort field. Synthesizes the decision
// directly (capability table ships empty), matching what the resolver hands to
// BuildChatStepRequest for a registered model.
func TestOpenAI_Chat_NativeField_Applied(t *testing.T) {
	req := &ai.Request{Model: "gpt-x", Messages: []ai.Message{{Role: "user", Content: "hi"}}}
	dec := ai.ReasoningDecision{Kind: ai.ReasoningEffortKind, Effort: "high"}
	apiReq, aiErr := BuildChatStepRequest(req, dec)
	if aiErr != nil {
		t.Fatalf("BuildChatStepRequest error = %v", aiErr)
	}
	if apiReq.ReasoningEffort != "high" {
		t.Fatalf("ReasoningEffort = %q, want high", apiReq.ReasoningEffort)
	}
	raw, _ := json.Marshal(apiReq)
	if !strings.Contains(string(raw), `"reasoning_effort":"high"`) {
		t.Fatalf("native reasoning_effort not on wire: %s", raw)
	}

	// None => field omitted (byte-identical).
	apiReq2, _ := BuildChatStepRequest(req, ai.ReasoningDecision{})
	raw2, _ := json.Marshal(apiReq2)
	if strings.Contains(string(raw2), "reasoning_effort") {
		t.Fatalf("None decision must omit reasoning_effort: %s", raw2)
	}

	// Off => maps to "none" on Chat Completions wire.
	apiReqOff, _ := BuildChatStepRequest(req, ai.ReasoningDecision{Kind: ai.ReasoningEffortKind, Effort: ai.ReasoningEffortOff})
	if apiReqOff.ReasoningEffort != "none" {
		t.Fatalf("Off decision ReasoningEffort = %q, want none", apiReqOff.ReasoningEffort)
	}
}

// TestOpenAI_WithReasoningProvider verifies that WithReasoningProvider overrides
// the capability table key used by Step and StreamStep (used by Ollama /v1).
func TestOpenAI_WithReasoningProvider(t *testing.T) {
	restore := ai.OverrideReasoningCapabilitiesForTest(map[string]map[string]map[string]bool{
		"ollama": {
			"deepseek-v4.1-flash:cloud": {ai.ReasoningEffortMax: true},
		},
	})
	defer restore()

	var body string
	resp := ChatStepResponse{
		ID: "1", Model: "deepseek-v4.1-flash:cloud",
		Choices: []ChatStepChoice{{Index: 0, Message: ChatStepRespMessage{Role: "assistant", Content: json.RawMessage(`"ok"`)}, FinishReason: "stop"}},
	}
	srv := captureBody(t, &body, resp)
	defer srv.Close()

	// Default provider ("openai") rejects the ollama-only model.
	cDefault := NewClient("k", WithBaseURL(srv.URL))
	_, err := cDefault.Step(context.Background(), &ai.Request{
		Model: "deepseek-v4.1-flash:cloud", Messages: []ai.Message{{Role: "user", Content: "hi"}}, ReasoningEffort: ai.ReasoningEffortMax,
	})
	if !errors.Is(err, ai.ErrUnsupportedReasoningEffort) {
		t.Fatalf("default provider: got %v, want ErrUnsupportedReasoningEffort", err)
	}

	// WithReasoningProvider("ollama") validates against "ollama" and emits reasoning_effort:"max".
	cOllama := NewClient("ollama", WithBaseURL(srv.URL), WithReasoningProvider("ollama"))
	if _, err := cOllama.Step(context.Background(), &ai.Request{
		Model: "deepseek-v4.1-flash:cloud", Messages: []ai.Message{{Role: "user", Content: "hi"}}, ReasoningEffort: ai.ReasoningEffortMax,
	}); err != nil {
		t.Fatalf("WithReasoningProvider(ollama): unexpected error %v", err)
	}
	if !strings.Contains(body, `"reasoning_effort":"max"`) {
		t.Fatalf("WithReasoningProvider(ollama): missing reasoning_effort on wire: %s", body)
	}
}

func TestOpenAI_GPT6Luna_OffWithOptIn_EmitsNone(t *testing.T) {
	allow, err := ai.ParseUnverifiedEffortAllowlist("openai:gpt-6-luna")
	if err != nil {
		t.Fatalf("ParseUnverifiedEffortAllowlist: %v", err)
	}
	wrongAllow, err := ai.ParseUnverifiedEffortAllowlist("ollama:gpt-6-luna")
	if err != nil {
		t.Fatalf("ParseUnverifiedEffortAllowlist(wrong): %v", err)
	}

	var body string
	resp := ChatStepResponse{
		ID: "1", Model: "gpt-6-luna",
		Choices: []ChatStepChoice{{Index: 0, Message: ChatStepRespMessage{Role: "assistant", Content: json.RawMessage(`"ok"`)}, FinishReason: "stop"}},
	}
	srv := captureBody(t, &body, resp)
	defer srv.Close()

	c := NewClient("k", WithBaseURL(srv.URL))
	// Without matching opt-in: still fails closed before dispatch.
	if _, err := c.Step(context.Background(), &ai.Request{
		Model: "gpt-6-luna", Messages: []ai.Message{{Role: "user", Content: "hi"}},
		ReasoningEffort: ai.ReasoningEffortOff, AllowUnverifiedReasoningEffort: wrongAllow,
	}); !errors.Is(err, ai.ErrUnsupportedReasoningEffort) {
		t.Fatalf("wrong provider allowlist: got %v, want ErrUnsupportedReasoningEffort", err)
	}
	if body != "" {
		t.Fatalf("wrong provider allowlist dispatched HTTP request: %s", body)
	}

	// With openai:gpt-6-luna opt-in: Responses API Step emits reasoning.effort:"none".
	if _, err := c.Step(context.Background(), &ai.Request{
		Model: "gpt-6-luna", Messages: []ai.Message{{Role: "user", Content: "hi"}},
		ReasoningEffort: ai.ReasoningEffortOff, AllowUnverifiedReasoningEffort: allow,
	}); err != nil {
		t.Fatalf("opted-in gpt-6-luna off Step: %v", err)
	}
	if !strings.Contains(body, `"reasoning":{"effort":"none"}`) {
		t.Fatalf("opted-in gpt-6-luna off Step: want reasoning.effort:\"none\", got %s", body)
	}
}
