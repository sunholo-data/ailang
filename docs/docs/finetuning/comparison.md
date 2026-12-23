---
sidebar_position: 12
title: Where AILANG 12B sits (open-model comparison)
description: The anchored standard-mode ratings that a fine-tune of Gemma 4 12B is compared against — the measured open-model ladder, cheap cloud models, Qwen4 — and why published benchmarks cannot stand in for them at this size.
reviewed: 2026-12-23
reviewBy: 2027-03-23
tier: internal
---

# Where AILANG 12B sits: the open-model comparison

The round bars (18 of 24 Core agent runs; 18 of 72 single-shot with `ft-compact-v1`) say whether
a fine-tune beats the untrained model. They do not say how it compares with **other models
someone could run instead**. This page holds that comparison, on one scale, so every round can
be read against it.

## The scale

All ratings are **AILANG standard-mode ELO** from `ailang eval-elo <results-dir>`. Standard-mode
fits hold the anchored benchmark panel fixed, so a model placed alone lands on the same scale as
every other model.

| Gap | Head-to-head win rate |
|---|---|
| 50 ELO | about 57% |
| 100 ELO | about 64% |
| 200 ELO | about 76% |

| Model | AILANG ELO | Pass rate, core + stretch | Source |
|---|---|---|---|
| Qwen3.8 27B (open, dense) | **2,370** | 94% | phase 0 |
| Kimi K3.1 Pro (open, 2.8T / 104B active) | 2,323 | – | rc.4 placement |
| Claude Haiku 5.5 (cheap cloud) | 2,115 | – | `latest.json` |
| DeepSeek V4.1 Flash (cheap cloud) | 2,018 | – | `latest.json` |
| GLM-5.3 Flash (cheap cloud) | 1,857 | – | `latest.json` |
| Gemma 4 31B | 1,618 | 58% | phase 0 |
| Gemini 3.5 Flash-Lite (cheap cloud) | 1,594 | – | `latest.json` |
| **Gemma 4 12B, untrained (the base)** | **1,535** (provisional: 44 of 52 benchmarks, 7 harness timeouts; 1,517 in joint fit) | 48%; 54% without the timeouts | phase 0 (full 27k prompt) |
| **AILANG 12B (`g2c`, `2k` `ft-compact-v1` prompt)** | **1,529** (joint fit, all 50; 1,498 alone) · **1,391** (23 held-out only, `2k` vs `27k` ladder) | **49%** all 50 (`53%` ex-timeouts); **47%** Held-Out Core, 9% Stretch (no `ailang docs`) | Round 7.2, rc.5, 2026-12-09 |
| Gemma 4 26B-A4B | 1,518 | 46% | phase 0 |
| Ministral 3 14B | 1,375 | 33% | phase 0 |
| Ministral 3 8B | 1,322 | 30% | phase 0 |
| Qwen3.5 9B | 1,213 | 21% | phase 0 |
| Gemma 4 E4B | 1,039 | 13% | phase 0 |
| Qwen4 35B-A3B (open, MoE, ~3B active) | **1,851** (joint fit with the ladder; 1,783 alone) | 81% | rc.5, 2026-12-08 |

Where the rows come from:

- **phase 0:** `eval_results/finetune-phase0` (`cloud-std/` and `std/`), AILANG v0.57.1,
  2026-11-05, three trials per benchmark, self-repair on.
- **rc.4 placement:** `eval_results/v1_0_0_rc4_stage3_full_oc-kimi-k3-1-pro`.
- **`latest.json`:** `docs/static/benchmarks/latest.json`, rc.4, 2026-12-06.

**Read the rows with care.**

- Ratings from different versions and benchmark sets are comparable *in principle* (anchored),
  not head-to-head.
- Qwen3.8 27B's 2,370 and Opus 5.5's 2,389 rest on different benchmark sets. On the 23
  benchmarks both ran, both passed 100%.
- Only the phase-0 rows share one config, one version and one day. Treat them as the
  like-for-like comparison.

## Milestones for a fine-tune

