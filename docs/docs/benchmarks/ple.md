---
sidebar_position: 3
title: "PLE-Bench (Long-Horizon Engineering)"
sidebar_label: "PLE-Bench (Long-Horizon)"
description: "AILANG scores 2.39× published CLI harnesses on DeepSeek-V4.1-Flash (+68% over native dsh) and beats Python 3-for-3 (+39.0%) on Physical-Engineering's Last Exam (PLE-Bench, arXiv:2610.30537)."
reviewed: 2026-12-09
reviewBy: 2027-03-09
hide_title: true
hide_table_of_contents: true
---

import PleCharts, {
  PleHero,
  PleSameModelComparison,
  PleLeaderboardContext,
  PleRealWorldAnatomy,
  PleArchitectureDiagram,
  PleWhyDiagram,
  PleProjectPackages,
  PleCostProjector,
  PleContactCta,
} from '@site/src/components/ThirdPartyBenchmarks/PleCharts';
import { BenchNav } from '@site/src/components/ThirdPartyBenchmarks/Explainers';

<PleHero />

## Head-to-head results vs Python and the published leaderboard {#results-vs-python}

We ran two controlled comparisons on **[PLE-Bench](https://ple-bench.com)** ([arXiv:2610.30537](https://arxiv.org/abs/2610.30537)):
1. **Same-model leaderboard comparison (`DeepSeek-V4.1-Flash`):** holding the foundation model fixed on one of PLE-Bench's published leaderboard models (`90-min` cap vs `6-hr` published cap), our AILANG harness averaged **`0.220`** across Structural, Civil, and Mechanical (`101` proved contracts, `$0.67`/task) — **beating all 7 published CLI harnesses (`2.39×` their `0.092` 3-discipline mean, `+15.8%` over #1 `opencode 0.190`) and DeepSeek's own native `dsh` harness (`0.131`, `+68.0%`, 3-for-3 discipline wins)** at 4–7× lower token cost.
2. **Controlled language isolation (`GLM 5.3 Flash`):** holding the harness, `1-hour` cap, and turn count (`~175` turns) identical, modeling and verifying engineering calculations in **AILANG** beat **Python** 3-for-3 (**`+39.0%`**, `0.214` vs `0.154` for `$0.74`/task — matching `$13–$19` full `GLM 5.2` leaderboard scores).

<PleSameModelComparison />

| Discipline & task (`DeepSeek-V4.1-Flash`) | AILANG harness (90m cap) | Proved contracts | 7-CLI published avg (6h cap) | DeepSeek native `dsh` | Best published CLI | Same-model lift |
|---|---:|---:|---:|---:|---:|---|
| **Structural** (`seismic-diaphragm-shear`) | **`0.1815`** (`0.193` peak) | `32` | `0.036` *(4 of 7 CLIs = `0.000`)* | `0.021` | `0.123` (`opencode`) | **`5.04×` CLI avg · `+47.6%` vs #1 CLI** |
| **Civil** (`frame-extension-method`) | **`0.3200`** | `47` | `0.181` | `0.262` | `0.327` (`opencode`) | **`1.77×` CLI avg · `+22.1%` vs `dsh`** |
| **Mechanical** (`heat-rejection-life-cycle-cost`) | **`0.1571`** | `22` | `0.072` | `0.109` | `0.178` (`pi`) | **`2.18×` CLI avg · `+44.2%` vs `dsh`** |
| **3-discipline mean** | **`0.2196` (#1 overall)** | **`101` total** | **`0.092`** (`$3.01` · `219m`) | **`0.131`** (`$5.12` · `243m`) | **`0.190`** (`opencode`, `$3.00`) | **`2.39×` CLI avg · `+68.0%` vs `dsh` · `+15.8%` vs #1** |

<PleCharts />

| Discipline & task | Deliverables produced | Python | AILANG | Delta | Turns (AILANG / Py) | API cost |
|---|---|---:|---:|---:|---:|---:|
| **Structural** (`seismic-diaphragm-shear`) | `2× .xlsx`, `1× .dxf`, `1× .json`, `1× .md` | `0.1311` | **`0.1765`** | **+34.6%** | `269` / `263` | `$1.02` |
| **Civil** (`frame-extension-method`) | `4× .csv`, `1× .json`, `1× .md` | `0.2159` | **`0.2933`** | **+35.8%** | **`136`** / `147` | `$0.46` |
| **Mechanical** (`heat-rejection-life-cycle-cost`) | `3× .xlsx`, `3× .dxf`, `1× .csv`, `1× .md` | `0.1143` | **`0.1714`** | **+50.0%** | `127` / `116` | `$0.73` |
| **3-discipline mean** | **19 coordinated files across 3 packages** | `0.1538` | **`0.2137`** | **+39.0%** | **`177` / `175`** | **`$0.74`** |

<PleLeaderboardContext />

---

## How Parse, the AILANG harness, and World work together {#how-it-works}

Rather than prompting a generic CLI loop to "be careful", the **agent harness itself is written in AILANG**, combining **[AILANG Parse](https://www.sunholo.com/ailang-parse/)** for deterministic CAD/document extraction, **AILANG** contract verification to prove engineering invariants before generating files, and **AILANG World** to sandbox and audit every tool call:

<PleArchitectureDiagram />

<PleWhyDiagram />

---

## What was briefed and what was produced {#briefs-and-deliverables}

Each task hands the agent a real-world engineering folder — complete with multi-discipline AutoCAD `.dxf` plans, hourly weather tables, and outdated revision traps — and grades the finished `submission.zip` package blind at the end of the hour:

<PleRealWorldAnatomy />

<PleProjectPackages />

---

## Cost across models

<PleCostProjector />

<PleContactCta />

---

## Scope and references

- **Benchmark scope:** Evaluated on 3 Co-Authored tasks (`N = 1` per cell) spanning Structural, Civil, and Mechanical from PLE-Bench's 29 public dev tasks: (1) an exact same-model `DeepSeek-V4.1-Flash` sweep (`90-minute` cap, `$0.49–$0.83` API token cost, `101` proved contracts) compared against published 6-hour-cap discipline averages across all 7 CLI harnesses and DeepSeek's native `dsh` on [ple-bench.com/leaderboard](https://ple-bench.com/leaderboard?set=dev); and (2) paired `1-hour` `GLM 5.3 Flash` runs (`$0.46–$1.02` token cost, `48` proved contracts) isolating AILANG vs Python inside the same harness. Multi-run replicates and full 29-task frontier evaluations on `Gemini 4 Neon` are underway; all runs follow strict blind grading on Cloud Build with zero dataset content in git.
- **Citation:** Google Research & Stanford University, *PLE: Physical-Engineering's Last Exam*, [arXiv:2610.30537](https://arxiv.org/abs/2610.30537) (Oct 2026) · [ple-bench.com](https://ple-bench.com) · [← Back to Third-Party Benchmarks](./third-party).

<BenchNav current="ple" title="The other third-party benchmarks" />
