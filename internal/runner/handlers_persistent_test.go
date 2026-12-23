package runner

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/sunholo-data/ailang/internal/effects"
	"github.com/sunholo-data/ailang/internal/platform/sharedmem"
)

type trackedMemory struct {
	effects.BrainCache
	closes int
}

func (m *trackedMemory) Close() error {
	m.closes++
	return m.BrainCache.Close()
}

func TestPersistentStoreOwnership(t *testing.T) {
	sharedmem.Register()
	var memory *trackedMemory
	effects.RegisterSharedCacheOpener(func(path string, opts ...effects.CacheOption) (effects.BrainCache, error) {
		cache, err := sharedmem.Open(path, opts...)
		if err != nil {
			return nil, err
		}
		memory = &trackedMemory{BrainCache: cache}
		return memory, nil
	})
	t.Cleanup(sharedmem.Register)
	dir := t.TempDir()
	opts := Options{SharedMemDB: filepath.Join(dir, "memory.db"), SharedIndexDB: dir}
	if _, err := openPersistentStores(opts, "SharedIndex"); err == nil || !strings.Contains(err.Error(), "--caps SharedMem") || memory != nil {
		t.Fatalf("capability validation occurred after opening memory: %v", err)
	}
	if _, err := openPersistentStores(opts, "SharedMem,SharedIndex"); err == nil || memory == nil || memory.closes != 1 {
		t.Fatalf("partial setup failed to close memory: %v", err)
	}
}

func TestPersistentRunLayouts(t *testing.T) {
	sharedmem.Register()
	t.Chdir(repoRootForM4Test(t))
	for _, same := range []bool{false, true} {
		t.Run(fmt.Sprint("same-file=", same), func(t *testing.T) {
			dir := t.TempDir()
			opts := Options{
				SharedMemDB:   filepath.Join(dir, "memory.db"),
				SharedIndexDB: filepath.Join(dir, "index.db"),
				Embedder:      fixtureEmbedder{},
				Caps:          "AI,IO,SharedMem,SharedIndex",
				Quiet:         true,
			}
			if same {
				opts.SharedIndexDB = opts.SharedMemDB
			}
			checkPersistentFixture(t, opts, "persistent_semantic_store", "Stored planet-3")
			checkPersistentFixture(t, opts, "persistent_semantic_query", "1 SimHash hit, 1 embedding hit")
		})
	}
}

type fixtureEmbedder struct{ effects.Embedder }

func (fixtureEmbedder) Embed(string) ([]float32, error) { return []float32{0.25, 0.5}, nil }
func (fixtureEmbedder) EmbedBatch(texts []string) ([][]float32, error) {
	out := make([][]float32, len(texts))
	for i := range texts {
		out[i] = []float32{float32(i) + 0.25, 0.5}
	}
	return out, nil
}
func (fixtureEmbedder) ModelName() string { return "test-model" }

func checkPersistentFixture(t *testing.T, opts Options, name, want string) {
	t.Helper()
	opts.Filename = filepath.Join("examples", "reference", name+".ail")
	opts.Entry = "main"
	opts.ArgsJSON = "null"
	code, out, stderr := captureRunStreams(t, func() int { return Run(t.Context(), opts) })
	if code != 0 || !strings.Contains(out, want) {
		t.Fatalf("exit %d, want %q\n%s\n%s", code, want, out, stderr)
	}
}

func TestTypedEmbedEngines(t *testing.T) {
	t.Chdir(repoRootForM4Test(t))
	path := filepath.Join(t.TempDir(), "embed.ail")
	src := `module embed
import std/ai (embed)
import std/io (println)
export func main() -> () ! {AI, IO} =
  match embed("hello") {
    Ok(vector) => println(show(vector)),
    Err(error) => println(error.code)
  }
`
	if err := os.WriteFile(path, []byte(src), 0600); err != nil {
		t.Fatal(err)
	}
	for _, vm := range []bool{false, true} {
		opts := Options{
			Filename: path, Entry: "main", ArgsJSON: "null", Caps: "AI,IO", Quiet: true,
			Evaluator: !vm, BytecodeMode: vm, StrictBytecode: vm,
		}
		check := func(want string) {
			t.Helper()
			code, out, stderr := captureRunStreams(t, func() int { return Run(t.Context(), opts) })
			if code != 0 || strings.TrimSpace(out) != want {
				t.Fatalf("strict VM=%t: exit %d, want %q, stdout %q, stderr %q", vm, code, want, out, stderr)
			}
		}
		check("ProviderNotFound")
		opts.Embedder = fixtureEmbedder{}
		check("[0.25, 0.5]")
	}
}

