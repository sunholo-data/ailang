---
title: OS / Local-model leaderboard
sidebar_position: 5
description: Read local model pass rates and coverage, compare releases, and see how the full and compact teaching prompts affected held-out tasks.
reviewed: 2026-12-31
reviewBy: 2027-03-31
---

import OSLocalLeaderboard from '@site/src/components/OSLocalLeaderboard';
import OSReleaseTrend from '@site/src/components/OSReleaseTrend';

# OS / Local-model leaderboard

Compare open-weight models running locally across agent harnesses and languages. For cloud results, see the [Model Leaderboard](./performance.md) and [ELO Ratings](./elo.md).

## Latest published rotation

<OSLocalLeaderboard />

Check the AILANG version and rotation date above the table. The page requests each report from the dashboard and falls back to the linked site copy if the request fails. The two copies can differ in age.

- **Language columns** show the pass rate from the [main report](/benchmarks/latest.json) when it has an agent rate for that model and language. Otherwise the table uses the [local rotation](/benchmarks/os/latest.json). Hover over a rate to see the run counts or the fallback source.
- **Tier columns** come from the local rotation and show AILANG when available. A dash means the tier has no result. A zero means the reported rate rounds to 0%.
- **N** counts trials per benchmark. **cov** shows the model’s highest distinct benchmark count across standard and agent modes relative to the maximum in the main report. The table marks rates with less than half coverage as provisional.

See the [local evaluation runbook](https://github.com/sunholo-data/ailang/blob/dev/docs/internal/runbooks/local-ollama.md) for how the project collects and publishes rotations.

## Evolution across releases

<OSReleaseTrend />

Compare the same model and tier across releases. Changes in the mix of tasks can move the overall rate even when performance within each tier stays flat. The chart uses [historical rotations](/benchmarks/os/history.json) and defaults to Core.

The gap is the AILANG pass rate minus the Python pass rate in percentage points. A positive gap favors AILANG. The chart needs results for both languages to show a gap.

## Teaching prompts on held-out tasks

The [local Qwen4 study](../finetuning/qwen4-35b-a3b.md) ran stock `qwen4:35b-a3b` once on each of 24 tasks per prompt. Both prompts solved 21 tasks (87.5%), but the full prompt finished the suite 11.9 minutes faster.

| Teaching prompt | Core | Stretch | Suite time |
|---|---:|---:|---:|
| Full `v0.16.21` | 11/12 | 10/12 | 35.8 min |
| Compact `ft-compact-v1` | 12/12 | 9/12 | 47.7 min |

The [Round 7](../finetuning/round-7.md) test of AILANG 12B v1.0.0 used `ft-compact-v1` with the `pi` agent. It passed **15 of 24 attempts** across 12 Core tasks, with two attempts per task. That test omitted Stretch, so its pass rate cannot be compared directly with the Qwen4 totals.

See [local model setup](../models/index.md) to export the prompts and [parallel throughput](../finetuning/parallel-swarms.md) to size concurrent workers.
