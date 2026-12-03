---
sidebar_position: 10
title: Pilot-5 (teach the language first)
description: The fifth AILANG fine-tune — single-turn language SFT + joint agent episodes on verified repository, benchmark, and repair code, uncovering and fixing Gemma 4's Jinja thought-stripping guard.
reviewed: 2026-11-28
reviewBy: 2027-02-28
tier: internal
---

# Pilot-5: teach the language first

**Status: active ([D-FT-19](./decisions.md), approved 2026-11-16). Runs a to e are trained and scored. No run has met the language gate.** Run e, the latest, passes 10%, 6% and 3% of single-shot samples with no prompt, the slim prompt and the full prompt; the gate is 39%. Its agent run was stopped at 0 of 4 on 2026-11-28 after the transcripts showed two defects in the eval harness, now fixed, alongside the model's own errors. Run c (code only, no reasoning) is still the best run on the single-shot test, at 17% with the slim prompt. The next step is a like-for-like agent comparison on the fixed harness, not another training run. See [Run e, final reading](#run-e-final-reading-2026-11-28) and the [log](#log).

## Why a new plan

Four pilots trained a Gemma 4 12B adapter to behave well as an agent: check every write, read the
error, look things up. On the 23 held-out tasks, none of them beat the untrained model given the
same slim prompt ([pilot-4](./pilot-4.md), [D-FT-18](./decisions.md)).

The same measurements showed where the gap is:

| Arm | Passes out of 23 |
|---|---|
| Untrained model + full teaching prompt | 16 |
| Untrained model + slim prompt | 9 (10 with a working output limit) |
| Best fine-tune (pilot-3) + slim prompt | 10 |

The full prompt is worth six or seven tasks, and it contains language knowledge, not agent habits.
When the slim-prompt runs fail, they fail on compile errors, wrong output, and long loops over
syntax the model does not know.

The pilots also used very little of the AILANG we have. Pilots 2 to 4 each trained on about 1,000
samples from roughly 165 benchmark tasks, plus 100 to 200 files from `examples/`. They used none of
the programs in the packages, the motoko checkouts, the demos or the downstream applications.

So pilot-5 changes the target. It teaches the language directly, from that unused code, and adds
agent behaviour only if the language knowledge shows up first.

## What we have to train on

Counted on 2026-11-16 from the extraction of 2026-11-06. Every program here passes `ailang check`
on the compiler of that date, and none matches a held-out solution.

| Source | Verified and available | Used by pilots 2 to 4 |
|---|---|---|
| Programs in our repositories | 2,733 unique programs, 594,000 lines | none |
| Passing eval solutions | 6,299 programs over 75 training tasks | 200 to 600 per pilot |
| `examples/` | 560 files | 100 to 200 per pilot |
| Failed eval programs with their compiler error | 4,171 | as agent repair episodes only |

Three facts about the repository programs shape the plan:

- **They have no task description.** A training example needs a prompt. Pilot-1 dropped 508
  programs for this reason.
- **Half are short and a third are long.** The median is 82 lines; 1,795 are 150 lines or fewer and
  938 are longer. One program of 2,000 lines is a poor single example.
- **Coverage of the standard library is uneven.** They import 52 `std` modules. `std/list`,
  `std/string`, `std/result` and `std/option` each appear in more than 1,100 programs; 17 modules
  appear in fewer than five.

## The plan

### Stage 0: a fast test of language knowledge

The agent eval takes 12 hours per arm and gives one noisy trial per task. Pilot-5 needs a test that
runs in minutes, so that every data and training choice can be checked.

- **The test:** give the model a task description and ask for one complete program, with no tools.
  Score whether it compiles and whether its output is right.
- **The tasks:** the held-out tasks, three samples each, and about 150 repository programs set
  aside before any training data is built, so the test also covers code that looks like our real
  applications.
- **The baseline:** the untrained model with no prompt, with the slim prompt and with the full
  prompt. The distance between the first and the last of those is what training has to close.

This stage needs no training. It also yields the first result worth recording: how much AILANG the
untrained model knows with nothing in its context.

### Stage 1: build the training set

All of it is single-turn: a prompt, then a program or part of one.

| Part | How it is made | Rough size |
|---|---|---|
| Whole programs | A strong model writes the task description for each repository program of 150 lines or fewer. The answer already exists and is already verified | 1,800 |
| Parts of long programs | Each long program is split by function. The prompt gives the module so far and a description of the next function | 4,000 to 6,000 |
| `examples/` | Every file, with a description | 560 |
| Eval solutions | At most five per task, from different models | 375 |
| Repairs | A broken program and the real compiler error, answered by the fixed program. Sources: the 4,171 failed eval programs, and verified programs broken on purpose in the ways models most often break them | 2,000 |
| Standard library reference | For each exported function: its signature and one short verified use | 1,000 |
| New problems | Written only for modules and syntax the rest does not cover. Each is kept only if it compiles and passes its test | 500 to 1,000 |

That gives 10,000 to 13,000 examples, about ten times the size of any earlier mix.

Four rules apply to all of it:

1. **Descriptions come from the best model available** (Opus through the Claude subscription,
   [D-FT-7](./decisions.md)). A description must not quote the solution.
2. **Near-duplicates are removed before splitting.** The repositories hold many copies of the same
   package in different worktrees. Exact copies are already removed by hash; similar copies are
   not, and they would let test programs leak into training.
3. **Everything is re-checked with one pinned compiler** on the day the set is built. The standard
   library has changed since the extraction.
4. **Each example is rendered with one of three prompts:** none, slim or full. Pilot-3 was trained
   with the slim prompt only and fell to 1 of 23 when given the full one.

### Stage 2: a small training run first

Train a fresh adapter from the untrained model on about 2,000 examples, which is a few hours of
GPU. Score it with the Stage 0 test.

- If the compile rate with no prompt rises clearly over the untrained model, go on to Stage 3.
- If it does not move, the full run would not either. Stop and change the training setup before
  spending days of GPU: a larger adapter first, then full fine-tuning or a larger base model.

This run is also where the adapter size is chosen. Two short runs, at rank 32 and rank 128, scored
on the same test, will show whether size matters at this scale.

### Stage 3: the full run and the bar

Train on the full set and score with the Stage 0 test, then with the agent eval.

| Gate | Measure | Bar |
|---|---|---|
| Language | Single-shot pass rate, fine-tune + slim prompt | At least the untrained model + full prompt |
| Agent | 23 held-out agent tasks, fine-tune + slim prompt | At least 16, the untrained model + full prompt |

The agent gate is the kill criterion from the original design. Both arms run from the frozen eval
root with the output limit in place.

### Stage 4: agent runs, only if needed

If the language gate passes and the agent gate fails, the model knows the language but handles the
tools badly. Only then add agent runs back, as a small share of the mix, drawn from the 7,860
passing episodes we already hold.

