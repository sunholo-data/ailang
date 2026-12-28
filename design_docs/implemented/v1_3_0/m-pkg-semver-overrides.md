# Root-Only Dependency `[overrides]` and Semver-Compatibility Guardrails

**Status**: Implemented (v1.3.0, commit `c7f344d909` / PR `#2865`, 2026-12-21; Phases 1–3 shipped; Phase 4 `packages.md`/`stability.md` docs remain as minor follow-up)
**Target**: v1.2.0 (shipped in v1.3.0)
**Priority**: P1 (High) — additive minor bumps in shared packages currently force cascading no-code republishes across intermediate packages
**Estimated**: 5 days
**Dependencies**: Sequence after [m-pkg-path-dep-precedence.md](../../planned/v0_60_7/m-pkg-path-dep-precedence.md) (remaining claim-pre-pass and chokepoint invariant work; partial `#2442` root-path precedence already exists on `dev`, V4) and merge with the queued Go-style `replace` scope ([local-dep-replace-override.md](../../planned/ailang-core-triage/local-dep-replace-override.md))
**Change class**: **Package manifest, lockfile, and resolver semantics** (`internal/pkg/manifest.go`, `internal/pkg/resolver.go`, `internal/pkg/lockfile.go`, `internal/pkg/lockcheck.go`, `cmd/registry-validator/main.go`; covered by the 1.x stability promise on manifest/lockfile format and resolution semantics — quorum review recommended before sprint planning)

