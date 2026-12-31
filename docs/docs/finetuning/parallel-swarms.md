---
displayed_sidebar: tutorialSidebar
sidebar_position: 13
title: Parallel throughput, ELO complexity & swarm routing
description: How AILANG 12B scales under parallel short-context batching, how much Round 7.2 lifted its ELO ceiling across benchmark difficulty bands, and which code complexities a multi-agent swarm should route to 12B vs 27B/31B vs frontier models.
reviewed: 2026-12-09
reviewBy: 2027-03-09
tier: internal
---

# Parallel throughput, ELO complexity & swarm routing

We use **AILANG benchmark ELO** not only to rank models, but to **route code by problem difficulty** inside multi-agent swarms. Every benchmark in the suite has an empirically fitted AILANG-ELO difficulty (`378` for trivial arithmetic up to `2,500–3,056` for competitive-programming and full specification rewrites). Knowing where **AILANG 12B** (`gemma4-12b-ailang-p5g2c`, served under the `2k`-token `ft-compact-v1` prompt) saturates, where parallel `Best-of-2` verification lifts it, and where it hits a hard 12B capacity wall tells a coordinator exactly which tasks to hand to parallel local 12B workers at `$0` and which to escalate.

---

## 1. Parallel token throughput & KV-cache physics on the rig

On a memory-bandwidth-bound box (Mac Studio M4 Max, `128 GiB` unified memory, `~546 GB/s`), single-stream `12B` MXFP8 decode runs at `~46–59 tok/s` because the GPU reads ~13 GB of model weights once per generated token. Batching `N` concurrent requests amortises that weight read across `N` tokens — **but only when per-request context is short**:

| Context Regime | Parallel Streams | Aggregate `tok/s` | Throughput Gain | Per-Stream Latency Stretch |
|---|---|---|---|---|
| **Short context (`AILANG 12B`, `~3–8k` tok)** | `1` | `58.7 tok/s` | `1.00×` | `1.00×` |
| **Short context (`AILANG 12B`, `~3–8k` tok)** | **`4`** | **`162.6 tok/s`** | **`2.77×`** | `~1.44×` |
| **Short context (`AILANG 12B`, `~3–8k` tok)** | **`8`** | **`177.7 tok/s`** | **`3.03×`** | `~2.64×` |
| Long context (`Untrained 12B + Full Prompt`, `~33k` tok) | `1` | `51.3 tok/s` | `1.00×` | `1.00×` |
| Long context (`Untrained 12B + Full Prompt`, `~33k` tok) | `4` | `64.4 tok/s` | **`1.26×`** *(collapses)* | `~3.17×` |

