# M-KERNEL-LIST-MEMORY: lists in lists, `[]` and `::` in compiled code

**Status**: Planned. Nothing is built. Phase 0 is a spike with a stop rule
**Target**: v1.7.0, behind `AILANG_COMPILE` (off by default)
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

`sortBy` is left out: with a comparison that is not consistent, the result depends on the exact algorithm.

### Names for list types

`type Row = [float]` reaches the kernel as a `NamedType` whose declaration is a `TypeAliasDecl`. `typeSet.resolve` looks only at
records and constructor types. It gets that case. This is a small gap by itself and can land first.

### Entry and exit

`entry.addSeq` and `Module.value` become recursive. Entry must keep sharing: the same VM list met twice is copied once, by a map
from object and position to block that lives for one call. Otherwise a small argument could expand without bound.

`Worthwhile` counts the copied words as before. Chess needs watching here: every entry from the VM copies the four attack
tables, about 256 words.

### Implementation Plan

- [ ] **Phase 0, spike, throwaway.** Blocks, `::`, `[]` and freeing, with enough of the library for chess and `queens`. **Go** if
      chess is at least 2× faster than the VM, Life and the five frozen programs lose at most 5%, and a list of 1,000,000
      built by `::` takes about 10× as long as one of 100,000. **Otherwise stop** and record the numbers.
- [ ] **Phase 1.** Names for list types, and the accessors `headOr`, `lastOr`, `nthOr`, `take`, `drop`. No change to memory.
- [ ] **Phase 2.** Blocks and freeing, behind the same functions as today. No new program compiles. Life and the five must keep their speed.
- [ ] **Phase 3.** `[]`, `::`, lists in lists, several lists per value, the remaining library functions.
- [ ] **Phase 4.** Random programs with the new types, and a third round of independent programs.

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

- [ ] The speed targets under Goals: TST-KLM-01
- [ ] `::` is linear and never changes an existing list: TST-KLM-02, TST-KLM-03
- [ ] Memory stays bounded and freed data is never read: TST-KLM-04, TST-KLM-05
- [ ] Results and errors equal the VM's: TST-KLM-06, TST-KLM-07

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

The agent may choose: the 64 KB and the factor of two, spare room in a copied block, whether an array drops the third number
where it cannot matter, and the order of the library functions.

## Non-Goals

- Maps, strings and recursive types, so `hiking_route` and Life on a map do not gain
- Functions that carry a string along (`golf_drive`), a separate and independent step
- Local recursive functions (`transpose` in `queens`)
- Turning compiled code on by default

## Risks & Mitigations

| Risk | Mitigation |
|---|---|
| A freeing mistake gives a wrong answer | TST-KLM-05, and random programs run with it switched on |
| Three numbers per list slow down Life, which gains most today | Phase 2 lands alone and is measured before anything uses it |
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
| `ListLit` has an element type | Read `internal/gen/stmt/stmt.go:395` | `ElemType ResolvedType`. **Not measured:** how often it is known for `[]` |
| Chess tables are four arrays, passed inside `Generation` and `Safety` | Read `examples/chess/movegen.ail` | As stated |
| Chess gains 1.3× today | M-WASM-NUMERIC-KERNELS, Phase 0 table | 398 to 296 ms with the spike's compiler. Not measured again on a quiet machine |

**Quorum:** not run. No trigger applies: no freeze item, only private machinery is overridden, no banked data, no external service.

## Related Documents

- [M-WASM-NUMERIC-KERNELS](../v1_6_0/m-wasm-numeric-kernels.md): the compiler this extends. Its "one list per value first" is replaced by this document
- [M-NUMERIC-WORKLOADS](m-numeric-workloads.md): why numeric code is compiled at all
- [M-VM-FAST-MAPS](m-vm-fast-maps.md): maps on the VM, which this leaves alone
