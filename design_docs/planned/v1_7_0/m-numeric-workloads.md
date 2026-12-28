# M-NUMERIC-WORKLOADS: find out what fast number code would make possible

**Status**: Planned. Phase 1 done 2026-12-25: three of five programs pass, so the rule says build. **Mark approved building it, and wazero, on 2026-12-25**
**Target**: v1.8.0 for what is left (v1.7.0 was released 2026-12-28)
**Priority**: P1
**Estimated**: one session for Phase 1. Phase 2 is estimated in M-WASM-NUMERIC-KERNELS and revised from the results
**Dependencies**: [M-WASM-NUMERIC-KERNELS](../v1_6_0/m-wasm-numeric-kernels.md) Phase 0, done
**Planner-Lane**: codex-ok

## Problem Statement

The [Phase 0 spike](../v1_6_0/m-wasm-numeric-kernels.md#phase-0-result-2026-12-25) made Game of Life 16× faster, but
296 of the 355 programs it counted run no function that could be compiled. That count cannot tell us whether number
code is worth compiling: nobody writes a simulation in a language that is too slow for one, so our own corpus holds
few of them. We need programs that people would want and would not choose AILANG for today.

## Goals

**Primary goal:** decide with evidence whether to build numeric compilation, and what it must support first.

**Success metrics:**

- Five programs, written the way the AILANG prompt teaches, each with a plain Python version that gives the same answer.
- For each: whole-program time on the VM, on the spike's compiler and in Python, and the reason for every refused function.
- A decision by the rule below, which was written before anything was measured.

## The programs

| Program | Stands for | Natural AILANG form |
|---|---|---|
| `nbody` | Physics simulation | Records for bodies, a list of five, float arithmetic, `sqrt` |
| `blur` | Image processing | `Array[int]` pixels, a loop over positions, a 3 × 3 window, then edge detection |
| `montecarlo` | Risk and pricing | A seeded generator, `log`, `cos` and `exp`, one long loop |
| `similarity` | Search over embeddings | Vectors in arrays, `std/array` `dot`, ranking |
| `align` | Sequence matching | One row of scores after another, integer maximums |

**Rules for writing them**

1. Write natural AILANG first, and freeze it before it is compiled. Do not change a program to suit the compiler.
2. Use the standard library where a user would. `dot` is already native, so `similarity` may gain nothing, and that
   would be a result.
3. Python uses the same method and only its standard library. NumPy is a different comparison, for Phase 4.
4. Sizes are chosen so that Python takes roughly 0.3 to 2 seconds. Start-up then does not decide the result.

## The decision rule

A program **passes** when, from start to finish, compiled code is at least **5× faster than the VM** and **faster than
Python**.

- **Three or more pass:** build M-WASM-NUMERIC-KERNELS.
- **Fewer pass:** look at why. If the refused functions share one or two missing features, estimate them, add them to
  the spike and measure again, once. If they do not, stop.

The spike may first gain the scalar maths functions a numeric compiler plainly needs (`sqrt`, `intToFloat`, `floor`, `log`
and so on). Records, lists and variants are not in that group: supporting them is a finding, not a repair.

When a program is refused because of its data layout, a second version using arrays may be written to see what is
being lost. It is reported separately and never counts as a pass.

## Phase 1 result (2026-12-25)

M4 Max, whole programs from start to finish, median of 7 alternating runs. All engines print the same answers.

| Program | VM | Python 3.14 | Compiled | vs VM | vs Python | Pass |
|---|---|---|---|---|---|---|
| `nbody` | 477 ms | 222 ms | 37 ms | **13.0×** | **6.1×** | yes |
| `blur` | 1,223 ms | 969 ms | 106 ms | **11.5×** | **9.1×** | yes |
| `align` | 833 ms | 197 ms | 55 ms | **15.1×** | **3.6×** | yes |
| `montecarlo` | 498 ms | 599 ms | 139 ms | 3.6× | 4.3× | no, below 5× |
| `similarity` | 217 ms | 404 ms | 221 ms | 1.0× | 1.8× | no |

**This was the second measurement, which the rule allows once.** In the first, only `blur` passed: 11.9× the VM and 9.5× Python.
`nbody`, `montecarlo` and `align` were refused for two shared reasons, records of numbers and lists of them. Both were added
to the spike, in about 500 lines. The programs were not changed, apart from `ailang fmt` before the first measurement.

**What it shows**

- **Records and lists of numbers are part of the minimum.** With only numbers and arrays, as M-WASM-NUMERIC-KERNELS was
  scoped, one program in five gains. Natural AILANG keeps numbers in records and lists.
- **`montecarlo` leaves compiled code for `log`, `cos` and `exp`,** which are Go functions so that results stay the same to
  the last bit. That is the likely reason it gains less; it was not measured separately.
- **`similarity` is already served.** Its time is in `dot`, which is native, and today's VM beats plain Python on it.
- **Small functions must not be entered from the VM.** In the first measurement `align` got 0.8×, because the VM crossed into
  compiled code for `maxInt`. The spike now enters only functions that loop.
- **Still far from Rust where it matters less:** `align` takes 7.5 ms in Rust. About 20 of the 55 ms is starting `ailang`.
- **No change elsewhere:** hello and map-based Life are the same, chess gains 1.3×. `vm-parity` differs on 2 of 375 programs,
  both the wording of the recursion error, which the spike simplifies.

**How far to trust it.** One author chose and wrote all five, and the two features were picked because these programs needed
them. Phase 2 must therefore include at least three new programs, written by somebody or some model that has not seen the
compiler, before the feature is announced.

## High-Impact Decisions

| Decision | Why High Impact | Chosen By | Deadline | Change Cost |
|---|---|---|---|---|
| Build numeric compilation | A second way to run code, for good | **human**: approved 2026-12-25 | done | high |
| wazero as a dependency | Third-party code and about 4 MB in every binary | **human**: approved 2026-12-25 | done | medium |
| The pass mark | Set before measuring | agent | written above | low |

### Design Freeze

Nothing is open. Both human decisions were made on 2026-12-25.

## Solution Design

- [x] **Phase 1, demand test.** The five programs, Python versions, a runner, results in this document.
- [ ] **Phase 2, build** (only if the rule says so). M-WASM-NUMERIC-KERNELS Phases 1 to 3, with its scope set by these
      programs and the gaps Phase 0 found: a stop word instead of wazero's check, arrays told apart from lists, and
      compiling only functions that turn out to be busy.
- [ ] **Phase 3, one engine.** [M-VM-SINGLE-ENGINE](m-vm-single-engine.md) runs alongside, so that compiled code is
      checked against one engine in the product and not two.
- [ ] **Phase 4, publish.** The programs become examples and a documentation page with honest times against Python,
      NumPy and Rust.

[M-STARTUP-TIME](m-startup-time.md) Phases 2b and 3 come after M-VM-SINGLE-ENGINE Phase 2, which they depend on. They help
every program and are not part of this document.

### Files to Modify/Create

- `benchmarks/numeric/` - the five programs, their Python versions, `run.py` and a README

## Axiom Compliance

| Axiom | Score | Justification |
|---|---|---|
| A1: Determinism | 0 | Every program is seeded; both languages must print the same answer |
| A2, A3, A4 | 0 | Pure functions, plus `IO` to print |
| A5: Verification | +1 | An independent Python version checks each answer |
| A6: Concurrency | 0 | None |
| A7: Machines First | +1 | Tests the natural form, the one a model writes from the prompt |
| A8: Minimal Syntax | 0 | None |
| A9: Cost Visibility | +1 | Publishes what number code costs today |
| A10, A11, A12 | 0 | None |

**Net score: +3**, no −1.

## Conflict Surface

Phase 1 adds programs and touches no compiler, type checker or runtime file. Phase 2 has its own Conflict Surface in
M-WASM-NUMERIC-KERNELS.

## Verification Log

| Claim | Check | Result |
|---|---|---|
| 296 of 355 programs run nothing eligible | Counted instructions per function under `vm-parity`, 2026-12-25 | As stated |
| `dot`, `axpy`, `scale`, `sum` are native | `grep '^export' std/array.ail` | They call `_array_f_*` built-ins |
| `sqrt`, `log`, `cos`, `exp` exist | `grep '^export' std/math.ail` | Yes, `_math_*` built-ins |
| No numeric workload of this kind exists | `ls benchmarks/workloads benchmarks/*.yml examples` | None. `benchmarks/workloads` has hello, lists, an effect round trip and type checking |

**Quorum:** not run. No trigger applies: no freeze item for Phase 1, no shared machinery, no banked data, no external service.

## Success Criteria

- [x] AILANG and Python print the same answer for all five: TST-NUM-01
- [x] VM and compiled code print the same answer for all five: TST-NUM-02
- [x] Results and refusal reasons are in this document, and the rule is applied as written: TST-NUM-03

## Testing Strategy

| ID | Level | Given / When / Then |
|---|---|---|
| TST-NUM-01 | integration | Given one size, when `run.py` runs both languages, then the printed answers are equal text |
| TST-NUM-02 | integration | Given the spike binary, when compiled code is on and off, then the printed answers are equal text |
| TST-NUM-03 | review | Given the results table, when the rule is applied, then the decision follows from it |

## Non-Goals

- Competing with NumPy, BLAS or a GPU
- Tuning the VM for these programs

## Risks & Mitigations

| Risk | Mitigation |
|---|---|
| We choose programs that suit the compiler | Natural form first, frozen before compiling |
| Floats print differently in the two languages | Compare fixed-point integers made from the final result |
| Go and C maths libraries differ in the last bit | Seen as a difference in the answer. Then round further, and say so |
