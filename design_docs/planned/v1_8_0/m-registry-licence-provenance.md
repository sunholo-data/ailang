# M-REGISTRY-LICENCE-PROVENANCE: licences, sources and withdrawal in the package registry

**Status**: Planned
**Target**: v1.8.0
**Priority**: P1
**Estimated**: 4 phases, each shipped separately
**Dependencies**: [M-REGISTRY-QUALITY-GATES-V2](../v1_7_0/m-registry-quality-gates-v2.md) (shipped in v1.7.0). Phase 0 takes findings from the review of the 64 ported packages in `ailang-packages`

## Problem Statement

A package can be published with no usable licence and no record of what it was based on. Checked on v1.7.0, 2026-12-28 (rows V1 to V8 below):

- `license = "NotALicence-9"` passes `ailang pkg quality` without a finding. The only licence check, `PUB008`, notes a missing `license_url`.
- 125 packages in `ailang-packages` link to a `LICENSE` file that returns 404.
- **A published package cannot contain its licence.** `CreateTarball` packs the manifest, `.ail` files, `AGENT.md`, `CHANGELOG.md` and `assets/`. A `LICENSE` or notice file is left out silently. Most permissive licences require the notice to travel with the code, so porting MIT or BSD code correctly is not possible today without putting the notice under `assets/`.
- `inspired_by` is a list of strings. It does not separate code that was ported from a method that was followed or a program that was only used to check answers.
- `ailang unpublish` deletes every object of a version. Nothing remains to show what was published or when, and the version number can then be used again for different code, because the immutability check looks for the deleted `metadata.json`.

## Goals

**Primary Goal:** every newly published version states its licence and its sources in a form that people and programs can check, and keeps a lasting record of what was published.

**Success Metrics:**
- A published package contains its own licence text and the notices of anything ported.
- Each declared source has a project, version, link, licence and relationship.
- A version number is never reused, and a withdrawn version leaves a record.
- No package that publishes today is blocked before Mark sets the date.

**What this does not claim.** No check here can show that code was not copied. An author can omit a source. All output says "declared by the author". The words "licence verified", "clean" and "original" are not used in any message or on any page.

## High-Impact Decisions

| # | Decision | Why High Impact | Chosen By | Deadline | Change Cost |
|---|----------|-----------------|-----------|----------|-------------|
| D1 | One `[attribution]` table in `ailang.toml`, with `[[attribution.source]]` entries | Public manifest format, hard to rename once used | human: outline approved 2026-12-28 | design | high |
| D2 | New checks start as warnings. They block only from a version Mark sets, after our own packages pass | Decides who can publish | human: approved 2026-12-28 | design | med |
| D3 | The licence text comes from a file in the package, never fetched from `license_url` | Same result on both sides, offline, and the text travels with the code | agent | design | med |
| D4 | Licence compatibility has three answers: compatible, conflict, needs review. Anything not in the table needs review | Avoids legal claims the tool cannot support | agent | design | low |
| D5 | Withdrawing leaves a permanent record and never frees the version number | Changes what `unpublish` does | human: **open**, see freeze | before Phase 3 | high |
| D6 | Text searches (named sources, "clean-room" claims) only ever warn | They will be wrong sometimes | agent | design | low |

### Design Freeze

- [x] D1: format as below. Phase 0 may adjust field names before anything ships
- [x] D2: warnings first
- [ ] D5: what a hidden version does for projects that already lock it, who may hide or remove one, how long withdrawn files are kept privately, and the contact address for reports. **Needed before Phase 3. Phases 0 to 2 do not depend on it.**
- [ ] The version at which checks start to block. **Not part of this work: the code ships with no date set.**

## Verification Log

