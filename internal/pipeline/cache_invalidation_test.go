package pipeline

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/sunholo-data/ailang/internal/core"
	"github.com/sunholo-data/ailang/internal/eval"
	"github.com/sunholo-data/ailang/internal/iface"
	"github.com/sunholo-data/ailang/internal/loader"
	ailruntime "github.com/sunholo-data/ailang/internal/runtime"
	"github.com/sunholo-data/ailang/internal/testutil"
)

func TestCacheSource_ExactSnapshot(t *testing.T) {
	t.Run("disk changes after load do not change key", func(t *testing.T) {
		diskChangeAfterLoadPreservesKey(t)
	})
	t.Run("nil bypasses while known empty remains cacheable", func(t *testing.T) {
		nilBypassAndKnownEmptyCacheable(t)
	})
}

// diskChangeAfterLoadPreservesKey seeds a cache entry from a source file, then
// asserts that deleting the file on disk after load does not change the key
// (the immutable loader snapshot, not the live file, defines the cache key).
func diskChangeAfterLoadPreservesKey(t *testing.T) {
	root := t.TempDir()
	t.Chdir(root)
	t.Setenv("AILANG_CACHE_DIR", filepath.Join(root, "cache"))
	source := "module answer\nexport pure func value() -> int = 7\n"
	if err := os.WriteFile("answer.ail", []byte(source), 0o644); err != nil {
		t.Fatalf("write source: %v", err)
	}
	deps := productionCacheDependencies()
	afterLoad := func(modules map[string]*loader.LoadedModule) {
		if err := os.Remove("answer.ail"); err != nil {
			t.Fatalf("remove source after load: %v", err)
		}
	}
	if _, err := runModuleWithCacheDependencies(t.Context(), Config{Mode: ModeCheck}, Source{Filename: "answer.ail"}, deps, afterLoad); err != nil {
		t.Fatalf("compile retained snapshot: %v", err)
	}
	entry := storedModule(t, filepath.Join(root, "cache"), "answer")
	if want := ModuleCacheKey(testCompilerIdentity(t), source, testKeyInputs("answer", "answer.ail")); entry.CacheKey != want {
		t.Fatalf("cache key = %q, want retained-source key %q", entry.CacheKey, want)
	}
}

// nilBypassAndKnownEmptyCacheable contrasts the two nil-vs-empty snapshot arms:
// a nil SourceContent must bypass BOTH lookup and publication (never touching
// cache artifacts and never changing the seeded entry), while a
// pointer-to-empty SourceContent must remain cacheable and publish a real key.
func nilBypassAndKnownEmptyCacheable(t *testing.T) {
	root := t.TempDir()
	t.Chdir(root)
	cacheRoot := filepath.Join(root, "cache")
	t.Setenv("AILANG_CACHE_DIR", cacheRoot)
	writeCachePipelineSource(t, 42)
	if _, err := runModuleWithCacheDependencies(t.Context(), Config{Mode: ModeCheck}, Source{Filename: "answer.ail"}, productionCacheDependencies()); err != nil {
		t.Fatalf("seed cache: %v", err)
	}
	seed := storedModule(t, cacheRoot, "answer")

	var warnings bytes.Buffer
	var reads, writes int
	deps := newSnapshotIOProbeDeps(t, &warnings, &reads, &writes)
	nilSource := func(modules map[string]*loader.LoadedModule) {
		modules["answer"].SourceContent = nil
	}
	if _, err := runModuleWithCacheDependencies(t.Context(), Config{Mode: ModeCheck}, Source{Filename: "answer.ail"}, deps, nilSource); err != nil {
		t.Fatalf("compile unavailable snapshot: %v", err)
	}
	assertNilSnapshotBypass(t, &warnings, reads, writes)
	if after := storedModule(t, cacheRoot, "answer"); after.CacheKey != seed.CacheKey || !after.Created.Equal(seed.Created) {
		t.Fatalf("nil snapshot changed the entry: before=%#v after=%#v", seed, after)
	}
	assertKnownEmptySourceCacheable(t)
}

