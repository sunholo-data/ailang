package openrouter

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/sunholo-data/ailang/internal/ai"
)

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) {
	return f(r)
}

func newMockOpenRouterClient(t *testing.T, calls *int, lastBody *map[string]any) *Client {
	t.Helper()
	transport := roundTripFunc(func(r *http.Request) (*http.Response, error) {
		*calls++
		rawReq, err := io.ReadAll(r.Body)
		if err != nil {
			t.Fatalf("read request body: %v", err)
		}
		var decoded map[string]any
		if err := json.Unmarshal(rawReq, &decoded); err != nil {
			t.Fatalf("unmarshal request body: %v", err)
		}
		if lastBody != nil {
			*lastBody = decoded
		}

		if stream, _ := decoded["stream"].(bool); stream {
			sse := strings.Join([]string{
				`data: {"id":"gen-stream-1","model":"anthropic/claude-sonnet-4.5","choices":[{"index":0,"delta":{"content":"routed-stream"},"finish_reason":null}]}`,
				`data: {"id":"gen-stream-1","model":"anthropic/claude-sonnet-4.5","choices":[{"index":0,"delta":{},"finish_reason":"stop"}],"usage":{"prompt_tokens":10,"completion_tokens":4,"total_tokens":14}}`,
				`data: [DONE]`,
				"",
			}, "\n\n")
			return &http.Response{
				StatusCode: http.StatusOK,
				Header:     http.Header{"Content-Type": []string{"text/event-stream"}},
				Body:       io.NopCloser(strings.NewReader(sse)),
			}, nil
		}

		respJSON := `{
			"id": "gen-1",
			"object": "chat.completion",
			"model": "anthropic/claude-sonnet-4.5",
			"choices": [{
				"index": 0,
				"message": {"role": "assistant", "content": "{\"ok\":true}"},
				"finish_reason": "stop"
			}],
			"usage": {"prompt_tokens": 12, "completion_tokens": 5, "total_tokens": 17}
		}`
		return &http.Response{
			StatusCode: http.StatusOK,
			Header:     http.Header{"Content-Type": []string{"application/json"}},
			Body:       io.NopCloser(bytes.NewBufferString(respJSON)),
		}, nil
	})
	return NewClient("test-key",
		WithBaseURL("https://openrouter.example/api/v1"),
		WithHTTPClient(&http.Client{Transport: transport}),
	)
}

func assertRoutingRequiresRouteableError(t *testing.T, err error) {
	t.Helper()
	if err == nil {
		t.Fatal("expected ErrRoutingRequiresRouteableMode error, got nil")
	}
	if !errors.Is(err, ai.ErrRoutingRequiresRouteableMode) {
		t.Fatalf("errors.Is(%v, ai.ErrRoutingRequiresRouteableMode) = false, want true", err)
	}
	var aiErr *ai.AIError
	if !errors.As(err, &aiErr) {
		t.Fatalf("expected *ai.AIError, got %T (%v)", err, err)
	}
	if aiErr.Code != ai.CodeSchemaValidation {
		t.Errorf("AIError.Code = %q, want %q", aiErr.Code, ai.CodeSchemaValidation)
	}
	if aiErr.Retryable {
		t.Error("AIError.Retryable = true, want false")
	}
	if ai.ShouldRetry(err) {
		t.Error("ai.ShouldRetry(err) = true, want false")
	}
}

// TestHandlerModes_Generate_RejectsRoutingOnFixedMode verifies Item 1 of
// M-AI-EFFECT-MODES-FOLLOWUPS: when a request declares mode=fixed (or an
// unrecognised non-routeable mode) and carries a non-zero AIRoutingPolicy,
// OpenRouter rejects before making any HTTP call with an error matching
// errors.Is(err, ai.ErrRoutingRequiresRouteableMode).
func TestHandlerModes_Generate_RejectsRoutingOnFixedMode(t *testing.T) {
	policies := []struct {
		name   string
		mode   string
		policy *ai.AIRoutingPolicy
	}{
		{
			name:   "fixed_with_order_and_fallback",
			mode:   ai.AIModeFixed,
			policy: &ai.AIRoutingPolicy{Order: []string{"anthropic", "openai"}, AllowFallback: true},
		},
		{
			name:   "fixed_with_prefer_only",
			mode:   ai.AIModeFixed,
			policy: &ai.AIRoutingPolicy{Prefer: ai.PreferCheapest},
		},
		{
			name:   "fixed_with_require_only",
			mode:   ai.AIModeFixed,
			policy: &ai.AIRoutingPolicy{Require: []ai.AICapability{ai.CapStructuredOutputs}},
		},
		{
			name:   "fixed_with_price_cap_only",
			mode:   ai.AIModeFixed,
			policy: &ai.AIRoutingPolicy{MaxPricePerMTok: "1.25"},
		},
		{
			name:   "unknown_mode_fails_closed",
			mode:   "unknown-mode",
			policy: &ai.AIRoutingPolicy{Order: []string{"anthropic"}, AllowFallback: true},
		},
	}

	for _, tc := range policies {
		t.Run(tc.name, func(t *testing.T) {
			calls := 0
			client := newMockOpenRouterClient(t, &calls, nil)
			_, err := client.Generate(context.Background(), &ai.Request{
				Model:          "anthropic/claude-sonnet-4.5",
				UserPrompt:     "hello",
				DeclaredAIMode: tc.mode,
				Routing:        tc.policy,
			})
			assertRoutingRequiresRouteableError(t, err)
			if calls != 0 {
				t.Errorf("HTTP transport called %d times, want 0 (must fail before network I/O)", calls)
			}
		})
	}
}

