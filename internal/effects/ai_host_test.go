package effects

import (
	"bufio"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/sunholo-data/ailang/internal/ai"
	"github.com/sunholo-data/ailang/internal/eval"
)

// startMockAIHost starts a Unix domain socket NDJSON mock AI host server and
// returns its socket path. Uses a short temp dir to stay well under macOS's
// 104-byte sun_path limit.
func startMockAIHost(t *testing.T, handle func(req HostAIRequest, conn net.Conn)) string {
	t.Helper()
	dir, err := os.MkdirTemp("", "ailang-aihost-*")
	if err != nil {
		t.Fatalf("MkdirTemp: %v", err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(dir) })

	sockPath := filepath.Join(dir, "host.sock")
	ln, err := net.Listen("unix", sockPath)
	if err != nil {
		t.Fatalf("net.Listen unix %s: %v", sockPath, err)
	}
	t.Cleanup(func() { _ = ln.Close() })

	go func() {
		for {
			conn, err := ln.Accept()
			if err != nil {
				return
			}
			go func(c net.Conn) {
				defer c.Close()
				r := bufio.NewReader(c)
				line, err := r.ReadBytes('\n')
				if err != nil {
					return
				}
				var req HostAIRequest
				if err := json.Unmarshal(line, &req); err != nil {
					return
				}
				handle(req, c)
			}(conn)
		}
	}()
	return sockPath
}

func writeJSONLine(t *testing.T, conn net.Conn, v any) {
	t.Helper()
	b, err := json.Marshal(v)
	if err != nil {
		t.Errorf("marshal response: %v", err)
		return
	}
	b = append(b, '\n')
	_, _ = conn.Write(b)
}

func TestParseAIHostSocket(t *testing.T) {
	cases := []struct {
		raw     string
		want    string
		wantErr bool
	}{
		{raw: "/tmp/world.sock", want: "/tmp/world.sock"},
		{raw: "unix:///tmp/world.sock", want: "/tmp/world.sock"},
		{raw: "  unix:///var/run/ai.sock  ", want: "/var/run/ai.sock"},
		{raw: "", wantErr: true},
		{raw: "   ", wantErr: true},
		{raw: "unix://", wantErr: true},
		{raw: "http://127.0.0.1:8080", wantErr: true},
		{raw: "tcp://127.0.0.1:8080", wantErr: true},
	}
	for _, tc := range cases {
		got, err := ParseAIHostSocket(tc.raw)
		if tc.wantErr {
			if err == nil {
				t.Errorf("ParseAIHostSocket(%q): expected error, got %q", tc.raw, got)
			}
			continue
		}
		if err != nil {
			t.Errorf("ParseAIHostSocket(%q): unexpected error: %v", tc.raw, err)
			continue
		}
		if got != tc.want {
			t.Errorf("ParseAIHostSocket(%q) = %q, want %q", tc.raw, got, tc.want)
		}
	}
}

func TestHostAIHandler_CallAndCallJson(t *testing.T) {
	var seen []HostAIRequest
	sock := startMockAIHost(t, func(req HostAIRequest, conn net.Conn) {
		seen = append(seen, req)
		switch req.Op {
		case "call":
			writeJSONLine(t, conn, HostAIResponse{
				OK:        true,
				Output:    "hello:" + req.Prompt,
				TokensIn:  12,
				TokensOut: 4,
			})
		case "call_json":
			writeJSONLine(t, conn, HostAIResponse{
				OK:     true,
				Output: `{"answer":42}`,
			})
		default:
			writeJSONLine(t, conn, HostAIResponse{OK: false, ErrorCode: ai.CodeProtocolError, Error: "unexpected op"})
		}
	})

	h, err := NewHostAIHandler("unix://"+sock, WithHostAIDefaultModel("gemini-2-5-flash"))
	if err != nil {
		t.Fatalf("NewHostAIHandler: %v", err)
	}
	ctx := NewAIContext(h)

	out, err := ctx.Call("ping")
	if err != nil {
		t.Fatalf("Call: %v", err)
	}
	if out != "hello:ping" {
		t.Fatalf("Call output = %q, want %q", out, "hello:ping")
	}

	jsonOut, err := ctx.CallJson("give json", `{"type":"object"}`)
	if err != nil {
		t.Fatalf("CallJson: %v", err)
	}
	if jsonOut != `{"answer":42}` {
		t.Fatalf("CallJson output = %q", jsonOut)
	}

	if len(seen) != 2 {
		t.Fatalf("expected 2 requests, got %d", len(seen))
	}
	if seen[0].Version != AIHostProtocolVersion || seen[0].Op != "call" || seen[0].Model != "gemini-2-5-flash" || seen[0].Prompt != "ping" {
		t.Errorf("unexpected call request: %+v", seen[0])
	}
	if seen[1].Op != "call_json" || seen[1].Schema != `{"type":"object"}` {
		t.Errorf("unexpected call_json request: %+v", seen[1])
	}
}

