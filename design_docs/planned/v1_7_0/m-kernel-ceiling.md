# M-KERNEL-CEILING: what each missing feature of compiled code could gain

**Status**: Measured 2026-12-28. Recommendation: build none of the features, and do not turn compiled code on by default yet. The next step it names is done: [M-KERNEL-HOT-ONLY](../../implemented/v1_8_0/m-kernel-hot-only.md). With that step in place, compiled code is on by default since v1.9.0
**Target**: v1.7.0 (a measurement, no code)
**Priority**: P1
**Estimated**: done
**Dependencies**: [M-KERNEL-LIST-MEMORY](m-kernel-list-memory.md), done
**Planner-Lane**: opus-required

## Question

`sortBy` and `contains` were built because they were the first refusal in `timetable` and `sudoku`, and gave neither any gain.
So: for each feature that compiled code (`AILANG_COMPILE=on`) lacks, what is the most it could gain, and in how many programs?

## Answer

- **In ordinary programs no feature is worth building.** Of 953 ordinary runs, 33 spend 5 ms or more in the VM outside effects
  and compiling. If *every* missing feature existed and compiled code took no time at all, 11 of the 953 would gain 5% or more.
  The median gain is zero. The largest in a real program is 1.34×, for one large spreadsheet in `docparse`.
- **`on` makes real programs slower today.** Every one of the 23 `ailang-parse` runs that reach the trigger got slower, by 75 ms
  (14%) in the median. The whole program is compiled at once: 535 functions, of which the run then uses almost nothing.

**Recommendation:** build none of these features. The next step towards a default is to compile only the functions that are
themselves called often, instead of everything once the program has made 20,000 calls, and then to repeat the on/off comparison.

## Features

Upper limit for the whole program, start-up included. The first number assumes compiled code takes no time. The second assumes it
is 10 times as fast as the VM and pays for passing values in and out. "Helped" means a first number of 1.05 or more.
"Size" is a guess, not a measurement.

| Feature, alone | Numeric helped (of 23) | Ordinary helped (of 953) | Largest upper limit | Size |
|---|---|---|---|---|
| Compile the pure parts of functions with effects, such as `main` | 7 | 4 | `timetable` 3.9 / 3.0, `customer_segments` 2.3 / 2.1, `loans` 1.5 / 1.5. Ordinary: 1.08 / 1.07, about 2 ms | large |
| Array built-ins (`dot` and others) | 1 | 0 | `similarity` 7.9 / 2.9, too high, see below | medium |
| Local recursive functions | 0 | 2 | `local_letrec_loop` 6.9 / 4.3, `letrec_local_shadow` 2.5 / 2.1, both written to show this feature | medium |
| Recursive types | 1 | 0 | `hiking_route` 1.9 / 1.1 | large |
| Maps | 1 | 0 | `ledger` 1.13 / none: each call would copy the map | large |
| Text building and searching | 2 | 0 | `ledger` 1.09 / 1.02, `spellcheck` 1.08 / 1.07 | large |
| Functions that tail-call each other | 0 | 1 | `tail_recursion_loop` 1.06 / 1.05, written to show this feature | medium |
| Lists inside constructors; `==` on lists; `partition` with a `match`; generic functions; functions as values; constructors with different field types; JSON; XML; more list functions | 0 | 0 | none reaches 1.05 | |

The typical (median) upper limit of every row is 1.00 in both groups, except the first row in the numeric group: 1.03.

**Needed together**

| Combination | Helped | Upper limit |
|---|---|---|
| Lists in constructors + `==` on lists | `sudoku` | 18 / 5.0 |
| Maps + generic functions | `epidemic` | 3.9 / 1.6 |
| Maps + generic functions + more list functions | `timetable` | 2.7 / 2.3 |
| Recursive types + maps | `hiking_route` | 3.9 / 1.3 |
| Recursive types + text + XML + generic functions | `docparse` on one spreadsheet | 1.12 / 1.09 |
| Everything | 13 numeric, 11 ordinary | `sudoku` 22 / 7.1, `docparse` 1.34 / 1.30 |

Apart from "everything", each combination helps one to three numeric programs, all written for this project.
`sudoku` shows why the first refusal misleads: behind "`Step` holds a list" stands `==` on lists, and either alone gives nothing.

