# M-EXPLICIT-STATE: Make implicit state machines visible

**Status**: Planned — revision 3, **ratified by Mark 2026-12-01** after design-quorum rounds 1 and 2 (see Quorum)
**Target**: v1.1.0 (nothing lands before `1.0.0`; the `1.0.0-rc.3` soak runs to about 2026-12-08)
**Priority**: P2
**Estimated**: 6 days
**Dependencies**: None

## Problem Statement

"Find the implicit state machines in this codebase" is a popular prompt for an AI reviewing a
codebase. An implicit state machine is state spread across flags, strings or mutable variables,
where the real states and the legal transitions are never written down. Adding a state then misses
places silently, and impossible combinations can be constructed.

AILANG already removes the most common source. There is no mutation (`let mut x = 1` is
`PAR_UNEXPECTED_TOKEN`, V3), so state is passed in and returned as a value. And a sum type gets
exhaustive `match` (`TC_MATCH_002`, V1). The question is what is left.

**Measured, 2026-12-01 (a scan of code that already exists, not a benchmark run):**

| Where | What was measured | Result |
|---|---|---|
| Generated code: the `state_machine_vending` benchmark, every banked passing AILANG solution (179, runs 2026-04-21 to 2026-11-05) | A catch-all arm (`_`, `(st, _)`) in a `match` over the state or the event (V6) | **1 of 179.** Models write the full nested `match` the teaching prompt shows (V5) |
| Real code: ailang-parse, ailang-world, ailang-packages, daneel, `examples/`, `std/` (1,731 files, 308 sum types) | Functions shaped `(S, E) -> S` over a sum type `S` (V7) | **0.** The 8 hits were false positives (JSON accessors, an option map) |
| The same corpora | Record types passed in and returned by a step function (`(…, S, …) -> S`) holding two or more `bool` fields or a `string` field named `*mode`/`*status`/`*state` (V8) | **8 records, all in ailang-parse**, each read by hand below (V16) |

Each of the 8, read by hand (V16):

| Record | Fields | Verdict | Evidence |
|---|---|---|---|
| `CsvState` (`csv_parser.ail:80`) | `inQ`, `wasQ`, `pendQ: bool` | **Implicit state machine** | `pendQ` is set `true` only inside the `st.inQ` branch (l.105) and cleared together with `inQ` (l.103): `pendQ ⇒ inQ`, so 1 of the 4 `(inQ, pendQ)` combinations is unreachable |
| `RtfState` (`rtf_parser.ail:26`) | `mode: string`, `sawStar`, `paraEmpty: bool` | **Implicit state machine** (`mode`) | `mode` is a lexer state compared with and assigned only literals: `text`, `afterBackslash`, `ctrl`, `ctrlParam`, `hex1`, `hex2` (l.242–247 and the updates after); a typo compiles (V9). `sawStar`/`paraEmpty` are independent |
| `TexState` (`tex_parser.ail:135`) | `mode: string` | **Implicit state machine** | `mode` takes 9 literals (`none`, `equation`, `verbatim`, `itemize`, `enumerate`, `tabular`, `figure`, `abstract`, `biblio`, l.155–183). Most reach the field through a helper parameter, `texEnterEnvMode(state, "itemize", …)` (l.280–287, 536 → `mode: mode`, l.347), every call passing a literal. Fields are only meaningful in one mode (`figPath`, "mode=figure") |
| `MdParseState` (`markdown_parser.ail:109`) | `listOrdered`, `inCode: bool` | Borderline: **out of scope** | The two flags are never read together; the real state is "which accumulator is open" (`listItems`, `tableRows`, `codeLines` …), which no flag rule sees |
| `PdfpgXref` (`pdf_pages.ail:41`) | `encrypted`, `ok: bool` | Borderline: **out of scope** | `ok` + `note` is a hand-rolled `Result` (l.371), not a mode |
| `PfKeyState` (`pdf_furniture.ail:76`) | `inDigits`, `pendingSpace: bool` | **Not** a hidden state machine | All 4 combinations are reachable (l.100–107: a space sets `pendingSpace` whatever `inDigits` is): a legitimate 2×2 state |
| `HtmlFmt` (`html_parser.ail:473`) | `bold`, `italic`, … | **Not** | Independent formatting flags; every combination is legal |
| `OdtFmt` (`odt_parser.ail`) | `bold`, `italic`, … | **Not** | As `HtmlFmt` |

**So the real gap is not the wildcard arm** (the case first expected). It is state that never became
a sum type: string modes and flags with an implication between them. The type checker cannot see
either, and nothing in the toolchain reports them.

## Goals

**Primary Goal:** a deterministic report that names the implicit state machines in an AILANG
codebase, so the review the meme asks an AI to do by reading becomes a command, and the fix (a sum
type) is easy to take.

**Success Metrics:**
- On fixtures with the shapes above, the report flags `CsvState`, `RtfState.mode` and `TexState.mode`,
  and does not flag `PfKeyState`, `HtmlFmt` or `OdtFmt` (TST-STATEM-01..05, 09).
- Run over the 8 downstream corpora, its findings are banked in this doc with a precision count before
  any `check` diagnostic is considered (TST-STATEM-08).
