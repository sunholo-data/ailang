# M-VM-FAST-MAPS: maps and sets near the speed of Python's dict

**Status**: Planned
**Target**: v1.7.0
**Priority**: P1
**Estimated**: 4 to 6 agent-days in two phases
**Dependencies**: None. Builds on [M-VM-MAP-COST](../../implemented/v1_6_0/m-vm-map-cost.md)
**Planner-Lane**: opus-required for Phase 1, codex-ok for Phase 2

## Changed since D1 and D2 were accepted

The first review found a real mistake, and looking further found more. Under the old rules some programs copied the
whole table on every update: up to 36 times slower than today at 20,000 entries, and worse on larger maps. The rules
are now changed, proved and measured. The gains did not shrink, and they now include the lock.

**The pause is not what Mark accepted.** He accepted one pause of about 30 ms per table. At 200,000 string keys:

| What the program does | Longest single step |
|---|---|
| Grows the map, or replaces every value once. Each needs a copy of the table | 2 ms |
| Changes an old version for the first time (the accepted case) | 26 to 30 ms |
| Reads a version 190,000 changes old, the first time | 46 to 60 ms |
| Does the same with a second such version | 113 to 117 ms |
| Goes on without looking back after such a pause, and gets a table again | 21 ms |

The pauses can also come back. On average they cost a constant for each update, so they cannot make a program slow,
but there is no "only once". **The longest one and the repetition need a new yes from Mark: D3 below.**
A search that branches at every step is now 8% slower than today, not 10%. The worst pattern found is 1.6 times
slower than today (2.3 in a noisier run): a map of 8 entries that is changed 20,000 times from the same old version.

## Problem Statement

We want nobody to reject AILANG because it is slow. The bar is "no slower than Python", and maps are the largest gap.
CPU seconds and peak memory, best of nine runs, start-up included (0.016 s for AILANG, 0.015 s for Python):

| Program | AILANG today | Python 3.14 | Ratio |
|---|---|---|---|
| `map_count`: 300,000 counts into 5,000 int keys | 0.228 s, 60 MB | 0.049 s, 15 MB | 4.7 |
| `map_strcount`: the same with string keys | 0.244 s, 62 MB | 0.069 s, 16 MB | 3.5 |
| `map_insert`: 600,000 inserts | 0.458 s, 325 MB | 0.113 s, 94 MB | 4.1 |
| `map_bulk`: `fromList` of 600,000 pairs | 0.152 s, 227 MB | 0.099 s, 137 MB | 1.5 |
| `map_lookup`: 1,000,000 lookups in 200,000 keys | 0.589 s, 207 MB | 0.342 s, 46 MB | 1.7 |
| `map_tuple`: a `Set[(int, int)]` as a visited set | 0.274 s, 132 MB | 0.063 s, 29 MB | 4.3 |
| `map_small`: 100,000 maps of 3 to 6 string keys | 0.195 s, 56 MB | 0.044 s, 15 MB | 4.4 |

**Where the time goes today.** Nanoseconds for one operation on a map of 5,000 entries, except the last column:

| Step | int key | string key | tuple key | string, 6 entries | string, 200,000 entries |
|---|---|---|---|---|---|
| Build the canonical string key | 33 | 34 | 119 | 30 | 80 |
| Walk the tree, comparing strings | 89 | 89 | 102 | 9 | 494 |
| Make the `Option` | 39 | 45 | 41 | 42 | 64 |
| **`lookup`, all of it** | **161** | **168** | **262** | **81** | **638** |
| Copy the path, collection included | 315 | 330 | 331 | 109 | 600 |
| **`insert` over an existing key, all of it** | **437** | **453** | **552** | **148** | **1174** |

One count is a lookup and an insert, about 600 ns. Half of it copies the path from the root. Then come the two walks,
the two keys, and the `Option`. A call to a std function adds about 10 ns. In a run of 9 million counts, marking for
the collector takes 11% of CPU time. On a large map most of a lookup is waiting for memory, one node after another.

## Goals

**Primary goal:** the map programs, small maps apart, run within 1.8 times Python's CPU time, and lookup and bulk
builds come close to it. As AILANG over Python:

