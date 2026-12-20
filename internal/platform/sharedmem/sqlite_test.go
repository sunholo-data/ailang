package sharedmem

import (
	"github.com/sunholo-data/ailang/internal/effects"
	"path/filepath"
	"sync"
	"testing"
	"time"
)

func newTestSQLiteCache(t *testing.T) *SQLiteSharedCache {
	t.Helper()
	dir := t.TempDir()
	dbPath := filepath.Join(dir, "test_brain.db")
	cache, err := NewSQLiteSharedCache(dbPath)
	if err != nil {
		t.Fatalf("failed to create SQLiteSharedCache: %v", err)
	}
	t.Cleanup(func() { cache.Close() })
	return cache
}

// --- SharedCache interface compliance tests ---
// These mirror the InMemorySharedCache tests exactly.

func TestSQLiteSharedCache_Basic(t *testing.T) {
	cache := newTestSQLiteCache(t)

	// Test Put and Get
	cache.Put("key1", []byte("value1"))
	val, ok := cache.Get("key1")
	if !ok {
		t.Fatal("expected key1 to exist")
	}
	if string(val) != "value1" {
		t.Errorf("expected value1, got %s", val)
	}

	// Test Get non-existent
	val, ok = cache.Get("nonexistent")
	if ok {
		t.Error("expected nonexistent key to not exist")
	}
	if val != nil {
		t.Error("expected nil value for non-existent key")
	}
}

func TestSQLiteSharedCache_Delete(t *testing.T) {
	cache := newTestSQLiteCache(t)

	cache.Put("key1", []byte("value1"))
	cache.Delete("key1")

	_, ok := cache.Get("key1")
	if ok {
		t.Error("expected key1 to be deleted")
	}

	// Delete non-existent should not panic
	cache.Delete("nonexistent")
}

func TestSQLiteSharedCache_CAS(t *testing.T) {
	cache := newTestSQLiteCache(t)

	// Test create-if-absent (oldValue = nil)
	ok := cache.CAS("key1", nil, []byte("initial"))
	if !ok {
		t.Error("CAS with nil oldValue should succeed for new key")
	}

	val, _ := cache.Get("key1")
	if string(val) != "initial" {
		t.Errorf("expected initial, got %s", val)
	}

	// Test create-if-absent fails when key exists
	ok = cache.CAS("key1", nil, []byte("should_not_work"))
	if ok {
		t.Error("CAS with nil oldValue should fail when key exists")
	}

	// Test successful CAS
	ok = cache.CAS("key1", []byte("initial"), []byte("updated"))
	if !ok {
		t.Error("CAS should succeed when oldValue matches")
	}

	val, _ = cache.Get("key1")
	if string(val) != "updated" {
		t.Errorf("expected updated, got %s", val)
	}

	// Test failed CAS (wrong oldValue)
	ok = cache.CAS("key1", []byte("wrong"), []byte("should_not_work"))
	if ok {
		t.Error("CAS should fail when oldValue doesn't match")
	}

	// Test CAS on non-existent key with non-nil oldValue
	ok = cache.CAS("nonexistent", []byte("something"), []byte("value"))
	if ok {
		t.Error("CAS should fail for non-existent key with non-nil oldValue")
	}
}

func TestSQLiteSharedCache_Keys(t *testing.T) {
	cache := newTestSQLiteCache(t)

	cache.Put("c", []byte("3"))
	cache.Put("a", []byte("1"))
	cache.Put("b", []byte("2"))

	keys := cache.Keys()
	if len(keys) != 3 {
		t.Fatalf("expected 3 keys, got %d", len(keys))
	}
	// Keys are ordered by key ASC
	if keys[0] != "a" || keys[1] != "b" || keys[2] != "c" {
		t.Errorf("expected [a b c], got %v", keys)
	}
}

func TestSQLiteSharedCache_Len(t *testing.T) {
	cache := newTestSQLiteCache(t)

	if cache.Len() != 0 {
		t.Error("expected empty cache")
	}

	cache.Put("a", []byte("1"))
	cache.Put("b", []byte("2"))
	if cache.Len() != 2 {
		t.Errorf("expected 2, got %d", cache.Len())
	}
}

