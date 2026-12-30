# M-PKG-NAMESPACE-MIGRATION: Multi-Namespace Package Governance, Deprecation (`moved_to`), and Consumer Migration

- **Status**: Implementing (Phases 1–3 landed 2026-12-29; Phase 4 docs & post-v1.x live namespace execution remain)
- **Target**: `v1.8.0`
- **Priority**: P1 (Medium-High — unblocks post-v1.x namespace split after licensing review)
- **Estimated**: 3–4 engineering days
- **Dependencies**: [M-PKG-MULTI-NAMESPACE-AUTH](../../implemented/v0_38_7/m-pkg-multi-namespace-auth.md) (shipped), [M-REGISTRY-LICENCE-PROVENANCE](m-registry-licence-provenance.md) (in progress — migrations execute after licensing review completes)

## Related Documents

- [M-PKG-MULTI-NAMESPACE-AUTH](../../implemented/v0_38_7/m-pkg-multi-namespace-auth.md) — scoped `vendor/*` API keys already implemented in `cmd/registry-validator/auth.go` (this doc builds the lifecycle/migration UX on top of that auth foundation).
- [M-PKG-REGISTRY-DISCOVERABILITY](../../implemented/v0_48_0/m-pkg-registry-discoverability.md) — registry search, tags, and metadata surfacing (`ailang search`, `index.json`).
- [M-ECOSYSTEM-NUMERIC-PACKAGES](../v1_7_0/m-ecosystem-numeric-packages.md) — shipped 64 general-purpose packages into `sunholo/`, making namespace separation urgent.
- [M-REGISTRY-LICENCE-PROVENANCE](m-registry-licence-provenance.md) — licence/attribution checks (`PUB033`–`PUB039`) that will complete before existing packages move namespaces.

---

## Problem Statement

As of `v1.7.0`, the live AILANG package registry (`index.json`) contains **133 packages**, of which **132 (99.2%) live under `sunholo/`** and only **1** lives under `world/` (`world/core`). That single namespace and monorepo (`sunholo-data/ailang-packages`) currently mixes six distinct product lines, ownership boundaries, and release cadences:

1. **General-purpose reusable libraries** (~90 packages: the 64 numeric/stats/ML/tabular/viz/web/crypto ecosystem libraries plus shared Sunholo cloud/auth/billing adapters)
2. **Agent harness building blocks** (18 packages: `harness_starter`, `anthropic_messages`, `openai_responses`, `gemini_*`, `coding_tools`, `compaction`, `sessions`, `subagents`, `extensions`, `skills`, `undo`, `todo`, `web_pages`, `tern_surface`, etc.)
3. **Motoko-specific packages** (currently moving into `motoko/`)
4. **Stapledon's Voyage simulation & astrophysics** (10 packages: `relativity`, `celestial`, `observe`, `worlds`, `biosphere`, `crew_core`, `social_dynamics`, `economic`, `life`, `audio`)
5. **Daneel extensions** (7 packages: `daneel_ext_*`)
6. **AILANG World** (`world/core` and future World Apps/policies)

Concrete pain points observed in `v1.7.0`:
- **Cross-domain CI breakage & PR pileups**: Unmerged Stapledon `crew-core` drift (`0.6.1` vs `0.8.0`) failed the `crew` CI job on every unrelated numeric/provenance PR, and stacked Stapledon PR chains grew the open PR backlog to 30 PRs.
- **Noisy discovery**: `ailang search` and the registry UI show app-specific extensions (`daneel_ext_*`) and game/simulation libraries alongside general-purpose numeric and web packages.
- **No clean migration path**: Creating a new namespace works today, but moving an existing package from `sunholo/foo` to `stapledon/foo` or `harness/foo` leaves no machine-readable deprecation pointer in `index.json`, emits no warning to consumers on `ailang lock`/`check`, and requires manual edits to every consumer's `ailang.toml` and `import pkg/...` lines.

---

## Goals

