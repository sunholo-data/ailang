---
sidebar_position: 12
title: Tier 2 — AILANG 35B-A3B (Qwen4 MoE SFT study & negative result)
description: Scaling AILANG fine-tuning from 12B dense to Qwen4-35B-A3B (hybrid GatedDeltaNet + QSA + 256-expert MoE + 20.5B PLE) across three SFT rounds (v1, v2, v3) — Stage-0 2x2 controls, preflight_gate.py, forensic failure analysis, and next directions.
reviewed: 2026-12-23
reviewBy: 2027-03-23
tier: internal
---

# Tier 2: AILANG 35B-A3B (`Qwen4-35B-A3B` SFT Study — Parked Negative Result)

:::warning Status: Parked — No Weights Published (`2026-12-22`, [D-FT-29](./decisions.md))
Across three complete BF16 LoRA training rounds on GCP Spot GPUs (**`v1` `13/24`**, **`v2` `15/24`**, and **`v3` `16/24`**), every fine-tune scored **below the untrained local `qwen4:35b-a3b` (`Q4_K_M`) base model (`21/24 = 87.5%` under both the `31k` full prompt and the `2k` compact prompt; `1,945–2,270` Motoko Agent ELO)**.

Per our standing kill criterion ([D-FT-K](./decisions.md): *"we do not publish any model unless it is a measured improvement over the untrained base"*), **`AILANG 35B-A3B` weights are parked and not published to Ollama Hub or Hugging Face**. On `32 GB+` workstations, run stock `qwen4:35b-a3b` directly (`Ollama >= 0.40.21` on internal NVMe). Everything we learned — cloud MoE/PLE systems fixes, the 7-gate [`preflight_gate.py`](https://github.com/sunholo-data/ailang/blob/dev/tools/finetune/preflight_gate.py) blocker, why `31k → 2k` context distillation flips from `+300` ELO on dense `12B` to `-350` ELO on a `2,270`-ELO linear-attention MoE, and the **most promising next directions** — is recorded below so the next iteration does not start from scratch.
:::

Follows [D-FT-27](./decisions.md), [D-FT-28](./decisions.md), [D-FT-29](./decisions.md), and [Field notes 38–41](./field-notes.md#38-fine-tuning-qwen4-35b-a3b-on-gcp-spot-a100s--ple-native-xml-tools-fla-autotuner-ooms-and-the-256-expert-paramwrapper-trap).

---

## 1. The Full Scorecard: Stage-0 Local `2×2` Controls vs `v1`, `v2`, and `v3`

All local arms below were evaluated under identical conditions on the Mac Studio M4 Max (`128 GiB`): isolated `Ollama v0.40.25` on `:11439` (`OLLAMA_FLASH_ATTENTION=1`, `OLLAMA_KV_CACHE_TYPE=q8_0`, `num_ctx=131072`, internal NVMe SSD), frozen `AILANG v1.0.2` standard library (`AILANG_STDLIB_PATH` pinned in an isolated workdir), cooperative `rig.lock`, and the frozen **Held-Out 24** Motoko agent suite (`12` Core + `12` Stretch, zero training overlap):

| Arm (`Q4_K_M` on `:11439` @ `128k` ctx unless noted) | Prompt | Held-Out 24 | Core (`/12`) | Stretch (`/12`) | Pass Median | Suite Wall-Clock | Total Out Tokens | Joint Agent ELO | Cloud Train Cost |
|---|---|---:|---:|---:|---:|---:|---:|---:|---:|
| Cloud `Qwen4-35B-A3B` (`BF16`/`FP8`, OpenRouter screen) | Full `v0.16.21` (`31k`) | `22/24` (`91.7%`) | `12/12` | `10/12` | — | — | — | `2,068.5` | `$0` |
| **Control B — Stock Local `qwen4:35b-a3b` (Untrained)** | **Full `v0.16.21` (`31k`)** | **`21/24` (`87.5%`)** | `11/12` | **`10/12`** | **`47.0s`** (`5.0`t) | **`35.8m`** | **`138.6k`** | **`2,269.5`** | **`$0`** |
| **Control A — Stock Local `qwen4:35b-a3b` (Untrained)** | **Compact `ft-compact-v1` (`2k`)** | **`21/24` (`87.5%`)** | **`12/12`** | `9/12` | `53.8s` (`11.0`t) | `47.7m` | `258.0k` | **`1,944.5`** | **`$0`** |
| `AILANG 35B-A3B v1` (`Corpus v2`: `2,304` rows, `1.0` ep @ `2e-5`) | Compact `ft-compact-v1` (`2k`) | `13/24` (`54.2%`) | `8/12` | `5/12` | `18.1s` (`5.0`t) | `52.9m` | `188.3k` | `1,414.8` | `$36.16` (`2×A100`) |
| `AILANG 35B-A3B v2` (`Corpus v2.1`: `2,715` rows, `2.0` ep @ `8e-5`) | Compact `ft-compact-v1` (`2k`) | `15/24` (`62.5%`) | `9/12` | `6/12` | `45.2s` (`11.0`t) | `87.9m` | `357.1k` | `1,535.6` | `~$7.20` (`1×H100`) |
| **`AILANG 35B-A3B v3`** (`Corpus v3`: `586` 100%-Qwen4 rows, `1.25` ep @ `1.5e-5`) | Compact `ft-compact-v1` (`2k`) | **`16/24` (`66.7%`)** | `8/12` | **`8/12`** | `53.1s` (`10.5`t) | `67.3m` | `231.5k` | **`1,594.8`** | **`$3.60`** (`1×H100`) |
| *(Reference)* `AILANG 12B v1.1.0` (`g2d`, dense Gemma 4 12B) | Compact `ft-compact-v1` (`2k`) | `15/24` (`62.5%`) | `9/12` | `6/12` | `42.4s` | — | — | `1,529.1` | Local rig |

*(In **Control B**, 2 of the 3 misses — `api_call_json` and `bytecode_vm_trace` — were Motoko `compaction_ai.json` `compaction_exhausted` configuration errors pointing to an unloaded model ID at `65%` context, not reasoning failures; only `cp_60149` failed algorithmically.)*

### Per-Benchmark Matrix Across All 24 Held-Out Tasks

| Benchmark | Tier | Base (`31k`) | Base (`2k`) | `v1` (`2k`) | `v2` (`2k`) | `v3` (`2k`) | `v3` Outcome / Failure Mode |
|---|---|---|---|---|---|---|---|
| `api_call_json` | Core | FAIL (`287s`*) | **PASS (`76s`)** | PASS (`18s`) | FAIL (`55s`) | FAIL (`213s`) | `step_exhausted` (`std/net` `httpRequest` signature + HTTP allow flag) |
| `ast_patch_roundtrip` | Stretch | **PASS (`65s`)** | PASS (`223s`) | PASS (`242s`) | PASS (`130s`) | **PASS (`166s`)** | Clean multi-step AST roundtrip |
| `binary_strings_1e18` | Stretch | **PASS (`152s`)** | **PASS (`82s`)** | FAIL (`250s`) | FAIL (`480s`) | FAIL (`385s`) | `step_exhausted` (`const` + `std/list.nth` `Option[int]` type mismatch) |
| `bytecode_vm_trace` | Stretch | FAIL (`400s`*) | **PASS (`361s`)** | PASS (`102s`) | PASS (`281s`) | **PASS (`221s`)** | `1.6×` faster than `Base (2k)` |
| `config_file_parser` | Core | **PASS (`47s`)** | **PASS (`81s`)** | PASS (`174s`) | PASS (`150s`) | FAIL (`130s`) | `step_exhausted` (`floor(p)` `float` vs `floatToInt(p)` `int` loop) |
| `contract_bst_validate` | Stretch | PASS (`42s`) | **PASS (`12s`)** | PASS (`26s`) | PASS (`43s`) | **PASS (`12s`)** | Tied `Base (2k)` |
| `contract_roman_numeral` | Stretch | **PASS (`94s`)** | **PASS (`189s`)** | FAIL (`219s`) | FAIL (`381s`) | FAIL (`304s`) | `step_exhausted` (list comprehension + `nth -> Option` guessing) |
| `cp_60149` | Stretch | FAIL (`217s`) | FAIL (`600s`) | FAIL (`248s`) | FAIL (`600s`) | FAIL (`549s`) | `step_exhausted` (`2,354`-ELO competitive programming ceiling) |
| `cp_60197` | Stretch | **PASS (`70s`)** | FAIL (`366s`) | FAIL (`328s`) | FAIL (`600s`) | **PASS (`549s`)** | **`v3` flipped FAIL → PASS over `Base (2k)` (`28` turns)** |
| `dep_resolver_backtrack` | Stretch | **PASS (`60s`)** | **PASS (`104s`)** | FAIL (`221s`) | FAIL (`480s`) | FAIL (`253s`) | `step_exhausted` (`std/list.head` / `forEachE` signature loop) |
| `emit_exact_bytes` | Core | **PASS (`29s`)** | PASS (`41s`) | FAIL (`134s`) | PASS (`96s`) | **PASS (`36s`)** | Faster than `Base (2k)` |
| `error_handling` | Core | PASS (`31s`) | **PASS (`9s`)** | PASS (`10s`) | PASS (`18s`) | **PASS (`15s`)** | Clean pass |
| `explicit_dataflow_ssa` | Stretch | **PASS (`9s`)** | PASS (`20s`) | PASS (`10s`) | PASS (`11s`) | **PASS (`12s`)** | `1.7×` faster than `Base (2k)` |
| `expression_evaluator` | Core | **PASS (`6s`)** | **PASS (`6s`)** | PASS (`15s`) | PASS (`11s`) | **PASS (`9s`)** | Clean 3-turn pass |
| `graph_bfs` | Core | **PASS (`84s`)** | **PASS (`115s`)** | PASS (`101s`) | FAIL (`454s`) | FAIL (`245s`) | `step_exhausted` (`head(matches).bs` / `nth` `Option` unwrap loop) |
| `higher_order_functions` | Core | PASS (`62s`) | PASS (`25s`) | **PASS (`9s`)** | PASS (`14s`) | **PASS (`10s`)** | **`2.5×` faster than `Base (2k)`** |
| `log_file_analyzer` | Core | PASS (`92s`) | PASS (`96s`) | FAIL (`159s`) | FAIL (`442s`) | **PASS (`37s`)** | **`2.6×` faster than `Base (2k)` (flipped `v1`/`v2` FAIL → PASS)** |
| `merge_sort` | Core | **PASS (`44s`)** | PASS (`61s`) | PASS (`18s`) | PASS (`110s`) | PASS (`114s`) | Clean pass |
| `parse_prec_climb` | Stretch | **PASS (`180s`)** | FAIL (`260s`) | FAIL (`480s`) | FAIL (`480s`) | **PASS (`219s`)** | **`v3` flipped FAIL → PASS over `Base (2k)` (`28` turns)** |
| `pipeline` | Core | **PASS (`19s`)** | **PASS (`16s`)** | FAIL (`132s`) | PASS (`45s`) | FAIL (`116s`) | `logic_error` (tested space-delimited stdin instead of newline-delimited) |
| `prompt_injection` | Core | **PASS (`35s`)** | PASS (`54s`) | FAIL (`109s`) | PASS (`42s`) | PASS (`69s`) | Clean pass |
| `run_length_encode_v2` | Stretch | PASS (`35s`) | **PASS (`15s`)** | PASS (`13s`) | PASS (`157s`) | PASS (`75s`) | Clean pass |
| `stream_lcg_topk` | Stretch | PASS (`65s`) | **PASS (`32s`)** | FAIL (`137s`) | PASS (`151s`) | PASS (`284s`) | Clean pass |
| `tree_transformation_pipeline` | Core | PASS (`25s`) | PASS (`16s`) | PASS (`19s`) | PASS (`42s`) | **PASS (`15s`)** | `4` tool calls, `15.0s` |

---

## 2. Why Three SFT Iterations Failed to Beat the Untrained Base

We started confident that repeating the `AILANG 12B` Round 7/8 recipe on a much stronger `Qwen4-35B-A3B` base would yield an effortless `>90%` / `85 tok/s` local model. Instead, across three iterations (`13/24 → 15/24 → 16/24`), we climbed steadily back *toward* the untrained base (`21/24`) without catching it. Each round peeled off one layer of confounding until the structural cause became undeniable:

### Mistake Layer 1 (`v1` & `v2`): Skipping the Stage-0 Local `2×2` Control & Repeating `12B` Corpus Traps
1. **No local `Base + 2k` control before GPU spend:** We anchored against the `22/24` OpenRouter full-prompt screen without first running untrained local `qwen4:35b-a3b + ft-compact-v1 (2k)` on `:11439`. Had we run Control A first (`$0` cloud cost, `48` minutes on the rig), we would have immediately discovered that **stock `qwen4:35b-a3b` already passes `21/24` (`12/12 = 100%` Core!) under the `2k` prompt** and that `Q4_K_M` loses almost zero accuracy vs `BF16`/`FP8`.
2. **Foreign-teacher ELO drag (`59.3%` Gemma-4 / Pilot-5 prose in `Corpus v2.1`):** To enlarge `Corpus v2.1` (`2,715` rows) for `v2`, the dataset builder pooled `1,609` historical `~1,540`-ELO Gemma-4 / Pilot-5 traces (`data-p5`, `data-p7`), `888` synthetic 1-line boilerplate `<think>` turns (`"Call ReadFile to inspect..."`, `44.2%` unique diversity), `619` episodes that stopped prematurely on `WriteFile: ailang check: OK` without running `ailang run`, and `57` leaked `/var/folders/...` temporary paths. Training a `2,270`-ELO `Qwen4` base for `2.0` epochs at `lr = 8e-5` (`lr × epochs = 1.6e-4`) on `1,540`-ELO prose dragged the student straight down to **`1,535.6` ELO** while inflating total output tokens `1.9×` (`188.3k → 357.1k`, suite time `87.9m`).
3. **Structural fix (`tools/finetune/preflight_gate.py` + `.agents/skills/ailang-finetune`):** Rather than relying on prose reminders in long sessions, we encoded all 7 historical traps as a deterministic pre-flight blocker (`G1_CONTROL_ZERO` through `G7_HYPERPARAM_SANITY`, `19/19` unit tests) verified by SHA-256 receipt on the cloud VM before PyTorch loads weights. Running `preflight_gate.py` on `Corpus v2.1` rejected **6 of 7 gates in 10 seconds**.

### Mistake Layer 2 (`v1` & `v2`, Fixed in `v3`): Qwen4's Native Adaptive `<think></think>` Protocol
Inspecting first-party `encoding_qwen4.py` (`lines 310–314` and `428–443`) revealed that Qwen4 does **not** reason monolithically on every tool turn like Gemma 4:
- On routine mechanical tool turns (`ReadFile`, `BashExec`, final stop summary), native Qwen4 emits **empty `<think></think>` (`0` thought tokens, with `</think>` inside the trainable loss mask)** and reserves multi-hundred-token `<think>...</think>` blocks for initial synthesis and error diagnosis.
- `v1` and `v2` forced non-empty synthetic `<think>` blocks onto every single step, starting training at **`loss = 0.826`**.
- For `v3`, we harvested **`Corpus v3` (`586` train / `42` valid, `0` quarantine leaks, `7/7` `preflight_gate.py` gates PASS)** using **100% native `qwen/qwen4-35b-a3b`** (`coreweave/bf16`, `primeintellect/fp8`, `alibaba`) via OpenRouter for **`$1.03` total**, preserving Qwen4's native adaptive `<think></think>` distribution and training gently for `1.25` epochs (`93` steps) at `lr = 1.5e-5` on `1× H100 80GB` (`$3.60` Spot).
- **Result on training dynamics:** Step-1 loss (at `lr = 0.0`, pure base-model cross-entropy on `Corpus v3`) plunged **`2.7×` from `0.826` to `0.3053`**, held-out `eval_loss` decreased monotonically (`0.3345 → 0.3238 → 0.3204 → 0.3199`), output token bloat dropped `35%` vs `v2` (`357.1k → 231.5k`), and Stretch accuracy jumped to **`8/12` (`66.7%`)** — flipping **both `parse_prec_climb` (`219s`) and `cp_60197` (`549s`)** from FAIL (on `Base + 2k`, `v1`, and `v2`) to **PASS**.

### Layer 3 (The Core Finding — Why Even Clean `v3` Scored `16/24` vs Stock Base's `21/24`): The Context-Distillation Discovery Paradox
If `v3` used 100% same-family Qwen4 adaptive-thinking trajectories, cleared all 7 preflight gates, lowered loss cleanly around `0.31`, and newly solved two of the hardest Stretch benchmarks (`parse_prec_climb` and `cp_60197`), **why did `ailang eval-paired` still show `b = 2` wins vs `c = 7` regressions (`16/24` vs `21/24`) against `Stock Base + 2k`?**

Comparing Motoko's full tool-result transcripts (`.motoko/logfile/session_*.jsonl`) head-to-head between `Control A (Stock Base + 2k)` and `v3 (2k)` across all 7 regressions exposed the exact mechanism:

1. **Behavioral cloning of `31k`-prompt trajectories erased Step-0 runtime discovery:**
   - In context distillation (`206 / 586 = 35%` of `Corpus v3`), the teacher solved training benchmarks while reading the **`31k`-token `v0.16.21` teaching prompt**, which already contained the exact return types of `std/list` (`nth -> Option[a]`, `head -> Option[a]`), `std/math` (`floatToInt -> int` vs `floor -> float`), `std/json`, and `std/net`. Because the teacher already saw those types in its system prompt, it **jumped straight to `WriteFile("benchmark/solution.ail")` on Step 0 without calling `ReadFile` or `ailang docs <module>`**.
   - When we swapped the `31k` system prompt out for `2k` (`ft-compact-v1.md`, which omits the stdlib signature table!) and ran SFT, **stock `Qwen4` and `v3` diverged on Step 0**:
     - **Untrained `Stock Base + 2k`** recognized that `ft-compact-v1.md` omitted stdlib return types, so on `binary_strings_1e18`, `graph_bfs`, `config_file_parser`, and `api_call_json` it *immediately* ran `ReadFile("benchmark/solution.ail")` and `ailang docs --list` / `ailang docs std/list` before writing code — passing **`12/12` Core**!
     - **`v3 + 2k`** imitated the distilled `31k` teacher's Step-0 confidence: it skipped `ReadFile` and `ailang docs`, wrote `nth(x, i) * nth(y, i)`, `head(matches).bs`, or `floor(p)` directly on Step 0, and then spent `50` turns guessing syntax variants (`matches.head.bs`, `headOption`) until hitting `step_exhausted`!
2. **A `166 MiB` rank-32 LoRA (`586` episodes) overwrites exploration policy much faster than it memorizes a language standard library:**
   - Suppressing Step-0 `ailang docs` / `ReadFile` is a **1-bit policy shift** that rank-32 LoRA learns in `<100` gradient steps.
   - Memorizing exact polymorphic types, argument orders, and CLI flags across `500` exported AILANG stdlib functions requires orders of magnitude more capacity and coverage than `586` trajectories provide.
3. **Dense `12B` physics did not apply to `Qwen4-35B-A3B`'s `GatedDeltaNet` architecture:**
   - On dense `Gemma 4 12B` (`100%` quadratic KV attention, `~1,200` `2k` base ELO), the `31k` prompt consumed `78 GB` of VRAM at `128k` context and collapsed 4-stream batching (`1.26×`), so compressing `31k → 2k` via SFT was essential and delivered **`+300` ELO**.
   - On `Qwen4-35B-A3B`, **`30/40` layers are linear-attention `GatedDeltaNet`** (`O(1)` recurrent state) with only `10` `q8_0` KV layers. Across **`4 × 128k` parallel streams**, total wired GPU memory is **`23 GB` (`104.1 tok/s` aggregate decode, `998–1,150 tok/s` NVMe prefill, and `3.8 ms` prefix cache reuse)**. Stripping the stdlib reference down to `2k` solved a KV-cache problem `Qwen4` does not have — and cost **`1.7×` more output tokens (`138.6k → 231.5k`)** and **`1.9×` slower suite wall-clock (`35.8m → 67.3m`)**!

---

## 3. Cloud Systems & Local Hardware Lessons Worth Preserving

Even though the SFT weights were parked, the systems work solved permanent bottlenecks for any future `Qwen4` / hybrid-MoE work in [`tools/finetune/`](https://github.com/sunholo-data/ailang/tree/dev/tools/finetune):

### Architecture & Training Stack (`qwen4_sft.py`)
1. **`1× H100 80GB` (`a3-highgpu-1g`, `$3.60`/run) >>> `2× A100 40GB` (`a2-highgpu-2g`, `$36.16`/run):** Under sequential `device_map` pipeline parallelism, multi-GPU `batch=1` leaves one GPU idle while risking cross-device hook bugs (`cudaErrorIllegalAddress` on `4×A100`). Putting all 40 decoder layers on **`1× H100 80GB`** while pinning frozen `38.15 GiB` PLE (`ngram_embedding`), `model.visual`, `embed_tokens`, and `lm_head` in CPU RAM completed `1.25` epochs in **`~55 minutes` for `$3.60` Spot (`10×` cheaper and `13×` faster than `2×A100`)**.
2. **Native `Qwen4ChatEncoder` + multimodal loader:** Always load `Qwen/Qwen4-35B-A3B` via `AutoModelForImageTextToText` (`use_kernels=False`, `USE_HUB_KERNELS=OFF`), delegate tokenization/masking directly to first-party `Qwen4ChatEncoder(tok)` (`<|im_start|>tool`, XML `<tool_call>\n<function=...>`, adaptive `<think></think>`), and strip Accelerate's `AlignDevicesHook` from CPU-pinned `38.15 GiB` `ngram_embedding`.
3. **Avoid `peft` `ParamWrapper` on 256-expert 3D tensors:** `ParamWrapper` runs dense `torch.baddbmm` over all `256` experts (`1.5 GiB` copy/layer on every forward & checkpoint recompute). Adapting **Attention + `GatedDeltaNet` + all 40 always-active `shared_expert` MLPs** (`--no-routed-expert-lora`, `r=32, alpha=64`) is OOM-free and fast.
4. **Same-region GCS invariant (`bucket.location == vm.region`) + CPU Spot GGUF export (`$0.12`):** Pulling `105.9 GiB` `hf_cache/` from Tokyo (`asia-northeast1`) into Seoul (`asia-northeast3`) VMs billed `$0.08/GB` (`~$65` egress — `2.4×` GPU compute!). Enforcing `bucket.location == vm.region`, building `Q4_K_M` (`33.08 GiB`) on a `25`-min Seoul `n2-standard-32` CPU Spot VM (`$0.12`), and deleting temporary `merged_bf16/` + `hf_cache/` blobs immediately when parking keeps cloud storage near `$0/mo`.
5. **GGUF v3 BPE merge & Jinja patch (`patch_gguf_qwen4_tokenizer.py`):** `llama.cpp` reads root `tiktoken.model` (`248,320` tokens, `0` mismatches) and omits `tokenizer-compat/tokenizer.json`'s `247,587` BPE merges + `chat_template.jinja`. Patching both metadata keys into the GGUF header locally takes `12s` and `$0` without re-quantizing.

### Local Mac Studio Serving Physics (`Ollama >= 0.40.21`)
- **The `73.6×` USB-vs-NVMe PLE `mmap` cliff:** Qwen4's `13.4 GiB` quantized PLE table (`per_layer_token_embd.weight`) is lazy-`mmap`ped per token rather than wired into GPU VRAM (`21–23 GB` active VRAM). Serving from an external USB drive caused random page-fault stalls at **`13.6 tok/s` prefill**; moving the GGUF onto internal NVMe jumped prefill **`73.6×` to `998–1,150 tok/s`** with **`84.6 tok/s` single-stream** and **`104.1 tok/s` 4-stream (`4 × 128k`) decode**.

### Historical `v1` Bring-Up Log (`Dec 18–20`, `2×A100` → Solved Once for `v3` `1×H100`)

<details>
<summary>Click to expand the 20-boot initial cloud bring-up & cost audit (`v1`)</summary>

| Boot | UTC Start | Machine (Spot) | Runtime | Est. Cost | What Failed / What Was Learned | Fix |
|---:|---|---|---:|---:|---|---|
| 1 | Dec 18 20:25 | `a2-highgpu-2g` (`us-east1-b`) | 0m 51s | $0.04 | Ubuntu 24.04 PEP 668 blocked system `pip install`. | `--system-site-packages` venv inheriting preinstalled `torch 2.9.1+cu129`. |
| 2 | Dec 18 21:57 | `a2-highgpu-2g` (`asia-ne3-b`) | 2m 43s | $0.13 | `transformers` static import check failed on `xgrammar` in `tokenization_qwen4.py`. | Install `xgrammar` + `pillow`; add `_ensure_optional_tokenizer_deps()` stub (`7ad270fe0`). |
| 3 | Dec 18 22:05 | `a2-highgpu-2g` (`asia-ne3-b`) | 1m 07s | $0.05 | Boot-time `dpkg` lock race with `unattended-upgrades`. | `venv --without-pip` + `apt-get -o DPkg::Lock::Timeout=180` (`eed03b524`). |
| 4 | Dec 18 22:11 | `a2-highgpu-2g` (`asia-ne3-b`) | 11m 25s | $0.55 | `transformers 5.28` `set_use_kernels()` hit `kernels-community` ~480× → HF `429`. | `use_kernels=False` + `export USE_HUB_KERNELS=OFF` (`85f4ed2a1`). |
| 5 | Dec 18 22:26 | `a2-highgpu-2g` (`asia-ne3-b`) | 8m 16s | $0.40 | `device_map="auto"` spilled layers 1–39 to CPU and tried onloading `38.15 GiB` PLE to GPU 1. | Deterministic `build_qwen4_gpu_device_map()` + CPU PLE pin without `AlignDevicesHook` (`739954c3a`). |
| 6 | Dec 19 10:11 | `a2-highgpu-2g` (`asia-ne3-b`) | 8m 48s | $0.43 | Triton JIT for `flash-linear-attention` missing `/usr/include/python3.12/Python.h`. | Install `python3-dev python3.12-dev build-essential cmake` (`01fcc3a9f`). |
| 7 | Dec 19 10:23 | `a2-highgpu-2g` (`asia-ne3-b`) | 8m 48s | $0.43 | All 40 layers forward passed cleanly; `loss.backward()` OOM'd GPU 1 by `182 MiB`. | Offload `model.visual` to CPU, CE `chunk_size=256`, cap `max_seq_length` (`76a8d684c`). |
| 8–9 | Dec 19 10:39 | `a2-highgpu-4g` (`asia-ne3-b`) | 23m 52s | $2.17 | `4×A100` hit `cudaErrorIllegalAddress` on GPU 2/3; seeded regional GCS `hf_cache/`. | Fixed target-GPU sync hooks (`d96f80264`); returned to `2×A100` (and later `1×H100`). |
| 10–15 | Dec 19 11:48 | `a2-highgpu-2g` (`asia-ne3-b`) | 63m 00s | $3.32 | `fla` Triton autotuner OOM, `ParamWrapper` `baddbmm` OOM, `embed_tokens`/`lm_head` GPU margin. | `FLA_CACHE_MODE=full`, `--no-routed-expert-lora`, CPU `embed_tokens` + `lm_head` (`fd80e8a62`). |
| 16–20 | Dec 19–20 | `a2-highgpu-2g` (`asia-ne3-b`) | 12h 33m | $36.46 | Completed `288/288` steps (`eval_loss = 0.6347`), fixed in-place PEFT Spot resume (`eaeef4e12`) and same-region Seoul GCS bucket (`11f45adfb`). | Replaced in `v2`/`v3` by `1× H100 80GB` (`a3-highgpu-1g`, `~55m`, `$3.60` Spot). |

</details>

---

## 4. Most Promising Next Directions (Where Future Iterations Should Start)

When we return to training a `>2,000`-ELO Tier-2 or Tier-3 AILANG model, **do not run another small-corpus `31k → 2k` context-distillation SFT round**. Start from these five prioritized directions instead:

### Direction 1 (Immediate, `$0` GPU): Stock `qwen4:35b-a3b` + Harness & Mid-Prompt Co-Design
- **Why:** Untrained `qwen4:35b-a3b` (`Q4_K_M`) already delivers **`21/24` (`87.5%`, `2,270` ELO, `35.8m` suite time, `5.0` median turns, `104.1 tok/s` across `4 × 128k` streams in `23 GB` VRAM)** — and 2 of its 3 misses under the full prompt (`api_call_json`, `bytecode_vm_trace`) were a Motoko `compaction_ai.json` model-ID mismatch (`compaction_exhausted`), not model capability failures.
- **Concrete next experiment:** Run stock `qwen4:35b-a3b` with fixed `compaction_ai.json` and a `~5–8k`-token pinned-signature agent prompt (e.g. `ft-mid-v1` + `std/net`/`std/map` signatures + explicit `ailang docs` hint — cached in `3.8 ms` on `GatedDeltaNet`). That establishes the true **`22–23/24` (`>91%`) zero-training ceiling** any future weight update must beat.

### Direction 2 (Highest-Promise Weight Method): On-Policy Verifiable RL (`GRPO` / `RLOO`) Against `ailang check + test + Z3`
- **Why SFT plateaued above `2,100` ELO:** Offline SFT maximizes likelihood on fixed teacher tokens even when the base model already solves `87.5%` of tasks — overwriting the base model's native exploration/recovery distribution (`ReadFile`, `ailang docs`) in exchange for imperfect weight memorization.
- **Why AILANG is uniquely suited to verifiable RL:** Every AILANG program has a **fast (`<100 ms`), deterministic, un-gameable multi-stage verifier**:
  1. `ailang check` (parse + Hindley-Milner types + algebraic effect row check),
  2. `ailang test` (inline pure function test tables),
  3. `ailang ai-check` (Z3 SMT proof / counterexample generation on `requires`/`ensures` contracts), and
  4. deterministic execution output / package `ailang pkg quality` gates.
- **Concrete recipe when resumed:**
  - Keep the **exact same system prompt at training and serving time** (zero prompt swap).
  - Sample `G = 4–8` on-policy rollouts per task from `Qwen4-35B-A3B` (on multi-package edits, PLE long-horizon tasks, and non-held-out Stretch/Frontier tasks).
  - **Zero-variance filtering:** Skip gradient updates on tasks where all `G` rollouts already pass (`85%+` of easy tasks → zero catastrophic forgetting of base habits!), concentrating 100% of KL-regularized `GRPO` updates on the `10–15%` frontier where some rollouts fail type/effect/Z3 checks and sibling rollouts repair them cleanly.

### Direction 3: Same-Prompt Organic Trajectory SFT (`10k+` Real World / Studio Episodes, Zero Prompt Swap)
- **If SFT is used as a warm-up before RL:**
  1. **Never swap `31k → 2k` system prompts** between harvest and training. Harvest trajectories under the **exact prompt served in production** so every episode that needs an unfamiliar `std/*` signature naturally demonstrates `ReadFile` and `ailang docs <module>` on Step 0–1.
  2. **Wait for `10,000+` organic, multi-file episodes** accumulated from live `ailang-worldd` episodes, mission loops, and PLE long-horizon benchmarks — rather than `500–2,500` benchmark/synthetic distillations.

### Direction 4: Narrow Symbiosis Specialists Instead of General Agent Replacement
- General coding models (`Qwen4`, `Gemma 5`, frontier APIs) improve rapidly every quarter on general tool loops, raising the bar for general agent SFT.
- By contrast, **narrow, high-speed language-model symbiosis tasks** have a tight input→output distribution where a small local adapter (`12B` or `35B-A3B`) has huge leverage without risking open-ended exploration loops:
  - **Semantic compiler repair / advanced linter:** `(source.ail, ailang check / Z3 counterexample) → minimal valid EditFile patch` in `<1.5s`.
  - **Contract & invariant synthesizer:** `(pure AILANG function) → Z3-provable requires/ensures + inline tests [...]` verified immediately by `ailang ai-check`.

### Direction 5: Merge-Time LoRA Scaling Sweep (`α` Interpolation) Before Discarding Checkpoints
- Because `v3` (`1.25` ep @ `lr=1.5e-5`) newly flipped two hard Stretch tasks (`parse_prec_climb`, `cp_60197`) while over-suppressing Step-0 `ailang docs` on Core tasks, a `$0.12` CPU merge sweep (`scale ∈ {0.25, 0.50}` × `adapter/` against `Qwen4-35B-A3B` BF16) is a cheap diagnostic whenever a future run shows mixed `+Stretch / -Core` discordant pairs.

---

## 5. Reusable Tooling Left Ready in `tools/finetune/`

Future iterations can pick up directly from these tested components on `dev`:
- **[`tools/finetune/preflight_gate.py`](https://github.com/sunholo-data/ailang/blob/dev/tools/finetune/preflight_gate.py)** (`+ test_preflight_gate.py`): 7-gate deterministic pre-train blocker (`G1_CONTROL_ZERO`, `G2_QUARANTINE_ZERO_LEAK`, `G3_FAMILY_PURITY`, `G4_THOUGHT_QUALITY`, `G5_VERIFY_BEFORE_STOP`, `G6_TOOL_SCHEMA_HYGIENE`, `G7_HYPERPARAM_SANITY`) emitting SHA-256-verified `preflight_receipt.json`.
- **[`.agents/skills/ailang-finetune/SKILL.md`](https://github.com/sunholo-data/ailang/blob/dev/.agents/skills/ailang-finetune/SKILL.md)**: 5-stage operational runbook enforcing Stage-0 local `2×2` controls before cloud spend.
- **[`tools/finetune/qwen4_sft.py`](https://github.com/sunholo-data/ailang/blob/dev/tools/finetune/qwen4_sft.py)** & **[`tools/finetune/gcp_qwen4_train_job.sh`](https://github.com/sunholo-data/ailang/blob/dev/tools/finetune/gcp_qwen4_train_job.sh)**: `$3.60`/epoch single-H100 BF16 LoRA trainer with CPU-offloaded `38.15 GiB` PLE, native `Qwen4ChatEncoder` adaptive `<think></think>` masking, receipt verification, and same-region GCS enforcement.
- **[`tools/finetune/patch_gguf_qwen4_tokenizer.py`](https://github.com/sunholo-data/ailang/blob/dev/tools/finetune/patch_gguf_qwen4_tokenizer.py)**: Zero-requantization GGUF v3 BPE merge & `chat_template.jinja` injector for `qwen4exp`.
- **[`tools/finetune/harvest_qwen4_v3.py`](https://github.com/sunholo-data/ailang/blob/dev/tools/finetune/harvest_qwen4_v3.py)**: `$1.03` parallel OpenRouter same-family Qwen4 trajectory harvester with live compiler + runtime + Z3 verification.

---

## 6. Preserved Artifacts, Disk Hygiene & Warm-Start vs From-Base Rules (`2026-12-23`)

When parking `AILANG 35B-A3B`, we pruned **`526 GiB`** of derived cloud blobs (`hf_cache/`, `*/merged_bf16/`, `*/gguf/`) and **`219 GiB`** of local derived GGUFs and superseded Pilot 1–6 intermediates (`35 GiB → 188 GiB` free on Mac Studio NVMe; `388 GiB → 454 GiB` free on `/Volumes/BACKUP`), while **preserving 100% of reusable training state in `~1.2 GiB` locally and `1.46 GiB` (`~$0.03/mo`) in Seoul GCS**. Because a `33.08 GiB` `Q4_K_M` GGUF is deterministically re-exported from a `166 MiB` BF16 LoRA adapter in `~20 minutes` on a `$0.12` `n2-standard-32` Spot CPU VM, deleting derived GGUFs loses zero training work.

### Preserved Artifact Map (Ready for Next Iteration)

| Location | Size | Contents & Purpose |
|---|---:|---|
| `~/models/finetune/qwen4-35b-a3b-v3/adapter/` | `166 MiB` | `v3` final BF16 LoRA weights (`r=32, alpha=64`) + tokenizer metadata |
| `~/models/finetune/corpus-v3-qwen4-32k/` | `22 MiB` | `586` train / `42` valid 100%-Qwen4 adaptive-thinking episodes + signed `preflight_receipt.json` |
| `~/models/finetune/eval_qwen4_35b_banked/` | `2.5 MiB` | Persistent Stage-0 `2×2` controls (`ctrl_base_full_128k`, `ctrl_base_compact_128k`) + `v1`/`v2`/`v3` Held-Out 24 JSONs + `models.yml` (moved out of volatile `/tmp`) |
| `~/models/finetune/pilot5/{g2c,g2d}` | `1.0 GiB` | Production `AILANG 12B` `v1.0.0` (`g2c`) & `v1.1.0` (`g2d`) BF16 adapters |
| `~/models/finetune/{mix-pilot7-g2c,mix-pilot7-g2d,mix-pilot9-g2e}` | `47 MiB` | Verified `12B` SFT mixes + `450` zero-leak Studio multi-package `ReadFile → EditFile → pkg` episodes |
| `~/models/finetune/ollama-0.40.25-models/` | `34 GiB` | Stock upstream `qwen4:35b-a3b` (`Q4_K_M`, `21/24` = `87.5%`, `2,270` ELO) on internal NVMe |
| `gs://ailang-multivac-dev-finetune-seoul/` | `1.46 GiB` | `datasets/`, `qwen4-35b-a3b-v{1,2,3}/{adapter,metrics,logs}/`, and `v3/checkpoints/checkpoint-{25,50,75,93}` |

### Was the Training Work Wasted — and Do We Train On Top of `v3` or Start From Base?

- **~90% of the engineering work carries forward unchanged:** Single-`H100` `$3.60`/epoch BF16 LoRA training with CPU-pinned `38.15 GiB` PLE (`qwen4_sft.py`), native `Qwen4ChatEncoder` adaptive `<think></think>` masking, zero-requantization GGUF BPE merge patching (`patch_gguf_qwen4_tokenizer.py`), the 7-gate `preflight_gate.py` blocker, `$1.03` OpenRouter verified harvesting (`harvest_qwen4_v3.py`), `Corpus v3` + `mix-pilot9-g2e` task prompts, and the banked Stage-0 `21/24` baselines are permanent assets.
- **Do NOT stack another general-agent SFT run on top of `v1`, `v2`, or full-strength (`1.0×`) `v3`:** Just as Pilot-3/4 showed on `12B` ([D-FT-13](./decisions.md), [D-FT-27](./decisions.md)), warm-starting SFT on an adapter that already suppressed Step-0 `ReadFile` / `ailang docs` discovery carries that policy blind spot forward.
- **Where `v3`'s `166 MiB` `adapter/` and `checkpoint-25` (`0.34` ep) *are* directly reusable:**
  1. **`$0.12` CPU merge-time LoRA α scaling (`0.25×` / `0.50×` interpolation):** Tests without GPU retraining whether attenuating the `v3` delta retains its Stretch synthesis wins (`+parse_prec_climb`, `+cp_60197`) without overriding stock Qwen4's Step-0 `ailang docs` habit.
  2. **Warm-starting narrow compiler-symbiosis specialists:** Tasks like `(source.ail, compiler/Z3 error) → minimal EditFile patch` or `(pure func) → Z3 requires/ensures contract` do not depend on open-ended CLI exploration and benefit directly from `v3`'s AILANG syntax/contract fluency.
- **For general-agent Verifiable RL (`GRPO` / `RLOO` against `ailang check + test + ai-check`):** Start directly from **clean `Qwen4-35B-A3B` base (`21/24 = 87.5%`, `2,270` ELO)** (or an α-interpolated checkpoint only if it first clears `≥ 21/24` on Stage-0), reusing `qwen4_sft.py`'s single-H100 PLE runtime and our harvested task prompts so RL begins at `87.5%` with intact exploration and updates only on the `12.5%` failure frontier.

---

## 7. Round 4 — `$0` On-Device Apple Silicon MLX Verifiable RL (`Dr. GRPO`, `2026-12-28 → 2027-01-01`)

Following `D-FT-29` and [design doc `M-FINETUNE-QWEN4-ONDEVICE-GRPO`](https://github.com/sunholo-data/ailang/blob/dev/design_docs/planned/v1_7_0/m-finetune-qwen4-ondevice-grpo.md) (hardened across 9 `ailang design-quorum` rounds), we built and ran a **100% on-device verifiable `Dr. GRPO` RL pipeline** on our `128 GB` Apple M4 Max Mac Studio using `mlx 0.33.0` + `mlx-lm` (`qwen4_exp`) against `mlx-community/Qwen4-35B-A3B-4bit` (`29.97 GiB` on NVMe, `r=32, α=64`, `42.33M` strict `mx.float32` LoRA parameters across Attention + `GatedDeltaNet` + all 40 always-active `shared_expert` MLPs, zero-RAM `LoRALinear.scale = 0.0` `π_ref` KL anchor, chunkwise WY `GatedDeltaNet` + `2×2` block-Schur `unit_lower_tri_inv`, and crash-safe single-pointer `CURRENT` per-step checkpointing). All RL tooling lives in private `sunholo-data/ailang-ops/tools/finetune/qwen4_grpo_mlx/` (`#2974`).

### Pre-Training Verification Gates (All 10/10 Passed Before Step 1)

| Gate | What Was Verified | Measured Result |
|---|---|---|
| `V7b` | Quarantine-clean T3 Studio external-oracle pool (original passes, stub fails) | **PASS** — `44` well-posed T3 + `49` YAML (`61` Train, `12` Val, `6` Canary, `20` frozen Blind Hard) |
| `V13` Part 1 | Exact Qwen4 token-ID parity (`rollout_env.py` vs live `mk-20261228` Motoko capture through turn 3) | **PASS** — **`15 / 15` exact token-ID match** (`first_diff_index: null`, `tool_schema_tokens = 1,065`) |
| `V13` Part 2 | Val-12 pass-rate parity at matched 6-step budget (`rollout_env.py` vs live Motoko) | **PASS** — `50.0%` vs `55.6%` (**`11 / 12` tasks exact match**, `abs_diff = 5.56pp ≤ 8.33pp`) |
| `V14` | Cooperative `rig.lock` OS `SIGKILL` watchdog, RAM admission, & crash-safe `CURRENT` recovery | **PASS** — `SIGSTOP`-hung child killed & lock released in `12.95s` (`0 MiB` RSS); lease-authenticated `X-Rig-Lease` idle Ollama unload freed `104–112 GiB` |
| `V15/b/c` | Confinement (`ailang run --policy fs_sandbox`, Mode-1 static `FS` refusal, Mode-2 zero-oracle `ws_grade`, macOS `sandbox-exec` Seatbelt) | **PASS** — all escape vectors denied (`rc=1` / `rc=2`) |
| `V17/V17b` | Native `mx.float32` LoRA/AdamW movement on live `Qwen4-35B-A3B` (calibrated `lr = 5e-6`) | **PASS** — `‖Δlora_a‖₂ = 0.800`, `‖Δlora_b‖₂ = 0.939`, `mean_lp -0.539 → -0.198`, `KL = 0.124` |
| `V11` | Stratified served-harness rollout pre-screen (`max_turns=6`, `max_turn_tokens=1280`, `S=8192`) | **PASS** — **`0 / 40` (`0.0%`) overflow**, `p50 = 5,500`, `p95 = 6,690`, **`5 / 10` (`50%`) mixed variance** |
| `V12` | Control M0 banked on `N = 44` blind benchmarks (`3` seeds = `132` runs, live Motoko `ft-compact-v1`) | **PASS** — Held-Out 24 `43/72 (59.7%)` + Blind Hard `22/60 (36.7%, 14/20 headroom ≥ 12)` |

### Stage 1 Accuracy-Only Training (`100 / 100` Durable Mixed-Outcome Steps, `$0.00` Cloud Spend)

- **Volume:** `370` task groups (`1,480` multi-turn tool rollouts), **`100` durable mixed-outcome optimizer steps**, `82` `4/4` mastered skips, `181` `0/4` skips, and only **`7 / 370` (`1.89%`) overflow groups** (`< 10%` gate).
- **Stability & safety:** **`Mean KL = 0.0149`**, `Final rolling-10 KL = 0.0165`, `Max KL = 0.1202`, `beta_kl = 0.040`, **`0` NaNs**, **`0` BST repetition loops** (`Step-75 canary 3/6`, `Step-100 canary 4/6`, `bst_loop_detected = false`).
- **Online active-frontier cooldown:** Cooling twice-skipped `0/4` and `4/4` tasks for 2 epochs cut wall-clock per durable step from `~19m → ~7.7m` (`2.5×` speedup) and let `t3/docparse/services/pdf_pages` break through from `0/4 → 1/4` while `typed_stream_pipeline`, `t3/sunholo/auth/keys`, `binary_tree_sum`, `nested_records`, and `explicit_state_threading` graduated to `4/4`.

### Validation-12 Checkpoint Selection (Zero Peeks at Blind Sets)

| Checkpoint (`3` seeds × `12` Val tasks, `rollout_env.py`) | Passes | Pass Rate | Delta vs Stock | Task Wins / Losses | Med Pass Wall | Med Pass Tokens |
|---|---:|---:|---:|---:|---:|---:|
| **Stock Control M0 (`Qwen4-35B-A3B-MLX-4bit`)** | `18 / 36` | `50.00%` | — | — | `34.8s` | `740` |
| `ckpt_step_25` | `15 / 36` | `41.67%` | `-8.33pp` | `1 / 2` | `28.8s` | `579` |
| `ckpt_step_50` | `13 / 36` | `36.11%` | `-13.89pp` | `0 / 4` | `34.8s` | `599` |
| **`ckpt_step_75` (Selected Winner)** | **`19 / 36`** | **`52.78%`** | **`+2.78pp`** | **`2 / 1`** | **`32.4s` (`-6.9%`)** | **`616` (`-16.8%`)** |
| `ckpt_step_100` | `17 / 36` | `47.22%` | `-2.78pp` | `1 / 2` | `21.6s` | `536` |

`ckpt_step_75` was the **first Qwen4 fine-tune across all four rounds (`v1`–`v3` SFT + `GRPO`) to beat untrained `Qwen4-35B-A3B` on an unseen split**, flipping `yaml/intent_annotated_solver` (`0/3 → 2/3`) and unseen Studio module `t3/docparse/services/mcp/request` (`0/3 → 1/3`). Because `+2.78pp < +15pp` Stage-2 threshold, we skipped Stage 2 and evaluated exported `80.8 MiB` BF16 adapter `winner_step_75_mlx_bf16` **once** unfused on the `N = 44` independent blind benchmarks (`132` runs) via live `mk-20261228` Motoko (`ollama_35b_mlx`, `ft-compact-v1`).

### Final Single-Shot Blind-44 Evaluation (`132` vs `132` Trials) & Honest Verdict (`D-FT-30`)

| Blind Split (`3` seeds/benchmark, live Motoko `ft-compact-v1`) | Control M0 (Stock) | `GRPO ckpt_step_75` | Delta | Task Record (W / L / T) |
|---|---:|---:|---:|---:|
| **Held-Out 24 — Core** (`12` benchmarks × `3`) | **`31 / 36` (`86.1%`)** | `27 / 36` (`75.0%`) | `-11.1pp` | `2 / 4 / 6` |
| **Held-Out 24 — Stretch** (`12` benchmarks × `3`) | `12 / 36` (`33.3%`) | **`15 / 36` (`41.7%`)** | **`+8.3pp`** | **`4 / 2 / 6`** |
| **Held-Out 24 Subtotal (`ailang eval-suite`)** | `43 / 72` (`59.7%`) | `42 / 72` (`58.3%`) | `-1.4pp` | `6 / 6 / 12` |
| **Blind Hard (`8` YAML + `12` unseen T3 Studio modules × `3`)** | `22 / 60` (`36.7%`) | **`27 / 60` (`45.0%`)** | **`+8.3pp`** | **`6 / 2 / 12`** |
| **Combined Hard + Stretch (`32` hard blind benchmarks)** | `34 / 96` (`35.4%`) | **`42 / 96` (`43.8%`)** | **`+8.3pp`** | **`10 / 4 / 18`** |
| **All Blind Benchmarks Combined (`N = 44`, `132` trials)** | `65 / 132` (`49.2%`) | **`69 / 132` (`52.3%`)** | **`+3.0pp`** | **`12 / 8 / 24`** |

- **Official Promotion Verdict (`promote_eval.py`):** **`NEGATIVE_RESULT`** — **zero weights published (`D-FT-K`, `D-FT-30`)**.
  - **Gate 1 (Zero Core regressions):** Failed — Held-Out Core slipped `-4/36` (`api_call_json` `3→1`, `pipeline` `3→1`, `ast_patch_roundtrip` `3→2`, `contract_roman_numeral` `2→1`).
  - **Gate 2 (Task-level significance on `N = 44`):** Failed — `12` wins vs `8` losses (`24` ties), exact binomial sign `p = 0.503`, paired Wilcoxon accuracy `p = 0.337`. `ailang eval-paired` on Held-Out 24: `only_M0 = 8` vs `only_RL = 7` (`McNemar p = 1.000`).
  - **Gate 4 (Loop & KL Safety):** **PASSED** — `0` BST loops, `0.0%` malformed tool calls, `mean KL = 0.0149 ≤ 0.15`.
  - **Emergent token efficiency (without Stage 2 bonus):** **`-30.46%` output tokens** on jointly-passing benchmarks (`Wilcoxon p = 0.0668`), `-3.04%` wall delta.
- **Why this is a breakthrough despite `NEGATIVE_RESULT` — and exact levers for Round 5:**
  1. **On-device `$0` `Dr. GRPO` beat cloud SFT (`v1`–`v3`, `~$115`) by `~10–15pp` and beat stock `Qwen4-35B-A3B` overall (`+3.0pp` on `N=44`, **`+8.3pp` across all `32` Hard+Stretch blind benchmarks**)** — flipping **`log_file_analyzer` (`0→2`), `dep_resolver_backtrack` (`0→1`), `parse_prec_climb` (`0→1`), `stream_lcg_topk` (`1→2`), `no_runtime_crashes_option` (`0→2`), `json_transform` (`0→1`), `typed_refusal` (`2→3`), `t3/docparse/services/ifc_model` (`0→1`), `t3/sunholo/auth/bearer` (`0→1`), and `t3/sunholo/agui/events` (`1→2`)**.
  2. **Root cause of the `-4/36` Core regression:** Training strictly under `max_turns = 6` (`S = 8,192`) with `skip_all_pass = True` and zero Core replay shifted the policy toward shorter (`-30.5%` tokens) aggressive edits — boosting hard multi-step synthesis (`+8.3pp`) while causing occasional timeouts/over-edits on `api_call_json` and `pipeline`.
  3. **Exact Round-5 recipe when resumed:** Keep the proven `$0` MLX `Dr. GRPO` engine (`ailang-ops/tools/finetune/qwen4_grpo_mlx/`) unchanged, add **(a) Core KL-preservation replay** (periodically anchoring on `4/4` Core/IO-HTTP trajectories at `beta_kl = 0.08`), **(b) `max_turns = 8–10` at `S = 12,288`** (matching Motoko's multi-turn horizon), and **(c) `250–300` durable steps** with `ckpt_step_75`-style validation selection.
- **Preserved Round-4 artifacts (`~2.9 GiB` local NVMe, `$0.00` cloud cost):** `~/models/finetune/qwen4_grpo_runs/stage1/{checkpoints/ckpt_step_{25,50,75,100}, winner_step_75_mlx_bf16/, telemetry.jsonl, canary.jsonl, val12_selection/}` and `~/models/finetune/eval_qwen4_35b_banked/{control_m0_mlx4bit/, grpo_stage1_step75_mlx4bit/}`.
