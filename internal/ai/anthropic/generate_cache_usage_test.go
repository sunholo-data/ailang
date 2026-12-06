package anthropic

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/sunholo-data/ailang/internal/ai"
)

// Generate must return a cache-INCLUSIVE prompt count plus both cache buckets,
// like every other provider. Anthropic's usage.input_tokens is only the uncached
// remainder, so passing it through alone made a 36K-token cached prompt read as
// a few hundred tokens and priced the cache write at $0 (2026-12-03).
func TestGenerate_UsageIsCacheInclusive(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"id":"msg_1","type":"message","role":"assistant",
			"content":[{"type":"text","text":"ok"}],"model":"claude-opus-5-5","stop_reason":"end_turn",
			"usage":{"input_tokens":212,"cache_read_input_tokens":30000,"cache_creation_input_tokens":6000,"output_tokens":50}}`))
	}))
	defer srv.Close()

	resp, err := NewClient("test-key", WithBaseURL(srv.URL)).Generate(context.Background(),
		&ai.Request{Model: "claude-opus-5-5", UserPrompt: "hi", MaxTokens: 64})
	if err != nil {
		t.Fatalf("Generate: %v", err)
	}
	if resp.InputTokens != 36212 {
		t.Errorf("InputTokens = %d, want 36212 (212 fresh + 30000 read + 6000 written)", resp.InputTokens)
	}
	if resp.CacheReadInputTokens != 30000 || resp.CacheCreationInputTokens != 6000 {
		t.Errorf("cache read/write = %d/%d, want 30000/6000", resp.CacheReadInputTokens, resp.CacheCreationInputTokens)
	}
	if resp.TotalTokens != 36262 {
		t.Errorf("TotalTokens = %d, want 36262", resp.TotalTokens)
	}
}