- A stateful benchmark without a spelled-out transition table is added and its generated solutions
  scored with the report. **No prompt change ships without that measurement.**

## High-Impact Decisions

| Decision | Why High Impact | Chosen By | Deadline | Change Cost |
|----------|-----------------|-----------|----------|-------------|
| D1: The analysis reads the **typed** pipeline output (typed Core + `CoreTI`), in a new package `internal/stateaudit`, surfaced only by an opt-in `ailang inspect --state` | Typed attribution is what makes it correct (V13); opt-in keeps default `inspect` AST-only and fast | human | design | med |
| D2: Whether a string-mode finding is later promoted to a `check` advisory (`TC_STATE_MODE_001`, unallocated, V12) | A diagnostic every program pays for; false positives teach people to ignore it | human | after the Phase 1 downstream run | med |
| D3: Whether the teaching prompt gains a state-record rule | The prompt is versioned and frozen per version; a rule that does not move generated code is pure token cost | human | after the Phase 3 benchmark | low |
| D4: Transition coverage **reuses** `internal/types/exhaust.Check` instead of a second coverage algorithm | One coverage engine; the report can never disagree with `TC_MATCH_002` | agent, constrained here | design | low |
| D5: The `TC_MATCH_002` suggestion stops offering `_ =>` first | The compiler's advice should not point at the escape hatch | agent | compile | low |

### Design Freeze

- [x] D1: typed analysis in `internal/stateaudit`, opt-in `inspect --state`, for v1.1 (ratified 2026-12-01)
- [x] D2 and D3 are decided on the measurements this doc produces, not before (ratified 2026-12-01)

## Solution Design

### Overview

Three phases, each usable alone. None adds syntax, and none changes what any program checks or
computes.

1. **`ailang inspect --state`** (Phase 1): string modes, flags with an implication, and the
   transition coverage of `(S, E) -> S` functions where they exist.
2. **Diagnostics hygiene** (Phase 2): the `TC_MATCH_002` suggestion lists the explicit arms and
   `unreachable(…)`, and `_` last.
3. **Teaching, measured** (Phase 3): a recipe page and a free-form stateful benchmark; a prompt rule
   only if the benchmark shows string or flag state in generated code.

### Architecture

**Input: the typed module, not the AST.** `inspect --state` runs the same module pipeline as
`ailang check` (`pipeline.Run`, `ModeCheck`) and walks `Artifacts.Core` with `Artifacts.CoreTI`. Every
`RecordAccess` and `RecordUpdate` node carries its record's type, so `st.mode` and `{ st | mode: … }`
resolve to the nominal record `RtfState` (`*types.TCon RtfState`, V13). A field read through an
unannotated polymorphic helper (`func helper(x) = x.mode`) resolves to an open row
(`{ mode: α | ρ }`, V13) and is **never attributed** to a record: it is counted as an unresolved
access and shown beside any finding for a same-named field, so the report never guesses.

**What the analysis matches in typed Core** (ANF-lowered, V18). Every pattern below is matched
through the let-bound temporaries the lowering introduces; a shape not listed is *unrecognized*, and
an unrecognized use of a field makes that field (or flag pair) unresolved, so it is not reported:

| Source | Core shape |
|---|---|
| `st.mode == "text"` | `let $t1 = st.mode in let $t2 = DictApp(dict_Eq_String.eq, [$t1, "text"]) in …` |
| `if st.inQ then … else …` | `let $t3 = st.inQ in if $t3 then … else …` |
| `{ st \| mode: "ctrl" }` | `RecordUpdate{Base: st, Updates: {mode: "ctrl"}}` (atomic values) |
| `{ st \| pendQ: true }` under `if st.inQ` | the update inside the `then` branch of `if $t3`, `$t3` bound to `st.inQ` |

**Component 1: state records** (`internal/stateaudit/records.go`). A state record is a record type
`S` declared in the module that is both a parameter type and the result type of at least one
function in the module. Imported records are out of scope in v1.1.

**Component 2: string modes** (`internal/stateaudit/modes.go`). A `string` field of a state record
is a mode when every access resolved to `S` compares it (`==`/`!=`) only against string literals and
every construction or update of `S` assigns it only string literals. There is **no size threshold**:
`TexState.mode` has 9 values. Two value sources besides a literal keep the set closed: a copy of the
same field (`mode: state.mode`), and a parameter `p` of a function in the module when every call of
that function in the module passes a literal for `p` (one level, which `TexState` needs:
`texEnterEnvMode(state, "itemize", …)` → `mode: mode`). Any other non-literal comparison or
assignment makes the field data, and it is not reported. Output: the literal set and the suggested
sum type.

**Component 3: implied flags** (`internal/stateaudit/flags.go`). For `bool` fields `a`, `b` of a
state record `S`, the report claims `b ⇒ a` only when it can prove it is an **inductive invariant of
every write to `S` in the module**. Each construction or update of `S` that sets `a` or `b` is
classified:

