# M-VM-OPERAND-FORMS: fewer, better bytecode instructions

**Status**: Implemented (2026-12-23)
**Target**: v1.5.1
**Priority**: P2
**Estimated**: 1 day
**Dependencies**: None. Finishes W6 and W7 of [M-VM-QUICK-WINS](../../planned/v0_55_0/m-vm-quick-wins.md)
**Planner-Lane**: codex-ok

## Problem Statement

Our VM takes 10.4 ms for `fib(25)`. A minimal Go VM running the same instructions takes 6.8 ms, and
3.9 ms with better ones. A minimal Rust VM on the same instructions takes 4.6 ms, so the
instruction set and the loop matter more than the host language. (M4 Max, best of 30, ours best of 3.
The minimal VMs handle only integers and calls, so they are a bound, not a forecast.)

Three costs stand out in the disassembly of `fib` and in `internal/vm/vm.go`:

1. Every instruction reloads its code through `frame.Proto.Instructions[frame.IP]`.
2. `n - 1` is two instructions: load the constant, then subtract.
3. A call to a known function builds a closure value, then checks what it is.

## Goals

**Primary goal:** run the same programs in fewer and cheaper instructions, with identical results.

**Success metrics:**

- `fib(25)` and the 1M tail loop take at least 25% less time.
- No VM benchmark gets slower by more than 3%.
- The parity gate reports no changed outcome.

## Axiom Compliance

| Axiom | Score | Justification |
|---|---|---|
| A1: Determinism | 0 | Same results; checked by the parity gate |
| A2: Replayability | 0 | Trace semantics unchanged |
| A3, A4: Effects, Authority | 0 | Effect dispatch and capabilities untouched |
| A5, A6: Verification, Concurrency | 0 | No change |
| A7: Machines First | +1 | Every VM program speeds up with no rewriting |
| A8: Minimal Syntax | 0 | None |
| A9: Cost Visibility | +1 | Disassembly shows what runs: `SUB_I r3, r0, 1` |
| A10, A11, A12 | 0 | Error causes, codes and positions kept |

**Net score: +2**, no −1. Proceed.

## High-Impact Decisions

| Decision | Why High Impact | Chosen By | Deadline | Change Cost |
|---|---|---|---|---|
| Constant operands are small literals in the instruction, not indexes into the constant table | No memory read for the common case; large constants keep the old form | agent | design | low |
| A direct call falls back to the ordinary call path for unusual callees | One home for evaluator-only and over-applied calls | agent | design | low |

Images are built in memory on every run and are never written to disk, so new opcodes need no
version bump. They are appended, so existing numbers keep their meaning.

## Solution Design

Each part was measured alone and kept only if it gained at least 5% on a benchmark and cost none
more than 3%.

- **P1: loop state in locals. Dropped.** Keeping the code slice, registers and instruction index in
  local variables made `fib` 5.8%, the tail loop 6.4% and Life 4.9% slower.
- **P2: constant operands.** `ADD_I SUB_I MUL_I DIV_I MOD_I BAND_I SHL_I SHR_I` and
  `EQ_I LT_I LE_I GT_I GE_I` hold a constant from -128 to 127 in the instruction. The compiler uses
  them for an integer literal on the right. Larger constants still load from the table. Other operand
  types take the same slow path, and give the same error, as the plain opcode.
- **P3: direct calls.** `CALL_DIRECT` and `TAIL_CALL_DIRECT` name the function by nested-prototype
  index. The compiler uses them when the callee is a known top-level function, the argument count
  matches and the index fits in 8 bits. Validation refuses a wrong argument count, and a tail call out
  of a budget or mode frame.
- **P4: write arguments in place.** `f(n - 1)` reaches the compiler as `let t = n - 1` and `f(t)`,
  which costs a `MOVE`. `foldArgTemps` puts a one-use `+ - *` temporary back into the call, and the
  result is written straight into the argument slot. Only operations that cannot fail move, so the
  first error reported cannot change.
- **P5: compare and branch together.** After an integer comparison, if the next instruction is a
  `JUMP_IF_FALSE` on the same register, the VM takes the branch in the same step. The result is still
  stored.

### Files to Modify/Create

**New files:**
- `internal/vm/vm_operands.go` - slow paths for constant operands and direct calls
- `internal/vm/vm_construct.go` - record and variant instructions, moved out to keep `vm.go` under 800 lines
- `internal/bytecode/compiler/fold_args.go` - P4
- `internal/vm/operand_forms_test.go`, `internal/runner/operand_forms_test.go`, `internal/bytecode/compiler/fold_args_test.go` - tests

**Modified files:**
- `internal/vm/vm.go` (~150 LOC) - loop state, new opcodes
- `internal/bytecode/opcode.go`, `internal/bytecode/disasm.go`, `internal/bytecode/image.go` (~120 LOC) - define, print and validate them
- `internal/bytecode/compiler/expr.go`, `internal/bytecode/compiler/call.go` (~100 LOC) - emit them

