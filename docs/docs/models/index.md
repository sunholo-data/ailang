---
title: Local Open-Weight Models
sidebar_label: Overview & Use Cases
description: Purpose-trained, Apache 2.0 open-weight models for running AILANG locally at zero API cost on Apple Silicon and desktop GPUs.
---

# Local Open-Weight AILANG Models

AILANG ships purpose-trained, Apache 2.0 open-weight models that know AILANG syntax, algebraic effects, and Z3 contracts natively — without sending a `27,000`-token teaching prompt on every request.

Instead of relying on cloud APIs, you can run AILANG coding agents, verifiers, and parallel module workers offline at **`$0` marginal cost** on Apple Silicon Macs or desktop GPUs via **Ollama** and **Apple Silicon MLX**.

---

## Model Family

| Model | Status | Base Architecture | Prompt Size | Hardware & Active VRAM | Local Speed (M4 Max) | Zero-Leak Held-Out Score |
|---|---|---|---|---|---|---|
| **[AILANG 12B (`v1.1.0`)](/docs/models/ailang-12b)** | **Live Fine-Tune (Apache 2.0)** | Gemma 4 12B (dense) | `2k` (`ft-compact-v1`, `13×` smaller) | `16–24 GB` laptop (MLX 4-bit `7.3 GB`) · `32 GB+` (`13 GB` Ollama `mxfp8` / `nvfp4`) | `33.5 tok/s` (`mxfp8`) · `48.9 tok/s` (`nvfp4`) · `76.2 tok/s` (`4×` parallel) | **`75.0%` Held-Out Core** (Motoko) · **`1,686` Agent ELO** (`pi`) |
| **[Qwen4 35B-A3B (Tier-2 Study)](/docs/models/ailang-35b-a3b)** | **SFT Parked · Use Stock `qwen4:35b-a3b`** | Qwen4 35B-A3B MoE (`3B` active + PLE) | `2k` or `31k` (`3.8 ms` cached prefix) | `32 GB+` Apple Silicon / `24 GB+` GPU (**`21–23 GB`** VRAM across `4 × 128k` at `Q4_K_M`, NVMe) | **`84.6 tok/s`** single-stream · **`104.1 tok/s`** (`4×128k`) · **`998 tok/s`** prefill | Stock untrained: **`87.5%` (`21/24`) Held-Out 24 · `2,270` Agent ELO** (beat 3 SFT rounds: `v3` `16/24`) |

*Gemma is a trademark of Google LLC. Both models are released under Apache 2.0.*

---

## Why Fine-Tune for AILANG?

Zero-shot open models struggle with AILANG unless given the full `27,000`-token language manual in every context window — which eats KV-cache memory, slows down prefill on local hardware, and leaves less room for multi-turn debugging.

Our fine-tuned models internalize three habits directly in the weights:

1. **Compact `2k` system prompt (`ailang prompt --version ft-compact-v1`):** `13×` smaller than the full prompt, cutting input tokens and prefill latency across multi-turn agent loops.
2. **Runtime documentation lookup (`ailang docs <module>`):** Rather than hallucinating standard library signatures, the models check exact function names and parameter order at runtime.
3. **Compile-verify-fix discipline:** Write raw `.ail` modules, verify types and effects with `ailang check`, check `requires`/`ensures` contracts with `ailang ai-check` (Z3), run with `ailang run`, and iterate on structured errors.

---

## Practical Use Cases

### 1. Zero-Cost Local AILANG Coding & Prototyping
Run interactive generation and syntax assistance completely offline with Ollama or MLX — no API keys, no rate limits, and zero per-token cost:

```bash
# Live now — AILANG 12B (v1.1.0, 16k ctx + ft-compact-v1 preloaded)
ollama run marked/ailang-gemma-4-12b "Write a pure AILANG module implementing merge sort with inline tests."
```

### 2. Local Autonomous Coding Agents
Wire a local AILANG model into agent harnesses such as **Motoko**, **pi**, or **OpenCode**. Because the model operates on a `2k`-token prompt instead of `27k`, a `16k–32k` context window comfortably fits full Read → Edit → Check → Run → Fix trajectories.

- **[AILANG 12B](/docs/models/ailang-12b)** reaches **`75.0%` Held-Out Core** in Motoko (`ollama_12b`) at **`3.3×–4.7×` faster** local wall-clock than full-prompt base 12B (`+300` ELO over `2k` base 12B).
- **Stock [`qwen4:35b-a3b`](/docs/models/ailang-35b-a3b)** (`Ollama >= 0.40.21`) reaches **`87.5%` (`21/24`, `2,270` ELO)** out of the box at **`84.6 tok/s`** (`104.1 tok/s` across `4 × 128k` streams in `23 GB` VRAM) — outperforming three LoRA SFT rounds ([post-mortem & verifiable-RL roadmap](/docs/finetuning/qwen4-35b-a3b)).

### 3. Contract & Verification Assistants
Both models are trained on compiler- and Z3-verified trajectories, including `requires` / `ensures` contracts and inline `tests [...]` tables — making them fast local helpers for drafting verified pure functions, tightening effect rows, and checking invariants.

### 4. Parallel Local Swarms & Hybrid Cloud Routing
On a `64–128 GB` Apple Silicon workstation (e.g., Mac Studio), local AILANG models scale cleanly across parallel slots:

- **Parallel module workers:** `OLLAMA_NUM_PARALLEL=4` drives 4 concurrent streams in `29 GB` GPU memory (`76.2 tok/s` aggregate on 12B; `~139 tok/s` aggregate on 35B-A3B).
- **Hybrid routing:** Use a frontier cloud model (or larger local architect) for architecture, cross-package refactoring, and final review, while delegating greenfield module implementation and unit-verified functions to local AILANG workers.

See [Parallel Throughput & Package Swarms](/docs/finetuning/parallel-swarms) for sizing and routing guidance.

---

## Choosing Between Models

| Need | Recommended Model |
|---|---|
| **16–24 GB laptop** (MacBook Air/Pro) | **[AILANG 12B (`v1.1.0`)](/docs/models/ailang-12b)** via MLX 4-bit (`lora/` adapter, `7.3–8.9 GB` RAM) or Ollama `:nvfp4` |
| **32 GB+ Mac / desktop GPU — available today** | **[AILANG 12B (`v1.1.0`)](/docs/models/ailang-12b)** via Ollama (`marked/ailang-gemma-4-12b`) |
| **Fastest single-stream decode (`84.6 tok/s`) & harder Stretch/multi-file tasks (`32 GB+` NVMe)** | **Stock [`qwen4:35b-a3b`](/docs/models/ailang-35b-a3b)** (`21–23 GB` VRAM at `Q4_K_M`, `87.5%` Held-Out 24 / `2,270` ELO; SFT weights parked per [`D-FT-29`](/docs/finetuning/qwen4-35b-a3b)) |

---

## Further Reading

- **[AILANG 12B (`v1.1.0`) Guide →](/docs/models/ailang-12b)**
- **[Tier-2 Qwen4 35B-A3B Study & Stock Serving Guide →](/docs/models/ailang-35b-a3b)**
- **[OS / Local Model Leaderboard & ELO →](/docs/benchmarks/os-model-leaderboard)**
- **[Full Fine-Tuning Engineering Log →](/docs/finetuning)**
