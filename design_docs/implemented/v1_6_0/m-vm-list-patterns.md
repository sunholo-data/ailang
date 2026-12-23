# M-VM-LIST-PATTERNS: matching `h :: t` without library calls or allocation

**Status**: Implemented (2026-12-23)
**Target**: v1.6.0
**Priority**: P1
**Estimated**: 2 days
**Dependencies**: [M-VM-LIST-TAIL-SHARE](../../implemented/v0_54_14/m-vm-list-tail-share.md), done
**Planner-Lane**: codex-ok

## Implementation Report

Built as designed: `internal/bytecode/value_list.go`, `internal/vm/vm_list.go` and opcodes 60 to 62.
The list object is now private to `internal/bytecode`. The disassembler prints a builtin's real number
and its name.

With compact values, `queens` went from 5.64 s to 2.76 s (2.0×), of which this change took it to 3.20 s,
and `lists` from about 0.10 s to 0.08 s. Tests: `internal/vm/vm_list_test.go` and
`internal/bytecode/compiler/list_form_test.go`. A walk allocates nothing per element, also over an
unwritten range.

## Problem Statement

Walking a list with `match xs { [] => …, h :: t => … }` is the most common AILANG loop, and it is 3.5×
slower than Python in the 12-queens program (5.60 s against 1.58 s). For each step the VM:

- calls four built-in functions: length (twice), element, tail;
- runs eight extra instructions only to place their arguments;
- allocates a 48-byte list object for `t`. These are 85% of all bytes the program allocates.

## Goals

**Primary goal:** a list match runs as VM instructions and taking the tail allocates nothing.

**Success metrics:**

- `bench/lang_compare/queens.ail` at least 1.5× faster on its own. The trial gave 1.6× (5.6 to 3.5 s)
  without removing the argument moves.
- Walking a list by `h :: t` allocates nothing per element.
- No program in `bench/lang_compare` more than 3% slower.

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
| A7: Machines First | +1 | The recursion models already write becomes the fast form |
| A8: Minimal Syntax | 0 | None |
| A9: Cost Visibility | +1 | A list walk costs no hidden allocation |
| A10: Composability | 0 | None |
| A11: Structured Failure | 0 | Error text unchanged |
| A12: System Boundary | 0 | None |

**Net score: +2**, no −1. Proceed.

## High-Impact Decisions

| Decision | Why High Impact | Chosen By | Deadline | Change Cost |
|---|---|---|---|---|
| A tail is the same list object plus a start position | Every reader of a list must respect the position | agent | design | medium |
| Three opcodes, chosen by the compiler from the built-in calls it already sees | Lowering and Statement IR stay as they are, so Z3 and the evaluator are not involved | agent | design | low |

## Solution Design

**Tails without allocation.** A list value has an integer field it does not use. It will hold the
position of the first element, so the tail of `xs` is the same object with the position moved by one.

| Reader | Change |
|---|---|
| `AsList`, `View`, equality, printing, `hasClosure` | Start at the position |
| `x :: t` where `t` has a position | Start a new buffer from the remaining elements, as for any tail today |
| `Array.fromList` reusing a list's storage | Only when the position is 0 |
| A list from an unwritten `range` | Written first, as today |

The raw list object becomes private to `internal/bytecode`, so no reader can forget the position.

**Instructions.**

| Opcode | Does |
|---|---|
| `LIST_LEN A B` | `R[A]` = length of list `R[B]` |
| `LIST_GET A B n` | `R[A]` = element `n` of `R[B]` |
| `LIST_TAIL A B n` | `R[A]` = `R[B]` without its first `n` elements |

The compiler emits them when it meets `_len`, `_list_get` or `_list_tail` with a constant position up
to 255. Other calls keep the built-in. `_len` also takes strings and tuples: for those, and for any
error, `LIST_LEN` runs the built-in's code, so messages stay the same.

Also fix the disassembler: `BUILTIN_CALL` prints the built-in's number mixed with the argument count
(`builtin#257` is number 1 with one argument). That misled this investigation.

### Phases

- [x] **Phase 1:** private list object, positions, every reader. Measure.
- [x] **Phase 2:** the opcodes, the validator, the disassembler.

### Files to Modify/Create

**New files:**
- `internal/vm/vm_list.go` (~80 LOC) - slow paths of the three opcodes
- `internal/vm/vm_list_test.go` (~200 LOC) - behaviour and allocation