// newSnapshotIOProbeDeps builds the instrumented cache store used to prove that
// a nil snapshot performs no artifact reads or writes for the answer module.
func newSnapshotIOProbeDeps(t *testing.T, warnings *bytes.Buffer, reads, writes *int) cacheDependencies {
	return cacheDependencies{
		stderr: warnings,
		newStore: func() (*CacheStore, error) {
			store, err := NewCacheStore()
			if err != nil {
				return nil, err
			}
			open := store.artifactIO.open
			store.artifactIO.open = func(path string) (artifactReadFile, error) {
				if isStoredFile(t, path, "answer", "") {
					(*reads)++
				}
				return open(path)
			}
			encode := store.artifactCodec.encodeIface
			store.artifactCodec.encodeIface = func(ifc *iface.Iface) ([]byte, error) {
				if ifc.Module == "answer" {
					(*writes)++
				}
				return encode(ifc)
			}
			return store, nil
		},
	}
}

// assertNilSnapshotBypass asserts the nil-snapshot arm: zero artifact IO, the
// CACHE_SOURCE_UNAVAILABLE diagnostic, no CACHE_WRITE_FAILED (the module must
// never ATTEMPT publication).
func assertNilSnapshotBypass(t *testing.T, warnings *bytes.Buffer, reads, writes int) {
	if reads != 0 || writes != 0 {
		t.Fatalf("nil snapshot touched cache artifacts: reads=%d writes=%d", reads, writes)
	}
	if warning := warnings.String(); !strings.Contains(warning, "CACHE_SOURCE_UNAVAILABLE module=answer") {
		t.Fatalf("nil snapshot diagnostic = %q", warning)
	}
	if warning := warnings.String(); strings.Contains(warning, "CACHE_WRITE_FAILED") {
		t.Fatalf("nil snapshot attempted publication: stderr = %q", warning)
	}
}

// assertKnownEmptySourceCacheable asserts the pointer-to-empty contrast arm: an
// empty source snapshot is a real, cacheable module that publishes a non-empty
// key and is not misreported as an unavailable snapshot.
func assertKnownEmptySourceCacheable(t *testing.T) {
	emptyRoot := t.TempDir()
	t.Chdir(emptyRoot)
	t.Setenv("AILANG_CACHE_DIR", filepath.Join(emptyRoot, "cache"))
	if err := os.WriteFile("answer.ail", []byte("module answer\nexport pure func value() -> int = 42\n"), 0o644); err != nil {
		t.Fatalf("write known-empty fixture: %v", err)
	}
	var warnings bytes.Buffer
	empty := ""
	emptyDeps := cacheDependencies{
		newStore: NewCacheStore,
		stderr:   &warnings,
	}
	emptySource := func(modules map[string]*loader.LoadedModule) {
		modules["answer"].SourceContent = &empty
	}
	if _, err := runModuleWithCacheDependencies(t.Context(), Config{Mode: ModeCheck}, Source{Filename: "answer.ail"}, emptyDeps, emptySource); err != nil {
		t.Fatalf("compile known-empty snapshot: %v", err)
	}
	emptyEntry := storedModule(t, filepath.Join(emptyRoot, "cache"), "answer")
	if emptyEntry.CacheKey != ModuleCacheKey(testCompilerIdentity(t), "", testKeyInputs("answer", "answer.ail")) {
		t.Fatalf("known-empty snapshot entry = %#v", emptyEntry)
	}
	if strings.Contains(warnings.String(), "CACHE_SOURCE_UNAVAILABLE") {
		t.Fatalf("known-empty snapshot treated as unavailable: %q", warnings.String())
	}
}

