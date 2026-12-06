# M-EVAL-EXTERNAL-BENCHMARK-TESSERA: Third-Party Benchmark Assessment — scidonia/vericode-benchmark ("Tessera")

**Status**: Planned (assessment + recommendation; awaits human approval before any follow-on work)
**Target**: v1.1.0 (decision record; follow-on work, if approved, lands in the v1.1.0 eval cycle)
**Priority**: P2 (Low — the primary recommendation is *do not adopt now*; the cost of a wrong adoption is a wasted eval cycle and a misleading headline number)
**Estimated**: Assessment 0.5 day (this doc). Follow-on work, only if approved: methodology-harvest note into the `m-eval-frontier-discrimination` sprint ~0.5 day; a first-party Tessera-inspired benchmark (separate doc, if ever) ~2–3 days
**Dependencies**: None for the assessment. The methodology-harvest follow-on rides [m-eval-frontier-discrimination.md](m-eval-frontier-discrimination.md) (planned, v1.1.0)
**Routing lane**: Eval harness / benchmark curation — read-only analysis routed through design-doc-creator per the work-routing gate; nothing lands until a person approves

---

## Axiom Compliance

**Canonical reference:** [Design Axioms](/docs/references/axioms)

### Axiom Scoring

| Axiom | Score | Justification |
|-------|-------|---------------|
| A1: Determinism | +1 | The recommendation preserves the eval suite's deterministic, reproducible scoring; Tessera's own gate design (deterministic scheduler, frozen tapes, hash-frozen impls) is the pattern being harvested |
| A2: Replayability | +1 | The verdict explicitly rejects adopting a benchmark whose scoring machinery (remote-only Nix/formal toolchain, Cloud-worker transport) AILANG cannot replay locally — protecting "any third party can replay a run" (m-eval-trust-signals) |
| A3: Effect Legibility | 0 | No effect-system change |
| A4: Explicit Authority | 0 | No capability/authority change |
| A5: Bounded Verification | +1 | The harvested methodology (blind property gates calibrated against known mutants, public tests as lower bound never the score) directly strengthens AILANG's Z3-verified `contract_*` and `hidden_tests_dir` bounded-verification line |
| A6: Safe Concurrency | 0 | No concurrency change; Tessera itself is single-process cooperative |
| A7: Machines First | +1 | The assessment optimizes for what downstream agents can verify and trust (machine-checkable, replayable benchmarks) over a catchy external label |
| A8: Minimal Syntax | 0 | No language change |
| A9: Cost Visibility | +1 | Rejecting adoption avoids importing an ~hour-per-run, remote-worker-mandatory protocol into a suite whose standard runs cost <$0.25; the watch-list triggers make the future re-evaluation cost explicit |
| A10: Composability | 0 | Neutral |
| A11: Structured Failure | 0 | Neutral |
| A12: System Boundary | 0 | No boundary change |

**Net Score: +5** → **Decision: Proceed** (the assessment itself is complete; the recommendation it reaches is *no adoption now*, which is also a "proceed" — proceed with not adopting)

### Hard Violation Check

- [x] A1 (Determinism): No implicit nondeterminism introduced
- [x] A3 (Effects): No hidden side effects
- [x] A4 (Authority): No ambient access granted
- [x] A7 (Machines First): Not optimizing for human convenience over machine analysis

---

## Problem Statement

