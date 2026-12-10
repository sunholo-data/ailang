#!/usr/bin/env python3
"""Generate Apache-2.0 + Google Gemma variant-guideline compliant Model Cards (D-FT-23)
for Sunholo/ailang-gemma-4-12b and Sunholo/ailang-gemma-4-12b-mlx-4bit, reading the
latest measured ELO, Core release bar, and 16k parallel throughput JSONs.
"""
import argparse
import json
import os


def build_card(variant: str, diag7_summary: str, par16k_path: str) -> str:
    par_section = ""
    if par16k_path and os.path.exists(par16k_path):
        p = json.load(open(par16k_path))
        tp = p.get("throughput", {})
        bo2 = p.get("parallel2_core12_verified", {})
        rows = []
        for k in ("1", "2", "4"):
            if k in tp:
                r = tp[k]
                rows.append(
                    f"| `{r['streams']}` | **{r['aggregate_tok_per_s']} tok/s** | **{r['speedup_vs_1x']}x** | `{r['mean_stream_latency_s']}s` |"
                )
        if rows:
            par_table = "\n".join(rows)
            bo2_line = ""
            if bo2:
                bo2_line = (
                    f"\n- **Live `parallel=2` Best-of-2 Held-Out Core verification (`16k` ctx):** "
                    f"**`{bo2.get('best_of_2_pass')}`** tasks solved (`{bo2.get('per_trial_pass')}` per-trial) "
                    f"in `{bo2.get('suite_wall_clock_s')}s` total suite wall-clock (`{bo2.get('mean_wall_per_task_s')}s`/task)."
                )
            par_section = f"""
### Live `16k`-Context Parallel Ollama Throughput (Apple M4 Max, `NUM_PARALLEL=4`)

| Concurrent Streams (`16k` ctx) | Aggregate `tok/s` | Throughput Gain | Mean Stream Latency |
|---|---|---|---|
{par_table}
{bo2_line}
"""

    is_mlx = variant == "mlx-4bit"
    repo_slug = "Sunholo/ailang-gemma-4-12b-mlx-4bit" if is_mlx else "Sunholo/ailang-gemma-4-12b"
    lib_name = "mlx" if is_mlx else "transformers"
    extra_tag = "\n- mlx\n- 8-bit\n- 4-bit\n- apple-silicon" if is_mlx else "\n- safetensors\n- lora"
    format_note = (
        "Mixed 8-bit/4-bit Apple Silicon MLX weights (`11.4 GiB`, `mlx-lm >= 0.32.2`: 8-bit LoRA-fused linear layers + 4-bit embeddings + multimodal vision/audio towers, plus the `525 MB` BF16 `lora/` adapter for zero-loss `7.3 GiB` 4-bit base+adapter loading)."
        if is_mlx
        else "Full-precision BF16 fused safetensors (with vision and multimodal towers preserved from base) plus the `525 MB` rank-32 LoRA adapter under `lora/` and the production Ollama `Modelfile`."
    )

    return f"""---
license: apache-2.0
base_model: google/gemma-4-12b-it
language:
- en
library_name: {lib_name}
pipeline_tag: image-text-to-text
tags:
- ailang
- code
- functional-programming
- formal-verification
- z3
- agent{extra_tag}
---

# AILANG 12B (`v1.0.0`)

**AILANG 12B is a model fine-tuned on [AILANG](https://ailang.sunholo.com) code, based on Gemma 4 12B.**

> *Gemma is a trademark of Google LLC.*

- **Release:** `v1.0.0` (aligned with [AILANG v1.0.0](https://github.com/sunholo-data/ailang))
- **Repository:** `{repo_slug}` ({format_note})
- **Ollama Hub:** [`ollama run marked/ailang-gemma-4-12b`](https://ollama.com/marked/ailang-gemma-4-12b) (`-q mxfp8`, `16k` default context, `ft-compact-v1` system prompt preloaded)
- **License:** Apache License 2.0

---

## Why AILANG 12B Exists

[AILANG](https://ailang.sunholo.com) is a purely functional, Hindley-Milner + row-polymorphic effect-typed language (`! {{IO, FS, Net}}`) with built-in Z3 SMT contract verification (`requires` / `ensures` via `ailang ai-check`) and inline test tables, built as a deterministic execution substrate for AI agents.

Untrained open-weight 12B models can write AILANG only when fed a **27,000-token teaching prompt** on every request — burning `~78 GB` of 131k KV-cache memory, `~5,000–8,800` thinking tokens per turn, and collapsing parallel GPU batching to `1.26x`.

**AILANG 12B** compresses that `27k` prompt **`13x` down to `2,000` tokens (`ft-compact-v1`)** while training in:
1. **Verified AILANG fluency:** Compiler- and `ailang run`-verified repository modules, `examples/`, standard-library cards, and Z3 `requires`/`ensures` contract & inline `tests [...]` episodes.
2. **Runtime self-discovery habits:** Instead of hallucinating library functions, the model calls `ailang docs <module>`, reads coded compiler diagnostics, and verifies output with `ailang check` / `ailang test` / `ailang run`.
3. **Mode-consistent `<|channel>thought` reasoning & tool-loop immunity:** Same-family Gemma 4 context distillation plus on-policy whole-file `write` recovery (`0` `edit` death spirals, `0.00%` dropped responses `>=500` tokens).

---

## Quickstart

### 1. Ollama (Recommended — macOS, Linux, Windows)

The Ollama image bakes in `PARAMETER num_ctx 16384`, `temperature 1`, `top_k 64`, `top_p 0.95`, and the `2k`-token `ft-compact-v1` system prompt so it writes valid AILANG out of the box:

```bash
ollama run marked/ailang-gemma-4-12b "Write an AILANG module with a pure mergeSort(xs: [int]) -> [int] function and print mergeSort([38, 27, 43, 3, 9, 82, 10])."
```

For **4-worker parallel agent swarms** (`~2.77x` aggregate token throughput in `~45 GB` unified memory on Apple Silicon):

```bash
OLLAMA_NUM_PARALLEL=4 OLLAMA_CONTEXT_LENGTH=16384 OLLAMA_FLASH_ATTENTION=1 ollama serve
```

### 2. With the `ailang` CLI (`ft-compact-v1` prompt)

When driving AILANG 12B from your own agent harness (`pi`, `motoko`, OpenAI-compatible `/v1/chat/completions`), pass AILANG's built-in compact prompt (`~2,000` tokens) as the `system` message:

```bash
ailang prompt --version ft-compact-v1
```

### 3. Apple Silicon MLX (`mlx-lm >= 0.32.2`)

**Fused single-command (`11.4 GiB`, 8-bit linear layers + 4-bit embeddings — fits `16–24 GB+` Macs):**
```bash
pip install "mlx-lm>=0.32.2"
mlx_lm.generate \\
  --model Sunholo/ailang-gemma-4-12b-mlx-4bit \\
  --system-prompt "$(cat ft-compact-v1.md)" \\
  --prompt "Write an AILANG BST validator with requires/ensures contracts." \\
  --max-tokens 2048 --temp 1.0
```

**Ultra-compact pure 4-bit + exact BF16 LoRA (`7.3 GiB` RAM, `0.0%` re-quantization loss):**
```bash
# Uses the 525 MB lora/ adapter folder included in both repos on top of the 4-bit base:
mlx_lm.generate \\
  --model mlx-community/gemma-4-12b-it-4bit \\
  --adapter-path ./lora \\
  --system-prompt "$(cat ft-compact-v1.md)" \\
  --prompt "Write an AILANG BST validator with requires/ensures contracts." \\
  --max-tokens 2048 --temp 1.0
```

---

## Measured Benchmarks & ELO Placement

All benchmarks are compiler-, runtime-, and exact-stdout-verified (`compile_ok && runtime_ok && stdout_ok`), with **24 benchmarks strictly held out** (zero solutions, near-duplicates, or synthetic episodes in training).

### Held-Out Core Agent Suite (`2 x 12 = 24` runs, `pi --tool-policy lean`)

| Model & Prompt | Prompt Size | Core Pass Rate | Median Wall-Clock (All) | Median Wall-Clock (Passes) | Avg Tokens / Run | Website Agent ELO |
|---|---|---|---|---|---|---|
| Untrained Gemma 4 12B + Compact (`control`) | `2k` tok | `58.3%` (`1` trial) | – | – | – | `1,607` |
| **AILANG 12B (`v1.0.0`, `g2c`) + Compact** | **`2k` tok** | **`62.5%` (`15/24`)** · **`83.3%` (`10/12`) tasks across arms**{diag7_summary} | **`55.8s` (`3.26x` faster)** | **`36.7s` (`4.33x` faster)** | **`~18k–25k` (`~10x` lower)** | **`1,686`** |
| Untrained Gemma 4 12B + Full Teaching Prompt | `27k` tok | `75.0%` (`18/24`) | `181.8s` (`1.00x`) | `159.0s` (`1.00x`) | `~180k+` | `1,861` |

### Open-Model & Entry-Cloud Standard-Mode ELO (`50 x 3 = 150` trials, self-repair on)

| Model | Prompt | Cost | All-50 Pass Rate | Joint Phase-0 ELO | 23 Held-Out Only ELO |
|---|---|---|---|---|---|
| Qwen3.8 27B (open dense) | Full `27k` | local | `94%` | `2,252` (`2,370` alone) | `2,236` |
| GLM-5.3 Flash (cloud) | Full `27k` | metered | `79%` | `1,857` | – |
| Qwen4 35B-A3B (open MoE) | Full `27k` | local/OR | `81%` | `1,851` | `1,801` |
| Gemini 3.5 Flash-Lite (cloud) | Full `27k` | metered | `64%` | `1,594` | – |
| Gemma 4 31B (open dense) | Full `27k` | local/OR | `58%` | `1,604` (`1,618` alone) | `1,541` |
| **AILANG 12B (`v1.0.0`, `g2c`)** | **`2k` Compact** | **`$0` local** | **`48.7%` (`53.3%` ex-timeout)** | **`1,529`** (`1,498` alone) | **`1,391`** *(`47.2%` Core, no `ailang docs`)* |
| Untrained Gemma 4 12B (base) | Full `27k` | `$0` local | `48.0%` (`54.0%` ex-timeout) | `1,517` (`1,535` alone) | `1,564` *(19/23 non-timeout)* |
| Gemma 4 26B-A4B (open MoE) | Full `27k` | local/OR | `46%` | `1,503` (`1,518` alone) | `1,478` |
| DeepSeek V4 Flash (cloud) | Full `27k` | metered | `45%` | `1,439` | – |
| Ministral 3 14B | Full `27k` | local/OR | `33%` | `1,363` (`1,375` alone) | `1,299` |
| Untrained Gemma 4 12B (base) | **`2k` Compact** | `$0` local | `13.9%` (`10/72`) | `~1,217` | `1,217` (`13.9%` Core) |

---

## Swarm Complexity Routing Guide (By Problem ELO)

Because short-context (`16k`) decoding scales **`2.77x` at 4 concurrent streams (`162.6 tok/s`)** on a 128 GiB Mac Studio, AILANG 12B is designed as the **Tier-1 parallel worker** in a 3-tier swarm:

| Task Difficulty Band | Recommended Routing | Expected Reliability |
|---|---|---|
| **`<= 1,450` ELO** *(package cascades, `IMP010`/effect fixes, ADTs, unit tests, CLI/JSON adapters)* | **`1x` AILANG 12B parallel cell worker** (`4` concurrent workers @ `$0`) | **`85% – 100%`** |
| **`1,450 – 1,675` ELO** *(`<100`-LOC recursive algorithms, HOF pipelines, SSA passes, capability guards)* | **`2x` parallel AILANG 12B (`Best-of-2` + `ailang check && ailang test`)**, hard-escalate at `8` turns / `60s` | **`75% – 100%`** |
| **`1,675 – 2,200` ELO** *(stateful grammars, backtracking solvers, `>100`-LOC multi-rule string parsers)* | **Tier-2 Architect (`Qwen3.8 27B` / Cloud Flash)** — or decompose into `<70`-LOC pure helpers with inline `tests` for Tier 1 | Escalate / decompose |
| **`> 2,200` ELO** *(cross-package architecture, novel competitive-programming algorithms)* | **Tier-3 Frontier Coordinator** defines `export type`/`func` + `requires`/`ensures` contracts and fans cells out to AILANG 12B | Direct frontier |
{par_section}
---

## Training & Attribution

- **Base model:** [`google/gemma-4-12b-it`](https://huggingface.co/google/gemma-4-12b-it) (quantized 4-bit QLoRA training base via MLX, rank-32 LoRA across all linear layers, `131.1M` trainable parameters, fused with `preserve_multimodal.py` so vision and audio towers remain intact).
- **Training recipe:** Round 7.1 (`g2b`: `8,510` verified items, `30.48M` tokens, `100%` unified `<|channel>thought` + `<|tool_call>` rendering, same-family Gemma 4 context distillation, Z3 `ailang ai-check` counterexample repairs) followed by Round 7.2 (`g2c`: `1,037` on-policy `ft-compact-v1` RFT passes + whole-file `write` recovery episodes; best validation loss `0.304`).
- **Full engineering log, negative results, and field notes:** [ailang.sunholo.com/docs/finetuning](https://ailang.sunholo.com/docs/finetuning)
- **Attribution:** AILANG 12B is a model fine-tuned on AILANG code, based on Gemma 4 12B. Gemma is a trademark of Google LLC.
"""


def main():
    ap = argparse.ArgumentParser()
    ap.add_argument("--variant", choices=["bf16", "mlx-4bit"], required=True)
    ap.add_argument("--diag7-dir", default="")
    ap.add_argument("--par16k-json", default="")
    ap.add_argument("--out", required=True)
    args = ap.parse_args()

    diag7_summary = ""
    if args.diag7_dir and os.path.isdir(args.diag7_dir):
        import glob
        fs = sorted(glob.glob(os.path.join(args.diag7_dir, "agent", "*.json")))
        if len(fs) == 24:
            ok = sum(1 for f in fs if json.load(open(f)).get("stdout_ok"))
            diag7_summary = f" (`{ok}/24` on `v1.0.0` `M-DIAG-12B-ROUND7`)"

    card = build_card(args.variant, diag7_summary, args.par16k_json)
    os.makedirs(os.path.dirname(os.path.abspath(args.out)), exist_ok=True)
    with open(args.out, "w") as f:
        f.write(card)
    print(f"Wrote {args.out} ({len(card)} bytes)")


if __name__ == "__main__":
    main()
