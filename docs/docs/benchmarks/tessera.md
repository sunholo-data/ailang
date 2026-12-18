---
title: "Tessera (Agent-Mode Concurrency & Formal Verification)"
sidebar_label: "Tessera"
description: "AILANG as a fourth arm on Scidonia's Tessera benchmark: a two-phase commit protocol graded by 8 blind adversarial tapes. AILANG + Z3 lifted Claude Haiku 5.5 by +1.34/8 over Python; pure AILANG reached 8/8."
reviewed: 2026-12-09
reviewBy: 2027-03-09
hide_title: true
hide_table_of_contents: true
---

import TesseraCharts from '@site/src/components/ThirdPartyBenchmarks/TesseraCharts';
import {
  BenchHero,
  BenchNav,
  TesseraSystem,
  TesseraTapes,
  TesseraArms,
} from '@site/src/components/ThirdPartyBenchmarks/Explainers';

<BenchHero
  kicker="AILANG · Tessera (Scidonia Limited, vericode-benchmark)"
  title="When the verified design is the program, a weaker model writes a more correct protocol"
  lead={<>Tessera asks an agent to build a two-phase commit protocol that survives crashes, contention and stale instances, then grades it on eight hidden adversarial tapes. Scidonia's published arms — raw Python, TLA+ and Lean — all ship Python in the end. We added an AILANG arm in which <strong>the typed, contract-checked AILANG module is itself the executable</strong>, graded by the same unmodified gate.</>}
  actions={[
    { href: '#results', label: 'See the results' },
    { href: '#what-it-asks', label: 'How the benchmark works' },
    { href: '#caveats', label: 'What it does not show' },
  ]}
  tags={['Agent mode · multi-turn', '8 properties · 8 blind tapes', '3× deterministic replay']}
  stats={[
    { value: '+1.34 / 8', text: 'Claude Haiku 5.5: AILANG + Z3 6.67 vs Python 5.33', accent: true },
    { value: '8 / 8', text: 'pure AILANG passed every tape (Gemini 4 Hydrogen, 3 identical replays)', accent: true },
    { value: '0 / 48', text: "property violations across Hydrogen's 6 AILANG runs; every miss was C1's crash timing" },
    { value: '7.67 vs 7.33', text: 'Gemini 4 Hydrogen: Python stays ahead of AILANG (n = 3 per cell)' },
  ]}
/>

## What the benchmark asks {#what-it-asks}

**[Tessera](https://github.com/scidonia/vericode-benchmark)** is a small, deterministic, single-process
concurrency problem built to answer one question: does doing formal work — modelling in TLA+, proving in Lean —
give you a more correct *executable*? The agent implements a two-phase commit protocol behind a fixed client
interface. The public tests are explicitly a lower bound; the real review drives adversarial schedules, including
failure and recovery, and checks eight properties over every state it reaches.

<TesseraSystem />

<TesseraTapes />

## Four ways to write the same protocol {#arms}

In Scidonia's design every arm ends by shipping `impl.py`, so the TLA+ and Lean arms must translate their verified
model into Python by hand — and that translation is where a proof can stop describing the program. Our arm removes
the translation: the agent writes the protocol in pure AILANG, may state `requires`/`ensures` contracts that Z3
checks, and that module is what the gate runs.

<TesseraArms />

## Results {#results}

Pilot on AILANG v1.0.0-rc.4: two models, three arms, three graded trials per cell (18 of 18 runs), against
Scidonia's published pilot (6 runs per arm).

<TesseraCharts />

| Model | Arm | N | Mean / 8 | Tapes | 8/8 | Med Duration | Med Turns | Avg Cost (list-equiv) | Failed Tapes |
|---|---|---:|---:|---:|---:|---:|---:|---:|---|
| `claude-haiku-5-5` | `python` (`raw`) | 3 | **5.33** | 16/24 | 0/3 | 609s | 17.0 | $0.30 | `T1`(3), `C1`(2), `T5`(1), `C3`(1), `T3`(1) |
| `claude-haiku-5-5` | `ailang` | 3 | **6.00** | 18/24 | 0/3 | **572s** | 27.0 | $0.77 | `T1`(3), `C1`(2), `T4`(1) |
| `claude-haiku-5-5` | `ailang+Z3` | 3 | **6.67** | 20/24 | 0/3 | 814s | 33.0 | $0.85 | `T1`(3), `C1`(1) |
| `agy-gemini-4-hydrogen` | `python` (`raw`) | 3 | **7.67** | 23/24 | **2/3** | **484s** | 25.0 | $1.71 | `T1`(1) |
| `agy-gemini-4-hydrogen` | `ailang` | 3 | **7.33** | 22/24 | **1/3** | 677s | 40.0 | $2.51 | `C1`(2) |
| `agy-gemini-4-hydrogen` | `ailang+Z3` | 3 | **7.00** | 21/24 | 0/3 | 685s | 47.0 | $2.72 | `C1`(3) |

- **Pure AILANG hits 8/8 total correctness** (`agy-gemini-4-hydrogen`, 0 violations, 3× bit-identical replay)
  with no spec-to-Python translation step.
- **Largest lift on the weaker model:** on `claude-haiku-5-5`, AILANG lifted the mean from `5.33/8` → `6.00/8`
  (`ailang`) → `6.67/8` (`ailang+Z3`, +1.34/8 over Python, eliminating `C3`, `T3`, `T4` and `T5`).
- **Zero P1–P8 property violations on Hydrogen across all 6 AILANG runs (48/48 tape executions):** `C2, C3, T1,
  T2, T3, T4, T5` passed **42/42 (100%)**, and all 5 `C1` misses returned `violations: ()` — they missed only
  `C1`'s crash-timing trigger (`partial apply then recovery`) because Hydrogen implemented an eager `pump()` that
  applied `c1` ahead of the tape's intended crash (the same `pump()` trap noted in Tessera's own
  `reference/impl.py`). In `ailang+Z3`, Hydrogen also authored 11–12 `ensures` and 1–2 `requires` contracts per
  run.

## What this comparison does and does not show {#caveats}

- **Small pilot:** `n = 3` per cell. Three initial runs hit harness or timeout drops and were re-run after fixing
  `agy` symlink and idle-timeout bugs.
- **The stronger model does not gain.** On Gemini 4 Hydrogen, Python (7.67) is ahead of AILANG (7.33) and
  AILANG + Z3 (7.00); the AILANG runs lose on `C1` timing, not on property violations.
- **Different models from Scidonia's pilot,** so the published TLA+ and Lean means are context, not a same-model
  comparison.
- **AILANG runs take more turns and cost more** (27–47 median turns vs 17–25 for Python).

Full per-run report and reproduction:
[`tools/thirdparty-bench/tessera/RESULTS_v1_0_0.md`](https://github.com/sunholo-data/ailang/blob/dev/tools/thirdparty-bench/tessera/RESULTS_v1_0_0.md).
The AILANG arm, its frozen bridge and calibration reference are in
[`tools/thirdparty-bench/tessera/`](https://github.com/sunholo-data/ailang/tree/dev/tools/thirdparty-bench/tessera).

**Reference.** Scidonia Limited. *Tessera (`vericode-benchmark`): Blind benchmark comparing Lean, TLA+, and raw
Python on a hard concurrency problem.* 2026. [Repository](https://github.com/scidonia/vericode-benchmark)
(Apache-2.0), used at commit `5e65628`.

<BenchNav current="tessera" title="The other third-party benchmarks" />
