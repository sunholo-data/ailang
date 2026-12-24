# M-VM-FAST-MAPS: maps and sets near the speed of Python's dict

**Status**: Planned
**Target**: v1.7.0
**Priority**: P1
**Estimated**: 6 to 9 agent-days in four phases, each shippable alone
**Dependencies**: None. Builds on [M-VM-MAP-COST](../../implemented/v1_6_0/m-vm-map-cost.md)
**Planner-Lane**: opus-required for Phase 1, codex-ok for the others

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

**Primary goal:** each map program runs within 1.7 times Python's CPU time, and lookup and bulk builds come close to
it. Only lookup reaches the bar of "no slower". Small maps get faster but stay behind. As AILANG over Python:

| | lookup | bulk | insert | strcount | tuple | count | small |
|---|---|---|---|---|---|---|---|
| Today | 1.7 | 1.5 | 4.1 | 3.5 | 4.3 | 4.7 | 4.4 |
| **Target** | 1.15 | 1.3 | 1.4 | 1.6 | 1.6 | 1.7 | 3.2 |
| The trial reached | 1.0 to 1.1 | 1.2 | 1.3 | 1.4 | 1.5 | 1.6 | 2.9 |

No map program, including the two that use old versions, gets more than 15% slower than today.

## What was measured

All options ran as one binary with a switch, alternating, each with its own compile cache, since a shared cache added
20 ms to some of them. CPU seconds, best of nine:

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
  lookup in the map itself 7 times faster (17 ns against 122).
- F to H are worth 5 to 20% together, and only after E. On today's tree F and G gained nothing we could measure.
- **Garbage collector settings** only trade: `map_insert` ranges from 0.42 s with 737 MB to 0.71 s with 254 MB. The
  run command already sets a fair middle.

**One owner, changed in place.** An unsafe version that always changed the map gave the limit for this idea: 0.061 s
for count, 0.145 s for insert, 0.121 s for small, against 0.076, 0.164 and 0.133 for G in the same session. So perfect
knowledge of ownership is worth 10 to 20% more than G, and even that does not reach Python. It also printed a wrong
answer for `map_iter`, which reads a map after inserting into it. **The VM cannot know today that a map has one
owner.** Values are copied between registers, closures and structures without a count. It would need last-use analysis
in the compiler, plus a mark set by every instruction and built-in that copies a map. One missed copy is a silently
wrong answer. E needs none of it.

**`update` as one traversal** saves one search: 17 to 42 ns with E, about 10% of a count. On today's tree it would
save about 120 of 600 ns. This is calculated from the step costs, not built.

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
**When an old version is changed, or read from further away**, the table is given up. That version and the newer ones
on the chain get today's persistent tree. After that the program runs at today's speed. Up to 32 entries, a change
copies the entries instead. A tree gets a table again after as many inserts in a row as it has entries, with no
version used twice.

**Why time is bounded.** A table is given up once, and each version is converted once, so the cost is covered by the
inserts or the bulk build that made them. No pattern of use is worse than today by more than a constant factor. The
cost can still come at one moment: see Risks.

**Why memory is bounded.** An old version that is still held keeps the newer ones alive. So the table is copied after
as many replacements as it has entries (at least 32), or after 8 MB of replaced text, bytes and arrays. A chain never
grows past that. The copy also drops removed keys.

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

**One lock per table.** Today one goroutine runs a VM and maps do not cross between VMs. But
[M-VM-SINGLE-ENGINE](m-vm-single-engine.md) will share top-level values between requests. An uncontended lock cost
less than we could measure, so take it from the start. A map in a shared top-level value should get its tree when the
program is loaded: trees never change, so requests need no lock to read it.

**Calls and `Option`.** The compiler emits the built-in directly for a std function that only forwards its arguments.
The trial decided this at run time, which made `queens` 6% slower, so it must be the compiler. `None` is one shared
value, and `Some` holds its field in the same allocation (33 ns to 23 ns). Where a `match` is the only reader of a
lookup, the compiler skips the `Option`.

**The evaluator** does not change. It keeps `internal/pcoll`, whose canonical strings stay the definition of order and
equality. The VM falls back to the same tree, so `internal/pcoll` stays in the product when the evaluator becomes
test-only. Maps still convert when they cross between the engines.

### Phases

- [ ] **Phase 1: the table (3 to 4 days).** `Map` and `Set` on the VM. Option E, most of the gain.
- [ ] **Phase 2: calls and `Some` (1 to 2 days).** Options F and G, in the compiler. They help every std function that
      forwards, not only maps.
- [ ] **Phase 3: no `Option` before a match (1 to 2 days).** Option H. The compiler must prove that the match is the
      only reader. Gains about 10% on count and lookup.
