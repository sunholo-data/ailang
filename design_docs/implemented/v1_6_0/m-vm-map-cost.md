# M-VM-MAP-COST: cheaper map inserts and bulk builds

**Status**: Implemented (2026-12-23)
**Target**: v1.6.0
**Priority**: P2
**Estimated**: 1 to 2 days
**Dependencies**: None. Gains a little from [M-VM-COMPACT-VALUES](m-vm-compact-values.md)
**Planner-Lane**: codex-ok

## Implementation Report

Phase 1 built as designed: `internal/pcoll/from_entries.go`, and map nodes that point to their entry.
Conversion between the engines builds its maps the same way.

`map_insert` went from 0.82 s and 565 MB to 0.53 s and 326 MB (1.5×, 42% less memory), `map_bulk` from
0.46 s to 0.18 s (2.5×). `map_count` and `map_lookup` are faster too. An insert into 100,000 entries
allocates 928 bytes. Tests: `internal/pcoll/from_entries_test.go` and `internal/vm/map_cost_test.go`.

Phase 2: the active teaching prompt, v0.16.21, is not frozen, so it was corrected in place. Its cost
table was wrong in two more places, both measured on both engines: sets were called O(n) to insert
into, and `x :: xs` was said to copy the list. `std/set.ail` had the same outdated costs.

## Problem Statement

Maps are the VM's weakest area against Python:

| Program | AILANG | Python | Ratio |
|---|---|---|---|
| 600,000 inserts, one at a time | 0.87 s, 482 MB | 0.13 s, 94 MB | 6.7× |
| Counting 300,000 items in 5,000 keys | 0.32 s | 0.05 s | 6.2× |
| `M.fromList` of 600,000 pairs | 0.41 s | 0.11 s | 3.7× |
| 1,000,000 lookups | 0.88 s | 0.44 s | 2.0× |

A map never changes, so an insert copies the path from the root: about 20 tree nodes at this size. On
the VM each node holds the whole key and value, two 40-byte values, so each copy is about 128 bytes.
Those copies are 90% of all bytes allocated. The evaluator already stores a pointer there.

`M.fromList` builds a Go hash map, reads its keys back, sorts them, and looks each one up again.

## Goals

**Primary goal:** copying a node no longer copies the key and value, and a bulk build sorts once.

**Success metrics:**

- `bench/lang_compare/map_insert.ail` at least 1.5× faster with 25% less peak memory. The trial gave
  1.7× and 28%, including the smaller value.
- `bench/lang_compare/map_bulk.ail` at least 1.8× faster. The trial gave 2.1×.
- `map_count` and `map_lookup` no slower. The trial gave 1.4× and 1.2×.

Numbers are the best CPU time of three runs on an M4 Max, start-up included, from
`bench/lang_compare/compare.py` or the same programs run directly. The trial code is
[vm-performance-trial.patch](evidence/vm-performance-trial.patch), against `dd782ebbd`. It holds all
four changes and is a reference, not something to merge.

## Axiom Compliance

| Axiom | Score | Justification |
|---|---|---|
| A1: Determinism | 0 | Same values, same order, same errors |
| A2: Replayability | 0 | Traces come from calls and effects, which do not change |
| A3, A4: Effects, Authority | 0 | Not touched |
| A5: Verification | 0 | Not touched; Z3 works on Core, not on bytecode |
| A6: Concurrency | 0 | Values stay immutable once shared |
| A7: Machines First | +1 | Counting and grouping, which models write constantly, cost less |
| A8: Minimal Syntax | 0 | None |
| A9: Cost Visibility | +1 | The prompt states the real cost of an insert |
| A10: Composability | 0 | None |
| A11: Structured Failure | 0 | Error text unchanged |
| A12: System Boundary | 0 | None |

**Net score: +2**, no −1. Proceed.

## High-Impact Decisions

| Decision | Why High Impact | Chosen By | Deadline | Change Cost |
|---|---|---|---|---|
| Keep the sorted tree | `keys`, `toList` and printing are in key order by contract, and both engines share the tree | agent | design | high |
| No changing a map in place, in this change | It needs a proof that nobody else holds the map | agent | design | low |

## Solution Design

1. **Pointer in the node.** The VM's map holds `*MapEntry`, as the evaluator's does. A node copy is then
   about 48 bytes, and the entry is allocated once.
2. **Sorted build.** `pcoll.FromEntries` takes the pairs in order, sorts them by key keeping order
   among equal keys, keeps the last of each, and builds the balanced tree. `M.fromList` uses it on both
   engines. `fromListWith` keeps its hash map, because it must combine values as it goes.

