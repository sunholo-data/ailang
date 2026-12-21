package firestore

import (
	"testing"
	"time"

	"github.com/sunholo-data/ailang/internal/ops/coordinator"
)

// TestCASStatusUpdates_StampsCompletedAtParity verifies that Firestore's
// CompareAndSetTaskStatus update payload stamps completed_at for every status
// where SQLite's CompareAndSetTaskStatus stamps it (M-CLOUD-RETRY-AND-LANE-LIMITS D3).
func TestCASStatusUpdates_StampsCompletedAtParity(t *testing.T) {
	now := time.Date(2026, 12, 15, 12, 0, 0, 0, time.UTC)

	for _, status := range coordinator.AllTaskStatuses() {
		updates := casStatusUpdates(status, now)
		wantStamp := coordinator.StampsCompletedAt(status)

		var sawStatus, sawCompletedAt bool
		for _, u := range updates {
			switch u.Path {
			case "status":
				sawStatus = true
				if u.Value != string(status) {
					t.Errorf("status=%s: status update value = %v, want %q", status, u.Value, string(status))
				}
			case "completed_at":
				sawCompletedAt = true
				if ts, ok := u.Value.(time.Time); !ok || !ts.Equal(now) {
					t.Errorf("status=%s: completed_at update value = %v, want %v", status, u.Value, now)
				}
			}
		}
		if !sawStatus {
			t.Errorf("status=%s: missing status update", status)
		}
		if sawCompletedAt != wantStamp {
			t.Errorf("status=%s: sawCompletedAt=%v, want %v", status, sawCompletedAt, wantStamp)
		}
	}
}
