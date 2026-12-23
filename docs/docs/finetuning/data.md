---
sidebar_position: 5
title: Training data
description: Where AILANG fine-tuning data comes from, the rules it must pass, the habits it should teach, and the coverage gaps it exposed.
reviewed: 2026-12-23
reviewBy: 2027-03-23
tier: internal
---

# Training data

The binding constraint is **task diversity, not volume**.

## Sources

| Source | Size (2026-11-05) | Teaches |
|---|---|---|
| AILANG code in our repositories (de-duplicated by content hash) | 80,415 `.ail` files scanned; 3,684 unique; ~843k lines | the language |
| Past eval results | 14,373 distinct passing programs, but only 114 distinct tasks | the language, and error-to-fix repairs |
| Agent trajectories: Claude Code, motoko, opencode and pi sessions | ~7,860 passing episodes; 23,740 per-turn samples; 3,303 of them fix turns | the agent protocol: write, check, read the error, fix |
| `examples/` | 481 files, one feature each | canonical core syntax ([D-FT-5](./decisions.md)) |

## Rules

1. **Hold out first.** 24 benchmarks (12 core, 12 stretch) are frozen before extraction (`tools/finetune/heldout.json`). Under total `show` ([D-FT-17](./decisions.md), 2026-11-11), `run_length_encode` was retired to `retired_excluded` and replaced by `run_length_encode_v2`; `internal/eval_harness/finetune_heldout_test.go` tests every extractor's real entry point against held-out, retired and `_vN` successor leaks, and `tools/finetune/neardup.py` groups the 2,733 repository programs into 2,076 5-gram near-duplicate clusters before splitting. Nothing from a held-out benchmark or held-back repo group enters training.
2. **Re-grade with today's compiler.** Every program is re-checked with the current
   `ailang check`; only what compiles today is kept. This strips stale syntax from older code.
3. **Negatives are never targets.** Failed attempts appear only as context (error-to-fix pairs,
   recovery trajectories). Loss is computed only on the turns that lead to a verified pass.
   Failure clusters every model hits become AILANG fixes, not training data.
4. **One tool schema.** Every trajectory is converted to pi's tools (`bash`, `read`, `write`,
   `edit`), the harness the model runs in.
5. **No teaching prompt in training inputs.** At most a slim prompt in the system turn.

## Habits to instill

Decided 2026-11-06 ([D-FT-4](./decisions.md)). The fine-tune targets agent mode, and the habits
below matter more than memorised stdlib names:

1. **Write through the tool, never answer in chat.** This was base 12B's main failure.
2. **Check every write.** Write → `ailang check` → read the error → apply the fix it names → run
   → compare the output with the spec.
3. **Look up before guessing.** Use `ailang docs std/<module>`, `ailang iface`, `ailang builtins`
   or `ailang examples search <topic>`. Keep lookups targeted: every one grows the context.
4. **Trust the compiler over memory.** When remembered syntax disagrees with an error message,
   follow the message. This is the habit that lets an older fine-tune work on a newer language.
5. **Stop when verified.** Don't re-verify in a loop or keep generating after a pass.

Behaviour to keep out of the data: filesystem search loops, grepping the repository for syntax,
and re-reading the whole teaching prompt every turn.

