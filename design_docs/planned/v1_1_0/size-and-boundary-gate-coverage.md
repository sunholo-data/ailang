# Size and boundary gate coverage (#584)

**Status**: Planned
**Target**: v1.1.0
**Priority**: P1 (Medium)
**Estimated**: 1 day (gate scripts + self-tests + CI wiring + ARCHITECTURE.md)
**Dependencies**: None
**Created**: 2026-12-15

## Ruling (decided — design within it, not around it)

Recorded on issue #584 (sunholo-voight-kampff, 2026-12-15, ruling by Mark Edmondson, attended,
following the 2026-12-15 issue sweep):

> **Ruling:** exempt `third_party/` (vendored); classify `internal/apiserver` and `serveapi`
> as host code (like `cmd/`), which may import the compiler; widen the file-size gate to
> `tools/` and `scripts/`, grandfathering the two existing oversized files in a baseline.
> The ruling was the blocker; implementation is routed.

Everything under "Ruling" above is settled. The rest of this doc designs the mechanism within it.

## Problem Statement

Both repo-health gates are **vacuous-pass** defects: each runs, exits 0, and is quoted downstream
(CI steps, sprint acceptance criteria) as evidence for a claim it never covered.

**Current state (measured against origin/dev `8414251d9`, see Verification Log):**

- `make check-file-sizes` (`make/code-health.mk:164–177`) enumerates only
  `find internal cmd -name "*.go"`. **157 first-party Go files** outside `internal/`+`cmd/`
  have no 800-line enforcement at all today: `tools/` (91), `serveapi/` (34), `scripts/` (12),
  `examples/` (11), `tests/` (8), `std/` (1).
- The report targets fed by the same enumeration (`report-file-sizes` `make/code-health.mk:283`,
  `codebase-health` `:305`, `largest-files` `:331`) are equally blind, so dashboards quote
  the same undercount.
- `make check-boundaries` (`scripts/check_boundaries.sh`) iterates three fixed arrays
  (`CORE_PKGS`, `DASHBOARD_PKGS`, `CORE_SURFACE_PKGS`). `grep -c 'apiserver|serveapi'
  scripts/check_boundaries.sh` → **0**, so `internal/apiserver` and `serveapi/` are unpoliced:
  the gate passes whether or not they import the compiler core. This is exactly the failure
  class the script's own header warns about ("a wrong package value silently makes the gate
  pass on every import match").
- Both gates are wired into CI (`.github/workflows/ci.yml:398` and `:406`) and quoted as
  acceptance criteria in sprint docs — the `#498` Lane B acceptance criterion
  "`make check-file-sizes` passes" would have passed identically with a 5,000-line
  `serveapi/serveapi.go`.

**Impact:** the harm is not the uncovered files themselves (only 2 oversize files exist outside
`internal/`+`cmd/`) but that both gates are cited as evidence for claims they cannot support.
`internal/apiserver` *already* imports `internal/pipeline` directly
(`internal/apiserver/server.go:33`, `load_project.go:11`) plus `internal/ast`, `internal/eval`,
`internal/effects` — a direct compiler dependency the boundary gate has never had an opinion
about.

