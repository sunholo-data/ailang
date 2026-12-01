package sharedmem

import (
	"database/sql"
	"encoding/binary"
	"fmt"
	"log"
	"math"

	"github.com/sunholo-data/ailang/internal/effects"
	"github.com/sunholo-data/ailang/internal/sqliteopen"
)

type SQLiteSharedIndex struct {
	db *sql.DB
}

func OpenIndex(path string) (effects.PersistentSharedIndex, error) {
	db, err := sqliteopen.Open(path, sqliteopen.Options{})
	if err != nil {
		return nil, fmt.Errorf("open SharedIndex: %w", err)
	}
	_, err = db.Exec(`CREATE TABLE IF NOT EXISTS sharedindex_entries (
		namespace TEXT NOT NULL, key TEXT NOT NULL, simhash INTEGER NOT NULL,
		embedding BLOB, version INTEGER NOT NULL, timestamp INTEGER NOT NULL,
		PRIMARY KEY (namespace, key)
	)`)
	if err != nil {
		db.Close()
		return nil, fmt.Errorf("create SharedIndex schema: %w", err)
	}
	return &SQLiteSharedIndex{db: db}, nil
}

func (idx *SQLiteSharedIndex) Close() error { return idx.db.Close() }

func (idx *SQLiteSharedIndex) Upsert(namespace, key string, hash, version, timestamp int64) {
	idx.UpsertWithEmbedding(namespace, key, hash, nil, version, timestamp)
}

func (idx *SQLiteSharedIndex) UpsertWithEmbedding(namespace, key string, hash int64, vector []float64, version, timestamp int64) {
	encoded := make([]byte, 8*len(vector))
	for i, value := range vector {
		binary.LittleEndian.PutUint64(encoded[i*8:], math.Float64bits(value))
	}
	_, err := idx.db.Exec(`INSERT INTO sharedindex_entries (namespace, key, simhash, embedding, version, timestamp)
		VALUES (?, ?, ?, ?, ?, ?) ON CONFLICT(namespace, key) DO UPDATE SET
		simhash=excluded.simhash, embedding=excluded.embedding, version=excluded.version, timestamp=excluded.timestamp`,
		namespace, key, hash, encoded, version, timestamp)
	reportIndexError(err)
}

func (idx *SQLiteSharedIndex) Delete(namespace, key string) {
	_, err := idx.db.Exec("DELETE FROM sharedindex_entries WHERE namespace=? AND key=?", namespace, key)
	reportIndexError(err)
}

func (idx *SQLiteSharedIndex) EntryCount(namespace string) int {
	var count int
	reportIndexError(idx.db.QueryRow("SELECT COUNT(*) FROM sharedindex_entries WHERE namespace=?", namespace).Scan(&count))
	return count
}

func (idx *SQLiteSharedIndex) Namespaces() []string {
	names := []string{}
	rows, err := idx.db.Query("SELECT DISTINCT namespace FROM sharedindex_entries ORDER BY namespace COLLATE BINARY")
	if err != nil {
		reportIndexError(err)
		return names
	}
	defer rows.Close()
	for rows.Next() {
		var name string
		if err := rows.Scan(&name); err != nil {
			reportIndexError(err)
			return []string{}
		}
		names = append(names, name)
	}
	if err := rows.Err(); err != nil {
		reportIndexError(err)
		return []string{}
	}
	return names
}

// SharedIndex's existing methods have no error return.
func reportIndexError(err error) {
	if err != nil {
		log.Printf("SharedIndex SQLite: %v", err)
	}
}
