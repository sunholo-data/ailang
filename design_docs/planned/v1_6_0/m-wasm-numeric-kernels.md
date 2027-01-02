# M-WASM-NUMERIC-KERNELS: compile numeric functions to WebAssembly

**Status**: Phases 0 to 4 are done: compiled code is **on by default since v1.9.0** (2026-12-29), and Phase 3's Z3 translation-validation suite and perf-sweep rows landed 2027-01-02. Open follow-ups: [What is left after v1.9.0](#what-is-left-after-v190). Approved by Mark 2026-12-25, wazero included; scope revised the same day to include records and lists of numbers
**Target**: shipped off by default in v1.7.0, on by default in v1.9.0. The open work has no release yet
**Priority**: P1
**Estimated**: 2,500 to 3,500 lines and as many of tests (a guess; the spike has 1,850). Four phases, each landed on its own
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

The sections from "Solution Design" on describe this wider scope.

## Axiom Compliance

| Axiom | Score | Justification |
|---|---|---|
| A1: Determinism | 0 | Same results required, floats included. WebAssembly fixes float semantics except NaN bits, which are normalised at the boundary |
| A2: Replayability | 0 | Pure functions only |
| A3, A4: Effects, Authority | 0 | A function with effects is never eligible. Modules import only `poll` and pure maths, checked by a test |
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

A **number value** is an `int`, `float` or `bool`, or a record or tuple of number values. A **sequence** is a list or an
`Array` of number values. A top-level function is compiled when all of this holds:

- Every parameter and the result is a number value, a sequence, or a record or tuple holding at most one sequence.
- It has no effects, no declared budget or mode, and no polymorphic parameter.
- It calls only eligible functions, the listed `std/math`, `std/array` and `std/list` functions, and lambdas written
  directly in a loop form.
- A tail call is to itself, or to a function that cannot call back.

Everything else stays on the VM. `ailang disasm` prints the reason. Eligibility is decided when the program is compiled
and never changes a result, only the time.

**Local types** come from one forward pass: a literal, a parameter, an operator, a field, a called function's result.
A lambda's parameters take the types of what it is applied to, because Statement IR leaves some of them unknown.

**Loop forms:** `map`, `foldl`, `mapAccumL`, `zip`, `range`, `fromList`, `toList`, over any sequence. `x :: rest` is a view.

### Lists, arrays and bytes must differ in Statement IR

Today all three are `SliceType`, and `bytes` even claims `int` elements. `SliceType` gets a field, `Of`: unknown (the zero value), list,
array or bytes, set in `lower/typeres.go`. Only this work reads it. A function with an unknown or `bytes` type is refused.

### When a function is compiled

Compiling costs about 1 ms, so a program must earn it. The VM counts the frames it pushes, tail calls and callbacks
included. When the count reaches a threshold worth about 1 ms of VM time (20,000 to start with, measured in Phase 1), it
compiles every eligible function the entry can reach, once. After that, a call **or self tail call** to a compiled function that
loops enters it. A long tail-recursive loop therefore moves over in the middle, with its current arguments. Functions that
do not loop are entered only from compiled code.

### How the parts are connected

| Step | Where | What |
|---|---|---|
| 1 | `internal/runner/vm.go`, `compileEntry` | Has the `*stmt.Program` and makes the image. It keeps both. Nothing is selected yet, so a short program pays nothing |
| 2 | `internal/bytecode/image.go` | Unchanged |
| 3 | `internal/vm` | Counts frames. At the threshold it calls one function that the runner gave to `vm.CompileAfter`, which selects and compiles. The compiled functions belong to that VM, because an image may be shared and WebAssembly memory may not. The VM imports nothing new |
| 4 | `internal/runner` | Gives `Call` the run's context: `EffContext.GoCtx`, which `run.go:528` and `batch.go:87` already set. A nil context is never cancelled |
| 5 | `cmd/ailang/disasm.go` | Asks `kernel.Explain` for the reasons and prints them |

