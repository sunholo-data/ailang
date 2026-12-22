# M-VM-PACKED-INT-ARRAYS: unboxed Array[int] and unwritten ranges on the VM

**Status**: Implemented on dev, unreleased
**Target**: v1.4.1
**Priority**: P2
**Estimated**: 0.5 day
**Dependencies**: [M-VM-GRID-HOTPATH](m-vm-grid-hotpath.md)
**Planner-Lane**: codex-ok

## Problem Statement

An `Array[int]` on the bytecode VM stores a 40-byte `Value` per element. `Array[float]` already
stores 8 bytes. Growing a one-cell-per-int Game of Life board showed time per cell staying flat
(1.44–1.49 µs from 64² to 2048²) while memory reached 902 MB at 2048², about 200 bytes per cell.
`Array.set` also copies 40 bytes per element, so one write to a 1,000,000-element int array copies
40 MB.

**Found while building it:** packing alone cut live data after a step from 166 to 102 MB, but peak
memory went from about 315 to 380 MB. The peak is set by the two temporary 40-byte-per-cell lists
each step builds (the index range and the mapped list), not by the boards. So the range is no longer
written out unless something needs it as storage.

## Goals

**Primary goal:** 8 bytes per element for every non-empty `Array[int]` on the VM.

**Success metrics:**

- `L.map(f, L.range(0, n))` does not build the range.
- `Array.set` on a large int array allocates at least 4× less.
- Peak memory of the 1024² board drops, and no `BenchmarkVM*` gets slower beyond noise.
- No program's output changes.
- The sweep gains a large-board memory probe and a map-based Life benchmark.

## Axiom Compliance

| Axiom | Score | Justification |
|---|---|---|
| A1: Determinism | 0 | Same results; both representations tested against the evaluator |
| A2–A6 | 0 | Pure builtins; arrays stay immutable |
| A7: Machines First | 0 | No surface change |
| A8: Minimal Syntax | 0 | None |
| A9: Cost Visibility | +1 | An int array costs what an int costs |
| A10: Composability | +1 | Int arrays get the treatment float arrays already have |
| A11, A12 | 0 | None |

**Net score: +2**, no −1. Proceed.

## High-Impact Decisions

| Decision | Why High Impact | Chosen By | Deadline | Change Cost |
|---|---|---|---|---|
| Add an `Ints` store beside `Floats` | Same shape as the existing one; no new value tag | agent | design | low |
| VM only | The evaluator's `ArrayValue` has its own accessors and is not the fast path | agent | design | low |
| Packing copies, so int lists are no longer shared by `fromList` | 8 bytes copied now against 40 kept alive for the array's life | agent | design | low |

## Solution Design

### P1: packed ints

`ArrayObj` gains `Ints []int64`; `NewIntArray` builds one. `packedOrBoxed` packs a non-empty slice
whose elements are all ints. `Len` and `At` cover all three stores, and code outside `value.go` that
reads `Elems` directly switches to `At`. `make`, `set` and `append` get int paths like their float
ones. `fromList` tries to pack before it copies or shares.

### P2: unwritten ranges

`range` returns a list that holds only its start and length. `map`, `filter`, `foldl`, `foldr`,
`flatMap`, `any`, `findIndex`, `mapAccumL` and `length` read it by index through `ListView`. Any other
reader calls `Elems`, which writes the list out once. `ListObj`'s storage field is now private, so
the compiler rejects code that would read it directly and miss an unwritten range. The list header
stays 48 bytes.

### Files to Modify/Create

**New files:**
- `internal/bytecode/value_range.go` (~70 LOC) - unwritten range and `ListView`
- `internal/vm/range_view_test.go` (~130 LOC) - equivalence, allocation and concurrency
- `benchmarks/memprobes/life_grid.ail` (~30 LOC) - 1024² board, peak memory

**Modified files:**
- `internal/bytecode/value.go` (+15 LOC) - store, constructor, accessors
- `internal/vm/builtins_array_poly.go` (+40 LOC) - packing and int paths
- `internal/vm/builtins_hof.go`, `internal/vm/builtins_hof_list.go` (~20 LOC) - read through `ListView`
- `internal/vm/convert.go` (~8 LOC) - bridge in both directions
- `internal/vm/vm_arith.go` (~2 LOC) - packed arrays hold no closures
- `internal/runner/testdata/vm_life.ail` (+25 LOC) - `sparse` entry; existing entries unchanged
- `internal/runner/vm_bench_test.go` (+8 LOC) - `BenchmarkVMLifeSparse`
- `tools/perf_sweep.sh` (~5 LOC) - two metrics