| | lookup | bulk | insert | tuple | strcount | count | small |
|---|---|---|---|---|---|---|---|
| Today | 1.7 | 1.5 | 4.1 | 4.3 | 3.5 | 4.7 | 4.4 |
| First trial, old rules, no lock | 1.10 | 1.26 | 1.42 | 1.43 | 1.55 | 1.73 | 3.23 |
| New rules, with the lock, busier machine | 1.06 | 1.11 | 1.20 | 1.32 | 1.53 | 1.75 | 3.47 |
| **Target** | 1.15 | 1.3 | 1.45 | 1.45 | 1.6 | 1.8 | 3.5 |

The targets are the worse of the two measurements, rounded up. They need only what is specified here.
No map program, including the two that use old versions, gets more than 15% slower than today.

## What was measured

In the first trial all options ran as one binary with a switch, alternating, each with its own compile cache. CPU
seconds, best of nine. F, G and H are not in this plan:

| Option | count | insert | bulk | lookup | tuple | small | branch |
|---|---|---|---|---|---|---|---|
| Today: AVL tree, string keys | 0.228 | 0.458 | 0.152 | 0.589 | 0.274 | 0.195 | 0.104 |
| A. Same tree, cheaper key encoding | 0.228 | 0.449 | 0.152 | 0.583 | 0.280 | 0.207 | 0.103 |
| B. Same tree, keys compared as values | 0.211 | 0.390 | 0.157 | 0.709 | 0.255 | 0.188 | 0.096 |
| C. B-tree, 15 entries a node, as B | 0.223 | 0.395 | 0.338* | 0.884* | 0.280 | 0.182 | 0.097 |
| D. Hash trie, sorted when walked | 0.178 | 0.645 | 0.471* | 0.691* | 0.173 | 0.186 | 0.087 |
| **E. Shared hash table (recommended)** | 0.085 | 0.161 | 0.125 | 0.377 | 0.090 | 0.142 | 0.114 |
| F. E, and std calls without a frame | 0.079 | 0.148 | 0.122 | 0.380 | 0.092 | 0.134 | 0.115 |
| G. F, and `Some` in one allocation | 0.076 | 0.152 | 0.120 | 0.344 | 0.093 | 0.128 | 0.114 |
| H. G, and no `Option` before a match | 0.068 | 0.152 | 0.128 | 0.322 | 0.093 | 0.128 | 0.115 |
| Python | 0.049 | 0.113 | 0.099 | 0.342 | 0.063 | 0.044 | 0.059 |

\* C and D built their maps one insert at a time in this trial. A bulk build would help both. `branch` is a search
that uses each set twice, so old versions stay in use.

- **The keys are not the main cost.** A and B gain 0 to 15%. A direct comparison also loses on lookup in a large map,
  because the node no longer holds the key text and each step reads one object more.
- **Wider nodes move the cost, they do not remove it.** C and D still copy 640 to 940 bytes for each insert. Any
  structure that copies a path stays 3 to 5 times slower than Python here.
- **D pays when walked.** `keys` on 5,000 ints took 674 µs, against 125 µs for the tree, since it sorts each time.
  [M-PERSISTENT-COLLECTIONS](../v0_55_0/m-persistent-collections.md) planned a hash trie. It would miss the target.
- **Not copying is what counts.** E makes an insert over an existing key 7 times faster (60 ns against 437) and a
  lookup in the map itself 7 times faster (17 ns against 122). With the lock they are 76 and 21 ns on a busier machine.
- **Garbage collector settings** only trade: `map_insert` ranges from 0.42 s with 737 MB to 0.71 s with 254 MB. The
  run command already sets a fair middle.

**One owner, changed in place.** An unsafe version that always changed the map took 0.061 s for count, 0.145 for
insert and 0.121 for small, against 0.076, 0.164 and 0.133 for G. So perfect knowledge of ownership is worth 10 to 20%
more than G, and it still does not reach Python. It also printed a wrong answer for `map_iter`. The VM cannot know
today that a map has one owner: values are copied without a count. E does not need to know.

