package sharedmem

import (
	"database/sql"
	"errors"
	"fmt"

	"github.com/sunholo-data/ailang/internal/effects"
)

var _ effects.EmbeddingCache = (*SQLiteSharedCache)(nil)

func (c *SQLiteSharedCache) GetCachedEmbedding(key, model string, now int64) ([]float32, error) {
	var namespace, source string
	var storedModel sql.NullString
	var expires sql.NullInt64
	var dimension int
	var blob []byte
	err := c.db.QueryRow(`SELECT namespace, COALESCE(source, ''), embed_model,
		expires_at, COALESCE(embedding_dim, 0), embedding FROM brain_frames WHERE key=?`, key).
		Scan(&namespace, &source, &storedModel, &expires, &dimension, &blob)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("read embedding cache: %w", err)
	}
	if namespace != effects.EmbedCacheNamespace || source != effects.EmbedCacheKeyPrefix || storedModel.String != model || !expires.Valid {
		return nil, fmt.Errorf("embedding cache key collision: %s", key)
	}
	if expires.Int64 <= now {
		return nil, nil
	}
	if dimension <= 0 || len(blob)%4 != 0 || len(blob)/4 != dimension {
		return nil, fmt.Errorf("invalid cached embedding: %s", key)
	}
	return effects.DecodeEmbedding(blob), nil
}

func (c *SQLiteSharedCache) PutCachedEmbedding(key, model string, vector []float32, now, expires int64) error {
	result, err := c.db.Exec(`INSERT INTO brain_frames
		(key, namespace, source, value, embedding, embedding_dim, embed_model, created_at, updated_at, expires_at)
		VALUES (?, ?, ?, X'', ?, ?, ?, ?, ?, ?)
		ON CONFLICT(key) DO UPDATE SET embedding=excluded.embedding, embedding_dim=excluded.embedding_dim,
		updated_at=excluded.updated_at, expires_at=excluded.expires_at
		WHERE brain_frames.namespace=excluded.namespace AND brain_frames.source=excluded.source
		AND brain_frames.embed_model=excluded.embed_model AND brain_frames.expires_at IS NOT NULL`,
		key, effects.EmbedCacheNamespace, effects.EmbedCacheKeyPrefix, effects.EncodeEmbedding(vector),
		len(vector), model, now, now, expires)
	if err != nil {
		return fmt.Errorf("write embedding cache: %w", err)
	}
	count, err := result.RowsAffected()
	if err == nil && count == 0 {
		return fmt.Errorf("embedding cache key collision: %s", key)
	}
	return err
}

func (c *SQLiteSharedCache) CollectCachedEmbeddings(now int64) error {
	_, err := c.db.Exec(`DELETE FROM brain_frames WHERE namespace=? AND source=? AND expires_at <= ?`,
		effects.EmbedCacheNamespace, effects.EmbedCacheKeyPrefix, now)
	return err
}
