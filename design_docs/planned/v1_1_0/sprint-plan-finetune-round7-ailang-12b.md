# Sprint Plan: M-FINETUNE-ROUND7 — Mode-Consistent AILANG 12B Training Pipeline

## Summary

- **Sprint ID**: `M-FINETUNE-ROUND7`
- **Design Doc**: [m-finetune-round7-ailang-12b.md](./m-finetune-round7-ailang-12b.md) (`D-FT-25`, approved by Mark 2026-12-01)
- **Goal**: Fix the `<|think|>` / `<channel|>` chat-template mismatch in `train2.py`, build same-family Gemma 4 Context Distillation + full verified AILANG corpus builders (`938` long modules, `examples/`, `502` stdlib refs, `~1,500` compiler repairs, `448` `synth_compare.py` agent episodes), verify step-0 loss drop on GPU, and launch the `gate6.py`-guarded Round 7 training queue (`g1` → `g2`).
- **Estimated Duration**: 4 days (Day 1 engineering + step-0 gate + Phase 1 launch; Days 2–4 GPU execution & evaluation)
- **Estimated Code LOC**: ~980 LOC Python/Shell + ~420 LOC unit tests (~1,400 LOC total)
- **Risk Level**: Medium (GPU training dynamics mitigated by step-0 preflight check, `AdamW` + grad clipping, and hard `gate6.py` blocker after `g1`)

## Rulings & Registry Reuse Audit

- **Ruled Decisions (copied from [m-finetune-round7-ailang-12b.md](./m-finetune-round7-ailang-12b.md), approved 2026-12-01):**
  - `D1` (RATIFIED): Mode-consistent dual rendering (`enable_thinking=False` prefill for code-only items; `enable_thinking=True` for reasoned & tool items).
  - `D2` (RATIFIED): Same-family Context Distillation (`Untrained Gemma 4 12B + Full Prompt` → `ft-compact-v1` student on the 75 training benchmarks).
  - `D3` (RATIFIED): Full AILANG corpus expansion (`938` long modules split + `examples/` + `502` stdlib refs + `~1,500` repairs).
  - `D4` (RATIFIED): Frozen Round 6 baselines (`arm 0d` = 18/24 Core agent; `arm 0e` = 10/72 compact single-shot; serving prompt = `ft-compact-v1`).
  - Open blocking human decisions: **None** (all Design Freeze items checked).
- **Registry Reuse (`registry_reuse`):**
  - `M1_RENDER_AND_SCHEDULE`: `none` (Python MLX trainer wrapper in `tools/finetune/`)
  - `M2_LONG_MODULE_SPLITTER`: `none` (offline Python corpus preprocessor in `tools/finetune/`)
  - `M3_DISTILL_AND_MIX7`: `none` (offline Python distillation & mix builder in `tools/finetune/`)
  - `M4_DOCS_HANDOFF_RECORD`: `none` (Docusaurus markdown logs & changelog fragment)
  - `M5_STEP0_AND_PHASE1_LAUNCH`: `none` (local rig verification & GPU pipeline launch)

---

## Milestones & Parallel Wave Structure

### Wave 1 (Parallel — 4 Disjoint Scopes, Neon Sub-Agents)

#### M1: Mode-Consistent Renderer & Optimizer Schedule (`M1_RENDER_AND_SCHEDULE`)
- **Files**: `tools/finetune/train2.py`, `tools/finetune/test_train2_render.py`, `tools/finetune/pilot5.yaml`, `tools/finetune/pilot5_run.sh`
- **Estimated LOC**: ~90 impl + ~120 test = 210 LOC
- **Dependencies**: None
- **Acceptance Criteria**:
  - [x] `TST-FT7-01`: `python3 -I tools/finetune/test_train2_render.py` passes with unit tests proving (a) unreasoned single-turn items splice `enable_thinking=False` prefill (`<|channel>thought\n<channel|>` in `mask=0`, no `<|think|>`, `<code><turn|>\n` in `mask=1`), (b) reasoned/tool items use `enable_thinking=True` with `<|channel>thought\n` in `mask=1`, and (c) any `<|think|>` sequence with an active (`weight != 0`) assistant turn lacking `<|channel>thought\n` raises `ValueError`.
  - [x] Verified on real `~/models/gemma-4-12B-it-4bit` tokenizer via `~/models/finetune/.venv/bin/python`.
  - [x] `pilot5.yaml` uses `optimizer: adamw` (`weight_decay: 0.01`), default `lr: 3.0e-5`, and `pilot5_run.sh` computes `upd_decay = max(1, upd - warmup)` for `cosine_decay` and supports deterministic resume indexing.

