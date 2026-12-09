---
sidebar_position: 3
title: "PLE-Bench (Long-Horizon Engineering)"
sidebar_label: "PLE-Bench (Long-Horizon)"
description: "AILANG beats Python 3-for-3 (+39.0%) on Physical-Engineering's Last Exam (PLE-Bench, arXiv:2610.30537), reaching $13–$19 full-model leaderboard scores for $0.74 in 1 hour."
reviewed: 2026-12-08
reviewBy: 2027-03-08
hide_title: true
hide_table_of_contents: true
---

import PleCharts, {
  PleHero,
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

We ran two complementary comparisons on **[PLE-Bench](https://ple-bench.com)** ([arXiv:2610.30537](https://arxiv.org/abs/2610.30537)):
1. **Controlled language test:** `GLM 5.3 Flash` with a **1-hour cap** inside the exact same harness, modeling and verifying engineering calculations in **AILANG** vs in **Python** (**+39.0% higher blind score**, 3-for-3 disciplines).
2. **External context against [ple-bench.com/leaderboard](https://ple-bench.com/leaderboard?set=dev):** published entries get a **6-hour cap** per task. Every sub-$1 open model on standard CLI harnesses (`claude-code`, `codex`, `opencode`, `openhands`) stalls below `0.055`, while full `GLM 5.2` spends `$12.71–$19.17` and `~2 hours` per task to reach `0.213–0.252`. Our `$0.74`, 1-hour Flash runs in AILANG averaged **`0.214`**.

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

- **Benchmark scope:** Paired 1-hour runs (`N = 1` per cell) on 3 of PLE-Bench's 29 public dev tasks using `GLM 5.3 Flash` (`$0.46–$1.02` API token cost per run), compared against both paired Python controls and published 29-task, 6-hour-cap public-dev figures from [ple-bench.com/leaderboard](https://ple-bench.com/leaderboard?set=dev). Multi-run replicates and full 29-task frontier evaluations on `Gemini 4 Neon` are underway; all runs follow strict blind grading on Cloud Build with zero dataset content in git.
- **Citation:** Google Research & Stanford University, *PLE: Physical-Engineering's Last Exam*, [arXiv:2610.30537](https://arxiv.org/abs/2610.30537) (Oct 2026) · [ple-bench.com](https://ple-bench.com) · [← Back to Third-Party Benchmarks](./third-party).

<BenchNav current="ple" title="The other third-party benchmarks" />