**The new rules against the first trial**, in one later session at load 15 to 30, which slows every arm. CPU seconds,
best of nine. The new rules include the lock:

| | count | insert | bulk | lookup | tuple | small | branch | zeros | big string | at the limit |
|---|---|---|---|---|---|---|---|---|---|---|
| Today | 0.267 | 0.539 | 0.187 | 0.976 | 0.322 | 0.218 | 0.113 | 0.034 | 0.050 | 0.043 |
| E, old rules | 0.104 | 0.234 | 0.131 | 0.730 | 0.110 | 0.159 | 0.127 | **1.228** | **1.105** | **1.433** |
| **E, new rules** | 0.102 | 0.209 | 0.128 | 0.652 | 0.101 | 0.167 | 0.119 | 0.035 | 0.052 | 0.038 |

The last three are attacks on a map of 20,000 entries. `zeros` inserts `0.0` and `-0.0` in turn: equal keys that print
apart. `big string` replaces one 1 MB string again and again. `at the limit` replaces every value once and then keeps
changing that same version. The review found the first two.

## Solution Design

A run of versions shares one hash table. The newest version owns it and may change it. An older version remembers what
the next one replaced, so it can still give its own answers. This is a known method for persistent arrays (Baker,
1978). It suits the common case, where a program carries one map forward and never looks back, and it stays correct
when a program does. The user sees no change.

**The table.** Entries lie in one array in the order they were added, like Python's dict, next to an index of slot
numbers. Up to 8 entries there is no index and a search scans. A key keeps its slot.

**A version** is a small object: the table, its size, how many slots it can see, and how many replacements had
happened.
- **Adding a key** appends a slot. Older versions see fewer slots, so nothing needs to be saved.
- **Replacing or removing** saves the old value in the version that is left behind, which then points to the newer
  one. If nobody holds that version, both are garbage at once.

**Reading an old version** finds the slot, then looks through at most 8 newer versions for a saved value.

**A table never grows.** The newest version moves to a new table, by copying its live entries, when:
1. the table is full (the new one has room for 1.5 to 2 times the entries), or
2. it saw as many replacements and removals as it has entries, and at least 32, or
3. it saved more than 8 MB of text, bytes and arrays, and saw replacements for at least a quarter of its slots.

The old table is then **closed**: nobody changes it again.

**A version gets today's tree instead** when:
1. an old version, or the last one of a closed table, is changed. A version of at most 8 entries with at most 8 newer
   changes copies them to a new table instead;
2. an old version is read or walked and is more than 8 changes behind;
3. rule 3 above fires too early to pay for a copy;
4. an insert has an equal key that prints apart, `0.0` over `-0.0`, also inside a tuple, record or constructor.

The first time an old version of a table needs a tree, only that version leaves, and the newest keeps its speed. The
second time, that version, all newer ones and the newest get trees that share their nodes.

**A tree becomes a table again** after more updates in a row than it has entries, and at least 64, where each update
uses the version the one before made and no version is changed twice.

**Why time is bounded.** Say a table has `s` slots.
- Each table is copied at most once, since a copy closes it. It is left by a single old version at most once. It is
  given up at most once. Each version gets a tree at most once. So all work on one table is at most a constant times
  `s` plus the updates made in it, times the `log s` that a tree and a sort always cost.
- Every table is paid for. One made by `fromList` is paid by its list. One made because the last was full or worn out
  is paid by at least `s/4` updates in the last one. There is one exception: a table with no spare room can fill at
  once, but then its successor has room, so this only doubles the cost. One made from a tree is paid by its run of
  updates. Each version has one first child, so no two runs share an update. A small copy moves about 40 slots at most.
- A read or a walk of a version looks at a constant number of changes per slot. The table is at most about twice as
  long as any version in it, plus 32, so walking a small old version of a large map is cheap too.

So a program with `u` updates on maps built from `b` entries does `O((u + b) log n)` work, as with today's tree.
TST-FASTMAP-14 counts the entries moved. In eleven attacks the most was 4 for each update, and 20 for maps under 32
entries. In time, the worst of 21 attack programs was 1.6 times slower than today, and 2.3 in a noisier run.