func TestTypedEmbedBatchEngines(t *testing.T) {
	t.Chdir(repoRootForM4Test(t))
	path := filepath.Join(t.TempDir(), "embed_batch.ail")
	src := `module embed_batch
import std/ai (embedBatch)
import std/io (println)
export func main() -> () ! {AI, IO} = {
  match embedBatch([]) {
    Ok(vectors) => println(show(vectors)),
    Err(error) => println(error.code)
  };
  match embedBatch(["hello", "world"]) {
    Ok(vectors) => println(show(vectors)),
    Err(error) => println(error.code)
  }
}
`
	if err := os.WriteFile(path, []byte(src), 0600); err != nil {
		t.Fatal(err)
	}
	for _, vm := range []bool{false, true} {
		opts := Options{
			Filename: path, Entry: "main", ArgsJSON: "null", Caps: "AI,IO", Quiet: true,
			Evaluator: !vm, BytecodeMode: vm, StrictBytecode: vm,
		}
		check := func(want string) {
			t.Helper()
			code, out, stderr := captureRunStreams(t, func() int { return Run(t.Context(), opts) })
			if code != 0 || strings.TrimSpace(out) != want {
				t.Fatalf("strict VM=%t: exit %d, want %q, stdout %q, stderr %q", vm, code, want, out, stderr)
			}
		}
		check("ProviderNotFound\nProviderNotFound")
		opts.Embedder = fixtureEmbedder{}
		check("[]\n[[0.25, 0.5], [1.25, 0.5]]")
	}
}

func TestPersistentBatchSharesStoreHandles(t *testing.T) {
	sharedmem.Register()
	t.Chdir(repoRootForM4Test(t))
	var opens int
	var tracked *trackedMemory
	effects.RegisterSharedCacheOpener(func(path string, opts ...effects.CacheOption) (effects.BrainCache, error) {
		cache, err := sharedmem.Open(path, opts...)
		if err != nil {
			return nil, err
		}
		opens++
		tracked = &trackedMemory{BrainCache: cache}
		return tracked, nil
	})
	t.Cleanup(sharedmem.Register)
	path := filepath.Join(t.TempDir(), "batch.ail")
	src := `module batch
import std/bytes (fromString, toString)
import std/io (println)
import std/sharedmem (get, put)
export func main() -> () ! {IO, SharedMem} =
  match get("batch") {
    None => put("batch", fromString("second item read the first item")),
    Some(value) => println(toString(value))
  }
`
	if err := os.WriteFile(path, []byte(src), 0600); err != nil {
		t.Fatal(err)
	}
	for _, db := range []string{"", filepath.Join(t.TempDir(), "memory.db")} {
		opts := Options{
			Filename: path, Entry: "main", ArgsJSON: "null", ProgramArgs: []string{"first", "second"},
			Caps: "IO,SharedMem", Quiet: true, Batch: true, SharedMemDB: db,
		}
		code, out, stderr := captureRunStreams(t, func() int { return Run(t.Context(), opts) })
		if code != 0 || strings.Contains(out, "second item read the first item") != (db != "") {
			t.Fatalf("batch with DB %q: exit %d, stdout %q, stderr %q", db, code, out, stderr)
		}
	}
	if opens != 1 || tracked == nil || tracked.closes != 1 {
		t.Fatalf("batch must open and close one handle; opened %d, tracked %+v", opens, tracked)
	}
}
