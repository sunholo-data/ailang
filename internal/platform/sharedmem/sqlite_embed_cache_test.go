package sharedmem

import (
	"errors"
	"path/filepath"
	"reflect"
	"testing"
	"time"

	"github.com/sunholo-data/ailang/internal/effects"
)

type stubEmbedder struct {
	effects.Embedder
	model string
	calls int
	err   error
}

func (s *stubEmbedder) ModelName() string { return s.model }
func (s *stubEmbedder) Embed(string) ([]float32, error) {
	s.calls++
	return []float32{0.25, 1}, s.err
}

func TestSQLiteEmbeddingCache(t *testing.T) {
	path := filepath.Join(t.TempDir(), "cache.db")
	store, err := NewSQLiteSharedCache(path)
	if err != nil {
		t.Fatal(err)
	}
	stub := &stubEmbedder{model: "first"}
	check := func(e effects.Embedder, wantCalls int) {
		t.Helper()
		got, err := e.Embed("text")
		if err != nil || !reflect.DeepEqual(got, []float32{0.25, 1}) || stub.calls != wantCalls {
			t.Fatalf("got %v, %v, provider calls %d; want %d", got, err, stub.calls, wantCalls)
		}
	}
	cache := effects.NewCachedEmbedder(stub, store, "test", time.Hour)
	check(cache, 1)
	check(cache, 1)
	if err := store.Close(); err != nil {
		t.Fatal(err)
	}
	store, err = NewSQLiteSharedCache(path)
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	cache = effects.NewCachedEmbedder(stub, store, "test", time.Hour)
	check(cache, 1)
	check(effects.NewCachedEmbedder(stub, store, "other", time.Hour), 2)
	stub.model = "second"
	check(effects.NewCachedEmbedder(stub, store, "test", time.Hour), 3)
	stub.model = "expired"
	check(effects.NewCachedEmbedder(stub, store, "test", time.Nanosecond), 4)
	check(effects.NewCachedEmbedder(stub, store, "test", time.Hour), 5)

	stub.err = errors.New("provider failed")
	if _, err := cache.Embed("failed"); !errors.Is(err, stub.err) {
		t.Fatalf("got %v", err)
	}
	stub.err = nil
	if _, err := cache.Embed("failed"); err != nil || stub.calls != 7 {
		t.Fatalf("failed response was cached: %v, %d", err, stub.calls)
	}
	key := effects.EmbedCacheKeyPrefix + "collision"
	store.Put(key, []byte("unrelated"))
	if _, err := store.GetCachedEmbedding(key, "model", 1); err == nil {
		t.Fatal("read accepted an unrelated frame")
	}
	if err := store.PutCachedEmbedding(key, "model", []float32{0.5}, 1, 2); err == nil {
		t.Fatal("write accepted an unrelated frame")
	}
	if value, _ := store.Get(key); string(value) != "unrelated" {
		t.Fatalf("collision damaged original: %q", value)
	}
	if err := store.Close(); err != nil {
		t.Fatal(err)
	}
	if _, err := cache.Embed("text"); err == nil || stub.calls != 7 {
		t.Fatalf("read failure treated as cache miss: %v, %d", err, stub.calls)
	}
}
