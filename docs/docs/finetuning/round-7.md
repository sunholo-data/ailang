---
sidebar_position: 11
title: Round 7 (mode-consistent SFT + context distillation)
description: The seventh AILANG 12B fine-tuning round — fixing Gemma 4's <|think|> / <channel|> mode boundary, distilling same-family Gemma 4 reasoning, and scaling to the full verified AILANG codebase.
reviewed: 2026-12-02
reviewBy: 2027-03-02
tier: internal
---

# Round 7: mode-consistent SFT and same-family context distillation

**Status: active ([D-FT-25](./decisions.md), approved 2026-12-01).** Supersedes Round 6 after `f1` was halted at 44 of 72 single-shot samples and a token-level audit uncovered a control-token mismatch in how unreasoned code examples were rendered.

---

## Why Round 6 stopped

Round 6 (`f1`) trained 2,001 code-only examples under `ft-compact-v1` (2,082 tokens) for 1 epoch at `lr=2e-5` (`adam`), and was stopped 44 samples into its 72-sample single-shot evaluation. Pairing the **exact 44 completed `(benchmark, trial)` samples** across earlier arms showed zero gain over the untrained model:

| Arm | Pass (`n=44` paired) | Real Compile (`<12k` tok) | Hit 12k Limit | Median Output Tokens |
|---|---|---|---|---|
| **Untrained 12B + Full prompt** *(the bar)* | **18/44 (40.9%)** | **20/35 (57.1%)** | 9 | 5,181 |
| **Pilot-5 Run c + Slim** *(code-only, 2 ep @ 5e-5)* | **8/44 (18.2%)** | **18/42 (42.9%)** | 2 | 466 |
| **Untrained 12B + Compact** *(`ft-compact-v1` control)* | **3/44 (6.8%)** | **6/30 (20.0%)** | 14 | 8,781 |
| **Round 6 `f1` + Compact** *(stopped at 44/72)* | **3/44 (6.8%)** | **5/37 (13.5%)** | 7 | **509** |
| **Pilot-5 Run e + Slim** *(off-policy prose + templates)* | **2/44 (4.5%)** | **7/41 (17.1%)** | 3 | 1,029 |

Before spending another ~33 GPU-hours on the queued `f3` and `f2` stages, we audited the rendered token IDs and found four coupled causes:

