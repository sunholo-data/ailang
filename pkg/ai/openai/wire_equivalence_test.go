package openai

import (
	"encoding/json"
	"os"
	"strings"
	"testing"

	"github.com/sunholo-data/ailang/pkg/ai"
)

type wireEquivalenceFixtures struct {
	ResponsesCompleted json.RawMessage `json:"responses_completed"`
	ResponsesRefusal   json.RawMessage `json:"responses_refusal"`
	ChatCompleted      json.RawMessage `json:"chat_completed"`
	ChatHermesText     string          `json:"chat_hermes_text"`
	ChatRefusal        json.RawMessage `json:"chat_refusal"`
}

func loadWireEquivalenceFixtures(t *testing.T) wireEquivalenceFixtures {
	t.Helper()
	raw, err := os.ReadFile("testdata/wire_equivalence.json")
	if err != nil {
		t.Fatalf("read fixture: %v", err)
	}
	var f wireEquivalenceFixtures
	if err := json.Unmarshal(raw, &f); err != nil {
		t.Fatalf("unmarshal fixture: %v", err)
	}
	return f
}

func unwrapResponsesEvent(t *testing.T, event json.RawMessage) json.RawMessage {
	t.Helper()
	var env struct {
		Response json.RawMessage `json:"response"`
	}
	if err := json.Unmarshal(event, &env); err != nil {
		t.Fatalf("unmarshal responses event: %v", err)
	}
	return env.Response
}

func TestWireEquivalence_ResponsesCompleted(t *testing.T) {
	f := loadWireEquivalenceFixtures(t)
	resp, aiErr := ParseResponsesStepResponse(unwrapResponsesEvent(t, f.ResponsesCompleted), "gpt-6-luna")
	if aiErr != nil {
		t.Fatalf("ParseResponsesStepResponse: %v", aiErr)
	}
	if resp.Text != "ok" || resp.FinishReason != "tool_calls" {
		t.Fatalf("text/finish mismatch: text=%q finish=%q", resp.Text, resp.FinishReason)
	}
	if resp.InputTokens != 9 || resp.CacheReadInputTokens != 4 || resp.ReasonTokens != 5 || resp.OutputTokens != 2 {
		t.Fatalf("usage mismatch: in=%d cached=%d reason=%d out=%d",
			resp.InputTokens, resp.CacheReadInputTokens, resp.ReasonTokens, resp.OutputTokens)
	}
	if len(resp.ToolCalls) != 1 || resp.ToolCalls[0].ID != "call_1" || resp.ToolCalls[0].Name != "read" {
		t.Fatalf("tool calls mismatch: %+v", resp.ToolCalls)
	}
	if len(resp.ReasoningItems) != 1 || !strings.Contains(string(resp.ReasoningItems[0]), "enc_abc") {
		t.Fatalf("reasoning items missing encrypted_content: %s", resp.ReasoningItems)
	}
}

func TestWireEquivalence_ResponsesRefusal(t *testing.T) {
	f := loadWireEquivalenceFixtures(t)
	_, aiErr := ParseResponsesStepResponse(unwrapResponsesEvent(t, f.ResponsesRefusal), "gpt-6-luna")
	if aiErr == nil {
		t.Fatal("expected non-retryable refusal error")
	}
	if aiErr.Retryable || !strings.Contains(aiErr.Message, "cannot comply") || !strings.Contains(aiErr.Message, "refused") {
		t.Fatalf("unexpected refusal error: %+v", aiErr)
	}
}

func TestWireEquivalence_ChatCompletedAndRefusal(t *testing.T) {
	f := loadWireEquivalenceFixtures(t)
	resp, aiErr := ParseChatStepResponse(f.ChatCompleted, "deepseek-reasoner")
	if aiErr != nil {
		t.Fatalf("ParseChatStepResponse: %v", aiErr)
	}
	if resp.Text != "done" || resp.Reasoning != "hmm" || resp.FinishReason != "stop" {
		t.Fatalf("chat body mismatch: %+v", resp)
	}
	if resp.InputTokens != 10 || resp.CacheReadInputTokens != 4 || resp.ReasonTokens != 6 || resp.OutputTokens != 3 {
		t.Fatalf("chat usage mismatch: in=%d cached=%d reason=%d out=%d",
			resp.InputTokens, resp.CacheReadInputTokens, resp.ReasonTokens, resp.OutputTokens)
	}

	_, refErr := ParseChatStepResponse(f.ChatRefusal, "gpt-4o")
	if refErr == nil || refErr.Retryable || !strings.Contains(refErr.Message, "refused") {
		t.Fatalf("unexpected chat refusal error: %+v", refErr)
	}
}

func TestWireEquivalence_HermesToolCallRecovery(t *testing.T) {
	f := loadWireEquivalenceFixtures(t)
	calls := ExtractHermesToolCalls(f.ChatHermesText)
	if len(calls) != 2 {
		t.Fatalf("expected 2 recovered calls (malformed skipped), got %d: %+v", len(calls), calls)
	}
	if calls[0].Name != "read" || !strings.Contains(calls[0].Arguments, "a.ail") {
		t.Fatalf("first call mismatch: %+v", calls[0])
	}
	if calls[1].Name != "ls" || calls[1].Arguments != "{}" {
		t.Fatalf("second call mismatch: %+v", calls[1])
	}
}

func TestWireEquivalence_ResponsesRequestShape(t *testing.T) {
	req := &ai.Request{
		Model: "gpt-6-luna",
		Messages: []ai.Message{
			{Role: "system", Content: "Be brief."},
			{Role: "user", Content: "hi"},
		},
		Tools: []ai.ToolSchema{{Name: "read", Description: "d", Parameters: `{"type":"object"}`}},
	}
	built, aiErr := BuildResponsesStepRequest(req, ai.ReasoningDecision{}, true)
	if aiErr != nil {
		t.Fatalf("BuildResponsesStepRequest: %v", aiErr)
	}
	raw, err := json.Marshal(built)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	s := string(raw)
	// Go encodes system prompts as role:"developer" input messages (whereas
	// sunholo/openai_responses/wire.ail uses top-level "instructions"); both are
	// accepted by OpenAI's /v1/responses API.
	for _, want := range []string{`"stream":true`, `"store":false`, `"include":["reasoning.encrypted_content"]`, `"role":"developer"`, `"Be brief."`} {
		if !strings.Contains(s, want) {
			t.Fatalf("request JSON missing %s: %s", want, s)
		}
	}
}