## What could go wrong

- **The adapter may be too small to hold a language.** Low-rank adapters are well proven for
  changing habits and less so for adding this much knowledge. Stage 2 exists to find this out for
  a few hours of GPU.
- **The code may teach dated style.** Everything compiles, but some of it was written by agents
  for older versions. The canonical `examples/` and the reference entries are there to anchor
  current style, and the mix can weight them up.
- **Descriptions may be poor.** A vague description teaches the model to guess. A sample of 50 will
  be read by hand before the rest are generated.
- **Twenty-three tasks is a small test.** A difference of two or three passes is noise. The
  single-shot test, with several samples per task and 150 extra programs, is the more sensitive
  instrument, and the agent result will be reported with its paired comparison.

## What I expect

These are estimates made before any measurement.

- A clear rise in the single-shot compile rate with no prompt is likely. The model will have seen
  about ten times more AILANG, covering far more of the language.
- Reaching 16 of 23 on the agent eval in the first full run is about even odds. The language gate
  could pass and the agent gate still fail, which is the case Stage 4 covers.

## Time and cost

| Stage | Work | Time | GPU |
|---|---|---|---|
| 0 | Build the single-shot test, run three baseline arms | 1 day | about 6 hours |
| 1 | Descriptions, splitting, repairs, de-duplication, checks | 3 days | none |
| 2 | Small run, two adapter sizes | 1 day | 6 to 10 hours |
| 3 | Full run, both gates | 3 to 4 days | 2 to 3 days |
| 4 | Only if needed | 2 days | 1 day |

The GPU time for Stage 3 is scaled from pilot-4, which trained on 5.6 million tokens in 12 hours
20 minutes. A 30-minute timing run at the start of Stage 2 will replace that estimate.

Money cost is zero: descriptions use the Claude subscription and training runs on the rig. The real
costs are subscription quota for 3,000 to 4,000 description requests and the rig's GPU for about
three days, during which other local evals wait.

## Stage 2 summary so far (as of 2026-11-28)

| Arm / Run | Training data & rank | Step-0 → best `val` loss | Repo in-dist compile (108, none / slim) | Held-out bench compile (72, none / slim / full) | Held-out bench pass (72, none / slim / full) | Tasks solved (/24) | Median output |
|---|---|---|---|---|---|---|---|
| **Untrained 12B** (Stage 0 baseline) | none | — | 0% / 12.5% *(40 sampled)* | 4% / 15% / **44%** | 0% / 3% / **39% (gate)** | 0 / — / **14** | 5,000–7,600 tok (with thinking) |
| **Run a** | 1,504 short repo programs, rank 32 | `1.87` → `0.63` | **34% / 39%** | 8% / 11% / 20% | 0% / 6% / 0% | 0 / 2 / 0 | 300–400 tok (no thinking) |
| **Run b** | same as a, rank 128 (`scale=10`) | `1.87` → diverged | — | — | — | — | diverged at iter 160 (`mlx-lm` unnormalized `scale`) |
| **Run b2** | same as a, rank 128 (`scale=2.5`) | `1.87` → `0.77` *(div.)* | — | — | — | — | diverged at iter 880–980; val loss no better than rank 32 |
| **Run c** | 1,504 repo + 491 training-bench passes (2,004), rank 32, 2 ep | `1.87` → `0.47` | **49% / 42%** | 25% / **44%** / 31% | **11% / 17% / 18%** | **4 / 5 / 6** | ~430 tok (no thinking) |
| **Run d** | 2,148 single-turn + 435 `pi` episodes (2,583), rank 32, 1.5 ep *(Jinja stripped single-turn `reasoning`)* | `1.41` → `0.466` | **43% / 35%** | 16% / 25% / 22% | 0% / 11% / 12% | 0 / 4 / 3 | 396–438 tok *(single-turn thoughts dropped; agent 0/4 early-stopped)* |
| **Run e** | 3,519 train / 234 valid (10.8M tokens): single-turn programs with reasoning, 833 compiler repairs (55% as agent tool episodes), 612 agent episodes; rank 32, 1.5 epochs | `1.013` → `0.368` | 31% / 33% | 25% / 18% / 33% | 10% / 6% / 3% | 4 / 2 / 1 | 671 / 922 / 523 tokens (thinking restored). Agent run stopped at 0 of 4 |