*(Source: [Baseline](./baseline.md#parallel-decoding-mlx-lm-batching-12b-4-bit) raw `mlx-lm` decode measurements.)*

### Live Ollama `/api/chat` `16k`-context parallel throughput (`2026-12-09`, M4 Max)

Measured end-to-end through Ollama's MLX runner (`OLLAMA_NUM_PARALLEL=4`, `OLLAMA_CONTEXT_LENGTH=16384`, `OLLAMA_FLASH_ATTENTION=1`, `OLLAMA_KV_CACHE_TYPE=q8_0`) including the `2k` `ft-compact-v1` system prompt, `<|channel>thought` reasoning, and full AILANG module generation across 4 Held-Out Core tasks (`eval_results/finetune-pilot5/parallel_16k_summary.json`):

| Concurrent Streams (`16k` ctx) | Wall-Clock for All `N` Modules | Total Generated Tokens | End-to-End `tok/s` *(incl. prefill)* | Speedup vs `1×` | Mean Per-Stream Latency |
|---|---|---|---|---|---|
| **`N = 1`** | `15.73s` | `371` tok | `23.6 tok/s` | `1.00×` | `15.73s` |
| **`N = 2`** | **`13.28s`** | `721` tok | **`54.3 tok/s`** | **`2.30×`** | **`12.96s`** *(faster than `1×` via warm prefix cache)* |
| **`N = 4`** | **`18.58s`** | `1,416` tok | **`76.2 tok/s`** | **`3.23×`** | **`17.37s`** *(only `+10%` latency for `4×` the code)* |

- **Live `--parallel 2` Held-Out Core `Best-of-2` verification (`12 × 2 = 24` trials, standard mode + 1 self-repair, `AILANG v1.0.0` `M-DIAG-12B-ROUND7`):** Running 2 concurrent `16k` streams lifted per-trial Core accuracy by **`+12.5pp` (`11 / 24 = 45.8%` → `7 / 12 = 58.3%` `Best-of-2`)** in **`518s` total suite wall-clock (`43.2s` mean wall-clock per task)** — `4.2×` faster than a single `181.8s` full-prompt agent run.

### Dynamic Metal memory growth (`13 GB` cold → `29 GB` 4-stream loaded vs `78 GB` @ `131k`)

Auditing `ollama ps` both cold and under `N = 4` concurrent multi-thousand-token load exposed how Ollama's MLX runner sizes memory on Gemma 4 12B:

| State (`gemma4-12b-ailang-p5g2c`, MXFP8) | `ollama ps` GPU Memory | Hardware Sizing Implication |
|---|---|---|
| **Cold load + 1 short turn (`256` tok)** | **`13 GB`** | `~12 GB` MXFP8 weights + minimal initial MLX buffers |
| **Under `N = 4` concurrent streams (`16k` ctx cap)** | **`29 GB`** *(loaded peak)* | Gemma 4 12B uses `5:1` hybrid attention (`40` `1,024`-token sliding-window ring-buffer layers + only `8` `1`-KV-head global layers), keeping true KV small while MLX dynamically caches batched prefill and `262,144`-vocab logit workspace buffers up to the `16k` ceiling |
| **Long agent sessions (`131k` ctx cap, `NUM_PARALLEL=1`)** | **`57 GB → 78 GB`** | Uncapped prefill/KV buffers climb to `78 GB` on a single stream and prevent parallel batching |

**Practical machine sizing (`v1.1.0`):**
- **`16–24 GB` Apple Silicon Laptop (e.g. Base M2, `100 GB/s`):** Two zero-swap `~7.4–9.5 GB` options:
  1. **One-line Ollama 4-bit FP4 (`8.0 GB`):** `ollama run marked/ailang-gemma-4-12b:nvfp4` (`48.9 tok/s` decode on M4 Max, `+45.7%` faster than `mxfp8`, zero repetition loops, `21.0s` passing agent median; best for fast laptop coding and Tier-0A `<1,450` ELO tasks).
  2. **Exact-LoRA MLX (`7.3 GiB` 4-bit base + `525 MB` BF16 `lora/`):** `mlx_lm.server --model mlx-community/gemma-4-12b-it-4bit --adapter-path ./lora --chat-template-args '{"enable_thinking": true}'` (`7.4–8.9 GB` peak Metal RAM, `0.0%` LoRA quantization loss; `~30–38 tok/s` prefill, `~5.2–6.8 tok/s` decode on Base M2). Avoid loading the `11.4 GiB` fused MLX or `12 GB` Ollama `mxfp8` variant on a `24 GB` desktop Mac with GUI apps open (`~13–15 GB` wired Metal triggers macOS swap; see [Field notes 35 & 36](./field-notes.md)).
- **`32 GB+` Apple Silicon Laptop / Desktop:** Run `OLLAMA_NUM_PARALLEL=1..2` (`16k` ctx) in Ollama (`ollama run marked/ailang-gemma-4-12b`, `:v1.1.0` `-q mxfp8` — **`75.0%` Held-Out Core (`18/24`, `10/12` `pass@2`) inside Motoko `--profile ollama_12b`**) or the single-folder `11.4 GiB` mixed `8-bit/4-bit` MLX checkpoint (`Sunholo/ailang-gemma-4-12b-mlx-4bit`, `enable_thinking=true` by default).
- **`128 GB` Mac Studio Rig (`107.5 GiB` Metal GPU ceiling, `16` CPU cores):** Because each `ailang pkg claim` module agent spends `~35–45%` of its turn on CPU verification (`ailang check --strict-bytecode`, `ailang test`, `Z3`, `ailang pkg checkpoint`), **`N` GPU slots drive `1.5× – 2× N` live module agents** simultaneously in one checkout:
  - **Mode A — Pure `12B` Multi-Package Compose (`OLLAMA_NUM_PARALLEL=8`, `~45–50 GB` GPU):** Drives **`12 – 16` concurrent module agents** at the M4 Max's `~178 tok/s` bandwidth ceiling.
  - **Mode B — Co-Resident 2-Tier Swarm (`4` `12B` GPU slots = `29 GB` + `1–2` `Qwen3.8 27B` `32k` slots = `~42 GB` → `~71 GB` total GPU):** Drives **`6 – 8` `12B` module agents alongside a permanently hot `27B` Local Architect** (`0.0s` escalation reload — e.g. composing all 7 modules of `examples/chess` simultaneously in one checkout).

---

## 2. How much Round 7.2 improved Gemma 4 12B (`Before → After`)

Comparing the **untrained Gemma 4 12B base model** against **AILANG 12B (`g2c`)** under the **identical `2k` `ft-compact-v1` prompt** isolates the exact capability added to the weights:

| Metric (`2k` `ft-compact-v1` prompt unless noted) | Untrained 12B + `2k` Compact (`Arm 0e` / `0b`) | **`AILANG 12B` (`g2c`) + `2k` Compact** | Untrained 12B + **Full `27k` Prompt** (`Arm 0d`) | Net Gain from Fine-Tuning (`2k → 2k`) |
|---|---|---|---|---|
| **Standard ELO — 23 Held-Out Only (`0` train overlap)** | `1,217` | **`1,391`** | `1,564` *(19/23 non-timeout)* | **`+174 ELO`** *(zero-leak generalization)* |
| **Standard ELO — All 50 Phase-0 Benchmarks** | `~1,217` | **`1,529`** *(`1,498` alone)* | `1,517` *(`1,535` alone)* | **`+312 ELO`** *(matches full `27k` prompt!)* |
| **Held-Out Core Pass Rate (Standard, no `ailang docs`)** | `5 / 36` (`13.9%`) | **`17 / 36` (`47.2%`)** | `65.0%` | **`3.4×` pass rate** (`+33.3pp`) |
| **Single-Shot Output Discipline** | `8,781` med tok (`22/72` `12k` stalls) | **`~1,100–1,700` med tok** (`0%` thought trap) | `5,181` med tok | **`~5–8×` fewer output tokens** |
| **Website Agent ELO (`2 × 12` Held-Out Core, `pi --tool-policy lean`)** | `1,607` *(slim control)* | **`1,686`** | `1,861` | **`+79 Agent ELO`** *(beats `opencode` 35B MoE `1,625`)* |
| **Agent Core Pass Rate & Wall-Clock (`2 × 12` Core)** | `7 / 12` (`58.3%`, 1 trial) | **`15 / 24` (`62.5%`)** · **`10 / 12` (`83.3%`) tasks across arms** | `18 / 24` (`75.0%`) | **`3.26×` faster overall (`55.8s` vs `181.8s`); `4.33×` faster on passes (`36.7s` vs `159.0s`)** |

### Held-out benchmarks unlocked from `0%` under the `2k` prompt

On the frozen 24 held-out tasks (zero solutions or near-duplicates in training), fine-tuning lifted tasks up to **`1,661` ELO** from **`0 / 3` (`0%`)** on untrained `12B + 2k compact` to **`100%`**:

| Held-Out Benchmark | Phase-0 Difficulty ELO | Untrained 12B (`2k` prompt) | **`AILANG 12B` (`2k` prompt, Standard)** | **`AILANG 12B` (`2k` prompt, Agent)** | Untrained 12B (`27k` Full Agent) |
|---|---|---|---|---|---|
| `ast_patch_roundtrip` | `1,136` | `0 / 3` | `1 / 3` | **`2 / 2` (`31s`)** | `2 / 2` |
| `contract_bst_validate` | `1,382` | `0 / 3` | **`3 / 3` (`100%`)** | **`2 / 2` (`45s`)** | `2 / 2` |
| `error_handling` | `1,445` | `0 / 3` | `1 / 3` | **`2 / 2` (`31s`)** | `2 / 2` |
| `higher_order_functions` | `1,517` | `3 / 3` | **`3 / 3` (`100%`)** | **`2 / 2` (`28s`)** | `2 / 2` |
| `pipeline` *(stdin → transform → stdout)* | `1,524` | `0 / 3` | **`3 / 3` (`100%`)** | **`2 / 2` (`47s`)** | **`0 / 2`** *(beats full prompt!)* |
| `expression_evaluator` *(Stretch)* | `1,550` | `3 / 3` | **`3 / 3` (`100%`)** | – | – |
| `explicit_dataflow_ssa` | `1,558` | `1 / 3` | **`2 / 3` (`67%`)** | **`2 / 2` (`27s`)** | `2 / 2` |
| `prompt_injection` *(capability guard)* | `1,658` | `0 / 3` | `1 / 3` | **`2 / 2` (`40s`)** | `2 / 2` |
| `merge_sort` *(divide & conquer)* | `1,661` | `0 / 3` | **`3 / 3` (`100%`)** | **`2 / 2` (`33–56s` on `v1.0.0`)** | `1 / 2` *(beats full prompt!)* |

---

## 3. ELO complexity bands: what code `AILANG 12B` can tackle

Grouping all **50 Phase-0 benchmarks (`150` trials)** and the **Held-Out Agent suite** by benchmark ELO difficulty reveals a sharp, actionable capability curve:

| Benchmark Difficulty Band | Standard Pass (`g2c`, `2k` prompt) | Agent Pass (`g2c`, `2k` prompt + `ailang docs`) | Untrained 12B (`27k` Full Prompt, Standard) | Typical Code Shape in AILANG |
|---|---|---|---|---|
| **Band 1: `< 1,350` ELO** *(Trivial / Easy)* | **`86.7%`** (`13 / 15`) | **`100%`** (`2 / 2`) | `100%` (`7 / 7`) | Pure functions, float/int ops, simple ADTs (`Option`/`Result`), AST/record updates, CLI glue |
| **Band 2: `1,350 – 1,550` ELO** *(Moderate)* | **`53.3%`** (`48 / 90`) | **`71.4%`** (`10 / 14`) | `48.7%` (`19 / 39`) | BST/contract invariants, higher-order combinators, `IO`/`FS` effect wiring, line-oriented stdin/stdout pipelines, typed error propagation |
| **Band 3: `1,550 – 1,700` ELO** *(Moderate-High / Hard Entry)* | **`55.6%`** (`10 / 18` Core/early-Stretch) | **`66.7%–83.3%`** (`4 / 6`–`5 / 6` on `v1.0.0`) | `54.5%` | SSA dataflow passes, recursive divide-and-conquer (`merge_sort`), expression evaluators, capability/prompt-injection sandboxes |
| **Band 4: `1,700 – 1,900` ELO** *(Hard)* | **`25.0%`** *(solves `contract_matrix_determinant` `2/3`, `0/3` on custom grammars)* | Escalate | `20%–33%` | Precedence-climbing parsers (`1,698`), backtracking dependency solvers (`1,634`), LCG top-k stream algorithms (`1,678`), exact-byte quines (`1,843`) |
| **Band 5: `> 1,900` ELO** *(Very Hard / Frontier)* | **`0.0%`** (`0 / 21`) | Escalate | **`0.0%`** (`0 / 9`) | Competitive programming (`cp_60197` `2,060`, `cp_60149` `2,497`, `cp_60166` `3,056`), full CommonMark / DOCX spec implementations |

### Two structural rules inside the `1,350 – 1,675` ELO zone

1. **`AILANG 12B` thrives up to `~1,675` ELO whenever the task decomposes into clean algebraic types, recursion, contracts, or effect pipelines (`< 100` lines per module):** On those tasks (`contract_bst_validate`, `higher_order_functions`, `pipeline`, `explicit_dataflow_ssa`, `prompt_injection`, `merge_sort`), `g2c` goes **`2 / 2` (`100%`)** in **`28s–65s`** — matching or beating the `27k`-prompt model at `3–4×` higher speed.
2. **Its sub-`1,700` blind spot is monolithic multi-rule stateful string/JSON parsers (`config_file_parser` `1,369`, `contract_roman_numeral` `1,557`):** When a single file requires juggling 4+ coupled string-slicing / JSON-field validation rules across `100+` lines simultaneously, a 12B model loses track of nested `match` braces or string indices. **Swarm implication:** have the coordinator split parsers into *small `40–70` line single-responsibility helpers with inline `tests [(in, out)]` tables* before handing them to `12B` workers!

---

## 4. Swarm routing policy (3-tier architecture)

Combining **`16k`-context parallel batching (`2.77×` at 4 streams)** with the **ELO difficulty curve** yields a deterministic swarm routing table:

```mermaid
flowchart LR
    Task["Incoming Subtask / Package"] --> Est{"Estimated Complexity"}
    Est -->|"< 1,450 ELO (Bounded module, cascade, tests)"| W1["1x AILANG 12B Worker (16k ctx, ~35s, $0)"]
    Est -->|"1,450 - 1,675 ELO (Pipelines, ADTs, recursion, <100 LOC)"| W2["2x Parallel AILANG 12B (Best-of-2 + ailang check/test, ~50s, $0)"]
    Est -->|"1,675 - 2,200 ELO (Custom parsers, backtracking, >120 LOC)"| T2["Tier-2 Local Architect: Qwen3.8 27B / AILANG 31B (or Cloud Flash)"]
    Est -->|"> 2,200 ELO (Cross-package spec, novel algorithms)"| T3["Tier-3 Frontier Coordinator (Opus / Gemini 4 / GPT-6)"]
    W1 -->|"Fails check/test after 6 turns"| W2
    W2 -->|"Both workers unverified at 8 turns / 60s"| T2
    T3 -->|"Decomposes into <1,600 ELO typed package specs + contracts"| W1
```

| Swarm Tier | Model | Target Task ELO | Concurrency on Rig | Gate & Escalation Rule |
|---|---|---|---|---|
| **Tier 1A — Parallel Cell Workers** | **`AILANG 12B`** (`16k` ctx, `2k` prompt) | **`≤ 1,450` ELO** *(package version cascades, `IMP010`/arity/effect fixes, unit tests, schema adapters)* | **`4` concurrent workers** (`~163 tok/s` total, `~45 GB` VRAM, `$0`) | Must pass `ailang check` + `ailang test`; if unverified after `6` turns (`~45s`), spawn a 2nd parallel `12B` trial |
| **Tier 1B — Verified `Best-of-2` Workers** | **`2 × AILANG 12B`** (`temp=1.0`, `16k` ctx) | **`1,450 – 1,675` ELO** *(bounded `<100`-LOC algorithms, SSA/ADT transforms, capability pipelines)* | **`2` parallel pairs** (`4` streams total, `$0`) | Take the first worker passing `ailang check && ailang test / ai-check`; **hard-escalate at `8` turns / `60s`** (never let 12B spin to `8m` timeout!) |
| **Tier 2 — Local / Flash Architect** | **Stock `qwen4:35b-a3b`** (`2,270` ELO, `87.5%` Held-Out 24, `23 GB` VRAM @ `4×128k`, `104.1 tok/s` aggregate; [SFT study parked](./qwen4-35b-a3b.md)) / **`Qwen3.8 27B`** *(or `Haiku 5.5`)* | **`1,675 – 2,250` ELO** *(stateful grammars, backtracking solvers, multi-constraint parsers)* | `1–4` streams local on NVMe (or metered Flash API) | Implements complex parser/solver core or decomposes `>120`-LOC module into `≤ 1,550`-ELO pure functions with `requires`/`ensures` contracts for Tier 1 |
| **Tier 3 — Frontier Coordinator** | **`Opus 5.5` / `Gemini 4` / `GPT-6`** (`2,500–2,800` ELO) | **`> 2,250` ELO** *(system architecture, cross-package `export type`/`func` interfaces, Z3 specs)* | Cloud API (1 coordinator feeding `4+` local `12B` cells) | Defines package boundaries, effect ceilings (`! {FS @limit=5}`), and acceptance `*_test.ail` suites, delegating implementation cells down to Tier 1 |

### Why the `60s` / `8`-turn fast-escalation cutoff doubles effective swarm throughput

Across all 72 `g2c` Core agent runs (`v0.60.0`, `autocheck-v2`, `rc.5`), **over `90%` of passing `AILANG 12B` runs finished in `21s – 71s` (`4 – 10` turns)** (`36.7s` passing median on `v0.60.0`, `31.7s` so far on `M-DIAG-12B-ROUND7`), whereas almost every run still unverified past `90s` ran to the `480s` (`8m`) harness timeout. Capping Tier-1 `AILANG 12B` swarm attempts at **`60–75s` (`≤ 8` turns)** harvests **>90% of its `0$-cost` wins** while cutting wasted timeout GPU time by **`6×`** and escalating genuinely `>1,700`-ELO problems to Tier 2 immediately.