func TestCachePipeline_EmbeddedKeys(t *testing.T) {
	root := t.TempDir()
	t.Chdir(root)
	testutil.SetHomeDir(t, filepath.Join(root, "home"))
	t.Setenv("AILANG_STDLIB_PATH", "") // an empty temp cwd: the embedded stdlib is the root
	t.Setenv("AILANG_CACHE_DIR", filepath.Join(root, "cache"))
	if err := os.WriteFile("main.ail", []byte("module main\nexport pure func main() -> int = 1\n"), 0o644); err != nil {
		t.Fatalf("write entry source: %v", err)
	}

	var loaded map[string]*loader.LoadedModule
	deps := productionCacheDependencies()
	afterLoad := func(modules map[string]*loader.LoadedModule) { loaded = modules }
	result, err := runModuleWithCacheDependencies(t.Context(), Config{Mode: ModeCheck}, Source{Filename: "main.ail"}, deps, afterLoad)
	if err != nil {
		t.Fatalf("compile embedded stdlib: %v", err)
	}
	for _, moduleID := range []string{"std/option", "std/result"} {
		assertEmbeddedModuleKey(t, loaded, filepath.Join(root, "cache"), result, moduleID)
	}
}

// assertEmbeddedModuleKey verifies the embedded stdlib module's source path,
// retained non-empty snapshot, dependency set, and cache key, and that the
// runtime result did not copy the source snapshot into the loaded module.
func assertEmbeddedModuleKey(t *testing.T, loaded map[string]*loader.LoadedModule, cache string, result Result, moduleID string) {
	mod := loaded[moduleID]
	if mod == nil || mod.File == nil {
		t.Fatalf("loaded module %s = %#v", moduleID, mod)
	}
	wantPath := "<embedded>/" + moduleID + ".ail"
	if got := filepath.ToSlash(mod.File.Path); got != wantPath {
		t.Fatalf("%s source path = %q, want %q", moduleID, got, wantPath)
	}
	if mod.SourceContent == nil || *mod.SourceContent == "" {
		t.Fatalf("%s retained empty/unavailable embedded content", moduleID)
	}
	depKeys := testKeyInputs(moduleID, wantPath)
	depKeys["$imports"] = fmt.Sprintf("%q", mod.Imports)
	for _, imp := range mod.Imports {
		depMod := result.Modules[imp]
		if depMod == nil || depMod.Iface == nil {
			t.Fatalf("%s dependency %s missing compiled interface", moduleID, imp)
		}
		digest, err := (&CompileUnit{ID: imp, Iface: depMod.Iface, Core: depMod.Core}).dependencyDigest()
		if err != nil {
			t.Fatal(err)
		}
		depKeys[imp] = digest
	}
	entry := storedModule(t, cache, moduleID)
	want := ModuleCacheKey(testCompilerIdentity(t), *mod.SourceContent, depKeys)
	if entry.CacheKey != want {
		t.Fatalf("%s key = %q, want %q", moduleID, entry.CacheKey, want)
	}
	if empty := ModuleCacheKey(testCompilerIdentity(t), "", depKeys); entry.CacheKey == empty {
		t.Fatalf("%s embedded key equals empty-source key %q", moduleID, empty)
	}
	if result.Modules[moduleID].SourceContent != nil {
		t.Fatalf("runtime result copied %s source snapshot", moduleID)
	}
}

func TestCachePipeline_SourceEditBehavior(t *testing.T) {
	t.Run("cache edit and verified warm hit", func(t *testing.T) {
		cacheEditAndVerifiedWarmHit(t)
	})
	t.Run("NoCache parity without persistence", func(t *testing.T) {
		noCacheParityWithoutPersistence(t)
	})
}