## Compiled code on against off

Medians of 5 alternating pairs. "Same" is within 3% or 2 ms, or not confirmed by the fastest runs. Wall time and CPU time agree
except for `sudoku`, which is 3% slower in wall time only.

| Group | Runs that reach 20,000 calls | Faster | Same | Slower |
|---|---|---|---|---|
| `benchmarks/numeric` | 23 of 23 | 18 | 4 | 1 (`sudoku`, 3%) |
| `examples/runnable` | 4 of 317 | 1 (`chess_perft`, 4 ms) | 3 | 0 |
| Eval solutions | 13 of 469 | 0 | 11 | 2 (6 and 7 ms, 17 to 19%) |
| `ailang-parse` | 23 of 156 | 0 | 0 | 23 (49 to 87 ms) |
| `ailang-packages` | 0 of 11 | | | |

So 40 of 953 ordinary runs reach the trigger: 1 faster, 14 the same, 25 slower. The other 913 never compile anything. A sample of
50 of them, 3 pairs each, showed no change in CPU time; two differed by just over 2 ms in wall time, which is noise.

For one `docparse` run the compile step was split: about 24 ms to choose and translate functions and 48 ms to generate machine code.
4,077 of its functions are refused. No `docparse` run spent more than about 2 ms in the compiled code it paid for.

Output was the same on and off for 112 of 113 programs. The other, `xml_walk_perf`, prints times and differs between two runs
with compiling off as well.

## Programs

| Group | Considered | Ran | Left out |
|---|---|---|---|
| `benchmarks/numeric` | 23 | 23 | |
| `examples/runnable` | 369 | 317 | 36 need network, AI, streams or processes, 9 have no `main`, 7 stop with an error here |
| Eval solutions saved on the rig | 545, up to 5 per benchmark, from 17,017 distinct passing ones | 469 | 76 no longer pass the current compiler or stop with an error. One benchmark needs network or AI |
| `ailang-parse` | 504 | 156 | 338 need AI or processes or are not documents, 10 stop with an error |
| `ailang-packages` | 17 with a `main` | 11 | 6 stop with an error |

The 156 `ailang-parse` runs are mostly **one program**, `docparse`, on different documents, and the rest are its scripts. They count
as runs, not as independent programs. Inline tests are not included, because `ailang test` runs them on the evaluator.

VM time outside effects and compiling, 953 ordinary runs: 92 have 1 ms or more, 33 have 5, 8 have 20, 4 have 50 and 2 have 100.

Over all of them except `process_policy_worker`, which waits 12 s for a process, the runs take 113 s. 0.7 s of that is interpreted code and
0.3 s is the VM's own built-ins. Compiling took 1.8 s, more than both.

## Method

**Measured**

- Own time per function with compiled code on: a clock tick every 0.1 ms, credited to the function on top of the VM's stack and, separately,
  to built-ins, effects, compiling and compiled code. A library function that only wraps a built-in counts for its caller.
- All refusals of each function: a copy of the kernel compiler that notes a refusal, goes on with an unknown type and stays silent
  about what follows from that.
- Values passed per call, and what passing costs: 1.9 ns per value and at most 120 ns per call, from 300,000 calls with
  lists of 0 to 1,000 elements.

**Estimated**

- A feature gets the time of functions whose refusals it all removes and whose callees then compile too, plus that of functions they call
  which compile already but are not worth entering from the VM. Time in maps, text and JSON built-ins is never credited.
- The factor 10 is a middle value: programs that compile completely gained 5 to 25 times in the earlier measurements.
- Effects count as removed for "pure parts" even where splitting the function would be hard.

**Known weaknesses**

- An unnoticed refusal makes a limit too high. A function reached through a tail call can be missed, which makes it too low: counting
  every possible callee instead changes only `ledger`: text 1.09 to 1.14, pure parts 1.11 to 1.14.
- `Array.dot` and the other array built-ins are Go loops that are already fast. The limit for `similarity` counts them as interpreted
  code, so it is too high.
- Values are counted from the first element of each list, and results are not counted, so the second number is approximate.
- The spreadsheet, the evals and the examples are what is saved on the rig. A user with a long pure computation would look like the
  numeric group, where 18 of 23 programs already gain without any new feature.

The profiler was a temporary change in a copy of the source and is not in the repository.
