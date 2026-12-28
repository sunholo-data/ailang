# M-KERNEL-LIST-MEMORY: lists in lists, `[]` and `::` in compiled code

**Status**: Done 2026-12-28, merged. Phase 4 found that `Option` and strings block most everyday programs, see there
**Target**: v1.7.0 for Phases 0 to 3, v1.8.0 for Phase 4, behind `AILANG_COMPILE` (off by default)
**Priority**: P1
**Estimated**: 700 to 1,000 lines in `internal/kernel` and as many of tests (a guess until Phase 0)
**Dependencies**: [M-WASM-NUMERIC-KERNELS](../v1_6_0/m-wasm-numeric-kernels.md) Phases 1 and 2, done
**Planner-Lane**: opus-required

## Problem Statement

Compiled code is correct but too narrow: 2 of 10 independent programs gained 2× or more without changes made for them.
M-WASM-NUMERIC-KERNELS says to lift the rule of one list per value first, and then to add `[]` and `::`.

**Measured 2026-12-27: that order gives nothing.** A build with only the rule removed was asked, through `ailang disasm`,
what still blocks each program. Refusals name only the first reason, which is why this did not show before.

| Program | Blocked today by | Still blocked, with lists in lists allowed, by |
|---|---|---|
| Chess (`examples/chess`) | records with two or more arrays | `::` in `addMove`, `addCastles`; `[]` in `pseudoMovesWith`, `legalChildrenWith` |
| `queens` | a list of lists | `filter`, `[]`, two lists in a tail call, `reverse`, `all`, a local recursive function |
| `linsolve` | a list of lists, `type Row = [float]` | `Row` first; its source then uses `[]`, `::`, `headOr`, `lastOr`, `drop` |
| `customer_segments` | a list of lists | `nthOr`, `filter` |
| `tone_finder` | two lists in a tuple | `[]`, `::`; its source also uses `++`, `take` |
| `option_price` | `::`, `headOr` | the same: it holds no list in a list |
| `factor` | `::`, `[]`, `all` | the same: it holds no list in a list |

In chess, removing the rule makes `attackedWith`, `inCheckWith`, `needsSafetyCheck`, `kingSafety` and `countLegal`
eligible, but the whole move generator stays on the VM because `addMove` ends in `::`. Life is not in the table: its array
versions compile completely already, and its map version needs maps, which stay out of scope.

**`::` is a question of memory too.** Lists are packed, so a plain `x :: xs` copies `xs`, and a loop that builds a list
becomes quadratic where the VM is linear. The two features therefore need one design.

## Goals

**Primary goal:** compile functions that build lists and hold lists in lists, with the VM's results and its cost per operation.

**Success metrics:**

- Chess `startCount(4)` and at least three of `queens`, `linsolve`, `customer_segments`, `tone_finder`, `option_price` run
  at least 2× faster than on the VM, whole program.
- The five frozen programs and Life lose no more than 5%.
- Building a list of n elements with `::` takes time linear in n, and a loop's memory is bounded by a constant times what is live.
- `vm-parity` and `vm-parity-compiled`: no outcome changes.

## Phase 0 result (2026-12-27)

Apple M2 laptop, **not at rest** (load 6 to 18). CPU time of whole programs, start-up included, runs alternating, all answers
equal. "Compiled before" is `dev` with `AILANG_COMPILE=on`. Least of three runs, to about 10 ms:

| Program | VM | Compiled before | Compiled now | vs VM |
|---|---|---|---|---|
| Chess, `startCount(4)` | 600 ms | 460 ms | 130 ms | **4.6×** |
| `linsolve` | 2,120 ms | 2,010 ms | 180 ms | **11.8×** |
| `queens` | 1,050 ms | 590 ms | 140 ms | **7.5×** |
| `customer_segments` | 1,530 ms | 440 ms | 230 ms | **6.7×** |
| `tone_finder` | 1,460 ms | 1,400 ms | 240 ms | **6.1×** |
| `option_price` | 3,410 ms | 3,620 ms | 260 ms | **13.1×** |
| `factor` | 480 ms | 200 ms | 120 ms | **4.0×** |

