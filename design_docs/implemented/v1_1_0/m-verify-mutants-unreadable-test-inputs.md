# M-VERIFY-MUTANTS-UNREADABLE-TEST-INPUTS: `verify --mutants` must fail loudly on unreadable test inputs — never credit a kill

**Status**: Implemented
**Target**: v1.1.0 (mutation-gate wave; the gate landed on `dev` in [#2811](https://github.com/sunholo-data/ailang/pull/2811), head `fb15eacf2c290c04a023591e5fb689ba0a7d596c`)
**Priority**: P1 (High — a trust gate that can pass vacuously on a typo'd path)
**Estimated**: ~4 hours (single sprint)
**Source**: follow-up to [#2748](https://github.com/sunholo-data/ailang/issues/2748) (the mutation-gate feature request); defect recorded in [Triage 98 evidence, issue #2800 comment 7800415666](https://github.com/sunholo-data/ailang/issues/2800#issuecomment-7800415666) (2026-12-17): *"On `c93a7adbd` and current dev, a missing test path counts as a kill in `cmd/ailang/verify_mutants.go:359,441`. February 31 survived without tests (exit 1). Adding only a missing path yielded PASS (exit 0)."*
**Dependencies**: `design_docs/implemented/v1_1_0/m-verify-mutation-gate.md` (the parent feature; this doc fixes a defect in its shipped implementation and does not change its gate contract for valid inputs)

## Problem Statement

`ailang verify --mutants` evaluates whether a contract/test suite actually rejects a buggy
implementation. Its verdict is only trustworthy if a **KILLED** result means "a real failing
assertion (or Z3 counterexample) rejected the mutant". Today an **unreadable test input** —
a typo'd or missing path in the manifest's `tests` list — is appended to the same failure
list as genuine test failures, and any non-empty failure list credits a kill. The gate then
passes (`exit 0`) **precisely because the test input could not be read** — the opposite of what
the gate exists to prove, and a silent fail-open: nothing in the report distinguishes the
vacuous pass from a real one.

**Measured reproduction** (recorded in the Triage 98 evidence comment, on `c93a7adbd` and
current dev `fb15eacf`): the February 31 survivor fixture — weak contract, no tests, mutant
`feb-31` gives February 31 days — fails the gate as designed (`exit 1`). Adding **only**
`tests: ["nonexistent.ail"]` to the same manifest makes the gate **PASS** (`exit 0`), with the
survivor now reported as KILLED by "test".

**Impact:** any user of the mutation gate who misspells a test path gets a green gate whose
kill evidence is a file-read error string (`failed_tests: ["read nonexistent.ail: ..."]`).
Because the JSON report surfaces the error only as a `failed_tests` entry, a machine reader
scanning for `status: "KILLED"` sees a healthy suite. This is Critical Principle 2 ("no
silent fallbacks — fail loudly") violated inside the tool whose job is measurement honesty.

## The Defect: Mechanism (verified against `dev` `fb15eacf`)

All citations from `cmd/ailang/verify_mutants.go` unless noted:

1. `resolveManifestPath` (lines 259–267) returns the **raw path unchanged** when the
   manifest-relative candidate does not exist. So `tests: ["nonexistent.ail"]` yields a path
   that does not exist anywhere.
2. In `runMutantTests` (line 402), for each manifest test path the scratch copy is attempted:
   `os.ReadFile(tp)` fails for the nonexistent path, and line 441 appends
   `fmt.Sprintf("read %s: %v", tp, err)` to the same `failed` slice that carries the names of
   genuinely failing tests.
3. Back in `evaluateOneMutant`, line 358 receives that slice and lines 359–362 credit **any**
   non-empty slice: `res.Status = "KILLED"; res.KilledBy = "test"` with `res.FailedTests = failed`.
4. The survivor's `KilledByTest` increments, `Survived` stays 0, the coverage check passes, so
   `RawPassed` is true → the manifest (and the CLI, `exit 0`) passes.
5. The victim fixture is real and asserts the intended behavior: the February 31 survivor
   manifest (no `tests`) is expected to fail the gate
   (`cmd/ailang/verify_mutants_test.go:132–180`, mutant `feb-31` at line 149) — which is why
   adding only the bogus `tests` entry flipping it to PASS is a silent regression nobody sees.

## Class Audit: invalid inputs vs failing assertions in the test leg

Per the systemic-audit rule, the same question was asked of every way a manifest test input
can be "not a real failing assertion" in the current code:

| Test-input state | Current handling | Failure direction |
|---|---|---|
| Path unreadable (missing / permission / directory) | read error appended to kill list at `verify_mutants.go:441` → **KILLED by "test"** for every mutant | **Fail-open** (the reported bug) |
| File readable but unparseable | `runTestFile` (`cmd/ailang/test.go:157`) synthesizes a failed test named `"parse"` (`test.go:167–177`) → `FailedTests > 0` → **KILLED by "test"** for every mutant | **Fail-open, same class**: a broken test file makes the whole manifest pass vacuously |
| Scratch copy write fails | `_ = os.WriteFile(...)` (`verify_mutants.go:442–444`) silently ignored → `runTestFile` on the missing target returns nil | Fail-closed but silent |
| Test file loads but runner errors (`test.go:189`) | `runTestFile` returns nil → no kill → mutant SURVIVED → gate fails | Fail-closed, but the cause is mislabeled as a survivor |
| Test file contains zero tests (`test.go:194`) | returns nil → no kill (matches `ailang test`'s skip-files-with-no-tests convention) | Fail-closed, acceptable |

The design below fixes the two **fail-open** rows. The fail-closed rows never credit a kill,
so they cannot make the gate lie; they are documented and left unchanged (see Non-Goals).

## Solution Design

### Overview

Treat manifest test inputs like every other manifest input: validate them **once at manifest
level, before any mutant is evaluated**, and fail the manifest loudly if any test input is
unreadable or unparseable — exactly as an unreadable manifest (`verify_mutants.go:152–155`),
invalid manifest JSON, or unreadable `source` (`:181–184`) already fails it today. Inside the
per-mutant test run, structurally separate "input errors" from "failing assertions" so the
kill-credit guard at line 359 can only ever see real assertion failures (defense in depth
against the residual race window).

**The rule in one sentence:** an invalid test input is a manifest configuration error that
fails the gate; only a real failing assertion (or a proof counterexample) may credit a kill.

### Rule 1 — Manifest-level test-input validation (the fix)

In `runOneMutantManifest`, immediately after resolving `testPaths` (line 208) and **before
the baseline verify and the mutant loop**, validate each resolved test path:

1. **Readability:** `os.ReadFile(tp)` must succeed. On failure set
   `mr.Error = fmt.Sprintf("cannot read test %q: %v", tp, err)`, `mr.Passed = false`, and
   return — no mutant is evaluated, nothing is credited.
2. **Parseability:** parse the test file with `internal/lexer` + `internal/parser`
   (`p.ParseFile()`; `p.Errors()` must be empty), the same standalone check already applied to
   `source` at lines 189–196. On failure set
   `mr.Error = fmt.Sprintf("test file %q has syntax errors: %v", tp, firstError)`, fail the
   manifest, and return.

This mirrors the existing early-error contract: config errors abort the manifest with
`mr.Error` set and `mr.Passed` false, which `runMutantsGate` already folds into
`report.Passed = false` → CLI `exit 1`, and which `printMutantsGateHuman` already renders as
`ERROR <message>`. **No schema change is needed**: `ManifestMutantReport.Error`
(`json:"error,omitempty"`) already exists in `ailang.verify.mutants/v1`
(`verify_mutants.go:107`), and the schema constant stays `/v1` because no field is removed
or reinterpreted for valid manifests.

**Interaction with `expect: "fail"`:** validation errors return **before** the
`expect`-inversion at the end of `runOneMutantManifest`, so a self-test manifest with an
unreadable test input also fails. This is deliberate and consistent with the existing
contract (an unreadable `source` in an `expect: "fail"` manifest already fails today): the
self-test exists to prove the gate can fail *on survivors*, not to bless broken configuration.

### Rule 2 — Kill classification inside `runMutantTests` (defense in depth)

Change `runMutantTests` to return a two-valued outcome instead of a single `[]string`:

```go
type mutantTestOutcome struct {
    failedTests []string // real failing assertions — the ONLY input that may credit a kill
    inputErrors []string // unreadable/unwritable test inputs — must NEVER credit a kill
}
```

- The line-441 read-error branch appends to `inputErrors`, never to `failedTests`.
- The ignored `os.WriteFile` error at lines 442–444 is checked and routed to `inputErrors`.
- The kill-credit guard at lines 358–362 becomes
  `if len(outcome.failedTests) > 0 { ... KILLED by "test" ... }` — a read error can no longer
  reach it by construction, not just by prior validation (which protects against the
  validate-then-run race window).
- If `inputErrors` is non-empty after upfront validation (a file vanished or became unreadable
  mid-run), mark the mutant **INVALID** with the error as `Detail` instead of killing it:
  `INVALID` already fails the gate (`RawPassed` requires `Invalid == 0`), so even the race
  degrades loud, never vacuous-green.

### Rule 3 — `runTestFile` is untouched

`runTestFile` has two other callers — the `ailang test` package runners at
`cmd/ailang/test.go:114` and `:263` — where a parse-failed test file **legitimately** counts
as a failing test and a nil result legitimately means "skip". Its contract must not change;
the mutants gate fixes its own input classification instead. (With Rule 1 in place, the
`"parse"` synthetic failure can no longer fire for manifest test files — they were proven
parseable at manifest level and are copied verbatim into each scratch dir — and it cannot fire
for the mutated source either, since a mutated source that fails to compile is already marked
INVALID at `evaluateOneMutant` before any test runs.)

### Semantics after the fix

| Test-input state | Old outcome | New outcome |
|---|---|---|
| Path unreadable | KILLED by "test" (vacuous; gate can PASS, rc 0) | manifest error `cannot read test ...`; gate FAILS rc 1; zero kills credited |
| File unparseable | KILLED by "test" for every mutant (vacuous PASS) | manifest error `test file ... has syntax errors`; gate FAILS rc 1; zero kills credited |
| Readable + parseable, tests fail on mutant | KILLED by "test" (correct) | **unchanged** — KILLED by "test", real test names in `failed_tests` (guarded by Control B) |
| Runner load error / zero tests mid-run | no kill (survivor) | **unchanged** — no kill, never a credit |

### Implementation Plan

**Phase 1: Validation & classification** (~1.5 h)
- [ ] Add the readability + parseability validation loop in `runOneMutantManifest` (Rule 1),
      returning via the existing `mr.Error` path before the baseline verify.
- [ ] Introduce `mutantTestOutcome` and re-plumb `runMutantTests` + the `evaluateOneMutant`
      kill guard + the INVALID-on-input-error fallback (Rule 2); check the `os.WriteFile` error.

**Phase 2: Both controls + class tests** (~2 h)
- [ ] Control A (negative — encodes the recorded repro): survivor fixture (February 31, no
      inline tests, verbatim from `TestVerifyMutants_SurvivorFailsAndExpectFailSelfTest`) +
      `tests: ["nonexistent.ail"]` → gate MUST FAIL; `mr.Error` matches `cannot read test`;
      **no** mutant recorded KILLED; summary shows zero kills.
- [ ] Class test: same survivor fixture + a real file containing a deliberate syntax error in
      `tests` → manifest error mentions syntax errors; no kill credited.
- [ ] Control B (positive — guards against overcorrection): survivor fixture + a **real**
      external test file that exercises `daysInMonth` and asserts the unmutated result →
      mutant KILLED by "test" with the real test name in `failed_tests`; gate PASSES rc 0.
      The fixture follows the external-test-file convention (sibling module importing the
      module under test, as in `tests/stdlib/list_reverse_test.ail`); its concrete body is
      written by the implementer and must pass `ailang check` before being committed.
- [ ] All five existing `TestVerifyMutants_*` tests stay green **byte-for-byte unchanged**
      (`KilledByProof` :41, `KilledByTest` :85, `SurvivorFailsAndExpectFailSelfTest` :132,
      `ContractNeverMutatedAndInvalidCounts` :182, `EquivalentAndCoverageGate` :241) — they are
      the standing controls proving valid-input semantics did not move.

**Phase 3: Polish & verification** (~0.5 h)
- [ ] `go test ./cmd/ailang -run TestVerify`, `gofmt`/`make fmt`, `make check-boundaries`,
      `make check-file-sizes` all pass.

### Files to Modify/Create

**Modified files:**
- `cmd/ailang/verify_mutants.go` — validation loop in `runOneMutantManifest` (~20 LOC);
  `mutantTestOutcome` type + `runMutantTests` return change + kill-guard update + write-error
  check (~25 LOC). Single caller of `runMutantTests` exists (`:358`), so the re-plumb is local.
- `cmd/ailang/verify_mutants_test.go` — Control A, Control B, unparseable-file class test
  (~120 LOC).

**New files:** none. **Untouched:** `cmd/ailang/test.go` (Rule 3), `internal/smt/`,
`internal/testing/`, the JSON schema.

## Examples

**Before (the defect, from the recorded repro):**

```jsonc
// survivors.json — February 31 survives: weak contract, no tests → rc 1 (correct)
{
  "source": "days_weak.ail",
  "mutants": [ { "id": "feb-31", "function": "daysInMonth",
                 "find": "then 28", "replace": "then 31",
                 "bug": "gives February 31 days" } ]
}
// Add ONLY "tests": ["nonexistent.ail"] → gate PASSES rc 0, report shows:
//   "status": "KILLED", "killed_by": "test", "failed_tests": ["read nonexistent.ail: ..."]
```

**After (Rule 1 fires):**

```jsonc
// Same manifest with "tests": ["nonexistent.ail"] → rc 1, honest report:
{
  "schema": "ailang.verify.mutants/v1",
  "passed": false,
  "manifests": [ { "manifest": "survivors.json", "expect": "pass",
      "passed": false,
      "error": "cannot read test \"nonexistent.ail\": open nonexistent.ail: no such file or directory",
      "summary": { "total": 0, "killed_by_proof": 0, "killed_by_test": 0, "survived": 0, "invalid": 0 } } ]
}
// No mutant evaluated, nothing credited — the typo is impossible to miss.
```

**After (Control B — real failing assertions still kill, rc 0):**

```jsonc
{ "mutants": [ { "id": "feb-31", "status": "KILLED", "killed_by": "test",
                 "failed_tests": ["daysInMonth_february_has_28_days"] } ] }
```

## Success Criteria

- [ ] The survivor manifest with `tests: ["nonexistent.ail"]` FAILS (rc 1) with
      `cannot read test` in `manifests[].error`, and the report credits **zero** kills
      (Control A, acceptance = new regression test).
- [ ] The survivor manifest with a real external failing test file in `tests` still PASSES
      (rc 0) with the mutant KILLED by "test" and the real test name in `failed_tests`
      (Control B, acceptance = new test).
- [ ] An unparseable test file in `tests` fails the manifest with a syntax-error message and
      zero kills credited (class test).
- [ ] All five existing `TestVerifyMutants_*` tests pass unchanged (standing controls).
- [ ] No path exists in the new code where an `inputErrors` entry can reach the
      `KILLED by "test"` credit (verified by reading the re-plumbed guard).
- [ ] `go test ./cmd/ailang -run TestVerify`, `gofmt`, `make check-boundaries`,
      `make check-file-sizes` pass; JSON schema remains `ailang.verify.mutants/v1`.
- [ ] Documentation updated: a CHANGELOG entry noting the gate now rejects unreadable test
      inputs instead of crediting them.

## Testing Strategy

**Unit tests (Go, in `cmd/ailang/verify_mutants_test.go`):** Controls A and B, the
unparseable-file class test, plus an `expect: "fail"` manifest with a missing test path (must
also fail — proving the self-test cannot be satisfied by broken config).

**Integration:** the existing E2E fixtures already drive `runMutantsGate` end-to-end; the CLI
exit-code path (`verifyMutantsCommand` → `os.Exit(1)` on `!report.Passed`) is unchanged and
already exercised by the suite's rc expectations in the recorded repro.

**Manual:** none required beyond the sprint gates.

## High-Impact Decisions

| Decision | Why High Impact | Chosen By | Deadline | Change Cost |
|----------|-----------------|-----------|----------|-------------|
| D1: an unreadable test input is a **manifest-level config error** that fails the whole manifest (like unreadable `source`), not a per-mutant result | Alternatives (per-mutant INVALID, or warning) leave the error visible only in mutant rows or keep the gate green; config errors belong at config scope | human (design approval) | design | low |
| D2: validation errors ignore `expect: "fail"` — a self-test manifest with broken inputs fails | Otherwise `expect: "fail"` + a typo'd path becomes a cheap fake self-test that always "proves" the gate can fail | human (design approval) | design | low |
| D3: unparseable test files are in the same class (manifest error), not kills | The `"parse"` synthetic failure fires identically for every mutant — a vacuous pass of exactly the reported kind | human (design approval) | design | low |
| D4: `runTestFile`'s contract is untouched | Two `ailang test` callers (`test.go:114, :263`) legitimately count parse failures as failing tests; changing it would break `ailang test` to fix a gate-local problem | human (design approval) | design | med (if violated) |
| D5: JSON schema stays `ailang.verify.mutants/v1` | `manifests[].error` already exists; valid-manifest output is unchanged, so `/v2` would churn consumers for nothing | human (design approval) | design | low |

### Design Freeze

Before implementation begins, these must be resolved:

- [x] D1 — decided in this doc (manifest-level error).
- [x] D2 — decided in this doc (self-test is not satisfied by config errors).
- [x] D3 — decided in this doc (same class, manifest error).
- [x] D4 — decided in this doc (`runTestFile` untouched).
- [x] D5 — decided in this doc (schema `/v1` unchanged).

All five decisions are design-scope and cost ≤ med; none requires new human input before the
sprint unless a reviewer overturns one.

## Deferred Decisions

- Exact placement of the validation loop relative to the baseline verify (before = fail-fast
  and cheaper; after = minimal diff) — **agent may choose**, fail-fast preferred.
- Wording of the two new `mr.Error` message templates (the doc's strings are normative for
  meaning, not bytes) — **agent may choose**, as long as they name the offending path.
- Whether a parseable test file with **zero tests** merits a non-fatal stderr note in the
  gate's human output — **agent may choose**; it must never become an error or a kill.
- The `inputErrors`→INVALID `Detail` wording for the mid-run race case — **agent may choose**.

## Non-Goals

- **Baseline test-passing check** (running manifest tests against the *unmutated* source and
  failing the manifest if they already fail there) — a natural strengthening that changes the
  gate contract for currently-valid manifests; deliberately deferred (Future Work).
- **`runTestFile` semantics** — untouched per D4.
- **MID-run TOCTOU hardening beyond classification** (re-reading and re-parsing test files
  every mutant run to detect concurrent modification) — the classification fallback makes the
  window degrade loud; full hardening is not worth the per-mutant cost.
- **Schema `/v2`, coverage of fail-closed-but-mislabeled rows** (runner load errors reported
  as survivors) — documented, unchanged.
- **CLI documentation for `--mutants` generally** — separate concern, not this defect.

## Timeline

**Single sprint (~4 hours):** Phase 1 (validation + classification, ~1.5 h) → Phase 2 (both
controls + class test, ~2 h) → Phase 3 (gates + changelog, ~0.5 h). No multi-week breakdown —
this is a localized fix with its regression tests.

## Risks & Mitigations

| Risk | Impact | Mitigation |
|------|--------|-------------|
| Overcorrection: real test failures stop crediting kills | High | Control B (positive control) asserts the real external-test kill path still passes rc 0 |
| Existing `expect: "fail"` self-test fixtures break | Low | The repo contains **no** `.json` mutant manifests outside test fixtures (verified); the only `expect: "fail"` consumer is `TestVerifyMutants_SurvivorFailsAndExpectFailSelfTest`, which uses a *valid* manifest and is a standing control |
| In-repo manifests in the wild relying on the old vacuous pass | Low | The gate is unreleased as of `dev` `fb15eacf` (landed in #2811, 2026-12-16); no shipped manifests exist to migrate |
| Mid-run file disappearance (race) confuses per-mutant results | Low | `inputErrors` → INVALID (gate fails loudly); never a kill, never a vacuous pass |

## Axiom Compliance

| Axiom | Score | Justification |
|-------|-------|---------------|
| A1: Determinism | +1 | The verdict becomes a deterministic function of input validity; a typo'd path can no longer flip rc 1 → rc 0 |
| A2: Replayability | 0 | No trace/replay surface touched |
| A3: Effect Legibility | 0 | No effect or capability changes; file reads stay inside the existing CLI boundary |
| A4: Explicit Authority | 0 | No ambient access; the gate reads only paths the manifest explicitly names |
| A5: Bounded Verification | 0 | Z3 interaction unchanged; validation is strictly cheaper (fails before baseline verify) |
| A6: Safe Concurrency | 0 | No concurrency changes |
| A7: Machines First | +1 | Machine readers of the JSON report can no longer see a vacuous `KILLED`; config errors arrive in the typed `error` field instead of masquerading as `failed_tests` entries |
| A8: Minimal Syntax | 0 | No language syntax changes |
| A9: Cost Visibility | +1 | A broken manifest now fails before any per-mutant Z3/test work is spent |
| A10: Composability | 0 | Localized to the mutants gate |
| A11: Structured Failure | +1 | Invalid input → structured manifest error and non-zero exit, instead of a mislabeled kill |
| A12: System Boundary | 0 | No boundary crossings added or removed |

**Net Score: +5** → **Decision: Move forward** (threshold ≥ +2; no −1 on A1/A3/A4/A7).

## Verification Log

| # | Claim | Instrument | Finding | Status |
|---|-------|-----------|---------|--------|
| V1 | Line 441 appends the test-path read error to the kill list | `sed -n '435,448p' cmd/ailang/verify_mutants.go` | `failed = append(failed, fmt.Sprintf("read %s: %v", tp, err))` at line 441 | Confirmed |
| V2 | Line 359 credits any non-empty failure list as KILLED by "test" | `sed -n '355,365p' cmd/ailang/verify_mutants.go` | `if len(failed) > 0 { res.Status = "KILLED"; res.KilledBy = "test"; res.FailedTests = failed }` at lines 359–362 | Confirmed |
| V3 | `resolveManifestPath` returns the raw path when the manifest-relative candidate is absent | `sed -n '259,267p' cmd/ailang/verify_mutants.go` | `return p` fallback at line 267 | Confirmed |
| V4 | The February 31 survivor fixture exists and asserts rc-failure without tests | `sed -n '132,180p' cmd/ailang/verify_mutants_test.go` | `TestVerifyMutants_SurvivorFailsAndExpectFailSelfTest`, mutant `feb-31` (line 149), asserts `!repPass.Passed` and `Survived == 1` | Confirmed |
| V5 | Adding `tests: ["nonexistent.ail"]` to the survivor manifest yields PASS rc 0 | Recorded public reproduction: Triage 98 evidence comment ([#2800 comment 7800415666](https://github.com/sunholo-data/ailang/issues/2800#issuecomment-7800415666)), run on `c93a7adbd` and dev `fb15eacf` | *"Adding only a missing path yielded PASS (exit 0)"*; mechanism independently confirmed by code reading (V1→V2 chain). No first-party rerun in this authoring session — **the sprint's first task is to re-confirm this repro before the fix lands** (Control A encodes it) | Confirmed (attributed) |
| V6 | Survivor-without-tests fails rc 1 | Same comment + V4 fixture body | *"February 31 survived without tests (exit 1)"* | Confirmed (attributed) |
| V7 | An unparseable test file is credited as a kill (same fail-open class) | `sed -n '157,200p' cmd/ailang/test.go` + `sed -n '445,447p' cmd/ailang/verify_mutants.go` | Parse errors synthesize a failed test `"parse"` (test.go:167–177); `FailedTests > 0` → kill credit via V2 | Confirmed |
| V8 | No parse validation of test files exists in the manifest runner | `sed -n '130,232p' cmd/ailang/verify_mutants.go` | `runOneMutantManifest` validates manifest JSON, `source` read, `source` parse, baseline verify — nothing for `tests` | Confirmed |
| V9 | `runMutantTests` has exactly one caller | `grep -rn "runMutantTests" cmd/ailang/*.go` | Only `verify_mutants.go:358` | Confirmed |
| V10 | `runTestFile` has two `ailang test` callers whose contract would break | `grep -rn "runTestFile" cmd/ailang/*.go` | `test.go:114`, `test.go:263` (package runners), plus the two mutants-gate sites | Confirmed |
| V11 | Early errors already fail `expect: "fail"` manifests | `sed -n '230,254p' cmd/ailang/verify_mutants.go` | `mr.Expect` inversion happens only at the end; every early `mr.Error` return leaves `Passed=false` | Confirmed |
| V12 | `ManifestMutantReport.Error` exists in schema `/v1` (no schema bump needed) | `sed -n '27p;100,110p' cmd/ailang/verify_mutants.go` | `Error string json:"error,omitempty"` at line 107; `verifyMutantsSchema = "ailang.verify.mutants/v1"` at line 27 | Confirmed |
| V13 | The scratch-copy `os.WriteFile` error is silently ignored | `sed -n '435,448p' cmd/ailang/verify_mutants.go` | `_ = os.WriteFile(target, data, 0644)` at lines 442–444 | Confirmed |
| V14 | No shipped `.json` mutant manifests exist that could rely on the old behavior | `find . -name "*.json" -path "*mutant*"` (excluding design docs) + `grep -rn '"expect"' --include="*.json"` | Both empty; manifest fixtures are constructed in Go test code only | Confirmed |
| V15 | The external-test-file convention (sibling module importing the module under test) exists to cite | `head tests/stdlib/list_reverse_test.ail` | `module tests/stdlib/list_reverse_test` + `import std/list (reverse)` | Confirmed |
| V16 | The gate landed on dev in #2811 and is unreleased | GitHub: PR #2811 (public API), merged 2026-12-16, includes `cmd/ailang/verify_mutants.go` + tests; repo version `std/VERSION` = v1.0.2 | Feature is on dev ahead of release; no released consumers to migrate | Confirmed |

No AILANG language-support claims are made in this doc (it is a Go CLI fix); the only new
`.ail` fixture (Control B) is deliberately left to the implementer with an `ailang check` gate
instead of asserting unverified syntax here.

## Related Documents

- [m-verify-mutation-gate.md](m-verify-mutation-gate.md) (implemented v1.1.0, the parent feature,
  #2748/#2754) — this doc fixes a defect in that feature's shipped implementation
  (`verify_mutants.go:359,441`) and leaves its gate contract for valid inputs unchanged. Not a
  duplicate: the parent doc specifies the gate; this doc specifies how invalid test inputs
  must be rejected rather than credited.
- [#2748](https://github.com/sunholo-data/ailang/issues/2748) — the originating feature request.
- [Triage 98 evidence comment on #2800](https://github.com/sunholo-data/ailang/issues/2800#issuecomment-7800415666) —
  the recorded public reproduction this doc responds to.

*(The create-script's neural search returned unrelated high-score matches — `m-poly-ord`,
`m-smt-preflight-m0-repair`, `verify-bare-name-callee-collision` etc. — which were reviewed
and rejected as noise; the genuinely related document is the parent doc above, located by
direct knowledge of the feature's provenance.)*

## References

- [Design Axioms](/docs/references/axioms) — the 12 non-negotiable principles
- `cmd/ailang/verify_mutants.go`, `cmd/ailang/verify_mutants_test.go`, `cmd/ailang/test.go`
  on dev `fb15eacf2c290c04a023591e5fb689ba0a7d596c` — all cited line numbers
- PR [#2811](https://github.com/sunholo-data/ailang/pull/2811) — the wave that landed the gate

## Future Work

- **Baseline test-passing check:** run manifest `tests` against the unmutated source first
  and fail the manifest if they already fail — kills then measure *change*, not pre-existing
  breakage. Changes the contract for valid manifests, so it needs its own doc + quorum.
- **Runner load errors surfaced as their own report field** (today they masquerade as
  SURVIVED details) — cheap follow-up once `mutantTestOutcome` exists, but observable-output
  churn warrants its own pass over `ailang.verify.mutants` consumers.

---

**Document created**: 2026-12-17
**Last updated**: 2026-12-17
