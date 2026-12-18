package effects

import (
	"encoding/base64"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/sunholo-data/ailang/internal/ai"
	"github.com/sunholo-data/ailang/internal/eval"
)

func writeFixtures(t *testing.T, body string) string {
	t.Helper()
	p := filepath.Join(t.TempDir(), "fixtures.json")
	if err := os.WriteFile(p, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	return p
}

// #1497: text, step and image requests replay their fixtures; a miss is a
// loud typed error naming the sha256, never the default {"kind":"Wait"}.
func TestFixtureAIHandler_ReplayAndMiss(t *testing.T) {
	png := base64.StdEncoding.EncodeToString(stubPNG)
	p := writeFixtures(t, `{
	  "version": 1,
	  "fixtures": [
	    {"kind": "text", "prompt": "hello", "response": "GRIMNAR: Well met."},
	    {"kind": "text", "sha256": "`+FixtureKey("by-hash")+`", "response": "{\"kind\":\"Move\"}"},
	    {"kind": "text", "prompt": "use a tool", "response": "", "tool_calls": [{"id": "c1", "name": "lookup", "arguments": "{\"q\":1}"}]},
	    {"kind": "text", "prompt": "flaky", "error": {"code": "RateLimit", "message": "slow down", "retryable": true}},
	    {"kind": "image", "prompt": "a red cube", "base64": "`+png+`", "mime_type": "image/png"}
	  ]
	}`)
	f, err := LoadStubFixtures(p)
	if err != nil {
		t.Fatal(err)
	}
	h := NewFixtureAIHandler(f)

	if got, err := h.Call("hello"); err != nil || got != "GRIMNAR: Well met." {
		t.Fatalf("Call: %q %v", got, err)
	}
	if got, err := h.CallJson("by-hash", `{"type":"object"}`); err != nil || got != `{"kind":"Move"}` {
		t.Fatalf("CallJson by sha256: %q %v", got, err)
	}
	resp, err := h.Step("m", []ai.Message{{Role: "user", Content: "first"}, {Role: "user", Content: "use a tool"}}, nil)
	if err != nil || resp.FinishReason != "tool_calls" || len(resp.ToolCalls) != 1 || resp.ToolCalls[0].Name != "lookup" {
		t.Fatalf("Step: %+v %v", resp, err)
	}
	_, err = h.Call("flaky")
	var aiErr *ai.AIError
	if !errors.As(err, &aiErr) || aiErr.Code != "RateLimit" || !aiErr.Retryable {
		t.Fatalf("error fixture: %v", err)
	}
	if got, err := h.CallImageBase64("a red cube", ""); err != nil || !strings.Contains(got, png) || !strings.Contains(got, `"mime_type":"image/png"`) {
		t.Fatalf("CallImageBase64: %q %v", got, err)
	}
	out := filepath.Join(t.TempDir(), "sub", "cube.png")
	if _, err := h.CallImage("a red cube", out, ""); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(out); string(b) != string(stubPNG) {
		t.Fatal("CallImage wrote the wrong bytes")
	}

	// Misses: every op, never the default stub response.
	_, err = h.Call("unknown prompt")
	if !errors.As(err, &aiErr) || !strings.Contains(err.Error(), "E_AI_STUB_FIXTURE_MISS") ||
		!strings.Contains(err.Error(), FixtureKey("unknown prompt")) {
		t.Fatalf("text miss: %v", err)
	}
	if _, err := h.CallImageBase64("hello", ""); err == nil || !strings.Contains(err.Error(), "no image fixture") {
		t.Fatalf("kinds are separate key spaces: %v", err)
	}
	if _, err := h.Step("m", []ai.Message{{Role: "user", Content: "nope"}}, nil); err == nil {
		t.Fatal("step miss must fail")
	}
	if _, err := h.StepWithStream("m", nil, nil, nil, nil); err == nil {
		t.Fatal("stream miss must fail")
	}
}

// The miss reaches AILANG as Err(AIError) through the Result ops.
func TestFixtureAIHandler_MissThroughCallResult(t *testing.T) {
	f, err := LoadStubFixtures(writeFixtures(t, `{"version":1,"fixtures":[]}`))
	if err != nil {
		t.Fatal(err)
	}
	ctx := NewEffContext(nil)
	ctx.AI = NewAIContext(NewFixtureAIHandler(f))
	v, err := aiCallResult(ctx, []eval.Value{&eval.StringValue{Value: "x"}})
	if err != nil {
		t.Fatal(err)
	}
	tv, ok := v.(*eval.TaggedValue)
	if !ok || tv.CtorName != "Err" {
		t.Fatalf("want Err, got %v", v)
	}
	rec := tv.Fields[0].(*eval.RecordValue)
	if msg := rec.Fields["message"].(*eval.StringValue).Value; !strings.Contains(msg, "E_AI_STUB_FIXTURE_MISS") {
		t.Fatalf("message: %s", msg)
	}
}

func TestLoadStubFixtures_Rejects(t *testing.T) {
	cases := map[string]string{
		"bad version":                    `{"version":2,"fixtures":[]}`,
		"unknown field":                  `{"version":1,"fixtures":[{"kind":"text","prompt":"a","response":"b","extra":1}]}`,
		"unknown kind":                   `{"version":1,"fixtures":[{"kind":"video","prompt":"a"}]}`,
		"no key":                         `{"version":1,"fixtures":[{"kind":"text","response":"b"}]}`,
		"both keys":                      `{"version":1,"fixtures":[{"kind":"text","prompt":"a","sha256":"` + FixtureKey("a") + `","response":"b"}]}`,
		"bad sha":                        `{"version":1,"fixtures":[{"kind":"text","sha256":"ABC","response":"b"}]}`,
		"no response":                    `{"version":1,"fixtures":[{"kind":"text","prompt":"a"}]}`,
		"bad base64":                     `{"version":1,"fixtures":[{"kind":"image","prompt":"a","base64":"!!","mime_type":"image/png"}]}`,
		"image no mime":                  `{"version":1,"fixtures":[{"kind":"image","prompt":"a","base64":"AAAA"}]}`,
		"duplicate":                      `{"version":1,"fixtures":[{"kind":"text","prompt":"a","response":"1"},{"kind":"text","sha256":"` + FixtureKey("a") + `","response":"2"}]}`,
		"error no code":                  `{"version":1,"fixtures":[{"kind":"text","prompt":"a","error":{"message":"m"}}]}`,
		"error+response":                 `{"version":1,"fixtures":[{"kind":"text","prompt":"a","response":"r","error":{"code":"Timeout"}}]}`,
		"not json":                       `{`,
		"bad finish_reason":              `{"version":1,"fixtures":[{"kind":"text","prompt":"a","response":"b","finish_reason":"max_tokens"}]}`,
		"finish_reason on image":         `{"version":1,"fixtures":[{"kind":"image","prompt":"a","base64":"AAAA","mime_type":"image/png","finish_reason":"stop"}]}`,
		"finish_reason on speech":        `{"version":1,"fixtures":[{"kind":"speech","request":{"text":"hi","voice":"Kore","style":""},"pcm_base64":"AAAA","finish_reason":"stop"}]}`,
		"finish_reason on media":         `{"version":1,"fixtures":[{"kind":"media","prompt":"a","response":"b","finish_reason":"length"}]}`,
		"finish_reason on error":         `{"version":1,"fixtures":[{"kind":"text","prompt":"a","finish_reason":"error","error":{"code":"Timeout"}}]}`,
		"negative input_tokens":          `{"version":1,"fixtures":[{"kind":"text","prompt":"a","response":"b","input_tokens":-1}]}`,
		"negative output_tokens":         `{"version":1,"fixtures":[{"kind":"text","prompt":"a","response":"b","output_tokens":-1}]}`,
		"negative cache_read_tokens":     `{"version":1,"fixtures":[{"kind":"text","prompt":"a","response":"b","cache_read_input_tokens":-1}]}`,
		"negative cache_creation_tokens": `{"version":1,"fixtures":[{"kind":"text","prompt":"a","response":"b","cache_creation_input_tokens":-1}]}`,
		"tokens on image":                `{"version":1,"fixtures":[{"kind":"image","prompt":"a","base64":"AAAA","mime_type":"image/png","input_tokens":10}]}`,
		"tokens on speech":               `{"version":1,"fixtures":[{"kind":"speech","request":{"text":"hi","voice":"Kore","style":""},"pcm_base64":"AAAA","output_tokens":5}]}`,
		"tokens on error":                `{"version":1,"fixtures":[{"kind":"text","prompt":"a","input_tokens":10,"error":{"code":"Timeout"}}]}`,
		"cache tokens on media":          `{"version":1,"fixtures":[{"kind":"media","prompt":"a","response":"b","cache_read_input_tokens":10}]}`,
	}
	for name, body := range cases {
		if _, err := LoadStubFixtures(writeFixtures(t, body)); err == nil {
			t.Errorf("%s: want a load error", name)
		}
	}
	if _, err := LoadStubFixtures(filepath.Join(t.TempDir(), "missing.json")); err == nil {
		t.Error("missing file: want an error")
	}
}

func TestFixtureAIHandler_FinishReasonAndTokens(t *testing.T) {
	p := writeFixtures(t, `{
	  "version": 1,
	  "fixtures": [
	    {
	      "kind": "text",
	      "prompt": "long essay",
	      "response": "{\"half\":",
	      "finish_reason": "length",
	      "input_tokens": 420,
	      "output_tokens": 159,
	      "cache_read_input_tokens": 100,
	      "cache_creation_input_tokens": 50
	    },
	    {
	      "kind": "text",
	      "prompt": "err finish",
	      "response": "",
	      "finish_reason": "error"
	    },
	    {
	      "kind": "text",
	      "prompt": "tool truncated",
	      "response": "partial",
	      "tool_calls": [{"id": "c1", "name": "lookup", "arguments": "{}"}],
	      "finish_reason": "length"
	    },
	    {
	      "kind": "text",
	      "prompt": "default stop",
	      "response": "done"
	    }
	  ]
	}`)
	f, err := LoadStubFixtures(p)
	if err != nil {
		t.Fatal(err)
	}
	h := NewFixtureAIHandler(f)

	// Step replays finish_reason and all token/cache counts.
	resp, err := h.Step("m", []ai.Message{{Role: "user", Content: "long essay"}}, nil)
	if err != nil {
		t.Fatalf("Step: %v", err)
	}
	if resp.FinishReason != "length" || resp.Text != `{"half":` {
		t.Fatalf("Step finish/text = %q / %q", resp.FinishReason, resp.Text)
	}
	if resp.InputTokens != 420 || resp.OutputTokens != 159 || resp.TotalTokens != 579 ||
		resp.CacheReadInputTokens != 100 || resp.CacheCreationInputTokens != 50 {
		t.Fatalf("Step tokens = %+v", resp)
	}

	// StepWithStream replays the same response and emits populated StreamUsage.
	var gotDelta string
	var gotUsage ai.StreamUsage
	var sawUsage bool
	sresp, err := h.StepWithStream("m", []ai.Message{{Role: "user", Content: "long essay"}}, nil, nil, func(ch ai.StreamChunk) {
		switch c := ch.(type) {
		case ai.StreamContentDelta:
			gotDelta += c.Text
		case ai.StreamUsage:
			gotUsage = c
			sawUsage = true
		}
	})
	if err != nil {
		t.Fatalf("StepWithStream: %v", err)
	}
	if sresp.FinishReason != "length" || gotDelta != `{"half":` || !sawUsage {
		t.Fatalf("StepWithStream: resp=%+v delta=%q sawUsage=%v", sresp, gotDelta, sawUsage)
	}
	if gotUsage.InputTokens != 420 || gotUsage.OutputTokens != 159 ||
		gotUsage.CacheReadInputTokens != 100 || gotUsage.CacheCreationInputTokens != 50 {
		t.Fatalf("StreamUsage = %+v", gotUsage)
	}

	// Explicit finish_reason "error" and override on tool_calls.
	errResp, err := h.Step("m", []ai.Message{{Role: "user", Content: "err finish"}}, nil)
	if err != nil || errResp.FinishReason != "error" {
		t.Fatalf("err finish: %+v %v", errResp, err)
	}
	tcResp, err := h.Step("m", []ai.Message{{Role: "user", Content: "tool truncated"}}, nil)
	if err != nil || tcResp.FinishReason != "length" || len(tcResp.ToolCalls) != 1 {
		t.Fatalf("tool truncated: %+v %v", tcResp, err)
	}

	// Backward compatibility: omitted finish_reason defaults to "stop" and zero tokens.
	defResp, err := h.Step("m", []ai.Message{{Role: "user", Content: "default stop"}}, nil)
	if err != nil || defResp.FinishReason != "stop" || defResp.TotalTokens != 0 {
		t.Fatalf("default stop: %+v %v", defResp, err)
	}
}
