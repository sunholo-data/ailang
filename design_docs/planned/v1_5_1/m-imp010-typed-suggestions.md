# IMP010 Typed, Ranked Import Suggestions (Prefix-of-Export First)

**Status**: Planned
**Target**: v1.5.1
**Priority**: P1 (Medium) — costs agent check cycles on every stdlib family with short names, but is not a correctness bug
**Estimated**: 3 days (1d importhint engine + 1d producer wiring + 0.5d quickfix/docs + 0.5d testing buffer)
**Dependencies**: None

## Problem Statement

An agent (or human) writing `import std/json (ji)` — guessing the int constructor from the
`js/jo/ja/jb` family — gets:

```
IMP010: symbol 'ji' not exported by 'std/json' — did you mean 'ja'? (exported by 'std/json')
```

`'ja'` is the **array** constructor. The right answer is `jint` (`int -> Json`), of which `ji`
is a strict prefix. A follow-up guess of `jn` (looks like "number") is actually the **null**
constructor `() -> Json`. Real-world cost, hit while adding commands to `sunholo/auth_server`:
**two failed `ailang check` cycles** on a task that should have needed zero.

**Current State (verified, see Verification Log):**

1. **The suggestion engine misranks abbreviations.** `closestExportWithMod`
   (`internal/importhint/importhint.go:145`) has four tiers: normalised-equality, a
   prefix-relation tier that requires the **shorter side ≥ 3 chars** (line 164), Levenshtein ≤ 2,
   and word-overlap. A 2-char abbreviation like `ji` can never reach the prefix tier, so it falls
   to Levenshtein — where `ja`, `jb`, `jn`, `jo`, `js` are **all** distance 1 and the first hit in
   sorted order wins (line 175 uses strict `<`, so ties are broken by lexicographic order of
   `SymbolsOf` output). `ja` sorts first. The agent gets a confidently wrong answer.

2. **Suggestions carry no types.** Even when a suggestion is close, the model cannot tell
   `jn: () -> Json` (null) from `jint: int -> Json` without another check cycle. Both IMP010
   producers hold full typed export data at the error site — the loader has
   `map[string]*ast.FuncDecl` (params + return types), the linker has
   `iface.IfaceItem.Type *types.Scheme` (`internal/iface/iface.go:46`) — but they pass only
   `(symbol, modID)` to `importhint.IMP010` (`internal/loader/loader_errors.go:23`,
   `internal/link/report.go:27`) and discard it.

3. **Non-stdlib modules get no suggestion at all.** Ranking pulls its candidate list from
   `stdlibindex.SymbolsOf`, which only indexes `std/` modules (`internal/stdlibindex/index.go:128`).
   Verified live: `import mylib (widg)` against a module exporting `widget`/`wobble` produces bare
   `IMP010: symbol 'widg' not exported by 'mylib'` — no hint, even at edit distance 1. Meanwhile
   both producers already compute an `available` export list for the error's `Data`
   (`internal/loader/loader.go:520-529`, `internal/link/module_linker.go:117-125`) that the
   ranker never sees.

4. **Two of the four IMP010 producers are behind the others.** `internal/repl/registry_reexports.go:137`
   emits IMP010 without calling `importhint` at all; `internal/repl/registry_scripts.go:61` calls
   the hint but, like the others, without the in-hand export list.

**Impact:** every AI agent and human writing imports against short-name stdlib families
(`std/json` j*, `std/list`, `std/option`) pays 1–2 wasted check cycles per cold-start miss, and
the wrong-but-confident suggestion (`ja`) actively steers toward a *type-correct but
semantically wrong* fix. For the AILANG program (deterministic AI-authored code) this is direct
friction on the core loop.

## Goals

**Primary Goal:** Make one `ailang check` cycle sufficient to name the correct export: rank
strict-prefix (abbreviation) matches above typo-distance matches, and show each suggestion's
type.