**Source**: GitHub issue `#2687` (`sunholo-data/ailang`), surfaced during the 2026-12-15 package versioning sweep and recorded as D-R in [m-pkg-version-floor-contract.md](../v1_1_0/m-pkg-version-floor-contract.md#L85).

## Problem Statement

When a root package bumps a direct dependency across an additive minor version while a transitive sibling still pins the older exact version, `ailang lock` aborts with `VersionConflictError`. Concretely (issue `#2687`): `stapledons/sim` bumps `sunholo/relativity` from `0.12.0` to `0.14.0` (additive), while `sunholo/observe@0.2.0` still pins `sunholo/relativity = "0.12.0"` exactly. Because the resolver enforces strict exact-version equality across the flat graph, the bump cannot lock until every intermediate package (`worlds`, `crew_core`, `observe`) is republished solely to bump a version string.

**Current State (verified)**:
- `[dependencies]` in `ailang.toml` rejects any non-exact version specifier (`latest`, or any of `^~><=`) at manifest load time (`internal/pkg/manifest.go:409-411`, V1).
- `PackageManifest` has **no** `[overrides]`, `[patch]`, or `[replace]` table (`internal/pkg/manifest.go:18-35`, V2).
- `ResolveDependenciesOpts` in `internal/pkg/resolver.go` enforces flat, one-version-per-name exact equality: any version mismatch in path, git, or registry resolution — or in the post-resolution `directDeps` safety net (`internal/pkg/resolver.go:433-443`) — returns `*VersionConflictError` (`internal/pkg/resolver.go:208-278,320-329,355-364,433-443`, V3).
- A partial `#2442` fix (`rootPathDeps` / `shadowedByRootPath`) already shadows transitive registry/git pins with a direct root path dependency, **only at equal version**; unequal versions still return `*VersionConflictError` (`internal/pkg/resolver.go:98-106,154-269`; tested in `internal/pkg/resolver_root_path_test.go`, V4).
- `cmd/ailang/pkg_commands.go:561` still calls the post-write `warnShadowedPathDeps` (`cmd/ailang/pkg_lock_warnings.go:13`), confirming that `m-pkg-path-dep-precedence.md` has not yet landed its full claim-pre-pass and chokepoint invariant (V5).
- `ailang.lock` (`LockedPackage` in `internal/pkg/lockfile.go:38-57`) has no fields to record that an entry was overridden or which transitive pin(s) it replaced (V6).

**Impact**: Every ecosystem maintainer and AI agent evolving shared foundational packages (such as `sunholo/relativity` or `sunholo/celestial`) pays cascading no-code republish churn on every additive minor bump. Separately, developers iterating on a local patched copy of a dependency whose version was bumped (the `local-dep-replace-override.md` case) have no sanctioned manifest mechanism and are tempted to mutate cached registry files or hand-edit `ailang.lock`.

## Goals

1. Let a **root** package explicitly resolve a transitive diamond version conflict with a single auditable `[overrides]` table in `ailang.toml`, without forcing no-code republishes of intermediate packages.
2. Preserve the 1.x stability promise (`docs/docs/reference/stability.md:281-300`): `[dependencies]` stays **exact pins only**, flat resolution stays **one version per package name**, lockfiles stay **deterministic**, and `content_hash` verification remains unchanged and mandatory.
3. Make every override **explicit, root-owned, and recorded**: overrides declared inside a dependency's own manifest are ignored with a warning (never silently applied), and `ailang.lock` records every override applied so replay, `ailang lock --check`, and reviewers see the exact deviation from transitive pins.
4. Reconcile cross-version local/git overrides (`local-dep-replace-override.md`) into the same `[overrides]` mechanism rather than creating competing `[overrides]` and `[replace]` tables.

## Non-Goals

- No semver range syntax (`^`, `~`, `>=`, `||`, `latest`) in `[dependencies]`, and no Minimum Version Selection (MVS) solver over the registry index.
- No multi-version coexistence (two versions of the same package name in one build graph).
- No implicit or transitive propagation of `[overrides]`: a published dependency's `[overrides]` table is never authoritative for its consumers.
- No silent bypass of `content_hash` verification, `VER002`/`VER003` floor checks, or `[effects].max` ceilings — overridden packages pass the exact same integrity, floor, and authority checks as ordinary dependencies.
- No separate `[replace]` table or untracked `ailang.local.toml` file in v1.2.0 (see Open Questions on local-dev ergonomics).
- No removal of `m-pkg-upgrade-chain-tooling.md` as a future option for propagating clean upstream bumps once an override has served its purpose.

## Design Options

The 1.x stability promise (`docs/docs/reference/stability.md:21,283,291-292`) explicitly guarantees:
- Manifest `[dependencies]` are exact pins only;
- Flat resolution has one version per package name and fails conflicts explicitly;
- Additive manifest keys may land in a 1.x minor release.

On 2026-12-15, Mark Edmondson recorded the D-R decision on `#2687` in [m-pkg-version-floor-contract.md](../v1_1_0/m-pkg-version-floor-contract.md#L85): **ruled Option C (root-only `[overrides]` table; no semver ranges or MVS)**, keeping `"exact pins only"` as a 1.x promise and published dependency contracts inviolable, merged with `local-dep-replace-override.md`, and sequenced after `m-pkg-path-dep-precedence.md`.

### Option A — MVS / semver-compatible `^` range resolution

Allow `^0.12.0` (or treat exact pins as MVS lower bounds) in `[dependencies]`, resolving the highest or minimum compatible version from the registry index while keeping `ailang.lock` exact-pinned.

- **Pros**: Additive minor diamonds (e.g. `0.12.0` vs `0.14.0` under `^0.12.0`) resolve automatically with zero root manifest edits.
- **Cons / why rejected**:
  - Directly violates `docs/docs/reference/stability.md:291` (`[dependencies]` exact pins only) and `internal/pkg/manifest.go:409-411`.
  - Violates the 2026-03-24 maintainer ruling reaffirmed in `m-pkg-path-dep-precedence.md` D2 ("published package dependency contracts are inviolable") and the 2026-12-15 D-R ruling in `m-pkg-version-floor-contract.md`.
  - Introduces registry-index dependence and silent version drift at lock time: two machines running `ailang lock` on different days could resolve different versions unless a lockfile already exists.
  - Note on `0.x` semver: under strict Cargo `^` semantics, `^0.12.0` means `>=0.12.0, <0.13.0` — it would **not even solve `#2687`** (`0.12.0` → `0.14.0`)! Solving `0.12.0` → `0.14.0` requires either MVS (which ignores major/minor compatibility boundaries) or a custom non-standard `0.x` rule.

### Option B — Root-only `[overrides]` / `[patch]` table in `ailang.toml`

Add an optional root-only `[overrides]` table mapping a package name to a single exact target (`"0.14.0"`, `{ path = "../relativity" }`, or `{ git = "...", tag/rev, subdir }`), plus an optional `reason` string. The resolver consults root overrides before matching transitive pins; every applied override is recorded in `ailang.lock`.

- **Pros**:
  - Additive manifest key — explicitly allowed in a 1.x minor (`docs/docs/reference/stability.md:21`).
  - Preserves exact pins in `[dependencies]` and deterministic resolution (no index queries for version selection).
  - Solves `#2687` (`0.12.0` → `0.14.0`) **and** `local-dep-replace-override.md` (cross-version local `{ path = ... }`) in one cohesive surface.
  - Explicit root authority (Axiom A4): a human or agent inspecting the root `ailang.toml` and `ailang.lock` sees every single pin override and why it exists.
- **Cons**: Requires one explicit stanza in the root `ailang.toml` per conflicting diamond rather than resolving silently.

### Option C — Combined: additive root `[overrides]` first + semver-compatibility diagnostics (recommended)

Ship **Option B's root-only `[overrides]` table** in v1.2.0 (fulfilling the 2026-12-15 D-R ruling with zero change to `[dependencies]` exact-pin semantics), **paired with additive semver-compatibility checks and diagnostics** using the existing `ParseSemver` helper (`internal/pkg/version_compat.go:16-49`):
1. **`ailang lock` / `VersionConflictError` guidance**: when a transitive conflict occurs and the overridden target has the same major version (or is `0.x` with `target > pinned`), the error suggestion emits the exact copy-pasteable `[overrides]` stanza alongside the existing republish/pin suggestions.
2. **Compatibility warning on major-version or downgrade overrides**: overriding a transitive pin across a major version boundary (`target.Major != pinned.Major`) or **downgrading** (`pinned > target`) emits a structured `OVR002` warning on stderr during `ailang lock` (still allowed when explicit, never silent).
3. **Optional `ailang lock --check` / `ailang check` hygiene**: detect stale overrides (an `[overrides]` entry that no longer overrides any transitive pin or duplicates the transitive version exactly) with a non-fatal `OVR003` warning so overrides are cleaned up once upstream packages republish.
4. **Deferred future step (post-v1.2.0, only if empirically needed)**: if ecosystem data after `[overrides]` ships shows that manual root stanzas still dominate friction, a future RFC can evaluate opt-in compatibility rules (e.g. `compatible_bumps = "minor"`) as a separate 1.x/2.0 stability decision — without blocking v1.2.0 or breaking the 2026-12-15 ruling.

| Criterion | A (MVS / `^` ranges) | B (`[overrides]` only) | **C (`[overrides]` + compat diagnostics)** |
|---|---|---|---|
| Solves `#2687` (`0.12.0` → `0.14.0`) | Partial (`^0.12` rejects `0.14`!) | ✓ | **✓** |
| Solves `local-dep-replace-override.md` | ✗ | ✓ | **✓** |
| 1.x stability promise intact | ✗ (breaks exact pins) | ✓ (additive key) | **✓ (additive key)** |
| Matches 2026-12-15 D-R ruling | ✗ | ✓ | **✓** |
| Deterministic lockfile (no index scan) | ✗ | ✓ | **✓** |
| Content-hash verification preserved | ✓ | ✓ | **✓** |
| Flags downgrades / major jumps / stale pins | ✗ | ✗ | **✓ (`OVR002` / `OVR003`)** |

## Detailed Design (Option C)

### 1. `ailang.toml` Schema

Add an optional `Overrides map[string]Override` field to `PackageManifest` (`internal/pkg/manifest.go:18-35`):

```go
// Override maps a package name to a root-only resolution override.
// Accepts the same exact-pin forms as Dependency, plus an optional reason.
type Override struct {
    Version string `toml:"version,omitempty"`
    Path    string `toml:"path,omitempty"`
    Git     string `toml:"git,omitempty"`
    Tag     string `toml:"tag,omitempty"`
    Rev     string `toml:"rev,omitempty"`
    Subdir  string `toml:"subdir,omitempty"`
    Reason  string `toml:"reason,omitempty"`
}
```

`Override.UnmarshalTOML` mirrors `Dependency.UnmarshalTOML` (`internal/pkg/manifest.go:236-283`), supporting three forms:

```toml
[dependencies]
"sunholo/relativity" = "0.14.0"
"sunholo/observe"    = "0.2.0"    # transitively pins sunholo/relativity = "0.12.0"

[overrides]
# Form 1: exact registry version string (solves #2687)
"sunholo/relativity" = "0.14.0"

# Form 2: exact registry version table with auditable reason
"sunholo/celestial" = { version = "0.7.0", reason = "additive minor; observe@0.2.0 still pins 0.6.0" }

# Form 3: local path or git override (absorbs local-dep-replace-override.md)
"sunholo/social_dynamics" = { path = "../social_dynamics", reason = "testing local patch before publish" }
"sunholo/auth" = { git = "https://github.com/sunholo-data/ailang-packages", subdir = "packages/auth", rev = "abc123def" }
```

**Manifest validation rules** (`internal/pkg/manifest.go` `Validate()`):
- Every key in `[overrides]` must pass the same `vendor/name` package-name check as `[package].name` (`internal/pkg/manifest.go:354-360`).
- Every entry must specify exactly one source: `version` (exact semver — rejects `latest` and `^~><=`, reusing the check at `internal/pkg/manifest.go:409-411`), `path`, or `git` (with `tag` or `rev`, plus the leading-`-` argv hardening at `internal/pkg/manifest.go:403-407`).
- `reason`, if present, is a plain string; trimmed empty is treated as unset.
- If a package appears in both `[dependencies]` and `[overrides]`:
  - Both registry versions with `override.Version != dep.Version` → validation error (`OVR001`: root manifest contradicts itself).
  - Direct `[dependencies]` registry version `"0.14.0"` + `[overrides]` `{ path = "../relativity" }` → **allowed** (explicit local-dev override of a direct dependency without mutating `[dependencies]`, covering `local-dep-replace-override.md`).
  - Direct `[dependencies]` path dep + `[overrides]` version/git → validation error (`OVR001`: ambiguous root source).

### 2. Resolution Semantics & Precedence (`internal/pkg/resolver.go`)

1. **Root-only authority**: `ResolveDependenciesOpts` collects `rootOverrides := manifest.Overrides` **only** from the top-level `manifest` passed by the caller. During recursive calls (`len(path) > 0`), if a dependency's own `ailang.toml` contains a non-empty `[overrides]` table, it is **ignored** and a structured warning is emitted (on stderr via a warning callback or collected slice on the resolution result; see Deferred Decisions).
2. **Pre-resolution precedence order** (integrating cleanly with `m-pkg-path-dep-precedence.md` claims):
   1. Root `[overrides]` entry for `depName` (authoritative over both transitive pins and, for local path/git overrides, matching direct deps).
   2. Root direct `path` / `git` claim (per `m-pkg-path-dep-precedence.md` D1/D2).
   3. Root direct registry pin (`directDeps[depName]`).
   4. Transitive pin (first-come in sorted traversal order; any mismatch without a root override still returns `*VersionConflictError`).
3. **Recording replaced pins**: Whenever a transitive dependency requests `requestedVersion` for `depName` and `rootOverrides[depName]` supplies a different `resolvedVersion` (or different source, e.g. `path` replacing `registry`), the resolver records `{RequestedBy, RequestedVersion}` in an `overriddenPins[depName]` slice (sorted & deduplicated for determinism) instead of returning `*VersionConflictError`.
4. **No silent skips on broken overrides**:
   - If the override's target version does not exist in the registry, or its path/git source fails to load, or its manifest `name` disagrees with the override key, resolution aborts loudly.
   - If a checkpoint-resolved dependency (`resolve = "checkpoint"`, `internal/pkg/resolver.go:203-226`) is pinned inside an immutable checkpoint closure and an override targets the same package name with a different identity, resolution returns an error (`OVR001`) unless the root explicitly overrides the checkpointed package itself — checkpoints remain self-consistent snapshots.
5. **Compatibility checks** (reusing `ParseSemver` from `internal/pkg/version_compat.go:16-49`; note that `ParseSemver` returns `{999, 999, 999}` for `dev`/`unknown`/`""`, so compatibility comparison must guard against those sentinels explicitly):
   - Compare each overridden `(requestedVersion, resolvedVersion)` pair:
     - `resolved.Major != requested.Major` → emit `OVR002` warning (major-version boundary crossed).
     - `requested > resolved` (downgrade) → emit `OVR002` warning (version downgrade relative to transitive pin).
     - `resolved.Major == 0 && resolved.Minor != requested.Minor && resolved > requested` → emit informational note (`0.x` minor bump via override — expected for `#2687`).
   - After traversal, any key in `rootOverrides` whose `overriddenPins[depName]` is empty (no transitive package asked for a different version/source than what `[dependencies]` already gives) emits an `OVR003` stale-override warning.
6. **Publish interaction (`cmd/ailang/pkg_publish.go` & `cmd/registry-validator/validate.go`)**:
   - `ailang publish` refuses (hard gate `PUB028`) to publish a package whose `ailang.toml` contains a non-empty `[overrides]` table with a `{ path = ... }` or `{ git = ... }` entry, because local overrides are not reproducible for downstream consumers.
   - A registry-version-only `[overrides]` table in a published library warns (`PUB028` advisory in `ailang pkg quality`, because overrides in dependencies are ignored by consumers per rule 1). Finalized binaries/apps that are never imported as dependencies may keep `[overrides]` freely.
   - The registry validator (`cmd/registry-validator/validate.go:58`) calls `pkg.ResolveDependencies(resolveManifest, dir)`, which ignores dependency `[overrides]` and enforces `PUB028` on uploaded tarballs so older publisher clients cannot bypass it.

### 3. Lockfile Recording Format (`internal/pkg/lockfile.go`)

Extend `LockedPackage` (`internal/pkg/lockfile.go:38-57`) with two optional `omitempty` JSON fields (sorted deterministically before save, matching `Effects` and `Exports` at `internal/pkg/lockfile.go:84-87`):

```go
type LockedPackage struct {
    // ... existing fields unchanged ...
    OverriddenFrom []string `json:"overridden_from,omitempty"` // sorted "pkg@ver" transitive pins replaced (e.g., ["sunholo/observe@0.2.0->0.12.0"])
    OverrideReason string   `json:"override_reason,omitempty"` // reason from root [overrides], if provided
}
```

Example `ailang.lock` entry when `[overrides]` resolved `#2687`:

```json
{
  "name": "sunholo/relativity",
  "version": "0.14.0",
  "ailang": ">=0.60.3",
  "content_hash": "sha256:...",
  "interface_hash": "sha256:...",
  "source": "registry",
  "effects": [],
  "exports": ["sunholo/relativity/core"],
  "overridden_from": [
    "sunholo/observe@0.2.0->0.12.0"
  ],
  "override_reason": "additive minor; observe@0.2.0 still pins 0.12.0"
}
```

**Schema-version decision**: Keep `schema: "ailang.lock/v1"` when no entry is checkpoint-resolved (and `ailang.lock/v2` when checkpoints are present, preserving `schemaForPackages` at `internal/pkg/lockfile.go:65-72`). Rationale:
- Both fields are `omitempty`, so locks without `[overrides]` are **byte-for-byte identical** to today.
- An older binary reading a v1 lock containing `overridden_from` still verifies `content_hash` and loads the exact locked `sunholo/relativity@0.14.0` package safely; an older binary running `ailang lock --check` ignores `[overrides]` and fails loudly with `VersionConflictError` rather than silently succeeding.
- `packageDrift` in `internal/pkg/lockcheck.go:88-118` compares `OverriddenFrom` (via `sameStrings`) and `OverrideReason` so adding, removing, or changing an override is caught by `ailang lock --check`.
- `ValidateContentHashesFrom` (`internal/pkg/lockfile.go:192-228`) runs unmodified: every overridden package still has its `content_hash` verified on disk/cache/git.

### 4. Error & Warning Codes

All proposed codes verified unallocated via `grep -rn "PUB028\|OVR001\|OVR002\|OVR003" internal/ cmd/` (empty output, V7):

| Code | Severity | Trigger | Message summary |
|---|---|---|---|
| `OVR001` | Error (exit 1) | Invalid `[overrides]` entry (non-exact version, contradictory root `[dependencies]` entry, checkpoint closure mismatch) | Names the key, offending field, and exact fix |
| `OVR002` | Warning (stderr) | Override crosses a major version boundary or downgrades relative to a transitive pin | Names package, transitive pin, override target, and requirer |
| `OVR003` | Warning (stderr) | Stale override (matches no conflicting transitive pin) or ignored `[overrides]` inside a non-root dependency manifest | Names package and suggests removing the override |
| `PUB028` | Gate (publish) / Info (registry-only) | `ailang publish` on a manifest with `{ path }`/`{ git }` `[overrides]` (hard gate); advisory warning for version-only `[overrides]` | Explains that consumer resolution ignores dependency `[overrides]` |

### 5. Implementation Plan & Files to Modify

- **Phase 1 — Manifest & schema** (1 day) — **Done (`v1.3.0`, `c7f344d909`)**:
  - `internal/pkg/manifest.go` & `internal/pkg/overrides.go`: add `Override`, `Overrides map[string]Override`, `UnmarshalTOML`, validation rules (`OVR001`).
  - `internal/pkg/overrides_test.go`: tests for string/table/path/git forms, non-exact rejection, contradictory root `[dependencies]` rejection.
- **Phase 2 — Resolver & lockfile** (2 days) — **Done (`v1.3.0`, `c7f344d909`)**:
  - `internal/pkg/resolver.go`: root-only override lookup, `overriddenPins` tracking, ignore-with-warning for non-root `[overrides]`, `OVR002`/`OVR003` diagnostics, `VersionConflictError` suggestion block emitting copy-pasteable `[overrides]` stanza.
  - `internal/pkg/lockfile.go`: add `OverriddenFrom` and `OverrideReason` to `LockedPackage`; sort `OverriddenFrom` in `NewLockFile`.
  - `internal/pkg/lockcheck.go`: copy new fields in `LockedFromResolved` (struct conversion stays identical) and diff them in `packageDrift`.
  - `internal/pkg/overrides_test.go`: `#2687` diamond fixture (`0.12.0` vs `0.14.0`), local `{ path }` cross-version fixture, dependency-override-ignored fixture, downgrade/major/stale warning fixtures, determinism check (identical lock bytes across runs), lock drift test.
- **Phase 3 — CLI & publish gate** (1 day) — **Done (`v1.3.0`, `c7f344d909`)**:
  - `cmd/ailang/pkg_commands.go`: print override summary in `ailang lock` output (`overridden from ...`) and emit `OVR002`/`OVR003` warnings on stderr (preserving `lock --check` read-only contract).
  - `internal/pkg/quality.go` & `cmd/ailang/pkg_publish.go`: add `PUB028` check.
  - `cmd/registry-validator/main.go`: enforce `PUB028` server-side on uploaded tarballs (same pattern as `PUB027`).
- **Phase 4 — Docs & stability notes** (1 day) — **Pending follow-up**:
  - `docs/docs/guides/packages.md`: document `[overrides]`, precedence order, local patch workflow, and stale-override cleanup.
  - `docs/docs/reference/stability.md`: add `[overrides]` as an additive row under Packages (no existing row weakened).

## Examples

### Before (`ailang lock` on `#2687`)

```
Error: dependency resolution failed: version conflict: sunholo/relativity
  root requires: 0.14.0
  already resolved: 0.14.0
  transitive requires: 0.12.0 (via sunholo/observe)

resolution aborted

suggestion:
  - republish sunholo/observe against sunholo/relativity@0.14.0
  - or change root dependency to sunholo/relativity@0.14.0 explicitly
```

### After (with root `[overrides]` in `stapledons/sim/ailang.toml`)

```toml
[dependencies]
"sunholo/relativity" = "0.14.0"
"sunholo/observe"    = "0.2.0"

[overrides]
"sunholo/relativity" = { version = "0.14.0", reason = "additive minor; observe@0.2.0 still pins 0.12.0" }
```

```
$ ailang lock
✓ Generated ailang.lock (2 packages)
  → sunholo/observe@0.2.0 (registry)
  → sunholo/relativity@0.14.0 (registry, overrides sunholo/observe@0.2.0->0.12.0)
```

## Conflict Surface

Touches `internal/pkg/manifest.go`, `internal/pkg/resolver.go`, `internal/pkg/lockfile.go`, `internal/pkg/lockcheck.go`, `internal/pkg/quality.go`, `cmd/ailang/pkg_commands.go`, `cmd/ailang/pkg_publish.go`, and `cmd/registry-validator/validate.go`. Does **not** touch `internal/parser/`, `internal/types/`, `internal/eval/`, or `internal/vm/`.

1. **Positions extended**: top-level `[overrides]` section in `ailang.toml`; optional `overridden_from` / `override_reason` fields on `LockedPackage` in `ailang.lock`.
2. **Existing constructs in those positions**: `[dependencies]`, `[dependencies_dev]`, `[workspace-resolution]`, `resolve = "checkpoint"`, and existing `ailang.lock/v1` and `ailang.lock/v2` files.
3. **Disambiguation**: `[overrides]` is a distinct TOML table; `[dependencies]` grammar and validation are untouched (exact pins only).
4. **Fixtures / tests that MUST still work** (verified to exist, V8): `internal/pkg/resolver_test.go`, `internal/pkg/resolver_root_path_test.go`, `internal/pkg/lockfile_test.go`, `internal/pkg/lockcheck_test.go`, `internal/pkg/manifest_test.go`, `cmd/ailang/pkg_lock_warnings_test.go`, `cmd/ailang/pkg_lock_check_test.go`.
5. **Intentional incompatibilities**: none for existing manifests without `[overrides]`; existing manifests that rely on `VersionConflictError` without `[overrides]` continue to fail identically (with an added `[overrides]` hint line).

## Testing Strategy

- **Unit tests (`internal/pkg/`)**: manifest parsing/validation (`OVR001`), `#2687` diamond resolution, cross-version path/git override (`local-dep-replace-override.md`), transitive `[overrides]` ignored with warning (`OVR003`), downgrade & major-jump warnings (`OVR002`), stale-override warning (`OVR003`), checkpoint closure conflict (`OVR001`), deterministic lock output (byte-identical across repeated runs), `content_hash` verification unchanged on overridden packages, `packageDrift` detecting override metadata changes.
- **Integration tests (`cmd/ailang/` and `cmd/registry-validator/`)**: `ailang lock` + `ailang lock --check` end-to-end with a mock registry; `ailang publish` refusing `{ path }`/`{ git }` `[overrides]` (`PUB028`); validator returning 422 on a tarball containing local `[overrides]`.
- **Regression**: `make test` across `internal/pkg/...`, `cmd/ailang/...`, `cmd/registry-validator/...`, plus `make check-boundaries`.

## Risks

| Risk | Impact | Mitigation |
|---|---|---|
| Overriding a dependency to an API-incompatible version passes `ailang lock` and fails at compile time | Medium | `OVR002` warns loudly on major bumps and downgrades; `ailang check` / `ailang test` immediately verify types and interfaces against the overridden package |
| Overrides accumulate permanently in root manifests | Low–Medium | `OVR003` flags stale overrides; `override_reason` and `overridden_from` make every active override grep-able and reviewable |
| Interaction with `m-pkg-path-dep-precedence.md` (not yet fully landed on `dev`) | Medium | Explicitly sequence Phase 2 after `m-pkg-path-dep-precedence.md` so claim pre-pass and `[overrides]` share one precedence function |
| Older `ailang` binaries ignore `overridden_from` in `ailang.lock/v1` | Low | `content_hash` verification still protects runtime integrity; older `ailang lock --check` fails loudly with `VersionConflictError` instead of silently passing |
| Local `{ path }` override accidentally published in a library | Medium | `PUB028` hard gate in both `ailang publish` and `cmd/registry-validator` |

## Axiom Compliance

**Canonical reference:** [Design Axioms](/docs/references/axioms)

| Axiom | Score | Justification |
|-------|-------|---------------|
| A1: Determinism | +1 | Root-only, sorted `overridden_from`, no registry-index version guessing |
| A2: Replayability | +1 | Every applied override and reason is persisted in `ailang.lock` alongside `content_hash` |
| A3: Effect Legibility | 0 | Overridden packages remain subject to `[effects].max` and runtime `--caps` unchanged |
| A4: Explicit Authority | +1 | Only the root manifest may override; transitive `[overrides]` are ignored with warning |
| A5: Bounded Verification | 0 | Override validation and conflict checks remain local and bounded |
| A6: Safe Concurrency | 0 | Resolver remains single-threaded; lock writes remain atomic (`writeFileAtomic`) |
| A7: Machines First | +1 | `VersionConflictError` emits copy-pasteable stanza; `OVR001`–`OVR003` are structured and actionable |
| A8: Minimal Syntax | +1 | One additive TOML table reusing `Dependency` syntax; no range grammar added to `[dependencies]` |
| A9: Cost Visibility | 0 | No runtime resource changes |
| A10: Composability | +1 | Composes additive minor bumps and local dev patches without cascading no-code republishes |
| A11: Structured Failure | +1 | Unallocated codes `OVR001`–`OVR003` and `PUB028` replace dead-end republish suggestions |
| A12: System Boundary | 0 | No new boundary crossing; `content_hash` and validator gates stay enforced |

**Net Score: +7** ✅ Proceed to quorum/planning.

### Hard Violation Check

- [x] A1 (Determinism): resolution is a pure function of root manifest, overrides, and pinned dep manifests
- [x] A3 (Effects): no effect ceiling or capability-grant changes
- [x] A4 (Authority): overrides are strictly root-owned; dependency overrides cannot escalate authority
- [x] A7 (Machines First): structured errors and lockfile provenance remove manual republish loops

## Acceptance Criteria

- [x] Root `[overrides]` accepts exact registry version string, `{ version, reason }`, `{ path, reason }`, and `{ git, tag|rev, subdir, reason }` in `ailang.toml`.
- [x] Non-exact version specifiers (`latest`, `^`, `~`, `>`, `<`, `=`) are rejected in both `[dependencies]` and `[overrides]` (`OVR001`).
- [x] `#2687` diamond (`root` requires `0.14.0`, `observe@0.2.0` pins `0.12.0`, root sets `[overrides] "sunholo/relativity" = "0.14.0"`) locks with exit 0 and records `overridden_from: ["sunholo/observe@0.2.0->0.12.0"]` in `ailang.lock`.
- [x] Cross-version local override (`root` sets `[overrides] "sunholo/social_dynamics" = { path = "../clone" }` at `0.4.1` while transitive pins `0.4.0`) locks with `source: "path"` and the local `content_hash`.
- [x] `[overrides]` inside a non-root dependency manifest is ignored and emits `OVR003`.
- [x] Major-version jump or downgrade emits `OVR002`; unused override emits `OVR003`.
- [x] `ailang publish` and `cmd/registry-validator` reject packages with `{ path }`/`{ git }` `[overrides]` (`PUB028`).
- [x] `ailang lock --check` reports drift when `overridden_from` or `override_reason` changes.
- [x] `content_hash` validation runs unmodified on overridden packages.
- [x] Existing locks without `[overrides]` remain byte-for-byte identical (`ailang.lock/v1`).
- [x] All tests pass (`make test`), `make fmt`, `make lint`, and `make check-boundaries` clean.

## References

- **Motivation**: GitHub issue `#2687` (`sunholo-data/ailang`)
- **Maintainer D-R ruling**: [m-pkg-version-floor-contract.md](../v1_1_0/m-pkg-version-floor-contract.md) (line 85, D-R ruled Option C, 2026-12-15)
- **Precedence prerequisite**: [m-pkg-path-dep-precedence.md](../../planned/v0_60_7/m-pkg-path-dep-precedence.md)
- **Merged local-override scope**: [local-dep-replace-override.md](../../planned/ailang-core-triage/local-dep-replace-override.md)
- **Prior policy**: [m-pkg-resolver-direct-wins.md](../v0_9_11/m-pkg-resolver-direct-wins.md)
- **Stability promise**: [stability.md](../../../docs/docs/reference/stability.md) (lines 21, 281-300)
- **Axiom reference**: [Design Axioms](/docs/references/axioms)

## Verification Log

| # | Claim | Method | Result |
|---|---|---|---|
| V1 | `[dependencies]` rejects non-exact versions (`latest`, `^~><=`) | Read `internal/pkg/manifest.go:409-411` | **Confirmed** — hard error `"ailang.toml requires exact versions (e.g., \"0.1.0\")"` |
| V2 | `PackageManifest` has no `[overrides]`, `[patch]`, or `[replace]` table | Read `internal/pkg/manifest.go:18-35` | **Confirmed** — fields are `Package`, `Exports`, `Dependencies`, `DevDeps`, `Effects`, `Metadata`, `Stability`, `Cascade`, `AIProviders`, `Extensions`, `Assets`, `Smoke`, `Release`, `Bin`, `WorkspaceResolution` |
| V3 | Resolver aborts with `*VersionConflictError` on any version mismatch across path, git, registry, and post-resolution checks | Read `internal/pkg/resolver.go:16-40,208-278,320-329,355-364,433-443` | **Confirmed** |
| V4 | Partial `#2442` fix (`rootPathDeps` / `shadowedByRootPath`) already exists on `dev`, only for equal-version shadowing | Read `internal/pkg/resolver.go:98-106,154-269` and `internal/pkg/resolver_root_path_test.go:1-45` | **Confirmed** — unequal versions still return `*VersionConflictError` |
| V5 | `warnShadowedPathDeps` is still called post-write by `ailang lock` | Read `cmd/ailang/pkg_commands.go:561` and `cmd/ailang/pkg_lock_warnings.go:13` | **Confirmed** — `m-pkg-path-dep-precedence.md` cleanup is still pending |
| V6 | `LockedPackage` has no override provenance fields; `ailang.lock/v1` and `ailang.lock/v2` (checkpoint) exist | Read `internal/pkg/lockfile.go:19-72,144-171` | **Confirmed** |
| V7 | Proposed codes `OVR001`, `OVR002`, `OVR003`, `PUB028` are unallocated | `grep -rn "PUB028\|PUB029\|PUB030\|OVR001\|OVR002\|OVR003" internal/ cmd/` | **Confirmed** — zero hits |
| V8 | Cited regression test files exist | `ls internal/pkg/resolver_test.go resolver_root_path_test.go lockfile_test.go lockcheck_test.go manifest_test.go cmd/ailang/pkg_lock_warnings_test.go pkg_lock_check_test.go` | **Confirmed** — all seven exist |
| V9 | `ParseSemver` returns `{999, 999, 999}` for `""`, `"dev"`, `"unknown"` | Read `internal/pkg/version_compat.go:16-22` | **Confirmed** — compat warnings must guard against sentinel versions |
| V10 | `cmd/registry-validator/validate.go` calls `pkg.ResolveDependencies` directly | Read `cmd/registry-validator/validate.go:58` | **Confirmed** — validator inherits resolver rules automatically |
| V11 | 1.x stability promise permits additive manifest keys in a minor while locking `[dependencies]` exact pins and flat resolution | Read `docs/docs/reference/stability.md:21,283,291-292` | **Confirmed** |
| V12 | Maintainer ruled D-R = Option C (root-only `[overrides]`, no MVS/semver ranges) on 2026-12-15 | Read `design_docs/implemented/v1_1_0/m-pkg-version-floor-contract.md:85` | **Confirmed** |

## Open Questions (for quorum / sprint planning)

1. Should local-only path overrides also get a gitignored opt-in file later (e.g. `ailang.local.toml`) so developers don't risk committing `path = "../..."`, or is the `PUB028` publish gate sufficient for v1.2.0?
2. Should `ResolveDependenciesOpts` return warnings via a structured result field or an optional callback (`ResolveWarning`), avoiding direct stderr writes inside `internal/pkg`?
3. When a root `[overrides]` entry targets a registry version and a transitive dep pins a different version, should `ailang lock` echo a one-line note on stderr even for additive `0.x` bumps (recommended: yes, in `ailang lock`'s summary line, and quiet in `ailang lock --check` when there is no drift)?