**What must not get slower**, compiled now against compiled before, 12 to 19 pairs, lower quartile: Life by cells +2%, Life
in packed rows +3%, `blur` +4%. The medians are +2%, +1% and +17%; the last is noise or not, and only a quiet machine can
say. `nbody`, `align`, `montecarlo`, `similarity`, `loans` and `solar` showed no clear change in 6 pairs.

**`::` is linear:** 1,000,000 elements 100 ms, 10,000,000 elements 620 ms.

**Correctness:** 800 runs of random programs, half of them freeing memory at every chance and overwriting it: 28,800 calls, 2,524
of them errors, no difference. The generator now makes lists of lists, pairs of lists, `::`, `++`, `filter`, `flatMap`, `take`,
`drop` and `reverse`. They found one wrong answer, in code that was **already on `dev`**: on arm64 wazero 1.12.0 can lose the quotient of
`i64.rem_s` when registers run out (its issue 2588, fixed after that release in 2508). `c341dde59` blamed the float conversion
next to it, which was wrong. `f5296333c` computes a remainder as `a - a / b * b` instead. Proof: with wazero's own fix in a
copy of the library, the old code gave the right answers.

`vm-parity-compiled`: 392 programs, no outcome changed. One of them first
timed out in the evaluator while the machine was overloaded, and passed when run again.

**Memory** is lower than before: `linsolve` peaks at 485 MB instead of 1,510, `tone_finder` at 517 instead of 2,072.

**What the design had wrong or missing**

- **The type of `[]` is mostly unknown** in Statement IR (`interface{}`). An expected type is not enough. The kernel needs a list of
  unknown element type that joins with the type it meets, and a fold whose accumulator starts as `[]` is compiled a second time.
- **"Only when enough has been used" needs two rules.** A loop compares its own use with what was live last time. A return cannot: a
  recursion that builds a list would copy it at each level. Returns share a budget, the bytes allocated since the last one.
- **A list that a tail call leaves alone may have changed in an earlier turn,** so it has to be kept too.
- **The mark needs no global.** The compiler knows the innermost loop of the function it writes.

## Phases 1 to 3 result (2026-12-27)

The phases landed as one change, since the spike had already put them together. Measurement and an independent review, by an agent
that had not written the code, changed these things:

- **The third number cost `blur` 6%.** It calls `at(img, w, h, x, y)` ten times per pixel, and one more argument no longer fits
  the registers wazero passes them in. `thinOut` now leaves the block out of a call where the function, and all it hands the
  list to, only read. If compiled code ever read a block that was left out, the compiler would panic.
- **An empty list of unknown type could own a block** (`acc ++ []` in a fold). Freeing skips such lists, so their header was read
  after it was freed: a crash, and in one built case a wrong answer. `alloc` now gives them no block.
- **`::` was not linear across calls and inner loops** when elements hold lists. Step 2 under "`::` in constant time" copied the
  accumulator once per call: 20,000 rows added through a helper took 9 s, against 8 ms on the VM. A copy must now be paid for by
  memory allocated since the last one. If it is not, the block grows in place and is **pinned**: marks between it and the end of
  memory count as the end, so nothing it points to moves, until a collection from a mark below it. 50,000 rows take 38 ms.
- **Lists that are parts of one another were copied whole, each.** 20,000 tails of one list took 6 GB on the way out. Entry now
  merges overlapping lists by address and copies each run of storage once; exit copies a block at most twice. It takes 2 MB.
  This replaces the map from object and position under "Entry and exit".
- **No remainder instruction,** see above.

Instructions executed, in millions, start-up included. Unlike time, this does not depend on what else the machine does:

| Program | `dev`, compiled | This change | Change |
|---|---|---|---|
| Chess, `startCount(4)` | 6,449 | 1,429 | −78% |
| `blur` | 2,573 | 2,588 | +0.6% |
| `align` | 1,416 | 1,449 | +2.3% |
| `nbody` | 669 | 667 | −0.3% |
| `montecarlo` | 1,887 | 1,886 | −0.1% |
| `similarity` | 4,492 | 4,494 | 0% |
| Life by cells | 3,090 | 3,112 | +0.7% |
| Life in packed rows | 1,583 | 1,599 | +1.0% |

