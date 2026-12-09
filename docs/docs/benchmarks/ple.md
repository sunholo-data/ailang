---
sidebar_position: 3
title: "PLE-Bench (Long-Horizon Engineering)"
sidebar_label: "PLE-Bench (Long-Horizon)"
description: "Like-for-like on DeepSeek-V4.1-Flash, AILANG scores 2.49× published CLI harnesses (0.229 vs 0.092) while running 4.4× cheaper ($0.68 vs $3.01) and 2.2× quicker (101m vs 219m) on Physical-Engineering's Last Exam (PLE-Bench, arXiv:2610.30537)."
reviewed: 2026-12-09
reviewBy: 2027-03-09
hide_title: true
hide_table_of_contents: true
---

import {
  PleHero,
  PleSameModelComparison,
  PleRealWorldAnatomy,
  PleArchitectureDiagram,
  PleWhyDiagram,
  PleProjectPackages,
  PleContactCta,
  PleLanguageAblationDetails,
} from '@site/src/components/ThirdPartyBenchmarks/PleCharts';
import { BenchNav } from '@site/src/components/ThirdPartyBenchmarks/Explainers';

<PleHero />

## Like-for-like results on the same model {#results}

Holding the foundation model fixed on **[PLE-Bench](https://ple-bench.com)** leaderboard model **`DeepSeek-V4.1-Flash`** ([arXiv:2610.30537](https://arxiv.org/abs/2610.30537)), our verified AILANG harness beat every published CLI harness and DeepSeek's own native `dsh` simultaneously on **accuracy (`2.49×`), API token cost (`4.4×` cheaper), and runtime (`2.2×` quicker)**:

<PleSameModelComparison />

| Harness (`DeepSeek-V4.1-Flash` — identical model) | 3-Discipline Mean | Structural | Civil | Mechanical | Cost / task | Runtime / task | Like-for-like vs AILANG |
|---|---:|---:|---:|---:|---:|---:|---|
| **AILANG + Parse + World (ours)** | **`0.229`** (**#1**) | **`0.182`** | **`0.320`** | **`0.186`** | **`$0.68`** | **`101 min`** | **`114` proved contracts · `93%` prompt cache** |
| `opencode` (#1 published CLI) | `0.190` | `0.123` | **`0.327`** | `0.119` | `$3.00` | `172 min` | AILANG **`+20.8%` score · `4.4×` cheaper · `1.7×` quicker** |
| `pi` (#2 published CLI) | `0.185` | `0.114` | `0.263` | `0.178` | `$4.07` | `160 min` | AILANG **`+23.8%` score · `6.0×` cheaper · `1.6×` quicker** |
| `dsh` (DeepSeek native harness) | `0.131` | `0.021` | `0.262` | `0.109` | `$5.12` | `243 min` | AILANG **`+75.3%` score · `7.5×` cheaper · `2.4×` quicker** |
| `claude-code` | `0.095` | `0.000` | `0.198` | `0.086` | `$3.71` | `231 min` | AILANG **`2.42×` score · `5.5×` cheaper · `2.3×` quicker** |
| `agy` / `codex` / `hermes` / `openhands` | `0.035–0.064` | `0.000–0.016` | `0.074–0.129` | `0.007–0.063` | `$2.00–$3.50` | `201–314 min` | AILANG **`3.6–6.6×` score · `2.9–5.1×` cheaper · `2.0–3.1×` quicker** |
| **7 published CLI harnesses (average)** | **`0.092`** | `0.036` | `0.181` | `0.072` | **`$3.01`** | **`219 min`** | AILANG **`2.49×` score · `4.4×` cheaper · `2.2×` quicker** |

---

## How Parse, the AILANG harness, and World work together {#how-it-works}

Rather than prompting a generic CLI loop to "be careful", the **agent harness itself is written in AILANG**, combining **[AILANG Parse](https://www.sunholo.com/ailang-parse/)** for deterministic CAD/document extraction, **AILANG** contract verification to prove engineering invariants before generating files, and **AILANG World** to sandbox and audit every tool call:

<PleArchitectureDiagram />

<PleWhyDiagram />

---

## What was briefed and what was produced {#briefs-and-deliverables}

Each task hands the agent a real-world engineering folder — complete with multi-discipline AutoCAD `.dxf` plans, hourly weather tables, and outdated revision traps — and grades the finished `submission.zip` package blind at the end of the run:

<PleRealWorldAnatomy />

<PleProjectPackages />

<PleContactCta />

---

## Scope, language ablation, and references {#language-ablation}

- **Benchmark scope:** Evaluated like-for-like on `DeepSeek-V4.1-Flash` across 3 Co-Authored tasks (`N = 1` per cell, `90-minute` cap, `$0.49–$0.84` API token cost, `99–105` minutes actual runtime, `114` proved contracts) spanning Structural, Civil, and Mechanical from PLE-Bench's 29 public dev tasks, compared against published discipline scores, token costs, and runtimes across all 7 CLI harnesses and DeepSeek's native `dsh` on [ple-bench.com/leaderboard](https://ple-bench.com/leaderboard?set=dev). Multi-run replicates and full 29-task frontier evaluations on `Gemini 4 Neon` are underway; all runs follow strict blind grading on Cloud Build with zero dataset content in git.
- **Citation:** Google Research & Stanford University, *PLE: Physical-Engineering's Last Exam*, [arXiv:2610.30537](https://arxiv.org/abs/2610.30537) (Oct 2026) · [ple-bench.com](https://ple-bench.com) · [← Back to Third-Party Benchmarks](./third-party).

<PleLanguageAblationDetails />

<BenchNav current="ple" title="The other third-party benchmarks" />