// cacheEditAndVerifiedWarmHit seeds a dependency at v1, edits it to v2, then
// asserts a third run reuses the edited dependency through a verified warm hit
// (positive artifact reads, zero recompiles) while still producing the exact
// 3 -> 41 -> 41 output sequence.
func cacheEditAndVerifiedWarmHit(t *testing.T) {
	root := t.TempDir()
	t.Chdir(root)
	t.Setenv("AILANG_CACHE_DIR", filepath.Join(root, "cache"))
	writeCacheBehaviorSources(t, 2)
	cfg := Config{Mode: ModeCheck}
	first, err := runModuleWithCacheDependencies(t.Context(), cfg, Source{Filename: "main.ail"}, productionCacheDependencies())
	if err != nil {
		t.Fatalf("compile dependency v1: %v", err)
	}
	if got := executePipelineMain(t, first); got != "3" {
		t.Fatalf("v1 output = %s, want 3", got)
	}

	writeCacheBehaviorSources(t, 40)
	second, err := runModuleWithCacheDependencies(t.Context(), cfg, Source{Filename: "main.ail"}, productionCacheDependencies())
	if err != nil {
		t.Fatalf("compile dependency v2: %v", err)
	}
	if second.Modules["dep"] == nil || second.Modules["dep"].Core == nil {
		t.Fatal("edited dependency has no updated Core")
	}
	if got := executePipelineMain(t, second); got != "41" {
		t.Fatalf("v2 output = %s, want 41", got)
	}

	depCoreReads, warmEncodes := 0, 0
	warmDeps := newWarmHitInstrumentedDeps(t, &depCoreReads, &warmEncodes)
	warm, err := runModuleWithCacheDependencies(t.Context(), cfg, Source{Filename: "main.ail"}, warmDeps)
	if err != nil {
		t.Fatalf("verified warm compile: %v", err)
	}
	if depCoreReads == 0 {
		t.Fatal("edited dependency was not loaded through a verified warm hit")
	}
	if warmEncodes != 0 {
		t.Fatalf("verified warm run recompiled %d modules", warmEncodes)
	}
	if got := executePipelineMain(t, warm); got != "41" {
		t.Fatalf("warm output = %s, want 41", got)
	}
}

// noCacheParityWithoutPersistence runs the same edit scenario with NoCache and
// asserts identical output plus the absence of any on-disk compile cache dir.
func noCacheParityWithoutPersistence(t *testing.T) {
	root := t.TempDir()
	t.Chdir(root)
	cacheRoot := filepath.Join(root, "cache")
	t.Setenv("AILANG_CACHE_DIR", cacheRoot)
	cfg := Config{Mode: ModeCheck, NoCache: true}
	writeCacheBehaviorSources(t, 2)
	first, err := runModuleWithCacheDependencies(t.Context(), cfg, Source{Filename: "main.ail"}, productionCacheDependencies())
	if err != nil {
		t.Fatalf("NoCache compile v1: %v", err)
	}
	if got := executePipelineMain(t, first); got != "3" {
		t.Fatalf("NoCache v1 output = %s, want 3", got)
	}
	writeCacheBehaviorSources(t, 40)
	second, err := runModuleWithCacheDependencies(t.Context(), cfg, Source{Filename: "main.ail"}, productionCacheDependencies())
	if err != nil {
		t.Fatalf("NoCache compile v2: %v", err)
	}
	if got := executePipelineMain(t, second); got != "41" {
		t.Fatalf("NoCache v2 output = %s, want 41", got)
	}
	if _, err := os.Stat(filepath.Join(cacheRoot, "compile")); !os.IsNotExist(err) {
		t.Fatalf("NoCache persisted compile cache: err=%v", err)
	}
}

