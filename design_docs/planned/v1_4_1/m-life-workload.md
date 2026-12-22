# M-LIFE-WORKLOAD: Game of Life as a VM performance instrument, package and demo

**Status**: In progress. Phases 1–3 built 2026-12-22; Phase 4 (optimisation) planned
**Target**: v1.4.1
**Priority**: P2
**Estimated**: Phases 1–3 done in one session; Phase 4 about 3 days
**Dependencies**: None
**Planner-Lane**: codex-ok

## Problem Statement

The performance sweep has three microbenchmarks of the bytecode VM (`fib`, a tail loop, a
map/fold) and one large program (chess perft). Nothing in between exercises grid code: many
short closure calls, array reads and integer or bitwise arithmetic over a whole board, rebuilt
every step. Simulations, image work and dynamic programming all have that shape.

Game of Life fits because it is small, deterministic and has known answers. It can also be
written in two ways that load the VM differently and must still agree on every cell.

Measured on an Apple M4 Max under other load (load average about 15), 60×60 torus:

| Program | Evaluator, 100 generations | VM, 100 generations | VM, 500 generations |
|---|---:|---:|---:|
| Per cell, `map` + `Array.get` | 6.83 s | 0.36 s | ~1.75 s |
| Neighbour counts with `accumulate` | 2.77 s | 0.22 s | ~0.85 s |
| Bit-packed | 0.22 s | 0.03 s | 0.06 s |
| Python, per cell | – | 0.26 s | 1.25 s |

These are wall-clock times of an early prototype on v1.3.0, including start-up; the 100-generation
columns are single runs. They motivate the work. The banked numbers are the Go benchmarks below.

## Goals

**Primary goal:** make VM regressions and improvements on grid code visible in `make perf-sweep`,
and use that to cut the per-cell workload's allocations by at least 30%.

**Success metrics:**

- Two new metrics pairs in the sweep, with run-to-run spread within the sweep's tolerances
  (20% for `ns/op`, 5% for `B/op`).
- `vm_lifescalar_b_op` at or below 8.9 MB, from 12.65 MB.
- `sunholo/life` published, with the fast rule proved equal to the plain rule.
- A browser demo that runs the package's own source.

## Axiom Compliance

| Axiom | Score | Justification |
|---|---|---|
| A1: Determinism | +1 | Seeded boards and fixed digests; any engine disagreement fails a test |
| A2: Replayability | 0 | No trace change |
| A3: Effect Legibility | 0 | The library is pure; only the terminal command declares `IO, Env` |
| A4: Explicit Authority | 0 | No new capability |
| A5: Bounded Verification | +1 | The bit-sliced rule is proved against the scalar rule by Z3 |
| A6: Safe Concurrency | 0 | None |
| A7: Machines First | 0 | Metrics are JSON in the existing snapshot |
| A8: Minimal Syntax | 0 | No syntax |
| A9: Cost Visibility | +1 | Adds `ns/op` and `B/op` for a common program shape |
| A10: Composability | 0 | An ordinary package |
| A11: Structured Failure | 0 | Bad sizes and patterns are `Err` |
| A12: System Boundary | 0 | None |

**Net score: +3**, no −1. Proceed.

## High-Impact Decisions

| Decision | Why High Impact | Chosen By | Deadline | Change Cost |
|---|---|---|---|---|
| The benchmark is a frozen copy, not an import of the package | A package release would otherwise move the baseline | agent | design | med |
| Go benchmarks, not another wall-clock workload | They exclude start-up, and `B/op` barely moves between runs | agent | design | low |
| Two engines in the package | The slow one is the oracle for the fast one | agent | design | low |
| The demo lives in this repo, not `ailang-demos` | The docs deploy already builds WASM from `dev` and serves `docs/static` | agent | design | low |

### Design Freeze

- [x] Frozen workload source at `internal/runner/testdata/vm_life.ail`
- [x] Expected digests come from a separate Python implementation
- [x] Boards wrap at the edges, with a minimum size of 3 by 3

## Solution Design

### Overview

There are three consumers of one idea:

1. **Package `sunholo/life`** (`ailang-packages/packages/life`). `packed` stores 60 cells per int;
   `reference` works per cell. It includes RLE, eight patterns, text rendering and a full-screen
   `life` command built on `std/terminal`.
