# Fine-Tune Round 6: A 12B AILANG Model That Is Actually Useful

**Status**: Planned. Quorum 2026-11-28: blocked twice (3 reviewers each round, all objections accepted and folded in below; see Quorum Record). Not re-run a third time. **F1 to F4 ratified by Mark, 2026-11-28 (D-FT-24).** Model name: AILANG 12B, repository path `<org>/ailang-gemma-4-12b`, per Google's Gemma variant naming guidelines (D-FT-23)
**Target**: v1.1.0
**Priority**: P1 (Medium)
**Estimated**: 6 to 8 days elapsed, 60 to 80 GPU-hours on the rig (Phase 4, if needed, adds about 15), zero metered spend
**Dependencies**: eval-harness fixes in `165ab8539` (landed); `~/models/finetune/bin/ailang-ft4` (built)
**Planner-Lane**: opus-required

Parent: [m-eval-finetuning-data-pipeline.md](./m-eval-finetuning-data-pipeline.md). Public record:
`docs/docs/finetuning/` (pilot-5, field notes 23 to 26, decisions D-FT-20 to D-FT-22).

Quorum trigger: #1 (this doc has freeze items a human ratifies) and #3 (it changes which eval
baseline counts as the bar).

## Problem Statement

Five pilots have trained a LoRA adapter on Gemma 4 12B. None has matched the untrained model given
the full AILANG teaching prompt. The working 12B AILANG model today is that untrained model plus a
prompt of about 27,000 tokens.

Measured (sources in the Verification Log):

| Configuration | Single-shot pass (72 samples: 24 held-out tasks, 3 each) | Agent, held-out tasks (see note) |
|---|---|---|
| Untrained + full prompt | 39% | 16 (12 of 12 Core) |
| Untrained + slim prompt | 3% | 9 |
| Best fine-tune on agent tasks (pilot-3) + slim | not run | 10 |
| Run c (code only, 2,004 examples) + slim | 17% | not run |
| Run e (adds reasoning and agent episodes, 3,519 examples) + slim | 6% | 0 of 4, stopped |

Note on counts: the held-out set is 24 tasks, 12 Core and 12 Stretch (`tools/finetune/heldout.json`). Earlier
pilots report agent results out of 23 because one Stretch task was swapped for a corrected version
(D-FT-17) and only 23 are shared across all arms. This round gates on the 12 Core tasks only.

Three things are wrong with how we have been working, apart from the scores:

1. **The bar and the fine-tune were never run under the same prompt.** The bar uses the full
   prompt; every fine-tune is served a 600-token slim prompt it must compensate for from weights
   alone. A fine-tune given the full prompt it was not trained with gets worse (run e: 3%).
2. **The harness understated weak models.** The agent task prompt gave a run command that could
   not work, and import errors were banked as runtime errors. Both are fixed, so every earlier
   agent number is on the wrong side of a baseline boundary.
3. **The runs drifted from the pilot-5 plan.** That plan builds 10,000 to 13,000 examples including
   standard-library reference entries (it estimated about 1,000; the pinned library exports 502
   functions, V13), and adds agent episodes only after the language
   gate passes. Run e trained 3,519 examples, 1,027 of them agent episodes, with no reference
   entries. In run e's agent transcripts the commonest failure is an invented standard-library name.

## Goals

**Primary goal:** a fine-tuned Gemma 4 12B that matches the untrained model with the full prompt on
the 12 Core held-out agent tasks while being at least twice as fast per task.

**Definition of useful (the bar, frozen by this doc):**

- **Accuracy:** each of the 12 Core tasks is run twice per arm (24 runs), through `ailang-ft4`.
  Fine-tune + serving prompt P passes at least as many runs as untrained + full prompt (arm 0d),
  minus two runs of tolerance. The per-task paired counts (`ailang eval-paired`) are published with
  the verdict. If the result is within two runs of the line either way, both arms are run a third
  time before the verdict is written.