#### M2: Long-Module Declaration Splitter (`M2_LONG_MODULE_SPLITTER`)
- **Files**: `tools/finetune/split_long_modules.py` (new), `tools/finetune/test_split_long_modules.py` (new)
- **Estimated LOC**: ~220 impl + ~110 test = 330 LOC
- **Dependencies**: None
- **Acceptance Criteria**:
  - [x] `TST-FT7-03` (splitter): `python3 -I tools/finetune/test_split_long_modules.py` passes, testing declaration boundary parsing, group/split inheritance, per-group slice cap (`<=4`), and `heldout.json` + `retired_excluded` + `_vN` path rejection.
  - [x] Executed on CPU over `~/models/finetune/data-p5/repo.split.jsonl` (`938` long train modules), producing `~/models/finetune/data-p7/long_splits.jsonl` and `long_splits_report.json` with zero held-out leaks.

#### M3: Gemma 4 Context Distiller, Mix7 Builder & Guarded Runner (`M3_DISTILL_AND_MIX7`)
- **Files**: `tools/finetune/distill_gemma4.py` (new), `tools/finetune/build_mix7.py` (new), `tools/finetune/round7_run.sh` (new), `tools/finetune/test_round7.py` (new)
- **Estimated LOC**: ~520 impl + ~190 test = 710 LOC
- **Dependencies**: None (uses documented `train2._episode_process_tokens` and `gate6.py` CLI contracts)
- **Acceptance Criteria**:
  - [x] `TST-FT7-03` & `TST-FT7-04`: `python3 -I tools/finetune/test_round7.py` passes, testing held-out exclusion in `distill_gemma4.py` and `build_mix7.py`, `ailang check` + `ailang run` stdout verification on distilled thoughts/code, `train_groups ∩ valid_groups == 0` across `g1` and `g2`, and `round7_run.sh` halting when `gate6.py` returns `FAIL` (`rc=1`).

#### M4: Round 6 Closure & Round 7 Public Documentation (`M4_DOCS_HANDOFF_RECORD`)
- **Files**: `docs/docs/finetuning/pilot-5.md`, `docs/docs/finetuning/decisions.md`, `docs/docs/finetuning/index.md`, `design_docs/planned/v1_1_0/m-finetune-round6-useful-12b.md`, `changelogs/unreleased/2026-12-01-finetune-round7-plan.md`
- **Estimated LOC**: ~150 docs LOC
- **Dependencies**: None
- **Acceptance Criteria**:
  - [x] Stopped `f1` 44-sample paired reading (`3/44` pass, `5/37` non-limit compile, `509` median tokens) recorded in `pilot-5.md`; `D-FT-25` added to `decisions.md`; `index.md` and `m-finetune-round6-useful-12b.md` updated; changelog fragment passes `make check-changelog`.

---

### Wave 2 (Sequential Integration & Rig Execution — Coordinator)

#### M5: Integration, Step-0 Loss Preflight & Phase 1 Launch (`M5_STEP0_AND_PHASE1_LAUNCH`)
- **Files**: Integration across `tools/finetune/`, `~/models/finetune/data-p7/`, `~/models/finetune/pilot7/`
- **Estimated LOC**: ~40 LOC glue/adjustments if needed
- **Dependencies**: `M1_RENDER_AND_SCHEDULE`, `M2_LONG_MODULE_SPLITTER`, `M3_DISTILL_AND_MIX7`, `M4_DOCS_HANDOFF_RECORD`
- **Acceptance Criteria**:
  - [ ] All finetune unit suites pass (`test_train2_render.py`, `test_split_long_modules.py`, `test_round7.py`, `test_round6.py`) + `make check-file-sizes`.
  - [ ] `TST-FT7-02`: Step-0 validation loss preflight on `gemma-4-12B-it-4bit` (`mix-pilot6-f1-compact/valid.jsonl`) confirms mode-consistent prefill drops step-0 val loss by `>=0.25` vs `f1`'s `1.174` (`<=0.92`).
  - [ ] Context distillation (`distill_gemma4.py` on the 75 training benchmarks) + `g1` gated pipeline (`round7_run.sh`) launched cleanly under `rig-lock.sh` with detached monitoring and live telemetry logging.

## Validation Gates

- Python unit suites: `python3 -I tools/finetune/test_train2_render.py && python3 -I tools/finetune/test_split_long_modules.py && python3 -I tools/finetune/test_round7.py && python3 -I tools/finetune/test_round6.py`
- Venv real-tokenizer & MLX integration: `~/models/finetune/.venv/bin/python tools/finetune/test_train2_render.py`
- Repo hygiene: `make check-file-sizes` (no file >800 lines!)
