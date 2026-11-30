package runner

import (
	"fmt"

	"github.com/sunholo-data/ailang/internal/messaging"
)

// ConfigureEmbedder resolves an operator's embedding provider before execution.
func ConfigureEmbedder(opts *Options, provider, model *string) error {
	cfg, err := messaging.LoadRuntimeEmbedConfig(provider, model)
	if err != nil {
		return fmt.Errorf("embedding configuration: %w", err)
	}
	embedder, err := messaging.NewRuntimeEmbedder(cfg)
	if err != nil {
		return fmt.Errorf("embedding configuration: %w", err)
	}
	opts.Embedder, opts.EmbedProvider = embedder, cfg.Provider
	return nil
}