**Why memory is bounded.** An old version that is still held keeps its table and the newer versions in it alive. A
table is at most about twice as long as any version in it, so this is a constant times the size of the held version,
plus at most 8 MB of replaced text and one value. It does not count large values added later or nested values: see Risks.

**Order.** `keys`, `values`, `toList`, `show` stay in canonical order. The table sorts its slots when first walked and
keeps the result. Later walks sort only the new keys and merge them. The sort compares values directly and must give
exactly the order of the canonical strings:

- ints sort as decimal text: `-1, -10, -2, 0, 1, 10, 2`. Two ints compare by sign, then by their digits filled up with
  zeros to 19 places, then by length.
- floats sort as numbers, with `-0.0` equal to `0.0`.
- strings sort by bytes. Tuples, records and constructors sort part by part.

Most comparisons use the first 8 bytes of the order, stored next to the slot number. Without this, "build, then walk"
was 1.3 times slower than today for 200,000 strings. With it, the two are equal.
The hash seed is random in each process, which also stops collisions made on purpose. No order may ever depend on it.

**One lock per table, from the start.** Today one goroutine runs a VM and maps do not cross between VMs. But
[M-VM-SINGLE-ENGINE](m-vm-single-engine.md) will share top-level values between requests. With option G,
the lock added 6% to lookup (0.344 to 0.365 s) and 3% to count. All numbers for the new rules include it.
- A version holds its table and its tree in two atomic pointers. A reader loads the table, locks it, and checks that
  the version still points to it. A version that gets a tree stores the tree first, then clears the table.
- No callback runs under the lock. `keys`, `values` and `toList` copy inside it. `show`, equality and conversion visit a
  copy, since a map may hold an older version of itself. No code holds two locks.
- A map in a shared top-level value should get its tree when the program is loaded. Trees need no lock.

**The evaluator** does not change. It keeps `internal/pcoll`, whose canonical strings stay the definition of order and
equality. The VM falls back to the same tree, so `internal/pcoll` stays in the product when the evaluator becomes
test-only. Maps still convert when they cross between the engines.

### Phases

- [ ] **Phase 1: the table (3 to 5 days).** `Map` and `Set` on the VM, with the rules and the lock above.
- [ ] **Phase 2: docs and measurements (1 day).** Cost notes in `std/map.ail` and `std/set.ail`, the prompt through
      the prompt-manager skill, the new programs in `bench/lang_compare`, and its README.

**Taken out: calls without a frame, `Some` in one allocation, no `Option` before a match** (options F, G and H). They
gain 5 to 20% more, and no target needs them. They change the compiler for every std function, not only for maps, so
they need a design of their own. What that design must settle, from reading the code:
- An error takes its function name and line from the running frame (`errAt` in `internal/vm/diagnostics.go`). A call
  without a frame needs a table from instruction to std function and line, also in the disassembler.
- `ADTObj` now holds a type pointer and is kept to 40 bytes on purpose (`internal/bytecode/adt_type.go`). `Some` with
  its field inside must keep `Fields` a normal slice, since many readers use it.
- `internal/bytecode/compiler/switch.go` does not know whether a match is the only reader of its value. The no-match
  error reads the value once more. An `Option` can be skipped only when both are handled.

### Files to Modify/Create

**New files:**
- `internal/bytecode/map_table.go` (~450 LOC) - the table, versions, the rules above, the lock
- `internal/bytecode/map_key_order.go` (~250 LOC) - hash, equality and order of keys as values
- `internal/bytecode/map_table_test.go` (~350 LOC) - the model, order, bound and sharing tests

**Modified files:**
- `internal/bytecode/value_map.go` (~120 LOC) - `MapObj` on the table; `Walk` and a builder; drop `GetCanonical`
- `internal/vm/builtins_map_bulk.go` (~40 LOC) - `fromList`, `fromListWith`, `keys`, `values` and `toList`
- `internal/vm/convert_map.go` (~20 LOC) - crossing between the engines
- `internal/vm/builtins_xml_walk.go` (~10 LOC) - builds attribute maps through the builder
- `internal/vm/vm_arith.go` (~10 LOC) - map equality without canonical strings
- `internal/vm/map_cost_test.go` (~60 LOC) - new allocation limits

