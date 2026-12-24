package pipeline

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"syscall"

	"github.com/sunholo-data/ailang/internal/config"
)

type cacheDependencies struct {
	newStore      func() (*CacheStore, error)
	loadArtifacts func(*CacheStore, string, string) (*CachedModule, error)
	stderr        io.Writer
}

func productionCacheDependencies() cacheDependencies {
	return cacheDependencies{
		newStore:      NewCacheStore,
		loadArtifacts: (*CacheStore).LoadArtifacts,
		stderr:        os.Stderr,
	}
}

type cacheRuntime struct {
	store         *CacheStore
	loadArtifacts func(*CacheStore, string, string) (*CachedModule, error)
	stderr        io.Writer
	invalidWarned map[string]bool
	writeWarned   map[string]bool
	// unwritable is set by the first publication that fails for want of
	// permission or space. The others would fail alike, so the run stops
	// writing: one warning for a cache that this user may only read.
	unwritable bool
	// fingerprintWarned: the dirty-build fingerprint failure is reported once
	fingerprintWarned bool
}

func newCacheRuntime(deps cacheDependencies) *cacheRuntime {
	loadFn := deps.loadArtifacts
	if loadFn == nil {
		loadFn = (*CacheStore).LoadArtifacts
	}
	runtime := &cacheRuntime{
		loadArtifacts: loadFn,
		stderr:        deps.stderr,
		invalidWarned: make(map[string]bool),
		writeWarned:   make(map[string]bool),
	}
	if runtime.stderr == nil {
		runtime.stderr = io.Discard
	}
	store, err := deps.newStore()
	if err != nil {
		runtime.warnWrite("initialization", "", cacheRootPath(), err)
		return runtime
	}
	runtime.store = store
	return runtime
}

// cacheRootPath names the cache directory in a warning; "(none)" when nothing
// names one.
func cacheRootPath() string {
	root, _, err := config.CacheRoot()
	if err != nil {
		return "(none)"
	}
	return filepath.Join(root, "compile")
}

// cacheOutcome is what became of one lookup. Its text is what --debug-compile
// prints.
type cacheOutcome string

const (
	cacheHit     cacheOutcome = "SKIP"
	cacheMiss    cacheOutcome = "MISS"
	cacheInvalid cacheOutcome = "INVALID, recompiling"
)

func (runtime *cacheRuntime) load(moduleID, expectedKey string) (*CachedModule, cacheOutcome) {
	if runtime == nil || runtime.store == nil {
		return nil, cacheMiss
	}
	cached, err := runtime.loadArtifacts(runtime.store, moduleID, expectedKey)
	switch {
	case errors.Is(err, errCacheMiss):
		return nil, cacheMiss
	case err != nil:
		runtime.warnInvalid(moduleID, err)
		return nil, cacheInvalid
	}
	return cached, cacheHit
}

func (runtime *cacheRuntime) publish(moduleID, cacheKey string, cached *CachedModule) bool {
	if runtime == nil || runtime.store == nil || runtime.unwritable {
		return false
	}
	if err := runtime.store.StoreArtifacts(moduleID, cacheKey, cached); err != nil {
		stage := "publication"
		var artifactErr *cacheArtifactError
		if errors.As(err, &artifactErr) && artifactErr.Stage != "" {
			stage = artifactErr.Stage
		}
		runtime.warnWrite(stage, moduleID, artifactErrorPath(err, runtime.store.entryDir(cacheKey)), err)
		runtime.unwritable = errors.Is(err, fs.ErrPermission) || errors.Is(err, syscall.EROFS) || errors.Is(err, syscall.ENOSPC)
		return false
	}
	return true
}

// finish ends the run's use of the cache.
func (runtime *cacheRuntime) finish() {
	runtime.store.finishRun()
	runtime.store.Close()
}

func (runtime *cacheRuntime) warnInvalid(moduleID string, err error) {
	if runtime.invalidWarned[moduleID] {
		return
	}
	runtime.invalidWarned[moduleID] = true
	path := ""
	reason := artifactInvalidReason
	scope := ""
	var limit int64
	var artifactErr *cacheArtifactError
	if errors.As(err, &artifactErr) {
		path = artifactErr.Path
		reason = artifactErr.Reason
		scope = artifactErr.Scope
		limit = artifactErr.LimitBytes
	}
	fmt.Fprintf(runtime.stderr, "CACHE_INVALID module=%s path=%s reason=%s", moduleID, path, reason)
	if scope != "" {
		fmt.Fprintf(runtime.stderr, " scope=%s limit_bytes=%d", scope, limit)
	}
	fmt.Fprintln(runtime.stderr, "; recompiling")
}

// warnUncacheable reports a module whose key could not be computed.
func (runtime *cacheRuntime) warnUncacheable(moduleID string, err error) {
	fmt.Fprintf(runtime.stderr, "CACHE_KEY_UNAVAILABLE module=%s: %v; bypassing compilation cache\n", moduleID, err)
}

func (runtime *cacheRuntime) warnSourceUnavailable(moduleID string) {
	fmt.Fprintf(runtime.stderr, "CACHE_SOURCE_UNAVAILABLE module=%s; bypassing compilation cache\n", moduleID)
}

// warnFingerprintUnavailable reports, once per run, that a dirty build could
// not fingerprint itself and so bypasses the cache (M-COMPILE-CACHE-DIRTY-BUILD-KEY).
func (runtime *cacheRuntime) warnFingerprintUnavailable(err error) {
	if runtime.fingerprintWarned {
		return
	}
	runtime.fingerprintWarned = true
	fmt.Fprintf(runtime.stderr, "CACHE_FINGERPRINT_UNAVAILABLE %v; dirty build bypasses compilation cache\n", err)
}

func (runtime *cacheRuntime) warnWrite(stage, moduleID, path string, err error) {
	key := stage + "\x00" + moduleID
	if runtime.writeWarned[key] {
		return
	}
	runtime.writeWarned[key] = true
	fmt.Fprint(runtime.stderr, "CACHE_WRITE_FAILED")
	if moduleID != "" {
		fmt.Fprintf(runtime.stderr, " module=%s", moduleID)
	}
	fmt.Fprintf(runtime.stderr, " stage=%s path=%s: %v; using fresh compilation\n", stage, path, err)
}

func artifactErrorPath(err error, fallback string) string {
	var artifactErr *cacheArtifactError
	if errors.As(err, &artifactErr) && artifactErr.Path != "" {
		return artifactErr.Path
	}
	return fallback
}
