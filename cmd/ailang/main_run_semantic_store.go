package main

import (
	"flag"
	"fmt"
	"strings"
	"time"

	"github.com/sunholo-data/ailang/internal/config"
	"github.com/sunholo-data/ailang/internal/runner"
)

type semanticStoreFlags struct {
	memDB, indexDB, provider, model, ttl string
	cache                                bool
}

func (f *semanticStoreFlags) register(fs *flag.FlagSet) {
	fs.StringVar(&f.memDB, "sharedmem-db", "", "Persistent SQLite SharedMem path (or AILANG_SHAREDMEM_DB)")
	fs.StringVar(&f.indexDB, "sharedindex-db", "", "Persistent SQLite SharedIndex path (or AILANG_SHAREDINDEX_DB)")
	fs.StringVar(&f.provider, "embed-provider", "", "Embedding provider: ollama, openai, gemini, none")
	fs.StringVar(&f.model, "embed-model", "", "Pin the embedding provider's model")
	fs.BoolVar(&f.cache, "embed-cache", false, "Cache embeddings in the persistent SharedMem database")
	fs.StringVar(&f.ttl, "embed-cache-ttl", "", "Positive Go duration for cached embeddings (e.g. 720h)")
}

func (f semanticStoreFlags) resolve(fs *flag.FlagSet, policy bool, caps string) (runner.Options, error) {
	var opts runner.Options
	if policy {
		return opts, nil
	}
	set := map[string]bool{}
	fs.Visit(func(f *flag.Flag) { set[f.Name] = true })
	opts.SharedMemDB, opts.SharedIndexDB = f.memDB, f.indexDB
	if !set["sharedmem-db"] {
		opts.SharedMemDB = config.SharedMemDB()
	}
	if !set["sharedindex-db"] {
		opts.SharedIndexDB = config.SharedIndexDB()
	}
	if !f.cache && set["embed-cache-ttl"] {
		return opts, fmt.Errorf("--embed-cache-ttl requires --embed-cache")
	}
	if f.cache {
		if opts.SharedMemDB == "" {
			return opts, fmt.Errorf("--embed-cache needs --sharedmem-db")
		}
		ttl, err := time.ParseDuration(f.ttl)
		if err != nil || ttl <= 0 {
			return opts, fmt.Errorf("--embed-cache needs a positive --embed-cache-ttl")
		}
		opts.EmbedCacheTTL = ttl
	}
	if !needsEmbedderConfig(caps, set) {
		return opts, nil
	}
	var provider, model *string
	if set["embed-provider"] {
		provider = &f.provider
	}
	if set["embed-model"] {
		model = &f.model
	}
	err := runner.ConfigureEmbedder(&opts, provider, model)
	return opts, err
}

// needsEmbedderConfig returns true iff the run may use embeddings (caps includes
// AI, SharedIndex, or auto) or the caller explicitly passed any --embed-* flag.
// When false, ConfigureEmbedder is skipped so pure IO/FS/Process runs never stat
// ~/.ailang/config.yaml inside tight OS sandboxes.
func needsEmbedderConfig(caps string, set map[string]bool) bool {
	for name := range set {
		if strings.HasPrefix(name, "embed-") {
			return true
		}
	}
	for _, raw := range strings.Split(caps, ",") {
		c := strings.TrimSpace(raw)
		if i := strings.IndexAny(c, "@["); i >= 0 {
			c = c[:i]
		}
		if c == "AI" || c == "SharedIndex" || strings.EqualFold(c, "auto") {
			return true
		}
	}
	return false
}
