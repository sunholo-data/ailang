# M-VM-FLOAT-FAST-PATH: decimals as fast as integers on the VM

**Status**: Implemented (2026-12-23)
**Target**: v1.6.0
**Priority**: P1
**Estimated**: half a day
**Dependencies**: None
**Planner-Lane**: codex-ok

## Implementation Report

Built as designed. `Run` and the in-place setters moved to `internal/vm/vm_run.go`, and closure
creation to `vm_construct.go`, which leaves `vm.go` at 785 lines.

`mandel` went from 1.72 s to 0.81 s (2.1×), level with Python. Tests: `internal/vm/vm_float_test.go`.

## Problem Statement

Arithmetic on two integers is done inside the VM's main loop. The same operation on two floats calls
the general `arith` function, which copies two 40-byte values in and one out. In a Mandelbrot run that
function is 32% of all samples, and the program takes twice as long as Python (1.70 s against 0.83 s).

## Goals

**Primary goal:** float `+ - * /`, `<` and `<=` run in the main loop, as integers do.

**Success metrics:**

- `bench/lang_compare/mandel.ail` at least 1.8× faster. The trial gave 2.2× (1.70 to 0.78 s).
- No program in `bench/lang_compare` more than 3% slower.
- Every result bit-identical, NaN, infinities and negative zero included.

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
| A7: Machines First | +1 | Numeric code needs no special form to be fast |
| A8: Minimal Syntax | 0 | None |
| A9: Cost Visibility | +1 | A float operation costs what an integer one does |
| A10: Composability | 0 | None |
| A11: Structured Failure | 0 | Error text unchanged |
| A12: System Boundary | 0 | None |

**Net score: +2**, no −1. Proceed.

## High-Impact Decisions

| Decision | Why High Impact | Chosen By | Deadline | Change Cost |
|---|---|---|---|---|
| Test the tag at run time, no typed float opcodes | Typed opcodes need the type of every local, which Statement IR does not carry | agent | design | low |

## Solution Design

In `OpAdd`, `OpSub`, `OpMul` and `OpDiv`, after the integer test fails, test for two float operands,
compute, and write the result in place. In `OpLt` and `OpLe`, do the same and join the existing
`compared` label, which also takes the following jump.

- `OpMod` stays in `arith`: it is rare and calls `math.Mod`.
- `==` stays in `runtimeEqChecked` in this change. It can follow if a workload shows it.
- Go may fuse `x*y + z` into one operation on ARM, which changes the last bits. It cannot here, because
  each AILANG operation is its own instruction and stores its result. TST-FLOAT-02 guards that.

### Phases

- [x] **Phase 1:** move cases out of `internal/vm/vm.go`, which is at 799 of 800 lines.
- [x] **Phase 2:** the fast path and its tests.

### Files to Modify/Create

**New files:**
- `internal/vm/vm_float_test.go` (~120 LOC) - every operator against the evaluator

**Modified files:**
- `internal/vm/vm.go` (~30 LOC) - the fast path

## Conflict Surface

1. **Position extended:** operand handling of six existing opcodes.
2. **What else lives there:** the integer path, mixed-type errors, string and other ordered values in
   `compare`.
3. **Disambiguation:** both tags must be float. Anything else goes where it goes today.
4. **Must still work:** `internal/vm/vm_arith.go`'s mixed-type error, `cmd/ailang/ord_parity_test.go`,
   `cmd/ailang/numeric_literal_parity_test.go`, `cmd/ailang/div_zero_parity_test.go`.
5. **Deliberate changes:** speed only.

## Verification Log

| Claim | Check | Result |
|---|---|---|
| Floats take the general path | Read `vm.go`, `OpAdd` and `OpLt` | Only `TagInt` has a fast path |
| `arith` is 32% of the run | `ailang run -cpuprofile` on the 800 × 800 Mandelbrot | 0.51 s of 1.57 s |
| Float order is plain IEEE | Read `internal/types/float_ord.go` | `a < b`, `a <= b`. NaN gives false, as Go does |
| Float division by zero is not an error | Read `arith` | No divisor test in the float case |
| The trial keeps behaviour | `go test ./internal/vm ./internal/bytecode/... ./internal/runner` | Pass, apart from the value-size pin changed by another part of the trial |
| All languages agree on the workload | Python, Node, Rust and Go | Same count. Go differed until its fused multiply-add was turned off |

**Quorum:** not run. None of the four triggers applies: no human decision, no overridden shared
machinery, no cost or banked-data schema, and every premise was checked in this repository.

## Success Criteria

- [x] Mandelbrot at least 1.8× faster and nothing over 3% slower: TST-FLOAT-01
- [x] Results bit-identical to the evaluator: TST-FLOAT-02
- [x] Mixed operands still give today's error: TST-FLOAT-03

## Testing Strategy

| ID | Level | Given / When / Then |
|---|---|---|
| TST-FLOAT-01 | benchmark | Given `bench/lang_compare`, when old and new builds alternate, then `mandel` is 1.8× faster and no program is over 3% slower |
| TST-FLOAT-02 | property | Given random floats plus NaN, ±0, ±infinity and subnormals, when each operator runs on both engines, then the bits match (any NaN equals any NaN) |
| TST-FLOAT-03 | unit | Given an int and a float operand, when each opcode runs, then the error text is the one from before |

## Non-Goals

- Vector instructions, or changing how floats are printed
- Compiling numeric functions to machine code: [M-WASM-NUMERIC-KERNELS](../../planned/v1_6_0/m-wasm-numeric-kernels.md)

## Risks & Mitigations

| Risk | Mitigation |
|---|---|
| A larger loop body slows integers | TST-FLOAT-01 covers `fib` and `loop`; the trial showed no change |
