package factory

import (
	"strings"
	"testing"
	"time"

	"github.com/sunholo-data/ailang/internal/ai"
	"github.com/sunholo-data/ailang/internal/config"
)

type httpTimeoutGetter interface {
	HTTPTimeout() time.Duration
}

func TestNew_HTTPTimeout_DefaultEnvAndOption(t *testing.T) {
	isolate(t)
	t.Setenv(config.EnvAITimeout, "")
	t.Setenv("OPENAI_API_KEY", "sk-o")
	t.Setenv("ANTHROPIC_API_KEY", "sk-a")
	t.Setenv("GOOGLE_API_KEY", "sk-g")
	t.Setenv("OPENROUTER_API_KEY", "sk-r")
	t.Setenv("LYCEUM_API_KEY", "sk-l")
	t.Setenv("ZAI_API_KEY", "sk-z")

	providers := []string{"openai", "anthropic", "gemini", "openrouter", "lyceum", "zai"}

	// 1. Default: every built-in HTTP provider has DefaultHTTPTimeout (> 0).
	for _, name := range providers {
		c, err := New(name, WithNoADC(true))
		if err != nil {
			t.Fatalf("%s default: %v", name, err)
		}
		got := c.Provider.(httpTimeoutGetter).HTTPTimeout()
		if got != ai.DefaultHTTPTimeout || got <= 0 {
			t.Errorf("%s default timeout = %v, want %v", name, got, ai.DefaultHTTPTimeout)
		}
	}

	// 2. AILANG_AI_TIMEOUT overrides all built-in providers (including ollama).
	t.Setenv(config.EnvAITimeout, "45s")
	for _, name := range append(providers, "ollama") {
		c, err := New(name, WithNoADC(true))
		if err != nil {
			t.Fatalf("%s env timeout: %v", name, err)
		}
		got := c.Provider.(httpTimeoutGetter).HTTPTimeout()
		if got != 45*time.Second {
			t.Errorf("%s env timeout = %v, want 45s", name, got)
		}
	}

	// 3. Explicit WithHTTPTimeout wins over AILANG_AI_TIMEOUT.
	for _, name := range append(providers, "ollama") {
		c, err := New(name, WithNoADC(true), WithHTTPTimeout(17*time.Second))
		if err != nil {
			t.Fatalf("%s option timeout: %v", name, err)
		}
		got := c.Provider.(httpTimeoutGetter).HTTPTimeout()
		if got != 17*time.Second {
			t.Errorf("%s option timeout = %v, want 17s", name, got)
		}
	}
}

func TestNew_HTTPTimeout_InvalidEnvRejectedLoudly(t *testing.T) {
	isolate(t)
	t.Setenv("OPENAI_API_KEY", "sk-o")

	for _, bad := range []string{"0", "0s", "-10s", "bogus"} {
		t.Setenv(config.EnvAITimeout, bad)
		_, err := New("openai")
		if err == nil {
			t.Fatalf("AILANG_AI_TIMEOUT=%q: expected error, got nil", bad)
		}
		if !strings.Contains(err.Error(), config.EnvAITimeout) {
			t.Errorf("AILANG_AI_TIMEOUT=%q: error %q should name %s", bad, err.Error(), config.EnvAITimeout)
		}
	}
}

func TestNew_HTTPTimeout_FrozenConfiguration(t *testing.T) {
	isolate(t)
	t.Setenv("OPENAI_API_KEY", "sk-o")
	t.Setenv(config.EnvAITimeout, "33s")

	frozen := FreezeConfiguration()
	t.Setenv(config.EnvAITimeout, "99s")

	c, err := New("openai", frozen)
	if err != nil {
		t.Fatalf("New with frozen timeout: %v", err)
	}
	if got := c.Provider.(httpTimeoutGetter).HTTPTimeout(); got != 33*time.Second {
		t.Fatalf("frozen timeout = %v, want 33s", got)
	}
}
