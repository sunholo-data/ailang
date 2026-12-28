# M-VM-FAST-MAPS: maps and sets near the speed of Python's dict

**Status**: Implemented (Phases 1–2 shipped in `v1.6.3`, commit `7176221b0d`, 2026-12-25; kept at this path while `v1.7.0`/`v1.8.0` docs, evidence patch, and changelog reference it)
**Target**: v1.7.0
**Priority**: P1
**Estimated**: 4 to 6 agent-days in two phases
**Dependencies**: None. Builds on [M-VM-MAP-COST](../../implemented/v1_6_0/m-vm-map-cost.md)
**Planner-Lane**: opus-required for Phase 1, codex-ok for Phase 2

## The pauses: what was accepted

**D3 is decided (user, 2026-12-24): once a tree, always a tree, as written here.** The user accepted several short pauses
when a program goes back to old versions of a large map. The longest one found was 131 ms, for tuple keys at 200,000
entries. There is **a limit on the longest step and on the sum for each table, and none on the number of steps:** it
grows with the number of old versions that a program keeps and uses. Links between versions that make fewer steps, as
in the second table below, were not taken.
All numbers are for this plan, 200,000 entries, with the lock:

| Longest single step | int or string keys | `(int, int)` keys |
|---|---|---|
| Inserting keys one by one, or replacing every value: a copy of the table | 1.5 to 2 ms | |
| Changing an old version for the first time | 23 to 35 ms | 78 to 111 ms |
| Reading a version 190,000 changes old | 30 ms | |
| **The worst found**: a second old version, after as many changes as one table allows | 71 to 80 ms | **120 to 131 ms** |

The attack of the second review keeps every version through 90,000 replacements, then changes old ones, the newest
first, and at last the newest version. The times are from one session. A busier one took up to 30% longer, with more
calls over 2 ms. Each entry is `version: ms (changes replayed)`; `B` marks one tree built:

| Keys | Every call over 2 ms | All calls | v1.6.1 |
|---|---|---|---|
| int | 85,000: 26.6 B; 60,000: 7.7 (20,000); 40,000: 7.1 (20,000); 20,000: 7.4 (20,000); 0: 10.2 (20,000); newest: 14.6 B | 76 ms | none over 2 ms |
| string | 85,000: 26.2 B; 60,000: 7.6 (20,000); 40,000: 7.6 (20,000); 20,000: 7.5 (20,000); 0: 10.7 (20,000); newest: 14.2 B | 76 ms | none over 2 ms |
| tuple | 85,000: 84.0 B; 80,000: 2.7 (5,000); 60,000: 11.5 (20,000); 40,000: 11.6 (20,000); 20,000: 11.5 (20,000); 0: 16.1 (20,000); newest: 36.6 B | 174 ms | none over 2 ms |

- **With a kept version every 5,000 changes** a tuple map takes 19 calls over 2 ms: 87.7 B, then 17 of 2.6 to 4.4 ms
  (5,000 each), then 36.0 B; 176 ms in all. Int and string maps take 5 to 11 calls over 2 ms, 73 to 93 ms
  in all.
- **With one every 1,000 changes** only the two builds are over 2 ms, but the sum is the same: 73 to 89 ms, tuple 173 to 186 ms.
- **The sum does not depend on the pattern.** Each table builds at most two trees, and replays each of its changes
  at most once. For the worst case that is about 100 ms for string keys and 210 ms for tuple keys.
- **The work before was faster.** The 90,000 replacements took 3 to 6 ms, against 40 to 67 ms in v1.6.1. The whole
  program, building included, took 1.3 to 1.6 times as long as in v1.6.1, and 1.8 to 2.1 times with tuple keys.
- **Pauses do not come back for new versions.** After two old versions of a family were used, all its later versions are
  trees. Kept versions of its older tables can still cause steps, with the same limits for each table.
- **Many large maps** cause them many times: each `fromList`, `filter` or `union` starts a new family. That ran 1.5 times
  slower than today. When the machine is busy, each step can take longer.
- **The price:** a map that continues from an old version runs at today's speed for good. See Risks.

**Would it help to convert all kept versions together with the second one?** Yes, it makes three steps for each table,
and it is practical, but it does not make one.
- The table cannot find older versions today. Links go only from old to new, so that unused versions can be freed.
- We tried a link back to the version before. `Strong` keeps all versions of a table alive, at most about 0.8 for each
  entry. `Weak` keeps none, but needs one more allocation for each update.