- **Speed:** median wall-clock per Core run at most half of arm 0d's.
- **How P reaches the model:** per request, by the eval harness, as the teaching prompt at the head
  of the user message (`--prompt-version`), exactly as the slim and full prompts do today (V12). No
  Modelfile system prompt is involved anywhere in this round.
- The 12 Stretch tasks are reported, not gated.

**Success metrics:**

- Every arm compared in this round runs through one eval binary and one task prompt.
- No training run longer than 18 GPU-hours starts before its gate has passed.
- Each phase ends with a row in `docs/docs/finetuning/` written the day the number lands.

## High-Impact Decisions

### Design Freeze

| # | Decision | Proposed | Why a human ratifies |
|---|---|---|---|
| F1 | The bar is the Core set, re-measured on the fixed harness, not the old 16 of 23 | Yes | Changes which historical number counts |
| F2 | The fine-tune is trained and served under ONE prompt P of about 1,500 to 6,000 tokens, delivered per request in the user message, not the slim prompt | Yes | Reverses "replace the prompt"; the model will always be used with P |
| F3 | If the gated test (Phase 2) does not move, the rank-32 adapter on the 4-bit model is retired; the next step is a capacity change, decided by Mark | Yes | Ends a line of work |
| F4 | Release (hosting, name) waits until a fine-tune passes the bar | Yes | Mark, 2026-11-28 |

### Deferred Decisions

- Thinking style of training targets (empty thought, as run c, or reasoning distilled from the
  untrained model's own passing answers). Deferred to after Phase 2 so that Phase 2 changes one thing.
- Agent-behaviour data (look up with `ailang docs`, edit instead of rewrite). Deferred to Phase 4,
  as the pilot-5 plan's Stage 4 already requires.
- Vision and audio (D-FT-21).

## Solution Design

### Overview

Measure first, then change one thing per training run, with a stop rule on each step.

### Implementation Plan

**Phase 0: measurements, no training (about 30 GPU-hours).**

| Arm | What | Status |
|---|---|---|
| 0a | Untrained + slim, Core agent tasks, `ailang-ft4` | running |
| 0b | Run e + slim, Core, `ailang-ft4` | queued |
| 0c | Run c + slim, Core, `ailang-ft4` | queued |
| 0d | Untrained + full prompt, Core, two runs per task, `ailang-ft4`. **This is the bar.** | to add |
| 0e | Untrained, single-shot, compact prompt (about 1,600 tokens) and a new mid prompt (about 6,000 tokens: compact plus a signature table for the most-imported standard-library modules). Output limit 12,000 tokens for the single-shot arms only (0e and Phase 2), set as `max_output_tokens` in the run's copy of the lane (V18). In the banked untrained baseline 43 of 193 samples ran past 12,000 tokens and none of them passed (V21), so the limit removes no pass. Samples that stop at the limit are counted and reported per arm. Agent arms (0a to 0d, Phase 3) keep the existing 32,000 limit, so the bar is re-measured with only the harness fix changed. Both prompts are first registered in the eval folder's `prompts/versions.json` (the compact prompt file exists there but is not registered, V20) | to add |

Arm 0e gives the untrained model's pass rate against prompt size: 0% at none, 3% at slim, 39% at
full, and two new points between. **P is chosen from it:** the compact prompt, unless the mid prompt passes at least 8 more of 72
samples. The mid prompt costs about 5,400 more tokens on every training example and every request,
so it has to earn that.

**Phase 1: build mix f1 and f2 (no GPU, 2 days).**

- **f1:** run c's 2,004 examples (repository programs and benchmark-style solutions, code-only
  targets), every example rendered under P. Nothing else changes. An example that exceeds 12,288
  tokens under P is dropped and counted in the mix report, as `build_mix5.py` does today by length.
- **f2:** f1 plus one reference entry per exported function of the pinned standard library:
  **N = 502** (V13). An entry is the signature as `ailang docs --all-functions <module>.<name>`
  prints it and one short program that calls it, kept only if the pinned compiler accepts the
  program, and rendered under P.
