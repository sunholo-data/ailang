# M-VM-GRID-HOTPATH: fewer copies for grid programs and scalar arithmetic on the VM

**Status**: Implemented on dev, unreleased
**Target**: v1.4.1
**Priority**: P2
**Estimated**: 1 day
**Dependencies**: [M-LIFE-WORKLOAD](../../planned/v1_4_1/m-life-workload.md) (benchmarks, landed `92f2f8125`)
**Planner-Lane**: codex-ok

## Problem Statement

The usual way to write a grid step is `A.fromList(L.map(f, L.range(0, n)))`. On the bytecode VM
one step over `n` cells builds four sequences where two would do, and every arithmetic instruction
copies two 40-byte values. Measured on `BenchmarkVMLifeScalar` (3,600 cells, 20 steps):
12,646,822 B/op, 87,439 allocs/op, 68.4 ms/op on an M4 Max.

| Cost | Where | Share |
|---|---|---|
| `range` runs the evaluator's Go function, boxing each int, then converts the list | `listRangeImpl`, `EvalToBytecode` | 15% + 24% of bytes, of which only the 15% is avoidable because one list must exist |
| `fromList` copies a list that can never change, and first allocates a float buffer it then drops | `builtinArrayFromList`, `packedOrBoxed` | 25–28% of bytes |
| `ADD`, `EQ`, `LT` and friends copy both operands and write a full 40-byte result | `VM.run` | 50–54% of CPU is in the loop itself |
| A function containing `#[...]` cannot compile | `compileExpr` has no `ArrayLit` case | The whole function runs on the evaluator, 14–20× slower on this kind of code |

## Goals

**Primary goal:** cut `BenchmarkVMLifeScalar` from 12.65 MB/op to at most 8.9 MB/op (−30%).

**Success metrics:**

- `BenchmarkVMLifeScalar` at or below 8.9 MB/op.
- `ns/op` improves on both Life benchmarks, and no other `BenchmarkVM*` gets worse beyond noise.
- `ailang check --strict-bytecode` accepts array literals.
- No program's output changes.

## Axiom Compliance

| Axiom | Score | Justification |
|---|---|---|
| A1: Determinism | 0 | Same results; parity tests against the evaluator |
| A2: Replayability | 0 | No trace change |
| A3: Effect Legibility | 0 | Pure builtins only |
| A4: Explicit Authority | 0 | None |
| A5: Bounded Verification | 0 | None |
| A6: Safe Concurrency | 0 | Sharing relies on lists and arrays being immutable, as today |
| A7: Machines First | +1 | `#[...]` stops being a silent route to the slow engine |
| A8: Minimal Syntax | 0 | None |
| A9: Cost Visibility | +1 | The documented one-pass idiom costs what it appears to |
| A10: Composability | 0 | None |
| A11: Structured Failure | 0 | `range`'s limit error keeps its text |
| A12: System Boundary | +1 | One builtin fewer crosses the VM/evaluator bridge |

**Net score: +3**, no −1. Proceed.

## High-Impact Decisions

| Decision | Why High Impact | Chosen By | Deadline | Change Cost |
|---|---|---|---|---|
| Share storage only for lists marked as owning their whole buffer | Sharing any list could keep a huge buffer alive behind a small array | agent | design | med |
| The mark defaults to off | A constructor nobody updated keeps copying, which is safe | agent | design | low |
| Read scalar operands by pointer and store results field by field | The hottest code in the VM; a stale field would corrupt comparisons | agent | design | low |
| Compile `#[...]` as a list literal plus `fromList` | Reuses chunking, liveness and float packing; adds no opcode | agent | design | low |

### Design Freeze

- [x] No new opcode and no bytecode image change
- [x] No new stdlib function

## Solution Design

### W1: native `range`

Add `__list_range` to `bytecode.BuiltinNames` and `BuiltinTable`. It allocates one `[]Value`.
Empty ranges, the element limit and the error text match `listRangeImpl`; the limit becomes one
exported constant used by both.

### W2: `fromList` and `toList` without a copy

`ListObj` gains `whole bool`: "`Elems` is all of its backing array". A new `NewWholeList` sets it
and clips the slice's capacity to its length, so an append can only reallocate.
Only constructors that allocate exactly `len` elements use it: `range` and `map`. `NewList`,
`Cons`, `take`, `drop` and pattern tails leave it false.

- `fromList` on a whole, non-float list shares `Elems`. Otherwise it copies as today.
- `packedOrBoxed` checks the first element before allocating the float buffer.
- `toList` is unchanged. It could share too, but no measurement asks for it.

Sharing is safe only if neither side ever writes to the storage after construction. The
Verification Log records the audit of both sides. `whole` says nothing about unique ownership and
does not need to: many lists and arrays may share one buffer when nobody writes to it. This is
already how `take`, `drop` and list tails work, and how float arrays cross to the evaluator.

A later builtin that sorts or writes a list in place would already corrupt every list that shares
a tail, so W2 adds no new rule for authors. `TestBuiltinsNeverWriteTheirInputs` turns that existing
rule into a check: it runs every native and higher-order list and array builtin on shared inputs
and compares them, including spare capacity, before and after.