**Times** on the same laptop once it was quiet (load 3), least CPU time of whole programs, VM / compiled on `dev` / this change, in ms:
chess 599 / 470 / 145 (**4.1×** the VM), `linsolve` 2,003 / 1,913 / 180 (11.1×), `queens` 1,047 / 607 / 136 (7.7×),
`customer_segments` 1,493 / 447 / 219 (6.8×), `tone_finder` 1,516 / 1,519 / 242 (6.3×), `option_price` 3,378 / 3,389 / 246 (13.8×),
`factor` 487 / 207 / 105 (4.7×). These replace the Phase 0 table. What must not get slower, medians against `dev`: `align` +0.2%, `blur`
+0.5%, `nbody` +2.9% (32 pairs each), `montecarlo` −1.4%, `similarity` +1.3%, Life +2.3% and +1.0% (6 or 7 pairs).

**Tests.** The review's programs are in `kernels_pressure_test.go` and `kernels_big_test.go`, with random programs whose lists are
long enough to be freed without the test option, which the earlier ones were not. Each fix was taken out in turn, and a test failed
every time.

**Still on the VM:** a function that reads an element of a list while only `[]` is known about it, such as a fold from `[]` whose
step maps over its accumulator before adding to it. `transpose` in `queens`, a local recursive function. In chess, `attackTables` (a function without parameters
gets one of type unit) and `perftWith` with `countChildren`, which call each other. Both look cheap to add.

## High-Impact Decisions

| Decision | Why High Impact | Chosen By | Deadline | Change Cost |
|---|---|---|---|---|
| A list value is three numbers: address, length, block | Every load, store, entry and exit depends on it | agent | Phase 0 | high |
| Memory is freed by copying what is live, only when enough has been used | Decides the cost of every loop | agent | Phase 0 | high |
| `[]`, `::`, lists in lists and the library functions land as one feature | Separately they unblock almost nothing | agent | design | low |
| Recursive types, maps and strings stay on the VM | Bounds the work | agent | design | low |

### Design Freeze

Nothing needs a human. wazero and compiling as such are already approved, and this adds no dependency and no setting.

## Solution Design

### Blocks

Every list or array lies in a **block**: a header of four 32-bit words, then packed elements up to the block's end.

| Header word | Meaning |
|---|---|
| `low` | address of the lowest element in use |
| `end` | address after the last element |
| `start` | address of the first slot, used or not |
| `moved` | new address while memory is being freed, otherwise 0 |

A list value becomes `(address, length, block)`, three `i32`. Today it is `(address, length)`. A tail stays a view: a new
address and length, the same block. An element that is itself a list takes three words in its parent's packed memory, so
`typeSet.make` no longer needs either refusal. The third number is what makes both `::` and freeing possible, because a view
could not otherwise find its header.

### `::` in constant time

This is the VM's own method (`Value.Cons` in `internal/bytecode/value_list.go`), without the atomic step, since one
goroutine uses the memory. To prepend to `(a, n, b)`:

1. If `a == b.low` and there is a free slot below it, write the element there, lower `b.low`, and return `(a - stride, n + 1, b)`.
2. Otherwise copy to a new block of twice the length, filled from its end, and do step 1 there.

A second `::` onto the same list finds `a != b.low` and copies, so no list ever changes. `[]` is `(0, 0, 0)` and always takes step 2.

**Old blocks must not point to new memory.** Freeing (below) looks only at memory above a mark. If the element holds a list
and the block is older than the innermost mark, step 1 would create a pointer it never sees. In that case take step 2. The
innermost mark is a new global, saved and restored with the depth counter. Elements without lists need no such check.

### Freeing memory

Today one list slides down to the mark. With several lists and lists in lists, the live data is a graph, so:

- **When:** at the points that free today (return, self tail call, each loop turn), but only if memory used above the mark
  exceeds the larger of 64 KB and twice what was live the last time. Otherwise nothing happens. That keeps the total cost
  proportional to what was allocated.
- **What:** starting from the values that stay live, copy each block above the mark to the top of memory, once, noting its
  new place in `moved`. Follow lists in elements by their static type. Then slide the copy down to the mark. Addresses are
  written as they will be after the slide.