| | count | insert | lookup | Steps over 2 ms in the attack, string keys | Tuple keys |
|---|---|---|---|---|---|
| This plan | 0.094 s, 58 MB | 0.173 s, 186 MB | 0.426 s | 6 | 7 |
| Strong links | 0.093 s, 60 MB | 0.184 s, 201 MB | 0.451 s | 3: 25, 40 and 14 ms | 3: 82, 52 and 37 ms |
| Weak links | 0.133 s, 65 MB | 0.267 s, 203 MB | 0.430 s | 3: 26, 35 and 15 ms | 3: 78, 55 and 34 ms |

- The sum stays the same, and so does the worst single step: 71 and 123 ms with strong links.
- With strong links every program keeps its replaced values until the table is copied, also when it holds no old
  version. Text stays under 8 MB, but nested lists and records are not counted.
- Weak links lose about a quarter of the gain on count and insert. The user chose the plan without links.

## What was built, 2026-12-25

Both phases are built on v1.6.2, with the rules below. Measured on the final code, load 7 to 12:

| Against Python, best of 9 | lookup | bulk | insert | tuple | strcount | count | small |
|---|---|---|---|---|---|---|---|
| Target | 1.15 | 1.1 | 1.35 | 1.4 | 1.6 | 1.85 | 3.5 |
| Final code | 1.10 | **1.08 to 1.27** | 1.29 | 1.38 | **1.57 to 1.63** | 1.82 | 3.41 |

- **The bulk target does not hold in every run.** The best of 60 runs was 1.26 and the median 1.32. The trial, measured
  next to it, had 1.04 and 1.31. So the target rests on rare good runs. `fromList` itself takes 20 ms of the 0.13 s.
- The largest losses against v1.6.2: `map_branch` 7%, `map_hist` 4%. Of the programs without maps only `mandel` differs,
  by 3%. With unused code added to both builds that difference was 0 to 1.7%, so it comes from the place of the code.

| Longest step at 200,000 entries, ms | int or string keys | tuple keys | Limit |
|---|---|---|---|
| Copy of a table | 1.7 to 2.8 | | |
| First change of an old version | 26 to 31 | 55 to 61 | 35, tuple 110 |
| Reading a version 190,000 changes old | 32 to 34 | | |
| The worst found | 82 to 85 | 134 to 138 | 90, tuple 140 |
| Sum for one table | 85 to 90 | 150 to 163 | 120, tuple 240 |

This machine was slower than on the day of the trial: the trial took 137 to 151 ms for the worst tuple case here, not 131.

The 23 attack programs, best of 3, took 0.20 to 1.68 times as long as in v1.6.2, and one 1.95: a map of 8 entries changed from an
older version again and again.

What differs from the plan:
- **The rank of a tuple also covers its second element** when the first is an int of up to four digits. That took the
  first change with tuple keys from 88 to 59 ms. The plan allowed work on this pause.
- **The rank of a record is empty.** Records sort by field name first, so the trial's rank by the first value was wrong
  for records with different names. Programs cannot mix those in one map, but Go callers can. Walking a map with record
  keys compares every pair in full.
- `show` in `internal/vm/builtins.go` copies the entries too. It is not in the list of files below.
- `fromListWith` fills a builder that grows, since its keys are often few.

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

**Primary goal:** the map programs, small maps apart, run within 1.85 times Python's CPU time, and lookup and bulk
builds come close to it. As AILANG over Python:

| | lookup | bulk | insert | tuple | strcount | count | small |
|---|---|---|---|---|---|---|---|
| Today, v1.6.1 | 1.62 | 1.37 | 4.06 | 4.08 | 3.53 | 4.65 | 4.48 |
| This plan | 1.11 | 0.95 | 1.28 | 1.33 | 1.56 | 1.83 | 3.41 |
| This plan, a second session | 1.12 | | 1.31 | | | 1.74 | 3.37 |
| **Target** | 1.15 | 1.1 | 1.35 | 1.4 | 1.6 | 1.85 | 3.5 |

The targets are what this plan measured, rounded up. They need only what is specified here.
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

**This plan against v1.6.1**, the release, and Python. The trial is applied to v1.6.1. CPU seconds and peak memory,
best of seven, arms alternating, load 18 to 26:

