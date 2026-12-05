package pkg

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"sync"
	"testing"
	"time"
)

func TestSkipVanished(t *testing.T) {
	root := filepath.Join("a", "pkg")
	called := 0
	inner := func(string, os.FileInfo, error) error { called++; return errors.New("inner saw it") }
	fn := SkipVanished(root, inner)

	// A child removed between readdir and lstat is skipped without reaching fn.
	if err := fn(filepath.Join(root, ".lib.tmp"), nil, fmt.Errorf("lstat: %w", fs.ErrNotExist)); err != nil || called != 0 {
		t.Fatalf("vanished child: err=%v called=%d, want nil and 0", err, called)
	}
	// The root vanishing is still the caller's error.
	if err := fn(root+string(filepath.Separator), nil, fs.ErrNotExist); err == nil || called != 1 {
		t.Fatalf("vanished root must reach fn: err=%v called=%d", err, called)
	}
	// Any other error is the caller's too.
	if err := fn(filepath.Join(root, "x.ail"), nil, fs.ErrPermission); err == nil || called != 2 {
		t.Fatalf("permission error must reach fn: err=%v called=%d", err, called)
	}
}

// TestContentHashToleratesConcurrentAtomicWrites is the shared-checkout case:
// one agent writes its package's source by temp file + rename while a
// dependent's `ailang lock` hashes the package. Before SkipVanished, a hash that
// listed the temp file and then lstat'ed it after the rename failed the whole
// lock (6 times in a 10-minute spike, 2026-12-05).
func TestContentHashToleratesConcurrentAtomicWrites(t *testing.T) {
	dir := t.TempDir()
	lib := filepath.Join(dir, "lib.ail")
	write := func(i int) error {
		tmp := filepath.Join(dir, ".lib.tmp")
		if err := os.WriteFile(tmp, []byte(fmt.Sprintf("module spike/core/lib\nexport pure func value() -> int = %d\n", i)), 0o644); err != nil {
			return err
		}
		// Windows refuses a rename over a file another handle has open
		// (the hasher reading lib.ail): an editor retries, and so does this
		// writer. The hasher, not the writer, is under test.
		for attempt := 0; ; attempt++ {
			err := os.Rename(tmp, lib)
			if err == nil || runtime.GOOS != "windows" || attempt >= 1000 {
				return err
			}
			time.Sleep(time.Millisecond)
		}
	}
	if err := write(0); err != nil {
		t.Fatal(err)
	}

	stop := make(chan struct{})
	var wg sync.WaitGroup
	wg.Add(1)
	go func() {
		defer wg.Done()
		for i := 1; ; i++ {
			select {
			case <-stop:
				return
			default:
			}
			if err := write(i); err != nil {
				t.Errorf("writer: %v", err)
				return
			}
		}
	}()

	deadline := time.Now().Add(2 * time.Second)
	hashes, failures := 0, 0
	var first error
	for time.Now().Before(deadline) {
		if _, err := ContentHash(dir); err != nil {
			failures++
			if first == nil {
				first = err
			}
		}
		hashes++
	}
	close(stop)
	wg.Wait()
	if failures > 0 {
		t.Fatalf("%d of %d hashes failed under concurrent atomic writes; first: %v", failures, hashes, first)
	}
}