| Write | Classification |
|---|---|
| Construction with literal `a`, `b` | preserves iff not (`a=false`, `b=true`) — so `{a: true, b: true}` preserves |
| Update setting `b: true` | preserves iff the same update sets `a: true`, or it is inside the `then` branch of a guard on `base.a` (the same base record) and does not set `a` |
| Update setting `a: false` | preserves iff the same update sets `b: false`, or it is inside a guard establishing `not base.b` |
| Update setting `a: true` or `b: false` only | preserves (cannot create `a=false, b=true`) |
| Copy of the same field from the same base (`b: st.b` in `{ st \| … }`) | preserves |
| **Anything else** — a parameter, a call, another record's field (`b: st2.b`), any computed expression | **unclassified: the pair is not reported** |

If every write preserves the invariant, `(a=false, b=true)` is unreachable for values this module
builds. When `S` is exported, other modules can build it too; the report says "within this module".
`CsvState` passes (`pendQ: true` only under `st.inQ`, l.105; `inQ: false` only with `pendQ: false`,
l.103; construction `false, false`, l.90). `PfKeyState` does not (`pendingSpace: true` is set with
`inDigits: s.inDigits` and no `inDigits` guard, l.105), and neither do independent formatting flags.

**Component 4: transition coverage** (`internal/stateaudit/catchall.go`). For a function
`(S, E) -> S` (or `-> Result[S, _]` / `Option[S]`) over sum types, each `match` on the state, the
event, or the pair that ends in an unguarded catch-all arm is re-checked with that arm removed, by
calling `exhaust.Check(arms, universe, opts)` (V14). Its `Missing` patterns are exactly the
(state, event) pairs the catch-all covers. Nested matches (`match event { … => match state {…} }`,
the shape models write, V5) are handled per inner match. There is no second coverage algorithm, so
the report cannot disagree with `TC_MATCH_002`.

The constructor universe is built inside the pipeline (`moduleMatchUniverse`,
`pipeline_module_compile.go:125`; `elaboratorMatchUniverse`, `pipeline_single.go:275`) and is not in
`Artifacts` today (V15). This doc adds `MatchUniverse types.MatchUniverse` to `pipeline.Artifacts`,
set at those two call sites. A module served from the compile cache may lack it; then `inspect
--state` reruns with `NoCache: true`, and if the universe is still missing, coverage is reported as
`unknown` (fail closed, as `exhaust.Check` itself does with `ErrUnknownType`), never as "all
explicit".

**Output.** `inspect --state --json` adds a `state` array per file (an additive key; every existing
key unchanged, TST-STATEM-06). The agent format prints a `state:` block only for files with findings,
each with its evidence lines and suggested sum type. `ailang inspect` is a `dev` command, not tiered
in the Stability Promise (V11).

### Implementation Plan

**Phase 1: `inspect --state`** (~4 days)
- [x] `pipeline.Artifacts.MatchUniverse` set at both call sites
- [x] `internal/stateaudit`: records, modes, implied flags, coverage (typed Core walk)
- [x] `inspect --state` flag, JSON key, agent block; regression test on default `inspect` output
- [x] Fixtures for all 8 measured shapes (TST-STATEM-01..05, 09..12)
- [x] Run over the 8 downstream corpora; bank findings and precision here (D2 input)

**Phase 2: diagnostics hygiene** (~0.5 day)
- [x] `match_exhaustiveness_diag.go`: keep the `no arm matches:` message unchanged (the quickfix
      parses it, V10); for 2+ missing patterns, list the arms, then `unreachable("…")`, then `_` last

**Phase 3: teaching, measured** (~1.5 days)
- [ ] `docs/docs/recipes/state-machines.md`: sum-type state, a state record whose mode is a sum type,
      `unreachable` for impossible pairs; examples checked by the doc-sample gate
- [ ] One free-form stateful benchmark (e.g. a CSV field tokenizer with quoted fields, no transition
      table in the task) via benchmark-manager; score banked solutions with `inspect --state`
- [ ] D3 decided from that score; a prompt rule goes through prompt-manager only if needed

### Files to Modify/Create

**New files:**
- `internal/stateaudit/records.go` - state-record detection over typed Core, ~120 LOC
- `internal/stateaudit/modes.go` - string modes, ~120 LOC
- `internal/stateaudit/flags.go` - implied flags, ~180 LOC
- `internal/stateaudit/catchall.go` - catch-all coverage via `exhaust.Check`, ~120 LOC
- `internal/stateaudit/stateaudit_test.go` - TST-STATEM-01..05, 09..12, ~300 LOC
- `internal/stateaudit/testdata/` - fixtures for the 8 measured shapes, ~200 LOC of `.ail`
- `docs/docs/recipes/state-machines.md` - the recipe, ~120 lines
- `benchmarks/<stateful_task>.yml` - the free-form stateful task, ~60 lines

**Modified files:**
- `internal/pipeline/pipeline.go` - `Artifacts.MatchUniverse` field, ~3 LOC
- `internal/pipeline/pipeline_module_compile.go`, `internal/pipeline/pipeline_single.go` - set it, ~4 LOC each
- `cmd/ailang/inspect.go` - `--state` flag, JSON key, agent block, ~60 LOC
- `internal/types/match_exhaustiveness_diag.go` - suggestion text only, ~10 LOC
- `ARCHITECTURE.md` - regenerated closure count for the new package (`scripts/gen_architecture_closure.sh`)
- `docs/docs/reference/cli.md` - document `--state`, ~10 lines

## Examples

### Example 1: a string mode (the `RtfState` shape)