2. **Sweep benchmarks** `BenchmarkVMLifeScalar` (20 generations) and `BenchmarkVMLifePacked`
   (500 generations), banked as `vm_lifescalar_*` and `vm_lifepacked_*`.
3. **Browser demo** at `/demos/life/`. A Web Worker runs the package's modules in `ailang.wasm`.

### Why the rule is proved, and what the proof covers

`nextLane` sums eight neighbour words with bitwise adders. Its operators never carry between bit
positions, so each bit is an independent cell. `laneMatchesRule` takes nine input bits and Z3
proves the result equals Conway's rule for all 512 cases. Removing the "fewer than four" term
gives a counterexample, so the check can fail. Moving neighbours across word and board edges is
*not* covered by the proof. Tests cover it by comparing both engines at widths 3, 4, 5, 31, 59–63
and 119–121.

### Baseline and optimisation targets

M4 Max, `go test ./internal/runner -bench BenchmarkVM -benchmem -count 3`, at `1a74db34f`:

| Benchmark | ns/op (min) | B/op | allocs/op |
|---|---:|---:|---:|
| `BenchmarkVMLifeScalar` | 68,354,943 | 12,646,822 | 87,439 |
| `BenchmarkVMLifePacked` | 33,022,604 | 6,519,816 | 52,642 |

Candidates, in the order to try them. The shares come from one profile each, taken on a busy
machine, so treat them as a guide to where to look:

| # | Candidate | Evidence | Expected effect |
|---|---|---|---|
| 1 | Native VM `range` | `range` is registered only in `internal/builtins` and goes through the evaluator adapter. `EvalToBytecode` is 24% of allocated bytes and `listRangeImpl` 14–15% | About a third fewer bytes |
| 2 | Build an array directly from an index function | Each step builds a range, a mapped list and then an array. `builtinArrayFromList` is 25–28% of bytes | Another large cut; needs a small stdlib addition, so its own design |
| 3 | Clear only the registers a frame used | `releaseFrame` clears `cap(f.Regs)` (`internal/vm/frame.go:82`). It is 7.5% of CPU in the packed profile | A few percent of time |
| 4 | Compile `Array` literals | `#[]` is refused with `BC001 … unsupported expression stmt.ArrayLit`, which sends the whole function to the evaluator | Coverage, not speed here |

Candidate 3 has a trap: a pooled frame may hold stale values above the current function's register
count if a larger function used it earlier. The change is only safe if every release clears
everything that its own use wrote. Tail calls reuse a frame for another function, so check those.

### Implementation Plan

**Phase 1: package** (done)
- [x] Engines, proof, RLE, patterns, tests, terminal player
- [x] Publish 0.1.0

**Phase 2: benchmarks** (done)
- [x] Frozen workload, two benchmarks, native-execution test, sweep metrics

**Phase 3: browser demo** (done)
- [x] Worker, page and a Node test against the real WASM host

**Phase 4: optimise** (~3 days)
- [ ] Bank a sweep snapshot on a quiet machine before any change
- [ ] Candidate 1, then re-measure
- [ ] Candidate 3, then re-measure; keep it only if `ns/op` improves beyond the noise
- [ ] Candidate 4 as a separate change
- [ ] Decide whether candidate 2 deserves its own design doc

### Files to Modify/Create

**New files:**
- `internal/runner/testdata/vm_life.ail` (~95 LOC) - frozen workload
- `docs/static/demos/life/index.html` (~140 LOC) - page
- `docs/static/demos/life/worker.js` (~75 LOC) - simulation thread
- `docs/static/demos/life/life_core.js` (~25 LOC) - module loading shared with the test
- `docs/static/demos/life/test.cjs` (~45 LOC) - Node check

**Modified files:**
- `internal/runner/vm_bench_test.go` (+45 LOC) - benchmarks and test rows
- `tools/perf_sweep.sh` (+2/-2 LOC) - the two metrics
- `docs/docs/demos.mdx` (+5 LOC) - listing

**Phase 4:**
- `internal/vm/builtins_list.go` (~40 LOC) - native `range`
- `internal/vm/frame.go` (~10 LOC) - narrower clear
- `internal/bytecode/compiler/expr.go` (~20 LOC) - array literals

## Conflict Surface

Phases 1–3 change no runtime code. Phase 4 touches `internal/vm/`:

1. **Positions extended:** one builtin's implementation, frame recycling and one expression form.
2. **What else lives there:** every VM call uses the frame pool. `range` is also called from
   evaluator-only functions, which keep the existing implementation.
