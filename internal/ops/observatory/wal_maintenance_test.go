package observatory

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"
)

// TestWALSizeMB_NoFile returns 0 when the WAL file doesn't exist.
func TestWALSizeMB_NoFile(t *testing.T) {
	tmp := t.TempDir()
	dbPath := filepath.Join(tmp, "nonexistent.db")
	if got := WALSizeMB(dbPath); got != 0 {
		t.Errorf("WALSizeMB(no file) = %d, want 0", got)
	}
}

// TestWALSizeMB_ReadsRealSize seeds a fake WAL file of known byte count
// and asserts the MB rounding matches.
func TestWALSizeMB_ReadsRealSize(t *testing.T) {
	tmp := t.TempDir()
	dbPath := filepath.Join(tmp, "test.db")
	walPath := dbPath + "-wal"
	// Write a 5 MB sentinel
	data := make([]byte, 5*1024*1024)
	if err := os.WriteFile(walPath, data, 0644); err != nil {
		t.Fatalf("seed WAL: %v", err)
	}
	if got, want := WALSizeMB(dbPath), int64(5); got != want {
		t.Errorf("WALSizeMB(5MB seed) = %d, want %d", got, want)
	}
}

// TestWalCheckpointThreshold_Default returns the constant when env unset.
func TestWalCheckpointThreshold_Default(t *testing.T) {
	prev, hadPrev := os.LookupEnv("AILANG_OBSERVATORY_WAL_CHECKPOINT_MB")
	os.Unsetenv("AILANG_OBSERVATORY_WAL_CHECKPOINT_MB")
	defer func() {
		if hadPrev {
			os.Setenv("AILANG_OBSERVATORY_WAL_CHECKPOINT_MB", prev)
		}
	}()
	if got, want := walCheckpointThresholdMB(), int64(DefaultWALCheckpointThresholdMB); got != want {
		t.Errorf("walCheckpointThresholdMB() = %d, want %d", got, want)
	}
}

// TestWalCheckpointThreshold_EnvOverride honors a positive integer env value.
func TestWalCheckpointThreshold_EnvOverride(t *testing.T) {
	t.Setenv("AILANG_OBSERVATORY_WAL_CHECKPOINT_MB", "512")
	if got, want := walCheckpointThresholdMB(), int64(512); got != want {
		t.Errorf("walCheckpointThresholdMB() with env=512 = %d, want %d", got, want)
	}
}

// TestWalCheckpointThreshold_InvalidEnvFallsBack ignores garbage/zero/negative
// values and falls back to the default.
func TestWalCheckpointThreshold_InvalidEnvFallsBack(t *testing.T) {
	cases := []string{"not-a-number", "0", "-100", ""}
	for _, v := range cases {
		t.Run(v, func(t *testing.T) {
			t.Setenv("AILANG_OBSERVATORY_WAL_CHECKPOINT_MB", v)
			if got, want := walCheckpointThresholdMB(), int64(DefaultWALCheckpointThresholdMB); got != want {
				t.Errorf("threshold with env=%q = %d, want default %d", v, got, want)
			}
		})
	}
}

// TestMaybeCheckpointWAL_BelowThreshold no-ops without opening the DB.
// We seed a small (1MB) WAL and a high (10GB) threshold so the fast path runs.
func TestMaybeCheckpointWAL_BelowThreshold(t *testing.T) {
	tmp := t.TempDir()
	dbPath := filepath.Join(tmp, "test.db")
	walPath := dbPath + "-wal"
	if err := os.WriteFile(walPath, make([]byte, 1*1024*1024), 0644); err != nil {
		t.Fatalf("seed WAL: %v", err)
	}
	t.Setenv("AILANG_OBSERVATORY_WAL_CHECKPOINT_MB", "10000")
	before, after, did := MaybeCheckpointWAL(dbPath)
	if did {
		t.Errorf("did checkpoint when below threshold")
	}
	if before != 1 || after != 1 {
		t.Errorf("before=%d after=%d, want 1/1", before, after)
	}
}

// TestMaybeCheckpointWAL_AboveThreshold_NoRealDB attempts the checkpoint
// on a fake DB and asserts graceful behavior. A real WAL needs a real DB
// for sqlite to checkpoint into; here we just confirm the function does
// NOT panic and reports the error path cleanly.
//
// Real end-to-end coverage is by integration: server runs CheckHealth on
// startup, which now invokes MaybeCheckpointWAL. The 2026-05-23 manual
// verification (5.4 GB WAL -> 0 bytes after sqlite3 PRAGMA wal_checkpoint
// TRUNCATE) confirms the underlying SQLite mechanism works as expected.
func TestMaybeCheckpointWAL_AboveThreshold_NoRealDB(t *testing.T) {
	tmp := t.TempDir()
	dbPath := filepath.Join(tmp, "test.db")
	walPath := dbPath + "-wal"
	// Seed a "5 MB WAL" with no real DB behind it.
	if err := os.WriteFile(walPath, make([]byte, 5*1024*1024), 0644); err != nil {
		t.Fatalf("seed WAL: %v", err)
	}
	t.Setenv("AILANG_OBSERVATORY_WAL_CHECKPOINT_MB", "1") // force trigger
	before, _, _ := MaybeCheckpointWAL(dbPath)
	if before != 5 {
		t.Errorf("before = %d, want 5", before)
	}
	// We don't assert on after / did: behavior depends on whether sqlite
	// will open a missing DB (creates it), and whether the WAL header is
	// valid. The test's job is to confirm no panic and the call returns.
}

