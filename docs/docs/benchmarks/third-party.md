---
sidebar_position: 2
title: Third-Party Benchmarks
description: AILANG evaluated on four independent external benchmarks — EsoLang-Bench, PyLang, Tessera, and Physical-Engineering's Last Exam (PLE-Bench) — spanning 0-shot unfamiliar-language synthesis, concurrency verification, and 1-hour multi-deliverable engineering design.
reviewed: 2026-12-09
reviewBy: 2027-03-09
hide_table_of_contents: false
---

import ThirdPartyBenchmarks from '@site/src/components/ThirdPartyBenchmarks';
import { BenchNav, BenchMatrix } from '@site/src/components/ThirdPartyBenchmarks/Explainers';

# AILANG on third-party benchmarks

Our own benchmark suite is written by us. These four are not. Each was built by an independent team, and we ran it
unchanged — their problems, their tests, their graders — with AILANG added beside the languages they already
compare. They ask two different questions:

- **Can a model write a language it has never seen?** **EsoLang-Bench** and **PyLang** give a model one call, a
  problem, and the language's documentation. We run every problem in AILANG and in Python with the same model.
- **Does verified design beat Python in an agent loop?** **Tessera** (multi-turn concurrency) and **PLE-Bench**
  (hour-long, multi-deliverable engineering) let an agent work for many turns and grade the result blind.

Each benchmark has its own page explaining what it asks, how it is graded, and what we found.

<BenchNav />

<BenchMatrix />

## What we found {#what-we-found}

- **The models that fail the esoteric languages do not fail AILANG.** On EsoLang-Bench, two of the paper's own
  models, Gemini 3.1 Pro and GPT-5.4, solved 95% of the problems in AILANG on the first try. The paper measured at
  most 5% for them in any esoteric language. [More →](./esolang-bench)
- **AILANG is almost absent from the models' training data.** Without its teaching prompt, five of six models
  solved none of 12 problems; with it, the same models solved all 12 (Gemini 3.5 Flash-Lite: 6). The teaching
  prompt does nearly all the work. [More →](./esolang-bench)
- **On harder problems the gap is real, and smaller than the paper's Claude results.** On PyLang's 251 Codeforces
  problems, AILANG trails Python by 14 points on the first try for GPT-6 Luna and DeepSeek v4.1 Flash; PyLang
  trailed by 33–45 for the paper's (different) Claude models. A repair turn closes most of AILANG's gap.
  [More →](./pylang)
- **Verified AILANG helps the weaker agent most.** On Tessera, AILANG + Z3 lifted Claude Haiku 5.5 from 5.33/8 to
  6.67/8; on Gemini 4 Hydrogen, Python stayed slightly ahead. [More →](./tessera)
- **On long-horizon engineering, AILANG was simultaneously higher-scoring (2.49×), cheaper (4.4×), and quicker (2.2×) like-for-like on the same model.** Holding PLE-Bench leaderboard model `DeepSeek-V4.1-Flash` fixed across Structural, Civil, and Mechanical packages, our AILANG harness (`114` proved contracts) scored `0.229` for `$0.68` in `101` minutes — beating all 7 published CLI harnesses (`0.092` mean at `$3.01` and `219` min; `#1 opencode` `0.190` at `$3.00` and `172` min) and DeepSeek's native `dsh` (`0.131` at `$5.12` and `243` min). [More →](./ple)
- **Weak models stay weak.** Gemini 3.5 Flash-Lite trails Python by 42 points on PyLang and often writes Python when
  asked for AILANG.

<ThirdPartyBenchmarks view="summary" />

## EsoLang-Bench (unfamiliar-language synthesis) {#esolang-bench}

80 algorithmic problems in five esoteric languages (Brainfuck, Befunge-98, Whitespace, Unlambda, Shakespeare).
Frontier models solve 99–100% in Python and at most 6.2% in any esoteric language on the first try.
**[Read the EsoLang-Bench explainer and results →](./esolang-bench)**

## PyLang (unseen-language competitive programming) {#pylang}

An invented language in no training data, specified only by its interpreter, on 251 Codeforces problems.
**[Read the PyLang explainer and results →](./pylang)**

## Tessera (agent-mode concurrency & formal verification)

A two-phase commit protocol graded by 8 blind adversarial crash and contention tapes, comparing raw Python, TLA+,
Lean — and now AILANG, where the verified module is the executable.
**[Read the Tessera explainer and results →](./tessera)**

## PLE-Bench (long-horizon engineering design)

Real Structural, Civil and Mechanical project folders turned into 5–8 coordinated deliverables, graded blind —
scoring `2.49×` higher while running `4.4×` cheaper (`$0.68` vs `$3.01`) and `2.2×` quicker (`101m` vs `219m`) like-for-like on `DeepSeek-V4.1-Flash` ([controlled Python ablation](./ple#language-ablation) `+39.0%`). **[Read the PLE-Bench case study →](./ple)**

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
4. Google Research &amp; Stanford University. *PLE: Physical-Engineering's Last Exam.* arXiv:2610.30537, October 2026.
   [Paper](https://arxiv.org/abs/2610.30537) · [Leaderboard &amp; benchmark site](https://ple-bench.com) · [Evaluation kit](https://github.com/google-research/ple) (Apache-2.0).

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
@article{ple2026physical,
  title   = {PLE: Physical-Engineering's Last Exam},
  author  = {{Google Research and Stanford University}},
  journal = {arXiv preprint arXiv:2610.30537},
  year    = {2026}
}
```

We are grateful to both teams for publishing their problems, tests and code. Any error in converting
them is ours; we would welcome corrections. Please [open an issue](https://github.com/sunholo-data/ailang/issues).

For independent talks, third-party comparisons mentioning AILANG (such as FP Matsuri 2026 and VeraBench), and peer AI-native languages, see [Third-Party Mentions & Related Languages](../references/external-mentions.md).

## Reproducing

The converter, the check against PyLang's reference solutions, the no-prompt probe and the summariser
are in [`tools/thirdparty-bench/`](https://github.com/sunholo-data/ailang/tree/dev/tools/thirdparty-bench).
The generated benchmarks are not stored in this repository: PyLang's licence (CC BY-NC 4.0) is
non-commercial and its authors ask that the data not be used to train models, so we keep it out of the
repository and out of any training data. The converter rebuilds the benchmarks from the pinned upstream
commits.
