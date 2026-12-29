# M-KERNEL-HOT-ONLY: compile only the functions in which the time goes

**Status**: Done 2026-12-28. On by default from the first release after v1.8.0, decided by Mark on 2026-12-29
**Target**: v1.8.0, behind `AILANG_COMPILE`
**Priority**: P1
**Estimated**: done
**Dependencies**: [M-KERNEL-CEILING](../../planned/v1_7_0/m-kernel-ceiling.md), which asked for this step
**Planner-Lane**: opus-required

## Problem

With `AILANG_COMPILE=on` everything that could be compiled was compiled once a program had made 20,000 calls. `docparse` compiled
535 functions, used almost none, and took about 75 ms (14%) longer.

## Solution

The VM counts calls, as it did before. After 10,000 calls it looks at its stack once in every 251 calls and notes the functions that run.

1. A function seen in 80 samples is **due**. It is analysed then, and only then.
2. A due function is compiled when it is **called again**, with the others that are due and with what they call. One that
   runs long but is never called again would gain nothing.
3. If a busy function cannot be compiled (`main`, or one with effects), the functions it calls are **guesses**. They are compiled when
   one of them is called.
4. Compiling has a **price**: 16 samples for each function compiled so far or now, plus 3 functions for each module. A program that would
   compile many functions must run longer first, so compiling stays a bounded part of its time.
5. There are at most 8 modules. A function that the VM had to take back is not entered again.

With `off` nothing is counted that was not counted before. `always` still compiles everything before the first call.

The thresholds were chosen by measurement. 20 to 160 samples, and a first sample after 5,000 to 20,000 calls, gave the same results within
noise. Without a price three short package programs were 9 to 20% slower. 16 samples keep them within the bar; `glm`, which compiles
over 100 functions, takes about 0.7 to 0.8 s instead of 0.6 s for it, against 7 s on the VM.

**Tried and dropped:** crediting a lambda's time to the function that contains it. It changed nothing.

## On against off

Same method and groups as [M-KERNEL-CEILING](../../planned/v1_7_0/m-kernel-ceiling.md), with the packages added: alternating pairs, medians, one program at a
time. "Same" is within 3% or 2 ms, or not confirmed by the fastest runs. CPU time. Numeric programs and most package benchmarks: 5 pairs, some
while other sessions used the machine. All other rows, and every numeric program near the bar: 9 pairs on a quieter machine.

| Group | Runs that are looked at | Faster | Same | Slower |
|---|---|---|---|---|
| `benchmarks/numeric` | 23 of 23 | 19 | 3 | 1 (`sudoku`) |
| `ailang-packages`, own tests and examples | 9 | 3 | 6 | 0 |
| `ailang-packages`, benchmark programs written for this | 14 | 12 | 0 | 2 (`ode`, `optim`: 3 ms) |
| `examples/runnable` | 4 of 316 | 0 | 3 | 1 (`xml_walk_perf`: 4 ms CPU, wall time the same) |
| Eval solutions | 8 of 469 | 0 | 8 | 0 |
| `ailang-parse` | 15 of 156 | 0 | 14 | 1 (`verify_redaction`: 4% CPU, wall time the same) |

- **Gains:** numeric programs that gain take 5 to 65% of their time on the VM, as before. `similarity` now gains too (0.59). Packages: `glm` 6.9 s to 0.7 s,
  `linalg` 457 to 88 ms, `eigen` 342 to 80, `dist` 228 to 80, `fft` 230 to 85, `surv` 324 to 108, `quant` 311 to 83, `hypo` 121 to 82.
- **Real programs:** the 15 `ailang-parse` runs change by 2 ms CPU and 4 ms wall time in the median. Before, all were slower by 49 to 87 ms.
- **Start-up:** 41 pairs each of `hello`, `factorial`, `adt_option` and `zip_archive_on_disk`: no difference above 0.1 ms.
- **Runs that are never looked at:** a sample of 50, 3 pairs each: all the same.
- **Memory:** within 8 MB for ordinary programs. Largest rises: `optim` 59 to 72 MB, `epidemic` 121 to 132, `sudoku` 67 to 75. Large falls: `glm` 3.2 to
  1.3 GB, `tone_finder` 2.4 to 0.5 GB, `linsolve` 1.5 to 0.6 GB.
- **Output, errors and exit codes:** 1,217 runs, 122 of which stop with an error. 1,214 are the same. `uuid`, `xml_walk_perf` and
  `mcp-oauth/flow_integration_test` print random or time values and also differ between two runs with `off`.