**Success Metrics:**
- `import std/json (ji)` → top suggestion is `jint`, with `jint: int -> Json` visible in the same message (acceptance test).
- `import <user-module> (widg)` → suggestions appear (the std-only gap closed; acceptance test).
- Message keeps the `did you mean 'X'?` prefix shape so the existing quickfix rename (`internal/quickfix/quickfix.go:40`) auto-fixes `ji` → `jint` (regression test).
- No change to any non-IMP010 diagnostic that consumes `importhint.Closest` (`TC_MATCH_001`, deprecated-target hint) — pinned by their existing tests.
- Deterministic output: same module + symbol ⇒ byte-identical message across runs (unit test on sorted candidates).

## High-Impact Decisions

| Decision | Why High Impact | Chosen By | Deadline | Change Cost |
|----------|-----------------|-----------|----------|-------------|
| Suggestions rank over a candidate list supplied by the PRODUCER (loader/link/repl), not only `stdlibindex` | Fixes the user-module gap; removes a second, divergent data path (stdlibindex scan vs in-hand typed exports) | human | design | med |
| Message keeps `— did you mean 'X'?` as the leading hint shape; extra candidates/types appended after it | `internal/quickfix` parses this exact shape with a regex to build an auto-rename fix; changing it silently breaks the LSP/`ailang check --fix` path | human | design | med |
| New "abbreviation" tier (want is a strict prefix of an export, len(want) ≥ 2) ranks above the Levenshtein tier, below normalised-equality | This is the actual bug (`ji` → `jint`, not `ja`); changes ranking semantics for every IMP010 | agent | design | low |
| `importhint.Closest` (TC_MATCH_001, deprecated-target) keeps its current behaviour; the ranked list is a separate entry point in the same package | One suggestion engine (per M-DX-AI-DISCOVERY V17) but no collateral change to constructor diagnostics | agent | design | low |
| Type strings rendered from data already in hand (`types.SafeTypeString` on the link path, AST `String()` on the loader path) — NOT added to stdlibindex | Adding signatures to the regex index would duplicate the type system in a line-scanner | agent | design | low |
| Up to 4 suggestions listed, each with its signature | Bounds message noise for families with many close names (std/json j*) | agent | implementation | low |

### Design Freeze

Before implementation begins, these must be resolved:

- [x] Candidate list comes from the producer (in-hand typed exports), with `stdlibindex.SymbolsOf` retained as fallback for callers without in-hand data.
- [x] The `did you mean 'X'?` prefix shape is a compatibility contract with `internal/quickfix` regexes (`quickfix.go:40`, `imp010_move.go:9`); extra info is appended after it, never inside it.
- [x] `importhint.Closest` behaviour is unchanged in this milestone.

## Solution Design

### Overview

Extend the single existing suggestion engine, `internal/importhint`, in two ways: (1) accept a
typed candidate list from its callers instead of always re-deriving names from the
stdlib-only index, and (2) return a **ranked list** whose top tier is strict-prefix matches,
rendered with each candidate's signature. Both IMP010 producers (and both REPL producers) already
hold the exported surface at the error site, so the loader/link/repl changes are plumbing, and
the user-module gap closes for free. No new error code — this is all the suffix of IMP010.

### Architecture

**Components:**

