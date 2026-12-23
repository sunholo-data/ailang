package embed_test

import (
	"context"
	"testing"

	"github.com/sunholo-data/ailang/pkg/embed"
)

type stubApprover struct{}

func (stubApprover) Approve(_ context.Context, _, _ string) error { return nil }

var _ embed.SecretApprover = stubApprover{}

func TestRecordFields(t *testing.T) {
	rec, err := embed.FromGo(map[string]any{"granted": true, "reason": "ok"})
	if err != nil {
		t.Fatalf("FromGo record: %v", err)
	}
	got, err := embed.RecordFields(rec)
	if err != nil {
		t.Fatalf("RecordFields(record): %v", err)
	}
	if got["granted"] != true || got["reason"] != "ok" {
		t.Fatalf("RecordFields = %#v, want granted=true reason=ok", got)
	}

	nonRec, err := embed.FromGo("not-a-record")
	if err != nil {
		t.Fatalf("FromGo string: %v", err)
	}
	if _, err := embed.RecordFields(nonRec); err == nil {
		t.Fatalf("RecordFields(string) succeeded, want error")
	}
}
