# M-PKG-VERSION-FLOOR-CONTRACT: The package version contract is checked against authoritative sources

**Status**: Implemented
**Target**: v1.1.0
**Priority**: P1 (High) — packages publish clean and then fail for every consumer on a floor-admitted release
**Estimated**: 2 weeks (~9h/day raw incl. tests × buffer; the historical backfill is the long pole)
**Dependencies**: None for Phases A–D. The #2687 decision item (D-R) is **blocked** by [m-pkg-path-dep-precedence.md](../v0_60_7/m-pkg-path-dep-precedence.md) landing first (see Design Freeze).
**Reported**: issue sweep 2026-12-15 (cluster "package floor/versioning"): #2685, #2687, and the sibling triage row [pkg-install-ignores-ailang-floor.md](../ailang-core-triage/pkg-install-ignores-ailang-floor.md).

## Axiom Compliance

**Canonical reference:** [Design Axioms](/docs/references/axioms)

### Axiom Scoring

| Axiom | Score | Justification |
|-------|-------|---------------|
| A1: Determinism | 0 | The audit is a pure function of (package sources, manifest floor, the committed release ledger) — no new nondeterminism, none removed. |
| A2: Replayability | 0 | Lock schema and bytes unchanged (the per-package `AILANG` floors the lock already records are consumed, not altered). |
| A3: Effect Legibility | 0 | No effect changes. |
| A4: Explicit Authority | +1 | Today the floor contract is enforced against whatever source happens to be at hand (registry metadata that may be empty, or nothing at all). After this design there is exactly one authoritative source per question: the tarball's own `ailang.toml` for "what does this package require", and the release ledger for "which release exports which stdlib name". No ambient trust in a stale copy. |
| A5: Bounded Verification | +1 | The floor contract becomes fully machine-checkable locally, before publish, in bounded time (one AST pass + one table lookup per import). |
| A6: Safe Concurrency | 0 | No concurrency changes. |
| A7: Machines First | +1 | The measured failure mode is an agent/user loop: IMP010 "symbol not exported" on a package that published clean costs a diagnosis cycle because the runtime error names a stdlib symbol, not the version mismatch (~38 h of broken scheduled eparse sync before a human caught it — triage row). A structured refusal naming the earliest release that exports the name converts that loop into a one-line fix. |
| A8: Minimal Syntax | 0 | No language syntax. No new manifest keys in Phases A–D. |
| A9: Cost Visibility | 0 | No resource changes. |
| A10: Composability | +1 | A package whose floor is enforced against the real release history actually composes across the toolchain versions its floor admits — the contract stops being aspirational. |
| A11: Structured Failure | +1 | Three new structured diagnostics with codes (PUB027, VER002, VER003), each naming the requirement, the violating import, the earliest satisfying release, and the fix — replacing misattributed IMP010s and silent skips. |
| A12: System Boundary | 0 | No boundary changes. |

**Net Score: +4** → **Decision: Move forward**

### Hard Violation Check

- [x] A1 (Determinism): audit inputs are committed artifacts; no implicit nondeterminism introduced
- [x] A3 (Effects): no hidden side effects
- [x] A4 (Authority): no ambient access granted
- [x] A7 (Machines First): structured refusals are for the agent that must fix the floor; the "convenience" reading (a human remembers to raise floors) is exactly the failure being removed

## Problem Statement

The package system has a version contract — a package's `[package] ailang = ">=X"` floor promises "every release ≥ X can run this package" — and **no stage of the package lifecycle checks that contract against an authoritative source**:

- **Publish checks nothing about the floor's content.** `ailang publish` warns when the floor is *missing* (`cmd/ailang/pkg_publish.go:78`) but never asks whether the floor's *content* is true: a package that imports `std/list (nthOr)` with floor `>=0.54.18` publishes clean, although `nthOr` first shipped in v0.60.3 and every consumer on 0.54.18–0.60.2 gets `IMP010` from it (#2685). The v1.0.0 changelog and upgrade guide say so explicitly ("does not yet check", V12). The 1.0 stdlib renames make stale floors the *common* case, not the edge: no renamed name spans the cut, so every package migrating to 1.0 names has a stale floor unless its author remembers to raise it.
- **Install checks a partial, silently-skippable source.** The only `SatisfiesAILANGVersion` call in the codebase is `cmd/ailang/pkg_install.go:101`, and it checks the *registry metadata* record — not the tarball's own `ailang.toml`. When the metadata record carries no `manifest.ailang`, the `if meta.Manifest.AILANG != ""` guard skips the check with no else-branch (V3) — the observed "exit 0, no warning". The `install --path` developer loop and the `[bin]` shim exec path never look at the floor at all (V4, V5).
- **Run re-checks nothing.** The lock already records each resolved package's `AILANG` floor (`internal/pkg/lockfile.go:41`), and nothing consumes that field except lock-drift comparison (`internal/pkg/lockcheck.go:101`, V6). The only version signal on the run path is VER001, a *lock-generator-vs-binary* skew warning that exists only in `ailang check` and never fails (V5).

The consequence is measured, not hypothetical: the reporter published `sunholo/relativity@0.14.0` (floor `>=0.45.0`) and `sunholo/celestial@0.7.0` (floor `>=0.52.0`) that still import `nth_or` on rc.5 — both fail on 1.0, both would republish clean today (V23). The sibling triage row documents the install-side twin: a package whose metadata floor is missing installs cleanly and then every run fails with IMP010, which cost ~38 h of a broken scheduled sync because the runtime error names a missing stdlib symbol, not the version mismatch.

**Root cause (one, shared by all three):** the contract is verified against whatever non-authoritative source happens to be nearby — registry metadata that can be empty or stale, or nothing — instead of the two sources that are actually authoritative: the package's own manifest (what it requires) and the release history (what each release provides). The release history does not exist as data anywhere today (V7): `.stdlib-golden/` is a *current* snapshot with test-only consumers, and `internal/importhint`'s rename table has no version axis (V8).

**Impact:**
- Every downstream consumer pinned between the package's floor and the release that introduced a name it imports — agents included, which is worse: an agent hitting IMP010 has no signal that the fix is a floor bump, not a stdlib bug.
- Package authors on 1.0 migrating renamed imports — the hazard is structural now (no renamed name spans the cut), so every migrated package is affected unless it remembers the checklist item.
- The docs workaround (upgrade guide §9 checklist, commit 636579c96) is the only defense today, and it is advisory.

## Goals

**Primary Goal:** After this design, a published package's `ailang` floor is machine-verified against the release history its floor admits — at publish (hard gate), at install (hard refusal against the tarball's own manifest), and at run (hard refusal before the first IMP010) — and the refusal names the earliest release that satisfies the violated import.

