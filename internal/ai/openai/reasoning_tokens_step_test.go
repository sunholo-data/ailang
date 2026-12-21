package openai

import (
	"strings"
	"testing"

	"github.com/sunholo-data/ailang/internal/ai"
)

func TestParseChatStepResponse_ReasoningTokensDisjoint(t *testing.T) {
	body := []byte(`{
		"id":"c1","object":"chat.completion","model":"gpt-5",
		"choices":[{"index":0,"message":{"role":"assistant","content":"hi"},"finish_reason":"stop"}],
		"usage":{"prompt_tokens":10,"completion_tokens":100,"total_tokens":110,"completion_tokens_details":{"reasoning_tokens":80}}
	}`)
	resp, err := ParseChatStepResponse(body, "gpt-5")
	if err != nil {
		t.Fatalf("ParseChatStepResponse: %v", err)
	}
	if resp.OutputTokens != 20 || resp.ReasonTokens != 80 {
		t.Fatalf("got OutputTokens=%d ReasonTokens=%d, want 20/80 (disjoint)", resp.OutputTokens, resp.ReasonTokens)
	}

	// Clamp at 0 when upstream reports reasoning_tokens > completion_tokens.
	clamped := []byte(`{
		"id":"c2","object":"chat.completion","model":"m",
		"choices":[{"index":0,"message":{"role":"assistant","content":"hi"},"finish_reason":"stop"}],
		"usage":{"prompt_tokens":5,"completion_tokens":10,"total_tokens":15,"completion_tokens_details":{"reasoning_tokens":25}}
	}`)
	resp, err = ParseChatStepResponse(clamped, "m")
	if err != nil {
		t.Fatalf("ParseChatStepResponse clamped: %v", err)
	}
	if resp.OutputTokens != 0 || resp.ReasonTokens != 25 {
		t.Fatalf("clamped: got OutputTokens=%d ReasonTokens=%d, want 0/25", resp.OutputTokens, resp.ReasonTokens)
	}
}

func TestParseChatStepSSEStream_ReasoningTokens(t *testing.T) {
	sse := strings.Join([]string{
		`data: {"id":"s1","object":"chat.completion.chunk","model":"gpt-5","choices":[{"index":0,"delta":{"role":"assistant","reasoning_content":"think"}}]}`,
		`data: {"id":"s1","object":"chat.completion.chunk","model":"gpt-5","choices":[{"index":0,"delta":{"content":"ok"},"finish_reason":"stop"}]}`,
		`data: {"id":"s1","object":"chat.completion.chunk","model":"gpt-5","choices":[],"usage":{"prompt_tokens":12,"completion_tokens":50,"total_tokens":62,"completion_tokens_details":{"reasoning_tokens":35}}}`,
		`data: [DONE]`,
		``,
	}, "\n")

	var usageChunks []ai.StreamUsage
	resp, err := ParseChatStepSSEStream(strings.NewReader(sse), "gpt-5", func(ch ai.StreamChunk) {
		if u, ok := ch.(ai.StreamUsage); ok {
			usageChunks = append(usageChunks, u)
		}
	})
	if err != nil {
		t.Fatalf("ParseChatStepSSEStream: %v", err)
	}
	if resp.OutputTokens != 15 || resp.ReasonTokens != 35 {
		t.Fatalf("resp: OutputTokens=%d ReasonTokens=%d, want 15/35", resp.OutputTokens, resp.ReasonTokens)
	}
	if len(usageChunks) != 1 || usageChunks[0].OutputTokens != 15 || usageChunks[0].ReasoningTokens != 35 {
		t.Fatalf("usageChunks = %+v, want [{OutputTokens:15 ReasoningTokens:35}]", usageChunks)
	}
}