**How the data teaches them:**
- 2,345 trajectory samples already contain a lookup call; pilot-2 up-weights them.
- **Staleness pairs** (old code + today's error + the fixed version) come almost free. About 1,400
  past programs use `++` on strings, and the current error message names the fix.

## Simulating the habits (pilot-2)

The habits are taught by **simulated agent episodes built from verified programs**. Every tool
result in them is real: the program is run with today's `ailang`, and an episode is kept only if
its output matches the task's expected output.
- **Format:** the task prompt comes from the eval harness itself, and the layout matches pi's
  captured traffic (pi's system prompt, the arm's prompt in the user turn, pi's tool-result
  strings). Each episode gets a fresh workspace path.
- **Solve episodes:** read the template → *sometimes* a targeted signature lookup
  (`ailang docs --all-functions std/string.split`, 1–3 lines) or `ailang examples search` →
  write → `ailang check` → run → stop.
- **Repair episodes:** write the old program → `ailang check` → the real error → edit → … →
  run → stop.
  - Source: staleness pairs, programs that passed when banked but fail today's checker.
  - Fixes come from gemma-4-31b and, for the harder ones, Opus (D-FT-7).
  - A fix is kept only if the program prints exactly what it printed when banked.
- **Thoughts:** every step carries a short thought built from facts in the episode, for example
  "The checker says: `++` is for lists only… So I'll switch the concatenation to `${...}`
  interpolation." That makes them correct by construction ([D-FT-8](./decisions.md)).

## Pilot-1 mix

2,183 training samples, 4.79M tokens (1.62M of them targets):

| Kind | Samples | Tokens |
|---|---|---|
| Agent trajectory turns (first write, fix, final write, verify) | 1,079 | 3.2M |
| Standard Q/A: task → passing program (≤10 per benchmark, 86 benchmarks) | 585 | 0.6M |
| Repo programs, with the header comment as the instruction | 519 | 1.0M |

## Coverage gaps the work exposed

Measured 2026-11-06:

- **Examples barely reached the data.** Of ~397 examples that pass `check`, 25 reached the repo pool
  and 1 reached the pilot-1 mix.
  - Cause: the extractor called `ailang check` with an **absolute path**. `ailang` derives the
    expected module name from the path it is given, so every path-named module
    (`module examples/runnable/x`) failed with MOD010.
  - Fixed 2026-11-06: paths are now relative to the repository root, and duplicate copies are
    tried main-checkout first. On the examples alone, kept files went from 27 to 466.
  - The same bug shrank the rest of the pilot-1 repo corpus, so pilot-2 starts from a re-extraction.
- **Stdlib functions without an example:** 96 of 496 exported functions. The largest gaps were in
  `fs` (11 of the Result-returning variants), `xml` (7), `sem` (6), `datetime` (5),
  `embedding` (5) and `json` (5). `std/iter` and `std/trace` had no example at all.
- **Thin modules:** 23 modules had only one or two examples.

### Examples expansion (D-FT-5, 2026-11-06)

63 new examples in `examples/runnable/stdlib/`. Each one:
- is checked by `ailang check` and pinned to its exact stdout in the manifest;
- is run in CI by `make verify-examples`;
- starts with a `-- Task:` header that doubles as its training instruction.

They split into:
- **49 stdlib examples:** strings, lists, Option/Result, math, I/O, seeded random, JSON, YAML,
  XML, HTML, map, set, regex, datetime, fs, arrays, bytes, iter, trace, crypto, JWT, compression,
  archives, audio, embeddings, simhash.
- **14 core-language examples (`lang_*`):** these target the syntax pilot-1 got wrong. They cover
  `let` bindings (there is no `x = …`), interpolation, records, ADTs with guards, tree folds,
  Option/Result, lambdas, tuples, effects, import aliases, numbers, tail recursion, polymorphism,
  and a parse-transform-print program.

**Coverage: 469 of 496 exported stdlib functions (95%), up from 400 (81%).** The remaining 27 are
mostly network, AI and DOM calls that cannot run deterministically in CI. The exceptions are
`sem`, `sharedmem`, `sharedindex` and `cognition`, which are still open.

**Writing the examples surfaced language and doc issues:**
- The teaching prompt teaches semicolons in blocks; `ailang fmt` strips them.
- The prompt lists `**` as an operator, but it does not parse.
- The prompt's `mapSlicesJoin` and JWT `verifyWithKid` examples are wrong.
- `ailang check` accepts non-exhaustive matches.
- There is no integer `max`/`min`, which models invent.
- `ailang fmt` fails its round-trip check on nested interpolation and on a `match` inside `${...}`.

Each of these teaches models a mistake, so they are routed as AILANG fixes, not training data.
The prompt mistakes were fixed the same day in teaching prompt v0.16.12 and agent prompt v0.9.1.
That pass also found the prompts claiming `print`, `readLine`, `getArgs`, `int_to_float` and
`float_to_int` work without imports. None does: the first three need an import, and the last two
do not exist at all (`intToFloat`/`floatToInt` live in `std/math`). That class of error is what
pilot-1's invented-function failures looked like. The tooling bugs are filed as issues #2144–#2146.

Filling coverage gaps is a docs improvement in its own right. The fine-tune can only learn what
`examples/` shows, so the training set doubles as a check on how well the examples cover the
language.

## Later mixes: on-policy repairs (pilots 3–4) and language-first SFT (pilot-5)

- **Pilots 3 and 4 ([pilot-3](./pilot-3.md), [pilot-4](./pilot-4.md)):** ran the previous adapter on
  the 57 training benchmarks behind a trace proxy, reconstructed every intermediate broken file,
  verified Opus repairs against expected stdout (348/349 in round 1; 372/374 in round 2), kept the
  model's own broken turns as `weight: 0` (no-loss) context, and added Habit 5 (`ailang prompt`
  section lookups after a failed fix), `<6,000`-char two-step **build-up** writes, and **loop-break**
  episodes. Token-length filtering uses the real `train2.py` chat-template render so end-truncation
  never clips the verified final fix. Stopped after Pilot-4 ([D-FT-18](./decisions.md)) when the
  untrained model + slim prompt control matched `10/23`.