- **Primary Goal**: Establish the canonical 6-namespace ownership map and add non-breaking deprecation/redirect metadata (`moved_to`), lock/check diagnostics (`DEP001`), and automated consumer rewriting (`ailang pkg migrate`) so product namespaces can split cleanly out of `sunholo/` after v1.x licensing review.
- **Success Metrics**:
  1. Zero broken lockfiles: existing published `sunholo/<pkg>@<ver>` tarballs remain immutable and installable indefinitely.
  2. `ailang search` hides deprecated/moved packages by default (opt-in `--include-deprecated`) and shows `moved → <new>` clearly when displayed.
  3. Consumers depending on a moved package receive `DEP001` on `ailang lock` and `ailang check --package .` naming the exact replacement and migration command.
  4. `ailang pkg migrate <old> <new>` rewrites `ailang.toml` and all selective/aliased/module-alias `import pkg/<old>/...` imports in a consumer workspace cleanly, passing `ailang lock` and `ailang check --package .` in a single command.
  5. Scoped publish keys (`harness/*`, `motoko/*`, `stapledon/*`, `daneel/*`, `world/*`) allow each repo/team to publish independently without holding the superuser key.

---

## Approved Namespace & Repository Taxonomy

Ratified 2026-12-28 (Mark):

| Namespace | Owns | Target Repository | Publish Scope |
|---|---|---|---|
| **`sunholo/`** | General-purpose ecosystem libs (64 numeric/stats/ML/tabular/viz/formats/web/crypto packages) + shared Sunholo cloud/auth/billing/infra adapters | `sunholo-data/ailang-packages` | `sunholo/*` |
| **`harness/`** | Agent harness building blocks (`harness_starter`, provider wire packages, `coding_tools`, `compaction`, `sessions`, `subagents`, `extensions`, `skills`, `background_jobs`, `undo`, `todo`, `web_pages`, `tern_surface`) | `sunholo-data/ailang-harness` (or monorepo subdirectory until split) | `harness/*` |
| **`motoko/`** | Motoko-specific packages | `sunholo-data/ailang-motoko` | `motoko/*` |
| **`stapledon/`** | Stapledon's Voyage simulation & astrophysics (`relativity`, `celestial`, `observe`, `worlds`, `biosphere`, `crew_core`, `social_dynamics`, `economic`, `life`, `audio`) | `sunholo-data/stapledon-packages` (or `stapledon`) | `stapledon/*` |
| **`daneel/`** | Daneel extensions (`daneel/abi`, `calendar`, `search`, `activity`, `design`, `help`, `writer`) | `daneel` / `daneel-extensions` | `daneel/*` |
| **`world/`** | AILANG World (`world/core`, World Apps, policy modules) | `sunholo-data/ailang-world` | `world/*` |

**Canonical domain tags** inside `sunholo/` (for discovery without breaking newly published general-purpose imports):
`domain:math`, `domain:stats`, `domain:ml`, `domain:table`, `domain:viz`, `domain:text`, `domain:format`, `domain:web`, `domain:crypto`, `domain:cloud`, `domain:billing`, `domain:harness`, `domain:sim`.

---

## Solution Design

### 1. Manifest Extension (`internal/pkg/manifest.go`)

Extend `StabilityConfig` (currently only `Level string`) with two optional fields:

```toml
[stability]
level = "deprecated"
moved_to = "stapledon/relativity"
deprecation_note = "Moved to the stapledon/ namespace; 0.15.x remains frozen here."
```

Validation rules in `PackageManifest.Validate()`:
- `level` accepts `"experimental"`, `"stable"`, `"deprecated"` (existing allowed set + `"deprecated"`).
- `moved_to`, when non-empty:
  - MUST be a valid `vendor/name` identifier (same regex/rules as `[package] name`).
  - MUST NOT equal `[package] name` (self-redirect rejected).
  - REQUIRES `level == "deprecated"` (rejects contradictory `level = "stable"` + `moved_to`).