func TestStore_CheckpointWAL(t *testing.T) {
	dbPath := filepath.Join(t.TempDir(), "observatory.db")
	store, err := OpenStore(dbPath)
	if err != nil {
		t.Fatalf("OpenStore: %v", err)
	}
	defer store.Close()

	ctx := context.Background()
	if _, err := store.db.ExecContext(ctx, `INSERT INTO spans (id, trace_id, name, kind, status, start_time, duration_ms) VALUES ('s1', 't1', 'op', 'internal', 'ok', ?, 1)`, time.Now().UTC().Format(time.RFC3339)); err != nil {
		t.Fatalf("insert span: %v", err)
	}

	if busy, _, _, err := store.CheckpointWAL(ctx, false); err != nil {
		t.Fatalf("CheckpointWAL(passive): %v", err)
	} else if busy != 0 {
		t.Fatalf("CheckpointWAL(passive) busy=%d, want 0", busy)
	}

	if busy, _, _, err := store.CheckpointWAL(ctx, true); err != nil {
		t.Fatalf("CheckpointWAL(truncate): %v", err)
	} else if busy != 0 {
		t.Fatalf("CheckpointWAL(truncate) busy=%d, want 0", busy)
	}
}

func TestStore_RunMaintenance_PrunesAndRespectsStamp(t *testing.T) {
	dbPath := filepath.Join(t.TempDir(), "observatory.db")
	store, err := OpenStore(dbPath)
	if err != nil {
		t.Fatalf("OpenStore: %v", err)
	}
	defer store.Close()

	ctx := context.Background()
	oldTime := time.Now().Add(-10 * 24 * time.Hour).UTC().Format(time.RFC3339)
	newTime := time.Now().UTC().Format(time.RFC3339)
	if _, err := store.db.ExecContext(ctx, `INSERT INTO spans (id, trace_id, name, kind, status, start_time, duration_ms) VALUES ('old', 't1', 'op', 'internal', 'ok', ?, 1), ('new', 't2', 'op', 'internal', 'ok', ?, 1)`, oldTime, newTime); err != nil {
		t.Fatalf("seed spans: %v", err)
	}

	stats, err := store.RunMaintenance(ctx)
	if err != nil {
		t.Fatalf("RunMaintenance: %v", err)
	}
	if stats.SpansDeleted != 1 {
		t.Fatalf("SpansDeleted = %d, want 1", stats.SpansDeleted)
	}
	if !RetentionRanWithin(dbPath, RetentionFreshFor) {
		t.Fatalf("expected retention stamp to be written")
	}

	// Insert another old span while stamp is fresh: RunMaintenance should skip
	// retention and still run the passive WAL checkpoint cleanly.
	if _, err := store.db.ExecContext(ctx, `INSERT INTO spans (id, trace_id, name, kind, status, start_time, duration_ms) VALUES ('old2', 't3', 'op', 'internal', 'ok', ?, 1)`, oldTime); err != nil {
		t.Fatalf("seed old2 span: %v", err)
	}
	stats2, err := store.RunMaintenance(ctx)
	if err != nil {
		t.Fatalf("second RunMaintenance: %v", err)
	}
	if stats2.SpansDeleted != 0 {
		t.Fatalf("expected retention skipped while stamp is fresh, got SpansDeleted=%d", stats2.SpansDeleted)
	}
}

func TestStore_RunMaintenanceLoop_TicksAndStopsOnCancel(t *testing.T) {
	dbPath := filepath.Join(t.TempDir(), "observatory.db")
	store, err := OpenStore(dbPath)
	if err != nil {
		t.Fatalf("OpenStore: %v", err)
	}
	defer store.Close()

	oldTime := time.Now().Add(-10 * 24 * time.Hour).UTC().Format(time.RFC3339)
	if _, err := store.db.Exec(`INSERT INTO spans (id, trace_id, name, kind, status, start_time, duration_ms) VALUES ('old', 't1', 'op', 'internal', 'ok', ?, 1)`, oldTime); err != nil {
		t.Fatalf("seed span: %v", err)
	}

	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() {
		defer close(done)
		store.RunMaintenanceLoop(ctx, 15*time.Millisecond)
	}()

	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		var count int
		if err := store.db.QueryRow(`SELECT COUNT(*) FROM spans WHERE id = 'old'`).Scan(&count); err == nil && count == 0 {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	var remaining int
	if err := store.db.QueryRow(`SELECT COUNT(*) FROM spans WHERE id = 'old'`).Scan(&remaining); err != nil {
		t.Fatalf("query remaining: %v", err)
	}
	if remaining != 0 {
		t.Fatalf("expected maintenance loop to prune old span, remaining=%d", remaining)
	}

	cancel()
	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatalf("RunMaintenanceLoop did not exit after context cancellation")
	}
}