| ELO | What it would mean |
|---|---|
| > ~1,620 | Beats Gemma 4 31B, its own family at 2.5× the size |
| ~1,600–1,860 | Level with the cheapest cloud models (Flash-Lite, GLM-5.3 Flash), so local AILANG work stops needing a metered route |
| ~2,000–2,100 | Level with DeepSeek V4.1 Flash and Haiku 5.5 |
| ~2,370 | Qwen3.8 27B, the open model to beat at small size: about 835 ELO above the untrained 12B |

## How to put a fine-tune (or any new open model) on this scale

Run the **phase-0 standard config**, then fit:

- the same 51 benchmarks listed in `eval_results/finetune-phase0/cloud-std.log`;
- `--trials 3`, seed 42, self-repair on;
- the full teaching prompt;
- then `ailang eval-elo <dir>`.

For a fine-tune, add a second arm under `ft-compact-v1`. That shows how much of the gain survives
without the full prompt, which is the programme's aim.

**Local models only run when the GPU is not training.** A cloud-hosted open model can run through
OpenRouter at any time. That costs money, so quote it first.

## Why published benchmarks can't place models of this size

Checked 2026-12-08; details in the model-manager skill,
`.claude/skills/model-manager/resources/external_benchmarks.md`.

- **For large models they predict well.** Artificial Analysis's FrontierCode and Intelligence
  Index rank our frontier ratings at Spearman 0.90–0.93.
- **Small models all score at or near zero.**
  - Every Gemma 4 size scores **0%** on FrontierCode and Terminal-Bench 4.1.
  - AA publishes **no Intelligence Index** for Gemma 4 12B, Ministral 3 8B/14B or Qwen3.5 9B.
  - So the predictor gives the same ~1,520 to models we measure from 1,039 to 1,618.
- **Qwen3.8 27B beats every published prediction by ~570 ELO.** Low published scores do not
  mean a small model is weak at AILANG.
- **Outcome:** below AA Intelligence ~12, measure; don't predict.

## Qwen4 35B-A3B (released 2026-12-04): measured 2026-12-08

**What it is:**
- The first open-weight Qwen4. Apache 2.0, 1M-token context, text, image and video input.
- A mixture-of-experts model: 35B total, ~3B active per token, plus a ~20B n-gram embedding
  table.

**Published:**
- Artificial Analysis Intelligence Index v5.0.2: 25. Qwen3.8 27B scores 20.
- Alibaba's chart claims it beats Qwen3.8 27B on 10 of 12 benchmarks.

**Measured:**
- Setup: the phase-0 set on rc.5 through OpenRouter, with fp8, bf16 or first-party hosts only.
  Registry row `or-qwen4-35b-a3b`; results in `eval_results/qwen4_phase0_2026_12_08`.
- Result: **121 of 150 (81%)**, 74% first try, for $0.59 in total.
- In one fit with the phase-0 ladder it rates **1,851**, against **2,251 for Qwen3.8 27B**. The
  published-score fit predicted ~1,875.

**Against Qwen3.8 27B:**
- It was worse on 14 benchmarks and better on none.
- On those 14 benchmarks, under rc.5: Qwen4 22 of 42, Qwen3.8 27B **33 of 42**. Qwen3.8 had 42
  of 42 there on v0.57.1, so part of the raw gap was the version change, and part was that the
  14 were picked because Qwen3.8 did well on them.
- Same-version estimate: about **81% vs 88%**. The gap is real, but smaller than the 400 ELO the
  mixed-version fit shows.

**Failure profile:** 14 programs compiled but printed wrong output, and 5 broke source-text
constraints (`emit_exact_bytes`, `digitless_constants`). It also had 5 reasoning stalls on the
hardest competitive-programming tasks, the same count as Qwen3.8 27B. All other runs finished
normally, so nothing was truncated.

**Thinking length:** it reasons far less than Qwen3.8 27B: median ~1,100 tokens on a pass,
against 12–17K. A direct OpenRouter probe showed the effort setting barely changes that: default
7–17K, `high`/`xhigh` 10–12K, with hosts varying as much. Our client also refuses
`reasoning_effort` for it until it is added to `internal/ai/reasoning_capability.go`.

**Verdict for the fine-tune comparison:**
- It sits above every Gemma 4 size and level with GLM-5.3 Flash (1,857), but below Qwen3.8 27B.
- At ~3B active it should be much faster per token on the rig.

