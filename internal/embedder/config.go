// Package embedder provides text embedding providers (Ollama, OpenAI, Gemini)
// and runtime embedding configuration. It is a language-side leaf
// (M-PLATFORM-SPLIT S6) shared by internal/docsearch, internal/runner, and
// internal/messaging without pulling the message plane into the language build.
package embedder

import (
	"errors"
	"fmt"

	"github.com/sunholo-data/ailang/internal/config"
)

// EmbeddingsYAMLConfig holds YAML configuration for embeddings.
type EmbeddingsYAMLConfig struct {
	// Provider: "ollama", "openai", "gemini", or "none"
	Provider string `yaml:"provider"`

	// Ollama-specific settings
	Ollama struct {
		Model     string `yaml:"model"`
		Endpoint  string `yaml:"endpoint"`
		Dimension int    `yaml:"dimension"`
		Timeout   string `yaml:"timeout"` // e.g., "30s"
		BatchSize int    `yaml:"batch_size"`
	} `yaml:"ollama"`

	// OpenAI-specific settings (M-SEMANTIC-ENVELOPE)
	OpenAI struct {
		APIKey    string `yaml:"api_key"`   // Falls back to OPENAI_API_KEY env
		Model     string `yaml:"model"`     // e.g. "text-embedding-3-small"
		Dimension int    `yaml:"dimension"` // 0 = model default
		Timeout   string `yaml:"timeout"`
	} `yaml:"openai"`

	// Gemini-specific settings (M-SEMANTIC-ENVELOPE)
	Gemini struct {
		APIKey    string `yaml:"api_key"`   // Falls back to GOOGLE_API_KEY env
		Model     string `yaml:"model"`     // e.g. "text-embedding-004"
		Dimension int    `yaml:"dimension"` // 0 = model default
		Timeout   string `yaml:"timeout"`
	} `yaml:"gemini"`

	// Search behavior
	Search struct {
		DefaultMode       string  `yaml:"default_mode"` // "simhash" or "neural"
		AutoEmbedOnInsert bool    `yaml:"auto_embed_on_insert"`
		SimhashThreshold  float64 `yaml:"simhash_threshold"`
		NeuralThreshold   float64 `yaml:"neural_threshold"`
	} `yaml:"search"`
}

// LoadEmbeddingsConfig loads the embeddings section from the AILANG config file.
// Returns (nil, nil) if no config file or embeddings section is present.
func LoadEmbeddingsConfig() (*EmbeddingsYAMLConfig, error) {
	f, err := config.Load()
	if err != nil {
		if errors.Is(err, config.ErrConfigNotFound) {
			return nil, nil
		}
		return nil, fmt.Errorf("failed to read config file: %w", err)
	}
	var section *EmbeddingsYAMLConfig
	if _, err := f.Section("embeddings", &section); err != nil {
		return nil, fmt.Errorf("failed to parse config file: %w", err)
	}
	return section, nil
}