- **Where the entry programs come from (no GPU, no metered spend):** first, mined: the shortest
  verified training-split program of 40 lines or fewer that imports and calls the function.
  Second, for functions with no such call site, written by Opus through the Claude subscription
  ([D-FT-7](../../../docs/docs/finetuning/decisions.md)), with the request text, model and date
  logged per entry and a 120-second limit per request. Every program, mined or written, must pass
  the pinned compiler. The yield report gives the two sources separately.
- **The mid prompt** is the compact prompt plus the signatures of the eight standard-library
  modules most often imported by training-split repository programs, counted by a script and
  recorded. Both prompt files live in the repo under `prompts/`, beside `ft-slim-v1.md` and
  `ft-none.md`, are registered in `prompts/versions.json`, and are copied into the frozen eval
  folder by `pilot5_baseline.sh`.
- **Yield floor for f2:** f2 is built and trained only if at least 70% of N (352 entries) verify.
  Below that, f2 is dropped, Phase 2 runs f1 alone, and a decision row records the yield.
- Held-out rule unchanged (`tools/finetune/heldout.json`); near-duplicate grouping unchanged.

**Phase 2: the gated test (two runs, 8 to 17 GPU-hours each depending on P; V22).**

Train f1 and f2 on run c's settings (rank 32, scale 10, learning rate 5e-5), **one epoch each**
(run c overfitted slightly in its second epoch, and under P each example is longer; see V22). Score each
single-shot under P with the 12,000-token limit, three samples on each of the 24 held-out tasks.

- **Gate:** the better of f1 and f2 passes at least **8 more of 72 samples** than the untrained
  model under P from arm 0e (8 of 72 is 11.1 points, the smallest whole number of samples above 10
  points). The paired comparison (`ailang eval-paired`) is reported with it. A margin of 5 to 7
  samples triggers exactly one re-run of both arms, and the re-run counts stand.
- **If the gate fails:** stop training. Before F3 is invoked, one check separates capacity from
  missing reasoning: the pass rate among samples that compile. If the fine-tune compiles clearly
  more than the untrained model under P but passes no more, the cause is reasoning, not capacity,
  and the first deferred decision is taken instead of F3.
- **If it passes:** Phase 3. f2 against f1 also says whether reference entries are worth their tokens.

**Phase 3: Core agent run of the winner under P through `ailang-ft4`, against arm 0d.** Before it
is scored, one full transcript is read start to finish (field note 23).

**Phase 4, only if Phase 3 misses on agent behaviour and not on language:** add a small slice of
agent episodes that look a signature up with `ailang docs` and repair with `edit`, and retrain.

### Conflict Surface and Reuse

No parser, type checker or runtime file is touched. The surface is the fine-tune tooling, and the
rule is to extend what built the earlier runs so that held-out handling, near-duplicate grouping
and the token limit stay identical across runs.

| Existing artifact | What it does today | Decision |
|---|---|---|
| `tools/finetune/build_mix5.py` | Built mix a and mix c (single-turn examples; 2,004 train lines in `mix-pilot5c`). Alternates the none and slim prompts by program hash | **Reuse.** Add `--prompt NAME` (render every example under one prompt) and `--reference FILE` (append reference entries). No new mix builder |
| `tools/finetune/build_mix5d.py` | Built mixes d and e (reasoning and agent episodes) | Not used this round |
| `tools/finetune/pilot5_run.sh` | Train, serve, narrower test, single-shot test, agent run; resumable; one rig lock. Already takes `RUN`, `MIX`, `NAME`, `BIN`, `HELD_SET`, `AGENT_TAG`, `AGENT_PV` | **Reuse** with `RUN=f1` and `RUN=f2`. Add a prompt-version override for the single-shot stage. No new runner |
| `tools/finetune/pilot5_baseline.sh` | Single-shot test, arms none / slim / full, binary fixed to `ailang-ft3` | **Edit:** `BIN` override, an arm list that can name P, and the 12,000 output limit. Rows already banked under `singleshot/<lane>/{none,slim,full}` are not rewritten: new arms write to new arm directories |
| `tools/finetune/train2.py`, `neardup.py`, `heldout.json` | Trainer wrapper, near-duplicate groups, held-out list | Unchanged |
| `ailang docs --all-functions <module>.<name>` | Prints one function's signature and doc (already called by `synth_episodes.py`) | **Reuse** as the source of reference entries |
| `tools/finetune/synth_episodes.py` | Simulates multi-turn agent episodes with tool calls; calls `ailang docs` inside them | **Not extended.** Its output is multi-turn episodes with tool scaffolding; reference entries are single-turn examples consumed by `build_mix5.py --reference`. A separate generator leaves the episode simulator untouched |