// newWarmHitInstrumentedDeps builds the cache store that counts dependency core
// artifact reads and fresh core encodes during a verified warm hit, so the
// test can prove real reuse rather than merely equal output.
func newWarmHitInstrumentedDeps(t *testing.T, depCoreReads, warmEncodes *int) cacheDependencies {
	return cacheDependencies{stderr: io.Discard, newStore: func() (*CacheStore, error) {
		store, openErr := NewCacheStore()
		if openErr == nil {
			open := store.artifactIO.open
			store.artifactIO.open = func(path string) (artifactReadFile, error) {
				if isStoredFile(t, path, "dep", artifactCoreName) {
					(*depCoreReads)++
				}
				return open(path)
			}
			encode := store.artifactCodec.encodeCore
			store.artifactCodec.encodeCore = func(program *core.Program) ([]byte, error) {
				(*warmEncodes)++
				return encode(program)
			}
		}
		return store, openErr
	}}
}

func TestCacheArtifacts_Migration(t *testing.T) {
	t.Run("the_layout_of_older_versions_is_neither_read_nor_removed", func(t *testing.T) {
		olderLayoutIsLeftAlone(t)
	})
	t.Run("an_entry_without_its_stamp_misses_and_is_repaired", func(t *testing.T) {
		unstampedEntryMisses(t)
	})
}

// olderLayoutIsLeftAlone fills an AILANG_CACHE_DIR as v1.6 did (manifest.json
// and modules/<id>/) and expects a normal compile that touches none of it.
func olderLayoutIsLeftAlone(t *testing.T) {
	t.Chdir(t.TempDir())
	cache := t.TempDir()
	t.Setenv("AILANG_CACHE_DIR", cache)
	writeCachePipelineSource(t, 99)
	old := filepath.Join(cache, "compile", "modules", "answer", artifactCoreName)
	if err := os.MkdirAll(filepath.Dir(old), 0o755); err != nil {
		t.Fatal(err)
	}
	mustWriteArtifactTest(t, old, []byte("v21 core"))
	manifest := filepath.Join(cache, "compile", "manifest.json")
	mustWriteArtifactTest(t, manifest, []byte(`{"version":"v21","entries":{"answer":{}}}`))

	var warnings bytes.Buffer
	result, err := runModuleWithCacheDependencies(t.Context(), Config{Mode: ModeCheck}, Source{Filename: "answer.ail"}, cacheDependencies{newStore: NewCacheStore, stderr: &warnings})
	if err != nil {
		t.Fatal(err)
	}
	if got := executePipelineMain(t, result, "answer"); got != "99" || warnings.Len() != 0 {
		t.Fatalf("output %s, warnings %q", got, warnings.String())
	}
	storedModule(t, cache, "answer")
	if string(mustRead(t, old)) != "v21 core" || len(mustRead(t, manifest)) == 0 {
		t.Fatal("a compile changed the files of an older version")
	}
}

// unstampedEntryMisses removes the artifact stamp from a stored module and
// asserts the next run reports it, recompiles and repairs the entry.
func unstampedEntryMisses(t *testing.T) {
	cache := userCache(t)
	t.Chdir(t.TempDir())
	writeCachePipelineSource(t, 99)
	cfg := Config{Mode: ModeCheck}
	if _, err := runModuleWithCacheDependencies(t.Context(), cfg, Source{Filename: "answer.ail"}, productionCacheDependencies()); err != nil {
		t.Fatalf("seed cache: %v", err)
	}
	mustRemove(t, filepath.Join(storedModule(t, cache, "answer").dir, artifactStampName))

	var warnings bytes.Buffer
	result, err := runModuleWithCacheDependencies(t.Context(), cfg, Source{Filename: "answer.ail"}, cacheDependencies{newStore: NewCacheStore, stderr: &warnings})
	if err != nil || result.Interface == nil || result.Interface.Exports["main"] == nil {
		t.Fatalf("unstamped entry did not compile current source: iface=%v err=%v", result.Interface, err)
	}
	if !strings.Contains(warnings.String(), "CACHE_INVALID module=answer") {
		t.Fatalf("the miss was silent: %q", warnings.String())
	}
	storedModule(t, cache, "answer")
}

