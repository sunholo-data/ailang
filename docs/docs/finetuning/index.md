---
sidebar_position: 1
title: Fine-tuning AILANG models
description: Research log for training small, local AILANG-expert models — what we measured, what we decided, and what we publish.
reviewed: 2026-12-31
reviewBy: 2027-03-31
tier: internal
---

# Fine-tuning AILANG models

Can a local coding agent work with a shorter AILANG teaching prompt? In [Round 7](./round-7.md),
the 12B fine-tune finished runs faster with a 2,000-token prompt, but passed fewer runs than
the base model with the full prompt. For setup and prompt exports, see [Local models](../models/index.md#teaching-prompts).

## Status

### AILANG 12B

AILANG 12B is a model fine-tuned on AILANG code, based on Gemma 4 12B. Gemma is a trademark of Google LLC.

Round 7 tested each of 12 held-out Core tasks twice. The team used the full-prompt result
as its accuracy target and measured wall time across all runs, including failures.

| Model in the `pi` agent | Teaching prompt | Core runs passed | Median time per run |
|---|---|---|---|
| Gemma 4 12B (base) | Full, about 27,000 tokens | 18/24 (75%) | 181.8 s |
| AILANG 12B v1.0.0 | `ft-compact-v1`, about 2,000 tokens | 15/24 (62.5%) | 55.8 s |

The team published v1.0.0 below the accuracy target. [AILANG 12B v1.1.0](../models/ailang-12b.md#benchmark-results)
scored 75% on held-out Core with Motoko’s `ollama_12b` profile. The agent changed too,
so the difference cannot be attributed to training alone.

### Qwen4 35B-A3B

The [Qwen4 study](./qwen4-35b-a3b.md) used 12 Core and 12 Stretch tasks. Stock Qwen
solved 21 of 24 with either prompt. With the full prompt (`v0.16.21`) it solved 11 Core
and 10 Stretch tasks. With `ft-compact-v1` it solved 12 Core and 9 Stretch tasks.
The best fine-tune solved 16 of 24. The team kept [stock Qwen](../models/ailang-35b-a3b.md)
and left the three experimental sets of weights unpublished.

## Post-`v1.0.0` strategy: parallel serving, publishing, retraining policy, and bigger models

- **Serving.** The compact prompt leaves room for tool results in a 16k context.
  See the [parallel serving measurements](./parallel-swarms.md) for memory use and throughput.
- **Retraining.** On each minor release, compare 12B with the published model on the same
  24 Core runs. A drop of two or more passes triggers a review. Check compiler diagnostics
  and tool behavior before retraining. [Decision D-FT-27](./decisions.md) records the criteria.
- **Larger models.** [Decision D-FT-29](./decisions.md) records why the team stopped
  supervised fine-tuning on Qwen4 and what to test before another training run.

## Failed paths, and when to walk them again

The pilot logs record the results. The last column gives the team's judgment about when
to revisit each approach.

| Path | What the measurement showed | Recorded in | Worth walking again when |
|---|---|---|---|
| Train on agent runs from frontier models (pilot-1) | Negative, with the causes found: a harness gate, context, and a thinking format in training that differed from the one served | [Pilot-1](./pilot-1.md) | Not as it was. Training in the served format is now a rule for every run |
| Train agent habits with a slim prompt (pilot-2) | The agent protocol was fixed and tokens fell three times, but it passed fewer tasks than the untrained model | [Pilot-2](./pilot-2.md) | The model already knows the language and only its tool use is weak |
| Repair the model's own mistakes and train on the repairs (pilots 3 and 4) | Three rounds added nothing measurable over the slim prompt alone. Stopped by D-FT-18 | [Pilot-3](./pilot-3.md), [Pilot-4](./pilot-4.md) | A model that passes the language gate still fails as an agent. The 7,860 passing agent runs are kept for that case |
| Give a fine-tune the full teaching prompt as a fallback | Worse than no training, twice: 1 of 23 in pilot-3, and 0% against 39% in pilot-5 run a | [Pilot-4](./pilot-4.md), [Pilot-5](./pilot-5.md) | The full prompt is part of the training examples, which needs a trainer that can take 27,000-token sequences |
| Retry a dropped response in the agent harness | Not built. Five of six dropped runs were the model repeating itself, which a retry would not fix | [Pilot-4](./pilot-4.md) | Dropped responses are common in a model that otherwise writes correct programs |
| Raise LoRA rank from 32 to 128 on 12B (pilot-5 runs b and b2) | Diverged twice: at step 160 (unscaled `scale=10`) and at steps 880–980 even with `scale=2.5` (`scale × rank = 320`), with no validation-loss advantage over rank 32 before breaking | [Pilot-5](./pilot-5.md) | Lower learning rate (`≤1e-5`) or QDoRA / gradient clipping if rank 32 saturates on the full 10k+ dataset |
| Train code-only targets under `enable_thinking=True` with no `reasoning` field (pilot-5 runs a and c) | Reached 44% slim-prompt compile rate (matching full-prompt base), but trained an empty `<\|channel>thought\n<channel\|>` span that suppressed test-time reasoning (~430 tokens vs 3k–6k) and dropped pass-given-compile from 88% to 38% | [Pilot-5](./pilot-5.md) | Never for multi-step algorithmic tasks; always populate `reasoning` |
| Trust `tokenizer.apply_chat_template` to keep `message['reasoning']` on non-tool turns (pilot-5 run d) | Gemma 4's HuggingFace Jinja template guards `<\|channel>thought` with `and message.get('tool_calls')`, silently stripping `reasoning` from all 2,148 single-turn items and episode final replies (output stayed at ~423 tokens) | [Field notes](./field-notes.md#18-decode-the-unmasked-token-ids-chat-templates-can-silently-strip-your-targets), [Pilot-5](./pilot-5.md) | Never without decoding the unmasked target token IDs; `train2.py` now patches the template and asserts `<\|channel>thought` on every reasoned turn |
| Filter dropped tool calls only above 500 tokens (`--min-tokens 500`) or dilute `<\|tool_call>` below 20% of the mix (pilot-5 run d) | Hid short malformed `bash`/`read`/`edit` drops (`52–154` tokens) that terminated 25% of Pilot-4 runs (`6/24`) and 100% of Run d's early agent runs (`4/4`) via empty `stop` turns | [Field notes](./field-notes.md#20-short-dropped-tool-calls-end-agent-loops-silently-dont-only-look-above-500-tokens) | Always measure `--min-tokens 25` alongside `>=500`, and keep tool-calling turns well represented (`62%` of turns in Run e) |
| Render unreasoned turns under `enable_thinking=True` (`<\|think\|>` present with `<\|channel>thought` absent, Round 6 `f1`/`f2`/`f3`) | Trained the adapter to skip thinking whenever `<\|think\|>` is active (`f1` stopped at `3/44` pass, `509` median tokens; `100%` of `f1`/`f2` and `85%` of `f3` affected) | [Pilot-5](./pilot-5.md), [Decisions](./decisions.md) (`D-FT-25`) | Never emit raw output under `<\|think\|>` without `<\|channel>thought\n...\n<channel\|>` |
| Pre-fill `<\|channel>thought\n<channel\|>` in `mask = 0` (`enable_thinking=False`) on `92%` of rows while serving under `think = True` (Round 7 `g1`) | Converged to `val = 0.367` (`3,814` steps) and passed **`3/10` probes when served with `think = False`**, but under Ollama's default `think = True` (including `/api/chat` with tools), **`47/50` (`94%`)** wrote concise AILANG code directly inside `resp.Thinking` without emitting `<channel\|>` (`0/50` passes, `tool_calls = None`) | [Round 7](./round-7.md), [Field notes](./field-notes.md#30-prefilling-channelthoughtnchannel-with-mask--0-on-92-of-rows-creates-a-thought-channel-code-trap-under-think--true) | Populate concise `<\|channel>thought\n...\n<channel\|>` on 100% of `weight = 1` turns when the served model runs with `think = True` |
| Inject post-hoc `ailang check` feedback into `pi`'s `write` / `edit` tool results (`eval_autocheck.ts` v1 & silent-on-OK `eval-autocheck-v2.ts`) | Worse than raw unmodified `pi` twice: v1's `[ailang check: OK]` string dropped `g2b` from `45.2%` to `33.3%` (`8/24`); even silent-on-OK v2 (`undefined` when clean, error-only on compile failure) dropped `g2c` from **`62.5%` (`15/24`) to `50.0%` (`12/24`)** via an implicit contrast trap (`3` new `logic_error`s where bare `Successfully wrote to ...` after an earlier error injection caused premature stop before `bash: ailang run`) | [Field notes](./field-notes.md#33-even-silent-on-ok-write-time-autocheck-creates-an-implicit-contrast-trap-unless-trained-in-distribution), [Round 7](./round-7.md) | Only when the SFT training episodes themselves are generated with that exact `write`-time compiler-feedback format in-distribution |
| Train Qwen4 on solutions written with the full prompt, then serve it with a compact prompt | The best fine-tune skipped file and library lookups that helped the stock model solve seven tasks. | [Qwen4 study](./qwen4-35b-a3b.md) | Training and serving use the same prompt and the compiler can verify the answers |
| A larger base model on the rig | Not trained on the rig (`150+ h` local epoch). Moved to `1× H100 80GB` GCP Spot (`~55m`, `$3.60`/epoch with CPU-pinned PLE) | [Tier 2 — Qwen4 35B-A3B](./qwen4-35b-a3b.md) | Cloud single-H100 training mechanics are solved; waiting on verifiable RL (`GRPO`) or organic `10k+` corpus |

To compare runs, record the base model, compiler, standard library, tasks, agent and exact
[teaching prompt](../prompts/index.md#historical-versions--metadata) for each run.

## Pages

- [Field notes](./field-notes.md): what fine-tuning is like day to day, drawn from what happened here.
- [Decision log](./decisions.md): every decision with its date, owner and reason.
- [Baseline](./baseline.md): which model size knows enough AILANG to be worth tuning.
- [Training data](./data.md): where the data comes from, the rules, and coverage gaps.
- [Pilot-1](./pilot-1.md): the recipe, the training curve, the traps, and the A/B result.
- [Pilot-2](./pilot-2.md): training in the served format, and what it fixed and did not.
- [Pilot-3](./pilot-3.md): training on the model's own mistakes, and the habit of looking things up.
- [Pilot-4](./pilot-4.md): a second round, short writes, and breaking loops.
- [Pilot-5](./pilot-5.md): teach the language first, from our own verified code.
- [Round 7](./round-7.md): mode-consistent `<|think|>` / `<channel|>` rendering, same-family Gemma 4 context distillation, and Z3 + `ailang test` self-verification.
- [Serving costs](./costs.md): rig against Cloud Run, Vertex and per-token hosts.
- [Where AILANG 12B sits](./comparison.md): anchored open-model and cheap-cloud ELO ladder.
- [Tier 2 — AILANG 35B-A3B (`Qwen4-35B-A3B` SFT study & negative result)](./qwen4-35b-a3b.md): Stage-0 `2×2` controls (`21/24`), `v1`/`v2`/`v3` post-mortem, `preflight_gate.py`, `$3.60` single-H100 PLE training, and verifiable-RL next directions.
- [Parallel throughput, ELO complexity & swarm routing](./parallel-swarms.md): `16k`-context parallel batching, `Before → After` capability lift across benchmark ELO bands, and 3-tier swarm routing rules.

The working design doc, with the full detail, is
`design_docs/planned/v1_1_0/m-eval-finetuning-data-pipeline.md` in the repository. The tooling is
in `tools/finetune/`.
