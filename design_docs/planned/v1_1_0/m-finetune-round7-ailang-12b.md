# Fine-Tune Round 7: Mode-Consistent Language SFT & Same-Family Context Distillation for AILANG 12B

**Status**: Active — Round 7.1 (`g1b` → `gate6.py` → `g2b`) launched 2026-12-03 after Phase 1 (`g1`) halted cleanly at `gate6.py` (`0/50` under `think=True` due to Thought-Channel Code Trap, while `think=False` scored **`15/72` pass = `+5` RERUN band, `19/72` vs `13/72` real compile, `314` median tokens**; see `docs/docs/finetuning/round-7.md` & Field Notes 30–31). `train2.py` + `build_mix7.py` updated so 100% of `weight=1` turns train `<|channel>thought\n...\n<channel|>` in `mask=1` under `enable_thinking=True`; harness hardened (`ailang-ft5`). (Originally approved 2026-12-01, D-FT-25; supersedes [m-finetune-round6-useful-12b.md](../../archive/2026-12/m-finetune-round6-useful-12b.md))
**Target**: v1.1.0
**Priority**: P1 (High — active local-model programme)
**Estimated**: 5–7 days elapsed (~45–60 GPU-hours on the M4 Max rig, gated at ~13 GPU-hours in Phase 1; $0 metered spend)
**Dependencies**:
- Frozen eval harness fixes in `165ab8539` (`~/models/finetune/bin/ailang-ft4`)
- Banked Round 6 Phase 0 baselines (`arm 0a`: 7/12 Core slim; `arm 0d`: 18/24 Core full; `arm 0e`: 10/72 single-shot `ft-compact-v1`)
- Parent architecture: [m-eval-finetuning-data-pipeline.md](./m-eval-finetuning-data-pipeline.md)
- Public research log: `docs/docs/finetuning/` (`pilot-5.md`, `field-notes.md`, `decisions.md`)

## Related Documents

- [m-eval-finetuning-data-pipeline.md](./m-eval-finetuning-data-pipeline.md) — Umbrella capture-to-QLoRA architecture, hardware benchmarks, and Pilots 1–5 history.
- [m-finetune-round6-useful-12b.md](../../archive/2026-12/m-finetune-round6-useful-12b.md) — Round 6 plan (halted 2026-12-01 at 44/72 samples of `f1`; Phase 0 baselines and `stdlib_reference.py` / `synth_compare.py` carry forward into this doc).
- `docs/docs/finetuning/field-notes.md` — Operational lessons 1–26.

---

## Problem Statement

After six fine-tuning rounds on `mlx-community/gemma-4-12B-it-4bit`, no adapter has yet matched the untrained Gemma 4 12B model given the full ~27k-token teaching prompt (`18/24 = 75%` on the 12 Core agent benchmarks; `28/72 = 39%` single-shot). Round 6 (`f1`) was halted at 44/72 single-shot samples on 2026-12-01 (`2a1062615`).

Pairing the **exact 44 completed `(benchmark, trial)` samples** across all historical arms (V1) exposes why both Run e and Round 6 regressed:

| Arm | Pass (`n=44` paired) | Real Compile (`<12k` tok) | Hit 12k Limit | Median Output Tokens |
|---|---|---|---|---|
| **Untrained 12B + Full prompt** *(the bar)* | **18/44 (40.9%)** | **20/35 (57.1%)** | 9 | 5,181 |
| **Pilot-5 Run c + Slim** *(code-only, 2 ep @ 5e-5)* | **8/44 (18.2%)** | **18/42 (42.9%)** | 2 | 466 |
| **Untrained 12B + Compact** *(`ft-compact-v1` control)* | **3/44 (6.8%)** | **6/30 (20.0%)** | 14 | 8,781 |
| **Round 6 `f1` + Compact** *(code-only, 1 ep @ 2e-5)* | **3/44 (6.8%)** | **5/37 (13.5%)** | 7 | **509** |
| **Pilot-5 Run e + Slim** *(Neon prose + template thoughts)* | **2/44 (4.5%)** | **7/41 (17.1%)** | 3 | 1,029 |

### Root-Cause Audit (Systemic, Verified First-Party)

Four concrete defects explain every number in the table above:

1. **Chat-template `<|think|>` / `<channel|>` mode corruption in `train2.py` (V2, V3):**
   - In Gemma 4's chat template, `enable_thinking=True` injects `<|turn>system\n<|think|>\n<turn|>` and leaves `<|turn>model\n` open so the model generates `<|channel>thought\n...\n<channel|><code><turn|>`.
   - Conversely, `enable_thinking=False` with `add_generation_prompt=True` omits `<|think|>` and **pre-fills `<|turn>model\n<|channel>thought\n<channel|>`**, so non-thinking answers *also* begin immediately after `<channel|>`.
   - `tools/finetune/train2.py` hard-codes `KW = {"enable_thinking": True}` (`train2.py:39`). When fed an unreasoned example (`Run a`, `Run c`, and Round 6 `f1`, `f2`, and **85% of `f3`** — 2,489 of 2,937 rows), `apply_chat_template(..., add_generation_prompt=False, enable_thinking=True)` renders:
     `<bos><|turn>system\n<|think|>\n<turn|>\n<|turn>user\n...<turn|>\n<|turn>model\nmodule ...<turn|>`
     **omitting `<|channel>thought\n<channel|>` completely**. Every unreasoned step actively trained the adapter to violate Gemma 4's `<|think|>` control gate by emitting raw `module` directly after `<|turn>model\n` (`median_output_tokens = 466–509`, step-0 val loss `1.174–1.87` vs `1.013` when `<|channel>thought` is present).
