package firestore

import (
	"context"
	"encoding/json"
	"fmt"
	"sort"

	"cloud.google.com/go/firestore"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/sunholo-data/ailang/internal/ops/mapval"
	"github.com/sunholo-data/ailang/internal/ops/coordinator"
)

// collIntentLadder holds one document per ladder row (M-COUNTING-HOUSE-
// DISCIPLINE M7): the row as one JSON field, the same document SQLite keeps.
const collIntentLadder = "intent_ladder"

func decodeLadder(data map[string]interface{}, id string) (coordinator.LadderRow, error) {
	var r coordinator.LadderRow
	if err := json.Unmarshal([]byte(mapval.String(data, "data")), &r); err != nil {
		return r, fmt.Errorf("ladder row %s: %w", id, err)
	}
	return r, nil
}

// UpdateLadderRow implements coordinator.IntentLadderStore in a transaction.
func (s *CoordinatorStore) UpdateLadderRow(ctx context.Context, id string, fn func(*coordinator.LadderRow, bool) (bool, error)) (*coordinator.LadderRow, error) {
	if id == "" {
		return nil, fmt.Errorf("ladder row: id is required")
	}
	ref := s.client.Doc(collIntentLadder, id)
	var out coordinator.LadderRow
	err := s.client.RunTransaction(ctx, func(ctx context.Context, tx *firestore.Transaction) error {
		row := coordinator.LadderRow{}
		found := true
		doc, err := tx.Get(ref)
		switch {
		case status.Code(err) == codes.NotFound:
			found = false
		case err != nil:
			return err
		default:
			if row, err = decodeLadder(doc.Data(), id); err != nil {
				return err
			}
		}
		write, err := fn(&row, found)
		out = row
		if err != nil || !write {
			return err
		}
		raw, err := json.Marshal(row)
		if err != nil {
			return err
		}
		return tx.Set(ref, map[string]interface{}{"data": string(raw), "updated_at": row.UpdatedAt})
	})
	if err != nil {
		return nil, err
	}
	return &out, nil
}

// ListLadderRows implements coordinator.IntentLadderStore.
func (s *CoordinatorStore) ListLadderRows(ctx context.Context) ([]*coordinator.LadderRow, error) {
	docs, err := s.client.Collection(collIntentLadder).Documents(ctx).GetAll()
	if err != nil {
		return nil, err
	}
	out := make([]*coordinator.LadderRow, 0, len(docs))
	for _, d := range docs {
		r, err := decodeLadder(d.Data(), d.Ref.ID)
		if err != nil {
			return nil, err
		}
		out = append(out, &r)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Key.ID() < out[j].Key.ID() })
	return out, nil
}

var _ coordinator.IntentLadderStore = (*CoordinatorStore)(nil)