Nothing in the repo generates per-function reference entries today (V19), so one new file is
needed.

### Files to Modify/Create

- `tools/finetune/build_mix5.py` (edit, about 60 lines): `--prompt` and `--reference`
- `tools/finetune/stdlib_reference.py` (new, about 200 lines): one verified entry per exported function, with the yield report
- `tools/finetune/pilot5_baseline.sh` (edit, about 25 lines): `BIN`, arm list, output limit
- `tools/finetune/pilot5_run.sh` (edit, about 10 lines): single-shot prompt version override
- `prompts/ft-compact-v1.md` (new in repo; today it exists only in the eval folder)
- `prompts/ft-mid-v1.md` (new): compact plus eight module signature tables
- `prompts/versions.json` (edit): register both
- `docs/docs/finetuning/pilot-6.md` (new): the public log

## Examples

One f2 reference entry as a training example (user turn, then the target):

```text
[P]

## Task
Show the signature of `nth` from `std/list` and one short use.
```

The target is the signature as `ailang docs std/list` prints it and a three-line program that
calls it, stored only if the pinned compiler accepts the program.

## Success Criteria

- [ ] Arms 0a to 0e are banked with their eval binary revision and prompt version (TST-FT6-01)
- [ ] P is chosen by the rule in Phase 0 and recorded as a decision row (TST-FT6-02)
- [ ] Every f1 and f2 example renders under P and fits the 12,288-token limit (TST-FT6-03)
- [ ] Every reference entry's program passes the pinned compiler, and the yield against N = 502 is recorded with the floor decision (TST-FT6-04)
- [ ] The Phase 2 gate is evaluated on the stated rule before any further training (TST-FT6-05)
- [ ] The winner meets or misses the frozen bar, and either result is published (TST-FT6-06)

## Testing Strategy

| ID | Level | Given / When / Then |
|----|-------|---------------------|
| TST-FT6-01 | integration | Given a finished arm, when its result rows are read, then each carries one prompt version and the run log names the eval binary revision |
| TST-FT6-02 | manual | Given arm 0e's two pass rates, when P is chosen, then the choice follows the 5-point rule and is written to `decisions.md` |
| TST-FT6-03 | unit | Given mix f1 or f2, when each example is rendered with the training tokenizer, then none exceeds 12,288 tokens and each begins with P |
| TST-FT6-04 | unit | Given a reference entry, when its program is checked with the pinned compiler, then it passes, else the entry is dropped and counted |
| TST-FT6-05 | integration | Given the f1 and f2 single-shot results, when the gate script runs, then it prints pass or fail from the 8-sample rule, the paired counts, the number of samples that stopped at the output limit, and whether the 5-to-7 re-run band applies |
| TST-FT6-06 | integration | Given two runs per Core task for the winner and for arm 0d, when compared, then the accuracy and speed bars are each reported as met or missed with paired per-task counts, and a result within two runs of the line triggers a third run first |

## Verification Log