- `deprecation_note` is optional free text (recommended <= 200 chars), allowed only when `level == "deprecated"`.
- Zero effect on `interface_hash_v2` (deprecation metadata does not alter exported signatures).

### 2. Registry Index & Validator Surfacing (`internal/pkg/registry_types.go`, `cmd/registry-validator/`)

- Add `MovedTo string` (`json:"moved_to,omitempty"`) and `DeprecationNote string` (`json:"deprecation_note,omitempty"`) to `IndexEntry` and `MetadataManifest`.
- `cmd/registry-validator` copies `m.Stability.MovedTo` and `m.Stability.DeprecationNote` into `metadata.json` and `index.json` on publish and during index rebuilds.
- **Target existence check (warn, not hard block)**: During `ailang pkg quality` / validator publish, if `moved_to` is set and the registry index is reachable, verify that `moved_to` already exists in `index.json`; if absent, emit a warning reminding the publisher to publish the target namespace *before* deprecating the source package.
- **No `PUB023` conflict**: `PUB023` (`ExportOverlap`) is `info`-only (`internal/pkg/quality.go:554`), and will additionally ignore overlap with a package whose `moved_to` points to the current package.

### 3. Discovery & Search (`cmd/ailang/pkg_search.go`, `cmd/ailang/pkg_info.go`)

- `ailang pkg search` (and `ailang search`) excludes entries with `stability == "deprecated"` by default; `--include-deprecated` shows them with `[deprecated → <moved_to>]`.
- `ailang pkg info <old>` always displays a prominent deprecation banner with `moved_to` and `deprecation_note`.
- `ailang pkg search --tag domain:ml` filters cleanly by canonical domain tags (already supported via tag search; document the canonical taxonomy in `docs/package-authoring.md`).

### 4. Consumer Warning (`DEP001`) on `ailang lock` & `ailang check`

- Diagnostic code **`DEP001`** (verified unallocated in `internal/` and `cmd/`):
  ```
  WARNING DEP001: dependency sunholo/relativity@0.15.0 is deprecated — moved to stapledon/relativity
    Run: ailang pkg migrate sunholo/relativity stapledon/relativity
  ```
- Emitted on `ailang lock` (when resolving against `index.json`) and optionally cached in `ailang.lock` metadata or checked on `ailang check --package .` when online/cached index is available.
- **Never a hard error**: pinned lockfiles continue to resolve and build offline deterministically (`A1`, `A4`).

### 5. Automated Consumer Rewrite (`ailang pkg migrate`)

New subcommand `ailang pkg migrate <old-vendor/name> [<new-vendor/name>] [--dry-run] [--no-lock]`:
1. If `<new-vendor/name>` is omitted, look up `<old-vendor/name>` in `index.json` and read `moved_to` (fail loudly if not deprecated/moved and no target given).
2. Update `ailang.toml`:
   - Rename key in `[dependencies]` and `[dependencies_dev]` (and `[overrides]` if present).
   - If the old dependency was a registry version, resolve the latest compatible version of `<new>` (or accept `--version <ver>`). If it was a `{ path = "..." }`, preserve path and print a reminder if the path needs updating.
3. Rewrite all `.ail` files under the package/workspace using lexer/AST import spans (never naive regex over strings/comments):
   - `import pkg/<old>/<mod> (...)` → `import pkg/<new>/<mod> (...)`
   - `import pkg/<old>/<mod> as Alias` → `import pkg/<new>/<mod> as Alias`
   - Preserves formatting, aliases, selective import lists, and comments verbatim.
4. Unless `--dry-run` or `--no-lock`, run `ailang lock` and `ailang check --package .` and print a concise diff summary.

### 6. Multi-Repo Migration Playbook (Post-v1.x Licensing Review)

