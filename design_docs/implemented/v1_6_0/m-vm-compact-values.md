# M-VM-COMPACT-VALUES: 32-byte values on the VM

**Status**: Implemented (2026-12-23)
**Target**: v1.6.0
**Priority**: P1
**Estimated**: 1 day
**Dependencies**: Easier after [M-VM-FLOAT-FAST-PATH](m-vm-float-fast-path.md); not blocked by it
**Planner-Lane**: codex-ok

## Implementation Report

Phase 1 built as designed. It took `queens` from 3.20 s to 2.71 s (1.18×). Tests:
`TestValueSize` and `internal/vm/value_float_test.go`.

**Phase 2, 24 bytes: measured, not built.** A throwaway build held the object as an `unsafe.Pointer`.
Two alternating pairs of runs gave `queens` 3.04 s against 2.69 s (1.13×) and 2.77 s against 2.67 s
(1.04×), and `lists` no reliable difference. That is under the 1.15× bar, and the price would be
`unsafe` throughout the VM.

## Problem Statement

Every AILANG value on the VM takes 40 bytes: a kind, a boolean, an integer, a float and a pointer. No
value uses the integer and the float at once. The extra 8 bytes are copied on every move, call and
list build, and stored for every list element.

## Goals

**Primary goal:** a value takes 32 bytes, with no change a program can see.

**Success metrics:**

- `bench/lang_compare/lists.ail` at least 1.2× faster. The trial gave 1.4× (0.09 to 0.065 s).
- `bench/lang_compare/queens.ail` at least 1.1× faster. The trial gave 1.17×, on top of the list change.
- A list of 1,000,000 integers holds at least 7 MB less.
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
| A7: Machines First | +1 | Every program gains without changing |
| A8: Minimal Syntax | 0 | None |
| A9: Cost Visibility | +1 | Memory per element is smaller and documented |
| A10: Composability | 0 | None |
| A11: Structured Failure | 0 | Error text unchanged |
| A12: System Boundary | 0 | None |

**Net score: +2**, no −1. Proceed.

## High-Impact Decisions

| Decision | Why High Impact | Chosen By | Deadline | Change Cost |
|---|---|---|---|---|
| A float is stored as its bits in the integer field | Every read of a float changes, once | agent | design | low |
| Stop at 32 bytes | 24 needs an unsafe pointer in place of a checked one. It has not been measured | agent | design | low |

## Solution Design

Remove the `Flt` field. `NewFloat` stores the float's 64 bits in `Int`, and a method `Float()` reads
them back. The compiler then reports every place that still used the field: about 25 outside tests.

One rule follows: the integer field may only be compared after the kind is known. Two floats are equal
by IEEE rules, not by bits (`0.0 == -0.0`, and NaN is not equal to itself).

### Phases

- [x] **Phase 1:** the layout, the accessor, the size test at 32.
- [x] **Phase 2:** measure 24 bytes in a throwaway branch and record the result here. Continue only for a
      further 1.15× on `queens` or `lists`.

### Files to Modify/Create

**Modified files:**
- `internal/bytecode/value.go` (~20 LOC) - layout and accessor
- `internal/bytecode/value_test.go` (~3 LOC) - pin 32
- `internal/vm/vm.go` (~10 LOC) - in-place writes
- `internal/vm/vm_arith.go` (~10 LOC) - float reads
- `internal/vm/builtins_math.go` (~10 LOC) - float reads
- `internal/vm/builtins_array_poly.go` (~10 LOC) - float reads

Six more files change one line each; the compiler lists them.

## Conflict Surface

1. **Position extended:** the integer field now also carries floats.
2. **What else lives there:** integers and, with [M-VM-LIST-PATTERNS](m-vm-list-patterns.md), a list's
   start position. A value has one kind, so they cannot meet.
3. **Disambiguation:** the kind.
4. **Must still work:** `cmd/ailang/eq_parity_test.go`, `internal/vm/builtins_json_number_test.go`,
   `internal/vm/builtins_math_test.go`, packed float arrays.
5. **Deliberate changes:** memory and speed only. Go code outside this repository that reads
   `bytecode.Value.Flt` cannot exist: the package is internal.

## Verification Log

| Claim | Check | Result |
|---|---|---|
| A value is 40 bytes, and a test pins it | Read `TestValueSize` | `want 40` |
| It would be 32 | The trial | `Sizeof = 32` |
| About 25 uses of the field | `grep '\.Flt\b'` in `internal`, tests excluded | 25 lines |
| No code compares integer fields across kinds | `grep '\.Int =='` in `internal/bytecode` and `internal/vm`, read each | 4 places, each after a check that both are integers |
| Values are not saved or compared as raw structs | `grep` for `gob`, `json.Marshal`, `==` on `Value` | No match |
| The trial keeps behaviour | `go test ./internal/vm ./internal/bytecode/... ./internal/runner` | Pass, except the size pin |

**Quorum:** not run. None of the four triggers applies: no human decision, no overridden shared
machinery, no cost or banked-data schema, and every premise was checked in this repository.

## Success Criteria

- [x] Speed targets met, nothing over 3% slower: TST-COMPACT-01
- [x] A value is 32 bytes: TST-COMPACT-02
- [x] Floats behave as before everywhere: TST-COMPACT-03

## Testing Strategy

| ID | Level | Given / When / Then |
|---|---|---|
| TST-COMPACT-01 | benchmark | Given `bench/lang_compare`, when old and new builds alternate, then `lists` is 1.2× and `queens` 1.1× faster, and no program is over 3% slower |
| TST-COMPACT-02 | unit | Given a 64-bit build, when the size of a value is taken, then it is 32; and a list of 1,000,000 integers allocates at least 7 MB less than before |
| TST-COMPACT-03 | property | Given NaN with different payloads, ±0, ±infinity, subnormals and random floats, when stored, compared, printed, used as map keys and passed to the evaluator, then results match the evaluator |

## Non-Goals

- Changing the evaluator's values
- Packing small strings into the value

## Risks & Mitigations

| Risk | Mitigation |
|---|---|
| Someone reads the integer of a float | The accessor's comment states the rule; TST-COMPACT-03 fails on the known ways to get it wrong |