If compiling an eligible function fails, that is a compiler bug: the
run stops with an internal error that names `AILANG_COMPILE=off`. A batch or server shares the image, but each VM has its
own wazero instance, because an instance holds memory.

### Go must get control back

Go cannot interrupt machine code. A collection asked for during a compiled loop waited for the loop to end: 1.7 s in a
test, during which every other goroutine is stopped too, including the one that handles Ctrl-C. So function entries and
loop turns count, and every 65,536th calls an imported Go function, `poll`. The same collection then took 1 to 2 ms.

**`poll` is also how a run is stopped.** It returns whether the Go context of the run (`EffContext.GoCtx`) is cancelled or
past its deadline. If so, compiled code traps with its own site code, and the VM returns the context's error. It is never
retried on another engine. Every loop and every recursive call counts, so the wait is bounded by 65,536 turns, plus one
host maths call. In the spike an endless loop with a 50 ms deadline stopped after 52 ms.

The VM itself cannot be stopped this way today: `ailang run` ends because the process ends. So compiled code is the
stricter of the two. Checking the same context in the VM's loop belongs to M-VM-SINGLE-ENGINE, which needs it for servers.

Two other ways were measured and rejected: wazero's `WithCloseOnContextDone` makes `fib(25)` slower than the VM, and a stop
word in memory does not let the collector run and is written from another goroutine while memory may be growing.

**The imports are a fixed list:** `poll`, and pure functions from Go's `math`. There is no WASI, no file, clock, network or
environment access. A test compares a module's import section with the list.

### Keeping AILANG's behaviour

| AILANG today | In WebAssembly |
|---|---|
| `MaxInt64 + 1` wraps to `MinInt64` | `i64.add` wraps too |
| `x / 0` and `x % 0` give RT001 | Test the divisor first |
| `MinInt64 / -1` gives `MinInt64` | **WebAssembly traps here.** Test for -1 and negate instead |
| A shift by 64 or more gives 0, or -1 for `>>` of a negative | WebAssembly masks the amount, so test it first |
| A negative shift gives RT_SHIFT | The same test |
| More than 10,000 frames is a recursion error | A depth counter that starts at the VM's depth, with the VM's own comparison |
| `Array.get` out of range is an error with index and length | Test against the array's length |
| `log`, `exp`, `cos` and the like | Call Go's functions, so the last bit is the same |
| `floatToInt` of NaN or out of range | In range, `i64.trunc_sat_f64_s`. Otherwise call Go, whose answer here depends on the platform. That is an existing AILANG defect; compiled code must match the VM on the same machine, not fix it |
| `&&` and `||` stop early | A branch, because the right side may fail |
| A failed match | The VM's error, from the site table |

**Errors.** Compiled code never words an error. When it meets one it traps, and the VM **makes that call again** and
reports what it finds. This is safe because an eligible function has no effects, and exact because it is the VM's own
report. The earlier plan, a table of sites, was dropped: real texts name the element of a callback and the line inside the
library (`_list_foldl: callback error at index 2: array_get: … (in std/array.get at <embedded>/std/array.ail:60)`), and a
second copy of all that would drift. If the VM does **not** fail, compiled code was wrong and the run stops with an internal
error. The cost: a program that computes for ten seconds in compiled code and then fails needs the VM's time on top.

**The recursion limit** works the same way, with a margin: from 8 frames below it, the VM takes over. Library functions
written in place have a frame of their own on the VM.

### Memory

- **Values:** a number value lives in locals, one per number. A sequence is an address and a length. Its elements are
  packed, 8 bytes per number.
- **Entry and exit** copy: arguments in, the result out. Compiled code never writes to memory it was given.
- **Allocation** is a pointer that moves up. **Freeing:** at a return, a self tail call and each turn of a loop, the one live sequence moves down to where the pointer was at the start, and the pointer is set after it.
  This is why a value may hold at most one sequence.