| # | Claim | How it was checked | Result |
|---|---|---|---|
| V1 | Untrained + full prompt: 39% single-shot, 16 of 23 agent, 12 of 12 Core | `docs/docs/finetuning/pilot-5.md` (baseline row, 2026-11-16) and `pilot-4.md` | as stated; measured on the OLD harness, so arm 0d re-measures it |
| V2 | Untrained + slim: 3% single-shot, 9 of 23 agent | same pages; `decisions.md` D-FT-18 | as stated |
| V3 | Run c: 11% / 17% / 18% pass (none / slim / full) | `pilot-5.md` log, 2026-11-25 | as stated |
| V4 | Run e: 7, 4 and 2 of 72 pass | `~/models/finetune/pilot5/e/run.log`, 2026-11-28 | as stated |
| V5 | Run e agent run: 0 of 4; 1 dropped response of 340 | same log; `tools/finetune/trace_dropped.py` on the trace | as stated |
| V6 | The task prompt's run command could not work | `git show 165ab8539`; the first request in the run e trace shows the working directory and the bare `solution.ail` command | confirmed, fixed |
| V7 | Training and Ollama render prompts the same way | training tokenizer against Ollama's reported prompt tokens on 18 requests | equal to within a constant 3 tokens |
| V8 | Converting the model for Ollama does not lower the score | same 54 tasks: adapter in MLX 18 compile, Ollama build 16; 8 and 6 discordant | no difference |
| V9 | No training example exceeds 12,288 tokens; 70% of run e's agent turns did | tokenised `mix-pilot5e/train.jsonl`; prompt tokens in the trace | max 12,246; eval median 23,449 |
| V10 | Mix e holds no standard-library reference entries | `mix-pilot5e/mix_report.json` sample kinds | none of the kinds is a reference entry |
| V11 | Training speed is 15 to 25 seconds per iteration | run a: 3,008 iterations in 12 h 40 min; run e: 5,278 in 36.5 h | 15.2 s and 24.9 s |
| V12 | The eval delivers the teaching prompt per request in the user message, not through a Modelfile | first chat request in the run e agent trace: the `developer` message is pi's agent prompt and the `user` message begins `<!-- ft-slim-v1: ...` | confirmed |
| V13 | The pinned standard library exports 502 functions and 62 types | `grep -rhcE '^\s*export (pure )?func '` and `'^\s*export type '` over `~/models/finetune/std-ft3/std` (51 files) | 502 and 62 |
| V14 | `ailang eval-paired` exists | `ailang eval-paired --help` prints its flags | confirmed |
| V15 | The pinned compiler prints library docs | `~/models/finetune/bin/pinned/ailang docs std/list` prints the module page; `synth_episodes.py` lines 136 and 222 already call `ailang docs --all-functions <module>.<name>` | confirmed |
| V16 | `build_mix5.py` is the script that built mix c, and it has no single-prompt option | its docstring and `add_argument` list (`--desc --prompts --out --limit --max-chars --seed --eval --eval-cap`); `mix-pilot5c/train.jsonl` has 2,004 lines | confirmed |
| V17 | The held-out set is 12 Core and 12 Stretch | `tools/finetune/heldout.json` | 12 and 12, one amendment |
| V18 | The single-shot output limit is the lane's `max_output_tokens`, 32,000 today | `internal/modelreg/models.yml`, lane `ollama-gemma4-12b`; six run e samples stopped at exactly 32,000 output tokens | confirmed |
| V19 | No existing script generates per-function reference entries | `grep -ln "ailang docs" tools/finetune/*.py` returns `synth_episodes.py` and `thoughts.py` (agent-episode simulation) and test files; none writes reference examples | confirmed |
| V20 | The compact prompt file exists in the eval folder but is not a registered prompt version | `ls ~/models/finetune/evalroot/prompts` shows `ft-compact-v1.md`; `versions.json` lists only `ft-slim-v1` and `ft-none` among the fine-tune prompts | confirmed |
| V21 | A 12,000-token output limit removes no pass from the single-shot test | banked untrained baseline, `eval_results/finetune-pilot5/singleshot/ollama-gemma4-12b`: full prompt 14 of 72 samples over 12,000 tokens, slim 19 of 71, none 10 of 50; passes among them 0, 0 and 0. Median output 4,950 (full), 7,641 (slim), 6,193 (none) | confirmed for single-shot; not applied to agent arms |
| V22 | Run c trained 4,008 iterations in 15 h 22 min | `~/models/finetune/pilot5/c/run.log`, train START 2026-11-24T11:29Z, DONE 2026-11-25T02:51Z | 13.8 s per iteration. One epoch of f1 (2,004 iterations) is about 8 h under a prompt of slim's size. Under the mid prompt each example is about 5,400 tokens longer; run e's 24.9 s per iteration at about 3,100 tokens per example puts one epoch at 14 to 17 h. The exact figure is measured from the rendered mix before the run starts |
| V23 | Prompt sizes, measured with the training tokenizer | `tools/finetune/build_mid_prompt.py` | compact 2,082 tokens; mid 4,733 (not the 1,600 and 6,000 estimated above). Mid adds about 2,650 tokens per example, so V22's 14 to 17 h is pessimistic: f1 under mid is 12.8M tokens against run e's 10.8M |
| V24 | f1 under compact | dry run into `~/models/finetune/mix-pilot6-f1-dryrun/` | 2,001 train / 98 valid, 7.29M tokens, median 3,145, 9 dropped for length, 3 dropped as held-out paths |
| V25 | Held-out leak in mixes a, c, d, e | two `benchmarks/prompt_injection/expected_ailang_*.ail` records marked `split: train` in `desc.jsonl`; found in each mix's `train.jsonl` | confirmed; fixed in `build_mix5.py` (a2948a38a). Every fine-tune scored 0 of 3 on that task in every arm, so no banked result gained. f1 is therefore run c's mix minus these records, not exactly run c's 2,004 |
| V26 | Reference yield | `~/models/finetune/data-p6/reference_report.json`; independent re-check of all written programs with the pinned compiler | mined 264, written 238, total 502 of 502; floor met; f2 will be built. P3 is resolved |
| P1 | PENDING: the untrained model's pass rate under the compact and mid prompts | arm 0e | not measured |
| P2 | PENDING: untrained + full prompt on the fixed harness | arm 0d | not measured |
| P3 | PENDING: how many of the 502 reference entries verify. The 70% floor (352) decides whether f2 exists | Phase 1 | not attempted |

