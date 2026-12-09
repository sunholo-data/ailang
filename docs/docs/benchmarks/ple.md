---
sidebar_position: 3
title: "PLE-Bench (Long-Horizon Engineering)"
sidebar_label: "PLE-Bench (Long-Horizon)"
description: "AILANG scores 2.49× published CLI harnesses on DeepSeek-V4.1-Flash (#1 of 9 harnesses: 0.229 vs 0.092 CLI mean, +75.3% over native dsh, +20.8% over #1 opencode) at 4–7× lower cost on Physical-Engineering's Last Exam (PLE-Bench, arXiv:2610.30537)."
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

## Head-to-head results on the same model {#results}

Holding the foundation model fixed on **[PLE-Bench](https://ple-bench.com)** leaderboard model **`DeepSeek-V4.1-Flash`** ([arXiv:2610.30537](https://arxiv.org/abs/2610.30537)), our verified AILANG harness (`90-minute` cap) averaged **`0.229`** across Structural, Civil, and Mechanical (`114` proved contracts, `$0.68`/task) — **ranking #1 across all 9 harnesses, `2.49×` the 7-CLI average (`0.092`), `+75.3%` over DeepSeek's own native `dsh` harness (`0.131`), and `+20.8%` over #1 published CLI `opencode` (`0.190`)** at 4–7× lower token cost and half the runtime:

<PleSameModelComparison />

| Discipline & task (`DeepSeek-V4.1-Flash`) | AILANG harness (90m cap) | Proved contracts | 7-CLI published avg (6h cap) | DeepSeek native `dsh` | Best published CLI | Same-model lift |
|---|---:|---:|---:|---:|---:|---|
| **Structural** (`seismic-diaphragm-shear`) | **`0.1815`** (`0.193` peak) | `32` | `0.036` *(4 of 7 CLIs = `0.000`)* | `0.021` | `0.123` (`opencode`) | **`5.04×` CLI avg · `+47.6%` vs #1 CLI** |
| **Civil** (`frame-extension-method`) | **`0.3200`** | `47` | `0.181` | `0.262` | `0.327` (`opencode`) | **`1.77×` CLI avg · `+22.1%` vs `dsh`** |
| **Mechanical** (`heat-rejection-life-cycle-cost`) | **`0.1857`** | `35` | `0.072` | `0.109` | `0.178` (`pi`) | **`2.58×` CLI avg · `+4.3%` vs #1 CLI · `+70.4%` vs `dsh`** |
| **3-discipline mean** | **`0.2291` (#1 of 9)** | **`114` total** | **`0.092`** (`$3.01` · `219m`) | **`0.131`** (`$5.12` · `243m`) | **`0.190`** (`opencode`, `$3.00`) | **`2.49×` CLI avg · `+75.3%` vs `dsh` · `+20.8%` vs #1** |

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

- **Benchmark scope:** Evaluated on 3 Co-Authored tasks (`N = 1` per cell, `90-minute` cap, `$0.49–$0.84` API token cost, `114` proved contracts) spanning Structural, Civil, and Mechanical from PLE-Bench's 29 public dev tasks on `DeepSeek-V4.1-Flash`, compared against published 6-hour-cap discipline averages across all 7 CLI harnesses and DeepSeek's native `dsh` on [ple-bench.com/leaderboard](https://ple-bench.com/leaderboard?set=dev). Multi-run replicates and full 29-task frontier evaluations on `Gemini 4 Neon` are underway; all runs follow strict blind grading on Cloud Build with zero dataset content in git.
- **Citation:** Google Research & Stanford University, *PLE: Physical-Engineering's Last Exam*, [arXiv:2610.30537](https://arxiv.org/abs/2610.30537) (Oct 2026) · [ple-bench.com](https://ple-bench.com) · [← Back to Third-Party Benchmarks](./third-party).

<PleLanguageAblationDetails />

<BenchNav current="ple" title="The other third-party benchmarks" />
