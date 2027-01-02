package embedder

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/sunholo-data/ailang/internal/config"
)

// NewOllamaEmbedder must never mutate OLLAMA_HOST process-wide.
func TestNewOllamaEmbedder_DoesNotMutateOllamaHost(t *testing.T) {
	t.Setenv(config.EnvOllamaHost, "")
	if err := os.Unsetenv(config.EnvOllamaHost); err != nil {
		t.Fatalf("Unsetenv: %v", err)
	}

	_, err := NewOllamaEmbedder(OllamaConfig{
		Model:    "nomic-embed-text",
		Endpoint: "http://10.1.2.3:11434",
		Timeout:  5 * time.Second,
	})
	if err != nil {
		t.Fatalf("NewOllamaEmbedder: %v", err)
	}
	if v, ok := os.LookupEnv(config.EnvOllamaHost); ok {
		t.Fatalf("NewOllamaEmbedder mutated process env: %s=%q", config.EnvOllamaHost, v)
	}
}

// An unusable port is an error, not a silent switch to the default one (#2215).
func TestNewOllamaEmbedder_RefusesInvalidPort(t *testing.T) {
	t.Setenv(config.EnvOllamaHost, "")
	_, err := NewOllamaEmbedder(OllamaConfig{Model: "nomic-embed-text", Endpoint: "http://10.1.2.3:99999"})
	if err == nil || !strings.Contains(err.Error(), "99999") {
		t.Fatalf("err = %v, want an error naming port 99999", err)
	}
}

// OLLAMA_HOST wins over an explicit OllamaConfig.Endpoint, matching the config
// registry contract for every Ollama client in the process.
func TestOllamaEmbedder_OllamaHostWinsOverExplicitEndpoint(t *testing.T) {
	var stubHits, wrongHits atomic.Int32
	stub := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		stubHits.Add(1)
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"model":"nomic-embed-text","embeddings":[[0.1,0.2,0.3]]}`))
	}))
	defer stub.Close()

	wrong := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		wrongHits.Add(1)
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"model":"nomic-embed-text","embeddings":[[9.9,9.9,9.9]]}`))
	}))
	defer wrong.Close()

	t.Setenv(config.EnvOllamaHost, stub.URL)

	// 1. Direct NewOllamaEmbedder with an explicit Endpoint pointing elsewhere.
	emb, err := NewOllamaEmbedder(OllamaConfig{
		Model:    "nomic-embed-text",
		Endpoint: wrong.URL,
		Timeout:  5 * time.Second,
	})
	if err != nil {
		t.Fatalf("NewOllamaEmbedder: %v", err)
	}
	if _, err := emb.Embed("hello"); err != nil {
		t.Fatalf("Embed: %v", err)
	}
	if got := os.Getenv(config.EnvOllamaHost); got != stub.URL {
		t.Errorf("OLLAMA_HOST was overwritten: got %q, want %q", got, stub.URL)
	}

	// 2. Runtime embedder path (ailang run --embed-provider ollama) with a YAML
	//    config file specifying embeddings.ollama.endpoint pointing elsewhere.
	cfgPath := filepath.Join(t.TempDir(), "config.yaml")
	yamlBody := "embeddings:\n  provider: ollama\n  ollama:\n    model: nomic-embed-text\n    endpoint: " + wrong.URL + "\n"
	if err := os.WriteFile(cfgPath, []byte(yamlBody), 0600); err != nil {
		t.Fatalf("WriteFile: %v", err)
	}
	t.Setenv(config.EnvConfigFile, cfgPath)
	t.Setenv(config.EnvEmbedProvider, "")
	t.Setenv(config.EnvEmbedOllamaURL, "")

	provider := "ollama"
	model := "nomic-embed-text"
	rtCfg, err := LoadRuntimeEmbedConfig(&provider, &model)
	if err != nil {
		t.Fatalf("LoadRuntimeEmbedConfig: %v", err)
	}
	rtEmb, err := NewRuntimeEmbedder(rtCfg)
	if err != nil {
		t.Fatalf("NewRuntimeEmbedder: %v", err)
	}
	if _, err := rtEmb.Embed("world"); err != nil {
		t.Fatalf("Runtime Embed: %v", err)
	}

	if wrongHits.Load() != 0 {
		t.Errorf("wrong endpoint received %d requests, want 0 (OLLAMA_HOST must win)", wrongHits.Load())
	}
	if stubHits.Load() != 2 {
		t.Errorf("OLLAMA_HOST stub received %d requests, want 2", stubHits.Load())
	}
}