**Staleness corrections to the issue text** (filed 2026-10-03 per the triage doc; verified against today's dev):

- The top-level `runtime/` dir no longer exists (folded into `internal/runtime`, which is in
  `CORE_PKGS`); `std/` is down to 1 `.go` file. The uncovered set today is the 157 files listed above.
- `make check-file-sizes` now already carries `-not -path "internal/third_party/*"` — the
  vendored exemption inside `internal/` landed since filing. What remains is the widening
  and the anti-vacuity floor.

## Goals

**Primary Goal:** both gates enumerate the code they are quoted for: `check-file-sizes` covers
all first-party Go files (measured 4,926 today, ≥ a recorded floor), and `check-boundaries`
classifies every first-party package, with `internal/apiserver` and `serveapi` ruled as host
code like `cmd/`.

**Success Metrics:**

- A deliberately oversized `.go` file placed under `tools/`, `scripts/`, or `serveapi/` fails
  `make check-file-sizes` (today it passes — proven by the gate's self-test fixture, not prose).
- A new first-party package added anywhere cannot silently un-scope either gate: the size gate's
  enumeration carries a file-count floor + per-root liveness, and the boundary gate fails loudly
  on any unclassified `internal/` package or new top-level Go dir.
- Both gates have self-tests wired into CI next to `make test-check-git-exec` (`ci.yml:424`),
  mirroring the existing gate self-test pattern.
- Real tree stays green: `make check-file-sizes`, `make check-boundaries` exit 0 on origin/dev
  after the change (no new violations; the two ruled oversize files are grandfathered).

## High-Impact Decisions

| Decision | Why High Impact | Chosen By | Deadline | Change Cost |
|----------|-----------------|-----------|----------|-------------|
| `internal/apiserver` and `serveapi` are HOST code (like `cmd/`): may import the compiler, must never be imported by CORE | Fixes the layer model; wrong classification fails the gate on day one | **human (ruled 2026-12-15)** | design | high |
| `third_party/` exempt from both gates (vendored) | Otherwise 10 vendored files >800 lines fail immediately | **human (ruled 2026-12-15)** | design | low |
| Size gate widened beyond the ruling's named dirs to ALL first-party Go files via a deny-list `find` (covers `tests/`, `examples/`, `std/`, and future top-level dirs) | The ruling names `tools/`+`scripts/` (where the grandfathers live) and host-classified `serveapi` (like `cmd/`, already covered); a deny-list enumeration additionally closes the re-scoping class the issue asked for | agent (within ruling; human approves this doc) | design | med |
| Enumeration is `find`-based with explicit exclusions, NOT `go list ./...` | `scripts/verify_examples.go` is `//go:build ignore`, so `go list` would silently skip it — recreating the vacuous-pass bug in a new form; also keeps the gate Go-toolchain-free like its siblings | agent | design | med |
| Grandfather baseline is a two-way ratchet (grow → fail; shrink → force baseline tightening) | Prevents the baseline becoming a one-way rubber stamp; mirrors the git-exec gate | agent | design | low |
| Boundary gate completeness: every `internal/` top-level dir and every top-level Go dir MUST be classified; unclassified → exit 2 | Closes the vacuous-pass class the script's header warns about; adds a one-line-per-new-package maintenance tax (deliberate) | agent (triage-recommended, ruling-silent) | design | med |
| Gate bodies extracted to `scripts/` with self-tests | Make recipes are not testable; `check_boundaries.sh` already lives there, `test_check_git_exec.sh` is the working precedent | agent | design | low |

### Design Freeze

- [x] Host classification of `internal/apiserver` + `serveapi` (ruled)
- [x] `third_party/` exemption (ruled)
- [x] The two grandfathered files and their baselines: `tools/build-snapshot/main.go` (1,198),
      `scripts/verify_examples.go` (1,015) (ruled; counts frozen in
      `scripts/file_size_baseline.txt` at implementation time)
- [x] find-based deny-list enumeration (not `go list`)
- [x] Exhaustive package census with unclassified → fail

### Deferred Decisions

- Exact floor constant for the size-gate anti-vacuity check (proposed 4,000 vs. measured 4,926;
  ~20% headroom) — agent may set, documented in-script
- Self-test fixture layout details (arm naming, temp-tree structure) — agent may choose,
  modeled on `scripts/test_check_git_exec.sh`
- Whether the size-gate report targets reuse the script via a `--print-files` mode or a shared
  make variable — agent may choose, as long as gate and reports use ONE enumeration
- Splitting the two grandfathered files below 800 lines and deleting their baseline rows —
  separate chores (the ratchet makes them visible on every run until then)

## Solution Design

### Overview

Widen both gates from their hardcoded scopes to the first-party tree, each with (a) the ruling's
exemptions baked in, (b) an anti-vacuity floor so the enumeration itself is checked, and
(c) a self-test that proves the widened coverage on a fixture tree, wired into CI next to the
existing gate self-test. The size gate moves from an inline make recipe into
`scripts/check_file_sizes.sh` with a grandfather baseline file; the boundary script gains a HOST
layer and an exhaustive classification census. ARCHITECTURE.md gains the HOST layer row.

### Component 1 — `scripts/check_file_sizes.sh` (new)

Bash, same conventions as `scripts/check_boundaries.sh` / `check_git_exec.sh`
(exit 0 clean, exit 1 violation, exit 2 setup/vacuity error; bash 3.2 compatible).

**Enumeration** (the single definition of "first-party Go file", also reused by the report
targets via a `--print-files` mode):

```sh
find . -name '*.go' \
  -not -path './.git/*' \
  -not -path '*/third_party/*' \
  -not -path '*/vendor/*' \
  -not -path '*/node_modules/*' \
  -not -path '*/.claude/worktrees/*' \
  -not -path './eval_results/*'
```

Exclusion rationale (each documented in-script): `.git` (not source), `third_party` (vendored —
**ruled exempt**; `internal/third_party` today holds 112 files, 10 of them >800 lines, max 1,642),
`vendor`/`node_modules` (defensive; none exist today), `.claude/worktrees` (full nested checkouts
created by agent harnesses), `eval_results` (mostly-gitignored generated scratch). Everything
else in the tree is first-party and covered — a future top-level Go dir is automatically in scope.

**Limit unchanged:** >800 lines = violation.

**Grandfather baseline** `scripts/file_size_baseline.txt` (format `<path> <line-count>`, sorted,
mirroring `git_exec_baseline.txt`):

```
scripts/verify_examples.go 1015
tools/build-snapshot/main.go 1198
```

Ratchet semantics (same shape as the git-exec gate): a baseline entry's count is a ceiling AND a
claim about the present —

- file over baseline → `exit 1`, "grew past grandfathered size"
- file under baseline → `exit 1`, "tighten the baseline" (keeps the recorded number honest;
  one-line edit; below 800 the entry should be deleted entirely)
- file gone → `exit 1`, delete the entry

**Anti-vacuity floor:** the enumerated count must be ≥ `MIN_GO_FILES` (agent sets; ~4,000
against the measured 4,926), AND each of `cmd`, `internal`, `serveapi`, `scripts`, `tools` must
contribute ≥1 file. Either failing → `exit 2` with a "the enumeration came back short — the
gate is a no-op, fix the find expression or floor" message. This is the issue's requested
loud-no-op guard.

**Make wiring** (`make/code-health.mk`): `check-file-sizes` body becomes
`@bash scripts/check_file_sizes.sh`; `report-file-sizes`, `codebase-health`, `largest-files`
replace their five `find internal cmd` expressions with the script's `--print-files` output so
the gate and the dashboards quote the same numbers.

### Component 2 — `scripts/check_boundaries.sh` (widen)

**New HOST layer.** Host code is composition-root code like `cmd/`: it may import the compiler
directly (ruled), and must never be imported by CORE.

```sh
# HOST_PKGS paths relative to repo root; subpackages inherit the classification.
HOST_PKGS=(cmd internal/apiserver serveapi)
```

Rules (script header comment updated to match; the existing module-path guard and anchored
import matching are kept):

- **Rule 1 (extended):** no CORE package imports any DASHBOARD **or HOST** package. Verified
  clean today (see Verification Log V10). Host code remains free to import DASHBOARD packages —
  it is the composition root (`cmd/` already imports `internal/apiserver`).
- **Rule 2 (unchanged):** no DASHBOARD package imports the compiler surface
  (`parser types core elaborate pipeline`) directly — via `internal/embed`. HOST is exempt
  from Rule 2 **by design** (the ruling): the key arm — `internal/apiserver` importing
  `internal/pipeline` — is sanctioned, and the gate must not fire on it.
- **Rule 3 (new, completeness census):** every first-party package must be classified.
  - Every `internal/` top-level dir (from `ls internal/`, minus `third_party`) must appear in
    exactly one of `CORE_PKGS`, `DASHBOARD_PKGS`, `BRIDGE_PKGS`, `HOST_PKGS`, `SHARED_PKGS`
    (new arrays; `BRIDGE_PKGS=(embed)`, `SHARED_PKGS` = the explicit remainder, ~90 entries
    today). An unclassified dir → `exit 2`: "classify internal/<pkg> in
    scripts/check_boundaries.sh (or add to SHARED_PKGS)". This is the anti-vacuity floor: a
    new package cannot exist unpoliced without a recorded decision.
  - Every top-level dir containing `.go` files (from `find . -maxdepth 2 -name '*.go'`, minus
    the size gate's exclusions) must be classified as HOST (`cmd`, `serveapi`), INTERNAL
    (`internal`), or TOOLING (`scripts tools tests examples std` — not layer-policed). A new
    top-level Go dir → `exit 2`.
  - Each policed set's dirs must exist (a renamed package, e.g. the `runtime/` → `internal/runtime`
    move, otherwise silently drops out of the rule loop — this already happened once; the
    `|| continue` at the missing-dir check is removed for policed sets and becomes `exit 2`).

Subpackages inherit the parent's classification (the anchored regex already matches
`internal/<pkg>/sub`).

**Root override for tests:** `AILANG_BOUNDARIES_ROOT` env var overrides the repo root (the
`go.mod` module-path guard then reads the fixture's `go.mod`), mirroring `GIT_EXEC_ROOT`.

### Component 3 — self-tests (new)

`scripts/test_check_file_sizes.sh` and `scripts/test_check_boundaries.sh`, modeled arm-for-arm on
`scripts/test_check_git_exec.sh` (fixture tree in `mktemp -d`, env-var overrides, PASS/FAIL per
arm, arms-run count check). Make targets `test-check-file-sizes` and `test-check-boundaries`;
CI steps in `.github/workflows/ci.yml` immediately after "Git exec gate self-test" (`:424`).

File-size arms (minimum):

| Arm | Fixture | Expect |
|---|---|---|
| S1 | real repo | rc=0 (control — the gate works on the real tree) |
| S2 | 900-line `.go` under `tools/` (outside `internal`+`cmd`) | rc=1 (**the #584 regression arm**) |
| S3 | 900-line `.go` under `serveapi/` | rc=1 |
| S4 | 900-line `.go` under `internal/` | rc=1 (known-positive; proves the gate itself still bites) |
| S5 | 1,642-line `.go` under `third_party/` | rc=0 (**ruled exempt**) |
| S6 | grandfathered file at exactly its baseline | rc=0 |
| S7 | grandfathered file at baseline+1 | rc=1 |
| S8 | grandfathered file at baseline−1 | rc=1, "tighten the baseline" |
| S9 | empty enumeration (floor broken) | rc=2 (vacuity guard) |

Boundary arms (minimum):

| Arm | Fixture | Expect |
|---|---|---|
| S1 | real repo | rc=0 (control) |
| S2 | CORE pkg imports DASHBOARD pkg | rc=1 |
| S3 | CORE pkg imports HOST pkg (e.g. `internal/apiserver`) | rc=1 (Rule 1 extension) |
| S4 | DASHBOARD pkg imports `internal/parser` directly | rc=1 (Rule 2 unchanged) |
| S5 | DASHBOARD pkg imports `internal/embed` | rc=0 (bridge still sanctioned) |
| S6 | HOST pkg imports `internal/pipeline` | rc=0 (**the ruling arm**) |
| S7 | fixture `internal/` with an unclassified dir | rc=2 (completeness census) |
| S8 | missing policed dir (rename case) | rc=2 |
| S9 | module-path mismatch in fixture `go.mod` | rc=2 (existing guard, now tested) |

### Component 4 — ARCHITECTURE.md

Add the HOST row to the layer table under "Architecture boundaries":

| Layer | Real packages |
|---|---|
| **host** (composition roots; may import the compiler, like `cmd/`) | `cmd/`, `internal/apiserver`, `serveapi/` |

plus one sentence on the completeness rule ("every first-party package must be classified in
`scripts/check_boundaries.sh`; unclassified packages fail the gate", ruled via #584).

### Implementation Plan

**Phase 1 — size gate** (~2.5 h)
- [ ] `scripts/check_file_sizes.sh` (enumeration, limit, baseline ratchet, floor, `--print-files`)
- [ ] `scripts/file_size_baseline.txt` (2 entries, counts frozen at land time)
- [ ] Rewire `make/code-health.mk` `check-file-sizes` (:164) + the three report targets (:283/:305/:331)
- [ ] `scripts/test_check_file_sizes.sh` + `make test-check-file-sizes` — all arms green

**Phase 2 — boundary gate** (~2.5 h)
- [ ] HOST layer, Rule 1 extension, completeness census, root override in `scripts/check_boundaries.sh`
- [ ] Classify all 109 non-third_party `internal/` dirs into CORE/DASHBOARD/BRIDGE/HOST/SHARED
      (mechanical; census check must pass on the real tree)
- [ ] Update the script header comment; ARCHITECTURE.md HOST row
- [ ] `scripts/test_check_boundaries.sh` + `make test-check-boundaries` — all arms green

**Phase 3 — wiring** (~1 h)
- [ ] CI: two self-test steps after `ci.yml:424`
- [ ] Full `make check-file-sizes`, `make check-boundaries`, `make test-check-git-exec` green on the real tree
- [ ] Changelog entry under the current themed changelog (CI-gate theme)

### Files to Modify/Create

**New files:**
- `scripts/check_file_sizes.sh` (~90 LOC) — widened size gate
- `scripts/file_size_baseline.txt` (2 lines) — grandfather ratchet baseline
- `scripts/test_check_file_sizes.sh` (~80 LOC) — gate self-test
- `scripts/test_check_boundaries.sh` (~90 LOC) — gate self-test

**Modified files:**
- `scripts/check_boundaries.sh` (+70/−15 LOC) — HOST layer, census, root override
- `make/code-health.mk` (+10/−45 LOC) — gate body delegated to script; report targets reuse enumeration
- `ARCHITECTURE.md` (+5 LOC) — HOST layer row
- `.github/workflows/ci.yml` (+6 LOC) — self-test steps

## Examples

**Before (the #498 harm, reproduced):** `serveapi/serveapi.go` at 5,000 lines —
`make check-file-sizes` exits 0; a sprint doc quoting it as acceptance evidence is quoting
a gate that never scanned the file. Same for a new `internal/gateway` package importing
`internal/parser` directly: `make check-boundaries` exits 0 because `gateway` is in no array.

**After:** the 5,000-line file fails S2/S3-class coverage (`tools/`, `serveapi/` are enumerated;
the floor guarantees the enumeration is real). The new `internal/gateway` package fails the
boundary gate with `exit 2: classify internal/gateway in scripts/check_boundaries.sh` — the
layer decision is forced at PR time instead of being silently skipped.

**Ruled behavior preserved:** `internal/apiserver/server.go:33` importing `internal/pipeline`
passes (HOST may import the compiler); a hypothetical `internal/server/foo.go` importing
`internal/parser` still fails (DASHBOARD, Rule 2); `internal/third_party/goopus/.../bands.go`
at 1,642 lines is not flagged by the size gate (vendored, exempt).

## Success Criteria

- [ ] `make check-file-sizes` enumerates ≥4,000 files including `tools/`, `scripts/`, `serveapi/`;
      exits 0 on the real tree (2 grandfathers honored at their baseline)
- [ ] `make test-check-file-sizes` green — S2/S3/S5/S9 arms prove widen + exempt + vacuity-guard
- [ ] `make check-boundaries` exits 0 on the real tree with `internal/apiserver` + `serveapi`
      classified HOST and the 109-dir census complete
- [ ] `make test-check-boundaries` green — S3/S6/S7 arms prove Rule-1-extension + ruling + census
- [ ] CI runs both self-tests (`ci.yml`, after the existing git-exec self-test step)
- [ ] `make check-file-sizes`, `make check-boundaries`, `make test-check-git-exec` unchanged-green
      (no regression to existing gates)
- [ ] ARCHITECTURE.md documents the HOST layer; `check_boundaries.sh` header comment matches reality
- [ ] All tests passing; changelog entry added

## Testing Strategy

Covered by Component 3 (self-tests are the deliverable — these gates ARE tests, so their own
coverage is the regression risk). No Go unit tests needed; the scripts stay bash 3.2-compatible
(`/bin/bash` + `bash -n` syntax check, matching `test-check-git-exec`'s pattern).

**Manual:** temporarily add a 900-line `.go` under `tools/` → `make check-file-sizes` fails;
revert. Temporarily add `import "github.com/sunholo-data/ailang/internal/parser"` to
`internal/server/` → `make check-boundaries` fails; revert. Both controls also run as self-test
arms on fixture trees so the manual step is optional.

## Non-Goals

- **Splitting the two grandfathered files** — separate chores; the ratchet surfaces them on
  every run until someone does
- **Physical `core/`+`apps/` restructure** — remains deferred Phase 4 per the
  `check_boundaries.sh` header and `m-arch-boundaries` (v0_7_0)
- **`go list`-based enumeration** — rejected (see High-Impact Decisions): build-ignored files
  and no-Go-toolchain guarantees
- **Layer-policing `tools/`/`scripts/`/`tests/` imports** — they stay TOOLING (unpoliced for
  layer rules) but census-listed; widening Rule 2 to them is a separate ruling
- **Widening `golangci-lint` scope** — already covers `./serveapi/...` (`make/code-health.mk` lint recipe)
- **Widening `tools/simplicity_metrics.sh`** — same blindness class (`grep internal cmd` at its
  :282/:317), but a different gate with banked baselines; routed as Future Work to stay proportionate
- **Changing the 800-line limit** — not asked, not touched

## Timeline

**Total: ~6 h (one day)** — Phase 1: 2.5 h · Phase 2: 2.5 h · Phase 3: 1 h.

## Risks & Mitigations

| Risk | Impact | Mitigation |
|------|--------|-----------|
| Census maintenance tax: every new `internal/` package needs one line in the script | Medium | Deliberate — the failure it replaces (silent vacuous pass) is worse; the error message says exactly where to add the line |
| Deny-list `find` sweeps in scratch/untracked `.go` (e.g. local experiments) and fails CI | Medium | Exclusions cover the known scratch dirs (`.claude/worktrees`, `eval_results`, vendored); a genuinely new top-level source dir *should* fail until classified — that is the feature |
| Shrink-side ratchet annoys (a grandfathered file edited down by 5 lines fails CI) | Low | One-line baseline edit, message says so; keeps the recorded number meaningful |
| Report targets and gate drift apart again | Low | Both use the script's single enumeration (`--print-files`); no second `find` expression exists |
| Census mis-classifies an internal package into SHARED that is really dashboard | Low | SHARED is not policed, so mis-classification only weakens rules for that one package; the census check itself (completeness) still holds; spot-review at PR |

## Axiom Compliance

**Canonical reference:** [Design Axioms](/docs/references/axioms)

This is a build/CI-infra change; it touches no language semantics.

| Axiom | Score | Justification |
|-------|-------|---------------|
| A1: Determinism | 0 | No language change |
| A2: Replayability | 0 | No language change |
| A3: Effect Legibility | 0 | No language change |
| A4: Explicit Authority | 0 | No capability changes |
| A5: Bounded Verification | +1 | Gates now verify what they claim, locally and cheaply — the bounded check is real instead of vacuous |
| A6: Safe Concurrency | 0 | No concurrency change |
| A7: Machines First | +1 | Acceptance evidence becomes machine-decidable; unclassified packages fail with an actionable message instead of passing silently |
| A8: Minimal Syntax | 0 | No syntax change |
| A9: Cost Visibility | 0 | No resource change |
| A10: Composability | +1 | Both gates reuse the existing gate-script/self-test/baseline pattern (git-exec precedent) rather than inventing a new mechanism |
| A11: Structured Failure | 0 | Exit codes/messages follow the existing 0/1/2 convention |
| A12: System Boundary | +1 | The HOST layer makes the repository's import-boundary contract explicit and enforced |

**Net Score: +4** ✅ Proceed to implementation

### Hard Violation Check

- [x] A1: no implicit nondeterminism introduced
- [x] A3: no hidden side effects
- [x] A4: no ambient access granted
- [x] A7: not optimizing for human convenience over machine analysis

## Verification Log

All claims verified against origin/dev `8414251d9` (2026-12-15, after
`git fetch -q --unshallow origin dev`; working tree clean at that commit).

| # | Claim | Command | Result |
|---|---|---|---|
| V1 | Size gate enumerates `internal`+`cmd` only | `grep -n 'find internal cmd' make/code-health.mk` | :167 (gate), :288/:295/:301/:302/:309/:310/:317/:318/:319/:324/:333 (reports) |
| V2 | 157 uncovered first-party `.go` files | per-dir `find <dir> -name '*.go' \| wc -l` | tools 91, serveapi 34, scripts 12, examples 11, tests 8, std 1 (total 157) |
| V3 | Exactly 2 oversize files outside `internal/`+`cmd/` (excl. third_party) | `find . -name '*.go' -not -path './internal/*' -not -path './cmd/*' \| xargs wc -l \| awk '$1>800'` | `tools/build-snapshot/main.go` 1198; `scripts/verify_examples.go` 1015; no others |
| V4 | `scripts/verify_examples.go` is build-ignored (kills `go list` enumeration) | `head -2 scripts/verify_examples.go` | `//go:build ignore` + `// +build ignore` |
| V5 | Size gate already excludes `internal/third_party` | `make/code-health.mk:167` | `-not -path "internal/third_party/*"` present |
| V6 | third_party is vendored and oversize | `find internal/third_party -name '*.go' \| xargs wc -l` | 112 files; 10 over 800 lines; max 1642 (`goopus/internal/celt/bands.go`); no top-level `third_party/` dir exists |
| V7 | Boundary gate blind to apiserver/serveapi | `grep -c 'apiserver\|serveapi' scripts/check_boundaries.sh` / `grep -c parser …` | 0 / 4 (control matches) |
| V8 | apiserver imports the compiler directly | `grep -rn 'internal/pipeline' internal/apiserver/*.go` | `server.go:33`, `load_project.go:11`; also `internal/ast`(19), `internal/eval`(17), `internal/effects`(20) import lines within `internal/apiserver/` |
| V9 | serveapi's current imports | `grep -rn 'ailang/internal/\|ailang/serveapi' serveapi/ --include='*.go'` | only `internal/apiserver` (1, in `serveapi_external_test.go`) + own `serveapi/protocol/*`; no compiler imports today — the classification is for what the gate must be able to *see*, and #498 Lane B explicitly planned compiler-facing growth |
| V10 | CORE imports no DASHBOARD/HOST package today (Rule 1 extension lands green) | `grep -rn 'internal/apiserver\|serveapi' --include='*.go' internal/{parser,types,eval,core,elaborate,effects,builtins,lexer,ast,pipeline,runtime,link,iface}` | empty |
| V11 | Both gates quoted in CI | `grep -n 'check-file-sizes\|check-boundaries' .github/workflows/ci.yml` | :398, :406; gate self-test precedent `make test-check-git-exec` at :424 |
| V12 | No self-tests / no size-gate script exist (negative-existence) | `ls scripts/ \| grep -E 'test_check\|file_size\|boundar'` | `check_boundaries.sh` present; **no** `check_file_sizes.sh`, **no** `test_check_boundaries.sh`, **no** `test_check_file_sizes.sh` |
| V13 | Ratchet + self-test + root-override pattern exists to copy | `scripts/check_git_exec.sh`, `scripts/test_check_git_exec.sh`, `git_exec_baseline.txt`, `tools/check-git-exec/main.go` | present, working in CI (grow→fail S3, tighten→fail S4, fixture-tree arms) |
| V14 | Boundary census scale | `ls internal/ \| wc -l` | 110 dirs incl. `third_party` → 109 to classify |
| V15 | `runtime/` no longer top-level (issue staleness) | `ls -d runtime 2>/dev/null`; `find runtime std -name '*.go' \| wc -l` | no such dir; `std/` has 1 file |
| V16 | Module-path guard + missing-dir `continue` in current script | `sed -n '1,120p' scripts/check_boundaries.sh` | guard present (:59–69); `[ -d "$dir" ] \|\| continue` at :109 and :118 (both rule loops) |
| V17 | Lint already covers serveapi (Non-Goal claim) | `make/code-health.mk` lint recipe | `golangci-lint run ./cmd/... ./internal/... ./serveapi/...` |
| V18 | Simplicity metrics share the blindness (Non-Goal claim) | `grep -n 'internal cmd' tools/simplicity_metrics.sh` | :282, :317 |
| V19 | Ruling as quoted | `curl api.github.com/repos/sunholo-data/ailang/issues/584/comments` | matches the Ruling section verbatim (sunholo-voight-kampff, 2026-12-15) |

## References

- **Issue**: sunholo-data/ailang#584 (open) — measurements, known-positive controls, suggested fix
- **Ruling**: recorded on #584, Mark Edmondson attended 2026-12-15 (quoted in full above)
- **Prior triage**: [design_docs/planned/ailang-core-triage/size-and-boundary-gates-scope.md](../ailang-core-triage/size-and-boundary-gates-scope.md) — the scope ruling this doc consumed
- **Boundary model**: [design_docs/planned/v0_7_0/m-arch-boundaries.md](../v0_7_0/m-arch-boundaries.md); [ARCHITECTURE.md > Architecture boundaries](../../../ARCHITECTURE.md)
- **Gate pattern precedent (ratchet, self-test, root override)**: `scripts/check_git_exec.sh`, `scripts/test_check_git_exec.sh`, `git_exec_baseline.txt`
- **Issue sweep context**: [design_docs/planned/issue-sweep/2026-12-15.md](../issue-sweep/2026-12-15.md)
- **Motivating near-miss**: #498 Lane B (mission iteration 138) — acceptance criteria quoted both gates for code outside their scope

## Future Work

- Split `scripts/verify_examples.go` (1,015) and `tools/build-snapshot/main.go` (1,198) below
  800 lines and delete their baseline rows (the ratchet keeps them visible until then).
- Consider widening `tools/simplicity_metrics.sh` enumeration (:282, :317) to the same
  first-party set — needs its own pass because banked snapshots under `.ailang/state/simplicity/`
  would shift.
- The physical `core/`+`apps/` restructure (deferred Phase 4) would obsolete the census's
  SHARED array — revisit then.