| Program | v1.6.1 | This plan | Python | Faster than v1.6.1 |
|---|---|---|---|---|
| `map_count` | 0.223 s, 61 MB | 0.088 s, 58 MB | 0.048 s | 2.5 times |
| `map_strcount` | 0.247 s, 63 MB | 0.109 s, 59 MB | 0.070 s | 2.3 |
| `map_insert` | 0.483 s, 323 MB | 0.152 s, 188 MB | 0.119 s | 3.2 |
| `map_bulk` | 0.148 s, 227 MB | 0.103 s, 176 MB | 0.108 s | 1.4 |
| `map_lookup` | 0.604 s, 227 MB | 0.413 s, 179 MB | 0.373 s | 1.5 |
| `map_tuple` | 0.257 s, 128 MB | 0.084 s, 85 MB | 0.063 s | 3.1 |
| `map_small` | 0.197 s, 56 MB | 0.150 s, 57 MB | 0.044 s | 1.3 |
| `map_branch`, a search that uses each set twice | 0.104 s | 0.107 s | 0.065 s | 0.97 |
| `map_hist`, keeps 20,000 versions and changes each | 0.048 s | 0.053 s | 1.353 s | 0.91 |
| `map_iter`, walks after each insert | 0.061 s | 0.063 s | 0.086 s | 0.97 |
| `map_derived`, two maps counted up from one base | 0.232 s | 0.165 s | not written | 1.4: one map is fast, one stays a tree |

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
2. it saw half as many replacements and removals as it has entries, and at least 32, or
3. it saved more than 8 MB of text, bytes and arrays, and saw replacements for at least a quarter of its slots.

The old table is then **closed**: nobody changes it again.

**A version gets today's tree instead** when:
1. an old version, or the last one of a closed table, is changed. A version of at most 8 entries with at most 8 newer
   changes copies them to a new table instead;
2. an old version is read or walked and is more than 8 changes behind;
3. rule 3 above fires too early to pay for a copy;
4. an insert has an equal key that prints apart, `0.0` over `-0.0`, also inside a tuple, record or constructor.

The first time an old version of a table needs a tree, only that version leaves, and the newest keeps its speed. The
second time, that version, all newer ones in the table and its newest get trees that share their nodes.

**A family** is all tables that were copied one from another because the last was full or worn out. It counts how often
an old version needed a tree. **After the second time the family has given up:** the next change of its newest version
gives that a tree too, and what is made from a tree is a tree for good. Maps of at most 8 entries are too small to
matter: they copy to a new table and a new family.

| How a map is made | What it gets |
|---|---|
| `insert`, `remove`, `update` on the newest version with a table | the same table, or the family's next one |
| `insert`, `remove`, `update` on a tree | a tree |
| the same on an old version of at most 8 entries | a table, a new family |
| the same on a larger old version | a tree, and it counts for the family |
| `empty`, `fromList`, `fromListWith`, `filter`, `mapValues` | a table, a new family, whatever they were made from |
| `Set`: `fromList`, `union`, `intersect`, `difference` | the same. `std/map` has no union |
| a map that comes from the evaluator | a table, a new family |

So `M.fromList(M.toList(m))` gives a tree its table back, at the cost of one build. The cost notes say so.

**Why time is bounded.** Say a table has `s` slots.
- Each table is copied at most once, since a copy closes it. It is left by a single old version at most once. It is
  given up at most once, also when the family gave up before. Each version gets a tree at most once. So all work on one
  table is at most a constant times `s` plus the updates made in it, times the `log s` that a tree and a sort always cost.
- Every table is paid for. One made by `fromList` is paid by its list. One made because the last was full or worn out
  is paid by at least `s/4` updates in the last one. There is one exception: a table with no spare room can fill at
  once, but then its successor has room, so this only doubles the cost. No table is made from a tree. A small copy
  moves about 40 slots at most.
- A read or a walk of a version looks at a constant number of changes per slot. The table is at most about twice as
  long as any version in it, plus 32, so walking a small old version of a large map is cheap too.

So a program with `u` updates on maps built from `b` entries does `O((u + b) log n)` work, as with today's tree.
TST-FASTMAP-14 counts the entries moved. In eleven attacks the most was 7 for each update, and 18 for maps under 32
entries. In time, the worst of 23 attack programs was 1.8 times slower than today, on a map of 8 entries that is
changed 20,000 times from an old version (0.25 against 0.14 µs). On larger maps the worst was the attack at the top,
with tuple keys: 1.8 to 2.1 times.

