---
sidebar_position: 2
title: Third-Party Benchmarks
description: AILANG on two published benchmarks for programming in an unfamiliar language, EsoLang-Bench and PyLang. The same models that solve at most 5% in esoteric languages on the first try solve 95% in AILANG, which is almost absent from their training data.
reviewed: 2026-12-03
reviewBy: 2027-03-03
hide_table_of_contents: false
---

import ThirdPartyBenchmarks from '@site/src/components/ThirdPartyBenchmarks';
import TesseraCharts from '@site/src/components/ThirdPartyBenchmarks/TesseraCharts';

# AILANG on third-party benchmarks

Our own benchmark suite is written by us. These two are not. Their authors built them to measure whether
a model can program in a language it has barely seen when it is given only the documentation. That is
the question AILANG has to answer. Both papers publish their own results, so AILANG's numbers sit next
to a baseline we did not choose.

- **[EsoLang-Bench](https://arxiv.org/abs/2603.09678)** (Sharma and Chopra, 2026) gives models 80
  algorithmic problems in five esoteric languages. Frontier models solve 99–100% in Python and at most
  6.2% in any esoteric language on the first try.
- **[PyLang](https://arxiv.org/abs/2605.15607)** (Bannihatti Kumar, Makhija, Arivazhagan and
  Gangadharaiah, 2026) invents a small language that appears in no training data and gives models its
  interpreter as the specification. On its Codeforces problems, Claude Sonnet 4 and 4.5 trail Python
  by 45 and 33 points. GPT-5.4 trails by only 2, but its Python score in the paper is unusually low
  (45.5%).

## What we found

- **The models that fail the esoteric languages do not fail AILANG.** On EsoLang-Bench, two of the
  paper's own models, Gemini 3.1 Pro and GPT-5.4, solved 95% of the problems in AILANG on the first
  try. The paper measured at most 5% for them in any esoteric language. Python is 97–99% for both, so
  the gap is 2–4 points instead of 95–97.
- **AILANG is almost absent from the models' training data.** Asked about it, all six models said they
  do not know it. Without its teaching prompt, five of the six solved none of 12 problems; Claude Haiku
  5.5 solved 2 and writes recognisable AILANG, a trace of the public repository. With the prompt, the
  same models solved all 12 (Gemini 3.5 Flash-Lite: 6). The teaching prompt does nearly all the work.
- **On harder problems the gap is real, and smaller than the paper's Claude results.** On PyLang's 251
  Codeforces problems, AILANG trails Python by 14 points on the first try for GPT-6 Luna and DeepSeek
  v4.1 Flash. In the paper, PyLang trails by 45 and 33 points for Claude Sonnet 4 and 4.5, and by 2 for
  GPT-5.4, whose Python score there is unusually low. These are different models, so it is not a
  like-for-like comparison. A repair turn closes most of AILANG's gap (5–7 points left).
- **Weak models stay weak.** Gemini 3.5 Flash-Lite trails Python by 42 points on PyLang, about as far as
  the paper's Claude Sonnets do in PyLang, and often writes Python when asked for AILANG.

## How we ran them

- Every problem is run in **AILANG and in Python** by the same model, so each model is its own control.
- The benchmark's own problem text and tests, converted unchanged. A problem passes only if **every**
  test passes, and the tests are never shown to the model.
- Both papers put the language's documentation in the prompt. We did the same: AILANG runs get the
  standard AILANG teaching prompt, exactly as in our own suite.
- Standard mode: one model call, then, if the program fails, one repair turn with the error message.
  **First try** counts only programs that passed without the repair turn, which is the papers'
  protocol. Compare their figures with our first-try column.
- Models: the cheapest of each family in our [leaderboard](./performance), DeepSeek v4.1 Flash (open
  weights), Claude Haiku 5.5, GPT-6 Luna and Gemini 3.5 Flash-Lite, plus two of the EsoLang-Bench
  paper's own models, Gemini 3.1 Pro and GPT-5.4, so the same model appears in both tables.

### What this comparison does and does not show

- **The documentation is not the same size.** AILANG's teaching prompt is about 123 KB; each esoteric
  language had 3–4.5 KB and PyLang about 21 KB. These runs show that AILANG *with its teaching prompt*
  does not suffer the new-language gap. They do not separate how much of that comes from AILANG's
  design and how much from the length of the prompt.
- **The esoteric languages are deliberately hostile;** AILANG is a conventional, readable language.
  EsoLang-Bench measures out-of-distribution reasoning, and a low score there is the point of the
  benchmark, not a defect of the languages.
- **Different settings.** The paper ran GPT-5.4 at its highest reasoning level ("xhigh"); we ran it at the
  default, with less reasoning. The PyLang paper's Claude models were retired before we could re-run
  them, so PyLang has no same-model comparison.
- **One trial per model,** except DeepSeek v4.1 Flash (three). At 80 problems, one problem is 1.25
  points.

<ThirdPartyBenchmarks />

## Tessera (agent-mode concurrency & formal verification)

**[Tessera](https://github.com/scidonia/vericode-benchmark)** (Scidonia Limited, 2026, Apache-2.0, pinned at `5e65628`) tests a harder question in **agent mode**: does formal work produce a more correct executable on a deterministic single-process two-phase commit protocol (MVCC cells, bounded lease-slot pool, crash/recovery across durable epochs, 8 properties P1–P8)? Submissions are scored by a blind hidden property gate running **8 adversarial tapes** (`C1–C3`, `T1–T5`) with 3× deterministic replay, calibrated against 13 mutants.

In Scidonia's published pilot (18 runs, 6 per arm), all three arms write Python (`impl.py`): `raw` Python averaged **5.67/8** (0/6 at 8/8, $1.21/run), `TLA+` averaged **5.83/8** (0/6 at 8/8, $2.19/run), and `Lean` averaged **6.17/8** (2/6 at 8/8, $1.78/run). We added an **AILANG arm** via a frozen Python↔AILANG JSON-lines bridge (`tools/thirdparty-bench/tessera/`, calibrated 8/8 on a pure-AILANG reference) so the typed/verified AILANG module **is** the executable, graded by Tessera's exact unmodified blind gate.

### Pilot results (v1.0.0-rc.4, 3 graded trials per cell = 18/18 runs)

<TesseraCharts />

| Model | Arm | N | Mean / 8 | Tapes | 8/8 | Med Duration | Med Turns | Avg Cost (list-equiv) | Failed Tapes |
|---|---|---:|---:|---:|---:|---:|---:|---:|---|
| `claude-haiku-5-5` | `python` (`raw`) | 3 | **5.33** | 16/24 | 0/3 | 609s | 17.0 | $0.30 | `T1`(3), `C1`(2), `T5`(1), `C3`(1), `T3`(1) |
| `claude-haiku-5-5` | `ailang` | 3 | **6.00** | 18/24 | 0/3 | **572s** | 27.0 | $0.77 | `T1`(3), `C1`(2), `T4`(1) |
| `claude-haiku-5-5` | `ailang+Z3` | 3 | **6.67** | 20/24 | 0/3 | 814s | 33.0 | $0.85 | `T1`(3), `C1`(1) |
| `agy-gemini-4-hydrogen` | `python` (`raw`) | 3 | **7.67** | 23/24 | **2/3** | **484s** | 25.0 | $1.71 | `T1`(1) |
| `agy-gemini-4-hydrogen` | `ailang` | 3 | **7.33** | 22/24 | **1/3** | 677s | 40.0 | $2.51 | `C1`(2) |
| `agy-gemini-4-hydrogen` | `ailang+Z3` | 3 | **7.00** | 21/24 | 0/3 | 685s | 47.0 | $2.72 | `C1`(3) |

- **Pure AILANG hits 8/8 total correctness** (`agy-gemini-4-hydrogen`, 0 violations, 3× bit-identical replay) with zero spec-to-Python translation gap.
- **Largest lift on the weaker model:** on `claude-haiku-5-5`, AILANG lifted the mean from `5.33/8` → `6.00/8` (`ailang`) → `6.67/8` (`ailang+Z3`, +1.34/8 over Python, eliminating `C3`, `T3`, `T4`, and `T5`).
- **Zero P1–P8 property violations on Hydrogen across all 6 AILANG runs (48/48 tape executions):** `C2, C3, T1, T2, T3, T4, T5` passed **42/42 (100%)**, and all 5 `C1` misses returned `violations: ()` — they missed only `C1`'s crash-timing trigger (`partial apply then recovery`) because Hydrogen implemented an eager `pump()` that applied `c1` ahead of the tape's intended crash (the same `pump()` trap noted in Tessera's own `reference/impl.py`). In `ailang+Z3`, Hydrogen also authored 11–12 `ensures` and 1–2 `requires` contracts per run.
- **Caveats:** small pilot (`n=3` per cell; 3 initial runs hit harness/timeout drops and were re-run after fixing `agy` symlink/idle-timeout bugs). Full per-run report and reproduction: [`tools/thirdparty-bench/tessera/RESULTS_v1_0_0.md`](https://github.com/sunholo-data/ailang/blob/dev/tools/thirdparty-bench/tessera/RESULTS_v1_0_0.md).

## References

1. Aman Sharma and Paras Chopra. *EsoLang-Bench: Evaluating Genuine Reasoning in Large Language Models
   via Esoteric Programming Languages.* arXiv:2603.09678, March 2026.
   [Paper](https://arxiv.org/abs/2603.09678) · [Code and data](https://github.com/Lossfunk/EsolangBench)
   (MIT), used at commit `f09f50d`.
2. Vinayshekhar Bannihatti Kumar, Disha Makhija, Manoj Ghuhan Arivazhagan and Rashmi Gangadharaiah.
   *Syntax Without Semantics: Teaching Large Language Models to Code in an Unseen Language.*
   arXiv:2605.15607, May 2026. [Paper](https://arxiv.org/abs/2605.15607) ·
   [Code and data](https://github.com/amazon-science/pylang) (CC BY-NC 4.0), used at commit `84d9bad`.
3. Scidonia Limited. *Tessera (`vericode-benchmark`): Blind benchmark comparing Lean, TLA+, and raw Python on a hard concurrency problem.* 2026.
   [Repository](https://github.com/scidonia/vericode-benchmark) (Apache-2.0), used at commit `5e65628`.

```bibtex
@article{sharma2026esolangbench,
  title   = {EsoLang-Bench: Evaluating Genuine Reasoning in Large Language Models via Esoteric Programming Languages},
  author  = {Sharma, Aman and Chopra, Paras},
  journal = {arXiv preprint arXiv:2603.09678},
  year    = {2026}
}
@article{kumar2026syntax,
  title   = {Syntax Without Semantics: Teaching Large Language Models to Code in an Unseen Language},
  author  = {Bannihatti Kumar, Vinayshekhar and Makhija, Disha and Arivazhagan, Manoj Ghuhan and Gangadharaiah, Rashmi},
  journal = {arXiv preprint arXiv:2605.15607},
  year    = {2026}
}
```

We are grateful to both teams for publishing their problems, tests and code. Any error in converting
them is ours; we would welcome corrections. Please [open an issue](https://github.com/sunholo-data/ailang/issues).

## Reproducing

The converter, the check against PyLang's reference solutions, the no-prompt probe and the summariser
are in [`tools/thirdparty-bench/`](https://github.com/sunholo-data/ailang/tree/dev/tools/thirdparty-bench).
The generated benchmarks are not stored in this repository: PyLang's licence (CC BY-NC 4.0) is
non-commercial and its authors ask that the data not be used to train models, so we keep it out of the
repository and out of any training data. The converter rebuilds the benchmarks from the pinned upstream
commits.