For each family (`stapledon/`, `daneel/`, `harness/`):
1. Mint a scoped publish key via existing `ailang pkg key create --owner <family> --scope "<ns>/*"`.
2. Publish the new packages under `<ns>/<name>` (starting at their current semantic version or `0.1.0`, preserving `CREDITS.toml` and `CHANGELOG.md`).
3. Publish a final tombstone patch on `sunholo/<name>` setting `[stability] level = "deprecated"` and `moved_to = "<ns>/<name>"` (preserving all existing code so nothing breaks if someone upgrades the patch!).
4. Run `ailang pkg migrate` across internal consumers (`ailang-packages`, `stapledon`, `ailang-motoko`, `ailang-world`).
5. Unpublish obsolete test fixtures (`sunholo/test_pkg`, `sunholo/test_pkg_consumer`) if confirmed unused.

---

## High-Impact Decisions

| Decision | Options Considered | Chosen | Owner | Change Cost |
|---|---|---|---|---|
| **D1: Preserve `sunholo/` for 64 general-purpose libs** | (a) Move 64 libs to `stdx/`/`ailang/`; (b) Keep in `sunholo/` + canonical `domain:*` tags | **(b)** — zero churn on 64 just-published packages; splits real product noise | Mark (ratified 2026-12-28) | High later |
| **D2: `harness/` vs `motoko/`** | (a) Merge under `motoko/`; (b) Separate `harness/` and `motoko/` | **(b)** — generic harness kit vs Motoko-specific packages | Mark (ratified 2026-12-28) | Medium |
| **D3: Hard redirect vs explicit `ailang pkg migrate`** | (a) Silent loader aliasing `sunholo/X` → `stapledon/X`; (b) Immutable old packages + explicit `DEP001` warning + `ailang pkg migrate` | **(b)** — preserves deterministic builds and explicit provenance (`A1`, `A3`) | Design | Low |
| **D4: Deprecation mechanism** | (a) Unpublish old `sunholo/*` packages; (b) Freeze old versions + publish final `level = "deprecated"` + `moved_to` patch | **(b)** — never breaks existing lockfiles | Design | Low |

### Design Freeze Checklist
- [x] 6-namespace ownership map ratified (`sunholo/`, `harness/`, `motoko/`, `stapledon/`, `daneel/`, `world/`)
- [x] `sunholo/` keeps general-purpose ecosystem packages
- [ ] v1.x release & `M-REGISTRY-LICENCE-PROVENANCE` licensing review finalized before executing migrations
- [ ] Confirm whether `harness/` stays in `ailang-packages` initially or moves immediately to `sunholo-data/ailang-harness`

### Deferred Decisions (Implementer Latitude)
- Exact JSON key ordering and CLI table formatting for `ailang pkg search --include-deprecated`.
- Whether `ailang pkg migrate` lives in `cmd/ailang/pkg_migrate.go` with rewrite helpers in `internal/pkg/migrate.go`.
- Whether `DEP001` is also surfaced in `ailang pkg quality` as an `info` badge when a package depends on a deprecated upstream.

### Non-Goals
- Automatic transparent rewriting of imports at compile/load time (violates determinism and explicitness).
- Deleting or mutating already-published tarballs in GCS.
- Forcing external third-party vendors to follow Sunholo's internal repo layout.

---

## Verification Log

| Claim | Method | Result |
|---|---|---|
| `sunholo/` has 132/133 live packages, `world/` has 1 | `curl -s https://storage.googleapis.com/ailang-registry/index.json` (2026-12-28) | Confirmed (`sunholo: 132`, `world: 1`) |
| Arbitrary `vendor/*` scoped keys already supported | Read `cmd/registry-validator/auth.go:25-60,201-215` | Confirmed (`M-PKG-MULTI-NAMESPACE-AUTH` with `path.Match` globs) |
| `StabilityConfig` has no `moved_to` or `deprecation_note` | Read `internal/pkg/manifest.go:292-294` + `grep -rnE 'moved_to\|deprecation_note' internal/pkg/ cmd/registry-validator/` | Confirmed (0 hits) |
| `DEP001` is unallocated | `grep -rnE 'DEP00[1-9]' internal/ cmd/` | Confirmed (0 hits) |
| `ailang pkg migrate` subcommand does not exist | `ailang pkg --help` + `grep -rn '"migrate"' cmd/ailang/ internal/pkg/` | Confirmed (only `prompt_freeze.go --migrate` flag) |
| `PUB023` export overlap is `info`-only (does not block publish) | Read `internal/pkg/quality.go:552-554` | Confirmed (`r.badge("PUB023", "info", ...)`) |

