# M-EVAL-FRONTIER-DISCRIMINATION: Post-v1.0.0 Top-Model Benchmarks & Speed-Aware Scoring

**Status**: Planned (post-v1.0.0)
**Target**: v1.1.0
**Priority**: P1
**Estimated**: Phase 1 (scoring tweaks on existing data): 0.5–1 day; Phase 2 (6-pack frontier pilot + hidden tests): 1–1.5 days; Phase 3 (multi-file upgrades + flagship 3-trial panel): 1 day
**Dependencies**: Builds on [m-v1-benchmark-baseline-curation.md](../v1_0_0/m-v1-benchmark-baseline-curation.md) and [CURATION.md](../../../benchmarks/CURATION.md)
**Routing lane**: Eval harness, benchmark curation, and `internal/eval_analysis/`

---

## Problem Statement

The v1.0.0 anchor (`eval_results/baselines/v1.0.0/`) confirms severe top-end saturation in both modes:

- **Standard mode (AILANG):** Mid-band `gemini-4-hydrogen` passes **61/61 (100.0%)** of runnable standard-mode benchmarks (its only 2 non-passes are `docx_reimplement` and `markdown_reimplement`, which are agent-only `skipped_mode_incompatible`). `gpt6-1-terra` is 59/61 (96.7%), `claude-sonnet-5-5` is 58/61 (95.1%).
- **Existing flagship failures are format/reading traps, not skill (verified 2026-12-04):**
  - `contract_sorted_merge`: every failure by Neon, Sol, and Terra is `{…}` instead of `[…]` because the prompt only says `"e.g. [1,2,3]"`.
  - `typed_refusal`: labels echoed before values.
  - `contract_matrix_determinant`: `1`/`0` printed for `true`/`false`.
  - `contract_rle_roundtrip`: encoding printed where a `true`/`false` check was requested.
  - Net result: the current standard-mode frontier panel has **zero** genuine skill separation among flagships.
- **Untapped immediate standard-mode signal (`long-frontier` mis-bundled):** `quine` (~2.4k output tokens, 12/48 historically, splits flagships), `emit_exact_bytes` (~200 output tokens; Sonnet, Haiku, and Luna fail on rc.4), `commonmark_emphasis`, and `legal_obligation_engine` were moved to `long-frontier` because **agent runs on local qwen3.8-27b** hit 1h timeouts. None of them have been run in single-call standard mode since October; a 6-model × 3-trial standard-mode panel on those 4 tasks is ~$15–$25 and gives immediate flagship separation without waiting for new benchmarks.
- **Agent mode (AILANG):** Even weak/mid-band models (`claude-haiku-5-5` 98.4%, `gpt6-luna` 96.8%, `agy-gemini-4-hydrogen` 95.2%) saturate the suite: **100% on `core` (75/75)**, **100% on `frontier` (15/15)**, **96.4% on `stretch` (81/84)**, with **57/62 benchmarks at 100%** across all three models.

Three structural causes drive this saturation:
1. **Greenfield single-file bias:** Almost all tasks ask for a fresh 50–150 LOC program from scratch, whereas real senior engineering is mostly brownfield debugging, spec-edge-case compliance, and constrained refactoring.
2. **Visible-oracle overfitting:** Outside the 6 AetherCode `cp_*` benchmarks, `expected_stdout` is visible in the prompt/workspace. In agent mode, weak models iterate against the visible fixture until stdout matches.
3. **Binary pass/fail discards rich signal already in our logs:** A model that passes in 14.5s / 4 turns / $0.01 and one that passes in 38.4s / 8 turns / $0.23 both score `1.0`.

---

## Axiom Compliance

| Axiom | Score | Justification |
|-------|-------|---------------|
| A1: Determinism | +1 | Held-out test suites (`hidden_tests_dir`) and deterministic scoring formulas keep results reproducible |
| A5: Bounded Verification | +1 | Expands Z3-verified `contract_*` benchmarks, our strongest existing flagship separator |
| A7: Machines First | +1 | Measures brownfield diagnosis, spec precision, and reasoning efficiency rather than boilerplate generation |
| A9: Cost Visibility | +1 | Keeps runs fast (<5s exec, <90s agent, <$0.25/run) and surfaces token/turn/latency efficiency directly |
| Others | 0 | No language semantics touched |

