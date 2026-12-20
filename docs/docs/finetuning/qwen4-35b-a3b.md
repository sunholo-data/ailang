---
sidebar_position: 12
title: Tier 2 — AILANG 35B-A3B (Qwen4 MoE on cloud Spot)
description: Scaling AILANG fine-tuning from 12B dense to Qwen4-35B-A3B (hybrid GatedDeltaNet + QSA + 256-expert MoE + 20.5B PLE) on Corpus v2 and GCP Spot A100s — architecture gotchas, bring-up log, and metered costs.
reviewed: 2026-12-20
reviewBy: 2027-03-20
tier: internal
---

# Tier 2: AILANG 35B-A3B (`Qwen4-35B-A3B` on cloud Spot)

**Status: TRAINING & `Q4_K_M` GGUF EXPORT COMPLETE (`2026-12-20`, `288 / 288` steps = `1.0` full epoch on Corpus v2; local Mac Studio `:11439` smoke & Held-Out 24 Motoko eval next).** Follows [D-FT-27](./decisions.md), [D-FT-28](./decisions.md), and [Field note 37](./field-notes.md#37-round-9-g2e-multi-package-swarm-study--harness--sft-fix-readfile-compliance-43--100-while-cross-package-api-reasoning-marks-the-12b--27b-boundary).

---

## Why `Qwen4-35B-A3B` is the Tier-2 base

Round 9 (`g2e`, [Field note 37](./field-notes.md#37-round-9-g2e-multi-package-swarm-study--harness--sft-fix-readfile-compliance-43--100-while-cross-package-api-reasoning-marks-the-12b--27b-boundary)) showed that while `AILANG 12B v1.1.0` (`1,559.5` Motoko Agent ELO) is a fast single-file solver, multi-package repository work crosses a capacity threshold where the model must reconcile cross-package types and invariants across multiple files.

Before training anything, we measured the untrained **`Qwen/Qwen4-35B-A3B`** base model on the frozen Held-Out 24 Motoko suite (full teaching prompt):

| Model | Active / Total Params | Held-Out 24 (Motoko) | Core (12) | Stretch (12) | Agent ELO | Serving Fit (128 GB Mac Studio) |
|---|---|---:|---:|---:|---:|---|
| `AILANG 12B v1.1.0` (`g2d`, compact `2k` prompt) | 12B / 12B dense | 15/24 (62.5%) | 9/12 | 6/12 | 1,559.5 | 12 GB `mxfp8` / 8 GB `nvfp4` |
| **`Qwen/Qwen4-35B-A3B` (untrained, full `23k` prompt)** *(the bar)* | **3B active / 35B MoE (+20.5B PLE)** | **22/24 (91.7%)** | **12/12** | **10/12** | **2,173** | ~33–35 GB `Q4_K_M` (`mmap` PLE on RAM/NVMe) |

`Qwen4-35B-A3B` already starts at **`2,173` Agent ELO** with `3B` active parameters per token (fitting comfortably in parallel on a 128 GB Mac Studio with `Q4_K_M`). The fine-tuning goal is the same as 12B: preserve or beat the `22/24` (`2,173` ELO) full-prompt bar under the **`~1.9k`-token `ft-compact-v1.md` prompt**, while adding multi-package `ReadFile → EditFile → ailang pkg checkpoint` discipline.

---

## Corpus v2 (`2,304` train / `130` valid, zero leaks)

Built by `tools/finetune/build_dataset.py` (`256d40693`) and audited against `1,598` banned benchmark hashes (`0` violations) and native `Qwen4Tokenizer` mask parity (`100.00%` pass, `0` violations):

| Split | Rows | Total Tokens | Unmasked Target Tokens | Unmasked Ratio | `p50` | `p95` | `max` |
|---|---:|---:|---:|---:|---:|---:|---:|
| `train.jsonl` | 2,304 | 11,166,071 | 1,619,818 | 14.51% | 4,847 | 7,327 | 33,582 |
| `valid.jsonl` | 130 | 573,965 | 68,125 | 11.87% | 4,755 | 6,203 | 8,668 |

Composition (`train`): `repo_module` (`1,879`), `telemetry_motoko` (`236`), `synth_cli_discovery` (`94`), `synth_pkg_edit` (`58`), `z3_contract_pair` (`37`); `3,954` positive (`weight=1`) assistant turns and `145` failed-attempt (`weight=0`, masked to `-100`) context turns.

---

## Architecture gotchas solved before the first step

1. **Native `Qwen4ChatEncoder` differs from Qwen3:** Inspecting `tokenization_qwen4.py` and `encoding_qwen4.py` showed Qwen4 does **not** use `<tool_response>` or JSON `<tool_call>`. It uses `<|im_start|>tool\n...\n<|im_end|>\n`, XML `<tool_call>\n<function=...>\n<parameter=...>`, a leading `Reasoning effort is set to high.` system turn, and prefilled `<|im_start|>assistant\n<think>` outside the loss mask. Delegating `render_and_mask_episode()` in `tools/finetune/qwen4_sft.py` directly to `Qwen4ChatEncoder(tok)` gave `2,304/2,304` + `130/130` (`100.00%`) mask parity on the real tokenizer.
2. **Multimodal VLM loader (`Qwen4MoeForConditionalGeneration`):** Loading with `AutoModelForCausalLM` strips `model.visual.*`. Loading with `AutoModelForImageTextToText`, freezing `model.visual` on CPU, and copying all non-safetensor repo assets (`tiktoken.model`, `encoding_qwen4.py`, `tokenization_qwen4.py`, `tokenizer-compat/`, `processing_qwen4.py`) preserves full multimodal weights for merged BF16 and GGUF export.
3. **`20.50B` (`38.15 GiB`) Per-Layer N-gram Embedding (PLE) vs `device_map="auto"`:** Because `layers.1` bundles `1.61 GiB` of decoder weights with `38.15 GiB` of `ple.ple_embedding.ngram_embedding`, `infer_auto_device_map` spills `layers.1..39` to CPU and Accelerate's `AlignDevicesHook._onload_weights` immediately OOMs trying to copy `38.15 GiB` onto GPU 1. We build an explicit device map (`build_qwen4_gpu_device_map`), materialize `ngram_embedding` in CPU RAM, and strip `AlignDevicesHook` so `Qwen4MoeTextNGramEmbedding.forward` runs its native CPU lookup cleanly.
4. **`248,320`-vocab chunked masked CE + CPU `lm_head`:** Materializing `[1, S, 248320]` FP32 logits allocates `16–48 GiB`. `compute_chunked_masked_ce_loss(..., chunk_size=256)` computes exact cross-entropy over only the `14.5%` active target tokens; on `2×40GB` GPUs, keeping frozen `lm_head` (`0.95 GiB`) in CPU RAM frees `+1.45 GiB` on GPU 1 with full autograd flow across `.to("cpu")`.
5. **The `256`-expert `ParamWrapper` `baddbmm` trap:** `peft`'s `ParamWrapper._LoraFactorsProxy` applies LoRA to 3D `nn.Parameter` experts via `torch.baddbmm(W, lhs, rhs)`, which allocates a dense `1.0 GiB` (`gate_up_proj`) + `0.5 GiB` (`down_proj`) = `1.5 GiB` copy of **all 256 experts** on every layer forward and checkpoint recompute (~120 GB/micro-step of HBM traffic when only 8/256 experts are active). Dropping `ParamWrapper` (`--no-routed-expert-lora`) and adapting **Attention + `GatedDeltaNet` + all 40 always-active `shared_expert` MLPs** at `r=32, alpha=64` frees `>2.1 GiB`/GPU and avoids both the OOM spike and multi-GPU `ParamWrapper` faults ([Field note 38](./field-notes.md#38-fine-tuning-qwen4-35b-a3b-on-gcp-spot-a100s--ple-native-xml-tools-fla-autotuner-ooms-and-the-256-expert-paramwrapper-trap)).

---

## Cloud Spot bring-up log & audited costs (`ailang-multivac-dev`)

All boots run under `tools/finetune/gcp_qwen4_train_job.sh` with hard `--max-run-duration=5h --instance-termination-action=DELETE`, an `EXIT`-trap VM self-delete, and 45s GCS telemetry sync. Every runtime below is audited directly from GCE `instances.insert` / `instances.delete` Cloud Logging records.

| Boot | UTC Start | Machine (Spot) | Runtime | Est. Cost | What Failed / What Was Learned | Fix |
|---:|---|---|---:|---:|---|---|
| 1 | Dec 18 20:25 | `a2-highgpu-2g` (`us-east1-b`) | 0m 51s | $0.04 | Ubuntu 24.04 PEP 668 blocked system `pip install`. | `--system-site-packages` venv inheriting preinstalled `torch 2.9.1+cu129`. |
| 2 | Dec 18 21:57 | `a2-highgpu-2g` (`asia-ne3-b`) | 2m 43s | $0.13 | `transformers` static import check failed on `xgrammar` in `tokenization_qwen4.py`. | Install `xgrammar` + `pillow`; add `_ensure_optional_tokenizer_deps()` stub (`7ad270fe0`). |
| 3 | Dec 18 22:05 | `a2-highgpu-2g` (`asia-ne3-b`) | 1m 07s | $0.05 | Boot-time `dpkg` lock race with `unattended-upgrades`. | `venv --without-pip` + `apt-get -o DPkg::Lock::Timeout=180` (`eed03b524`). |
| 4 | Dec 18 22:11 | `a2-highgpu-2g` (`asia-ne3-b`) | 11m 25s | $0.55 | `transformers 5.28` `set_use_kernels()` hit `kernels-community` ~480× → HF `429`. | `use_kernels=False` + `export USE_HUB_KERNELS=OFF` (`85f4ed2a1`). |
| 5 | Dec 18 22:26 | `a2-highgpu-2g` (`asia-ne3-b`) | 8m 16s | $0.40 | `device_map="auto"` spilled layers 1–39 to CPU and tried onloading `38.15 GiB` PLE to GPU 1. | Deterministic `build_qwen4_gpu_device_map()` + CPU PLE pin without `AlignDevicesHook` (`739954c3a`). |
| 6 | Dec 19 10:11 | `a2-highgpu-2g` (`asia-ne3-b`) | 8m 48s | $0.43 | Triton JIT for `flash-linear-attention` missing `/usr/include/python3.12/Python.h`. | Install `python3-dev python3.12-dev build-essential cmake` (`01fcc3a9f`). |
| 7 | Dec 19 10:23 | `a2-highgpu-2g` (`asia-ne3-b`) | 8m 48s | $0.43 | **All 40 layers forward passed cleanly**; `loss.backward()` OOM'd GPU 1 by `182 MiB`. | Offload `model.visual` to CPU, CE `chunk_size=256`, cap `max_seq_length` (`76a8d684c`). |
| 8 | Dec 19 10:39 | `a2-highgpu-4g` (`asia-ne3-b`) | 10m 34s | $0.96 | `4×A100` hit `vectorized_gather_kernel` CUDA assert on GPU 3 (`S=32640`). | Added regional GCS HF cache (`105.9 GiB` at `~680 MiB–2.0 GiB/s`), `CUDA_LAUNCH_BLOCKING=1` preflight (`db9eb25f2`). |
| 9 | Dec 19 11:16 | `a2-highgpu-4g` (`asia-ne3-b`) | 13m 18s | $1.21 | Cached `105.9 GiB` shards to regional GCS (`2.0 GiB/s`). Sync preflight caught `cudaErrorIllegalAddress` on both `grouped_mm` & `eager` on `4×A100`. | Fixed target-GPU `_install_cuda_device_sync_hooks()` (`d96f80264`); returned to `$2.90/hr` `2×A100`. |
| 10 | Dec 19 11:48 | `a2-highgpu-2g` (`asia-ne3-b`) | 8m 59s | $0.43 | **Forward + GPU 1 backward passed cleanly**; `fla` Triton autotuner (`do_bench`) OOM'd GPU 0 (21 layers) via register-spill stack growth. | Balanced `20/20` split, `FLA_CACHE_MODE=full`, and `Autotuner._bench` OOM guard (`154bc3aa5`). |
| 11 | Dec 19 12:10 | `a2-highgpu-2g` (`asia-ne3-b`) | 10m 07s | $0.49 | **All 40 layers forward + backward passed cleanly** (`36.3 / 37.7 GiB`); `Trainer` required scalar `loss` on `cuda:0`. | `loss.to(labels.device)` + `per_device_eval_batch_size=1` (`48a6c2931`). |
| 12 | Dec 19 14:50 | `a2-highgpu-2g` (`asia-ne3-b`) | 10m 06s | $0.49 | Backward on `5,440`-tok episode missed GPU 1 by `70 MiB` (`38.58 / 39.49 GiB`). | Re-checked `4×A100` once with fixed hooks (Boot 13). |
| 13 | Dec 19 15:34 | `a2-highgpu-4g` (`asia-ne3-b`) | 6m 28s | $0.59 | Confirmed `a2-highgpu-4g` (`4×A100` NVSwitch + PyTorch `2.9.1+cu129` + Driver `580.196.07`) still hits `cudaErrorIllegalAddress` on GPU 2/3. | Committed to `a2-highgpu-2g` (`$2.90/hr`); offloaded frozen `lm_head` to CPU (`+1.45 GiB` GPU 1) + `max_seq_len=8192` (`dc34e40ce`). |
| 14 | Dec 19 16:03 | `a2-highgpu-2g` (`asia-ne3-b`) | 10m 35s | $0.51 | `lm_head` CPU offload worked cleanly (`4m 28s` into Step 0); OOM'd by `120 MiB` inside `peft` `ParamWrapper` `torch.baddbmm` (`512 MiB` dense 256-expert copy). | Added `--no-routed-expert-lora` (`r=32, alpha=64` on Attention + `GatedDeltaNet` + all 40 always-active `shared_expert` MLPs, `bcc3c7649`). |
| 15 | Dec 19 18:34 | `a2-highgpu-2g` (`asia-ne3-b`) | 16m 45s | $0.81 | **`[step-1 grad check PASS]`** (`attn=0.252`, `shared=0.236`, `deltanet=0.227`, `frozen=0.0`); Steps 1–2 passed (`loss 0.777 → 0.577`, `96 s/step`). Step 3's worst-case `8,192`-tok sequence passed all 20 layers on GPU 1 in backward and missed GPU 0 by just `26 MiB` because GPU 0 held frozen `embed_tokens` (`970 MiB`). | Offloaded frozen `embed_tokens` to CPU on `2×A100` (lookup on CPU, return BF16 embeddings on `cuda:0`), matching `lm_head` and freeing `+970 MiB` on GPU 0 (`fd80e8a62`). |
| 16 | Dec 19 19:15 | `a2-highgpu-2g` (`asia-ne3-b`) | 3h 14m | $9.40 | **Passed Steps `1 → 100` cleanly (`0` OOM, `~105 s/step`)**, VRAM matched (`40,025 / 39,983 MiB`), locked **`checkpoint-50`** (`244.6 MiB`) in GCS. GCE Spot preempted mid-eval (`60/130`) 4 min before `checkpoint-100` saved. | Lowered `--save-steps 50 → 25` (`~42 min` between GCS checkpoints, halving max Spot preemption loss, `7244d4d2a`). |
| 17 | Dec 19 22:46 | `a2-highgpu-2g` (`asia-ne3-b`) | 6m 16s | $0.30 | Resuming `checkpoint-50` failed on Step 51 (`index on cpu, weight on cuda:1`): `Trainer._load_from_checkpoint()` called `accelerate.dispatch_model()`, re-attaching `AlignDevicesHook` and moving `embed_tokens` back onto GPU 1 (and `trainer_state.json` reset `save_steps` back to `50`). | Subclassed `_Qwen4SafeResumeTrainer._load_from_checkpoint()` to load the `620` LoRA tensors in-place via `peft.load_peft_weights` + `set_peft_model_state_dict` (no re-dispatch) and override `state.save_steps = 25` in `on_train_begin` (`eaeef4e12`). |
| 18 | Dec 20 10:47 | `a2-highgpu-2g` (`asia-ne3-b`) | 2h 55m | $8.46 | **Bit-exact resume from `checkpoint-50`** (Step 51 `0.5843229293823242` matched Boot 16 to 16 decimal places); completed Steps `51 → 137`, passed **Step 100 `eval_loss = 0.6660`**, locked **`checkpoint-75`, `100`, `125`** before Spot preemption (only 12 steps lost). | Audited GCP billing spike and caught Tokyo (`asia-northeast1`) vs Seoul (`asia-northeast3`) GCS bucket mismatch (`461 DKK` / `~$65` inter-region egress). Deleted Tokyo `hf_cache/`, created same-region Seoul bucket `ailang-multivac-dev-finetune-seoul`, and added a hard `bucket.location == vm.region` guardrail (`11f45adfb`). |
| 19 | Dec 20 14:19 | `a2-highgpu-2g` (`asia-ne3-b`) | 4h 45m | $13.78 | Seeded same-region Seoul `hf_cache/` (`$0` egress), bit-exact resume from `checkpoint-125` through **Step `266` (`92.5%` of epoch 1)**, passed **Step 200 `eval_loss = 0.6378`** (`-0.0282` vs Step 100), locked **`checkpoint-150..250`**, clean `4.75h` watchdog exit. | Resumed final 38 steps on Seoul bucket (Boot 20). |
| **20** | **Dec 20 19:11** | **`a2-highgpu-2g` (`asia-ne3-b`)** | **1h 33m** | **$4.52** | **Completed `288 / 288` steps (`1.0` full epoch)**, **Step 288 `eval_loss = 0.6347`**, `merge_and_unload(safe_merge=True)` + `merged_bf16/` (`104.25 GiB`, 18 shards) + `adapter/` (`166.2 MiB`) uploaded to Seoul GCS (`$0` egress). On-VM `convert_hf_to_gguf.py` stopped on interactive `trust_remote_code` prompt (`EOFError`). | Launched 25-min CPU-only Seoul Spot builder (`n2-standard-32`, `~$0.12`) with `trust_remote_code=True` patch (`23c95727c`). |
| **GGUF** | **Dec 20 21:10** | **`n2-standard-32` (`asia-ne3-b`, CPU)** | **25m** | **$0.12** | Converted `104.25 GiB` `merged_bf16/` → **`33.08 GiB` `Q4_K_M` GGUF** (`882` tensors, `qwen4exp`) in-region (`$0` GCS transfer, saving `~$8.60` internet egress). Local `llama-server` flagged missing `tokenizer.ggml.merges` (`llama.cpp` read `tiktoken.model` instead of `tokenizer-compat/tokenizer.json`). | Wrote `tools/finetune/patch_gguf_qwen4_tokenizer.py`: verified `0` mismatches across `248,077` vocab entries and injected `247,587` BPE merges + official `chat_template.jinja` locally without re-quantizing (`$0` cloud cost). |

### Training Curve & Audited Cost Breakdown

| Checkpoint | Epoch | Train Loss (10-step mean) | Held-Out `eval_loss` (`130` eps) | Notes |
|---|---:|---:|---:|---|
| Steps `1–10` | `0.03` | `0.826` | — | Linear warmup (`lr: 0 → 2.0e-5` through Step 25) |
| Step `50` | `0.17` | `0.646` | — | Post-warmup drop (`-21.8%`) |
| Step `100` | `0.35` | `0.653` | **`0.6660`** | Matches train closely (`0` overfitting) |
| Step `200` | `0.70` | `0.604` | **`0.6378`** | `-0.0282` (`-4.2%`) real held-out gain |
| **Step `288` (Final)** | **`1.00`** | **`0.530`** *(Step 288: `0.2845`, epoch mean `0.5876`)* | **`0.6347`** | Monotonic generalization across full epoch |

- **GPU compute (training Boots 16, 18, 19, 20):** **`$36.16`** Spot (`12.47h` on `a2-highgpu-2g`, incl. two Spot preemptions; a single un-preempted same-region run is **`~$26–$28`**).
- **Bring-up & debug GPU compute (Boots 1–15, 17):** **`$8.03`** Spot + **`$0.12`** CPU GGUF build.
- **Hidden cloud gotcha (the `asia-northeast1` vs `asia-northeast3` egress bill):** Before Boot 19, our GCS bucket (`-asia`) sat in **`asia-northeast1` (Tokyo)** while the Spot GPUs ran in **`asia-northeast3` (Seoul)**. Pulling the `105.9 GiB` `hf_cache/` across Asia regions billed **`$0.08/GB` (`~$8.50` / boot → `461 DKK` / `~$65` total)** — **2.4× more than the A100 GPUs themselves**. Moving to a same-region Seoul bucket + enforcing `bucket.location == vm.region` cut all subsequent transfers (including the `104.25 GiB` `merged_bf16` + `33.08 GiB` `Q4_K_M` GGUF) to **`$0.00`**.

---

## Verification & release gates (local `:11439` testing in progress)

1. **Step-1 gradient check:** **PASS** (`attn=0.243`, `shared_expert=0.246`, `deltanet=0.231`, frozen `20.50B` PLE / router / visual `= 0.0`).
2. **Local Mac Studio rig gate (`:11439`, `Ollama v0.40.25`):** Running `tools/finetune/gate4_qwen4_smoke.sh rig-verify` against the patched `33.08 GiB` `Q4_K_M` GGUF — greedy (`temp=0`) BST loop gate, XML tool-call gate, and 4-stream parallel throughput gate.
3. **Held-Out 24 Motoko + Chess package swarm:** Next — compare `AILANG 35B-A3B` (`prompts/ft-compact-v1.md`, `~1.9k` tok) against untrained `Qwen4-35B-A3B` (`22/24`, `2,173` ELO, `23k` prompt) and `AILANG 12B v1.1.0` (`15/24`, `1,559.5` ELO).
4. **Target naming (`D-FT-28`):** **`AILANG 35B-A3B`** — Hugging Face `Sunholo/ailang-qwen4-35b-a3b`, Ollama `marked/ailang-qwen4-35b-a3b` (+ `marked/ailang:35b-a3b`).