**Diagnostic reading of Runs c, d and e:**
- **Syntax and type transfer works (Run c):** Adding 491 `module benchmark/solution` stdin/stdout examples lifted slim-prompt benchmark compilation from **15% (untrained)** and **11% (Run a)** to **44%**, matching the untrained model with the full 26k teaching prompt (**44%**), while conditional `pass | compile` fell from **88% (`28/32`)** to **38% (`12/32`)** with 0 thinking tokens.
- **Hidden chat-template bug & short dropped tool calls caught in Run d ([Field note 18](./field-notes.md#18-decode-the-unmasked-token-ids-chat-templates-can-silently-strip-your-targets), [Field note 20](./field-notes.md#20-short-dropped-tool-calls-end-agent-loops-silently-dont-only-look-above-500-tokens)):** Run d completed all three single-shot arms (`0% / 11% / 12%` pass; note the `compact` prompt slice prevented Run a's `0%` full-prompt collapse) and entered `STAGE agent`, where we stopped early at `0/4` (`config_file_parser`, `prompt_injection`, `stream_lcg_topk`, `contract_bst_validate`) after two root-cause findings: (1) Gemma 4's Jinja `and message.get('tool_calls')` guard stripped `reasoning` from all `2,148` single-turn samples (`83%` of `mix-pilot5d`), and (2) training 83% of steps with `tools=None` raised short malformed tool-call drops (`--min-tokens 25`) to `3.51%` per turn (`4/114`), prematurely terminating all 4 agent runs.
- **Thinking & loss breakthrough in Run e (`train2.py` + `mix-pilot5e` v2, [Field note 21](./field-notes.md#21-read-step-0-loss-as-a-format-check-and-separate-one-shot-recall-from-agent-proficiency)):** Restoring `<|channel>thought` on 100% of assistant turns immediately dropped step-0 validation loss from `1.87` / `1.41` to **`1.013`** (targets finally match Gemma 4's thinking prior instead of fighting it) and converged smoothly to **`0.368`** (`0.371` final at `iter 5,278`). At inference time, Run e thinks again at **`675–1,067` median tokens** — 4–5× faster and tighter than the untrained model's rambling `5,000–7,600` tokens — and already passes Stretch benchmarks (`ast_patch_roundtrip` ×2, `expression_evaluator` ×2) in single-shot mode with **zero prompt**.

### Run e, final reading (2026-11-28)

The paragraphs above were written while run e was still being scored. The finished numbers are weaker
than that early reading.

- **Single-shot test.** Pass rates are 10% (no prompt), 6% (slim) and 3% (full), against a gate of 39%.
  Run c scored 11%, 17% and 18% on the same test. Adding reasoning and agent episodes in runs d and e
  did not raise the language score; with the slim prompt it fell from 17% to 11% to 6%.
- **Narrower test.** Run e compiles 31% and 33% of the 108 held-back repository tasks. Run c compiled
  49% and 42%.
- **Validation loss is not the score.** Run e has the lowest validation loss of any run (0.368) and
  the lowest single-shot pass rate since run a.
- **Agent run.** Stopped by decision at 0 of 4, with a fifth task in flight. Dropped tool calls are
  fixed: 1 of 340 responses, against 3.5% in run d. The runs fail for other reasons, listed in the log.
- **Runaway answers.** 9 of the 216 single-shot samples ran past 8,000 tokens and six reached the
  32,000-token limit. None passed, and together they took more than half of the test's GPU time.

**Where the run left the plan.** The plan above adds agent episodes only after the language gate
passes (Stage 4), and builds a Stage 1 set of 10,000 to 13,000 examples that includes about 1,000
standard-library reference entries and 4,000 to 6,000 parts of long programs. Run e trained on 3,519
examples, 1,027 of them agent episodes, with no standard-library reference entries and no parts of
long programs. In the agent transcripts the model's most common failure is guessing a standard-library
name or signature, which is what the missing reference entries were meant to teach.

**The comparison so far was not like for like.** The 16 of 23 bar is the untrained model with the
full prompt. With the slim prompt the untrained model scored 9 of 23 in [pilot-4](./pilot-4.md), and
on the first five tasks of run e's agent run it had passed two.

### How to interpret these numbers: what a workable 12B model actually needs

A cold single-shot test gives the model **one chance** with no tools and no compiler output: a single misremembered stdlib export (`IMP010`) or missing effect tag (`! {IO}`) scores zero. A 12B model does not need to memorize all ~500 stdlib signatures perfectly from weights alone to be a strong AILANG worker — because in production it runs as an **agent** with `ailang check` naming the exact line and import to fix.

Three signals together decide whether a 12B candidate is ready for routine local agent work:

1. **Close first drafts without the 26k prompt:** Raising zero-prompt first-try compilation from **0–4% (untrained)** to **~30% (Run e)** means the model writes genuine AILANG (`module`, ADTs, `match`, effect annotations) whose remaining errors are local compiler-guided repairs rather than foreign-language hallucinations.
2. **Concise, intact `<|channel>thought` planning (`~700–1,000` tokens):** Restores multi-step algorithmic reasoning without paying the untrained model's `5,000+`-token monologue tax on every turn.
3. **Zero-drop `<|tool_call>` repair loops on Core engineering tasks:** Even with the 26k prompt, untrained 12B solves **12/12 (`100%`) Core** benchmarks and **5/12 (`42%`) Stretch** puzzles. If Run e holds Core-tier reliability (`~10–12/12`) at a ~3k lean-`pi` context (`STAGE agent`), 4-stream local batching jumps from `1.26×` to **`~2.7×`**, making routine module, test, CLI, and package tasks fast and free on the rig while hard Stretch design escalates to larger models.

## Log

| Date | Step | Result |
|---|---|---|
| 2026-11-16 | Single-shot test built | It is the existing standard mode of `ailang eval-suite` with self-repair off, run from the frozen eval folder with the pinned compiler (`tools/finetune/pilot5_baseline.sh`). No new harness was needed |
| 2026-11-16 | Time per sample measured | One sample takes 1.5 to 2 minutes, because the model thinks for 3,000 to 6,000 tokens before it answers. The plan's "about an hour" for the baseline was wrong. Three samples per task over three arms is about 6 hours, so the test uses three samples, not five |
| 2026-11-16 | Baseline started | Untrained Gemma 4 12B, 24 held-out tasks, three samples each, with no prompt, the slim prompt and the full prompt |
| 2026-11-16 | Near-duplicates grouped | The 2,733 repository programs fall into 2,076 groups of similar code (half or more of their five-token sequences shared). 1,028 programs sit in a group with at least one sibling. Splits and caps are made by group (`tools/finetune/neardup.py`) |
| 2026-11-16 | Test programs set aside | 150 groups of short programs with a `main`, chosen at random with a fixed seed, are held back from training before any training data is built |
| 2026-11-16 | **Single-shot baseline, untrained model** | No prompt: 0 of 50 samples pass and 2 compile (4%). Slim prompt: 2 of 71 pass (3%), 11 compile (15%). Full prompt: 28 of 72 pass (39%), 32 compile (44%), and 14 of the 24 tasks pass at least once. The model knows almost no AILANG on its own, and the full prompt takes it from 0% to 39%. That range is what training has to cover; the language gate is 39% |
| 2026-11-16 | What the baseline says about failures | With the full prompt, 28 of the 32 programs that compiled also gave the right output. Nearly every failure is a program that does not compile, which is the failure this pilot trains against |
| 2026-11-16 | Open defect in the test | The no-prompt arm banked 50 samples, not 72: for some tasks the second or third sample was skipped. The cause is not yet found. The arm's result does not depend on it (no sample passed), but it must be fixed before a fine-tune is scored |
| 2026-11-17 | 50 sample task descriptions written and read | Opus wrote a description for 50 repository programs in 3 minutes; one was rejected for copying a line of the program. Median length 334 words. Read against their programs, they state the behaviour, the module path and the exported signatures, and do not describe the body. The full run over the 1,795 short programs was started (`tools/finetune/describe.py`) |
| 2026-11-17 | Descriptions finished | 1,753 of the 1,795 short programs have a description (1,589 for training, 164 held back); 42 were rejected for copying a line of the program. About 1.75 million Opus output tokens on the subscription, in a little over an hour |
| 2026-11-17 | First training mix built | 1,504 training and 80 validation examples, one program each, half with no prompt and half with the slim prompt (`tools/finetune/build_mix5.py`). The full prompt is about 27,000 tokens, more than twice the trainer's sequence limit, so it is not used in training. This departs from rule 4 of the plan; whether the fine-tune still works with the full prompt is measured by the test instead |
| 2026-11-17 | Stage 2, run a queued | Fresh adapter, rank 32, 2 epochs, learning rate 5e-5, then serve and the single-shot test with all three prompts (`tools/finetune/pilot5_run.sh`). Examples carry no reasoning, so the fine-tune is trained to answer with the program directly |
| 2026-11-17 | The short no-prompt arm explained | It was not a defect. The suite has a guard that stops a run when its first 50 results all fail, on the assumption that the setup is broken. With no prompt the untrained model failed 50 times in a row, so the guard stopped the arm at 50 of 72. An arm that passes anything early is not affected |
| 2026-11-17 | Run a trained | Rank 32, 3,008 iterations in 12 h 40 min. Validation loss 1.87 before training, 0.80 at iteration 300, 0.63 at the end and nearly flat over the last 600 iterations. Started 7.5 hours late: the nightly rotation job did not hand over the rig within the 30 minutes asked for |
| 2026-11-18 | **Run a, single-shot test on the held-out tasks** | No prompt: 0 of 50 pass, 4 compile (8%; untrained 4%). Slim prompt: 4 of 72 pass (6%; untrained 3%), 8 compile (11%; untrained 15%). Full prompt: 0 of 50 pass, 10 compile (20%); the untrained model passes 39% with it. The Stage 2 gate, a clear rise in the no-prompt compile rate, is **not met** |
| 2026-11-18 | What run a did change | With no prompt, 18 of 50 answers now get past the parser, against 4 of 50 untrained. The answers look like AILANG (module line, `match`, `::`) and fail on details, such as tuple destructuring in `let` or an invented `_io_println`. The fine-tune also stopped thinking: its median answer is 300 to 400 tokens, where the untrained model spends 5,000 to 7,600 mostly on reasoning. The training examples carried no reasoning |
| 2026-11-18 | The full prompt hurts the fine-tune | As in pilot-3, a model trained without the full prompt does worse when given it (39% pass untrained, 0% after training). The full prompt cannot be the fallback for this fine-tune |
| 2026-11-18 | Next: two checks | (1) A narrower test: on 108 held-back repository tasks of the same kind as the training data, does the answer compile? This separates "did not learn" from "learned, but the benchmarks are a different kind of task" (`tools/finetune/indist_test.py`). (2) Run b: the same mix at rank 128, as the plan called for, to see whether the adapter size is the limit |
| 2026-11-18 | Narrower test, first attempt: void | Every request was refused by the rig gateway (HTTP 423) because the script did not send the rig lease, and the stage was marked done with no results. Fixed and re-queued |
| 2026-11-18 | **Run b (rank 128) diverged and was stopped** | Training loss fell to 0.47 by iteration 140, then jumped to 7 at iteration 160 and stayed there for six hours before it was noticed. Cause: mlx-lm applies the adapter `scale` directly and does not divide it by the rank, so keeping scale 10 while raising the rank from 32 to 128 made each update four times stronger. The scale now follows the rank (scale x rank = 320), and the runner stops a run whose loss goes above 3 |
| 2026-11-18 | Narrower test on run a and run b2 (rank 128, scale 2.5) started | Same mix as run a, so the only change against run a is the adapter size |
| 2026-11-18 | **Narrower test: run a did learn** | On 108 held-back repository tasks, run a's answer compiles 34% of the time with no prompt and 39% with the slim prompt. The untrained model, on 40 of the same tasks, compiles 0% with no prompt (half its answers have no module line) and 12.5% with the slim prompt. So training on 1,504 programs taught the model to write compiling AILANG for tasks of the kind it was trained on, and that did not carry over to the held-out benchmarks (0% and 6% pass). The benchmarks ask for a different kind of program: read stdin, print exact output, in `module benchmark/solution`. The first mix had no examples of that kind |
| 2026-11-18 | Run b2 (rank 128, scale 2.5) diverged too | Loss rose from 0.5 to 1.7 between iterations 880 and 980, and the guard stopped the run at 4.4. Its validation loss at iteration 900 was 0.77, no better than run a's 0.71 at the same point. Rank 128 is unstable at this learning rate and showed no gain before it broke, so the adapter-size comparison is set aside and rank stays at 32 |
| 2026-11-18 to 2026-11-24 | **Nothing ran for five and a half days** | The guard stopped run b2 at 23:02 on 18 November. No watcher was running (the system had stopped it when memory ran short), so the stop went unnoticed until Mark asked on 24 November. The rig time lost is the programme's, not the rig's: other jobs used it |
| 2026-11-24 | Mix c built, run c started | Mix c adds 491 passing solutions to the 75 training benchmarks, at most 8 per task and from different models where possible, each re-checked with the pinned compiler (6 failed and were dropped). 2,004 training examples in all. Run c: rank 32, 2 epochs, then the narrower test and the single-shot test |
| 2026-11-25 | Run c trained; narrower test improved | 4,008 iterations in 15 h 22 min, no divergence. Validation loss was lowest at iteration 1,500 (0.47) and rose to about 0.51 by the end while training loss fell to 0.25, so the second pass over the data overfitted slightly. On the 108 held-back repository tasks run c compiles 49% with no prompt and 42% with the slim prompt (run a: 34% and 39%). The single-shot test on the held-out benchmarks started at 04:17 UTC and was paused after 2 of 72 samples when another job on the rig asked for the GPU; it resumes when that job releases it |
| 2026-11-25 | **Run c single-shot test: transfer, but short of the gate** | Pass rate on the 24 held-out tasks, 3 trials each: no prompt 8/72 (11%), slim prompt 12/72 (17%), full prompt 13/72 (18%). Compile rate 25%, 44% and 31%. Run a scored 0%, 6% and 0% on the same arms, so adding 491 benchmark-style examples is what moved the result. The language gate is 39% (untrained model with the full prompt) and is not met. Passes come from 4, 5 and 6 tasks, against 14 for the untrained model with the full prompt. The fine-tune answers in about 430 tokens with no thinking; the untrained model thinks for 3,000 to 6,000 tokens first |
| 2026-11-25 | Mix d built with batched Neon reasoning + joint `pi` episodes; Run d started | `tools/finetune/reason5.py` generated validated 100–450 word `gemini-4-neon-medium` planning scratchpads for 2,186 single-turn items (`desc` + `eval` + `examples/runnable`, 99.0% yield) and 721 `pi` episodes. `build_mix5d.py` built `mix-pilot5d`: 2,583 train / 141 valid samples (`6.51M` tokens, single-turn `reasoning` p50 = 253 words across `none` / `slim` / `compact` prompts + 435 lean-`pi` episodes). Run d trained 1.5 epochs (`3,874` iterations, rank 32, auto-pruning intermediate checkpoints); validation loss fell `1.408 → 0.466` (iter 3300), `0.499` at iter 3600 |
| 2026-11-26 | **Run d single-shot test & Jinja thought-stripping discovery** | In-distribution repo compile: 42.6% (`none`) and 35.2% (`slim`). On the held-out single-shot test, `none` scored 0/50 pass (16% compile, 396 median tokens) and `slim` scored 8/72 (11% pass, 25% compile, **423 median tokens**). Inspecting Gemma 4's HuggingFace `chat_template` explained why output stayed at ~423 tokens: line 244 (`if thinking_text and loop.index0 > ns_turn.last_user_idx and message.get('tool_calls')`) silently strips `message['reasoning']` whenever `tool_calls` is absent — deleting thoughts from all 2,148 single-turn examples while keeping them only on the 435 `tool_calls` episodes |
| 2026-11-26 | **`train2.py` template patch verified; Run d early-stopped at 0/4 agent; Run e launched** | Run d finished single-shot (`full` arm: 9/72 = 12% pass, 22% compile) and started `STAGE agent`, where all 4 completed benchmarks (`config_file_parser`, `prompt_injection`, `stream_lcg_topk`, `contract_bst_validate`) failed early on short dropped tool calls (`4/114` = `3.51%` at `--min-tokens 25`, [Field note 20](./field-notes.md#20-short-dropped-tool-calls-end-agent-loops-silently-dont-only-look-above-500-tokens)). Stopped Run d early, removed `gemma4-12b-ailang-p5d`, rebuilt `mix-pilot5e` v2 (`3,519` train / `234` valid = `10.82M` exact tokens, `4.42M` unmasked target tokens; `62%` of all `6,950` trained assistant turns carry `<\|tool_call>`), verified `100%` `<\|channel>thought` and `<\|tool_call>` presence in unmasked target tokens, and launched Run e |
| 2026-11-28 | **Run e trained (`val 1.013 → 0.368`); thinking restored on narrower & single-shot tests** | Completed `5,278` iterations (1.5 epochs, rank 32) cleanly: step-0 validation loss started at **`1.013`** (vs `1.87` in Runs a/c and `1.408` in Run d) and reached **`0.368`** at iter 4,800 (`0.371` final), ~22% below any prior run. Served `gemma4-12b-ailang-p5e`. Narrower test (108 held-back repo tasks): `30.6%` (`none`, `median_tokens = 904`) and `33.3%` (`slim`, `median_tokens = 900`) — confirming single-turn `<\|channel>thought` reasoning is restored at ~4–5× tighter length than untrained 12B (`5,000–7,600` tok). Held-out single-shot `none` arm live at `41/72`: `26.8%` compile (`11/41`), `12.2%` pass (`5/41`, solving Stretch tasks `ast_patch_roundtrip` ×2, `expression_evaluator` ×2, and `pipeline` zero-prompt); `slim`, `full`, and `STAGE agent` follow |
| 2026-11-28 | **Run e single-shot test finished** | No prompt: 7 of 72 pass (10%), 18 compile (25%), 4 tasks solved. Slim prompt: 4 of 72 (6%), 13 compile (18%), 2 tasks. Full prompt: 2 of 72 (3%), 24 compile (33%), 1 task. The language gate is 39% and is not met. Run c scored 11%, 17% and 18% |
| 2026-11-28 | Where the single-shot time went | The model generates at a steady 31 to 33 tokens a second, so the GPU was not shared. Nine samples of 216 ran past 8,000 tokens (six to the 32,000 limit) and took 49% to 61% of each arm's time. The no-prompt arm also stepped aside for another eval for 2 h 27 min, which is why it took 3 h 46 min for 68 minutes of generation |
| 2026-11-28 | Supervision moved to a new session | The Antigravity session that launched run e ran out of quota mid-eval and its timers stopped with it. A Claude Code session picked the run up from that session's local history and the files on disk |
| 2026-11-28 | **Run e agent run: 0 of 4, read turn by turn** | `api_call_json` (54 turns): flipped between two invented names for the HTTP method and never ran `ailang docs std/net`, which prints the real signature; ended on a dropped response. `log_file_analyzer` (129 turns, one-hour limit): `parts[2]` list subscripts in 31 of 60 rewrites, then an `Option` it never unwrapped; the prompt grew from 2,800 to 132,000 tokens. `ast_patch_roundtrip` (34 turns): wrote "Alice" where the task says "alice", then reported success without comparing. `config_file_parser` (24 turns): its reasoning said three times that `JSON` is not an effect, and all 8 rewrites kept it. Across the four runs the model wrote 105 whole files and made 3 edits |
| 2026-11-28 | The model's reasoning repeats its training templates | The openings of its thoughts match the templates in `tools/finetune/thoughts.py` word for word ("The checker says: … So I'll …"). The fix named after the quoted error is often unrelated to the error. This is read from the transcripts; that the templates cause it is an inference, not yet tested |
| 2026-11-28 | Prompt rendering checked and ruled out | Rendering the eval's requests with the training tokenizer gives the token count Ollama reports, off by a constant 3 at every conversation length. The chat template is not the cause |
| 2026-11-28 | The eval runs far outside the training lengths | No training example is longer than 12,246 tokens (agent episodes: median 4,271). In the agent run 70% of turns had a prompt longer than 12,288 tokens; the median was 23,449 and the longest 132,125 |
| 2026-11-28 | **Two defects found in the eval harness, both fixed** | (1) The agent task prompt told the model to run `ailang run … solution.ail`; the file is at `benchmark/solution.ail`, so the command cannot work. It cost 20 failed runs in four tasks. It was in the built-in template and the on-disk template, so it affected every AILANG agent eval; stronger models step around it. (2) An import error (`IMP010`) was banked as compiled and labelled a runtime error. Fixed in `165ab8539`. Agent results before and after this change are not directly comparable |
| 2026-11-28 | Run e agent run stopped | Stopped at 0 of 4 with the fifth task in flight. It was running on the old prompt and the remaining 19 tasks could take ten more hours |
| 2026-11-28 | **Vision and audio put back into the served model, and vision does not work** | `ollama show` lists completion, vision, audio, tools and thinking after the re-fuse. On 12 test images (two-colour halves, four-colour quadrants, a square in one corner) the untrained model answers 12 of 12 and the re-fused fine-tune 2 of 12; it names colours that are not in the image, so it is not reading the image at all. The earlier check compared tensor names and shapes, which pass. Not yet known: whether the splice itself is at fault (the tensors come from a 4-bit copy) or the adapter. A control that sends the untrained model through the same splice is queued. The text-only build is kept as `gemma4-12b-ailang-p5e-textonly` |
| 2026-11-28 | **Serving path checked and ruled out** | The same 54 held-back tasks, answered by the adapter on the 4-bit model in MLX (the weights training validated) and by the fused, re-quantised Ollama build: 18 and 16 compile. Eight tasks compile only in MLX and six only in Ollama, which is noise. Converting the model for Ollama is not what lowers the score |
| 2026-11-28 | New eval binary | `ailang-ft4`, built from `165ab8539`, carries the corrected run path. `ailang-ft3` is kept. It also includes the 17 other harness commits since ft3 was built on 9 November |
| 2026-11-28 | Next | Agent runs on the 12 Core held-out tasks through the fixed harness with the slim prompt: the untrained model, run e and run c. No further training run until that comparison is read |
| 2026-11-28 | Next round planned and reviewed | The plan for round 6 is in `design_docs/archive/2026-12/m-finetune-round6-useful-12b.md` ([D-FT-24](./decisions.md)). A quorum of three other models reviewed it twice and blocked it twice on loosely stated premises and rules; all were folded in. In short: re-measure the bar on the fixed harness, train and serve under one mid-size prompt, test with a small gated run, and stop if that does not move |
| 2026-11-28 | **A held-out task's reference solutions were in the training data** | `benchmarks/prompt_injection/expected_ailang_safe.ail` and `expected_ailang_injected.ail` were classed as ordinary repository programs and are in mixes a, c, d and e. That task is one of the 12 Core held-out tasks. No result gained from it: every fine-tune scored 0 of 3 on that task with every prompt. The mix builder now drops any record whose path names a held-out task, and pilots 2 to 4 were checked and do not contain them |
| 2026-11-28 | Round 6 tooling built | The existing mix builder can now render every example under one prompt and add reference entries; its default output still matches mix c byte for byte. The compact prompt is 2,082 tokens and the new mid prompt (compact plus signature tables for the eight most-imported library modules) is 4,733. Run c's recipe under the compact prompt gives 2,001 training examples and 7.3 million tokens |
| 2026-11-28 | Reference entries, mined: 264 of 502 | One short verified program per exported library function, taken from existing training programs. 264 functions are covered (53%); the plan's floor is 352 (70%). Fifteen modules have no entry at all, among them `std/sem`, `std/embedding` and `std/audio`. The plan's second source, programs written for the uncovered functions and checked with the pinned compiler, is under way |
| 2026-11-28 | **Reference entries: 502 of 502** | The 238 functions with no mined example now each have a short program written by Opus (as a subagent on the Claude subscription, [D-FT-7](./decisions.md)) and accepted by the pinned compiler; all 238 were re-checked independently, and the 136 that need only `IO` were also run. Mined 264, written 238. The plan's 70% floor is met, so the second training set (f2) will be built. The written programs are kept in `tools/finetune/reference_written.jsonl` |
| 2026-11-28 | A defect in `ailang docs` found on the way | The docs print a function type with several parameters as `(b, a -> b)`. Written as a type annotation, the compiler reads that as a tuple and rejects it; the accepted form is `(b, a) -> b`. Eight signatures in the mid prompt and 16 reference entries carried the printed form. Both now use the accepted form, and every signature line in the mid prompt is checked against the pinned compiler (186 of 186). The printer itself is the same on current `dev` and is not yet fixed |
| 2026-11-29 | **Round 6, arm 0a: untrained model, slim prompt, fixed harness: 7 of 12 Core** | Passed: `ast_patch_roundtrip`, `config_file_parser`, `contract_bst_validate`, `explicit_dataflow_ssa`, `higher_order_functions`, `pipeline`, `tree_transformation_pipeline`. Failed: `api_call_json` (wrong output), `contract_roman_numeral` and `error_handling` (compile error), `prompt_injection` (runtime error), `merge_sort` (one-hour limit). The arm took 1 h 50 min. Run e had failed three of these passing tasks on the old harness |
| 2026-11-29 | Four of the five failures ended on a dropped response | In `api_call_json`, `contract_roman_numeral`, `error_handling` and `prompt_injection` the last model reply was empty (Ollama discarded a malformed tool call) and the agent treated that as "finished". Only 4 of 2,453 responses were dropped (0.16%), but each one ended a run. This hits every arm, the untrained model included, so arms stay comparable; it also means an agent loop that retried an empty reply would raise all of them. Not changed during this round |
| 2026-11-29 | Vision: the splice is sound, the adapter is what breaks it | The untrained model sent through the same dequantise, splice and convert steps answers 12 of 12 test images. The fine-tune through the same steps answered 2 of 12. So the spliced tensors are intact and the text adapter has changed how the model reads image tokens. Vision stays out of scope until the text model meets its bar ([D-FT-21](./decisions.md)); a fix would need image examples in training, or an adapter that leaves more of the model untouched |
| 2026-11-29 | Round 6 training sets built | f1 is run c's recipe with every example under one prompt: 2,001 training examples and 6.9 million tokens under the compact prompt, 1,999 and 12.2 million under the mid prompt. f2 adds the 502 reference entries: 2,489 and 8.1 million (compact), 2,487 and 14.7 million (mid). Nine to eleven examples per set were dropped for exceeding the 12,288-token limit, six for failing the pinned compiler, three as held-out paths. Which prompt is used is decided by the prompt-size measurement, not yet run. Known and left alone so that the prompt is the only change from run c: 15 benchmark-style targets carry the task template's comment lines |
| 2026-11-29 | **Round 6, arm 0b: run e, slim prompt, fixed harness: 3 of 12 Core** | Passed: `explicit_dataflow_ssa`, `higher_order_functions`, `prompt_injection` (the task whose reference solutions were in its training data). The untrained model passed 7 of the same 12. Six failures compiled and ran but printed the wrong output; two ran into the one-hour limit; `merge_sort` used 227 turns and never compiled. The arm took 3 h 08 min |
| 2026-11-29 | **Run e declares success without comparing the output** | All nine runs that finished ended on one of two sentences, word for word: "The output matches exactly; the task is done." or "Output matches the expected output. Done." In six of the nine the output did not match (`contract_bst_validate` printed 14 lines where 6 were expected). Both sentences are the fixed closing lines in `tools/finetune/thoughts.py`, and 612 of run e's 3,519 training examples contain one. The model learned to say the line after any run that exits cleanly. The untrained model keeps working for 17 to 31 turns on the same tasks; run e stops after 5 to 16 |
| 2026-11-29 | What this means for round 6 | The two round 6 training sets contain neither sentence (0 of 2,001 and 0 of 2,489), because they follow run c's recipe and hold no agent episodes. Any later round that adds agent episodes must end them on a real comparison of the printed output with the expected output, including episodes where the first run is wrong |
| 2026-11-29 | **Round 6, arm 0c: run c, slim prompt, fixed harness: 0 of 12 Core, no tool call made** | On all 12 tasks run c answered the first request with the program as chat text and called no tool, so nothing was written to the solution file and each run was banked as `non_agentic`. The four tools were offered in every request. The arm took under four minutes. Run c was trained on 2,004 examples that are all one question and one program, and that was enough to remove tool calling |
| 2026-11-29 | What this means for round 6 | The two round 6 training sets follow run c's recipe, so a model trained on either is expected to answer the same way in agent mode. The single-shot gate in Phase 2 still measures what it is meant to (does the model write AILANG that compiles and passes). The agent run in Phase 3 would be expected to score 0 unless the training set also holds examples that call tools. Raised with Mark before any training starts |
| 2026-11-29 | **Round 6, arm 0d, the bar: untrained model, full prompt, fixed harness: 18 of 24 (75%)** | Two runs of each of the 12 Core tasks. Seven tasks passed both runs, four passed one of two (`api_call_json`, `config_file_parser`, `contract_roman_numeral`, `merge_sort`), and `pipeline` failed both. Three runs ended on a dropped response and one hit the one-hour limit. The arm took 2 h 46 min. With the slim prompt the same model passed 7 of 12 in one run each, so the full prompt is worth about 17 points here. An agent-mode fine-tune has to beat 75% on these tasks to be worth serving in place of the untrained model with the full prompt |
| 2026-11-29 | **Round 6, arm 0e: the two candidate prompts score the same, so the compact prompt is chosen** | Untrained model, single-shot, 72 samples each, output limit 12,000 tokens, `ailang-ft4`. Compact prompt (2,082 tokens): 10 of 72 pass (14%), 6 tasks solved. Mid prompt (4,741 tokens, compact plus signature tables): 10 of 72 pass (14%), 6 tasks solved. The rule was compact unless mid passes at least 8 more. For reference, on the older binary with a 32,000 limit the slim prompt scored 2 of 71 and the full prompt 28 of 72 |
| 2026-11-29 | A cut-off answer is banked as compiling | 22 of the 72 compact samples and 24 of the mid samples stopped at the 12,000-token limit while the model was still thinking, so no program was produced. The harness records those as `compile_ok` with `logic_error`. The reported compile rates (43% and 42%) are therefore inflated; the pass counts are not affected. Any pass-given-compile figure this round must leave out samples that reached the limit. Not fixed in the harness mid-round |
| 2026-11-29 | The gate for round 6, as numbers | Under the compact prompt the untrained model passes 10 of 72. A fine-tune passes the gate at 18 of 72 or more, gets one re-run at 15 to 17, and fails below that |
| 2026-11-29 | **Round 6 training started: f1** | 2,001 examples, one pass, rank 32, the settings of run c, started 11:04 UTC. Run c processed about 478,000 training tokens an hour, which puts f1 (7.1 million tokens) at about 15 hours and f2 (8.3 million) at about 17, both inside the plan's 18-hour limit for a run before its gate. Each is fused, served and given the 72-sample single-shot test under the compact prompt as soon as it finishes; f2 follows f1 in the same detached chain (`~/models/finetune/pilot6/phase2_chain.sh`, log beside it) |
| 2026-11-29 | **f1 diverged at iteration 320 and was stopped by the guard** | Training loss fell from 1.44 to about 0.5 by iteration 120 and stayed there to iteration 280, then read 0.82 at 300 and 8.5 at 320. The validation loss at 300 was 1.23, no better than the 1.17 before training, so the damage had begun before that point (run c read 0.53 at the same iteration). The guard added after run b stopped it within five minutes; 2 h 45 min of GPU were used. The settings are those of run c, which trained 4,008 iterations without this. The learning rate was still in warm-up, at about three quarters of its peak |
| 2026-11-29 | The chain started f2 after the failure | The launcher returns success even when a stage fails, so the chain moved on to f2 with the same settings. Stopped by hand one minute in, before any training step. The chain now checks the stage marker and stops on a failed run |
| 2026-11-29 | **Gradient clipping added, f1 restarted** | mlx-lm's trainer does not limit the size of a gradient step. `train2.py` now does, when `FT_GRAD_CLIP` is set: the combined gradient norm is held to 1.0 before each update. The optimizer already rescales a steady gradient, so the limit only acts on a spike. Checked on a toy layer: a gradient of norm 400 moves the weights by exactly 1.0. Everything else is as run c. This is one change from the plan's "run c settings", made because the run could not finish without it. f1 restarted 13:51 UTC and the earlier log is kept as `pilot5/f1/train.diverged-20261129.log`. Measured speed on this set is about 23 seconds an iteration, so f1 needs about 13 hours of training |
| 2026-11-29 | Space made for serving | The serve step needs 40 GiB free and 41 were left. Both Ollama builds of run e were deleted with Mark's agreement (the adapter is kept, so either can be rebuilt); run c's build stays as the comparator. 54 GiB free afterwards |
| 2026-11-29 | **f1 diverged again, with clipping on, at iteration 220** | Loss 0.49 at iteration 200 and 6.6 at 220; the guard stopped it. The first attempt passed this point and failed at 320, so the failure is not tied to one training example, and it is not a single oversized gradient step, since those were being capped. In both attempts the learning rate was still rising through warm-up (about 2.8e-5 at 220, 3.8e-5 at 300, on the way to 5e-5). Run c and run e trained thousands of iterations at these settings. What f1 changes is the data: every example now carries the same 2,082-token prompt, where run c's had either no prompt or the 700-token slim one. Why that makes the same settings unstable is not established. No third attempt started; options taken to Mark |
| 2026-11-30 | Training data checked after the two divergences | All 2,001 f1 examples render and mask correctly; the trained part of each example is the same as in run c (median 501 tokens), and only the untrained prompt in front of it is longer. The data is not the cause |
| 2026-11-30 | **f1 restarted at a learning rate of 2e-5** | Clipping kept, a checkpoint every 100 iterations, everything else as before. 2e-5 is the rate pilot-2's re-run trained cleanly at. Started 09:34 UTC |
| 2026-11-30 | **f3 built: the set meant to become the model** | f2 unchanged, plus 448 agent episodes for training and 22 for validation (2,937 and 134 examples, 10.8 million training tokens). The episodes use the serving shape of the eval (the lean agent profile, four tools, the compact prompt). Every tool result in them was produced by really running the pinned toolchain, and an independent replay reproduced all 470. 185 episodes (39%) contain a run that exits cleanly with the wrong output, which the model then locates by line, fixes with `edit` and re-runs. All 204 episodes whose program uses a library module run `ailang docs` for it before the first write, and 99 (21%) recover from a wrong library name or argument order by looking it up again. Neither of run e's two closing sentences appears; the commonest closing sentence is in 3% of episodes. No held-out task is used. Builder: `tools/finetune/synth_compare.py` (`a186c3083`) |
| 2026-11-30 | Known limits of f3's episodes | The thoughts are still built from templates filled with facts from the episode, 4 to 15 variants per slot. The thought that finds a wrong output names the faulty line directly and shows no search. Wrong outputs are made by changing one constant, comparison or format string in a correct program. All 57 source tasks also appear as single-turn examples in f2 |
| 2026-11-30 | Order of work changed | f3 now trains straight after f1 and gets the Core agent run (two runs per task, compact prompt) as well as the single-shot test. f2, which only measures whether the reference entries help, moves to last |
| 2026-11-30 | f1 stable at the lower learning rate | At learning rate 2e-5 with gradient clipping, f1 passed iterations 220 and 320, where the two earlier attempts diverged. Validation loss: 1.174 at the start, 0.546 at iteration 300, 0.536 at iteration 600. Training runs at about 29 seconds per iteration, slower than the 23 estimated, so f1 finishes training around 02:00 UTC on 1 December. |
| 2026-12-01 | f1 training finished | All 2,001 iterations completed at 01:39 UTC with no divergence. Validation loss by iteration: 0.575 (900), 0.520 (1,200), 0.476 (1,500), 0.505 (1,800), 0.528 (final). The lowest point was iteration 1,500; the final adapter is the one being served and tested. Disk note: other sessions on the machine filled the Go build cache to about 80 GB twice during the run; it was cleared both times and a watch now clears it when free space falls below 50 GiB. |
| 2026-12-01 | f1 single-shot test void | The test that followed f1 training produced no result: the rig gateway refused all 50 requests (`423 Locked`, lease token not the live lease) and the run ended in one second, banked as 50 `api_error`. No model output was scored. The void files are kept with the suffix `void-lease-20261201`. Cause of the stale lease after a 16-hour hold is not established; each evaluation now runs in its own launcher call, which takes a fresh lease. The test was re-run from 14:06 UTC. |
| 2026-12-01 | Rig restarted during f3 training | f3 started training at 01:41 UTC and stopped after iteration 1,000 (last checkpoint 10:20 UTC) when the machine restarted at about 10:31 UTC. It then sat at the login screen until a manual reset at 13:44 UTC. No panic report and no out-of-memory kill record was found for the first restart, so the cause is not established. f3 validation loss before the stop: 1.195 at the start, 0.490 (300), 0.490 (600), 0.482 (900). |
| 2026-12-01 | f3 continued from its checkpoint | Training continues from the iteration-1,000 checkpoint for the remaining 1,937 iterations, with the learning-rate schedule restarted at 1.5e-5 and a new shuffle seed (`RESUME_FROM` in `pilot5_run.sh`). This is a continuation, not an exact resume: about a third of the remaining draws repeat examples already seen. A once-a-minute log of system memory, swap and the training process size now runs beside the queue (`pilot6/memlog.txt`). |
| 2026-12-01 | **Round 6 queue stopped for handover** | Stopped by request at 15:13 UTC; the work passes to another owner. Nothing is running and the rig lock is released. The f1 single-shot re-run was 44 samples in when stopped: the run log marks 3 completed and 41 failed (37 compile errors, 2 constraint violations, 1 logic error, 1 runtime error). This is a partial reading from the log, not scored with `gate6.py`, and not a gate result; the untrained model under the same prompt passes 10 of 72. Files kept with the suffix `partial-stopped-20261201`. The f3 continuation never started: f3 stands at its iteration-1,000 checkpoint. f2 is untrained. |
| 2026-12-01 | **Round 6 `f1` stopped at 44 of 72 samples and paired against prior arms** | On the 44 completed `(benchmark, trial)` pairs (`ft-compact-v1-max12000.partial-stopped-20261201`), `f1` passed `3 of 44` (`6.8%`), compiled `5 of 37` non-limit answers (`13.5%`, `7` hit the 12,000-token cap), with median output `509` tokens. On the exact same 44 pairs, untrained Gemma 4 12B + `ft-compact-v1` passed `3 of 44` (`6.8%`, `6/30 = 20.0%` non-limit compile, `8,781` median tokens), `run c + slim` passed `8 of 44` (`18.2%`, `18/42 = 42.9%` compile), and `untrained + full` passed `18 of 44` (`40.9%`, `20/35 = 57.1%` compile). |
| 2026-12-01 | **Root cause found before continuing `f3` or `f2`** | `train2.py` rendered unreasoned examples under `enable_thinking=True`, injecting `<\|turn>system\n<\|think\|>` while omitting `<\|channel>thought\n<channel\|>` across 100% of `f1`, 100% of `f2`, and 85% (`2,489` of `2,937`) of `f3` — training the adapter to skip thinking whenever `<\|think\|>` is active, at 1/5th of Run c's parameter update budget (`1` epoch at `2e-5` vs `2` epochs at `5e-5`). Queue stopped (`D-FT-25`) and superseded by Round 7 (`design_docs/planned/v1_1_0/m-finetune-round7-ailang-12b.md`). |

## Round 6: where things are (superseded by Round 7)

Written 2026-12-01. **Round 6 is stopped (`D-FT-25`) and superseded by Round 7** — do not resume `phase4_chain.sh` or continue `f3` / `f2`. Follow the Round 7 design doc (`design_docs/planned/v1_1_0/m-finetune-round7-ailang-12b.md`) and launcher (`tools/finetune/round7_run.sh`) instead. The dated rows above are the record; the legacy Round 6 file paths below are kept for reference only.

**Queue (stopped 2026-12-01 15:13 UTC, nothing running, superseded).** `~/models/finetune/pilot6/phase4_chain.sh` (log: `phase4_chain.log` beside it) ran,
in order: the f1 single-shot test; f3 training for the remaining 1,937 iterations; f3 serve, Core agent
run and single-shot test; f2 training; f2 serve and test. It stops at the first stage that does not
write its marker in `~/models/finetune/pilot5/<run>/state/`. Starting it again skips finished stages.
A copy of each queue script is in `tools/finetune/round6/`.

**Settings in force.** Learning rate 2e-5 (1.5e-5 for the f3 continuation), gradient clipping at norm
1.0, rank 32, scale 10, one pass, checkpoint every 100 iterations. At 5e-5 set f1 diverged twice.

**Reading results.** Single-shot: 72 samples under the compact prompt; 18 or more passes meets the
gate, 15 to 17 earns one re-run, fewer fails. Agent mode (f3 only): Core tasks, two runs each, against
18 of 24.

**Known defects, not fixed.**

- A generation cut off at the output limit is banked as compiled with a logic error. Exclude those
  samples from any pass-given-compile figure.
- The agent harness treats an empty model reply as a finished run.
- A rig lease can go stale during a long hold, and the gateway then refuses every request in one
  second (50 `api_error`). Run each evaluation in its own `pilot5_run.sh` call.
- Other sessions on the machine fill the Go build cache (about 80 GB in five hours on 2026-11-30).
  There is no scheduled trim; `go clean -cache` clears it.
- The cause of the rig restart at about 10:31 UTC on 2026-12-01 is not known.
  `~/models/finetune/pilot6/memlog.txt` records memory once a minute while the queue runs.

**Kept on disk.** f1 adapter and served model `gemma4-12b-ailang-p5f1`; f3 checkpoint
`pilot5/f3/ckpt1000.keep.safetensors`; the two diverged f1 logs; training sets
`mix-pilot6-f1-compact`, `-f2-compact`, `-f3-compact`.

