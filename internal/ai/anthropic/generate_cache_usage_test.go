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

// Parity test: the exact same Anthropic usage block (212 uncached + 30000 cache
// read + 6000 cache creation, 50 output) must yield the same cache-INCLUSIVE
// InputTokens and TotalTokens across Generate, Step, and StreamStep.
func TestUsageCacheInclusive_ParityAcrossGenerateStepAndStreamStep(t *testing.T) {
	const (
		wantInput       = 36212 // 212 + 30000 + 6000
		wantCacheRead   = 30000
		wantCacheCreate = 6000
		wantOutput      = 50
		wantTotal       = 36262 // 36212 + 50
	)

	jsonReply := `{"id":"msg_1","type":"message","role":"assistant",` +
		`"content":[{"type":"text","text":"ok"}],"model":"claude-opus-5-5","stop_reason":"end_turn",` +
		`"usage":{"input_tokens":212,"cache_read_input_tokens":30000,"cache_creation_input_tokens":6000,"output_tokens":50}}`

	sseReply := "" +
		"event: message_start\n" +
		`data: {"type":"message_start","message":{"id":"msg_1","model":"claude-opus-5-5","role":"assistant","content":[],"stop_reason":null,"usage":{"input_tokens":212,"output_tokens":1,"cache_read_input_tokens":30000,"cache_creation_input_tokens":6000}}}` + "\n\n" +
		"event: content_block_start\n" +
		`data: {"type":"content_block_start","index":0,"content_block":{"type":"text","text":""}}` + "\n\n" +
		"event: content_block_delta\n" +
		`data: {"type":"content_block_delta","index":0,"delta":{"type":"text_delta","text":"ok"}}` + "\n\n" +
		"event: content_block_stop\n" +
		`data: {"type":"content_block_stop","index":0}` + "\n\n" +
		"event: message_delta\n" +
		`data: {"type":"message_delta","delta":{"stop_reason":"end_turn","stop_sequence":null},"usage":{"input_tokens":212,"output_tokens":50,"cache_read_input_tokens":30000,"cache_creation_input_tokens":6000}}` + "\n\n" +
		"event: message_stop\n" +
		`data: {"type":"message_stop"}` + "\n\n"

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Accept") == "text/event-stream" {
			w.Header().Set("Content-Type", "text/event-stream")
			_, _ = w.Write([]byte(sseReply))
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(jsonReply))
	}))
	defer srv.Close()

	client := NewClient("test-key", WithBaseURL(srv.URL))

	genResp, err := client.Generate(context.Background(), &ai.Request{
		Model: "claude-opus-5-5", UserPrompt: "hi", MaxTokens: 64,
	})
	if err != nil {
		t.Fatalf("Generate: %v", err)
	}

	stepResp, err := client.Step(context.Background(), &ai.Request{
		Model: "claude-opus-5-5", Messages: []ai.Message{{Role: "user", Content: "hi"}}, MaxTokens: 64,
	})
	if err != nil {
		t.Fatalf("Step: %v", err)
	}

	var streamUsage *ai.StreamUsage
	streamResp, err := client.StreamStep(context.Background(), &ai.Request{
		Model: "claude-opus-5-5", Messages: []ai.Message{{Role: "user", Content: "hi"}}, MaxTokens: 64,
	}, func(ch ai.StreamChunk) {
		if u, ok := ch.(ai.StreamUsage); ok {
			uCopy := u
			streamUsage = &uCopy
		}
	})
	if err != nil {
		t.Fatalf("StreamStep: %v", err)
	}

	for name, resp := range map[string]*ai.Response{
		"Generate":   genResp,
		"Step":       stepResp,
		"StreamStep": streamResp,
	} {
		if resp.InputTokens != wantInput {
			t.Errorf("%s: InputTokens = %d, want %d", name, resp.InputTokens, wantInput)
		}
		if resp.CacheReadInputTokens != wantCacheRead {
			t.Errorf("%s: CacheReadInputTokens = %d, want %d", name, resp.CacheReadInputTokens, wantCacheRead)
		}
		if resp.CacheCreationInputTokens != wantCacheCreate {
			t.Errorf("%s: CacheCreationInputTokens = %d, want %d", name, resp.CacheCreationInputTokens, wantCacheCreate)
		}
		if resp.OutputTokens != wantOutput {
			t.Errorf("%s: OutputTokens = %d, want %d", name, resp.OutputTokens, wantOutput)
		}
		if resp.TotalTokens != wantTotal {
			t.Errorf("%s: TotalTokens = %d, want %d", name, resp.TotalTokens, wantTotal)
		}
	}

	if streamUsage == nil {
		t.Fatal("StreamStep did not emit a StreamUsage chunk")
	}
	if streamUsage.InputTokens != wantInput {
		t.Errorf("StreamUsage.InputTokens = %d, want %d", streamUsage.InputTokens, wantInput)
	}
}