**Before** (checks clean, typo included; V9):
```
type RtfState = {mode: string, depth: int}
pure func onBrace(st: RtfState) -> RtfState =
  if st.mode == "text" then { st | mode: "ctrl" } else { st | mode: "txet" }
```

`ailang inspect --state` after Phase 1:
```
state: RtfState (threaded through onBrace)
  mode: string ∈ {"ctrl", "text", "txet"} → consider type Mode = Ctrl | Text | Txet
```
The odd third literal is the finding a reviewer needs.

**After** (checks clean; V9):
```
type Mode = Text | Ctrl
type RtfState = {mode: Mode, depth: int}
pure func onBrace(st: RtfState) -> RtfState =
  match st.mode {
    Text => { st | mode: Ctrl },
    Ctrl => { st | mode: Text }
  }
```

### Example 2: implied flags (the `CsvState` shape)

The report: `pendQ ⇒ inQ: (inQ=false, pendQ=true) is never constructed`. As one sum type, a
forgotten case becomes a compile error (V9):
```
type Quote = Plain | InQuoted | QuoteSeen
type CsvState = {cells: [string], buf: [string], quote: Quote, wasQ: bool}
pure func onOther(st: CsvState, c: string) -> CsvState =
  match st.quote {
    Plain => { st | buf: c :: st.buf },
    InQuoted => { st | buf: c :: st.buf }
  }
-- TC_MATCH_002: non-exhaustive match on Quote — no arm matches: QuoteSeen
```

## Success Criteria

- [x] The 3 implicit state machines flagged; the 3 non-machines not — TST-STATEM-01, TST-STATEM-02, TST-STATEM-03, TST-STATEM-09, TST-STATEM-10, TST-STATEM-13
- [x] Open-ended string fields not reported — TST-STATEM-04
- [x] Coverage names exactly the pairs a catch-all hides, via `exhaust.Check` — TST-STATEM-05
- [x] Default `inspect` output unchanged; `--state` adds only the `state` key — TST-STATEM-06
- [x] `check --fix` still inserts missing arms after the suggestion change — TST-STATEM-07
- [x] Untyped helper accesses are counted, never attributed — TST-STATEM-11
- [x] Implied flags reported only as a proved inductive invariant; any unclassified write suppresses it — TST-STATEM-14, TST-STATEM-15, TST-STATEM-17
- [x] Unrecognized Core shapes make a field unresolved, never closed — TST-STATEM-16
- [x] A missing universe reports coverage `unknown` — TST-STATEM-12
- [x] Downstream run banked here with precision, before D2 — TST-STATEM-08
- [ ] Stateful benchmark added and scored before D3
- [ ] All tests passing; `make check-boundaries`; recipe passes `make check-doc-samples`; CLI docs updated

## Testing Strategy

| ID | Level | Given / When / Then |
|----|-------|---------------------|
| TST-STATEM-01 | unit | Given the `RtfState` shape (`mode` compared with and assigned only `"text"`/`"ctrl"`), when audited, then a string mode is reported with exactly that literal set |
| TST-STATEM-02 | unit | Given the `CsvState` shape (`pendQ: true` only under `st.inQ`, cleared with `inQ`), when audited, then `pendQ ⇒ inQ` is reported |
| TST-STATEM-03 | unit | Given the `HtmlFmt` shape (flags set and read independently), when audited, then nothing is reported |
| TST-STATEM-04 | unit | Given a `status: string` field once compared with a parameter, when audited, then it is not reported (the set is open) |
| TST-STATEM-05 | unit | Given `step(s: State, e: Event) -> State` ending in `(st, _) => st`, when audited, then the reported pairs equal `exhaust.Check`'s `Missing` for the match without that arm |
| TST-STATEM-06 | integration | *(regression surface)* Given `examples/` files, when `inspect --json` runs without `--state`, then its output is byte-identical to the pre-change output |
| TST-STATEM-07 | integration | *(regression surface)* Given a `match` missing 2+ constructors, when `check --fix` runs, then the missing arms are inserted as today |
| TST-STATEM-08 | e2e | Given the 8 downstream corpora (`make downstream-check` checkout), when `inspect --state` runs over each, then it exits 0 on every file and its findings are listed in this doc |
| TST-STATEM-09 | unit | Given the `PfKeyState` shape (`pendingSpace: true` set outside any `inDigits` guard; all 4 combinations constructed), when audited, then no implied flag is reported |
| TST-STATEM-10 | unit | Given the `TexState` shape (9 mode literals, most passed through a helper parameter whose every call site passes a literal), when audited, then all 9 are reported (no size cut-off; one level of parameter following) |
| TST-STATEM-13 | unit | Given a mode field assigned from a helper parameter that one call site fills with a non-literal, when audited, then the field is not reported |
| TST-STATEM-14 | unit | Given the `CsvState` shape plus one update `{ st \| pendQ: flag }` with `flag` a parameter, when audited, then `pendQ ⇒ inQ` is not reported (unclassified write) |
| TST-STATEM-15 | unit | Given a construction `{inQ: true, pendQ: true}` and otherwise the `CsvState` shape, when audited, then `pendQ ⇒ inQ` is still reported (the construction preserves it) |
| TST-STATEM-16 | unit | Given `st.mode` compared through a shape the matcher does not recognize (e.g. passed to a helper that compares it), when audited, then `mode` is reported as unresolved, not as a closed mode |
| TST-STATEM-17 | unit | Given an update `{ st \| inQ: false }` that does not clear `pendQ`, when audited, then `pendQ ⇒ inQ` is not reported |
| TST-STATEM-11 | unit | Given `func helper(x) = x.mode` called with two different records, when audited, then the access is counted as unresolved and attributed to neither |
| TST-STATEM-12 | unit | Given a module whose `MatchUniverse` is absent, when coverage runs, then it reports `unknown`, not "all explicit" |