func TestCachePipeline_WriteFailure(t *testing.T) {
	t.Run("artifact_failure_keeps_fresh_result_and_publishes_nothing", func(t *testing.T) {
		artifactFailureKeepsFreshResultAndPublishesNothing(t)
	})
	t.Run("initialization_failure_is_visible_and_nonfatal", func(t *testing.T) {
		initializationFailureIsVisibleAndNonfatal(t)
	})
}

// artifactFailureKeepsFreshResultAndPublishesNothing forces an artifact
// write failure, asserts the fresh compilation result is returned (nonfatal),
// no entry appears, the write diagnostic is surfaced, and a
// subsequent normal run publishes and is then served as a verified warm hit.
func artifactFailureKeepsFreshResultAndPublishesNothing(t *testing.T) {
	cache := userCache(t)
	t.Chdir(t.TempDir())
	writeCachePipelineSource(t, 42)
	var warnings bytes.Buffer
	deps := newArtifactWriteFailureDeps(&warnings)

	result, err := runModuleWithCacheDependencies(t.Context(), Config{Mode: ModeCheck}, Source{Filename: "answer.ail"}, deps)
	if err != nil || result.Interface == nil || result.Interface.Exports["main"] == nil {
		t.Fatalf("optional artifact failure became fatal: iface=%v err=%v", result.Interface, err)
	}
	if left := storedModules(t, cache, "answer"); len(left) != 0 {
		t.Fatalf("failed artifact publication left an entry: %v", left)
	}
	// One line, though three modules were compiled: the first refusal ends the
	// writing (cacheRuntime.unwritable).
	warning := warnings.String()
	if strings.Count(warning, "CACHE_WRITE_FAILED") != 1 {
		t.Fatalf("want one CACHE_WRITE_FAILED line, got %q", warning)
	}
	if !strings.Contains(warning, "stage=publication") || !strings.Contains(warning, "using fresh compilation") {
		t.Fatalf("artifact failure diagnostic = %q", warning)
	}

	if _, err := runModuleWithCacheDependencies(t.Context(), Config{Mode: ModeCheck}, Source{Filename: "answer.ail"}, productionCacheDependencies()); err != nil {
		t.Fatalf("restored publication: %v", err)
	}
	decoded := 0
	hitDeps := newDecodeCountDeps(&decoded)
	if _, err := runModuleWithCacheDependencies(t.Context(), Config{Mode: ModeCheck}, Source{Filename: "answer.ail"}, hitDeps); err != nil {
		t.Fatalf("restored warm hit: %v", err)
	}
	if decoded == 0 {
		t.Fatal("restored cache was not used as a verified warm hit")
	}
}

// newArtifactWriteFailureDeps builds a cache store whose artifact core write
// fails with permission denied.
func newArtifactWriteFailureDeps(warnings *bytes.Buffer) cacheDependencies {
	return cacheDependencies{stderr: warnings, newStore: func() (*CacheStore, error) {
		store, err := NewCacheStore()
		if err != nil {
			return nil, err
		}
		write := store.artifactIO.writeFile
		store.artifactIO.writeFile = func(path string, data []byte, mode os.FileMode) error {
			if filepath.Base(path) == artifactCoreName {
				return os.ErrPermission
			}
			return write(path, data, mode)
		}
		return store, nil
	}}
}

// newDecodeCountDeps builds a cache store that counts Core artifact decodes
// during a warm lookup, proving the cache was actually read back.
func newDecodeCountDeps(decoded *int) cacheDependencies {
	return cacheDependencies{stderr: io.Discard, newStore: func() (*CacheStore, error) {
		store, openErr := NewCacheStore()
		if openErr == nil {
			decode := store.artifactCodec.decodeCore
			store.artifactCodec.decodeCore = func(data []byte) (*core.Program, error) {
				(*decoded)++
				return decode(data)
			}
		}
		return store, openErr
	}}
}

