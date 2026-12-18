---
sidebar_position: 4
title: Baseline (Phase 0)
description: Size ladder of open-weight models on AILANG, agent-mode failure analysis, rig speed and parallel-decoding measurements.
reviewed: 2026-12-02
reviewBy: 2027-03-02
tier: internal
---

# Baseline (Phase 0)

Measured on 2026-11-05 at AILANG v0.57.1, before any training. The question: which model size
already knows enough AILANG to be worth fine-tuning, and what does it get wrong?

## Standard mode: one-shot with the full teaching prompt

Core (23) + stretch (28) benchmarks, three trials, self-repair on. Local rungs ran MXFP8 on
Ollama's MLX runner; cloud rungs ran on OpenRouter (open-weight models only).

| Model | Where | Pass | Core | Stretch |
|---|---|---|---|---|
| qwen3.8-27b (reference) | cloud | **94%** | 100% | 89% |
| gemma-4-31b | cloud | 58% | 81% | 39% |
| **gemma4-12b** | local | 48% (**54%** excluding 7 harness timeouts) | 65% | 31% |
| gemma-4-26b-a4b (MoE) | cloud | 46% | 61% | 35% |
| ministral-14b | cloud | 33% | 38% | 30% |
| ministral-8b | cloud | 30% | 45% | 18% |
| qwen3.5-9b | cloud | 21% | 30% | 13% |
| gemma4-e4b | local | 13% | 14% | 11% |

**The gap is language knowledge.** For every model below 27B, 71–89% of failures are compile
errors. That is the failure fine-tuning addresses.

## Agent mode: the pi harness, 24 benchmarks

| Model | Pass | Failures |
|---|---|---|
| gemma4-e4b | 0/24 | 13 never called a tool; 11 runtime errors. Ruled out |
| **gemma4-12b** | **11/24**, all on the first attempt | 6 never called a tool; 6 left the template untouched and answered in chat; **1** genuine compile error |

**12 of 12B's 13 agent failures are tool-protocol misses.** When it wrote a solution file, the
solution was right 11 times out of 12. "Finish by writing the file and running it" is exactly
what trajectory fine-tuning teaches.

## Speed on the rig (Mac Studio M4 Max, 128 GB, ~546 GB/s)

- Decode is memory-bandwidth bound: E4B ≈ 65 tok/s, 12B ≈ 46 tok/s.
- Ollama's prefix cache works: a cached 33k-token prompt costs ~1 s; a cold one costs ~70 s on 12B.
- Per agent pass, 12B is ~1.6× faster than qwen3.8-27b, but it thinks ~1.6× longer. At its
  pass rate it is slower **per verified success** (~20 min against ~12 min). So the fine-tune is
  measured on **output tokens per pass** and **wall time per verified success**, not pass rate
  alone.

## Parallel decoding (mlx-lm batching, 12B 4-bit)

| Context | Streams | Total tok/s | Gain |
|---|---|---|---|
| short | 1 | 58.7 | 1.0× |
| short | 4 | 162.6 | 2.77× |
| short | 8 | 177.7 | 3.03× |
| 33k (the agent prompt) | 1 | 51.3 | 1.0× |
| 33k | 4 | 64.4 | **1.26×** |

At a real agent context, batching collapses: attention over the long prompt dominates each step.
**Dropping the teaching prompt is what makes parallel agents pay off.** That is a second,
independent reason to fine-tune.

## Tooling check

Stock mlx-lm 0.32.2 trains Gemma 4 12B LoRA at ~150 tok/s with a 13.4 GB peak (40 steps in
177 s); 31B needs 25.7 GB. The fused model serves through `ollama create -q mxfp8` once the
fused config's audio section is dropped (see [Pilot-1](./pilot-1.md) for the traps).

## Training capacity & GPU efficiency (Mac Studio M4 Max, 128 GiB)

Measured on `2026-12-02` during Round 7 (`train_g1`) via `mlx.core.device_info()` and `ioreg -r -c IOAccelerator`:

- **Unified memory:** `128 GiB` (`137.4 GB`) total; Metal `max_recommended_working_set_size = 107.5 GiB` (`115.4 GB`), `max_buffer_length = 80.6 GiB` (`86.5 GB`).
- **Live 12B 4-bit QLoRA telemetry (`rank=32`, `max_seq_length: 12288`, `batch=1`, `grad_checkpoint: true`):** `99%` GPU utilization (`Renderer 99%`), **`18.8 GB` allocated** (`15.6 GB` active) — only ~16% of the Metal working set. However, testing `grad_checkpoint: false` during the `train_g1` `ckpt2000` resume showed that while forward-only validation used `~7.4 GB` RSS (`val = 0.434`), the **first backward pass (`0 / 1,814`) threw `RuntimeError: [METAL] Command buffer execution failed: Insufficient Memory (00000008:kIOGPUCommandBufferCallbackErrorOutOfMemory)`**. Storing uncheckpointed attention/SwiGLU intermediates across `48` layers and Gemma 4's `262,144`-token vocabulary up to `12,288` tokens (`p95 = 6,062`, `max = 12,271` in `g2`) exceeds Metal's `107.5 GiB` working set / `80.6 GiB` buffer ceiling. **`grad_checkpoint: true` is therefore required at `12k` context** (`~18.8 GB` peak, `0` OOM; `grad_checkpoint: false` remains viable only for `<=4k` context windows), while that `18.8 GB` steady-state leaves ample headroom on the 128 GiB M4 Max for larger checkpointed models up to `31B–72B` ([D-FT-26](./decisions.md), [Field note 29](./field-notes.md#29-idle-metal-memory-during-checkpointed-qlora-does-not-mean-you-can-turn-off-grad_checkpoint-at-12k-context)).

| Training Regime (`seq=4k–8k`, `batch=1`) | Memory Formula (approx.) | Practical Sweet Spot | Hard Ceiling on `107.5 GiB` Metal |
|---|---|---|---|
| **4-bit QLoRA / QDoRA** (`rank 32–64`) | `~0.55 B/param` + adapters + activations | **`12B–31B`** (`18–42 GB`), **`70B–72B`** (`~65 GB`) | **`~110B–123B` dense** (`~95–106 GiB` w/ grad ckpt; compute-bound at ~8–10 days/epoch) |
| **16-bit BF16 LoRA** (unquantized base, exact fusion) | `~2.0 B/param` + adapters + activations | **`12B` (`~40 GB`)** — zero 4-bit dequantization noise | **`~32B–40B` dense** (`~85–102 GiB` w/ grad ckpt) |
| **Full Fine-Tuning (BF16, all weights)** | `~16 B/param` (`AdamW`) · `~8–10 B/param` (`Adafactor`/`Lion` + ckpt) | **`3B–5B`** (`AdamW`, `~55–85 GB`) | **`~5B–6B`** (`AdamW`) · **`~9B–12B`** (`Adafactor`/`Lion`, `2k–4k` ctx) |
