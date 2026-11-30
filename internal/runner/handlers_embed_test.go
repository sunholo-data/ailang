package runner

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/sunholo-data/ailang/internal/config"
)

func TestConfigureRuntimeEmbedder(t *testing.T) {
	yaml := filepath.Join(t.TempDir(), "config.yaml")
	t.Setenv(config.EnvConfigFile, yaml)
	for _, name := range []string{
		config.EnvEmbedProvider, config.EnvEmbedOpenAIModel, config.EnvEmbedGeminiModel,
		config.EnvEmbedOllamaModel, config.EnvEmbedOllamaURL, "GOOGLE_API_KEY", "GEMINI_API_KEY", "OPENAI_API_KEY",
	} {
		t.Setenv(name, "")
	}
	var opts Options
	if err := ConfigureEmbedder(&opts, nil, nil); err != nil || opts.Embedder != nil {
		t.Fatalf("absent config: %v, %v", opts.Embedder, err)
	}
	write := func(content string) {
		t.Helper()
		if err := os.WriteFile(yaml, []byte(content), 0600); err != nil {
			t.Fatal(err)
		}
	}
	write("embeddings:\n  provider: ollama\n  ollama:\n    model: yaml-model\n")
	t.Setenv(config.EnvOllamaHost, "")
	ensure := func(provider, model *string, want string) {
		t.Helper()
		err := ConfigureEmbedder(&opts, provider, model)
		if err != nil || opts.Embedder == nil {
			t.Fatalf("wanted model %q, got %v, %v", want, opts.Embedder, err)
		}
		if got := opts.Embedder.ModelName(); got != want {
			t.Fatalf("wanted model %q, got %q", want, got)
		}
	}
	ensure(nil, nil, "ollama:yaml-model")
	t.Setenv(config.EnvEmbedOllamaModel, "env-model")
	ensure(nil, nil, "ollama:env-model")
	flagPin := "flag-model"
	ensure(nil, &flagPin, "ollama:flag-model")
	for _, provider := range []string{"openai", "gemini"} {
		if err := ConfigureEmbedder(&opts, &provider, &flagPin); err == nil || !strings.Contains(err.Error(), "requires") {
			t.Fatalf("expected missing key for %s: %v", provider, err)
		}
	}
	t.Setenv("OPENAI_API_KEY", "test-key")
	t.Setenv("GOOGLE_API_KEY", "test-key")
	for _, provider := range []string{"openai", "gemini"} {
		ensure(&provider, &flagPin, provider+":"+flagPin)
	}
	t.Setenv(config.EnvEmbedProvider, "openrouter")
	if err := ConfigureEmbedder(&opts, nil, nil); err == nil || !strings.Contains(err.Error(), "OpenRouter embeddings are unavailable") {
		t.Fatalf("expected OpenRouter refusal: %v", err)
	}
	none := "none"
	if err := ConfigureEmbedder(&opts, &none, nil); err != nil || opts.Embedder != nil {
		t.Fatalf("none: %v, %v", opts.Embedder, err)
	}
	write("embeddings: [malformed]\n")
	if err := ConfigureEmbedder(&opts, nil, nil); err == nil {
		t.Fatal("malformed config was ignored")
	}
}