// initializationFailureIsVisibleAndNonfatal asserts that a failed cache store
// initialization surfaces a CACHE_WRITE_FAILED stage=initialization diagnostic
// without making compilation fatal.
func initializationFailureIsVisibleAndNonfatal(t *testing.T) {
	root := t.TempDir()
	t.Chdir(root)
	writeCachePipelineSource(t, 42)
	var warnings bytes.Buffer
	deps := cacheDependencies{
		stderr: &warnings,
		newStore: func() (*CacheStore, error) {
			return nil, errors.New("injected initialization failure")
		},
	}
	result, err := runModuleWithCacheDependencies(t.Context(), Config{Mode: ModeCheck}, Source{Filename: "answer.ail"}, deps)
	if err != nil || result.Interface == nil || result.Interface.Exports["main"] == nil {
		t.Fatalf("initialization failure became fatal: iface=%v err=%v", result.Interface, err)
	}
	if warning := warnings.String(); !strings.Contains(warning, "CACHE_WRITE_FAILED stage=initialization") {
		t.Fatalf("initialization failure diagnostic = %q", warning)
	}
}

// TestCacheWarmHit_WritesNothing: a run with only hits must work on a filled
// cache that it may not write (a container image's), without a warning.
func TestCacheWarmHit_WritesNothing(t *testing.T) {
	userCache(t)
	t.Chdir(t.TempDir())
	writeCachePipelineSource(t, 42)
	if _, err := runModuleWithCacheDependencies(t.Context(), Config{Mode: ModeCheck}, Source{Filename: "answer.ail"}, productionCacheDependencies()); err != nil {
		t.Fatalf("warm compile: %v", err)
	}
	var warnings bytes.Buffer
	var writes []string
	deps := cacheDependencies{stderr: &warnings, newStore: func() (*CacheStore, error) {
		store, err := NewCacheStore()
		if err == nil {
			refuse := func(op, path string) error {
				writes = append(writes, op+" "+path)
				return os.ErrPermission
			}
			store.artifactIO.mkdir = func(path string, _ os.FileMode) error { return refuse("mkdir", path) }
			store.artifactIO.writeFile = func(path string, _ []byte, _ os.FileMode) error { return refuse("write", path) }
			store.artifactIO.appendFile = func(path string, _ []byte, _ os.FileMode) error { return refuse("append", path) }
			store.artifactIO.rename = func(path, _ string) error { return refuse("rename", path) }
			store.artifactIO.removeAll = func(path string) error { return refuse("remove", path) }
		}
		return store, err
	}}
	result, err := runModuleWithCacheDependencies(t.Context(), Config{Mode: ModeCheck}, Source{Filename: "answer.ail"}, deps)
	if err != nil || result.Interface == nil || result.Interface.Exports["main"] == nil {
		t.Fatalf("warm hit compile failed: iface=%v err=%v", result.Interface, err)
	}
	if len(writes) != 0 || warnings.Len() != 0 {
		t.Fatalf("warm hit wrote %v and warned %q", writes, warnings.String())
	}
}

func writeCachePipelineSource(t *testing.T, value int) {
	t.Helper()
	data := []byte("module answer\nexport pure func main() -> int = " + strconv.Itoa(value) + "\n")
	if err := os.WriteFile("answer.ail", data, 0o644); err != nil {
		t.Fatalf("write pipeline source: %v", err)
	}
}

func writeCacheBehaviorSources(t *testing.T, depValue int) {
	t.Helper()
	dep := []byte("module dep\nexport pure func value() -> int = " + strconv.Itoa(depValue) + "\n")
	main := []byte("module main\nimport dep (value)\nexport pure func main() -> int = value() + 1\n")
	if err := os.WriteFile("dep.ail", dep, 0o644); err != nil {
		t.Fatalf("write dependency: %v", err)
	}
	if err := os.WriteFile("main.ail", main, 0o644); err != nil {
		t.Fatalf("write entry: %v", err)
	}
}