2. **Off-policy English prose dilution in Run e (V4):**
   - Run e fixed `<|channel>thought` presence by putting ~3M tokens of synthetic off-policy prose (`gemini-4-neon` essays + `thoughts.py` templates) into the unmasked loss (`>70%` of its `4.42M` target tokens). On a rank-32 LoRA adapter (`131.1M` trainable params across 48 layers, V5), spending >70% of gradient updates memorizing foreign English phrasing drove validation loss down (`0.368`) while cutting AILANG compilation from `42.9%` (Run c) to `17.1%`.
3. **Under-training + schedule/optimizer defects in Round 6 (V5, V6):**
   - When `f1` diverged at `5e-5` (under plain `adam` with zero weight decay while fighting the `<|think|>` token mismatch at `iter 220/320`), Round 6 cut both epochs (`2 → 1`) and LR (`5e-5 → 2e-5`), reducing total parameter updates to **20% of Run c's** (`500` updates vs `2,004`). In addition, `pilot5_run.sh` passes `upd` instead of `upd - warmup` to `cosine_decay` `arguments`, which `mlx_lm.tuner.utils.build_schedule` offsets by `warmup + 1` (V6).
4. **80% of the verified AILANG codebase remains unused (V7, V8):**
   - Every Pilot-5/6 mix trained on the same `~1,510` short repo files (`≤150` lines) + `491` benchmark solutions. Left completely unused on disk: **`938` train-split production `.ail` modules (`>150` lines, `497,646` lines, `39,496` top-level `func` declarations)** in `data-p5/repo.split.jsonl`, **`591` `examples/**/*.ail` files** (including the 63 canonical stdlib/core files created under `D-FT-5`), and **`~1,500` verified compiler-error → fix pairs** in `stale/` and `onpolicy*/`.
5. **Queue scripts did not gate on `gate6.py` (V9):**
   - `tools/finetune/round6/phase4_chain.sh` checked only `state/test.done` (exit code 0 of the eval runner), not `gate6.py`'s verdict.

**Impact:** Without fixing the `<|think|>` / `<channel|>` rendering mismatch and training on pure AILANG code + same-family reasoning, additional GPU hours on `f2`/`f3` would repeat `f1`'s thinking collapse and syntax under-fitting.

---

## Goals

**Primary Goal:** Train and verify **AILANG 12B** (`<org>/ailang-gemma-4-12b`) served under `ft-compact-v1` (~2,082 tokens) so that it **matches or beats Untrained Gemma 4 12B + Full 27k Prompt on the 12 Core held-out agent benchmarks** (`≥18/24` passes, `≥16/24` tolerance floor per `D-FT-24`) at **≤50% median wall-clock time per task**.

