# M-LAW-AUDIT-CHECKER: An Auto Contract-Law Checker over a Parsed Document Corpus (AILANG Z3 + deontic feasibility)

**Status**: Planned
**Target**: v1.0.1 (registry package + optional example; no core/stdlib changes)
**Priority**: P1 (responds to an external user request; feasibility verified live in this doc)
**Estimated**: 6–9 days package build (design freeze → sprint; 2x'd from a 3–4 day naive estimate)
**Dependencies**: None for Phases 1–2 (all constructs verified live, see Verification Log). Phase 3's AI-extraction option depends on nothing new (std/ai exists); **data-level SMT checks** (Phase 4 / Future Work) depend on `m-std-smt` ([design_docs/v1-mission.md](../../v1-mission.md) [NEXT] queue, iter-293).

## Axiom Compliance

**Canonical reference:** [Design Axioms](/docs/references/axioms)

### Axiom Scoring

| Axiom | Score | Justification |
|-------|-------|---------------|
| A1: Determinism | +1 | Checkers are pure functions over corpus data: same corpus, same findings, byte-for-byte, replayable — the audit property a legal corpus actually needs |
| A2: Replayability | +1 | An audit run is a fold over the corpus; re-running reproduces the finding list exactly |
| A3: Effect Legibility | +1 | Pure reasoning core; IO only at ingest (JSON/XML decode is pure; file read at the boundary) and report emission |
| A4: Explicit Authority | +1 | The checker needs only `--caps IO` to read the corpus and print; the optional AI-extraction phase needs an explicit extra `AI` capability and shows the denial without it |
| A5: Bounded Verification | +2 | The centerpiece: date/index/numeric checker invariants carry `requires`/`ensures` proven by Z3 (`ailang verify`), live-verified in this doc (PoC 2/2, deontic settle 7/7) — proof-carrying findings |
| A6: Safe Concurrency | 0 | No concurrency (single-threaded fold; chunking is sequential) |
| A7: Machines First | +1 | Findings are typed data with a JSON report mode; the package doubles as agent-teaching material for the legal vertical |
| A8: Minimal Syntax | +1 | Zero new syntax or language changes; existing ADTs, records, contracts, std modules only |
| A9: Cost Visibility | 0 | No change (the AI phase inherits std/ai budgets) |
| A10: Composability | +1 | Composes std/xml, std/json, std/regex, std/map, std/string with `sunholo/deontic` (settlement math already Z3-verified upstream) |
| A11: Structured Failure | +1 | Findings are a closed ADT (`Finding` with class, severity, location, evidence); parse failures are `Result`-carrying, never panics |
| A12: System Boundary | +1 | Prose→typed-clause crossing (AI phase) is explicit, capability-gated, and validated by the same pure checkers |

**Net Score: +11** → **Decision: Move forward**

### Hard Violation Check

- [x] A1 (Determinism): No implicit nondeterminism introduced
- [x] A3 (Effects): No hidden side effects
- [x] A4 (Authority): No ambient access granted
- [x] A7 (Machines First): Not optimizing for human convenience over machine analysis

## Problem Statement

A user request (Daneel f151c635, 2026-12-13) points at
[swiss-law-audit](https://github.com/mancap314/swiss-law-audit) — a formal consistency audit of
Swiss federal + 26-cantonal law: 846,244 legislative articles harvested from Fedlex SPARQL and
cantonal portals as Akoma Ntoso XML, checked by a Python static-analysis pipeline, with each of
the **540 verified findings** re-proved as a Lean 4 theorem (`by decide`), an independent
precision audit (**90.0%**, 144/160), and a 95% Wilson CI extrapolation (55–2,155 broken-ref
articles). Defect classes span: references to repealed acts/articles (190+116), repeated-word
typos (85), references to non-existent articles (59), multilingual reference divergence DE/FR/IT
(55), multilingual numeric contradictions (20), **trilingual modal/obligation flips (5)** —
`können/possono` (optional) vs `doivent` (mandatory) — orphaned ordinances (4), and
calendar-impossible dates (2).

The user asks: **how much of this can be done with AILANG's Z3 layer and the deontic package —
or what would we need to build — for an auto contract-law checker over their already-parsed
document corpus?**

**Current State:**
- AILANG has the proof layer: `requires`/`ensures` contracts verified by Z3 (`ailang verify`,
  `internal/smt/solver.go` shells to Z3 via `AILANG_Z3_PATH`/PATH — verified live, V1–V3 below).
- `sunholo/deontic` v0.3.1 (registry) is a **pure obligation-settlement engine** — obligations,
  cure windows, waivers, suspension, force majeure, termination cascade, statutory per-diem
  interest — whose settlement math is 7/7 Z3-VERIFIED (re-verified live, V2). It deliberately has
  **no permission/prohibition modality**: it answers *who owes what by when*, not *what anyone
  may do* (V4).
- AILANG has the parsing surface: std/xml (full `XmlNode` parse/findAll/getAttr/parseFold
  surface, V5), std/json, std/regex, std/map, std/string — enough to ingest a parsed corpus and
  run deterministic cross-checks today.
- What AILANG does **not** have yet: a way for *programs* to query Z3 over *data* at runtime
  (contracts prove code over all inputs; they cannot say "are these extracted facts jointly
  consistent with this rule set?"). That gap is already queued as `m-std-smt`
  ([design_docs/v1-mission.md](../../v1-mission.md), [NEXT] iter-293) — this doc does not
  duplicate it (V6).
- No planned or implemented design doc covers corpus-level law auditing (V7 — the neural
  search returned only keyword noise; the genuinely related docs are the contracts-as-code
  vertical and package ladder, distinguished below).

**Impact:** the user's corpus is already parsed, so the expensive half of swiss-law-audit
(harvesting, HTML/PDF scraping, multilingual alignment at source) is out of scope. What remains
is exactly AILANG's home turf: deterministic checking over structured data, with a proof
carrying each checker's invariant.

## Goals

**Primary Goal:** Ship a registry package (`sunholo/law-audit`) that ingests a parsed
document corpus (JSON/XML) and emits typed, replayable findings — with the arithmetic, date,
and index invariants of the checkers Z3-proved via `ailang verify`, and the deontic engine
(`sunholo/deontic`) integrated for contract corpora that carry obligations/deadlines.

**Success Metrics:**
- Package published with ≥5 defect-class checkers, each `ailang check`-clean and its contracted
  modules 100% `ailang verify`-VERIFIED in the publish gate (the registry counts
  `contracts_total` — see [m-pkg-quality-ladder](../v0_40_0/m-pkg-quality-ladder.md)).
- A fixture mini-corpus reproduces one finding per class with byte-exact report output
  (goldens), including a seeded-bug variant where `ailang verify` emits a Z3 counterexample.
- Zero new language surface: no core/stdlib diffs in the main repo beyond this doc (and
  optionally one runnable example).
- Package tests (`ailang test .`) green; `_smoke.ail` publish gate asserts the golden report.

## Feasibility Assessment (the question actually asked)

Mapping each swiss-law-audit defect class to what AILANG can do **today**:

| swiss-law-audit class (their count / audited precision) | AILANG mechanism | Verdict |
|---|---|---|
| Calendar-impossible date (2 / 100%) | Z3-contracted date validators — **PoC verified live in this doc** (V1): `validDays`, `dateIsValid` VERIFIED, and Z3 caught a real month-range bug in the first draft via counterexample | ✅ doable now, proof-carrying |
| Repeated-word typo (85 / 92%) | std/regex + std/string over article text (mechanical; no language understanding) | ✅ doable now |
| Multilingual numeric contradiction (20 / 100%) | Decode aligned language variants, extract numerals, compare — pure int equality | ✅ doable now |
| Multilingual ref divergence (55 / 92%) | Extract `<ref>`/citation spans per variant (std/xml getAttr/findAll, std/regex), compare | ✅ doable now |
| Reference to non-existent article/para (59 / 96%) | Structural enumeration of the corpus index (std/map) + pure membership check | ✅ doable now |
| Reference to repealed act / orphaned ordinance (190+4 / 64% pre-filter) | Cross-reference graph over the corpus: act→repeal-status index, preamble/enabling-basis lookup — pure folds; **this is where their precision was weakest (64%)**, so mirror their mitigation: abrogation/amendment-schedule filtering | ✅ doable now, with filters |
| Modal/obligation flip (5 / 100%) | Two layers: (a) *detection* — per-language modal lexicons (de/it/fr `können|possono` vs `doivent`-class verbs) classify each clause's modality tag, then compare tags across variants: a **data check, no deontic engine needed**; (b) *reasoning* about permissions/prohibitions is NOT `sunholo/deontic`'s job (V4) — a true deontic-logic modality extension is Future Work | ✅ detection now; ⚠️ reasoning deferred |
| Lean 4 `by decide` proofs (540) | Split roles: Z3 proves the **checker code's invariants** (`ailang verify` on contracts — live V1/V2), while each *finding* is a deterministic computation whose evidence is the typed `Finding` record + replayable corpus. **Data-level SMT** ("is fact set F consistent with rules R?") is the one thing contracts cannot express — routed to `m-std-smt` (V6), not re-solved here | ✅ role covered; ⚠️ data-SMT is a dependency |
| Contract corpora with deadlines/payment (the "contract law" half) | `sunholo/deontic` v0.3.1 runs the behavioral simulation: obligations, cure, waiver, suspension, force majeure, termination, settlement with 7/7 Z3-verified math (V2). This is AILANG's unique moat vs the Python swiss-law-audit stack: proof-carrying settlement, illegal states unrepresentable (closed ADTs), replayable event folds | ✅ exists, integrate |

**Bottom line:** ~all of swiss-law-audit's *defect classes* are deterministic static checks over
parsed data, expressible in pure AILANG today with std/xml, std/json, std/regex, std/map — with
`ailang verify` adding something their pipeline lacks: the checker's own invariants machine-proved
(their Lean proofs pin extracted facts, not checker code). The deontic package covers the
obligation/deadline/settlement half of "contract law" but intentionally not
permission/prohibition. The only genuine capability gap is runtime Z3-over-data (`m-std-smt`,
already queued).

## High-Impact Decisions

| Decision | Why High Impact | Chosen By | Deadline | Change Cost |
|----------|-----------------|-----------|----------|-------------|
| v1 corpus shape: statute-like (consistency defects) vs contract-like (deontic simulation) vs both | Determines which checkers are in v1 and whether deontic integration is phase-1 or optional; the request says "contract law checker" but the linked reference is a statute audit | human (requester/Mark) | design | med |
| Corpus input format adapter (their parsed corpus format is unspecified) | The ingest boundary defines the typed corpus model everything else composes on | agent (propose JSON adapter shaped like their findings schema; requester ratifies actual schema) | design | low |
| Modal-flip detection via per-language lexicons in-package (no deontic modality extension) | Extending `sunholo/deontic` with a permission/prohibition modality is a semantics change to a published package — separate doc, separate quorum | agent | design | low |
| Data-level SMT checks (beyond v1): block on `m-std-smt` vs documented `std/process.exec("z3")` workaround | The workaround has a known verdict-parsing trap (`contains(output, "unsat")` misreads sat — recorded in the m-std-smt queue entry) | human | design | med |
| AI prose-extraction front end (prose → typed clauses, `--caps IO,AI`) in v1 or deferred | Doubles scope; mirrors the deferred phase-2 of [m-contracts-as-code-vertical](../v0_29_0/m-contracts-as-code-vertical.md) | human | design | low |
| Package venue: `sunholo/law-audit` in ailang-packages registry (vs examples/ in main repo) | Keeps the main repo frozen (PROGRAM.md routing bias: extension, not core); matches `sunholo/deontic` precedent | agent | design | low |

### Design Freeze

- [ ] Requester/Mark picks v1 corpus shape (statute-consistency / contract-deontic / both)
- [ ] Requester ratifies the corpus input schema (or supplies a sample of their parsed corpus)
- [ ] Human decides data-SMT routing (block on m-std-smt vs workaround for v1)
- [ ] Human decides AI-extraction in/out of v1

## Solution Design

### Overview

A pure checker library package: typed corpus model in, typed findings out, with a
Z3-contracted arithmetic/date/index core, a deontic integration for contract corpora, and a
JSON report boundary. Everything inside `! {}` (pure); only the CLI/demo touches `! {IO}`.

### Architecture

**Components:**
1. **`corpus.ail`** — the typed corpus model: `Doc`, `Article`, `Para`, `Ref`, `LangVariant`
   ADTs/records + `fromJson`/`fromXml` adapters (std/json decode + std/xml parse; both pure).
   Illegal corpus states are unrepresentable: a `Ref` carries its parsed target components, so
   downstream checkers never re-parse strings.
2. **`findings.ail`** — the closed `Finding` ADT (class, severity, doc id, article id, language,
   evidence quote, expected/actual) + JSON encoding for the report boundary.
3. **`checks_text.ail`** — repeated-word, numeric-contradiction, ref-divergence, modal-flip
   (lexicon) checks: std/regex + std/string folds over article texts and aligned variants.
4. **`checks_dates.ail`** — the Z3-contracted core (the PoC below is the seed): `validDays`,
   `dateIsValid`, each with `requires`/`ensures`, `ailang verify` in the publish gate.
5. **`checks_xref.ail`** — cross-reference graph: act→status index (std/map), repealed-ref and
   non-existent-article checks, abrogation/amendment-schedule filters (mirroring swiss-law-audit's
   125-false-positive filter), orphaned-basis (preamble) check.
6. **`deontic_bridge.ail`** (contract corpora) — maps typed clauses to
   `pkg/sunholo/deontic/types` events/policies, runs `runEvents`, emits deontic findings
   (missed deadlines, un-settled obligations) through the same `Finding` ADT. Reuses the
   upstream 7/7-verified settlement math — no re-implementation.
7. **`report.ail` + `demo.ail`** — pure `report(corpus, findings) -> string` + a runnable demo
   over the fixture corpus (`--caps IO` only).

### Implementation Plan

**Phase 1: Corpus model + mechanical checkers** (~2 days)
- [ ] `corpus.ail` typed model + JSON adapter (schema per Design Freeze #2)
- [ ] `findings.ail` ADT + JSON encoding
- [ ] `checks_text.ail`: repeated-word (regex), numeric-contradiction, ref-divergence
- [ ] Fixture mini-corpus with one seeded finding per class + golden report

**Phase 2: Z3-contracted core + cross-reference checks** (~2 days)
- [ ] `checks_dates.ail` from the verified PoC (port, extend: leap-year, ordinal dates)
- [ ] `checks_xref.ail`: index build + repealed/nonexistent refs + schedule filters
- [ ] `ailang verify` gate wiring in the package publish flow (contracts counted, not just run)

**Phase 3: Deontic bridge + report + docs** (~2 days)
- [ ] `deontic_bridge.ail` for contract-shaped corpora (deadline/obligation simulation)
- [ ] `report.ail` + `demo.ail`; `_smoke.ail` publish gate asserting goldens
- [ ] Package README/AGENT.md with the swiss-law-audit class map + "not legal advice" boundary
- [ ] (Optional, separate freeze item) AI-extraction front end under `!{AI}`

**Phase 4 (deferred): data-level SMT** — blocked on `m-std-smt`; do not hand-roll a
`std/process.exec("z3")` verdict parser inside this package (documented trap, V6).

### Files to Modify/Create

**New files** (all in the ailang-packages repo, `packages/law-audit/` — registry venue per the
`sunholo/deontic` precedent):
- `corpus.ail` — typed corpus model + adapters (~200 LOC)
- `findings.ail` — Finding ADT + JSON encode (~120 LOC)
- `checks_text.ail` — mechanical text checks (~250 LOC)
- `checks_dates.ail` — Z3-contracted date validators (~100 LOC)
- `checks_xref.ail` — cross-reference graph checks (~250 LOC)
- `deontic_bridge.ail` — deontic integration (~120 LOC)
- `report.ail` / `demo.ail` / `_smoke.ail` / `AGENT.md` / `metadata.json` (~180 LOC total)

**Modified files (main ailang repo):**
- `design_docs/planned/v1_0_1/m-law-audit-deontic-checker.md` — this doc (the only main-repo change)

## Examples

### Example 1: The Z3-contracted date check (verified live, V1)

A swiss-law-audit-style "calendar-impossible date" checker (`BS 561.121 §10 "31. Juni"`), as run
for this doc's Verification Log:

```ailang
export func validDays(month: int) -> int ! {}
requires { month >= 1, month <= 12 }
ensures { result >= 1, result <= 31 } {
  match month {
    2 => 28,
    4 => 30, 6 => 30, 9 => 30, 11 => 30,
    _ => 31
  }
}
```

```
$ ailang verify datecheck.ail
  Solver: Z3 version 4.8.12 - 64 bit
  ✓ VERIFIED dateIsValid  58.488158ms
  ✓ VERIFIED validDays    28.668193ms
```

The first draft of `dateIsValid` called `validDays` without guarding the month range, and Z3
produced a concrete counterexample (`month: Int = 13` accepted as valid) plus the advisory
`CALL MAY BREAK REQUIRES` — exactly the "checker checks the checker" moment the Python/Lean
pipeline cannot produce for its own analysis code. This is the pitch sentence for the package:
**findings with proofs about the finder.**

### Example 2: Deontic simulation over contract clauses (existing package, V2/V3)

```ailang
import pkg/sunholo/deontic/types (Event, Pay, Notice, Policy, State, initState)
import pkg/sunholo/deontic/engine (runEvents, report)

-- clauses from the parsed corpus → typed events → verified settlement
let st = runEvents(policyFromClauses, initState([("M1", 10, 10000)]), eventsFromClauses);
let lines = report(policyFromClauses, st, ["M1"])
```

For a *contract* corpus this is the "law checker" half swiss-law-audit does not have at all:
not just "is the text internally consistent" but "simulate the obligations and show the
settlement" — replayable, integer-exact, Z3-verified math.

## Success Criteria

- [ ] Package `sunholo/law-audit` published; every module `ailang check`-clean; `ailang test .` green
- [ ] Contracted modules 100% VERIFIED in the publish gate; registry `contracts_total > 0` for the package (the [m-pkg-quality-ladder](../v0_40_0/m-pkg-quality-ladder.md) metric)
- [ ] Fixture mini-corpus yields one finding per implemented class with byte-exact golden report
- [ ] A seeded-bug variant produces a Z3 counterexample under `ailang verify` (golden transcript)
- [ ] Deontic bridge reproduces a hand-computed settlement on a fixture contract, byte-exact
- [ ] No core/stdlib/language changes (CI diff on main repo = this doc only)
- [ ] Package docs state the boundary: consistency checking, not legal advice

## Testing Strategy

**Unit tests:** per-checker fixtures (positive/negative), date validators at month boundaries
(2/29 leap and non-leap), index lookups, lexicon classification per language.

**Integration tests:** fixture mini-corpus end-to-end → golden `report` output; deontic bridge
settlement golden; `_smoke.ail` as the publish gate (the `sunholo/deontic` pattern, 22 tests).

**Verification tests:** `ailang verify` (with `-relax-modules` for flat package tarball layout,
as [m-pkg-quality-ladder](../v0_40_0/m-pkg-quality-ladder.md) established for deontic) asserting
all-VERIFIED; seeded-bug module asserting a counterexample.

**Manual testing:** run the demo over a sample of the requester's real corpus once the schema
is ratified (Design Freeze #2); spot-check precision on a hand-labeled slice, mirroring
swiss-law-audit's stratified precision audit.

## Deferred Decisions

The following are intentionally left open for the implementer:

- Exact per-language modal lexicons (which verb classes map to may/must) — agent, seeded from
  swiss-law-audit's 5 published modal-flip cases, refined against requester corpus
- Abrogation/amendment-schedule filter heuristics — agent; mirror swiss-law-audit's approach,
  measure false-positive rate on fixtures before widening
- Corpus chunking strategy for large corpora (their reference: 846k articles) — agent; a
  sequential fold with configurable chunk size first; measure before optimizing
- Whether report output also emits CSV (their flat export format) alongside JSON — agent, low cost

## Non-Goals

**Not attempted in this feature:**
- **Harvesting/scraping** — the requester's corpus is already parsed; Fedlex SPARQL/cantonal
  portals are out of scope
- **Permission/prohibition deontic modality** — extending `sunholo/deontic` semantics is a
  separate package-version decision with its own doc; v1 does lexicon *detection* only
- **Data-level SMT queries** — routed to `m-std-smt` (already queued); no in-package
  `std/process.exec("z3")` verdict parsing (known trap, V6)
- **Legal advice / enforceability opinions** — consistency findings only; the package docs must
  state this
- **Wall-clock time in the engine** — days remain abstract integers supplied by the caller
  (deontic package rule, kept)
- **Lean 4 parity** — Z3 covers the same "prove given extracted facts" role via contracts over
  the checker; no Lean dependency
- **Core/stdlib changes** — any primitive gap discovered mid-sprint routes as a normal
  AILANG-fix lane item with its own doc (the m-contracts-as-code-vertical precedent)

## Timeline

**Week 1** (~4 days):
- Design freeze items resolved; corpus schema ratified
- Phase 1 (model + mechanical checks + fixtures)

**Week 2** (~4 days):
- Phase 2 (Z3-contracted core + xref checks + verify gate)
- Phase 3 (deontic bridge + report + package docs)

**Total: ~8 days across 2 weeks** (agent time; excludes human review latency)

## Risks & Mitigations

| Risk | Impact | Mitigation |
|------|--------|-------------|
| Requester corpus schema unknown/unstable | High | Design Freeze #2 gates Phase 1; adapter isolates the model from the wire format |
| Repealed-reference precision (theirs: 64% pre-filter) | Med | Schedule filters from day one; fixture-measured FP rate; findings carry severity + evidence, never silently dropped |
| Modal lexicon misclassification (false modal flips) | Med | Per-language lexicons reviewed against their 5 ground-truth cases; finding includes the matched token span for human audit |
| Z3 availability/version drift in CI | Low | Solver is already a dependency of `ailang verify`; same resolution path (`AILANG_Z3_PATH` → PATH) |
| Corpus scale vs tree-walking eval | Med | Chunked sequential fold first; measure on the real corpus; if slow, that is a normal AILANG-fix lane performance item, not a redesign |
| Scope creep toward "legal NLP" | Med | Non-Goals enforced by the finding ADT: classes are closed, new classes need a doc amendment |

## Related Documents

**Directly related (read; distinguished from this doc):**
- [design_docs/planned/v0_29_0/m-contracts-as-code-vertical.md](../v0_29_0/m-contracts-as-code-vertical.md) — the deontic flagship vertical (engine → `sunholo/deontic` package + planned docs example). **Distinction:** it showcases the engine; this doc designs corpus-level *law auditing* over a parsed corpus, consuming that engine as one component. Its `examples/contracts/` docs showcase remains unshipped and is NOT duplicated here.
- [design_docs/implemented/v0_29_0/m-contracts-as-code-sprint-plan.md](../implemented/v0_29_0/m-contracts-as-code-sprint-plan.md) — the sprint that shipped `sunholo/deontic` 0.1.0
- [design_docs/planned/v0_40_0/m-pkg-quality-ladder.md](../v0_40_0/m-pkg-quality-ladder.md) — established the `-relax-modules` verify gate and the `contracts_total` registry metric this package must satisfy
- [design_docs/v1-mission.md](../../v1-mission.md) — `m-std-smt` [NEXT] iter-293 queue entry: runtime Z3-over-data is a *dependency* of Phase 4, deliberately not re-designed here

**Registry packages:**
- `sunholo/deontic` v0.3.1 — obligation settlement engine, 7/7 Z3-verified math (live re-verified below)

## References

- [swiss-law-audit](https://github.com/mancap314/swiss-law-audit) — the reference pipeline (846,244 articles, 540 Lean-4-proved findings, 90.0% audited precision, class table cited throughout)
- [Design Axioms](/docs/references/axioms) — the 12 non-negotiable principles
- `internal/smt/solver.go` — Z3 resolution (`AILANG_Z3_PATH` → PATH → common locations)
- `internal/parser/parser_contracts.go` — the `requires`/`ensures` surface (one block per function, comma-separated)
- `benchmarks/frontier_refs/legal_obligation_engine.ail` — the wave-5 deontic reference (ground truth for the engine)

## Verification Log (hard gate)

| # | Claim | Method | Result |
|---|-------|--------|--------|
| V1 | `requires`/`ensures` contracts parse, type-check, and Z3-verify; a date-validator PoC for the "calendar-impossible date" class is expressible today | Live: wrote `lawpoc/datecheck.ail` (from `ailang prompt` idioms), ran `ailang check` + `ailang verify` | ✓ `No errors found`; `✓ VERIFIED dateIsValid 58.488158ms`, `✓ VERIFIED validDays 28.668193ms` (Z3 4.8.12). **Bonus:** first draft's unguarded month range was flagged — `⚠ CALL MAY BREAK REQUIRES` with counterexample `month: Int = 13`; guard added, re-verified |
| V2 | `sunholo/deontic` settlement math is Z3-verified as published | Live: `ailang install sunholo/deontic@0.3.1` (v0.3.1, 18.6 KB), then `ailang verify -relax-modules ~/.ailang/cache/registry/sunholo/deontic/0.3.1/settle.ail` | ✓ `7 exported functions: 7 verified` (capAt, floorPeriods, interestFor-class, penaltyFor, daysLateAt, netOf) |
| V3 | Z3 resolution path is `AILANG_Z3_PATH` → PATH → common locations | Read `internal/smt/solver.go:101-123` | ✓ Confirmed; `z3` present at `/usr/bin/z3` on this machine |
| V4 | `sunholo/deontic` has NO permission/prohibition modality (it answers who-owes-what-by-when) | Read `ailang pkg info sunholo/deontic` + `ailang pkg docs` (AGENT.md) | ✓ Stated verbatim in package metadata: "It has NO permission or prohibition modality" |
| V5 | std/xml, std/json, std/regex, std/map, std/process surfaces exist as cited | Read `std/xml.ail:30-198` (XmlNode parse/findAll/getAttr/parseFold…), `std/json.ail` (decode/encode/get), `std/regex.ail` (compile/findAll/split), `std/map.ail` (lookup/insert), `std/process.ail` (exec) | ✓ All exports present as described |
| V6 | AILANG programs cannot query Z3 over data at runtime today; this is queued as `m-std-smt` and is NOT solved in this doc | `ls std/ \| grep -i smt` (empty, exit 1); read [v1-mission.md](../../v1-mission.md) [NEXT] iter-293 entry | ✓ No std/smt module; m-std-smt queue entry documents the `contains(output, "unsat")` sat-misread trap and the ~130-line hand-rolled workaround a requester shipped — this doc routes Phase 4 to m-std-smt instead of repeating that |
| V7 | No existing planned/implemented design doc covers corpus-level law auditing (duplicate gate) | Ran the create-script neural+SimHash search ("law audit deontic checker": all matches < 0.45 relevance — keyword noise: daemon/survey/script-invoke); manually reviewed the genuinely related docs (contracts-as-code vertical, sprint plan, pkg-quality-ladder, v1-mission m-std-smt entry) | ✓ No coverage overlap; distinctions stated in Related Documents. The vertical's unshipped `examples/contracts/` showcase is complementary, not duplicated |
| V8 | Contract syntax: one `requires`/one `ensures` block per function, conditions comma-separated | Live: two separate `requires` blocks → `PAR_DUPLICATE_REQUIRES` / `PAR_DUPLICATE_ENSURES` with merge suggestion; fixed, re-verified | ✓ Confirmed (also matches `internal/parser/parser_contracts.go:29-32` duplicate-block comment) |
| V9 | swiss-law-audit facts cited (class counts, precision, methods) | Read the fetched source (github.com/mancap314/swiss-law-audit README) | ✓ As cited; their repo is MIT, Swiss legal texts public domain (URG Art. 5) — fixture material is license-safe |

## Future Work

- **Data-level SMT findings** — once `m-std-smt` lands, add a checker class that SMT-checks
  extracted fact sets against encoded rule patterns (the true "Lean `by decide`" equivalent for
  data), including unsat-core evidence in the `Finding` record
- **Deontic modality extension** — permission/prohibition reasoning as a `sunholo/deontic`
  major version or sibling package, with its own design doc and quorum
- **examples/contracts showcase** — the still-unshipped clause-4 docs flagship
  ([m-contracts-as-code-vertical](../v0_29_0/m-contracts-as-code-vertical.md)) could gain a
  `law-audit` cameo: corpus in, findings out, one `ailang verify` transcript
- **Statistical extrapolation** — Wilson-CI style corpus-level estimates (their `05c_wilson_grounded.py` role) once a precision audit exists

---

**Document created**: 2026-12-13
**Last updated**: 2026-12-13