func TestHostAIHandler_CallMediaResult(t *testing.T) {
	rawPNG := stubPNG
	rawPNGHash := sha256.Sum256(rawPNG)
	wantHash := hex.EncodeToString(rawPNGHash[:])
	rawPNGB64 := base64.StdEncoding.EncodeToString(rawPNG)

	var gotReq HostAIRequest
	sock := startMockAIHost(t, func(req HostAIRequest, conn net.Conn) {
		gotReq = req
		writeJSONLine(t, conn, HostAIResponse{
			OK:        true,
			Output:    "extracted text",
			TokensIn:  120,
			TokensOut: 30,
			Model:     "gemini-2.5-flash",
		})
	})

	h, err := NewHostAIHandler(sock, WithHostAIDefaultModel("default-model"))
	if err != nil {
		t.Fatalf("NewHostAIHandler: %v", err)
	}
	ctx := NewAIContext(h)

	media := []ai.MediaPart{
		{
			Kind:       ai.MediaKindImage,
			Source:     "data:image/png;base64," + rawPNGB64,
			Mime:       "image/png",
			Resolution: "high",
		},
		{
			Kind:   ai.MediaKindFile,
			Source: "gs://bucket/doc.pdf",
			Mime:   "application/pdf",
		},
	}

	resp, err := ctx.CallMediaResult("describe this", media, `{"model":"gemini-2.5-flash"}`)
	if err != nil {
		t.Fatalf("CallMediaResult: %v", err)
	}
	if resp.Text != "extracted text" || resp.InputTokens != 120 || resp.OutputTokens != 30 || resp.TotalTokens != 150 {
		t.Fatalf("unexpected response: %+v", resp)
	}
	if gotReq.Op != "call_media" || gotReq.Model != "gemini-2.5-flash" || gotReq.Prompt != "describe this" {
		t.Fatalf("unexpected request metadata: %+v", gotReq)
	}
	if len(gotReq.Media) != 2 {
		t.Fatalf("expected 2 media parts, got %d", len(gotReq.Media))
	}
	if gotReq.Media[0].SHA256 != wantHash || gotReq.Media[0].BytesB64 != rawPNGB64 || gotReq.Media[0].Mime != "image/png" || gotReq.Media[0].Resolution != "high" {
		t.Errorf("unexpected media[0]: %+v (want sha256=%s)", gotReq.Media[0], wantHash)
	}
	if gotReq.Media[1].Source != "gs://bucket/doc.pdf" || gotReq.Media[1].BytesB64 != "" || gotReq.Media[1].SHA256 == "" {
		t.Errorf("unexpected media[1]: %+v", gotReq.Media[1])
	}
}

