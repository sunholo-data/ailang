package pkg

import (
	"strings"
	"testing"
)

// M-PKG-PARALLEL-AGENTS Sprint 3, M1: the lock records checkpoint resolution
// and announces it with a schema older binaries refuse (V35), so no binary can
// silently build a checkpointed dependency from live source.

func pathEntry(name string) LockedPackage {
	return LockedPackage{Name: name, Version: "0.1.0", ContentHash: "sha256:aa", Source: "path", Path: "../" + name}
}

func TestLockSchemaV2OnlyWithCheckpointEntries(t *testing.T) {
	dir := t.TempDir()
	plain := NewLockFile([]LockedPackage{pathEntry("demo/core")}, "test")
	if err := plain.Save(dir); err != nil {
		t.Fatal(err)
	}
	got, err := LoadLockFile(dir)
	if err != nil {
		t.Fatal(err)
	}
	if got.Schema != LockFileSchema {
		t.Fatalf("no checkpoint entry: schema %q, want %q", got.Schema, LockFileSchema)
	}

	cp := pathEntry("demo/core")
	cp.CheckpointDigest = "sha256:bb"
	cp.CheckpointDir = "/store/demo/core/bb"
	withCP := NewLockFile([]LockedPackage{cp, pathEntry("demo/util")}, "test")
	if err := withCP.Save(dir); err != nil {
		t.Fatal(err)
	}
	got, err = LoadLockFile(dir)
	if err != nil {
		t.Fatalf("this binary must read the v2 lock it writes: %v", err)
	}
	if got.Schema != LockFileSchemaV2 {
		t.Fatalf("checkpoint entry: schema %q, want %q", got.Schema, LockFileSchemaV2)
	}
	e, _ := got.FindPackage("demo/core")
	if e.CheckpointDigest != "sha256:bb" || e.CheckpointDir != "/store/demo/core/bb" {
		t.Fatalf("checkpoint fields lost in round trip: %+v", e)
	}
}

func TestLockValidateCheckpointEntries(t *testing.T) {
	for name, tc := range map[string]struct {
		mutate func(*LockFile)
		want   string
	}{
		"v1 carrying a checkpoint": {func(lf *LockFile) { lf.Schema = LockFileSchema }, "requires schema " + LockFileSchemaV2},
		"registry checkpoint":      {func(lf *LockFile) { lf.Packages[0].Source = "registry" }, "only a path dependency"},
		"digest without dir":       {func(lf *LockFile) { lf.Packages[0].CheckpointDir = "" }, "checkpoint_dir"},
		"dir without digest":       {func(lf *LockFile) { lf.Packages[0].CheckpointDigest = "" }, "checkpoint_digest"},
		"unknown schema":           {func(lf *LockFile) { lf.Schema = "ailang.lock/v3" }, "unsupported lock file schema"},
	} {
		t.Run(name, func(t *testing.T) {
			cp := pathEntry("demo/core")
			cp.CheckpointDigest, cp.CheckpointDir = "sha256:bb", "/store/bb"
			lf := NewLockFile([]LockedPackage{cp}, "test")
			lf.Schema = LockFileSchemaV2
			tc.mutate(lf)
			if err := lf.Validate(); err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("want %q, got %v", tc.want, err)
			}
		})
	}
}