Mark asked (2026-12-04, coordinator task): *"Please see if this benchmark is suitable for a 3rd party benchmark for AILANG"* — referring to [scidonia/vericode-benchmark](https://github.com/scidonia/vericode-benchmark/) ("Tessera", fetched 2026-12-04).

**Current State:**

- AILANG has no third-party benchmark in the suite today. `benchmarks/` holds **101 first-party YAML specs** (`ls benchmarks/*.yml | wc -l` = 101), all authored in-house, tiered smoke/core/stretch/frontier/long-frontier/vision ([CURATION.md §1](../../../benchmarks/CURATION.md)). The one designed externally-recognisable anchor, HumanEval-164, is **planned but not landed** — `ls benchmarks/ | grep -i humaneval` is empty; it lives in [m-eval-trust-signals.md](m-eval-trust-signals.md), which also records the prior 2026-04-28 assessment of LinuxArena, Aider polyglot, MultiPL-E and SWE-bench as external options.
- `m-eval-trust-signals.md` states the actual requirement for a third-party benchmark: it exists to close a **provenance gap** — "an externally-recognisable comparable number" that "readers can anchor to something they already trust", running **in parallel** with, never replacing, the in-house suite. The in-house suite remains the primary signal; the third-party benchmark buys *external legibility*, not measurement quality.
- `m-eval-frontier-discrimination.md` (planned, same version) already commits to the in-house fix for top-end saturation: hidden adversarial test suites, brownfield/state-invariant tasks, zero format-ambiguity traps, tight step caps.

**Impact:**

- Choosing the wrong third-party benchmark is expensive in the one currency that matters: **credibility**. A third-party number only anchors claims if external readers already recognise and trust the benchmark. Adopting an unrecognised one produces the same in-house-provenance problem wearing a third-party costume — plus a maintenance obligation.
- The question is timely: the v1.1.0 eval cycle (`m-eval-frontier-discrimination`, `m-eval-trust-signals`) is where any third-party adoption would land, so a verdict is needed before that sprint is planned.

---

## What Tessera Is

Per the fetched repository ([source](https://github.com/scidonia/vericode-benchmark/), retrieved 2026-12-04):

- **Research question, not a language benchmark.** "Blind benchmark comparing Lean, TLA+, and raw Python on a hard concurrency problem" — it asks *"Does formal work produce a more correct executable program?"* The unit of study is the **development method**, not the language and not the model: all three arms **write Python** against the same fixed interface (`impl.py` frozen by hash after the session); the arms differ only in whether the arm's solver was also given a TLA+ specification (checked with TLC) or a machine-checked Lean 4 development.
- **One problem.** Tessera is a "deterministic, single-process two-phase commit protocol" over MVCC cells, a bounded lease-slot pool gating durable mutations, and crash/recovery across durable epochs, holding eight properties (decision agreement, durability + eventual application, cell-local visibility with prepared barrier, no phantom writes, bounded resolution, cross-epoch fencing, idempotent apply, commit completeness) under adversarial schedules.
- **Blind property gate.** The executable is scored by hidden adversarial tapes (C1–C3, T1–T5; 8/8 = "total correctness"); the public suite is "a lower bound, never the score". The gate is **calibrated against 13 deliberately-wrong mutants** — "a surviving mutant is a gate defect, not an arm result". Isolation is Docker `--network none` with a probe check that reference/gate/mutants/fixtures are unreadable.
- **Pilot status, stated honestly.** "one problem, one model, a small number of runs. Results are reported per run; no significance claim is made." Rounds 1–2 (18 runs, six per arm) are published as HTML infographics; round 3 (9 more runs) is "a separate tranche". The repo's own Threats-to-Validity section notes the runtime is cooperative (protocol logic, not memory-model races), visibility is deliberately cell-local, and "a formal artifact is evidence about a model and tested executions, not a refinement proof of the Python".
- **Maturity signals.** Apache-2.0; created 2026-12-03/04 (the entire history spans two days at fetch time); **0 stars, 0 forks, 0 watching, no releases, 1 contributor** (Gavin Mendel-Gleason — a known formal-methods figure, which is a quality signal for the *methodology*, not for community validation). Toolchain pinned only by `flake.nix`/`flake.lock` (Python 3.12.16, Lean 4.35.0, TLC 2.19, OpenJDK 21), with `lake build`/`tlc`/`nix build` **remote-only on a named Cloud worker** requiring `TESSERA_WORKER*`/`TESSERA_GCLOUD_REMOTE` env vars; "There is no local fallback."

---

## Goals

**Primary Goal:** Deliver a defensible, criteria-based verdict on whether scidonia/vericode-benchmark is suitable as a third-party benchmark for AILANG, with the reasoning and the re-evaluation triggers recorded so the question does not need re-litigating from scratch next cycle.

**Success Metrics:**

- Every criterion AILANG actually needs from a third-party benchmark is named, sourced from the existing eval-program docs (not invented ad hoc).
- Every claim about Tessera cites the fetched source; every claim about AILANG's own state carries a first-party check (Verification Log below).
- A human can approve or reject the recommendation by reading one table (the verdict matrix).
- The re-evaluation triggers are concrete enough that a future session can check them mechanically (stars/forks, second problem, round-3 aggregate, upstream language-arm interest).

---

## High-Impact Decisions

| Decision | Why High Impact | Chosen By | Deadline | Change Cost |
|----------|-----------------|-----------|----------|-------------|
| Adopt Tessera as the third-party benchmark in the v1.1.0 suite? | A wrong adoption burns an eval cycle, adds a Nix+remote-worker dependency, and publishes a number with no external recognition — the opposite of the provenance goal | **human** (Mark) | design | high |
| Contribute an AILANG arm upstream instead of forking? | Forking the harness to accept an AILANG `impl` destroys the comparability and the "blind third-party" property; upstream contribution preserves both — but is premature while the pilot is 2 days old | **human** (Mark), only after watch-list triggers fire | design | high |
| Harvest the gate methodology (mutant-calibrated hidden tapes, public-tests-as-lower-bound) into the `m-eval-frontier-discrimination` sprint? | It strengthens exactly the in-house work already planned; skipping it wastes the one unambiguously valuable thing in the repo | **agent** (may fold into the existing planned sprint as a design note; no new scope) | design | low |
| Build a first-party Tessera-*inspired* vision-tier benchmark? | Thematically the strongest fit for AILANG's identity (deterministic protocol, explicit state, crash/recovery), but it is new in-house scope, not third-party validation — must not be smuggled in under this request | **human** (Mark), separate doc if wanted | post-v1.1.0 | med |

### Design Freeze

Before any follow-on work begins, these must be resolved:

- [x] Verdict recorded: **not suitable for adoption today** (this doc; human ratifies or overrides)
- [ ] Mark approves or rejects the methodology-harvest note into `m-eval-frontier-discrimination` (low cost, agent-executable once approved)
- [ ] Mark decides whether a first-party Tessera-inspired benchmark is worth a separate design doc (default: not now)

---

## Solution Design

### Overview

This is an assessment doc: the "solution" is the verdict, its reasoning, and the (small) follow-on actions it proposes. The reasoning framework is the suitability matrix that any future third-party-benchmark candidate should also be scored against — derived from `m-eval-trust-signals.md` (provenance goal), `PROGRAM.md` §7 (eval strategy / what each comparison needs to hold constant) and `benchmarks/CURATION.md` (what the harness can actually run).

### Suitability Matrix

What AILANG needs from a third-party benchmark, and how Tessera scores (all Tessera facts from the [fetched source](https://github.com/scidonia/vericode-benchmark/)):

| # | Criterion (source) | Tessera | Verdict |
|---|---|---|---|
| 1 | **Externally recognisable** — the benchmark's entire value is that readers "already trust" it (`m-eval-trust-signals.md` Problem Statement) | 0 stars, 0 forks, no releases, 1 contributor, created 2026-12-03/04 — two days before fetch. Sole contributor is a credible formal-methods author, but there is no community validation | ❌ **Disqualifying today.** Adopting it buys zero provenance — the one thing a third-party benchmark exists to buy |
| 2 | **Measures something in AILANG's thesis** — language preference / agent uplift / harness comparison, each "same-identity, same-benchmarks" (`PROGRAM.md` §7) | Measures *development method* (raw vs TLA+ vs Lean-assisted), all arms writing Python. Neither the language nor the model is the variable; an AILANG-vs-Python A/B is not expressible in its design without redesigning the study | ❌ Wrong unit of study |
| 3 | **Runnable by our harness** — YAML spec, `expected_stdout` identical across languages, ≤30s exec budget, reference solution ≤20% of timeout (`CURATION.md` §3) | Drives a hash-frozen Python `impl.py` through its own deterministic scheduler/trace harness; scoring is a property gate over traces, not stdout. A run is an ~hour-scale agent task; formal builds are remote-only on a Cloud worker with "no local fallback" | ❌ Would be a `long-frontier`-class integration at best, with a foreign ops model (Nix + remote worker env vars) |
| 4 | **Statistical shape worth a headline** — enough problems/runs to be a stable comparable number (HumanEval-164 was chosen for 164 problems; `m-eval-trust-signals.md`) | One problem; 18 published runs (rounds 1–2), 9 more pending; README: "no significance claim is made" | ❌ A per-run anecdote, not an anchor number |
| 5 | **Comparable across languages without forking** — AILANG-vs-Python needs the same spec runnable in both (`CURATION.md` §1 sizing rule; MultiPL-E methodology in `m-eval-trust-signals.md` References) | The contract is a Python interface (`impl.py` + Python trace vocabulary in `spec/PROTOCOL.md`). An AILANG arm means porting the harness — at which point results are not comparable to the published arms and the artifact is a first-party fork, not a third-party benchmark | ❌ Adoption would be covert first-party work wearing the third-party label |
| 6 | **License + longevity** | Apache-2.0, pre-registered PLAN.md, honest threats-to-validity, pinned toolchain, mutant-calibrated gate — the *engineering* of the study is high quality | ✅ The one unambiguous strength |
| 7 | **Fills a gap the in-house suite doesn't** — the suite already measures hidden-test discrimination, contracts, agent uplift, cost (`m-eval-frontier-discrimination.md`, `CURATION.md`) | Its novel content (brownfield protocol implementation against a frozen spec, blind adversarial tapes, mutant-calibrated gate) is exactly the *pattern* the in-house frontier tier is already adopting — and the in-house version runs in our harness, on our budget | ➖ Pattern-valuable, instance-redundant |

**Net: 1✅ / 1➖ / 5❌.**

### Recommendation

1. **Do NOT adopt Tessera as a third-party benchmark now.** It fails the two load-bearing criteria: no external recognition (criterion 1 — the entire purpose of third-party adoption) and no way to run an AILANG-vs-Python comparison without forking the study into a first-party artifact (criteria 2, 5). The existing plan stands: HumanEval-164 (`m-eval-trust-signals.md`) remains the third-party anchor candidate; the in-house frontier tier (`m-eval-frontier-discrimination.md`) remains the discrimination signal.
2. **Harvest the methodology** (low cost, no new scope): when `m-eval-frontier-discrimination` is implemented, its hidden-test gates should adopt Tessera's two strongest ideas — **mutant calibration** (a gate that a known-broken implementation survives is a gate defect, so write 2–3 mutants per frontier benchmark and assert the hidden suite catches them) and **public-tests-are-a-lower-bound** (never expose the full scoring set in the prompt/workspace — already the plan's "hidden tests by default"). This is a design note for that sprint, not a new benchmark.
3. **Put Tessera on a watch-list with mechanical re-evaluation triggers.** Re-assess only when ≥2 of these hold, and route the re-assessment through this doc's matrix rather than re-deriving it:
   - Round 3 completes and the 27-run aggregate is published (the repo's own next milestone);
   - a **second problem** is added (the study stops being N=1);
   - external uptake: forks/stars/derivatives or independent re-runs by third parties;
   - upstream adds or invites **non-Python target arms** — the moment the fixed interface is no longer Python-only, the correct third-party route opens: **contribute an AILANG arm upstream** rather than fork, preserving blindness, comparability and shared gate cost.
4. **Optionally, later (separate doc, human-gated):** a first-party *Tessera-inspired* `vision`-tier benchmark — deterministic two-phase-commit-style protocol with crash/recovery, graded by property monitors over AILANG's execution traces — would showcase exactly AILANG's identity (explicit state threading, effect legibility, deterministic traces, Z3 contracts). No in-house benchmark currently models this shape (`grep -ril "two.phase\|mvcc" benchmarks/*.yml` → none). That is new in-house scope and is explicitly **not** part of this recommendation; it would need its own design doc and sprint.

### Implementation Plan

**Phase 1: Decision record** (~0.5 day — done in this doc)
- [x] Suitability matrix with sourced criteria
- [x] Recommendation + watch-list triggers
- [x] Verification Log (below)

**Phase 2: Upon human approval — methodology-harvest note** (~0.5 day)
- [ ] Add a "mutant calibration" subsection to `m-eval-frontier-discrimination.md`'s hidden-test guardrails (2–3 deliberate mutants per frontier benchmark; hidden suite must catch each; a surviving mutant is a gate defect, not a model result)
- [ ] Note the public-tests-lower-bound rule is already satisfied by that doc's "hidden tests by default" — cite Tessera as prior art, no code change

**Phase 3: Upon human approval and watch-list triggers — upstream-arm scoping** (only if triggers fire; separate doc)
- [ ] Assess an AILANG arm contribution upstream (interface port, trace-vocabulary binding, Docker isolation probe compatibility)

### Files to Modify/Create

**New files:**
- This document (the decision record). No other file changes are proposed for approval.

**Modified files (only in Phase 2, upon approval):**
- `design_docs/planned/v1_1_0/m-eval-frontier-discrimination.md` (+~15 LOC — mutant-calibration guardrail subsection + prior-art citation)

---

## Examples

### Example 1: Applying the matrix to the incumbent candidate

Scored the same way, HumanEval-164 (the `m-eval-trust-signals.md` candidate): criterion 1 ✅ (universally recognised), 2 ✅ (measures the model, language-agnostic by design), 3 ✅ (fits the YAML/expected_stdout harness; 164 small programs, seconds each), 4 ✅ (164 problems, stable headline), 5 ✅ (MultiPL-E translation methodology exists precisely for this), 6 ✅ (MIT, frozen), 7 ✅ (external legibility the in-house suite cannot manufacture). The contrast is the point: the same matrix that rejects Tessera accepts the incumbent — it is not a "reject everything external" matrix.

### Example 2: What mutant calibration looks like in-house

For `contract_sorted_merge` (a benchmark where every current flagship failure is a format trap — per `m-eval-frontier-discrimination.md`), a mutant m1 drops the last element of one input list and m2 emits `{…}` instead of `[…]`. The hidden suite must fail both mutants; if it passes either, the hidden tapes are too weak to discriminate skill from luck — fix the tapes *before* the next model panel spends money. This is Tessera's "a surviving mutant is a gate defect, not an arm result", transplanted.

---

## Success Criteria

- [ ] Verdict matrix covers all criteria with citations (Tessera claims → fetched source URL; AILANG claims → Verification Log)
- [ ] Recommendation is unambiguous and does not require adopting anything now
- [ ] Watch-list triggers are mechanical (countable facts, not judgements)
- [ ] No code, benchmark YAML, or CI change proposed without approval (this doc is the only artifact)
- [ ] Human (Mark) ratifies or overrides the verdict; the override, if any, is recorded here

## Testing Strategy

**Unit tests:** N/A — no code change proposed.

**Integration tests:** N/A for the same reason. Phase 2's mutant-calibration note, if approved and implemented inside the `m-eval-frontier-discrimination` sprint, gains its tests there (one test per mutant per benchmark).

**Manual testing:** Re-verify each watch-list trigger against the live repo when a future session asks "is Tessera ready yet": `gh api repos/scidonia/vericode-benchmark` (stars/forks), release/commit history (second problem, round-3 aggregate), issues/PRs (language-arm interest).

## Deferred Decisions

- Exact mutant set and count per frontier benchmark — the `m-eval-frontier-discrimination` implementer may choose (2–3 suggested)
- Where the watch-list lives durably (this doc vs a row in the v1-mission queue) — human at review may choose; default is this doc
- Whether the future first-party Tessera-inspired benchmark (if ever) uses stdout-matching or a trace-property gate — that is that doc's decision, not this one's

## Non-Goals

**Not in this feature:**
- Porting, forking, or vendoring any part of the Tessera harness — would forfeit the third-party property and import a remote-only ops model
- Replacing or delaying HumanEval-164 — Tessera is not a competitor to it on any criterion
- Any benchmark YAML, eval-harness code, or CI change in this cycle — the recommendation is *no adoption*; the only proposed edits are a design-note in another planned doc, gated on approval
- A general "third-party benchmark policy" — this doc's matrix may be reused, but formalising it into `CURATION.md` is out of scope

## Timeline

**Now** (0.5 day): this assessment — complete.
**Upon approval** (~0.5 day): Phase 2 design-note into `m-eval-frontier-discrimination.md`, riding that doc's existing sprint.
**Ongoing, zero cost**: watch-list triggers checked only when someone asks; next natural checkpoint is the v1.1.0 eval-cycle review.

**Total: ~1 day of effort, of which 0.5 is already spent on this doc.**

## Risks & Mitigations

| Risk | Impact | Mitigation |
|------|--------|-----------|
| Tessera later becomes influential and AILANG ignored it early | Med | The watch-list triggers are mechanical; the matrix is reusable, so re-assessment is a table-fill, not a study. The correct late-entry route (upstream AILANG arm) is already named |
| The verdict is read as "third-party benchmarks are useless" and the provenance gap persists | Med | Example 1 shows the matrix accepts HumanEval-164; the doc explicitly reaffirms the third-party anchor plan |
| Methodology-harvest is skipped as "nice-to-have" and the new frontier tapes ship uncalibrated | Med | The harvest is framed as a *gate-quality* requirement (mutant survival = gate defect), folded into a sprint that is already planned — not new scope |
| Tessera's pilot numbers (formal-methods arms vs raw) get quoted out of context in AILANG materials | Low | This doc records the study's own caveats (N=1, no significance claim, cooperative runtime, model-not-refinement) so future writers can cite them |

## Related Documents

**Planned (directly relevant — read before overriding this verdict):**
- [m-eval-trust-signals.md](m-eval-trust-signals.md) — the provenance-gap rationale for third-party benchmarks; the HumanEval-164 plan; the prior 2026-04-28 external-benchmark assessment (LinuxArena, Aider polyglot, MultiPL-E, SWE-bench)
- [m-eval-frontier-discrimination.md](m-eval-frontier-discrimination.md) — the in-house frontier-tier work this verdict defers discrimination signal to; the harvest target for Tessera's gate methodology
- [m-v1-benchmark-baseline-curation.md](../v1_0_0/m-v1-benchmark-baseline-curation.md) — the v1.0.0 baseline/curation context the v1.1.0 eval cycle builds on

**Governance:**
- [benchmarks/CURATION.md](../../../benchmarks/CURATION.md) — tier definitions, YAML authoring rules, sizing rule, rotation primitives; the constraints any adoptable benchmark must fit
- [design_docs/PROGRAM.md](../../../design_docs/PROGRAM.md) §7 — the eval strategy and which comparison is valid where
- [benchmarks/VISION_BENCHMARKS.md](../../../benchmarks/VISION_BENCHMARKS.md) — the vision-tier framing a first-party Tessera-inspired benchmark would live in

## References

- **Assessed artifact**: [scidonia/vericode-benchmark](https://github.com/scidonia/vericode-benchmark/) — "Blind benchmark comparing Lean, TLA+, and raw Python on a hard concurrency problem" (fetched 2026-12-04T17:30:15Z; Apache-2.0; all Tessera facts in this doc come from this fetch)
- [Design Axioms](/docs/references/axioms) — the 12 non-negotiable principles
- HumanEval (Chen et al., 2021) and MultiPL-E (Cassano et al., 2022) — the third-party anchor candidates, via `m-eval-trust-signals.md` References

## Verification Log

Skill hard-gate record. Every AILANG-side claim above was checked first-party in this working tree (v1.0.0-rc.4, branch `coordinator/task-2830b70e`):

| Claim | Check | Result |
|---|---|---|
| 101 benchmark YAMLs exist | `ls benchmarks/*.yml \| wc -l` | 101 |
| No HumanEval port has landed | `ls benchmarks/ \| grep -i humaneval` | empty |
| No prior coverage of Tessera/vericode anywhere in the repo | `grep -rin "tessera\|vericode" --include="*.md" --include="*.yml" --include="*.go"` | only this doc (created this session) → duplicate/coverage gate passed |
| Hidden-test machinery exists in the harness | `grep -rn "hidden_tests" internal/eval_harness/` | `internal/eval_harness/hidden_tests.go` (+ spec validation) — the in-house capability Tessera's gate pattern would extend |
| Tier gates are test-pinned | `grep -rn "TestAllBenchmarksHaveTierAndTags\|TestFilterBenchmarksByTier" internal/` | `internal/eval_harness/spec_test.go` |
| No in-house benchmark models a two-phase-commit/MVCC protocol | `grep -ril "two.phase\|mvcc" benchmarks/*.yml` | empty (the sole keyword hit, `events.yml`, is the dashboard suite-change event log, not a benchmark — read to confirm) |
| `m-eval-trust-signals.md` contains the provenance rationale + prior external-benchmark assessment | read, lines quoted | confirmed (Problem Statement; References "Prior conversation 2026-04-28: assessment of LinuxArena, Aider polyglot, MultiPL-E, SWE-bench") |
| `m-eval-frontier-discrimination.md` commits to hidden-tests-by-default for new frontier benchmarks; names the format-trap failures on `contract_sorted_merge` | read, quoted | confirmed |
| `PROGRAM.md` §7 defines the three eval stages and which comparison is valid where | read | confirmed |
| CURATION.md §1 tier table / §3 YAML + sizing rules (30s kill, ≤20% reference headroom) | read | confirmed |
| Tessera facts (arms write Python; 8 hidden tapes; 13 mutants; 0 stars/forks; 1 contributor; created 2026-12-03/04; 18 published runs; remote-only formal builds, "no local fallback"; cooperative runtime; "no significance claim") | fetched repository text, 2026-12-04 | cited per claim from [the source](https://github.com/scidonia/vericode-benchmark/) |
| AILANG *language-capability* claims | **none made** — this doc deliberately avoids asserting what AILANG can/cannot express; the only AILANG-implementation claim (criterion 3) is about the *harness*, verified above | n/a |

## Future Work

- Mutant-calibrated gate quality for every `frontier`-tier benchmark (Phase 2 above; rides `m-eval-frontier-discrimination`)
- Upstream AILANG arm for Tessera, if and when the watch-list triggers fire — contributing to their blindness and isolation model rather than forking it
- First-party Tessera-inspired `vision`-tier benchmark (deterministic protocol + crash/recovery + property monitors over traces) — separate design doc, human-gated, post-v1.1.0 candidate

---

**Document created**: 2026-12-04
**Last updated**: 2026-12-04
