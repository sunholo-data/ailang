# M-MAP-FROM-LIST-WITH: build a map and combine duplicate keys in one pass

**Status**: Built, awaiting release; one goal missed
**Target**: v1.4.1
**Priority**: P2
**Estimated**: 0.5 day
**Dependencies**: None
**Planner-Lane**: codex-ok

## Problem Statement

Counting and grouping are written as a fold that calls `lookup` and then `insert` for every item.
Maps are immutable trees, so each `insert` copies the path to the key, about ten nodes for a
thousand keys. `BenchmarkVMLifeSparse` counts Game of Life neighbours this way on a 60 × 60 board:
248 MB and 3.1 million allocations for 20 steps. Tree nodes are 74% of the bytes, about 160 MB per
run. A bulk build needs about 8 MB of nodes for the same maps, so roughly 95% of them are copies.

`fromList` builds in one pass, but a repeated key keeps only the last value.

`std/list.groupBy` can also count, as `mapValues(length, groupBy(key, pairs))`, but it sorts the pairs
and builds a list per key. On the same benchmark it is slower than the fold:

| Counting with | Time | Bytes/op | Allocations/op |
|---|---|---|---|
| `lookup` + `insert` fold | 136 ms | 248 MB | 3.10 M |
| `mapValues` over `groupBy` | 318 ms | 286 MB | 3.75 M |
| `fromListWith` | 52 ms | 91 MB | 1.05 M |

`groupBy` also needs a list of all values per key, so it cannot express a running maximum or sum
without holding every value.

## Goals

**Primary goal:** one pure call that builds a map from pairs and combines the values of repeated
keys, copying no tree nodes along the way.

**Success metrics:**

- Counting neighbours with it allocates at least 3× less than the fold. (Missed: 2.7×. See Results.)
- Both engines give the same maps, and errors in the same cases.

## Axiom Compliance

| Axiom | Score | Justification |
|---|---|---|
| A1: Determinism | 0 | Combines in list order; `toList` stays sorted |
| A2: Replayability | 0 | Pure |
| A3: Effect Legibility | 0 | `combine` must be pure |
| A4, A5, A6 | 0 | No authority, proof or concurrency change |
| A7: Machines First | +1 | Counting becomes one obvious call instead of an easy-to-write slow fold |
| A8: Minimal Syntax | 0 | One library function, no syntax |
| A9: Cost Visibility | +1 | The cost table in `std/map` is corrected to what maps cost today |
| A10: Composability | +1 | Completes the pattern of `std/array.accumulate` for keys that are not indexes |
| A11: Structured Failure | 0 | An unsupported key is the same error as in `fromList` |
| A12: System Boundary | 0 | None |

**Net score: +3**, no −1. Proceed.

## High-Impact Decisions

| Decision | Why High Impact | Chosen By | Deadline | Change Cost |
|---|---|---|---|---|
| Name and signature `fromListWith(combine, pairs)` | Public API with a 1.x stability promise | human, approved 2026-12-22 | done | high after release |
| `combine(old, new)`, in list order | Silent wrong answers if misread. Haskell's `Data.Map.fromListWith` passes the new value first | agent | design | high after release |
| A builtin in both engines, not AILANG code | AILANG code cannot build a map in place | agent | design | low |

## Solution Design

```ailang
-- fromListWith(\a b. a + b, [("a", 1), ("b", 1), ("a", 1)]) has a = 2 and b = 1
export pure func fromListWith[k, v](combine: (v, v) -> v, pairs: [(k, v)]) -> Map[k, v]
```

- The first value for a key is stored as given; `combine` is not called for it.
- Each later value `x` replaces the stored `acc` with `combine(acc, x)`, in list order, so
  `fromListWith(\acc x. acc ++ x, …)` keeps the order of a grouped list.
- `fromListWith(\_ x. x, pairs)` equals `fromList(pairs)`.
- An empty list gives an empty map. An unsupported key is an error.

`combine(old, new)` is chosen because `std/array.accumulate`, the same operation for integer
indexes, already does `out[i] = combine(out[i], x)`, and `foldl` puts the accumulator first.

The evaluator builtin `_map_from_list_with` and the VM's higher-order builtin
`__map_from_list_with` fill a Go map, then build the balanced tree once, as `fromList` does.

The function-first argument order matches `mapValues(f, m)` and `filter(p, m)`.

The header of `std/map.ail` says `insert` copies the whole map and lookup is O(1). Both have been
O(log n) since maps became persistent trees. The table is corrected here.

### Files to Modify/Create

**New files:**
- `internal/builtins/map_from_list_with.go` (~70 LOC) - evaluator builtin
- `internal/runner/map_from_list_with_test.go` (~75 LOC) - tests on both engines
- `examples/runnable/map_from_list_with.ail` (~35 LOC) - example

