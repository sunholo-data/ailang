package pipeline

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"sort"
)

// M-PERF6 M3: Content-addressed cache key computation for module compilation.

// cacheKeyVersion is bumped when the cache format changes, invalidating all entries.
//
// v1 -> v2 (M-LAMBDA-OPEN-RECORD-PATTERN): core.RecordPattern gained a gob-encoded
// Rest bool. Same-version dev/worktree builds could otherwise collide cache keys and
// round-trip pre-Rest blobs into the new decoder. Bumping guarantees old blobs never
// decode into the new Core struct.
//
// v2 -> v3 (M-XMOD-ALIAS-POLY): the on-disk Iface gained an AliasParams
// map[string][]string (params for parameterized aliases). The blob is JSON
// (tolerant of new/missing fields), so this is a defensive guard against a
// same-version dev/worktree build decoding a pre-AliasParams blob and treating a
// parameterized alias as nullary.
//
// v3 -> v4 (M-COMPILE-CACHE-UNVERIFIED-ARTIFACTS): executable blobs are
// authorized by a versioned artifacts.json stamp that binds their hashes to the
// exact module ID and caller-computed cache key.
//
// v4 -> v5: the on-disk Iface gained DerivedEq (types declared `deriving (Eq)`).
// A v4 blob decodes with none, and a module served from it would silently lose
// its Eq instances again, so v4 entries must miss.
// v5 -> v6 (M-ALIAS-BODY-CLOSURE): interface aliases, export schemes and
// constructor types are closed in their defining module. Open v5 bodies must miss.
// v6 -> v7 (M-CORETI-SHARED-ENCODING): coretypeinfo.gob is a hash-consed DAG
// (cache_coreti_dag.go), not a plain gob map. A v6 blob must never reach the new decoder.
// v7 -> v8 (M-IFC-CROSS-MODULE): iface v2 requires complete IFC summaries,
// including canonical forbidden arrays and reserved applied labels; pre-IFC
// verdicts must miss. Preserve the v7 CoreTI shared-DAG codec.
// v8 -> v9 (M-TRACE-LABEL-AWARE): core.App gained a gob-encoded TraceRedact
// label. A v8 blob decodes with none, so a cached module would trace its
// labelled values verbatim again; v8 entries must miss.
// Also v9 (M-PURE-ROW-AND-IFACE-PURITY, #1443, same unreleased window): export
// purity is derived from checked effect rows. v8 interfaces carrying always-true
// stub metadata must miss; same-version builds across the two changes are already
// separated by compilerIdentity (the build commit is in the key).
// v9 -> v10 (M-IFC-CROSS-MODULE M3, #1134): callers are checked against their
// imports' IFC contracts, and export summaries see the module's own imports
// (transitive intrinsic taint). A cache hit skips the IFC gate, so a v9 caller
// verdict — reached without imported contracts — must never be served.
// v10 -> v11 (M-V1-NOMINAL-TYPE-IDENTITY M2): a nominal type is its defining
// module plus its name. types.TCon gained Module (carried by the iface type
// JSON, the CoreTI DAG codec and gob), constructor factories are named
// make_<T>_<C>@<module>, and the interface digest renders qualified refs. A v10
// blob decodes every nominal type with no module, which no longer unifies with
// a qualified one, so v10 entries must miss.
// v11 -> v12 (M-V1-STDLIB-SURFACE-POLISH M1): the cached iface.json gained
// Tier (module and per function), ReplacedBy and DeprecationNote. A v11 entry
// decodes with none, so `ailang iface` served from it would drop `"tier"` from
// a std golden (measured: a warm run printed list.json with no tier); v11
// (and older) entries must miss. (TC_DEPRECATED_001 itself reads the defining
// module's parsed source, which is never cached, so it survives either way.)
// v12 -> v13
// (M-V1-MATCH-EXHAUSTIVENESS M2): a non-exhaustive match is an error
// (TC_MATCH_002) and a constructor pattern of the wrong arity is TC_MATCH_006.
// A cache hit skips type checking, so a module cached by an earlier compiler —
// which passed with such a match — must miss, or `check` would pass it warm
// and fail it cold. Modules also carry a fifth artifact, match_warnings.json
// (TC_MATCH_003, replayed on a hit).
// v13 -> v14
// (M-PKG-PARALLEL-AGENTS M2): interface exports carry Contracts (normalised
// requires/ensures), which feed the v2 signature set. A v13 entry decodes with
// none, so a warm publish would class a contract change as unchanged; v13 (and
// older) entries must miss.
// v14 -> v15
// (SOUND-1): types.TRecord gained TypeModule (carried by the CoreTI DAG codec,
// gob, and iface JSON) and InstanceEnv.eqRecordNames is keyed by NominalKey.
// v14 entries decoded TRecord with empty TypeModule and must miss.
//
// v15 -> v16 (#2525): types.TFunc2 gained ContractLabels (carried by the CoreTI
// DAG codec, format 2, and the iface JSON). v15 entries decoded a concrete
// contract without its labels and must miss.
//
// v16 -> v17: the cached iface JSON gained ifc_types (a module's labelled type
// declarations, read by importers' IFC pass). A v16 entry decodes with none, so
// an importer of a labelled type would pass an information-flow check its
// fresh compile refuses; v16 entries must miss.
//
// v17 -> v18 (#2187, #2196, #2627): exported IFC summaries now carry inferred
// parameter demands and applied-at labels across module boundaries, and
// interface digests cover labelled type declarations. A v17 entry for an
// unannotated wrapper over a sink would decode with empty demands and pass an
// importer's leak; v17 entries must miss.
// v18 -> v19 (#2628): cached ifc_types now persist {not ℓ} refinements on
// type declarations (IFCTypeDecl.Refinements / IFCTypeCtor.Refinements) and
// include them in IFCTypesDigest. A v18 entry for a type carrying only {not ℓ}
// refinements has no ifc_types (or drops its refinements on decode), so an
// importer would accept a value carrying ℓ; v18 entries must miss.
// v19 -> v20 (#2595): core.gob is encoded as flat node tables
// (cache_core_flat.go) instead of nested gob structs, avoiding O(D^2)
// encBuffer copies on deep ANF Let chains. v19 blobs must miss.
// v20 -> v21 (#2379): ADT constructor factory names changed from
// make_<T>_<C>[@<module>] to make_<T>::<C>[@<module>] so underscores in type
// and constructor names cannot collide or mis-split. v20 core.gob entries hold
// old factory names and must miss.
// v21 -> v22 (M-STARTUP-TIME phase 2a): one cache for all projects. An entry is
// a directory named by its key (no manifest), artifacts.json gained `created`,
// and the key covers module id, paths, resolved imports, settings, platform and
// each dependency's stored interface and numeric variants (cache_key_inputs.go).
// v22 -> v23: the information-flow check covers top-level values and pattern
// lets. A module an earlier compiler accepted must be checked again, and its
// calls marked again for traces.
// v23 -> v24 (M-IFC-PHASE2-EGRESS-DX): if conditions and match guards join
// their labels into the selected value (#2131 / D-TRIAGE-60 = A), so modules
// accepted or summarised under v23 must be re-checked and re-summarised.
const cacheKeyVersion = "v24"