- **Pilot-5 ([pilot-5](./pilot-5.md), [D-FT-19](./decisions.md)):** pivots to single-turn language
  examples (`user`: `none` or `slim` prompt + task; `assistant`: verified `.ail` module):
  - **Repository descriptions (`describe.py`):** Opus wrote leakage-checked specifications for 1,753
    short (`≤150`-line) verified repository modules across 2,076 near-duplicate groups (1,589 train,
    164 held back in 150 test groups; 42 rejected for quoting code).
  - **Mix a:** 1,504 repo training / 80 validation examples. Taught repo-module compilation (34%/39%
    on held-back repo tasks vs 0%/12.5% untrained) without transferring to stdin/stdout benchmarks.
  - **Mix c (`build_mix5.py --eval`):** added 491 multi-model passing solutions across the 75
    training benchmarks (`≤8` per task, re-checked with the pinned compiler) for **2,004** training
    examples total — lifting slim-prompt held-out benchmark compilation to **44%**, while exposing
    the need for `reasoning` traces and the remaining Stage 1 slices (function-split long modules,
    `examples/`, single-turn compiler error→fix pairs, and stdlib signature cards).

## Production & Tier-2 mixes (`Rounds 7–9` & `Corpus v3`) and preserved artifact hygiene (`2026-12-23`)

- **Rounds 7–9 (`AILANG 12B v1.0.0` `g2c`, `v1.1.0` `g2d`, and multi-package `g2e`):**
  - `mix-pilot7-g2c` (`15 MiB`, [Round 7](./round-7.md)): unified `<|channel>thought` SFT + same-family Gemma 4 context distillation + Z3 `ailang ai-check` & `ailang test` self-verification (`62.5%` Held-Out Core on `pi` lean).
  - `mix-pilot7-g2d` (`14 MiB`, [Field note 36](./field-notes.md#36-co-training-weights--motoko-ollama_12b-v110-g2d-reaches-750-held-out-core-000-dropped-calls--and-ollama-fp4-nvfp4-489-toks-beats-mlx-affine-dwq-4-bit-on-loop-safety)): dual-harness Motoko `ollama_12b` + `pi` + Z3 replay (`75.0%` Held-Out Core in Motoko, `0.00%` dropped tool calls — frozen `v1.1.0` release).
  - `mix-pilot9-g2e` (`18 MiB`, [Field note 37](./field-notes.md#37-round-9-g2e-multi-package-swarm-study--harness--sft-fix-readfile-compliance-43--100-while-cross-package-api-reasoning-marks-the-12b--27b-boundary)): `450` zero-leak multi-package `ReadFile → EditFile → ailang pkg checkpoint` episodes across `46` Studio packages (`100%` Step-0 `ReadFile` compliance).
- **Tier-2 `Corpus v3` (`corpus-v3-qwen4-32k`, `22 MiB`, [Tier-2 Qwen4 study](./qwen4-35b-a3b.md)):**
  - `586` train / `42` valid compiler- and runtime-verified 100%-Qwen4 episodes (`$1.03` via OpenRouter `qwen/qwen4-35b-a3b`) preserving Qwen4's native adaptive `<think></think>` distribution (`encoding_qwen4.py`) and clearing all 7 mechanical checks in [`tools/finetune/preflight_gate.py`](https://github.com/sunholo-data/ailang/blob/dev/tools/finetune/preflight_gate.py) (`preflight_receipt.json`).
- **Disk hygiene rule (`2026-12-23`):** Never keep multi-십-GiB derived `merged_bf16/` (`104 GiB`) or parked `Q4_K_M` GGUF exports (`33 GiB` each) on local NVMe or GCS once an iteration concludes — keep the verified JSONL datasets (`22–47 MiB`), banked Stage-0 `2×2` evaluation JSONs (`~/models/finetune/eval_qwen4_35b_banked`, `2.5 MiB`), and BF16 LoRA `adapter/` checkpoints (`166–500 MiB`, mirrored in `gs://ailang-multivac-dev-finetune-seoul/` at `1.46 GiB` total = `~$0.03/mo`), from which any GGUF can be re-exported in `~20 min` on a `$0.12` CPU Spot VM.