**Net Score: +4** → Proceed.

---

## Part 1: Post-v1.0.0 Frontier Benchmark Additions

### Design Guardrails (Fast, Cheap, High-Signal)
- **Runtime budget:** Reference AILANG solution must run in **≤6s** (CURATION.md §3); target **<90s** agent wall-clock and **<$0.25/run** on flagship models.
- **Difficulty from density, not length:** Avoid `gauntlet_10`-style endurance tasks. Difficulty comes from interacting rules, brownfield state/invariants, and counter-intuitive edge cases.
- **Zero format-ambiguity traps:** Specify exact output format explicitly (types, delimiters, boolean spelling `true`/`false`, no labels unless shown verbatim in a concrete example) so failures measure reasoning/engineering skill rather than prompt-guessing.
- **Hidden tests by default:** Every new `frontier` benchmark uses `hidden_tests_dir` (2 smoke cases visible in `expected_stdout`, **15–30 adversarial cases** held out). Works identically in standard and agent mode.
- **Tight agent step caps:** Set `MOTOKO_MAX_STEPS: 15–20` (instead of 60) on frontier tasks so models must diagnose cleanly rather than brute-force.

### Phase 0 (Immediate, Zero Authoring): Single-Call Standard Run on Existing Hard Tasks
Before authoring new YAMLs, run the 4 untapped single-call candidates (`quine`, `emit_exact_bytes`, `commonmark_emphasis`, `legal_obligation_engine`) in **standard mode**, **6 top models × 3 trials** (~$15–$25 total). Also consider decoupling tier execution mode so `long-frontier` skips unattended *agent* runs without blocking cheap single-call *standard* runs.

### Benchmark Families & Day-to-Day Coding Mapping

#### Family A: Brownfield Bug-Hunt & Minimal Fix *(Standard + Agent)*
*Day-to-day analog:* Production bug report with a failing repro; locate 2–3 interacting root causes in an unfamiliar 150–250 LOC module and fix without regressions.
- **Standard mode:** Embeds the buggy 150–200 LOC file in `task_prompt` (~2–3k input tokens).
- **Agent mode:** Splits across 3–4 files (`input_files` + `grade_entrypoint`), graded on 15–25 `hidden_tests_dir` regression + edge cases.
- **Candidates:**
  1. `bugfix_interval_scheduler` — Calendar/booking conflict & merge engine with 3 interacting bugs (half-open `[a,b)` boundary, adjacent merge, cancellation rollback). Tags: `[state_machine, algorithmic, records]`.
  2. `bugfix_lru_ttl_cache` — TTL + LRU cache where expiration, refresh-on-read, and capacity eviction interact wrongly on ties. Tags: `[state_machine, data_transform, algorithmic]`.
  3. `bugfix_mini_typechecker` — 180 LOC HM/row-record checker with occurs-check, let-generalization, and shadowing bugs. Tags: `[type_safety, recursion, adt_pattern_match]`.

#### Family B: Compact RFC / Spec-Compliance Micro-Engines *(Standard + Agent)*
*Day-to-day analog:* Implementing a 1-page RFC or business-rule spec where pretraining intuition misleads on 5–8 corner cases.
- **Candidates:**
  1. `rfc_json_patch_atomic` — RFC 6902 (`add`/`remove`/`replace`/`move`/`copy`/`test`) + RFC 6901 pointer escaping (`~0`/`~1`, `-` append, atomic rollback on failed `test`). Tags: `[data_transform, error_handling, string_algo]`.
  2. `policy_rbac_eval` — Deny-overrides RBAC/ABAC evaluator with role inheritance, cycle handling, delegation depth limits, expiry, and deterministic rejection-reason precedence. Tags: `[adt_pattern_match, error_handling, records]`.
  3. `sql_three_valued_eval` — Tiny table query evaluator with SQL 3-valued `NULL` logic (`AND`/`OR`/`NOT`, `IN`/`NOT IN` with `NULL`, `GROUP BY` grouping `NULL`s). Tags: `[adt_pattern_match, data_transform, error_handling]`.
  4. `cron_next_fire` — 5-field cron next-occurrence calculator (leap years, month-end rollover, DOM-vs-DOW OR-vs-AND semantics). Tags: `[algorithmic, string_algo, error_handling]`.