- **A self tail call may replace one sequence.** With two or more, the function is refused.
- **Limits:** WebAssembly memory ends at 4 GB. The VM has no such limit, so this one must not show. If arguments do not
  fit, or an allocation fails, the call is **run again on the VM** and that function is not entered again in this run, as for an error. A bound worked out beforehand, as a
  reviewer proposed, would refuse most loops that build arrays. Tests lower the limit to a few pages.
- **Copying must pay.** The VM passes a list as a pointer, and entering compiled code copies it. A function that has copied
  far more numbers than it made loop turns is not entered again. The rule counts, it does not measure time.
- Memory a program no longer needs is returned when the VM ends.

### Turning it off

`AILANG_COMPILE=off|on|always`, in the `internal/config` registry. Off by default until Phase 4, on after it. `off` stays as the way
back. Where wazero has no compiler for the platform the setting is off, and `on` is an error that says so.

### Checking the compiler

- `make vm-parity` runs a second time with a threshold of 0, so everything eligible is compiled in all 375 programs.
- Random typed programs, records and lists included, run on both and must match in value or in error text.
- One test per row of the behaviour table, on every platform CI has: Linux, macOS and Windows.
- For straight-line integer functions, Z3 is asked whether the generated code equals the source.

### Phases

- [x] **Phase 0, go/no-go.** Done, and extended by M-NUMERIC-WORKLOADS Phase 1.
- [x] **Phase 1, numbers and arrays:** the IR field, eligibility, code generation, the threshold, giving control back,
      errors, `disasm`, the parity run. Passes when `blur` is at least 10× faster and no parity outcome changes. Done 2026-12-25: 10.7×, 384 programs, no outcome changes.
- [x] **Phase 2, records and lists:** passes when `nbody` and `align` are at least 10× faster. Done 2026-12-25, together
      with Phase 1: 11.2× and 10.8×. `montecarlo` is about 3.5×, and `similarity` does not change.
- [x] **Phase 3, proof:** random programs (done: 3,000 programs of six functions, no difference), the Z3 check (`internal/kernel/z3_equiv_test.go`, `z3_src_sym_test.go`, `z3_wasm_sym_test.go`: 4 algebraic div/mod lemmas, 24 hand-crafted edge-case proofs, 40 seeded random straight-line integer programs, and 5 non-vacuity Wasm mutation controls), perf-sweep rows (`internal/runner/kernel_bench_test.go` + `tools/perf_sweep.sh`: 7 `kernel_*` ns/op & B/op pairs covering `fib25`, `tailloop1m`, `lifescalar`, `lifepacked`, `blur`, `nbody`, `align`), three new programs by an author who has not seen
      the compiler. **Two independent rounds are done, see below: no wrong answer, nothing more than 5% slower, but 2 of 10 programs gained 2× or more without changes made for them.**