// TestHandlerModes_StepAndStreamStep_RejectRoutingOnFixedMode ensures the
// defence-in-depth check covers Step and StreamStep identically to Generate.
func TestHandlerModes_StepAndStreamStep_RejectRoutingOnFixedMode(t *testing.T) {
	policy := &ai.AIRoutingPolicy{
		Order:         []string{"anthropic", "openai"},
		AllowFallback: true,
	}
	msgs := []ai.Message{{Role: "user", Content: "ping"}}

	t.Run("Step_with_messages", func(t *testing.T) {
		calls := 0
		client := newMockOpenRouterClient(t, &calls, nil)
		_, err := client.Step(context.Background(), &ai.Request{
			Model:          "anthropic/claude-sonnet-4.5",
			Messages:       msgs,
			DeclaredAIMode: ai.AIModeFixed,
			Routing:        policy,
		})
		assertRoutingRequiresRouteableError(t, err)
		if calls != 0 {
			t.Errorf("HTTP transport called %d times, want 0", calls)
		}
	})

	t.Run("Step_minimal_request", func(t *testing.T) {
		calls := 0
		client := newMockOpenRouterClient(t, &calls, nil)
		_, err := client.Step(context.Background(), &ai.Request{
			Model:          "anthropic/claude-sonnet-4.5",
			DeclaredAIMode: ai.AIModeFixed,
			Routing:        policy,
		})
		assertRoutingRequiresRouteableError(t, err)
		if calls != 0 {
			t.Errorf("HTTP transport called %d times, want 0", calls)
		}
	})

	t.Run("StreamStep", func(t *testing.T) {
		calls := 0
		chunks := 0
		client := newMockOpenRouterClient(t, &calls, nil)
		_, err := client.StreamStep(context.Background(), &ai.Request{
			Model:          "anthropic/claude-sonnet-4.5",
			Messages:       msgs,
			DeclaredAIMode: ai.AIModeFixed,
			Routing:        policy,
		}, func(ai.StreamChunk) {
			chunks++
		})
		assertRoutingRequiresRouteableError(t, err)
		if calls != 0 {
			t.Errorf("HTTP transport called %d times, want 0", calls)
		}
		if chunks != 0 {
			t.Errorf("onChunk called %d times, want 0", chunks)
		}
	})
}