**Success Metrics:**
- **Step-0 format sanity (M1):** Mode-consistent rendering reduces step-0 validation loss on pure-code validation items by `≥0.25` nats vs `f1`'s broken `<|think|>` render (`1.174`), verified before optimizer step 1.
- **Phase 1 fast gate (`g1`, ~13 GPU-h total):** On the 72-sample held-out single-shot test under `ft-compact-v1` (`12,000` token cap), `g1` passes **`≥18/72` (`+8` over `untrained + compact`'s `10/72`, `gate6.py` exit 0)** while preserving active `<|channel>thought` reasoning (`median_output_tokens ≥ 1,200`, non-limit compile rate `≥40%`).
- **Phase 2/3 full corpus (`g2`):** Passes **`≥18/24` (`≥16/24` floor)** on the `2 × 12` Core held-out agent benchmark suite via `ailang-ft4` under `ft-compact-v1`, with median wall-clock per task `≤0.5×` of `arm 0d`, and zero `gate6.py`-ungated multi-day runs.

---

## High-Impact Decisions

| Decision | Why High Impact | Chosen By | Deadline | Change Cost |
|----------|-----------------|-----------|----------|-------------|
| **D1: Mode-consistent dual rendering in `train2.py`** — unreasoned code items render with `enable_thinking=False` prefill (`...<\|channel>thought\n<channel\|>` masked `0`, code masked `1`); reasoned & tool items render with `enable_thinking=True` (`<\|think\|>` + `<\|channel>thought` masked `1`) | Eliminates `<\|think\|>` control-token corruption while allowing 100% pure-AILANG loss on unreasoned corpus files | human | design | med |
| **D2: Same-family Context Distillation for reasoning** — generate `<\|channel>thought` targets on the 75 training benchmarks from `Untrained Gemma 4 12B + Full 27k Prompt` (kept only when `ailang run` matches expected stdout), replacing off-policy `gemini-4-neon` essays | Keeps reasoning 100% on-policy for Gemma 4's tokenizer and native thought distribution; eliminates prose capacity dilution | human | design | med |
| **D3: Full verified AILANG corpus expansion (~8k–10k items)** — add AST/declaration prefix-completions from the `938` long `.ail` modules (`$0`, zero LLM calls), verified `examples/`, `502` stdlib reference entries, and `~1,500` compiler error→fix pairs | Uses the remaining 80% of our verified AILANG codebase (`497k` lines) with zero unverified targets | human | design | med |
| **D4: Keep Round 6's frozen bar (`arm 0d`: 18/24 Core, `arm 0e`: 10/72 compact, `ft-compact-v1`)** — all Round 7 evals use `ailang-ft4` and `ft-compact-v1` unchanged | Preserves strict apples-to-apples comparability with Round 6 Phase 0 baselines (`D-FT-24`) | human | design | high |
| **D5: Hard programmatic gate (`gate6.py` exit 0) in queue runner** — no Phase 2 full-corpus training starts unless Phase 1 (`g1`) clears `gate6.py` (or triggers its single `5..7` re-run rule) | Prevents unattended GPU burn on failed recipes (fixes Field Note 24 & Round 6 `phase4_chain.sh`) | agent | design | low |
| **D6: `AdamW` (`weight_decay=0.01`, `lr=3e-5`, grad clip `1.0`) + corrected cosine decay horizon (`upd - warmup`)** | Stabilizes 48-layer rank-32 LoRA updates without cutting effective learning budget by 5× | agent | design | low |
| **D7: Add AILANG self-verification (`synth_verify.py`: Z3 `ailang ai-check` + `ailang test` inline tests) and retain `grad_checkpoint: true` at `max_seq_length: 12288`** *(amended 2026-12-02)* | `Arm 0d` audit showed `4/6` failures (`api_call_json`, `merge_sort`, `pipeline` ×2) were `logic_error`s and `0%` of training episodes used `ai-check`/`test`; `synth_verify.py` stays active (`509` verified items). Testing `grad_checkpoint: false` during `train_g1`'s `ckpt2000` resume hit `RuntimeError: [METAL] Command buffer execution failed: Insufficient Memory (00000008:kIOGPUCommandBufferCallbackErrorOutOfMemory)` on the first `12,288`-token backward pass (48 layers + `262,144` vocab exceeded `107.5 GiB` Metal working set), so `pilot5.yaml` restored `grad_checkpoint: true` (`~18.8 GB` peak, `0` OOM; `grad_checkpoint: false` is viable only for `<=4k` context) | human | Phase 2 | low |

### Design Freeze

Before implementation and GPU runs begin, these must be approved by Mark:

- [x] **D1:** Mode-consistent dual rendering (`enable_thinking=False` prefill for code-only corpus; `enable_thinking=True` for Gemma-4-reasoned & agent episodes) — *Approved by Mark, 2026-12-01*
- [x] **D2:** Same-family Context Distillation (`Gemma 4 12B + Full Prompt` → `ft-compact-v1` student on the 75 training benchmarks) instead of off-policy teacher essays — *Approved by Mark, 2026-12-01*
- [x] **D3:** Full AILANG corpus expansion (`938` long modules split into prefix→declaration completions + `examples/` + `502` stdlib refs + `~1,500` compiler repairs) — *Approved by Mark, 2026-12-01*
- [x] **D4:** Retain frozen Round 6 baselines (`arm 0d` = 18/24 Core agent; `arm 0e` = 10/72 compact single-shot; serving prompt = `ft-compact-v1`) — *Approved by Mark, 2026-12-01*
- [x] **D7:** Add Z3 `ailang ai-check` counterexample-repair + `ailang test` inline-test episodes via `synth_verify.py` into `g2`, and keep `grad_checkpoint: true` for `max_seq_length: 12288` after `grad_checkpoint: false` hit `[METAL] Insufficient Memory` on the first 12k backward pass — *Approved & amended by Mark, 2026-12-02*

## Deferred Decisions

The following are intentionally left open for bounded resolution during execution:

- **Exact prefix-split chunking parameters (`max_target_lines`, stride per near-dup group) in `split_long_modules.py`** — `agent` may choose to keep total Phase 2 mix in the `8,000–10,500` example / `~18–24M` token band (`≤24` GPU-h training).
- **Prompt dropout fraction (`15%–20%` `ft-none` vs `80%–85%` `ft-compact-v1` on pure-code items)** — `agent` may choose based on M1/Phase 1 validation loss so weights internalize syntax rather than over-relying on `ft-compact-v1`.
- **Phase 4 contingency (`fine_tune_type: dora` vs lightweight compiler-verified RLVR / iterative STaR on the 75 training tasks)** — `human at Phase 3 review`, invoked *only* if `g2` passes Phase 1's language gate (`≥45%` compile) yet lands `14–15/24` on Core agent.
- **Harness empty-stop single retry (`--retry-empty-stop`)** — `human after Phase 3`, kept OFF during Phase 3 scoring so `arm 0d` (`18/24`) remains 100% unconfounded, then measured as an orthogonal harness uplift.

---

## Solution Design

### Overview

Round 7 separates **teaching AILANG syntax/types/stdlib** from **preserving Gemma 4's native reasoning and agent tool loop**, while training both jointly in a mode-consistent token format:

1. **Pure-AILANG items (`enable_thinking=False` prefill, `mask=0` through `<|channel>thought\n<channel|>`, `mask=1` on verified AILANG code):** Teaches syntax, HM types, effect rows, stdlib signatures, real production module completions, and compiler error→fix repairs with **100% of gradient tokens on verified AILANG code** and **0 gradient touches on `<|think|>` or `<|channel>thought`**.
2. **Context-Distilled Reasoning & Agent Episodes (`enable_thinking=True`, `<|think|>` in system, `mask=1` on `<|channel>thought\n...\n<channel|>` + code/tool_call):** Uses passing native `<|channel>thought` traces harvested from `Untrained Gemma 4 12B + Full 27k Prompt` on the **75 training-split benchmarks** (plus `synth_compare.py`'s replayed `ailang docs` + stdout-comparison `edit` episodes), teaching the student to produce the same winning AILANG plans when given only the 2k `ft-compact-v1` prompt.

### Architecture

```mermaid
flowchart LR
  subgraph S1["Pure-AILANG Corpus (enable_thinking=False prefill)"]
    A1["1,510 short repo modules"]
    A2["~3,000 slices from 938 long repo modules"]
    A3["~450 verified examples/ (x2)"]
    A4["502 stdlib reference cards"]
    A5["~1,500 verified check error->fix pairs"]
  end
  subgraph S2["On-Policy Thinking & Agent Slice (enable_thinking=True)"]
    B1["Context Distillation: Gemma 4 12B + Full Prompt -> passing thoughts + code (75 train tasks)"]
    B2["470 replayed lean-pi episodes (synth_compare.py: docs lookup + stdout diff + edit)"]
    B3["Self-Verification (synth_verify.py): Z3 ai-check counterexample->edit + ailang test helper isolation + verified contracts"]
  end
  S1 --> T["train2.py Mode-Consistent Renderer\n(AdamW lr=3e-5, clip=1.0, rank 32)"]
  S2 --> T
  T --> G1["Phase 1: g1 (~2.7k mix, ~8h GPU)\nHard Gate: gate6.py >= 18/72"]
  G1 -->|PASS| G2["Phase 2: g2 Full Mix (~9k+ items, grad_checkpoint: true)"]
  G2 --> E["Phase 3: Core Agent Eval (2x12 tasks vs 18/24 bar)"]
```

**Components:**

1. **Mode-Consistent Renderer (`tools/finetune/train2.py`):**
   - For multi-turn episodes (`tools` present or `len(msgs) > 2`) or single-turn items with non-empty `reasoning`: existing `enable_thinking=True` path (`<|think|>` active; asserts `<|channel>thought\n...\n<channel|>` in every unmasked assistant span with `weight != 0`).
   - For single-turn code-only items (`len(msgs) == 2`, `tools is None`, empty `reasoning`): builds `prompt = tok.apply_chat_template(msgs[:1], add_generation_prompt=True, tokenize=True, return_dict=False, enable_thinking=False)` (verified to end with `['\n', '<|channel>', 'thought', '\n', '<channel|>']` and NO `<|think|>`, V3) with `mask = 0`, concatenated with `tok.encode(content + "<turn|>\n", add_special_tokens=False)` with `mask = 1`.
   - Assertion gate: raises `ValueError` if *any* sequence containing `<|think|>` has an unmasked (`mask == 1`) assistant turn that does not start with `<|channel>thought\n`. This makes the Round 6 / Run c format bug impossible by construction.

2. **Same-Family Context Distiller (`tools/finetune/distill_gemma4.py`, new ~180 LOC):**
   - Runs `gemma4:12b-mxfp8` locally via Ollama behind `trace_proxy.py` on the **75 training-split benchmarks** (`~/models/finetune/train_benchmarks.txt`, hard-checked against `heldout.json` + `retired_excluded`), with the **full teaching prompt** (`max_tokens=8000`, 3 samples/task = 225 generations; Ollama prefix-caches the 27k prompt in ~1s/request).
   - Extracts raw `<|channel>thought` reasoning + code from every sample that passes `ailang check` and `ailang run` (`stdout_ok`), trims degenerate repetition loops if any, and emits `context_distilled.jsonl` rendered for the student under `ft-compact-v1`.

3. **Long-Module Declaration Splitter (`tools/finetune/split_long_modules.py`, new ~220 LOC):**
   - Reads the `938` `split == "train"` modules (`>150` lines) from `data-p5/repo.split.jsonl` (already 5-gram near-dup grouped and `ailang check`-verified; held-out paths excluded via `stdlib_reference.heldout_path`).
   - Splits at top-level `type` / `func` / `export func` / `pure func` boundaries: `user` prompt carries `ft-compact-v1` + module header/imports/preceding declarations + the next function signature(s) to implement; `assistant` target carries the verified function implementation block (`30–120` lines), inheriting the module's `neardup` group ID so train/valid never straddles a group.

4. **Unified Round 7 Mix Builder & Enforced Queue (`tools/finetune/build_mix7.py`, `tools/finetune/round7_run.sh`):**
   - **Mix `g1` (Phase 1 Fast Gate, ~2,750 train items, ~8 GPU-h):** `f2`'s 2,489 single-turn items (`1,510` short repo + `491` bench + `488` stdlib ref) rendered mode-consistently (`enable_thinking=False` prefill) **+** the `~250–350` Context-Distilled `Gemma 4 12B` reasoned benchmark solutions (`enable_thinking=True`). Tests D1 + D2 + D6 directly against `f1`/`f2` with minimal variables changed!
   - **Mix `g2` (Phase 2 Full Corpus + Agent, `8,047` items, `grad_checkpoint: true`):** `g1` **+** `~3,000` long-module declaration completions (`2,022` built) **+** verified `examples/` (`×2`) **+** `~1,500` verified compiler error→fix pairs **+** `470` `synth_compare.py` agent episodes (with initial write thoughts upgraded from Context-Distilled Gemma 4 thoughts where benchmark IDs match) **+** three `synth_verify.py` self-verification slices (`509` items replayed end-to-end against `Z3 4.16.0` + pinned `ailang`). Trained with `grad_checkpoint: true` (`~18.8 GB` peak Metal allocation at `max_seq_length: 12288`) after `grad_checkpoint: false` hit `[METAL] Insufficient Memory` on the first 12k backward pass (`D7` amended 2026-12-02).
   - **Hard Gate Enforcement:** `round7_run.sh` invokes `gate6.py` after `g1` single-shot testing and aborts with a clear report if `rc != 0` (handling `rc == 2` single re-run automatically).

5. **Self-Verification Episode Generator (`tools/finetune/synth_verify.py`, D7):**
   - Addresses the `Arm 0d` finding that `4/6` Core failures (`api_call_json`, `merge_sort`, `pipeline` ×2) were `logic_error`s and `0%` of prior episodes invoked `ailang ai-check` or `ailang test`.
   - Emits three verified slices: (a) **Z3 counterexample → `edit` episodes** (`ailang ai-check` emits `$p_...` witness, model edits condition until `outcome == "verified"`), (b) **Inline `tests [(in, out)]` + `ailang test` helper isolation** (tuple test tables `((a, b), expected)` attached to pure helpers before `main()` runs), and (c) **Single-turn verified contracts & inline tests** (`requires`, `ensures`, and tuple test syntax).

### Conflict Surface and Reuse

No compiler, parser, typechecker, stdlib, or Go eval-harness code is modified. All changes are confined to `tools/finetune/` and `docs/docs/finetuning/`.

| Artifact | Status Today | Round 7 Action |
|---|---|---|
| `tools/finetune/train2.py` | Patches Jinja `tool_calls` guard; forces `enable_thinking=True` on all items; opt-in grad clip | **Extend (~45 LOC):** mode-consistent dual rendering (`enable_thinking=False` prefill when `reasoning` is empty on single-turn; invariant assertion that `<\|think\|>` implies `<\|channel>thought\n`); `step0_check` flag |
| `tools/finetune/pilot5.yaml` & `pilot5_run.sh` | Plain `adam`, `cosine_decay` passes `upd` instead of `upd - warmup`; `grad_checkpoint: true` | **Edit (~20 LOC):** `optimizer: adamw` (`weight_decay: 0.01`), fix `upd_decay = max(1, upd - warmup)`, keep `grad_checkpoint: true` at `max_seq_length: 12288` (`D7` amended after testing `false` hit `[METAL] Insufficient Memory` on 12k backward pass) |
| `tools/finetune/stdlib_reference.py` & `data-p6/reference.jsonl` | 502/502 verified stdlib entries | **Reuse unchanged** |
| `tools/finetune/synth_compare.py` & `mix-pilot6-f3-compact/episodes.jsonl` | 448 train / 22 valid replayed lean-pi episodes (`ailang docs` + stdout diff + `edit`) | **Reuse** (`episodes.jsonl` validated; optionally swap initial write template thought for distilled native Gemma 4 thought on matching train benchmarks) |
| `tools/finetune/synth_verify.py` | Added in Round 7 Phase 2 (D7) | **Create:** generates and replays Z3 `ailang ai-check` counterexample→edit, `ailang test` inline helper-isolation, and single-turn contract/test items against `Z3 4.16.0` + pinned `ailang` |
| `tools/finetune/gate6.py` & `singleshot_score.py` | Paired single-shot gate (`PASS >= +8`, `RERUN +5..+7`) | **Reuse unchanged** as mandatory stage blocker |
| `tools/finetune/distill_gemma4.py` | Does not exist (V10) | **Create (~180 LOC):** same-family Context Distillation on the 75 training benchmarks |
| `tools/finetune/split_long_modules.py` | Does not exist (V10) | **Create (~220 LOC):** deterministic declaration-boundary splitter for the 938 long verified `.ail` modules |
| `tools/finetune/build_mix7.py` & `tools/finetune/round7_run.sh` | Do not exist | **Create (~250 LOC + ~90 LOC):** builds `g1` and `g2` with leakage/token/format gates and runs the `gate6.py`-guarded pipeline |

### Implementation Plan

**Phase 0: Finalize Round 6 Record & Step-0 Verification (~1 hour CPU, ~5 min GPU)**
- [ ] Score and log the stopped 44-sample `f1` reading in `docs/docs/finetuning/pilot-5.md` and mark `m-finetune-round6-useful-12b.md` superseded by Round 7.
- [ ] Implement mode-consistent dual rendering in `train2.py` + unit tests in `test_train2_render.py` verifying token alignment, `<channel|>` boundary, and the `<|think|>` invariant.
- [ ] Fix `adamw` + `upd - warmup` schedule math in `pilot5.yaml` / `pilot5_run.sh`.
- [ ] Run a 1-batch step-0 validation loss check (`iters=1` eval-only) comparing old `<|think|>` unreasoned render vs mode-consistent prefill on `mix-pilot6-f1-compact/valid.jsonl` (must drop step-0 val loss by `≥0.25`).

**Phase 1: Context Distillation + Fast Gate `g1` (~3.5 GPU-h distill + ~8.5 GPU-h train + ~1.5 GPU-h eval ≈ 13.5 GPU-h)**
- [ ] Build `distill_gemma4.py` and harvest verified passing `<|channel>thought` + code outputs from `Untrained Gemma 4 12B + Full Prompt` across the 75 training benchmarks (`train_benchmarks.txt`).
- [ ] Build `g1` (`f2` pure-code mode-consistent + distilled Gemma 4 reasoned benchmark solutions under `ft-compact-v1`, 1.5 epochs, `lr=3e-5`, `adamw`, `FT_GRAD_CLIP=1.0`).
- [ ] Train `g1`, fuse + `preserve_multimodal.py` + `ollama create -q mxfp8`, and run the 72-sample single-shot gate (`ft-compact-v1`, `12,000` token cap) scored by `gate6.py` against `arm 0e` (`10/72`).
- [ ] **Hard Gate Check:** Require `gate6.py` PASS (`≥18/72`, or single re-run if `15..17/72`), `median_output_tokens ≥ 1,200`, and real compile rate `≥40%`. Stop and diagnose if missed.

**Phase 2: Full Verified AILANG Corpus + Self-Verification Mix `g2` (~2 hours CPU + ~22 GPU-h train with `grad_checkpoint: true`)**
- [ ] Build `split_long_modules.py` over the `938` long train modules in `data-p5/repo.split.jsonl`, extract verified `examples/` (`×2`), and re-verify the `~1,500` compiler error→fix pairs (`stale_pairs_opus.jsonl` + `onpolicy*`) against `~/models/finetune/bin/pinned/ailang`.
- [ ] Build and replay `synth_verify.py` against `Z3 4.16.0` + pinned `ailang` to produce the three self-verification slices: Z3 `ailang ai-check` counterexample (`$p_...`) → `edit` episodes, inline `tests [(in, out)]` + `ailang test` helper-isolation episodes, and single-turn verified `requires`/`ensures` & tuple test items.
- [ ] Combine into `g2` (`~8,500–10,000+` train items: pure-code language + repairs + stdlib refs + Context-Distilled Gemma 4 thoughts + `448` `synth_compare.py` agent episodes + `synth_verify.py` self-verification slices), asserting zero held-out or train/valid group overlap.
- [ ] Train `g2` (`1.5` epochs, `lr=3e-5`, `adamw`, `FT_GRAD_CLIP=1.0`, `grad_checkpoint: true` at `~18.8 GB` Metal working set for `max_seq_length: 12288`, `SAVE_EVERY=250`), serve in Ollama.

**Phase 3: Held-Out Evaluation Against the Frozen Bar (~1.5 GPU-h single-shot + ~3 GPU-h Core agent)**
- [ ] Run 72-sample single-shot test under `ft-compact-v1` (`gate6.py` + `ailang eval-paired`).
- [ ] Read one full agent transcript end-to-end (Field Note 23), then run `2 × 12 = 24` Core held-out agent trials (`ailang-ft4`, `--tool-policy lean`, `--prompt-version ft-compact-v1`) paired against `arm 0d` (`18/24`, median wall-clock comparison).
- [ ] Run the 12 Stretch tasks (`1` trial, reported non-gating) and publish results in `docs/docs/finetuning/pilot-7.md` + `decisions.md`.

---

## Examples

### Token-Level Before vs. After on Pure-Code Corpus Items (`train2.py`)

**Before (Round 6 `f1`/`f2`/`f3` base — broken `<|think|>` without `<|channel>thought`):**
```text
Prompt (mask=0): <bos><|turn>system\n<|think|>\n<turn|>\n<|turn>user\n[ft-compact-v1 + Task]<turn|>\n<|turn>model\n
Target (mask=1): module benchmark/solution\n...<turn|>\n
                 ^ FIGHTS <|think|>: base model expects <|channel>thought\n here!
```

**After (Round 7 D1 — mode-consistent `enable_thinking=False` prefill for code-only items):**
```text
Prompt (mask=0): <bos><|turn>user\n[ft-compact-v1 + Task]<turn|>\n<|turn>model\n<|channel>thought\n<channel|>
Target (mask=1): module benchmark/solution\n...<turn|>\n
                 ^ EXACT post-<channel|> position; ZERO gradient on <|think|> or <|channel>thought!
```

**And on Context-Distilled / Agent Items (Round 7 D1 + D2 — `enable_thinking=True`):**
```text
Prompt (mask=0): <bos><|turn>system\n<|think|>\n...[ft-compact-v1 + Task]<turn|>\n<|turn>model\n
Target (mask=1): <|channel>thought\n[Gemma 4's own verified AILANG plan]\n<channel|>module benchmark/solution\n...<turn|>\n
```

---

## Success Criteria

- [x] `test_train2_render.py` passes with new tests covering mode-consistent `enable_thinking=False` prefill, `<channel|>` alignment, and the `<|think|>`-requires-`<|channel>thought` guard (TST-FT7-01) — *8/8 unit tests + real tokenizer verified 2026-12-01*
- [x] Step-0 validation loss on `mix-pilot6-f1-compact/valid.jsonl` drops by `≥0.25` under mode-consistent rendering before any training begins (TST-FT7-02) — *Measured 2026-12-01: `0.9101` vs `1.1740` (`-0.2639`)*
- [ ] Zero held-out benchmark IDs, retired IDs, `_vN` variants, or held-out paths appear in `context_distilled.jsonl`, `long_splits.jsonl`, `g1`, or `g2`, and zero `neardup` groups straddle `train` and `valid` (TST-FT7-03)
- [ ] Phase 1 `g1` passes `gate6.py` (`≥18/72` on `ft-compact-v1`, exit 0) with `median_output_tokens ≥ 1,200` before `g2` training starts (TST-FT7-04)
- [ ] Phase 3 `g2` meets the frozen Core agent bar (`≥18/24`, `≥16/24` tolerance floor, `≤0.5×` median wall-clock per task vs `arm 0d`) and results are published in `docs/docs/finetuning/` (TST-FT7-05)

## Testing Strategy

| ID | Level | Given / When / Then |
|----|-------|---------------------|
| TST-FT7-01 | unit | Given single-turn unreasoned, single-turn reasoned, and multi-turn tool episodes, when processed by `train2._episode_process_tokens`, then unreasoned items contain no `<\|think\|>` and mask through `<channel\|>`, reasoned/tool items contain `<\|think\|>` and unmasked `<\|channel>thought\n`, and any `<\|think\|>` turn lacking `<\|channel>thought\n` raises `ValueError` |
| TST-FT7-02 | integration | Given `gemma-4-12B-it-4bit` and `mix-pilot6-f1-compact/valid.jsonl`, when evaluated at step 0, then mode-consistent loss is `≤0.92` (vs `1.174` in `f1`) |
| TST-FT7-03 | unit | Given `g1` and `g2` directories, when audited against `tools/finetune/heldout.json` and `neardup.py` group IDs, then held-out intersection is `0` and `train_groups ∩ valid_groups` is `0` |
| TST-FT7-04 | integration | Given `g1` single-shot outputs and `arm 0e`, when `gate6.py` runs in `round7_run.sh`, then `rc != 0` halts the queue before `g2` |
| TST-FT7-05 | integration | Given `2 × 12` Core agent runs of `g2` (`ft-compact-v1`) and `arm 0d` (`full`), when paired via `ailang eval-paired`, then pass count and median wall-clock verdict are emitted reproducibly |

---

## Verification Log

Every technical, tokenizer, file-existence, and negative-existence premise in this document was verified first-party on 2026-12-01 before authoring:

| # | Claim | How Checked | Result |
|---|---|---|---|
| V1 | Stopped Round 6 `f1` paired against historical arms on the 44 completed samples: `f1` = `3/44` pass (`6.8%`), `5/37` non-limit compile (`13.5%`), median `509` tokens vs `untrained+compact` `3/44` (`20.0%` compile, `8,781` tok) and `run-c+slim` `8/44` (`42.9%` compile, `466` tok) | Python script loading `eval_results/finetune-pilot5/singleshot/ollama-gemma4-12b-p5f1/ft-compact-v1-max12000.partial-stopped-20261201` intersected with `ollama-gemma4-12b/{ft-compact-v1-max12000,full}` and `p5{c,e}/slim` | Confirmed exact (`n=44` shared keys) |
| V2 | `train2.py` renders unreasoned examples under `enable_thinking=True` as `<bos><\|turn>system\n<\|think\|>\n<turn\|>\n<\|turn>user\n...<turn\|>\n<\|turn>model\nmodule ...<turn\|>\n` with NO `<\|channel>thought` span | Ran `AutoTokenizer.from_pretrained("~/models/gemma-4-12B-it-4bit")` through `train2._render` on unreasoned vs reasoned messages | Confirmed exact |
| V3 | `apply_chat_template(..., add_generation_prompt=True, enable_thinking=False)` omits `<\|think\|>` and ends with `['\n', '<\|channel>', 'thought', '\n', '<channel\|>']`, placing target token 0 (`module`) immediately after `<channel\|>` | Ran Gemma 4 tokenizer with `enable_thinking=False, add_generation_prompt=True` + `tok.encode("module a/b\n<turn\|>\n", add_special_tokens=False)` | Confirmed exact (`Last 5 prefill tokens: ['\n', '<\|channel>', 'thought', '\n', '<channel\|>']`) |
| V4 | `mix-pilot6-f3-compact` contains `2,489` unreasoned `f2` rows (`85%`) + `448` episodes (`15%`), and `mix-pilot5e` had `6,950` reasoned turns across `3,519` items | Inspected `~/models/finetune/mix-pilot6-f3-compact/mix_report.json`, `mix-pilot6-f2-compact/mix_report.json`, and `mix-pilot5e/mix_report.json` | Confirmed (`2489 / 2937 = 84.7%`) |
| V5 | `f1` trained `131.138M` LoRA params (`1.101%`) across linear/MLP/attn layers only (`Non-layer LoRA tensors: []`), using `optimizer: "adam"` (no weight decay) | Inspected `~/models/finetune/pilot5/f1/adapters/adapter_config.json`, `adapters.safetensors` tensor keys, and `train.diverged*.log` | Confirmed (`131,138,048` params, `Non-layer: []`) |
| V6 | `mlx_lm.tuner.utils.build_schedule` joins `warmup_fn` and `bound_schedule_fn` at `[warmup_steps + 1]`, so passing `upd` in `pilot5_run.sh` (`line 43`) stretches cosine decay to `warmup + upd` optimizer updates | `inspect.getsource(mlx_lm.tuner.utils.build_schedule)` and `mlx_lm.tuner.trainer.train` in `~/models/finetune/.venv` (`mlx_lm 0.32.2`) | Confirmed exact |
| V7 | `data-p5/repo.split.jsonl` holds `938` train-split modules `>150` lines totaling `497,646` lines and `39,496` top-level `func` declarations, unused by `build_mix5.py` | Scanned `~/models/finetune/data-p5/repo.split.jsonl` on CPU | Confirmed (`938` modules, `497,646` lines, `39,496` funcs) |
| V8 | Additional verified assets on disk: `examples/**/*.ail` (`591` files, `367` under `examples/runnable/`), `data-p6/reference.jsonl` (`502` lines), `stale/stale_pairs_opus.jsonl` (`826` lines), `onpolicy/onpolicy_pairs_v2.jsonl` (`349`), `onpolicy-r2/onpolicy_pairs.jsonl` (`374`) | Counted on disk in repo and `~/models/finetune/` | Confirmed exact |
| V9 | `tools/finetune/round6/phase4_chain.sh` checks only `[ -f "$FT/pilot5/$1/state/$2.done" ]` and never invokes `gate6.py` | Read `tools/finetune/round6/phase4_chain.sh` (`f4c3dcab2`) | Confirmed |
| V10 | Negative-existence checks: no existing script performs Gemma 4 context distillation (`distill_gemma4.py`), long-module declaration splitting (`split_long_modules.py`), or mode-consistent `enable_thinking=False` prefill in `tools/finetune/` | Listed all files in `tools/finetune/` and read `train2.py`, `build_mix5.py`, `build_mix5d.py`, `reason5.py` | Confirmed absent |
| V11 | `DoRALinear` (`fine_tune_type: dora`) exists in `mlx_lm 0.32.2` and implements `.fuse(dequantize=True)` on `QuantizedLinear` | `inspect.getsource(mlx_lm.tuner.dora.DoRALinear.fuse)` in `~/models/finetune/.venv` | Confirmed available as Phase 4 contingency |
| V12 | Live `Z3 4.16.0` `ailang ai-check` (`42 ms` counterexample `$p_x = 0` on `if x < 0 then 1 else x` under `requires { x >= -100 } ensures { result > 0 }` despite passing type-check + 100 random property tests; `4.7 ms` proof on `x <= 0`) + `Arm 0d` `4/6` `logic_error`s (`api_call_json`, `merge_sort`, `pipeline` ×2) & `0%` prior `ai-check`/`test` usage + `train_g1` `grad_checkpoint: true` vs `false` check (`18.8 GB` steady-state vs `[METAL] Insufficient Memory` on 12k backward pass) | Ran pinned `ailang ai-check` with `Z3 4.16.0` on `clampPos`, audited `Arm 0d` failures + prior episodes, inspected `IOAccelerator` during `train_g1`, and tested `grad_checkpoint: false` on the `ckpt2000` resume (`train_g1` at `max_seq_length: 12288`) (2026-12-02) | Confirmed (`42 ms` witness / `4.7 ms` proof; `grad_checkpoint: false` passed forward-only val at `~7.4 GB` RSS / `val = 0.434` then threw `RuntimeError: [METAL] Command buffer execution failed: Insufficient Memory (00000008:kIOGPUCommandBufferCallbackErrorOutOfMemory)` on the `0 / 1,814` backward pass across `48` layers + `262,144` vocab; restored `grad_checkpoint: true` at `~18.8 GB` peak with `0` OOM at `12k` context; `false` viable only for `<=4k` context) |

---

## Non-Goals

- Changing AILANG compiler, parser, typechecker, or stdlib semantics.
- Replacing `ft-compact-v1` (~2,082 tokens) with zero prompt (`ft-none` is used only as minor training dropout so weights internalize syntax; serving always includes `ft-compact-v1`).
- Multimodal vision/audio restoration (`D-FT-21` — deferred until text model clears the Core agent bar).
- Modifying `arm 0d` or `arm 0e` harness behavior before Phase 3 is scored (any empty-stop retry is evaluated strictly *after* the unconfounded comparison).

## Timeline

| Day | Phase | Work | GPU Hours |
|---|---|---|---|
| Day 1 | Phase 0 + 1a | Log `f1` final state; `train2.py` mode-consistent render + step-0 check; launch `distill_gemma4.py` on 75 train benchmarks | ~3.5 h |
| Day 1–2 | Phase 1b | Build & train `g1` (~2.75k items, 1.5 ep), serve, run 72-sample `gate6.py` single-shot gate | ~10 h |
| Day 2–3 | Phase 2 | Build `split_long_modules.py` + verified `examples/` + repairs → `g2` (~9k items); train `g2` (only after `g1` passes `gate6.py`) | ~22 h |
| Day 4 | Phase 3 | Serve `g2`, run 72-sample single-shot + `2 × 12` Core agent + 12 Stretch agent, read transcripts, publish `pilot-7.md` | ~6 h |
| Day 5 (if needed) | Phase 4 | Contingency only (`dora` or compiler-verified RLVR/STaR on 75 train tasks) | ~12–15 h |

## Risks & Mitigations

| Risk | Likelihood | Mitigation |
|---|---|---|
| Mixing `enable_thinking=False` (no `<\|think\|>`) and `enable_thinking=True` (`<\|think\|>`) still softens thinking length at test time | Low–Med | Phase 1 (`g1`) tests this exact mix for ~10 GPU-h first and requires `median_output_tokens ≥ 1,200` + `gate6.py` PASS before `g2` runs. Up-weighting distilled `<\|think\|>` examples is a 1-flag knob |
| Untrained Gemma 4 12B + Full Prompt passes ~50–60% of the 75 training benchmarks, leaving ~30 harder training tasks without a 12B trace | Med | Sample 3 trials/task at `temp=1.0`; optionally fill any uncovered training benchmarks with `gemma-4-31B-it-4bit` + Full Prompt (same Gemma 4 tokenizer & `<\|channel>thought` format, already on disk at `~/models/`) |
| Long-module splits over-represent one huge repo (e.g., `motoko` or `world`) | Med | Cap slices per `neardup` group (`≤4` slices/module) so no single package dominates `g2` |
| Rig reboot or stale rig-gateway lease mid-queue (hit Round 6 on 2026-12-01) | Med | Checkpoint every 200 steps, acquire a fresh rig lease per stage, and fix `RESUME_FROM` to slice remaining permutation indices deterministically rather than reshuffling seen examples |

## Axiom Compliance

This plan modifies only offline fine-tuning scripts and research documentation; no language or runtime axioms are altered.

| Axiom | Score | Justification |
|-------|-------|---------------|
| A1: Determinism | +1 | Deterministic declaration splitting, deterministiccompiler/stdout verification of all distilled traces, fixed seeds |
| A2: Replayability | +1 | Every agent episode and distilled trace is replayed against pinned `ailang` + `std` before entering any mix |
| A3: Effect Legibility | 0 | No language change |
| A4: Explicit Authority | 0 | No capability change |
| A5: Bounded Verification | +1 | Hard `gate6.py` verification gate enforced between Phase 1 and Phase 2 |
| A6: Safe Concurrency | 0 | Single-holder cooperative `rig-lock.sh` discipline preserved |
| A7: Machines First | +1 | Produces a fast, local AILANG-fluent worker tailored to AILANG's compiler/docs loop |
| A8: Minimal Syntax | 0 | No new syntax |
| A9: Cost Visibility | +1 | $0 metered spend; explicit GPU-hour caps and step-0 preflight check |
| A10: Composability | 0 | Reuses `stdlib_reference.py`, `synth_compare.py`, `gate6.py`, and `ailang-ft4` |
| A11: Structured Failure | 0 | No runtime failure change |
| A12: System Boundary | 0 | No boundary change |

**Net Score: +5.** Zero violations on A1, A3, A4, or A7.
