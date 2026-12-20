# M-PRIVILEGE-SAFE-FIX-PREVIEW: checked `--preview`, widening opt-in, and the discovery/application split for `ailang check --fix`

**Status**: Planned
**Target**: v1.1.1
**Priority**: P1 (security-of-authority surface; small, well-fenced change)
**Estimated**: 4 days (classification 0.5d, composition/preview API 1d, CLI wiring 1.5d, diagnostic-code promotion + docs 1d)
**Dependencies**: None. Builds on the quickfix engine shipped in v0.62.0/v0.63.0 (`M-AI-PREFERRED-LANGUAGE` M2 / `M-AI-GO-TO-LANGUAGE` D3) and deliberately changes the default chosen in D3(a) — see [What deliberately changes](#what-deliberately-changes).
**Author**: design-doc-creator role, coordinator task "SEMAPRAX borrow: editor-buffer-suggest discipline for `check --fix`" (2026-12-20); tracker row [design_docs/ai-language-landscape.md:107](../../ai-language-landscape.md)

---

## Problem Statement

`ailang check --fix` (D3=a, shipped v0.63.0) auto-applies mechanical quick-fixes in place. Two of its properties are wrong for an authority-critical language:

1. **It widens effect rows by default, silently.** The effect-stamp fixer (`internal/quickfix/effect_stamp.go`) turns a
   `validate_effects` failure into an edit that inserts or **widens** a function's `! {…}` row (and strips `pure`). Live
   transcript, current binary (V2):

   ```
   $ cat widen.ail
   module test/widen
   import std/io (println)
   export func quiet(msg: string) -> () ! {} { println(msg); }

   $ ailang check --fix widen_fix.ail
   ✓ Applied 1 mechanical fix(es) to widen_fix.ail

   $ grep quiet widen_fix.ail
   export func quiet(msg: string) -> () ! {IO} {      <-- row widened, in place, no opt-in
   ```

   Widening a declared row does not itself grant runtime capability (capabilities come from `--caps`/`--policy`), but it
   (a) silences the effect checker for a **superset** row — later body edits inside the widened row pass with no
   diagnostic — and (b) propagates the wider row to every caller's containment check. Both weaken the audit surface,
   which is the whole point of E1. SEMAPRAX's `editor-buffer suggest` (per the landscape tracker) refuses exactly this
   class — guessed effects, privilege lifts, contract changes — in its suggest path; AILANG auto-applies it.

2. **It writes before it validates, with no dry-run.** `runCheckFix` (`cmd/ailang/check_fix.go`) loops up to 4 passes,
   calling `os.WriteFile` on the real file **inside each pass**, and only discovers at the next pass whether the edit
   helped. There is no mode that answers "what would `--fix` change?" without mutating the source; the per-error edits
   in `check --json` are single-pass, computed against the original file, and never validated as a composed whole
   (V1, V4, V16). An agent or CI cannot inspect a candidate, and a candidate that doesn't converge leaves a
   half-mutated file. Writes are plain `os.WriteFile` — a concurrent reader can observe a truncated file; the
   repo's atomic-write helper exists but is unexported and pkg-private (V9).

**Source.** SEMAPRAX (Wavect, `wavect/semaprax`) borrow, recorded in the tracker
([design_docs/ai-language-landscape.md:107](../../ai-language-landscape.md)): *"SEMAPRAX's `editor-buffer suggest` checks
the whole candidate before emitting byte spans and refuses guessed effects, privilege lifts, or contract changes.
AILANG's `check_fix.go` writes in-place across a 4-pass loop and `effect_stamp.go` can widen declared effects;
separating 'discover missing effect' from 'auto-apply non-privilege-widening fixes with atomic preview' avoids silently
widening authority."*

> **Citation caveat, recorded honestly.** The SEMAPRAX-internal facts (`editor-buffer suggest`, the
> `CANONICAL-COMMENTS-V1.md` artifact, "checks the whole candidate before emitting byte spans") are taken from the task
> brief and the tracker row; the SEMAPRAX repository is not present in this checkout and was not inspected first-party.
> **The design does not rest on them**: every load-bearing claim about AILANG below is first-party verified in this
> checkout and listed in the [Verification Log](#verification-log).

**Impact:** AI agents running `check --fix` in evals and real workflows (the primary audience of D3), plus CI. The
current behavior is a reward-hacking-adjacent shortcut: the cheapest way for an agent to turn an effect failure green
is to let `--fix` stamp the row — precisely the edit class a capability language should make deliberate.

---

## Goals

**Primary Goal:** Make `ailang check --fix` never silently apply an authority-widening edit and never write an
unvalidated candidate: discovery stays always-on and machine-readable, application becomes checked, atomic, and
opt-in per edit class.

**Success Metrics:**
- `ailang check --fix` on the V2 fixture leaves `! {}` unchanged and exits with the effect failure still reported
  (today it widens silently).
- `ailang check --fix --allow-privilege-widening` on the same fixture stamps `! {IO}` (today's behavior, now explicit).
- `ailang check --fix --preview` writes **zero bytes** and returns, for every planned edit: original byte span,
  replacement text, diagnostic code, class, and sha256 of both the original and the candidate.
- `--fix` writes at most once per file (atomic temp+fsync+rename), and only when the composed candidate passes the
  no-new-diagnostics invariant (defined in [Solution Design](#solution-design), frozen in Design Freeze).
- All existing quickfix fixers except the effect stamp keep applying under default `--fix` (PAR017, PAR018,
  PAR_HASH_COMMENT, IMP010, TC_MATCH_002, unambiguous stdlib imports, string `++`).

---

## High-Impact Decisions

| Decision | Why High Impact | Chosen By | Deadline | Change Cost |
|----------|-----------------|-----------|----------|-------------|
| Default `--fix` **excludes** privilege-widening edits; `--allow-privilege-widening` opts in | Reverses the ratified D3(a) default from v0.63.0; changes what agents/CI observe `--fix` doing | human | design | high |
| Classification travels on the edit (`TextEdit.Class`), set at the fixer, not inferred by the CLI | Every consumer (CLI, LSP, future fixers) shares one source of truth; a fixer cannot be silently misclassified downstream | human | design | med |
| `--preview` requires `--fix` (exit 2 otherwise, like `--strict` without `--verify`) | `check` without `--fix` is already a non-mutating report; a standalone `--preview` would be ambiguous about whether widening edits are in the candidate | human | design | low |
| Preview validates the **composed multi-pass candidate** (not per-diagnostic edits) and reports original byte spans | This is the SEMAPRAX discipline being borrowed; single-pass spans are already available via `--json` and are not the value here | human | design | high |
| Candidate acceptance invariant: candidate introduces **no diagnostic code absent from the original run** and **does not increase total diagnostic count** | Defines "checked" precisely; a candidate that only partially fixes is still written, a candidate that regresses is not | human | design | med |
| Write path is atomic (temp + fsync + rename) with a pre-write content-hash drift guard | Concurrent-reader truncation is a measured failure class elsewhere in the repo (M-PKG-PARALLEL-AGENTS V12); hash guard prevents clobbering concurrent edits | agent | compile | low |
| Promote function-level effect failures to structured `ailerrors.Report` code `EFF_CHECK_001` (message bytes otherwise unchanged) | Without it, the preview's `code` field is the generic `"ERROR"` exactly for the most interesting edit class; also gives LSP a real code | human | design | med |

### Design Freeze

Before implementation begins, these must be resolved:

- [x] Widening edits excluded from default `--fix` (the D3(a) default is deliberately reversed — coordinator-issued task, 2026-12-20)
- [x] Flag names frozen: `--preview` and `--allow-privilege-widening` (checked against the existing check flag family; no collisions — V3, V13)
- [x] `--preview` only valid with `--fix`; contradictory combinations exit 2 (precedent: `commands_language.go` `--strict`/`--verify` guard)
- [x] Composition API lives in `internal/quickfix` (pure source math, no pipeline import); pipeline driving and writes stay in `cmd/ailang` (layer boundary preserved — V11)
- [x] Atomic write reuses `internal/pkg`'s existing `writeFileAtomic`, exported — not a new ad-hoc rename site (V9)
- [x] Diagnostic code `EFF_CHECK_001` (grep-verified unallocated — V7)

---

## Solution Design

### Overview

Split the current `--fix` pipeline into three layers with one-way responsibilities:

1. **Discovery** (`internal/quickfix`) — unchanged in spirit: `ComputeEdits` still produces the suggested edit for a
   missing effect annotation, still surfaced in `check --json` and LSP `codeAction`. New: every edit carries a
   `Class` (`mechanical` | `privilege-widening`), and a new pure composition API turns a sequence of per-pass edits
   into a validated candidate plan expressed against the **original** byte space.
2. **Policy/Application** (`cmd/ailang/check_fix.go`) — the only layer allowed to touch disk and drive the pipeline.
   It computes the full multi-pass candidate in memory under a class filter, validates it, and either reports it
   (`--preview`, zero writes) or writes it once, atomically, behind a content-hash drift guard.
3. **Opt-in** — widening edits enter the candidate only with `--allow-privilege-widening`, on both the apply and the
   preview paths. Discovery of widening edits is **never** suppressed: `check --json` and LSP keep showing them
   (now labeled), so an editor or agent can apply one deliberately.

### Architecture

**Components:**

1. **Edit classification** (`internal/quickfix/quickfix.go`, `effect_stamp.go`):
   - `TextEdit` gains `Class EditClass` with `ClassMechanical` as the zero value (all existing fixers stay mechanical
     without code changes; JSON gains an additive `"class"` field).
   - Two constructors: `NewMechanicalEdit(...)` / `NewWideningEdit(...)`. `computeEffectStampEdits` switches to the
     widening constructor for **all three** of its edit shapes (insert row, merge/widen row, strip `pure`).
   - Definition of `privilege-widening` (frozen): any edit whose `NewText` loosens an authority-bearing declaration —
     inserting or widening a `! {…}` effect row, stripping `pure`, and, for any future fixer, weakening a `requires`,
     shrinking an `ensures`, deleting a contract, or raising a `@limit`. New fixers must pick a constructor; a unit
     test pins that every effect-stamp edit carries the widening class.

2. **Candidate composition** (`internal/quickfix/preview.go`, NEW — pure functions, no I/O, no pipeline import, V11):
   - `PlannedEdit`: `Start, End int` (**byte offsets in the original source**), `NewText string`, `Code string`
     (diagnostic code that produced it), `Class EditClass`, `Title string`, `Pass int`, plus human-facing
     `StartLine/StartCol/EndLine/EndCol` resolved against the original.
   - `ComposePasses(originalSrc string, passEdits [][]TextEdit) (candidate string, plan []PlannedEdit)`: resolves each
     pass's 1-based line/col edits to byte offsets against that pass's source, applies in memory, and maps every edit
     forward to original-source byte spans. An edit that lands inside text inserted by an earlier pass cannot have an
     original span; it is expressed deterministically as anchored to the earlier `PlannedEdit` with a relative
     offset (`Anchor {EditIndex, OffsetInNewText}`). Edits are ordered by `(start, end, new_text)` — deterministic.
   - `Hashes(originalSrc, candidate string)` → sha256 hex of each, via `crypto/sha256`.
   - The pass loop itself (how many passes, when to stop) stays in `cmd/ailang` because each pass needs a pipeline run;
     `quickfix` receives only the per-pass edit slices.

3. **CLI application/policy** (`cmd/ailang/check_fix.go`, `commands_language.go`, `check.go`):
   - `runCheckFix` is refactored into `computeCheckFixCandidate(file, cfg, opts) (*FixCandidate, error)` — the same
     ≤4-pass loop, but all in memory: run pipeline → collect edits → filter by class (unless `opts.AllowWidening`) →
     record excluded edits → apply → next pass. Both call sites (single file `check.go:173`, directory loop
     `check.go:656`, V1) go through it — one policy, two callers.
   - **Validation invariant** (frozen in Design Freeze): run the full pipeline on the final candidate; accept iff no
     diagnostic code appears that was absent from the original run AND the total diagnostic count did not increase.
     On violation: `--fix` writes nothing for that file; `--preview` reports `candidate_regressed: true` with the
     code-level diff. Partial-but-non-regressing candidates are still written (fixing 2 of 3 errors is progress, not
     damage).
   - **Apply path** (`--fix`): re-read the file; if its sha256 ≠ the hash of the source the candidate was computed
     from, fail loudly ("file changed during fix; re-run") — no silent overwrite. Otherwise write once via the
     exported `pkg.WriteFileAtomic` (temp + fsync + rename; V9).
   - **Preview path** (`--fix --preview`): compute + validate + print, never write. Output is machine-first JSON
     (schema below). Exit 0 when a candidate was computed and the invariant held (even if unfixable diagnostics
     remain — that is information, not failure); exit 1 on regression or compute failure.
   - `--preview` without `--fix` exits 2 with an explicit message (precedent: `--strict`/`--verify` guard,
     `commands_language.go`, V13).
   - Excluded widening edits are reported in both modes: `--preview` lists them in `excluded[]`; plain `--fix` prints
     one line ("Excluded N privilege-widening edit(s) — re-run with --allow-privilege-widening"). Excluded edits are
     deduplicated deterministically by `(composed start byte, new_text)` since a recurring diagnostic re-proposes
     them each pass.

   Preview JSON (schema `ailang.fixpreview/v1`, one object per file — NDJSON in directory mode, matching `--json`
   conventions):

   ```json
   {
     "schema": "ailang.fixpreview/v1",
     "file": "greet.ail",
     "original_sha256": "…",
     "candidate_sha256": "…",
     "passes": 2,
     "candidate_passed": true,
     "candidate_regressed": false,
     "applied": [
       {
         "code": "PAR_HASH_COMMENT",
         "class": "mechanical",
         "title": "Replace '#' with AILANG comment '--'",
         "start_byte": 74, "end_byte": 75,
         "start_line": 3, "start_col": 1, "end_line": 3, "end_col": 2,
         "new_text": "--",
         "pass": 1
       }
     ],
     "excluded": [
       {
         "code": "EFF_CHECK_001",
         "class": "privilege-widening",
         "reason": "widens the declared effect row; re-run with --allow-privilege-widening",
         "title": "Add '! {IO}' and remove 'pure' on 'greet'",
         "start_byte": 105, "end_byte": 105,
         "start_line": 4, "start_col": 40, "end_line": 4, "end_col": 40,
         "new_text": " ! {IO}"
       }
     ]
   }
   ```

4. **Diagnostic code promotion** (`internal/pipeline/validate_effects.go`): `formatEffectError` returns
   `ailerrors.WrapReport` with `Code: "EFF_CHECK_001"`, `Phase: "typecheck"`, `Message:` byte-identical to today's
   text, `Span: nil` (the LSP's message-based line placement, `FindFuncDeclLine`, is unchanged — V10). Effects:
   `check --json` reports `EFF_CHECK_001` instead of the generic fallback `"ERROR"` (V6); the preview's `code` field
   becomes meaningful; `ReportError.Error()` prefixes the human output with `EFF_CHECK_001: ` (consistent with every
   other structured code; pipeline tests assert with `strings.Contains` and are unaffected — V6). The stamping
   **trigger** in `ComputeEdits` stays the message-shape regex (the presence of the `Suggested fix:` line is the true
   availability gate — the suggester only emits label-union cases) — the code is provenance, not the gate; this is
   stated so the executor does not "simplify" the trigger into a code match that would silently stop stamping on
   non-Report error paths.

### Implementation Plan

**Phase 1: Classification** (~4 hours)
- [ ] Add `EditClass`, `Class` field, and the two constructors to `internal/quickfix/quickfix.go`
- [ ] Mark all `computeEffectStampEdits` outputs as widening; every other fixer stays mechanical (zero-value)
- [ ] Unit test: every effect-stamp edit shape (insert / widen / strip-pure, V2 fixtures) carries the widening class;
      every other fixer's edits carry `mechanical`
- [ ] LSP: pass `class` through `code_action.go` (additive JSON/label; codeAction still surfaces widening suggestions —
      editor-mediated application is the deliberate half of the split)

**Phase 2: Composition API** (~8 hours)
- [ ] `internal/quickfix/preview.go`: `PlannedEdit`, `ComposePasses`, `Hashes` (pure; no pipeline import — V11)
- [ ] Byte-offset resolution reuses the existing `computeLineStarts`/`lineColToOffset` helpers; original-span mapping
      with anchored fallback for inside-insertion edits
- [ ] Unit tests: single-pass identity (span == the `--json` edit), multi-pass mapping (later edit after earlier
      insertion shifts bytes), anchored case, determinism (same input → same plan bytes)

**Phase 3: CLI wiring** (~12 hours)
- [ ] Refactor `runCheckFix` → `computeCheckFixCandidate` (in-memory passes, class filter, excluded capture);
      keep both call sites (`check.go:173`, `check.go:656`) on it
- [ ] Validation invariant (code-set + count) with tests for: fixes-all, partial-non-regressing (written), regressing
      (not written, preview reports)
- [ ] Export `pkg.WriteFileAtomic` from `internal/pkg/atomic_write.go` (wrapper around the existing unexported
      `writeFileAtomic`, V9); apply path uses it; pre-write sha256 drift guard
- [ ] Flags `--preview`, `--allow-privilege-widening` in `commands_language.go` + `--preview`-requires-`--fix` exit-2
      guard + help text (both `check --help` entries, `commands_language.go:502`)
- [ ] Preview JSON printer (schema above); human-mode line for excluded widening edits
- [ ] Update `TestRunCheckFix_Phase2_EffectsAndStringConcat` (`cmd/ailang/check_fix_test.go:133`): default `--fix` now
      applies the `++`→`${…}` rewrite but leaves `pure` and the missing row alone (file still fails); the stamp
      assertions move to an `--allow-privilege-widening` variant

**Phase 4: Diagnostic code + docs** (~8 hours)
- [ ] `formatEffectError` → `Report{Code: "EFF_CHECK_001"}` with byte-identical `Message` (V6, V7); pipeline tests
      re-run green (`strings.Contains` assertions — verified robust to the code prefix)
- [ ] Golden test: preview `code` fields for an effect failure, a `PAR_HASH_COMMENT`, and a string-`++` edit
- [ ] Docs: `docs/docs/reference/language-syntax.md:546` (quick-fix list gains the class + opt-in semantics),
      `docs/docs/reference/cli.md` (new flags), `docs/llms.txt` row 17 (`--fix` description), `changelogs/unreleased/`
- [ ] Full `go test ./internal/quickfix/... ./cmd/ailang/... ./internal/pipeline/...` and `internal/lsp` parity test
      (`code_action_test.go` CLI-parity assertion) green

### Files to Modify/Create

**New files:**
- `internal/quickfix/preview.go` (~200 LOC) — `PlannedEdit`, `ComposePasses`, `Hashes`; pure source math
- `internal/quickfix/preview_test.go` (~250 LOC) — composition, anchoring, determinism tests

**Modified files:**
- `internal/quickfix/quickfix.go` (+40) — `EditClass`, `Class` field, constructors
- `internal/quickfix/effect_stamp.go` (+8) — widening constructor
- `cmd/ailang/check_fix.go` (+160/−40) — in-memory candidate loop, invariant, drift guard, preview printer
- `cmd/ailang/commands_language.go` (+18) — flags, exit-2 guard, help text
- `cmd/ailang/check.go` (+10) — excluded-count line at both call sites
- `cmd/ailang/check_fix_test.go` (+60/−10) — semantics change + opt-in variant
- `internal/pipeline/validate_effects.go` (+12) — `EFF_CHECK_001` Report
- `internal/pkg/atomic_write.go` (+10) — exported `WriteFileAtomic`
- `internal/lsp/code_action.go` (+12) — class passthrough
- `docs/docs/reference/language-syntax.md`, `docs/docs/reference/cli.md`, `docs/llms.txt` (doc edits)

---

## Examples

### Example 1: the authority-widening default flip (live fixture from V2)

**Before (today):**
```
$ ailang check --fix quiet.ail
✓ Applied 1 mechanical fix(es) to quiet.ail        # ! {} silently widened to ! {IO}
```

**After:**
```
$ ailang check --fix quiet.ail
✗ effect checking failed in quiet: Effect checking failed for function 'quiet' … Missing effects: IO
! Excluded 1 privilege-widening edit(s) — re-run with --allow-privilege-widening
$ ailang check --fix --allow-privilege-widening quiet.ail
✓ Applied 1 mechanical fix(es) to quiet.ail        # now the user asked for it
```
Discovery is unchanged: `ailang check --json quiet.ail` and the LSP codeAction still show the `! {IO}` suggestion,
labeled `"class": "privilege-widening"`.

### Example 2: checked preview with a mixed file (V2's Phase-2 fixture)

File has a `#` comment (mechanical), a `pure func greet` calling `println` (widening ×2 edits), and a string `++`
(mechanical):

```
$ ailang check --fix --preview greet.ail
{ "schema": "ailang.fixpreview/v1", "file": "greet.ail",
  "original_sha256": "9f2c…", "candidate_sha256": "41ab…",
  "passes": 1, "candidate_passed": false, "candidate_regressed": false,
  "applied": [
    {"code": "PAR_HASH_COMMENT", "class": "mechanical", "start_byte": 13, "end_byte": 14,
     "start_line": 2, "start_col": 1, "end_line": 2, "end_col": 2, "new_text": "--", "pass": 1},
    {"code": "ERROR", "class": "mechanical", "title": "Rewrite string ++ to \"${…}\"", …}
  ],
  "excluded": [
    {"code": "EFF_CHECK_001", "class": "privilege-widening", "reason": "…",
     "title": "Add '! {IO}' and remove 'pure' on 'greet'", …}
  ] }
```
Nothing was written; `candidate_passed: false` states honestly that the effect failure survives the mechanical
candidate. (After Phase 4, the string-`++` edit's `code` field still carries whatever code that diagnostic reports
today; only the effect failure's code changes, `"ERROR"` → `"EFF_CHECK_001"`.)

### Example 3: regression refusal

A candidate whose application makes the file *worse* (new diagnostic code, or more diagnostics than the original)
is never written: `--fix` reports `candidate regressed; nothing written`, `--preview` sets
`"candidate_regressed": true`. Today the loop would have written the bad intermediate and let the next pass discover
it (V1).

---

## Success Criteria

- [ ] `ailang check --fix` on the V2 fixture does NOT widen `! {}` and still reports the effect failure (mutation
      test: revert → red)
- [ ] `ailang check --fix --allow-privilege-widening` reproduces today's stamp (insert, widen-merge, strip-`pure`)
- [ ] `ailang check --fix --preview` writes zero bytes (asserted by read-before/read-after hash equality in tests)
      and every `applied[]`/`excluded[]` entry carries `start_byte`/`end_byte` in original-file coordinates,
      `new_text`, `code`, `class`
- [ ] Preview JSON includes `original_sha256` and `candidate_sha256`, and the spans hash-verify: applying the
      original-span plan to the original bytes reproduces `candidate_sha256` (round-trip test)
- [ ] Regressing candidate: nothing written, `--preview` reports it, exit 1
- [ ] Pre-write drift guard: mutating the file between compute and write fails loudly
- [ ] All mechanical fixers still apply under default `--fix` (PAR017, PAR018, PAR_HASH_COMMENT, IMP010,
      TC_MATCH_002, stdlib imports, string `++` — existing tests stay green except the deliberate Phase-2 semantics
      change, which gets the opt-in variant)
- [ ] `check --json` effect failures report `EFF_CHECK_001`; message bytes unchanged
- [ ] LSP `codeAction` still surfaces effect stamps (labeled), CLI-parity test green
- [ ] All tests passing (`internal/quickfix`, `cmd/ailang`, `internal/pipeline`, `internal/lsp`)
- [ ] Docs updated (`language-syntax.md`, `cli.md`, `llms.txt`, changelog entry)

---

## Conflict Surface

This design touches `cmd/ailang` (CLI), `internal/quickfix` (tooling), and — in Phase 4 only —
`internal/pipeline/validate_effects.go` (diagnostic wrapping, no semantics change). It does not touch parser,
typechecker core, codegen, or eval. The surfaces that can conflict are **consumers of the shared edit/diagnostic
shapes**, enumerated here so none is discovered mid-sprint.

### Positions touched

| Position | Current occupant | Change | Conflict handling |
|---|---|---|---|
| `quickfix.TextEdit` struct | CLI `--json`, `--fix`; LSP `protocol.TextEdit` conversion (`code_action.go:135`) | Additive `Class` field | Zero value = mechanical; all existing constructors keep working; `--json` shape gains `"class"` (additive) |
| `runCheckFix` (cmd/ailang) | Two call sites: `check.go:173` (single file), `check.go:656` (directory loop) | Replaced by `computeCheckFixCandidate` | Both sites route through it — one policy (audit-before-patching: the `--fix`-in-directory no-op was itself a past bug, m-check-multi-file) |
| Check flag family | `--fix`, `--json`, `--verify`, `--strict`, … (`commands_language.go`) | Two new bools | No name collisions (V3); contradictory combos exit 2 per the `--strict`-without-`--verify` precedent (V13) |
| Effect-failure error value | `fmt.Errorf` (plain) consumed by `check_output.go` fallback, `jsonErrorCode`, quickfix message regexes, LSP `ExtractEffectFailureFunc` | Becomes `*ailerrors.ReportError` | `ReportError.Error()` = `Code + ": " + Message`, so raw strings gain an `EFF_CHECK_001: ` prefix; all known consumers use `AsReport` (gets `Message` clean) or substring search (regexes, `strings.Contains` tests) — verified per-consumer in V6 |
| `check --json` `"code"` for effect failures | `"ERROR"` (generic fallback, V6) | `"EFF_CHECK_001"` | Intentional change; `check_fix_test.go:72` constructs `Code: "ERROR"` literals for edit computation — those keep working (trigger is the message regex) but are updated for realism |

### Programs/fixtures that MUST still work

1. `cmd/ailang/check_fix_test.go` `TestRunCheckFix_EndToEnd` — multi-fix mechanical convergence (comment + import +
   missing stdlib import) must stay green untouched.
2. `internal/quickfix/quickfix_types_effects_test.go` — every effect-stamp case (insert, merge with `@limit`/`@min`
   preservation, generic + contract-bearing headers, strip `pure`) must still compute the same edits (only `Class`
   is added).
3. `internal/lsp/code_action_test.go` CLI-parity assertion (line ~239) — LSP and CLI edits must remain the same
   shapes (class passthrough is additive).
4. `examples/effect_budget_demo.ail` — `@limit`/`@min` annotation preservation in merged rows is the regression
   guard for the merge path (`mergeEffectEntries`: existing entries win).
5. Live V2 fixtures (`missing.ail`, `widen.ail` transcripts) become golden tests for the exclusion + opt-in paths.

### What deliberately changes

1. **Default `--fix` no longer stamps or widens effect rows, and no longer strips `pure`.** This reverses the ratified
   D3(a) default (v0.63.0, `m-ai-go-to-language.md` rows 80/89). Migration: `ailang check --fix --allow-privilege-widening`,
   or apply the (still-surfaced) suggestion from the LSP / `--json`. The D3(a) rationale — "`--fix` is an explicit
   opt-in flag, so A3 is preserved" — is superseded: `--fix` is one blanket opt-in, and agents invoke it routinely,
   so the effect-row edit class gets its own opt-in.
2. `check --json` effect-failure code `"ERROR"` → `"EFF_CHECK_001"` (Phase 4).
3. Human-readable check output for effect failures gains the `EFF_CHECK_001: ` prefix.
4. `--fix` writes at most once per file (was: once per pass) and refuses instead of writing on regression or drift.

Anything not listed here that breaks is a regression, not an intentional change.

---

## Testing Strategy

**Unit tests:**
- Classification: every fixer's edit class (effect-stamp = widening; the seven mechanical fixers = mechanical)
- `ComposePasses`: single-pass identity vs the existing `--json` edit; multi-pass original-span mapping; anchored
  inside-insertion case; determinism (two runs, identical plan serialization)
- Hash round-trip: applying the original-span plan to original bytes reproduces `candidate_sha256`
- Invariant classifier: code-set/count comparison on synthetic diagnostic lists

**Integration tests (`cmd/ailang`):**
- `--fix` exclusion on the V2 `widen.ail` fixture (no write to the row, failure persists, exclusion line printed)
- `--fix --allow-privilege-widening` reproduces the old stamp byte-for-byte
- `--fix --preview` zero-write (file hash unchanged), full JSON shape golden
- Regression refusal: fixture where a candidate would introduce a new diagnostic code → nothing written
- Drift guard: file mutated after compute → loud failure
- Directory mode: per-file preview objects (NDJSON), single policy for both call sites
- `--preview` without `--fix` → exit 2

**Regression-surface tests:** the five fixtures in [Programs/fixtures that MUST still work](#programsfixtures-that-must-still-work),
pinned.

**Manual testing:**
- `ailang check --fix --preview` in an eval-agent-style loop: confirm an agent can decide from preview JSON alone
  whether to opt into widening; confirm `--fix` never widens silently.

---

## Deferred Decisions

- Exact preview JSON field ordering / pretty vs compact — agent may choose (schema fields are frozen; serialization
  style is not)
- Whether directory-mode preview emits NDJSON or a wrapper object — agent may choose, aligned with existing
  multi-file `--json` conventions
- LSP labeling of widening codeActions (title suffix vs `isPreferred`/`data` metadata) — agent may choose; suggestion
  must remain visible
- Whether `--fix` human output counts "excluded" edits when zero (print nothing) — agent may choose
- Future: `--preview` for non-fix diagnostics (e.g., `--verify` preview) — out of scope, see Future Work

## Non-Goals

**Not in this feature:**
- Any change to effect-row algebra, checker semantics, or capability granting (`--caps`/`--policy` untouched) — the
  checker still produces the same suggested rows; only *who applies them* changes
- Contract quick-fixes — none exist today (V5); the class taxonomy covers them so any future contract fixer must
  declare `privilege-widening` for relaxing edits, but building one is out of scope (see
  [m-contract-weakening-guard](../v1_1_0/m-contract-weakening-guard.md) for the diff-based guard)
- Previewing `ailang fmt` or other mutating commands — same discipline, different command; borrow it later
- Batch/interactive "apply edit #3" selection — the preview output makes it possible; selection UI is not built here

---

## Timeline

**Week 1** (2 days):
- Phase 1: Classification (4h)
- Phase 2: Composition API (8h)
- Phase 3 start: candidate loop + invariant (4h)

**Week 2** (2 days):
- Phase 3 finish: flags, preview printer, atomic write, drift guard, tests (8h)
- Phase 4: diagnostic code, docs, changelog (6h)
- Full test pass + fixture pinning (2h)

**Total: ~4 days** (estimates doubled where uncertain: 16h nominal → buffer included above)

## Risks & Mitigations

| Risk | Impact | Mitigation |
|------|--------|-----------|
| Consumers asserting generic `"ERROR"` code for effect failures break (Phase 4) | Medium | `strings.Contains`-style assertions verified robust (V6); `AsReport` consumers get clean `Message`; grep sweep for `Code: "ERROR"` literals in the sprint |
| Multi-pass composition mis-maps spans for exotic edits (edit inside earlier insertion) | Medium | Anchored representation is total (no edit is dropped); hash round-trip test catches any mis-map |
| Agents in eval loops silently lose the auto-stamp and their pass rates drop | Medium | Exclusion is loudly reported on every `--fix` run; eval-harness repair paths do not invoke `--fix` (verified — no `--fix` usage in `internal/eval_harness`, V1b); measure post-merge eval deltas before considering any harness change |
| `--preview` doubles pipeline runs (candidate validated in memory) | Low | Same order as today: the loop already runs the pipeline once per pass; preview replaces the *write+recheck* with an *in-memory* check — no extra passes, and the final `check` run reuses the last pipeline result |
| Scope creep into checker semantics | Low | Phase 4 is wrapping-only (code + phase + identical message); any `validate_effects.go` logic edit is out of bounds for this sprint |

## Axiom Compliance

**Canonical reference:** [Design Axioms](/docs/references/axioms)

| Axiom | Score | Justification |
|-------|-------|---------------|
| A1: Determinism | +1 | Composition is a pure function of (source, pass edits); plan bytes and hashes are reproducible; anchored ordering is total and sorted |
| A2: Replayability | 0 | No trace/execution changes |
| A3: Effect Legibility | +2 | Widening a declared row becomes a deliberate act instead of a side effect of a routine flag; the audit surface (declared rows) stays as precise as the author chose |
| A4: Explicit Authority | +2 | The one edit class that loosens an authority-bearing declaration now requires an explicit, named opt-in; silent authority loosening is structurally impossible via `--fix` |
| A5: Bounded Verification | +1 | Candidate is fully checked before any write; regressing candidates are refused, not applied |
| A6: Safe Concurrency | +1 | Atomic writes + pre-write hash drift guard eliminate the truncated-read window and concurrent-clobber class |
| A7: Machines First | +1 | Preview is machine-first JSON with byte spans, codes, classes, and verifiable hashes — an agent can decide to opt in without touching the file; `EFF_CHECK_001` replaces a contentless `"ERROR"` |
| A8: Minimal Syntax | 0 | No language syntax changes; two CLI flags |
| A9: Cost Visibility | 0 | No resource-cost changes |
| A10: Composability | +1 | Classification is a shared contract: CLI, LSP, and future fixers (contract-relaxing ones included) compose over one taxonomy |
| A11: Structured Failure | +1 | Effect failures become structured `ailerrors.Report` values; regressed/drifted candidates fail loudly with explicit reasons |
| A12: System Boundary | 0 | No boundary changes |

**Net Score: +11** ✅ Proceed to implementation

### Hard Violation Check

- [x] A1 (Determinism): no implicit nondeterminism (sorted, total composition; pure functions)
- [x] A3 (Effects): no hidden side effects — the change *removes* a silent effect-row mutation
- [x] A4 (Authority): no ambient access granted; the only authority-relevant move is to *require* opt-in
- [x] A7 (Machines First): preview is designed for the machine consumer first; human output is a summary line

---

## Verification Log

Every load-bearing claim above, checked in this checkout (2026-12-20, branch `dev` @ `a2a5c48d`, clean tree). Live
transcripts use the installed `ailang` binary v1.0.1 against this checkout's sources (v1.1.0-dev, no Go toolchain in
this environment); where binary and code could differ, the **code cite is authoritative** and the transcript is
illustrative. Both were consistent on every claim tested.

| # | Claim | Verification |
|---|-------|--------------|
| V1 | `runCheckFix` writes to disk **inside** each of ≤4 passes via plain `os.WriteFile`, before any final validation; called from both `check.go:173` (single file) and `check.go:656` (directory loop) | Read `cmd/ailang/check_fix.go` (`runCheckFix`), `cmd/ailang/check.go`; grep `runCheckFix` → exactly two non-test call sites |
| V1b | No eval-harness code invokes `check --fix` or `runCheckFix` | `grep -rn -- '--fix' internal/eval_harness/` → empty |
| V2 | Effect stamping **widens**: `! {}` merged to `! {IO}` in place via `--fix`; strips `pure`; preserves `@limit`/`@min` on merge | Live transcripts (above); read `computeEffectStampEdits`/`mergeEffectEntries` (`internal/quickfix/effect_stamp.go`) |
| V3 | No `--preview` flag exists on `check` | Live: `ailang check --fix --preview` → `flag provided but not defined: -preview`; grep `preview` in `cmd/ailang/check*.go` → no check flag; full `check --help` listing inspected — no `--preview` or `--allow-*` flag in the family |
| V4 | `TextEdit` carries no byte offsets, no diagnostic code, no content hash — only file, 1-based line/col, new_text, title | Read `internal/quickfix/quickfix.go` `TextEdit` struct (fields enumerated in doc body) |
| V5 | No contract-editing quickfix exists today | `grep -rin "contract" internal/quickfix/` → only the test name `generic_and_contracts_preserved` (`quickfix_types_effects_test.go:139`), which asserts contract syntax inside a scanned header survives — not a contract fixer |
| V6 | Effect-check failures surface in `check --json` under generic code `"ERROR"`; mechanism: `formatEffectError` returns plain `fmt.Errorf` → `errorToCheckJSONError` falls back to `jsonErrorCode` → `"ERROR"`; consumers use `strings.Contains`/substring regexes, robust to a code prefix; `ReportError.Error()` = `Code + ": " + Message`; `AsReport` consumers get `Message` clean | Live `--json` transcript (V2 session); read `cmd/ailang/check_output.go:169–276`, `internal/errors/report.go`, `internal/pipeline/validate_effects.go:677`, grep `"Effect checking failed"` in `internal/pipeline/*_test.go` (all `strings.Contains`) |
| V7 | `EFF_CHECK_001` is unallocated in the shared diagnostic-code namespace | `grep -rn "EFF_CHECK_001" . --include=*.go` → empty (nearest existing codes: `PAR_EFF001_DUP` in `internal/parser/parser_effect.go:93` — different namespace and code; `EFF_UNKNOWN_MODE`/`EFF_INVALID_LABEL` message-embedded strings in `internal/types/effects.go` — neither collides) |
| V8 | Precedent for structured pipeline effect diagnostics with stable code constants exists | `internal/pipeline/effect_callback_row_diag.go:29` `CodeCallbackRow = "TC_CALLBACK_ROW_001"`; `check_contract_effects.go:22` `CodeContractEffect = "TC_CONTRACT_002"` |
| V9 | The repo's atomic-write helper exists but is **unexported and pkg-private**: `writeFileAtomic` in `internal/pkg/atomic_write.go:18`, used only by `internal/pkg` (`lockfile.go:116`, `lease.go:309`, `checkpoint_head.go:109`); `cmd/ailang` already imports `internal/pkg` (e.g. `check.go`) so exporting is layer-legal | Read `internal/pkg/atomic_write.go`; grep `writeFileAtomic(` → 3 intra-package call sites only; `grep -rln "internal/pkg" cmd/ailang/*.go` → includes `check.go` |
| V10 | LSP shares `ComputeEdits` (`code_action.go:44`), converts to `protocol.TextEdit` (`:135`), places effect errors via message-based `FindFuncDeclLine` (`diagnostics.go:187`), and asserts CLI parity in `code_action_test.go` (~line 239: CLI `ComputeEdits` must return ≥1 edit for the same diagnostic) | Read `internal/lsp/code_action.go`, `diagnostics.go`, `code_action_test.go` |
| V11 | `internal/quickfix` today imports only `internal/stdlibindex` (plus stdlib) — **no pipeline import**; adding one would cross the composition layer into pipeline-driving, which belongs in `cmd` | Read import blocks of all five non-test files in `internal/quickfix/` |
| V12 | The default-apply behavior is the ratified D3(a) decision, and its test asserts it: `TestRunCheckFix_Phase2_EffectsAndStringConcat` (`check_fix_test.go:133`) requires `! {IO}` stamped and `pure` stripped under plain `runCheckFix` | Read `m-ai-go-to-language.md` rows 80/89; read `check_fix_test.go:133–160` |
| V13 | Contradictory flag combinations exit 2 with an explicit error (the precedent for `--preview`-requires-`--fix`) | Read `commands_language.go:428–432` (`--strict`/`--allow-inconclusive` without `--verify` → exit 2) |
| V14 | `check --json` already returns per-error single-pass edits computed against the original source, unvalidated as a composed candidate (the gap `--preview` fills) | Read `attachQuickFixEdits` (`check_fix.go`), live `--json` transcript (V2 session) |
| V15 | All other fixers are non-widening mechanical rewrites: PAR017 `= {`→`{`, PAR018 `let rec`→`letrec`, PAR_HASH_COMMENT `#`→`--`, IMP010 import rename/remove/move, TC_MATCH_002 missing-arm `_?` stubs, unambiguous stdlib import insertion, string `++`→`"${…}"` | Read the `ComputeEdits` switch and helpers in `internal/quickfix/quickfix.go`, `imp010_move.go`, `string_concat.go` |
| V16 | Docs that must change: `docs/docs/reference/language-syntax.md:546` documents `--fix` applying effect stamps in place; `docs/llms.txt` row 17 describes `check --fix` as "Auto-repair missing `! {Effects}` …"; `docs/docs/reference/cli.md` is the CLI reference | grep `--fix` across `docs/` (hits listed); files read at cited lines |
| V17 | The SEMAPRAX borrow is recorded first-party in the tracker | `design_docs/ai-language-landscape.md:106–109` (row 107 names `editor-buffer suggest`, the 4-pass write loop, and the widening hazard); SEMAPRAX-internal details remain brief-cited (see caveat above) |

Sweep for negative-existence claims (skill rule): "no `--preview` flag" (V3), "no contract fixer" (V5), "no shared
exported atomic-write helper" (V9), "no pipeline import in quickfix" (V11), "`EFF_CHECK_001` unallocated" (V7),
"no `--fix` in eval harness" (V1b) — each carries its own row above.

---

## Related Documents

**Directly related (this feature's lineage and targets):**
- [m-ai-go-to-language](../../implemented/v0_63_0/m-ai-go-to-language.md) — shipped the quickfix engine and ratified
  D3(a) (auto-stamp in `--fix`); this doc deliberately supersedes that default. Distinction from this request: the
  D3 decision is not duplicated — it is amended on exactly one axis (edit-class opt-in).
- [m-contract-weakening-guard](../v1_1_0/m-contract-weakening-guard.md) — the diff-based guard for agent-authored
  contract weakening; complementary lane (detects weakening in *any* change, this doc gates one mutating tool).
  Its taxonomy (`privilege-widening` covers relaxing `requires`/`ensures`) is shared.
- [ai-language-landscape tracker row 107](../../ai-language-landscape.md) — the SEMAPRAX borrow this doc implements.
- [m-check-multi-file](../v1_1_0/m-check-multi-file.md) — fixed `--fix`-in-directory silent no-op; both `--fix` call
  sites must stay on one policy.

**Overlapping-plans gate (duplicate check):** the create-script's SimHash/neural search on "privilege safe fix
preview" returned keyword-noise (e.g. `m-eval-results-folder-structure`, `m-csp-session-types`, similarity driven by
the words "fix"/"check", not the topic). Read directly instead: no planned or implemented doc covers `--fix`
preview, edit classification, or widening opt-in — `language-syntax.md:546` and the v0.63.0 docs are the only prior
art, and they describe the behavior this doc changes. **Not a duplicate; proceeding.**

## References

- [Design Axioms](/docs/references/axioms) — 12-axiom scoring above
- SEMAPRAX (`wavect/semaprax`) — `editor-buffer suggest` / `CANONICAL-COMMENTS-V1.md` discipline (brief-cited; see caveat)
- [M-PKG-PARALLEL-AGENTS V12] — measured truncated-read failure class motivating atomic writes (`internal/pkg/atomic_write.go` doc comment)
- AILANG check/quickfix sources cited throughout the [Verification Log](#verification-log)

## Future Work

- `--preview` for other mutating commands (`ailang fmt`) using the same candidate+hash contract
- Edit selection from preview JSON (`apply edits #N`) for agent workflows
- Contract-relaxing quick-fixes (none exist yet) automatically inherit `privilege-widening` classification
- Surfacing `excluded[]` widening suggestions in `--format=agent` output for eval-loop prompts

---

**Document created**: 2026-12-20
**Last updated**: 2026-12-20