| # | Claim | How checked | Result |
|---|-------|-------------|--------|
| V1 | An unknown licence name raises nothing | `ailang pkg quality` on a probe package with `license = "NotALicence-9"` | Confirmed: gates `PUB001`, `PUB002` and unrelated badges only |
| V2 | An unknown top-level table is ignored by today's `ailang` | Same probe, with a `[[sources]]` table | Confirmed: no error, so older versions can read new manifests. `internal/pkg/manifest.go` uses `toml.Unmarshal` with no check for unknown keys |
| V3 | The usual `license_url` is broken | `curl` of the link; count over `packages/*/ailang.toml` on `main` | 404; 125 manifests use it. 135 declare `Apache-2.0`, 7 declare none |
| V4 | Licence files are not packed | Read the include list in `CreateTarball`, `internal/pkg/tarball.go` | Confirmed: `ailang.toml`, `*.ail`, `AGENT.md`, `CHANGELOG.md`, `assets/` |
| V5 | The content hash does not cover licence or manifest | Read `ContentHash`, `internal/pkg/hasher.go` | Confirmed: `.ail` files only. `tarball_hash` covers the whole upload |
| V6 | Unpublish deletes everything and frees the number | Read `handleUnpublish` in `cmd/registry-validator/unpublish.go` and the existence check in `main.go` step 4 | Confirmed by reading, not tried against a live registry |
| V7 | `PUB033` to `PUB039` are free | Search of `internal`, `cmd`, `docs` | Confirmed: highest in use is `PUB032` |
| V8 | A dated way to start blocking exists | Read `gatesHardFrom` and `ReleaseKindGateHardFrom` | Confirmed: reuse it |
| V9 | Both sides have every dependency's manifest on disk when the report is built, and it has `license` | Read `cmd/registry-validator/validate.go` (`pkg.ResolveDependencies` downloads all transitive dependencies to the cache before compiling), `PackageInfo.License` in `manifest.go`, `RegistryCacheDir` and `PackageDir` in `registry.go` | Confirmed by reading. The registry resolves for itself and does not use the publisher's lock, so versions can differ, and the publisher cannot tell: see "Dependencies". `MetadataManifest` and `IndexEntry` hold `license_url` but not `license`, so showing it needs a new field |
| V10 | `provenance` is already a metadata field with another meaning (who triggered an update) | Same file, `ProvenanceInfo` | Confirmed: hence the name `attribution` |
| V11 | How clients download tarballs, and whether the bucket is publicly readable | | **Pending**: check before Phase 3. It decides whether hiding a version can work in the validator alone |

## Solution Design

### Manifest

```toml
[package]
license = "Apache-2.0"          # an SPDX expression

[attribution]
sources = "listed"              # "listed" or "none"
ai = "generated"                # "none", "assisted" or "generated"
ai_note = "Written by coding agents from the papers listed; reviewed by the maintainers."

[[attribution.source]]
project = "example-stats"
version = "2.1.0"               # or a commit
url = "https://example.org/example-stats"
authors = "The example-stats developers"
license = "BSD-3-Clause"
relation = "ported-from"        # ported-from | method-from | checked-against | data-from
files = ["fit.ail"]
changes = "Rewritten in AILANG; arrays replace data frames."

[[attribution.source]]
title = "A paper describing the method"
authors = "A. Author"
url = "https://doi.org/..."
relation = "method-from"
```

- `ported-from`: code was translated or adapted. `method-from`: a published method was followed, not code. `checked-against`: a program's results were used as a reference. `data-from`: tables, constants or test data.
- `project` or `title` is required. `ported-from` and `data-from` also require `version`, `url`, `license` and `files`. A paper needs no licence.
- `sources = "none"` is a statement by the author. Leaving `[attribution]` out means "not declared", and is shown that way.
- `inspired_by` stays valid and is shown beside the new data. It is not converted automatically: only the author knows which relationship applies.

### Files in the package

`LICENSE`, `LICENSE.txt`, `LICENSE.md`, `NOTICE`, `THIRD_PARTY_NOTICES.md` and a `LICENSES/` folder at the package root are packed, and covered by `tarball_hash`. The content hash stays as it is, because locks depend on it.