`internal/vm/builtins_map.go`, the compiler and the instruction set do not change.

## High-Impact Decisions

| Decision | Why High Impact | Chosen By | Deadline | Change Cost |
|---|---|---|---|---|
| D1: accept one pause of O(n) when an old version of a large map is changed | About 30 ms at 200,000 entries. "Once" was wrong: see D3 | human: accepted, Mark, 2026-12-24 | design | medium |
| D2: a shared table, not a hash trie | Every map in every program uses it | human: accepted, Mark, 2026-12-24 | design | high |
| D3: the pause can repeat, and be longer in two rare cases | Up to about 115 ms at 200,000 entries; never more than a constant per update on average | **human: open** | before Phase 1 | medium |
| Key order stays as it is, ints as text included | Output of existing programs | agent, already settled | design | high |
| One lock per table from Phase 1 | Adding it after the server moves means shipping a race first | agent | design | low |
| A tree may become a table again | Without it a large map that starts from a shared one stays at today's speed; with it the pause can repeat | agent, confirm with D3 | before Phase 1 | low |
| No ownership analysis | It is the only way further down, for 10 to 20% | agent | design | medium |

**Design freeze:**
- [x] D1: the pause is acceptable (2026-12-24)
- [x] D2: the shared table (2026-12-24)
- [ ] D3: the pause as it really is

**If D3 is no:** drop the way back from tree to table. That removes the repetition and the 21 ms, and the 115 ms stay
possible once per table. They are the work today's tree would have done during the updates, moved to one moment.

**Deferred, agent may choose by measurement:** the limits 8, 32 and 8 MB; building the tree straight from the sorted
slots to shorten the pause; `update` as one built-in. It would save one
search, 17 to 42 ns by the step costs.

## Conflict Surface

1. **What is extended:** the VM's map value and its map built-ins.
2. **What else lives there:** `Set`, a constructor around a map; XML attribute maps; map equality with NaN values and
   with functions inside, which is an error; `fromListWith`, whose callback may fail or use other maps; conversion to
   the evaluator.
3. **How they are told apart:** by the version object. It answers from a table or from a tree. Every reader goes through
   its methods, so no caller can see which.
4. **Must still work:** `examples/runnable/map_tuple_record_keys.ail`, `examples/runnable/visited_set_bfs.ail`,
   `examples/runnable/cycle_detection_visited_set.ail`, the tests in `internal/vm/map_parity_test.go`,
   `internal/vm/map_structured_keys_test.go`, `internal/vm/set_parity_test.go` and
   `internal/vm/mapkey_cross_engine_test.go`. The three examples print the same with the trial.
5. **Easy to get wrong:** inserting `-0.0` over `0.0` replaces the key that is printed, so such an insert
   gives the map a tree. A key of the wrong kind is an error on every operation, with today's text.
6. **Deliberate changes:** speed and memory. Error text does not change.

## Axiom Compliance

| Axiom | Score | Justification |
|---|---|---|
| A1: Determinism | 0 | Same values and order. The random hash seed is never visible, TST-FASTMAP-03 |
| A6: Concurrency | 0 | Versions stay values; the lock keeps shared ones safe |
| A7: Machines First | +1 | Counting, grouping and visited sets are what models write |
| A8: Minimal Syntax | +1 | No new API such as a mutable builder is needed |
| A9: Cost Visibility | 0 | A constant number of moved entries per update on average, proved above and counted by TST-FASTMAP-14. One step can still cost O(n), and the code does not show which. The module's cost notes say so |
| A2, A3, A4, A5, A10, A11, A12 | 0 | Not touched. Z3 works on Core, not on map objects |

**Net score: +2**, no −1. Proceed.

## Verification Log

Measured on `443233918`, 2026-12-24, Go 1.26, M4 Max, load 12 to 30. The trial is
[fast-maps-trial.patch](evidence/fast-maps-trial.patch): option E with the new rules, the lock, the tests and the
attack benchmark. It is not for merging, and builds at that commit. Code claims were read on dev at `18dcf63d3`.
The options table is from the first trial, whose code this patch replaces.