- **Sharing is kept,** because a block is copied once however many lists point into it. Copying without `moved` could make
  memory grow without bound, as `best :: seen` reuses rows.
- **Only `[low, end)` is copied,** plus free slots in proportion to its length, so that the next `::` stays cheap.
- One copying function is generated per element type that holds lists. All other blocks use `memory.copy`.

`compact`, `inner` and `fn.moves` go away, and with them the refusals "a tail call that replaces two lists", "a record or
tuple with two lists", "a list of lists" and "mapAccumL with a list in its state".

A function returns without freeing when it used little. The caller's next freeing point sees that memory, because it lies above
the caller's mark. The copy needs free space up to the size of what is live. If memory cannot grow, the call traps with
`trapLimit` and the VM makes it again, as today.

### The type of `[]`

`stmt.ListLit` has an `ElemType`, which `lower` fills when it can. When it cannot, the type comes from where the list goes: a
parameter, a result, the other side of `::` or `++`, a record field. `expr` gets an optional expected type for this. If neither
says, the function is refused, as now.

### Library functions written in place

`headOr`, `lastOr`, `nthOr`, `take`, `drop`, `reverse`, `filter`, `any`, `all`, `flatMap` and `++`. `take` and `drop` are
views. `filter` and `flatMap` do not know their length beforehand, so they fill a block that grows by doubling. A predicate is run
in the VM's order and stops where the VM stops, since it may fail.

`sortBy` was left out at first: with a comparison that is not consistent, the result depends on the exact algorithm. See
"`sortBy` and `contains`" below for how it was added.

### `sortBy` and `contains`

Added 2026-12-28, in `sort.go` and `equal.go`.

- **`sortBy` makes the comparisons that Go's `sort.SliceStable` makes,** which the VM uses, in the same order. So the result is the
  VM's even for a comparison that is not an ordering, and one that fails for some pair fails in both. It sorts addresses and
  copies the elements once, at the end. If a later Go changes its algorithm, `TestKernelSortMatchesVM` fails.
- **The comparison is written in place once.** A helper shared by all sorts returns each time two elements must be compared, and
  goes on when it is called again with the answer.
- **`contains` compares as `==` does on the VM:** NaN equals nothing, `-0.0` equals `0.0`, lists, records, tuples and constructors by
  their parts. A list of strings is searched in one call to Go.
- **Comparing elements does not count as work in `Worthwhile`.** The VM searches in Go, about as fast. Counted as work, it kept
  `possible` in `sudoku` compiled although each call copies 81 lists in, and the program took 4 times as long.

CPU time of whole programs on the Mac Studio, shared with other work, least of two or three runs. A program that sorts 60,000 lists of 8,
one of 300,000 numbers and one of 100,000 records: VM 835 ms, `dev` 644, now 243. One with only searches: 118 to 72. `timetable`
and `sudoku` do not change: `bestPlan` still needs maps, `nextStep` a list in a constructor. No program in
`benchmarks/numeric` is slower than on `dev` by more than 4%.

Random programs now sort with arbitrary comparisons and search lists of nine element types: 112,500 calls, no difference.

### Functions without arguments

`func f() -> T` has one parameter of type `()`, and a call passes a `()`. In compiled code `()` is a type that takes no place: no
WebAssembly parameter, no local and no memory. The VM may enter such a function directly, and must then pass a `()`. A call
counts for the recursion limit and as work, like any other.

`()` is accepted only as an argument. A list, record or constructor that holds one is refused, because a list of elements without a
size has no layout; so is a function that returns one, and `let u = ()`. A top-level `let` value stays refused too.

Measured 2026-12-28, whole process, CPU time in ms (minimum of 5 alternating runs; the machine was in light use):

| Program | VM | compiled, before | compiled, after | plain Python 3.14.5 |
|---|---|---|---|---|
| `distributions`: 20,000 × cdf of four distributions | 211 | 201 | 64 | 131 |
| `distributions`: quantiles | 311 | 255 | 75 | 187 |
| `survival` | 301 | 265 | 127 | 108 |
| `glm` | 6716 | 1510 | 1520 | 81 |