### Checks

All are static and assembled in `BuildQualityReport`, used by client and registry. They fetch nothing: they read the package and the dependencies already extracted for compiling. Findings about the package itself are the same on both sides. Findings about dependencies are the same when both resolved the same versions. "May block" means: from the version set in one constant, `AttributionGateHardFrom`, which ships **empty**, meaning never.

| Code | Finds | Level |
|------|-------|-------|
| `PUB033` | `license` missing, or not a valid SPDX expression of known names | warn, may block |
| `PUB034` | No licence text in the package | warn, may block |
| `PUB035` | `[attribution]` missing, or an entry incomplete or contradictory (`none` with entries listed, a file that does not exist) | warn, may block |
| `PUB036` | A `ported-from` source whose notice is not in `THIRD_PARTY_NOTICES.md` or `LICENSES/` | warn, may block |
| `PUB037` | The package's licence conflicts with a source or dependency, or needs review | conflict: warn, may block. Review: warn only |
| `PUB038` | A comment or data file names a source that is not declared | warn only, never blocks |
| `PUB039` | A claim such as "clean-room" or "zero copied code" | warn only, never blocks. Suggests plain wording |

- **`PUB037`** uses a small table in the repository covering the licences we meet: MIT, BSD, ISC, Apache-2.0, MPL-2.0, LGPL, GPL and AGPL families, CC0, CC-BY, PSF. It considers only `ported-from` and `data-from` sources and dependencies: following a method or comparing answers creates no conflict here. Every other combination is "needs review". Each row cites where the rule comes from.
- **Dependencies:** `license` is read from each resolved dependency's own `ailang.toml`, in the extracted package. Publisher and registry both already resolve and extract all dependencies to compile (V9), so the check fetches nothing of its own. Each finding names the dependency and its exact version.
- **The publisher's result is a preview.** The publisher cannot see which versions the registry will resolve, so it does not try to detect a difference. It checks the versions it has, lists them, and says the registry decides. The registry checks the versions it compiled, lists them in its answer, and **only its dependency finding may block**. A difference then shows by comparing the two lists.
- A dependency that declares no licence is "unknown", shown as review, not as compatible. A local path dependency without its published version at hand is "not checked" in the preview.
- **`PUB036`** looks for the project name and its licence text. It cannot tell whether the notice is complete, and says so.
- **Names and licence list:** a fixed copy of the SPDX identifiers is kept in the repository with its version. No fetching.

### Record for each version

`metadata.json` already holds the time, the publisher and the hashes. It gains the licence, the declared attribution and the hash of each licence file. The index gains `license` and a short attribution summary, so search and package pages can show "Declared by the author: ported from 1 project, methods from 2". This shows what we published and when. It does not show who wrote something first.

### Withdrawal (Phase 3, after D5)

| State | Search and "latest" | Existing locks | Files |
|-------|---------------------|----------------|-------|
| `active` | shown | work | available |
| `hidden`, during a review | not offered | still work, with a warning (proposal) | available |
| `removed` | package page shows a neutral notice | fail with a clear error | gone from public storage, kept privately for a set time (proposal) |

- Each change adds to a `status` record: date, who, a category (`licence`, `security`, `author-request`, `other`) and a neutral public note. Records are never edited.
- A removed version keeps its metadata without the files, and its number can never be published again. `rebuild-index` must respect this.
- `ailang unpublish` becomes "remove" with these rules. Its help and the publishing guide, which today says there is no yanking, are corrected together.
- A page explains how to report a problem privately, what happens next, and that a report is not proof.

### Implementation Plan

**Phase 0: settle the format**
- [ ] Take what the review of the 64 packages found practical to record, and try the format on five of them, including one with ported code, one with only papers and one with data tables
- [ ] Adjust field names here before writing code

