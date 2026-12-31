---
displayed_sidebar: tutorialSidebar
title: Tier-2 Qwen4 35B-A3B (SFT Study & Stock Serving Guide)
sidebar_label: Qwen4 35B-A3B (Tier-2 Study)
description: Why AILANG 35B-A3B SFT weights were parked after three rounds (v1, v2, v3) trailed stock qwen4:35b-a3b (87.5%, 2,270 ELO), how to serve stock qwen4:35b-a3b at 84.6-104.1 tok/s on Apple Silicon, and promising next directions.
---

# Tier-2 `Qwen4 35B-A3B` — SFT Study & Stock Serving Guide

:::warning SFT Weights Parked (`2026-12-22`, `D-FT-29`) — Use Stock `qwen4:35b-a3b`
We only publish fine-tuned weights when they beat the untrained base model on our frozen zero-leak Held-Out 24 suite (`D-FT-K`). Across three complete BF16 LoRA SFT rounds (`v1` `13/24`, `v2` `15/24`, and `v3` `16/24`), **untrained stock `qwen4:35b-a3b` (`Q4_K_M`) outperformed every SFT checkpoint — scoring `21/24` (`87.5%`) under both the `31k` full prompt (`2,270` Agent ELO, `35.8m` suite) and the `2k` compact prompt (`1,945` ELO, `12/12` Core)**.

Accordingly, no `AILANG 35B-A3B` fine-tuned weights are published. On `32 GB+` workstations, run official **`qwen4:35b-a3b`** directly via Ollama (`>= 0.40.21` on internal NVMe SSD), and see the **[full 3-Round SFT Post-Mortem & Promising Next Directions →](/docs/finetuning/qwen4-35b-a3b)**.
:::

**Qwen4 35B-A3B** is an Apache 2.0 sparse Mixture-of-Experts model with **35B total parameters, ~3B active parameters per token**, hybrid `GatedDeltaNet` linear attention (`30/40` layers), and a `20.5B` Per-Layer N-gram Embedding (PLE) table that lazy-`mmap`s from NVMe.

---

## Measured Local Performance (Apple Silicon M4 Max, Stock `qwen4:35b-a3b` `Q4_K_M`)

| Metric | Measured Value | Notes |
|---|---|---|
| **Held-Out 24 (Motoko Agent, `31k` prompt)** | **`21/24` (`87.5%`) · `2,270` ELO** | `11/12` Core, `10/12` Stretch, `47.0s` median (`5.0` turns), `35.8m` suite |
| **Held-Out 24 (Motoko Agent, `2k` `ft-compact-v1`)** | **`21/24` (`87.5%`) · `1,945` ELO** | **`12/12` (`100%`) Core**, `9/12` Stretch via runtime `ailang docs` lookup |
| **Single-stream decode** | **`84.6 tok/s`** | `2.5×` faster than dense AILANG 12B (`33.5 tok/s` `mxfp8`) |
| **4-stream parallel (`4 × 128k` ctx)** | **`104.1 tok/s` aggregate** | `OLLAMA_NUM_PARALLEL=4`, `OLLAMA_CONTEXT_LENGTH=131072` |
| **Prompt prefill (internal NVMe)** | **`998 – 1,150 tok/s`** | `3.8 ms` prefix cache reuse (`73.6×` faster than USB storage) |
| **Active GPU VRAM (`ollama ps`)** | **`21 – 23 GB` (`100% GPU`)** | Even across `4 × 128k` streams (`30/40` `GatedDeltaNet` layers are `O(1)` state) |

:::tip Keep `OLLAMA_MODELS` on Internal NVMe SSD
Qwen4's `13.4 GiB` quantized PLE table (`per_layer_token_embd.weight`) is lazy-`mmap`ped directly from disk per token. Storing Ollama's blobs on an internal NVMe SSD delivers **`998–1,150 tok/s`** prefill; serving off an external USB drive causes page-fault stalls (`13.6 tok/s`).
:::

---

## Running Stock `qwen4:35b-a3b` Locally for AILANG

```bash
# Requires Ollama >= 0.40.21 (qwen4exp architecture support)
ollama pull qwen4:35b-a3b

# Recommended serving flags on 32–128 GB Apple Silicon (NVMe SSD):
OLLAMA_NUM_PARALLEL=4 \
OLLAMA_CONTEXT_LENGTH=131072 \
OLLAMA_FLASH_ATTENTION=1 \
OLLAMA_KV_CACHE_TYPE=q8_0 \
ollama serve
```

Because `Qwen4-35B-A3B`'s `GatedDeltaNet` layers keep `4 × 128k` parallel streams inside **`23 GB` VRAM** and reuse a cached system prefix in **`3.8 ms`**, pass `ailang prompt` (or `ailang prompt --version ft-mid-v1`) directly in your agent harness rather than compressing stdlib signatures into LoRA weights.

---

## Summary of the 3-Round Fine-Tuning Study (`v1 → v2 → v3`)

| Arm (`Q4_K_M`, `:11439`, `128k` ctx) | Prompt | Held-Out 24 | Core | Stretch | Agent ELO | Key Lesson |
|---|---|---:|---:|---:|---:|---|
| **Stock `qwen4:35b-a3b` (Untrained)** | Full `31k` | **`21/24` (`87.5%`)** | `11/12` | **`10/12`** | **`2,270`** | Fastest (`35.8m` suite, `5.0` turns, `138.6k` out tok) |
| **Stock `qwen4:35b-a3b` (Untrained)** | Compact `2k` | **`21/24` (`87.5%`)** | **`12/12`** | `9/12` | **`1,945`** | Proactively calls `ReadFile` + `ailang docs` on Step 0 |
| `AILANG 35B-A3B v1` (`Corpus v2`, `1.0` ep) | Compact `2k` | `13/24` (`54.2%`) | `8/12` | `5/12` | `1,415` | Forced `<think>` on trivial steps (`loss 0.826` start) |
| `AILANG 35B-A3B v2` (`Corpus v2.1`, `2.0` ep) | Compact `2k` | `15/24` (`62.5%`) | `9/12` | `6/12` | `1,536` | `59.3%` Gemma-4 `1,540`-ELO teacher drag + `1.9×` token bloat |
| `AILANG 35B-A3B v3` (`Corpus v3`, `1.25` ep) | Compact `2k` | `16/24` (`66.7%`) | `8/12` | `8/12` | `1,595` | 100%-Qwen4 adaptive `<think></think>` solved `parse_prec_climb` + `cp_60197`, but `31k→2k` distillation erased Step-0 `ailang docs` discovery |

- **[Read the Full Tier-2 Post-Mortem & Promising Next Directions (Verifiable RL / `GRPO`) →](/docs/finetuning/qwen4-35b-a3b)**
- **[Read Field Notes 38–41 →](/docs/finetuning/field-notes#39-run-the-stage-0-local-22-base-control-before-booting-a-cloud-gpu--and-never-train-a-2270-elo-base-on-a-1540-elo-foreign-familys-traces-preflight_gatepy)**
