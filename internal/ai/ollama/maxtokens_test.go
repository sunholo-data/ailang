package ollama

import (
	"context"
	"io"
	"net/http"
	"os"
	"strings"
	"testing"

	"github.com/sunholo-data/ailang/internal/ai"
)

func TestResolveOllamaMaxTokens(t *testing.T) {
	os.Unsetenv("AILANG_OLLAMA_MAX_TOKENS")
	cases := []struct {
		name      string
		req, want int
	}{
		{"small default floored (motoko's 4096)", 4096, defaultOllamaMaxTokens},
		{"zero floored", 0, defaultOllamaMaxTokens},
		{"already above floor kept", 32768, 32768},
		{"exactly floor kept", defaultOllamaMaxTokens, defaultOllamaMaxTokens},
	}
	for _, c := range cases {
		if got := resolveOllamaMaxTokens(c.req); got != c.want {
			t.Errorf("%s: resolveOllamaMaxTokens(%d)=%d, want %d", c.name, c.req, got, c.want)
		}
	}
	// env override wins (per-model value from the registry)
	os.Setenv("AILANG_OLLAMA_MAX_TOKENS", "65536")
	defer os.Unsetenv("AILANG_OLLAMA_MAX_TOKENS")
	if got := resolveOllamaMaxTokens(4096); got != 65536 {
		t.Errorf("env override: got %d, want 65536", got)
	}
}

func TestResolveOllamaRequestMaxTokens_ExplicitBelowFloorHonored(t *testing.T) {
	os.Unsetenv("AILANG_OLLAMA_MAX_TOKENS")
	if got := resolveOllamaRequestMaxTokens(&ai.Request{MaxTokens: 4096}); got != defaultOllamaMaxTokens {
		t.Fatalf("implicit 4096 = %d, want floor %d", got, defaultOllamaMaxTokens)
	}
	if got := resolveOllamaRequestMaxTokens(&ai.Request{MaxTokens: 8192, MaxTokensExplicit: true}); got != 8192 {
		t.Fatalf("explicit 8192 = %d, want 8192 (below floor)", got)
	}
	t.Setenv("AILANG_OLLAMA_MAX_TOKENS", "20480")
	if got := resolveOllamaRequestMaxTokens(&ai.Request{MaxTokens: 8192, MaxTokensExplicit: true}); got != 20480 {
		t.Fatalf("AILANG_OLLAMA_MAX_TOKENS override = %d, want 20480", got)
	}
}

func TestOllamaStreamEnabled_CloudDefaultsOnLocalDefaultsOff(t *testing.T) {
	os.Unsetenv("AILANG_OLLAMA_V1_STREAM")
	for _, local := range []string{"ollama:qwen3.6", "qwen3.8:27b-mxfp8", "llama3.2"} {
		if ollamaStreamEnabled(local) {
			t.Errorf("unset env: local model %q must stay buffered", local)
		}
	}
	for _, cloud := range []string{"glm-5.3-flash:cloud", "ollama:kimi-k3.1-pro:cloud", "deepseek-v4-flash:0731-cloud"} {
		if !ollamaStreamEnabled(cloud) {
			t.Errorf("unset env: cloud model %q must stream automatically", cloud)
		}
	}
	t.Setenv("AILANG_OLLAMA_V1_STREAM", "0")
	if ollamaStreamEnabled("glm-5.3-flash:cloud") {
		t.Error("AILANG_OLLAMA_V1_STREAM=0 must opt cloud routes out of streaming")
	}
	t.Setenv("AILANG_OLLAMA_V1_STREAM", "1")
	if !ollamaStreamEnabled("ollama:qwen3.6") {
		t.Error("AILANG_OLLAMA_V1_STREAM=1 must opt local routes into streaming")
	}
}

func TestCloudRoute_StreamsByDefaultAndHonorsExplicitMaxTokens(t *testing.T) {
	os.Unsetenv("AILANG_OLLAMA_V1_STREAM")
	os.Unsetenv("AILANG_OLLAMA_MAX_TOKENS")
	t.Setenv("AILANG_OLLAMA_NATIVE_TOOLS", "")

	f := newFakeV1(t, func(_ *fakeV1, w http.ResponseWriter, _ *http.Request) {
		sseHeaders(w)
		sseWrite(w, reasoningChunk("concise plan"))
		sseWrite(w, fullToolChunk("call_1", "list_corpus", `{}`))
		sseWrite(w, finishChunk("tool_calls"))
		sseWrite(w, doneChunk)
	})
	t.Setenv("OLLAMA_HOST", f.srv.URL)
	c := newTestClient(t, f.srv.URL)

	req := &ai.Request{
		Model:             "glm-5.3-flash:cloud",
		MaxTokens:         8192,
		MaxTokensExplicit: true,
		Messages:          []ai.Message{{Role: "user", Content: "start"}},
		Tools:             []ai.ToolSchema{{Name: "list_corpus", Description: "list", Parameters: `{"type":"object"}`}},
	}
	resp, err := c.Step(context.Background(), req)
	if err != nil {
		t.Fatalf("cloud Step: %v", err)
	}
	body := f.capturedBody()
	if !strings.Contains(body, `"stream":true`) {
		t.Errorf("cloud route with unset AILANG_OLLAMA_V1_STREAM did not stream; body=%s", body)
	}
	if !strings.Contains(body, `"max_tokens":8192`) {
		t.Errorf("explicit max_tokens=8192 was floored; body=%s", body)
	}
	if got := f.capturedHeader("Accept"); got != "text/event-stream" {
		t.Errorf("Accept = %q, want text/event-stream", got)
	}
	if len(resp.ToolCalls) != 1 || resp.ToolCalls[0].Name != "list_corpus" {
		t.Fatalf("ToolCalls = %+v, want list_corpus", resp.ToolCalls)
	}

	// Explicit AILANG_OLLAMA_V1_STREAM=0 opts the cloud route back into buffered JSON.
	fb := newFakeV1(t, func(_ *fakeV1, w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, `{"id":"c1","object":"chat.completion","model":"glm-5.3-flash:cloud","choices":[{"index":0,"message":{"role":"assistant","content":"buffered"},"finish_reason":"stop"}]}`)
	})
	t.Setenv("AILANG_OLLAMA_V1_STREAM", "0")
	t.Setenv("OLLAMA_HOST", fb.srv.URL)
	cb := newTestClient(t, fb.srv.URL)
	respb, err := cb.Step(context.Background(), req)
	if err != nil || respb.Text != "buffered" {
		t.Fatalf("explicit 0 opt-out: resp=%+v err=%v", respb, err)
	}
	if strings.Contains(fb.capturedBody(), `"stream":true`) {
		t.Errorf("AILANG_OLLAMA_V1_STREAM=0 still sent stream:true; body=%s", fb.capturedBody())
	}
}
