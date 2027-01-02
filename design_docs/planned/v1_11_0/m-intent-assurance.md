# M-INTENT-ASSURANCE: show what a proof leaves open, and who decided it

**Status**: Planned. Queued for the core mission loop (Mark, attended 2027-01-01). Design freeze ruled 2027-01-02 (`D-71`).
See [Mission slices](#mission-slices) for what may be built now
**Target**: v1.11.0 for M0–M2. M3 onwards only if the M3 study passes
**Priority**: P1
**Estimated**: about 1,050 lines including tests, in six milestones. A guess, not a measurement
**Dependencies**: Z3, as for `ailang verify`. M4 needs the hosted executor service
**Planner-Lane**: opus-required. It changes what a VERIFIED result is allowed to claim
**Lane** (PROGRAM.md): AILANG fix (verifier) plus connector tools. No motoko core change
**Quorum**: triggers #1 (freeze items) and #4 (claims about external clients and papers) fire

## The strategy in one screen

Many tools now prove that AI-written code meets its contract. None of that helps if the contract is not
what the person needed. Proof moves the question; it does not answer it.

No tool can guarantee that a contract matches what is in someone's head. We can do three smaller things
that are checkable:

1. **Find what the contract leaves open**, with a solver, not an opinion.
2. **Ask a person about it as a concrete case**, through the assistant they already use.
3. **Record who answered**, and hold every later version of the code and contract to that answer.

> **Positioning:** everyone can prove code. AILANG shows what the proof leaves open, and who decided.

The compiler finds the question. The agent words it. The person answers it. No AI model sits in the
part that decides whether something is proved.

## Problem Statement

```ailang
export pure func maxFloat(a: float, b: float) -> float
  ensures { result >= a && result >= b }
```

This is real code from the public `optimize` package. The code is right and the contract verifies. But the
contract also accepts an answer bigger than both inputs. An agent could change the body to
`if a >= b then a + 1.0 else b + 1.0`, which is always wrong, and the contract would still verify.

### Measured on our own code (1 January 2027)

For every function that `ailang verify` reported VERIFIED, we dropped the body and asked Z3 one question:
*can the same input have two different answers that both satisfy the contract?*

| | AILANG repo (all files with an `ensures`) | Packages (random 110 of 401 files) |
|---|---:|---:|
| Verified functions measured | 132 | 234 |
| **Contract allows two answers** | **87 (66%)** | **175 (75%)** |
| …and a fixed value such as 0, 1, `""` or `false` also satisfies it | 52 (39%) | 62 (26%) |
| Undecided in 2 seconds | 0 | 6 |

**Two answers is not the same as a mistake.** We read 30 of the 172 distinct ambiguous contracts from the
package sample, chosen at random. One reader judged them from the contract text only:

| Judgement | Count | Example |
|---|---:|---|
| The contract misses the point of the function | 10 | `maxFloat` above; a clamp that may always return 0 |
| A formula pinned only by its sign | 5 | `result > 0.0` |
| Loose on purpose, or a data table | 9 | "the palette has 9 colours" |
| Can't be stated exactly in the solver | 1 | `cosh` |
| Unclear without reading the body | 5 | |

So a tool that asks about every gap would waste a large share of its questions. **Choosing which questions
to ask is the hard part of this design**, not finding them.

### Two gaps found on the way

- **A proof that covers no inputs is reported VERIFIED.** With `requires { amount > 100, amount < 50 }`
  and `ensures { result == 7 }`, a body returning 0 verifies, and `verify --strict` exits 0. `--exercise`
  already detects it ("requires is unsatisfiable") but leaves the status alone.
- **Sometimes real inputs do exist, and the proof is wrong for them.** With `requires { x + 1.0 == x }` the solver sees
  no possible input, because its numbers are exact. At run time `x = 1e16` satisfies it, the function returns 0,
  and `run --verify-contracts` reports `ensures failed`. Integers do the same: `requires { x + 1 < x }` holds for the
  largest 64-bit integer, where adding 1 wraps round, and it is VERIFIED even with `--strict --int-model=int64`. The
  printed scope says the numbers are modelled as exact, but nothing marks these functions as affected.
- **The local connector never runs the verifier.** `ailang_check` in the `ailang_bootstrap` MCP server runs
  `ailang check`. The hosted `ailang_check` runs the verifier when it has a solver. So an agent using the
  local plugin gets no contract result at all from that tool.

## Axiom Compliance

**Canonical reference:** [Design Axioms](/docs/references/axioms)

| Axiom | Score | Justification |
|-------|-------|---------------|
| A1: Determinism | +1 | Same source, same Z3 version and same limits give the same questions in the same order |
| A2: Replayability | +1 | Every question is a concrete input that can be run again |
| A3: Effect Legibility | 0 | No effect changes |
| A4: Explicit Authority | +1 | Records who decided, and never counts an agent's answer as a person's |
| A5: Bounded Verification | +1 | A fixed cap of 12 extra queries per function, each with a fixed solver work limit (see Limits) |
| A6: Safe Concurrency | 0 | No change |
| A7: Machines First | +1 | Questions, answers and states are typed JSON; the person sees a rendering of them |
| A8: Minimal Syntax | +1 | No new syntax. Answers use the existing `tests [...]` |
| A9: Cost Visibility | 0 | Adds solver time, reported separately. No model calls |
| A10: Composability | 0 | No change |
| A11: Structured Failure | +1 | "Undecided" and "not checked" are their own states, never shown as "no gap" |
| A12: System Boundary | +1 | Makes the line between proved and assumed explicit |

**Net Score: +8** → **Decision: move forward**

**Hard violation check:** A1, A3, A4 and A7 are clean.

## Goals

**Primary goal:** an agent using AILANG cannot present a proof without also being told what it leaves open.

**Success metrics:**
- M3 study: agents that use the questions meet hidden requirements more often than agents told only to
  review their own contract (threshold in Freeze item 6).
- At least half of the questions shown are judged worth asking by someone who did not write the tool.
- Zero cases where an undecided or unsupported check is reported as "no gap found".
- The ambiguity rate on our own packages is published with each release.

## What we may claim

This table is the core of the strategy. Marketing, docs and tool output all use the same words.

| State | What it means | What it does not mean |
|---|---|---|
| **Proved** | The code meets its contract, within the solver's model | The contract is right |
| **No gap found** | No allowed input has two different answers under the contract | The one answer is the one you want |
| **Confirmed** | A person agreed with these N concrete cases | They would agree with every other case |
| **Loose on purpose** | A person said several answers are fine here | Nobody needs to look again after a change |
| **Undecided / not checked** | The solver ran out of time, or cannot express this | Anything about the contract |

**Never say** "guaranteed to be what you need", or plain "verified" for a whole program.

### The three ways a contract can be wrong

| Failure | Can the solver find it? | What we do |
|---|---|---|
| **Gap:** it allows wrong answers | Yes | Ask which of two answers is right |
| **Wrong but exact:** it allows one answer, the wrong one | No | Read back boundary cases: "day 0 costs €0. Right?" |
| **Missing:** a rule nobody mentioned, such as a fee cap | No | The agent asks about it. This is labelled as the agent's suggestion, never as a check |

The third row is the honest limit of the approach, and the docs must say so.

## How it works with AI connectors

```mermaid
sequenceDiagram
  participant P as Person
  participant A as Agent (Claude, ChatGPT, Codex…)
  participant C as AILANG tools (MCP)
  P->>A: "Charge a late fee per day"
  A->>C: ailang_check (code + draft contract)
  C-->>A: proved, 2 open questions
  A->>C: ailang_questions
  C-->>A: days=10, rate=5: code gives 50, contract also allows 0
  A->>P: "10 days late at €5: €50, €0, or something else?"
  P-->>A: €50
  A->>C: ailang_check (tighter contract + the answer)
  C-->>A: proved, no gap found, 1 case confirmed
```

**Guidance arrives at the moment it is needed.** Agents miss advice buried in a long prompt. So
`ailang_check` itself returns the count of open questions and the next step. An agent that has never heard
of this feature still gets pointed at it.

**Each question carries its own answer options:** the code's answer, the other allowed answer, *something
else*, *either is fine*, and *don't know*. Without "either is fine", every deliberately loose contract would
turn into a false alarm.

**How the answer gets back**, in order of trust:

| Channel | How | Recorded as |
|---|---|---|
| Direct | MCP elicitation: the client shows a form and returns the choice | `direct` |
| Relayed | The agent asks in chat and passes on the reply | `relayed` |
| Agent | The agent answered its own question | `agent`, never counted as confirmed |

Relayed answers depend on the agent being honest. We record that instead of hiding it. Client support for
elicitation is uneven, so the relayed path has to work well by itself.

**No server-side model is needed.** The user's assistant already writes good sentences. AILANG supplies the
facts and a plain template. This adds no model cost and keeps AI out of the trusted part. A program that
wants to run its own interview can do so with `std/ai`, using the same JSON.

## High-Impact Decisions

| Decision | Why High Impact | Chosen By | Deadline | Change Cost |
|----------|-----------------|-----------|----------|-------------|
| The claim wording above | Overclaiming is the failure this design exists to fix | human | design | high |
| Where answers are stored | Becomes a format people commit to their repos | human | design | high |
| Whether a proof that covers nothing stays VERIFIED | Changes a published status and its exit code | human | design | med |
| Report only, or block | Blocking teaches agents to answer their own questions | human | design | med |
| Question ranking rules | Decides whether people keep using it | agent, then measured in M3 | M3 | low |

### Design Freeze

**All six ruled as recommended** (Mark, attended 2027-01-02: "yes to all recommendations"; ledger `D-71`).

- [x] **1. Wording.** Adopt the claims table as the only allowed wording. *Recommended: yes.*
- [x] **2. Answers.** Store each confirmed case as an ordinary `tests [...]` row, and who answered in
      `<module>.intent.json` beside the source. *Recommended: yes. No new syntax, and the row still works if the
      side file is lost.*
- [x] **3. Proofs that cover nothing.** Report a `vacuous` caveat by default, and fail under `--strict`, whose help
      already says "only a full proof passes". This holds whether or not a real input exists, because either way
      nothing was proved. *Recommended: yes. Changing the default status is a later decision,
      because other tools count VERIFIED.*
- [x] **4. Report only.** Open questions never change an exit code in v1.11. *Recommended: yes.*
- [x] **5. New hosted tool.** Add `ailang_questions`, plus extra fields on `ailang_check`. The hosted tool set is
      covered by the 1.x promise, so the name is hard to change later. *Recommended: ship locally first, hosted
      after M3.*
- [x] **6. Go or stop rule for M3.** *Recommended: continue only if the questions arm beats the self-review arm by
      at least 10 points, with a paired test that supports it.*

## Solution Design

### Finding the gap

`ailang verify` already builds the parts we need. For a function with precondition `R` and postcondition `E`:

| Check | Query | Result |
|---|---|---|
| Covers nothing | `R` alone | unsatisfiable → `vacuous`: the proof covers no inputs |
| Gap | `R ∧ E(r1) ∧ E(r2) ∧ r1 ≠ r2`, with no body | satisfiable → gap; unsatisfiable → no gap found |
| Question | the same, with `r1` fixed to what the code returns | gives an input, the code's answer and another allowed answer |
| Outside the rules | `¬R` | gives an input the contract says nothing about |

The definition of a gap is the one used by DafnyCert (see Prior Art). The third query is what makes the result
useful to a person: they see what the code really does.

### Built on `--exercise`, not beside it

`smt.SatisfyingInputs` (`internal/smt/exercise_inputs.go`), written for `verify --exercise`, already does most of the
plumbing: it encodes a function's `requires`, limits integers to the 64-bit range the runtime has, asks Z3 for inputs,
turns them into values the runtime accepts, and excludes ones already seen. It also already answers "requires is
unsatisfiable", but only as a text reason.

So the work is to open that function up, not to write a second one:

1. Split its search loop into a shared helper that accepts extra conditions. `SatisfyingInputs` becomes the case with none.
2. Return "covers nothing" as a typed result. `--exercise` and the new caveat both read it, so there is **one
   definition**: *the solver's model has no input that satisfies `requires`, so this proof covers nothing.* It does
   **not** say that no such input exists at run time. Floats round, integers wrap, and the solver's numbers do neither,
   so one may.
3. The gap, question and outside-the-rules checks are the same helper with different extra conditions.
4. Fill in `code_returns` by running the input with the runner `--exercise` uses, not from the solver's model. If the
   runtime and the solver disagree, that is a verifier bug and is reported as `contradicted`, as it is today.

What is new is the two-answer condition, the preference order, the ranking and the answers file.

### Limits

Every step has a fixed cap, so a slow function can't hang the tool and a busy machine can't change the answer.

| Step | Most queries per function |
|---|---:|
| Covers nothing | 1 |
| Gap | 1 |
| Fixed values that satisfy the contract | 3 |
| Better examples, in preference order | 4 |
| Input outside the rules | 1 |
| Read-back cases | 2 |
| **Total** | **12** |

- Recorded answers add two queries each, reported separately.
- Each query is limited by solver work (`rlimit`), not by time, so the same source and Z3 version stop at the same point.
- A wall-clock limit stays as a backstop. If it is hit, the state is `undecided` with the reason `wall_clock`, and the
  output says the result may differ on another run.
- Running the function to get `code_returns` needs a per-call time limit. The `--exercise` runner stores one but
  doesn't apply it (V19), so M1 adds it. If it is hit, no question is shown for that
  input and the state is `undecided`.

**Which example to show.** The raw solver picks poor ones: for a fee contract it chose 0 days at rate 0. We ask
again with preferences, in a fixed order: inputs that differ from each other, are not zero, and are small. On an
integer version of `maxFloat` this gave `a=2, b=1`: the code returns 2, and the contract also allows 3.

**Which questions to show**, most important first:
1. A fixed value satisfies the whole contract.
2. The contract leaves a gap, and the result is a number, a yes/no or a simple variant.
3. An input outside the rules that a caller could plausibly send.
4. Read-back of a boundary case, when there is no gap.

Not asked by default: gaps in text layout, data tables, and decimals that differ by less than 1%. Limits: three
questions per function and seven per check. The output always says how many were held back.

### Holding later versions to the answers

An answer is a fact: for input `x`, the result is `y`. It is checked twice.

1. **Against the code:** the `tests [...]` row runs under `ailang test`.
2. **Against the contract:** the solver checks that the contract accepts `y` and rejects the refused answer.

The second check matters most. It stops an agent from writing a tighter contract that quietly disagrees with the
person. If the contract later changes, "either is fine" answers expire. Concrete answers do not.

[M-CONTRACT-WEAKENING-GUARD](../v1_1_0/m-contract-weakening-guard.md) covers the neighbouring problem, an agent
loosening a contract to get a pass. It compares two versions. This design looks at one version on its own. The
guard can use recorded answers as extra evidence.

### Output

`verify --questions --json` adds to each function result (illustrative, not final):

```json
{
  "function": "maxFloat",
  "status": "verified",
  "intent": {
    "gap": "open",
    "vacuous": false,
    "questions": [{
      "id": "q_7c1e",
      "kind": "two_answers",
      "inputs": {"a": "2.0", "b": "1.0"},
      "code_returns": "2.0",
      "also_allowed": "3.0"
    }],
    "held_back": 0,
    "answers": {"direct": 0, "relayed": 0, "agent": 0}
  }
}
```

`gap` is one of `open`, `none_found`, `undecided`, `not_checked`.

### Milestones

Each one can ship alone. **M3 is a real stop point.**

- **M0: proofs that cover nothing.** Add the `vacuous` caveat. Run it over `std/`, `examples/` and the packages first and
  list what it flags.
- **M1: `verify --questions`.** The four queries, ranking, JSON and plain text. Publish the rate for our own packages.
- **M2: local connector.** `ailang_check` in `ailang_bootstrap` also runs the verifier and returns the open-question
  count. Add `ailang_questions`. Store and check answers. Teach the loop in the AILANG skill.
- **M3: does it work?** The study below. Stop here if it does not.
- **M4: hosted connector.** The same tools on the hosted executor, plus the additive fields on the Stable response.
- **M5: direct answers.** Start with a spike that records which clients really show an elicitation form. Build only for
  those that do. The published local server speaks MCP `2025-03-26`, which has no elicitation, so it also needs a newer
  protocol version.

### Mission slices

For the unattended loop: one slice per episode, in this order. Each fits the limits of 25 files and 2,000 lines.

| Slice | What to build | Done when |
|---|---|---|
| **S1** | Make `verify --exercise` stop at its time limit (V19). The exerciser stores `timeout` and never reads it | `hang.ail.txt`, copied to a temporary `hang.ail`, with `--timeout 2s` ends within a few seconds, its row says it was not exercised because the limit was hit, and the evaluation really stops instead of running on in the background (TST-INTENT-17) |
| **S2** | M0 without the exit-code change: the typed "covers nothing" result and the `vacuous` caveat in text and JSON | TST-INTENT-12, 13 and 14 pass, every exit code is unchanged, and the PR lists what the caveat flags in `std/` and `examples/` |
| **S3** | M1: `verify --questions`, marked Experimental. It may take two episodes: `internal/smt` first, then the command | The M1 tests pass, including 15 and 16. Output uses only the wording in the claims table |

**Never commit `hang.ail.txt` as a `.ail` file.** CI runs every tracked `.ail` file (`make vm-parity-tests`), and this one
never ends. Tests must write it to a temporary folder.

**Ruled on 2027-01-02, so these may now be built:**

| Slice | What to build | Done when |
|---|---|---|
| **S4**, after S2 | `verify --strict` fails on a `vacuous` proof | TST-INTENT-01 and 02 pass, the changelog says that CI jobs using `--strict` may newly fail, and nothing in `std/` or `examples/` that CI runs with `--strict` turns red |
| **S5**, after S3 | The claims table in `docs/docs/guides/contracts.mdx`, as the only wording about proofs there | `make check-doc-samples` passes, and no page under `docs/docs/` says more than the table allows |
| **S6**, after S3 | **Design only:** the command that records an answer, the `<module>.intent.json` format, and the two checks on later versions | The design is added to this doc and Mark has approved it. Build nothing yet |

**Still not for the loop:** the connector work (M2) is in another repo, the M3 study needs a budget from Mark, and M4 and
M5 come after M3.

**The verify result cache** (`internal/smt/verify_cache.go`, #3280) landed after this design was reviewed. It also stores
`unknown` results. Put `rlimit` in the SMT script, so it is part of the cache key, and never store a result that hit the
wall-clock limit. Otherwise one busy moment would be replayed as the answer.

### The study (M3)

The feature is only worth having if people end up with code closer to what they wanted.

- **Tasks:** at least 30 short requests, each with a hidden requirement that the request leaves unclear, and hidden
  tests for it. Someone other than the tool's author writes them.
- **Arms, same model and task:** (A) contracts only; (B) contracts plus "review your contract for gaps and ask the
  user"; (C) contracts plus `ailang_questions`. Every arm gets the same number of questions to a scripted user who
  answers from the hidden requirement.
- **Measure:** share passing the hidden tests, with `ailang eval-paired`. Also questions asked and questions wasted.
- **B is the control that matters.** If C does not beat B, a good prompt is enough and the tool is not needed.
- **Then people:** show 50 real questions from our packages to someone who did not build this, and count how many were
  worth asking.
- Uses subscription and local models only. No metered API runs.

### Files to Modify/Create

**New files:**
- `internal/smt/intent.go` (~200 LOC) - the two-answer condition, example preferences, ranking
- `internal/smt/intent_test.go` (~300 LOC) - unit tests
- `cmd/ailang/verify_questions.go` (~200 LOC) - flag, JSON, text output, answers file
- `cmd/ailang/verify_questions_test.go` (~200 LOC) - end-to-end tests

**Modified files:**
- `internal/smt/exercise_inputs.go` (+70/-30 LOC) - shared search helper and a typed "covers nothing" result
- `internal/smt/verify.go` (+40 LOC) - `vacuous` caveat and the optional `intent` block
- `cmd/ailang/verify.go` (+20 LOC) - register the flag
- `executor_tools/executor.ail` (+60 LOC) - M4 only
- `docs/docs/guides/contracts.mdx` (+80 LOC) - the claims table and the loop

The local connector lives in the `ailang_bootstrap` repo (`mcp-server/server.js`, about 80 lines).

## Conflict Surface

No parser, type checker or runtime change. What else reads the things this touches:

| Surface | Who depends on it | Decision |
|---|---|---|
| `status: "verified"` | `isVerifiedSuccess` in the ops observatory counts it for the cost-per-verified-success figure | Reuse. Status unchanged; `vacuous` is a caveat, so past and future figures stay comparable |
| `verify` exit codes | CI jobs, repair loops | Unchanged by default. `--strict` newly fails on a proof that covers nothing (Freeze 3) |
| `check --verify` exit codes | Stable in 1.x | Unchanged |
| Hosted `ailang_check` response | Stable envelope | Add fields only |
| `tests [...]` rows | `ailang test`, registry quality checks | Reuse as they are |

**Machinery that already overlaps:**

| Existing | Overlap | Decision |
|---|---|---|
| `verify --exercise` / `SatisfyingInputs` | Proofs that cover nothing, solver inputs, running them | **Reuse and extend** (see "Built on `--exercise`"). Its output stays the same |
| `verify --mutants` | Also measures contract strength | Keep both. It needs a person to write the bug and checks that bug. This needs no list, but can't say which gaps matter. An answered question can later become a mutant |
| [M-CONTRACT-VERIFICATION-COVERAGE](../v1_1_0/m-contract-verification-coverage.md) | Counts functions the verifier skipped | Reuse its reason codes. `not_checked` carries the existing code and adds no new count |
| `mcp_tools/` (docs server) | Another MCP server in this repo | Leave alone. It serves documentation and can't run code, so a check tool doesn't belong there |
| `executor_tools/` and `ailang_bootstrap` | Both have an `ailang_check` | Same tool name, same fields. The CLI's JSON is the one source; both pass it through |

**Must still work**, with the same results as at `11f39dd49`. All are in `examples/runnable/contracts/`:
`basic.ail` (4 verified, exit 0), `cross_function.ail` (4, exit 0), `empty_list_sort_verify.ail` (7, exit 0) and
`inbox_injection_v2.ail` (3, exit 1).

## Examples

The loop on an integer version of `maxFloat`. Each step was run on v1.10.0; the gap check used Z3 directly because
the flag does not exist yet.

**Before:** verifies, and Z3 finds `a=2, b=1` → code 2, also allowed 3.

```ailang
export pure func maxOf(a: int, b: int) -> int ! {}
  ensures { result >= a && result >= b }
{
  if a > b then a else b
}
```

**After the answer "2, the larger one":** verifies, two cases pass, and Z3 finds no second answer.

```ailang
export pure func maxOf(a: int, b: int) -> int ! {}
  ensures { result >= a && result >= b && (result == a || result == b) }
  tests [((3, 7), 7), ((7, 3), 7)]
{
  if a > b then a else b
}
```

## Success Criteria

- [ ] A proof that covers no inputs is named as such, and fails `--strict` (TST-INTENT-01, TST-INTENT-02, TST-INTENT-12, TST-INTENT-14)
- [ ] Gaps are found and shown with the code's own answer (TST-INTENT-03, TST-INTENT-04)
- [ ] Undecided is never shown as "no gap found" (TST-INTENT-05)
- [ ] The same input gives the same questions, within the caps (TST-INTENT-06, TST-INTENT-15, TST-INTENT-16)
- [ ] A contract that contradicts an answer is reported (TST-INTENT-07)
- [ ] Agent answers never count as confirmed (TST-INTENT-08)
- [ ] The local connector reports open questions (TST-INTENT-09)
- [ ] Existing programs and exit codes are unchanged (TST-INTENT-10, TST-INTENT-11, TST-INTENT-13)
- [ ] The M3 result is published, whichever way it goes
- [ ] All tests pass; the contracts guide and changelog fragment are updated

## Testing Strategy

| ID | Level | Given / When / Then |
|----|-------|---------------------|
| TST-INTENT-01 | unit | Given `requires { x > 100, x < 50 }`, when verified, then the result carries `vacuous` and its status is unchanged |
| TST-INTENT-02 | e2e | Given the same file, when `verify --strict` runs, then it exits 1 |
| TST-INTENT-03 | unit | Given `ensures { result >= a && result >= b }`, when questions are asked for, then the input shown has two different non-zero values |
| TST-INTENT-04 | unit | Given any `two_answers` question, when its input is run, then the program returns exactly `code_returns` |
| TST-INTENT-05 | unit | Given a solver timeout, when questions are asked for, then `gap` is `undecided` |
| TST-INTENT-06 | integration | Given one file, when `verify --questions --json` runs 20 times, then the `intent` blocks are identical |
| TST-INTENT-07 | integration | Given a recorded answer 7 and a contract that rejects 7, when verified, then the contradiction names the recorded answer |
| TST-INTENT-08 | unit | Given only `agent` answers, when the summary is built, then the confirmed count is 0 |
| TST-INTENT-09 | integration | Given the local MCP server and a loose contract, when `ailang_check` is called, then the response includes an open-question count above 0 |
| TST-INTENT-10 | e2e | *(regression)* Given the three "must still work" files, when `verify` and `test` run without the new flag, then output is unchanged |
| TST-INTENT-12 | integration | Given `requires { x > 100, x < 50 }`, when `verify` runs with and without `--exercise`, then both give the same `vacuous` result |
| TST-INTENT-13 | integration | *(regression)* Given the existing `--exercise` tests, when run after the helper is split out, then their output is unchanged |
| TST-INTENT-14 | unit | Given `requires { x + 1.0 == x }`, when verified, then the caveat says the proof covers no inputs and does not say that none exist |
| TST-INTENT-15 | unit | Given a function that triggers every step, when questions are asked for, then at most 12 queries are sent |
| TST-INTENT-16 | integration | Given a pure function that never returns, when questions are asked for, then the command ends with `undecided` |
| TST-INTENT-17 | integration | Given `hang.ail`, when `verify --exercise --timeout 2s` runs, then it ends soon after the limit, says the function was not exercised, and leaves no evaluation running |
| TST-INTENT-11 | integration | *(regression)* Given the verifier test suite, when run without the new flag, then every exit code is unchanged |

## Strategy beyond the feature

**Go first with our own numbers.** The launch piece is: *"We proved our own packages. Three in four of the contracts we
sampled still allowed more than one answer. Here is how we found out."* Publishing our own weak spot is more credible
than another claim about proofs.

**Who it is for first:** people who already ask an AI agent for code with rules in it, such as fees, quotas, eligibility
and scheduling. Those rules are numbers and cases, which the solver handles well.

**Why it spreads through connectors:** the person never installs or learns AILANG. They see their own assistant ask one
good question.

**What we will not chase:** harder proofs than other tools, or general-purpose proof search.

### Prior art, and what is different here

We are not first to the pieces. The claim must be narrow.

| Work | What it does | What it leaves |
|---|---|---|
| [DafnyCert](https://arxiv.org/abs/2611.15548) (Nov 2026) | Same definition of a weak contract, with a certificate. 3,323 of 3,910 benchmark methods were weak | We found no step that asks a person (read in part, see V12) |
| [TiCoder, in Lahiri's post](https://risemsr.github.io/blog/2026-03-05-shuvendu-intent-formalization/) (Mar 2026) | Asks the user about inputs where candidate programs disagree. In a study of 15 developers, they judged AI code correctly about twice as often | Works by sampling programs, not from the contract itself |
| [Spec-Harness](https://arxiv.org/abs/2604.00280) (2026) | Scores Java contracts. Only 35.6% of verified ones both held on most valid runs and rejected most wrong outputs | Feedback goes to the agent |
| `ailang verify --mutants` (shipped, v1.1.0) | Checks that a contract catches hand-written bugs | Someone has to think of the bug |

**What we can say is different:** the question comes from the contract, inside the normal compiler, through the assistant
the person already uses, and the answer stays attached to the code. We have not found a product that does all of this. We
ran only a few searches, so this is not a claim to be first.

## Deferred Decisions

- Exact ranking weights and limits — agent, tuned on M3 data
- Question wording templates — agent
- JSON field names — agent, settled before M4 makes them Stable
- Whether the registry shows a "gaps" badge per package — human, after M3

## Non-Goals

- Proving that a contract matches a person's intent. Not possible.
- Replacing review by a domain expert, or giving legal or compliance sign-off.
- Blocking publishing or builds on open questions.
- New contract syntax.
- Checking effectful functions. The gap check covers only what the verifier can already encode.

## Risks & Mitigations

| Risk | Impact | Mitigation |
|------|--------|-----------|
| Too many dull questions, so people ignore them | High | Limits, ranking, "either is fine", and M3's usefulness count |
| Agents answer for the user | High | Separate `agent` state, never counted as confirmed. Report only, so there is no reward for clearing questions |
| "No gap found" gets read as "correct" | High | Claims table, and read-back questions even when there is no gap |
| Limited reach: in a 55-file subset the verifier could not encode 184 of 445 reported functions | High | Say "not checked". Aim first at rule-heavy pure code |
| A prompt alone works as well | Med | Arm B of the study. Stop if so |
| A solver change alters the example shown | Med | Record the Z3 version. Answers store the input, not the question id |
| Decimals: the solver treats floats as exact numbers | Med | Keep the existing caveat, ignore differences under 1%, run the input for real |
| Client form support changes | Med | M5 starts with a spike. The chat path never depends on it |

## Verification Log

Checked on 1 January 2027 with `ailang` v1.10.0-4-gb543a07daf and Z3 4.16.0. Scripts and raw results are in
[evidence/m-intent-assurance](evidence/m-intent-assurance/).

| # | Claim | How checked | Result |
|---|---|---|---|
| V1 | Ambiguity counts in the table | `probe.py` over `git archive` copies: this repo at `b543a07`, packages at `7f5cabd`, seed 20270101 | Confirmed; `tally.py` reprints them |
| V2 | The 10/5/9/1/5 judgement | One reader, contract text only, seeded sample of 30 | **Weak evidence.** M3 repeats it with an independent reader |
| V3 | A proof that covers no inputs is VERIFIED and passes `--strict` | `vac.ail` | Confirmed, exit 0. `--exercise` prints "requires is unsatisfiable" |
| V4 | `maxFloat` contract as quoted | `packages/optimize/config.ail:71` at `7f5cabd` | Confirmed |
| V5 | The before and after examples behave as described | `ailang check`, `verify`, `test`; gap query in Z3 | Confirmed. A wrong expected value fails `ailang test` |
| V6 | `tests [...]` is accepted after `ensures`, not before it | `ailang check`, both orders | Confirmed: `tests` first is a parse error |
| V7 | The local connector does not run the verifier | Read `ailang_bootstrap/mcp-server/server.js`, first in an old checkout, then again in the published version (`f794693`, 2027-01-02) | Confirmed in both: `ailang_check` runs `check`; none of its five tools runs `verify` |
| V8 | The hosted `ailang_check` verifies when it has a solver, in a Stable response that allows new fields | Read `executor_tools/executor.ail` | Confirmed from source. The live service was not tested |
| V9 | No MCP elicitation support in this repo's server | `grep -rni elicit internal pkg cmd executor_tools mcp_tools` | Confirmed: only an unrelated Codex client file and a test match |
| V10 | `ailang verify` has no existing gap check | `verify --help`; grep for "ambiguity", "underspecif" in `internal/smt` and `cmd/ailang` | Confirmed |
| V11 | 184 of 445 reported functions could not be encoded | `skip_reasons.py`, 55 files drawn from the package sample | Confirmed |
| V12 | Prior-art statements | Pages read on 1 January 2027. The two papers were only partly read word for word | **Partial.** Re-read before quoting publicly |
| V13 | Which clients support elicitation forms | Web search only; sources disagree | **Pending.** M5 starts here |
| V15 | `--exercise` already detects an unsatisfiable `requires` and builds runnable inputs | Read `internal/smt/exercise_inputs.go:132-307` and `cmd/ailang/verify_exercise.go` | Confirmed. The reason is a plain string, and the row keeps status `verified` |
| V16 | `--exercise` asks Z3 only when random inputs mostly fail `requires` | Read `exerciseOneVerified` | Confirmed. An unsatisfiable `requires` always reaches that path |
| V17 | A `requires` the solver calls unsatisfiable can hold at run time | `fl.ail`: `verify`, `verify --strict --int-model=int64`, then each function with `run --verify-contracts` | Confirmed for a float (`big`) and an int (`wrap`): VERIFIED, then `ensures failed` at run time. `--exercise` does not catch either |
| V18 | Z3 can stop on work done instead of time | `(set-option :rlimit 1)` in Z3 4.16.0 | Confirmed: `unknown`, "max. resource limit exceeded". `internal/smt` does not use it today |
| V19 | The `--exercise` runner has no working time limit | `verify --timeout 2s --exercise hang.ail`; grep for uses of the stored `timeout` | Confirmed: still running after two minutes, stopped by hand. The field is set and never read |
| V14 | TST-INTENT ids are unused | `grep -rn TST-INTENT-` | Confirmed |

### Review record

Independent review, round 1 (1 January 2027): **blocked**. Both reviewers that answered (`gpt-6.3-astra`, `gemini-4-neon`)
said the draft ignored the overlap with `--exercise`. They were right. The "Built on `--exercise`" section, the overlap
table, V15, V16 and tests 12–13 are the fix. Two other reviewers could not be reached.

Round 2 (same day): **blocked**, with two new objections, both right. (a) "Impossible for the solver" was treated as
"impossible at run time". Checking it produced V17, a real case where a verified function breaks its contract. The
definition, Freeze item 3 and test 14 are the fix. (b) The number of queries and the time to run user code had no cap.
The Limits section, V18 and tests 15–16 are the fix.

**These last fixes have not been reviewed.** The process allows one re-review, so the decision now goes to Mark. The mission slices were added
after both rounds and have not been reviewed either.

## Related Documents

- [M-CONTRACT-WEAKENING-GUARD](../v1_1_0/m-contract-weakening-guard.md): compares two versions of a contract. Complements this
- [M-ORACLE-ADEQUACY](../v1_1_0/m-oracle-adequacy.md): the same worry for eval tests, not for contracts
- [M-CONTRACT-VERIFICATION-COVERAGE](../v1_1_0/m-contract-verification-coverage.md): counts what the verifier skipped
- [M-VERIFY-MUTATION-GATE](../../implemented/v1_1_0/m-verify-mutation-gate.md): contract strength from hand-written bugs
- [M-VERIFY-RUNTIME-AGREEMENT](../v1_7_0/m-verify-runtime-agreement.md): whether the proof matches the runtime

## Future Work

- **Contracts around other languages:** an AILANG contract over a Python or TypeScript function, checked at run time. The
  questions come from the contract, so they work the same way.
- **Questions about effects:** "this may email up to 50 people. Is that right?"
- **Paying for work by contract:** letting outside agents submit code against a contract. This is unsafe until gaps are
  closed, because `return 0` would pass many of today's contracts.

---

**Document created**: 2027-01-01
**Last updated**: 2027-01-01