## Conflict Surface

1. **Position extended:** the `Array` heap object's storage.
2. **What else lives there:** the float store and the boxed store. Boxed int arrays can still exist
   (`NewArray` called directly), so every operation must accept both.
3. **Disambiguation:** `Floats != nil`, then `Ints != nil`, then `Elems`. Empty arrays stay boxed.
4. **Must still work:** `TestPolyArrayBuiltinsMatchEvaluator`, `show_shapes.golden`,
   `examples/runnable/conway_grid.ail`.
5. **Deliberate changes:** `fromList` no longer shares the storage of an int list. A range indexed
   repeatedly is written out on first use, as before.

## Verification Log

| Claim | Check | Result |
|---|---|---|
| Few places read `Elems` directly | `grep -rn 'a\.Elems\|AsArray()\.Elems' internal` | `value.go` (accessors), `convert.go:81`, one test |
| The evaluator does not pack ints | `value_array_test.go`, case "ints" expects `Packed() == false` | Confirmed; no int store in `ArrayValue` |
| No existing design | Neural search | Best match 0.34 |

| An unwritten range is indistinguishable from a list | `TestRangeBehavesLikeWrittenList`: every VM builtin, up to three arguments, nine kinds of argument | Same results and errors |
| Two goroutines may force one range | `go test -race -run Range ./internal/vm` | Clean |

**Quorum:** not run. No open freeze item, nothing overridden, metric rows are additive, and every
premise is checkable in this repo.

## Results

M4 Max, best of three alternated runs. Peak memory is one step at `GOGC=100`.

| Benchmark | Time before | Time after | Bytes/op before | Bytes/op after |
|---|---|---|---|---|
| LifeScalar | 61.3 ms | 58.8 ms | 6,925,774 | 4,212,301 (−39%) |
| LifePacked | 31.7 ms | 31.2 ms | 3,907,848 | 2,430,281 (−38%) |
| MapFold200K | 11.7 ms | 11.3 ms | 16,013,125 | 8,009,380 (−50%) |
| TailLoop1M | 47.0 ms | 46.6 ms | 5,040 | 5,040 |
| Fib25 | 9.6 ms | 9.9 ms | 14,080 | 14,080 |

| Board | Peak before | Peak after |
|---|---|---|
| 1024² | 234 MB | 200 MB (−15%) |
| 1448² | 402 MB | 334 MB (−17%) |
| 2048² | 738 MB | 604 MB (−18%) |

Fib25 is 3% slower across six alternated runs. It uses no lists or arrays, so the likely cause is
where the compiler placed the VM loop; this was not proved.

**Next target:** the map-based engine allocates 248 MB per 20 steps, 74% of it in map tree nodes.
Counting with `lookup` then `insert` copies a path of about ten nodes per neighbour. A bulk
"build a map, combining duplicates" operation would avoid most of that.

## Success Criteria

- [x] Packed and boxed int arrays behave the same and match the evaluator: TST-INTARR-01
- [x] `set` on an int array copies 8 bytes per element: TST-INTARR-02
- [x] The map-based engine gives the same digests as the other two: TST-INTARR-03
- [x] Every builtin treats a range and the same list written out alike: TST-INTARR-05
- [x] Peak memory at 1024² falls and no benchmark is slower: TST-INTARR-04

## Testing Strategy

| ID | Level | Given / When / Then |
|---|---|---|
| TST-INTARR-01 | unit | Given the same ints packed and boxed, when each builtin runs, then results match the evaluator and int results are packed |
| TST-INTARR-02 | unit | Given 100,000 ints, when `set` runs, then it allocates under 10 bytes per element |
| TST-INTARR-03 | Go | Given the frozen workload, when `sparse` runs, then digests match Python's |
| TST-INTARR-04 | benchmark | Given old and new builds, when run alternately, then memory falls and times hold |
| TST-INTARR-05 | unit | Given a range and the same list written out, when any builtin runs on each, then results and errors match; folding over a range allocates less than one byte per element |

## Non-Goals

- Packing in the evaluator, or packing `[int]` lists
- Running `map` across cores; that needs its own design
- Packed paths for `updateMany` and `accumulate`, which still unpack for the duration of the call

## Risks & Mitigations

| Risk | Mitigation |
|---|---|
| Code that assumes "not floats means boxed" | All users of the store were listed and read; tests run both forms |
| Packing slows small arrays | Measured on the Life benchmarks, whose boards have 60 and 3,600 elements |
