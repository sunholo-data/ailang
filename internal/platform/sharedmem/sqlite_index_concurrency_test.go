package sharedmem

import (
	"fmt"
	"path/filepath"
	"sync"
	"testing"
)

func TestSQLiteIndexConcurrentWriters(t *testing.T) {
	path := filepath.Join(t.TempDir(), "concurrent.db")
	reader := openTestIndex(t, path)
	var workers sync.WaitGroup
	for worker := range 4 {
		workers.Go(func() {
			idx, err := OpenIndex(path)
			if err != nil {
				t.Error(err)
				return
			}
			defer idx.Close()
			for i := range 20 {
				idx.Upsert("writes", fmt.Sprintf("%d-%d", worker, i), -1, 1, 1)
			}
		})
	}
	workers.Wait()
	if got := reader.EntryCount("writes"); got != 80 {
		t.Fatalf("got %d committed rows, want 80", got)
	}
}