### W3: scalar operands by pointer

The bitwise opcodes already read operands through pointers. Integer arithmetic, `EQ`, `LT` and `LE`
now do the same. `setInt` and `setBool` store the result field by field and write the pointer word
only when it is not already nil, which also avoids the garbage collector's write barrier. The stored
value is identical to `NewInt` / `NewBool`.

**Tried and dropped:** the first version of W3 cleared recycled frames only up to a high-water mark
instead of their whole capacity. Three alternated runs showed no gain on either Life benchmark
(66.2 against 65.9 ms, 32.1 against 31.9 ms), so `frame.go` is unchanged. Its test was kept, because
it checks the existing rule that a released frame is entirely zero.

### W4: array literals

`compileExpr` handles `stmt.ArrayLit` as `__array_from_list(ListLit{...})`. The liveness, lambda
capture and constructor-temporary walkers already handle `ArrayLit`.

### Implementation Plan

- [x] W1 with parity cases
- [x] W2 with sharing and pinning tests
- [x] W3 with a test over registers that held every kind of value
- [x] W4 with evaluator/VM parity, nested and long literals
- [x] Measure before and after by alternating two test binaries

### Files to Modify/Create

**Modified files:**
- `internal/builtins/list_iterative_more.go` (+3/-3 LOC) - exported range limit
- `internal/bytecode/builtin_names.go` (+2 LOC) - native `__list_range`
- `internal/bytecode/value.go` (+15 LOC) - `whole`, `NewWholeList`
- `internal/bytecode/compiler/expr.go` (+8 LOC) - `ArrayLit`
- `internal/vm/builtins.go` (+1 LOC) - dispatch entry
- `internal/vm/builtins_list_poly.go` (+25 LOC) - native `range`
- `internal/vm/builtins_array_poly.go` (+10 LOC) - sharing, earlier float check
- `internal/vm/builtins_hof_list.go` (+1/-1 LOC) - `map` returns a whole list
- `internal/vm/vm.go` (+27/-15 LOC) - pointer operands, `setInt`, `setBool`
- `internal/testing/testdata/engine_parity/mixed.ail` (~8 LOC) - same reason as the next file
- `internal/runner/vm_trap_no_fallback_test.go` (~10 LOC) - these tests use `#[...]` as their example of code the VM refuses, so they need another example

## Conflict Surface

1. **Positions extended:** the native builtin index space, the `ListObj` layout, scalar
   opcodes, and one expression case.
2. **What else lives there:** adapted builtins are numbered after native ones, so adding a native
   entry shifts them. Both tables are built from the same lists at start-up and
   `validateBuiltinTables` panics on a mismatch. Images are not stored between runs with a
   different binary (see the log).
3. **Disambiguation:** a name in `BuiltinNames` is dropped from the adapted list, so there is one
   implementation per engine.
4. **Must still work:** `TestResetForTailCallMatchesZeroAllThenWrite`, the tests in
   `internal/vm/frame_reuse_test.go`, `TestPureBuiltinCoverage`, `TestPolyListBuiltinsMatchEvaluator`
   and `examples/runnable/conway_grid.ail`.
5. **Deliberate changes:** functions with array literals now run on the VM, and `--strict-bytecode`
   accepts them.

## Verification Log

| Claim | Check | Result |
|---|---|---|
| `range` is adapted, not native | `builtin_coverage_test.go` lists it among adapted cases; no entry in `BuiltinNames` | Confirmed |
| Array storage is never written after construction | `grep -rn 'AsArray()\|\*bytecode.ArrayObj\|ArrayObj{' internal cmd` outside tests: users are `vm_arith.go`, `builtins.go`, `convert.go`, `builtins_array_poly.go`; outside `internal/vm` only the constructors and accessor in `value.go` | All read, or write to a fresh copy (`boxedElems`, `append([]T(nil), …)`) |
| List storage is never written after construction | `grep -rnE 'AsList\(\)\|listArg\(\|\*ListObj\|ListObj\{' internal cmd` outside tests: 52 sites, all in `internal/vm` and `internal/bytecode`. Then listed every `append`, `copy`, `sort` and indexed write in those files | Every write targets a slice made in the same function. `sortBy` copies first; `concat`, `flatMap`, `filter`, `dedup` build new slices |
| `Cons` writes only where no list can see | Read `ListObj.Cons` in `value.go` | It writes slot `prepIdx-1`, claimed by compare-and-swap, in a buffer it allocated. A whole list has no such buffer, so its first `Cons` copies |
| The two constructors allocate exactly their length | Read `hofBuiltinListMap` and `builtinListRange` | `make([]Value, len(elems))` and `make([]Value, n)`, both filled by index |
| Crossing to the evaluator cannot leak boxed storage | Read `bytecodeToEval` and `EvalToBytecode` in `convert.go` | Boxed lists and arrays are converted element by element into new slices. Only float buffers are shared, as before |
| The float buffer is allocated before any check | Read `packedOrBoxed` | Confirmed |
| Reading by pointer is safe when the result register is also an operand | Read each changed opcode in `vm.go` | The result is computed into a local before the store |
| The VM refuses array literals | `ailang check --strict-bytecode` | `BC001 … unsupported expression stmt.ArrayLit` |
| Every pass that handles list literals handles array literals | Counted `stmt.ListLit` and `stmt.ArrayLit` per file under `internal/gen/lower` and `internal/bytecode/compiler` | `program.go`, `unique_check.go`, `expr.go`, `ctor_temps.go`, `liveness.go`, `lambda.go` each handle both. `collections.go` only builds lists, and receives the inner `ListLit` |
| Long literals do not run out of registers | Read `compileListLit` (`listLitChunk` = 16); TST-GRID-05 has a 300-element literal | Passes on the strict VM |
| Tests depend on that refusal | `vm_trap_no_fallback_test.go:425` and `:527`, `testdata/engine_parity/mixed.ail` | Confirmed; all three now use `takeMap`, which the VM has no port of |
| No bytecode image is stored on disk, so builtin numbers may shift | `grep -rn "gob\|Marshal" internal/bytecode/*.go`; every `BytecodeImage` user is in-process | No matches |