1. **Control-token corruption (`<|think|>` with no `<|channel>thought`):** Under `enable_thinking=True`, Gemma 4 emits `<|turn>system\n<|think|>\n<turn|>` and expects every model reply to open with `<|channel>thought\n...\n<channel|>`. When fed code-only examples with no `reasoning` field (`100%` of `f1`, `100%` of `f2`, and `85%` of `f3`), `train2.py` rendered `<|turn>system\n<|think|> ... <|turn>model\nmodule ...` with **no `<|channel>thought` block at all** — directly training the adapter to ignore `<|think|>` ([Field note 27](./field-notes.md#27-never-train-raw-output-under-an-active-thinking-control-token)).
2. **Off-policy prose dilution in Run e:** Run e kept `<|channel>thought` intact, but >70% of its `4.42M` unmasked target tokens were synthetic English prose from another model family (`gemini-4-neon` essays + `thoughts.py` templates). On a rank-32 LoRA adapter (`131.1M` params), memorizing foreign prose drove validation loss down (`0.368`) while halving AILANG compilation (`42.9% → 17.1%`).
3. **5× smaller optimization budget in `f1`:** Dropping from `2 epochs @ 5e-5` (Run c) to `1 epoch @ 2e-5` under plain `adam` reduced total parameter updates by 80%, leaving syntax under-fit (`13.5%` compile).
4. **80% of our verified AILANG codebase was still untouched:** None of Pilots 1–6 used the `938` long production `.ail` modules (`497,646` lines / `39,496` functions) in `repo.split.jsonl`, and Round 6 omitted `examples/` and the `~1,500` verified compiler error→fix pairs.

---

## The Round 7 design

Round 7 keeps the frozen Round 6 evaluation bar (`arm 0d`: **18 of 24** on the `2 × 12` Core held-out agent suite; `arm 0e`: **10 of 72** single-shot under `ft-compact-v1`; serving prompt = `ft-compact-v1`) and fixes all four root causes:

### 1. Mode-consistent dual rendering (`train2.py`)

Gemma 4's non-thinking generation prompt (`enable_thinking=False, add_generation_prompt=True`) omits `<|think|>` and **pre-fills `<|turn>model\n<|channel>thought\n<channel|>`**, placing token 0 of the code in the **exact post-`<channel|>` position** used after thinking finishes:

- **Pure-AILANG corpus items (no reasoning):** Splice the `enable_thinking=False` prefill (`mask = 0` through `<channel|>`, no `<|think|>`) with the verified AILANG code (`mask = 1`). Every trained token is pure AILANG code, and zero gradient ever touches `<|think|>` or `<|channel>thought`.
- **Reasoned & agent tool items:** Render under `enable_thinking=True` (`<|think|>` present; `mask = 1` covers `<|channel>thought\n...\n<channel|>` + code/tool call), guarded by a hard assertion that raises `ValueError` if any `<|think|>` turn lacks `<|channel>thought\n`.

### 2. Same-family Context Distillation (`distill_gemma4.py`)

Instead of training Gemma 4 to imitate another model's English scratchpads, we use **Untrained Gemma 4 12B + Full 27k Teaching Prompt** as its own teacher on the **75 training-split benchmarks** (strictly excluding all held-out, retired, and `_vN` tasks). Passing runs (`ailang check` + exact `ailang run` stdout match) give **100% on-policy Gemma 4 `<|channel>thought` traces** that the student learns to produce under the 2k `ft-compact-v1` prompt.

### 3. Gated two-step scale-up (`g1` → `gate6.py` → `g2`)

| Stage | Mix & Settings | Purpose & Gate |
|---|---|---|
| **Preflight** | `mix-pilot6-f1-compact/valid.jsonl` at step 0 | Verify mode-consistent rendering drops step-0 validation loss by `≥0.25` vs `f1`'s `1.174` (`≤0.92`) before step 1 |
| **Phase 1 (`g1`)** | `2,489` pure-code items (`1,510` short repo + `491` bench + `502` stdlib ref) + Context-Distilled Gemma 4 reasoned solutions (`1.5` ep, `AdamW`, `lr=3e-5`, clip `1.0`) | Fast test (~10 GPU-h train + test). **Hard `gate6.py` gate:** must reach **`≥18/72`** single-shot passes under `ft-compact-v1` (`+8` over `10/72` untrained) with `median_output_tokens ≥ 1,200` before `g2` can start |
| **Phase 2 (`g2`)** | **`8,047` verified items (`7,680` train / `367` valid, `25.01M` train tok, `4.88M` target tok, `0` group overlap):** `g1` + `2,022` long-module slices + `896` `examples/` (`×2`) + `1,465` compiler error→fix pairs + `470` `synth_compare.py` agent episodes + `509` `synth_verify.py` Z3/`ailang test` items (`279` episodes + `230` modules) | Full language + self-verifying agent model (`grad_checkpoint: true` retained after 12k-ctx Metal OOM check, `~18.8 GB` peak Metal allocation across `12,288`-token sequences) |
| **Phase 3 (Bar)** | `g2` served in Ollama (`mxfp8`, `ft-compact-v1`) | `2 × 12 = 24` Core held-out agent runs via `ailang-ft4` vs `arm 0d` (`18/24` accuracy, `≤0.5×` median wall-clock per task); 12 Stretch tasks reported alongside |

### 4. Teaching AILANG 12B to use Z3 and inline tests (`g2` upgrade)

Auditing the `Arm 0d` baseline (`18/24` Core agent passes) showed that **4 of the 6 failed runs (`api_call_json`, `merge_sort`, `pipeline` ×2) were `logic_error`s**: the 12B model wrote valid AILANG that compiled and ran, yet missed a boundary or helper edge case. Across all prior training data, **0%** of episodes ever invoked `ailang ai-check` (Z3 SMT contract verification) or `ailang test` (inline unit + property tests).

On the rig (`Z3 4.16.0` + pinned `ailang`), a 10-line `clampPos` check illustrates why symbolic verification catches bugs that random testing misses:

```ailang
module benchmark/clamp_pos
export pure func clampPos(x: int) -> int
  requires { x >= -100 }
  ensures  { result > 0 }
{
  if x < 0 then 1 else x
}
```

With `if x < 0 then 1 else x`, the function **passed type-checking and passed 100 random property test cases** (`x = 0` was never randomly sampled). Yet `ailang ai-check` found the exact counterexample (`$p_x = 0`) symbolically in **42 ms**, and verified the `if x <= 0 then 1 else x` fix in **4.7 ms**.

To put AILANG's verification loop into the model's weights for `g2`, `tools/finetune/synth_verify.py` generates **509 compiler- and Z3-verified items** (`279` multi-turn episodes across `42` groups + `230` single-turn modules across `87` groups; `0` held-out leaks) replayed end-to-end against real `Z3 4.16.0` + pinned `ailang`:

1. **Z3 counterexample → `edit` episodes (`120` replayed episodes):** `ailang ai-check` catches a boundary bug that compiles cleanly, emits the concrete witness (`$p_...`), and the model edits the condition (with `weight = 0` on the buggy write) until `outcome == "verified"`.
2. **Inline `tests [(in, out)]` + `ailang test` helper isolation (`99` replayed episodes + `60` clean verified runs):** Multi-function programs attach inline test tables (`((a, b), expected)`) to pure helpers so `ailang test` isolates logic bugs per helper before `main()` runs.
3. **Single-turn verified contracts & inline tests (`230` standalone modules):** Anchors `requires`, `ensures`, and tuple test syntax directly in the language weights.

---

## Live scoreboard

| Stage | Status | Key Metric | Notes |
|---|---|---|---|
| Engineering (`M1–M4`) | ✅ done | `66/66` unit tests + `2,049` long-module slices + `509` Z3/`test` items | Mode-consistent `train2.py`, `split_long_modules.py`, `distill_gemma4.py`, `synth_verify.py`, `build_mix7.py`, `round7_run.sh` |
| Step-0 loss preflight (`M5a`) | ✅ **PASS** | **`0.9101`** (vs `1.1740` in `f1`, **`-0.2639`**) | 22.5% drop on the identical 80 validation batches before step 1 (`≤0.92` target met) |
| Context distillation (`57` train benchmarks) | ✅ **DONE** | **`105/171` (`61.4%`) verified passes**, `40/57` (`70%`) benchmarks covered | Untrained `gemma4:12b-mxfp8` + full prompt (`v0.16.12`); `0` held-out leaks |
| Phase 1 `g1` train + `gate6.py` | 🔄 training (`2,600 / 3,814` iters, `68.2%`, past 1 epoch) | **`val 0.774 → 0.401`** (iter 2,300; `0.447` @ 2,600) | `2,543` train / `142` valid (`8.14M` tok, `0` group overlap); `AdamW` `3e-5` (`1.7e-5` resume), clip `1.0`; `grad_checkpoint: true` |
| Phase 2 `g2` full corpus train | ⏳ ready (gated on `g1`) | **`7,680` train / `367` valid** (`25.01M` tok, `0` overlap) | Dry-run verified: `2,022` long slices + `1,465` repairs + `896` examples + `509` Z3/`ailang test` + `470` lookup episodes + `g1`; `grad_checkpoint: true` retained after 12k-ctx Metal OOM check |
| Phase 3 Core agent bar (`2 × 12`) | ⏳ gated on `g2` | Bar: `≥18/24` (`≥16/24` floor), `≤0.5×` time | Paired via `ailang eval-paired` vs `arm 0d` |

---

## Log

| Date | Step | Result |
|---|---|---|
| 2026-12-01 | Round 6 halted; 44-sample paired check & token audit | `f1` paired `3/44` pass (`6.8%`), `5/37` non-limit compile (`13.5%`), median `509` tokens vs `3/44` untrained + compact and `8/44` Run c + slim. Traced to `<\|think\|>` rendered without `<\|channel>thought\n<channel\|>` on unreasoned turns + 5× smaller update budget ([D-FT-25](./decisions.md)) |
| 2026-12-01 | BPE round-trip of `enable_thinking=False` prefill verified | Confirmed on `gemma-4-12B-it-4bit` tokenizer: splicing `apply_chat_template(..., add_generation_prompt=True, enable_thinking=False)` (`mask=0`, ends at `<channel\|>`) with `apply_chat_template(..., add_generation_prompt=False, enable_thinking=False)[lcp:]` (`mask=1`) is bit-for-bit token-exact and omits `<\|think\|>` cleanly |
| 2026-12-01 | Round 7 plan ratified (`D-FT-25`) & tooling built | `train2.py` mode-consistent renderer, `split_long_modules.py` (`2,049` slices across `534` groups from `937` long modules, `0` held-out leaks), `distill_gemma4.py`, `build_mix7.py`, and `round7_run.sh` implemented (`62/62` unit tests passing) |
| 2026-12-01 | **Step-0 validation loss preflight: `1.1740 → 0.9101` (`-0.2639`)** | Evaluated `gemma-4-12B-it-4bit` at step 0 on the exact 80 validation batches of `mix-pilot6-f1-compact/valid.jsonl` (`691.9 s`). Mode-consistent `<\|channel>thought\n<channel\|>` prefill cut step-0 cross-entropy by **22.5%** before a single weight update (clearing the `≤0.92` gate and beating Run e's `1.013` starting loss) |
| 2026-12-01 | **Context distillation finished: `105/171` (`61.4%`) verified passes across `40/57` benchmarks** | `distill_gemma4.py` harvested `105` compiler- and stdout-verified native Gemma 4 `<\|channel>thought` + AILANG solutions (`41` compile/runtime, `16` runaway thought `>3,500` words, `9` stdout mismatch rejected; `0` held-out benchmarks touched) |
| 2026-12-01 | **Mix `g1` built & `train_g1` started (`step-0 val = 0.774`)** | `mix-pilot7-g1`: `2,543` train / `142` valid (`8.14M` train tokens, `2.30M` unmasked target tokens, `1,576` train groups / `83` valid groups, `0` group overlap). Step-0 validation loss opened at **`0.774`** — the lowest starting validation loss of any run in the project (`1.87` Run c, `1.174` `f1`, `1.013` Run e) |
| 2026-12-02 | **`train_g1` past 40% (`1,540 / 3,814`): `val 0.774 → 0.450`** | Smooth convergence under `AdamW` (`lr=3e-5`, weight decay `0.01`, grad clip `1.0`), cleanly passing the `iter 220–320` window where `f1` diverged twice. Validation loss: `0.774` (step 0) → `0.696` (300) → `0.484` (900) → `0.468` (1,200) → **`0.450` (1,500)** (`25–53` tok/s) |
| 2026-12-02 | **`g2` upgrade: `509` Z3 `ai-check` + `ailang test` items (`synth_verify.py`) & initial `grad_checkpoint: false` proposal** | `Arm 0d` audit (`18/24`) found `4/6` failures (`api_call_json`, `merge_sort`, `pipeline` ×2) were `logic_error`s with `0%` prior training episodes using `ailang ai-check` or `ailang test`. Rig test on `clampPos` (`Z3 4.16.0`): `if x < 0 then 1 else x` passed `ailang check` + 100 random property tests, while `ailang ai-check` found `$p_x = 0` in `42 ms` and verified `x <= 0` in `4.7 ms`. Generated `279` replayed episodes (`120` Z3 counterexample repairs + `99` inline-test helper repairs + `60` clean verified runs) and `230` single-turn contract modules (`0` held-out leaks). Initial `train_g1` `IOAccelerator` telemetry showed `99%` GPU utilization using `18.8 GB` of the M4 Max's `115.4 GB` (`107.5 GiB`) Metal working set (`grad_checkpoint: true`), motivating a `grad_checkpoint: false` test (reverted in the next row after the 12k backward-pass OOM check) ([D-FT-26](./decisions.md)) |
| 2026-12-02 | **`train_g1` rescued at `iter 2,000 / 3,814` (`val 0.409` @ 1,800) + `grad_checkpoint: true` restored after 12k backward-pass Metal OOM** | Before an office power outage, `train_g1` reached `2,000 / 3,814` (`52.4%`, `0002000_adapters.safetensors`: `656` tensors verified with `0` NaN/Inf, `L2 = 61.8411`), with validation loss dropping to **`0.409`** at `iter 1,800` (`0.774` → `0.696` @ 300 → `0.484` @ 900 → `0.468` @ 1,200 → `0.450` @ 1,500 → **`0.409` @ 1,800**). Resumed cleanly from `ckpt2000.keep.safetensors` for the remaining `1,814` iterations (`lr=1.7e-5` matching the cosine schedule at step 2,000, `seed=18`; step-0 resume validation check confirmed **`0.434`** on the seed-18 80-batch draw). On the first attempt with `grad_checkpoint: false` (`pilot5.yaml`), forward-only validation used `~7.4 GB` RSS (`val = 0.434`), **but the very first backward pass (`0 / 1,814`) threw `RuntimeError: [METAL] Command buffer execution failed: Insufficient Memory (00000008:kIOGPUCommandBufferCallbackErrorOutOfMemory)`** because Gemma 4 12B's `262,144`-token vocab + `48` layers of uncheckpointed attention/SwiGLU intermediates across `max_seq_length: 12288` (`g2` `p95 = 6,062`, `max = 12,271`) exceeds Metal's `107.5 GiB` / `80.6 GiB` ceiling. Restored `grad_checkpoint: true` in `tools/finetune/pilot5.yaml` (`~18.8 GB` peak Metal allocation, `0` OOM across 12k-token sequences; `grad_checkpoint: false` remains viable only for `<=4k` context windows), preventing `g2` from crashing overnight ([Field note 29](./field-notes.md#29-idle-metal-memory-during-checkpointed-qlora-does-not-mean-you-can-turn-off-grad_checkpoint-at-12k-context)) |
| 2026-12-02 | **`train_g1` crosses 1 full epoch (`2,600 / 3,814` = `68.2%`, `val 0.401` @ 2,300)** | Resumed run passed the 1-epoch mark (`2,543` steps) cleanly at `~160` iters/h (`22–53 tok/s`), reaching `2,600 / 3,814` (`resumed 600 / 1,814`) with validation loss **`0.434` (resume step 0) → `0.401` (iter 2,300) → `0.447` (iter 2,600, 80-of-142 batch draw)** and training loss down to **`0.189 – 0.368`**; ~7.5h remaining to `serve_g1` → `test_g1` → `gate6.py` |
