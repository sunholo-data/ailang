package openrouter

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/sunholo-data/ailang/pkg/ai"
)

func TestTraceReplay_OpenRouterWire_PinnedBypassesRoutingBody(t *testing.T) {
	var calls int
	var lastBody map[string]any
	client := newMockOpenRouterClient(t, &calls, &lastBody)

	policy := &ai.AIRoutingPolicy{
		Order:           []string{"openai", "google"},
		AllowFallback:   true,
		MaxPricePerMTok: "1.25",
	}
	// Even under mode=fixed, pinned replay strips the live AIRoutingPolicy and
	// calls the captured resolved_model directly.
	base := ai.NewHandler(client, "openrouter/auto",
		ai.WithRoutingPolicy(policy),
		ai.WithDeclaredAIMode(ai.AIModeFixed),
	)
	baselineJSONL := `{"version":"1.0","event":"effect","timestamp_ns":10,"effect":{"effect_name":"AI","op_name":"call","route":{"requested_model":"openrouter/auto","resolved_model":"anthropic/claude-sonnet-4.5","resolved_provider":"Anthropic"}}}`
	replay, err := ai.NewTraceReplayHandlerFromJSONL(base, strings.NewReader(baselineJSONL))
	if err != nil {
		t.Fatalf("NewTraceReplayHandlerFromJSONL: %v", err)
	}

	out, err := replay.Call("ping")
	if err != nil {
		t.Fatalf("replay.Call: %v", err)
	}
	if out != `{"ok":true}` {
		t.Fatalf("out = %q, want {\"ok\":true}", out)
	}
	if calls != 1 {
		t.Fatalf("HTTP calls = %d, want 1", calls)
	}
	if gotModel, _ := lastBody["model"].(string); gotModel != "anthropic/claude-sonnet-4.5" {
		t.Errorf("wire body model = %q, want %q", gotModel, "anthropic/claude-sonnet-4.5")
	}
	if provBlock, ok := lastBody["provider"].(map[string]any); ok {
		for _, forbidden := range []string{"order", "allow_fallbacks", "max_price", "require_parameters"} {
			if val, present := provBlock[forbidden]; present {
				t.Errorf("wire body unexpectedly included AIRoutingPolicy key %q=%v under pinned replay", forbidden, val)
			}
		}
	}
}

func TestTraceReplay_OpenRouterWire_RerouteSendsRoutingBody(t *testing.T) {
	var calls int
	var lastBody map[string]any
	client := newMockOpenRouterClient(t, &calls, &lastBody)

	policy := &ai.AIRoutingPolicy{
		Order:         []string{"openai", "google"},
		AllowFallback: true,
	}
	base := ai.NewHandler(client, "openrouter/auto",
		ai.WithRoutingPolicy(policy),
		ai.WithDeclaredAIMode(ai.AIModeRouteable),
	)
	baselineJSONL := `{"version":"1.0","event":"effect","timestamp_ns":10,"effect":{"effect_name":"AI","op_name":"call","route":{"requested_model":"openrouter/auto","resolved_model":"anthropic/claude-sonnet-4.5","resolved_provider":"Anthropic"}}}`
	replay, err := ai.NewTraceReplayHandlerFromJSONL(base, strings.NewReader(baselineJSONL), ai.WithTraceReplayReroute(true))
	if err != nil {
		t.Fatalf("NewTraceReplayHandlerFromJSONL: %v", err)
	}

	if _, err := replay.Call("ping"); err != nil {
		t.Fatalf("replay.Call(--reroute): %v", err)
	}
	if calls != 1 {
		t.Fatalf("HTTP calls = %d, want 1", calls)
	}
	if gotModel, _ := lastBody["model"].(string); gotModel != "openrouter/auto" {
		t.Errorf("wire body model = %q, want %q", gotModel, "openrouter/auto")
	}
	provBlock, ok := lastBody["provider"].(map[string]any)
	if !ok {
		t.Fatalf("expected wire body provider routing block under --reroute, got %T (%+v)", lastBody["provider"], lastBody["provider"])
	}
	order, _ := provBlock["order"].([]any)
	if len(order) != 2 || order[0] != "openai" || order[1] != "google" {
		t.Errorf("provider.order = %+v, want [openai google]", order)
	}
}

func TestTraceReplay_OpenRouterWire_UnavailableModelEmitsWarning(t *testing.T) {
	var calls int
	transport := roundTripFunc(func(r *http.Request) (*http.Response, error) {
		calls++
		var body map[string]any
		raw, _ := io.ReadAll(r.Body)
		_ = json.Unmarshal(raw, &body)
		errJSON := `{"error":{"message":"retired/claude-2.0-old is not a valid model ID","code":404}}`
		return &http.Response{
			StatusCode: http.StatusNotFound,
			Header:     http.Header{"Content-Type": []string{"application/json"}},
			Body:       io.NopCloser(bytes.NewBufferString(errJSON)),
		}, nil
	})
	client := NewClient("test-key",
		WithBaseURL("https://openrouter.example/api/v1"),
		WithHTTPClient(&http.Client{Transport: transport}),
	)

	base := ai.NewHandler(client, "openrouter/auto")
	baselineJSONL := `{"version":"1.0","event":"effect","timestamp_ns":10,"effect":{"effect_name":"AI","op_name":"call","route":{"requested_model":"openrouter/auto","resolved_model":"retired/claude-2.0-old","resolved_provider":"Anthropic"}}}`
	replay, err := ai.NewTraceReplayHandlerFromJSONL(base, strings.NewReader(baselineJSONL))
	if err != nil {
		t.Fatalf("NewTraceReplayHandlerFromJSONL: %v", err)
	}

	_, err = replay.Call("ping")
	if err == nil {
		t.Fatal("expected error when OpenRouter returns 404 for retired resolved_model")
	}
	if calls != 1 {
		t.Fatalf("HTTP calls = %d, want 1 (no silent reroute)", calls)
	}
	warnings := replay.Warnings()
	if len(warnings) != 1 {
		t.Fatalf("warnings = %+v, want 1 structured warning", warnings)
	}
	if warnings[0].Code != ai.ReplayWarnResolvedModelUnavailable {
		t.Errorf("warning.Code = %q, want %q", warnings[0].Code, ai.ReplayWarnResolvedModelUnavailable)
	}
	if warnings[0].ResolvedModel != "retired/claude-2.0-old" {
		t.Errorf("warning.ResolvedModel = %q, want retired/claude-2.0-old", warnings[0].ResolvedModel)
	}
}
