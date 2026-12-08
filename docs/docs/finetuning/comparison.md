---
sidebar_position: 12
title: Where AILANG 12B sits (open-model comparison)
description: The anchored standard-mode ratings that a fine-tune of Gemma 4 12B is compared against — the measured open-model ladder, cheap cloud models, Qwen4 — and why published benchmarks cannot stand in for them at this size.
reviewed: 2026-12-08
reviewBy: 2027-03-08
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
| **Gemma 4 12B, untrained (the base)** | **1,535** (provisional: 44 of 52 benchmarks, 7 harness timeouts) | 48%; 54% without the timeouts | phase 0 |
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

**Open question: replacing the rig's `qwen3.8:27b`:** standard mode says no on quality. The rig
runs it in agent mode, though, and the last 35B-A3B Qwen ranged from 1,194 to 2,191 agent ELO
by harness. Decide only after a local agent-mode run in each harness (pi, motoko, opencode)
against `qwen3.8:27b-mxfp8`, once the GPU is free of training. Ollama has
`qwen4:35b-a3b-mlx-bf16`, `-nvfp4` and `-q4`, but no mxfp8 tag.