- [x] **Phase 4, on by default (done in v1.9.0, by Mark's decision, with the two open checks of Phase 3 still to do):** one release after Phase 3, if those programs show no wrong answer and none is more than
      5% slower. Documentation and the AILANG prompt then say what is fast.

### What is left after v1.9.0

In the order to do them. None changes what a program computes.

1. **Correct the speed page** *(done 2026-12-31: `make speed-figures` measures each release and writes the page
   and the home page's data)*.
2. **Give a large working memory back** *(implemented 2026-12-31 in `internal/kernel/host.go`; external `hidden_signal` demo peak measurement pending in `ailang-demos`)*. Today a module keeps its memory until the run ends (`Module.Close` in `internal/kernel/host.go`).
   In the `hidden_signal` demo one module grows to 150 MB, and the peak of the run went from 1212 to 1618 MB
   ([M-KERNEL-HOT-BUDGET](../../implemented/v1_9_0/m-kernel-hot-budget.md)). WebAssembly memory can grow and cannot shrink, so the
   instance must be replaced: after a call that leaves the memory above a limit, drop the instance and make a new one from the same compiled code.
   - Never while a call into the module is active. A callback can enter it again.
   - Texts that the module holds (`m.strs[:m.texts]`), globals and the counters `gTick` and `gCheap` must be the same afterwards.
   - Measure first what a new instance costs, and choose the limit from that. A function that needs the memory on every call must not
     get a new instance on every call.
   - *Measured (2026-12-31, Linux):* `InstantiateModule` + `Close` from a retained `wazero.CompiledModule` costs ~64 µs and 74 KiB (flat across 1, 10, and 50 functions); re-growing costs 0.71 ms (1 MiB), 1.71 ms (4 MiB), 5.85 ms (16 MiB), 14.78 ms (32 MiB), 26.13 ms (64 MiB), 49.05 ms (128 MiB). Replacing a 128 MiB grown instance returned `HeapAlloc` from 129 MiB back to 1 MiB after GC (Go GC does not pin the buffer). Default threshold set to 16 MiB (`defaultReclaimPages = 256`) with exponential backoff on consecutive over-limit calls and immediate reclaim + reset on any subsequent small call; re-entrancy guarded by `m.active`.
   - *Exit:* the demo's peak is back near 1212 MB with no more than 5% lost on its time, `make vm-parity` and `vm-parity-compiled` have 0
     failed, and the 23 programs of `benchmarks/numeric` stay within noise. If Go's own garbage is what holds the peak up, write that here and stop.
3. **Finish Phase 3** *(done 2027-01-02: Z3 translation validation for straight-line integer kernels in `internal/kernel/z3_equiv_test.go` + `z3_src_sym_test.go` + `z3_wasm_sym_test.go`, and compiled-kernel perf-sweep benchmarks + JSON rows in `internal/runner/kernel_bench_test.go` + `tools/perf_sweep.sh`)*.
4. **Upgrade wazero** when a release contains its PR 2508. v1.12.0, the one we use and the latest on 2026-12-29, does not. It is the one
   fault behind its issues 2516, 2588 and 2590: a remainder instruction can give a wrong result on ARM. Until then our compiler **must not emit a
   remainder instruction** ([M-KERNEL-LIST-MEMORY](../v1_7_0/m-kernel-list-memory.md)).
5. **Cover more programs** (#3016): arrays of records, callbacks that are closures, and functions that take other data types stay on the VM.
   [M-KERNEL-CEILING](../v1_7_0/m-kernel-ceiling.md) measured what each could gain and recommends building none of them until a real program needs one.
6. **`sin`, `cos` and `exp`** have their own plan: [M-KERNEL-MATH-IN-MODULE](../v1_8_1/m-kernel-math-in-module.md).

**What we may claim in public:** in the two independent rounds below there was no wrong answer, and 2 of 10 programs gained 2× or more without
changes made for them. Say that compiled code helps some programs that calculate, not that AILANG is faster in general, until more independent programs confirm more.

### Independent programs, round 1 (2026-12-25)

An author who had not read the compiler wrote four programs, each with a Python version
(`benchmarks/numeric/independent/`). They knew that number code was being made faster, not what the
compiler covers. Whole-program milliseconds, median of five, on the Mac Studio:

| Program | VM | Compiled, as first tried | After the changes below | Python |
|---|---|---|---|---|
| `solar`, daylight table | 1140 | 1139 (1.0×) | 611 (1.8×) | 586 |
| `factor`, factorising ints | 352 | 127 (2.8×) | 118 (3.0×) | 338 |
| `loans`, loan schedules | 1434 | 1431 (1.0×) | 86 (15×) | 478 |
| `linsolve`, linear equations | 1469 | 1439 (1.0×) | 1402 (1.1×) | 526 |

**The first column of results is the honest one: one program in four gained.** The answers were the same everywhere.
One missing piece in a function that everything calls was enough to stop a whole program: `pow` for `solar`, and a
type with three plain constructors for `loans`.

Added because of this: all of `std/math`'s functions, types with constructors (`A | B | C`, and with number fields that
have the same type at the same position in each constructor), and `zipWith`. These programs helped to
design that, so the later column is not evidence, and they no longer count as independent.

Still not covered: a list inside the elements of a list, which is how `linsolve` holds its rows. An element would then
point to other memory, and the way memory is freed relies on there being one list per value. `solar` spends its
time in `pow` and the trigonometry functions, which are calls back to Go.

The random programs, now with constructor types, also found a fault outside the compiler: `==` on a
type that derives `Eq` stopped the program when it was in a match guard, on both engines.

### Independent programs, round 2 (2026-12-25)

Six programs by a second author, who worked outside the repository and was told nothing about a compiler
(`benchmarks/numeric/independent2/`). Nothing was changed for them. Whole-program milliseconds, median of five:

| Program | VM | Compiled | Python | What keeps it on the VM |
|---|---|---|---|---|
| `customer_segments`, k-means | 984 | 352 (2.8×) | 434 | `nthOr`, a list of lists |
| `queens`, N-queens | 669 | 426 (1.6×) | 401 | boards are a list of lists |
| `golf_drive`, RK4 flight | 1486 | 1265 (1.2×) | 325 | a string in the record that the main loop is given |
| `hiking_route`, Dijkstra | 699 | 697 (1.0×) | 194 | a recursive type (heap), `std/map` |
| `option_price`, binomial tree | 1461 | 1476 (1.0×) | 265 | `::` in a result, `headOr` |
| `tone_finder`, FFT | 864 | 854 (1.0×) | 147 | `[]`, `::`, a pair of lists |

What this shows:

- **It is correct but too narrow.** Helper functions compile; the loop that calls them often does not, because it
  handles a list of lists, builds a list with `[]` and `::`, or carries a string along. Python is still faster in five of six.
- **The most frequent cause is the rule of one list per value.** It keeps freeing memory simple. Lifting it (lists in lists,
  and more than one list in a record) touches four of these six programs, and `linsolve` of round 1.
- **Next in number:** `[]` and `::`, then small library functions (`headOr`, `nthOr`, `filter`), and carrying a value that
  the function only passes on or whose field it does not read, such as a string.
- Recursive types and maps need a real heap. They are outside this design.

Turning it on by default would be safe by these programs, but it would not remove slowness as an objection. The rule
of one list per value should go first.

**Corrected 2026-12-27:** lifting that rule alone frees almost nothing, because the same programs, chess included, then stop at
`[]`, `::` or a library function. Both are designed together in [M-KERNEL-LIST-MEMORY](../v1_7_0/m-kernel-list-memory.md).

### Files to Modify/Create

**New files:**
- `internal/kernel/types.go` (~250 LOC) - number values, sequences, eligibility and reasons
- `internal/kernel/compile.go` (~600 LOC) - functions, statements, tail calls, memory
- `internal/kernel/expr.go` (~600 LOC) - operators, calls, loop forms
- `internal/kernel/wasm.go` (~150 LOC) - encoding
- `internal/kernel/host.go` (~500 LOC) - wazero instance, values in and out, errors

**Modified files:**
- `internal/gen/stmt/types.go` (~15 LOC) - `SliceType.Of`
- `internal/gen/lower/typeres.go` (~20 LOC) - set it
- `internal/bytecode/image.go` (~20 LOC) - an interface for a compiled function on a prototype
- `internal/vm/vm.go` (~40 LOC) - the count, and entering at a call and a tail call. The file has 798 of 800 lines, so
  this goes into a new file with a call from here
- `internal/runner/vm.go` (~60 LOC) - eligibility, the `Warm` function, the context
- `cmd/ailang/disasm.go`, `internal/bytecode/disasm.go` (~20 LOC) - print the reason
- `internal/config/compiler.go` (~10 LOC) - the setting
- `go.mod` (+1 LOC) - wazero v1.12.0

`cmd/wasm` does not import the VM or the runner, so the browser build does not link wazero. A check in
`make check-boundaries` keeps it so.

## Conflict Surface

1. **Position extended:** what happens when the VM calls a prototype.
2. **What else lives there:** evaluator-only functions, declared budget frames, over-application and
   tail calls. A compiled function is none of the first three. A tail call into one is an ordinary call
   followed by a return.
3. **Disambiguation:** a flag on the prototype, set at compile time.
4. **Shared types:** `SliceType` gains a field. Code that compares two `SliceType` values with `==` would see a difference; Phase 1 checks each use.
5. **Must still work:** the parity corpus, `internal/runner/vm_bench_test.go`, recursion-limit and
   division tests, the browser build (which must not link wazero).
6. **Boundaries:** `internal/vm` and `internal/bytecode` must not import `internal/gen/stmt`, `internal/kernel` or wazero. The runner joins them.
7. **Deliberate changes:** speed, and one limit. A program with more than 4 GB of live array elements in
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
| Operators have no position | Read `stmt.BinOp` and `stmtLine` | Only statements have a line; no column. **Out of date for division and remainder, see below** |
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

| The VM cannot be stopped mid-run | `grep -rnE 'ctx\.(Done|Err)|context\.' internal/vm` | Nothing outside tests |
| A compiled loop blocks Go's collector | Asked for one during a 1.5 billion-turn loop | 1.7 to 1.9 s with the stop word, 0.9 to 1.5 ms with `poll` |
| **One configuration meets speed, stopping and collection** | The spike with `poll` checking the context, best of 4 | Life 1.66 ms against 32.6 on the VM (**19.7×**, target 10×); endless loop stopped 52 ms after a start with a 50 ms deadline; collection 1.5 ms; 97,574 calls compared, all match |
| Division has a column in Statement IR | Read `internal/gen/lower/div_pos.go`, `Proto.DivPos` in `image.go` | Yes, `BinOp.Pos` is `file:line:col`, added since the earlier row that says there is none. Other errors have a line only |
| The run's context reaches the VM | Read `run.go:528`, `batch.go:87`, `runner/vm.go` | `machine.Effects` is the `EffContext` that holds `GoCtx`. `internal/vm` itself never reads it |
| Statement IR does not reach the VM or the image | `go list` of the imports of `internal/vm` and `internal/bytecode` | Neither imports `internal/gen/stmt`. The runner has the program |
| The setting has a home | Read `internal/config/compiler.go` | Yes, names and registry entries are there |
| Records, views and loop forms can be compiled this way | Spike: `nbody`, `align`, `similarity`, `montecarlo` | Records are 8 bytes per number in a row; `_list_tail` moves the address by one stride; `map`, `foldl`, `mapAccumL`, `zip`, `range`, `toList` and list literals work. `::` as a constructor was **not** tried and is refused |
| `bytes` looks like a list of `int` | Read `projectTCon` in `typeres.go` | Yes, so it needs its own mark |
| `poll` costs little, except in the tightest loops | Same benchmarks | Against the stop word: Life 1.66 ms (1.70), `fib(25)` 0.48 (0.45), loop 1.03 (1.27), packed Life 1.89 (1.16; the VM needs 18.7) |
| Array and list types are the same in Statement IR | Read `lower/typeres.go` and `stmt.SliceType` | Both project to `SliceType{Elem}` |
| wazero compiles on every platform we release | Read its `platform.go` and our `release.yml` | Yes: Linux and macOS on amd64 and arm64, Windows on amd64. amd64 needs SSE4.1 |
| The browser build has neither VM nor runner | `go list -deps ./cmd/wasm` | No `internal/vm`, `internal/runner` or `internal/bytecode` |
| Records and lists can be compiled this way | Spike, M-NUMERIC-WORKLOADS Phase 1 | `nbody` 13×, `align` 15×, same answers |

## Success Criteria

- [ ] Life runs at least 10× faster with all checks on, `poll` included (19.7× in the spike): TST-KERNEL-01
- [ ] Every row of the behaviour table matches the evaluator: TST-KERNEL-02
- [x] No outcome changes in the parity corpus: TST-KERNEL-03
- [x] Ineligible functions are named with a reason: TST-KERNEL-04
- [x] A long loop over arrays does not grow memory: TST-KERNEL-05
- [x] A long compiled loop does not hold up the rest of the process, and can be stopped: TST-KERNEL-06, TST-KERNEL-08
- [x] Compiled code can reach nothing but maths: TST-KERNEL-09
- [x] The 4 GB limit never changes a result: TST-KERNEL-10
- [ ] A program that does little pays nothing: TST-KERNEL-07

## Testing Strategy

| ID | Level | Given / When / Then |
|---|---|---|
| TST-KERNEL-01 | benchmark | Given the frozen Life workload, when compiled and VM runs alternate, then the digest matches and time falls at least 10× |
| TST-KERNEL-02 | unit | Given one program per row of the behaviour table, when both engines run it, then value or error code and position match |
| TST-KERNEL-03 | property | Given the parity corpus and random typed functions, when both engines run them, then outcomes match |
| TST-KERNEL-04 | unit | Given a function with an effect, a closure outside the loop forms, or a string, when compiled, then it stays on the VM and `disasm` gives the reason |
| TST-KERNEL-05 | unit | Given a tail-recursive array loop, when it runs 10 and 10,000 steps, then the module's memory is the same size |

| TST-KERNEL-06 | integration | Given a compiled loop of several seconds, when a collection is asked for and Ctrl-C is sent, then the collection ends within 50 ms and the program stops |
| TST-KERNEL-08 | integration | Given an endless compiled self tail call and an endless `foldl` in a process that stays alive, when their context is cancelled, then each call returns the context's error within 100 ms and the next call works |
| TST-KERNEL-10 | integration | Given a memory limit of a few pages, when the same calls run before warm-up, after it, and with compilation off, then values and errors are the same |
| TST-KERNEL-09 | unit | Given any generated module, when its import section is read, then it holds only `poll` and listed maths functions |
| TST-KERNEL-07 | benchmark | Given `hello` and the median corpus program, when the setting is on and off, then times differ by less than 2% |

## Non-Goals

- Strings, maps, variants, closures, and records that hold more than one sequence
- A browser version. The browser already runs WebAssembly, so this is possible later
- Several cores

## Review Log

Two rounds on 2026-12-25, both blocked, all objections accepted. The second round used the last review the process allows,
so its fixes have not been reviewed again.

| Round | Reviewer | Objection | Answer |
|---|---|---|---|
| 1 | codex:gpt-6.3-astra | An endless compiled loop cannot be stopped, and speed was measured in another configuration | `poll` checks the context. All three measured together |
| 2 | gemini-4-neon | Wiring, `disasm` files, division position and Phase 2 premises were not verified | "How the parts are connected", and new rows in the log |
| 2 | codex:gpt-6.3-astra | The 4 GB limit makes a result depend on when a function was compiled | The call runs again on the VM |

Two other reviewers could not be reached (Ollama Cloud is paused on this machine until 2027-01-06).

## Risks & Mitigations

| Risk | Mitigation |
|---|---|
| A third engine drifts from the other two | A small eligible subset, differential tests on every run of CI, and no feature is added to it alone |
| Moving live arrays is wrong or slow | TST-KERNEL-05 checks memory stays flat; the spike includes the move in its timing |
| Copying arrays eats the gain | Measured in Phase 0, before the dependency is taken |
| wazero stops being maintained | Kernels are optional: removing the package returns every function to the VM |