**What bounds the pauses.** Let `n` be the entries of a table.
- A step does at most two things: it builds one tree of at most `n` entries, and it replays changes. A version replays
  only up to the next newer version that already left the table.
- A table builds at most two trees: one for the first old version, one for its newest version. The first also
  reads the changes since that version, which costs little: 30 against 23 ms after 190,000 changes.
- A table holds at most about `n/2` replacements and `n/2` added keys, and each change is replayed at most once.
- So the sum for one table is at most two builds and one replay of all its changes, and no step is longer than that.
- **The number of steps is not bounded by a constant.** If many old versions are kept and the newest are used first,
  each call replays the next gap. A step over 2 ms needs about 4,000 to 5,000 changes, so a table of 200,000 entries
  can cause about 40 of them. More calls mean shorter ones.
- After a family gave up, no new table is made in it. The sum for a family is the sum for the tables it has had.

No other step is longer than a copy, which takes 2 ms.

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
the lock added 6% to lookup (0.344 to 0.365 s) and 3% to count. All numbers for this plan include it.
- A version holds its table and its tree in two atomic pointers. A reader loads the table, locks it, and checks that
  the version still points to it. A version that gets a tree stores the tree first, then clears the table.
- The count of a family is one atomic number, shared by its tables.
- No callback runs under the lock. `keys`, `values` and `toList` copy inside it. `show`, equality and conversion visit a
  copy, since a map may hold an older version of itself. No code holds two locks.
- A map in a shared top-level value should get its tree when the program is loaded. Trees need no lock.

**The evaluator** does not change. It keeps `internal/pcoll`, whose canonical strings stay the definition of order and
equality. The VM falls back to the same tree, so `internal/pcoll` stays in the product when the evaluator becomes
test-only. Maps still convert when they cross between the engines.

### Phases

- [x] **Phase 1: the table (3 to 5 days).** `Map` and `Set` on the VM, with the rules and the lock above.
- [x] **Phase 2: docs and measurements (1 day).** Cost notes in `std/map.ail` and `std/set.ail`, the new programs in `bench/lang_compare`, and its README. Not done here: the prompt, which goes through the prompt-manager skill.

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
| D1: accept one pause of O(n) when an old version of a large map is changed | About 30 ms at 200,000 entries. D3 replaces this | human: accepted, Mark, 2026-12-24 | design | medium |
| D2: a shared table, not a hash trie | Every map in every program uses it | human: accepted, Mark, 2026-12-24 | design | high |
| D3: a map that became a tree stays one | No new pauses after a family gave up. Maps that continue from an old version keep today's speed. The number of steps has no fixed limit, only their sum and the longest one | human: accepted, user, 2026-12-24, with several pauses for each map | before Phase 1 | medium |
| One lock per table from Phase 1 | Adding it after the server moves means shipping a race first | agent | design | low |
| No ownership analysis | It is the only way further down, for 10 to 20% | agent | design | medium |

**Design freeze:**
- [x] D1: the pause is acceptable (2026-12-24)
- [x] D2: the shared table (2026-12-24)
- [x] D3: once a tree, always a tree (2026-12-24), with several short pauses for each map, the longest found 131 ms

**Deferred, agent may choose by measurement:** the limits 8, 32 and 8 MB, and the half in rule 2; building the tree
straight from the sorted slots to shorten the pause; `update` as one built-in, which saves 17 to 42 ns by the step costs.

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
| A9: Cost Visibility | 0 | A constant number of moved entries per update on average, proved above and counted by TST-FASTMAP-14. For each table the sum of its long steps and the longest one are bounded, their number is not. The code does not show which call takes one. The module's cost notes say so |
| A2, A3, A4, A5, A10, A11, A12 | 0 | Not touched. Z3 works on Core, not on map objects |

**Net score: +2**, no −1. Proceed.

## Verification Log

Measured on 2026-12-24, Go 1.26, M4 Max, load 11 to 26. "This plan" is
[fast-maps-trial.patch](evidence/fast-maps-trial.patch) on v1.6.1 (`f294d09c7`): the rules above, the lock, the tests and
the attack benchmark. It is not for merging. Rows marked (first) come from the first trial on `443233918`: options A to
H and the time per step. Code claims were read on dev at `18dcf63d3`.

