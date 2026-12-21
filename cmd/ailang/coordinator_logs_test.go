//go:build !ailang_lang

package main

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/sunholo-data/ailang/internal/ops/coordinator"
)

func TestCoordinatorLogs_LocalNotFoundHintsRemote(t *testing.T) {
	t.Setenv("AILANG_STORAGE", "")
	stateDir := t.TempDir()
	dbPath := filepath.Join(stateDir, "coordinator.db")
	store, err := coordinator.NewSQLiteStore(dbPath)
	if err != nil {
		t.Fatalf("NewSQLiteStore: %v", err)
	}
	if err := store.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}

	err = coordinatorLogs([]string{"task-missing-123", "--state-dir", stateDir})
	if err == nil {
		t.Fatal("expected error for missing task, got nil")
	}
	if !strings.Contains(err.Error(), "--remote gcp") {
		t.Errorf("error should hint --remote gcp, got: %v", err)
	}
}