**Resolved (`2026-12-22`, local Motoko agent-mode measurement):** Running official `qwen4:35b-a3b` (`Q4_K_M` on internal NVMe via `Ollama v0.40.25` on `:11439` @ `128k` ctx) on the frozen Held-Out 24 Motoko agent suite scored **`21 / 24` (`87.5%`) under both the `31k` full prompt (`2,269.5` Joint Agent ELO, `35.8m` suite, `5.0` median turns) and the `2k` `ft-compact-v1` prompt (`1,944.5` ELO, `12 / 12 = 100%` Core)** at **`84.6 tok/s` single-stream** and **`104.1 tok/s` aggregate across `4 × 128k` parallel streams in just `23 GB` VRAM** (`8 GB` less VRAM than dense `qwen3.8:27b-mxfp8` at `31 GB` for 1 stream). Three BF16 LoRA SFT rounds (`v1` `13/24`, `v2` `15/24`, `v3` `16/24`) all scored below untrained `qwen4:35b-a3b` and were parked without public release per [D-FT-29](./decisions.md) ([full 3-round study & verifiable-RL roadmap](./qwen4-35b-a3b.md)).

## AILANG 12B (Round 7.2 `g2c`): measured 2026-12-09

**Setup:**
- Local Ollama (`gemma4-12b-ailang-p5g2c`, `-q mxfp8`, `temp=1.0`, `max_output_tokens=12,000`) on the 50 active phase-0 benchmarks (`--trials 3`, `--seed 42`, self-repair on, AILANG rc.5).
- Arm 1 (`ft-compact-v1`, **`2k`-token prompt** — `13×` smaller than the `27k` teaching prompt every other row on the ladder received): `eval_results/finetune-pilot5/elo/gemma4-12b-ailang-p5g2c-compact`.
- Arm 2 (full `27k` teaching prompt, out-of-distribution control): `eval_results/finetune-pilot5/elo/gemma4-12b-ailang-p5g2c-full`.