3. **Disambiguation:** a native builtin replaces the adapted one by name; bounds, errors and
   empty ranges must match `listRangeImpl`.
4. **Must still work:** `TestVMBenchWorkloadsRunNatively`, the tests in
   `internal/vm/frame_reuse_test.go` and `internal/vm/frame_tailcall_test.go`, and
   `examples/runnable/conway_grid.ail`.
5. **Deliberate changes:** none in behaviour. Functions with an array literal move from the
   evaluator to the VM.

## Verification Log

| Claim | Check | Result |
|---|---|---|
| Both engines agree with an independent program | Python reference, 2, 20 and 500 generations | Same digests |
| The VM refuses array literals | `ailang check --strict-bytecode` on a function returning `#[]` | `BC001 … unsupported expression stmt.ArrayLit` |
| WASM runs the evaluator, not the VM | `git grep -i 'bytecode\|internal/vm' cmd/wasm` | No matches |
| No native VM `range` | `grep 'func.*[rR]ange' internal/vm/builtins*.go` | No matches |
| `x :: acc` is not quadratic in an accumulator loop | 80,000 to 640,000 elements on the VM: 0.04–0.08 s. 40,000 to 160,000 on the evaluator: 0.06–0.17 s | The active prompt's "O(n): copies the list" is out of date for this pattern |
| No duplicate design | Scaffold search, neural | Best match 0.32 |

**Quorum:** not run. None of the four attended triggers fires: no open freeze item, no override of
shared machinery in the shipped phases, no cost or banked-schema change (metric rows are
additive), and no external premise. Phase 4's frame change does alter shared machinery, so run
`ailang design-quorum` before it.

## Success Criteria

- [x] Fast rule proved equal to the plain rule: TST-LIFE-01
- [x] Engines agree at word-boundary widths, on both runtimes: TST-LIFE-02
- [x] Benchmarks run natively and return the expected digest: TST-LIFE-03
- [x] The demo's modules load and give known populations in WASM: TST-LIFE-04
- [x] The player responds to keys, exits cleanly and restores the screen: TST-LIFE-05
- [ ] `vm_lifescalar_b_op` at or below 8.9 MB with no other metric worse: TST-LIFE-06

## Testing Strategy

| ID | Level | Given / When / Then |
|---|---|---|
| TST-LIFE-01 | proof | Given nine bits, when `ailang verify kernel.ail` runs, then `laneMatchesRule` is VERIFIED |
| TST-LIFE-02 | package | Given random boards at awkward widths, when both engines run 12 generations, then `same` is true |
| TST-LIFE-03 | Go | Given the frozen workload, when `TestVMBenchWorkloadsRunNatively` runs, then no entry is evaluator-only and digests match |
| TST-LIFE-04 | Node | Given `ailang.wasm`, when `test.cjs` runs, then the gun has 36 cells and 41 after 30 generations |
| TST-LIFE-05 | manual | Given a pseudo-terminal, when space, arrows, Enter, n, p, c and q are sent, then the title changes and the exit status is 0 |
| TST-LIFE-06 | sweep | Given a banked baseline, when `make perf-sweep` runs after Phase 4, then the target is met |

## Deferred Decisions

- Native `range` for very large ranges, eager or lazy: agent may choose, keeping results identical
- Whether the browser should run the bytecode VM: human at review. The demo reaches about 18
  generations/s at 96×64 on the evaluator
- Correcting the prompt's cost table: use the `prompt-manager` skill, because prompt text affects evals

## Non-Goals

- HashLife or unbounded boards
- Rules other than B3/S23
- Replacing chess perft or the memory probes

## Risks & Mitigations

| Risk | Mitigation |
|---|---|
| Tuning the VM to one program | Phase 4 must leave the other `vm_*` metrics no worse |
| The demo's copy of the package modules drifts | It is pinned to 0.1.0, and `test.cjs` runs the copied files. Copy again when the package changes |
| The 7 MB compressed download is slow | The page says so while loading and fetches in parallel |

## Related Documents

- [M-VM-QUICK-WINS sprint plan](../../implemented/v0_55_0/m-vm-quick-wins-sprint-plan.md) - the existing VM benchmarks
- [Latency workloads](../../../benchmarks/workloads/README.md)

## Future Work

- HashLife as a separate workload for maps and memoisation