**Quorum:** round 1 (Gemini, GLM, Kimi) blocked: the list half of the W2 audit was asserted, not
shown. Accepted. The audit rows, the capacity clip and `TestBuiltinsNeverWriteTheirInputs` answer
it. Round 2 blocked again. W2 drew no further objection. Two of three reviewers
objected to the frame-recycling change, which had by then been dropped on its measurements. The
third asked for evidence behind W4, now in the log. The pointer-operand W3 that replaced it has not
been through a quorum; TST-GRID-06 and the full engine-parity suites cover it.

## Results

M4 Max, load about 10, best of four alternated runs of the old and new test binaries:

| Benchmark | Time before | Time after | Change | Bytes/op before | Bytes/op after | Change |
|---|---|---|---|---|---|---|
| LifeScalar | 68.3 ms | 61.0 ms | −11% | 12,646,817 | 6,925,704 | −45% |
| LifePacked | 32.6 ms | 31.3 ms | −4% | 6,519,849 | 3,907,848 | −40% |
| MapFold200K | 14.0 ms | 11.8 ms | −16% | 20,816,576 | 16,013,109 | −23% |
| TailLoop1M | 51.5 ms | 46.3 ms | −10% | 5,040 | 5,040 | 0 |
| Fib25 | 10.3 ms | 9.5 ms | −8% | 14,080 | 14,080 | 0 |

W1 and W2 give nearly all of the memory saving, W3 most of the time saving.

## Success Criteria

- [x] Allocation target met: TST-GRID-01
- [x] `range` matches the evaluator, including errors: TST-GRID-02
- [x] `fromList` shares only whole lists: TST-GRID-03
- [x] Released frames are fully zero after any chain of tail calls: TST-GRID-04
- [x] Scalar stores equal the constructors' values: TST-GRID-06
- [x] Array literals match the evaluator: TST-GRID-05
- [x] `go test ./internal/...` and `make verify-examples` pass

## Testing Strategy

| ID | Level | Given / When / Then |
|---|---|---|
| TST-GRID-01 | benchmark | Given the frozen workload, when `BenchmarkVMLifeScalar` runs, then B/op ≤ 8.9 MB |
| TST-GRID-02 | unit | Given normal, empty, reversed, negative and over-limit bounds, when both engines run, then values and errors match |
| TST-GRID-03 | unit | Given a `map` result, when `fromList` runs, then storage is shared; given `take` of a longer list, then it is copied. Given any builtin, when it runs, then its inputs are unchanged |
| TST-GRID-04 | unit | Given random chains of tail calls between functions of different sizes, when the frame is released, then every register up to capacity is zero |
| TST-GRID-05 | end to end | Given empty, int, float, nested and 300-element literals, when both engines run under `--strict-bytecode`, then output matches |
| TST-GRID-06 | unit | Given a register that held any kind of value, when an integer or boolean is stored, then it equals `NewInt` / `NewBool` |

## Deferred Decisions

- Which other list builtins may use `NewWholeList`: agent may choose, one at a time and with a measurement

## Non-Goals

- A `tabulate` stdlib function. W2 gets most of its benefit without new API
- Shrinking `bytecode.Value` (40 bytes)
- Changing the evaluator

## Risks & Mitigations

| Risk | Mitigation |
|---|---|
| A small array keeps a large list alive | Only whole lists are shared, so the array is the same size as what it keeps |
| A stale field in a reused register | TST-GRID-06 |
| Speed-up is noise on a busy machine | Alternate old and new binaries and compare minimums; B/op barely moves between runs |

## Related Documents

- [M-LIFE-WORKLOAD](../../planned/v1_4_1/m-life-workload.md)
- [M-VM-QUICK-WINS sprint plan](../../implemented/v0_55_0/m-vm-quick-wins-sprint-plan.md)