// CacheFormatVersion is cacheKeyVersion, for code outside the package that
// names the cache's format directory, so a bump cannot leave a stale copy behind.
func CacheFormatVersion() string { return cacheKeyVersion }

// ModuleCacheKey computes a deterministic cache key for a module.
// The key incorporates:
//   - Cache format version (cacheKeyVersion, bumped on format changes)
//   - Compiler identity (compilerIdentity: the build commit, plus a per-build
//     fingerprint when the commit does not identify the build, see
//     version.Dirty). The commit ALONE only invalidates across commits: every
//     rebuild of a dirty tree used to share one identity and be served its
//     predecessor's verdicts (#1275). For tests, any stable string works.
//   - Module source content hash
//   - Everything else the compile reads, sorted by name (moduleKeyInputs):
//     dependency digests, and settings under names that start with "$"
//
// Returns hex-encoded SHA-256.
func ModuleCacheKey(compilerVersion string, sourceContent string, inputs map[string]string) string {
	h := sha256.New()
	fmt.Fprintf(h, "ailang-cache:%s:%s\n", cacheKeyVersion, compilerVersion)
	fmt.Fprintf(h, "source:%x\n", sha256.Sum256([]byte(sourceContent)))

	// Sort dependency names for determinism
	deps := make([]string, 0, len(inputs))
	for dep := range inputs {
		deps = append(deps, dep)
	}
	sort.Strings(deps)
	for _, dep := range deps {
		fmt.Fprintf(h, "dep:%s:%s\n", dep, inputs[dep])
	}

	return hex.EncodeToString(h.Sum(nil))
}