| Claim | Check | Result |
|---|---|---|
| Int keys sort as text, negatives too | `ailang check`, then `run` on both engines, `M.keys` of 1, -1, -10, 10, 2, -2, 0 | `[-1, -10, -2, 0, 1, 10, 2]` on both and with the trial |
| Floats sort as numbers, zeros are one key | The same program | `[-10.0, -1.0, 0.0, 1.5, 2.0, 10.0]` |
| Direct order equals canonical order | `TestTrialKeyOrder`: 2 million random pairs of all kinds, extreme ints and floats, strings with NUL bytes | No difference |
| Old versions stay valid, under the new rules | `TestTrialModel`: 2,000 runs of 400 steps from random versions, both zeros included, against a Go map | Pass |
| The old rules had no bound | Three attack programs, 5,000 to 40,000 updates | 1.1 to 1.4 s, today 0.03 to 0.05 s |
| The new rules have one | `TestTrialWorkIsBounded`: eleven attacks, entries moved for each update | 1 to 4, and 3 to 20 on maps under 32 entries |
| No attack is far slower than today | `BenchmarkAttack` on both trees, 21 cases, best of 4 | 0.16 to 1.17 times today; 1.3 to 1.6 for maps of 2 to 8 entries always changed from one version |
| Keeping 64 versions and changing them at random | `adv_turn`, 100,000 updates | 0.186 s, as today |
| The length of each pause | `TestTrialPauses`, 200,000 string keys, best of 5, two sessions | The table at the top |
| Versions can be shared | `TestTrialShared`: 8 goroutines read and change 301 versions, with `-race` | Pass, no race |
| The current tests hold | `go test ./internal/bytecode ./internal/vm ./internal/pcoll` with the trial | Pass. The full suite and `make vm-parity` were not run |
| Time per step today | `BenchmarkTrial` on both trees, CPU profiles of the programs | The table under Problem Statement |
| The collector settings only trade | `map_insert` under several `GOGC` values; `ailang run` sets 500 in `cmd/ailang/main_run_exec.go` | 0.42 s with 737 MB to 0.71 s with 254 MB |
| The unsafe in-place version is wrong | `map_iter` | 379665, where Python and every other option print 291496 |
| The lock costs a little | Option G with and without a mutex, first trial | 0.078 against 0.076 s count, 0.365 against 0.344 s lookup |
| Keeping 20,000 versions and changing each | `map_hist` | 0.050 s, as today. Python, copying dicts: 1.3 s and 3 GB |
| Large values replaced while the first version is held | `map_hold`, 64 KB strings | 0.129 s and 172 MB, today 0.152 s and 110 MB |
| `-0.0` replaces a `0.0` key | `M.insert` with both zeros | `[-0.0]` on both engines and with the trial |
| Errors take their place from the frame | `errAt` in `internal/vm/diagnostics.go`, read on dev | The frame's function name and line table |
| No other program is slower | `queens`, which uses no map | 2.73 s on both |
| Sizes | `unsafe.Sizeof` in the trial | A version is 88 bytes, a slot 72 |
| Maps do not cross VMs today | `NewVM` is called in `internal/runner/vm.go` and `internal/testing/bytecode_engine.go`; no `go` statement in `internal/vm` | Confirmed |

**Quorum:** round 1 blocked, 2026-12-24. codex: the bound on time was false. It was right, and this version replaces
the rules. gemini: options F to H were not specified. They are taken out. Two reviewers were absent.

## Testing Strategy

