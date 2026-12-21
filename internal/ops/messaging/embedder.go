package messaging

import "github.com/sunholo-data/ailang/internal/embedder"

// Re-exports of internal/embedder kept for messaging callers after
// M-PLATFORM-SPLIT S6 moved embedding providers into a language-side leaf.

type (
	Embedder             = embedder.Embedder
	EmbedConfig          = embedder.EmbedConfig
	OpenAIEmbedConfig    = embedder.OpenAIEmbedConfig
	GeminiEmbedConfig    = embedder.GeminiEmbedConfig
	OllamaConfig         = embedder.OllamaConfig
	OllamaEmbedder       = embedder.OllamaEmbedder
	OpenAIEmbedder       = embedder.OpenAIEmbedder
	GeminiEmbedder       = embedder.GeminiEmbedder
	EmbeddingsYAMLConfig = embedder.EmbeddingsYAMLConfig
)

const (
	EnvEmbedOpenAIModel = embedder.EnvEmbedOpenAIModel
	EnvEmbedGeminiModel = embedder.EnvEmbedGeminiModel
	MaxChunkSize        = embedder.MaxChunkSize
)

func DefaultEmbedConfig() EmbedConfig { return embedder.DefaultEmbedConfig() }

func LoadEmbedConfigFromEnv() EmbedConfig { return embedder.LoadEmbedConfigFromEnv() }

func NewEmbedderFromConfig(cfg EmbedConfig) (Embedder, error) {
	return embedder.NewEmbedderFromConfig(cfg)
}

func NewOllamaEmbedder(cfg OllamaConfig) (*OllamaEmbedder, error) {
	return embedder.NewOllamaEmbedder(cfg)
}

func NewOpenAIEmbedder(cfg OpenAIEmbedConfig) (*OpenAIEmbedder, error) {
	return embedder.NewOpenAIEmbedder(cfg)
}

func NewGeminiEmbedder(cfg GeminiEmbedConfig) (*GeminiEmbedder, error) {
	return embedder.NewGeminiEmbedder(cfg)
}

func LoadRuntimeEmbedConfig(provider, model *string) (EmbedConfig, error) {
	return embedder.LoadRuntimeEmbedConfig(provider, model)
}

func NewRuntimeEmbedder(cfg EmbedConfig) (Embedder, error) {
	return embedder.NewRuntimeEmbedder(cfg)
}

func EmbeddingToJSON(embedding []float32) string {
	return embedder.EmbeddingToJSON(embedding)
}

func EmbeddingFromJSON(data string) ([]float32, error) {
	return embedder.EmbeddingFromJSON(data)
}