`glm` gains nothing from this step. Most of it is `linalg`'s `qrLoop`, which stays on the VM because it calls
`std/array.updateMany`. In each step it calls the compiled `applyQRows` (1.07 s in all), which returns a list of 4 million
`(index, value)` pairs. A test of that call alone, at the same size, took 1.11 s when the list went back to the VM and 0.36 s when
compiled code used it up: about 0.75 s is copying. With `updateMany` compiled, that copying and the 0.12 s of `updateMany` on the VM
should go (an estimate; `updateMany` itself will cost something). The Python version does the Householder steps without forming the
full m × m matrix Q, so that row compares algorithms and not only languages.

### Arrays that are changed, and constructors that hold lists

Added 2026-12-28, in `array_write.go` and `types.go`.

- **`make`, `set` and `updateMany`** make one copy, as on the VM. An index out of range leaves the call to the VM, which gives the
  error. The list of writes is not built when it is a map of something. `accumulate`, `append` and `empty` are still refused.
- **A type with constructors has a place for the fields of each of them.** Constructors share a place only for fields of the same
  type without lists. A field that holds lists never shares one: `Ok([])` may not know its element type yet, and where the
  fields lie must not depend on that. Places that the value's own constructor lacks are zero, which is `[]`. The limit of 64
  numbers a value still holds, and recursive types are still refused.
- **The lowering now names the constructor of a field in a nested pattern** (`FieldAccess.Ctor`), because `_0` of `Ok` and `_0` of
  `Err` are different places. It also no longer erases the type of a record field `Option[T]`, a leftover of the Go emitter
  that kept `survival`'s and `hypothesis`' results out of compiled code.
- **A branch of a pattern that no value can reach** because nothing says what type it would have, as `Err(e)` for a value that
  is always `Ok`, becomes `unreachable`. Before, the function was refused.

Whole process, CPU time in ms (minimum of 5 or 4 alternating runs, the machine in use by others). "Before" has functions without
arguments:

| Program | VM | before | after | plain Python 3.14.5 |
|---|---|---|---|---|
| `glm` | 6421 | 1376 | 470 | 74 |
| `survival` | 261 | 111 | 80 | 98 |
| `linalg`, `solve` | | 196 | 84 | |
| `linalg`, `rank` by SVD | | 152 | 62 | |
| `fft` | | 71 | 48 | |
| `ml-cluster`, `kmeans` | | 59 | 43 | |
| `hypothesis` | | 61 | 65 | |

`distributions`, `ode`, `optimize`, `dsp` and the 23 programs in `benchmarks/numeric` do not change by more than the noise, except
`smoothing` (8% faster). `ode` and `optimize` take functions as arguments, which is what refuses them. Random programs now write to
arrays and use such constructors: 43,200 calls, no difference.

### Names for list types

`type Row = [float]` reaches the kernel as a `NamedType` whose declaration is a `TypeAliasDecl`. `typeSet.resolve` looks only at
records and constructor types. It gets that case. This is a small gap by itself and can land first.

### Entry and exit

`entry.addSeq` and `Module.value` become recursive. Entry must keep sharing: the same VM list met twice is copied once, by a map
from object and position to block that lives for one call. Otherwise a small argument could expand without bound.

`Worthwhile` counts the copied words as before. Chess needs watching here: every entry from the VM copies the four attack
tables, about 256 words.

### Implementation Plan

- [x] **Phase 0, spike.** Done, see above. Blocks, `::`, `[]` and freeing, with enough of the library for chess and `queens`. **Go** if
      chess is at least 2× faster than the VM, Life and the five frozen programs lose at most 5%, and a list of 1,000,000
      built by `::` takes about 10× as long as one of 100,000. **Otherwise stop** and record the numbers.