| Claim | Check | Result |
|---|---|---|
| Int keys sort as text, negatives too | `ailang check`, then `run` on both engines, `M.keys` of 1, -1, -10, 10, 2, -2, 0 | `[-1, -10, -2, 0, 1, 10, 2]` on both and with the trial |
| Floats sort as numbers, zeros are one key | The same program | `[-10.0, -1.0, 0.0, 1.5, 2.0, 10.0]` |
| Direct order equals canonical order | `TestTrialKeyOrder`: 2 million random pairs of all kinds, extreme ints and floats, strings with NUL bytes | No difference |
| Old versions stay valid | `TestTrialModel`: 2,000 runs of 400 steps from random versions, both zeros included, against a Go map | Pass |
| The rules of the first draft had no bound (first) | Three attack programs, 5,000 to 40,000 updates | 1.1 to 1.4 s, today 0.03 to 0.05 s |
| The rules here have one | `TestTrialWorkIsBounded`: eleven attacks, entries moved for each update | 1 to 7, and 3 to 18 on maps under 32 entries |
| No attack is far slower than today | `BenchmarkAttack` on both trees, 23 cases, best of 3 to 6 | 0.19 to 1.22 times today; 1.5 for many large maps; up to 2.1 for `TestTrialReplayGaps` with tuple keys, building included; 1.1 to 1.8 for maps of 2 to 32 entries always changed from one version |
| Keeping 64 versions and changing them at random | `adv_turn`, 100,000 updates | 0.158 s, v1.6.1 0.154 s |
| Gains against v1.6.1 and Python | The programs, best of 7, arms alternating, two sessions | The tables above |
| The length of each pause | `TestTrialPauses`, best of 5, four sessions | The table at the top |
| Many old versions, the newest used first | `TestTrialReplayGaps`: the attack of round 2 and gaps of 5,000 and 1,000, three kinds of keys, best of 3, builds and replays counted for each call, load 17 to 32; the same test on v1.6.1 | The tables at the top. One build and no replay for the first call, then 0 builds and one gap each, then one build |
| A replay stops at the next version that left | The same: version 80,000 after 85,000 | 5,000 changes replayed. The review expected all versions from 80,000 on |
| Links back to older versions | `TestTrialReplayGaps`, `TestTrialPauses` and three programs, best of 7, with a strong and a weak link. That code is not in the patch | The table at the top |
| Pauses do not come back | The same: go back to a kept version after each 200,000 updates, 8 rounds, best of 4 | 30 and 47 ms, then 0.004 ms. Without the family rule: 35 to 40 ms in every round |
| Versions kept from older tables still cost a step | The same: eight versions from eight tables | 23 to 31 ms each |
| Many large maps | `BenchmarkAttack/many-large-maps`: 5 maps of 20,000, each changed twice from its first version, best of 6 | 17.3 ms, today 11.8 ms |
| Which functions make a new map | Read `std/map.ail` and `std/set.ail` | `filter`, `mapValues` and the set operations end in `_map_from_list` |
| Direct comparison needs the rank | "Build, then walk" with 200,000 strings, with and without it (first) | 1.0 and 1.3 times today |
| Versions can be shared | `TestTrialShared`: 8 goroutines read and change 301 versions, with `-race` | Pass, no race |
| The current tests hold | `go test ./internal/bytecode ./internal/vm ./internal/pcoll` with the trial | Pass. The full suite and `make vm-parity` were not run |
| Time per step today (first) | `BenchmarkTrial` on both trees, CPU profiles of the programs | The table under Problem Statement |
| The collector settings only trade (first) | `map_insert` under several `GOGC` values; `ailang run` sets 500 in `cmd/ailang/main_run_exec.go` | 0.42 s with 737 MB to 0.71 s with 254 MB |
| The unsafe in-place version is wrong (first) | `map_iter` | 379665, where Python and every other option print 291496 |
| The lock costs a little (first) | Option G with and without a mutex | 0.078 against 0.076 s count, 0.365 against 0.344 s lookup |
| Large values replaced while the first version is held | `map_hold`, 64 KB strings | 0.113 s and 172 MB, v1.6.1 0.141 s and 112 MB |
| `-0.0` replaces a `0.0` key | `M.insert` with both zeros | `[-0.0]` on both engines and with the trial |
| Errors take their place from the frame | `errAt` in `internal/vm/diagnostics.go`, read on dev | The frame's function name and line table |
| No other program is slower | `queens`, which uses no map | 2.68 s, v1.6.1 2.71 s |
| Sizes | `unsafe.Sizeof` in the trial | A version is 80 bytes, a slot 72 |
| Maps do not cross VMs today | `NewVM` is called in `internal/runner/vm.go` and `internal/testing/bytecode_engine.go`; no `go` statement in `internal/vm` | Confirmed |

