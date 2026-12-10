---
title: OS / Local-model leaderboard
sidebar_position: 5
description: Open-source / locally-hosted model evals — cross-language (incl. JS & Go), cross-harness, and longitudinal trends, run continuously on a local rig at zero server cost.
reviewed: 2026-11-26
reviewBy: 2027-02-26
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

## AILANG 12B (`v1.0.0` fine-tune): short-prompt & parallel swarm benchmark

Alongside the zero-shot open-weight models above (which receive the full `27,000`-token AILANG teaching prompt on every request), we publish **AILANG 12B** — a fine-tune of Gemma 4 12B (Apache 2.0; *Gemma is a trademark of Google LLC*) trained to write and self-verify AILANG under a **`2,000`-token compact prompt (`13×` smaller)** using runtime `ailang docs` lookup, Z3 `ailang ai-check` contracts, and inline `tests [...]` tables:

- **Hugging Face (BF16 multimodal + LoRA + Modelfile):** [`Sunholo/ailang-gemma-4-12b`](https://huggingface.co/Sunholo/ailang-gemma-4-12b)
- **Hugging Face (Apple Silicon MLX — `11.4 GiB` fused for `32 GB+` Macs + `lora/` for `7.3 GiB` on `16–24 GB` Macs):** [`Sunholo/ailang-gemma-4-12b-mlx-4bit`](https://huggingface.co/Sunholo/ailang-gemma-4-12b-mlx-4bit)
- **Ollama Hub (`16k` ctx + `ft-compact-v1` preloaded):** [`marked/ailang-gemma-4-12b`](https://ollama.com/marked/ailang-gemma-4-12b) (`ollama run marked/ailang-gemma-4-12b`)
- **System prompt CLI:** `ailang prompt --version ft-compact-v1`

:::info Zero-leak evaluation rule
Because 57 repository benchmarks were part of AILANG 12B's training split, all public comparisons below hold out the **24 frozen evaluation benchmarks** (`12` Core + `12` Stretch, zero solutions or near-duplicates in training) and report them separately from the 50-benchmark Phase-0 panel.
:::

| Mode & Benchmark Panel (`AILANG 12B v1.0.0`, `2k` prompt) | Pass Rate | AILANG ELO | Speed / Token Efficiency vs Full-Prompt `27k` Base |
|---|---|---|---|
| **Agent Mode — Held-Out Core (`2 × 12 = 24` runs, `pi` lean)** | **`62.5%` (`15/24`)** · `83.3%` (`10/12` tasks across arms) | **`1,686` Agent ELO** *(beats `opencode` 35B MoE `1,625`)* | **`55.8s` overall median (`3.26×` faster)** · **`36.7s` pass median (`4.33×` faster)** · **`~10×` fewer tokens/run** |
| **Standard Mode — 23 Held-Out Only (`69` trials, no `ailang docs`)** | **`47.2%` Held-Out Core** (`3.4×` untrained `2k` base `13.9%`) | **`1,391` Standard ELO** *(+174 ELO over `2k` base `1,217`; beats `27k`-prompt Ministral 14B/8B & Qwen 9B)* | `~5–8×` fewer output tokens (`0%` thought-channel stalls) |
| **Standard Mode — All 50 Phase-0 Benchmarks (`150` trials)** | **`48.7%`** (`53.3%` ex-timeout) | **`1,529` Joint ELO** *(`1,498` alone)* | Matches untrained Gemma 4 12B + full `27k` prompt (`1,517` joint / `1,535` alone, `48%`) at `1/13th` prompt size |

### Parallel `16k`-context scaling for multi-package swarms (`M4 Max 128 GB` & `24 GB` laptops)

Shrinking the prompt `27k → 2k` fits agent episodes inside a **`16,384`-token context ceiling**, dropping Ollama's GPU memory pool from `78 GB` (`131k` single stream) to **`13 GB` cold / `29 GB` under `4`-stream concurrent load**:

| Concurrent Ollama Streams (`16k` ctx) | End-to-End `/api/chat` `tok/s` | Throughput Gain | Mean Stream Latency | Hardware Fit |
|---|---|---|---|---|
| `N = 1` *(M4 Max `546 GB/s`)* | `23.6 tok/s` *(Base M2 `24 GB` `4-bit+lora/`: `~5.2–6.8 tok/s` decode, `~30–38 tok/s` prefill)* | `1.00×` | `15.7s` | **`16–24 GB` laptop (`7.3 GiB` `4-bit + lora/`, `7.4–8.9 GB` RAM)** · **`32 GB+` Mac (`11.4 GiB` fused MLX / `12 GB` Ollama `mxfp8`)** |
| `N = 2` *(`Best-of-2` verified: `+12.5pp` in `43.2s`/task)* | **`54.3 tok/s`** | **`2.30×`** | **`13.0s`** | `32 GB+` unified memory (`M-Pro/Max`) |
| `N = 4` *(`6–8` live `ailang pkg` module agents)* | **`76.2 tok/s`** | **`3.23×`** | **`17.4s`** | **`128 GB` Studio co-resident with hot `27B` Architect** (`29 GB` + `~42 GB` = `~71 GB` total) |
| `N = 8` *(raw `mlx-lm` bandwidth ceiling)* | **`~178 tok/s` decode** | **`~3.5×`** | `~2.6×` | **`128 GB` Studio pure `12B` swarm** (`12–16` simultaneous `ailang pkg claim` module agents in `~48 GB`) |

**Swarm routing rule by benchmark ELO:** Route **`≤ 1,450` ELO** tasks (package cascades, `IMP010`/effect fixes, ADTs, unit tests) to `1×` AILANG 12B worker; route **`1,450 – 1,675` ELO** `<100`-LOC recursive/pipeline modules to `2×` parallel AILANG 12B (`Best-of-2` + `ailang check && ailang test`) with a **`60s` / `8`-turn fast-escalation cutoff** to a `27B+` or frontier Architect for `> 1,700` ELO tasks.

