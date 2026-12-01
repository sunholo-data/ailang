package effects

import (
	"crypto/sha256"
	"fmt"
	"strings"
	"time"
)

const EmbedCacheKeyPrefix = "__ailang_embed_cache:v1:"
const EmbedCacheNamespace = "embed-cache"

// EmbeddingCache is the error-aware vector cache supported by the persistent store.
type EmbeddingCache interface {
	GetCachedEmbedding(key, model string, now int64) ([]float32, error)
	PutCachedEmbedding(key, model string, vector []float32, now, expires int64) error
	CollectCachedEmbeddings(now int64) error
}

type cachedEmbedder struct {
	Embedder
	cache EmbeddingCache
	model string
	ttl   time.Duration
	now   func() time.Time
}

func NewCachedEmbedder(embedder Embedder, cache EmbeddingCache, provider string, ttl time.Duration) Embedder {
	return &cachedEmbedder{
		Embedder: embedder, cache: cache, ttl: ttl, now: time.Now,
		model: fmt.Sprintf("%d:%s%s", len(provider), provider, embedder.ModelName()),
	}
}

func (e *cachedEmbedder) Embed(input string) ([]float32, error) {
	key := fmt.Sprintf("%s%x", EmbedCacheKeyPrefix, sha256.Sum256([]byte(fmt.Sprintf("%d:%s%s", len(e.model), e.model, input))))
	vector, err := e.cache.GetCachedEmbedding(key, e.model, e.now().UnixMilli())
	if err != nil || vector != nil {
		return vector, err
	}
	vector, err = e.Embedder.Embed(input)
	if err != nil {
		return nil, err
	}
	if len(vector) == 0 {
		return nil, fmt.Errorf("embedding provider returned an empty vector")
	}
	now := e.now()
	if err := e.cache.PutCachedEmbedding(key, e.model, vector, now.UnixMilli(), now.Add(e.ttl).UnixMilli()); err != nil {
		return nil, err
	}
	return vector, nil
}

func (ctx *EffContext) CheckSharedMemMutation(key string) error {
	if _, enabled := ctx.Embedder.(*cachedEmbedder); enabled && strings.HasPrefix(key, EmbedCacheKeyPrefix) {
		return fmt.Errorf("SharedMem key %q is reserved for the embedding cache", key)
	}
	return nil
}
