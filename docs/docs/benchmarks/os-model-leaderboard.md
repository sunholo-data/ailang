---
title: OS / Local-model leaderboard
sidebar_position: 5
description: Open-source / locally-hosted model evals — cross-language (incl. JS & Go), cross-harness, and longitudinal trends, run continuously on a local rig at zero server cost.
reviewed: 2026-12-23
reviewBy: 2027-03-23
---

import OSLocalLeaderboard from '@site/src/components/OSLocalLeaderboard';
import OSReleaseTrend from '@site/src/components/OSReleaseTrend';

# OS / Local-model leaderboard

Pass-rate and trend data for the **open-source, locally-hosted models** that AILANG's eval rig
runs continuously on dedicated hardware (opencode + local Ollama on a 128 GB Apple-silicon rig).

This is the home for the **cross-language** and **cross-harness** comparison: the cloud
leaderboards ([Model Leaderboard](/docs/benchmarks/performance), [ELO](/docs/benchmarks/elo))
cover **AILANG + Python**, while the multi-language story (**JavaScript, Go**) and the
**harness** comparison (opencode / claude / codex / pi) live here — because running N-trial,
multi-language sweeps on pay-per-token cloud APIs is expensive, and the local rig does it for
**zero server cost**.

:::note Which columns you'll see
The rig runs **AILANG to full coverage first** for each release, then hands its remaining time to
the cross-language (Python / JavaScript / Go) sweep. So early in a release cycle the table below
is AILANG-only with a low `cov` count, and the other language columns appear once the AILANG lap
completes. A low `cov` means the rate is a **partial sample of the release**, not a final score.
:::

## Why a separate section

Pay-per-token cloud APIs make N-trial evaluation expensive — you usually see "one shot, one
model, one benchmark." Running on the local rig lets the project publish, **at no per-token cost**:

- **N≥3 trials per (model, benchmark)** so variance is visible, not hidden behind a single roll.
- **Cross-language** — the same benchmark in AILANG, Python, JavaScript, and Go.
- **Cross-harness** — the same model through different agentic CLIs.
- **Longitudinal trend deltas across releases** — same benchmark + model, last release vs. this.

The numbers feed the language-design feedback loop: a benchmark that fails persistently across N
trials becomes a candidate for a stdlib/prompt/syntax fix, then re-measured at the next release.

## How the data is published

Local-rig rotations are published as **static data** (no live server) via `ailang eval-publish`,
which walks a rotation directory for `summary.json` files (produced by `make eval-smoke … --trials N`),
merges per `(benchmark, model, lang)`, and emits a per-release snapshot with an optional
trend-delta section vs. the previous release:

```bash
ailang eval-publish <version> \
  --rotation eval_results/rotation/<date> \
  --prev     eval_results/rotation/<prev-date> \
  --prev-tag <prev-version>
```