func TestSQLiteSharedCache_Overwrite(t *testing.T) {
	cache := newTestSQLiteCache(t)

	cache.Put("key", []byte("v1"))
	cache.Put("key", []byte("v2"))

	val, ok := cache.Get("key")
	if !ok || string(val) != "v2" {
		t.Errorf("expected v2 after overwrite, got %s", val)
	}
	if cache.Len() != 1 {
		t.Errorf("expected 1 key after overwrite, got %d", cache.Len())
	}
}

func TestSQLiteSharedCache_Persistence(t *testing.T) {
	dir := t.TempDir()
	dbPath := filepath.Join(dir, "persist_brain.db")

	// Write data
	cache1, err := NewSQLiteSharedCache(dbPath)
	if err != nil {
		t.Fatal(err)
	}
	cache1.Put("persistent_key", []byte("persistent_value"))
	cache1.Close()

	// Reopen and read
	cache2, err := NewSQLiteSharedCache(dbPath)
	if err != nil {
		t.Fatal(err)
	}
	defer cache2.Close()

	val, ok := cache2.Get("persistent_key")
	if !ok {
		t.Fatal("data should persist across close/reopen")
	}
	if string(val) != "persistent_value" {
		t.Errorf("expected persistent_value, got %s", val)
	}
}

// --- Extended brain-specific tests ---

func TestSQLiteSharedCache_PutFrame(t *testing.T) {
	cache := newTestSQLiteCache(t)

	f := effects.BrainFrame{
		Key:       "test_frame",
		Namespace: "resolutions",
		Value:     []byte(`{"content": "fix bug"}`),
		SimHash:   12345,
		Content:   "Fix the type inference bug in unify.go",
		Version:   1,
		Source:    "hook:commit",
	}
	if err := cache.PutFrame(f); err != nil {
		t.Fatalf("PutFrame failed: %v", err)
	}

	val, ok := cache.Get("test_frame")
	if !ok {
		t.Fatal("frame not stored")
	}
	if string(val) != `{"content": "fix bug"}` {
		t.Errorf("unexpected value: %s", val)
	}
}

func TestSQLiteSharedCache_SearchBySimHash(t *testing.T) {
	cache := newTestSQLiteCache(t)

	// Store frames with known SimHash values
	frames := []effects.BrainFrame{
		{Key: "f1", Namespace: "test", Value: []byte("v1"), SimHash: 0x0000000000000000, Content: "frame 1"},
		{Key: "f2", Namespace: "test", Value: []byte("v2"), SimHash: 0x0000000000000001, Content: "frame 2"},  // 1 bit diff from f1
		{Key: "f3", Namespace: "test", Value: []byte("v3"), SimHash: 0x00000000000000FF, Content: "frame 3"},  // 8 bits diff
		{Key: "f4", Namespace: "other", Value: []byte("v4"), SimHash: 0x0000000000000000, Content: "frame 4"}, // different namespace
	}
	for _, f := range frames {
		if err := cache.PutFrame(f); err != nil {
			t.Fatal(err)
		}
	}

	results := cache.SearchBySimHash("test", 0x0000000000000000, 10)
	if len(results) != 3 {
		t.Fatalf("expected 3 results in 'test' namespace, got %d", len(results))
	}

	// f1 should be first (exact match, score 1.0)
	if results[0].Frame.Key != "f1" || results[0].Score != 1.0 {
		t.Errorf("expected f1 with score 1.0, got %s with %f", results[0].Frame.Key, results[0].Score)
	}

	// f2 should be second (1 bit diff, score ~0.984)
	if results[1].Frame.Key != "f2" {
		t.Errorf("expected f2 second, got %s", results[1].Frame.Key)
	}

	// Limit works
	results = cache.SearchBySimHash("test", 0, 1)
	if len(results) != 1 {
		t.Errorf("expected 1 result with limit=1, got %d", len(results))
	}
}

