package sharedmem

import (
	"path/filepath"
	"reflect"
	"testing"

	"github.com/sunholo-data/ailang/internal/effects"
)

func openTestIndex(t *testing.T, path string) effects.PersistentSharedIndex {
	t.Helper()
	idx, err := OpenIndex(path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { idx.Close() })
	return idx
}

func TestSQLiteIndexReopen(t *testing.T) {
	path := filepath.Join(t.TempDir(), "store.db")
	cache, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer cache.Close()
	cache.Put("frame", []byte("saved"))
	idx := openTestIndex(t, path)
	idx.Upsert("b", "same", -1, 2, 3)
	idx.UpsertWithEmbedding("a", "same", -2, []float64{1, 2}, 4, 5)
	idx.Upsert("a", "delete", 3, 0, 0)
	idx.Delete("a", "delete")
	if err := idx.Close(); err != nil {
		t.Fatal(err)
	}
	idx = openTestIndex(t, path)
	if idx.EntryCount("a") != 1 || idx.EntryCount("b") != 1 || !reflect.DeepEqual(idx.Namespaces(), []string{"a", "b"}) {
		t.Fatalf("unexpected index state: %v", idx.Namespaces())
	}
	if hits := idx.FindSimilarSimHash("b", -1, 1, 0, effects.DeterminismStrict); !reflect.DeepEqual(hits, []effects.SearchResult{{Key: "same", Score: 1, Version: 2, Timestamp: 3}}) {
		t.Fatalf("unexpected SimHash hits: %v", hits)
	}
	if hits := idx.FindSimilarByEmbedding("a", []float64{1, 2}, 1, 0, effects.DeterminismStrict); len(hits) != 1 || hits[0].Version != 4 || hits[0].Timestamp != 5 {
		t.Fatalf("unexpected embedding hits: %v", hits)
	}
	if value, ok := cache.Get("frame"); !ok || string(value) != "saved" {
		t.Fatalf("existing frame changed: %q, %t", value, ok)
	}
	if unexpected, err := OpenIndex(filepath.Dir(path)); err == nil {
		unexpected.Close()
		t.Fatal("opened a directory as a database")
	}
}

func TestSQLiteIndexStrictParity(t *testing.T) {
	path := filepath.Join(t.TempDir(), "index.db")
	writer := openTestIndex(t, path)
	reader := openTestIndex(t, path)
	memory := effects.NewInMemorySharedIndex()
	for _, idx := range []effects.SharedIndex{writer, memory} {
		idx.UpsertWithEmbedding("ns", "é", -1, []float64{1}, 2, 3)
		idx.UpsertWithEmbedding("ns", "b", -3, []float64{0.123456789012345, 1}, 3, 4)
		idx.UpsertWithEmbedding("ns", "B", -3, []float64{0.123456789012345, 1}, 4, 5)
		idx.UpsertWithEmbedding("ns", "A", -4, []float64{1, 0}, 5, 6)
		idx.Upsert("ns", "A", -4, 6, 7)
	}
	mode := effects.DeterminismStrict
	query := []float64{1, 0.456789012345678}
	for _, ns := range []string{"ns", "missing"} {
		for _, scan := range []int{0, 1, 2, 3} {
			for _, top := range []int{0, 1, 2} {
				if got, want := reader.FindSimilarSimHash(ns, -3, top, scan, mode), memory.FindSimilarSimHash(ns, -3, top, scan, mode); !reflect.DeepEqual(got, want) {
					t.Fatalf("SimHash %q top=%d scan=%d: got %v, want %v", ns, top, scan, got, want)
				}
				if got, want := reader.FindSimilarByEmbedding(ns, query, top, scan, mode), memory.FindSimilarByEmbedding(ns, query, top, scan, mode); !reflect.DeepEqual(got, want) {
					t.Fatalf("embedding %q top=%d scan=%d: got %v, want %v", ns, top, scan, got, want)
				}
			}
		}
	}
}
