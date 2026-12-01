package coordinator

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
)

// IntentLadderStore keeps the ladder's rows (intent_ladder.go). Implemented by
// the SQLite and Firestore task stores as one JSON document per row, the same
// document in both, so the stores cannot drift field by field. Optional,
// asserted on the task store like ShadowComparisonStore.
type IntentLadderStore interface {
	// UpdateLadderRow reads the row (found=false and a zero row when absent),
	// applies fn and writes the result when fn returns write=true. Atomic per
	// row: two completions can land on two instances at once.
	UpdateLadderRow(ctx context.Context, id string, fn func(row *LadderRow, found bool) (write bool, err error)) (*LadderRow, error)
	ListLadderRows(ctx context.Context) ([]*LadderRow, error)
}

func (s *SQLiteStore) migrateIntentLadder() error {
	_, err := s.db.Exec(`CREATE TABLE IF NOT EXISTS intent_ladder (
		id TEXT PRIMARY KEY,
		data TEXT NOT NULL,
		updated_at DATETIME NOT NULL
	)`)
	return err
}

// UpdateLadderRow implements IntentLadderStore.
func (s *SQLiteStore) UpdateLadderRow(ctx context.Context, id string, fn func(*LadderRow, bool) (bool, error)) (*LadderRow, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback() }()
	var row LadderRow
	found := true
	var data string
	switch err := tx.QueryRowContext(ctx, `SELECT data FROM intent_ladder WHERE id = ?`, id).Scan(&data); {
	case errors.Is(err, sql.ErrNoRows):
		found = false
	case err != nil:
		return nil, err
	default:
		if err := json.Unmarshal([]byte(data), &row); err != nil {
			return nil, fmt.Errorf("ladder row %s: %w", id, err)
		}
	}
	write, err := fn(&row, found)
	if err != nil || !write {
		return &row, err
	}
	raw, err := json.Marshal(row)
	if err != nil {
		return nil, err
	}
	if _, err := tx.ExecContext(ctx, `INSERT INTO intent_ladder (id, data, updated_at) VALUES (?, ?, ?)
		ON CONFLICT(id) DO UPDATE SET data = excluded.data, updated_at = excluded.updated_at`,
		id, string(raw), row.UpdatedAt.UTC()); err != nil {
		return nil, err
	}
	return &row, tx.Commit()
}

// ListLadderRows implements IntentLadderStore.
func (s *SQLiteStore) ListLadderRows(ctx context.Context) ([]*LadderRow, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT data FROM intent_ladder ORDER BY id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []*LadderRow
	for rows.Next() {
		var data string
		if err := rows.Scan(&data); err != nil {
			return nil, err
		}
		var r LadderRow
		if err := json.Unmarshal([]byte(data), &r); err != nil {
			return nil, err
		}
		out = append(out, &r)
	}
	return out, rows.Err()
}

var _ IntentLadderStore = (*SQLiteStore)(nil)