func TestSQLiteSharedCache_SearchByText(t *testing.T) {
	cache := newTestSQLiteCache(t)

	frames := []effects.BrainFrame{
		{Key: "f1", Namespace: "test", Value: []byte("v1"), Content: "Fix the parser crash on nested records"},
		{Key: "f2", Namespace: "test", Value: []byte("v2"), Content: "Add new stdlib function for string splitting"},
		{Key: "f3", Namespace: "test", Value: []byte("v3"), Content: "Parser improvement for effect annotations"},
	}
	for _, f := range frames {
		if err := cache.PutFrame(f); err != nil {
			t.Fatal(err)
		}
	}

	results := cache.SearchByText("parser", "test", 10)
	if len(results) != 2 {
		t.Fatalf("expected 2 results for 'parser', got %d", len(results))
	}

	// Search across all namespaces
	results = cache.SearchByText("parser", "", 10)
	if len(results) != 2 {
		t.Fatalf("expected 2 results across all namespaces, got %d", len(results))
	}
}

func TestSQLiteSharedCache_ListRecent(t *testing.T) {
	cache := newTestSQLiteCache(t)

	now := time.Now().UnixMilli()
	frames := []effects.BrainFrame{
		{Key: "old", Namespace: "test", Value: []byte("v1"), Content: "old", CreatedAt: now - 3000, UpdatedAt: now - 3000},
		{Key: "mid", Namespace: "test", Value: []byte("v2"), Content: "mid", CreatedAt: now - 2000, UpdatedAt: now - 2000},
		{Key: "new", Namespace: "test", Value: []byte("v3"), Content: "new", CreatedAt: now - 1000, UpdatedAt: now - 1000},
	}
	for _, f := range frames {
		if err := cache.PutFrame(f); err != nil {
			t.Fatal(err)
		}
	}

	recent := cache.ListRecent("test", 2)
	if len(recent) != 2 {
		t.Fatalf("expected 2 recent, got %d", len(recent))
	}
	if recent[0].Key != "new" {
		t.Errorf("expected newest first, got %s", recent[0].Key)
	}
}

func TestSQLiteSharedCache_GarbageCollect(t *testing.T) {
	cache := newTestSQLiteCache(t)

	now := time.Now().UnixMilli()
	expired := now - 1000 // 1 second ago
	future := now + 60000 // 1 minute from now

	frames := []effects.BrainFrame{
		{Key: "expired", Namespace: "test", Value: []byte("v1"), Content: "expired", ExpiresAt: &expired},
		{Key: "alive", Namespace: "test", Value: []byte("v2"), Content: "alive", ExpiresAt: &future},
		{Key: "permanent", Namespace: "test", Value: []byte("v3"), Content: "permanent"}, // no expiry
	}
	for _, f := range frames {
		if err := cache.PutFrame(f); err != nil {
			t.Fatal(err)
		}
	}

	removed, err := cache.GarbageCollect()
	if err != nil {
		t.Fatal(err)
	}
	if removed != 1 {
		t.Errorf("expected 1 removed, got %d", removed)
	}
	if cache.Len() != 2 {
		t.Errorf("expected 2 remaining, got %d", cache.Len())
	}
}

func TestSQLiteSharedCache_Stats(t *testing.T) {
	cache := newTestSQLiteCache(t)

	frames := []effects.BrainFrame{
		{Key: "f1", Namespace: "resolutions", Value: []byte("v1"), Content: "fix 1"},
		{Key: "f2", Namespace: "resolutions", Value: []byte("v2"), Content: "fix 2"},
		{Key: "f3", Namespace: "code-context", Value: []byte("v3"), Content: "ctx"},
	}
	for _, f := range frames {
		if err := cache.PutFrame(f); err != nil {
			t.Fatal(err)
		}
	}

	stats := cache.Stats()
	if stats.TotalFrames != 3 {
		t.Errorf("expected 3 total, got %d", stats.TotalFrames)
	}
	if stats.Namespaces["resolutions"] != 2 {
		t.Errorf("expected 2 resolutions, got %d", stats.Namespaces["resolutions"])
	}
	if stats.Namespaces["code-context"] != 1 {
		t.Errorf("expected 1 code-context, got %d", stats.Namespaces["code-context"])
	}
}