### Quorum round 1, blocked, 2026-12-24

Two reviewers answered. Two were absent, since their provider was paused.

| Objection | Answer |
|---|---|
| codex: the full-copy triggers allow O(n) work for each update for ever, so the bound is false | Right. Reproduced: 1.1 to 1.4 s against 0.03 to 0.05 s. We found a third case, the version at a limit changed again and again. The rules are replaced: a table is copied, left and given up at most once each |
| codex: inserts of `-0.0` and `0.0` in turn copy the table each time | The first one gives the map a tree, for good. 0.031 s, v1.6.1 0.030 s. codex proposed to save the old key with the old value. That made a removed key that comes back ambiguous, and the tree is simpler |
| codex: one 1 MB string replaced again and again does the same | The 8 MB rule copies only when enough updates paid for it, else the map gets a tree, as codex proposed. 0.044 s, v1.6.1 0.043 s. It proposed a way back to a table after `n` updates. D3 rules that out |
| codex: add a test that counts copies, and check old keys against the evaluator | TST-FASTMAP-14 and -15. The first exists in the trial |
| codex: revise the proof and the A9 score | Proof rewritten. A9 stays 0: the average, the longest step and the sum for each table are bounded, and the cost notes say so |
| gemini: the targets need Phases 2 and 3 | They no longer do. The targets are what Phase 1 measured, with the lock |
| gemini: how does a call without a frame keep `(in std/map.insert at ...)`, and which files | Taken out of this plan. What a later design must settle is listed under Phases |
| gemini: the conflict surface of `Some` in one allocation | Taken out, as above |
| gemini: does `switch.go` know single readers, and what is the protocol for a lookup without `Option` | It does not know them. Taken out, as above |
| gemini: "cost less than we could measure" contradicts 0.344 to 0.365 s | Corrected: 6% on lookup, and all numbers for this plan include the lock |
| gemini: the log said D1 and D2 need a human, though they were accepted | Removed. D1, D2 and D3 are accepted |

### Quorum round 2, blocked, 2026-12-24

codex answered. gemini timed out, and two reviewers were paused.

| Objection | Answer |
|---|---|
| codex: with 90,000 kept replacements, branching from versions 85,000, 80,000, 60,000, 40,000, 20,000 and 0 causes a long step each time, so "at most three long steps" is false | Right. Reproduced: 6 calls over 2 ms with int and string keys, 7 with tuple keys. The claim is replaced by a limit on the longest step and on the sum for each table. The user accepted D3 with that text |
| codex: the second conversion covers versions 80,000 onward | It covers 80,000 to 85,000, since 85,000 had left the table. The newest version follows at its own next change. The conclusion is the same |
| codex: TST-FASTMAP-14 counts the sum and cannot show the number of pauses | Right. The test now also counts trees and replayed changes for each call |

## Testing Strategy