func TestHostAIHandler_ImageAndSpeechOps(t *testing.T) {
	wantPCM := []byte{1, 2, 3, 4, 5, 6}
	wantPCMB64 := base64.StdEncoding.EncodeToString(wantPCM)
	pngB64 := base64.StdEncoding.EncodeToString(stubPNG)

	sock := startMockAIHost(t, func(req HostAIRequest, conn net.Conn) {
		switch req.Op {
		case "call_image", "call_image_with_refs":
			writeJSONLine(t, conn, HostAIResponse{
				OK:       true,
				Base64:   pngB64,
				MimeType: "image/png",
			})
		case "call_image_base64", "call_image_base64_with_refs":
			writeJSONLine(t, conn, HostAIResponse{
				OK:       true,
				Base64:   pngB64,
				MimeType: "image/png",
			})
		case "call_speech":
			if req.Voice != "Kore" || req.Style != "calm" {
				writeJSONLine(t, conn, HostAIResponse{OK: false, ErrorCode: ai.CodeSchemaValidation, Error: "bad voice/style"})
				return
			}
			writeJSONLine(t, conn, HostAIResponse{
				OK:        true,
				PCMBase64: wantPCMB64,
				TokensIn:  15,
				TokensOut: 210,
				Model:     "gemini-2.5-flash-preview-tts",
			})
		}
	})

	h, err := NewHostAIHandler(sock)
	if err != nil {
		t.Fatal(err)
	}
	ctx := NewAIContext(h)

	outPath := filepath.Join(t.TempDir(), "nested", "out.png")
	gotPath, err := ctx.CallImage("a cube", outPath, `{}`)
	if err != nil {
		t.Fatalf("CallImage: %v", err)
	}
	if gotPath != outPath {
		t.Fatalf("CallImage path = %q, want %q", gotPath, outPath)
	}
	diskBytes, err := os.ReadFile(outPath)
	if err != nil || string(diskBytes) != string(stubPNG) {
		t.Fatalf("written image mismatch: err=%v len=%d", err, len(diskBytes))
	}

	b64JSON, err := ctx.CallImageBase64("a cube", `{}`)
	if err != nil || !strings.Contains(b64JSON, pngB64) {
		t.Fatalf("CallImageBase64 = %q, err=%v", b64JSON, err)
	}

	refPath := filepath.Join(t.TempDir(), "ref.png")
	refs := []ai.ImagePart{{Source: pngB64, Mime: "image/png"}}
	if got, err := ctx.CallImageWithRefs("edit", refs, refPath, `{}`); err != nil || got != refPath {
		t.Fatalf("CallImageWithRefs = %q, err=%v", got, err)
	}
	if got, err := ctx.CallImageBase64WithRefs("edit", refs, `{}`); err != nil || !strings.Contains(got, pngB64) {
		t.Fatalf("CallImageBase64WithRefs = %q, err=%v", got, err)
	}

	pcm, err := ctx.CallSpeech("hello", "Kore", "calm", `{}`)
	if err != nil {
		t.Fatalf("CallSpeech: %v", err)
	}
	if string(pcm) != string(wantPCM) {
		t.Fatalf("CallSpeech PCM = %v, want %v", pcm, wantPCM)
	}

	sres, err := ctx.CallSpeechWithUsage("hello", "Kore", "calm", `{}`)
	if err != nil {
		t.Fatalf("CallSpeechWithUsage: %v", err)
	}
	if string(sres.PCM) != string(wantPCM) || sres.InputTokens != 15 || sres.OutputTokens != 210 || sres.Model != "gemini-2.5-flash-preview-tts" || sres.Voice != "Kore" {
		t.Fatalf("CallSpeechWithUsage = %+v", sres)
	}
}

