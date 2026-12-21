---
title: AILANG 35B-A3B (v1.0.0)
sidebar_label: AILANG 35B-A3B (v1.0.0)
description: Architecture, local speed, VRAM footprint, use cases, and evaluation status for AILANG 35B-A3B (v1.0.0) — Apache 2.0 fine-tune of Qwen4 35B-A3B MoE.
---

# AILANG 35B-A3B (`v1.0.0`)

:::info Status: In Final Evaluation (Publishing Soon)
Training (`288/288` steps on Corpus v2), BF16 merge, `Q4_K_M` GGUF quantization, and Gate-4 local smoke checks (`3/3 PASS`) are complete. **Frozen Held-Out 24 Motoko evaluation and Agent ELO scoring are running now.** Public weights on Ollama Hub (`marked/ailang-qwen4-35b-a3b`) and Hugging Face (`Sunholo/ailang-qwen4-35b-a3b`) will publish as soon as the quality gates clear.
:::

**AILANG 35B-A3B** is an Apache 2.0 open-weight fine-tune of **Qwen4 35B-A3B** — a sparse Mixture-of-Experts model with **35B total parameters, ~3B active parameters per token**, hybrid `GatedDeltaNet` linear attention (`30/40` layers), and a `20.5B` per-layer embedding (PLE) table that lazy-`mmap`s from NVMe.

Because each generated token activates only ~3B parameters, **AILANG 35B-A3B decodes `2.5×` faster than dense AILANG 12B** on Apple Silicon while carrying significantly greater algorithmic and multi-file editing capacity.

---

## Measured Local Performance (Apple Silicon M4 Max, `Q4_K_M`)

| Metric | Measured Value | Notes |
|---|---|---|
| **Single-stream decode** | **`84.6 tok/s`** | `2.5×` faster than dense AILANG 12B (`33.5 tok/s` `mxfp8`) |
| **Prompt prefill (internal NVMe)** | **`998 – 1,150 tok/s`** | Hybrid DeltaNet + NVMe `mmap` (`73.6×` faster than USB HDD!) |
| **4-stream parallel aggregate** | **`~139 tok/s`** | `OLLAMA_NUM_PARALLEL=4`, `4/4` clean modules in `6.67s` |
| **Active GPU VRAM (`ollama ps`)** | **`21 GB` (`100% GPU`)** | `33.08 GiB` `Q4_K_M` GGUF (`13.4 GiB` PLE lazy-`mmap`s on demand) |
| **Context window** | **`32,768` tokens** | `q8_0` KV cache + Flash Attention (`ft-compact-v1` `2k` prompt) |
| **Recommended hardware** | **`32 GB+` Apple Silicon / `24 GB+` GPU** | Store the GGUF on **internal NVMe SSD** (not slow USB) for full PLE prefill speed |

:::tip Keep the GGUF on NVMe SSD
Qwen4's `13.4 GiB` per-layer embedding table (`per_layer_token_embd.weight`) is lazy-`mmap`ped directly from disk per token. Storing the GGUF on an internal NVMe SSD delivers **`998–1,150 tok/s`** prefill and ~11s cold loads; serving it off a slow USB drive causes random page-fault stalls (`13.6 tok/s`).
:::

---

## What It Is Built For

- **Fast local agentic coding (`Motoko`, `pi`, `OpenCode`):** Sub-30-second end-to-end Read → Edit → `ailang docs` → `ailang run` loops on Core benchmarks (`merge_sort` verified in `26.7s`, `tree_transformation_pipeline` in `18.8s`, `contract_bst_validate` in `21.8s`).
- **Harder algorithmic & Stretch tasks:** Trained on **Corpus v2** (`2,301` leak-free episodes) including deeper multi-turn repairs, Z3 contract verification, and compiler-verified solutions.
- **Multi-package repository editing & swarm workers:** Unlike Corpus v1 (which was nearly 100% greenfield single-file tasks), Corpus v2 adds multi-package `ReadFile → EditFile → ailang pkg checkpoint` episodes designed to make local workers reliable inside real multi-package AILANG workspaces.
- **High-throughput parallel serving:** `~139 tok/s` aggregate across 4 concurrent slots while leaving room on `64–128 GB` Macs for other services.

---

## Release Gate Checklist

| Gate | Status | Details |
|---|---|---|
| **Corpus v2 Zero-Leak Audit** | **PASS** | `2,301` train / `130` valid episodes, `0` held-out overlap |
| **BF16 LoRA Training (`r=32, α=64`)** | **PASS** | `288/288` steps (`1.0` epoch), monotonic `eval_loss`: `0.6660 → 0.6378 → 0.6347` |
| **Q4_K_M GGUF + Tokenizer Patch** | **PASS** | `33.08 GiB` GGUF, `0` vocab mismatches across `248,077` tokens, full BPE merges + Jinja chat template |
| **Gate-4 Local Smoke Suite (`3/3`)** | **PASS** | Greedy Z3 contract loop-free (`84.6 tok/s`), native XML tool calls (`1,150 tok/s` prefill), 4-stream parallel stability |
| **Frozen Held-Out 24 Motoko & Agent ELO** | **Running** | `12` Core + `12` Stretch on `ft-compact-v1` (`32k` ctx, `v1.0.2` stdlib parity) |
| **Public Release (Ollama & Hugging Face)** | **Queued** | `marked/ailang-qwen4-35b-a3b` & `Sunholo/ailang-qwen4-35b-a3b` (requires Ollama `>= 0.40.21` or `llama.cpp`) |

---

## Planned Distribution (Upon Gate Pass)

```bash
# Requires Ollama >= 0.40.21 (qwen4exp architecture support)
ollama run marked/ailang-qwen4-35b-a3b
```

- **Ollama Hub (planned):** `marked/ailang-qwen4-35b-a3b` (`:latest`, `:v1.0.0`, `:q4_k_m`)
- **Hugging Face (planned):** `Sunholo/ailang-qwen4-35b-a3b` (patched `Q4_K_M` GGUF + BF16 LoRA `adapter/` + `ft-compact-v1.md` + eval metrics)
- **Full Engineering Log:** [Qwen4 35B-A3B Cloud Training & GGUF Chapter →](/docs/finetuning/qwen4-35b-a3b)