## Conflict Surface

1. **Position extended:** the opcode space, and what the compiler emits for calls and binary operators.
2. **What else lives there:** `CLOSURE` + `CALL` stays for closures, letrec members, value bindings and
   any call whose argument count differs. `MAKE_RECORD`, `UPDATE_RECORD`, `MAKE_ADT` and `CLOSURE`
   carry data in the instructions that follow them; none of those become new forms.
3. **Disambiguation:** by the callee class `classifyCallee` already returns, so a local name still
   shadows a top-level function.
4. **Must still work:** recursion limit errors, `@limit` and `@min` frames, evaluator-only callees,
   division by zero with its code and position, `internal/vm/frame_mode_test.go`.
5. **Deliberate changes:** the opcode name inside a VM error may read `DIV_I` instead of `DIV`.

## Verification Log

| Claim | Check | Result |
|---|---|---|
| Closures are still materialised for known calls | `ailang disasm` of `fib` | `CLOSURE r3, P0` before each `CALL` |
| `%` is already an opcode (W5) | Same | `MOD r6, r5, r6` |
| Images are not persisted | `grep -niE 'gob\|json\|marshal' internal/bytecode/*.go` | Only builtin names and `StringObj` match; nothing serialises an image |
| Few places read instructions | `grep -rn '\.Op()' internal cmd` outside `vm.go` | Disassembler, validator, jump patching |
| Clearing fewer registers does not help | Tried in M-VM-GRID-HOTPATH | No gain; not repeated here |

**Quorum:** not run. No trigger applies: no human decision, no shared machinery overridden, no cost
or banked schema, no external system.

## Success Criteria

- [x] New forms give the results and errors of the old ones: TST-OPFORM-01, -02
- [x] Recursion limits, frames and evaluator-only callees behave as before: TST-OPFORM-03
- [x] The parity gate reports no changed outcome: TST-OPFORM-04
- [x] `fib(25)` and the tail loop take at least 25% less time; nothing is over 3% slower: TST-OPFORM-05

## Testing Strategy

| ID | Level | Given / When / Then |
|---|---|---|
| TST-OPFORM-01 | unit | Given operand pairs of every scalar tag and edge integers, when `OP` and `OP_I` run, then values and error causes match |
| TST-OPFORM-02 | integration | Given programs with literals on the right, wide constants and calls in every position, when both engines run them, then output matches |
| TST-OPFORM-03 | unit | Given a known callee that recurses past the limit, declares a budget, or runs on the evaluator, when called directly, then the outcome matches the closure call |
| TST-OPFORM-04 | gate | Given the baseline banked before the change, when `tools/vm_parity_diff.sh` runs, then it exits 0 |
| TST-OPFORM-05 | benchmark | Given alternated old and new binaries, when `BenchmarkVM*` runs, then the targets hold |

## Non-Goals

- Shrinking the 40-byte `Value`. It is the next large VM gain and needs its own design
- Compiling to machine code: see [M-WASM-NUMERIC-KERNELS](../../planned/v1_6_0/m-wasm-numeric-kernels.md)

## Risks & Mitigations

| Risk | Mitigation |
|---|---|
| More opcodes make the loop slower | Each part is measured alone and dropped if it does not pay |

## Results

M4 Max, best of 10 runs per binary with the order swapped each round. The machine was running other
work, so differences under about 5% mean nothing.

| Benchmark | Before | After | Change |
|---|---|---|---|
| `fib(25)` | 10.5 ms | 5.2 ms | -51% |
| 1M-step tail loop | 47.3 ms | 21.6 ms | -54% |
| Life, plain arrays | 61.9 ms | 43.8 ms | -29% |
| Life, packed arrays | 32.5 ms | 22.7 ms | -30% |
| Map and fold, 200K | 12.0 ms | 11.0 ms | -9% |
| Life, sparse map | 171 ms | 169 ms | none measurable |
| Life, sparse with `fromListWith` | 61 ms | 58 ms | none measurable |

What each part adds when it is put in last (P2, P3 and P5 were measured before P4 was working):

| Part | `fib(25)` | Tail loop | Life, plain arrays |
|---|---|---|---|
| P2 constant operands | -25% | -36% | -6 to -9% |
| P3 direct calls | -25% | -20% | -21% |
| P4 arguments in place | -8% | -16% | none measurable |
| P5 compare and branch | -9% | -6% | -4% |

`fib(25)` is now faster than the minimal Go VM on our old instructions (6.8 ms), and close to the
minimal Rust VM on them (4.6 ms).

The parity gate reports none of its 490 outcomes changed. Ten deliberate bugs in the new code were
each caught by a test.
