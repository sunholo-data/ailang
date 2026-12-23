---
sidebar_position: 1
title: Fine-tuning AILANG models
description: Research log for training small, local AILANG-expert models — what we measured, what we decided, and what we publish.
reviewed: 2026-12-23
reviewBy: 2027-03-23
tier: internal
---

# Fine-tuning AILANG models

This section is the open research log for a question we started on 2026-11-05: **can a small
open-weight model, fine-tuned on AILANG, do useful agent work locally at $0, without the
26k-token teaching prompt?** We record measurements, decisions and dead ends as they happen,
including the ones that go against us.

## The strategy, in one place

Read this first when picking the work up. It has not changed since [D-FT-3](./decisions.md) and
[D-FT-4](./decisions.md); rounds change the order of work, not the aim.

- **Aim:** AILANG 12B does agent work with a **small prompt** (about 2,000 tokens, not 27,000).
- **How it stays accurate:** it knows the core of the language from training, and it **looks up
  exact library names and signatures at run time with `ailang docs`** instead of guessing them.
- **How it works:** it writes through the tools, checks contracts with Z3 (`ailang ai-check`) and
  helper tables with `ailang test`, runs what it wrote, compares the printed output with the
  expected output, and fixes what differs.
- **The bar:** the untrained model with the full prompt, 18 of 24 runs on the 12 Core tasks
  (measured 2026-11-29). A fine-tune that does not match it is not released.
- **Round 6 order of work:** language first (sets f1 and f2, tested single-shot), then the set meant
  to become the model (f3: f2 plus agent episodes that look names up and check their output).
- **Single-shot tests are a check on language knowledge only.** They are not the goal and do not
  decide a release.
- **What it is compared with outside the programme:** [Where AILANG 12B sits](./comparison.md).
  It gives the anchored ratings of the open-model ladder, cheap cloud models and Qwen4, and the
  ELO milestones a fine-tune would pass. Published benchmarks can't place 12B-class models, so
  that comparison comes from our own measurements.

## Why

- **The rig is saturated.** A 27B model at a 131K context occupies ~49 GB, and Ollama serves one
  model at a time. Smaller models free memory for parallel lanes.
- **The teaching prompt is the bulk of every agent context.** At ~33k tokens, parallel decoding on
  the rig gains only ~1.26× from batching. At short contexts it gains ~2.8×. A model that does
  not need the prompt makes parallel agents pay off. See [Baseline](./baseline.md).
- **AILANG was designed for AI self-discovery.** Its compiler errors name the fix, and `ailang docs`,
  `ailang examples` and `ailang iface` expose the language at runtime. A fine-tune that learns to
  *use* those tools should stay useful as the language moves.

## The approach (two acts)

We began by fine-tuning for **agent habits, not memorisation** ([Pilots 1–4](./pilot-4.md)):
- write its solution through the tool and never answer in chat;
- check every write and apply the fix the compiler names;
- look up a stdlib name before guessing it;
- trust the compiler over its own memory;
- stop once the program is verified.

Four pilots proved that trajectory SFT fixes tool-protocol discipline (0 protocol misses, 3× fewer
tokens on passes), **but habits cannot substitute for knowing the language**: an untrained Gemma 4
12B given the same 2.4 KB slim prompt matched our best habit fine-tune (`9–10/23` vs `10/23`,
[D-FT-18](./decisions.md)), while the full teaching prompt lifted the untrained model to `16/23`.
[Pilot-5](./pilot-5.md) ([D-FT-19](./decisions.md)) therefore reverses the order: **teach the
language first** from verified repository, benchmark and repair programs, while preserving the
model's `<|channel>thought` reasoning, and train lean-`pi` agent episodes jointly in a single stage.
See [Training data](./data.md).

### What "workable at 12B" means — and our target workloads

Even with the full 26k-token teaching prompt, untrained Gemma 4 12B passes **12 of 12 (`100%`) Core**
benchmarks in agent mode, and **5 of 12 (`42%`) Stretch** competitive-programming puzzles
([Pilot-1](./pilot-1.md)). The job of a 12B release fine-tune is **bounded, compiler-verified work at
short context (~3–5k tokens, where 4-stream batching scales ~2.7×)** while escalating open-ended
algorithmic design to frontier models:

1. **Package-boundary cell workers (`Frontier Coordinator + N × 12B Package Agents`):** A frontier
   model defines cross-package `export type` / `export func` signatures, `requires`/`ensures`
   contracts, effect ceilings (`! {FS, Net @limit=3}`), and `*_test.ail` specs; 4+ parallel local 12B
   workers implement or maintain individual packages inside compiler-enforced boundaries (`~2–4k`
   tokens per package) and escalate upstream if an exported interface must change.