The pointer alone makes bulk builds about 12% slower, so both parts ship together.

**In place, later.** In `go(i - 1, M.insert(m, k, v))` nobody else can see the old map, so it could be
changed directly. An unsafe trial did that and took a further 2.2× off the time and half the memory.
Doing it safely means knowing that no other register, closure or structure holds the map. That is
worth a design of its own if a real program needs it. Until then the documented advice stands: build
with `fromList` or `fromListWith`.

### Phases

- [x] **Phase 1:** both parts, with tests.
- [x] **Phase 2:** correct the teaching prompt. It says `insert` copies the whole map, O(n), and that
      `lookup` is O(1). Both are O(log n) since maps became trees, as `std/map.ail` already says. The
      advice to build in one pass stays right. Change it through the prompt-manager skill.

### Files to Modify/Create

**New files:**
- `internal/pcoll/from_entries.go` (~50 LOC) - the sorted build
- `internal/pcoll/from_entries_test.go` (~80 LOC) - against the old build

**Modified files:**
- `internal/bytecode/value_map.go` (~40 LOC) - pointer entries
- `internal/vm/builtins_map_bulk.go` (~15 LOC) - collect pairs
- `internal/builtins/map.go` (~15 LOC) - the same on the evaluator
- `internal/vm/convert_map.go` (~10 LOC) - build entries once
- `prompts/` (~4 lines, a new version) - the cost of `insert` and `lookup`

## Conflict Surface

1. **Position extended:** the VM's map node, and how `fromList` builds.
2. **What else lives there:** the evaluator's maps share `internal/pcoll`. Maps also cross between
   engines, and XML attributes are maps.
3. **Disambiguation:** none needed. There is one node type and one new way to build.
4. **Must still work:** `internal/vm/list_map_perf_test.go`, the map-key golden test in `internal/vm`,
   `examples/runnable` programs using `std/map`, and equality with NaN values.
5. **Deliberate changes:** speed and memory only. With a duplicate key in `fromList`, the last still
   wins.

## Verification Log

| Claim | Check | Result |
|---|---|---|
| Node copies are 90% of bytes | `-memprofile` on 600,000 inserts | `newMapNode` 1,399 of 1,547 MB |
| The evaluator stores a pointer, the VM does not | Read `internal/eval/value.go:292` and `internal/bytecode/value_map.go` | `Map[*MapEntry]` and `Map[MapEntry]` |
| `fromList` uses a hash map, then sorts | Read `builtinMapFromList` and `pcoll.FromGoMap` | Confirmed |
| The last duplicate wins today | Same | `entries[k] = …` in list order |
| The prompt overstates the cost | Read the active prompt, lines 230, 776 and 2269, and `internal/pcoll/map.go` | "`insert`/`remove` copy the whole map (O(n))"; the code copies one path |
| Entries are never changed after creation | `grep 'MapEntry'` in `internal`, read each use | Only built and read |
| The trial keeps behaviour | `go test ./internal/vm ./internal/pcoll` | Pass |
| Garbage collection settings are not the answer | `GOGC` 100 to 800 on the insert program | Wall time 0.49 to 0.57 s after the first run, at every setting; the run command already raises it to 500 |

**Quorum:** not run. None of the four triggers applies: no human decision, no overridden shared
machinery, no cost or banked-data schema, and every premise was checked in this repository.

## Success Criteria

- [x] Insert and bulk targets met, count and lookup no slower: TST-MAPCOST-01
- [x] An insert allocates less than half of today's bytes: TST-MAPCOST-02
- [x] The new build equals the old one: TST-MAPCOST-03
- [x] Older versions of a map are unaffected by inserts: TST-MAPCOST-04

## Testing Strategy

| ID | Level | Given / When / Then |
|---|---|---|
| TST-MAPCOST-01 | benchmark | Given the four map programs in `bench/lang_compare`, when old and new builds alternate, then the targets above hold |
| TST-MAPCOST-02 | unit | Given a map of 100,000 entries, when 1,000 keys are inserted, then bytes allocated are under half of the figure measured before the change |
| TST-MAPCOST-03 | property | Given random pairs with duplicates, when built both ways, then keys, values, order and size match |
| TST-MAPCOST-04 | property | Given a random run of inserts and removals on both engines, when every intermediate map is kept and printed at the end, then the engines match |

## Non-Goals

- Changing maps in place
- A hash-based map without key order. Lookups might gain, but that has not been measured

## Risks & Mitigations

| Risk | Mitigation |
|---|---|
| One more pointer to follow slows lookups | The trial's lookups were faster; TST-MAPCOST-01 checks |