**Success Metrics:**
- `sunholo/observe@0.2.0`'s exact shape (floor `>=0.54.18`, `import std/list (nthOr)`) is refused by `ailang publish` with a message naming `v0.60.3` — red test today, green after.
- `ailang publish` of the reporter's `relativity@0.14.0` shape (floor `>=0.45.0`, imports `nth_or`) is refused naming the v0.64.0 removal and the replacement name.
- `ailang install` of a package whose registry metadata lacks `manifest.ailang` but whose tarball declares a floor above the running binary refuses with the existing "requires AILANG X (you have Y)" wording — no silent skip path remains.
- A `[bin]` shim exec'd by an older binary than the package's floor refuses with a version-attributed error before any package code runs.
- The release ledger is self-maintaining: a test regenerates the current release's rows from live `std/` and fails on drift, so a new export added without a ledger row cannot ship.

## High-Impact Decisions

| Decision | Why High Impact | Chosen By | Deadline | Change Cost |
|----------|-----------------|-----------|----------|-------------|
| D1: The tarball's own `ailang.toml` is the authoritative floor at install; registry metadata remains only as a pre-download fast-fail, and a disagreement warns loudly while enforcing the tarball's value | Decides which of two sources wins when they disagree — the exact "non-authoritative source" bug class this design exists to close; a silent-skip residue would leave the triage row's repro standing | human (design review) | design | low |
| D2: Enforcement severities — publish: PUB027 hard gate; install: hard refusal; run/shim: VER003 hard refusal before code runs; `ailang check`/`lock`: VER002 non-fatal warning | Refuse-vs-warn at each point was the triage row's "multiple acceptable remedies"; the split (hard where publishing/running *this* artifact, advisory where the toolchain may legitimately differ) is the policy content | human (design review) | design | med |
| D3: The release history ships as a compact **stdlib release ledger** — rows `(module, export name) → introduced release, removed release, replacement` — generated mechanically from release tags and committed to the repo, embedded in the binary | Data-shape choice: per-release interface tables (the issue's "one interface table per release") vs the compact diff-derived ledger; the compact form is the query the three checks actually ask, is small enough to embed (publish works offline), and the generator retains per-release tables as intermediate artifacts | agent | design | med |
| D4: The publish gate is a new `PUB027` in the quality report (publisher mode gate, `--strict` gate otherwise), and the registry validator enforces the same check itself on the extracted tarball | The validator cannot trust the publisher's binary to carry the ledger (old publishers don't); the gate set "may tighten in a minor" per the ratified stability page (V15), so no promise amendment is needed | agent | design | low |
| D6: Republishing the currently-published stale-floor packages (relativity@0.14.0, celestial@0.7.0 per the report) will be refused until their floors are raised — a deliberate, one-time, user-visible friction | The first real consumers of the gate are existing packages; the sweep already flagged their sources as migrated-without-floor-bumps | human (design review sign-off, informed by the Phase 4 audit) | design | low |
| **D-R (#2687): the lock resolver's version contract — exact pins + upgrade-chain tooling vs semver-compatible resolution (MVS/`^`-ranges) vs a root `[overrides]` table** | Changes resolver *semantics* explicitly covered by the ratified 1.x stability promise ("manifest and lockfile format and resolution semantics", V15); the ask also collides with the exact-pin policy that [m-pkg-path-dep-precedence.md](../v0_60_7/m-pkg-path-dep-precedence.md) reaffirms as a non-goal | **human (maintainer) — deliberately NOT decided in this doc** | design (before any resolver work) | high |

### Design Freeze

- [x] D1 — tarball manifest is authoritative at install; no silent-skip path survives
- [x] D2 — severity split as above (reviewer may veto specific rows; the default is refuse-where-publish/run, warn-where-check/lock)
- [x] D3 — compact ledger, generated from tags, committed and embedded
- [x] D4 — PUB027 + validator-side enforcement
- [x] **D-R sign-off (maintainer): RULED C — a root-only `[overrides]` table; no semver ranges or MVS** (Mark Edmondson, attended 2026-12-15, on #2687). Overrides in a dependency's own manifest are ignored with a warning, and the lock records every override applied. "Exact pins only" stays a 1.x promise, and published dependency contracts stay inviolable (2026-03-24 ruling). Implementation merges with the queued Go-style `replace` design ([local-dep-replace-override.md](../ailang-core-triage/local-dep-replace-override.md)), stays sequenced after m-pkg-path-dep-precedence, and remains outside Phases A–D.
- [ ] D6 sign-off — reviewer confirms the one-time republish friction is acceptable (Phase 4 audit reports the real count of first-party packages affected)

## #2687: the resolver-contract decision item (presented, not decided)

`stapledons/sim` bumps its direct dep `sunholo/relativity` from 0.12.0 to 0.14.0 (additive); sibling `sunholo/observe@0.2.0` pins `relativity = "0.12.0"` exactly, so `ailang lock` aborts with a `VersionConflictError`. The reporter asks for semver-compatible resolution (MVS or `^`-ranges) **or** an `[overrides]`/`[patch]` root table. The sweep ruled NEEDS-DECISION: no such mechanism exists on dev (V14), no planned doc covers it, and the package format is under the 1.x stability promise.

**Options, with what each costs and what already constrains each:**

| Option | Shape | What it buys | What it costs / collides with |
|---|---|---|---|
| **A — status quo + upgrade-chain tooling** | Keep exact pins. Revive the never-shipped [m-pkg-upgrade-chain-tooling.md](../../implemented/v0_10_0/m-pkg-upgrade-chain-tooling.md) (Status: Planned, misfiled under implemented/, V17): a command that, given a root bump, computes and drives the republish chain (`worlds`, `crew_core`, `observe`) with the cascade machinery that already exists. | Zero manifest/resolution-semantics change; no 1.x-promise interaction; composes as-is with m-pkg-path-dep-precedence's D2/D3 rulings; the republish chain is exactly what M-PKG-AUTONOMOUS-CASCADE-SAFE was built to automate. | The friction the reporter hit remains structural: a compatible minor bump still *requires* republishes of every intermediate package; tooling makes them cheap, not unnecessary. |
| **B — semver-compatible resolution** | `[dependencies]` values become admissible ranges (`^0.12`) or the resolver runs MVS over the registry index; the lock stays exact-pinned (replayability preserved). | The diamond resolves itself: observe's `0.12.x` pin admits 0.14.0 under `^` semantics; no republishes for additive bumps. | Resolution semantics are explicitly inside the 1.x promise (V15) — a maintainer must rule whether this is an additive minor or a promise amendment. Directly collides with m-pkg-path-dep-precedence's non-goal "Multiple versions per name / semver ranges — flat exact-version deps are reaffirmed, not changed" (the v0.9.11 policy); that doc's D2 conflict error contract ("published package dependency contracts are inviolable") would need re-wording. A range-resolved graph also makes the *floor* side of this doc more load-bearing (each resolved version's own `ailang` floor must be checked — plumbing Phases A–D already provides via the lock). |
| **C — root-only `[overrides]` table** | Cargo-`[patch]`-style: the root manifest maps a dep name to one exact version for the whole graph, overriding any transitive pin. | Additive manifest key — the stability page explicitly allows new manifest keys in a minor (V15). The graph's language stays exact-pinned; the override is a single, visible, root-owned authority (A4-friendly). The reporter's case is solved without republishing anything. | Must be reconciled with m-pkg-path-dep-precedence D2 (does an override beat an unequal-version *local* claim? D2 says local claims still fail loudly) and with the queued Go-style-replace feature ([local-dep-replace-override.md](../ailang-core-triage/local-dep-replace-override.md)) — the maintainer should decide whether `[overrides]` and `[replace]` are one feature or two, before either is designed. |

**Sequencing fact:** m-pkg-path-dep-precedence is still Planned (the shadowing warning is still on dev — sweep row #2442 KEEP-PLANNED) and it rewrites exactly the resolver paths any of B/C would touch. Whatever D-R chooses, resolver work should land **after** it, or fold it in. That doc is also why this doc does not duplicate the resolver mechanics: its claim-precedence design is the substrate an `[overrides]` mechanism must compose with.

**What this doc contributes to D-R regardless of the choice:** Phases A–D make the per-package `ailang` floor real and machine-checked at every enforcement point, including the lock's already-recorded per-package floors (V6). Any resolution strategy chosen for D-R inherits that plumbing for free — a resolver that picks relativity 0.14.0 can immediately verify every resolved package's floor against the running binary.

## Solution Design

### Overview

Three coordinated pieces, all local and deterministic:

1. **The stdlib release ledger** — the missing authoritative artifact. A committed, generated data table mapping every stdlib export (functions, `pure` functions, types) to the release that introduced it, the release that removed it (if any), and its replacement name (if renamed). Generated by scanning `std/` at each release tag with the same extraction `internal/stdlibindex` uses today, diffed into rows, embedded in the binary so publish/install/check work offline.
2. **The floor audit** — one measurement: collect every stdlib name the package's sources reference (selective imports and alias member accesses, reusing the shadow-aware walker pattern from `internal/pipeline/warn_deprecated_ast.go`), and compare each against the ledger at the manifest's floor. One function, three consumers: the quality report (PUB027 gate at publish, finding in `pkg quality`), the registry validator (its own call on the extracted tarball), and `ailang check` (VER002 advisory warning).
3. **Authoritative floor enforcement at install and run** — install consults the tarball's own `ailang.toml` (and `install --path`'s manifest), refusing below-floor installs with the existing message shape; the shim/run path refuses (VER003) before executing package code, attributing the failure to the version mismatch instead of letting it surface as IMP010.

### Architecture

**Component 1: `internal/stdlibhistory` (new leaf package)**

- `data/stdlib-history.json` (generated, committed, `//go:embed`): rows
  `{module, name, kind: func|pure|type, introduced: "v0.60.3", removed: "v0.64.0" | "", replacement: "nthOr" | ""}`.
- API: `Introduced(module, name) (release, ok)`, `Removed(module, name) (release, ok)`, `Replacement(module, name) string`, `Check(floor, imports) []Violation` where a `Violation` carries the import site, the name, why it fails (`before-floor` with earliest release | `removed-in-range` with removal release and replacement), and the suggested floor (max `introduced` over the package's imports, considering removals).
- Semantics of the check, exactly: a name is floor-admissible iff `introduced <= floor` AND `removed == ""` — because the floor `>=X` admits **every** release ≥ X, a name removed anywhere at-or-after X fails the range, exactly the 1.0-rename hazard (no renamed name spans the cut, V11). Comparisons reuse `pkg.ParseSemver`/`semverTuple.gte` (the same arithmetic `SatisfiesAILANGVersion` already uses, so "floor admits" means one thing everywhere).
- The 16 pre-1.0 renames are the initial backfill's known-answer rows: `nth_or` introduced ≤ v0.26-era, removed v0.64.0, replacement `nthOr` introduced v0.60.3 — cross-checked against the upgrade guide and changelog (V11), and the generator must reproduce them.

**Component 2: the generator (`tools/stdlib-history/`, new)**

- Inputs: a **full** (non-shallow) clone with release tags; for each tag, check out `std/` and run the `moduleRe`/`exportRe`/`typeRe` extraction `internal/stdlibindex/index.go` already defines (V9, V20), plus the `parseExportMarks` deprecation scan (`internal/pipeline`) for replacement names.
- Output: per-release interface tables (intermediate artifacts, retained in the tool's output dir, not committed) and the diff-derived compact ledger (committed).
- Backfill: run once over v0.26 … v1.0.1. **This session's clone is shallow** (`.git/shallow`, depth 1 — V22), so the backfill must run on the maintainer/CI clone; the committed ledger is reviewed like any generated artifact, with spot-checks against the documented facts (V11).
- Release-time upkeep: the post-release step regenerates and commits the ledger for the new release; the drift test (below) fails the build before that step is forgotten.

**Component 3: the floor audit (measurement, new `internal/pkg/stdlibfloor.go`)**

- Collect imports: after `check.DiscoverPackageSources` (the quality runner already calls it, `cmd/ailang/pkg_quality.go`), parse each source file and collect `ast.ImportDecl`s where `Path` starts with `std/` and neither `IsPackage` nor `IsRelative` (V19).
- Collect referenced names: selective imports contribute `Symbols` (mapped back through `SymbolAliases`); module-alias imports (`import std/list as L`) contribute every `L.<name>` member access, resolved by the shadow-aware `astUseWalker` pattern (`internal/pipeline/warn_deprecated_ast.go`: `importedNames` + `RecordAccess`-on-alias, reflection-based `walkFields` fallback so no construct kind is silently skipped — V18). Whole-module imports of stdlib modules do not exist in the language (`IMP012_UNSUPPORTED_NAMESPACE`, verified live, V10), so this enumeration is complete: **every stdlib reference in an AILANG program is either a selective symbol or an alias member access.**
- One deliberate extension vs the existing walker: it must visit function bodies and contracts, not just test/property blocks (the deprecation pass gets bodies via Core; this pass stays AST-only and self-contained).
- The audit needs the package to compile? No — it is a pure source scan; it runs even when compile fails (the quality report already reports compile failure as PUB000; a stale floor is independent evidence).

**Component 4: wiring (three consumers, one measurement)**

1. `cmd/ailang/pkg_quality.go` `measurePackageQuality` runs the audit and stores violations in `QualityInputs`; `internal/pkg/quality.go` renders them as `PUB027` — a **gate** in publisher mode (publish refuses before tarball creation, so `--dry-run` surfaces it too, V24), a `--strict` gate otherwise. Message shape:
   `PUB027 stdlib import below declared floor: std/list.nthOr (used in observe/src/core.ail) requires AILANG >=0.60.3 (floor admits >=0.54.18); raise [package] ailang to ">=0.60.3" — earliest release exporting it`.
   For removed names: `… std/list.nth_or is removed in v0.64.0 (replaced by nthOr); the floor range >=0.45.0 admits releases that lack it`.
2. `cmd/registry-validator/validate.go` calls `stdlibhistory` directly on the extracted tarball (it already imports `internal/pkg` and rewrites/loads the manifest there — V21) and returns 422 on violation. The validator cannot rely on the publisher's binary carrying the ledger (publishers on old binaries have no audit — that hole is the reason the validator enforces it too, V25).
3. `ailang check` on a package dir (the `warnToolchainSkew` hook sites, `cmd/ailang/check.go:146`/`544`) emits a non-fatal `VER002` warning with the same content — advisory for local DX, machine-readable for agents.

**Component 5: install + run enforcement**

- `cmd/ailang/pkg_install.go`: keep the metadata check as a pre-download fast-fail, but (a) when `meta.Manifest.AILANG == ""`, print "registry metadata lacks the ailang floor; deferring to the package's ailang.toml" instead of skipping silently; (b) after extracting to cache, load the tarball's own manifest and refuse with the existing "requires AILANG %s (you have %s)" wording when the running `Version` does not satisfy `PackageManifest.Package.AILANG`; (c) when the two sources disagree, warn loudly and enforce the tarball's (D1).
- `install --path` (`cmd/ailang/pkg_bin.go` `installLocalBinsWithGrant`): the manifest is already in hand — same refusal.
- Run/shim: where `--package-dir` execution resolves the package root (shims exec `run --quiet --package-dir <abs> --entry <entry>`, `internal/pkg/bin.go:262` — V5), load the manifest and refuse with `VER003` before any package code runs: `VER003 (package-floor): sunholo/observe@0.2.0 requires AILANG >=0.60.3 (this binary is 0.56.1); the IMP010 "symbol not exported" this would otherwise produce is a version mismatch, not a stdlib bug`. This is the 38-hour-misdiagnosis fix.
- `ailang lock` / `lock --check`: emit VER002-style warnings for resolved packages whose recorded floor exceeds the running binary (the data is already in the lock, V6) — advisory, since a lock may legitimately target another machine's toolchain.

### Implementation Plan

**Phase 1: The ledger** (~2 days)
- [ ] `tools/stdlib-history` generator: tag scan → per-release tables → diff → compact ledger; `--backfill` mode over all tags
- [ ] `internal/stdlibhistory` package: embedded data, API, `Check`
- [ ] Backfill run on a full clone; spot-check the 16 rename rows against V11 facts
- [ ] Drift test: regenerate current-release rows from live `std/` (same extraction as stdlibindex) and diff against the embedded ledger — fails on any new export missing a row or any live name still marked removed
- [ ] Known-answer unit tests: `nthOr@>=0.54.18` → violation naming v0.60.3; `nth_or@>=0.45.0` → violation naming v0.64.0 + replacement; `headOr@>=0.60.3` → clean; `dev`/`unknown` floors bypass like `SatisfiesAILANGVersion` does

**Phase 2: The audit pass** (~1.5 days)
- [ ] `internal/pkg/stdlibfloor.go`: import collection + alias member-access resolution (walker generalized from `warn_deprecated_ast.go`, extended to function bodies/contracts)
- [ ] Unit tests per import form: selective, selective-with-alias (`nthOr as pick`), module-alias member access, alias shadowed by a local binder (must NOT be reported)
- [ ] Completeness test asserting the enumeration claim (V10): a fixture per form; whole-module stdlib import documented as unsupported (IMP012), so no coverage hole is hidden

**Phase 3: Wiring** (~2 days)
- [ ] `QualityInputs` + `PUB027` in `internal/pkg/quality.go`; publisher-mode gate; `pkg quality --json` section
- [ ] `ailang check` package-dir VER002 warning at the two existing skew-warning hook sites
- [ ] Validator: direct `stdlibhistory.Check` on the extracted tarball → 422 with the same message
- [ ] Integration tests: `pkg_publish_test.go` fixture (stale-floor package refused pre-upload, `--dry-run` included); validator handler test

**Phase 4: Install + run floors** (~2 days)
- [ ] `pkg_install.go`: post-extract manifest check, no-silent-skip branch, disagreement warning; `install --path` check
- [ ] Run/shim VER003 refusal on the `--package-dir` path; lock/lock-check advisory warnings
- [ ] Tests: metadata-lacks-floor tarball (the triage row's repro) now refuses; shim exec'd by an older fake `Version` refuses before running; floor-satisfied install unchanged (exit 0, compatibility line)

**Phase 5: Docs, changelog, audit** (~1.5 days)
- [ ] Flip the three "does not yet check" statements (V12): upgrade guide §9, package-author checklist, v1.0.0-note reference in the current changelog's *next-release* section
- [ ] `docs/docs/guides/packages.md` + publishing guide: the floor contract, the new refusals, and the fix recipe
- [ ] First-party audit: run the audit over `ailang-packages` (relativity, celestial, observe at minimum) and report the D6 blast radius; CHANGELOG entry

### Files to Modify/Create

**New files:**
- `internal/stdlibhistory/history.go` (~150 LOC) — API + `Check`
- `internal/stdlibhistory/data/stdlib-history.json` (generated, ~700 rows)
- `internal/stdlibhistory/history_test.go`, `drift_test.go` (~200 LOC)
- `internal/pkg/stdlibfloor.go` (~250 LOC) — import/name collection (walker)
- `internal/pkg/stdlibfloor_test.go` (~300 LOC)
- `tools/stdlib-history/main.go` (~250 LOC) — generator + backfill

**Modified files:**
- `cmd/ailang/pkg_quality.go` (+30 LOC) — run the audit into `QualityInputs`
- `internal/pkg/quality.go` (+40 LOC) — PUB027 finding/gate
- `cmd/ailang/pkg_install.go` (+35 LOC) — post-extract floor, no-silent-skip, disagreement warning
- `cmd/ailang/pkg_bin.go` (+10 LOC) — `install --path` floor
- `cmd/ailang/check.go` (+15 LOC) — VER002 at the skew-warning sites
- `cmd/ailang/` run/`--package-dir` entry (+20 LOC) — VER003 refusal
- `cmd/ailang/pkg_lock_check.go` or `pkg_commands.go` (+15 LOC) — advisory per-package floor warnings
- `cmd/registry-validator/validate.go` (+25 LOC) — validator gate
- `docs/docs/guides/upgrading-to-1-0.md`, `docs/docs/guides/packages.md`, publishing guide (±30 LOC), `CHANGELOG.md`

## Examples

### Example 1: publishing a stale-floor package (#2685's exact case)

**Before (v1.0.1):**
```
$ ailang publish   # observe/ailang.toml: ailang = ">=0.54.18"; imports std/list (nthOr)
✓ Published sunholo/observe@0.2.0
# every consumer on 0.54.18–0.60.2 now gets:
IMP010: symbol 'nthOr' not exported by 'std/list'
```

**After:**
```
$ ailang publish
✗ PUB027 stdlib import below declared floor (2 violations):
  std/list.nthOr (src/core.ail:14) requires AILANG >=0.60.3 — the floor ">=0.54.18"
    admits releases that lack it; raise [package] ailang to ">=0.60.3"
publish blocked by 1 quality gate — fix the floor or the import, then republish
```

### Example 2: the 1.0-rename case (relativity@0.14.0's shape)

```
$ ailang pkg quality .
✗ PUB027 stdlib import below declared floor:
  std/list.nth_or (physics/relativity.ail:8) was removed in v0.64.0 (use nthOr);
    the floor ">=0.45.0" admits v0.64.0+ where the name does not exist.
    Either migrate to nthOr and raise the floor to ">=0.60.3", or keep nth_or
    and cap the floor below v0.64.0 (not recommended).
```

### Example 3: install with missing metadata floor (the triage row's repro)

**Before:** metadata.json lacks `manifest.ailang` → the guard skips silently → exit 0 → every run: IMP010 (~38 h to diagnose by hand).
**After:** `⚠ registry metadata lacks the ailang floor; deferring to the package's ailang.toml` → post-extract: `Error: sunholo/parse@0.59.0 requires AILANG >=0.61.0 (you have 0.60.4)`.

### Example 4: the shim run-time floor

```
$ crew-watch   # shim execs ailang 0.56.1; package floor >=0.60.3
VER003 (package-floor): sunholo/observe@0.2.0 requires AILANG >=0.60.3 (this
binary is 0.56.1). The "symbol not exported" failure this run would otherwise
hit is a version mismatch, not a stdlib bug. Fix: run with a newer ailang, or
`ailang install sunholo/observe@<older>` matching this toolchain.
```

## Success Criteria

- [ ] Known-answer tests: observe-shape (floor `>=0.54.18` + `nthOr`) refused naming `v0.60.3`; relativity-shape (floor `>=0.45.0` + `nth_or`) refused naming the v0.64.0 removal + replacement; a floor at/above every import's introduction publishes clean
- [ ] `pkg quality --json` carries the violations; `publish` refuses pre-upload (including `--dry-run`); the validator returns 422 with the same code for a stale-floor tarball uploaded by a binary with no audit
- [ ] Install: tarball-manifest floor enforced; metadata-lacking-floor path prints a warning instead of skipping; `install --path` enforces; all existing install tests green except the two that assert the silent skip
- [ ] Run/shim: VER003 refusal before package code runs when binary < floor; no behavior change when floor is satisfied or absent
- [ ] Ledger drift test green; the 16 rename rows match V11's documented facts; no `stdlibhistory.Check` call hits a missing-row fallback silently (an unknown stdlib name in the ledger is a test failure, not a pass — no silent fallbacks)
- [ ] Docs: the three "does not yet check" statements updated; packages/publishing guides document the contract and refusals; CHANGELOG entry (user-visible: previously-publishing stale-floor packages are refused)
- [ ] First-party audit report committed (D6 blast radius), all tests passing (`make test`), `make fmt`, `make lint`, `make check-boundaries` clean
- [x] #2687 D-R is ruled (C, 2026-12-15) and recorded above; this doc's Phases A–D still implement none of it

## Testing Strategy

**Unit tests:** ledger semantics (introduced/removed/replacement rows, semver comparison against non-release floors like `>=0.54.18`), the audit walker (per import form, symbol aliases, shadowed alias names, function bodies + contracts + test blocks), message shapes for PUB027/VER002/VER003.

**Integration tests:** publish refusal pre-upload (`pkg_publish_test.go` mock validator, as existing tests do); validator handler 422; install end-to-end with a fixture tarball whose metadata omits the floor (the triage row's repro becomes a regression fixture); shim exec with a faked older `Version` refuses before running (the existing `installBinsTo` test harness).

**Regression fixtures ("programs that MUST still work"):**
- Every existing publish/quality test fixture with a consistent floor — unchanged behavior (`pkg_publish_test.go`, `pkg_quality_test.go`)
- `TestSatisfiesAILANGVersion` (`internal/pkg/version_compat_test.go`) — the arithmetic is reused, not changed
- `cmd/ailang/stdlib_renames_test.go` — the IMP010 rename hints are the run-time counterpart of the ledger; the ledger's rename rows must agree with `importhint.StdlibRenames` (add a consistency test so the two tables cannot drift)
- `internal/pipeline/warn_deprecated_test.go` golden cross-checks — the walker generalization must not change deprecation-warning behavior (the new pass is separate code; the existing pass is untouched)

**Manual testing:** the reporter's topology end-to-end — publish observe-shape from a scratch package against the staging registry; install it on a binary below the floor; exec the shim. All three refusals observed, each naming the release and the fix.

## Non-Goals

- **Deciding or implementing #2687 (D-R)** — presented above, decided by a maintainer; Phases A–D contain no resolver change.
- **MVS / semver ranges / `[overrides]` / `[patch]` / Go-style `replace`** — see D-R options and [local-dep-replace-override.md](../ailang-core-triage/local-dep-replace-override.md); nothing in this doc pre-empts those trade-offs.
- **Cross-package interface checks** (package A's imports from package B vs B's floor) — this design covers the *stdlib* floor only; package-to-package compatibility remains the interface-hash/cascade machinery's job.
- **Conditional imports / compat shims** (one source working on both sides of the 1.0 cut) — the upgrade guide's documented pattern (local helper) remains the answer; the guard makes the hazard visible rather than adding language surface.
- **Enforcing floors for non-stdlib names** (builtins, prelude) — auto-imported builtins are version-invariant today; revisit only if a prelude name ever gets a breaking rename.
- **The `entry.Latest` legacy-tarball fallback** in the resolver's fromRegistry conversion — noted as a backlog row by m-pkg-path-dep-precedence; unrelated to floors.

## Timeline

**Week 1** (~5 days):
- Phase 1: generator + backfill + drift test (2.5d — backfill runtime depends on the full clone, budgeted generously)
- Phase 2: audit pass + per-form tests (1.5d)
- Phase 3 start: quality wiring (1d)

**Week 2** (~5 days):
- Phase 3 finish: validator + check VER002 (1d)
- Phase 4: install + run floors (2d)
- Phase 5: docs, changelog, first-party audit, D6 report (1.5d)
- Buffer / review rework (0.5d)

**Total: ~10 working days** (≈9d raw × buffer)

## Risks & Mitigations

| Risk | Impact | Mitigation |
|------|--------|------------|
| Backfill from old tags is wrong or incomplete (e.g., a name's true introduction predates the tag range, or a tag moved) | Med — wrong ledger = false refusals at publish | Spot-checks against documented facts (V11); known-answer tests for all 16 renames; drift test makes the *current* release authoritative and self-healing; false refusals are loud and fixable by a ledger correction, not silent |
| Old publishers without the audit keep publishing stale floors | Med | The validator enforces the same check server-side (422) — the registry is the chokepoint every publish must pass regardless of client age (V21, V25) |
| The walker misses a reference form → check passes a package that still fails at runtime (false negative, the current status quo) | Low | The enumeration is provably complete for the language as it stands (V10: whole-module stdlib imports are IMP012-unsupported); a new import form must extend the walker — noted as a test comment; false negatives degrade to today's behavior, never to a wrong refusal |
| The ledger grows the binary or the check slows publish | Low | ~700 compact rows (~50 KB embedded); one AST pass per source file, microseconds against the existing Z3/compile gates |
| D6 friction: first-party republishes blocked until floors raised | Med | Deliberate and sign-off-gated (D6); the audit report gives the count before anything lands; messages name the exact one-line fix |
| `dev`/`unknown` binary versions bypass install/run checks (inherited from `SatisfiesAILANGVersion`) | Low | Same policy as today for local builds; the *publish* gate does not depend on the running binary at all (floor vs ledger), so dev-built publishers still cannot publish stale floors |

## Related Documents

**Directly governing (read before review):**
- [pkg-install-ignores-ailang-floor.md](../ailang-core-triage/pkg-install-ignores-ailang-floor.md) — the install-side triage row this design's Component 5 closes; its "what the design doc should decide" list is answered by D1/D2 here
- [m-pkg-path-dep-precedence.md](../v0_60_7/m-pkg-path-dep-precedence.md) — the blocking planned doc for #2687; its D2/D3 rulings and non-goals constrain every D-R option
- [m-pkg-resolver-direct-wins.md](../../implemented/v0_9_11/m-pkg-resolver-direct-wins.md) — the exact-pin policy any D-R option amends or reaffirms
- [m-pkg-upgrade-chain-tooling.md](../../implemented/v0_10_0/m-pkg-upgrade-chain-tooling.md) — Option A's vehicle (Status: Planned, never shipped)
- [local-dep-replace-override.md](../ailang-core-triage/local-dep-replace-override.md) — the queued cross-version override feature a D-R Option C must be reconciled with
- [stability.md](../../../docs/docs/reference/stability.md) — the ratified 1.x promise: manifest+lock format and resolution semantics (line 282), exact pins (line 290), additive manifest keys (line 21), PUB-gate tightening (line 199)
- [issue-sweep 2026-12-15](../issue-sweep/2026-12-15.md) — the cluster verdicts this doc answers (#2685 KEEP-ORPHAN P1, #2687 NEEDS-DECISION, row #2442 KEEP-PLANNED)

*(The scaffold's auto-search matches were noise — import/version keyword collisions with unrelated docs — and were replaced by the targeted list above.)*

## References

- Issues: #2685 (publish floor validation), #2687 (resolver contract — decision item), inbox reports `inbox_1796728635035_989c1791`, `inbox_1796728648105_08d51f9c`
- Upgrade guide §9 and the package-author checklist (commit 636579c96) — the docs workaround this design mechanizes
- Prior art: Rust's `rust-version` manifest field + cargo's publish-time check against the toolchain's stdlib; Go's per-release `api/` golden files — both are "release ledger" precedents
- [Design Axioms](/docs/references/axioms) — scoring above

## Verification Log

| # | Claim | Evidence |
|---|-------|----------|
| V1 | `ailang publish` never checks stdlib imports against the declared floor; its only floor-related behavior is the missing-floor warning | Read `cmd/ailang/pkg_publish.go` in full: quality gates run compile/Z3/interface-identity/assets/bins; no stdlib-name-vs-floor logic exists; `manifest.Package.AILANG == ""` warning at line 78 |
| V2 | `SatisfiesAILANGVersion` has exactly one production call site: install | `grep -rn "SatisfiesAILANGVersion" cmd/ internal/ --include="*.go"` → definition + tests (`internal/pkg/version_compat*.go`) + `cmd/ailang/pkg_install.go:101` only |
| V3 | Install checks only registry metadata and skips silently when it lacks the floor | `cmd/ailang/pkg_install.go:100-108`: `if meta.Manifest.AILANG != "" { … }` — no else branch; matches the triage row's "exit 0, no warning" repro |
| V4 | `install --path` and the bins path never check the floor | `grep -n "SatisfiesAILANGVersion\|AILANG" cmd/ailang/pkg_bin.go` → zero floor checks; `installLocalBinsWithGrant`/`installBinsWithGrant` load the manifest only for bins/caps |
| V5 | Shims exec `run --package-dir` with no floor validation; the only run-path version signal (VER001) is check-only and never fails | `internal/pkg/bin.go:262` (`runArgs := []string{"run","--quiet","--package-dir",…}`); `cmd/ailang/check_skew.go` read; sole call sites `cmd/ailang/check.go:146,544`; `warnToolchainSkew` "is a hint only — it never fails the check" |
| V6 | The lock records each package's `AILANG` floor and nothing consumes it except drift comparison | `internal/pkg/lockfile.go:41` (`AILANG` per `LockedPackage`); `grep -rn "\.AILANG\b"` → `internal/pkg/lockcheck.go:101` (drift diff) only; resolver populates it (`resolver.go` ResolvedPackage.AILANG) |
| V7 | No per-release stdlib interface data exists; `.stdlib-golden/` is a current snapshot with test-only consumers | `.stdlib-golden/` = one `.json` per module, fields `name/tier/replaced_by/deprecation_note`, no version axis; consumers: `internal/pipeline/warn_deprecated_test.go:330,371`, `cmd/ailang/stdlib_renames_test.go:252` (grep) — tests only. The issue's "already records the interface per release" is FALSE; this design builds the missing artifact (D3) |
| V8 | The rename table has no version axis | `internal/importhint/renames.go` read: `StdlibRename{Module,Old,New,Swapped,Note}` — no introduced/removed fields |
| V9 | A live stdlib interface scanner already exists and is the natural generator core | `internal/stdlibindex/index.go`: `moduleRe`/`exportRe`/`typeRe` regexes over the stdlib root; `Modules`/`TypeModules`/`SymbolsOf` APIs |
| V10 | Import-form enumeration is complete: selective imports compile; old names fail IMP010 with the rename hint; alias member access compiles; whole-module stdlib imports are unsupported | Live `ailang check` on v1.0.1 (this session): `import std/list (nthOr)` → "✓ No errors found"; `import std/list (nth_or)` → `IMP010: symbol 'nth_or' not exported by 'std/list' — 'nth_or' was renamed: use 'nthOr' from 'std/list'`; `import std/list as L` + `L.nthOr(xs,1,0)` → clean; bare `import std/list` → `IMP012_UNSUPPORTED_NAMESPACE: namespace imports not yet supported` |
| V11 | `nthOr` arrived v0.60.3; the 16 old names removed v0.64.0; no renamed name spans the cut | `docs/docs/guides/upgrading-to-1-0.md:130-131`; `changelogs/v0.32-current.md` v1.0.0 section lists all 16 removed names incl. `nth_or` and says the goldens were re-frozen; live `std/list.ail:145` exports `nthOr` (grep) |
| V12 | The docs currently record publish as not checking (#2685) | `changelogs/v0.32-current.md:362`; `upgrading-to-1-0.md:131` ("does not yet check") and `:188` (checklist: "publish does not check this yet") |
| V13 | Proposed codes PUB027, VER002, VER003 are unallocated | `grep -rn "PUB0" internal/pkg cmd/ --include="*.go" \| grep -v _test` → allocated set ends at PUB026 (highest: publish_rewrite_checkpoint.go PUB026); `grep -rn "VER00[0-9]"` → VER001 only |
| V14 | The resolver is exact-pins-only, first-come, `VersionConflictError` on any diamond | `internal/pkg/resolver.go` read (three conflict sites; `resolvedSet` version equality); `docs/docs/reference/stability.md:290` "[dependencies] Exact pins only" |
| V15 | The 1.x promise covers manifest+lock format and resolution semantics; additive manifest keys are minor-safe; the PUB gate set may tighten in a minor | `docs/docs/reference/stability.md:282`, `:21`, `:199` (the page is the ratified D-65 ruling, `design_docs/v1-mission.md:134`) |
| V16 | m-pkg-path-dep-precedence blocks #2687 and is still unimplemented | The doc's Non-Goals: "Multiple versions per name / semver ranges — reaffirmed, not changed"; sweep row #2442 KEEP-PLANNED ("warning string still on origin/dev"); sweep notes: "it is the blocking doc for the [overrides] ask in the newer #2687" (`issue-sweep/2026-12-15.md:219`) |
| V17 | Upgrade-chain tooling never shipped | `design_docs/implemented/v0_10_0/m-pkg-upgrade-chain-tooling.md` header read: "**Status**: Planned" despite living under implemented/; m-pkg-resolver-direct-wins calls it "(planned)" |
| V18 | A shadow-aware, reflection-fallback AST walker resolving selective imports and alias member accesses already exists to generalize | `internal/pipeline/warn_deprecated_ast.go` read: `importedNames` (Symbols + SymbolAliases + ModuleAlias), `RecordAccess`-on-alias → `core.GlobalRef`, `walkFields` reflection fallback ("a new expression kind is searched without being listed here") |
| V19 | `ast.ImportDecl` exposes everything the audit needs | `internal/ast/ast.go:182-191`: `Path`, `Symbols`, `ModuleAlias`, `SymbolAliases`, `IsPackage`, `IsRelative` |
| V20 | Stdlib export forms are `export func` / `export pure func` / `export type` — the generator's extraction surface | `grep -h "^export " std/*.ail \| awk '{print $2}' \| sort \| uniq -c` → 214 func, 316 pure, 59 type; zero other forms |
| V21 | The validator re-derives package state on the extracted tarball and imports `internal/pkg` directly (it can call the audit in-process) | `cmd/registry-validator/validate.go:26-118` read: rewrites path deps, resolves deps via `pkg.ResolveDependencies`, writes the lock, runs a bounded `ailang check --package .` subprocess |
| V22 | The historical backfill cannot run in this session | This clone is shallow: `.git/shallow` exists, `git log` depth 1 (commit 396f2bb9), `git tag` empty; the sweep's own "Shallow clone caveat" notes the same. The generator must run on the maintainer/CI full clone (Phase 1) |
| V23 | The reporter's measured publish cases (relativity@0.14.0 floor `>=0.45.0`, celestial@0.7.0 floor `>=0.52.0`, both importing `nth_or`) | Reporter's measurement on rc.5, cited as filed (issue #2685 / inbox 989c1791); not re-runnable here (external repo + no network to it). The Phase 5 audit re-checks the current sources with the real ledger, converting the claim into data |
| V24 | A publish gate fires before tarball creation, so `--dry-run` surfaces it | `pkg_publish.go`: `measurePackageQuality` → `BuildQualityReport` → `HasGates()` return happens before `CreateTarball` and before the dry-run early return |
| V25 | Old publisher binaries carry no audit, so the validator must enforce the check itself | V21 + the fact that the ledger embeds at build time: a publisher running any pre-v1.0.2 binary has no `stdlibhistory` call; the validator runs current code and is the universal chokepoint |
| V26 | `nth_or` predates the rename era (backfill floor for its introduced row) | `changelogs/v0.26-v0.31-measurement-cost.md:3039` "Added — nth_or / head_or / last_or in std/list"; the backfill's tag scan will produce the exact release |
| V27 | The `--package-dir` run entry exists and is where VER003 hooks | `cmd/ailang/main_run_exec.go:120` (`PackageDir` in runner options); `run_policy.go:83` refuses `--package-dir` under `--policy`; exact hook placement (main_run_exec vs loader layout) left as a deferred decision |

## Issue Coverage Map

| Issue / row | Disposition in this design |
|---|---|
| **#2685** — publish: validate stdlib imports against the declared floor | **Closed** by Phases 1–3 (+ validator): the release ledger is the authoritative per-release interface record the issue asked for (its "`.stdlib-golden/` already records the interface per release" premise was false — V7 — so the design builds the artifact), and `publish`/`pkg quality` refuse with the earliest-exporting release named. |
| **pkg-install-ignores-ailang-floor.md** (sibling triage row) — install ignores the tarball's own floor; shims install and runs fail with IMP010 | **Closed** by Phase 4: the tarball's own `ailang.toml` becomes the authoritative install source (D1), the silent metadata skip disappears, `install --path` enforces, and the shim/run path refuses with a version-attributed VER003 before the first IMP010. The row's four "what the design doc should decide" points are answered by D1, D2, and the shared message contract. |
| **#2687** — lock: semver-compatible resolution or `[overrides]` for transitive diamond bumps | **Not closed — deliberately.** Presented as design-freeze item D-R with three costed options (A: exact pins + revived upgrade-chain tooling; B: semver-compatible resolution; C: root `[overrides]`), and left for a maintainer decision, per the sweep's NEEDS-DECISION verdict. Sequencing fact recorded: whatever is chosen lands after (or folds in) m-pkg-path-dep-precedence. This doc contributes the floor plumbing any option inherits. |

## Future Work

- The D-R decision (#2687) and whatever resolver feature follows from it — see the options table
- Ledger-driven `ailang doctor` hint: given a package's imports, suggest the minimal honest floor (the audit already computes it)
- Cross-package floor composition: publishing a package whose *dependencies'* floors exceed its own declared floor — same audit, package-to-package, once the registry metadata reliably carries floors
- `entry.Latest` legacy-tarball fallback (carried from m-pkg-path-dep-precedence's non-goals)

---

**Document created**: 2026-12-15
**Last updated**: 2026-12-15