#### Family C: Contract / Invariant Synthesis *(Standard + Agent)*
*Day-to-day analog:* Writing property/invariant specs alongside code (`requires`/`ensures` verified by Z3) — already our only standard-mode flagship separator.
- **Candidates:**
  1. `contract_interval_coalesce` — Merge/insert/query disjoint sorted intervals with sortedness, non-overlapping, non-adjacent, and membership invariants. Tags: `[contracts, algorithmic, recursion]`.
  2. `contract_double_entry_ledger` — Multi-account transfers with conservation-of-sum, non-negative balance, and idempotent transaction-ID invariants. Tags: `[contracts, state_machine, error_handling]`.
  3. `contract_balanced_bst_delete` — BST deletion preserving in-order sortedness and size invariants. Tags: `[contracts, recursion, adt_pattern_match]`.

#### Family D: Brownfield Feature Extension Under Constraints *(Standard + Agent)*
*Day-to-day analog:* Extending an existing ~150 LOC module with a cross-cutting capability (e.g. savepoint rollback, dry-run diff, or isolating `! {FS, IO}` from a pure core) without breaking existing public APIs.

#### Family E: Multi-File Agent-Only Upgrades *(Agent)*
Upgrade existing `docx_reimplement` / `markdown_reimplement` pattern by:
1. Ensuring `grade_entrypoint` composes with `hidden_tests_dir` (10–15 unseen edge-case fixtures instead of a single visible `main.ail`).
2. Tightening `MOTOKO_MAX_STEPS` from 60 to 20.

### Recommended 6-Pack Pilot (Phase 2)
1. `bugfix_interval_scheduler` (Family A)
2. `bugfix_mini_typechecker` (Family A)
3. `rfc_json_patch_atomic` (Family B)
4. `policy_rbac_eval` (Family B)
5. `sql_three_valued_eval` (Family B)
6. `contract_interval_coalesce` (Family C)

Run as a **flagship panel × 3 trials** (~18 runs/model, ~$1.50–$4.00/model) to eliminate single-trial noise while staying well under full-suite cost.

---

## Part 2: Speed & Efficiency Scoring Tweaks (Empirical Analysis on v1.0.0 Data)