- [ ] **Phase 4: docs and measurements (1 day).** Cost notes in `std/map.ail` and `std/set.ail`, the prompt through
      the prompt-manager skill, the new programs in `bench/lang_compare`, and its README.

### Files to Modify/Create

**New files:**
- `internal/bytecode/map_table.go` (~400 LOC) - the table, versions, giving up a table
- `internal/bytecode/map_key_order.go` (~250 LOC) - hash, equality and order of keys as values
- `internal/bytecode/map_table_test.go` (~250 LOC) - the model test and the order test

**Modified files:**
- `internal/bytecode/value_map.go` (~100 LOC) - `MapObj` on the table
- `internal/vm/builtins_map.go` (~15 LOC) - `Some` and `None`
- `internal/vm/builtins_map_bulk.go` (~40 LOC) - `fromList` and `fromListWith` fill a table
- `internal/vm/convert_map.go` (~20 LOC) - crossing between the engines
- `internal/vm/vm_arith.go` (~10 LOC) - map equality without canonical strings
- `internal/vm/map_cost_test.go` (~60 LOC) - new allocation limits
- `internal/bytecode/compiler/switch.go` (~40 LOC) - Phase 3

## High-Impact Decisions

| Decision | Why High Impact | Chosen By | Deadline | Change Cost |
|---|---|---|---|---|
| D1: accept one pause of O(n) when an old version of a large map is changed | About 30 ms at 200,000 entries, once per table | human: accepted, Mark, 2026-12-24 | design | medium |
| D2: a shared table, not a hash trie | Every map in every program uses it | human: accepted, Mark, 2026-12-24 | design | high |
| Key order stays as it is, ints as text included | Output of existing programs | agent, already settled | design | high |
| One lock per table from Phase 1 | Adding it after the server moves means shipping a race first | agent | design | low |
| No ownership analysis | It is the only way below option H, for 10 to 20% | agent | design | medium |

**Design freeze:**
- [x] D1: the pause is acceptable (2026-12-24)
- [x] D2: the shared table (2026-12-24)

**Deferred, agent may choose by measurement:** the limits 8, 32 and 8 MB; building the tree straight from the sorted
slots to shorten the pause; `update` as one built-in, if it still gains 5% after Phase 3.

## Conflict Surface

1. **What is extended:** the VM's map value, its map built-ins, and calls to forwarding std functions.
2. **What else lives there:** `Set`, a constructor around a map; XML attribute maps; map equality with NaN values and
   with functions inside, which is an error; `fromListWith`, whose callback may fail or use other maps; conversion to
   the evaluator; stack traces, which name `std/map.insert` today.
3. **How they are told apart:** by the version object. It has a table or a tree, never both. Every reader goes through
   its methods, so no caller can see which.
4. **Must still work:** `examples/runnable/map_tuple_record_keys.ail`, `examples/runnable/visited_set_bfs.ail`,
   `examples/runnable/cycle_detection_visited_set.ail`, the tests in `internal/vm/map_parity_test.go`,
   `internal/vm/map_structured_keys_test.go`, `internal/vm/set_parity_test.go` and
   `internal/vm/mapkey_cross_engine_test.go`. The three examples print the same with the trial.
5. **Easy to get wrong:** inserting `-0.0` over `0.0` replaces the key that is printed, so such an insert copies the
   table. A key of the wrong kind is an error on every operation, with today's text.
6. **Deliberate changes:** speed and memory. Errors must still name `std/map.insert` after Phase 2.

## Axiom Compliance

| Axiom | Score | Justification |
|---|---|---|
| A1: Determinism | 0 | Same values and order. The random hash seed is never visible, TST-FASTMAP-03 |
| A6: Concurrency | 0 | Versions stay values; the lock keeps shared ones safe |
| A7: Machines First | +1 | Counting, grouping and visited sets are what models write |
| A8: Minimal Syntax | +1 | No new API such as a mutable builder is needed |
| A9: Cost Visibility | 0 | Most operations cost O(1). The rare O(n) step goes in the module's cost notes |
| A2, A3, A4, A5, A10, A11, A12 | 0 | Not touched. Z3 works on Core, not on map objects |

**Net score: +2**, no −1. Proceed.

## Verification Log

Measured on `443233918`, 2026-12-24, Go 1.26, M4 Max, load 12 to 20. The trial is
[fast-maps-trial.patch](evidence/fast-maps-trial.patch): option E with switches for F, G and H, its tests and step
benchmarks. It is not for merging and has no lock. The options table was
measured before two late fixes in it: the 8 MB limit was 1 MB, and `toList` allocated once more for each entry.