// --- Concurrent stress test ---

func TestSQLiteSharedCache_ConcurrentAccess(t *testing.T) {
	cache := newTestSQLiteCache(t)

	const goroutines = 20
	const opsPerGoroutine = 50

	var wg sync.WaitGroup
	wg.Add(goroutines)

	for i := 0; i < goroutines; i++ {
		go func(id int) {
			defer wg.Done()
			for j := 0; j < opsPerGoroutine; j++ {
				key := "key_" + string(rune('A'+id))
				cache.Put(key, []byte("value"))
				cache.Get(key)
				cache.Keys()
				cache.Len()
			}
		}(i)
	}

	wg.Wait()

	// Verify cache is consistent
	if cache.Len() > goroutines {
		t.Errorf("more keys than goroutines: %d", cache.Len())
	}
}

func TestNewSQLiteSharedCache_BadPath(t *testing.T) {
	// Verify error on impossible path (null byte is invalid on all platforms)
	_, err := NewSQLiteSharedCache("/nonexistent\x00dir/brain.db")
	if err == nil {
		t.Error("expected error for impossible path")
	}
}

func TestSQLiteSharedCache_EmptyDB(t *testing.T) {
	cache := newTestSQLiteCache(t)

	// All operations should work on empty DB
	if cache.Len() != 0 {
		t.Error("expected 0")
	}
	keys := cache.Keys()
	if len(keys) != 0 {
		t.Error("expected empty keys")
	}
	_, ok := cache.Get("nothing")
	if ok {
		t.Error("expected not found")
	}

	results := cache.SearchBySimHash("ns", 0, 10)
	if len(results) != 0 {
		t.Error("expected no results")
	}

	results = cache.SearchByText("query", "", 10)
	if len(results) != 0 {
		t.Error("expected no results")
	}

	recent := cache.ListRecent("", 10)
	if len(recent) != 0 {
		t.Error("expected no recent")
	}

	stats := cache.Stats()
	if stats.TotalFrames != 0 {
		t.Error("expected 0 total")
	}

	removed, err := cache.GarbageCollect()
	if err != nil || removed != 0 {
		t.Error("GC on empty should be no-op")
	}
}