**Manual:** read the downstream report and mark each finding true or false positive (the D2 input).

## Conflict Surface

The design reads the pipeline and reuses the exhaustiveness engine; it changes one struct and one
suggestion string in core packages.

| Shared machinery | Decision | Why it is safe |
|---|---|---|
| `internal/types/exhaust.Check` | **Reuse** (D4) | Called as `match_exhaustiveness.go:354` calls it, on the same arms minus the catch-all; no change to the engine |
| `pipeline.Artifacts` | **Extend** (additive field) | A new `MatchUniverse` field, set at the two sites that already build it (V15); no existing reader changes |
| Compile cache | **Bypass when needed** | `MatchUniverse` is not a cached artifact; a cache hit without it triggers a `NoCache` rerun, else `unknown` (TST-STATEM-12). The cache key and codec are untouched |
| `TC_MATCH_002` suggestion text | **Override** (wording) | `internal/quickfix` parses the **message** (`matchMissingRe`, `no arm matches:\s*(.+)$`), not the suggestion (V10); the suggestion text appears in no test, doc or baseline outside the diag file (V10) |
| Default `ailang inspect` | **Unchanged** | The typed path runs only under `--state` (TST-STATEM-06) |
| Layering | New core-layer package | `internal/stateaudit` imports `core`, `types`, `types/exhaust` only; `cmd/ailang` imports it. `make check-boundaries` and the regenerated closure count gate it |

**Programs that MUST still work:** every program; no verdict changes. Regression rows TST-STATEM-06
and TST-STATEM-07.

**What deliberately changes:** the `TC_MATCH_002` suggestion wording; a new `--state` flag and `state`
JSON key.

## Deferred Decisions

- Whether the agent block suggests a type name — agent may choose.
- How unresolved accesses are shown beside a finding (count vs. locations) — agent may choose.
- Whether implied-flag detection extends to three or more flags — agent, after the downstream run.

## Non-Goals

- **A `machine` keyword or typestate types** (`Conn[Open]`): large core changes, against the
  minimal-core bias; the measured gap does not need them.
- **A wildcard warning (`TC_MATCH_008`)**: measured at 1 of 179 generated solutions and 0 real
  transition functions. Revisit if the Phase 3 benchmark shows otherwise.
- **"Which accumulator is open" state** (`MdParseState`) and **flag-plus-note results** (`PdfpgXref`):
  real smells, but each needs its own detector; named here so their absence from the report is not
  read as a clean bill.
- **Imported state records** and cross-module analysis: v1.1 reads one module at a time.
- **Refactoring ailang-parse**: the findings go to its maintainers as a report, not a change from this repo.

## Axiom Compliance

| Axiom | Score | Justification |
|-------|-------|---------------|
| A1: Determinism | 0 | Static report; no runtime change |
| A2: Replayability | 0 | No trace change |
| A3: Effect Legibility | 0 | No effect change |
| A4: Explicit Authority | 0 | No capability change |
| A5: Bounded Verification | +1 | Moves state into sum types, where exhaustiveness and contracts can check it |
| A6: Safe Concurrency | 0 | No concurrency change |
| A7: Machines First | +1 | A deterministic report replaces an AI reading every step function |
| A8: Minimal Syntax | +1 | No syntax; tooling and teaching only |
| A9: Cost Visibility | 0 | No cost surface |
| A10: Composability | 0 | Additive flag and key |
| A11: Structured Failure | +1 | Illegal states become compile errors instead of silent strings |
| A12: System Boundary | 0 | No boundary change |

**Net Score: +4** → **Decision: Move forward.** No −1 on A1/A3/A4/A7.

## Risks & Mitigations

| Risk | Impact | Mitigation |
|------|--------|-----------|
| Heuristics flag legitimate flags and people stop reading the report | Med | Opt-in `--state` (D1); precision measured on real code before any `check` diagnostic (D2); `PfKeyState`/`HtmlFmt` pinned as negatives |
| Unannotated helpers hide accesses, so a "closed" mode is not closed | Med | Unresolved accesses are counted and shown with the finding (TST-STATEM-11) |
| `--state` is slower than default `inspect` (it type-checks) | Low | Opt-in; default `inspect` stays AST-only |
| A prompt rule costs tokens without changing generated code | Med | D3 requires a measurement first |

## Verification Log

