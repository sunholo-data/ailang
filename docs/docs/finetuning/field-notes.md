---
sidebar_position: 2
title: Field notes (what fine-tuning is like day to day)
description: Lessons from running AILANG fine-tunes, each drawn from something that actually happened - where the time goes, why the score lies, and the habits that kept the work honest.
reviewed: 2026-12-02
reviewBy: 2027-03-02
tier: internal
---

# Field notes: what fine-tuning is like day to day

The pilot pages tell each run's story in order. This page pulls out what those stories teach. Every
lesson comes from something that actually happened in this project, with the numbers we measured,
and links to the page where it happened.

The short version: **training is the easy part.** Most of the work is building data you can trust,
and finding out what a score actually means.

## 1. Most of the time is not training

One full cycle of [pilot-3](./pilot-3.md), from its own log:

| Step | Took | Uses |
|---|---|---|
| Run the previous model on the 57 training tasks, recording every request | 8 h 38 min | GPU |
| Turn the recording into 349 broken-file items | 4 min | CPU |
| Have Opus repair each one, keeping only verified fixes | 29 min | Claude subscription |
| Build episodes, thoughts and the training mix | 6 min | CPU |
| Train (784 samples, one epoch) | 7 h 58 min | GPU |
| Package the model for serving | 75 s | GPU |
| One held-out evaluation run (24 tasks) | 5 h 39 min | GPU |

Training is a third of the GPU time. Collecting and evaluating take the rest, and the hours in
between go on reading transcripts and fixing what the numbers turned out to hide.

## 2. The score is a symptom: read what the model actually did

A pass rate says *that* something failed, never *why*. Three times, the obvious reading was wrong:

- **Pilot-1 scored 0/24** in agent mode. The model was fine: a session gate in the agent harness
  refused every file write until the model sent an acknowledgement it was never trained to send
  ([pilot-1](./pilot-1.md), [D-FT-6](./decisions.md)).
- **Pilot-1's tool calls vanished at random.** It was trained with thinking off and served with
  thinking on, so the server sometimes filed its tool calls as "thoughts"
  ([D-FT-8](./decisions.md)).
- **Pilot-3 "read the file, then stopped"** in 4 of 24 runs. It had not stopped. It wrote
  thousands of tokens of program inside a `write` call that ran away or ended malformed, the
  server's parser dropped it, and the harness read the empty reply as the end
  ([pilot-4](./pilot-4.md)).

**The habit:** record the raw requests and responses of every eval, and read a few failures before
theorising. Every held-out run is now traced, and dropped tool calls are counted automatically.

## 3. Your first theory is often wrong, so test it cheaply

For pilot-3's early stops, we had a neat explanation: in 38% of training samples, the step after
reading the file was masked from training, so the model never learned "after reading, write".
It fit the numbers. A 10-minute probe replayed the exact moment, after reading, on 16 training tasks.
Both models wrote every time, so the theory was wrong.

**The habit:** before acting on an explanation, find the smallest experiment that could prove it
wrong, and run that first.

## 4. Train in exactly the format you serve

The model learns the exact token sequence it is shown. Small mismatches between training and serving
become behaviour:

- Gemma 4's chat template adds an empty thinking block when asking for a reply, but not inside a
  finished conversation. Stock prompt-masking therefore hid the first 4 target tokens, including the
  tool-call token, on 1,497 of 2,193 pilot-1 samples ([pilot-1](./pilot-1.md)).
- Training cuts over-long samples **from the end**. In pilot-3's on-policy samples the end is the
  verified fix, the only part with a loss. 17 samples would have trained on nothing
  ([pilot-3](./pilot-3.md)).

**The habit:** render training samples with the same code path and tokenizer as training itself.
A character-count estimate flagged 22 too-long samples; the real tokenizer found 16.

## 5. Train on the model's own mistakes

Pilot-2 learned the agent protocol (0 protocol misses) but scored 4/24. Its failures were mostly
syntax borrowed from other languages, and its repair data barely covered them: 26 parse-error
episodes out of 1,671. The data showed someone else's mistakes, not the model's.

Pilot-3 ran pilot-2 on the training tasks, kept every file it wrote, had Opus repair the broken
ones, and trained on those repairs. The model's own wrong attempt stays in each episode as
context, with no training loss, so it sees the mistake without learning to make it. Result: **4/24 →
10/24**, six tasks newly passing and none newly failing. Pilot-4 repeats this with pilot-3's
mistakes, pooled with the first round.

## 6. Never train on what you test

24 benchmarks were set aside before any data was built ([D-FT-H](./decisions.md)). Each tool refuses
to collect, extract or probe them. When we needed transcripts of held-out failures to diagnose the
early stops, that run went to a scratch folder that never feeds training.

## 7. Verify every example, even from the best model

Training data comes from the strongest models available ([D-FT-7](./decisions.md)), but nothing is
kept on trust. An Opus repair is kept only if it compiles **and** prints exactly the expected output:
348 of 349 passed in pilot-3. Even the best model needs managing as a tool. Asked to fix code with
its tools switched off, Opus spent 15 minutes writing pretend tool calls as text. Telling it
plainly that it had no tools fixed that: 7.5 seconds per repair.

## 8. Harness bugs look exactly like model results

Some of the biggest swings came from the plumbing, not the model:

