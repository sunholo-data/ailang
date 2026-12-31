---
displayed_sidebar: tutorialSidebar
title: AILANG 12B (v1.1.0)
sidebar_label: AILANG 12B (v1.1.0)
description: User guide, hardware requirements, benchmarks, and download links for AILANG 12B (v1.1.0) — Apache 2.0 fine-tune of Gemma 4 12B.
---

# AILANG 12B (`v1.1.0`)

**AILANG 12B** is an Apache 2.0 open-weight model fine-tuned on compiler- and Z3-verified AILANG code and agent trajectories, based on **Gemma 4 12B** (*Gemma is a trademark of Google LLC*).

It compresses AILANG's teaching prompt **`13×`** (`27,000 → 2,000` tokens via `ailang prompt --version ft-compact-v1`) while keeping native vision, audio, tool-calling, and thinking intact — running comfortably on `16–24 GB` laptops and scaling to 4 parallel streams on `32–128 GB` workstations.

---

## Download & Run

| Distribution | Hardware Target | Links / Command |
|---|---|---|
| **Ollama Hub (`mxfp8` default & `:nvfp4`)** | `32 GB+` Macs / `>=16 GB` GPU (`mxfp8`); `16–24 GB` Macs (`:nvfp4`) | [`marked/ailang-gemma-4-12b`](https://ollama.com/marked/ailang-gemma-4-12b) |
| **Hugging Face (BF16 Multimodal + LoRA + Modelfile)** | Full-precision weights, custom quantizations, vLLM / llama.cpp | [`Sunholo/ailang-gemma-4-12b`](https://huggingface.co/Sunholo/ailang-gemma-4-12b) |
| **Hugging Face (Apple Silicon MLX 4-bit + `lora/`)** | `16–24 GB` Apple Silicon laptops (`7.3–8.9 GB` RAM) & `32 GB+` (`11.4 GiB` fused) | [`Sunholo/ailang-gemma-4-12b-mlx-4bit`](https://huggingface.co/Sunholo/ailang-gemma-4-12b-mlx-4bit) |

### Quickstart: Ollama (`16k` Context & Compact Prompt Preloaded)

```bash
# Default mxfp8 build (32 GB+ Mac / >=16 GB GPU)
ollama run marked/ailang-gemma-4-12b "Write an AILANG module with a pure mergeSort(xs: [int]) -> [int] function and print mergeSort([38, 27, 43, 3, 9, 82, 10])."

# Compact 4-bit nvfp4 build (~48.9 tok/s on M4 Max, smaller memory footprint)
ollama run marked/ailang-gemma-4-12b:nvfp4
```

### Quickstart: `16–24 GB` Apple Silicon Laptops (MLX)

Use the lightweight BF16 LoRA adapter (`525 MB`) over the 4-bit base (`7.3 GiB`, peak `7.4–8.9 GB` RAM). Keep `enable_thinking: true` enabled so the model uses its trained reasoning channel:

```bash
HF_HUB_DISABLE_XET=1 hf download Sunholo/ailang-gemma-4-12b-mlx-4bit \
  --include "lora/*" "ft-compact-v1.md" --local-dir ./ailang-12b-lora

mlx_lm.server \
  --model mlx-community/gemma-4-12b-it-4bit \
  --adapter-path ./ailang-12b-lora/lora \
  --chat-template-args '{"enable_thinking": true}' \
  --port 8080
```

### Parallel Multi-Agent Serving (`64–128 GB` Workstations)

Serve 4 concurrent `16k`-context streams in `29 GB` unified memory (`76.2 tok/s` aggregate, `3.23×` parallel scaling):

```bash
OLLAMA_NUM_PARALLEL=4 OLLAMA_CONTEXT_LENGTH=16384 OLLAMA_FLASH_ATTENTION=1 OLLAMA_KV_CACHE_TYPE=q8_0 ollama serve
```

---

## Verified Benchmarks (Zero-Leak Held-Out Panel)

All scores below are measured on the **frozen held-out benchmark set** (zero solutions or near-duplicates in training):

| Evaluation Panel (`2k` `ft-compact-v1` Prompt) | Pass Rate | AILANG ELO | Speed / Efficiency |
|---|---|---|---|
| **Motoko Agent (`v1.1.0`, `ollama_12b` profile)** | **`75.0%` Held-Out Core** | — | `33.5 tok/s` (`mxfp8`) · `48.9 tok/s` (`nvfp4`) |
| **`pi` Agent (`v1.0.0`, `2 × 12` Held-Out Core)** | **`62.5%` (`15/24`)** · `83.3%` tasks solved across arms | **`1,686` Agent ELO** *(beats `opencode` 35B MoE `1,625`)* | **`36.7s` pass median (`4.3×` faster than `27k` base)** · `~10×` fewer tokens/run |
| **Standard Mode — 23 Held-Out Only (no `ailang docs`)** | **`47.2%` Held-Out Core** (`3.4×` untrained `2k` base `13.9%`) | **`1,391` Standard ELO** *(+174 ELO over `2k` base)* | `~5–8×` fewer output tokens, `0%` thought stalls |
| **Standard Mode — All 50 Phase-0 Benchmarks (`150` trials)** | **`48.7%`** (`53.3%` ex-timeout) | **`1,529` Joint ELO** | Matches untrained Gemma 4 12B + full `27k` prompt (`1,517`) at `1/13th` prompt size |

---

## Best Uses & Honest Boundaries

**Where AILANG 12B shines:**
- **Single-file / greenfield AILANG modules:** Pure algorithms, data transformations, JSON/config parsers, Z3-verified `requires`/`ensures` functions, and inline `tests [...]`.
- **Offline & privacy-sensitive workflows:** Runs 100% locally on a laptop with zero external API traffic.
- **High-throughput parallel batch generation:** 4 concurrent streams in `29 GB` VRAM for best-of-N sampling or independent module synthesis.

**Where to escalate to a larger model:**
- **Multi-package edits inside large existing repos:** In multi-package swarm trials, 12B's training distribution (heavily greenfield single-file tasks) caused it to occasionally ignore existing package layouts or rewrite from scratch instead of editing placeholders in place. For multi-package refactoring, pair 12B with a stronger coordinator or use **[AILANG 35B-A3B](/docs/models/ailang-35b-a3b)** (trained on Corpus v2, which adds multi-package `EditFile` and `ailang pkg checkpoint` episodes).

---

## Research & Provenance

- System prompt CLI: `ailang prompt --version ft-compact-v1`
- Full training history & ablations: [Round 7 & 8 Notes](/docs/finetuning/round-7) · [Open-Model ELO Comparison](/docs/finetuning/comparison) · [Parallel Swarms](/docs/finetuning/parallel-swarms)
- Releases preserve prior version tags (`v1.0.0`, `v1.1.0`, `latest`) on both Ollama Hub and Hugging Face.