| ID | Level | Given / When / Then |
|---|---|---|
| TST-FASTMAP-01 | property | Given random inserts and removals from random versions, with int, string, float, tuple, record and constructor keys, when any version is read or walked at any time, then it equals a plain model |
| TST-FASTMAP-02 | property | Given random pairs of keys of every kind, when compared directly, then the order and equality are those of their canonical strings, and equal keys hash alike |
| TST-FASTMAP-03 | integration | Given one program that prints `keys`, `toList` and `show`, when run in 20 processes and on the evaluator, then every output is the same |
| TST-FASTMAP-04 | unit | Given 5,000 entries, when 10,000 values are replaced in a row, then at most 350 bytes are allocated for each |
| TST-FASTMAP-05 | unit | Given a lookup of a present and of an absent key, then the map allocates nothing |
| TST-FASTMAP-06 | unit | Given a map of 5,000 entries whose first version is held, when 100,000 values are replaced, then live memory stays under 4 times the table |
| TST-FASTMAP-07 | unit | Given the same with 1 MB strings as values, then at most 16 MB more than the live values is kept |
| TST-FASTMAP-08 | unit | Given one old version that is changed 1,000 times, then it gets a tree once, and the newest version still has its table. When a second old version is changed, then the newest gets a tree at its next change, and every map made from it by `insert` or `remove` has a tree |
| TST-FASTMAP-09 | integration | Given goroutines that read and change versions of one table under the race detector, then there is no race and each result is right |
| TST-FASTMAP-10 | integration | Given keys that are functions, lists or NaN, when used in every operation on both engines, then the message is the same as today, on both engines |
| TST-FASTMAP-11 | integration | Given an error inside a map function, then the message and trace are those of today |
| TST-FASTMAP-13 | benchmark | Given `bench/lang_compare`, when old and new alternate, then the targets hold and no other program is over 3% slower |
| TST-FASTMAP-14 | unit | Given each attack of the trial (both zeros in turn, one large string, one base changed again and again, the version at each limit changed again and again, all versions kept and changed or read in turn, one version of each table kept and all of them changed, new keys in and old keys out, a map emptied and then branched), when `k` updates run on `n` entries, then at most `5(n + k)` entries are moved, or 80 for each update of a map under 32 entries. Given the attack of round 2, and kept versions every 5,000 and 1,000 changes, when each call is counted, then a table builds at most 2 trees in all, no change is replayed twice, a call replays only the gap to the next version that left, and the calls together replay at most the changes of the table. Given a family that gave up, when 5 `n` more updates run, then nothing more is moved. Given a map made from a tree by `fromList`, `filter` or a set operation, then it has a table |
| TST-FASTMAP-15 | property | Given both zeros as keys, alone and inside tuples, when versions are changed at random, then each version prints its own keys, as on the evaluator |

Only TST-FASTMAP-13 looks at time, and it is not a CI gate.

## Success Criteria

- [ ] Same answers as the evaluator and the model, also when shared: TST-FASTMAP-01, -02, -03, -09, -10, -11, -15
- [ ] Allocation and memory limits: TST-FASTMAP-04 to -08
- [ ] The bound on moved entries, and once a tree, always a tree: TST-FASTMAP-08, -14
- [ ] Longest step at 200,000 entries, measured by hand as in the tables at the top: 35 ms for the first change of an old
      version (110 ms with tuple keys), 90 ms for the worst case (140 ms with tuple keys). The sum for one table: 120 ms
      (240 ms with tuple keys)
- [ ] The targets: TST-FASTMAP-13
- [ ] `make test`, `make vm-parity` and `make verify-examples` pass

## What stays slower than Python, and why

Parity is not reachable in every case for a map that is a value:
- **Inserting and counting, 1.3 to 1.85 times.** Each insert returns a new version, one object of 80 bytes.
  Python changes the dict and allocates nothing. Even the unsafe in-place version was behind.
- **Small maps, about 3.4 times.** `fromList` of a literal first builds tuples and a list, and the first few inserts
  each grow the array. Python has one instruction for each of these.
- **Memory, 1.3 to 4 times, start-up included.** A slot holds two 32-byte values, a hash and a flag: 72 bytes.
  A Python slot is 24 bytes and refers to shared objects.
- **Changing an old version of a large map** costs what it costs today, about 400 ns at 5,000 entries, plus the
  conversion. Python has no such operation. Its programs copy the dict, which is far slower.

## Risks & Mitigations

| Risk | Mitigation |
|---|---|
| A wrong answer from an old version: the logic is new and subtle | TST-FASTMAP-01 on random versions, which found a mistake in the trial. The tree stays as the fallback |
| A pause when an old version of a large map is changed or read | Paid for by the updates before it. The longest step and the sum for each table are bounded. Their number is not: a program that keeps many old versions and uses them can cause many. In the module's cost notes. D3 |
| A map that continues from an old version is a tree for good: the second of two maps built from one shared base, or a loop that tries an insert and goes on with the map before it | Speed as in v1.6.1, not slower: `map_derived`, and 0.99 times today for the loop. The cost notes name `fromList(toList(m))` as the way back |
| Maps with both `0.0` and `-0.0` as keys, or a few very large strings replaced often | They run on today's tree, at today's speed, for good |
| Search programs that branch at every step gain nothing | `map_branch` was 3% slower than v1.6.1. The limit is 15% |
| Large values kept by a held old version | Nested lists, records and maps are not counted in the 8 MB, nor are values added after that version. Only their number is bounded. Today a held version keeps one old value, so this is a real increase |

**Non-goals:** a mutable map or builder in the language, ownership analysis in the VM, calls
without a frame, a cheaper `Option`, a change to key order, and faster maps on the evaluator.
