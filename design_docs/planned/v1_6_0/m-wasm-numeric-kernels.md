# M-WASM-NUMERIC-KERNELS: compile numeric functions to WebAssembly

**Status**: Planned. Phase 0 done 2026-12-25: the speed target is met, and [M-NUMERIC-WORKLOADS](../v1_7_0/m-numeric-workloads.md) says build it, with records and lists of numbers in scope. **Approved by Mark 2026-12-25, wazero included.** The scope below is being revised before Phase 1
**Target**: v1.6.0
**Priority**: P2
**Estimated**: 1 day for the go/no-go spike, then 5 to 8 days
**Dependencies**: [M-VM-OPERAND-FORMS](../../implemented/v1_5_1/m-vm-operand-forms.md), done
**Planner-Lane**: codex-ok

## Problem Statement

Number-heavy AILANG is far from native speed. Twenty Game of Life steps on a 60 × 60 board take
44 ms on the VM and 0.3 ms in Rust. A better VM closes only a small part of that. Better
instructions took Life from 62 to 44 ms, and the fastest small interpreters we wrote, in Go and Rust,
were about 2.5× faster than our old VM on a plain loop.

## Goals

**Primary goal:** run pure numeric functions as machine code, with the results, errors and limits they
have today, in the same single binary.

**Success metrics:**

- `BenchmarkVMLifeScalar` runs at least 10× faster (4.4 ms or less) with every limit enforced. If the spike misses
  this, the work stops and this document is archived with the numbers.
- Values are identical to the evaluator's. Errors are identical to the VM's, which today differ from
  the evaluator's in wording and column.
- A program with no eligible function starts no slower.

## Evidence

M4 Max, wazero v1 compiler, best of 30 to 40 runs. The WebAssembly was written by hand.

| Approach | `fib(25)` | 1M-step loop |
|---|---|---|
| Our VM, before better instructions | 10.4 ms | 46.5 ms |
| Our VM, now | 5.2 ms | 21.6 ms |
| Minimal Go VM, better instructions | 3.9 ms | 18.9 ms |
| Minimal Rust VM, same instructions as ours | 4.6 ms | 19.8 ms |
| WebAssembly through wazero | 0.37 ms | 0.50 ms |
| Same, with a recursion limit checked on every call | 0.46 ms | not measured |
| Native Rust | 0.18 ms | 0.55 ms |

A call from Go into WebAssembly costs 24 ns. Creating the runtime and compiling took 0.3 to 0.6 ms.
wazero added about 5 MB to a small binary, on top of a 67 MB `ailang`.

## Phase 0 result (2026-12-25)

A throwaway compiler from Statement IR to WebAssembly (about 1,300 lines, wazero v1.12.0, M4 Max), with
the checks for division, shifts, array bounds, recursion depth, memory and a stop flag switched on.

**Speed of the benchmark workloads**, best of three runs:

| Workload | VM | Compiled | Gain |
|---|---|---|---|
| Life, one cell at a time (the go/no-go) | 30.0 ms | 1.8 ms | **16×**, target 10× |
| Life, packed rows | 17.0 ms | 1.3 ms | 13× |
| `fib(25)` | 4.1 ms | 0.41 ms | 10× |
| 1M-step loop | 17.3 ms | 1.2 ms | 15× |
| Life on a map | 43.0 ms | 44.3 ms | none |

**Whole programs**, `ailang run` from start to finish, median, runs alternating:

| Program | VM | Compiled | Gain |
|---|---|---|---|
| Life, 2,000 steps | 3,167 ms | 173 ms | 18× |
| Life, 20 steps | 56 ms | 28 ms | 2.0× |
| Chess, perft 4 | 398 ms | 296 ms | 1.3× |
| Life on a map, 200 steps | 220 ms | 227 ms | none |
| Hello | 16.4 ms | 16.5 ms | none |

**How many programs could gain.** Of 355 example and corpus programs that ran instructions on the VM, 296 run no
eligible function, and in 24 at least half of the instructions are eligible. Chess is at 48%: its positions are
records and its moves are lists of variants. In `ailang_parse`, running the program on the VM is about 2% (Word) and
15% (Excel) of the CPU time, and almost all of the 15% is one Go built-in. The median program spends 0.17 ms in the VM.

**Correctness.** 97,574 calls compared with the VM, 4,538 of them errors: same values and same kind of error. With
compiled code on, `vm-parity` differs on 4 of 375 programs, all of them error wording the spike simplified. Memory was the same size after
10 and 100,000 steps.

**What the design had wrong or missing:**