2. **Autonomous package upgrades & cascades ([Autonomous Package Updates](../guides/autonomous-package-updates.md)):**
   95% of the code already exists on disk. Local 12B workers bump `ailang.toml`, run `ailang lock` →
   `ailang check --package .` → `ailang test --package .`, fix localized `IMP010` / arity / ADT /
   effect-row breaks at `$0.00` (vs `$0.18–$0.25`/dependent in cloud) under the `always-PR` gate, and
   escalate only non-trivial breaking redesigns.
3. **Air-gapped private email & document parsing (`ailang-parse` / `eparse`):** Raw emails,
   invoices, and contracts stay 100% on local Apple Silicon, while AILANG's capability sandbox
   (`--caps FS,IO`, **no `Net`**, plus `Declassify` gates) mathematically prevents indirect prompt
   injections inside untrusted documents from exfiltrating data — either by synthesizing deterministic
   typed parsers once or calling the local 12B model via `std/ai` (`! {FS, AI @limit=1}`).
4. **Multimodal + AILANG (`vision` + `audio` preserved on the 12.4B unified checkpoint):** Because
   LoRA adapts only `language_model.model.layers.*`, preserving the frozen `vision_embedder` /
   `embed_vision` (and `audio`) tensors during export ([Field note 22](./field-notes.md#22-text-only-fuse-tools-silently-drop-vision-and-audio-towers-from-unified-models))
   keeps scanned-PDF/table/receipt OCR and UI/WASM screenshot debugging inside the same local
   AILANG-fluent model with zero extra retraining.

### What fine-tuning can and cannot do here (stated 2026-11-28)

After five pilots this is the position, written down so the next session does not have to
rediscover it.

- **There is already a working 12B AILANG model, and it is not a fine-tune.** The untrained Gemma 4
  12B with the full teaching prompt passes 12 of 12 Core agent tasks and 16 of 23 overall. It is
  released as the baseline, version 0 ([D-FT-20](./decisions.md)). Its cost is speed: about 34,000
  prompt tokens per conversation and 5,000 to 7,000 thinking tokens per answer.
- **Fine-tuning did teach the model AILANG.** With no prompt, the untrained model writes compiling
  AILANG 0% to 4% of the time. After training on 2,000 to 3,500 examples that is 25% to 49%.
- **It has not replaced the prompt.** A prompt is perfect recall: every rule and signature is in
  front of the model on every request. Training is lossy recall: a fact sticks only if the model
  has seen it several times in different settings, and AILANG fails a whole program for one wrong
  import name. No fine-tune has matched the untrained model with the full prompt.
- **The goal is now narrower.** A fine-tune earns its place by matching version 0 on the Core tasks
  with a far shorter prompt and shorter thinking, which would make each task several times faster on
  the rig. It is trained and served under the same mid-size prompt, and it looks up rare signatures
  with `ailang docs` instead of memorising them.
- **What is still unknown.** Whether a 12B model with a rank-32 adapter can also beat the full
  prompt on accuracy. The small gated test in [pilot-5](./pilot-5.md) (about 2,000 examples, a few
  hours of GPU) is how that is decided. If it does not move, the next step is full fine-tuning or a
  larger Gemma, not another change to the data.
- **Vision and audio are extras.** They come after a working text model ([D-FT-21](./decisions.md)).

## Post-`v1.0.0` strategy: parallel serving, publishing, retraining policy, and bigger models

Ratified on `2026-12-09` ([D-FT-27](./decisions.md)) alongside the `AILANG v1.0.0` release:

### 1. `16k`-context parallel serving & `Best-of-2` verified execution

Compressing the system prompt from `27k → 2k` tokens (`ft-compact-v1`) is what unlocks parallel batching on Apple Silicon ([Baseline](./baseline.md#parallel-decoding-mlx-lm-batching-12b-4-bit): **`2.77×` throughput at 4 short-context streams = `162.6 tok/s`** vs `1.26×` at `33k` context):

- **Serving configuration:** Package `AILANG 12B` with **`PARAMETER num_ctx 16384`** (`temperature 1`, `top_k 64`, `top_p 0.95`) and serve under **`OLLAMA_NUM_PARALLEL=4`** (or `mlx-lm` continuous batching). On the rig, dropping `num_ctx` from `131,072` to `16,384` shrinks KV-cache reservation **8× (`~65 GB → ~8 GB` per slot)**, fitting **4 concurrent streams + 13 GB MXFP8 weights inside `~45 GB` VRAM** (less than the `78 GB` consumed by a single `131k` slot).
- **Two parallel execution modes:**
  1. **4-Worker Package / Cascade Swarms:** Four independent local `12B` workers upgrading or maintaining packages concurrently at `~2.77×` rig throughput (`$0`/token).
  2. **Parallel `Best-of-2` (`pass@2`) Verified Solving:** Because `ailang check` + `ailang test` / `ailang ai-check` provide a deterministic verification oracle, running **2 parallel `16k`-ctx trials** on one task and taking the first verified solution lifts single-run Core accuracy (`62.5%`) into the `~80%+` band in **`~45–55s` wall-clock** (`>3×` faster than one `181.8s` full-prompt run).

### 2. Publishing `AILANG 12B` (`v1.0.0` companion release)

Per Google's External Gemma Model Variant Guidelines ([D-FT-2](./decisions.md), [D-FT-23](./decisions.md)):

- **Display name:** **`AILANG 12B`** *(never include `"gemma"` in the display title)*
- **Repository / Hub slug:** **`<org>/ailang-gemma-4-12b`** ([`marked/ailang-gemma-4-12b:v1.0.0`](https://ollama.com/marked/ailang-gemma-4-12b) on Ollama Hub; [`Sunholo/ailang-gemma-4-12b`](https://huggingface.co/Sunholo/ailang-gemma-4-12b) on Hugging Face; mirrored in the GCS release artifact bucket)
- **License & required attribution:** **Apache 2.0** — *"AILANG 12B is a model fine-tuned on AILANG code, based on Gemma 4 12B. Gemma is a trademark of Google LLC."*
- **Published artifacts:** (1) Ollama `-q mxfp8` image (`marked/ailang-gemma-4-12b`) with the `16k`-context `Modelfile`, (2) Hugging Face fused BF16 safetensors (multimodal towers preserved via `preserve_multimodal.py`), mixed `8-bit/4-bit` Apple Silicon MLX weights (`11.4 GiB`, keeping LoRA linear layers at 8-bit per [Field note 34](./field-notes.md#34-never-re-quantize-qlora-adapters-back-into-4-bit-mlx_lmfuse-without---dequantize--200-quantization-noise-drowns-the-lora-update)), and `525 MB` BF16 LoRA `adapters.safetensors` (`7.3 GiB` when loaded onto the 4-bit base), and (3) model card pairing the checkpoint with `ailang prompt --version ft-compact-v1` + `ailang docs <module>`.

### 3. When we retrain — and when we do not

With `v1.0.0` freezing the 17 Stable stdlib modules (280 exports) and core syntax, **continuous retraining ends**. Additive stdlib modules, packages, and diagnostic improvements flow through `ailang check` + `ailang docs` at zero training cost.

| Retraining Trigger | Quantitative Threshold | Run Scope | Compute Budget |
|---|---|---|---|
| **1. Post-`v1.0.0` stdlib alignment (`g2d`, optional)** | Residual `v0.60.0 → v1.0.0` stdlib drift (e.g. `std/json` `JInt` or pre-1.0 renames) costs `≥ 2/24` Core runs after `M-DIAG-12B-ROUND7` | 1 short warm-start (`~1,000–1,200` steps @ `lr=5e-6`) on `v1.0.0`-reverified repairs | `~6–8` rig GPU-h |
| **2. Harness / tool-contract change** | Switching served tool schemas or `write` output format (e.g. dedicated Motoko / `ailang_only` minimal harness; [Field note 33](./field-notes.md#33-even-silent-on-ok-write-time-autocheck-creates-an-implicit-contrast-trap-unless-trained-in-distribution)) | Warm-start trajectory adaptation (`~1,000` steps) in the exact served tool format | `~6–8` rig GPU-h |
| **3. Minor-release drift or production corpus milestone (`v1.1`, `v1.2`)** | 1-hour `2 × 12` Core check drops by **`≥ 2/24` (`≥8pp`)**, OR **`≥500–1,000` new verified production episodes/modules** accumulate from Studio/World/package runs | Fresh pooled 1-epoch run from base (`DAgger`-style, [D-FT-13](./decisions.md)) | `~50–65` rig GPU-h *(or `~4h` H100)* |
| **4. Step-change base model (`Gemma 5` / new `8B–16B` open base)** | Beats untrained Gemma 4 12B (`1,535` ELO) by **`≥ +150–200 ELO`** on the 50-benchmark Phase-0 panel with clean thinking + tool templates | Full Round 7.2 recipe (`g2b + g2c`) transferred to the new base | `~65–75` rig GPU-h *(or `~5h` H100)* |

**Hard anti-triggers:**
1. **Compiler diagnostic beats weight patch:** Never retrain around a misleading parse/type error when a 15-line compiler hint (`M-DIAG-12B-ROUND7`) fixes it in 1 turn for every model at `0` GPU hours.
2. **Maximum 2 stacked warm-starts (`base → g2b → g2c [→ g2d]`):** Beyond 2 warm-starts, pool all verified data back into a fresh 1-epoch base run to prevent adapter drift.
3. **Hard promotion gate:** A candidate replaces the published `AILANG 12B` tag only if it matches or beats the incumbent on the `2 × 12` Held-Out Core agent suite with `<0.5%` dropped tool calls.

### 4. Two-tier local stack & cloud GPU (`27B–35B`) schedule on GCP credits

On the Studio, two local models cover distinct roles at `$0`/token:
- **Tier 1 — `AILANG 12B`:** Fast `4×` parallel package, cascade, and bounded-module cell worker (`~163 tok/s` aggregate, `~45 GB` across 4 streams).
- **Tier 2 — `AILANG 27B / 31B`:** Single-stream local **"Architect & Hard-Bug Escalation"** model (`~22–25 GB` MXFP8 at `16k` ctx) for `Stretch`/`Frontier` algorithms, complex parsers, and Z3 invariant synthesis.

Because training a `27B–31B` dense model for 1 epoch on the M4 Max locks the Studio's single GPU for **`~150–170 h` (`~7` days)**, Tier-2 training moves to **Google Cloud GPUs (`1× H100 80GB` or `1× A100 80GB`) using GCP credits**, exporting the `~600 MB` adapter back to the Studio for `Z3`/`ailang` verification and `-q mxfp8` Ollama serving:

> **GCP billing rule:** Consumer `colab.research.google.com` uses separate paid Compute Units and does **not** draw from GCP credits. Run via **Colab Enterprise (Vertex AI)**, **Vertex AI Custom Training Jobs**, or an ephemeral **GCE Spot GPU VM** (`a3-highgpu-1g` H100 / `a2-ultragpu-1g` A100) pulling `mix.tar.gz` from GCS, streaming checkpoints to GCS, and auto-terminating on completion (`~7–9 h` on `1× H100` = `~$25–$45` of Spot credits for a full 16-bit BF16 LoRA epoch).

| Phase | Target | Measured Outcome / Next Bar |
|---|---|---|
| **Phase 0 (`Done`)** | **`AILANG 12B v1.0.0` (`g2c`) → `v1.1.0` (`g2d`)** | Published [`Sunholo/ailang-gemma-4-12b`](https://huggingface.co/Sunholo/ailang-gemma-4-12b) + [`marked/ailang-gemma-4-12b`](https://ollama.com/marked/ailang-gemma-4-12b) (`:v1.1.0` `mxfp8` = **`75.0%` Held-Out Core** in Motoko `ollama_12b` + `:nvfp4` = `48.9 tok/s`, [Field note 36](./field-notes.md#36-co-training-weights--motoko-ollama_12b-v110-g2d-reaches-750-held-out-core-000-dropped-calls--and-ollama-fp4-nvfp4-489-toks-beats-mlx-affine-dwq-4-bit-on-loop-safety)) |
| **Phase 1 (`Done`)** | **PyTorch / `Qwen4ChatEncoder` Mask Parity & `preflight_gate.py`** | `100.00%` real-tokenizer mask parity + 7-gate deterministic blocker (`tools/finetune/preflight_gate.py`, `19/19` unit tests) verified on boot before PyTorch loads weights |
| **Phase 2 (`Measured & Parked`, `D-FT-29`)** | **`Qwen4 35B-A3B` MoE (`v1` → `v2` → `v3` on `1× H100`, `$3.60`/ep)** | Solved single-H100 CPU-pinned `38.15 GiB` PLE training + GGUF BPE patching, and proved stock local `qwen4:35b-a3b` (`Q4_K_M`, `23 GB` @ `4×128k`, `104.1 tok/s`) already hits **`21/24` (`87.5%`, `2,270` ELO)** — outperforming three `31k → 2k` SFT rounds (`v3` `16/24`). Parked without weight release ([full post-mortem & preserved artifacts](./qwen4-35b-a3b.md)) |
| **Phase 3 (`Next Iteration`)** | **Verifiable RL (`GRPO`) from Clean `Qwen4` Base & Narrow Symbiosis Heads** | Start from clean `21/24` `Qwen4-35B-A3B` base under a single unswapped prompt with on-policy `GRPO` gated by `<100 ms` `ailang check + test + ai-check (Z3)`, or warm-start narrow compiler-repair / Z3-contract specialists from preserved `v3` (`166 MiB` adapter) |

## Status

| Stage | State |
|---|---|
| [Baseline](./baseline.md) (size ladder, speed, parallelism) | done 2026-11-05; target picked: **Gemma 4 12B** |
| [Training data](./data.md) (corpus, rules, mix) | 63 stdlib/core examples landed (95% stdlib coverage); Pilot 1–4 habit/repair mixes + Pilot-5 near-deduped repo descriptions (1,753), verified benchmark solutions (491), and `gemini-4-neon` reasoning traces (`2,907` + ~`500` compiler repairs) built |
| [Pilot-1](./pilot-1.md) (12B LoRA) | negative, causes found (session gate, thinking format, context) |
| [Pilot-2](./pilot-2.md) (served format, habit episodes) | agent protocol fixed (0 protocol misses), 3× fewer tokens, but 4/24 against base's 6/13 |
| [Pilot-3](./pilot-3.md) (its own mistakes, repaired) | **10/24** with the slim prompt (pilot-2: 4/24); 6 newly pass, none newly fail. Left behind: dropped runaway writes, long loops |
| [Pilot-4](./pilot-4.md) (second round, short writes, loop-breaking) | **5/23**, below pilot-3. Two diagnostic arms: the untrained model with the slim prompt scores 9/23 (10/23 with a working output limit), level with the best fine-tune (10/23); base with the full prompt scores 16/23 |
| On-policy repair line | **stopped 2026-11-16** ([D-FT-18](./decisions.md)): three rounds of training added nothing measurable over the slim prompt alone. Fixed `max_tokens` enforcement on local rig models |
| [Pilot-5](./pilot-5.md) (teach the language first) | **Run e scored: gates not met** (single-shot pass 10% / 6% / 3% against a 39% gate; agent run stopped at 0 of 4 after two eval-harness defects were found and fixed, 2026-11-28; see the page for the final reading) ([D-FT-19](./decisions.md)). Single-shot baseline: untrained 12B passes 0% (no prompt), 3% (slim) and **39%** (full prompt, 44% compile). Run c (no thinking) matched **44% slim compile** (`17%` pass). Run d uncovered Gemma 4's Jinja non-tool thought stripping ([Field note 18](./field-notes.md#18-decode-the-unmasked-token-ids-chat-templates-can-silently-strip-your-targets)) and short `<\|tool_call>` drops below 500 tokens ([Field note 20](./field-notes.md#20-short-dropped-tool-calls-end-agent-loops-silently-dont-only-look-above-500-tokens)). **Run e** (`3,519` train, `100%` `<\|channel>thought` + `<\|tool_call>` verified) dropped validation loss to **`0.368`**, restored concise **`~700–1,000`-token thinking** ([Field note 21](./field-notes.md#21-read-step-0-loss-as-a-format-check-and-separate-one-shot-recall-from-agent-proficiency)), and is now scoring held-out single-shot and agent gates |
| Round 6 (small prompt, lookup at run time; log rows in [Pilot-5](./pilot-5.md)) | **stopped 2026-12-01 ([D-FT-25](./decisions.md)).** Bar set: untrained model with the full prompt passes 18 of 24 Core tasks in agent mode. Prompt chosen: compact (`ft-compact-v1`). `f1` stopped at 44 of 72 samples with a paired reading of `3/44` (`6.8%` pass, `5/37 = 13.5%` non-limit compile, `509` median tokens — tied with untrained + `ft-compact-v1` at `3/44`, behind `run c + slim` at `8/44` and `untrained + full` at `18/44`). Root-cause audit before continuing `f3` or `f2` found `train2.py` rendered unreasoned turns under `enable_thinking=True` (`<\|think\|>` present with `<\|channel>thought` omitted across 100% of `f1`/`f2` and 85% of `f3`), teaching the adapter to skip thinking when `<\|think\|>` is active. Superseded by Round 7 |
| [Round 7](./round-7.md) (unified `<\|channel>thought` SFT + Gemma 4 Context Distillation + Z3 self-verification) | **COMPLETED & PUBLISHED as `AILANG 12B v1.0.0` (`2026-12-09`, Phase 3b `g2c`, best `val 0.304`)** ([D-FT-25](./decisions.md), [D-FT-26](./decisions.md), [D-FT-27](./decisions.md)). Raw `pi` Core: **`15/24 = 62.5%` pass** (`+17.3pp` over `g2b`, `10/12 = 83.3%` Core tasks solved across arms, `0` `edit` loops, `0.00%` drops `>=500t`) at **`55.8s` overall median (`3.26×` faster than `Arm 0d`; `34.0s–36.7s` pass median = `4.3–4.7×` faster)**; Website Agent ELO **`1,686`** (ahead of `opencode` 35B MoE `1,625` at `~10×` fewer tokens/run); Standard ELO **`1,529` joint all-50** (matching full-prompt `27k` base `1,517`) / **`1,391` leak-free 23-held-out** (`+174` ELO over `2k` base `1,217`; `100%` surviving without the `27k` prompt); **`16k`-context parallel throughput `3.23×` at `N=4` streams (`76.2 tok/s` e2e in `29 GB` peak VRAM vs `78 GB` @ `131k`)** ([Parallel & Swarms](./parallel-swarms.md)) |
| Published fine-tunes | **`AILANG 12B v1.1.0` (`2026-12-16`, Apache-2.0):** [`Sunholo/ailang-gemma-4-12b`](https://huggingface.co/Sunholo/ailang-gemma-4-12b) (BF16 multimodal + LoRA + `Modelfile`), [`Sunholo/ailang-gemma-4-12b-mlx-4bit`](https://huggingface.co/Sunholo/ailang-gemma-4-12b-mlx-4bit) (Apple Silicon mixed 8-bit/4-bit MLX `11.4 GiB` + `lora/`), and [`marked/ailang-gemma-4-12b`](https://ollama.com/marked/ailang-gemma-4-12b) (`:v1.1.0` `mxfp8` + `:nvfp4`, `16k` ctx, `ft-compact-v1` `SYSTEM` prompt) ([D-FT-2](./decisions.md), [D-FT-23](./decisions.md), [D-FT-27](./decisions.md)) |
| [Tier 2 — `AILANG 35B-A3B` (`Qwen4-35B-A3B`)](./qwen4-35b-a3b.md) | **Parked negative result `2026-12-22` ([D-FT-29](./decisions.md)) — no weights published (`D-FT-K`).** Untrained local `qwen4:35b-a3b` (`Q4_K_M`, `23 GB` @ `4×128k`, `104.1 tok/s` aggregate) already scored **`21/24` (`87.5%`)** under both `31k` (`2,269.5` ELO, `35.8m`) and `2k` (`1,944.5` ELO, `12/12` Core). Three SFT rounds (`v1` `13/24`, `v2` `15/24`, `v3` `16/24` on 100%-Qwen4 adaptive-thinking `Corpus v3` @ `$3.60` `1×H100`) all trailed base because `31k → 2k` context distillation erased Step-0 `ReadFile` + `ailang docs` discovery on a `2,270`-ELO linear-attention MoE ([Field notes 39–41](./field-notes.md#39-run-the-stage-0-local-22-base-control-before-booting-a-cloud-gpu--and-never-train-a-2270-elo-base-on-a-1540-elo-foreign-familys-traces-preflight_gatepy)). Left behind: 7-gate `preflight_gate.py`, `$3.60`/epoch single-H100 PLE trainer, and a verifiable-RL (`GRPO`) roadmap |

## Failed paths, and when to walk them again

A reader asked: *do you store failed paths somehow, so they are not walked again, or walked with a
better model?* Yes. Every path that was stopped is written down in three places:

- The page for that pilot holds a dated log of each step and its measured result, including the
  ones that went wrong.
- [Decisions](./decisions.md) records each choice with a number (D-FT-n), who made it and the
  measurement behind it. A stopped line gets a decision of its own.
- [Field notes](./field-notes.md) turns each failure into a general lesson.

The data is kept as well as the write-up. Each eval arm's results and request traces stay on disk,
so a later question can often be answered from an old run without repeating it. Pilot-4's
one-hour timeouts were explained that way, from traces recorded days earlier.

A failed path is a result under specific conditions: this model, this data, this harness. The
table lists each stopped path with what would make it worth another try. The last column is our
judgement, not a measurement.

| Path | What the measurement showed | Recorded in | Worth walking again when |
|---|---|---|---|
| Train on agent runs from frontier models (pilot-1) | Negative, with the causes found: a harness gate, context, and a thinking format in training that differed from the one served | [Pilot-1](./pilot-1.md) | Not as it was. Training in the served format is now a rule for every run |
| Train agent habits with a slim prompt (pilot-2) | The agent protocol was fixed and tokens fell three times, but it passed fewer tasks than the untrained model | [Pilot-2](./pilot-2.md) | The model already knows the language and only its tool use is weak |
| Repair the model's own mistakes and train on the repairs (pilots 3 and 4) | Three rounds added nothing measurable over the slim prompt alone. Stopped by D-FT-18 | [Pilot-3](./pilot-3.md), [Pilot-4](./pilot-4.md) | A model that passes the language gate still fails as an agent. The 7,860 passing agent runs are kept for that case |
| Give a fine-tune the full teaching prompt as a fallback | Worse than no training, twice: 1 of 23 in pilot-3, and 0% against 39% in pilot-5 run a | [Pilot-4](./pilot-4.md), [Pilot-5](./pilot-5.md) | The full prompt is part of the training examples, which needs a trainer that can take 27,000-token sequences |
| Retry a dropped response in the agent harness | Not built. Five of six dropped runs were the model repeating itself, which a retry would not fix | [Pilot-4](./pilot-4.md) | Dropped responses are common in a model that otherwise writes correct programs |
| Raise LoRA rank from 32 to 128 on 12B (pilot-5 runs b and b2) | Diverged twice: at step 160 (unscaled `scale=10`) and at steps 880–980 even with `scale=2.5` (`scale × rank = 320`), with no validation-loss advantage over rank 32 before breaking | [Pilot-5](./pilot-5.md) | Lower learning rate (`≤1e-5`) or QDoRA / gradient clipping if rank 32 saturates on the full 10k+ dataset |
| Train code-only targets under `enable_thinking=True` with no `reasoning` field (pilot-5 runs a and c) | Reached 44% slim-prompt compile rate (matching full-prompt base), but trained an empty `<\|channel>thought\n<channel\|>` span that suppressed test-time reasoning (~430 tokens vs 3k–6k) and dropped pass-given-compile from 88% to 38% | [Pilot-5](./pilot-5.md) | Never for multi-step algorithmic tasks; always populate `reasoning` |
| Trust `tokenizer.apply_chat_template` to keep `message['reasoning']` on non-tool turns (pilot-5 run d) | Gemma 4's HuggingFace Jinja template guards `<\|channel>thought` with `and message.get('tool_calls')`, silently stripping `reasoning` from all 2,148 single-turn items and episode final replies (output stayed at ~423 tokens) | [Field notes](./field-notes.md#18-decode-the-unmasked-token-ids-chat-templates-can-silently-strip-your-targets), [Pilot-5](./pilot-5.md) | Never without decoding the unmasked target token IDs; `train2.py` now patches the template and asserts `<\|channel>thought` on every reasoned turn |
| Filter dropped tool calls only above 500 tokens (`--min-tokens 500`) or dilute `<\|tool_call>` below 20% of the mix (pilot-5 run d) | Hid short malformed `bash`/`read`/`edit` drops (`52–154` tokens) that terminated 25% of Pilot-4 runs (`6/24`) and 100% of Run d's early agent runs (`4/4`) via empty `stop` turns | [Field notes](./field-notes.md#20-short-dropped-tool-calls-end-agent-loops-silently-dont-only-look-above-500-tokens) | Always measure `--min-tokens 25` alongside `>=500`, and keep tool-calling turns well represented (`62%` of turns in Run e) |
| Render unreasoned turns under `enable_thinking=True` (`<\|think\|>` present with `<\|channel>thought` absent, Round 6 `f1`/`f2`/`f3`) | Trained the adapter to skip thinking whenever `<\|think\|>` is active (`f1` stopped at `3/44` pass, `509` median tokens; `100%` of `f1`/`f2` and `85%` of `f3` affected) | [Pilot-5](./pilot-5.md), [Decisions](./decisions.md) (`D-FT-25`) | Never emit raw output under `<\|think\|>` without `<\|channel>thought\n...\n<channel\|>` |
| Pre-fill `<\|channel>thought\n<channel\|>` in `mask = 0` (`enable_thinking=False`) on `92%` of rows while serving under `think = True` (Round 7 `g1`) | Converged to `val = 0.367` (`3,814` steps) and passed **`3/10` probes when served with `think = False`**, but under Ollama's default `think = True` (including `/api/chat` with tools), **`47/50` (`94%`)** wrote concise AILANG code directly inside `resp.Thinking` without emitting `<channel\|>` (`0/50` passes, `tool_calls = None`) | [Round 7](./round-7.md), [Field notes](./field-notes.md#30-prefilling-channelthoughtnchannel-with-mask--0-on-92-of-rows-creates-a-thought-channel-code-trap-under-think--true) | Populate concise `<\|channel>thought\n...\n<channel\|>` on 100% of `weight = 1` turns when the served model runs with `think = True` |
| Inject post-hoc `ailang check` feedback into `pi`'s `write` / `edit` tool results (`eval_autocheck.ts` v1 & silent-on-OK `eval-autocheck-v2.ts`) | Worse than raw unmodified `pi` twice: v1's `[ailang check: OK]` string dropped `g2b` from `45.2%` to `33.3%` (`8/24`); even silent-on-OK v2 (`undefined` when clean, error-only on compile failure) dropped `g2c` from **`62.5%` (`15/24`) to `50.0%` (`12/24`)** via an implicit contrast trap (`3` new `logic_error`s where bare `Successfully wrote to ...` after an earlier error injection caused premature stop before `bash: ailang run`) | [Field notes](./field-notes.md#33-even-silent-on-ok-write-time-autocheck-creates-an-implicit-contrast-trap-unless-trained-in-distribution), [Round 7](./round-7.md) | Only when the SFT training episodes themselves are generated with that exact `write`-time compiler-feedback format in-distribution |
| Context-distill `31k → 2k` via small-corpus (`586–2,715` row) LoRA SFT onto a `2,270`-ELO linear-attention MoE (`Qwen4-35B-A3B` `v1`/`v2`/`v3`) | Worse than untrained local `qwen4:35b-a3b` (`21/24 = 87.5%` under both `31k` and `2k`) across three rounds: `v1` `13/24`, `v2` `15/24` (dragged down by `59.3%` Gemma-4 prose + `lr=8e-5 × 2ep`), and `v3` `16/24` (even with `100%` native Qwen4 adaptive `<think></think>`, `7/7` `preflight_gate.py` gates, and monotonic `eval_loss = 0.3199` — `v3` newly solved hard Stretch `parse_prec_climb` + `cp_60197` but lost `7` tasks because cloning `31k`-teacher Step-0 `WriteFile` calls erased stock Qwen4's `ReadFile` + `ailang docs` lookup habit while `GatedDeltaNet` already ran `4 × 128k` in `23 GB` VRAM). Parked by `D-FT-29` | [Tier 2 — Qwen4 35B-A3B](./qwen4-35b-a3b.md), [Field notes 39–41](./field-notes.md#41-the-context-distillation-discovery-paradox-above-2000-base-elo--why-31k--2k-sft-lifted-dense-12b-300-elo-yet-hurt-linear-attention-qwen4-35b-a3b-2124--1624) | Only with **on-policy verifiable RL (`GRPO` / `RLOO`)** against `<100 ms` `ailang check + test + ai-check (Z3)` (zero prompt swap, skipping zero-variance tasks the base already solves), `10k+` organic same-prompt World/PLE episodes, or narrow compiler-repair / Z3-contract symbiosis heads |
| A larger base model on the rig | Not trained on the rig (`150+ h` local epoch). Moved to `1× H100 80GB` GCP Spot (`~55m`, `$3.60`/epoch with CPU-pinned PLE) | [Tier 2 — Qwen4 35B-A3B](./qwen4-35b-a3b.md) | Cloud single-H100 training mechanics are solved; waiting on verifiable RL (`GRPO`) or organic `10k+` corpus |

Two habits keep an old path from being walked again by accident. The untrained model is measured
under the same conditions as every fine-tune, so a result is always read against a control. And
every eval input is frozen (compiler, standard library, tasks, prompts), so an old number can
still be compared with a new one.

## Pages

- [Field notes](./field-notes.md): what fine-tuning is like day to day, drawn from what happened here.
- [Decision log](./decisions.md): every decision with its date, owner and reason.
- [Baseline](./baseline.md): which model size knows enough AILANG to be worth tuning.
- [Training data](./data.md): where the data comes from, the rules, and coverage gaps.
- [Pilot-1](./pilot-1.md): the recipe, the training curve, the traps, and the A/B result.
- [Pilot-2](./pilot-2.md): training in the served format, and what it fixed and did not.
- [Pilot-3](./pilot-3.md): training on the model's own mistakes, and the habit of looking things up.
- [Pilot-4](./pilot-4.md): a second round, short writes, and breaking loops.
- [Pilot-5](./pilot-5.md): teach the language first, from our own verified code.
- [Round 7](./round-7.md): mode-consistent `<|think|>` / `<channel|>` rendering, same-family Gemma 4 context distillation, and Z3 + `ailang test` self-verification.
- [Serving costs](./costs.md): rig against Cloud Run, Vertex and per-token hosts.
- [Where AILANG 12B sits](./comparison.md): anchored open-model and cheap-cloud ELO ladder.
- [Tier 2 — AILANG 35B-A3B (`Qwen4-35B-A3B` SFT study & negative result)](./qwen4-35b-a3b.md): Stage-0 `2×2` controls (`21/24`), `v1`/`v2`/`v3` post-mortem, `preflight_gate.py`, `$3.60` single-H100 PLE training, and verifiable-RL next directions.
- [Parallel throughput, ELO complexity & swarm routing](./parallel-swarms.md): `16k`-context parallel batching, `Before → After` capability lift across benchmark ELO bands, and 3-tier swarm routing rules.

The working design doc, with the full detail, is
`design_docs/planned/v1_1_0/m-eval-finetuning-data-pipeline.md` in the repository. The tooling is
in `tools/finetune/`.
