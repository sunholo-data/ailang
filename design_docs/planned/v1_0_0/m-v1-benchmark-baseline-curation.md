# M-V1-BENCHMARK-BASELINE: Re-curate the Suite and Bank a v1.0.0 Anchor Without Paying for Known Results

**Status**: In progress. D1, D2 and D3 ruled by Mark on 2026-12-03; Phase 0 done; Phase 2 pilot done, rows 1–2 running. D3 ruled (option A: flagships in a separate frontier panel, no skip rule) after quorum rounds 1–2 blocked the skip rule. Requested by Mark on 2026-12-03, after the v1.0.0-rc.4 release. Nothing has been
spent under this doc beyond the $0.27 rehearsal in the Verification Log.
**Target**: v1.0.0. Phases 0–2 before the final tag; Phase 3 on the final tag; Phase 4 runs into v1.1.0.
**Priority**: P1
**Estimated**: Phase 0 is half a day, Phase 1 is 1.5 days, and Phases 2–3 are runs of about $10 plus subscription quota.
Phase 4 is scoped below (about 2 days of engineering, then runs).
**Dependencies**: none blocking. Builds on [M-EVAL-AILANG-ADVANTAGE](../v0_55_0/m-eval-ailang-advantage-program.md),
which owns the headline KPI. This doc owns *the suite and the anchor run*, not the KPI.
**Routing lane**: the eval harness and benchmark curation. Language losses found by the runs go to the
AILANG-fix lane as their own docs (PROGRAM.md §4).
**Quorum trigger**: #1 (design-freeze items D1–D6), #3 (an additive history-entry flag; no result-row
change after round 1) and #4 (Phase 4 rests on third-party licences and dataset claims). See [Quorum](#quorum).

## Why this exists

The eval moved from per-release baselines to a **rolling bank** because a full baseline per release
cost $98–135 and releases sped up. The rolling bank was AILANG-only by design while the language moved.
v1.0.0 is the first point where the language stops moving for a while, so it is the right place for one
**anchor**: a pinned, reproducible measurement that later releases can be compared against.

Two things stop us from simply running the old post-release baseline:

1. **Saturation.** Most of the suite returns results we already know. Paying for them buys nothing.
2. **The curation rules cannot fire under a rolling bank.** CURATION.md §5 promotes and demotes on
   "N consecutive baselines". There has been no baseline since v0.32.0 (2026-08-04), so there has been no
   curation cycle since then, and the tiers have drifted away from their definitions.

## Axiom Compliance

**Canonical reference:** [Design Axioms](/docs/references/axioms)

This is an evaluation and curation change. It touches no language semantics.

### Axiom Scoring

| Axiom | Score | Justification |
|-------|-------|---------------|
| A1: Determinism | +1 | The anchor is pinned to a manifest (binary commit, prompt hash, benchmark list), so it can be reproduced |
| A2: Replayability | 0 | No change to traces |
| A3: Effect Legibility | 0 | No language change |
| A4: Explicit Authority | 0 | No language change |
| A5: Bounded Verification | 0 | The Dafny-derived contract pack in Phase 4 would measure it, but this doc adds nothing to the language |
| A6: Safe Concurrency | 0 | No change |
| A7: Machines First | +1 | It measures whether models write the language well, and weak models are where the signal is |
| A8: Minimal Syntax | 0 | No change |
| A9: Cost Visibility | +1 | Every number in the anchor comes from a run on the pinned binary; nothing is carried forward or assumed, and spend is reported per band |
| A10: Composability | 0 | No change |
| A11: Structured Failure | 0 | No change |
| A12: System Boundary | 0 | No change |

**Net Score: +3** → **Decision: Move forward**

### Hard Violation Check

- [x] A1 (Determinism): no implicit nondeterminism introduced
- [x] A3 (Effects): no hidden side effects
- [x] A4 (Authority): no ambient access granted
- [x] A7 (Machines First): not optimizing for human convenience over machine analysis

## Problem Statement

**Current state** (every number is from the Verification Log):

| Tier | YAML count | What the rolling bank shows (AILANG) | Signal today |
|---|---|---|---|
| smoke | 23 | 100% on every model that ran them, 7–8 models each, all rated Trivial (V2) | None, as intended. It is a regression check |
| core | 25 | 18 core benchmarks pass 100% on 16–17 models in standard mode **and** in agent mode (V2, V3); only `mlfq_scheduler_hidden`, `regex_backtrack_captures`, `hm_type_infer` and `explicit_dataflow_ssa` are below 85% | Almost none. Yet it is the headline tier, defined as 70–95% |
| stretch | 28 | 1–7 runs each, mostly from 3 models (V2) | **Unknown.** This is where a run buys information |
| frontier | 5 | 3 of the 5 are now passed by every current flagship in standard mode (V4) | The defining property has lapsed for 3 benchmarks |
| long-frontier | 4 | Attended only, by design | Unchanged |
| vision / experimental | 9 / 6 | 1 run each | Unmeasured |

- **Python is almost unmeasured in the rolling bank:** 0–4 runs per benchmark (V2). The
  AILANG-vs-Python comparison, which is the program's thesis, has no current data.
- **The confidence selector ignores tier and model band** (V5). It skips the Trivial band and long-frontier,
  then picks the benchmarks rated closest to the *median* model. So the stage-1 rehearsal included 2
  smoke benchmarks, and it aimed at the median model when the signal is in the weak ones.
- **Strong models give little signal.** The advantage program's Phase 0 measured it: Haiku passed
  3/18 in AILANG against 13/18 in Python, while Opus and Sol were near parity and failed mostly on budget caps.
  Mark (2026-12-03): "it's hard to get signal for top models, more value for weaker ones vs python."
- **One run per cell is noisy.** Of the 12 cells GLM 5.3 Flash had passed once before, 3 failed on rc.4 (V7).
  Of 2 suspected rc.4 regressions, a 3-trial rerun showed 1/3 and 2/3: noise, not regressions (V8).