`sudoku` was 5 to 6% slower. Most of that was not compiling: once something was compiled, every direct call took a detour, also calls of functions
that were not. The dispatch loop now checks this itself, which left 3 to 4% (21 pairs). The table was measured before that change, which was
timed on nine programs: it changed no gain, and nothing with `off`. `verify_redaction` was 1% slower then.

## The bar for a default

| Condition | Met? |
|---|---|
| (a) No ordinary program slower by more than 5% and 5 ms, on a repeat run too | Yes. `sudoku`, a numeric benchmark, is 3 to 4% slower |
| (b) Programs that gained before keep their gains | Yes, except that `chess_perft` gained 4 ms before and is now the same |
| (c) No difference in output or errors | Yes, in everything that was run |
| (d) Peak memory not noticeably higher | Yes for ordinary programs. Up to 13 MB more in a few numeric ones |

## What else a default needs

*Done 2026-12-29:* points 1 and 3. By default a system without compiled code stays on the VM, and a fault of the compiler gives a warning and the VM's
result (`internal/runner/kernels.go`, `TestKernelIsTheDefault`, `TestKernelCompilerFault`). `on` and `always` are still an error there. They
were meant to be before, but the program ran on the evaluator without a message. CI has the job `compiled-code-arm64`.

The full test suite with the new default found two faults. Compiled code did not count a function argument that it writes in place as a call, so a
recursion through `map` got twice the limit (`framesInPlace` in `internal/kernel/host.go`, `TestKernelDepthThroughCallbacks`). And `partition`
asked its function twice for each element, which doubles the time per level if that function recurses through `partition`.

1. **Platforms without a wazero compiler.** wazero generates code on amd64 with SSE4.1 and on arm64, for Linux, macOS, Windows and some BSDs. That covers
   all five released builds. Elsewhere, and where the system forbids executable memory, `on` **stops with an error**. As a default it must
   run on the VM instead.
2. **wazero bugs.** We use 1.12.0, the latest release. Open issues that give wrong results, checked against the instructions we generate:

   | Issue | Processor | Can it affect us? |
   |---|---|---|
   | [2588](https://github.com/wazero/wazero/issues/2588), remainder | arm64 | Avoided: we compute remainders without that instruction. Fixed in wazero after 1.12.0 |
   | [2516](https://github.com/wazero/wazero/issues/2516), [2590](https://github.com/wazero/wazero/issues/2590), Rust programs | arm64 | No (found 2026-12-29): the same bug as 2588, and we do not use that instruction |
   | [2620](https://github.com/wazero/wazero/issues/2620), `0 >= (x & mask)` unsigned | amd64 | Not found in our code: an index check has this comparison, but its right side is not a mask. `TestKernelFirstElement` watches it |
   | [2555](https://github.com/wazero/wazero/issues/2555), copysign | amd64 | No: we call Go for it |
   | [2545](https://github.com/wazero/wazero/issues/2545), popcnt on old processors | amd64 | No: we do not generate it |

   Checked on 2026-12-29 on an M4 Max: the module of 2516 and both modules of 2590 fail with 1.12.0. With 1.12.0 plus only the fix for 2588
   (`89079b916`, wazero pull request 2508) all three give the interpreter's results, and so they do with wazero `main` (`403749ff3`).
   Upgrade when a release has the fix. Until then the rule in `internal/kernel/expr.go`, no remainder instruction, has to stay.
3. **CI on arm64.** The tests of compiled code run on amd64 in CI, and on arm64 only on the development machine. The arm64 bugs above are
   a reason to run them there too.
4. **The browser build** does not contain the compiler. It stays on the VM and needs no change.
5. **`serve-api` and Go embedding** run on the VM and do not compile. A default would not change them.
6. **Turning it off:** `AILANG_COMPILE=off`, for one run or for good. There is no command-line flag. If compiled code fails where the VM does not, the
   error names this setting. A wrong result would give no such hint.

## Tests

- `TestKernelHot*`: what is compiled and when, late phases, the limit on modules, the price, functions taken back, and six VMs at once under the race detector.
- Each rule was broken on purpose. Every break is caught, except one that changes nothing a program can see (a copy kept as protection).
- Random programs that move to compiled code at a different moment each: about 147,000 calls compared with the VM while this was
  built, 14,400 of them on the final code. No difference.
- `vm-parity` with `off`, `on` and `always`: 415 programs, 0 failed.