| # | Claim | How checked | Result |
|---|-------|-------------|--------|
| V1 | A missing (state, event) pair in a tuple `match` is `TC_MATCH_002` listing the pairs | `ailang check` on dev | Confirmed: `non-exhaustive match on (State, Event) — no arm matches: (Failed(_), Err(_)), …` |
| V2 | A catch-all `(st, _) => st` checks clean and hides pairs | `ailang check` | Confirmed: `No errors found` |
| V3 | No mutable bindings | `ailang check` on `let mut x = 1` | Confirmed: `PAR_UNEXPECTED_TOKEN` |
| V4 | A redundant `_` after full coverage warns; a `_` that hides constructors is silent | `ailang check` | Confirmed: `TC_MATCH_003` for the first; no output for the second |
| V5 | The teaching prompt already shows an ADT state machine with no catch-all | `ailang prompt` | Confirmed: "ADT state machine (traffic light)", nested `match` |
| V6 | 1 of 179 passing vending solutions has a catch-all over state/event | Script over `eval_results/**/state_machine_vending_ailang_*.json`; scanner positive-controlled on two known catch-alls | Confirmed; a naive scan read 144/179, all integer `price` lookups (false positives) |
| V7 | No real `(S, E) -> S` over a sum type in the corpora | Script over 1,731 files | Confirmed: 8 hits, all false positives |
| V8 | 8 state records with flag/string-mode fields, all in ailang-parse | Script over the same corpora | Confirmed; each classified in V16 |
| V9 | The string typo compiles; the sum-type version checks; a missing `Quote` case is `TC_MATCH_002` | `ailang check` on the three example files | Confirmed |
| V10 | The quickfix parses the message, not the suggestion; the suggestion text is in no test or doc | `internal/quickfix/quickfix.go:43` (`matchMissingRe`); `git grep "or end with _"` | Confirmed: only `match_exhaustiveness_diag.go:118` |
| V11 | `inspect` is a `dev` command, not in the Stability Promise tables | `docs/docs/reference/cli.md:109`; `stability.md` | Confirmed |
| V12 | `TC_STATE_MODE_001`, `TST-STATEM-` are unallocated | `git grep` | Confirmed: 0 hits each |
| V13 | Typed Core resolves `st.mode` / `{ st \| … }` to the nominal record; an unannotated helper's access is an open row | Throwaway test running `pipeline.Run(ModeCheck)` and walking `Artifacts.Core` with `CoreTI` (deleted after) | Confirmed: `*types.TCon RtfState` for annotated accesses and updates; `*types.TRecordOpen { mode: α9, \| ρ10 }` for the helper |
| V14 | The exhaustiveness engine is callable on its own | `internal/types/exhaust/check.go:37` `func Check(arms []Arm, u Universe, opts Options) (*Result, error)`; `Result.Missing` | Confirmed; used at `match_exhaustiveness.go:354` |
| V15 | The constructor universe is built in the pipeline but not exposed | `internal/pipeline/match_universe.go`; `SetMatchUniverse` at `pipeline_module_compile.go:125`, `pipeline_single.go:275`; `Artifacts` fields (`pipeline.go:128`) | Confirmed: `Artifacts` has `AST`, `Core`, `CoreTI`, `Typed`, `Linked`, no universe |
| V16 | The per-record verdicts in the Problem Statement | Each record's declaration and every read/update of its flag or mode fields, by hand, in ailang-parse; for the two modes, every non-literal `mode:` assignment traced | Confirmed: line references in the table. Correction found while tracing: `RtfState.mode` has 6+ literals (an earlier grep missed camelCase and digits), and `TexState.mode` is set through a helper parameter, which the rule now follows one level |
| V17 | `internal/stateaudit` does not exist | `ls internal/stateaudit` | Confirmed: no such directory |
| V18 | How typed Core represents field comparisons, guards and updates after ANF lowering | Throwaway test printing `Artifacts.Core.Decls` for the `RtfState` and `CsvState` shapes (deleted after) | Confirmed: `let $tmp1 = st.mode in let $tmp2 = DictApp(dict_Eq_String.eq, [$tmp1, text]) in if $tmp2 then {st \| mode: ctrl} else …`; `let $tmp3 = st.inQ in if $tmp3 then … {st \| pendQ: true} …` |
| V19 | `unreachable("…")` (suggested by Phase 2 and the recipe) type-checks in a match arm and does not run when the arm is not taken | `ailang check` and `ailang run --caps IO` on a 3-constructor match with `Done => unreachable("…")` | Confirmed: `No errors found`; prints `idle`. The current `TC_MATCH_002` note already suggests it (`match_exhaustiveness_diag.go:120`) |

## Downstream run (2026-12-01) — the D2 input

