package firestore

import (
	"context"
	"fmt"
	"os"
	"testing"
	"time"

	"github.com/sunholo-data/ailang/internal/ops/coordinator"
)

// The ladder row round-trips through a transaction, and an update that
// declines to write leaves the stored row alone.
//
//	AILANG_FIRESTORE_LIVE_TEST_PROJECT=ailang-multivac-dev go test ./internal/storage/firestore/ -run LadderRow -count=1
func TestLadderRowRoundTrip_Live(t *testing.T) {
	project := os.Getenv("AILANG_FIRESTORE_LIVE_TEST_PROJECT") //nolint:forbidigo // opt-in live test knob, never read by the product
	if project == "" {
		t.Skip("set AILANG_FIRESTORE_LIVE_TEST_PROJECT to run against a real Firestore project")
	}
	ctx := context.Background()
	client, err := NewClientForProject(ctx, project)
	if err != nil {
		t.Fatal(err)
	}
	s := NewCoordinatorStore(client)
	k := coordinator.LadderKey{AgentID: fmt.Sprintf("live-ladder-%d", time.Now().UnixNano()), Kind: coordinator.KindHandoff, Target: "a/b"}
	t.Cleanup(func() {
		if _, err := client.Doc(collIntentLadder, k.ID()).Delete(context.Background()); err != nil {
			t.Errorf("cleanup: deleting %s: %v", k.ID(), err)
		}
		client.Close()
	})

	now := time.Now().UTC().Truncate(time.Second)
	if _, err := s.UpdateLadderRow(ctx, k.ID(), func(r *coordinator.LadderRow, found bool) (bool, error) {
		if found {
			t.Fatal("a fresh key was found")
		}
		*r = coordinator.NewLadderRow(k, coordinator.TierAct, now)
		r.Evidence.Decided = 3
		return true, nil
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := s.UpdateLadderRow(ctx, k.ID(), func(r *coordinator.LadderRow, _ bool) (bool, error) {
		r.Tier = coordinator.TierOff
		return false, nil // declined: nothing is written
	}); err != nil {
		t.Fatal(err)
	}
	rows, err := s.ListLadderRows(ctx)
	if err != nil {
		t.Fatal(err)
	}
	for _, r := range rows {
		if r.Key == k {
			if r.Tier != coordinator.TierAct || r.Evidence.Decided != 3 {
				t.Fatalf("round trip: %+v", r)
			}
			return
		}
	}
	t.Fatalf("row %s not listed", k.ID())
}