**Measured (`ft-compact-v1`, `2k` prompt, `150 / 150` runs — the served configuration):**
- **All 50 phase-0 benchmarks (`150` runs):** **`73 / 150` (`48.7%`) pass** (`53.3%` excluding 12 generation-timeout trials), **`79 / 150` (`52.7%`) compile**, **`59 / 150` (`39.3%`) first-try**. Joint fit with the phase-0 ladder: **`1,529` ELO** (`1,498` standalone) — matching untrained Gemma 4 12B with the full `27k` prompt (`1,517` joint / `1,535` standalone, `48%` pass) and edging past full-prompt Gemma 4 26B-A4B (`1,503` joint, `46%` pass) at `1/13th` the prompt size.
- **Strict leak-free 23 held-out subset (`69` runs, `0` training-benchmark overlap):** Because 27 of the 50 phase-0 benchmarks belong to the training split (`53 / 81 = 65.4%` pass), the zero-leak generalization reading is the 23 held-out subset:
  - **Held-Out Core (`12` tasks, `36` runs):** **`17 / 36` (`47.2%`) pass** (`>3×` untrained 12B + `ft-compact-v1`'s `5 / 36 = 13.9%`).
  - **Held-Out Stretch (`11` tasks, `33` runs):** `3 / 33` (`9.1%`) in tool-free standard mode (no `ailang docs` tool access).
  - **Joint fit restricted to the 23 held-out tasks (`g2c` with `2k` prompt vs ladder models with `27k` full prompt):** **`1,391` ELO** (`1,388` standalone) — ahead of full-prompt **Ministral 3 14B (`1,299`)**, **Ministral 3 8B (`1,341`)**, **Qwen3.5 9B (`1,279`)**, and **Gemma 4 E4B (`1,057`)** (`~+330` ELO above compact-prompt base), and `~87` ELO behind full-prompt Gemma 4 26B-A4B (`1,478`) when deprived of the `ailang docs` tool it was trained to call ([D-FT-4](./decisions.md); giving `g2c` `ailang docs` in agent mode lifts Held-Out Core from `47.2%` to **`62.5%`** at `3.26×` faster wall-clock).

**Measured (Full `27k` prompt control, `150 / 150` runs):**
- **All 50 phase-0 benchmarks (`150` runs):** **`60 / 150` (`40.0%`) pass**, **`75 / 150` (`50.0%`) compile**, `49 / 150` (`32.7%`) first-try (`8` timeouts) → **`1,418` joint ELO** (`1,439` standalone).
- **23 held-out subset (`69` runs):** **`22 / 69` (`31.9%`) pass** (`19 / 36 = 52.8%` Held-Out Core, `3 / 33 = 9.1%` Stretch) → **`1,389` joint ELO** (`1,405` standalone).
- **Verdict (`2k` compact vs `27k` full on `g2c`):** Unlike Pilots 3 and 5a (which collapsed to `0–4%` when given the full prompt because their `<|channel>thought` reasoning format had drifted), `g2c` remains functional under the full prompt (`40.0%`), **and `100%` of its held-out ELO (`1,391` compact vs `1,389` full) plus `+111` all-50 ELO (`1,529` vs `1,418`) survives without the `27k` prompt** — confirming `ft-compact-v1` (`2k`) strictly dominates for serving `AILANG 12B`.

## AILANG 12B v1.1.0 (Round 8 `g2d` — Motoko + `pi` + `nvfp4` 4-Bit Co-Optimization): measured 2026-12-11

- **Setup:** Warm-started `836` QLoRA steps from `g2b` (`lr=5.0e-6`, `clip=0.5`, `val_loss` `0.462 → 0.368` best) on `mix-pilot7-g2d` (`0` held-out leakage across all 25 held-out IDs + `_vN`), pairing weight training with dedicated `16k`-context Motoko profiles (`ollama_12b` & `ailang_only_12b`, `compaction_ai` @ `55%`, byte-static `PromptShaper`, `SolverJudge` exit verification, and inline `ailang check` verdicts) and a symmetric `pi` extension (`tools/pi-extensions/eval-ailang-12b.ts`).
- **Held-Out Core (`2 × 12 = 24` runs on `AILANG v1.0.0`, `2k` `ft-compact-v1`):**
  - **Motoko `ollama_12b` (`-q mxfp8`, `12 GB`, published as `:v1.1.0` & `:latest`):** **`18 / 24` (`75.0%` `pass@1`)**, **`10 / 12` (`83.3%` `pass@2`)**, **`8 / 12` `2/2` tasks**, **`42.4s` passing median** (`53.7s` overall median), **`0.00%` (`0 / 282`) dropped tool calls** — a **`+25.0pp` paired gain (`b = 6, c = 0`)** over `v1.0.0 × Motoko ollama_12b` (`12/24 = 50.0%`), **`4.5×` over stock Motoko (`16.7%`)**, and **matching Untrained Gemma 4 12B + the Full `27k` Teaching Prompt (`18/24 = 75.0%`, `159.0s` passing median) outright at `1/13th` the prompt size and `3.75×` faster passing speed**.
  - **`pi` lean + `eval-ailang-12b.ts` (`-q mxfp8`):** **`14 / 24` (`58.3%` `pass@1`, `8 / 12 = 66.7%` `pass@2`)** with **`31.3s` passing median (`34.6s` overall, `-38%` faster than `v1.0.0`)**.
  - **Standard Mode Core (`2 × 12`, single-shot regression check):** **`11 / 24` (`45.8%`, `7 / 12` tasks)** — matching `v1.0.0` (`45.8%`–`47.2%`) with zero single-shot regression.
  - **Ollama 4-Bit `-q nvfp4` (`8.0 GB`, published as `:nvfp4` & `:v1.1.0-nvfp4`):** **`48.87 tok/s` single-stream decode (`+45.7%` over `mxfp8`)**, zero greedy repetition loops (`has_loop: false`, unlike MLX uniform affine `DWQ` 4-bit which looped at `20.8 tok/s`), and **`21.0s` passing agent median** (`5 / 12 = 41.7%` on `1 × 12` speed arm) — providing a one-command `8 GB` Ollama tier for `16–24 GB` laptops and fast-draft workers ([Field note 36](./field-notes.md#36-co-training-weights--motoko-ollama_12b-v110-g2d-reaches-750-held-out-core-000-dropped-calls--and-ollama-fp4-nvfp4-489-toks-beats-mlx-affine-dwq-4-bit-on-loop-safety)).