### What Already Exists
- `internal/eval_analysis/efficiency.go` already computes `EfficiencyAggregates` per model, including `SpeedEfficiencyScore = success_rate / (1 + median_TTS_seconds / 60)`.
- **Limitation 1 (aggregate-only):** Using a single global `median_TTS_seconds` conflates benchmark mix (running harder, naturally slower tasks drags down a model's score) and ignores per-benchmark variance.
- **Limitation 2 (standard-mode telemetry gap):** In `eval_results/baselines/v1.0.0/standard/*.json`, `duration_ms` records only local compile+execute time (~43–62ms), **not** LLM API latency. Standard rows *do* record `first_attempt_ok`, `repair_used`, `output_tokens`, `reason_tokens`, and `cost_usd`.
- **Limitation 3 (unbounded penalties invert rankings):** A naive `pass / (1 + tokens/4000)` lets a fast 36/63 model outscore a thorough 61/63 model.

### Three Scoring Tweaks Tested on Existing `v1.0.0` Data

#### 1. Bounded Per-Benchmark Relative Score (Recommended for Dashboards)
For each benchmark $b$ and model $m$:
- Fail → `0.0`
- Pass → `floor + (1 - floor) * (best_passing_metric_on_b / my_metric_on_b)`, with `floor = 0.70` (or `0.75` for standard tokens, multiplied by `0.70` if repair was needed).

**Properties:**
- A pass **always** dominates a fail (bounded in `[0.70, 1.00]`).
- Normalized **per benchmark** against the fastest passing model on that benchmark — so hard, naturally slower tasks are never penalized for taking longer than easy tasks.
- Works identically for **wall-clock speed** (`duration_ms`), **reasoning efficiency** (`agent_turns` / `output_tokens + reason_tokens`), and **cost** (`cost_usd`).

**Empirical result on `v1.0.0/agent` (62 AILANG benchmarks — raw pass spread was only 3.2pp):**

| Model | Raw Pass | Med Sec | Med Turns | Tot Cost | Existing `SpeedEff` | Rel-Speed `[0.7..1]` | Rel-Turns `[0.7..1]` |
|---|---:|---:|---:|---:|---:|---:|---:|
| `claude-haiku-5-5` | 98.4% | 14.5s | 4.0 | $0.82 | 79.3% | **97.1%** | **96.5%** |
| `gpt6-luna` | 96.8% | 25.9s | 5.0 | $2.04 | 67.6% | **84.4%** | **91.9%** |
| `agy-gemini-4-hydrogen` | 95.2% | 38.4s | 8.0 | $14.06 | 58.0% | **79.5%** | **81.1%** |

**Empirical result on `v1.0.0/standard` (61 runnable AILANG benchmarks):**

| Model | Raw Pass | 0-shot | Med Out+Reason Tok | Tot Cost | Rel-Tok `[0.75..1]` |
|---|---:|---:|---:|---:|---:|
| `gemini-4-hydrogen` | 100.0% | 61/61 | 3,292 | $5.87 | 78.1% |
| `gpt6-1-terra` | 96.7% | 58/61 | 487 | $2.45 | **94.4%** |
| `claude-sonnet-5-5` | 95.1% | 57/61 | 784 | $0.69 | **85.8%** |
| `gemini-3-8-flash` | 95.1% | 58/61 | 3,894 | $3.23 | 74.0% |
| `claude-haiku-5-5` | 91.8% | 54/61 | 1,747 | $0.09 | 74.2% |
| `gpt6-luna` | 91.8% | 53/61 | 826 | $0.28 | 77.3% |

*(Note: `Rel-Tok` cleanly surfaces the 6–8× reasoning-token overhead between `gpt6-1-terra` / `claude-sonnet-5-5` and `gemini-4-hydrogen` / `gemini-3-8-flash`, without letting weak models outscore strong ones.)*

#### 2. Pairwise Speed/Turn-Aware Win Rate → `ailang eval-elo` (Recommended for Ranking)
For every pair of models $(m_1, m_2)$ on the same benchmark:
- Pass beats Fail (`1 - 0`).
- Mutual Fail → Tie (`0.5 - 0.5`).
- Mutual Pass → Faster model wins if ratio > 1.15× (15% deadband for jitter), else Tie; or fewer `agent_turns` wins.

**Empirical result on `v1.0.0/agent`:**
- `claude-haiku-5-5`: **88.3%** pairwise win-rate by speed (`104W-11T-9L`), **79.4%** by turns (`90W-17T-17L`).
- `gpt6-luna`: **43.5%** by speed (`44W-20T-60L`), **62.5%** by turns (`69W-17T-38L`).
- `agy-gemini-4-hydrogen`: **18.1%** by speed (`13W-19T-92L`), **8.1%** by turns (`7W-6T-111L`).

Zero arbitrary scaling constants, naturally feeds into Bradley-Terry / ELO, and works even when models only overlap on a subset of benchmarks.

#### 3. Separate "Reasoning Efficiency" from "Wall-Clock Latency"
- **Wall-clock (`duration_ms`)** conflates model intelligence with provider throughput and harness overhead (`agy` vs `claude` vs `codex`).
- **Reasoning efficiency (`agent_turns`, `agent_tool_calls`, `output_tokens + reason_tokens`)** is provider-speed-independent.
- Report **three** clear numbers side by side rather than collapsing everything into one opaque number:
  1. **Correctness** (raw pass rate — primary gate),
  2. **Reasoning Efficiency** (turn-weighted in agent mode; token/0-shot-weighted in standard mode),
  3. **Speed-Adjusted Score** (wall-clock latency, once standard mode also records `llm_duration_ms`).

### Small Harness Prerequisite for Standard-Mode Wall-Clock
Add `llm_duration_ms` (API round-trip time for initial + repair calls) to standard-mode `BenchmarkResult` JSON rows so standard mode has true wall-clock speed alongside `duration_ms` (local compile+exec). Zero cost, ~10 LOC in `internal/eval_harness/`.

---

## Rollout Plan

1. **Phase 1 (Scoring — works on existing `v1.0.0` data immediately):**
   - Add per-benchmark bounded relative score (`rel_speed_score`, `rel_turn_score`, `rel_token_score`) to `internal/eval_analysis/efficiency.go`.
   - Add optional `--speed-tiebreak` / `--turn-tiebreak` mode to `ailang eval-elo`.
   - Record `llm_duration_ms` on standard-mode runs.
2. **Phase 2 (6-Pack Frontier Pilot):**
   - Author the 6 pilot benchmarks + `hidden_tests_dir` suites + reference AILANG solutions (verifying ≤6s runtime).
   - Run 3 trials on flagship + mid bands in standard & agent mode; confirm 30–70% flagship separation.
3. **Phase 3 (Multi-File Upgrade & Curation):**
   - Verify/wire `grade_entrypoint` + `hidden_tests_dir` composition for `docx_reimplement` / `markdown_reimplement`, tighten `MOTOKO_MAX_STEPS`, update `benchmarks/events.yml` and tier distribution tests.

---

## Part 3: Third-Party Flagship Concurrency Eval — Tessera (`scidonia/vericode-benchmark`) & Roadmap Signals

**Status:** Integrated in `tools/thirdparty-bench/tessera/` (pinned commit `5e65628`, Apache-2.0) via `grade_cmd` + `GRADE_HIDDEN` partial-score telemetry (`internal/eval_harness/`). 18/18 pilot completed (`tools/thirdparty-bench/tessera/RESULTS_v1_0_0.md`):
- `claude-haiku-5-5`: `python` `5.33/8` → `ailang` `6.00/8` → `ailang+Z3` `6.67/8` (+1.34/8 lift).
- `agy-gemini-4-hydrogen`: `python` `7.67/8` (2/3 at 8/8) vs `ailang` `7.33/8` (1/3 at 8/8) vs `ailang+Z3` `7.00/8` (0/3 at 8/8; 42/42 on `C2–T5`, `C1` misses had zero P1–P8 violations).

### Concrete v1.1.0 Roadmap Features Derived from Tessera Evidence

1. **Agent-mode compact system prompt (`eval-suite --agent` cost reduction — P1):**
   - *Evidence:* AILANG's 124 KB agent system prompt added ~1.9M cached input tokens on Haiku ($0.77–$0.85 vs $0.30 Python) and drove ~1.5–2.5× higher list-equivalent cost across all 12 AILANG Tessera runs.
   - *Action:* Add an opt-in `--agent-prompt compact` mode (using `ailang prompt --compact` ~3 KB + on-demand `ailang docs`) and A/B test pass-rate vs. cost on Tessera and core agent benchmarks.
2. **Enforced Z3 verification telemetry in `grade_cmd` (`tessera_contracts` — P1):**
   - *Evidence:* `ailang+Z3` lifted Haiku by +0.67/8 over plain `ailang`, but `verify_verified` remained `0` in banked JSON because `grade.py` only ran the behavioural gate and didn't invoke `ailang check --verify`.
   - *Action:* Have `grade.py --require-verify` run `ailang check --verify tessera/protocol.ail` and emit verified/inconclusive/counterexample counts so we directly measure `internal/smt/` coverage on real protocol invariants.
3. **Multi-turn DX & continuation-ergonomics audit (P2):**
   - *Evidence:* `agy-gemini-4-hydrogen` took 40–47 turns in AILANG vs 25 turns in Python on the exact same protocol.
   - *Action:* Audit the extra ~15–20 turns in `eval_results/tessera_v1_0_0_*` transcripts to classify compiler/stdlib friction vs. explicit continuation-stack boilerplate, and route systemic compiler/stdlib gaps to the AILANG-fix lane.
4. **Periodic flagship Tessera tracking (`n=6` per arm on flagship releases — P2):**
   - Keep Tessera in `tools/thirdparty-bench/tessera/` as a permanent unsaturated flagship agent-mode benchmark (never committed to `benchmarks/`; rebuilt from pinned commit via `fetch.sh` + `gen.py`).

