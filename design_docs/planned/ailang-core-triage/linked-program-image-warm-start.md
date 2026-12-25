# Warm start costs ~0.5 s for small `ailang_parse` runs even with a warm compile cache: cache a linked program image per entry module

- **Date**: 2026-12-23
- **Class**: feature (performance)
- **Recommend**: design-doc
- **Searched**: `program image`, `linked program`, `warm start`, `loadArtifacts`, `compile cache`, `startup` across `design_docs/`; also `ailang-core-backlog.md` for startup/perf rows. `m-compile-cache-unverified-artifacts` (implemented v0_35_2, D-55) rules on artifact *verification* (v4 stamp, byte ceilings, hash-before-decode), not on adding a linked-image tier; `m-bytecode-anf-temp-liveness` is a bytecode-compiler liveness fix, unrelated. No doc rules on this. None found.
- **Estimate**: n/a (far beyond direct-fix scale: new cache tier + artifact format + key/invalidation design)

The report's profile is consistent with the code. Warm runs do pay per-module work even with a hot cache: `CacheStore.LoadArtifacts` (`internal/pipeline/cache_store.go:161`) decodes and hash-verifies one artifact set **per module** (the v0_35_2 hardening deliberately made this more expensive — stamp check, per-blob SHA-256 and ceilings before decode), and `ModuleLoader.LoadAll` (`internal/loader/loader.go:542`) still re-resolves and re-parses the import graph. The per-module cache exists (`pipeline_module_cache.go`, keyed by `currentCompilerIdentity` + source hash), so the proposal — collapse to **one** linked program image keyed by entry module + transitive source hashes + toolchain identity — is a real, well-aimed gap, and the target (<150 ms from 508 ms) is plausible given 300/560 ms sits in `pipeline.RunWithContext`.

This is design-doc scale, not direct-fix, because there are multiple load-bearing decisions with no single obvious answer:

1. **Image content and format** — what a "linked program image" contains (gob'd CoreTypeInfo, elaborated ASTs, bytecode prototypes, dict registry) and whether it reuses `internal/bytecode/image.go`'s `BytecodeImage` or a new serialized form; the bytecode image currently exists per-compile, not persisted in the compile cache.
2. **Key and invalidation** — the key must cover every transitive module's source hash plus the toolchain identity (`currentCompilerIdentity` already computes commit + fingerprint; note the report itself was taken on a *dirty* build, where `dirtyBuildFingerprint` applies). Per-module staleness fallback (any module's source changes → whole-image miss → fall back to the existing per-module path) is a design choice, not an implementation detail.
3. **Trust model** — D-55's attended ruling explicitly removed any compiler-origin guarantee: a co-located hash proves consistency, not provenance. A whole-program image decodes *more* gob at once, so the design must carry the same no-provenance claim and bounded-decode stance, and must not silently resurrect "trusted compiler output".
4. **Scope credit** — ~260 ms of the 560 ms profile is outside `pipeline.RunWithContext`, so the design should profile the full `ailang run` path (binary start, effect-runtime/capability init) if the <150 ms target is to be credited honestly; GC tuning was already measured as noise.
5. Interaction with existing gates: `make simplicity-audit` surface (new cache path = new route), and the docparse/dogfood programs that motivated the report run with several caps configured — image hit/miss diagnostics (mirroring `CACHE_SOURCE_UNAVAILABLE` / `debugCacheMiss`) should be designed in, not bolted on.

One independent check before planning: confirm the profile attribution (`CacheStore.loadArtifacts` 190 ms / `ModuleLoader.LoadAll` 110 ms) on a clean build, since the report was captured on `v1.5.0-dirty` where the dirty-build fingerprint may change what the cache path does.
