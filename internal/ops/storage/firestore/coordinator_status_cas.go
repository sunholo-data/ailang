package firestore

import (
	"context"
	"fmt"
	"time"

	"cloud.google.com/go/firestore"

	"github.com/sunholo-data/ailang/internal/ops/coordinator"
	"github.com/sunholo-data/ailang/internal/ops/mapval"
)

// casStatusUpdates builds the Firestore field updates for CompareAndSetTaskStatus.
// When next finishes an execution (StampsCompletedAt), completed_at is stamped
// in the same conditional transaction so readers like credentialLaneHolder see
// the finish clock (M-CLOUD-RETRY-AND-LANE-LIMITS D3).
func casStatusUpdates(next coordinator.TaskStatus, now time.Time) []firestore.Update {
	updates := []firestore.Update{{Path: "status", Value: string(next)}}
	if coordinator.StampsCompletedAt(next) {
		updates = append(updates, firestore.Update{Path: "completed_at", Value: now})
	}
	return updates
}

// CompareAndSetTaskStatus sets a task's status only if it currently holds one of
// the expected values (M-COMPLETION-PATH-PARITY M1 / C1).
//
// Firestore has no conditional UPDATE, so the read and the write must be one
// transaction. Without it the check and the write race: two finalizers could both
// read "running", both decide the write is valid, and the slower one land last —
// which is the same regression by a different route.
func (s *CoordinatorStore) CompareAndSetTaskStatus(ctx context.Context, id string, expected []coordinator.TaskStatus, next coordinator.TaskStatus) (bool, error) {
	if id == "" {
		return false, fmt.Errorf("task id is required")
	}
	if len(expected) == 0 {
		return false, fmt.Errorf("CompareAndSetTaskStatus requires at least one expected status: an unconditional write is what this exists to prevent")
	}

	allowed := make(map[string]bool, len(expected))
	for _, st := range expected {
		allowed[string(st)] = true
	}

	ref := s.client.Doc(collTasks, id)
	var applied bool

	err := s.client.RunTransaction(ctx, func(ctx context.Context, tx *firestore.Transaction) error {
		applied = false
		doc, err := tx.Get(ref)
		if err != nil {
			return fmt.Errorf("reading task %s: %w", id, err)
		}
		current := mapval.String(doc.Data(), "status")
		if !allowed[current] {
			// Not an error: the record advanced past what this finalisation was
			// told about, so the effect is superseded.
			return nil
		}
		applied = true
		return tx.Update(ref, casStatusUpdates(next, time.Now()))
	})
	if err != nil {
		return false, fmt.Errorf("failed to compare-and-set status for %s: %w", id, err)
	}
	return applied, nil
}

// updateTaskIfStatus applies updates only while the task's status is one of
// expected, in one transaction. It returns whether it applied and the status
// it found, so a refusal can say what the task had become.
func (s *CoordinatorStore) updateTaskIfStatus(ctx context.Context, id string, expected []coordinator.TaskStatus, updates []firestore.Update) (bool, string, error) {
	ref := s.client.Doc(collTasks, id)
	var applied bool
	var current string
	err := s.client.RunTransaction(ctx, func(ctx context.Context, tx *firestore.Transaction) error {
		applied = false
		doc, err := tx.Get(ref)
		if err != nil {
			return fmt.Errorf("reading task %s: %w", id, err)
		}
		current = mapval.String(doc.Data(), "status")
		for _, st := range expected {
			if current == string(st) {
				applied = true
				return tx.Update(ref, updates)
			}
		}
		return nil
	})
	if err != nil {
		return false, current, err
	}
	if applied {
		s.invalidateStatsCache()
	}
	return applied, current, nil
}