// TestHandlerModes_PermittedModesAndZeroRoutingSucceed verifies that:
//   - mode=routeable and mode=replay-only permit non-zero routing policies
//   - unset DeclaredAIMode ("") permits routing (legacy/CLI back-compat)
//   - mode=fixed with nil or zero AIRoutingPolicy succeeds (even when
//     model-registry provider defaults are installed)
func TestHandlerModes_PermittedModesAndZeroRoutingSucceed(t *testing.T) {
	t.Setenv("AILANG_OPENROUTER_PROVIDER", "")
	SetProviderDefaults(map[string]map[string]any{
		"anthropic/claude-sonnet-4.5": {"sort": "throughput"},
	})
	defer SetProviderDefaults(nil)

	routedPolicy := &ai.AIRoutingPolicy{
		Order:         []string{"anthropic", "openai"},
		AllowFallback: true,
	}

	cases := []struct {
		name      string
		mode      string
		routing   *ai.AIRoutingPolicy
		expectOrd bool
	}{
		{"routeable_with_policy", ai.AIModeRouteable, routedPolicy, true},
		{"replay_only_with_policy", ai.AIModeReplayOnly, routedPolicy, true},
		{"unset_mode_back_compat", "", routedPolicy, true},
		{"fixed_with_nil_policy", ai.AIModeFixed, nil, false},
		{"fixed_with_zero_policy", ai.AIModeFixed, &ai.AIRoutingPolicy{}, false},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			calls := 0
			var body map[string]any
			client := newMockOpenRouterClient(t, &calls, &body)

			if _, err := client.Generate(context.Background(), &ai.Request{
				Model:          "anthropic/claude-sonnet-4.5",
				UserPrompt:     "hello",
				DeclaredAIMode: tc.mode,
				Routing:        tc.routing,
			}); err != nil {
				t.Fatalf("Generate() unexpected error: %v", err)
			}

			if _, err := client.Step(context.Background(), &ai.Request{
				Model:          "anthropic/claude-sonnet-4.5",
				Messages:       []ai.Message{{Role: "user", Content: "hello"}},
				DeclaredAIMode: tc.mode,
				Routing:        tc.routing,
			}); err != nil {
				t.Fatalf("Step() unexpected error: %v", err)
			}

			if _, err := client.StreamStep(context.Background(), &ai.Request{
				Model:          "anthropic/claude-sonnet-4.5",
				Messages:       []ai.Message{{Role: "user", Content: "hello"}},
				DeclaredAIMode: tc.mode,
				Routing:        tc.routing,
			}, nil); err != nil {
				t.Fatalf("StreamStep() unexpected error: %v", err)
			}

			if calls != 3 {
				t.Fatalf("HTTP calls = %d, want 3", calls)
			}
			prov, _ := body["provider"].(map[string]any)
			_, hasOrder := prov["order"]
			if hasOrder != tc.expectOrd {
				t.Errorf("wire provider.order present = %v, want %v (provider=%v)", hasOrder, tc.expectOrd, prov)
			}
		})
	}
}

// TestHandlerModes_HandlerEndToEnd_WithDeclaredAIMode exercises the full
// ai.Handler -> openrouter.Client stack with ai.WithDeclaredAIMode.
func TestHandlerModes_HandlerEndToEnd_WithDeclaredAIMode(t *testing.T) {
	policy := &ai.AIRoutingPolicy{
		Order:         []string{"anthropic"},
		AllowFallback: true,
	}
	msgs := []ai.Message{{Role: "user", Content: "hi"}}

	calls := 0
	client := newMockOpenRouterClient(t, &calls, nil)
	fixedHandler := client.NewHandler("anthropic/claude-sonnet-4.5",
		ai.WithRoutingPolicy(policy),
		ai.WithDeclaredAIMode(ai.AIModeFixed),
	)

	if _, err := fixedHandler.Call("ping"); err == nil {
		t.Fatal("Call() expected error on fixed handler with routing")
	} else {
		assertRoutingRequiresRouteableError(t, err)
	}
	if _, err := fixedHandler.CallJson("ping", ""); err == nil {
		t.Fatal("CallJson() expected error on fixed handler with routing")
	} else {
		assertRoutingRequiresRouteableError(t, err)
	}
	if _, err := fixedHandler.Step("", msgs, nil); err == nil {
		t.Fatal("Step() expected error on fixed handler with routing")
	} else {
		assertRoutingRequiresRouteableError(t, err)
	}
	if _, err := fixedHandler.StepWithStream("", msgs, nil, nil, nil); err == nil {
		t.Fatal("StepWithStream() expected error on fixed handler with routing")
	} else {
		assertRoutingRequiresRouteableError(t, err)
	}
	if calls != 0 {
		t.Fatalf("fixedHandler made %d HTTP calls, want 0", calls)
	}

	routeableHandler := client.NewHandler("anthropic/claude-sonnet-4.5",
		ai.WithRoutingPolicy(policy),
		ai.WithDeclaredAIMode(ai.AIModeRouteable),
	)
	if _, err := routeableHandler.Call("ping"); err != nil {
		t.Fatalf("routeable Call() error: %v", err)
	}
	if _, err := routeableHandler.CallJson("ping", ""); err != nil {
		t.Fatalf("routeable CallJson() error: %v", err)
	}
	if _, err := routeableHandler.Step("", msgs, nil); err != nil {
		t.Fatalf("routeable Step() error: %v", err)
	}
	if _, err := routeableHandler.StepWithStream("", msgs, nil, nil, nil); err != nil {
		t.Fatalf("routeable StepWithStream() error: %v", err)
	}
	if calls != 4 {
		t.Fatalf("routeableHandler made %d HTTP calls, want 4", calls)
	}
}
