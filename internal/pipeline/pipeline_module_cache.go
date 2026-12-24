package pipeline

import (
	"fmt"
	"os"
	"sync"
	"time"

	"github.com/sunholo-data/ailang/internal/loader"
	"github.com/sunholo-data/ailang/pkg/version"
)

// prepareCacheLookup computes the cache key for a module and reports whether it
// is cacheable. A disabled/uninitialized cache bypasses lookup; a nil
// SourceContent warns and bypasses both lookup and publication. Pointer-to-empty
// source stays cacheable (it produces a real non-empty key).
func (st *modulePipelineState) prepareCacheLookup(mod *loader.LoadedModule, modID string) (string, bool) {
	if st.moduleCache == nil || st.moduleCache.store == nil || st.isTransientRoot(modID) {
		return "", false
	}
	if mod.SourceContent == nil {
		st.moduleCache.warnSourceUnavailable(modID)
		return "", false
	}
	identity, err := currentCompilerIdentity(st.cfg)
	if err != nil {
		// No per-build identity: a commit-only key would serve another
		// build's verdicts, so this module is not cached at all.
		st.moduleCache.warnFingerprintUnavailable(err)
		return "", false
	}
	inputs, err := st.moduleKeyInputs(mod, modID)
	if err != nil {
		st.moduleCache.warnUncacheable(modID, err)
		return "", false
	}
	return ModuleCacheKey(identity, *mod.SourceContent, inputs), true
}

// currentCompilerIdentity is compilerIdentity for THIS binary: the commit,
// plus the executable fingerprint when version.Dirty().
func currentCompilerIdentity(cfg Config) (string, error) {
	fingerprint := ""
	if version.Dirty() {
		fp, err := dirtyBuildFingerprint()
		if err != nil {
			return "", err
		}
		fingerprint = fp
	}
	return compilerIdentity(version.Commit, fingerprint, cfg), nil
}

// compilerIdentity is the cache-key component that must change whenever the
// same source would compile to different Core: the build commit, a per-build
// fingerprint when the commit does not identify the build (version.Dirty),
// and every Config flag that alters the emitted program
// (TestConfigFieldsAreInTheCacheKey lists them all). Everything else the
// compile reads is in moduleKeyInputs.
//
// Without the fingerprint, every rebuild of a dirty tree shared one identity
// and was served its predecessor's verdicts: a fixed type checker reported
// "No errors" and `ailang run` executed programs it rejects
// (M-COMPILE-CACHE-DIRTY-BUILD-KEY, #1275).
func compilerIdentity(commit, fingerprint string, cfg Config) string {
	id := commit
	if fingerprint != "" {
		id += "+build:" + fingerprint
	}
	if cfg.ReleaseMode {
		id += "+release"
	}
	if cfg.DisableMonomorphization {
		id += "+no-mono"
	}
	if cfg.DisableVarResolution {
		id += "+no-var-resolution"
	}
	if cfg.ExperimentalBinopShim && !cfg.RequireLowering {
		id += "+operators-not-lowered"
	}
	if cfg.ExperimentalBinopShim && cfg.FailOnShim {
		id += "+fail-on-shim" // a refusal, which a cached module would skip
	}
	return id
}

// dirtyBuildFingerprint identifies this executable by size, nanosecond mtime
// and (on unix) inode: microseconds to read, and it changes on every go
// build/go install, including same-size rebuilds on coarse-mtime filesystems.
// A content hash would cost ~0.2s per invocation on a 100 MB binary.
func dirtyBuildFingerprint() (string, error) {
	buildFingerprint.once.Do(func() {
		exe, err := os.Executable()
		if err != nil {
			buildFingerprint.err = err
			return
		}
		fi, err := os.Stat(exe)
		if err != nil {
			buildFingerprint.err = err
			return
		}
		buildFingerprint.value = fmt.Sprintf("%d-%d%s", fi.Size(), fi.ModTime().UnixNano(), fileIdentity(fi))
	})
	return buildFingerprint.value, buildFingerprint.err
}

var buildFingerprint struct {
	once  sync.Once
	value string
	err   error
}

// serveFromCache performs the verified lookup accounting and, on a verified hit
// with a non-nil cached payload, hydrates the CompileUnit, registers its
// interface with the linker, and stores it. It returns true only when the unit
// was actually served from cache (skipping compilation).
func (st *modulePipelineState) serveFromCache(mod *loader.LoadedModule, unit *CompileUnit, key string) bool {
	cached, outcome := st.moduleCache.load(unit.ID, key)
	if outcome != cacheHit {
		st.cacheMisses++
		if st.cfg.DebugCompile {
			fmt.Fprintf(os.Stderr, "[CACHE] %s: %s\n", unit.ID, outcome)
		}
		return false
	}
	st.cacheHits++
	if cached == nil {
		// Verified but nil payload: fall through to a fresh compile. The lookup
		// is counted BEFORE the nil-payload check, preserving the original order.
		return false
	}
	if st.cfg.DebugCompile {
		fmt.Fprintf(os.Stderr, "[CACHE] %s: SKIP (cached %s ago)\n", unit.ID, time.Since(cached.Created).Truncate(time.Second))
	}
	unit.Core = cached.Core
	unit.CoreTI = cached.CoreTI
	unit.Iface = cached.Iface
	unit.Constructors = cached.Constructors
	unit.MatchWarnings = cached.MatchWarnings
	unit.ifaceDigest = cached.ifaceDigest
	if !IsExternalDependencyModule(unit.ID, st.cfg.pkg.name()) {
		for _, w := range cached.MatchWarnings {
			st.result.Warnings = append(st.result.Warnings, w)
		}
	}
	if unit.Iface != nil {
		st.modLinker.RegisterIface(unit.Iface)
		registerDerivedEqInstances(st.cfg, unit.Iface.Module, unit.Iface.DerivedEq)
	}
	st.compiledUnits[unit.ID] = unit
	return true
}

// publishFreshModule stores a freshly-compiled module's cache entry and
// artifacts. Publication requires a live cache/store and a nonempty computed
// key.
func (st *modulePipelineState) publishFreshModule(modID, cacheKey string, unit *CompileUnit) {
	if st.moduleCache == nil || st.moduleCache.store == nil || cacheKey == "" {
		return
	}
	cached := &CachedModule{
		Core:          unit.Core,
		CoreTI:        unit.CoreTI,
		Iface:         unit.Iface,
		Constructors:  unit.Constructors,
		MatchWarnings: unit.MatchWarnings,
	}
	if st.moduleCache.publish(modID, cacheKey, cached) {
		unit.ifaceDigest = cached.ifaceDigest
	}
}

// finishCache closes the cache at the end of the compile loop, on errors too,
// and, under DebugCompile, reports this run's hits and misses.
func (st *modulePipelineState) finishCache() {
	if st.moduleCache == nil || st.moduleCache.store == nil {
		return
	}
	dir := st.moduleCache.store.dir
	st.moduleCache.finish()
	if st.cfg.DebugCompile {
		fmt.Fprintf(os.Stderr, "[CACHE] Summary: %d hits, %d misses (%s)\n", st.cacheHits, st.cacheMisses, dir)
	}
}