func executePipelineMain(t *testing.T, result Result, entry ...string) string {
	t.Helper()
	module := "main"
	if len(entry) > 0 {
		module = entry[0]
	}
	rt := ailruntime.NewModuleRuntime(".")
	for moduleID, loaded := range result.Modules {
		if loaded.SourceContent != nil {
			t.Fatalf("runtime module %s retained source snapshot", moduleID)
		}
		rt.PreloadModule(moduleID, loaded)
	}
	inst, err := rt.LoadAndEvaluate(module)
	if err != nil {
		t.Fatalf("load runtime entry: %v", err)
	}
	value, err := ailruntime.CallEntrypoint(rt, inst, "main", []eval.Value{})
	if err != nil {
		t.Fatalf("call runtime entry: %v", err)
	}
	return value.String()
}

func readArtifactStamp(t *testing.T, path string) artifactStamp {
	t.Helper()
	var stamp artifactStamp
	if err := json.Unmarshal(mustRead(t, path), &stamp); err != nil {
		t.Fatalf("unmarshal artifact stamp: %v", err)
	}
	return stamp
}

// TestCacheKey_InvalidatesOnSourceEdit is a regression test for the cache
// poisoning bug discovered while building M-LAT-BUDGET workloads (April 2026).
//
// The bug: pipeline_module.go reread a path opportunistically at key time and
// silently used an empty string when that second read failed. A canonical
// module ID was initially used as the path; even after switching to File.Path,
// the second read could describe bytes different from the AST. Modules sharing
// imports could therefore collide or execute stale artifacts. The loader-owned
// snapshot now binds the cache key to the exact text handed to the lexer.
//
// The unit tests in cache_key_test.go and cache_store_test.go BOTH passed
// throughout: cache_key_test verifies that ModuleCacheKey produces different
// hashes for different source strings, and cache_store_test verifies that the
// store round-trips correctly. The bug lived at the seam — the integration
// point that decides what string to feed into ModuleCacheKey. This test
// closes that gap by exercising the full pipeline twice with a source edit
// in between and asserting that the cache holds two entries.
func TestCacheKey_InvalidatesOnSourceEdit(t *testing.T) {
	cache := userCache(t)
	tempDir := t.TempDir()
	t.Chdir(tempDir)
	modulePath := filepath.Join(tempDir, "answer.ail")

	// Self-contained module — no imports — so any cache key change MUST come
	// from sourceContent. If sourceContent is empty (the bug), both versions
	// hash to the same key.
	sourceV1 := `module answer

export pure func main() -> int = 42
`
	sourceV2 := `module answer

export pure func main() -> int = 99
`

	if err := os.WriteFile(modulePath, []byte(sourceV1), 0644); err != nil {
		t.Fatalf("write v1 source: %v", err)
	}

	src := Source{Filename: "answer.ail"}
	cfg := Config{Mode: ModeCheck}

	if _, err := Run(cfg, src); err != nil {
		t.Fatalf("first compile failed: %v", err)
	}
	first := storedModule(t, cache, "answer")

	// Mutate the source. The literal change must alter the cache key.
	if err := os.WriteFile(modulePath, []byte(sourceV2), 0644); err != nil {
		t.Fatalf("write v2 source: %v", err)
	}

	if _, err := Run(cfg, src); err != nil {
		t.Fatalf("second compile failed: %v", err)
	}
	// Two entries: had both edits given one key, the second run would have been
	// served the first one's code. This means ModuleCacheKey received the same
	// source snapshot for both, which violates the loader-owned source identity
	// contract (see the header above for the incident).
	newStoredModule(t, cache, "answer", first)
}

// testCompilerIdentity is the identity production keys use in this test binary
// (which is always version.Dirty(): no VCS stamp), so expectations track it.
func testCompilerIdentity(t *testing.T) string {
	t.Helper()
	id, err := currentCompilerIdentity(Config{})
	if err != nil {
		t.Fatalf("compiler identity: %v", err)
	}
	return id
}
