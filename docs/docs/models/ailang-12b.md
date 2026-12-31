---
reviewed: 2026-12-31
reviewBy: 2027-03-31
displayed_sidebar: tutorialSidebar
title: AILANG 12B (v1.1.0)
sidebar_label: AILANG 12B (v1.1.0)
description: User guide, hardware requirements, benchmarks, and download links for AILANG 12B (v1.1.0) — Apache 2.0 fine-tune of Gemma 4 12B.
---

# AILANG 12B (`v1.1.0`)

**AILANG 12B** is an Apache 2.0 open-weight model fine-tuned on compiler- and Z3-verified AILANG code and agent trajectories, based on **Gemma 4 12B** (*Gemma is a trademark of Google LLC*).

The Ollama builds include the compact teaching prompt used in training (`ft-compact-v1`, about 2,000 tokens). If your agent replaces the system prompt, use the [prompt export commands](./index.md#teaching-prompts) to supply it explicitly.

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

In your MLX client, send the contents of `./ailang-12b-lora/ft-compact-v1.md` as the system message. The server command loads the model and adapter without reading the prompt file.

### Parallel Multi-Agent Serving (`64–128 GB` Workstations)

Serve 4 concurrent `16k`-context streams in `29 GB` unified memory (`76.2 tok/s` aggregate, `3.23×` parallel scaling):

```bash
OLLAMA_NUM_PARALLEL=4 OLLAMA_CONTEXT_LENGTH=16384 OLLAMA_FLASH_ATTENTION=1 OLLAMA_KV_CACHE_TYPE=q8_0 ollama serve
```

## Benchmark results

The [Round 7 study](../finetuning/round-7.md) reports standard mode results for both the 23 held-out tasks and the full 50-task suite. Only the smaller set excludes all training overlap.

| Evaluation Panel (`2k` `ft-compact-v1` Prompt) | Pass Rate | AILANG ELO | Speed / Efficiency |
|---|---|---|---|
| **Motoko Agent (`v1.1.0`, `ollama_12b` profile)** | **`75.0%` Held-Out Core** | — | `33.5 tok/s` (`mxfp8`) · `48.9 tok/s` (`nvfp4`) |
| **`pi` Agent (`v1.0.0`, `2 × 12` Held-Out Core)** | **`62.5%` (`15/24`)** · `83.3%` tasks solved across arms | **`1,686` Agent ELO** *(beats `opencode` 35B MoE `1,625`)* | **`36.7s` pass median (`4.3×` faster than `27k` base)** · `~10×` fewer tokens/run |
| Standard mode (v1.0.0), 23 held-out tasks | Core 17/36 (47.2%), Stretch 3/33 (9.1%) | 1,391 | No `ailang docs` calls |
| Standard mode (v1.0.0), all 50 tasks | 73/150 (48.7%) | 1,529 | Three runs per task |

## Best Uses & Honest Boundaries

Use 12B for independent modules, such as a JSON parser or a pure function with inline tests.

For edits across packages, try [stock Qwen4 35B-A3B](./ailang-35b-a3b.md). In multi-package trials, 12B sometimes rewrote files instead of editing existing placeholders.

## Research & Provenance

- Full training history & ablations: [Round 7 & 8 Notes](/docs/finetuning/round-7) · [Open-Model ELO Comparison](/docs/finetuning/comparison) · [Parallel Swarms](/docs/finetuning/parallel-swarms)
- Releases preserve prior version tags (`v1.0.0`, `v1.1.0`, `latest`) on both Ollama Hub and Hugging Face.
