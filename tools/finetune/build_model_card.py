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
        "Mixed 8-bit/4-bit Apple Silicon MLX weights (`11.4 GiB` for `32 GB+` Macs, `mlx-lm >= 0.32.2`: 8-bit LoRA-fused linear layers + 4-bit embeddings + multimodal vision/audio towers, `enable_thinking=true` default in `chat_template.jinja`) plus the `525 MB` BF16 `lora/` adapter (`7.3 GiB` total with `mlx-community/gemma-4-12b-it-4bit` for `16–24 GB` Macs) and `ft-compact-v1.md`."
        if is_mlx
        else "Full-precision BF16 fused safetensors (with vision/audio towers preserved and `enable_thinking=true` default in `chat_template.jinja`) plus the `525 MB` rank-32 LoRA adapter under `lora/`, `ft-compact-v1.md`, and the production Ollama `Modelfile`."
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

# AILANG 12B (`v1.1.0`)

**AILANG 12B is a model fine-tuned on [AILANG](https://ailang.sunholo.com) code, based on Gemma 4 12B.**

> *Gemma is a trademark of Google LLC.*

- **Release:** `v1.1.0` (Round 8 `g2d` dual-harness `Motoko` + `pi` + 4-bit `nvfp4` speed release; `v1.0.0` remains permanently pinned at tag `v1.0.0`)
- **Repository:** `{repo_slug}` ({format_note})
- **Ollama Hub:**
  - [`ollama run marked/ailang-gemma-4-12b`](https://ollama.com/marked/ailang-gemma-4-12b) (`:latest` / `:v1.1.0`, `12 GB` `-q mxfp8` quality default — **`75.0%` Held-Out Core**)
  - [`ollama run marked/ailang-gemma-4-12b:nvfp4`](https://ollama.com/marked/ailang-gemma-4-12b) (`:nvfp4` / `:v1.1.0-nvfp4`, **`8.0 GB` `-q nvfp4` 4-bit** — **`+45.7%` faster decode (`48.9 tok/s`)**, fits `16–24 GB` Macs)
  - `marked/ailang-gemma-4-12b:v1.0.0` (immutable `v1.0.0` archive)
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

### 1. Hardware Sizing Guide (Choose the Right Variant)

| Hardware Tier | Recommended Variant | Peak RAM | Measured Single-Stream / Swarm Speed |
|---|---|---|---|
| **`16–24 GB` Apple Silicon Laptop** *(e.g. Base M2/M3/M4)* | **Ollama `marked/ailang-gemma-4-12b:nvfp4`** (`8.0 GB` FP4 4-bit) **or** **`mlx-community/gemma-4-12b-it-4bit` + `./lora`** (`7.3 GiB`) | **`7.4–9.5 GB`** *(zero swap)* | Base M2 (`100 GB/s`): `~5.2–9.5 tok/s` decode · M4 Max (`nvfp4`): **`48.9 tok/s` decode (`21.0s` pass median)** |
| **`32 GB+` Mac / Linux GPU (`>=16 GB` VRAM)** | **Ollama `marked/ailang-gemma-4-12b`** (`:v1.1.0` `-q mxfp8`) or **`Sunholo/ailang-gemma-4-12b-mlx-4bit`** (`11.4 GiB` fused) | `12–15 GB` *(swaps on 24 GB desktop)* | `1–2x` streams (`~25–34 tok/s`/stream; **`75.0%` Held-Out Core in Motoko `ollama_12b`**) |
| **`64–128 GB` Mac Studio** *(e.g. M4 Max `546 GB/s`)* | **Ollama `marked/ailang-gemma-4-12b` (`NUM_PARALLEL=4..8`)** (`:v1.1.0` quality or `:nvfp4` fast draft) | `~29–45 GB` (`4–8x 16k` ctx) | `33.5 tok/s` (`mxfp8`) / **`48.9 tok/s` (`nvfp4`)** `1x` · **`76–178 tok/s` aggregate (`4–8x` swarm)** |

> **Critical — Thinking Mode (`enable_thinking: true`) Required:** AILANG 12B was trained 100% with Gemma 4 thinking mode active (`<|think|>` + `<|channel>thought ... <channel|>`). Both `Sunholo/ailang-gemma-4-12b*` repos set `enable_thinking = true` by default in `chat_template.jinja`. When loading `mlx-community/gemma-4-12b-it-4bit` + `--adapter-path ./lora` (whose base `chat_template.jinja` defaults `enable_thinking` to `false`), **always pass `--chat-template-args '{{"enable_thinking": true}}'`** — running with thinking disabled omits `<|think|>` and pushes the model out of distribution.

### 2. Ollama (`16–24 GB` via `:nvfp4` or `32 GB+` via `:latest` / `:v1.1.0`)

The Ollama images bake in `PARAMETER num_ctx 16384`, `temperature 1`, `top_k 64`, `top_p 0.95`, thinking mode ON, and the `2k`-token `ft-compact-v1` system prompt:

```bash
# 32 GB+ Mac / >=16 GB GPU (12 GB -q mxfp8 quality default):
ollama run marked/ailang-gemma-4-12b "Write an AILANG module with a pure mergeSort(xs: [int]) -> [int] function and print mergeSort([38, 27, 43, 3, 9, 82, 10])."

# 16–24 GB Mac laptop or fast-draft worker (8.0 GB -q nvfp4 4-bit, +45.7% faster decode):
ollama run marked/ailang-gemma-4-12b:nvfp4 "Write an AILANG module with a pure mergeSort(xs: [int]) -> [int] function and print mergeSort([38, 27, 43, 3, 9, 82, 10])."
```

For **4-worker parallel agent swarms** on `64–128 GB` Apple Silicon (`~2.77x` aggregate token throughput in `~29–45 GB` unified memory):

```bash
OLLAMA_NUM_PARALLEL=4 OLLAMA_CONTEXT_LENGTH=16384 OLLAMA_FLASH_ATTENTION=1 ollama serve
```

### 3. Apple Silicon MLX (`mlx-lm >= 0.32.2`)

> **Download Tip:** If Hugging Face's Xet CDN (`cas-server.xethub.hf.co`) stalls on `hf download`, prefix commands with **`HF_HUB_DISABLE_XET=1`**.

**`16–24 GB` Macs — Pure 4-Bit Base + BF16 LoRA (`7.4–8.9 GB` Peak Metal RAM, KV-Cached Server):**
```bash
pip install "mlx-lm>=0.32.2" "huggingface_hub>=0.25"
HF_HUB_DISABLE_XET=1 hf download Sunholo/ailang-gemma-4-12b-mlx-4bit \\
  --include "lora/*" "ft-compact-v1.md" --local-dir ./ailang-12b-lora

# Start persistent local OpenAI-compatible server with KV prompt cache & thinking ON:
mlx_lm.server \\
  --model mlx-community/gemma-4-12b-it-4bit \\
  --adapter-path ./ailang-12b-lora/lora \\
  --chat-template-args '{{"enable_thinking": true}}' \\
  --port 8080
```

**`32 GB+` Macs — Single-Folder Fused Mixed `8-bit/4-bit` MLX (`11.4 GiB`, `enable_thinking` ON by default):**
```bash
HF_HUB_DISABLE_XET=1 mlx_lm.server \\
  --model Sunholo/ailang-gemma-4-12b-mlx-4bit \\
  --chat-template-args '{{"enable_thinking": true}}' \\
  --port 8080
```

### 4. Driving from Agent Harnesses (`motoko`, `pi`, `ailang`)

- **Export the compact `2,000`-token system prompt (`ft-compact-v1.md` is also bundled in this repo):**
  ```bash
  ailang prompt --version ft-compact-v1 > ft-compact-v1.md
  ```
- **Recommended primary harness — `motoko` (`--profile ollama_12b`):** Provides `16k`-aware `compaction_ai` (`55%` threshold), byte-static prefix caching (`72–94%` KV cache hit rate), inline `ailang check` inside `WriteFile`/`EditFile`, and `SolverJudge` exit verification (`75.0%` `pass@1` / `83.3%` `pass@2` on Held-Out Core, `0.00%` dropped tool calls).
- **Lightweight CLI alternative — `pi` coding agent:** `pi` replaces the Ollama Modelfile's baked-in `SYSTEM` prompt with its own harness prompt, so append `ft-compact-v1.md` explicitly (and optionally load `tools/pi-extensions/eval-ailang-12b.ts`):
  ```bash
  pi --append-system-prompt ft-compact-v1.md --no-skills --no-extensions
  ```

---

## Measured Benchmarks & ELO Placement

All benchmarks are compiler-, runtime-, and exact-stdout-verified (`compile_ok && runtime_ok && stdout_ok`), with **24 benchmarks strictly held out** (zero solutions, near-duplicates, or synthetic episodes in training).

### Held-Out Core Agent Suite (`2 x 12 = 24` runs on `AILANG v1.0.0`)

| Model, Harness & Prompt | Prompt Size | Core `pass@1` (`pass@2`) | Median Wall-Clock (All) | Median Wall-Clock (Passes) | Dropped Tool Calls | Website Agent ELO |
|---|---|---|---|---|---|---|
| Untrained Gemma 4 12B + Compact (`pi` control) | `2k` tok | `58.3%` (`1` trial) | – | – | – | `1,607` |
| AILANG 12B (`v1.0.0`, `g2c`) + `pi` lean + Compact | `2k` tok | `62.5%` (`15/24`) · `66.7%` (`8/12`){diag7_summary} | `55.8s` (`3.26x` faster) | `36.7s` (`4.33x` faster) | `<0.5%` | `1,686` |
| **AILANG 12B (`v1.1.0`, `g2d` `mxfp8`) + `motoko ollama_12b` + Compact** | **`2k` tok** | **`75.0%` (`18/24`) · `83.3%` (`10/12`)** | **`53.7s` (`3.39x` faster)** | **`42.4s` (`3.75x` faster)** | **`0.00%` (`0/282`)** | **`~1,860`** *(matches `27k` full prompt!)* |
| **AILANG 12B (`v1.1.0`, `g2d` `nvfp4` `8 GB` 4-bit) + `motoko ollama_12b`** | **`2k` tok** | `41.7%` (`5/12` speed arm) | `115.4s` | **`21.0s` (`7.57x` faster)** | `0.00%` | Laptop / fast-draft tier (`48.9 tok/s`) |
| AILANG 12B (`v1.1.0`, `g2d` `mxfp8`) + `pi` + `eval-ailang-12b.ts` | `2k` tok | `58.3%` (`14/24`) · `66.7%` (`8/12`) | **`34.6s` (`5.25x` faster)** | **`31.3s` (`5.08x` faster)** | `<0.5%` | Lightweight CLI tier |
| Untrained Gemma 4 12B + Full Teaching Prompt | `27k` tok | `75.0%` (`18/24`) | `181.8s` (`1.00x`) | `159.0s` (`1.00x`) | – | `1,861` |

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
- **Training recipe:** Round 7.1 (`g2b`: `8,510` verified items, `30.48M` tokens, `100%` unified `<|channel>thought` + `<|tool_call>` rendering, same-family Gemma 4 context distillation, Z3 `ailang ai-check` counterexample repairs) → Round 7.2 (`v1.0.0` `g2c`: `1,037` on-policy `ft-compact-v1` RFT passes + whole-file `write` recovery) → Round 8 (`v1.1.0` `g2d`: `836` dual-harness `Motoko ollama_12b` + `ailang_only` + `pi` lean + Z3/language replay items warm-started from `g2b`; `val_loss` `0.368` best, `0.00%` dropped tool calls across `282` Held-Out Core agent turns).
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