## Where The Work Is Running (for whoever picks this up)

Updated 2026-11-28. A session can end without warning, so the state lives on disk, not in a session.

| What | Where |
|---|---|
| Phase 0 agent arms 0a to 0d | `~/models/finetune/pilot6/phase0_chain.sh`, started detached (`nohup`). Log: `~/models/finetune/pilot6/phase0_chain.log`, one `ARM <id> DONE` line per arm with its pass count |
| To resume after a reboot or a kill | Run the same script again. Each arm is a `pilot5_run.sh agent` stage with its own state under `~/models/finetune/pilot5/{x4base,x4e,x4c,x4full}/state/`, and finished results are skipped |
| Results | `eval_results/finetune-pilot5/agent/<model>-ft4/` (slim prompt) and `<model>-ft4-full/` (full prompt, the bar) |
| Eval binary | `~/models/finetune/bin/ailang-ft4` (built from `165ab8539`) |
| Fine-tune under test | `gemma4-12b-ailang-p5e-textonly` (run e) and `gemma4-12b-ailang-p5c` (run c) in Ollama |
| Not yet started | Arm 0e (single-shot prompt-size curve), Phase 1 mixes, Phase 2 training. Tooling for these is being built; see the git log for `tools/finetune/` |
| Do not | Run `ollama create` or `ollama rm` while an arm holds the rig lock; start a training run before arm 0e and arm 0d have been read |

## Quorum Record

Two rounds on 2026-11-28, author and in-session controller Claude Fable 5.2 (verdict: pass, with
the stated weakness that code-only targets may fail the gate for want of reasoning, not capacity).
Reviewers: gemini-4-carbon, oc-glm-5-3, oc-kimi-k3. Artifacts in `.ailang/state/mission-quorum/`.