- **Language strictness moved at rc.3.** `MOD017` (top-level expressions in a module with imports) and
  `TC_UNBOUND_TYPE_001` landed in rc.3 (V9). One rc.4 failure was MOD017 on code the earlier binaries
  accepted, so pre-rc.3 rolling results are not comparable cell for cell.

**Impact:** the headline core number cannot move, curation has stopped, and an anchor run that
followed the old post-release recipe would spend most of its budget re-confirming known passes.

## Goals

**Primary goal:** bank a v1.0.0 anchor that measures AILANG against Python where the signal is (weak and
mid models, non-saturated benchmarks), with flagships measured only where they still fail (a separate frontier panel).

**Success metrics:**
- The tiers match their CURATION.md definitions again: core lands in the 70–95% band for the weak band of models.
- The anchor costs under $16 metered, plus subscription quota for agent mode.
- Every result row in the anchor was measured on the pinned binary, and the per-model table contains
  only fully measured bands (weak and mid); flagship numbers appear only in the frontier panel.
- At least one third-party benchmark is piloted, so a published per-language baseline sits beside ours.

## High-Impact Decisions

| Decision | Why High Impact | Chosen By | Deadline | Change Cost |
|----------|-----------------|-----------|----------|-------------|
| D1: Judge saturation **per model band** (weak / mid / flagship), not across all models | A benchmark every flagship passes can still separate weak models. This is what stops us paying flagships for known passes without throwing away weak-model signal | human | design | med |
| D2: Replace "N consecutive baselines" in CURATION.md §5 with a **rolling-window evidence rule**: ≥ k runs over ≥ m models of the band, on versions at or after the last comparability boundary (rc.3, V9) | Without it the promotion and demotion rules can never fire again | human | design | med |
| D3: **Flagships go in a separate frontier panel** (ruled: option A, Mark 2026-12-03). The anchor's per-model table and its `latest.json` entry cover the weak and mid bands, fully measured. Flagships run the frontier tier only, in their own directory and report, never merged into per-model aggregates. No skip rule and no monotonicity premise (quorum rounds 1–2) | Decides what v1.0.0 reports for flagships | human | design | med |
| D4: Anchor scope: AILANG + Python, standard mode for all bands, **agent mode on subscription lanes for the weak/mid band only**. Other languages wait for budget | Fixes what the v1.0.0 number means | human | design | med |
| D5: Approve the tier moves listed in [Proposed tier moves](#proposed-tier-moves), including the **flagship roster** they rely on | Moves the headline number. It needs `events.yml` entries and re-centred tier tests | human | design | med |
| D6: Third-party pilot order: PyLang + EsoLang-Bench drop-ins first, then the MultiPL-E translator | Licences and engineering cost differ. PyLang is CC-BY-NC | human | Phase 4 | low |
| D7 (**ruled 2026-12-03: rc.4**, V21): Run Phases 2–3 on rc.4 or the final tag | If v1.0.0 changes no prompt or language behaviour after rc.4, rc.4 cells carry over with their binary commit recorded | human | Phase 2 | low |

### Design Freeze

- [x] D1: per-band saturation (ruled 2026-12-03, CURATION.md §5)
- [x] D2: rolling-window rule, k = 3 runs, m = 2 models per band (ruled 2026-12-03, CURATION.md §5)
- [x] D3: flagships in a separate frontier panel (option A, ruled 2026-12-03)
- [ ] D5: tier moves and flagship roster

## Solution Design

### Overview

Four moves, in order of cost:

1. **Re-curate (free).** Apply the existing rules to the data we have, judged per band, and update the
   rules so they can fire under rolling (Phase 0).
2. **Pin the anchor (cheap engineering).** A manifest that records what was run on which binary,
   and a selector that respects tier and band (Phase 1).
3. **Run only the cells that are unknown (about $10).** The weak and mid bands on everything that is not
   smoke; flagships on the frontier tier only (Phases 2–3).
4. **Add signal from outside (Phase 4).** Third-party benchmarks that already measure "a language
   the model has not seen, docs in the prompt", with published baselines.

### Model bands

| Band | Models (current registry ids) | Role |
|---|---|---|
| weak | `or-glm-5-3-flash`, `or-deepseek-v4-1-flash`, `claude-haiku-5-5`, `gpt6-luna` | **Primary signal.** AILANG vs Python gap, learnability |
| mid | `gemini-3-8-flash`, `claude-sonnet-5-5`, `or-glm-5-3` | Confirms weak-band findings; the decision rule's second arm |
| flagship | `claude-opus-5-5`, `gpt6-sol`, `gemini-4-argon`, `claude-fable-5-1` | Frontier panel only, reported separately; the rolling bank stays their regression guard elsewhere |

The roster is part of D5. Anthropic, OpenAI and Google models use their direct lanes, never OpenRouter
(`.claude/rules/eval.md`). Gemini 3.8 Flash doubles in price on 2027-01-01, so its rows should run in December.

### Policy changes to `benchmarks/CURATION.md`

1. **§4 cadence.** "Every release" becomes: the rolling bank feeds a curation review at each minor release.
   Anchors are occasional, and v1.0.0 is the first.
2. **§5 evidence.** Every "N consecutive baselines" becomes the D2 rolling-window rule, evaluated **per band**.
   The 4-dimension demotion rule stays. A dimension with no data still blocks demotion.
3. **§5 frontier.** "Every frontier model passes" names the flagship roster above, so the rule can be checked mechanically.
4. **New §5a, anchors.** An anchor is a pinned, fully measured run of the weak and mid bands over every
   non-smoke, non-long-frontier tier, plus a separate flagship frontier panel. Nothing in an anchor is
   carried forward from earlier runs.
5. **New §5b, comparability boundaries.** Records rc.3 (MOD017, TC_UNBOUND_TYPE_001) as a boundary and
   says how to record the next one, alongside the existing local-model boundaries.

### Proposed tier moves

**Candidates, not moves (quorum round 3).** The evidence below is pre-rc.3 rolling data, which §5b
declares non-comparable. It selects candidates only. A move is applied in Phase 2b, once in-window
(rc.3+) runs from the pilot, the anchor and the frontier panel meet the D2 rule, with 3-trial
confirmations for the cells that decide it. Each candidate cites the pre-boundary row that nominated it.

| Benchmark | Move | Evidence |
|---|---|---|
| `contract_rle_roundtrip` | frontier → stretch | Every flagship passes in standard mode (V4). It still separates the weak band: GLM Flash 0/4, DeepSeek 0/3 |
| `contract_sorted_merge` | frontier → stretch | Every flagship passes (V4); the weak band fails often |
| `ssa_constant_fold` | frontier → stretch | Every flagship passes (V4) |
| `mlfq_scheduler_hidden` | core → frontier | GPT-6 Sol 1/3 and Opus 2/3 (V4); core pass 50% (V2) |
| `api_call_json`, `ast_patch_roundtrip`, `cli_args`, `contract_bst_validate`, `contract_leap_year`, `contract_roman_numeral`, `effect_composition`, `error_handling` | core → smoke **candidates** | 100% standard and agent on 16–17 models, including the weak band (V2, V3). Python ≥ 95% is still required by §5: confirmed by the Phase 2 weak-band Python cells, then moved |
| `red_black_tree`, `typed_refusal` | vision → stretch | ≥ 30% AILANG (the §5 threshold): passed by 2 models including GLM Flash on rc.4 (V6) |
| `no_runtime_crashes_option`, `exhaustive_pattern_matching`, `effect_pure_separation` | vision → stretch **candidates** | 1 run each at 100%; one more weak-band run in Phase 2 settles them |

Not moved: the stretch benchmarks whose standard and agent results disagree (for example
`contract_matrix_determinant`, 33% standard against 100% agent) stay in stretch, as §5 requires, until the anchor
gives them enough runs. `docx_reimplement` and `markdown_reimplement` stay frontier (0% standard).

If the frontier candidates are confirmed, frontier holds 3 benchmarks. Phase 4 and the advantage program's held-out AetherCode
problems are where new frontier candidates come from.

Every move updates `TestAllBenchmarksHaveTierAndTags` and `TestFilterBenchmarksByTier` (V10) with a dated
note and adds a `taxonomy` entry to `benchmarks/events.yml`.

### Anchor run plan

Each row is `--benchmarks` over the tier's **post-move** list, one trial per cell, plus 3-trial
confirmations only for cells that would trigger a tier move (V7 shows one run is not enough for a decision).

| Rows | Mode | Bands | Langs | Runs (approx.) | Cost |
|---|---|---|---|---|---|
| core + stretch + frontier + new stretch | standard | weak (4 models) | AILANG, Python | ~480, less the 58 already run on rc.4 | ~$2 |
| same | standard | mid (3 models) | AILANG, Python | ~370, all measured | ~$9–11 (GLM 5.3 ~$5, Sonnet 5.5 ~$3.5, Gemini 3.8 Flash ~$2.5; scaled from V16's measured $/run) |
| stretch + frontier | agent, subscription lanes | weak/mid: Haiku 5.5 (claude CLI), GLM Flash (pi), Sonnet 5.5 | AILANG, Python | ~200 | quota + under $1 metered |
| the **frontier panel**: `contract_rle_roundtrip`, `contract_sorted_merge`, `ssa_constant_fold` + `mlfq_scheduler_hidden` (candidate) | standard | flagship (4) | AILANG, Python | 32 | ~$4 |
| frontier panel: `docx_reimplement`, `markdown_reimplement` (need an agent workspace; standard mode skips them, V16) | agent, subscription lanes | flagship (claude CLI, codex) | AILANG | 8 | quota |
| every other tier, flagship band | — | — | — | 0: not part of the anchor | $0 |
| smoke, long-frontier | — | — | — | 0 | $0 |

**Total: about $15–18 metered** (the old full-baseline recipe cost $98–135). The stage-1 run on rc.4
($0.23, V6) is reused as the GLM Flash rows if D7 accepts rc.4.

**Reporting.** The v1.0.0 `latest.json` entry is built from `eval_results/baselines/v1.0.0/` (weak +
mid only). The frontier panel lives in the sibling directory `eval_results/baselines/v1.0.0-frontier/`
and is reported with `eval-elo` and a markdown table in the anchor README. It is never passed to
`eval-report`, so no per-model aggregate mixes a flagship's hardest-cells-only rate with the fully
measured bands (quorum round 2, objection a).

**Pilot first (Mark, 2026-12-03).** Phase 2 starts with two weak-band models, GLM 5.3 Flash and Claude
Haiku 5.5, over the whole run set. It checks Python coverage per benchmark, cost per run, and harness
errors before the remaining weak and mid models run.

**Agent-mode guard.** A published study found frontier agents writing a *Python generator* that emits the
target language (survey item [36]). For agent rows, the anchor records whether the final artifact was
written directly. A cheap check: the transcript's last write is an `.ail` file that is not produced by a
script run.

### Third-party benchmarks (Phase 4)

From a web survey on 2026-12-03 (sources in [Verification Log](#verification-log) V13; licences and sizes
are **pending verification** before adoption):

| Benchmark | Why it fits | Port effort | Verdict |
|---|---|---|---|
| **PyLang** (Amazon) | Measures an unseen language with its spec in the prompt, against Python: the AILANG situation. Stdin/stdout. Published anchor: Sonnet 4.5 at 58% PyLang vs 87.5% Python | Near zero. The I/O cases run as AILANG stdin cases | Pilot first. **CC-BY-NC: eval only, never in the fine-tune mix** |
| **EsoLang-Bench** | Docs in the prompt, 80 problems × 6 I/O tests, stdin/stdout. Best model 3.8% on esolangs | Near zero | Pilot first, as a learnability floor |
| **MultiPL-E** (MIT) | HumanEval/MBPP in 24 languages via per-language translators. Published baselines for Haskell, OCaml, Racket, Gleam and MoonBit sit beside ours | ~200-line `humaneval_to_ail.py` plus an eval script. Type mapping for dict, Optional and tuples is the hard part | Adopt. It is also the natural implementation of [m-eval-trust-signals](../v1_1_0/m-eval-trust-signals.md)'s HumanEval-164 port, so that doc should switch to it rather than hand-port |
| **McEval-Hard** | 227 harder tasks; 0–1% for languages the model has not seen | Through the MultiPL-E pipeline | Adapt subset, after MultiPL-E |
| **LiveCodeBench** stdin subset | Dated problems against contamination, stdin/stdout | Low | Later, for frontier candidates |
| Dafny-derived vericoding specs | Contracts verified by an SMT solver, the closest to `requires`/`ensures` + Z3 | Spec translation | Later; belongs to a contracts doc |
| SWE-bench (all variants), Terminal-Bench, ProgramBench, BigCodeBench, ClassEval | Measure repo navigation, Python libraries or OOP, not the language | — | Unsuitable |

This also settles [m-programbench-gap-probe](../../deferred/m-programbench-gap-probe.md) (deferred): the
survey rates ProgramBench unsuitable (whole-program rebuilds such as FFmpeg; 0 tasks fully solved).
The three `programbench_probe_*` experimental benchmarks are trivial CLIs and get no anchor runs.

### Architecture

**Components:**
1. **Manifest** `eval_results/baselines/v1.0.0.manifest.json`, a sibling file outside every result
   directory, so no result walker can ingest it: binary commit, prompt hash, stdlib source, band roster,
   per-tier benchmark list, modes, trials and the comparability boundary.
2. **No change to the result-row schema.** Result directories contain only rows `eval-suite` measured;
   the frontier panel is a separate directory.
3. **History flag** in `latest.json` `history[]`: an additive, `omitempty` `rerun` boolean on
   `HistoryEntry`. False for the v0.54.x relabels, true for anchors, so the dashboard can stop presenting
   relabels as reruns.
4. **Selector**: `--benchmarks-by-confidence` takes `--tier` as a filter and `--band weak|mid|flagship`, and ranks
   around the band's median, not the global one.

### Conflict Surface

Every consumer of banked results, and what this design does to it:

| Consumer | Reads | Effect |
|---|---|---|
| `ailang eval-elo` (rating fit, `--persist` to the observatory DB) | result rows in a directory | None: no synthetic rows exist |
| `--benchmarks-by-confidence` | observatory ratings DB | Gains `--tier`/`--band`; fit inputs unchanged |
| `ailang eval-report` → `latest.json` (pass rates, `cost_usd`, tiers, `benchmarkEvidence`) | result rows | None for aggregates: the anchor's input directory holds only fully measured weak and mid bands, and the frontier panel is never passed to it. `HistoryEntry` gains an additive `rerun` field |
| Cost-per-success KPI ([M-COST-PER-SUCCESS-KPI](../../implemented/v1_0_0/m-cost-per-success-kpi.md)) | its frozen cohort `eval_results/baseline_v1_0/` | None: a separate directory, not touched |
| Headline KPI ([M-EVAL-AILANG-ADVANTAGE](../v0_55_0/m-eval-ailang-advantage-program.md)) | its own cohorts and `eval-paired` | None |
| Dashboard (`docs/src/components/BenchmarkPerformance/{OverallTrends,HistoryAccess}.jsx`, `BenchmarkDashboard/*`) | `latest.json` | Unknown JSON fields are ignored by these readers; showing the `rerun` label is optional follow-up |
| `eval_analysis` exporters (`export_json*.go`, `sweet_spot*.go`) | result rows | None |

Programs that must still work: `ailang eval-report eval_results/baselines/v0.32.0 v0.32.0 --format=json`
reproduces the existing v0.32.0 history entry byte-for-byte apart from the absent `rerun` field;
`ailang eval-elo eval_results/rotation/cloud-rolling --json` output is unchanged.

### Implementation Plan

**Phase 0: re-curate (no spend, ~half a day)**
- [x] Update CURATION.md §4, §5, §5a and §5b as above (2026-12-03)
- [x] Refresh the model roster in `.claude/skills/post-release/SKILL.md` to the band table (pointer to CURATION.md §5; the skill file is at its line cap)

**Phase 1: tooling (~1.5 days)**
- [ ] Manifest writer: records binary, prompt hash, roster, per-tier lists and boundary into the sibling `v1.0.0.manifest.json` (`tools/` script; the CLI budget favours a script)
- [ ] `rerun` flag (additive, `omitempty`) in `eval-report` history entries
- [ ] Selector: `--tier` filter + `--band` median
- [ ] Unit tests: TST-V1B-01 (the anchor's `eval-report` input contains no flagship rows), TST-V1B-02 (selector honours the `--tier` filter, so smoke is excluded), TST-V1B-03 (history `rerun` round-trips and is absent when unset), TST-V1B-04 (`eval-elo` and `eval-report` output for `v1.0.0/` is identical with and without the sibling manifest present)

**Phase 2: weak/mid anchor rows (~$6 + quota)**
- [ ] Pilot: GLM 5.3 Flash + Claude Haiku 5.5, row 1's benchmark set, standard mode, AILANG + Python; review coverage, cost per run and `error_category` before continuing
- [ ] Rows 1–3 of the run plan on the D7 binary, scratch binary first on PATH with its own stdlib
- [ ] Error-category triage before any conclusion (`error_category` first; `api_error` means cause unknown)

**Phase 2b: apply confirmed tier moves (no spend beyond confirmations)**
- [ ] For each D5 candidate, check the in-window evidence against D2 (≥ 3 runs over ≥ 2 models of the band, rc.3+); run 3-trial confirmations for the deciding cells
- [ ] Apply only confirmed moves; re-centre both tier tests with a dated note; add the `events.yml` `taxonomy` entry
- [ ] Unconfirmed candidates stay where they are and are listed in the anchor README

**Phase 3: frontier panel (~$6, final tag)**
- [ ] Row 4 of the run plan into `eval_results/baselines/v1.0.0-frontier/`; `eval-elo` + README table; then `eval-report` the weak/mid anchor with `rerun: true`
- [ ] If any frontier-panel benchmark is now passed by every flagship, it is a §5 demotion candidate for the next curation review

**Phase 4: third-party pilot (into v1.1.0)**
- [x] Verify licences and sizes for PyLang and EsoLang-Bench from their repos (V13, verified 2026-12-03)
- [x] Pilot 20 problems from each on the weak band, AILANG and Python (~$1). Done 2026-12-03 ($0.04), then the
  full sets: 251 PyLang Codeforces + 80 EsoLang problems, 6 models, 4,292 runs, $31; plus a no-teaching-prompt
  probe of training-data exposure. Published at docs/benchmarks/third-party; tools in `tools/thirdparty-bench/`
- [ ] MultiPL-E translator, coordinated with m-eval-trust-signals

### Files to Modify/Create

**New files:**
- `eval_results/baselines/v1.0.0.manifest.json`, the anchor manifest (sibling of the result dirs)
- `tools/eval-anchor-manifest.sh` (or Python under `tools/`), writes the manifest (~100 LOC)

**Modified files:**
- `benchmarks/CURATION.md`, policy changes
- `benchmarks/*.yml`, the tier moves (YAML comments carry the evidence row)
- `benchmarks/events.yml`, the taxonomy event
- `internal/eval_harness/spec_test.go`, `cmd/ailang/eval_suite_flags_test.go`, re-centred tier counts
- `cmd/ailang/eval_confidence.go`, tier filter and band median (~60 LOC)
- `internal/eval_analysis/types.go` `HistoryEntry`, the additive `rerun` field (~10 LOC + test)
- `.claude/skills/post-release/SKILL.md`, the roster

## Examples

**Before:** `ailang eval-suite --benchmarks-by-confidence auto` picks 30 benchmarks around the median
model, including smoke ones; a flagship then pays to re-pass `cli_args`.

**After:**
```bash
ailang eval-suite --benchmarks-by-confidence auto --tier core,stretch,frontier --band weak \
  --models or-glm-5-3-flash,or-deepseek-v4-1-flash,claude-haiku-5-5,gpt6-luna \
  --langs ailang,python --budget-usd 3 --output eval_results/baselines/v1.0.0/weak
ailang eval-suite --tier frontier --models claude-opus-5-5,gpt6-sol,gemini-4-argon,claude-fable-5-1 \
  --langs ailang,python --budget-usd 4 --output eval_results/baselines/v1.0.0-frontier
```
No flagship pays to re-pass `cli_args`, and no flagship number is mixed into the per-model table.

## Success Criteria

- [ ] Every D5 move is applied with its evidence row, the two tier tests pass, and `events.yml` has the entry
- [ ] TST-V1B-01 to TST-V1B-04 pass
- [ ] The anchor manifest exists; every result row in `eval_results/baselines/v1.0.0/` and `v1.0.0-frontier/` was measured on the manifest binary, and `v1.0.0/` holds no flagship rows
- [ ] Metered spend for Phases 2–3 is under $16 (from the banked `cost_usd`, plus the OpenRouter key counter)
- [ ] `latest.json` carries the anchor with `rerun: true`, and the v0.54.x entries carry `rerun: false`
- [ ] Core lands in 70–95% AILANG for the weak band after the moves; if not, the doc records why

## Testing Strategy

**Unit tests:** TST-V1B-01..03 above; tier-count tests re-centred.
**Integration:** a dry-run of each anchor row shows the planned run count and no smoke benchmarks.
**Manual:** check the v1.0.0 `latest.json` entry lists no flagship model; spot-check agent transcripts for generator-written AILANG.

## Deferred Decisions

- Exact k and m for D2 if the human approves the rule but not the numbers: agent may propose, human ratifies.
- Whether the manifest writer is a flag or a script: agent may choose (CLI budget favours a script).
- Which 20 problems per third-party pilot: agent may choose, stratified by the benchmark's own difficulty tiers.

## Non-Goals

- **Other languages in the anchor** (Go, JavaScript, MoonBit, Aver are registered): they wait for budget, per Mark.
- **Changing the headline KPI**: owned by M-EVAL-AILANG-ADVANTAGE.
- **Fixing the losses the anchor finds**: each goes to the AILANG-fix lane as its own doc.
- **Training on third-party data**: PyLang is CC-BY-NC; the fine-tune pipeline must exclude its transcripts.

## Risks & Mitigations

| Risk | Impact | Mitigation |
|------|--------|-----------|
| Flagship numbers are missing from the headline table | Low | Intended (option A): strong models give little signal (advantage program Phase 0). The frontier panel and the rolling bank still report them, labelled as such |
| Frontier-panel rows leak into an aggregate | Med | Separate directory, never an `eval-report` input; TST-V1B-01 |
| Single-run noise drives a tier move | Med | Moves require the D2 window *and* a 3-trial confirmation (V7, V8) |
| rc.3 strictness makes pre-boundary data look like a regression | Med | §5b boundary; the window starts at rc.3 |
| Third-party licence misread | Med | Phase 4's first task verifies each licence from the source repo; NC data stays out of training |
| Agent rows game the language via a generator script | Low | Transcript check on agent rows |
| A provider silently runs on the wrong credential and banks every row as `api_error` | Med | Load `~/.config/ailang/secrets.env` for every row, and run a 1-benchmark probe per provider before each row (V16: 121 wasted Haiku rows) |
| Spend overshoot | Low | Hard `--budget-usd` per row; quote runs × ~25k input tokens before each row |

## Verification Log

| # | Claim | How checked | Result |
|---|---|---|---|
| V1 | Tier counts: smoke 23, core 25, stretch 28, frontier 5, long-frontier 4, experimental 6, vision 9 | `grep '^tier:' benchmarks/*.yml` | Confirmed; 1 YAML has no tier and defaults to core |
| V2 | Per-tier pass rates and run counts in the rolling bank | `ailang eval-elo eval_results/rotation/cloud-rolling --json` + run counts from the result files | Confirmed (smoke 100%, core 18/25 at 100%, Python 0–4 runs per benchmark) |
| V3 | Core is 100% in agent mode too | Same fit, agent mode | Confirmed for the 8 smoke candidates |
| V4 | Every current flagship passes rle/sorted_merge/ssa in standard mode | Per-model cells from the rolling bank | Confirmed: Opus 5.5, Argon, Sol, Fable 5.1 all pass all three |
| V5 | Selector ignores tier (except long-frontier) and uses the global median | Read `cmd/ailang/eval_confidence.go:25` | Confirmed |
| V6 | Stage-1 rehearsal on rc.4: GLM 5.3 Flash, 29 benchmarks | `eval_results/v1_0_0_rc4_stage1/` | AILANG 21/29, Python 20/29, $0.23, all rows on v1.0.0-rc.4 |
| V7 | One run per cell is noisy | Rolling single passes vs rc.4 outcome for GLM Flash | 3 of 12 single passes failed on rc.4 |
| V8 | The 2 suspected rc.4 regressions are noise | 3 trials each (`eval_results/v1_0_0_rc4_regcheck/`, $0.04) | `state_machine_vending` 2/3, `intent_annotated_solver` 1/3, both model errors |
| V9 | MOD017 landed in rc.3 | `git log -S MOD017`: commit 0e913c431 (2026-12-01), first tag v1.0.0-rc.3 | Confirmed |
| V10 | The two tier-pinning tests exist | `spec_test.go:335`, `eval_suite_flags_test.go:52` | Confirmed |
| V11 | Registered harness languages: ailang, python, go, javascript, moonbit, aver | `ls internal/eval_harness/langreg/` | Confirmed |
| V12 | No release baseline since v0.32.0 | `ls eval_results/baselines/` | Confirmed |
| V14 | (Historical; no longer load-bearing after the D3 ruling.) Weak-band passes predicted flagship passes in standard mode | Rolling bank, standard mode: cells where ≥ 2 weak-band models ran and all passed, then every flagship run on the same cell | **0 of 106** flagship runs failed across 43 cells. Weak → mid: 6 of 156 failed, all `gemini-3-8-flash` `runtime_error` on smoke benchmarks at v0.34.0, and the two inspected were harness noise (an execution timeout; observatory log lines in stderr). The mid band therefore stays fully measured |
| V15 | Consumers of result rows and history entries | `grep 'json:"history'` → `internal/eval_analysis/types.go:317`; `cost_usd` readers in `internal/eval_analysis/export*.go`, `sweet_spot*.go`; dashboard readers under `docs/src/components/BenchmarkPerformance/` and `BenchmarkDashboard/` | Confirmed; listed in the Conflict Surface |
| V16 | Two-model pilot on rc.4 (2026-12-03): GLM 5.3 Flash + Claude Haiku 5.5, 64 benchmarks (core, stretch, frontier, 5 vision candidates), standard, AILANG + Python | `eval_results/v1_0_0_rc4_pilot/` (GLM) and `..._pilot_haiku/` (Haiku), all rows `v1.0.0-rc.4`; $0.69 | GLM Flash: core AILANG 21/25 vs Python 21/24, stretch 22/28 vs 19/28, frontier 1/3 vs 0/3. Haiku 5.5: core 25/25 vs 22/24, stretch 26/28 vs 23/28, frontier 1/3 vs 1/3. Core sits at 84% for GLM Flash, inside the 70–95% band, so it is **not** saturated for the weak band (supports D1). `docx_reimplement` and `markdown_reimplement` are skipped in standard mode (agent workspace required). `contract_leap_year` has no Python. $/run: GLM AILANG $0.0078 vs Python $0.0012 (no prompt caching on that route); Haiku $0.0014 vs $0.0007 (cached). The first Haiku attempt failed 121/121 as `api_error` 429: `ANTHROPIC_API_KEY` was unset, and the credential resolver fell back to the Claude Code OAuth token, which the direct API refuses. Re-run with `~/.config/ailang/secrets.env` loaded |
| V17 | Paired AILANG-vs-Python reading of the pilot (2026-12-03): for each (model, benchmark) with both languages, which language passed | `eval_results/v1_0_0_rc4_pilot{,_haiku}/`; scratch `discord.py` | GLM Flash: both pass 36, AILANG-only 11, Python-only 7, both fail 6. Haiku 5.5: 50 / 5 / 1 / 4. One trial each, so the per-cell split is not significant (sign test p ≈ 0.5 and 0.2). Of the 8 Python-only cells, **2 are AILANG-specific** (GLM: `effect_composition` omitted `import std/string (stringToFloat)`; `sensor_batch_triage` used `++` on strings), 5 are task-following (extra debug lines, a dropped second call, decorated output, printing input unparsed, a missed simplification) and 1 algorithmic (`cp_60149`). Both AILANG compile errors carry an exact fix in the diagnostic, but **self-repair never ran**: `RepairRunner.Run` repairs only when stderr matches one of `Rules` in `internal/eval_harness/errors.go` (~11 regexes); neither message matches, so `repair_used=false`. Logic errors never get a repair turn in either language. Tracked as a harness-asymmetry finding, not changed mid-anchor |
| V18 | Weak/mid rows on rc.4 (2026-12-03): DeepSeek v4.1 Flash, GPT-6 Luna, Sonnet 5.5, Gemini 3.8 Flash; same benchmark set, standard, AILANG + Python | `eval_results/v1_0_0_rc4_stage2_<model>/`; $5.55 | core AILANG/Python: DeepSeek 24/25 vs 24/24, Luna 25/25 vs 23/24, Sonnet 25/25 vs 22/24, Gemini 25/25 vs 23/24. stretch: DeepSeek 24/28 vs 26/28, Luna 23/28 vs 28/28, Sonnet 27/28 vs 25/28, Gemini 26/28 vs 27/28. Paired (both / A-only / P-only / neither): DeepSeek 50/2/4/4, Luna 53/2/5/0, Sonnet 52/5/3/0, Gemini 54/3/2/1. **All 16 AILANG compile errors in the rc.4 data (pilot, stage 1, stage 2) carry a fix-it diagnostic, and none was repaired** (V17 gate): missing import 4 (`length`, `stringToFloat` — the diagnostic names the module), `MOD017` 3, `TC_MATCH_00x` 3, `++` on strings 2, `Fractional[int]` 1, other 3. The `MOD017` cases are one pattern: an `=` body written as `let x = … ⏎ let y = … ⏎ expr` (no `in`, no braces). The parser takes the following `let`s as top-level declarations and fires `MOD017` on the last line, whose advice ("move it into a func") is wrong — it already is in one; the fix is a `{ … }` body. Minimal repro re-checked on rc.4. AILANG-fix lane. `MOD017` is also claimed for a different meaning by the planned `v0_63_0/m-pkg-parallel-agents.md`. GLM 5.3 is **incomplete**: both attempts got 54 × OpenRouter 402 ("would exceed your available credits given your current in-flight requests"; account balance ≈ $42 then $36, key limit fine; OpenRouter reserves worst-case cost per in-flight request across the whole fleet), even at `--parallel 3`; the second attempt then hit its $5 cap at ≈ $0.09/run with 56 valid rows (50 pass). A full GLM 5.3 row costs ≈ $11 at that rate; the mid band already has 2 models (Sonnet, Gemini), which meets D2's m = 2. The benchmark list had included `events` (the suite-change log, not a benchmark; load error, $0) — removed |
| V19 | Cause of every Python-only cell across the 6 complete rc.4 rows (2026-12-03) | V17–V18 data; prompts via `show_full_prompt.sh`; `ailang prompt` on rc.4 | Paired totals: AILANG-only 28, Python-only 22. Of the 22: **6 AILANG-specific**, all compile errors with a fix-it diagnostic and no repair turn (`let`-chain/`MOD017` 2, missing import 2, `++` on strings 1, `Fractional[int]` 1); **5 benchmark defects** exposing both languages — all 6 `contract_*` YAMLs say "matching the contract signatures above" but `contract_spec` is injected only by `agent_prompt.go` (`FormatContractSpec`), never in standard mode, so `identityDet() -> bool` / `singleCharEncode -> bool` are invisible and models print the int (Luna, DeepSeek `contract_matrix_determinant`; Sonnet `contract_rle_roundtrip`); `typed_refusal` says "print exactly these 4 lines, formatted as shown" while showing `chain(100, 4, 1)     -> Some(6)` but expects `Some(6)` (Haiku, Sonnet); **11 model-level** (byte counting on `emit_exact_bytes*` 3; wrong algorithm or task-following 7; Gemini `dep_resolver_backtrack` AILANG hit the 30 s timeout, cause unresolved). The teaching prompt states "With `=` bodies, use `in`" (§Let Bindings) and documents the reverse `= {` trap, but not this one; `ailang check --fix` already rewrites string `++`. Consequence for D5: the frontier hardness of `contract_rle_roundtrip` / `contract_sorted_merge` is partly the missing spec — fix the prompt before judging those moves. GLM 5.3 dropped from the v1.0.0 anchor (Mark, 2026-12-03: budget); mid band = Sonnet 5.5 + Gemini 3.8 Flash |
| V20 | Mark ruled 2026-12-03: fix the benchmark YAMLs and repair on any error; the fixes landed | `benchmarks/*.yml`, `internal/eval_harness/{errors,repair}.go`, `toolchain_repair_test.go`, `events.yml` (two v1.0.0 entries) | **YAMLs:** the 6 `contract_*` task prompts now list functions and return types; `typed_refusal` shows exact output. Check run (DeepSeek v4.1 Flash + Luna, 7 benchmarks × 2 languages, $0.04): 23/28; `contract_rle_roundtrip` 4/4 (was failing every language on DeepSeek), `typed_refusal` 4/4. The 3 AILANG failures left are model errors (wrong det3, a false proof, a missing `SNil` arm). **Repair:** a failed attempt with any toolchain error message gets one repair turn quoting it (`TOOLCHAIN_ERROR`), both languages; clean runs with wrong output are not repaired. Unit tests pass and fail when the fallback is removed (mutation). Live smoke ($0.05, 7 former compile-error benchmarks × 2 models): 13/14 passed first time, so the new path did not fire live — unproven in production until the anchor runs. **Consequence:** both change comparability (events.yml), so every anchor row so far (V16–V19) predates them. Superseded by V21: the anchor is NOT re-run |
| V21 | **D7 ruled by Mark 2026-12-03: the rc.4 runs ARE the v1.0.0 anchor**, labelled as measured on rc.4; no re-run on the final tag | `eval_results/baselines/v1.0.0/` (`baseline.json`: `version` v1.0.0, `measured_on` v1.0.0-rc.4, binary a3572ea, teaching-prompt sha256 prefix, bands, sources, spend $6.24) | 738 rows = 6 models × 123 (63 benchmarks × 2 languages, minus `docx`/`markdown` skipped in standard mode); 0 `api_error`; every row stamped `ailang_version: v1.0.0-rc.4`. Overall AILANG 90% vs Python 88%; core 145/150 vs 135/144. The prompt fixes and the `TOOLCHAIN_ERROR` repair turn come **after** the anchor: both `events.yml` entries say so. Missing from the anchor, by design or deferral: GLM 5.3 (budget), the flagship frontier panel, agent mode. `eval-report` (dashboard publish) not yet run |
| V13 | Third-party sizes, licences and published scores | Web survey 2026-12-03 (MultiPL-E github.com/nuprl/MultiPL-E; PyLang github.com/amazon-science/pylang, arXiv 2605.15607; EsoLang-Bench github.com/Lossfunk/EsolangBench, arXiv 2603.09678; McEval/Gleam-MoonBit arXiv 2606.16827; LiveCodeBench HF livecodebench/code_generation_lite) | PyLang and EsoLang-Bench **VERIFIED 2026-12-03** from the source repos at pinned commits (PyLang 84d9bad: benchmark CC BY-NC 4.0, problems CC BY 4.0, 352 problems of which 251 Codeforces stdin; EsoLang-Bench f09f50d: MIT, 80 problems × 6 tests; published scores read from the papers' tables). Correction: EsoLang-Bench's best first-try score is 6.2% (o4-mini, Befunge-98), not 3.8%. MultiPL-E, McEval, LiveCodeBench still PENDING |

## Quorum

Triggers #1, #3 and #4 fire, so an off-Anthropic quorum (`ailang design-quorum`, about $0.30 with
`--max-cost-usd 0.30`) runs before Phase 1. Phase 0 is CURATION.md text only (no tier moves) and can start once the human
approves D1 and D2.

**Round 1 (2026-12-03, BLOCKED, $0.18):** gemini-4-carbon, oc-glm-5-3 and oc-kimi-k3 all rejected D3.
(a) Inherited rows written into the result store would be ingested as real trials by `eval-elo`,
`eval-report`, the cost KPI and the dashboard, with no conflict-surface analysis. (b) The band-monotonicity
premise was asserted, not measured, and agent-mode budget-cap failures contradict it. Both accepted.
Fixes: skips moved out of the result store into the manifest; a Conflict Surface section and TST-V1B-04;
the premise measured as V14 (0/106); skipping restricted to flagships in standard mode, with a 10% re-run
sample; agent mode and the mid band always measured.

**Round 2 (2026-12-03, BLOCKED, $0.37):** the same three seats rejected D3 again, all correctly.
(a) Pass-rate denominators: flagships measured only on their hardest cells would score below the weak
band in `export_json*.go` aggregates and the v1.0.0 history line; the Conflict Surface said "none for
aggregates", which is wrong under D3. (b) V14 is pre-boundary: all 106 runs predate rc.3, which §5b itself
declares non-comparable, and rc.3 is two days old, so no in-window evidence for D3 exists yet. (c) The 10%
sample is per cell but suspension fires per benchmark, so about half the skipped benchmarks get no check.
Also raised: whether result walkers would ingest `manifest.json` (place it outside the result directory).

**Not re-quorumed a third time** (the re-quorum-once guardrail). The objections cannot be closed by
editing: they need a human ruling on what the v1.0.0 anchor reports for flagships. Options:
- **A. Weak + mid panel only, plus a separate frontier panel (recommended).** The anchor's per-model table
  covers the weak and mid bands, fully measured. Flagships appear only in a frontier-tier panel of their
  own, never in per-model pass-rate aggregates. D3 is dropped; no skip rule, no monotonicity premise.
  Matches "more value for weaker ones vs python". About $10.
- **B. Flagships fully measured** on core + stretch + frontier, standard mode. No skip rule. About $55–65.
- **C. Keep D3 for later anchors only**: bank the rc.3+ rolling evidence first, re-measure V14 in-window,
  sample per benchmark rather than per cell, and teach the exporters a per-band denominator.

**Human ruling (Mark, 2026-12-03): option A**, with a two-model pilot before the full weak and mid
bands. The skip rule is dropped; the doc above is revised accordingly. Round 3 reviews the revised doc.

**Round 3 (2026-12-03, BLOCKED, $0.05; oc-glm-5-3 and oc-kimi-k3 unreachable, codex:gpt-6.2-astra seated
from reserve):** the D3 objections are gone. gemini-4-carbon and gpt-6.2-astra both rejected Phase 0's
tier moves: they rested on pre-rc.3 data, against the doc's own D2 window and §5b boundary. Accepted.
Fix: the moves became candidates, applied in a new Phase 2b only on in-window evidence with 3-trial
confirmations; the frontier panel keeps all 5 current frontier benchmarks plus the `mlfq_scheduler_hidden`
candidate, so the frontier moves are decided on rc.3+ flagship runs. Not re-quorumed a fourth time; the
fix narrows scope and adds no new premise.

## Related Documents

- [M-EVAL-AILANG-ADVANTAGE](../v0_55_0/m-eval-ailang-advantage-program.md): owns the headline KPI and the weak-tier hill-climb; this doc supplies its suite and anchor
- [M-EVAL-TRUST-SIGNALS](../v1_1_0/m-eval-trust-signals.md): HumanEval-164 port; Phase 4 proposes MultiPL-E as its implementation
- [M-EVAL-RATING-EFFICIENCY](../../implemented/v0_26_0/m-eval-rating-efficiency.md): the ELO model and selector this doc extends
- [M-EVAL-FRONTIER-TIER](../../implemented/v0_29_0/m-eval-frontier-tier.md): the frontier definition
- [M-EVAL-STANDARD-CONFIDENCE-GATING](../../implemented/v0_32_0/m-eval-standard-confidence-gating.md): the last curation cycle
- [M-COST-PER-SUCCESS-KPI](../../implemented/v1_0_0/m-cost-per-success-kpi.md): the frozen v1.0 cost cohort, a precedent for pinned manifests
- [M-PROGRAMBENCH-GAP-PROBE](../../deferred/m-programbench-gap-probe.md): settled as unsuitable by Phase 4's survey
- [benchmarks/CURATION.md](../../../benchmarks/CURATION.md): the rules this doc amends

---

**Document created**: 2026-12-03
**Last updated**: 2026-12-03