- [x] **Phase 1.** Names for list types, and the accessors `headOr`, `lastOr`, `nthOr`, `take`, `drop`. No change to memory.
- [x] **Phase 2.** Blocks and freeing. Planned to land alone; it landed with Phase 3, and Life and the five were compared as a whole.
- [x] **Phase 3.** `[]`, `::`, lists in lists, several lists per value, the remaining library functions.
- [x] **Phase 4.** Random programs with the new types, and a third round of independent programs
      ([results](../../../benchmarks/numeric/independent3/README.md)): eight programs, no wrong answer, but only two gained 1.4x
      or more and none 2x. What blocks them is `Option`, strings in records, maps, `sortBy` and `contains`.
      `Option`, and any type with parameters, was then added (2026-12-28). `delivery` went from 0.98x to 16x. The others did
      not change: `smoothing` stays at 1.7x. Then strings, which compiled code carries as a place in a table and does not look
      into, except for `==`: `golf_drive` 18x, `spellcheck` 5.2x, `warehouse` 2.6x. Still at 1x: `ledger` (maps),
      `timetable` (`sortBy`) and `sudoku` (`sortBy`, `contains`, lists in constructors). `sortBy` and `contains` came next, see below.

Speed is measured on the Mac Studio, or on a machine at rest. The laptop was too busy on 2026-12-27 for speed numbers.

### Files to Modify/Create

**New files:**
- `internal/kernel/memory.go` (~350 LOC) - blocks, `::`, freeing, the copying functions

**Modified files:**
- `internal/kernel/types.go` (~40 LOC) - three slots per list, aliases, two refusals removed
- `internal/kernel/list.go` (~200 LOC) - new library forms, growing blocks. It has 444 lines
- `internal/kernel/compile.go` (~100 LOC) - freeing at return and tail call, copying functions in the module
- `internal/kernel/expr.go` (~60 LOC) - `Cons`, `++`, expected types
- `internal/kernel/library.go` (~40 LOC) - the names
- `internal/kernel/host.go` (~100 LOC) - recursive entry and exit
- `internal/kernel/total.go` (~10 LOC) - `Cons` and `++` cannot fail
- `internal/runner/kernels_gen_test.go` (~60 LOC) - the new types and forms

## Examples

Chess, refused today at `::` and at `Generation`, which holds four arrays:

```ailang-fragment
if (mask & g.targets) == 0 then acc else {
  let next = addMove(g, src, bitScan(mask), piece, acc)
  if (mask & g.occupied) != 0 then next else addRay(g, src, step(mask, direction), direction, piece, next)
}
```

Here `acc` grows in its block and nothing is copied. `g` is passed on unchanged.

## Conflict Surface

1. **Position extended:** which functions compile, and how compiled code lays out lists.
2. **What else lives there:** `Array` and list share one layout and `fromList`/`toList` rely on it. Lists not built yet
   (`seq`: range, map, zip) have no block until `build` makes one. Views from `x :: rest` share blocks.
3. **Mechanism reused:** the trap and "the VM makes the call again" route is unchanged. `::` copies the VM's method. Overridden:
   `compact`, private to `internal/kernel`.
4. **Must still work:** `internal/runner/testdata/vm_life.ail`, `benchmarks/numeric/*.ail`, `examples/runnable/chess_perft.ail`,
   `internal/runner/kernels_test.go`, both parity runs.
5. **Deliberate changes:** none in results. `ailang disasm` reports more functions as compiled.

## Axiom Compliance

| Axiom | Score | Justification |
|---|---|---|
| A1: Determinism | 0 | Same results as the VM, checked by parity and random programs |
| A2, A3, A4 | 0 | Pure functions only |
| A5: Verification | 0 | None |
| A6: Concurrency | 0 | One memory per VM |
| A7: Machines First | +1 | Natural list code becomes fast without annotations |
| A8: Minimal Syntax | 0 | None |
| A9: Cost Visibility | +1 | `::` costs the same in both engines, so moving to compiled code never changes how a program scales |
| A10: Composability | +1 | A list type may appear inside any other type |
| A11, A12 | 0 | Errors and the sandbox are unchanged |

**Net score: +3**, no −1.

## Success Criteria

- [x] The speed targets under Goals: TST-KLM-01
- [x] `::` is linear and never changes an existing list: TST-KLM-02, TST-KLM-03
- [x] Memory stays bounded and freed data is never read: TST-KLM-04, TST-KLM-05
- [x] Results and errors equal the VM's: TST-KLM-06, TST-KLM-07

## Testing Strategy

