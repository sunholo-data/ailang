---
title: "PyLang (Unseen-Language Competitive Programming)"
sidebar_label: "PyLang"
description: "AILANG on PyLang's 251 Codeforces problems (arXiv:2605.15607): a 14-point first-try gap to Python for capable models, 5–7 after one repair turn. What the benchmark asks, how we ran it, and the full results."
reviewed: 2026-12-09
reviewBy: 2027-03-09
hide_title: true
hide_table_of_contents: true
---

import ThirdPartyBenchmarks from '@site/src/components/ThirdPartyBenchmarks';
import {
  BenchHero,
  BenchNav,
  PylangLanguage,
  StandardPipeline,
} from '@site/src/components/ThirdPartyBenchmarks/Explainers';

<BenchHero
  kicker="AILANG · PyLang (Bannihatti Kumar et al., arXiv:2605.15607)"
  title="On hard problems a new language still costs points — and one repair turn wins most of them back"
  lead={<>PyLang invents a small language that appears in no training data and hands models its interpreter as the specification. On its 251 Codeforces problems, the paper's Claude Sonnet 4 and 4.5 trail Python by 45 and 33 points. On the same problems, <strong>AILANG trails Python by 14 points on the first try</strong> for GPT-6 Luna and DeepSeek v4.1 Flash, and by 5–7 after one repair turn. These are different models, so it is not a like-for-like comparison.</>}
  actions={[
    { href: '#results', label: 'See the results' },
    { href: '#what-it-asks', label: 'How the benchmark works' },
    { href: '#caveats', label: 'What it does not show' },
  ]}
  tags={['Standard mode · one model call', '251 Codeforces problems', '468 withheld tests']}
  stats={[
    { value: '−14 points', text: 'AILANG vs Python, first try, GPT-6 Luna and DeepSeek v4.1 Flash', accent: true },
    { value: '−5 to −7', text: 'the same gap after one repair turn with the error message', accent: true },
    { value: '−33 to −45', text: "PyLang vs Python, first try, the paper's Claude Sonnet 4.5 and 4 (retired)" },
    { value: '−42 points', text: 'Gemini 3.5 Flash-Lite in AILANG: about as far behind as the paper’s Claudes in PyLang' },
  ]}
/>

## What the benchmark asks {#what-it-asks}

**[PyLang](https://arxiv.org/abs/2605.15607)** separates *syntax* from *semantics*. Its authors built a minimal
imperative language that cannot be in any training corpus and asked: when a model writes worse code in it, is that
because the syntax is new, or because the model does not really know what the language does? The problems are real
Codeforces tasks — long statements, edge cases, tight specifications — so it is a harder test than EsoLang-Bench's
algorithm drills.

<PylangLanguage />

<StandardPipeline
  id="pylang"
  problem={{
    title: 'One of 251 Codeforces problems',
    chips: ['Full problem statement', 'All of stdin as input', 'Answer printed to stdout'],
    foot: 'amazon-science/pylang @ 84d9bad',
  }}
  arms={[
    { lang: 'PyLang (paper)', doc: 'The interpreter as spec (~21 KB)', detail: 'Its Python source, plus snippets for common patterns.' },
    { lang: 'Python (control)', doc: 'No spec needed', detail: 'Every model already knows it.' },
    { lang: 'AILANG', ours: true, doc: 'The ~123 KB teaching prompt', detail: 'The standard prompt from our own suite, unchanged.' },
  ]}
  tests={{
    title: '468 tests over 251 problems',
    chips: ['Never in the prompt', 'All tests must pass', 'First try counted apart'],
    foot: 'checked against PyLang’s own reference solutions',
  }}
  note="Before any model ran, PyLang's own reference solutions were run through the converted tests in its interpreter: zero mismatches, so a failure is the model's, not the conversion's."
/>

<ThirdPartyBenchmarks source="pylang" />

## What this comparison does and does not show {#caveats}

- **No same-model comparison.** The paper's Claude models were retired before we could re-run them, so the
  published PyLang gap and our AILANG gap come from different models.
- **GPT-5.4's Python score in the paper is unusually low** (45.5%), which is why its PyLang gap is only 2 points.
- **The documentation is not the same size.** AILANG's teaching prompt is about 123 KB; PyLang's interpreter spec
  is about 21 KB. These runs do not separate how much of AILANG's result comes from its design and how much from
  the length of the prompt.
- **Weak models stay weak.** Gemini 3.5 Flash-Lite trails Python by 42 points and often writes Python when asked
  for AILANG.
- **Claude Haiku 5.5's Python first try is understated:** on these long statements it often wrote a line of
  reasoning before the program despite "output only the code". It is left out of the headline gap; the note in the
  table gives the detail.

## How we ran it {#method}

- Every problem is run in **AILANG and in Python** by the same model, so each model is its own control.
- PyLang's Codeforces problems and tests, converted unchanged. A problem passes only if **every** test passes, and
  the tests are never shown to the model.
- Standard mode: one model call, then, if the program fails, one repair turn with the error message. **First
  try** counts only programs that passed without the repair turn, which is the paper's protocol.
- Models: DeepSeek v4.1 Flash (three trials), Claude Haiku 5.5, GPT-6 Luna and Gemini 3.5 Flash-Lite.
- **The generated benchmark is not stored in this repository.** PyLang's licence (CC BY-NC 4.0) is
  non-commercial and its authors ask that the data not be used to train models, so we keep it out of the
  repository and out of any training data. The converter in
  [`tools/thirdparty-bench/`](https://github.com/sunholo-data/ailang/tree/dev/tools/thirdparty-bench) rebuilds it
  from the pinned upstream commit.

**Reference.** Vinayshekhar Bannihatti Kumar, Disha Makhija, Manoj Ghuhan Arivazhagan and Rashmi Gangadharaiah.
*Syntax Without Semantics: Teaching Large Language Models to Code in an Unseen Language.* arXiv:2605.15607, May
2026. [Paper](https://arxiv.org/abs/2605.15607) · [Code and data](https://github.com/amazon-science/pylang)
(CC BY-NC 4.0), used at commit `84d9bad`.

<BenchNav current="pylang" title="The other third-party benchmarks" />