func TestHostAIHandler_StepAndStreaming(t *testing.T) {
	sock := startMockAIHost(t, func(req HostAIRequest, conn net.Conn) {
		switch req.Op {
		case "step", "step_with_cache":
			writeJSONLine(t, conn, HostAIResponse{
				OK:           true,
				Output:       "calling tool",
				FinishReason: "tool_calls",
				ToolCalls:    []HostAIToolCall{{ID: "tc1", Name: "lookup", Arguments: `{"k":"v"}`}},
				TokensIn:     50,
				TokensOut:    10,
			})
		case "step_with_stream":
			writeJSONLine(t, conn, map[string]any{"chunk": "thinking_delta", "text": "hmm"})
			writeJSONLine(t, conn, map[string]any{"chunk": "content_delta", "text": "hel"})
			writeJSONLine(t, conn, map[string]any{"chunk": "content_delta", "text": "lo"})
			writeJSONLine(t, conn, map[string]any{"chunk": "usage", "tokens_in": 20, "tokens_out": 5})
			writeJSONLine(t, conn, HostAIResponse{
				OK:           true,
				Output:       "hello",
				FinishReason: "stop",
				TokensIn:     20,
				TokensOut:    5,
			})
		}
	})

	h, err := NewHostAIHandler(sock)
	if err != nil {
		t.Fatal(err)
	}
	ctx := NewAIContext(h)

	msgs := []ai.Message{{Role: "user", Content: "find k"}}
	tools := []ai.ToolSchema{{Name: "lookup", Description: "lookup key", Parameters: `{}`}}
	bps := []ai.CacheBreakpoint{{Position: "system", TTL: "ephemeral"}}

	resp, err := ctx.StepWithCache("claude-haiku-4-5", msgs, tools, bps)
	if err != nil {
		t.Fatalf("StepWithCache: %v", err)
	}
	if len(resp.ToolCalls) != 1 || resp.ToolCalls[0].Name != "lookup" || resp.FinishReason != "tool_calls" {
		t.Fatalf("unexpected step response: %+v", resp)
	}

	var gotThinking, gotContent string
	var gotUsage ai.StreamUsage
	streamResp, err := ctx.StepWithStream("claude-haiku-4-5", msgs, tools, bps, func(ch ai.StreamChunk) {
		switch c := ch.(type) {
		case ai.StreamThinkingDelta:
			gotThinking += c.Text
		case ai.StreamContentDelta:
			gotContent += c.Text
		case ai.StreamUsage:
			gotUsage = c
		}
	})
	if err != nil {
		t.Fatalf("StepWithStream: %v", err)
	}
	if streamResp.Text != "hello" || gotThinking != "hmm" || gotContent != "hello" || gotUsage.InputTokens != 20 || gotUsage.OutputTokens != 5 {
		t.Fatalf("stream mismatch: resp=%+v thinking=%q content=%q usage=%+v", streamResp, gotThinking, gotContent, gotUsage)
	}
}

func TestHostAIHandler_TypedErrorPropagation(t *testing.T) {
	retryTrue := true
	sock := startMockAIHost(t, func(req HostAIRequest, conn net.Conn) {
		if req.Prompt == "rate-limit" {
			writeJSONLine(t, conn, HostAIResponse{
				OK:        false,
				ErrorCode: ai.CodeRateLimit,
				Error:     "slow down",
				Retryable: &retryTrue,
			})
			return
		}
		writeJSONLine(t, conn, HostAIResponse{
			OK:        false,
			ErrorCode: ai.CodeModelNotAllowed,
			Error:     "model blocked by host policy",
		})
	})

	h, err := NewHostAIHandler(sock)
	if err != nil {
		t.Fatal(err)
	}

	_, err = h.Call("rate-limit")
	var aiErr *ai.AIError
	if !errors.As(err, &aiErr) {
		t.Fatalf("expected *ai.AIError, got %T: %v", err, err)
	}
	if aiErr.Code != ai.CodeRateLimit || aiErr.Message != "slow down" || !aiErr.Retryable {
		t.Fatalf("unexpected AIError: %+v", aiErr)
	}

	// Verify end-to-end through AI.callResult effect op -> Err({code, message, retryable}).
	effCtx := NewEffContext(nil)
	effCtx.Grant(NewCapability("AI"))
	effCtx.AI = NewAIContext(h)
	val, err := Call(effCtx, "AI", "callResult", []eval.Value{&eval.StringValue{Value: "blocked"}})
	if err != nil {
		t.Fatalf("AI.callResult returned Go error instead of Err(AIError): %v", err)
	}
	tagged, ok := val.(*eval.TaggedValue)
	if !ok || tagged.CtorName != "Err" || len(tagged.Fields) != 1 {
		t.Fatalf("expected Err(AIError), got %#v", val)
	}
	rec, ok := tagged.Fields[0].(*eval.RecordValue)
	if !ok {
		t.Fatalf("expected RecordValue in Err, got %T", tagged.Fields[0])
	}
	if codeVal, ok := rec.Fields["code"].(*eval.StringValue); !ok || codeVal.Value != ai.CodeModelNotAllowed {
		t.Fatalf("expected code=%q, got %#v", ai.CodeModelNotAllowed, rec.Fields["code"])
	}
	if retryVal, ok := rec.Fields["retryable"].(*eval.BoolValue); !ok || retryVal.Value {
		t.Fatalf("expected retryable=false, got %#v", rec.Fields["retryable"])
	}
}