**What ran.** `ailang inspect --json` and `ailang inspect --state --json`, one file at a time, on
every `.ail` file of the 8 corpora in `tools/downstream/corpora.yaml`, with a binary built from
`feat/m-explicit-state` at M6. The non-self corpora are the downstream gate's own cached
checkouts (its snapshot cache, `$HOME/.ailang/state/downstream/snapshots`, the last ref
`make downstream-check` fetched for each, 2026-11-30): docparse `f740ff3`, ailang-parse `f9cb107`,
email-parse `e4d49bc`, daneel `7d9c173`, motoko-fork `abe9c11` (`sunholo/main-dst-20261027`),
ailang-packages `92d620f`, world `bfe698d`; ailang-examples is `examples/**` at `origin/dev`
`c59709b`. Each file was checked from the working directory the gate uses (module-suffix root,
else nearest `ailang.toml`, else the file's directory) with `AILANG_PACKAGE_ROOT` set to the
registry cache. Dependencies were not provisioned (`FETCH_DEPS` not run) and packages were
checked file by file, not in package mode, so a file that needs an unprovisioned dependency fails
**both** commands. Dot-directories were skipped.

| Corpus | .ail files | `inspect` exit 0 | `inspect --state` exit 0 | fails only with `--state` | modes | implied flags | hidden pairs | unresolved |
|---|---|---|---|---|---|---|---|---|
| ailang-examples | 591 | 515 | 515 | 0 | 0 | 0 | 0 | 0 |
| ailang-packages | 624 | 581 | 581 | 0 | 0 | 0 | 0 | 0 |
| ailang-parse | 105 | 105 | 105 | 0 | 2 | 1 | 0 | 1 |
| daneel | 95 | 45 | 45 | 0 | 0 | 0 | 0 | 0 |
| docparse | 47 | 25 | 25 | 0 | 0 | 0 | 0 | 0 |
| email-parse | 80 | 22 | 22 | 0 | 0 | 0 | 0 | 0 |
| motoko-fork | 501 | 368 | 368 | 0 | 0 | 0 | 0 | 0 |
| world | 46 | 39 | 39 | 0 | 0 | 0 | 0 | 0 |
| **total** | **2,089** | **1,700** | **1,700** | **0** | **2** | **1** | **0** | **1** |

**TST-STATEM-08.** `--state` exits 0 on every one of the 1,700 files that type-check; it never
fails where plain `inspect` succeeds, never succeeds where it fails, and no run crashed or timed
out (every exit code was 0 or 1). The 389 files that fail both are not `--state` failures. By
error: deliberate negative fixtures (motoko-fork `scripts/dst/fixtures/adr001_boundary/*`,
`examples/archive/broken`, `examples/eq_containers_negative`, `examples/runnable/secrets/*leak*`),
code the downstream default branch has not migrated (docparse `IMP010` on `std/fs`), and imports
of unprovisioned packages (daneel `pkg/sunholo/daneel_ext_abi/*`, ailang-packages examples). So
"exits 0 on every file" holds for every file that type-checks, not for all 2,089.

**Findings, each read by hand against the source:**

| Corpus | File | Kind | Finding | Verdict |
|---|---|---|---|---|
| ailang-parse | `docparse/services/csv_parser.ail` | implied flag | `CsvState`: `pendQ ⇒ inQ` (writes l.89, 102, 103, 105, 114) | **True positive**: the V16 reading. `pendQ: true` only under `st.inQ` (l.105), cleared with `inQ` (l.103) |
| ailang-parse | `docparse/services/rtf_parser.ail` | string mode | `RtfState.mode` ∈ {afterBackslash, ctrl, ctrlParam, hex1, hex2, text} | **True positive**: the lexer state of l.242–247, exactly the 6 literals V16 traced |
| ailang-parse | `docparse/services/tex_parser.ail` | string mode | `TexState.mode` ∈ {abstract, biblio, enumerate, equation, figure, itemize, none, tabular, verbatim} | **True positive**: all 9, most through `texEnterEnvMode`'s parameter (l.280–287, 536) |
| ailang-parse | `docparse/services/html_parser.ail` | *unresolved* (not a finding) | `HtmlFmt.vertAlign` ∈ {"", subscript, superscript}, copied into `InlineRun` (l.524), a use the matcher does not follow | Not counted. The set is closed, but it is a formatting attribute, not a state |

**Precision: 3 of 3 findings are true positives (100%).** Recall against the hand-read V16 set:
all 3 implicit state machines appear; `PfKeyState`, `HtmlFmt` and `OdtFmt` produce no finding
(`HtmlFmt` appears only as the unresolved note above); the borderline `MdParseState` and
`PdfpgXref` produce nothing. No transition function anywhere has a catch-all over its state or
event (0 hidden-pairs entries), which matches V7. Nothing outside ailang-parse is reported.

**For D2 (not decided here).** The sample is small: 3 findings in 1,700 checked files, all in one
repository, so 100% precision bounds little. The run shows the rules do not fire on the other
seven corpora, and that the one near-miss is surfaced as unresolved rather than as a finding.

## Implementation notes (Phase 1–2, 2026-12-01)

Choices made while building M1–M6, each either a Deferred Decision the doc left to the agent or a
place where the code had to be more precise than the prose. None changes a ruling.

| # | Point | What the code does | Why |
|---|---|---|---|
| N1 | `exhaust.Check`'s `Missing` is a witness **sample**, not an enumeration (Maranget §3.1). For arms `(Idle, Start)`, `(Running, Stop)` over a 3×3 space it returns only `(Done, _)`: `Done` is a missing head, so the other columns are never explored | `HiddenPatterns` calls `exhaust.Check` again with each round's witnesses added as arms until the match is exhaustive. Every witness matches only uncovered values, so the union is exactly what the catch-all hides: `(Done, _)`, `(Idle, Reset)`, `(Idle, Stop)`, `(Running, Reset)`, `(Running, Start)`. Still the one engine (D4); TST-STATEM-05 asserts equality with the engine and agreement with `TC_MATCH_002` | Component 4 promises "exactly the (state, event) pairs the catch-all covers"; one call does not deliver that |
| N2 | `ailang inspect` already type-checks every file (`pipeline.Run`, `ModeCheck`); the doc's "default inspect stays AST-only" was not the starting point | `--state` reuses that result; it reruns with `NoCache` only when the root module came from the compile cache (no universe). Default output is unchanged (TST-STATEM-06: 402 example files byte-identical, origin/dev binary vs this branch, JSON and agent) | No second type-check |
| N3 | A record literal passed inline as an argument (`g({mode: "q", …}, n)`) is a structural `TRecord` with no `TypeName` in CoreTI; only the variable that holds it carries the nominal type | A let-bound literal is attributed by the nominal type CoreTI gives its uses, when they all agree; otherwise it stays unattributed (counted, and it suppresses implied flags on the fields it sets) | Typed attribution (V13) without guessing |
| N4 | A mode needs at least one literal **write** and at least two values; an implied flag needs some write setting `b` true and some setting `a` false | Lower bounds only (no upper bound, as the doc requires) | One value is a constant; a flag never set true makes `b ⇒ a` vacuous |
| N5 | Flag writes are abstracted per flag (true / false / unchanged / unknown); a construction with `b: false` or `a: true` preserves whatever the other field is | The table's update rows applied to constructions; still sound (cannot create `a=false, b=true`) | The construction row named only literal–literal pairs |
| N6 | Reads of a bool flag never suppress a pair: the invariant depends only on writes. Reads of a string mode do: a non-literal `==`/`!=` makes it data (TST-STATEM-04), any other use unresolved (TST-STATEM-16) | As specified for modes; for flags, "unrecognised use" means an unclassified write | Soundness argument of Component 3 |
| N7 | `match st.mode { "a" => …, _ => … }` (literal patterns, wildcard) | Read as comparisons with each literal; a variable pattern is not recognised | Same meaning as `==` chains |
| N8 | Output (Deferred Decisions) | The agent block suggests a type name from the field (`type Mode = …`); unattributed accesses are shown as a count beside a finding. Unresolved candidates appear in `--json` (`kind: "unresolved"`) and inside a `state:` block, but never open one | Precision: unresolved is not a finding |
| N9 | `docs/docs/reference/cli.md` is generated from the dispatch table and documents no flags | `--state` is named in the `inspect` summary (regenerated with `make docs-cli`); `guides/debugging.md` gets a row | The page cannot be hand-edited |
| N10 | Component 4 lives in `coverage.go` | Renamed to `catchall.go` | `.gitignore` has `coverage.*`; the first push left the file out and CI failed to compile |

## Quorum

Trigger 1 fires (design-freeze items D1–D3). Round 1 (2026-12-01) was blocked by three reviewers; this
revision answers each:

- **codex:gpt-6.2-astra** (only 2 of 8 classified; reachability unproven): every record is now read by
  hand with line evidence (V16). The count changed from "5 implicit" to 3 implicit, 2 borderline, 3
  not (`PfKeyState` was wrong: all 4 combinations are constructed). The flag rule is now an implication
  rule with a reachability argument, and `PfKeyState` is a pinned negative (TST-STATEM-09).
- **gemini-4-carbon** (AST-only cannot map `st` to its record): the analysis now reads typed Core;
  attribution is by the nominal type in `CoreTI`, verified by a probe (V13); unannotated helpers are
  counted, never attributed (TST-STATEM-11).
- **oc-glm-5-3** (re-implements coverage; Conflict Surface ignores the engine): coverage now reuses
  `exhaust.Check` (V14, D4); the Conflict Surface lists every piece of shared machinery with a
  reuse/extend/override decision, including the universe (V15) and the cache.

Round 2 (2026-12-01) was blocked by three reviewers; revision 3 answers each. The skill's
re-quorum-once limit is reached, so this went to a human for ratification rather than a third round. **Ratified by Mark, 2026-12-01.**

- **codex:gpt-6.2-astra** and **gemini-4-carbon** (the implied-flag rule ignores non-literal writes, and
  `{a: true, b: true}` wrongly fails it): Component 3 is now an inductive-invariant check over every
  write, with a classification table; any non-literal, non-copy write suppresses the finding
  (TST-STATEM-14, 17), and a construction setting both true preserves it (TST-STATEM-15).
- **gemini-4-carbon** (how ANF Core represents comparisons and guards was unverified): verified by a
  Core dump (V18) and written into the design as the table of matched shapes; any other shape makes the
  field unresolved (TST-STATEM-16).
- **oc-glm-5-3** (`unreachable` unverified): verified (V19); the compiler already suggests it today.

## Related Documents

No existing design covers this: the neural search's top matches all scored below 0.40 and are
unrelated (`m-pipeline-standalone-expr`, `m-mission-runtime-contract`).

## References

- [Design Axioms](/docs/references/axioms)
- `internal/types/exhaust/` — the coverage engine reused here
- `internal/types/match_exhaustiveness.go` — how the checker calls it
- `cmd/ailang/inspect.go` — the module X-ray this extends
- `benchmarks/state_machine_vending.yml` — the existing table-driven state machine task

---

**Document created**: 2026-12-01
**Last updated**: 2026-12-01 (revision 3; Phase 1–2 implemented on `feat/m-explicit-state`, downstream run banked)