---

## Axiom Compliance

| Axiom | Score | Rationale |
|---|---|---|
| A1 Determinism | +1 | Old versions stay immutable; no hidden registry redirect alters resolved code for an existing lockfile. |
| A2 Replayability | +1 | Consumer lockfiles remain 100% replayable even after upstream migrates namespaces. |
| A3 Effect Legibility | 0 | No change to effect system. |
| A4 Explicit Authority | +1 | Scoped `vendor/*` keys enforce per-namespace write authority; migration is an explicit user command. |
| A5 Bounded Resources | 0 | No runtime resource impact. |
| A6 Compositional Verification | 0 | Contracts/interfaces preserved across namespace move. |
| A7 Fail-Closed Semantics | +1 | Invalid `moved_to` (bad syntax, self-redirect, or non-deprecated level) rejected at manifest load. |
| A8 Minimal Surface | +1 | Reuses existing `[stability]` table and `M-PKG-MULTI-NAMESPACE-AUTH`; adds only 2 optional fields + 1 CLI subcommand. |
| A9 AI-First Ergonomics | +1 | `ailang search` hides stale namespaces by default and `DEP001` prints the exact one-line fix command. |
| A10 Honest Provenance | +1 | Clear namespace ownership and explicit `moved_to` lineage in `index.json` and `metadata.json`. |
| A11 Zero Silent Fallback | +1 | `ailang pkg migrate` fails loudly if target is unknown or post-rewrite `ailang check` fails. |
| A12 Incremental Adoption | +1 | 100% backward-compatible `omitempty` schema; existing packages and consumers require zero immediate changes. |
| **Net Score** | **+9** | **PASS** (≥ +2, zero -1 on A1/A3/A4/A7) |

---

## Implementation Plan

- **Phase 1 (1d)**: Extend `StabilityConfig` + validation (`internal/pkg/manifest.go`), `IndexEntry`/`MetadataManifest` (`internal/pkg/registry_types.go`), and validator propagation (`cmd/registry-validator/`). Unit tests for valid/invalid `moved_to` manifests and index serialization.
- **Phase 2 (1d)**: Update `ailang pkg search` (`--include-deprecated`), `ailang pkg info`, and `DEP001` warning in `ailang lock` / `ailang check --package .` + `PUB023` self-migration exemption.
- **Phase 3 (1.5d)**: Implement `internal/pkg/migrate.go` (AST/lexer-guided import rewriter + TOML updater) and `cmd/ailang/pkg_migrate.go` (`--dry-run`, `--no-lock`, `--version`), with end-to-end tests covering selective, aliased, and module-alias imports.
- **Phase 4 (0.5d)**: Docs (`docs/docs/guides/package-authoring.md`, `ailang pkg --help`, canonical `domain:*` tag table).

## Success Criteria

- [x] `ailang.toml` accepts `[stability] level = "deprecated"`, `moved_to`, `deprecation_note` and rejects invalid/self-redirect configs.
- [x] `index.json` and `metadata.json` surface `moved_to` and `deprecation_note` with backward-compatible `omitempty`.
- [x] `ailang pkg search` hides deprecated packages by default and shows them with `--include-deprecated`.
- [x] `ailang lock` emits `DEP001` naming `moved_to` and `ailang pkg migrate`.
- [x] `ailang pkg migrate <old> <new>` rewrites consumer `ailang.toml` and `.ail` imports (all import forms) without corrupting strings/comments, and passes `ailang check --package .`.
- [x] All Go tests, `make lint`, and `make check-file-sizes` pass.
