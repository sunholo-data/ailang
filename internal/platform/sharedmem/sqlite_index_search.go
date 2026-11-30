package sharedmem

import (
	"encoding/binary"
	"fmt"
	"math"
	"sort"

	"github.com/sunholo-data/ailang/internal/effects"
	"github.com/sunholo-data/ailang/internal/simhash"
)

func (idx *SQLiteSharedIndex) FindSimilarSimHash(namespace string, hash int64, topK, maxScan int, mode effects.DeterminismMode) []effects.SearchResult {
	return idx.search(namespace, topK, maxScan, mode, func(candidate int64, _ []byte) (float64, bool) {
		return simhash.Similarity(candidate, hash), true
	})
}

func (idx *SQLiteSharedIndex) FindSimilarByEmbedding(namespace string, vector []float64, topK, maxScan int, mode effects.DeterminismMode) []effects.SearchResult {
	if len(vector) == 0 {
		return []effects.SearchResult{}
	}
	return idx.search(namespace, topK, maxScan, mode, func(_ int64, encoded []byte) (float64, bool) {
		if len(encoded) == 0 {
			return 0, false
		}
		if len(encoded)%8 != 0 {
			reportIndexError(fmt.Errorf("invalid embedding size %d", len(encoded)))
			return 0, false
		}
		candidate := make([]float64, len(encoded)/8)
		for i := range candidate {
			candidate[i] = math.Float64frombits(binary.LittleEndian.Uint64(encoded[i*8:]))
		}
		return simhash.CosineUnit(candidate, vector), true
	})
}

func (idx *SQLiteSharedIndex) search(namespace string, topK, maxScan int, mode effects.DeterminismMode, score func(int64, []byte) (float64, bool)) []effects.SearchResult {
	query := "SELECT key, simhash, embedding, version, timestamp FROM sharedindex_entries WHERE namespace=?"
	if mode == effects.DeterminismStrict {
		query += " ORDER BY key COLLATE BINARY"
	}
	args := []any{namespace}
	if maxScan > 0 {
		query += " LIMIT ?"
		args = append(args, maxScan)
	}
	rows, err := idx.db.Query(query, args...)
	if err != nil {
		reportIndexError(err)
		return []effects.SearchResult{}
	}
	defer rows.Close()

	results := []effects.SearchResult{}
	for rows.Next() {
		var result effects.SearchResult
		var hash int64
		var encoded []byte
		if err := rows.Scan(&result.Key, &hash, &encoded, &result.Version, &result.Timestamp); err != nil {
			reportIndexError(err)
			return []effects.SearchResult{}
		}
		if value, ok := score(hash, encoded); ok {
			result.Score = value
			results = append(results, result)
		}
	}
	if err := rows.Err(); err != nil {
		reportIndexError(err)
		return []effects.SearchResult{}
	}
	sort.Slice(results, func(i, j int) bool {
		if results[i].Score != results[j].Score {
			return results[i].Score > results[j].Score
		}
		return mode == effects.DeterminismStrict && results[i].Key < results[j].Key
	})
	if topK > 0 && len(results) > topK {
		return results[:topK]
	}
	return results
}
