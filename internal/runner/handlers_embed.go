package runner

import (
	"fmt"

	"github.com/sunholo-data/ailang/internal/embedder"
)

// ConfigureEmbedder resolves an operator's embedding provider before execution.
func ConfigureEmbedder(opts *Options, provider, model *string) error {
	cfg, err := embedder.LoadRuntimeEmbedConfig(provider, model)
	if err != nil {
		return fmt.Errorf("embedding configuration: %w", err)
	}
	embedder, err := embedder.NewRuntimeEmbedder(cfg)
	if err != nil {
		return fmt.Errorf("embedding configuration: %w", err)
	}
	opts.Embedder, opts.EmbedProvider = embedder, cfg.Provider
	return nil
}