| Claim | Check | Result |
|---|---|---|
| Int keys sort as text, negatives too | `ailang check`, then `run` on both engines, `M.keys` of 1, -1, -10, 10, 2, -2, 0 | `[-1, -10, -2, 0, 1, 10, 2]` on both and with the trial |
| Floats sort as numbers, zeros are one key | The same program | `[-10.0, -1.0, 0.0, 1.5, 2.0, 10.0]` |
| Direct order equals canonical order | `TestTrialKeyOrder`: 2 million random pairs of all kinds, extreme ints and floats, strings with NUL bytes | No difference |
| Old versions stay valid | `TestTrialModel`: 1,500 runs of 400 steps from random versions, against a Go map | Pass |
| The current tests hold | `go test ./internal/bytecode ./internal/vm ./internal/pcoll` with the trial | Pass |
| The unsafe in-place version is wrong | `map_iter` | 379665, where Python and every other option print 291496 |
| The lock is cheap | Option G with and without a mutex | 0.078 and 0.076 s count, 0.365 and 0.344 s lookup, within noise |
| Giving up a table | Second insert into one base map | 0.6 ms at 5,000 int keys, 29 ms and 35 MB at 200,000 string keys |
| Keeping 20,000 versions and changing each | `map_hist` | 0.050 s, as today. Python, copying dicts: 1.3 s and 3 GB |
| Large values replaced while the first version is held | `map_hold`, 64 KB strings | 0.112 s and 165 MB, today 0.148 s and 116 MB. With a 1 MB limit it was slower than today |
| Errors name the std function, and `-0.0` replaces a `0.0` key | `M.insert` with a list key, and with both zeros | `(in std/map.insert at ...)` on the VM. The trial of option F names the caller, so the compiler must keep the name. `[-0.0]` on both engines and with the trial |
| Maps do not cross VMs today | `NewVM` is called in `internal/runner/vm.go` and `internal/testing/bytecode_engine.go`; no `go` statement in `internal/vm` | Confirmed |

**Quorum:** not run, because this work had no API access. D1 and D2 need a human, so run it before Phase 1.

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
| TST-FASTMAP-08 | unit | Given one old version that is changed 1,000 times, then the table is converted once, counted by allocations |
| TST-FASTMAP-09 | integration | Given goroutines that read and change versions of one table under the race detector, then there is no race and each result is right |
| TST-FASTMAP-10 | integration | Given keys that are functions, lists or NaN, when used in every operation on both engines, then the message is the same as today, on both engines |
| TST-FASTMAP-11 | integration | Given an error inside a forwarded std call, then the message and trace are those of today |
| TST-FASTMAP-12 | unit | Given a lookup whose result is matched and also used elsewhere, when compiled, then the `Option` is still made |
| TST-FASTMAP-13 | benchmark | Given `bench/lang_compare`, when old and new alternate, then the targets hold and no other program is over 3% slower |

Only TST-FASTMAP-13 looks at time, and it is not a CI gate.

## Success Criteria

- [ ] Same answers as the evaluator and the model, also when shared: TST-FASTMAP-01, -02, -03, -09, -10
- [ ] Allocation and memory limits: TST-FASTMAP-04 to -08
- [ ] Calls and `Option`: TST-FASTMAP-11, -12
- [ ] The targets: TST-FASTMAP-13
- [ ] `make test`, `make vm-parity` and `make verify-examples` pass

## What stays slower than Python, and why

Parity is not reachable in every case for a map that is a value:
- **Inserting and counting, 1.3 to 1.6 times.** Each insert returns a new version, one object of about 96 bytes.
  Python changes the dict and allocates nothing. Even the unsafe in-place version was behind.
- **Small maps, about 3 times.** `fromList` of a literal first builds tuples and a list, and the first few inserts
  each grow the array. Python has one instruction for each of these.
- **Memory, 1.3 to 4 times.** A slot holds two 32-byte values, a hash and a flag: 72 bytes. A Python slot is 24 bytes
  and refers to shared objects.
- **Changing an old version of a large map** costs what it costs today, about 400 ns at 5,000 entries, plus one
  conversion. Python has no such operation. Its programs copy the dict, which is far slower.

## Risks & Mitigations

| Risk | Mitigation |
|---|---|
| A wrong answer from an old version: the logic is new and subtle | TST-FASTMAP-01 on random versions, which found a mistake in the trial. The tree stays as the fallback |
| A pause when a large map is first used twice | Once per table, and in proportion to the work that built it. In the module's cost notes. Can be shortened later |
| Search programs that branch at every step gain nothing | `map_branch` was 10% slower than today in the trial. The limit is 15% |
| Large nested values kept by a held old version | Lists, records and maps inside a map are not counted in the 8 MB, only by number of replacements. Today a held version keeps one old value, so this is a real increase |

**Non-goals:** a mutable map or builder in the language, ownership analysis in the VM, a change to key order, and
faster maps on the evaluator.
