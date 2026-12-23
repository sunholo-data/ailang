---
name: ailang-finetune
description: Plan, gate, train, quantize, evaluate, and publish local AILANG fine-tuned models (AILANG 12B / Gemma 4, AILANG 35B-A3B / Qwen4 MoE, or new candidate bases) without repeating historical fine-tuning traps. Use whenever the user mentions fine-tuning, LoRA/QLoRA, building a training corpus or SFT mix, context distillation, GGUF/MLX quantization for fine-tunes, Held-Out 24 fine-tune evaluation, publishing to Sunholo Hugging Face or marked/* Ollama Hub, or asks how to make an AILANG local model faster or higher ELO.
---

# AILANG Fine-Tune — Stage-Gated Training Loop

Fine-tuning runs cost real GPU hours and multi-hour local rig evaluations, and prose-only reminders get lost across long threads and context compactions (`AGENTS.md`). Every AILANG fine-tune follows five ordered stages, enforced mechanically by [`tools/finetune/preflight_gate.py`](../../../tools/finetune/preflight_gate.py) and grounded in [`docs/docs/finetuning/field-notes.md`](../../../docs/docs/finetuning/field-notes.md) and [`docs/docs/finetuning/decisions.md`](../../../docs/docs/finetuning/decisions.md).

Read the latest rows of `docs/docs/finetuning/decisions.md` and `docs/docs/finetuning/field-notes.md` before proposing any dataset or hyperparameter change. Run **one stage per focused session** (or `/compact` against a written scorecard — Field Note 26) rather than improvising across an 80-turn thread.

---

## The Five Mandatory Stages (in order — never skip ahead)

### Stage 0 — Local `2×2` No-Training & Quantization Controls (`$0` cloud, Field Notes 11 & 34)
Before building a mix or booting a cloud GPU, measure the **untrained target base model on the actual local serving stack** (same quantization, same Motoko profile, isolated Ollama port under `rig.lock`, frozen stdlib workdir):

1. **Untrained local base + Full teaching prompt** (separates local 4-bit/8-bit quantization loss from cloud BF16/FP8 numbers).
2. **Untrained local base + Compact prompt (`ft-compact-v1` or target condensed prompt)** (the true no-training control that measures what fine-tuning actually adds).
3. **Quantization SNR check (`Q8_0` / `Q6_K` / `mxfp8` vs `Q4_K_M` / `nvfp4`)** on a 6–12 task subset: on `AILANG 12B`, 4-bit `nvfp4` dropped accuracy `75.0% → 41.7%` vs 8-bit `mxfp8` (Field Notes 34 & 36). Never attribute 4-bit quantization loss to prompt or LoRA weights.
4. **KV-cache physics check**: dense models (`12B`) blow KV cache to `78 GB` at `128k` and require a `2k` prompt for 4-stream batching; hybrid linear-attention MoEs (`Qwen4-35B-A3B`, `30/40` `GatedDeltaNet` layers) use `22–23 GB` at `4 × 128k` with `1,000+ tok/s` prefill and `18 ms` prefix cache reuse — their latency is governed by **output tokens and turn count**, not shaving a cached `6k` stdlib index to `2k`.

Bank both untrained control directories; `preflight_gate.py` (`G1_CONTROL_ZERO`) refuses to sign a dataset without them.

---

### Stage 1 — Same-Family Teacher Distillation & On-Policy Repairs (Field Notes 5, 19, 28, 33)
Never train a strong base model on a weaker or foreign model family's scratchpads. On `AILANG 35B-A3B v2`, training a `2,135`-ELO `Qwen4` base for 2 epochs on `1,540`-ELO Gemma-4 / Pilot-5 prose (`data-p5`, `data-p7`) pulled the model *down* to `1,564` ELO and bloated output tokens `1.9×` (`18.1s → 45.2s`).

1. **Same-family distillation — and the `>2,000`-ELO no-prompt-swap rule (Field Note 41)**:
   - On `<1,600`-ELO dense bases (`AILANG 12B`), context-distilling `31k → 2k` lifts accuracy (`+300` ELO) and shrinks quadratic KV cache for 4-stream `16k` batching.
   - **Above `~2,000` base ELO on linear/hybrid-attention MoEs (`Qwen4-35B-A3B`, `21/24 = 87.5%` untrained), NEVER swap `31k → 2k` prompts during offline SFT:** cloning a `31k` teacher's Step-0 `WriteFile` calls erases the base model's runtime `ReadFile` + `ailang docs` discovery habit (`21/24 → 16/24` in `v3`) while `GatedDeltaNet` already fits `4 × 128k` in `23 GB` VRAM (`3.8 ms` prefix cache reuse). Harvest under the **exact served prompt** or use **on-policy verifiable RL (`GRPO` / `RLOO` against `<100 ms` `ailang check + test + ai-check`, filtering out zero-variance tasks the base already passes)**.
2. **On-policy mistake repair (Field Note 5)**: Harvest failures produced by the *target model itself* on training tasks. Keep the failed attempt in context with `weight = 0` (`-100` loss mask) and put `weight = 1` on the verified repair + subsequent `ailang run` / `ailang test` / `ailang ai-check` / `ailang pkg checkpoint` verification call.
3. **Never stop on `WriteFile: ailang check: OK` (Field Note 33)**: Every mutating tool episode must verify runtime behavior (`ailang run`, `ailang test`, `ailang ai-check`) before emitting its final stop message.
4. **Zero synthetic boilerplate `<think>` strings (Field Notes 16, 18, 27, 30)**: Every `weight = 1` turn needs genuine, concise task-specific reasoning — never 1-line template filler (`"Call ReadFile to inspect..."`).

---

### Stage 2 — Deterministic Preflight Gate (`tools/finetune/preflight_gate.py`, hard block)
Run `preflight_gate.py` + real-tokenizer mask parity (`qwen4_sft.py --mode verify-only` or `train2.py --verify`) locally before creating any cloud bundle:

```bash
python3 tools/finetune/preflight_gate.py \
  --dataset /path/to/dataset \
  --base-family qwen4 \
  --control-compact /path/to/ctrl_base_compact \
  --control-full /path/to/ctrl_base_full \
  --lr 2e-5 --epochs 1.0 --lora-rank 32 --lora-alpha 64
```

All 7 gates (`G1_CONTROL_ZERO` through `G7_HYPERPARAM_SANITY`) must print `[PASS]` and write `<dataset>/preflight_receipt.json`. Always bundle `preflight_gate.py` + `quarantine.py` + `quarantine.json` with `dataset/`; `gcp_qwen4_train_job.sh` verifies `preflight_receipt.json`'s SHA-256 on boot before loading weights.

---

### Stage 3 — Gentle 1-Epoch SFT + Cloud/Rig Hygiene
1. **Gentle LoRA budget (`G7`)**: Default `lr = 1.5e-5 – 2.0e-5`, `1.0` epoch (`lr * epochs <= 4.0e-5`), `rank = 32, alpha = 64`. High LR × multi-epoch lowers `eval_loss` on trace text while inflating inference verbosity (Field Note 25).
2. **Cloud Spot discipline**:
   - Prefer `1× H100 80GB` (`a3-highgpu-1g`, single-GPU zero cross-device transfers, CPU-offloaded frozen PLE / `embed_tokens` / `lm_head` via `qwen4_sft.py`) in the **exact same region** as the GCS bucket (`bucket.location == vm.region` → `$0.00` inter-region egress).
   - Export GGUF on a cheap same-region CPU Spot VM (`n2-standard-32`, `~$0.12`), patch BPE merges (`patch_gguf_qwen4_tokenizer.py`), and verify `gcloud compute instances list` shows **0 VMs running** immediately after.
3. **Local rig serving hygiene**:
   - Serve fine-tune candidates from **internal NVMe** (`~/models/finetune/`, never USB `/Volumes/BACKUP` — PLE `mmap` prefill is `73.6×` slower over USB).
   - Use an isolated Ollama binary/port (e.g. `:11439` with `OLLAMA_KV_CACHE_TYPE=q8_0`, `OLLAMA_FLASH_ATTENTION=1`) under cooperative `RIG_LOCK_DIR=/Users/Shared/ailang/rig.lock.d`; **never touch system `:11434/:11435`**.
   - Run Gate-4 smoke (`tools/finetune/gate4_qwen4_smoke.sh rig-verify`) before full evaluation.

---

### Stage 4 — Frozen Held-Out 24 Paired Eval, Joint ELO & Release Bar
1. **Frozen stdlib workdir (Field Note 13)**: Always run `ailang eval-suite` from a clean directory pinning the exact target `std/` snapshot + `AILANG_STDLIB_PATH` (`ailang` auto-loads `./std` from CWD).
2. **Paired comparison & stop/publish bar (Field Notes 9 & 14)**:
   - Run `ailang eval-paired` against both Stage-0 controls and the previous version, and `ailang eval-elo` on the joint agent pool.
   - Check median passing wall-clock and total output tokens alongside pass rate: a fine-tune meant to be a fast local worker **must not be slower or lower-ELO than the local untrained base**.
   - Verify multi-package `ReadFile → EditFile → ailang pkg checkpoint` compliance if targeting swarm worker tiers.
3. **Publish & clean up**: Only after clearing the Stage-4 release bar, push to Hugging Face (`HF_HUB_DISABLE_XET=1`) + Ollama Hub, update `docs/src/components/LocalModels.jsx`, `docs/docs/models/*`, `docs/docs/finetuning/*` (backtick all `<|im_start|>`, `<think>`, `<tool_call>` tokens for MDX v3), verify `npx docusaurus build`, and delete temporary cloud `merged_bf16/` + `hf_cache/` + derived `gguf/` blobs.

---

## Preserved Artifacts & Warm-Start vs From-Base Rules (`D-FT-29`)

- **Disk hygiene:** Never leave `104 GiB` `merged_bf16/` shards or `33 GiB` parked GGUF exports on local NVMe or GCS after an iteration ends — a `33 GiB` `Q4_K_M` GGUF re-exports from a `166 MiB` BF16 LoRA `adapter/` in `~20 min` on a `$0.12` CPU Spot VM.
- **Preserved local & GCS state (`~/models/finetune/` + `gs://ailang-multivac-dev-finetune-seoul/` `1.46 GiB`):**
  - `eval_qwen4_35b_banked/` (persistent Stage-0 `2×2` `21/24` controls + `v1..v3` Held-Out 24 JSONs),
  - `corpus-v3-qwen4-32k/` (`586` train / `42` valid 100%-Qwen4 adaptive-thinking episodes + `preflight_receipt.json`),
  - `qwen4-35b-a3b-v3/adapter/` (`166 MiB` locally + `v3/checkpoints/checkpoint-{25,50,75,93}` in Seoul GCS),
  - `pilot5/{g2c,g2d}` (`AILANG 12B v1.0.0` & `v1.1.0` adapters) + `mix-pilot7-{g2c,g2d}` + `mix-pilot9-g2e` (`450` Studio package tasks).
- **Warm-start vs from-base rule:**
  - **Never stack another general-agent SFT run on top of `v1`/`v2` or `1.0×` `v3`** (carries suppressed Step-0 `ReadFile`/`ailang docs` discovery forward).
  - Use preserved `v3` (`166 MiB` `adapter/` or `checkpoint-25`) directly **only** for `$0.12` CPU merge-time LoRA α scaling (`0.25×` / `0.50×`) or warm-starting narrow compiler-repair / Z3-contract symbiosis heads.
  - Start general-agent **Verifiable RL (`GRPO`)** directly from **clean `Qwen4-35B-A3B` base (`21/24 = 87.5%`, `2,270` ELO)** (reusing `qwen4_sft.py`'s single-H100 CPU-pinned PLE runtime and harvested task prompts).