- **wazero's context check is not free.** With `WithCloseOnContextDone`, `fib(25)` takes 5.3 ms, slower than the VM,
  and scalar Life 12.9 ms. Use a word in the module's memory that the host sets and every function entry and loop turn
  reads: 0.41 and 1.8 ms. The host's write must stay correct when memory grows, which the spike did not solve.
- **Statement IR does not tell `Array[int]` from `[int]`.** Both are `SliceType`. The spike checked the value at entry;
  eligibility by type needs the IR to say which it is.
- **Compiling costs about 1 ms** for Life, against 16 ms for a whole `hello`, so it must happen only when a
  function turns out to be busy, not at start.
- **Tail calls** to another function are fine unless the two can call each other.
- The binary grows by about 4 MB, from 68 to 72.

**Recommendation at the time: do not build it now.** That counted only programs we already have, and nobody writes
number-heavy programs in a slow language. [M-NUMERIC-WORKLOADS](../v1_7_0/m-numeric-workloads.md#phase-1-result-2026-12-25)
tested five such programs. **The recommendation is now to build it**, with a wider scope than the sections below describe:

- Flat records and tuples of numbers are values, held in locals. Lists of numbers or of such records are packed memory.
- `map`, `foldl`, `mapAccumL`, `range` and `zip` work over any such list. Matching `x :: rest` is a view, not a copy.
- The VM enters a compiled function only when it loops.

"What is eligible", "Arrays", "Non-Goals" and the estimate must be revised for this, and reviewed again, before Phase 1 starts.

## Axiom Compliance

| Axiom | Score | Justification |
|---|---|---|
| A1: Determinism | 0 | Same results required, floats included. WebAssembly fixes float semantics except NaN bits, which are normalised at the boundary |
| A2: Replayability | 0 | Pure functions only |
| A3, A4: Effects, Authority | 0 | A function with effects is never eligible. Generated modules import nothing |
| A5: Verification | +1 | A straight-line integer kernel can be checked against its source with Z3 |
| A6: Concurrency | 0 | One instance per VM |
| A7: Machines First | +1 | No annotation and no second language for fast numeric code |
| A8: Minimal Syntax | 0 | None |
| A9: Cost Visibility | +1 | `ailang disasm` says which functions are compiled, and why others are not |
| A10: Composability | 0 | None |
| A11: Structured Failure | 0 | Each trap maps to the existing error |
| A12: System Boundary | 0 | A sandboxed module with no imports |

**Net score: +3**, no −1. Proceed to the spike.

## High-Impact Decisions

| Decision | Why High Impact | Chosen By | Deadline | Change Cost |
|---|---|---|---|---|
| **Add wazero (Apache-2.0, pure Go) as a dependency** | New third-party code in every binary | **human** | after the spike | medium |
| Which functions are eligible is decided by type, before running | No surprise slowdowns, and no silent change of engine | agent | design | low |
| No wazero interpreter mode | On platforms without its compiler the VM is the better choice | agent | design | low |

### Design Freeze

- [x] wazero accepted as a dependency (Mark, 2026-12-25, with the spike's numbers)

## Solution Design

### What is eligible

A top-level function is compiled when all of this holds:

- Its parameters and result are `int`, `float`, `bool`, or an `Array` of `int` or `float`.
- It has no effects, no declared budget or mode, and no polymorphic parameter.
- It calls only eligible functions, `Array.get`, `Array.length`, a listed set of numeric builtins, and
  the three loop forms below.
- A tail call is to itself, which becomes a loop. Any other tail call makes it ineligible.
- Every local gets a type by the rule below.

**Local types.** Statement IR has types on parameters and results, but not on every local. They are
found in one forward pass: a literal, a parameter, an operator on known types, or the result type of
a called function. Nothing is unified or guessed. If a local has no type after the pass, the function
is refused.

**Loop forms.** A lambda or list is allowed only when written directly in one of these, and then no
closure or list is built. Every capture must be an eligible local.

| Source | Becomes |
|---|---|
| `Array.fromList(map(\i. e, range(a, b)))` | A loop that fills a new array |
| `foldl(\acc i. e, z, range(a, b))` | A loop with an accumulator |
| `Array.fromList(range(a, b))` | A loop that fills a new array |

Any other lambda, closure or list keeps the function on the VM. The first form is the whole of
`stepScalar`, so the Life workload fits these rules.

Eligibility is known when the program is compiled, and `ailang disasm` prints the reason a function
was refused. The old Go backend failed because it tried to express the whole language in another one;
this never does.

### Keeping AILANG's behaviour

Each row was run on both of today's engines (see the Verification Log).

| AILANG today | In WebAssembly |
|---|---|
| `MaxInt64 + 1` wraps to `MinInt64` | `i64.add` wraps too |
| `x / 0` and `x % 0` give RT001 | Test the divisor first |
| `MinInt64 / -1` gives `MinInt64` | **WebAssembly traps here.** Test for -1 and negate instead |
| A shift by 64 or more gives 0, or -1 for `>>` of a negative | WebAssembly masks the amount, so test it first |
| A negative shift gives RT_SHIFT | The same test |
| More than 10,000 frames is a stack overflow | A depth counter that starts at the VM's current depth |
| `Array.get` out of range is an error with index and length | Test against the array's length |
| Cancellation and timeouts | A stop word in memory, read on entry and on every loop turn (Phase 0: wazero's own check costs more than the VM) |

**Errors.** A kernel returns a code, a site number and two integers (an index and a length, or a shift
amount). A table made at compile time maps the site to the function and line. Statement IR has a line
per statement and no column, which is what the VM reports today, so the kernel's error text is the
same as the VM's. A trap that is not in the table is an internal compiler error. It is never retried
on another engine.

### Arrays

- **Layout:** elements are 8 bytes each, `i64` or `f64`, one after another. An array is passed as two
  `i32` values: address and length.
- **Entry:** the host copies each array argument to the start of the module's memory.
- **Allocation:** new arrays come from a pointer that only moves up within one pass through a function.
- **Freeing:** a function has no hidden references, so what is still needed is known exactly. At a self
  tail call it is the array arguments, and at a return it is the result. Those are moved down to
  where the pointer stood when the function was entered, and the pointer is set just after them. A
  long loop therefore uses no more memory than its live arrays need, plus one pass.
- **Exit:** a returned array is copied into a new AILANG array. The kernel never writes to an array it
  was given, so sharing one is safe.
- **Limit:** memory grows as needed, up to WebAssembly's 4 GB (about 536 million elements live at
  once). Past that the program stops with an error naming the limit, whether it happens on entry or
  during the call. It never moves to another engine.

Each call pays for copying, so small kernels called often on large arrays would lose. The spike
measures where that starts. For Life, `runScalar` is itself eligible, so twenty steps cost one copy in
and one out, plus one move of 3,600 elements per step.

### Checking the compiler

- Every eligible function in the parity corpus runs on both engines and must match.
- Random typed programs are compared the same way.
- For straight-line integer functions, Z3 is asked whether the generated code equals the source.
  This borrows Rattle's idea of proving compiled output against its source, at a much smaller scale.

### Phases

- [x] **Phase 0, go/no-go (1 day):** compile `stepScalar` and its callees from Statement IR in a
      throwaway branch, with every check above, and measure. Below 10×, stop.
- [ ] **Phase 1 (3 days):** eligibility, code generation, error mapping, `disasm` output.
- [ ] **Phase 2 (2 days):** arrays and the three loop forms.
- [ ] **Phase 3 (2 days):** differential tests, Z3 check, perf-sweep rows.

### Files to Modify/Create

**New files:**
- `internal/kernel/eligible.go` (~300 LOC) - eligibility, local types and reasons
- `internal/kernel/emit.go` (~500 LOC) - Statement IR to WebAssembly
- `internal/kernel/host.go` (~200 LOC) - wazero instance, arrays, errors

**Modified files:**
- `internal/bytecode/image.go` (~20 LOC) - mark compiled prototypes
- `internal/vm/vm_operands.go` (~40 LOC) - enter a compiled function
- `internal/bytecode/disasm.go` (~20 LOC) - show it
- `go.mod` (+1 LOC) - wazero

## Conflict Surface

1. **Position extended:** what happens when the VM calls a prototype.
2. **What else lives there:** evaluator-only functions, declared budget frames, over-application and
   tail calls. A compiled function is none of the first three. A tail call into one is an ordinary call
   followed by a return.
3. **Disambiguation:** a flag on the prototype, set at compile time.
4. **Must still work:** the parity corpus, `internal/runner/vm_bench_test.go`, recursion-limit and
   division tests, the browser build (which must not link wazero).
5. **Deliberate changes:** speed, and one limit. A program with more than 4 GB of live array elements in
   compiled functions stops with an error, where the VM would go on until the machine ran out.

## Alternatives

| Option | Why not |
|---|---|
| Rewrite the VM in Rust | 2.3× on the same instructions. Better instructions in Go gain as much. It needs 141 builtins, the effect system and memory management ported, plus cgo or a second process |
| Cranelift or LLVM | Faster code, but both need cgo, which ends simple cross-compilation |
| Generate Rust or Go source | Users would need a toolchain. The Go backend was deleted in #2389 after it failed to converge |
| [Rattle](https://github.com/anthropics/rattle) | Supports only x86-64 Linux, so neither our Macs nor the browser. Its README calls it an unmaintained research preview, not for production |

## Verification Log

| Claim | Check | Result |
|---|---|---|
| Resolved types reach the bytecode compiler | Read `stmt.FuncDecl` | `Params[].Type` and `ReturnType` are `ResolvedType`, "no type variables". Placeholders are marked by `StubSignature` |
| Not every local has a type | Read `internal/gen/lower` | `match_ifchain.go:41` and `match_pattern.go:99` create a `VarDecl` without one, hence the forward pass |
| Operators have no position | Read `stmt.BinOp` and `stmtLine` | Only statements have a line; no column |
| `stepScalar` fits the loop forms | `ailang disasm` of `internal/runner/testdata/vm_life.ail` | `range`, `map` with one lambda, `fromList`, nothing else. The lambda captures `g`, `w` and `h` |
| Integers wrap | Ran `MaxInt64 + 1` on both engines | `-9223372036854775808` on both |
| `7 / 0` | Same | RT001 on both. The evaluator adds a column, the VM a line and opcode |
| `MinInt64 / -1` in AILANG | Same | `MinInt64` on both |
| `1 << 64` and `1 << -1` | Same | 0, and RT_SHIFT, on both |
| Reading index 5 of 2 | Same | `array_get: index 5 out of bounds (array length: 2)` on both |
| 20,000 nested calls | Same | Evaluator: RT_REC_003, limit 10,000. VM: `stack overflow` |
| `MinInt64 / -1` traps in WebAssembly | Ran `i64.div_s` in wazero | `wasm error: integer overflow`; Go gives `MinInt64` |
| `MinInt64 % -1` is fine | Ran `i64.rem_s` | 0, as in Go |
| Unbounded recursion does not crash the host | Ran it in wazero | Returns the error `stack overflow` |
| An endless loop can be stopped | Ran one with a 50 ms deadline | Stopped after 52 ms. The claim that it costs `fib` nothing was **wrong**: Phase 0 measured 5.3 ms against 0.36 |
| wazero is not a dependency yet | `grep wazero go.mod` | No match |
| No earlier design covers this | `grep -rn wazero design_docs docs` | No match |
| Rattle's platform and status | Its README, read 2026-12-23 | As stated |

**Quorum:** run, because it adds an external dependency and has a design-freeze item. Blocked twice (2026-12-23); two of
four reviewers were unreachable each time.

- Round 1 (gemini-4-neon, gpt-6.3-astra): the rules excluded the lambda the workload needs, the
  behaviour table was not checked against AILANG, local types and positions were assumed, and the
  array layout was missing. All fixed above.
- Round 2 (the same two): a silent fallback to the VM for large arrays, and memory that was never freed
  in a tail-recursive loop. Both fixed in "Arrays". No reviewer has seen that fix.

## Success Criteria

- [x] Life runs at least 10× faster with all checks on (16× in the spike): TST-KERNEL-01
- [ ] Every row of the behaviour table matches the evaluator: TST-KERNEL-02
- [ ] No outcome changes in the parity corpus: TST-KERNEL-03
- [ ] Ineligible functions are named with a reason: TST-KERNEL-04
- [ ] A long loop over arrays does not grow memory: TST-KERNEL-05

## Testing Strategy

| ID | Level | Given / When / Then |
|---|---|---|
| TST-KERNEL-01 | benchmark | Given the frozen Life workload, when compiled and VM runs alternate, then the digest matches and time falls at least 10× |
| TST-KERNEL-02 | unit | Given one program per row of the behaviour table, when both engines run it, then value or error code and position match |
| TST-KERNEL-03 | property | Given the parity corpus and random typed functions, when both engines run them, then outcomes match |
| TST-KERNEL-04 | unit | Given a function with an effect, a closure outside the loop forms, or a string, when compiled, then it stays on the VM and `disasm` gives the reason |
| TST-KERNEL-05 | unit | Given a tail-recursive array loop, when it runs 10 and 10,000 steps, then the module's memory is the same size |

## Non-Goals

- Strings, records, maps, variants, lists or closures as values
- A browser version. The browser already runs WebAssembly, so this is possible later
- Several cores

## Risks & Mitigations

| Risk | Mitigation |
|---|---|
| A third engine drifts from the other two | A small eligible subset, differential tests on every run of CI, and no feature is added to it alone |
| Moving live arrays is wrong or slow | TST-KERNEL-05 checks memory stays flat; the spike includes the move in its timing |
| Copying arrays eats the gain | Measured in Phase 0, before the dependency is taken |
| wazero stops being maintained | Kernels are optional: removing the package returns every function to the VM |