**Phase 1: carry the licence and the sources**
- [ ] Pack the licence files; manifest types and parsing; metadata and index fields
- [ ] `ailang pkg quality`, `pkg info` and `pkg docs` show them; JSON fields are additions only
- [ ] `ailang pkg init` or its nearest equivalent writes a starting `[attribution]`

**Phase 2: checks**
- [ ] `PUB033` to `PUB039`, all as warnings, in client and registry
- [ ] `--strict` treats `PUB033` to `PUB037` as failures, except "needs review"
- [ ] Publishing guide, CLI reference, changelog; the `ailang-packages` skill tells agents to record sources as they work
- [ ] Report over all published packages: how many would fail each check

**Phase 3: withdrawal and reporting** (needs D5 and V11)

**Phase 4: blocking** (needs Mark's date, after our packages pass)

### Files to Modify/Create

**New files:**
- `internal/pkg/attribution.go` - types, parsing and completeness rules
- `internal/pkg/licence.go` - SPDX names, expressions and the compatibility table
- `internal/pkg/quality_licence.go` - `PUB033` to `PUB039`
- `internal/pkg/testdata/licence/` - example packages

**Modified files:**
- `internal/pkg/tarball.go` - pack licence files
- `internal/pkg/manifest.go` - the `[attribution]` table
- `internal/pkg/registry_types.go` - metadata and index fields
- `internal/pkg/quality.go` - call the new checks; `QualityInputs` gains the licences of resolved dependencies (732 lines now, so logic goes in the new file)
- `cmd/registry-validator/main.go` - store the new fields; `unpublish.go` in Phase 3
- `cmd/ailang/pkg_info.go`, `cmd/ailang/pkg_quality.go`, `cmd/ailang/pkg_docs.go` - show them
- `docs/docs/guides/package-publishing.md` - guide

## Conflict Surface

No parser, type checker or VM change.

| Shared thing | Used by | Decision |
|---|---|---|
| `CreateTarball` include list | publish, dry run, installed packages | extend. Packages without licence files must produce the same bytes as before |
| `ContentHash` | locks, checkpoints, cache | leave unchanged |
| `ailang.package-quality/v1` and metadata JSON | registry site, agents, older clients | add optional fields only |
| `gatesHardFrom` | `PUB001`, `PUB002`, `PUB025` | reuse. An empty version must mean "never", which today's code does not promise: an unreadable version currently blocks. Needs its own test |
| `ProvenanceInfo` | automatic updates | leave, use another name |
| `unpublish` | CLI, publishers' scripts | override in Phase 3 only, after D5 |

Must still work: publishing a package with no `[attribution]`; installing any package already published; reading old metadata; a new manifest read by v1.7.0.

## Success Criteria

- [ ] A package's `LICENSE` and notices arrive on the installing machine (`TST-LIC-01`)
- [ ] Packages without such files pack to identical bytes (`TST-LIC-02`)
- [ ] Each check has a package that triggers it and a near miss that does not (`TST-LIC-03`)
- [ ] Client and registry give the same findings for the same resolved versions, and only the registry's dependency finding can block (`TST-LIC-04`)
- [ ] With no blocking version set, nothing new blocks (`TST-LIC-05`)
- [ ] An unknown licence or dependency never comes out as compatible (`TST-LIC-06`)
- [ ] v1.7.0 can read and install a package that uses `[attribution]` (`TST-LIC-07`)
- [ ] No output claims that a licence was verified or that code is original (`TST-LIC-08`)
- [ ] Phase 3: a removed number cannot be published again, and its record survives `rebuild-index` (`TST-LIC-09`)

## Testing Strategy

| ID | Level | Given / When / Then |
|----|-------|---------------------|
| TST-LIC-01 | integration | A package with `LICENSE` and `THIRD_PARTY_NOTICES.md`, when packed and extracted, has both with the same bytes |
| TST-LIC-02 | unit | An existing package, when packed by the old and new code, has the same tarball hash |
| TST-LIC-03 | unit | Fixture pairs for `PUB033` to `PUB039`; each test is shown to fail with its check disabled |
| TST-LIC-04 | integration | The same fixture through `pkg quality` and the validator's publish path gives equal findings. With the two sides given different versions of a dependency, each lists the version it checked and only the registry's finding can block |
| TST-LIC-05 | unit | `AttributionGateHardFrom` empty, any `ailang` version: no gate |
| TST-LIC-06 | unit | Every pair in the licence table, plus unknown names: result as listed or "needs review" |
| TST-LIC-07 | integration | The released v1.7.0 binary checks and installs a fixture with `[attribution]` |
| TST-LIC-08 | unit | All new messages searched for the banned claims |
| TST-LIC-09 | integration | Publish, remove, publish again: refused; rebuild the index: record still there |

## Deferred Decisions

- Which other data files `PUB038` reads - agent may choose, preferring few false warnings
- Layout of the package page on the site - agent may choose
- Automatic fixes, such as writing a `LICENSE` for a declared licence - agent may propose; must never invent a copyright holder

## Non-Goals

- Comparing published code with other projects' code. Possible later as a private aid for reviewers, not as a public verdict
- Legal advice, or ruling on a dispute
- Rewriting versions already published. Fixed packages get a new version
- Checking dependencies outside the AILANG registry

## Risks & Mitigations

| Risk | Impact | Mitigation |
|------|--------|-----------|
| Declarations are taken as proof | High | Fixed wording, `TST-LIC-08`, a plain statement in the guide |
| Agents fill in `[attribution]` with plausible but untrue sources | High | The guide and skill say to record sources while working and to leave "not declared" when unknown; `PUB038` and `PUB039` catch some cases |
| A wrong row in the licence table | High | Small table, each row with its reason, default "needs review"; have a lawyer read it before Phase 4 |
| Warnings are ignored | Med | Counts per package on the registry; Phase 4 |
| Requirements put off small authors | Med | Only `license`, a licence file and one line of `[attribution]` for a package with no outside sources |

## Axiom Compliance

| Axiom | Score | Justification |
|-------|-------|---------------|
| A1: Determinism | +1 | Static checks, fixed licence list, no fetching |
| A2: Replayability | +1 | A withdrawn version keeps its record |
| A3: Effect Legibility | 0 | No language change |
| A4: Explicit Authority | +1 | Withdrawal records who acted; existing key scopes apply |
| A5: Bounded Verification | 0 | Not a proof system, and says so |
| A6: Safe Concurrency | 0 | None |
| A7: Machines First | +1 | Structured fields replace free text |
| A8: Minimal Syntax | 0 | Manifest only |
| A9: Cost Visibility | 0 | None |
| A10: Composability | +1 | Licences are checked across dependencies |
| A11: Structured Failure | +1 | Codes with levels; "unknown" is its own answer |
| A12: System Boundary | +1 | States what comes from outside a package |

**Net Score: +7.** No −1 on A1, A3, A4 or A7. **Decision: proceed.**

## Review

`ailang design-quorum`, two rounds on 2026-12-28. One reviewer of three seats answered (`gpt-6.3-astra`); the others were unreachable. It rejected both rounds, each time on how dependency licences are obtained. Both objections were accepted: the check now reads extracted manifests, and the publisher's result is only a preview. The final text has not been reviewed again.

## Related Documents

- [M-REGISTRY-QUALITY-GATES-V2](../v1_7_0/m-registry-quality-gates-v2.md): `PUB029` to `PUB032` and `inspired_by`, which this extends
- [M-ECOSYSTEM-NUMERIC-PACKAGES](../v1_7_0/m-ecosystem-numeric-packages.md): the 64 ported packages
- [Package publishing guide](../../../docs/docs/guides/package-publishing.md)

---

**Document created**: 2026-12-28
**Last updated**: 2026-12-28
