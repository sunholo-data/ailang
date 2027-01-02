# M-BLOOD-HILL-CLIMB: close the gaps that matter between AILANG and Blood, one measured step at a time

**Status**: Planned. Direction and priority approved (Mark, attended 2027-01-02). Queued in
[v1-mission.md](../../v1-mission.md)
**Target**: v1.11.0 onwards. This is a standing scoreboard, not a release
**Priority**: P1, top of the core queue
**Dependencies**: none for the scoreboard. Each gap has its own design
**Lane** (PROGRAM.md): AILANG fix, plus registry and docs. No motoko core change

## What this is

Blood is the best-known new language for agent-written code. This project keeps one table of where
AILANG stands against it, each row with a command that reproduces the number. Mission loops take the next
row, land a change, and measure that row again.

It is a guide to what to build, not a race. We are not trying to become Blood.

## Scoreboard

"Not measured" means exactly that. Slice H1 replaces those entries.

| # | Question | Measure | AILANG (2027-01-02) | Blood v0.0.30 (2027-01-02) | Closed by |
|---|---|---|---|---|---|
| 1 | Can an agent start from one sentence? | Fresh agents that reach a working, checked program, out of 9 | No sentence yet | Has one. Success not measured | [M-AILANG-APPS](m-ailang-apps.md) A |
| 2 | Is a wrong program caught before it runs? | Planted bugs found without running the code, out of 20 | Not measured. Finds the pagination bug | Not measured. Finds the pagination bug by random testing | Our lead. Keep it |
| 3 | Can you hand someone a program? | Runs on a machine without the language installed | No | Yes | H4 |
| 4 | Can tests replace the outside world? | Disk, clock and network, out of 3 | 1: a virtual clock, `--virtual-time` | 3 | H3, H9 |
| 5 | How fast is a second check after a small edit? | Time on the same program in both languages | Not measured. Proofs cached since #3280 | Not measured | H1, then decide |
| 6 | Can it do several jobs at once? | Independent jobs running in parallel | No | Yes | H7 |
| 7 | Can it talk to common systems? | Coverage of a fixed list of 12, such as Postgres, Redis and S3 | Not measured. No raw network sockets, so no Postgres or Redis client | Not measured | H6, then packages |
| 8 | Is it fast enough? | Five programs written in both | Not measured here. Small programs run 1.5 to 2.0 times as fast as Python | Not measured here | Watch only |
| 9 | Do agents write it well? | Same tasks, same agent, both languages: pass rate and cost | Not measured against Blood | We found no published numbers | H8 |
| 10 | Do other people publish with it? | Publishers outside the core team | 0 in our registry | No central registry | [M-AILANG-APPS](m-ailang-apps.md) C |

Rows 2 and 9 are where we could show something nobody else has. Rows 1, 3 and 10 are what stops people
using AILANG at all. Row 8 is not a target: Blood compiles to native code and we do not.

## Rules

1. **No number without a command.** Record the command, both versions, the machine and the date.
2. **Publish the rows we lose.**
3. **Choose tasks before measuring**, and never change a task because of its result.
4. **Say what differs.** Blood's `verify` library checks finite models completely, so never write
   "Blood cannot prove anything".
5. **Measure the row again after each landing.** If it did not move, say so in the change.
6. **Mark a number stale after 30 days.** Blood releases almost daily.

## Slices

Each is one or two mission episodes, at most 25 files and 2,000 lines.

| Slice | Work | State |
|---|---|---|
| **H1** `m-blood-scoreboard` | `tools/blood_compare/` (the core loop may not deliver changes under `bench/`): `run.sh`, `README.md`, and the same small programs in both languages, covering rows 2, 5 and 8. Writes JSON and a Markdown table. When `blood` is missing it must say "Blood not measured" and still run our half. Aim for about a minute a run, and longer only where a timing needs it | Ready |
| **H2** `m-e3-clock-substitute` | Phase 2 of [M-E3](../v1_1_0/m-e3-test-time-effect-substitutes.md): choose the time a virtual clock starts at and how far it moves (`--clock-fixed`, `--clock-step`). `--virtual-time` already starts it at 0 | Ready |
| **H3** `m-e3-net-fixtures` | Phase 3 of the same design: recorded network answers, with a loud failure when one is missing | Ready |
| **H4** `m-bundle-design` | Design for turning a program into one file that runs without AILANG installed. Start from the [triage note](../ailang-core-triage/cli-bundle-single-executable.md) | Design only |
| **H5** `m-registry-index-commands` | Add each package's `[bin]` command names to the registry index, so a gallery can list what can be run | Ready |
| **H6** `m-net-tcp-design` | Design for raw network connections, including how `--policy` and host limits apply | Design only |
| **H7** `m-parallel-tasks-design` | Compare simple "run these together" tasks with [M-CSP-SESSION-TYPES](../v1_1_0/m-csp-session-types.md), which is estimated at 6 to 8 weeks. Recommend one | Design only |
| **H8** `m-agents-write-both` | Row 9. Ten tasks, both languages, three runs each, on subscriptions only | Waits for `D-72` |
| **H9** `m-e3-fs-substitute` | Phases 1 and 4 of M-E3: in-memory disk and planned disk failures | Waits for `D-72` |
| **H10** `m-verify-cache-ship` | M2 of [M-VERIFY-RESULT-CACHE](../v1_1_0/m-verify-result-cache-proof-replay.md): ship proof results with packages | Waits for `D-72` |
| **H11** `m-self-serve-publish-design` | M-AILANG-APPS C: publish without asking a maintainer | Design only |

A "design only" slice delivers a design document for Mark to approve. No code.

## How we will know it works

- After H1: rows 2, 5 and 8 have numbers for both languages, including the ones we lose.
- After H3 and H9: row 4 reads 3 out of 3.
- Each month: how many rows moved, and how many outside publishers we have. If rows move and nobody new
  arrives, the gaps were not the problem and this project should change direction.

## Not doing

- Matching Blood's speed, its native windows or its GPU support.
- Copying syntax because Blood has it.
- Spending on API credits for comparisons.
