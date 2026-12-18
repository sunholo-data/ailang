---
title: "EsoLang-Bench (Unfamiliar-Language Synthesis)"
sidebar_label: "EsoLang-Bench"
description: "AILANG on EsoLang-Bench (arXiv:2603.09678): the paper's own models solve at most 5% first try in any esoteric language, and 95% in AILANG with its teaching prompt. What the benchmark asks, how we ran it, and the full results."
reviewed: 2026-12-09
reviewBy: 2027-03-09
hide_title: true
hide_table_of_contents: true
---

import ThirdPartyBenchmarks from '@site/src/components/ThirdPartyBenchmarks';
import {
  BenchHero,
  BenchNav,
  EsolangLanguages,
  StandardPipeline,
} from '@site/src/components/ThirdPartyBenchmarks/Explainers';

<BenchHero
  kicker="AILANG · EsoLang-Bench (Sharma & Chopra, arXiv:2603.09678)"
  title="The models that collapse on esoteric languages write AILANG at 95% on the first try"
  lead={<>EsoLang-Bench gives models 80 algorithmic problems in five esoteric languages, with only a short guide to each. Frontier models solve 99–100% in Python and at most 6.2% in any esoteric language on the first try. We ran the same problems in AILANG and Python with the same models — including two of the paper's own — and <strong>AILANG with its teaching prompt sits 2–4 points behind Python, not 95</strong>.</>}
  actions={[
    { href: '#results', label: 'See the results' },
    { href: '#what-it-asks', label: 'How the benchmark works' },
    { href: '#caveats', label: 'What it does not show' },
  ]}
  tags={['Standard mode · one model call', '80 problems × 4 tiers', '6 withheld tests per problem']}
  stats={[
    { value: '95% vs ≤5%', text: "Gemini 3.1 Pro and GPT-5.4, first try: AILANG vs the paper's best esoteric language", accent: true },
    { value: '97.5–100%', text: 'Python, first try, for every model we ran — the control', accent: true },
    { value: '5 of 6', text: 'models solved none of 12 problems in AILANG without its teaching prompt' },
    { value: '70%', text: 'Gemini 3.5 Flash-Lite in AILANG, first try: weak models stay weak' },
  ]}
/>

## What the benchmark asks {#what-it-asks}

**[EsoLang-Bench](https://arxiv.org/abs/2603.09678)** asks whether a model can *reason* about programming, rather
than recall code it has seen. It does this by taking 80 ordinary algorithmic problems — the kind every frontier
model solves in Python — and asking for them in five Turing-complete languages so obscure, and so hostile to
read, that there is almost nothing to memorise. The model gets a short written guide to the language and the
problem; the six tests stay with the harness.

<EsolangLanguages />

We kept the problems and tests unchanged and added two more languages for the same model to write in: **Python**, as
the control every model knows, and **AILANG**, a language that is almost absent from training data but is designed
to be read and written by models.

<StandardPipeline
  id="esolang"
  problem={{
    title: 'One of 80 problems',
    chips: ['Task title + statement', 'Read stdin, write stdout', 'easy → extra hard'],
    foot: 'Lossfunk/EsolangBench @ f09f50d',
  }}
  arms={[
    { lang: 'Esoteric (paper)', doc: 'A 3–4.5 KB guide', detail: 'Overview, instruction set, execution model, worked examples, pitfalls.' },
    { lang: 'Python (control)', doc: 'No guide needed', detail: 'Every model already knows it.' },
    { lang: 'AILANG', ours: true, doc: 'The ~123 KB teaching prompt', detail: 'The standard prompt from our own suite, unchanged.' },
  ]}
  tests={{
    title: '6 tests per problem',
    chips: ['Never in the prompt', 'All 6 must pass', 'First try counted apart'],
    foot: 'one repair turn, reported separately',
  }}
  note="First try is the paper's protocol, so it is the column to compare with the published figures. A repair turn shows the model its error once; we report it separately, never mixed into the first-try number."
/>

<ThirdPartyBenchmarks source="esolang" />

## What this comparison does and does not show {#caveats}

- **The documentation is not the same size.** AILANG's teaching prompt is about 123 KB; each esoteric language
  had 3–4.5 KB. These runs show that AILANG *with its teaching prompt* does not suffer the new-language gap. They
  do not separate how much of that comes from AILANG's design and how much from the length of the prompt.
- **The esoteric languages are deliberately hostile;** AILANG is a conventional, readable language. EsoLang-Bench
  measures out-of-distribution reasoning, and a low score there is the point of the benchmark, not a defect of the
  languages.
- **Different settings.** The paper ran GPT-5.4 at its highest reasoning level ("xhigh"); we ran it at the
  default, with less reasoning.
- **One trial per model,** except DeepSeek v4.1 Flash (three). At 80 problems, one problem is 1.25 points.

## How we ran it {#method}

- Every problem is run in **AILANG and in Python** by the same model, so each model is its own control.
- The benchmark's own problem text and tests, converted unchanged. A problem passes only if **every** test
  passes, and the tests are never shown to the model.
- Standard mode: one model call, then, if the program fails, one repair turn with the error message. **First
  try** counts only programs that passed without the repair turn.
- Models: the cheapest of each family in our [leaderboard](./performance) — DeepSeek v4.1 Flash (open weights),
  Claude Haiku 5.5, GPT-6 Luna and Gemini 3.5 Flash-Lite — plus two of the paper's own models, Gemini 3.1 Pro and
  GPT-5.4, so the same model appears in both tables.
- The converter and summariser are in
  [`tools/thirdparty-bench/`](https://github.com/sunholo-data/ailang/tree/dev/tools/thirdparty-bench); they rebuild
  the benchmark from the pinned upstream commit.

**Reference.** Aman Sharma and Paras Chopra. *EsoLang-Bench: Evaluating Genuine Reasoning in Large Language Models
via Esoteric Programming Languages.* arXiv:2603.09678, March 2026. [Paper](https://arxiv.org/abs/2603.09678) ·
[Code and data](https://github.com/Lossfunk/EsolangBench) (MIT), used at commit `f09f50d`.

<BenchNav current="esolang" title="The other third-party benchmarks" />
