# M-EFFECT-CALLBACK-TAIL-OWNERSHIP — effect-row tails of callback parameters and returned lambdas travel in the arrow's latent row

**Status**: Implemented
**Target**: v1.1.0
**Priority**: P1 (High) — two of the eight faces (plus the #2707 sibling) are **unsound acceptances** (`ailang check`
prints "No errors found" for programs whose callbacks perform IO/Env under empty caps; only the
runtime capability gate refuses them), and the sweep ruled those outrank the false rejections.
**Estimated**: ~10 days (Phase 0 ≈ 1, Phase 1 ≈ 3, Phase 2 ≈ 1.5, Phase 3 ≈ 1.5, corpus/docs ≈ 1–2,
contingency ≈ 1–2; honest estimate ~5 days, doubled per the skill's rule)
**Dependencies**: None blocking. Builds on the landed #2525/#2542 contract machinery
(`internal/types/typechecker_contract_handoff.go`, `ContractExtras`), the F-B closing family
(`internal/types/typechecker_lambda_open.go`), and the #2536 fail-closed diagnostic
(`TC_CALLBACK_ROW_001`). Coordinates with (does not duplicate)
[the dead-annotation arrow-tails doc](../v0_60_4/m-effect-dead-annotation-arrow-tails.md) — see
Related Documents and decision D2.

## Axiom Compliance

**Canonical reference:** [Design Axioms](/docs/references/axioms)

| Axiom | Score | Justification |
|-------|-------|---------------|
| A1: Determinism | +1 | Charges become a deterministic function of the unification, not of solver-accident row alignment (today d2's list form is accepted while the tuple form is rejected "by accident of row alignment" — #2551) |
| A2: Replayability | 0 | No impact on traces |
| A3: Effect Legibility | +1 | The core: effects hidden from `ailang check` (#2551, #2557, #2707) become charged and declared; nothing today-visible is hidden |
| A4: Explicit Authority | 0 | No capability changes; the runtime gate keeps its role as backstop, not primary |
| A5: Bounded Verification | +1 | Charges stay local to a declaration + its call sites via the existing polarity walk; no whole-program analysis added |
| A6: Safe Concurrency | 0 | No concurrency changes |
| A7: Machines First | +1 | Removes the `ε_annotN`/`e` riddle from machine-facing rejections; accept-flips produce the existing structured `Missing effects: …` message with a suggested signature |
| A8: Minimal Syntax | +1 | No new syntax; existing `! {e}`/`! {IO}`/annotation-less arrows gain full meaning |
| A9: Cost Visibility | 0 | Charge set unchanged for correctly-annotated programs |
| A10: Composability | +1 | Records/lists/Options/tuples of function values compose through helpers and contracts (the reporter of #2314 had to rewrite closures into data) |
| A11: Structured Failure | +1 | Residual genuinely-irreducible conflicts keep the coded `TC_CALLBACK_ROW_001`; no invariant strings return |
| A12: System Boundary | 0 | No boundary changes |

**Net Score: +6** → **Decision: Move forward**

### Hard Violation Check

- [x] A1 (Determinism): no implicit nondeterminism introduced
- [x] A3 (Effects): no hidden side effects; every rejected effectful fixture stays rejected, and three accepted-but-effectful fixtures become rejected
- [x] A4 (Authority): no ambient access granted
- [x] A7 (Machines First): not optimizing for human convenience over machine analysis

## Problem Statement

The 2026-12-15 issue sweep
([design_docs/planned/issue-sweep/2026-12-15.md](../issue-sweep/2026-12-15.md)) verified eight
open issues as faces of one defect, plus a soundness sibling (#2707): **the effect checker does
not own the effect-row tails of callback parameters and lambdas.** A row tail — the open `… | e`
part of an effect row — is where a callback's polymorphism lives. When a lambda or callback
parameter *escapes* its binder (is stored in a list/record/Option, returned, pattern-extracted,
or passed on), the tail is dropped, erased, or left unresolved at exactly the points where a
charge should transfer to whoever instantiates it. The two failure polarities:

- **Unsound acceptance** — the tail resolves to real effects at an instantiation nobody is
  charged for: #2551, #2557 (and #2707's conjunction). `ailang check` accepts; only
  `ailang run --caps ""` refuses.
- **False rejection** — the tail resolves to nothing but surfaces as an unresolved demand on the
  *enclosing* function: #2314, #2324, #2544, #2545 (`TC_CALLBACK_ROW_001` and
  `Unresolved effect tail: e`/`ε_annotN`).

Two more faces are freshening defects in the same algebra: #2547 (one alias tail shared across
all its uses) and #2552 (builtins registered with an unquantified `e` in the global type
environment).

### Current state — every row re-verified live this session (v1.0.1 binary, commit d12bfa3, on dev)

| Issue | Repro (this session, `/tmp/repro`) | `ailang check` today | Class |
|---|---|---|---|
| #2551 | `d2.ail` (list forward of `! {e}` callback) | ✓ accepted; `run --caps ""` fails on IO | unsound accept |
| #2551 | `d3.ail` (record forward) | ✓ accepted | unsound accept |
| #2557 | `i03.ail` (returned function of unannotated callback param) | ✓ accepted; `run --caps ""` fails on Env | unsound accept |
| #2324 | `arg_evar_P1_ok.ail` | ✗ `TC_CALLBACK_ROW_001: … the called function's effect row ends in an effect variable that no parameter or signature here binds` | false reject |
| #2314 | `r3.ail` (verbatim issue repro) | ✗ `TC_CALLBACK_ROW_001: … functions (in a record, list, tuple or option) whose effect rows cannot be combined into one` | false reject |
| #2544 | `r1_opt_io.ail` (Option-extracted callback) | ✗ `Unresolved effect tail: e` | false reject |
| #2545 | `retlam.ail` (returned literal calls own `! {IO}` param) | ✗ `Unresolved effect tail: ε_annot2` | false reject |
| #2547 | `a7.ail` (alias tail shared module-wide) | ✗ type unification error at the *second* annotated use: `incompatible closed rows: … extra labels [Env IO]` (the filed effect-stage message differs; the shared-tail pollution is the same) | false reject |
| #2552 | code read | `effectPolyRow = "e"` unquantified at `internal/builtins/list_iterative_more.go:24` (used `:135–:136`, `:271–:272`), `RowTail("e")` ×4 in `internal/builtins/ai_step.go:468,480,609,618` | latent unsound-accept contributor |
| #2707 | mutual-group callback-to-`map` | sweep repro'd a pass on v1.0.1 (6ef8f93); my reconstructions of the simple shapes are now caught by the validator (see Verification Log) — the residual passing module is the one in the issue text (unavailable here: `gh` is installed but unauthenticated) | unsound accept (conjunction defect) |

The checker itself already names this design as the exit: `internal/pipeline/effect_callback_row_diag.go`:

> These programs stay rejected — a false rejection — **until arrows carry their parameter tails
> in their latent row, as #2542 did for contract tails.**

### Root cause (mechanism; every link verified in code or transcript this session)

The publication/charge pipeline has three cooperating layers: the type checker publishes per-
application records (`ApplicationEffects`: `CallRow`, `CallbackRows`, masks, `owned`/`implicitOwned`
— `internal/types/typechecker_app_effects.go`), the validator charges them
(`internal/pipeline/validate_effects.go`, `validate_effects_latent.go`), and references are
charged contract extras (`ContractExtras`, #2525/#2542 — `internal/types/typechecker_contract_handoff.go`).
The tail lifecycle breaks at four escape points:

- **E1 — build-site drop without escape charge.** `lambdaOwnTailDropped`
  (`validate_effects_latent.go:73`) drops a lambda's OWN row variable from its body effects —
  correct (the tail is the literal's polymorphism, charged where instantiated) — but the escape
  charge never happens, because the only reference-level charge, `contractExtrasOf`
  (`typechecker_contract_handoff.go:139–165`), gates on `arrow.ConcreteEffectContract` and skips
  `! {e}` and annotation-less arrows entirely. Transcripts: for the app `callIt2(hide)` in d2,
  `Arg[0] effects: []` and `Published App 27 call row: {}` — the instantiation `e := {IO}`
  is published to no one; main is charged nothing.
- **E2 — erasure-without-transfer at publication.** `nestedLatentRow` and the validator drop
  `implicitOwned` tails (`typechecker_latent_data.go:218–240`; `validate_effects.go` mask
  handling), and `latentRow` closes a concrete contract's compat tail. Dropping the *tail* also
  drops *what the tail resolved to* at the instantiating application: in i03 the thunk-result
  arrow's ε resolves to `{IO, Env}` inside main's application and then vanishes with the tail.
- **E3 — publish-time ownership misses.** The ownership scan (`implicitRowsAbove`,
  `typechecker_app_effects.go`) can fail to mark a tail owned by the enclosing binder, so it
  leaks open into the enclosing function's required row. Transcript (retlam): the app `cb(n)`
  publishes `CallRow: {IO, ...ε_annot2}` with `ImplicitOwnedTail` false → rec's required row
  keeps ε_annot2 → `Unresolved effect tail: ε_annot2`. This is the same leak family the
  dead-annotation doc documents as H1–H3 for scheme-borne tails; here the tail is
  lambda/annotation-owned.
- **E4 — fail-closed remainder.** What cannot be resolved is (since #2536, correctly) rejected
  rather than guessed: `TC_CALLBACK_ROW_001` (both shapes, `effect_callback_row_diag.go`) and
  `Unresolved effect tail: …`. All the false-rejection faces are programs whose tails DO
  resolve — to `{}` or to labels at a legal instantiation — but the resolution is never
  computed because the tail died at E1–E3.

And two tail-sharing defects that make one binder's instantiation pollute unrelated uses:

- **E5 — shared tails.** Elaboration reuses an alias's type node, so one use's tail binding is
  every use's (#2547, verified live); several builtins sit in the global environment with an
  unquantified `e` whose name collides with any source `e` (#2552, verified in code) — which is
  also why #2536 could not use the global env for ownership.
- **E6 — SCC pre-binding.** `inferLetRec` (`internal/types/typechecker_functions.go:273`)
  pre-binds every member of a mutual-recursion group to a fresh `TVar` and pins the real
  annotated `TFunc2` only after all bodies are inferred, so a callback `\p. b(p, depth)` closes
  against a pure `map`'s row before `b`'s declared row flows in (#2707's type-level half; the
  validator half is the E1/E2 gap — the issue passes only when both miss).

## Goals

**Primary Goal:** One ownership rule closes all eight issues: *the effect-row tail of an arrow in
a caller-supplied position travels in that arrow's latent row through every reference, and the
application whose unification resolves it is charged the labels it resolves to.*

**Success Metrics:**
1. d2, d3, i03 check-reject with `Missing effects: IO`/`IO, Env` (today: "No errors found");
   `--caps ""` run behavior unchanged.
2. arg_evar_P1_ok, r1_opt_io, retlam check clean (today: rejected); r3 checks clean **jointly
   with** the dead-annotation doc's slice (see D2) or is explained by a named residual.
3. Every existing effect fixture keeps its verdict except the flips enumerated in the Conflict
   Surface §5 (each deliberate flip pinned by a test edit listed there).
4. Corpus sweep (all tracked `.ail`, `examples/`, `std/`, motoko + package checkouts, per the
   v0.56.0 method): zero unplanned flips.
5. `docs/LIMITATIONS.md` row "Static effect checking of forwarded callbacks" moves to Resolved;
   the three probes (`callback_handoff_unchecked.ail`, `callback_result_unchecked.ail`,
   `callback_row_undetermined.ail`) flip expectations.

## High-Impact Decisions

| Decision | Why High Impact | Chosen By | Deadline | Change Cost |
|----------|-----------------|-----------|----------|-------------|
| D1: Supplier-pays extends to tails — the application that instantiates a caller-supplied arrow's tail (its argument unified the carrying parameter) is charged the tail's resolution, extending the #2542 ruling from concrete-contract labels to `! {e}` and annotation-less arrows | Makes previously-accepted programs fail (corpus impact); fixes 3 unsound accepts | human (ratify at design review) | design | med |
| D2: Sequencing with the sibling dead-annotation doc — same invariant, two tail provenances (scheme-borne ε_annot vs lambda-owned `e`/compat tails). Default: **one sprint, shared Phase 0 instrumentation, this doc's phases ordered after its Phase 1** so pure programs never regress through half-landed closing | Decides whether #2314's r3 (which sits in BOTH docs' matrices) is closed once or twice | human (sprint-planner proposes, human approves) | design | med |
| D3: The pinned funclit fixture "a returned literal's foreign row is charged to the enclosing function" (`funclit_effects_test.go:33–36`, wants `Unresolved effect tail: e`) flips to clean under rule T — a foreign row resolves at the enclosing function's own instantiation sites (its callers), not at its declaration | Flips a test the code comment itself defers to the pending #2322 ruling | human | design | low |
| D4: Mechanism = extend the ContractExtras walker + publication (C1–C4 below); NOT validator-side name-keyed tail dropping (forbidden: #616 "do not equate tails by printed spelling"), NOT multi-tail union rows | Chooses the architecture family | agent (this doc), human veto via freeze | design | med |
| D5: #2707's SCC pre-binding (C7) lands in this sprint (pre-bind annotated group members' rows before body inference, the triage doc's default shape) so the conjunction cannot pass with only one half fixed | Soundness completeness vs scope growth | human | design | med |
| D6: Whether `runTwice`-style rejections (a pure func that CALLS its `! {e}` callback without declaring `! {e}`) stay rejected | Today's "propagate the shared row" rule is pinned by a fixture and is the documented idiom; rule T could make them legal | human | design | low |

### Design Freeze

Before implementation begins, these must be resolved:

- [ ] **D1 ratified**: accept-flips (d2/d3/i03 + corpus) are wanted, not just better diagnostics.
- [ ] **D2 ruled**: sprint sequencing vs the dead-annotation doc (default: shared Phase 0, that
  doc's closing first, this doc's charge second).
- [x] **D3 ratified**: the funclit foreign-row fixture flip (and with it the #2322 stance that
  building a closure charges its builder only for rows the builder's own scope owns unresolved).
  **Ruled 2026-12-15 (Mark Edmondson, attended; D-TRIAGE-84 = A on #2322):** the checker
  changes, not the prompt. A pure function may build or return a closure with latent effects;
  they are charged when it is invoked. D3 is the first step; the build-site rule ("#2322
  proper", Deferred Decisions) is ruled the same way and is no longer a deferred *decision*,
  only deferred *work*.
- **#2404 ruled 2026-12-15 (not designed in this doc):** a generalised let-bound lambda stays
  effect-polymorphic (`∀a ε. a -{ε}-> a`), instantiated per use. It lives in the same Let/LetRec
  closure path (`closeDeclaredEffectRowForBinding`); sprint-planner decides whether it joins this
  sprint or gets its own design section first.
- [ ] **D5 ruled**: #2707 in this sprint (default yes) — its fixtures require the issue text
  (fetch via `gh` at sprint time; unavailable in the design session).
- [ ] **D6 ruled**: keep today's "propagate the shared row" rejection for functions that *call*
  their `! {e}` parameter while undeclared (default: keep; only *escape* positions change).

## Solution Design

### Overview

**Rule T (tails travel):** every effect-row tail occurring in an arrow in a caller-supplied
position (by the existing `callerSuppliedArrows` polarity walk) must

1. **survive publication** in the latent rows of every reference to the carrying value,
2. be **charged as labels** to the application whose unification resolves it (D1), and
3. **close to `{}`** at the end of the enclosing declaration's solve if nothing resolved it —
   the F-B doctrine ("a tail that nothing constrains must not outlive its declaration"),
   extended from lambda-opened tails to lambda/annotation-owned tails. This is what turns the
   false rejections green: a pure program's tails all resolve to `{}` or close, so nothing
   unresolved ever reaches the enclosing function's required row.

`TC_CALLBACK_ROW_001` and `Unresolved effect tail` then fire only for genuinely irreducible
cases (two *explicitly declared* distinct tails in one argument — the `fwdE` class the sibling
doc pins as intended fail-loud).

### Architecture

**Components:**

1. **C1 — reference charge (types).** Extend `contractExtrasOf` (typechecker_contract_handoff.go)
   beyond `ConcreteEffectContract`: for every arrow the `callerSuppliedArrows` walk visits,
   contribute (a) labels beyond a written contract (today's rule) and (b) the resolution of the
   arrow's still-open tail under the declaration's substitution, recomputed by
   `fixContractExtras` as today. This is the "#2542 did it for contract tails; parameter tails
   need the same mechanism" lift, verbatim from the code comment.
2. **C2 — publication keeps tails (types).** `publishApplicationWithCallee` /
   `substituteApplicationRows` / `nestedLatentRow` must not drop a tail that a later reference
   can still spend; erasure of an owned tail is legal only after its resolution has been
   charged at the instantiating application (or the tail closed under C3). `latentRow`'s
   concrete-contract compat-tail closing stays.
3. **C3 — close-at-declaration (types).** At the two generalization sites
   (`closeOpenedTailsForGeneralization`, verified call sites `typechecker_functions.go:225`/`:397`), close a
   lambda-owned or annotation-owned tail that the declaration's own solve left unresolved and
   that no enclosing scope owns — the same eligibility shape as the dead-annotation doc's
   E1–E4, keyed on this doc's tail provenances. Shared helper, one mechanism.
4. **C4 — escape charge (validator).** `lambdaOwnTailDropped` stays as-is at the build site;
   the validator's reference handling (`extras` on Var/VarGlobal) now receives C1's
   tail-resolution rows, so a lambda that escapes (stored, returned, forwarded — d2/d3, #2557,
   #2545) is charged where its polymorphism is instantiated. The `implicitOwned`/`ImplicitCallbacks`
   erasure in the validator is replaced by the C2-fed resolved rows.
5. **C5 — per-use alias tails (#2547).** Elaboration instantiates (freshens) an alias's
   effect-row tails per use (`internal/elaborate`), so one use's binding cannot pollute
   another. The issue names this fix; the a7 repro pins the pollution.
6. **C6 — builtin quantification (#2552).** Quantify `effectPolyRow`/`RowTail("e")` in the five
   builtins (`_list_flatMap`, `_list_sortBy`, `_terminal_withTerminal`, `_ai_step_with_stream`,
   `_ai_step_with_stream_recorded`) or freshen at retrieval; audit every whole-environment
   free-variable set for other shared names.
7. **C7 — SCC pre-binding (#2707).** In `inferLetRec`, pin an annotated group member's declared
   row into the pre-bound TVar before bodies are inferred (the triage doc's default of three
   defensible shapes), or re-zonk the group's application records after the SCC solve; Phase 0
   picks between them with transcripts.

### Implementation Plan

**Phase 0 — instrumented spike (~1 day)**
- [ ] Extend the sibling doc's planned `DEBUG_APP_EFFECTS=1` dump (or reuse `DEBUG_EFFECTS`) to
      print, per repro application: published `CallbackRows`/`CallRow`, `owned`, `implicitOwned`,
      the tail substitutions, and the reference-extras decision.
- [ ] Write the **expected-charge table** for all 8 repros + the a7/i03 variants: who must pay
      what, at which application. This table is the Phase 1 acceptance spec.
- [ ] Classify each repro against E1–E6; for #2707, fetch the issue text (`gh issue view 2707`)
      and replay its module before touching `inferLetRec`.
- [ ] Exit criterion: every repro row maps to exactly one leak path. A row that fits none
      stops the sprint — no improvising a fifth mechanism (same rule as the sibling doc).

**Phase 1 — rule T: charge + closing (~3 days)**
- [ ] C1 (walker extension) + C4 (validator reference charge), with d2/d3/i03 flipping to
      `Missing effects: …` and `TestConcreteContractHandOff*`, `TestFuncLitOpenAnnotationBoundsLabels`,
      `TestLatentNested_*` byte-identical.
- [ ] C2 + C3 (publication + close-at-declaration), with arg_evar_P1_ok/r1_opt_io/retlam
      flipping to clean and the sibling doc's pure matrix (r3/ten/eleven/two/three, reproduced
      in its Appendix A) staying clean **after** its own C1/C2 have landed (D2 ordering).
- [ ] The D3 fixture flip (funclit foreign-row case) with an intent comment; the D6 fixture
      (`runTwice`) unchanged.
- [ ] Mutation checks: revert C1 → d2 accepted again; revert C3 → retlam rejected again.

**Phase 2 — freshening (#2547, #2552) (~1.5 days)**
- [ ] C5 per-use alias tail instantiation; a7's second use checks clean; a dedicated fixture:
      two `W`-typed bindings, one effectful supplier, one pure.
- [ ] C6 builtin quantification; assert the global env's free row-var set no longer contains
      `e` (the #2536 ownership workaround can then be revisited — out of scope here, note only).

**Phase 3 — #2707 SCC pre-binding (~1.5 days, D5)**
- [ ] C7 per Phase 0's chosen shape; the issue's module as the reject fixture, plus the
      non-mutual differential (must already reject); `make test-core` and the #1958/#616/#1091
      regression families green.

**Phase 4 — corpus, docs (~1–2 days)**
- [ ] Base-vs-fixed sweep (all tracked `.ail`, `examples/`, `std/`, motoko + package
      checkouts, `AILANG_NO_CACHE=1`, fresh copies; per-file status + first diagnostic diff).
- [ ] `docs/LIMITATIONS.md`: move "Static effect checking of forwarded callbacks" to Resolved;
      rewrite the three probes' expectations (`callback_handoff_unchecked` and
      `callback_result_unchecked` → reject; `callback_row_undetermined` → clean unless it is
      the residual `fwdE` class).
- [ ] Changelog fragment; `examples/runnable/` accept-arm example (a record of closures
      through a helper — the #2314 reporter's `withBand` shape).

### Files to Modify/Create

**Modified files:**
- `internal/types/typechecker_contract_handoff.go` — C1 walker extension (~40 LOC)
- `internal/types/typechecker_app_effects.go` — C2 publication (~30–60 LOC)
- `internal/types/typechecker_functions.go` / `typechecker_lambda_open.go` — C3 closing (~30 LOC, shared helper with the sibling doc)
- `internal/pipeline/validate_effects.go` + `validate_effects_latent.go` — C4 reference charge (~40 LOC)
- `internal/elaborate/` (alias type instantiation) — C5 (~20–40 LOC, exact site a Phase 2 finding)
- `internal/builtins/list_iterative_more.go`, `ai_step.go`, `terminal` registration — C6 (~10 LOC)
- `internal/types/typechecker_functions.go` (`inferLetRec`) — C7 (~20–40 LOC)
- `internal/pipeline/funclit_effects_test.go` — the D3 flip + new fixtures (~60 LOC)
- `docs/LIMITATIONS.md` + `docs/limitation_probes/*.ail` — expectation flips

**New files:**
- `internal/pipeline/effect_callback_tail_ownership_test.go` — the 8-issue repro matrix as
  table-driven cases (~250 LOC)

## Issue Disposition (all eight, per the task)

| Issue | Closed by | Notes |
|---|---|---|
| #2551 (list/record forward of `! {e}` callback) | C1+C4 (escape charge) | d2/d3 flip accept→reject; first deliverable of Phase 1 |
| #2557 (returned function of unannotated callback) | C1+C2 (result-position arrow keeps its tail's resolution; thunk-result ε charged to main) | i03 flips; the #2542 concrete-contract sibling (`apply` with `! {IO}`) is already fixed — this is the implicit-row half |
| #2324 (`! {e}` literal → let-bound applier) | C3+C2 (the literal's own tail resolves `{}` at the app or closes) | TC_CALLBACK_ROW_001 stops firing for this shape; stays for the irreducible class |
| #2544 (Option/tuple-extracted `! {e` callback, `! {IO}` caller) | C2+C3 (pattern-bound binder's ownership is published, then resolved/closed) | The "closing it naively breaks TestFuncLitEffects_Validation" trap is why C2 precedes any closing — the test's d11 family must stay accepted (verified fixture) |
| #2545 (returned literal calling own `! {IO}` param) | C2/C3 + D3 (the ε_annot2 compat tail is owned by rec's binder and resolves at rec's call) | Debug transcript pins today's leak at publish-time ownership (E3) |
| #2547 (alias tail shared module-wide) | C5 | False rejections only; per-use instantiation |
| #2552 (builtins' unquantified `e`) | C6 | Also unblocks revisiting the #2536 global-env ownership workaround (noted, not done) |
| #2314 (record of closures, `r3`) | **Shared with the dead-annotation doc (D2)** — its scheme-borne ε_annot closing + this doc's C2/C3 | r3 sits in that doc's verified matrix; this doc's rule T is the same invariant for lambda-owned tails; one of the two sprints closes it, sequencing decided at freeze |
| #2707 (effectful callback to pure `map` in mutual group) | C7 (type half) + C1/C4 (validator half); **in scope only if D5 ratifies** | Conjunction defect: passes only when both halves miss; triage doc [effect-checker-mutual-recursion-callback-leak](../ailang-core-triage/effect-checker-mutual-recursion-callback-leak.md) owns the mechanism analysis; fixtures need the issue text (gh at sprint time) |

## Conflict Surface

This change touches `internal/types`, `internal/pipeline`, `internal/elaborate`, and
`internal/builtins` — the Conflict Surface section is required.

1. **Positions extended:** the effect-row lifecycle (publication, ownership, charge, closing) of
   tails on arrows in caller-supplied positions: function-parameter annotations
   (`g: int -> int ! {e}`, annotation-less arrows), return-type annotations, alias fields,
   builtin schemes, and pattern/let binders that receive them.
2. **Other constructs already living in those positions:**
   - Concrete contracts `! {IO}` (#2295/#2525): their labels-beyond-contract charge and
     compat-tail closing (`latentRow`) are unchanged; C1 only *adds* the implicit/row-variable
     cases.
   - F-B lambda-opened tails (#1958): existing lifecycle kept; C3 is a sibling pass with
     disjoint provenance sets (the sibling doc's E4 excludes them there, this doc includes them
     here — Phase 0 must print both sets and prove no double-close).
   - Row-polymorphic declarations (`mapE[a,b,e]`, `foldlE`): explicit `! {e}` on the declaration
     is the *already-working* idiom; rule T must not double-charge it (the declaration's own
     tail is spent at its call, exactly as today).
   - `pure`-declared functions and ghost effects: no change.
3. **Disambiguation:** by type flags (`ImplicitEffectContract`, `ConcreteEffectContract`),
   bindedness after the declaration solve, and the polarity walk — no source-syntax
   discrimination anywhere.
4. **Programs that MUST still work (fixtures, all verified to exist this session):**
   - `TestFuncLitEffects_Validation` (`internal/pipeline/funclit_effects_test.go:13`) — all
     cases except the one D3 flips; in particular "a pure func calling an `! {e}` callback is
     still rejected" (the D6 fixture) and the `! {}`-literal-in-data cases.
   - `TestFuncLitOpenAnnotationBoundsLabels` (`internal/pipeline/contract_handoff_test.go:157`)
     — the d11 family stays accepted.
   - `TestConcreteContractHandOff`, `TestConcreteContractHandOffIssue2295`,
     `TestImportedConcreteContractHandOff` (`internal/pipeline/contract_handoff_test.go:15,130,185`).
   - `TestLatentNested_LeaksRejected`/`_Controls`/`_IntendedFlips`
     (`internal/pipeline/effect_latent_nested_test.go:93,142,171`) — supplier-pays stays
     (six/seven `Missing effects: IO`).
   - `TestCallbackRowSuggestedFixesCheck` (`internal/pipeline/effect_callback_row_test.go:197`)
     — every fix the diagnostics suggest must keep checking.
   - The `! {}`-annotation workaround (`four.ail`, verified clean this session) stays clean.
   - `examples/runnable/recursion_mutual.ail` (pure mutual recursion) stays clean.
   - `std/list.map` stays pure-with-pure-callback (live type error verified: "argument 1 of
     `map` performs {IO} … use `mapE`"); `mapE`/`foldlE` stay the effectful idioms.
5. **What deliberately changes:**
   - d2, d3, i03 (+ the #2707 module): accepted → rejected `Missing effects: …`.
   - arg_evar_P1_ok, r1_opt_io, retlam (+ the D3 funclit foreign-row case): rejected → clean.
   - a7's second annotated use: type error → clean.
   - `TC_CALLBACK_ROW_001` narrows to the irreducible multi-tail class (fwdE), where its
     wording already tells users the fix.
   - `docs/LIMITATIONS.md` "Static effect checking of forwarded callbacks" row is retired.

## Examples

### Example 1: #2551 before/after

```ailang
module d2
func noisy(y: int) -> int ! {IO} { println("leak"); y }
func applyL(fs: [(int) -> int], x: int) -> int = match fs { [] => x, f :: rest => f(x) }
func callIt2(f: ((int) -> int ! {IO}, int) -> int) -> int = f(noisy, 1)
export func main() -> int {
  let hide = func(g: (int) -> int ! {e}, x: int) -> int { applyL([g], x) };
  callIt2(hide)
}
```
**Before:** `✓ No errors found!`; `run --caps ""` performs the IO and is refused only by the
capability gate. **After:** `Effect checking failed for function 'main' … Missing effects: IO …
Suggested fix: func main(...) -> T ! {IO}` — the app `callIt2(hide)` instantiates hide's `e`
and main is charged (D1), or `callIt2` is charged where it re-supplies `noisy`; the Phase 0
expected-charge table picks the site consistently for the whole corpus.

### Example 2: #2545 before/after

```ailang
func rec(k: int) -> (int, int -> () ! {IO}) -> int ! {IO} ! {IO} = \n cb. { cb(n); n + k }
export func main() -> int ! {IO} = rec(1)(2, \x. println(show(x)))
```
**Before:** `Unresolved effect tail: ε_annot2` on `rec` (a compat tail the publish-time
ownership scan missed). **After:** clean — rec's own `! {IO}` covers the literal's body; the
compat tail resolves at `rec(1)` in main, which declares `! {IO}`.

### Example 3: what stays rejected

`func runTwice(f: () -> int ! {e}) -> int = f() + f()` with a pure caller stays rejected with
`Unresolved effect tail: e; propagate the shared row in the function signature` (D6 default:
calling an `! {e}` parameter while undeclared keeps demanding the row). The runtime-reject
fixtures six/seven (stored `! {IO}` callback at a pure callee) keep `Missing effects: IO`.

## Success Criteria

- [ ] d2, d3, i03 reject with `Missing effects:`; `run --caps ""` unchanged (capability gate still holds)
- [ ] arg_evar_P1_ok, r1_opt_io, retlam check clean; the D3 funclit case clean with intent comment
- [ ] r3/ten/eleven/two/three clean (jointly with the sibling doc's slice per D2)
- [ ] All Conflict-Surface §4 fixtures byte-identical verdicts; `make test-core`, `make
      verify-examples`, `tools/verify-stdlib.sh`, `make check-boundaries` green
- [ ] #2707's module rejects (if D5 ratified)
- [ ] Corpus sweep: zero unplanned flips; measured flips in the sprint report
- [ ] `docs/LIMITATIONS.md` + three probes updated; changelog fragment; runnable example added

## Testing Strategy

**Unit tests:** C1 eligibility per arrow kind (concrete contract / `! {e}` / annotation-less /
alias field / builtin); C3 closing eligibility (owned-above, linked, lambda-opened); C5
two-binding alias fixture; C6 global-env free-var-set assertion.

**Integration tests:** the 8-issue repro matrix as `checkModules` table tests (pattern:
`internal/pipeline/effect_latent_nested_test.go`'s `runNestedCases`); engine parity on the
reject arms (evaluator + `--bytecode`, `TestLatentNested_RunRejectsBeforeExecution` pattern);
`--caps ""` run-behavior spot checks for the accept→reject flips.

**Manual testing:** none beyond the corpus sweep; Phase 0/1 `DEBUG_EFFECTS`/`DEBUG_APP_EFFECTS`
transcripts attached to the sprint report.

## Deferred Decisions

- Exact charge site for forwarded callbacks (the instantiating app vs the re-supplying
  intermediate) where both are in the caller's scope — agent may choose, but the choice must be
  uniform across the corpus and recorded in the expected-charge table.
- C7's shape (pre-bind declared rows vs post-SCC re-zonk) — agent may choose with Phase 0
  transcripts.
- Whether to revisit the #2536 global-env ownership workaround after C6 — out of scope; note only.
- The `DEBUG_APP_EFFECTS` dump format — agent may choose (precedent: `DEBUG_EFFECTS`).

## Non-Goals

- **Multi-tail union rows (#616 proper)** — rejected by the sibling doc's analysis; unchanged.
- **Changing the supplier-pays charge at pure callees** — six/seven prove it sound; untouched.
- **The `map`/`mapE` split** — frozen by the v0.56.0 doc's intended flips.
- **Charging a merely-built closure's foreign row to its builder beyond today's rule (#2322
  proper)** — the D3 flip touches only the resolution site, not the build-site rule. The
  *decision* is made (D-TRIAGE-84 = A, 2026-12-15: building never charges); the build-site work
  is deferred to a follow-up.
- **L1-closed annotations globally** — human-gated Phase 3 of the parent doc; only the
  close-at-declaration slice (C3) is taken here.

## Timeline

**Week 1** (~4 days): Phase 0 spike + expected-charge table; Phase 1 C1+C4 with the unsound-
accept flips.
**Week 2** (~3 days): Phase 1 C2+C3 with the false-reject flips; mutation checks; Phase 2 (C5, C6).
**Week 3** (~3 days): Phase 3 (C7, D5); corpus sweep; docs, probes, changelog, example.

**Total: ~10 days across 3 weeks** (2× the honest ~5-day estimate).

## Risks & Mitigations

| Risk | Impact | Mitigation |
|------|--------|-----------|
| Corpus contains code relying on today's hidden-effect acceptance (forwarded callbacks in packages) | Med | Accept-flips are the point (D1); corpus sweep per-file diff; any flip gets a changelog entry and, if semantic, a freeze ruling |
| Double-closing fights the F-B pass or the sibling doc's C1 (regressions of #1958/#2536 fixtures) | Med | Shared Phase 0 prints both tail-provenance sets; disjointness asserted by mutation checks |
| The expected-charge table leaves a repro unmapped (a fifth mechanism) | Med | Phase 0 exit criterion forbids improvisation; escalate with the dump table |
| #2707's issue text unavailable at design time → fixture gap | Low–Med | D5 requires `gh issue view 2707` at Phase 0; the triage doc's mechanism analysis and the sweep's live repro stand in until then |
| Over-charge: double-charging a row-polymorphic declaration that already declares `! {e}` | Med | mapE/foldlE and `alias_two_callers` fixtures in the must-still-work list; mutation check revert-C1 |
| Publish-time ownership repair (C2) destabilizes the #2297 clause path | Low | `resolveOwnedTypes`' written-row branch is untouched; clause fixtures in `make test-core` |

## Related Documents

- [m-effect-dead-annotation-arrow-tails](../v0_60_4/m-effect-dead-annotation-arrow-tails.md)
  (Planned, v0.60.4 — target stale, work unimplemented) — **the sibling slice of the same
  invariant**: scheme-borne ε_annot tails in data positions (its matrix includes r3). This doc
  takes the lambda-owned shapes its Non-Goals/scope exclude, and D2 sequences the two. The
  create-script's neural search did **not** surface it (scores were noise; found by reading the
  sweep verdicts) — noting the distinction explicitly per the duplicate-coverage gate: that doc
  closes *pure-program false rejections* from record-scheme tails; it does not charge escaped
  lambda tails (no accept-flips), does not cover #2547/#2552/#2707, and does not touch
  #2324/#2544/#2545's lambda-owned shapes.
- [effect-checker-mutual-recursion-callback-leak](../ailang-core-triage/effect-checker-mutual-recursion-callback-leak.md)
  (triage) — #2707's mechanism analysis (`inferLetRec` fresh-TVar pre-binding); C7 implements
  its default shape.
- [m-effect-latent-nested-callbacks](../../implemented/v0_56_0/m-effect-latent-nested-callbacks.md)
  (implemented) — created the nested hand-off charge; its fixtures are regression gates.
- [m-effect-row-open-closed-soundness](../../implemented/v0_56_0/m-effect-row-open-closed-soundness.md)
  (implemented) — the F-B closing doctrine C3 extends.
- [Issue sweep 2026-12-15](../issue-sweep/2026-12-15.md) — the verified verdicts this doc is built on.

## References

- Issues: #2314, #2324, #2544, #2545, #2547, #2551, #2552, #2557, #2707 (texts as filed;
  this session's `gh` is installed but unauthenticated, so texts came from the sweep and the task directive).
- #2536 (commit 76f643cc8): turned the internal invariants into `TC_CALLBACK_ROW_001` and
  documented the `! {}` workaround; its code comment names this design.
- #2542 (commit 6de588a9b, not present in this shallow clone — cited from the issue texts):
  contract tails in the arrow's latent row; the parameter-tail lift is the same mechanism.
- [Design Axioms](/docs/references/axioms) — scoring above.

## Verification Log

All commands run this session in `/tmp/repro` with the installed `ailang` v1.0.1 (commit
d12bfa3, built 2026-12-15, matching dev's effect code — `lambdaOwnTailDropped` and
`TC_CALLBACK_ROW_001` verified present in the working tree).

| Claim | Evidence |
|---|---|
| #2551 d2 (list forward) accepted by `check`; leaks IO at run | `ailang check d2.ail` → "✓ No errors found!"; `ailang run --caps "" d2.ail` → "effect 'IO' requires capability" |
| #2551 d3 (record forward) accepted | `ailang check d3.ail` → "✓ No errors found!" |
| #2557 i03 accepted; Env caught only at run | `ailang check i03.ail` → clean; `ailang run --caps "" i03.ail` → "effect 'Env' requires capability" |
| #2324 repro rejected with TC_CALLBACK_ROW_001 | `ailang check arg_evar_P1_ok.ail` → "TC_CALLBACK_ROW_001: … ends in an effect variable that no parameter or signature here binds" |
| #2314 r3 (verbatim issue repro) rejected | `ailang check r3.ail` → "TC_CALLBACK_ROW_001: … functions (in a record, list, tuple or option) whose effect rows cannot be combined into one" |
| #2544 repro rejected with unresolved tail | `ailang check r1_opt_io.ail` → "Unresolved effect tail: e" |
| #2545 repro rejected | `ailang check retlam.ail` → "Unresolved effect tail: ε_annot2" |
| #2547 pollution live (reconstructed a7) | `ailang check a7.ail` → type error at the second annotated use: "incompatible closed rows … extra labels [Env IO]"; first use passes. Reconstruction (the filed a7 is not in the issue text); the false-rejection class matches the issue's "errs on the strict side" |
| The `! {}` workaround is real | `ailang check four.ail` (sibling doc's Appendix A verbatim) → clean |
| `map` is pure with a pure callback; `mapE` is the effectful idiom | `std/list.ail:58,318` (read); live: `map(noisy, …)` → type error "use `mapE`" |
| #2551's charge loss is at the reference (E1) | `DEBUG_EFFECTS=1 AILANG_NO_CACHE=1 ailang check d2.ail`: app `callIt2(hide)` → `Arg[0] effects: []`, `Published App 27 call row: {}` — the instantiation `e := {IO}` is published to no one |
| #2545's leak is publish-time ownership (E3) | `DEBUG_EFFECTS=1 … ailang check retlam.ail`: app `cb(n)` → `Published App 6 call row: {IO, ...ε_annot2}` with no implicit-owned erasure; required row keeps ε_annot2 (rendered "[IO]" by `formatRow`, which prints labels only) |
| `lambdaOwnTailDropped` drops a lambda's own tail at build | `internal/pipeline/validate_effects_latent.go:53–81` (read) |
| The only reference-level charge gates on concrete contracts | `internal/types/typechecker_contract_handoff.go:139–165`: `if !arrow.ConcreteEffectContract … return` (read) |
| `TC_CALLBACK_ROW_001` exists, with the "until arrows carry their parameter tails" comment | `internal/pipeline/effect_callback_row_diag.go:29` and file comment (read) |
| implicitOwned tails are dropped in publication and validator | `internal/types/typechecker_latent_data.go:218–240` (`nestedLatentRow`), `internal/types/typechecker_app_effects.go:65` (`substituteApplicationRows`), `internal/pipeline/validate_effects.go:476` (mask handling) (read) |
| `inferLetRec` pre-binds group members to fresh TVars | `internal/types/typechecker_functions.go:273` (read; the pre-bind loop opens the function) |
| Builtins' `e` is unquantified | `internal/builtins/list_iterative_more.go:24` (`const effectPolyRow = "e"`), used at `:135–:136`/`:271–:272` whose comments quantify only `a`/`a b`; `ai_step.go` `RowTail("e")` at `:468,:480,:609,:618` (read) |
| LIMITATIONS + probes document the accepts | `docs/LIMITATIONS.md:27` (row read); `docs/limitation_probes/callback_handoff_unchecked.ail`, `callback_result_unchecked.ail`, `callback_row_undetermined.ail` (read) |
| The D3 fixture pins today's rule and defers to #2322 | `internal/pipeline/funclit_effects_test.go:33–36` (read: wants `Unresolved effect tail: e`; comment: "Whether building a closure should charge at all is #2322") |
| Conflict-Surface fixtures exist | `funclit_effects_test.go:13`, `contract_handoff_test.go:15,130,157,185`, `effect_latent_nested_test.go:93,142,171`, `effect_callback_row_test.go:197` (grep + read) |
| #2707 passed `check` on v1.0.1 | Sweep row (issue-sweep/2026-12-15.md:428): repro'd live "No errors found" on 6ef8f93; **not re-reproduced here** — my reconstructions of the simple shapes reject at the effect stage (`m2707i.ail`/`m2707j.ail`: "Missing effects: IO"), so the passing shape is the issue's exact module, to be fetched at Phase 0 (`gh` is installed but unauthenticated in this session) |
| No planned doc covers the lambda-owned shapes | `grep -rln "2551\|2557\|2544\|2545\|2547\|2552\|#2324" design_docs/planned/ design_docs/implemented/v1_0_0 design_docs/implemented/v1_0_1` → only unrelated docs and the sweep itself (negative-existence, grep across the authority directories) |
| The dead-annotation doc excludes lambda-owned shapes | read in full this session: its scope is `ImplicitEffectContract` scheme-borne ε_annot tails (its E1 excludes explicit rows; its E4 excludes lambda-opened tails); no accept-flips; no #2547/#2552/#2707 |
| `make test-core`, `make verify-examples`, `tools/verify-stdlib.sh` exist | `make/test.mk:455` (`test-core:`), `make/examples.mk:5` (`.PHONY: verify-examples …`), `ls tools/verify-stdlib.sh` (run this session) |

## Appendix A — Repro sources (verbatim, checked this session)

```ailang
-- d2.ail (#2551, list forward) — today: accepted; must reject
module d2
func noisy(y: int) -> int ! {IO} { println("leak"); y }
func applyL(fs: [(int) -> int], x: int) -> int = match fs { [] => x, f :: rest => f(x) }
func callIt2(f: ((int) -> int ! {IO}, int) -> int) -> int = f(noisy, 1)
export func main() -> int {
  let hide = func(g: (int) -> int ! {e}, x: int) -> int { applyL([g], x) };
  callIt2(hide)
}
```

```ailang
-- d3.ail (#2551, record forward) — today: accepted; must reject
module d3
func noisy(y: int) -> int ! {IO} { println("leak"); y }
func applyR(r: {f: (int) -> int}, x: int) -> int = r.f(x)
func callIt2(f: ((int) -> int ! {IO}, int) -> int) -> int = f(noisy, 1)
export func main() -> int {
  let hide = func(g: (int) -> int ! {e}, x: int) -> int { applyR({f: g}, x) };
  callIt2(hide)
}
```

```ailang
-- i03.ail (#2557) — today: accepted; must reject
module i03
import std/env (getEnvOr)
func leak(x: int) -> int ! {IO, Env} { println(getEnvOr("HOME", "unset")); x }
func applyThunk(mk: () -> (int -> int), x: int) -> int = mk()(x)
export func main() -> int = applyThunk(\u. leak, 1)
```

```ailang
-- arg_evar_P1_ok.ail (#2324) — today: TC_CALLBACK_ROW_001; must check clean
-- (module path renamed from the issue's m/arg_evar_P1_ok for the file-name rule, MOD010)
module arg_evar_P1_ok
export func main() -> () ! {IO} {
  let ap = \g. g(41);
  println(show(ap(func(x: int) -> int ! {e} { x + 1 })))
}
```

```ailang
-- r1_opt_io.ail (#2544) — today: "Unresolved effect tail: e"; must check clean
module r1_opt_io
export func main() -> () ! {IO} {
  let ap = \o. match o { Some(g) => g(41), None => 0 };
  println(show(ap(Some(func(x: int) -> int ! {e} { x + 1 }))))
}
```

```ailang
-- retlam.ail (#2545) — today: "Unresolved effect tail: ε_annot2"; must check clean
module retlam
func rec(k: int) -> (int, int -> () ! {IO}) -> int ! {IO} ! {IO} = \n cb. {
  cb(n)
  n + k
}
export func main() -> int ! {IO} = rec(1)(2, \x. println(show(x)))
```

```ailang
-- a7.ail (#2547, reconstruction) — today: second use fails; must check clean
module a7
func leak(x: int) -> int ! {IO, Env} { println(show(x)); x }
type W = { f: int -> int ! {IO} }
func id(x: int) -> int = x
export func main() -> int {
  let w1: W = {f: leak};
  let w2: W = {f: id};
  w2.f(1)
}
```

r3.ail (#2314) is verbatim in the sibling doc's Appendix A and in the issue text; it was
re-checked this session with the TC_CALLBACK_ROW_001 result above. The #2707 module is not in
this appendix — its text is not available without an authenticated `gh` (see Verification Log).

## Future Work

- Revisit the #2536 global-env ownership workaround once C6 lands (the shared-`e` collision it
  worked around disappears).
- The #2322 build-vs-call ruling proper, once D3's flip has corpus evidence.
- Multi-tail union rows (#616) if the irreducible conflict class grows beyond `fwdE`.

---

**Document created**: 2026-12-15
**Last updated**: 2026-12-15
