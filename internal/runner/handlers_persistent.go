package runner

import (
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/sunholo-data/ailang/internal/effects"
)

type persistentStores struct {
	memory   effects.BrainCache
	index    effects.PersistentSharedIndex
	embedder effects.Embedder
}

func openPersistentStores(opts Options, caps string) (stores persistentStores, err error) {
	if opts.Policy != nil {
		return stores, nil
	}
	granted := map[string]bool{}
	for _, cap := range strings.Split(caps, ",") {
		granted[strings.TrimSpace(cap)] = true
	}
	if opts.SharedMemDB != "" && !granted["SharedMem"] {
		return stores, fmt.Errorf("--sharedmem-db needs --caps SharedMem")
	}
	if opts.SharedIndexDB != "" && !granted["SharedIndex"] {
		return stores, fmt.Errorf("--sharedindex-db needs --caps SharedIndex")
	}
	stores.embedder = opts.Embedder
	if opts.EmbedCacheTTL != 0 {
		switch {
		case opts.EmbedCacheTTL < 0:
			return stores, fmt.Errorf("--embed-cache-ttl must be positive")
		case opts.SharedMemDB == "":
			return stores, fmt.Errorf("--embed-cache needs --sharedmem-db")
		case !granted["AI"]:
			return stores, fmt.Errorf("--embed-cache needs --caps AI")
		case opts.Embedder == nil || opts.EmbedProvider == "":
			return stores, fmt.Errorf("--embed-cache needs a configured embedding provider")
		}
	}
	defer func() {
		if err != nil {
			err = errors.Join(err, stores.close())
			stores = persistentStores{}
		}
	}()
	if opts.SharedMemDB != "" {
		stores.memory, err = effects.OpenSharedCache(opts.SharedMemDB)
		if err != nil {
			return stores, err
		}
	}
	if opts.SharedIndexDB != "" {
		stores.index, err = effects.OpenSharedIndex(opts.SharedIndexDB)
		if err != nil {
			return stores, err
		}
	}
	if opts.EmbedCacheTTL > 0 {
		cache, ok := stores.memory.(effects.EmbeddingCache)
		if !ok {
			return stores, fmt.Errorf("SharedMem backend does not support embedding cache")
		}
		if err := cache.CollectCachedEmbeddings(time.Now().UnixMilli()); err != nil {
			return stores, fmt.Errorf("collect expired embeddings: %w", err)
		}
		stores.embedder = effects.NewCachedEmbedder(opts.Embedder, cache, opts.EmbedProvider, opts.EmbedCacheTTL)
	}
	return stores, err
}

func (stores persistentStores) close() error {
	var memErr, indexErr error
	if stores.memory != nil {
		memErr = stores.memory.Close()
	}
	if stores.index != nil {
		indexErr = stores.index.Close()
	}
	return errors.Join(memErr, indexErr)
}

func (stores persistentStores) attach(ctx *effects.EffContext) {
	ctx.Embedder = stores.embedder
	if ctx.HasCap("SharedMem") {
		ctx.SharedMem = effects.NewSharedMemContext(stores.memory)
	}
	if ctx.HasCap("SharedIndex") {
		ctx.SharedIndex = effects.NewSharedIndexContext(stores.index)
	}
}