See [the local-Ollama evaluation runbook](https://github.com/sunholo-data/ailang/blob/dev/docs/internal/runbooks/local-ollama.md) for how the rotation
directories get populated.

## Current data (latest release)

<OSLocalLeaderboard />

The headline version is the **AILANG release the runs executed against** (results are banked
per-version on the rig, so rows never mix releases); the `rolling-YYYYMMDD` tag is just the
rotation snapshot that published them. The table populates from
`/benchmarks/os/latest.json`. Cloud AILANG-vs-Python leaderboards are on the
[Model Leaderboard](/docs/benchmarks/performance) and [ELO Ratings](/docs/benchmarks/elo) pages.

How to read it:

- **`cov`** — distinct benchmarks run so far, of the most any model has run. Rows below half that
  are **provisional** (italic, dimmed): a partial sample of the release whose rate will move as the
  rotation fills in. Coverage comes from the ratings block of `/benchmarks/latest.json`.
- **`N=3 trials`** in the header is trials *per benchmark*, not the number of benchmarks — `cov` is
  the sample size to judge the rate by.
- **Tier columns** (`core` / `stretch` / `frontier`) break the headline rate down by difficulty, so
  a blended number can't hide a tier sitting at 0%. `—` means that tier wasn't run in this rotation;
  `0%` means it ran and nothing passed.

## Evolution across releases

How each AILANG release changed local-model performance, from the per-release snapshots in
`/benchmarks/os/history.json`:

<OSReleaseTrend />

Two things to keep in mind when reading release-over-release change:

- **Compare within a tier, not the overall number.** Rotations differ in which tiers they
  covered and how many trials they ran (the coverage line under the chart shows both), so the
  overall pass rate moves with the *mix* of benchmarks, not just model performance.
- **The AILANG − Python gap is the language-improvement metric.** Python runs as a control on
  the same model, harness and benchmarks; if AILANG fixes are landing, the gap closes toward
  0pp independent of how strong the underlying model is.

The same per-release local data also appears as the "Local agent" lines on the
[Model Leaderboard](/docs/benchmarks/performance) trend charts, alongside the cloud models.

---

## AILANG 12B (`v1.1.0` fine-tune) & Tier-2 Stock `Qwen4 35B-A3B`: local swarm benchmarks

Alongside the zero-shot open-weight rotation above, we publish **AILANG 12B (`v1.1.0`)** — a fine-tune of Gemma 4 12B (Apache 2.0; *Gemma is a trademark of Google LLC*) trained to write and self-verify AILANG under a **`2,000`-token compact prompt (`13×` smaller)** using runtime `ailang docs` lookup, Z3 `ailang ai-check` contracts, and inline `tests [...]` tables:

- **Hugging Face (BF16 multimodal + LoRA + Modelfile):** [`Sunholo/ailang-gemma-4-12b`](https://huggingface.co/Sunholo/ailang-gemma-4-12b)
- **Hugging Face (Apple Silicon MLX — `11.4 GiB` fused for `32 GB+` Macs + `lora/` for `7.3 GiB` on `16–24 GB` Macs):** [`Sunholo/ailang-gemma-4-12b-mlx-4bit`](https://huggingface.co/Sunholo/ailang-gemma-4-12b-mlx-4bit)
- **Ollama Hub (`:v1.1.0` `mxfp8` + `:nvfp4`, `16k` ctx + `ft-compact-v1` preloaded):** [`marked/ailang-gemma-4-12b`](https://ollama.com/marked/ailang-gemma-4-12b) (`ollama run marked/ailang-gemma-4-12b`)
- **System prompt CLI:** `ailang prompt --version ft-compact-v1`

:::info Zero-leak evaluation & release rule
Because 57 repository benchmarks were part of our training split, all fine-tune comparisons hold out the **24 frozen evaluation benchmarks** (`12` Core + `12` Stretch, zero solutions or near-duplicates in training), and **we only publish fine-tuned weights when they beat the untrained base model** (`D-FT-K`). On Tier-2 `Qwen4-35B-A3B`, untrained stock `qwen4:35b-a3b` (`Q4_K_M`, `Ollama >= 0.40.21`) scored **`21/24` (`87.5%`, `2,270` Agent ELO)** — outperforming three LoRA SFT rounds (`v1` `13/24`, `v2` `15/24`, `v3` `16/24`), so SFT weights were parked and stock `qwen4:35b-a3b` is recommended directly ([full 3-round study](/docs/finetuning/qwen4-35b-a3b)).
:::

| Mode & Benchmark Panel (Zero-Leak Held-Out unless noted) | Pass Rate | AILANG ELO | Speed / Footprint on M4 Max (`128 GB` NVMe) |
|---|---|---|---|
| **`AILANG 12B v1.1.0` (`g2d` `mxfp8`, `2k` prompt) — Held-Out Core (`2 × 12` Motoko `ollama_12b`)** | **`75.0%` (`18/24`)** · `83.3%` (`10/12` `pass@2`) | Matches `27k` base (`75.0%`) at `1/13th` prompt | **`42.4s` pass median (`3.75×` faster than `27k` base)** · `12 GB` (`:nvfp4`: `8 GB`, `48.9 tok/s`) |
| **`AILANG 12B v1.0.0` (`g2c`, `2k` prompt) — Held-Out Core (`2 × 12` `pi` lean)** | **`62.5%` (`15/24`)** · `83.3%` (`10/12` tasks) | **`1,686` Agent ELO** | **`36.7s` pass median (`4.33×` faster)** · `~10×` fewer tokens/run |
| **`AILANG 12B v1.0.0` (`2k` prompt) — Standard Mode (23 Held-Out / All 50 Phase-0)** | **`47.2%` Core** (`3.4×` `2k` base) / **`48.7%` All-50** | **`1,391` Held-Out** / **`1,529` Joint ELO** | `~5–8×` fewer output tokens (`0%` thought-channel stalls) |
| **Stock `qwen4:35b-a3b` (`Q4_K_M`, untrained) — Held-Out 24 Motoko (`31k` / `2k` prompt)** | **`87.5%` (`21/24`)** under *both* `31k` & `2k` (`12/12` Core @ `2k`) | **`2,270` ELO (`31k`)** / **`1,945` ELO (`2k`)** | **`84.6 tok/s` 1-stream · `104.1 tok/s` (`4×128k`) in `23 GB` VRAM** (`35.8m` suite @ `31k`) |

### Parallel `16k`-context scaling for multi-package swarms (`M4 Max 128 GB` & `24 GB` laptops)

Shrinking the prompt `27k → 2k` fits agent episodes inside a **`16,384`-token context ceiling**, dropping Ollama's GPU memory pool from `78 GB` (`131k` single stream) to **`13 GB` cold / `29 GB` under `4`-stream concurrent load**:

| Concurrent Ollama Streams (`16k` ctx) | End-to-End `/api/chat` `tok/s` | Throughput Gain | Mean Stream Latency | Hardware Fit |
|---|---|---|---|---|
| `N = 1` *(M4 Max `546 GB/s`)* | `23.6 tok/s` *(Base M2 `24 GB` `4-bit+lora/`: `~5.2–6.8 tok/s` decode, `~30–38 tok/s` prefill)* | `1.00×` | `15.7s` | **`16–24 GB` laptop (`7.3 GiB` `4-bit + lora/`, `7.4–8.9 GB` RAM)** · **`32 GB+` Mac (`11.4 GiB` fused MLX / `12 GB` Ollama `mxfp8`)** |
| `N = 2` *(`Best-of-2` verified: `+12.5pp` in `43.2s`/task)* | **`54.3 tok/s`** | **`2.30×`** | **`13.0s`** | `32 GB+` unified memory (`M-Pro/Max`) |
| `N = 4` *(`6–8` live `ailang pkg` module agents)* | **`76.2 tok/s`** | **`3.23×`** | **`17.4s`** | **`128 GB` Studio co-resident with hot `27B` Architect** (`29 GB` + `~42 GB` = `~71 GB` total) |
| `N = 8` *(raw `mlx-lm` bandwidth ceiling)* | **`~178 tok/s` decode** | **`~3.5×`** | `~2.6×` | **`128 GB` Studio pure `12B` swarm** (`12–16` simultaneous `ailang pkg claim` module agents in `~48 GB`) |

**Swarm routing rule by benchmark ELO:** Route **`≤ 1,450` ELO** tasks (package cascades, `IMP010`/effect fixes, ADTs, unit tests) to `1×` AILANG 12B worker; route **`1,450 – 1,675` ELO** `<100`-LOC recursive/pipeline modules to `2×` parallel AILANG 12B (`Best-of-2` + `ailang check && ailang test`) with a **`60s` / `8`-turn fast-escalation cutoff** to a `27B+` or frontier Architect for `> 1,700` ELO tasks.