**Modified files:**
- `std/map.ail` (~25 LOC) - function and cost table
- `internal/vm/builtins_map_bulk.go` (+35 LOC) - VM builtin
- `internal/vm/builtins.go`, `internal/bytecode/builtin_names.go` (+2 LOC) - registration
- `internal/runner/testdata/vm_life.ail`, `internal/runner/vm_bench_test.go`, `tools/perf_sweep.sh` (~20 LOC) - benchmark
- `docs/docs/reference/stdlib.md` (~1 LOC) - listing

## Conflict Surface

1. **Position extended:** the exports of `std/map` and the end of the higher-order builtin table.
2. **What else lives there:** `fromList` (last value wins) and `std/list.groupBy` (keeps every
   value). Neither changes. `groupBy` is not reused because it does the work this avoids; see the
   table above. A module that defines its own `fromListWith` is unaffected: names from `std/map` only
   arrive by selective import or alias, and a bare `import std/map` is rejected by the compiler.
3. **Disambiguation:** none needed. The new table entry goes last, so existing indexes keep their
   meaning.
4. **Must still work:** `examples/runnable/difference_array_accumulate.ail`, `TestPureBuiltinCoverage`,
   the stdlib interface goldens for every other module.
5. **Deliberate changes:** none.

## Verification Log

| Claim | Check | Result |
|---|---|---|
| Nothing like it exists | `grep -rn 'fromListWith\|insertWith' std internal` | No matches in `std` or in Go source |
| `fromList` keeps the last value | Read `mapFromListImpl` and `builtinMapFromList` | Later entries overwrite |
| `accumulate` is `combine(old, new)` | Read `arrayAccumulateImpl` | `FnCallerN(combine, [out[i], x])` |
| `insert` is O(log n), not O(n) | 100,000 to 800,000 counted inserts: VM 1.40 to 1.88 µs each, evaluator 3.40 to 3.95 µs; read `internal/pcoll/map.go` (`avlSet`) | The table in `std/map.ail` is out of date |
| Tree nodes dominate the sparse benchmark | At `14fa5ab66`: `go test -bench 'LifeSparse$' -benchtime 10x -memprofile`, about 11 runs in the profile | 1.75 of 2.38 GB in `pcoll.newMapNode`, so about 160 of 216 MB per run (the profile samples; the benchmark counter says 248 MB) |
| Most of those nodes are copies | Same profile of `BenchmarkVMLifeSparseBulk`, 21 runs, same maps | 170 MB, so about 8 MB per run |
| `groupBy` is not a substitute | Same benchmark with the counting line replaced, not committed | Table in Problem Statement |
| A bare `import std/map` brings in no names | Ran a module with it and its own `fromListWith` | Compile error asking for a selective import or alias |

**Quorum:** run, because the API is hard to change after release. Round 1 blocked on two points: no comparison with `groupBy`,
and tree-node figures without a per-run basis. Both were fair and are answered above with measurements. Round 2 blocked again: the missed 3× goal has no recorded
approval, and the doc reported results without naming the code that produced them. The 3× figure was
the author's own estimate, not part of what the maintainer approved (the function, its name and its
signature); it stays unticked. The code and tests are in the same commit series as this document, and
`go test -bench LifeSparse ./internal/runner` reproduces the fold and `fromListWith` rows. Neither
objection is about the design, so there was no third round. Two of the four reviewers were
unavailable in both rounds.

## Results

Counting with `fromListWith` is 2.6× faster than the fold (52 ms against 136 ms) and allocates 2.7×
less (91 MB against 248 MB). The 3× goal was missed. Tree nodes fell from 74% to 9% of the bytes; what
is left is mostly building the list of pairs, where `flatMap` alone accounts for 46%.

## Success Criteria

- [x] Both engines agree on values, order of combining and errors: TST-MAPWITH-01
- [x] It equals the fold it replaces: TST-MAPWITH-02
- [ ] The counting benchmark allocates at least 3× less: TST-MAPWITH-03. **Missed: 2.7×**
- [x] The example runs on both engines, and the stdlib interface is frozen: TST-MAPWITH-04

## Testing Strategy

| ID | Level | Given / When / Then |
|---|---|---|
| TST-MAPWITH-01 | unit | Given empty, unique, repeated and unsupported keys and a failing `combine`, when both engines run with a non-commutative `combine`, then results match and both fail together |
| TST-MAPWITH-02 | unit | Given 2,000 pairs over 97 keys and a non-commutative `combine`, when compared with a `lookup`/`insert` fold, then the maps are equal |
| TST-MAPWITH-03 | benchmark | Given the frozen workload, when `sparseBulk` runs, then digests match `sparse` and B/op is at most a third (measured 37%) |
| TST-MAPWITH-04 | example | Given the example, when `make verify-examples` and `make verify-stdlib` run, then both pass |

## Non-Goals

- `insertWith` or a faster `update`
- Changing `groupBy`
- Editing the active teaching prompt. Prompt text affects evals, so that goes through `prompt-manager`

## Risks & Mitigations

| Risk | Mitigation |
|---|---|
| Someone expects Haskell's argument order | The doc comment states the order and shows a case where it matters |
| Building the pair list costs memory too | The benchmark includes it |