- A deprecated logging library printed a notice above **every** tool result in every agent eval, on
  every model. Fixed in [#2151](https://github.com/sunholo-data/ailang/issues/2151); pilot-2's base
  numbers saw it, so base was re-run from scratch.
- The prompt loader silently fell back to the full teaching prompt on a bad version name, so an arm
  could run the wrong prompt without anyone knowing. Every arm now checks the prompt version it
  banked.
- A collection script replaced the rig lock's release hook with its own, leaving the GPU "taken" by
  a process that had exited.
- The agent task prompt told every model to run `ailang run … solution.ail` when the file was at
  `benchmark/solution.ail`. Strong models corrected the path in one turn, so nobody saw it. A
  fine-tuned 12B model followed it literally and lost 20 runs in four tasks (pilot-5 run e, fixed
  in `165ab8539`).
- An import error was banked as "compiled, failed at runtime", because two separate checks each
  looked for the words "parse error" or "type error" and an import error says neither.

**The habit:** before trusting a comparison, check the arms differ only in what you meant to change.

## 9. One try per task is noisy: count the flips

Each held-out task runs once, so a single pass or fail is partly luck. A total like 10/24 against
4/24 hides which tasks changed. Comparing task by task, six flipped from fail to pass and none the
other way; by chance, a six-to-none split has a probability of about 3%. That kind of comparison
says something is real, even when the exact size of the gain is uncertain.

## 10. Shared hardware is a team sport

The GPU rig also serves nightly evals and other agents. Jobs take a lock, hand it over politely, and
a gateway refuses long GPU calls from anyone not holding it. During pilot-3, the gateway correctly
refused one of our own diagnostic probes while the eval held the lock; the probe ran later, under its
own lock. The rules are only useful if they are followed when they are inconvenient.

## 11. Run the no-training control first

For three pilots we compared each fine-tune with the one before it, and with the base model on the
full teaching prompt. We never ran the base model on the slim prompt the fine-tunes used. When we
did, it passed 9 of 23 held-out tasks, level with our best fine-tune at 10. Three rounds of data
collection and training had added nothing we could measure. That control costs
one day of GPU and no training, and it belonged before pilot-1.

## 12. A quick check can measure the wrong thing

Pilot-4 passed a 30-minute behaviour check before its evals: only 1 response in 1,075 was a dropped
tool call. It then scored 5 of 24, with 13 runs ended by a dropped call. The check counted drops per
response, on training tasks. What ends a run is a drop per run, and pilot-4's runs were about 100
responses long, so a 0.5% chance per response became roughly 40% per run. Check the thing that
fails, in the unit it fails in.

## 13. Freeze every input of a long eval

An eval arm takes most of a day, and the repository kept moving under it. Midway through one arm a
merge renamed standard-library functions, the checkout updated itself, and scoring began loading
library files the installed compiler could not parse. Pinning the binary had not been enough: the
library and the benchmark files were read from the live checkout. The arms now run from a
directory holding a snapshot of both.

## 14. A negative result is a result

The stop rule was written before the first pilot: a fine-tune with the slim prompt must match the
base model with the full prompt. It failed every time, and the control in note 11 removed the reason
to expect another round to pass it, so the line was stopped. What it bought is specific: the gap is
language knowledge the full prompt carries, worth 7 tasks, and most of the untrained model's
failures are single runaway responses that the harness could cut off.

## 15. Separate "did not learn" from "wrong task shape"

Pilot-5's first run trained on 1,504 verified programs from our repositories and scored 0% and 6% on
the held-out benchmarks ([pilot-5](./pilot-5.md)). That looked like a capacity ceiling until an
in-distribution check on 108 held-back repository programs showed compile rates jumping from 0% and
12.5% untrained to 34% and 39%. Repository libraries and `module benchmark/solution` stdin/stdout
programs are different genres. Adding 491 training-benchmark solutions in Run c lifted slim-prompt
benchmark compilation to 44% — matching the untrained model with the full teaching prompt.

## 16. Training without reasoning teaches a thinking model not to think

Run c matched the full-prompt base model's 44% compile rate on held-out benchmarks, yet passed only
17% against 39% ([pilot-5](./pilot-5.md)). Why? When the untrained model compiles a benchmark, 88%
of those programs also produce the right output, because it spends 3,000 to 6,000 thinking tokens
working out the algorithm first. Run c's examples had no `reasoning` field while rendering under
`enable_thinking=True`, which trained an empty `<|channel>thought\n<channel|>` block as part of the
target. The fine-tune learned to skip thinking and emit code cold in ~430 tokens — getting the
syntax right and the algorithm wrong.

## 17. Check library scaling conventions, and supervise unattended guards

Raising LoRA rank from 32 to 128 in Pilot-5 Run b diverged at iteration 160 (`mlx-lm` multiplies by
`scale` directly without dividing by `rank`, so keeping `scale=10` quadrupled the effective update)
and sat at loss 7 for six hours. We fixed `scale × rank = 320` and added an automatic loss-above-3
stop guard — which rightly killed Run b2 at iteration 980, after which **nothing ran for five and a
half days** because the watcher process had been reaped under memory pressure. A guard that stops a
run cleanly still needs an alert when no human is looking.

## 18. Decode the unmasked token IDs: chat templates can silently strip your targets

To fix note 16, Pilot-5 Run d generated 2,907 planning scratchpads (median 253 words) and added a
mix-time gate requiring at least 50 words of `reasoning` on every single-turn sample. Every JSONL row
had a rich thought — yet after 22 hours of GPU training, Run d still answered single-shot benchmarks
in ~423 tokens with zero thinking ([pilot-5](./pilot-5.md)).

Decoding the exact token IDs produced by `tokenizer.apply_chat_template(..., enable_thinking=True)`
showed why. Gemma 4's stock HuggingFace Jinja template is written to prune thoughts from past turns
at inference time, and guards the thought block with:

```text
if thinking_text and loop.index0 > ns_turn.last_user_idx and message.get('tool_calls')
```

Whenever an assistant turn has no `tool_calls` — every single-turn program, every single-turn
repair, and every agent episode's final reply — Jinja silently threw `message['reasoning']` away
(and `strip_thinking()` removed `<|channel>...<channel|>` from `content` too). Checking the input
JSON proved only what we *sent* to the template, not what reached the loss function. (Google later
patched `google/gemma-4-*-it` upstream to use `or`, while all five `mlx-community/gemma-4-*-it-4bit`
repos still carried the launch-day `and` guard — reported upstream in
[ml-explore/mlx-lm#2118](https://github.com/ml-explore/mlx-lm/issues/2118).) `train2.py` now
patches that template guard in memory and decodes the unmasked target slice (`mask == 1`) of every
training turn, raising an error if `<|channel>thought\n...\n<channel|>` is missing.

## 19. Aim a small model at its real tier (Core vs Stretch), and watch thought style

A headline pass rate across mixed tiers hides what a 12B model is actually good at. Even with the
full 26k-token teaching prompt, untrained Gemma 4 12B passes **12 of 12 (`100%`) Core** benchmarks in
agent mode, and **5 of 12 (`42%`) Stretch** competitive-programming puzzles ([pilot-1](./pilot-1.md)).
Fine-tuning 12B is therefore not about turning it into a frontier puzzle solver on Stretch; it is
about removing the 26k prompt tax (which collapses 4-stream batching from `2.77×` to `1.26×`) so
parallel $0 local workers can handle routine `Core`-grade engineering — module edits, inline `tests`,
compiler-guided refactors, and CLI/package maintenance — while escalating hard algorithmic design.

Thought *shape* matters too. Teacher-distilled plans (`200–450` words) are clean and 6× shorter than
the base model's rambling `3,000–6,000`-token scratchpads, which helps speed and routine tasks. If
harder multi-branch tasks turn out to need trial-and-error self-correction inside `<|channel>thought`
rather than a neat forward plan, the next lever is rejection-sampled self-thinking (STaR): sample the
fine-tune several times on training tasks, keep only runs that pass `ailang run`, and train on the
model's own winning `<|channel>thought` traces.

## 20. Short dropped tool calls end agent loops silently (don't only look above 500 tokens)

Our dropped-call detector (`tools/finetune/trace_dropped.py`, note 13) defaulted to `--min-tokens 500`
because Pilot-3's failures were runaway `write` calls. On Pilot-5 Run d's early agent gate, that
threshold reported only 1 dropped call in 111 turns (`0.9%`), yet all 4 completed benchmarks had
exited early with broken code still on disk.

Inspecting the raw SSE chunks showed `completion_tokens` of `52`, `114`, `154`, and `907` on the
final turn of those 4 runs, with `content: ""`, `tool_calls: []`, and `finish_reason: "stop"`. Short
malformed `bash`, `read`, and `edit` calls were being dropped by Ollama's tool parser just like long
`write` calls — and a single empty `stop` turn makes `pi` treat the task as finished. Re-scoring at
`--min-tokens 25` showed the real damage across runs:

- **Untrained 12B (`A`):** `2/397` (`0.50%` per turn) → **2 of 24** runs ended on a drop.
- **Pilot-4 (`A2cap`):** `6/546` (`1.10%` per turn) → **6 of 24 (`25%`)** runs ended on a drop.
- **Pilot-5 Run d:** `4/114` (`3.51%` per turn, after training 83% of steps with `tools=None`) →
  **4 of 4 (`100%`)** finished runs ended on a drop.

Even a `3.5%` per-turn parser drop rate kills `1 - 0.965^25 ≈ 59%` of 25-turn episodes. Run e
logs both `>=500` and `>=25` token drops, raises `--agent-cap` to 700, and renders 55% of compiler
repairs as lean-`pi` `check → thought → write(fixed)` tool calls (`--agent-repair-frac 0.55`) so
tool-call formatting stays sharp alongside single-turn language training.

## 21. Read step-0 loss as a format check, and separate one-shot recall from agent proficiency

Before the optimizer takes a single step, validation loss at step 0 tells you how hard your targets
fight the base model's pretraining prior:

- **Runs a & c (empty `<|channel>thought\n<channel|>` + cold code):** step-0 `val` started at **`1.87`**.
- **Run d (83% of thoughts silently stripped by Jinja, note 18):** step-0 `val` started at **`1.408`**.
- **Run e (`100%` `<|channel>thought` + `<|tool_call>` verified):** step-0 `val` started at **`1.013`**
  and converged to **`0.368`** — ~22% below any earlier run (`0.466–0.47`).

At inference time, Run e immediately resumed thinking on single-turn tasks at **~700–1,000 median
tokens** (`900–904` on repository tasks), compared with `~400` tokens when thinking collapsed (Runs
a–d) and `5,000–7,600` tokens of rambling on the untrained model — a **4–5× per-turn speedup** while
preserving genuine step-by-step planning.

When reading evaluation tables, separate **cold one-shot tests** from **compiler-in-the-loop agent
work**:

1. **Cold one-shot tests punish 1-line recall slips.** AILANG's compiler enforces explicit module
   paths, Hindley–Milner types, exhaustive `match` arms, and effect rows (`! {IO}`). One misremembered
   stdlib export (`IMP010`) fails a single-shot trial outright. Raising zero-prompt first-try
   compilation from **0–4% (untrained)** to **~27–33% (Run e)** — and solving Stretch AST/evaluator
   tasks with no prompt at all — means the model's first draft is already close.
2. **A 12B agent does not need to memorize all ~500 stdlib signatures cold.** In agent mode,
   `ailang check` names the exact line and module to import. What a small release fine-tune actually
   needs is **a close first draft + concise `<|channel>thought` planning + reliable `<|tool_call>`
   repair loops** so the compiler carries it across the finish line in 2–4 turns at ~3k context
   (where 4-stream local batching scales ~2.7× instead of ~1.26×).

## 22. Text-only `fuse` tools silently drop vision and audio towers from unified models

Base `gemma4:12b-mxfp8` in Ollama is a `12.4B` unified multimodal checkpoint (`completion`, `vision`,
`audio`, `tools`, `thinking`). After fusing our LoRA adapter with `python -m mlx_lm.fuse`, `ollama show`
reported `11.9B` parameters with only `completion`, `tools`, and `thinking` — the `~0.5B`
`vision_embedder.*` / `embed_vision.*` (and `audio`) tensors in `model-00002-of-00002.safetensors`
had been silently omitted because `mlx_lm` instantiates only the `language_model.*` subtree.

Nothing in LoRA training damaged multimodal perception: rank-32 adapters were attached only to
`language_model.model.layers.*`, leaving the vision/audio encoders untouched and compatible. Splicing
the dequantized multimodal tensors and processor config back into the fused directory before
`ollama create` restores vision (for scanned PDFs/tables in `ailang-parse` / `eparse` and WASM/UI
screenshot debugging) with zero retraining.

**Checked 2026-11-28: the splice does not restore working vision.** After it, `ollama show` lists
vision and audio again, and every tensor has the right name and shape. On 12 simple test images the
untrained model answers 12 of 12 and the re-fused fine-tune 2 of 12, naming colours that are not in
the picture. A capability flag and a shape check say the parts are present. Only showing the model
an image says whether it can see.

**Control, 2026-11-29:** the untrained model sent through the same splice answers 12 of 12. The
splice is sound. The text adapter changed how the model reads image tokens, so "the adapter only
touches the language layers, vision is untouched" was wrong: the image tokens pass through those
layers too ([pilot-5 log](./pilot-5.md#log)).

## 23. A weak model is the strictest test of your harness

The eval harness had been run for months with strong models, and they hide its mistakes: given a
command that cannot work, they notice and fix it. A small fine-tuned model does what the prompt
says. In pilot-5 run e that exposed a wrong file path in the task prompt, an error category that
mislabelled import errors, and an agent loop that treats an empty reply as "finished".

Each of these also lowered the fine-tune's score, so the first agent results understated the model
by an amount nobody can now measure.

**The habit:** before the first scored run of a weaker model, read one full transcript from start to
finish and try every command the prompt gives it.

## 24. Read the run against its own plan

Pilot-5's plan says to add agent episodes only after the language gate passes, and to build a
training set of 10,000 to 13,000 examples including a standard-library reference. Five runs later
the mix held 3,519 examples, a third of them agent episodes, and no reference entries. Each step
away from the plan answered a real finding (the model had stopped thinking; tool calls were being
dropped), and each was recorded. Nobody compared the sum of the steps with the plan.

The cost showed in the transcripts: the model's most common failure was guessing a
standard-library name, the thing the unbuilt part of the plan was for. The best single-shot score
still belongs to run c, the last run that followed the plan.

**The habit:** when a session changes hands, or a run is about to cost a day of GPU, re-read the
plan's gates and list what the run does that the plan does not.

## 25. Validation loss can improve while the model gets worse

Run e reached the lowest validation loss of any run (0.368, from 0.47) and the lowest single-shot
pass rate since run a (6% with the slim prompt, from 17%). The loss is measured on held-back
examples of the same kind as the training data, including the templated reasoning. A model can get
better at predicting that text without getting better at writing programs that run.

**The habit:** report loss as a check that training was stable. Decide on the gate.

## 26. The written record is the handoff

On 2026-11-28 the session supervising run e ran out of quota in the middle of an eval. Its timers
stopped, and so did its memory of five days of work. A new session picked the run up from two
sources: that session's local history file, and this site. The history gave the last hour. The site
gave the plan, the gates, the earlier results and the decisions, and reading the two together is
what showed the run had left its plan ([note 24](#24-read-the-run-against-its-own-plan)).

The record also failed in one way. Its newest entries were written during the run, in the hopeful
terms of a partial result ("breakthrough", "very achievable"), and they were not yet published. A
reader arriving that evening would have seen a better story than the numbers supported.

**The habit:** write the log row when the number lands, publish it the same day, and write the
status line for a reader who has no other source. Assume the session will end without warning.

## 27. Never train raw output under an active thinking control token

When Round 6 `f1` stopped thinking (`509` median output tokens, `3 of 44` single-shot passes), we
decoded both `enable_thinking=True` and `enable_thinking=False` on Gemma 4's tokenizer
([Round 7](./round-7.md)). Under `enable_thinking=True`, the template injects `<|think|>` into the
system header, telling the model its reply must open with `<|channel>thought\n...\n<channel|>`. When
given a code-only example with no `reasoning` field, `apply_chat_template(..., enable_thinking=True)`
kept `<|think|>` in the prompt and placed raw `module ...` immediately after `<|turn>model\n` with
no `<|channel>thought` block at all — directly training the adapter to disobey `<|think|>`.

Meanwhile, `apply_chat_template(..., add_generation_prompt=True, enable_thinking=False)` omits
`<|think|>` and pre-fills `<|turn>model\n<|channel>thought\n<channel|>`, placing token 0 of a
code-only target in the exact post-`<channel|>` slot used after thinking completes, with zero
gradient touching `<|think|>` or `<|channel>thought`.

**The habit:** when mixing reasoned and unreasoned examples on a hybrid thinking model, match each
example's control header to its target (`enable_thinking=False` prefill for code-only items,
`enable_thinking=True` only when `<|channel>thought` is present), and assert that invariant in the
dataset loader.

## 28. Offload boundary logic from 12B weights to the language's own verifiers (`Z3` + inline tests)

When we audited the `Arm 0d` Core agent baseline (`18 of 24` passes on untrained Gemma 4 12B + full
prompt), **4 of the 6 failures** (`api_call_json`, `merge_sort`, `pipeline` ×2) were not syntax or
type errors — they were **`logic_error`s** on programs that compiled and ran cleanly, missing an
off-by-one boundary or a helper edge case. Across every earlier fine-tuning dataset (`Pilots 1–6`),
**0%** of agent episodes ever called `ailang ai-check` (Z3 SMT verification) or `ailang test`
(inline unit and property tables).

Testing `Z3 4.16.0` + `ailang ai-check` on `clampPos(x)` (`requires { x >= -100 } ensures { result > 0 }`
with buggy body `if x < 0 then 1 else x`) showed the leverage immediately:

- `ailang check`: **passed** (valid Hindley–Milner types and pure effect row).
- `ailang test` random property check (`forall(x: int) => x >= -100 ==> clampPos(x) > 0`): **passed
  100 random cases** (`x = 0` was never randomly sampled).
- `ailang ai-check`: **failed in `42 ms`** with the exact symbolic counterexample `"$p_x": "0"`, and
  verified the `if x <= 0 then 1 else x` edit in **`4.7 ms`**.

A 12B model should not spend 8,000 thinking tokens trying to mentally simulate every integer boundary
in Python or TypeScript style when the target language has a built-in theorem prover and inline
per-function test tables (`tests [((a, b), expected)]`). Training the habit *write `requires`/`ensures`
and helper `tests [...]` → run `ailang ai-check` & `ailang test` → patch the witness Z3 hands back*
lets a small local model punch above its parameter class ([D-FT-26](./decisions.md), [Round 7](./round-7.md)).

**The habit:** audit where your baseline fails *after* compilation succeeds, and train the model to
call deterministic verifiers (`ai-check`, `test`, `iface`) rather than relying on token-level mental
execution alone.

## 29. Idle Metal memory during checkpointed QLoRA does not mean you can turn off `grad_checkpoint` at 12k context

During `train_g1`, live Metal (`IOAccelerator`) telemetry on the 128 GiB Apple M4 Max reported:

- **GPU Core Utilization:** `99%` (`Renderer 99%`).
- **Allocated Metal memory:** **`18.8 GB`** (`15.6 GB` actively wired) out of a **`107.5 GiB`
  (`115.4 GB`)** `max_recommended_working_set_size` — making **84% of GPU-addressable unified memory**
  look idle.

On paper, turning off `grad_checkpoint: false` in `pilot5.yaml` looked like a free ~25–30% step-time
win by skipping forward activation recomputation across 48 layers. When we tested `grad_checkpoint:
false` on the post-outage `ckpt2000` resume of `train_g1`, **forward-only validation ran at
`~7.4 GB` RSS (`val = 0.434`), but the very first backward pass (`0 / 1,814`) crashed with
`RuntimeError: [METAL] Command buffer execution failed: Insufficient Memory
(00000008:kIOGPUCommandBufferCallbackErrorOutOfMemory)`**. Gemma 4 12B's `262,144`-token vocabulary
plus `48` transformer layers storing full uncheckpointed attention and SwiGLU intermediates across up
to `12,288` tokens (`max_seq_length: 12288`; `g2` reaches `p95 = 6,062`, `max = 12,271`) exceeds
Metal's `107.5 GiB` (`115.4 GB`) working set and `80.6 GiB` buffer ceiling. Restoring
`grad_checkpoint: true` keeps peak Metal allocation at **`~18.8 GB` with `0` OOM across 12k-token
sequences** — and catching this on `train_g1` saved `g2` from an unattended overnight crash
([Baseline](./baseline.md#training-capacity--gpu-efficiency-mac-studio-m4-max-128-gib),
[D-FT-26](./decisions.md); `grad_checkpoint: false` remains viable only for shorter `<=4k` context
windows).

At the same time, profiling `mx.device_info()` answered what this single 128 GiB box can actually
train: **4-bit QLoRA** scales cleanly through `27B–31B` (`~26–42 GB`) and `70B–72B` (`~65 GB`) up to
a hard memory ceiling of **`~110B–123B` dense** (`~95–106 GiB`, compute-bound rather than RAM-bound);
**unquantized BF16 LoRA** fits **`12B` comfortably at `~40 GB`** (ceiling `~32B–40B`); and **full
BF16 fine-tuning** reaches `~5B` with `AdamW` or `~9B–12B` with `Adafactor`/`Lion` + checkpointing.

**The habit:** never extrapolate uncheckpointed training memory from forward-only validation RSS or
checkpointed steady-state Metal allocation; always measure **backward-pass** peak memory at your real
`max_seq_length` before disabling activation checkpointing.

## 30. Prefilling `<|channel>thought\n<channel|>` with `mask = 0` on 92% of rows creates a Thought-Channel Code Trap under `think = True`

[Field note 27](#27-never-train-raw-output-under-an-active-thinking-control-token) showed why training
unreasoned code under `enable_thinking=True` (`f1`) collapsed test-time thinking: putting empty
`<|channel>thought\n<channel|>` (or raw `module ...` immediately after `<|turn>model\n`) in `mask = 1`
under `<|think|>` taught the adapter `P(<channel|> | <|turn>model\n) ≈ 1.0`.

Round 7 `g1` (`3,814` steps, best `val = 0.367` at step 2,900) tested the dual hypothesis: render the
`92.4%` (`2,351 / 2,543`) unreasoned code-only rows with `enable_thinking=False` (`<|channel>thought\n<channel|>`
pre-filled in `mask = 0`, `module ...<turn|>` in `mask = 1`, no `<|think|>`), and render only the `7.6%`
(`192 / 2,543`) distilled reasoned rows with `enable_thinking=True`.

When `g1` (`gemma4-12b-ailang-p5g1`) was served in Ollama for `test_g1`, `ailang-ft4` hit the 50-failure
circuit breaker at **`0/50` passes**, even though `g1` generated concise **`544`-token median replies**
(`109–2,263` tokens, only `2/50` hitting `12,000`). Inspecting the raw wire payload revealed why:

- **`47 / 50` (`94.0%`)** of runs returned **`0` bytes in `resp.Response`** (`code_hash = e3b0c442`),
  matching the **`92.4%`** share of `enable_thinking=False` training rows almost to the decimal (`3 / 50 = 6.0%`
  populated `resp.Response`, matching the **`7.6%`** `enable_thinking=True` share).
- On both `/api/generate` (default `think = True`) and `/api/chat` with tools (`think = True`), Ollama's
  `RENDERER gemma4` prompts the model at `<|turn>model\n<|channel>thought\n`. Because `92.4%` of `g1`'s
  rank-32 LoRA updates trained `module benchmark/solution ... <turn|>` at the start of the assistant
  completion **with `<channel|>` never appearing in `mask = 1`**, the adapter wrote complete, concise
  AILANG programs **directly inside `<|channel>thought\n`** and terminated at `<turn|>` without ever
  emitting `<channel|>`:
  `thinking = "<|channel>thought\nmodule benchmark/solution\n\nimport std/io ...\n  loop()"`,
  `response = ""`, `tool_calls = None`.
- Passing `"think": false` on the exact same `gemma4-12b-ailang-p5g1` checkpoint (pre-filling
  `<|channel>thought\n<channel|>`, matching `g1`'s `92.4%` training boundary) across all **72 held-out
  samples** (`ailang-ft5`) immediately scored **`15 / 72` passes (`+5` over `Arm 0e = 10/72`, `gate6.py`
  RERUN band, `only_A = 9` vs `only_B = 4`)** and **`19 / 72` (`26.4%`) real non-empty compiles** (vs
  `13 / 72` (`18.1%`) on `Arm 0e`, **`78.9%` pass-given-compile**) at **`314` median output tokens**
  (`28×` fewer than `Arm 0e`'s `8,781`, with only `1 / 72` hitting `12,000` vs `22 / 72`).

Together, `f1` and `g1` close the 2×2 table on mixing unreasoned rows into a hybrid `<|channel>thought`
model:

- Unreasoned rows with `enable_thinking=True` (`mask = 1` on empty `<|channel>thought\n<channel|>`):
  **Empty-Thought Collapse** (`resp.Response` populated, agent thinking suppressed).
- Dominant (`92%`) unreasoned rows with `enable_thinking=False` (`mask = 0` on `<|channel>thought\n<channel|>`,
  no `<channel|>` in `mask = 1`), served under `think = True`: **Thought-Channel Code Trap** (code written
  inside `thinking`, `resp.Response` empty).

**The habit:** on a model served with `think = True` (required for agent tool loops), a rank-32 LoRA
adapter does not compartmentalize `92%` unreasoned updates behind a single `mask = 0` `<channel|>` token.
Either serve single-shot non-thinking tasks explicitly with `think = false` *and* keep `enable_thinking=True`
trajectories dominant in the joint mix, or populate concise on-policy `<|channel>thought\n...\n<channel|>`
plans on **100% of `weight = 1` turns** so `<channel|>` is trained on every batch.

## 31. Empty `0`-byte `.ail` files exit `0` under `ailang run --relax-modules`, inflating `compile_ok` (`e3b0c442`)

While investigating `test_g1`, `44` of the `50` failed runs initially displayed `compile_ok: true,
runtime_ok: true, error_category: "logic_error"` in `observatory.db` despite having `code_hash:
"e3b0c442"` (the SHA-256 of `""`). Running `ailang run --entry main --quiet --relax-modules
benchmark/solution.ail` on a `0`-byte file exits `0` with empty `stdout`, and `internal/ai/ollama/client.go`
neither reads `resp.Thinking` nor populates `ReasonTokens` on `/api/generate`, so `IsReasoningStall`
never triggers when `resp.Response == ""`.

Re-auditing the Round 6 / Round 7 single-shot control (`Arm 0e`, untrained 12B + `ft-compact-v1`) for
`code == ""` showed that **`18` of its `31` reported `compile_ok` runs were `0`-byte `12,000`-token
thought stalls**: its true non-empty compile count is **`13 / 72` (`18.1%`)**, while its pass count
(**`10 / 72`**) is unaffected because `expected_stdout` is never empty.

**The habit:** always filter `len(code.strip()) > 0` (`code_hash != "e3b0c442"`) when computing
compile rates, and reject empty extracted code before invoking the language runner.

## 32. Alphabetical tool-call key serialization (`newText` before `oldText`) traps causal 12B `edit` calls in `newText === oldText` no-op loops

When Round 7.1 `g2b` (`gemma4-12b-ailang-p5g2b`) was evaluated on the Core held-out agent suite under
`ft-compact-v1` (`--tool-policy lean`), it solved **`9 / 12` (`75%`) distinct Core tasks** (`11 / 12 = 91.7%`
including failed-`edit` resync runs) at **`37.4s` median passing duration** (`4.9×` faster than
untrained `Arm 0d`), with dropped responses down to **`0.21%` (`>=25t`)** (`0.07%` `>=500t`). Yet its
per-run `pass@1` rate was **`14 / 31` (`45.2%`)**.

Auditing the raw wire trace across all 32 sessions revealed that **`15` of the `17` failed sessions**
were `edit` death spirals (`up to 725 turns` per session):

- **`noop_edit` (`12 / 32` sessions, up to `350` calls in a single session):** `pi` returned
  `"No changes made to benchmark/solution.ail. The replacement produced identical content. This might
  indicate an issue with special characters or the text not existing as expected."` Inspecting the raw
  tool arguments showed `edits: [{"newText": X, "oldText": X}]` — `newText` and `oldText` were
  character-for-character identical.
- **`notfound_edit` (`15 / 32` sessions, up to `392` calls in a single session):** `oldText` drifted
  from the file on disk (`"Could not find the exact text in benchmark/solution.ail..."`).

Two root causes combined to create the trap:

1. **Causal reversal from alphabetical JSON serialization:** Gemma 4's native Jinja `chat_template`
   sorts tool-call argument keys alphabetically (`edits: [{newText: ..., oldText: ...}], path: ...`).
   Under left-to-right autoregressive decoding, the 12B model is forced to generate the replacement
   line `newText` *before* conditioning on `oldText` — causing local self-attention to copy `newText`
   straight into `oldText` (`newText === oldText`) or misreconstruct `oldText` from distant context.
   `pi`'s error message (`"might indicate an issue with special characters"`) then convinces the model
   to retry the identical `edit` hundreds of times.
2. **Zero failed-`edit` recovery episodes in synthetic SFT:** `synth_episodes.py` trained `edit`
   patching for every `<= 12`-line diff (`Successfully replaced 1 block(s)`), and never once showed a
   failed or no-op `edit` recovering via `read` or complete-file `write` (even though benchmark
   modules are `40–120` lines = `1.5–3.5s` to rewrite cleanly in one `write` call).

**The habit:** on small (`<150`-line) files with a 12B causal model whose template serializes `newText`
before `oldText`, train repairs to prefer whole-file `write` (or schema-order `old_text` → `replace_with`),
and always include `weight = 0` failed-`edit` (`No changes made` / `Could not find the exact text`) →
`weight = 1` `write` recovery episodes in the agent SFT mix.

## 33. Even silent-on-OK `write`-time autocheck creates an implicit contrast trap unless trained in-distribution

In `T1_native_autocheck` (`g2b` + `eval_autocheck.ts`), appending `[ailang check: OK]` after every clean
`write` / `edit` caused the 12B model to treat compilation success as task completion and stop before
running `bash: ailang run` (`8 / 24` pass). To test whether removing the `[ailang check: OK]` banner
eliminated that failure mode, we built `eval-autocheck-v2.ts` — a strictly silent-on-OK `pi` extension
that returns `undefined` (zero bytes added to `Successfully wrote to ...`) whenever `ailang check` exits `0`,
and appends `[ailang check <path> error:]` *only* when compilation fails — and ran a paired `2 × 12`
Core A/B on `g2c` (`gemma4-12b-ailang-p5g2c`, `ft-compact-v1`, frozen `v0.60.0`):

| Arm (`g2c`, `2 × 12` Core, frozen `v0.60.0`) | Pass | Compile | Overall Median | Passing Median | `logic_error` (compiled, wrong/unverified output) |
|---|---|---|---|---|---|
| **Raw unmodified `pi --tool-policy lean`** | **`15 / 24` (`62.5%`)** | **`17 / 24` (`70.8%`)** | **`55.8s`** | **`36.7s`** | **`1`** |
| **`pi` + silent-on-OK `eval-autocheck-v2.ts`** | `12 / 24` (`50.0%`) | `15 / 24` (`62.5%`) | `72.0s` | `42.9s` | **`3`** (`contract_bst_validate`, `pipeline`, `prompt_injection`) |

Even though `eval-autocheck-v2.ts` never emitted `[ailang check: OK]` (and newly solved
`tree_transformation_pipeline` in `39.3s`, where raw `pi` was `0 / 2`), overall pass rate **dropped by
`-3` passes (`62.5% → 50.0%`)**:

1. **In-context contrast signal:** `g2c` was trained on raw `pi` trajectories where `write` *always*
   returns bare `Successfully wrote to benchmark/solution.ail` and verification happens via
   `bash: ailang run`. Once Turn 1's `write` returned `Successfully wrote to ...\n\n[ailang check error: ...]`
   (`145` error injections across `358` turns), Turn 2's bare `Successfully wrote to ...` became an
   *implicit `[ailang check: OK]` signal by absence* — tempting the model to stop without running
   `ailang run` (`3` new `logic_error`s on tasks that were `6 / 6` on raw `pi`).
2. **`write`-looping without `ailang docs`:** Seeing the compiler error immediately inside `write`
   encouraged rapid blind `write → write → write` guessing instead of calling `bash: ailang docs <mod>`,
   pushing `merge_sort` and `ast_patch_roundtrip t2` to timeout.

**The habit:** once `edit` recovery is trained directly into the model's weights (`g2c`), keep the
serving harness **bit-for-bit identical** to the training episodes (`write` writes; `bash` verifies).
If you want automatic type-checking inside `write`, train the SFT episodes with that exact `write`
output format rather than bolting it on at eval time.

## 34. Never re-quantize QLoRA adapters back into 4-bit (`mlx_lm.fuse` without `--dequantize`) — `200%` quantization noise drowns the LoRA update

During final `v1.0.0` release verification on a `24 GB` Apple Silicon laptop, an independent verification agent ran long generations against our initial 4-bit fused MLX export (`mlx_lm.fuse --model gemma-4-12B-it-4bit --adapter-path adapters`, without `--dequantize`) and reported that long outputs degraded into repetition loops — even though the **exact same adapter** passed `396` benchmarks with zero loops when fused via `--dequantize` (`BF16` → `Sunholo/ailang-gemma-4-12b` and `8-bit MXFP8` → `marked/ailang-gemma-4-12b` on Ollama).

Measuring the activation-level signal-to-noise ratio across Layer 10 `q_proj` (`mean(|W|) = 0.02271`, coherent rank-32 LoRA update `mean(|ΔW|) = 0.00043`) exposed why:

| Export Method (`g2c` QLoRA trained on 4-bit base) | Weights Snapped Back to Exact Base | Activation Error / LoRA Signal (`‖y_quant - y_exact‖ / ‖y_exact - y_base‖`) | Disk / RAM Footprint | Long `1,600`-Token BST Generation |
|---|---|---|---|---|
| **Unfused `4-bit base + BF16 adapter` (`--adapter-path`)** | `0.0%` | **`0.0%` (`SNR = ∞`)** | **`~7.3 GiB`** | Clean `EOS`, compiles |
| **Fused `BF16` (`mlx_lm.fuse --dequantize`)** | `0.0%` | **`0.0%` (`SNR = ∞`)** | `~24.5 GiB` | Clean `EOS`, compiles |
| **Fused `8-bit` LoRA layers + `4-bit` embeddings (or Ollama `MXFP8`)** | `10.1%` | **`40.4%` (`SNR = 2.5×`)** | **`~11.4–12.0 GiB`** | Clean `EOS` (`1,225` tok in Ollama), compiles |
| **Fused `6-bit` re-quantization** | `5.7%` | `119.5%` (`SNR = 0.8×`) | `~9.5 GiB` | Marginal |
| **Fused `4-bit` re-quantization (`mlx_lm.fuse` default)** | **`37.0%`** | **`200.0%` (`SNR = 0.5×`)** | `~7.0 GiB` | **Degrades into thought/repetition loops** |

Why `mlx_lm.fuse` (default `dequantize=False`) fails on QLoRA checkpoints:
1. During QLoRA training and unfused inference (`y = W_4bit x + s (x A) B`), the low-rank update sums coherently in `bfloat16` across `3,840` input dimensions (`√3840 ≈ 62×` coherent gain) even though per-element `|ΔW| ≈ 0.00043` is `50×` smaller than a 4-bit quantization bin (`~0.02`).
2. When `LoRALinear.fuse(dequantize=False)` adds `ΔW` to `dequantize(W_4bit)` and calls `QuantizedLinear.from_linear(..., group_size=64, bits=4)`, shifting a 64-weight group's extrema by `±0.0004` recomputes the group's affine `scale` and `bias` — snapping `37%` of weights back to the untrained base and injecting uncorrelated full-rank 4-bit rounding noise **twice as large (`200%`) as the LoRA signal itself**.

**The habit:** never ship `mlx_lm.fuse` without `--dequantize` on a 4-bit QLoRA base. Either:
1. For **`32 GB+` Macs**, fuse LoRA-adapted linear layers to **8-bit (`bits=8, group_size=64`)** (or `BF16 → MXFP8` for Ollama) — keeping untouched `262k`-vocab embeddings in 4-bit yields an **`11.4 GiB`** single-folder MLX model, or
2. For **`16–24 GB` Macs**, ship the **`525 MB` BF16 `adapters/` directory** alongside `mlx-community/gemma-4-12b-it-4bit` (`mlx_lm.server --model ... --adapter-path ./lora --chat-template-args '{"enable_thinking": true}'`), which preserves **`0.0%` LoRA error** in **`7.4–8.9 GB` peak Metal RAM** with zero macOS desktop swap.

## 35. Gemma 4 `chat_template.jinja` defaults `enable_thinking` to `false` in `mlx_lm` — and `11.4 GiB` fused swaps on `24 GB` desktop Macs

Follow-up verification on a **`24 GB` Apple M2 laptop (`100 GB/s`, 10 GPU cores)** uncovered four practical deployment traps outside Ollama:
1. **`enable_thinking` defaults to `false` in stock Gemma 4 `chat_template.jinja` (lines `182` & `359`):** Ollama serves Gemma 4 with `think=True` by default, matching `AILANG 12B`'s `100%` `enable_thinking=True` training distribution. By contrast, `mlx_lm.server` and `AutoTokenizer.apply_chat_template` leave `enable_thinking` unset (`false`), omitting `<|think|>` and pre-filling an empty `<|channel>thought\n<channel|>` — pushing `AILANG 12B` out of distribution (hallucinating unrelated tasks/tool calls on simple prompts). **Fix (`tools/finetune/preserve_multimodal.py`):** every published `AILANG 12B` `chat_template.jinja` now defaults `enable_thinking = true` when unset/None (while still honoring explicit `enable_thinking=False`), and users running `mlx-community/gemma-4-12b-it-4bit` + `--adapter-path ./lora` should pass `--chat-template-args '{"enable_thinking": true}'`.
2. **`24 GB` desktop Mac RAM reality (`7.3 GiB` 4-bit+LoRA vs `11.4 GiB` fused):** With normal macOS GUI apps running, the `11.4 GiB` mixed `8-bit/4-bit` fused checkpoint (`~13–15 GB` wired Metal) and `12 GB` Ollama `-q mxfp8` pushed a `24 GB` M2 into swap thrashing, whereas `mlx-community/gemma-4-12b-it-4bit` + `525 MB` BF16 `lora/` loaded in `7.3s`, peaked at **`7.44–8.90 GB` Metal RAM**, and generated clean, zero-loop `mergeSort` and Z3 contract code (`~30–38 tok/s` prefill, `~5.2–6.8 tok/s` decode on `100 GB/s` base M2).
3. **`pi` overrides Modelfile `SYSTEM` prompts:** Pass `pi --append-system-prompt ft-compact-v1.md --no-skills --no-extensions` on `16k`-context laptop sessions.
4. **Hugging Face Xet CDN stalls:** Prefix `hf download` with `HF_HUB_DISABLE_XET=1` if `cas-server.xethub.hf.co` stalls.

## 36. Co-training weights + Motoko `ollama_12b` (`v1.1.0` `g2d`) reaches `75.0%` Held-Out Core (`0.00%` dropped calls) — and Ollama FP4 `nvfp4` (`48.9 tok/s`) beats MLX affine `DWQ` 4-bit on loop safety

Testing `AILANG 12B v1.0.0` (`pi`-trained `g2c`) out of the box inside `motoko` (`abe9c116`, stock `ollama_microrag` profile) initially scored just **`1 / 6` (`16.7%`)** due to six wire seams: (A) no agentic tool header on `ft-compact-v1` (`5/6` Step-0 text dumps), (B) unconditional `ailang micro-rag` subprocesses on `.ail` writes, (C) dynamic prefix tokens breaking KV caching, (D) `verification.command` not gating v2 `step_machine` exits, (E) Gemma 4's Jinja template sorting `BashExec` tool keys **alphabetically** (`{"args": [...], "cmd": "ailang"}`), causing `1`-field `bash{command}`-trained `v1.0.0` to drop `cmd` on `3.90%` (`12/308`) of steps, and (F) JSON-encoded `\n` tool results.

Fixing those six seams via opt-in `motoko-ext-ailang-tools` / `motoko-ext-ailang-policy` flags and a dedicated `16k`-context `ollama_12b` profile (`compaction_ai` @ `55%`, `keep_recent: 4`) — then warm-starting Round 8 **`g2d` (`v1.1.0`)** for `836` steps from `g2b` across dual-harness `Motoko ollama_12b` (`345`), `ailang_only` (`101`), `pi` lean (`108`), RFT (`79`), and Z3/language replay (`325`) items (`0` held-out leakage) — produced a clean step-function jump on the frozen `2 × 12` Held-Out Core suite (`AILANG v1.0.0`):

| Arm (`2 × 12 = 24` Held-Out Core, `2k` `ft-compact-v1` unless noted) | `pass@1` | `pass@2` (Tasks Solved) | `2/2` Tasks | Passing Median | Overall Median | Dropped Tool Calls |
|---|---:|---:|---:|---:|---:|---:|
| `AILANG 12B v1.0.0` × Motoko stock (`ollama_microrag`) | `16.7%` (`1/6`) | — | — | `98.1s` | — | — |
| `AILANG 12B v1.0.0` × Motoko `ollama_12b` *(harness only, `0` GPUh)* | `50.0%` (`12/24`) | `66.7%` (`8/12`) | `4/12` | `50.4s` | `96.3s` | `3.90%` (`12/308`) |
| `AILANG 12B v1.0.0` × `pi` lean | `62.5%` (`15/24`) | `66.7%` (`8/12`) | `7/12` | `36.7s` | `55.8s` | `<0.5%` |
| **`AILANG 12B v1.1.0 (g2d)` × Motoko `ollama_12b` (`mxfp8`)** | **`75.0%` (`18/24`)** | **`83.3%` (`10/12`)** | **`8/12`** | **`42.4s`** | **`53.7s`** | **`0.00%` (`0/282`)** |
| `AILANG 12B v1.1.0 (g2d)` × `pi` + `eval-ailang-12b.ts` | `58.3%` (`14/24`) | `66.7%` (`8/12`) | `6/12` | **`31.3s`** | **`34.6s`** | `<0.5%` |
| Untrained Gemma 4 12B + **Full `27k` Teaching Prompt** | `75.0%` (`18/24`) | — | — | `159.0s` | `181.8s` | — |

1. **Harness + weights co-design (`b = 6, c = 0` paired lift):** `ailang eval-paired` between `v1.1.0` and `v1.0.0` on `Motoko ollama_12b` recorded **`+25.0pp` (`6` newly passing trials, `0` regressions)**, unlocking `api_call_json` (`0/2 → 2/2`), `ast_patch_roundtrip` (`1/2 → 2/2`, `12.8s`), `merge_sort` (`1/2 → 2/2`, `47.6s`), `prompt_injection` (`1/2 → 2/2`, `20.0s`), and `tree_transformation_pipeline` (`0/2 → 1/2`, `25.6s`) while matching the **`27k` Full-Prompt `75.0%` (`18/24`)** score at **`1/13th` the prompt size** and **`3.75×` faster passing latency**. Remember Field Note 33's hypothesis — training SFT episodes *with* inline `ailang check: OK` inside `WriteFile` plus `55%`-threshold `16k` context compaction eliminated the `16k` ceiling that still caps `pi` on `api_call_json` and `tree_transformation_pipeline`.
2. **4-bit quantization physics (`Ollama -q nvfp4` vs MLX affine `DWQ`):** To test whether pure 4-bit fusion could avoid Field Note 34's `0.5× SNR` repetition loops, we compared calibrated MLX Distilled Weight Quantization (`run_dwq_4bit.py`, `4.501 bpw` uniform affine integer, KL loss `0.841 → 0.482` over `65k` AILANG/Motoko tokens) against Ollama's native block-scaled floating-point 4-bit (`-q nvfp4`, `8.0 GB`):
   - **MLX uniform affine 4-bit (`DWQ`, `6.4 GiB`):** Still failed the greedy (`temp=0.0`) BST loop gate (`Tree(Node(Tree(...` repetition at `20.8 tok/s`) and was rejected — confirming MLX users should use `4-bit base + BF16 lora/` (`7.4–8.9 GB` RAM, `SNR = ∞`) on `16–24 GB` Macs or `11.4 GiB` mixed `8-bit/4-bit` on `32 GB+` Macs.
   - **Ollama floating-point 4-bit (`-q nvfp4`, `8.0 GB`):** Passed the greedy BST loop gate with **zero loops (`has_loop: false`)** at **`48.87 tok/s` single-stream decode (`+45.7%` faster than `mxfp8`'s `33.54 tok/s`, `-30.0%` wall-clock)**, solving Held-Out Core tasks at a **`21.0s` passing median (`2.02×` faster than `mxfp8`)** while trading accuracy on multi-constraint reasoning (`41.7%` vs `75.0%`). Published alongside `:v1.1.0` / `:latest` (`mxfp8`) as **`marked/ailang-gemma-4-12b:nvfp4`** (`& :v1.1.0-nvfp4`) for `16–24 GB` laptops and fast-draft workers.

## 37. Round 9 (`g2e`) Multi-Package Swarm Study — Harness & SFT Fix `ReadFile` Compliance (`43% → 100%`), While Cross-Package API Reasoning Marks the `12B → 27B` Boundary

When `AILANG 12B v1.1.0` (`g2d`) was tested as the `$0` Tier-0 package worker in Chess Run 9 (`c9m2`, `8–15` interconnected packages with Opus-written signatures, Z3 contracts, and `unreachable("todo: ...")` bodies), it scored `0` green checkpoints (`100%` of its `6,539` prior training tool paths targeted `benchmark/...`, `motoko_agent_header()` hardcoded `benchmark/solution.ail`, and `5–7` workers queued onto `4` Ollama slots caused `8+` `stream: idle timeout` errors). We isolated harness vs. weight vs. model-capacity effects across three controlled rungs:

| Rung (`task-chess` Arm F, `4`-slot `:11436`) | Held-Out Core (`2×12` Motoko) | `stream: idle timeout`s | `benchmark/solution.ail` Hallucinations | Blind Overwrites | Step-0 `ReadFile` Compliance | `EditFile` + `pkg checkpoint` | Green Tier-0 Package Checkpoints |
|---|---:|---:|---:|---:|---:|---:|---:|
| `c9m2` (`v1.1.0` pre-fix, `300s` cap) | **`75.0%` (`18/24`)**, `42.4s` | `8+` | Pervasive | Pervasive | `25%` (`5/20`) | `0%` | `0` |
| **Rung 1 — `c9m3` (`v1.1.0` + M1 harness/concurrency, `0` GPUh, `90s` cap)** | **`75.0%` (`18/24`)**, `42.4s` | **`0`** | **`0 / 21`** | `3 / 21` *(blocked inline)* | `43%` (`9/21`) | `0 / 21` (`EditFile`), `1 / 21` (`cp`) | `0` (`todo` pkgs) |
| **Rung 2 — `c10m` (`g2e` SFT `999` iters on `450` zero-leak Studio pkg episodes, `90s` cap)** | `66.7%` (`16/24`), `80.3s` | **`0`** | **`0 / 20`** | **`0 / 20`** | **`100%` (`20/20`)** | `3 / 20` *(17 killed mid-Step-1 @ `90s`)* | `0` (`todo` pkgs) |
| **Rung 3 — Stage-4 `g2e-nvfp4` Probe (`48.4 tok/s`, `180s` cap, stub pre-inlined)** | — | **`0`** | **`0 / 7`** | **`0 / 7`** | Pre-inlined | `3 / 7` cleared `todo`s & called `EditFile`/`cp` | `0 / 7` |

1. **What harness + concurrency hygiene (`0` GPUh) solved permanently:** Task-neutralizing `motoko_agent_header()` (`motoko_agent#13` @ `43fd3536`), matching `PILOT_LOCAL_CONCURRENCY=4` to `OLLAMA_NUM_PARALLEL=4`, and evicting `:11434` VRAM under `rig.lock` eliminated **`100%` of `stream: idle timeout` errors (`8+ → 0`)** and **`100%` of `benchmark/solution.ail` path hallucinations (`0/48` across Rungs 1–3)**, while cutting Stage-1 escalation wall-clock from `484s → 270s`.
2. **What SFT (`mix-pilot9-g2e`, `999` train / `131` valid across `46` non-benchmark Studio packages) changed — and why `g2e` was NOT promoted (`D-FT-27`):** `g2e` (`val` loss `0.579 → 0.324`) drove Step-0 `ReadFile` compliance to **`100%` (`20/20`)** with **`0` blind overwrites**, and unlocked `EditFile` + `ailang pkg checkpoint` tool sequences. However, `40%` synthetic package episodes plus global `require_read_before_overwrite` regressed single-file Held-Out Core by `-2` (`18/24 → 16/24`, `42.4s → 80.3s`), so per `D-FT-27` **`g2e` was rejected and `AILANG 12B v1.1.0` remains the frozen `12B` production release**.
3. **Why multi-package repository work belongs to the `27B–35B` tier (`D-FT-27`):** Even after removing every speed and cold-start bottleneck in Rung 3 (`nvfp4` at `48.4 tok/s`, `180s` budget, `<pkg>/<pkg>.ail` pre-inlined), `g2e` cleared `todo` bodies on leaf packages (`material`, `divide`, `lan`) only to stall on **cross-package API unification** (guessing `chess/board`'s `int` piece representation as a tuple instead of inspecting `board/board.ail`) or spend `180s` reasoning over multi-module invariants (`epd`, `attacks`, `pins`). Combined with Chess Run 9's cost breakdown — where the Frontier Lead accounts for **`90%` (`$3.76 / $4.20`)** of swarm cost and all 21 Haiku workers combined cost `$0.43` — further `12B` training yields diminishing returns. Fine-tuning moves next to **`27B–31B` on GCP/Colab GPUs** (`~40 min`/epoch vs `10 h` on M4 Max), reusing `mix-pilot9-g2e` directly to cross the `1,650+` ELO multi-package worker & local-lead threshold.

## 38. Fine-Tuning `Qwen4-35B-A3B` on GCP Spot A100s — PLE, Native XML Tools, FLA Autotuner OOMs, and the 256-Expert `ParamWrapper` Trap

Bringing up BF16 LoRA fine-tuning of `Qwen/Qwen4-35B-A3B` (`55.96B` total params: `35.0B` language MoE + `20.50B` Per-Layer N-gram Embeddings + `0.45B` vision tower) on GCP Spot A100s (`ailang-multivac-dev`) surfaced eight architecture-specific failure modes worth recording for anyone training Qwen4-class hybrid MoE models ([full log & metered costs](./qwen4-35b-a3b.md)):

1. **Qwen4's chat/tool wire protocol is NOT Qwen3's.** `encoding_qwen4.py` uses `<|im_start|>tool\n...\n<|im_end|>\n` and XML `<tool_call>\n<function=...>\n<parameter=...>`, plus a leading `Reasoning effort is set to high.` system turn and prefilled `<|im_start|>assistant\n<think>` outside the loss mask. Delegating directly to `Qwen4ChatEncoder(tok)` gave `2,304/2,304` + `130/130` (`100.00%`) mask parity on the real tokenizer.
2. **Pin the `38.15 GiB` PLE `ngram_embedding` to CPU *and strip `AlignDevicesHook`*.** Because `layers.1` bundles `1.61 GiB` of decoder weights with `38.15 GiB` of PLE, `device_map="auto"` spills all 40 layers to CPU and Accelerate's `AlignDevicesHook._onload_weights` immediately OOMs trying to copy `38.15 GiB` to GPU. Materializing `ngram_embedding` directly in CPU RAM and removing its hook lets `Qwen4MoeTextNGramEmbedding.forward` execute its native CPU lookup cleanly.
3. **Disable HF Hub kernels (`use_kernels=False`, `USE_HUB_KERNELS=OFF`) and cache shards in regional GCS.** On unauthenticated VMs, `transformers 5.28` `set_use_kernels()` sends ~480 API calls to `kernels-community` and trips HTTP `429`. Caching the `105.9 GiB` shards once in regional GCS (`~680 MiB–2.0 GiB/s`, `$0` egress) eliminates repeated 5.5-minute HF downloads across debug/preemption boots.
4. **Chunk masked CE loss (`248,320` vocab) and offload frozen `lm_head` to CPU on `2×40GB` GPUs.** Standard CE materializes `16–48 GiB` of FP32 logits. Computing exact CE in `256`-token checkpointed chunks over only the `~14.5%` active target tokens keeps logits `<0.5 GiB`, and placing frozen `lm_head` (`0.95 GiB`) on CPU frees `+1.45 GiB` on GPU 1 while preserving full autograd gradients back across `.to("cpu")`.
5. **Set `FLA_CACHE_MODE=full` and guard Triton `Autotuner._bench` against CUDA OOM.** `flash-linear-attention` (`GatedDeltaNet`) defaults to `FLA_CACHE_MODE=disabled`, running multi-config Triton autotune sweeps whose register-spilling candidates reserve gigabytes of raw CUDA driver stack memory and throw `RuntimeError: Triton Error [CUDA]: out of memory`. Returning `[inf, inf, inf]` on OOM inside `Autotuner._bench` skips oversized candidates cleanly instead of aborting.
6. **Return scalar `loss` on `labels.device` (`cuda:0`) and set `per_device_eval_batch_size=1`.** With multi-GPU pipeline `device_map` and a custom loss wrapper, HuggingFace `Trainer` raises `ValueError: Calculated loss must be on cuda:0` if `loss` stays on the last GPU, and defaults `per_device_eval_batch_size` to `8` (instant OOM at the first eval checkpoint).
7. **`a2-highgpu-2g` (`2×A100`, `$2.90/hr`) beats `a2-highgpu-4g` (`4×A100`, `$5.45/hr`) for pipeline-parallel `batch=1`.** Under sequential `device_map` sharding, only one GPU computes at a time anyway — so `4×A100` costs `1.88×` more per hour for zero speedup, and on GCP `pytorch-2-9-cu129` + Driver `580.196.07` hit reproducible `cudaErrorIllegalAddress` faults on GPU 2/3 across three separate boots, whereas `a2-highgpu-2g` was 100% CUDA-clean across four boots.
8. **Avoid `peft` `ParamWrapper` on 256-expert 3D MoE tensors on 40 GB GPUs.** `ParamWrapper._LoraFactorsProxy` calls `torch.baddbmm(W, lhs, rhs)` across the entire 256-expert weight stack (`1.0 GiB gate_up_proj + 0.5 GiB down_proj = 1.5 GiB` dense allocation per layer on every forward and checkpoint recompute — ~120 GB/micro-step of HBM traffic when only 8/256 experts are active). Adapting **Attention + `GatedDeltaNet` + all 40 always-active `shared_expert` MLPs** (`r=32, alpha=64`, `--no-routed-expert-lora`) frees `>2.1 GiB`/GPU and eliminates the dense 256-expert copy bottleneck.
9. **Offload frozen `embed_tokens` (`970 MiB`) to CPU alongside `lm_head` to balance both 40 GB GPUs.** On Boot 15, Step 3's worst-case `8,192`-token sequence passed all 20 layers on GPU 1 in backward and missed GPU 0 by just `26 MiB` because GPU 0 held `embed_tokens`. Moving `embed_tokens` to CPU (lookup on CPU, return BF16 on `cuda:0`) balanced both GPUs to the exact MiB (`39,891 / 39,891 MiB`) and cleared all `288` steps with `0` OOM (`fd80e8a62`).
10. **Override `Trainer._load_from_checkpoint()` for in-place PEFT Spot resume.** HuggingFace `Trainer._load_from_checkpoint()` calls `accelerate.dispatch_model()`, which re-attaches `AlignDevicesHook` and moves CPU-pinned `embed_tokens` back onto GPU 1 (while `trainer_state.json` overwrites `--save-steps 25` back to `50`). Loading the `620` LoRA tensors in-place via `peft.load_peft_weights` + `set_peft_model_state_dict` and restoring `state.save_steps = 25` in `on_train_begin` gave **bit-exact resume to 16 decimal places** across three Spot handoffs (`eaeef4e12`).
11. **Enforce `bucket.location == vm.region` before caching `100+ GB` model shards in GCS.** Naming a bucket `-asia` (`asia-northeast1`, Tokyo) while running Spot A100s in `asia-northeast3` (Seoul) billed `$0.08/GB` (`~$8.50` per boot → `461 DKK` / `~$65` total) — **2.4× more than the GPUs themselves**. Moving to a same-region `asia-northeast3` bucket and refusing cross-region `hf_cache/` transfers in `gcp_qwen4_train_job.sh` dropped all subsequent transfers (including the `104.25 GiB` `merged_bf16` and `33.08 GiB` GGUF) to `$0.00` (`11f45adfb`).
12. **Quantize `Q4_K_M` on a same-region CPU Spot VM (`~$0.12`) and inject `tokenizer-compat/tokenizer.json` BPE merges.** Building `Q4_K_M` (`33.08 GiB`) on a `32`-vCPU Seoul Spot VM saved `~71 GiB` (`~$8.60`) of GCP→Internet egress. Because Qwen4 keeps `tiktoken.model` at repo root and BPE merges + Jinja template under `tokenizer-compat/`, `llama.cpp` needs `trust_remote_code=True` during conversion and omits `tokenizer.ggml.merges` (`247,587`) and `tokenizer.chat_template` despite populating all `248,320` tokens with `0` mismatches. `tools/finetune/patch_gguf_qwen4_tokenizer.py` injects both metadata keys into the GGUF v3 header locally without re-quantizing.

**The habit:** treat cloud MoE fine-tuning as a systems checklist — assert `bucket.location == vm.region` before any `100 GB` cache pull, pin all frozen `>1 GiB` embedding/head tables to CPU without `AlignDevicesHook`, checkpoint every `~40 min` with in-place PEFT resume, and verify GGUF tokenizer merges (`tokenizer.ggml.merges` + `tokenizer.chat_template`) before declaring export done.

## 39. Run the Stage-0 local `2×2` base control before booting a cloud GPU — and never train a `2,270`-ELO base on a `1,540`-ELO foreign family's traces (`preflight_gate.py`)

In `AILANG 35B-A3B` Rounds `v1` (`13/24`) and `v2` (`15/24`, `1,535.6` ELO, `87.9m` suite time), we booted GCP GPUs and trained `Qwen/Qwen4-35B-A3B` against the `22/24` OpenRouter full-prompt benchmark bar *without* first measuring the untrained `qwen4:35b-a3b` (`Q4_K_M`) base model locally under the `2k` `ft-compact-v1` prompt — and enlarged `Corpus v2.1` (`2,715` rows) by pooling `1,609` (`59.3%`) historical `~1,540`-ELO Gemma-4 / Pilot-5 trajectories, `888` synthetic 1-line `<think>` fillers (`44.2%` unique diversity), and `619` episodes that stopped on `WriteFile: ailang check: OK` without running `ailang run`, trained at `lr = 8e-5` for `2.0` epochs (`lr × epochs = 1.6e-4`).

When we finally ran the missing `$0` **Stage-0 Local `2×2` Untrained Base Controls** on isolated `:11439` (`Ollama v0.40.25`, `128k` ctx, frozen `v1.0.2` stdlib), two facts overturned our assumptions immediately:
1. **Untrained local `qwen4:35b-a3b` (`Q4_K_M`) already scored `21/24` (`87.5%`) under *both* the `31k` full prompt (`2,269.5` ELO, `35.8m` suite, `138.6k` out tokens) and the `2k` compact prompt (`1,944.5` ELO, `12/12 = 100%` Core, `47.7m` suite)!**
2. **Training a `2,270`-ELO `Qwen4` base for 2 epochs on `1,540`-ELO Gemma-4 prose dragged the model *down* by `-409` to `-734` ELO (`1,535.6`) while bloating output tokens `1.9×` (`188.3k → 357.1k`).**

Because prose-only lessons get forgotten across 80-turn threads and context compactions, we built [`tools/finetune/preflight_gate.py`](https://github.com/sunholo-data/ailang/blob/dev/tools/finetune/preflight_gate.py) (`19/19` unit tests) and wired SHA-256 `preflight_receipt.json` verification into `gcp_qwen4_train_job.sh` before PyTorch loads weights. Running `preflight_gate.py` against `Corpus v2.1` caught and blocked **6 of 7 gates (`G1_CONTROL_ZERO`, `G3_FAMILY_PURITY`, `G4_THOUGHT_QUALITY`, `G5_VERIFY_BEFORE_STOP`, `G6_TOOL_SCHEMA_HYGIENE`, `G7_HYPERPARAM_SANITY`) in `10` seconds**.

**The habit:** never trust prose checklists across long fine-tuning threads — enforce Stage-0 local `2×2` controls, `100%` same-or-stronger family purity, runtime-verified stops, and `lr × epochs <= 4.0e-5` mechanically in `preflight_gate.py` before any cloud VM boots.

## 40. Qwen4's native adaptive `<think></think>` (`encoding_qwen4.py`), `$3.60` single-`H100` training, and the `73.6×` USB-vs-NVMe PLE `mmap` prefill cliff

Three `Qwen4-35B-A3B` mechanics made a `2.7×`–`73.6×` difference during `v3` ([full Tier-2 log](./qwen4-35b-a3b.md)):

1. **Qwen4 uses native *adaptive* thinking (`<think></think>` on trivial tool steps):** Unlike Gemma 4 (where empty `<|channel>thought\n<channel|>` suppressed reasoning globally — Field Note 30), first-party `encoding_qwen4.py` (`lines 310–314` & `428–443`) intentionally emits `<think></think>` (`0` thought tokens, with `</think>` inside the trainable loss mask) on routine mechanical steps (`ReadFile`, `BashExec`, final stop) and emits full `<think>...</think>` reasoning only on synthesis and debugging turns. Harvesting `Corpus v3` (`586` train / `42` valid, `$1.03` via OpenRouter `qwen/qwen4-35b-a3b`) with native adaptive thinking dropped Step-1 cross-entropy loss (at `lr = 0.0`) **`2.7×` from `0.826` (`v1`/`v2`) to `0.3053`**, converged monotonically (`eval_loss`: `0.3345 → 0.3199`), and cut inference output bloat by `35%`.
2. **`1× H100 80GB` (`$3.60` Spot) beats `2× A100 40GB` (`$36.16` Spot) by `10×` on cost and `13×` on wall-clock:** Placing all 40 decoder layers on a single `H100 80GB` (`a3-highgpu-1g`) while keeping frozen `38.15 GiB` PLE (`ngram_embedding`), `model.visual`, `embed_tokens`, and `lm_head` in CPU RAM eliminated sequential pipeline-parallel GPU idle bubbles and completed `1.25` epochs in `~55` minutes for `$3.60`.
3. **Never serve a PLE GGUF from an external USB drive (`13.6 tok/s` vs `998–1,150 tok/s` prefill):** Qwen4's `13.4 GiB` quantized Per-Layer N-gram Embedding table (`per_layer_token_embd.weight`) is lazy-`mmap`ped per token rather than wired into GPU VRAM (`21–23 GB` active VRAM). Storing the `33.08 GiB` `Q4_K_M` GGUF on `/Volumes/BACKUP` (USB) stalled prefill at **`13.6 tok/s`** due to random page faults; moving it to internal NVMe (`~/models/finetune/`) jumped prefill **`73.6×` to `998–1,150 tok/s`** (`84.6 tok/s` 1-stream decode, **`104.1 tok/s` aggregate across `4 × 128k` parallel streams in `23 GB` VRAM**).

**The habit:** read the base model's first-party `encoding_*.py` before designing `<think>` filters, prefer a single `80 GB` GPU + CPU-pinned PLE over multi-GPU `device_map` sharding, and always keep PLE GGUFs on internal NVMe SSDs.

## 41. The Context-Distillation Discovery Paradox above `2,000` Base ELO — why `31k → 2k` SFT lifted dense `12B` (`+300` ELO) yet hurt linear-attention `Qwen4-35B-A3B` (`21/24 → 16/24`)

Even after fixing every dataset and hyperparameter defect in `AILANG 35B-A3B v3` (`7/7` `preflight_gate.py` gates PASS, 100% same-family Qwen4 adaptive-thinking episodes, `1.25` epochs @ `lr = 1.5e-5`, monotonic `eval_loss = 0.3199`), `v3` scored **`16/24` (`66.7%`, `1,594.8` ELO)** on Held-Out 24 under `ft-compact-v1` (`2k`) — trailing untrained local `qwen4:35b-a3b` (**`21/24 = 87.5%`**, `1,944.5` ELO under `2k`; `2,269.5` ELO and `35.8m` under `31k`). Per `D-FT-K` and `D-FT-29`, **`v3` was parked without public release**.

Crucially, `ailang eval-paired` showed **`b = 2` genuine Stretch wins alongside `c = 7` regressions**: `v3` newly solved **both `parse_prec_climb` (`219s`, `28`t) and `cp_60197` (`549s`, `28`t)** — two hard Stretch benchmarks that **untrained `Stock Base + 2k` failed** — and accelerated `log_file_analyzer` `2.6×` (`96s → 37s`). Yet `v3` hit `50`-turn `step_exhausted` caps on `graph_bfs`, `config_file_parser`, `contract_roman_numeral`, `binary_strings_1e18`, `dep_resolver_backtrack`, and `api_call_json`.

Inspecting Motoko's full tool-result logs (`.motoko/logfile/session_*.jsonl`) head-to-head against `Stock Base + 2k` revealed a regime boundary between **`~1,200`-ELO dense models** and **`>2,100`-ELO linear-attention MoEs**:

1. **Prompt-swap distillation (`31k` teacher → `2k` student) erases Step-0 `ReadFile` / `ailang docs` discovery:** When the `31k`-prompt teacher solved training benchmarks (`206/586` rows), `std/list.nth -> Option[a]`, `head -> Option[a]`, and `std/math.floatToInt` were visible in its system prompt, so it called `WriteFile` directly on Step 0 without running `ailang docs`. Under the `2k` `ft-compact-v1` prompt (which omits stdlib return types), **untrained `qwen4:35b-a3b`** noticed the missing signatures and ran `ReadFile` + `ailang docs` on Step 0–1 (`12/12` Core passes!), whereas **`v3`** cloned the `31k` teacher's Step-0 `WriteFile` habit and looped on `Option` unwrap / `floatToInt` mismatches that `166 MiB` of rank-32 LoRA (`586` rows) had not memorized.
2. **Linear-attention `GatedDeltaNet` (`30/40` layers) eliminates the KV-cache premise of `2k` prompt compression:** Dense `Gemma 4 12B` burned `78 GB` of VRAM at `128k` context and needed a `2k` prompt to batch 4 streams. `Qwen4-35B-A3B` holds **`4 × 128k` streams in `23 GB` VRAM** and reuses a cached prefix in **`3.8 ms`** — so stripping out stdlib signatures saved `0 GB` of VRAM while costing **`1.7×` more output tokens** and **`-5` passes**.

**The habit:** once an open-weight base model exceeds **`~2,000` Agent ELO** with linear/hybrid attention:
1. **Never swap `31k → 2k` prompts during SFT** — harvest and serve under the *exact same prompt* so runtime `ReadFile` + `ailang docs` discovery stays in-distribution.
2. **Switch from small-corpus offline SFT to on-policy verifiable RL (`GRPO` / `RLOO`)** gated by AILANG's deterministic `<100 ms` `ailang check + test + ai-check (Z3)` oracle (filtering out zero-variance tasks the base already passes so exploration habits are never overwritten), or restrict small adapters to **narrow symbiosis heads** (compiler-error repair / Z3 contract synthesis).

## 42. `$0` On-Device MLX `Dr. GRPO` on `Qwen4-35B-A3B` lifts Hard/Stretch `+8.3pp` and cuts tokens `-30.5%` — and exposes the `max_turns=6` Core-replay gap

Implementing Field Note 41's pivot (`M-FINETUNE-QWEN4-ONDEVICE-GRPO`, `2026-12-28 → 2027-01-01`), we trained a strict `mx.float32` rank-32 LoRA adapter on `Qwen4-35B-A3B-MLX-4bit` **100% locally on our `128 GB` M4 Max Mac Studio (`$0.00` cloud GPU spend)** for `100` durable mixed-outcome `Dr. GRPO` steps (`370` groups / `1,480` multi-turn tool rollouts, `S = 8,192`, `lr = 5e-6`, `beta_kl = 0.04`, zero-RAM `scale=0` `π_ref`) inside a `V13`-verified Motoko-parity sandbox (`15/15` exact Qwen4 token-ID match, `11/12` exact Val-12 pass-count match at matched 6-step budget, macOS `sandbox-exec` Seatbelt + `ailang run --policy fs_sandbox` two-mode external oracle).

Four operational and ML lessons stood out ([full Round-4 tables](./qwen4-35b-a3b.md#7-round-4--0-on-device-apple-silicon-mlx-verifiable-rl-dr-grpo-2026-12-28--2027-01-01)):

1. **Cooperative GPU sharing fails silently when `OLLAMA_KEEP_ALIVE > filler_interval` (`60m > 45m`):** Studio's Ollama keeps loaded `70 GiB` models pinned for `60m` while `os-rotation-filler` fires every `45m`, so waiting for `ollama_heavy == 0` before acquiring `rig.lock` starved MLX training indefinitely even when `rig.lock` was free. Acquiring `rig.lock` first and then sending a lease-authenticated `POST :11434/api/generate {"model": ..., "keep_alive": 0}` with `X-Rig-Lease: $AILANG_RIG_LEASE` freed `104–112 GiB` in `1s` without touching `embeddinggemma` or restarting Ollama.
2. **Online active-frontier cooldown gives a `2.5×` wall-clock speedup with zero bias:** After Pass 1–2, cooling tasks that hit `zero_pass_all_fail` (`0/4`) or `all_pass_skip_stage1` (`4/4`) twice in a row for 2 epochs cut durable step time from `~19m → ~7.7m`, keeping overflow at `1.89%` (`7/370`) and KL rock-solid (`mean KL = 0.0149`, `0` NaNs, `0` BST loops, Canary `3/6 → 4/6`).
3. **On-device `Dr. GRPO` genuinely generalizes to unseen hard benchmarks (`+8.3pp` across `32` Hard+Stretch blind benchmarks):** Selected strictly on Validation-12 (`ckpt_step_75`: `52.8%` vs `50.0%` stock), the unfused `80.8 MiB` BF16 adapter scored **`+8.3pp` on Blind Hard (`22/60 → 27/60`, `6W/2L`)**, **`+8.3pp` on Held-Out Stretch (`12/36 → 15/36`, `4W/2L`, flipping `log_file_analyzer`, `dep_resolver_backtrack`, `parse_prec_climb`, `stream_lcg_topk`)**, and **`+3.0pp` overall across `N = 44` independent blind benchmarks (`65/132 → 69/132`, `12W/8L`)** while cutting jointly-passing output tokens by **`-30.5%`** (`Wilcoxon p = 0.0668`) — dramatically outperforming all three `~$115` cloud SFT rounds (`v1`–`v3`).
4. **Why it still recorded `NEGATIVE_RESULT` (`D-FT-K`, `D-FT-30`) — no Core KL-preservation replay under `max_turns = 6`:** Held-Out Core slipped `-4/36` (`31/36 → 27/36`, chiefly `api_call_json` `3→1` and `pipeline` `3→1`), failing Gate 1 and Gate 2 (`sign p = 0.503`). Training exclusively on hard mixed-variance groups under a tight `6`-turn ceiling with zero Core anchor replay pushed the policy toward shorter, higher-risk edits that excelled on hard synthesis (`+8.3pp`) but occasionally over-edited/timed out on familiar Core tasks.

**The habit:** when running on-device verifiable RL on a `>2,000`-ELO base model, keep `skip_all_pass` for advantage updates **but add periodic KL-anchoring replay on Core/IO tasks** and align rollout turn caps (`8–10` turns at `S = 12,288`) with the served agent horizon before scaling past `100` steps.






