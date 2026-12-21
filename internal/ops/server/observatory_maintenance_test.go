package server

import (
	"context"
	"path/filepath"
	"testing"
	"time"

	"github.com/sunholo-data/ailang/internal/ops/observatory"
)

func TestServer_ObservatoryMaintenanceStartsAndStopsCleanly(t *testing.T) {
	tmp := t.TempDir()
	msgDB := filepath.Join(tmp, "messages.db")
	obsDB := filepath.Join(tmp, "observatory.db")

	srv, err := NewServer(
		msgDB,
		"127.0.0.1:0",
		WithObservatoryDB(obsDB),
		WithObservatoryMaintenanceInterval(15*time.Millisecond),
	)
	if err != nil {
		t.Fatalf("NewServer: %v", err)
	}

	sb, ok := srv.obsBackend.(*observatory.SQLiteBackend)
	if !ok || sb == nil || sb.Store() == nil {
		t.Fatalf("expected SQLiteBackend observatory store")
	}

	// Seed an expired span so we verify the maintenance loop actually runs.
	oldTime := time.Now().Add(-10 * 24 * time.Hour).UTC().Format(time.RFC3339)
	if _, err := sb.DB().ExecContext(context.Background(),
		`INSERT INTO spans (id, trace_id, name, kind, status, start_time, duration_ms) VALUES ('expired', 't1', 'op', 'internal', 'ok', ?, 1)`,
		oldTime,
	); err != nil {
		t.Fatalf("seed expired span: %v", err)
	}

	srv.startObservatoryMaintenance()
	// Second start is a no-op (no duplicate goroutine).
	srv.startObservatoryMaintenance()

	deadline := time.Now().Add(2 * time.Second)
	var remaining = 1
	for time.Now().Before(deadline) {
		if err := sb.DB().QueryRow(`SELECT COUNT(*) FROM spans WHERE id = 'expired'`).Scan(&remaining); err == nil && remaining == 0 {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	if remaining != 0 {
		srv.Close()
		t.Fatalf("expected server maintenance loop to prune expired span, remaining=%d", remaining)
	}

	if err := srv.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}
	// Calling stopObservatoryMaintenance again is a safe no-op.
	srv.stopObservatoryMaintenance()
}