func TestSQLiteSharedCache_PutFrame_DedupeIdenticalContent(t *testing.T) {
	mock := &mockEmbedder{dim: 4, model: "test-model"}
	dir := t.TempDir()
	cache, err := NewSQLiteSharedCache(filepath.Join(dir, "dedup.db"), effects.WithEmbedder(mock))
	if err != nil {
		t.Fatal(err)
	}
	defer cache.Close()

	// First insert creates the frame and computes its embedding once.
	if err := cache.PutFrame(effects.BrainFrame{
		Key: "resolution_1", Namespace: "resolutions",
		Content: "fix parser crash on nested records", Source: "hook:v1",
		CreatedAt: 1000, UpdatedAt: 1000,
	}); err != nil {
		t.Fatal(err)
	}
	if mock.callCount != 1 {
		t.Fatalf("expected 1 embed call on initial insert, got %d", mock.callCount)
	}

	// Second insert with a new timestamp key and identical (whitespace-padded) content
	// must update the existing row instead of duplicating it, and skip re-embedding.
	newExp := int64(9999999)
	if err := cache.PutFrame(effects.BrainFrame{
		Key: "resolution_2", Namespace: "resolutions",
		Content: "  fix parser crash on nested records\n", Source: "hook:v2",
		UpdatedAt: 5000, ExpiresAt: &newExp,
	}); err != nil {
		t.Fatal(err)
	}
	if cache.Len() != 1 {
		t.Fatalf("expected 1 frame after duplicate PutFrame, got %d", cache.Len())
	}
	if mock.callCount != 1 {
		t.Errorf("expected embedder not called on duplicate with existing embedding, got %d calls", mock.callCount)
	}
	got, ok := cache.GetFrame("resolution_1")
	if !ok {
		t.Fatal("original frame key resolution_1 should be retained")
	}
	if got.UpdatedAt != 5000 {
		t.Errorf("UpdatedAt = %d, want 5000", got.UpdatedAt)
	}
	if got.Source != "hook:v2" {
		t.Errorf("Source = %q, want hook:v2", got.Source)
	}
	if got.ExpiresAt == nil || *got.ExpiresAt != newExp {
		t.Errorf("ExpiresAt = %v, want %d", got.ExpiresAt, newExp)
	}
	if got.EmbeddingDim != 4 {
		t.Errorf("existing embedding should be preserved, got dim=%d", got.EmbeddingDim)
	}

	// Same content in a DIFFERENT namespace must NOT be deduplicated.
	if err := cache.PutFrame(effects.BrainFrame{
		Key: "learning_1", Namespace: "learnings",
		Content: "fix parser crash on nested records", Source: "cli",
	}); err != nil {
		t.Fatal(err)
	}
	if cache.Len() != 2 {
		t.Errorf("expected 2 frames across different namespaces, got %d", cache.Len())
	}

	// Explicit overwrite of an EXISTING key still updates that key's content.
	if err := cache.PutFrame(effects.BrainFrame{
		Key: "resolution_1", Namespace: "resolutions",
		Content: "updated resolution text", Source: "hook:v3",
	}); err != nil {
		t.Fatal(err)
	}
	updated, ok := cache.GetFrame("resolution_1")
	if !ok || updated.Content != "updated resolution text" {
		t.Errorf("explicit key overwrite failed: got %+v (ok=%v)", updated, ok)
	}

	// Empty-content vector frames must NOT be deduplicated against each other.
	if err := cache.PutVector("vec_1", "vectors", []float32{1, 0}, "m", []byte("a")); err != nil {
		t.Fatal(err)
	}
	if err := cache.PutVector("vec_2", "vectors", []float32{0, 1}, "m", []byte("b")); err != nil {
		t.Fatal(err)
	}
	if cache.Len() != 4 {
		t.Errorf("expected 4 frames (vector frames not deduped), got %d", cache.Len())
	}
}

func TestSQLiteSharedCache_PutFrame_DedupeBackfillsMissingEmbedding(t *testing.T) {
	dir := t.TempDir()
	dbPath := filepath.Join(dir, "backfill_dedup.db")

	// First write without embedder.
	c1, err := NewSQLiteSharedCache(dbPath)
	if err != nil {
		t.Fatal(err)
	}
	if err := c1.PutFrame(effects.BrainFrame{
		Key: "res_1", Namespace: "resolutions", Content: "resolve import cycle",
		CreatedAt: 1000, UpdatedAt: 1000,
	}); err != nil {
		t.Fatal(err)
	}
	c1.Close()

	// Second write with embedder and duplicate content under a new key should backfill the embedding on res_1.
	mock := &mockEmbedder{dim: 4, model: "backfill-model"}
	c2, err := NewSQLiteSharedCache(dbPath, effects.WithEmbedder(mock))
	if err != nil {
		t.Fatal(err)
	}
	defer c2.Close()

	if err := c2.PutFrame(effects.BrainFrame{
		Key: "res_2", Namespace: "resolutions", Content: "resolve import cycle",
		UpdatedAt: 2000,
	}); err != nil {
		t.Fatal(err)
	}
	if c2.Len() != 1 {
		t.Fatalf("expected 1 frame after dedup backfill, got %d", c2.Len())
	}
	if mock.callCount != 1 {
		t.Errorf("expected 1 embed call to backfill missing embedding, got %d", mock.callCount)
	}
	got, ok := c2.GetFrame("res_1")
	if !ok {
		t.Fatal("expected res_1 to exist")
	}
	if got.EmbeddingDim != 4 || got.EmbedModel != "backfill-model" {
		t.Errorf("expected backfilled 4-dim backfill-model embedding, got dim=%d model=%q", got.EmbeddingDim, got.EmbedModel)
	}
}