| ID | Level | Given / When / Then |
|---|---|---|
| TST-FASTMAP-01 | property | Given random inserts and removals from random versions, with int, string, float, tuple, record and constructor keys, when any version is read or walked at any time, then it equals a plain model |
| TST-FASTMAP-02 | property | Given random pairs of keys of every kind, when compared directly, then the order and equality are those of their canonical strings, and equal keys hash alike |
| TST-FASTMAP-03 | integration | Given one program that prints `keys`, `toList` and `show`, when run in 20 processes and on the evaluator, then every output is the same |
| TST-FASTMAP-04 | unit | Given 5,000 entries, when 10,000 values are replaced in a row, then at most 250 bytes are allocated for each |
| TST-FASTMAP-05 | unit | Given a lookup of a present and of an absent key, then the map allocates nothing |
| TST-FASTMAP-06 | unit | Given a map of 5,000 entries whose first version is held, when 100,000 values are replaced, then live memory stays under 4 times the table |
| TST-FASTMAP-07 | unit | Given the same with 1 MB strings as values, then at most 16 MB more than the live values is kept |
| TST-FASTMAP-08 | unit | Given one old version that is changed 1,000 times, then it gets a tree once, and the newest version still has its table |
| TST-FASTMAP-09 | integration | Given goroutines that read and change versions of one table under the race detector, then there is no race and each result is right |
| TST-FASTMAP-10 | integration | Given keys that are functions, lists or NaN, when used in every operation on both engines, then the message is the same as today, on both engines |
| TST-FASTMAP-11 | integration | Given an error inside a map function, then the message and trace are those of today |
| TST-FASTMAP-13 | benchmark | Given `bench/lang_compare`, when old and new alternate, then the targets hold and no other program is over 3% slower |
| TST-FASTMAP-14 | unit | Given each attack of the trial (both zeros in turn, one large string, one base changed again and again, the version at each limit changed again and again, all versions kept and changed or read in turn, a branch each time there is a table again, new keys in and old keys out, a map emptied and then branched), when `k` updates run on `n` entries, then at most `5(n + k)` entries are moved, or 80 for each update of a map under 32 entries |
| TST-FASTMAP-15 | property | Given both zeros as keys, alone and inside tuples, when versions are changed at random, then each version prints its own keys, as on the evaluator |

Only TST-FASTMAP-13 looks at time, and it is not a CI gate.

## Success Criteria

- [ ] Same answers as the evaluator and the model, also when shared: TST-FASTMAP-01, -02, -03, -09, -10, -11, -15
- [ ] Allocation and memory limits: TST-FASTMAP-04 to -08
- [ ] The bound on moved entries: TST-FASTMAP-14
- [ ] The targets: TST-FASTMAP-13
- [ ] `make test`, `make vm-parity` and `make verify-examples` pass

## What stays slower than Python, and why

Parity is not reachable in every case for a map that is a value:
- **Inserting and counting, 1.2 to 1.8 times.** Each insert returns a new version, one object of 88 bytes.
  Python changes the dict and allocates nothing. Even the unsafe in-place version was behind.
- **Small maps, about 3.5 times.** `fromList` of a literal first builds tuples and a list, and the first few inserts
  each grow the array. Python has one instruction for each of these.
- **Memory, 1.3 to 4 times, start-up included.** A slot holds two 32-byte values, a hash and a flag: 72 bytes.
  A Python slot is 24 bytes and refers to shared objects.
- **Changing an old version of a large map** costs what it costs today, about 400 ns at 5,000 entries, plus the
  conversion. Python has no such operation. Its programs copy the dict, which is far slower.

## Risks & Mitigations

| Risk | Mitigation |
|---|---|
| A wrong answer from an old version: the logic is new and subtle | TST-FASTMAP-01 on random versions, which found a mistake in the trial. The tree stays as the fallback |
| A pause when an old version of a large map is changed or read | Paid for by the updates before it. In the module's cost notes. D3 |
| Maps with both `0.0` and `-0.0` as keys, or a few very large strings replaced often | They run on today's tree, at today's speed |
| Search programs that branch at every step gain nothing | `map_branch` was 5 to 8% slower than today under the new rules. The limit is 15% |
| Large values kept by a held old version | Nested lists, records and maps are not counted in the 8 MB, nor are values added after that version. Only their number is bounded. Today a held version keeps one old value, so this is a real increase |

**Non-goals:** a mutable map or builder in the language, ownership analysis in the VM, calls
without a frame, a cheaper `Option`, a change to key order, and faster maps on the evaluator.
