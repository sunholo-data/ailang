//go:build !ailang_lang

package main

import (
	"bufio"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/sunholo-data/ailang/internal/ai"
	"github.com/sunholo-data/ailang/internal/effects"
	"github.com/sunholo-data/ailang/pkg/evalsuite/eval_harness"
)

// #1499: --ai-key-file is read at setup and becomes the provider credential;
// the flag beats AILANG_AI_KEY_FILE; a bad file fails before the program runs.
func TestAISetup_ResolveAuth_KeyFile(t *testing.T) {
	t.Setenv("AILANG_AI_KEY_FILE", "")
	dir := t.TempDir()
	flagFile := filepath.Join(dir, "flag.key")
	envFile := filepath.Join(dir, "env.key")
	if err := os.WriteFile(flagFile, []byte("flag-secret\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(envFile, []byte("env-secret\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	if a, err := (aiSetup{}).resolveAuth(); err != nil || a.fromKeyFile || len(a.options) != 0 {
		t.Fatalf("no flags: %+v %v", a, err)
	}
	if a, err := (aiSetup{KeyFile: flagFile}).resolveAuth(); err != nil || !a.fromKeyFile {
		t.Fatalf("flag: %+v %v", a, err)
	}
	t.Setenv("AILANG_AI_KEY_FILE", envFile)
	if a, err := (aiSetup{}).resolveAuth(); err != nil || !a.fromKeyFile {
		t.Fatalf("env: %+v %v", a, err)
	}
	if _, err := (aiSetup{KeyFile: filepath.Join(dir, "missing")}).resolveAuth(); err == nil {
		t.Fatal("missing key file must fail at setup")
	}
}

// #1499 end to end through the CLI's handler setup: the key-file credential
// reaches a Google client built on the AI Studio lane, and with --ai-no-adc
// and no key the setup fails with AuthFailed instead of picking Vertex ADC.
func TestSetupAIHandler_GoogleKeyFileAndNoADC(t *testing.T) {
	for _, v := range []string{"GOOGLE_API_KEY", "GEMINI_API_KEY", "AILANG_AI_KEY_FILE", "AILANG_AI_NO_ADC"} {
		t.Setenv(v, "")
	}
	t.Setenv("GOOGLE_CLOUD_PROJECT", "dev-project") // ADC would otherwise resolve
	t.Setenv("GOOGLE_CLOUD_LOCATION", "global")
	model := &eval_harness.ModelConfig{Provider: "google", APIName: "gemini-2.5-flash"}

	effCtx := effects.NewEffContext(nil)
	err := setupAIHandlerFromConfig(effCtx, model, "gemini-2-5-flash", nil, nil, aiAuth{})
	if err != nil {
		t.Fatalf("control (ADC lane): %v", err)
	}

	noADC, err := (aiSetup{NoADC: true}).resolveAuth()
	if err != nil {
		t.Fatal(err)
	}
	err = setupAIHandlerFromConfig(effects.NewEffContext(nil), model, "gemini-2-5-flash", nil, nil, noADC)
	var aiErr *ai.AIError
	if !errors.As(err, &aiErr) || aiErr.Code != ai.CodeAuthFailed {
		t.Fatalf("--ai-no-adc without a key: want AuthFailed, got %v", err)
	}

	keyFile := filepath.Join(t.TempDir(), "gemini.key")
	if err := os.WriteFile(keyFile, []byte("file-secret-1499\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	withKey, err := (aiSetup{NoADC: true, KeyFile: keyFile}).resolveAuth()
	if err != nil {
		t.Fatal(err)
	}
	if err := setupAIHandlerFromConfig(effects.NewEffContext(nil), model, "gemini-2-5-flash", nil, nil, withKey); err != nil {
		t.Fatalf("--ai-no-adc + --ai-key-file: %v", err)
	}
}

// #2604: when ambient ADC is available (GOOGLE_CLOUD_PROJECT set), an explicit
// GOOGLE_API_KEY or GEMINI_API_KEY wins by default and announces the exact
// auth source; unsetting both falls back to Vertex AI (ADC).
func TestSetupAIHandler_GoogleAPIKeyBeatsAmbientADC(t *testing.T) {
	for _, v := range []string{"GOOGLE_API_KEY", "GEMINI_API_KEY", "AILANG_AI_KEY_FILE", "AILANG_AI_NO_ADC"} {
		t.Setenv(v, "")
	}
	t.Setenv("GOOGLE_CLOUD_PROJECT", "dev-project")
	t.Setenv("GOOGLE_CLOUD_LOCATION", "global")
	model := &eval_harness.ModelConfig{Provider: "google", APIName: "gemini-2.5-flash"}

	capture := func(t *testing.T, fn func() error) string {
		t.Helper()
		orig := os.Stderr
		r, w, err := os.Pipe()
		if err != nil {
			t.Fatal(err)
		}
		os.Stderr = w
		callErr := fn()
		_ = w.Close()
		os.Stderr = orig
		out, readErr := io.ReadAll(r)
		_ = r.Close()
		if callErr != nil {
			t.Fatalf("setupAIHandlerFromConfig: %v", callErr)
		}
		if readErr != nil {
			t.Fatal(readErr)
		}
		return string(out)
	}

	// GOOGLE_API_KEY wins over ambient ADC.
	t.Setenv("GOOGLE_API_KEY", "goog-secret-2604")
	got := capture(t, func() error {
		return setupAIHandlerFromConfig(effects.NewEffContext(nil), model, "gemini-2-5-flash", nil, nil, aiAuth{})
	})
	if !strings.Contains(got, "AI: Using Google AI Studio (GOOGLE_API_KEY)") {
		t.Fatalf("GOOGLE_API_KEY set: stderr = %q, want AI Studio (GOOGLE_API_KEY)", got)
	}

	// GEMINI_API_KEY wins over ambient ADC when GOOGLE_API_KEY is unset.
	t.Setenv("GOOGLE_API_KEY", "")
	t.Setenv("GEMINI_API_KEY", "gem-secret-2604")
	got = capture(t, func() error {
		return setupAIHandlerFromConfig(effects.NewEffContext(nil), model, "gemini-2-5-flash", nil, nil, aiAuth{})
	})
	if !strings.Contains(got, "AI: Using Google AI Studio (GEMINI_API_KEY)") {
		t.Fatalf("GEMINI_API_KEY set: stderr = %q, want AI Studio (GEMINI_API_KEY)", got)
	}

	// Neither key set: falls back to Vertex AI (ADC).
	t.Setenv("GEMINI_API_KEY", "")
	got = capture(t, func() error {
		return setupAIHandlerFromConfig(effects.NewEffContext(nil), model, "gemini-2-5-flash", nil, nil, aiAuth{})
	})
	if !strings.Contains(got, "AI: Using Vertex AI (ADC)") {
		t.Fatalf("no key set: stderr = %q, want Vertex AI (ADC)", got)
	}
}

// A key file for a lane that takes no key is refused, not silently ignored.
func TestSetupAIHandler_KeyFileRefusedForKeylessLane(t *testing.T) {
	t.Setenv("AILANG_AI_KEY_FILE", "")
	keyFile := filepath.Join(t.TempDir(), "k")
	if err := os.WriteFile(keyFile, []byte("k\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	a, err := (aiSetup{KeyFile: keyFile}).resolveAuth()
	if err != nil {
		t.Fatal(err)
	}
	// Ollama is the local lane: the check fires before any daemon probe.
	model := &eval_harness.ModelConfig{Provider: "ollama", APIName: "m"}
	err = setupAIHandlerFromConfig(effects.NewEffContext(nil), model, "m", nil, nil, a)
	if err == nil || !strings.Contains(err.Error(), "--ai-key-file") {
		t.Fatalf("want a --ai-key-file refusal for the local lane, got %v", err)
	}
}

// #1497: --ai-stub-fixtures swaps the stub for the fixture replayer, needs
// --ai-stub, and a broken file fails setup.
func TestSetupAIHandler_StubFixtures(t *testing.T) {
	good := filepath.Join(t.TempDir(), "fx.json")
	if err := os.WriteFile(good, []byte(`{"version":1,"fixtures":[{"kind":"text","prompt":"hi","response":"yo"}]}`), 0o600); err != nil {
		t.Fatal(err)
	}
	effCtx := effects.NewEffContext(nil)
	if err := setupAIHandler(effCtx, aiSetup{Stub: true, StubFixtures: good}, nil, nil); err != nil {
		t.Fatal(err)
	}
	if got, err := effCtx.AI.Call("hi"); err != nil || got != "yo" {
		t.Fatalf("fixture replay: %q %v", got, err)
	}
	if _, err := effCtx.AI.Call("unrecorded"); err == nil {
		t.Fatal("a fixture miss must not fall back to the default stub")
	}
	if err := setupAIHandler(effects.NewEffContext(nil), aiSetup{StubFixtures: good}, nil, nil); err == nil {
		t.Fatal("--ai-stub-fixtures without --ai-stub must be refused")
	}
	bad := filepath.Join(t.TempDir(), "bad.json")
	if err := os.WriteFile(bad, []byte(`{"version":9}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := setupAIHandler(effects.NewEffContext(nil), aiSetup{Stub: true, StubFixtures: bad}, nil, nil); err == nil {
		t.Fatal("an invalid fixture file must fail setup")
	}
}

func TestSetupAIHandler_AIHost(t *testing.T) {
	// Clear every provider key & ADC env so we prove --ai-host requires zero
	// credentials or ADC inside the interpreter.
	for _, v := range []string{
		"GOOGLE_API_KEY", "GEMINI_API_KEY", "OPENAI_API_KEY", "ANTHROPIC_API_KEY",
		"OPENROUTER_API_KEY", "AILANG_AI_KEY_FILE", "AILANG_AI_NO_ADC", "AILANG_AI_HOST",
	} {
		t.Setenv(v, "")
	}

	dir, err := os.MkdirTemp("", "ailang-cmd-aihost-*")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(dir) })
	sock := filepath.Join(dir, "host.sock")
	ln, err := net.Listen("unix", sock)
	if err != nil {
		t.Fatalf("listen unix: %v", err)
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
				line, err := bufio.NewReader(c).ReadBytes('\n')
				if err != nil {
					return
				}
				var req effects.HostAIRequest
				if err := json.Unmarshal(line, &req); err != nil {
					return
				}
				resp, _ := json.Marshal(effects.HostAIResponse{
					OK:     true,
					Output: "host:" + req.Model + ":" + req.Prompt,
				})
				_, _ = c.Write(append(resp, '\n'))
			}(conn)
		}
	}()

	// 1. Flag --ai-host + optional --ai model hint works with zero API keys.
	effCtx := effects.NewEffContext(nil)
	if err := prepareRunAIHandler(effCtx, aiSetup{Host: "unix://" + sock, Model: "gemini-2-5-flash"}, nil, nil); err != nil {
		t.Fatalf("prepareRunAIHandler(--ai-host): %v", err)
	}
	got, err := effCtx.AI.Call("hello")
	if err != nil || got != "host:gemini-2-5-flash:hello" {
		t.Fatalf("Call via --ai-host = %q, err=%v", got, err)
	}

	// 2. AILANG_AI_HOST env var fallback works when --ai-host flag is omitted.
	t.Setenv("AILANG_AI_HOST", sock)
	envCtx := effects.NewEffContext(nil)
	if err := prepareRunAIHandler(envCtx, aiSetup{}, nil, nil); err != nil {
		t.Fatalf("prepareRunAIHandler(AILANG_AI_HOST): %v", err)
	}
	got, err = envCtx.AI.Call("via-env")
	if err != nil || got != "host::via-env" {
		t.Fatalf("Call via AILANG_AI_HOST = %q, err=%v", got, err)
	}
	t.Setenv("AILANG_AI_HOST", "")

	// 3. Conflicting flags must fail closed.
	conflicts := []struct {
		name string
		cfg  aiSetup
		want string
	}{
		{name: "stub", cfg: aiSetup{Host: sock, Stub: true}, want: "--ai-stub"},
		{name: "stub-fixtures", cfg: aiSetup{Host: sock, StubFixtures: "fx.json"}, want: "--ai-stub-fixtures"},
		{name: "key-file", cfg: aiSetup{Host: sock, KeyFile: "k.txt"}, want: "--ai-key-file"},
		{name: "no-adc", cfg: aiSetup{Host: sock, NoADC: true}, want: "--ai-no-adc"},
		{name: "max-tokens", cfg: aiSetup{Host: sock, MaxTokens: 4096}, want: "--ai-max-tokens"},
		{name: "bad-scheme", cfg: aiSetup{Host: "http://127.0.0.1:9999"}, want: "unsupported scheme"},
	}
	for _, tc := range conflicts {
		t.Run(tc.name, func(t *testing.T) {
			err := prepareRunAIHandler(effects.NewEffContext(nil), tc.cfg, nil, nil)
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("conflict %s: want error containing %q, got %v", tc.name, tc.want, err)
			}
		})
	}
}

func TestPrepareRunAIHandler_OllamaCloudStreamsAndCapsMaxTokens(t *testing.T) {
	os.Unsetenv("AILANG_OLLAMA_V1_STREAM")
	os.Unsetenv("AILANG_OLLAMA_MAX_TOKENS")
	t.Setenv("AILANG_AI_MAX_TOKENS", "")

	var capturedBody string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/api/tags" {
			w.Header().Set("Content-Type", "application/json")
			_, _ = io.WriteString(w, `{"models":[]}`)
			return
		}
		b, _ := io.ReadAll(r.Body)
		capturedBody = string(b)
		w.Header().Set("Content-Type", "text/event-stream")
		_, _ = io.WriteString(w, "data: {\"id\":\"c1\",\"object\":\"chat.completion.chunk\",\"model\":\"glm-5.3-flash:cloud\",\"choices\":[{\"index\":0,\"delta\":{\"content\":\"ok\"}}]}\n\n")
		_, _ = io.WriteString(w, "data: {\"id\":\"c1\",\"object\":\"chat.completion.chunk\",\"model\":\"glm-5.3-flash:cloud\",\"choices\":[{\"index\":0,\"delta\":{},\"finish_reason\":\"stop\"}],\"usage\":{\"prompt_tokens\":10,\"completion_tokens\":2,\"total_tokens\":12}}\n\n")
		_, _ = io.WriteString(w, "data: [DONE]\n\n")
	}))
	defer srv.Close()
	t.Setenv("OLLAMA_HOST", srv.URL)

	// 1. --ai-max-tokens overrides both oc-glm-5-3-flash's 65536 registry budget and Ollama's 16384 floor,
	// and oc-glm-5-3-flash streams automatically over /v1 without AILANG_OLLAMA_V1_STREAM=1.
	t.Setenv("AILANG_AI_MAX_TOKENS", "9000")
	ctx := effects.NewEffContext(nil)
	if err := prepareRunAIHandler(ctx, aiSetup{Model: "oc-glm-5-3-flash", MaxTokens: 12288}, nil, nil); err != nil {
		t.Fatalf("prepareRunAIHandler: %v", err)
	}
	resp, err := ctx.AI.Step("", []ai.Message{{Role: "user", Content: "hi"}}, []ai.ToolSchema{{Name: "noop", Description: "n", Parameters: `{"type":"object"}`}})
	if err != nil || resp.Text != "ok" {
		t.Fatalf("Step: resp=%+v err=%v", resp, err)
	}
	if !strings.Contains(capturedBody, `"stream":true`) {
		t.Fatalf("expected automatic cloud streaming; body=%s", capturedBody)
	}
	if !strings.Contains(capturedBody, `"max_tokens":12288`) {
		t.Fatalf("expected --ai-max-tokens 12288 on wire; body=%s", capturedBody)
	}

	// 2. Env fallback AILANG_AI_MAX_TOKENS applies when --ai-max-tokens is 0.
	ctxEnv := effects.NewEffContext(nil)
	if err := prepareRunAIHandler(ctxEnv, aiSetup{Model: "oc-glm-5-3-flash"}, nil, nil); err != nil {
		t.Fatalf("prepareRunAIHandler(env): %v", err)
	}
	if _, err := ctxEnv.AI.Step("", []ai.Message{{Role: "user", Content: "hi"}}, []ai.ToolSchema{{Name: "noop", Description: "n", Parameters: `{"type":"object"}`}}); err != nil {
		t.Fatalf("Step(env): %v", err)
	}
	if !strings.Contains(capturedBody, `"max_tokens":9000`) {
		t.Fatalf("expected AILANG_AI_MAX_TOKENS=9000 on wire; body=%s", capturedBody)
	}

	// 3. Invalid flag or env values fail loudly before running.
	t.Setenv("AILANG_AI_MAX_TOKENS", "")
	if err := prepareRunAIHandler(effects.NewEffContext(nil), aiSetup{Model: "oc-glm-5-3-flash", MaxTokens: -5}, nil, nil); err == nil {
		t.Fatal("negative --ai-max-tokens must fail")
	}
	for _, bad := range []string{"0", "-1", "abc"} {
		t.Setenv("AILANG_AI_MAX_TOKENS", bad)
		if err := prepareRunAIHandler(effects.NewEffContext(nil), aiSetup{Model: "oc-glm-5-3-flash"}, nil, nil); err == nil {
			t.Fatalf("AILANG_AI_MAX_TOKENS=%q must fail", bad)
		}
	}
}