| ID | Level | Given / When / Then |
|---|---|---|
| TST-KLM-01 | benchmark | Given chess, Life, the five frozen programs and the independent ones, when run alternately with `AILANG_COMPILE` off and on, then answers are equal and the targets hold |
| TST-KLM-02 | integration | Given lists of 100,000 and 1,000,000 built by `::`, when timed, then the ratio is below 20 |
| TST-KLM-03 | unit | Given `a = 1 :: xs` and `b = 2 :: xs`, when all three are read, then each has its own elements |
| TST-KLM-04 | unit | Given a loop of a million turns that replaces a list of lists, when `MaxPages` is small, then it finishes without a limit |
| TST-KLM-05 | unit | Given a test option that frees at every point and overwrites what was freed, when all kernel tests run, then results do not change |
| TST-KLM-06 | property | Given random programs with `[[int]]`, two lists in a record, `[]`, `::` and `++`, when run on both, then values and errors are equal |
| TST-KLM-07 | integration | Given `make vm-parity-compiled`, when run, then no outcome changes |

TST-KLM-05 matters most. A mistake in freeing would show as a wrong number, not a crash, and only after 64 KB of use.

## Deferred Decisions

The agent may choose: the 64 KB and the factor of two, spare room in a copied block, and the order of the library functions.

## Non-Goals

- Maps, strings and recursive types, so `hiking_route` and Life on a map do not gain
- Functions that carry a string along (`golf_drive`), a separate and independent step
- Local recursive functions (`transpose` in `queens`)
- Turning compiled code on by default

## Risks & Mitigations

| Risk | Mitigation |
|---|---|
| A freeing mistake gives a wrong answer | TST-KLM-05, and random programs run with it switched on |
| Three numbers per list slow down programs that gain today | Compared by instructions executed. It did slow `blur`, which `thinOut` fixed |
| wazero's optimising compiler has more bugs that give wrong answers | `TestKernelBranchPairs`, `TestKernelRegisterPressure` and random programs compare with the VM. Read its open issues at each upgrade. Reason enough to keep compiling off by default |
| Copying at entry eats the gain in chess | Measured in Phase 0, before the rest is built |
| We tune for the programs in the table | They shaped this design, so they are not evidence. Phase 4 needs new ones |

## Verification Log

| Claim | Check | Result |
|---|---|---|
| Lifting the rule alone frees little | Built with both refusals removed from `typeSet.make` (overlay, not committed), ran `disasm` on seven programs, 2026-12-27 | The table under Problem Statement |
| The VM prepends in amortised constant time by claiming a slot | Read `internal/bytecode/value_list.go` | `Value.Cons`, `listPrependBuf` |
| The kernel does not handle `Cons` | `disasm` of `option_price`, and `expr.go` has no such case | "line 51: Cons" |
| Aliases of lists are not resolved | `disasm` of `linsolve`; read `typeSet.resolve` | "parameter row is *Row"; only `ADTDecl` and `RecordDecl` are handled |
| The alias target reaches the kernel | Read `internal/gen/lower/typeres.go:352` | `stmt.TypeAliasDecl{Target: …}` |
| `ListLit` has an element type | Read `internal/gen/stmt/stmt.go:395` | `ElemType ResolvedType`. For `[]` it is mostly `interface{}`, see the Phase 0 result |
| Chess tables are four arrays, passed inside `Generation` and `Safety` | Read `examples/chess/movegen.ail` | As stated |
| Chess gains 1.3× today | M-WASM-NUMERIC-KERNELS, Phase 0 table | 398 to 296 ms with the spike's compiler. Not measured again on a quiet machine |

**Quorum:** not run. No trigger applies: no freeze item, only private machinery is overridden, no banked data, no external service.

## Related Documents

- [M-KERNEL-CEILING](m-kernel-ceiling.md): the most each feature still missing could gain, measured after this
- [M-WASM-NUMERIC-KERNELS](../v1_6_0/m-wasm-numeric-kernels.md): the compiler this extends. Its "one list per value first" is replaced by this document
- [M-NUMERIC-WORKLOADS](m-numeric-workloads.md): why numeric code is compiled at all
- [M-VM-FAST-MAPS](m-vm-fast-maps.md): maps on the VM, which this leaves alone
