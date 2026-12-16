package messaging

import (
	"errors"
	"fmt"
	"net/url"
	"strings"
	"time"

	"github.com/sunholo-data/ailang/internal/ai"
	"github.com/sunholo-data/ailang/internal/ai/ollama/wire"
	"github.com/sunholo-data/ailang/internal/config"
)

// LoadRuntimeEmbedConfig resolves the opt-in run configuration. Older
// messaging and brain callers retain their default Ollama configuration.
func LoadRuntimeEmbedConfig(provider, model *string) (EmbedConfig, error) {
	if (provider != nil && *provider == "none") || (provider == nil && config.EmbedProvider() == "none") {
		if model != nil {
			return EmbedConfig{}, fmt.Errorf("--embed-model needs an embedding provider")
		}
		return EmbedConfig{Provider: "none"}, nil
	}
	file, err := config.Load()
	if err != nil && !errors.Is(err, config.ErrConfigNotFound) {
		return EmbedConfig{}, err
	}
	var section *EmbeddingsYAMLConfig
	if file != nil {
		if _, err := file.Section("embeddings", &section); err != nil {
			return EmbedConfig{}, err
		}
	}
	cfg := mergeEmbedConfig(section)
	if config.EmbedProvider() == "" && (section == nil || section.Provider == "") {
		cfg.Provider = ""
	}
	if provider != nil {
		cfg.Provider = *provider
		if cfg.Provider == "" {
			return EmbedConfig{}, fmt.Errorf("--embed-provider is empty; use none to disable")
		}
	}

	var timeout string
	switch cfg.Provider {
	case "ollama":
		if err := validateEmbedEndpoint(cfg.Ollama.Endpoint); err != nil {
			return EmbedConfig{}, err
		}
		if model != nil {
			cfg.Ollama.Model = *model
		}
		if section != nil {
			timeout = section.Ollama.Timeout
		}
	case "openai":
		if model != nil {
			cfg.OpenAI.Model = *model
		}
		if config.OpenAIAPIKey() != "" {
			cfg.OpenAI.APIKey = config.OpenAIAPIKey()
		}
		if section != nil {
			timeout = section.OpenAI.Timeout
		}
	case "gemini":
		if model != nil {
			cfg.Gemini.Model = *model
		}
		if config.GoogleAPIKey() != "" {
			cfg.Gemini.APIKey = config.GoogleAPIKey()
		}
		if section != nil {
			timeout = section.Gemini.Timeout
		}
	case "", "none":
		if model != nil {
			return EmbedConfig{}, fmt.Errorf("--embed-model needs an embedding provider")
		}
	case "openrouter":
		return EmbedConfig{}, fmt.Errorf("OpenRouter embeddings are unavailable; choose ollama, openai, or gemini")
	default:
		return EmbedConfig{}, fmt.Errorf("unknown embedding provider %q", cfg.Provider)
	}
	if model != nil && strings.TrimSpace(*model) == "" {
		return EmbedConfig{}, fmt.Errorf("--embed-model must be nonempty")
	}
	if timeout != "" {
		if duration, err := time.ParseDuration(timeout); err != nil || duration <= 0 {
			return EmbedConfig{}, fmt.Errorf("embeddings.%s.timeout must be a positive Go duration", cfg.Provider)
		}
	}
	return cfg, nil
}

// NewRuntimeEmbedder uses the shared provider factory and requires every chunk
// to succeed before the runtime can persist an embedding.
func NewRuntimeEmbedder(cfg EmbedConfig) (Embedder, error) {
	embedder, err := NewEmbedderFromConfig(cfg)
	if err != nil || embedder == nil {
		return embedder, err
	}
	switch provider := embedder.(type) {
	case *OllamaEmbedder:
		return runtimeEmbedder{embedder, provider.embedSingle}, nil
	case *OpenAIEmbedder:
		return runtimeEmbedder{embedder, provider.embedSingle}, nil
	case *GeminiEmbedder:
		return runtimeEmbedder{embedder, provider.embedSingle}, nil
	default:
		return nil, fmt.Errorf("provider %q does not support runtime embeddings", cfg.Provider)
	}
}

type runtimeEmbedder struct {
	Embedder
	embedSingle func(string) ([]float32, error)
}

func (e runtimeEmbedder) Embed(text string) ([]float32, error) {
	chunks := []string{text}
	if len(text) > MaxChunkSize {
		chunks = chunkText(text, MaxChunkSize)
	}
	vectors := make([][]float32, 0, len(chunks))
	for _, chunk := range chunks {
		vector, err := e.embedSingle(chunk)
		if err != nil {
			return nil, classifyOllamaEmbedError(err)
		}
		if len(vector) == 0 || (len(vectors) != 0 && len(vector) != len(vectors[0])) {
			return nil, fmt.Errorf("embedding provider returned an invalid vector dimension")
		}
		vectors = append(vectors, vector)
	}
	if len(vectors) == 1 {
		return vectors[0], nil
	}
	return averageEmbeddings(vectors), nil
}

func (e runtimeEmbedder) EmbedBatch(texts []string) ([][]float32, error) {
	vectors, err := e.Embedder.EmbedBatch(texts)
	if err != nil {
		return nil, classifyOllamaEmbedError(err)
	}
	for i, v := range vectors {
		if len(v) == 0 || (i > 0 && len(v) != len(vectors[0])) {
			return nil, fmt.Errorf("embedding provider returned an invalid vector dimension")
		}
	}
	return vectors, nil
}

func validateEmbedEndpoint(endpoint string) error {
	if endpoint == "" {
		return nil
	}
	if !strings.Contains(endpoint, "://") {
		endpoint = "http://" + endpoint
	}
	u, err := url.Parse(endpoint)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Hostname() == "" || u.User != nil || u.RawQuery != "" || u.Fragment != "" {
		return fmt.Errorf("Ollama embedding endpoint must be an HTTP or HTTPS URL")
	}
	return nil
}

// embedHTTPError preserves the legacy embedding diagnostic while exposing its
// status to the AI error classifier through errors.As.
type embedHTTPError struct {
	provider string
	status   int
	body     string
}

func (e embedHTTPError) Error() string {
	return fmt.Sprintf("%s embed failed (HTTP %d): %s", e.provider, e.status, e.body)
}

func (e embedHTTPError) Unwrap() error {
	return &ai.ProviderError{Provider: e.provider, StatusCode: e.status, Message: e.body}
}

func classifyOllamaEmbedError(err error) error {
	var auth wire.AuthorizationError
	var status wire.StatusError
	switch {
	case errors.As(err, &auth):
		return &ai.ProviderError{Provider: "ollama", StatusCode: auth.StatusCode, Message: auth.Error(), Err: err}
	case errors.As(err, &status):
		return &ai.ProviderError{Provider: "ollama", StatusCode: status.StatusCode, Message: status.Error(), Err: err}
	default:
		return err
	}
}