| Round | Result | Objections | Answered by |
|---|---|---|---|
| 1 | blocked, 3 of 3 reject | New scripts forked instead of extending the existing ones; held-out and library counts inconsistent; prompt delivery unverified; no yield floor for f2; bar flips on one task | Conflict Surface and Reuse; V12, V13, V17; yield floor; two runs per Core task |
| 2 | blocked, 3 of 3 reject | How reference programs are produced; mid prompt file and registration not listed; the 12,000 limit unverified and applied to the bar; gate stated as both 10 points and 7 samples; Phase 2 time estimate; `synth_episodes.py` not considered | Entry sources; prompt files; V21 and the limit confined to single-shot arms; the 8-sample gate; V22 and one epoch; Conflict Surface row |

The second-round fixes have not been re-reviewed. No reviewer objected to the direction of the
plan (measure first, one prompt for training and serving, a gated small run, a named stop rule);
every objection was about a premise or a rule that was stated loosely.

## Non-Goals

- Replacing the prompt entirely. Five pilots tried.
- Vision and audio.
- Hosting, naming and release. These wait for a fine-tune that passes the bar; the recorded route
  is adapter and fused weights to a model host, plus an Ollama model, plus a Modelfile in the repo.
- A package-upgrade eval. Wanted, and it measures the real job, but it is its own design.
- Any change to the AILANG language, compiler or standard library.

## Timeline

| Days | Work | GPU |
|---|---|---|
| 1 to 2 | Phase 0 arms (0d runs each Core task twice) | about 30 h |
| 2 to 3 | Phase 1 mixes (in parallel with Phase 0) | none |
| 4 to 5 | Phase 2, two runs and their single-shot tests | 20 to 38 h |
| 6 to 7 | Phase 3 agent run and transcript read | about 8 h |
| 8 | Write-up; Phase 4 only if indicated | none |

## Risks & Mitigations

| Risk | Mitigation |
|---|---|
| The adapter is too small to hold a language, whatever the data | Phase 2 finds out for 20 GPU-hours; F3 names what happens next |
| 72 samples is a noisy test; a few samples could be chance | Paired comparison by task is reported with the gate; a margin of 5 to 7 samples is re-run once before any decision |
| The reference slice mostly fails to verify, so f2 is nearly f1 | The 70% yield floor; below it f2 is dropped and that is recorded |
| The mid prompt does not help the untrained model more than compact | The rule picks compact, which is cheaper |
| Training under P makes the model dependent on P | Intended. The model ships with P |
| Code-only targets suppress thinking, as in run c | Known and accepted for Phase 2; it is the first deferred decision |
| A session ends mid-run and its context is lost, as on 2026-11-28 | Each phase is a resumable script; each result is published the day it lands |

## Axiom Compliance

This is an experiment plan for a model that writes AILANG. It changes no language semantics.

| Axiom | Score | Justification |
|-------|-------|---------------|
| A1: Determinism | 0 | No language change |
| A2: Replayability | 0 | No impact |
| A3: Effect Legibility | 0 | No impact |
| A4: Explicit Authority | 0 | No capability change |
| A5: Bounded Verification | 0 | No impact |
| A6: Safe Concurrency | 0 | No impact |
| A7: Machines First | +1 | A faster local model for routine AILANG work |
| A8: Minimal Syntax | 0 | No new syntax |
| A9: Cost Visibility | +1 | The bar includes measured time per task |
| A10: Composability | 0 | No impact |
| A11: Structured Failure | 0 | No impact |
| A12: System Boundary | 0 | No impact |

**Net Score: +2.** No hard violation on A1, A3, A4 or A7.

## References

- `docs/docs/finetuning/pilot-5.md`, `field-notes.md`, `decisions.md`
- `tools/finetune/pilot5_run.sh`, `tools/finetune/heldout.json`
- Commit `165ab8539` (eval-harness fixes)