1. **`internal/importhint` (the engine, one place — M-DX-AI-DISCOVERY V17):**
   - New type `Candidate{Name string; Sig string; Kind string}` (`"func"`/`"type"`/`"ctor"`).
   - New entry point `IMP010Ranked(symbol, modID string, candidates []Candidate) string`.
     Precedence inside stays as today: auto-imported builtin → rename hint → wrong-module
     (`Locator`) → **ranked candidate list** (new). `IMP010(symbol, modID)` remains as the
     fallback that builds untyped candidates from `SymbolsOf` and delegates.
   - Ranking (deterministic; tiers in order, name-ascending within a tier):
     1. normalised equality (case/underscore fold — today's tier 0),
     2. **abbreviation**: `want` is a strict prefix of the export name and `len(want) ≥ 2` (NEW),
     3. export-is-prefix-of-want with shorter side ≥ 3 (today's prefix tier, e.g. `flushStdout` → `flush`),
     4. Levenshtein ≤ 2,
     5. word-overlap.
     Collect candidates tier by tier until the cap (4) is reached.
   - Rendering: `— did you mean '<top>'? (<top>: <sig>; also close: <name>: <sig>, <name>: <sig>)`.
     Signatures omitted when empty (untyped fallback path). A single-suggestion message stays
     `— did you mean 'X'? (exported by '<modID>')` — byte-identical to today whenever the ranked
     list has exactly one untyped entry, minimising test churn.
   - `Closest(want, candidates []string)` keeps its current single-best behaviour — the
     typechecker (`internal/types/typechecker_ctor_scope.go:90,99`) and
     `internal/pipeline/deprecated_target.go:69` are untouched.

2. **Producers (plumbing only):**
   - `internal/loader`: in `getExport`'s error branch, build `[]Candidate` from
     `module.Exports` (render `name: <params> -> <return>` from `ast.FuncDecl.Params` /
     `.ReturnType` — AST types all have `String()`, `internal/ast/ast_type.go:45-171`),
     `module.Types` (`"type"`), `module.Constructors` (`"ctor"`). Sort by name. Pass to
     `newIMP010Loader` → `IMP010Ranked`. Also add `Data["suggestions"]`
     (`[{name, sig, kind}, …]`) to the report for machine consumption (A7/A11).
   - `internal/link`: same from `iface.Exports` (`types.SafeTypeString(item.Type.Type)`,
     `internal/types/safe_string.go:13`), `iface.Constructors` (render from
     `ConstructorScheme.FieldTypes`/`ResultType`), `iface.Types`.
   - `internal/repl`: `registry_scripts.go` supplies the loaded module's exports;
     `registry_reexports.go` gains the shared hint (it currently emits bare IMP010).
   - `cmd/ailang/diagnostics_wiring.go`: unchanged (the injected `SymbolsOf` stays as the
     fallback data source).

3. **`internal/quickfix` (consumer, verify not fix):** `imp010RenameRe`
   (`quickfix.go:40`) matches `did you mean '([^']+)'\?` — a prefix match on the new message —
   so the rename fix now points at `jint` instead of the wrong `ja`. Add regression tests for
   the new message shape against both regexes; do not change the regexes.

### Implementation Plan

**Phase 1: Engine** (~4 hours)
- [ ] `Candidate` type + `IMP010Ranked` with the 5-tier ranked list, cap 4, deterministic ordering
- [ ] `IMP010(symbol, modID)` reimplemented as the untyped fallback delegating to `IMP010Ranked`
- [ ] Unit tests: `ji` → `jint` first; `headOr`-style existing cases unchanged; `zzqqxx` → no hint; single-candidate message byte-compatible with today's
- [ ] Verify `Closest` untouched (`go test ./internal/types/...` on TC_MATCH_001 tests)

**Phase 2: Producers** (~4 hours)
- [ ] Loader builds typed candidates + `Data["suggestions"]`; link does the same from `iface`
- [ ] REPL: `registry_scripts.go` supplies candidates; `registry_reexports.go` gains the shared hint
- [ ] End-to-end: `ailang check` on the `ji` repro shows `jint: int -> Json` first; user-module repro shows a suggestion

**Phase 3: Consumers, docs, buffer** (~4 hours)
- [ ] quickfix regression tests for the multi-candidate message against `imp010RenameRe` / `imp010ExportedByRe`
- [ ] Audit and update tests that pin live IMP010 text (list in Conflict Surface); changelog entry in `changelogs/unreleased/`
- [ ] Full `make test-core` + targeted suites

### Files to Modify/Create

**New files:**
- `internal/importhint/ranked.go` (~120 LOC) — `Candidate`, `IMP010Ranked`, tier ranking, rendering

**Modified files:**
- `internal/importhint/importhint.go` (−15/+20 LOC) — `IMP010` becomes the untyped fallback
- `internal/loader/loader.go` (+25 LOC) — build typed candidates in the `getExport` error branch
- `internal/loader/loader_errors.go` (+15 LOC) — accept candidates, add `Data["suggestions"]`
- `internal/link/module_linker.go` (+20 LOC) — build typed candidates from `iface`
- `internal/link/report.go` (+15 LOC) — accept candidates, add `Data["suggestions"]`
- `internal/repl/registry_scripts.go` (+10 LOC), `internal/repl/registry_reexports.go` (+10 LOC) — supply candidates / gain the hint
- `internal/importhint/ranked_test.go` (~150 LOC), `internal/quickfix/*_test.go` (+30 LOC), plus intentional updates to message-pinning tests

## Examples

### Example 1: The reported case — abbreviation misranked

**Before (live, v1.4.1 binary):**
```
$ ailang check repro.ail
Error: IMP010: symbol 'ji' not exported by 'std/json' — did you mean 'ja'? (exported by 'std/json')
```
(`ja` is the array constructor; the model then tried `jn` — the null constructor — costing a second failed check.)

**After:**
```
Error: IMP010: symbol 'ji' not exported by 'std/json' — did you mean 'jint'? (jint: int -> Json; also close: ja: [Json] -> Json, jb: bool -> Json, jn: () -> Json)
```
One cycle: the int constructor is named first, and the types make `jn`'s null-ness visible
before it is tried.

### Example 2: User modules (today: nothing)

**Before (live):**
```
Error: IMP010: symbol 'widg' not exported by 'mylib'      # exports widget, wobble — no hint
```

**After:**
```
Error: IMP010: symbol 'widg' not exported by 'mylib' — did you mean 'widget'? (widget: int -> int; also close: wobble: int -> int)
```

### Example 3: Quickfix upgrade for free

The rename quickfix (`internal/quickfix/quickfix.go:40`) parses `did you mean 'X'?` and edits
the import list. Today, on the `ji` case it would **auto-apply the wrong rename** (`ji` → `ja`,
type-correct, semantically wrong). After the ranking fix the same regex captures `jint` — the
fix becomes correct without touching quickfix.

## Success Criteria

- [ ] `import std/json (ji)` names `jint` first, with `int -> Json` shown (acceptance test in `internal/importhint/ranked_test.go` + end-to-end check)
- [ ] Non-std module imports get ranked suggestions (acceptance test)
- [ ] Single-candidate messages remain byte-compatible with today's `— did you mean 'X'? (exported by 'Y')` where the candidate list yields one untyped hit (regression test)
- [ ] `imp010RenameRe` still matches the new message and captures the top candidate (quickfix unit test)
- [ ] `TC_MATCH_001` and deprecated-target outputs unchanged (`internal/types`, `internal/pipeline` suites green)
- [ ] Determinism: candidate ordering is sorted, no map-iteration leakage (unit test + `go test -count=2`)
- [ ] All tests passing (`make test-core` + touched packages)
- [ ] Changelog entry added

## Conflict Surface

This change is in loader/link/repl/importhint, not the parser/typechecker packages that mandate
the full section — but three real conflict surfaces exist, so they are enumerated here.

### Consumers of the IMP010 message text

The message is a **parsed protocol**, not prose:

| Consumer | Contract | Status after change |
|----------|----------|---------------------|
| `internal/quickfix/quickfix.go:40` `imp010RenameRe` `did you mean '([^']+)'\?` | Unanchored prefix match | Still matches; captures the new top candidate (intended improvement) |
| `internal/quickfix/imp010_move.go:9` `imp010ExportedByRe` (`'X' is exported by <mod>`) | Unanchored | Unaffected — that hint branch's shape is unchanged |
| LSP code actions (`internal/lsp/code_action.go`) | Goes through quickfix | Inherits the fix |
| `errors.Report.Data` readers | `available_exports`, `module_id`, `symbol` keys | All keys retained; `suggestions` added (additive) |

### Tests that pin live IMP010 message text

Each of these must be audited; only the suggestion-suffix portion can change, and only where a
multi-candidate list now appears:

- `internal/quickfix/quickfix_test.go:49`, `internal/quickfix/imp010_move_test.go` (literal inputs — should keep passing)
- `internal/lsp/code_action_test.go:185` (literal input)
- `internal/runner/reexport_engines_test.go:150-151` (asserts `'Purple' not exported by 'lib/color'` — message head, unaffected)
- `internal/repl/registry_2559_test.go`, `internal/repl/registry_reexport_test.go:214-216` (assert code + symbol; the reexports path **gains** a hint — its "bare message" expectation may need an intentional update)
- `internal/loader/canonical_identity_test.go`, `internal/pipeline/canonical_module_identity_test.go`, `internal/elaborate/qualified_member_test.go`, `cmd/ailang/stdlib_renames_test.go`, `cmd/ailang/check_fix_test.go` (rename-hint path takes precedence over suggestions and is unchanged; audit for incidental pins)

### Shared-engine consumers (deliberately NOT changed)

`importhint.Closest` feeds `TC_MATCH_001` (`internal/types/typechecker_ctor_scope.go:90,99`,
pinned by `internal/types/nominal_head_test.go:114` — `did you mean 'Green'? Color's
constructors are: Blue, Green, Red`) and the deprecated-target hint
(`internal/pipeline/deprecated_target.go:69`, pinned by
`internal/pipeline/warn_deprecated_test.go:250,257`). Adding the abbreviation tier **only** to
the IMP010-ranked entry point keeps these byte-stable. Unifying them is Future Work.

### What deliberately changes

- IMP010 messages that currently show a single Levenshtein-tie winner where the requested name
  is a strict prefix of another export (the `ji` case): the winner changes from `ja` to `jint`.
  This is the intended change; anything else that regresses is a bug.
- The reexports REPL path gains a suggestion suffix where it previously had none.

## Testing Strategy

**Unit tests (`internal/importhint/ranked_test.go`):**
- Tier ordering: abbreviation beats Levenshtein (`ji` → `jint` before `ja`); normalised-equality still first; export-prefix-of-want (`flushStdout` → `flush`) still works
- Cap behaviour: 6 close siblings list at most 4; deterministic name-ascending order within tier
- Untyped fallback path (`IMP010(symbol, modID)` + injected `SymbolsOf`) — existing
  `importhint_test.go` cases must pass unchanged
- No suggestion for genuinely unknown symbols (`zzqqxx`)

**Integration tests:**
- End-to-end `ailang check` on the std/json `ji` repro and the user-module `widg` repro (fixtures like `internal/runner/reexport_engines_test.go`'s tmp-module pattern)
- `errors.Report.Data["suggestions"]` present and sorted

**Regression-surface tests:**
- quickfix regexes against the new message shape
- TC_MATCH_001 / deprecated-target suites unchanged
- Every test listed in Conflict Surface audited and run

**Manual testing:**
- `ailang check` on a file importing `std/json (ji)`; confirm one cycle suffices
- REPL path (`ailang repl`, load a module, import a missing symbol)

## Deferred Decisions

- Exact cap value (3–5) and the wording of the "also close" separator — agent may choose; the first candidate's `did you mean 'X'?` shape is frozen
- Whether constructors render as `ctor: <fieldtypes> -> <type>` or reuse the function sig format — agent may choose
- Whether `Sig` for the loader path includes effect annotations (`ast.FuncType.String()` renders `! {…}`) — agent may choose, but must be deterministic
- Test fixture organization (shared fixtures vs per-package) — agent may choose
- Whether the `Data["suggestions"]` rows also carry a `tier` field — agent may choose

## Non-Goals

- **No new error code.** Everything stays inside IMP010's suffix; the code is not renumbered (no allocation grep needed).
- **No change to module-name suggestions** (`ModuleSuggestion`, `LDR001` "did you mean: std/clock?") — different machinery, already correct.
- **No signatures in stdlibindex** — the regex scan stays name-only; types come from the producer.
- **No change to `Closest`/TC_MATCH_001** — kept byte-stable this milestone (unification is Future Work).
- **No std/json renaming** (`jn` is admittedly confusable, but renames are a stdlib-surface
  decision under the stability promise — see M-V1-STDLIB-SURFACE-POLISH — and out of scope here).

## Timeline

**Week 1** (12 hours):
- Phase 1: engine + unit tests (4h)
- Phase 2: producer wiring, end-to-end (4h)
- Phase 3: quickfix regression, test audit, changelog (2h)
- Buffer / re-runs (2h)

**Total: ~12 hours across 1 week**

## Risks & Mitigations

| Risk | Impact | Mitigation |
|------|--------|-----------|
| Message-shape change breaks quickfix or a pinned test | High | Frozen `did you mean 'X'?` prefix; full audit list in Conflict Surface; quickfix regression tests in Phase 3, not left to CI |
| Suggestion list turns noisy for families with many short names (std/list `l*`), degrading the signal | Medium | Cap 4 + tier ordering + types visible; single-candidate case stays byte-identical; can lower cap without protocol change |
| Loader path renders a signature different from the linker path for the same export (AST vs elaborated types), confusing diff-pinned tests | Medium | Both paths render from their own hand; if formats diverge visibly, defer loader-path signatures to the sig renderer choice (Deferred Decisions) and keep names-only there |
| Map-iteration nondeterminism leaks into the message | High (A1) | Sort candidates at construction (both producers already sort `available`); `-count=2` determinism test |

## Axiom Compliance

**Canonical reference:** [Design Axioms](/docs/references/axioms)

### Axiom Scoring

| Axiom | Score | Justification |
|-------|-------|---------------|
| A1: Determinism | +1 | Fully specified deterministic ranking (tier order + name-ascending ties), no map-iteration leakage; same input ⇒ byte-identical message |
| A2: Replayability | 0 | No trace/execution change |
| A3: Effect Legibility | +1 | Signatures may render effect rows (`! {…}`), surfacing effects at the import-error site where they were invisible |
| A4: Explicit Authority | 0 | No capability changes |
| A5: Bounded Verification | 0 | No verification change |
| A6: Safe Concurrency | 0 | No concurrency change |
| A7: Machines First | +1 | The core of the change: an agent resolves the correct export in ONE error message (name + type + siblings) instead of 2+ probe cycles; structured `Data["suggestions"]` for tooling |
| A8: Minimal Syntax | 0 | No language syntax change |
| A9: Cost Visibility | 0 | No resource accounting change |
| A10: Composability | 0 | Diagnostic suffix only |
| A11: Structured Failure | +1 | Failure stays a coded error (IMP010) with richer structured data and a more actionable fix; the quickfix auto-rename becomes correct instead of wrong |
| A12: System Boundary | 0 | No boundary change |

**Net Score: +5** → **Decision: Move forward**

### Hard Violation Check

- [x] A1 (Determinism): ranking and rendering fully sorted/deterministic; no nondeterministic input
- [x] A3 (Effects): no hidden side effects; effect rows optionally *shown*, never hidden
- [x] A4 (Authority): no ambient access granted
- [x] A7 (Machines First): this is a machine-decidability improvement (type-bearing, machine-parseable suggestions), not human convenience at machine cost

## Related Documents

<!-- Auto-search by the create script surfaced only generic hits ("typed suggestions" —
     unrelated 0.9–1.0 SimHash noise). The relevant lineage was found by grepping design_docs
     for IMP010/importhint and is listed below; this topic is distinct from all of them
     (duplicate gate: no planned or implemented doc covers suggestion ranking or typed hints). -->

**Implemented (lineage — extend, don't fork):**
- [design_docs/implemented/v0_26_1/m-agent-stuck-fixes.md](../implemented/v0_26_1/m-agent-stuck-fixes.md) — created `internal/importhint` (M2: auto-import + wrong-module hint), the package this design extends
- [design_docs/implemented/v0_30_0/m-dx-ai-discovery.md](../implemented/v0_30_0/m-dx-ai-discovery.md) — V17: "ONE suggestion engine exists: `internal/importhint`"; this design extends that stack, adds nothing parallel
- [design_docs/implemented/v0_61_0/m-agent-diagnostics-ergonomics.md](../implemented/v0_61_0/m-agent-diagnostics-ergonomics.md) — M2 added the word-overlap IMP010 tier (`nthChar` → `charAt`); tier list now ends with the abbreviation tier this design adds
- [design_docs/implemented/v0_52_0/m-json-number-roundtrip.md](../implemented/v0_52_0/m-json-number-roundtrip.md) — added `jint` to std/json; the constructor family whose short names triggered this report

## References

- [Design Axioms](/docs/references/axioms) — the 12 non-negotiable principles
- Reported friction: agent session on `sunholo/auth_server` (AILANG v1.5.0-dirty, 7e86a51), two failed `ailang check` cycles on `std/json (ji)` → wrong `ja` suggestion, then `jn`
- Repro: module importing `std/json (ji)`; run `ailang check`

## Verification Log

Every load-bearing claim above was checked against the live binary (v1.4.1 prebuilt — the
repro's behaviour is identical; the importhint code is unchanged in the working tree) and the
code in this tree:

| # | Claim | Evidence |
|---|-------|----------|
| 1 | `import std/json (ji)` → `did you mean 'ja'?` | Live `ailang check` transcript (Examples, Example 1 "Before") |
| 2 | `std/json` exports `jn(): Json` (null), `jint(int)` (`std/json.ail:43,56`), `jb`, `jnum`, `js`, `ja`, `jo` | `std/json.ail:14-71` read |
| 3 | Prefix tier requires shorter side ≥ 3 chars, so a 2-char abbreviation misses it | `internal/importhint/importhint.go:164` |
| 4 | Levenshtein ties resolved by first-in-sorted-order (`ja` < `jb` < … ) | `internal/importhint/importhint.go:175` (strict `<` over `SymbolsOf`'s sorted output, `internal/stdlibindex/index.go:128-142`) |
| 5 | Producers pass only `(symbol, modID)`; typed export data at the error site is discarded | `internal/loader/loader_errors.go:23`, `internal/link/report.go:27`; `internal/iface/iface.go:46-62` (`IfaceItem.Type *types.Scheme`); `internal/ast/ast_decl.go:45-60` (`FuncDecl.Params/ReturnType`) |
| 6 | `available` list is built for `Data` but never used for ranking | `internal/loader/loader.go:520-533`, `internal/link/module_linker.go:117-127` |
| 7 | Non-std modules get no suggestion (stdlibindex indexes only `std/`) | Live repro (`widg` vs `widget`/`wobble` → bare IMP010, Example 2 "Before") + `internal/stdlibindex/index.go` (scan of stdlib root) |
| 8 | `registry_reexports.go` emits IMP010 without any importhint call | `internal/repl/registry_reexports.go:137` |
| 9 | quickfix parses the message with regexes pinning `did you mean 'X'?` and `'X' is exported by` | `internal/quickfix/quickfix.go:40`, `internal/quickfix/imp010_move.go:9` |
| 10 | `Closest` is shared by TC_MATCH_001 and the deprecated-target hint; TC_MATCH_001 output is pinned by tests | `internal/types/typechecker_ctor_scope.go:90,99`, `internal/pipeline/deprecated_target.go:69`, `internal/types/nominal_head_test.go:114` |
| 11 | A type renderer exists for the link path (`SafeTypeString`, renders `TFunc2` as `params -> ret ! effects`) | `internal/types/safe_string.go:13,49-66` |
| 12 | No pre-existing helper renders an `ast.FuncDecl` signature (negative-existence; the loader path needs a small renderer) — grep for `DeclString`/`SignatureString`/`FuncSig` across `internal/` is empty; closest existing pieces are `ast.FuncType.String()` (`internal/ast/ast_type.go:71`) and per-type `String()` methods (`ast_type.go:45-171`) | grep, as stated |
| 13 | No new error code is introduced (IMP010 reused ⇒ no code-allocation check needed) | design itself; `grep -rn "IMP010" internal/ cmd/` shows the code live in loader/link/repl since v0.26.1 |

## Future Work

- Unify `Closest` (TC_MATCH_001 / deprecated-target) with the new ranked list so constructor
  typos also get typed, multi-candidate suggestions — after this milestone proves the message
  shape against quickfix.
- Extend `Data["suggestions"]` consumption to the LSP (hover/completion near a failed import).
- Consider whether the `Data["suggestions"]` tier field enables eval-harness scoring of
  suggestion quality (top-1 hit rate on probe fixtures like `docs/limitation_probes/`).

---

**Document created**: 2026-12-23
**Last updated**: 2026-12-23