**Modified files:**
- `internal/bytecode/value.go` (~40 LOC) - position, private object
- `internal/bytecode/value_range.go` (~10 LOC) - views start at the position
- `internal/bytecode/opcode.go` (~15 LOC) - three opcodes
- `internal/bytecode/image.go` (~15 LOC) - validation
- `internal/bytecode/disasm.go` (~15 LOC) - names, and the number fix
- `internal/bytecode/compiler/builtins.go` (~40 LOC) - choose the opcode
- `internal/vm/vm.go` (~30 LOC) - dispatch
- `internal/vm/builtins_array_poly.go` (~3 LOC) - storage reuse only at position 0

## Conflict Surface

1. **Position extended:** the meaning of a list value's integer field, and three built-in calls.
2. **What else lives there:** the field is zero for every list today. `_len` serves strings and tuples.
3. **Disambiguation:** the position is read only through list accessors. `LIST_LEN` tests the tag.
4. **Must still work:** `internal/vm/list_tail_share_test.go`,
   `cmd/ailang/bytecode_long_list_literal_test.go`, `cmd/ailang/stdlib_list_depth_test.go`,
   `internal/vm/builtins_list_poly.go`'s `take` and `drop`.
5. **Deliberate changes:** speed and allocation only. A small tail already keeps its whole source list
   alive, and still does.

## Verification Log

| Claim | Check | Result |
|---|---|---|
| Four built-in calls per step | `ailang disasm bench/lang_compare/queens.ail`, `queens.safe` | Two `_len`, one `_list_get`, one `_list_tail` |
| `_len`, `_list_get`, `_list_tail` are numbers 1, 2, 3 | Read `internal/bytecode/builtin_names.go`; the trial had no effect until it used them | Confirmed |
| 85% of bytes are tail objects | `-memprofile`, allocated space | `NewList` 1,704 of 2,000 MB |
| Patterns lower to those calls | Read `internal/gen/lower/match_pattern.go:183` to `:191` | Confirmed |
| Few places touch the raw list object | `grep 'Obj\.(\*.*ListObj)'` in `internal`, tests excluded | 6 |
| The integer field is unused by lists | Read every `Value{Tag: TagList` constructor in `internal/bytecode/value.go` | Never set |
| No list is changed after creation | V12 of M-VM-LIST-TAIL-SHARE, and tests with the trial | Holds; `Cons` only fills unused slots |
| Values are not saved to disk or compared as raw structs | `grep` for `gob`, `json.Marshal` and `==` on `Value` in `internal/bytecode`, `internal/vm` | No match |

**Quorum:** not run. None of the four triggers applies: no human decision, no overridden shared
machinery, no cost or banked-data schema, and every premise was checked in this repository.

## Success Criteria

- [x] 12 queens at least 1.5× faster, nothing over 3% slower: TST-LISTPAT-01
- [x] A list walk allocates nothing per element: TST-LISTPAT-02
- [x] Every reader respects the position: TST-LISTPAT-03
- [x] Errors and the parity corpus unchanged: TST-LISTPAT-04

## Testing Strategy

| ID | Level | Given / When / Then |
|---|---|---|
| TST-LISTPAT-01 | benchmark | Given `bench/lang_compare`, when old and new builds alternate, then `queens` is 1.5× faster and no program is over 3% slower |
| TST-LISTPAT-02 | unit | Given lists of 1,000 and 100,000 elements, when summed by `h :: t`, then both runs allocate the same number of bytes, within 4 KB |
| TST-LISTPAT-03 | property | Given a random list and position, when the tail is compared, printed, consed onto, turned into an array or passed to the evaluator, then it acts as a fresh list of the same elements |
| TST-LISTPAT-04 | integration | Given the parity corpus and `_len` of a string, a tuple and an int, when run, then outcomes and error text match today's |

## Non-Goals

- Variant and record patterns, which already have their own instructions
- Making `xs ++ [x]` in a loop linear

## Risks & Mitigations

| Risk | Mitigation |
|---|---|
| A reader ignores the position and shows dropped elements | The object is private to one package, and TST-LISTPAT-03 covers each reader |
| `x :: t` on a moved list copies more than today | It copies today as well; TST-LISTPAT-01 includes `queens`, which does this |