func TestHostAIHandler_UnreachableSocketAndProtocolErrors(t *testing.T) {
	// Unreachable socket -> CodeConnectionFailed
	missingSock := filepath.Join(t.TempDir(), "does-not-exist.sock")
	h, err := NewHostAIHandler(missingSock, WithHostAITimeout(2*time.Second))
	if err != nil {
		t.Fatal(err)
	}
	_, err = h.Call("hi")
	var aiErr *ai.AIError
	if !errors.As(err, &aiErr) || aiErr.Code != ai.CodeConnectionFailed {
		t.Fatalf("unreachable socket: want CodeConnectionFailed, got %v", err)
	}

	// Malformed JSON -> CodeProtocolError
	badSock := startMockAIHost(t, func(req HostAIRequest, conn net.Conn) {
		_, _ = conn.Write([]byte("not-json\n"))
	})
	badH, err := NewHostAIHandler(badSock)
	if err != nil {
		t.Fatal(err)
	}
	_, err = badH.Call("hi")
	if !errors.As(err, &aiErr) || aiErr.Code != ai.CodeProtocolError {
		t.Fatalf("malformed JSON: want CodeProtocolError, got %v", err)
	}

	// Empty EOF -> CodeProtocolError
	eofSock := startMockAIHost(t, func(req HostAIRequest, conn net.Conn) {
		// close immediately without writing
	})
	eofH, err := NewHostAIHandler(eofSock)
	if err != nil {
		t.Fatal(err)
	}
	_, err = eofH.Call("hi")
	if !errors.As(err, &aiErr) || aiErr.Code != ai.CodeProtocolError {
		t.Fatalf("EOF: want CodeProtocolError, got %v", err)
	}
}

func TestHostAIHandler_CapabilityAndBudgetEnforcement(t *testing.T) {
	var hostCalls atomic.Int32
	sock := startMockAIHost(t, func(req HostAIRequest, conn net.Conn) {
		hostCalls.Add(1)
		writeJSONLine(t, conn, HostAIResponse{OK: true, Output: "ok"})
	})

	h, err := NewHostAIHandler(sock)
	if err != nil {
		t.Fatal(err)
	}

	// 1. Without AI capability, dispatch refuses BEFORE dialing the host.
	noCapCtx := NewEffContext(nil)
	noCapCtx.AI = NewAIContext(h)
	_, err = Call(noCapCtx, "AI", "call", []eval.Value{&eval.StringValue{Value: "hi"}})
	var capErr *CapabilityError
	if !errors.As(err, &capErr) || capErr.Effect != "AI" {
		t.Fatalf("missing cap: want CapabilityError(AI), got %v", err)
	}
	if hostCalls.Load() != 0 {
		t.Fatalf("host must not be dialed without AI capability (got %d calls)", hostCalls.Load())
	}

	// 2. With AI capability + @limit=1 budget, first call succeeds and second
	//    call fails with BudgetExhaustedError BEFORE dialing the host.
	limit := 1
	budgetCtx := NewEffContext(nil)
	budgetCtx.Grant(NewCapability("AI"))
	budgetCtx.AI = NewAIContext(h)
	budgetCtx.SetBudget(NewBudgetContext(map[string]*int{"AI": &limit}))

	val, err := Call(budgetCtx, "AI", "call", []eval.Value{&eval.StringValue{Value: "first"}})
	if err != nil {
		t.Fatalf("first budgeted call failed: %v", err)
	}
	if sv, ok := val.(*eval.StringValue); !ok || sv.Value != "ok" {
		t.Fatalf("first call = %#v, want ok", val)
	}
	if hostCalls.Load() != 1 {
		t.Fatalf("expected 1 host call, got %d", hostCalls.Load())
	}

	_, err = Call(budgetCtx, "AI", "call", []eval.Value{&eval.StringValue{Value: "second"}})
	var budgetErr *BudgetExhaustedError
	if !errors.As(err, &budgetErr) {
		t.Fatalf("second call: want BudgetExhaustedError, got %v", err)
	}
	if hostCalls.Load() != 1 {
		t.Fatalf("host must not be dialed after budget exhaustion (got %d calls)", hostCalls.Load())
	}
}
