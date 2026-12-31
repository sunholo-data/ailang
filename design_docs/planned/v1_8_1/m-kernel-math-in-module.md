# M-KERNEL-MATH-IN-MODULE: sin, cos and exp without leaving the module

**Status**: Phases 1–3 Implemented (all `std/math` functions — trig, exp/log/pow, hyperbolic, inverse trig, misc/predicates, and special functions `lgamma`, `erf`, `erfc` — emitted in-module, bit-identical to `internal/mathx` / Go stdlib over the full sweep corpus + SHA-256 goldens; `hostFuncs` shrunk to the 4 irreducible non-math imports: `poll`, `toInt`, `sameString`, `findString`). Measured on macOS arm64 on 2026-12-31: **the go/no-go target of 2× the `sqrt` row is missed, at about 3.3×**, but every function measured is faster than as a host call
**Target**: a release after v1.9.0 (Phase 1 landed 2026-12-30; Phases 2–3 landed 2026-12-31)
**Priority**: P1 (High) — compiled code is on by default since v1.9.0, and this is the gap that keeps numeric code from its gain
**Estimated**: 8–10 days of agent time in three tranches (Phase 1 alone: ~4 days), plus ~900 lines of tests
**Dependencies**: [M-KERNEL-HOT-ONLY](../../implemented/v1_8_0/m-kernel-hot-only.md) (implemented v1.8.0) — this doc keeps the compiled-code lane; it does not change how the VM compiles
**Planner-Lane**: opus-required

## Problem Statement

With `AILANG_COMPILE=on`, a call of `sin` or `cos` from compiled code costs about **23 ns**, and
`exp` about **30 ns** (reported on AILANG v1.8.0, macOS arm64). The rest of a tight numeric loop
costs about 3 ns per turn. So a loop that calls a transcendental gains only about **2×** from
compiling, where a loop of arithmetic gains 8× or more (`plain` 20 ms → 3 ms on the same machine).

**The mechanism.** Compiled code is WebAssembly (the `kernel` package), and every `std/math`
transcendental is an *imported host function*: `hostFuncs` in `internal/kernel/library.go`
wraps `internal/mathx` functions as `wazero/api.GoFunc`s (`internal/kernel/host.go`,
`Module.load`), and `gen.maths` (`internal/kernel/library.go:328`) emits `call` to the import
(`compile.go:342`). Each call leaves the module, goes
through `api.GoFunc.Call`, runs the Go function, and returns. In a CPU profile of the
`hidden_signal` demo (sunholo-data/ailang-demos#9), `wazero/api.GoFunc.Call` accounts for
**14% of samples**, about half of it in `internal/mathx.Cos`.

**Reproduction** (the repro program is in the Appendix; 1,000,000 loop turns, best of 5):

| Loop body | off | on | gain |
|---|---|---|---|
| `x * 0.5 + 0.3` | 20 ms | 3 ms | 6.7× |
| `sqrt(x) * 0.5 + 0.3` | 40 ms | 7 ms | 5.7× |
| `cos(x) * 0.5 + 0.3` | 53 ms | 26 ms | **2.0×** |
| `sin(x) * 0.5 + 0.3` | 53 ms | 26 ms | **2.0×** |
| `exp(0.0 - x) * 0.5 + 0.3` | 62 ms | 34 ms | **1.8×** |

(Reported numbers, macOS arm64, v1.8.0. Re-measured in-session on this Linux x86_64 VM with the
same v1.8.0 binary: `plain` 4–5 ms, `sqrt` 10–11 ms, `sin` 62 ms, `cos` 64–65 ms,
`exp` 62–65 ms — the same shape, the host boundary dominating. `sqrt` is the in-module lower
bound: it is one wasm instruction, `f64.sqrt`.)

**In a real program:** the model-error loop over 2,048 samples makes five such calls per
sample: **0.80 ms** with compiled code off, **0.34 ms** on, **0.046 ms** in NumPy. A Python
loop calling C `libm` (`sin` at ~25 ns/call) is at parity with — and for `exp`, faster than —
compiled AILANG. That is the wrong side of the comparison for a language whose stated purpose
is a fast execution substrate for AI-generated numeric code.

**Impact:** any AI-generated program doing signal processing, statistics, geometry or ML-style
numerics from `std/math` — exactly the workload [M-NUMERIC-WORKLOADS](../v1_7_0/m-numeric-workloads.md)
says to optimize — loses most of the compiled-code gain, silently. Nothing refuses, nothing
traces; the program is just 3–5× slower than it should be.

## Goals

**Primary Goal:** compiled code computes the `std/math` transcendentals **inside its own module**,
with results **bit for bit the VM's** (`internal/mathx`), at a per-call cost within a small factor
of an in-module arithmetic op instead of a host round trip.

**Success Metrics:**

- The repro's `sin`, `cos` and `exp` rows drop to ≤ 2× the `sqrt` row (~≤ 15 ms from 26 ms,
  macOS arm64) — measured, with the machine and runs stated.
- Every ported function's wazero-executed output is **bit-identical** to `internal/mathx` over
  the full mathx sweep corpus (20,000 seeded inputs plus special values per function), pinned
  by the same SHA-256 digests as `internal/mathx/golden_test.go`. Zero tolerance, zero diffs.
- `vm-parity` with compiled code `off`, `on` and `always` still fails 0 of its programs
  (the M-KERNEL-HOT-BUDGET bar: 415 programs).
- A program whose compiled functions reference no ported math emits **no** math code and starts
  no slower: helpers are written on first reference (lazy), and `encode` of a math-free module is
  byte-for-byte what it is today except the shrunken import list.
- `TestImports` (TST-KERNEL-09) still pins the import surface exactly: it shrinks as tranches land.

## High-Impact Decisions

| Decision | Why High Impact | Chosen By | Deadline | Change Cost |
|----------|-----------------|-----------|----------|-------------|
| Port the mathx algorithms into the kernel's existing wasm emitter (lazily-emitted `helper`s), not embed a Go-compiled wasm blob and not a bytecode interpreter | This is the whole architecture: it decides binary size, build tooling, and whether the results can be *proven* identical rather than hoped identical | human | design | high |
| Bit-for-bit parity with `internal/mathx` is a hard gate per function; any port that cannot reproduce the exact corpus bits **stays on the host import** | A "close enough" port would make compiled and VM runs of the same pure program disagree in the last bit — an A1 (Determinism) violation, and the reason mathx exists (issue #1465) | human | design | med |
| All of `mathFuncs`, `mathFuncs2` and `mathPreds` is the end state, landed in tranches; trig + exp first | Scope decides what a v1.8.1 user gets: the brief and the demo profile name sin/cos/exp, but the same boundary cost hits pow/lgamma/erf users identically | human | design | med |
| Ported names **leave** the host import list (imports shrink per tranche), they do not stay as dead imports | Dead imports keep the boundary in `TestImports`' surface forever and misstate what compiled code can reach | human | design | med |
| `poll`, `toInt`, `sameString`, `findString` stay host imports | `poll` is how Go regains control (GC, context); `toInt` exists because float→int64 outside range is CPU-dependent and wasm `i64.trunc_f64_s` traps; the string helpers read the module's own memory from Go | compiler | design | low |
| No new user-visible switch: the in-module path applies wherever compiled code runs (`off`/`on`/`always` unchanged) | A switch would fork the semantics of a pure program by configuration; there is nothing to switch *to* — the results are the same bits | human | design | low |
| Tranche order and the acceptance of Phase 3 (special functions: `lgamma`, `erf`, `erfc`) | Phase 3 is the largest and least demo-relevant port; it must not hold the release hostage | human at review | design | low |

### Design Freeze

Before implementation begins, these must be resolved:

- [x] Mechanism: ported math is emitted through the existing `helper` machinery (`internal/kernel/memory.go`), written on first reference, called by index
- [x] Bit-for-bit parity with mathx over the mathx sweep corpus is the per-function gate; failure falls back to the host import, per name
- [x] Ported names are removed from `hostFuncs` as each tranche lands; `TestImports` is updated with the tranche
- [x] `poll`, `toInt`, `sameString`, `findString` are not ported
- [x] No new env var, flag or mode
- [ ] Tranche 2/3 order and whether Phase 3 lands in v1.8.1 or the next — human confirms at review

## Solution Design

### Overview

The kernel package already emits module-internal functions that no source function stands for:
the `helpers` of `internal/kernel/memory.go` (list and array primitives, sort steps, equality),
allocated after the imports and the program's functions, written on first reference. Ported math
is exactly that: a table `name → {params, results, emit body}` where each body is the mathx
algorithm transliterated into the existing `gen` wasm builder, and `gen.maths` calls the helper
index instead of `call`-ing a host import.

The core insight that makes this safe: **`internal/mathx` exists to force what WebAssembly gives
for free.** mathx's doc comment says its every product is wrapped in `float64(...)` so no
architecture can fuse it into an FMA, and its canonical values are "the Go pure-Go algorithm
with no fusion" — the bits Go's `math` returns on `GOARCH=wasm`. WebAssembly 1.0 has **no fused
operations at all**: `f64.add`, `f64.mul`, `f64.div` are each a separately-rounded IEEE 754
binary64 operation, on every host, and `i64` arithmetic is exact. So a faithful transliteration
of the mathx algorithms (same coefficients, same branches, same special cases) produces the
canonical bits *by construction* — the port is not an approximation of the VM's math, it is the
same algorithm under a stricter no-fusion guarantee than the Go version has.

### Architecture

**Components:**

1. **`internal/kernel/math.go`** (new): the `mathWasm` table, `map[string]mathWasm` where
   `mathWasm{params, results []byte; body func(h *gen)}`, one emitter per ported name, plus the
   shared sub-emitters (`reduceOctant`, the Payne–Hanek `trigReduce`). Everything the algorithms
   need is expressible in the builder today: `f64c` constants, `op` with the f64/i64 opcode
   constants of `wasm.go`, `open`/`end` for control flow, locals via the helper generator, and
   the reinterpret ops (`i64.reinterpret_f64`, `f64.reinterpret_i64`) for `math.Float64bits` /
   `Float64frombits`; `math.IsNaN` is `f64.ne` of the value with itself; `i64.clz` stands in for
   `bits.LeadingZeros64`, `i64.mul` for the low half of `bits.Mul64`.
2. **`internal/kernel/library.go`**: `gen.maths` and the two-argument arm route a ported name to
   `c.mathCall(name)` (emit args, `call` helper index) before falling back to `c.host(name)`;
   `isMaths` recognizes ported names too.
3. **`internal/kernel/library.go` / `host.go`**: `hostFuncs` (`library.go:91`) drops each name
   as its tranche lands. Everything downstream of `len(hostFuncs)` — `newHelpers` base,
   `encode`'s import section and type count — reallocates automatically (verified: all index
   math derives from `len(hostFuncs)`, `len(fs)`, `len(hs)` at `select.go:161` and
   `wasm.go:138–170`).
4. **`internal/kernel/math_test.go`** (new): the parity harness — for each ported name, run the
   emitted helper through wazero over the mathx sweep corpus and compare `math.Float64bits` of
   every output against `mathx` on the same host; plus a digest check against the pinned SHA-256s
   of `internal/mathx/golden_test.go`.

**What it does not touch:** the VM (`internal/vm/builtins_math.go` still calls mathx directly —
the VM path is unchanged); `Available`, `poll`, `Options`, the hot-tracking of
[M-KERNEL-HOT-BUDGET](../../implemented/v1_9_0/m-kernel-hot-budget.md); the evaluator. There is no Go backend to keep in
parity (removed in #2389) — parity means evaluator and strict VM, and this design changes neither.

### Implementation Plan

**Phase 1: Mechanism, harness, trig + exp** (~4 days — implemented 2026-12-30)
- [x] `mathWasm` table + `mathCall` routing in `gen.maths`; ported names removed from `hostFuncs`
- [x] Parity harness reusing the mathx corpus; per-function digest pins (`internal/kernel/math_test.go`)
- [x] Port `sin`, `cos`, `tan` (shared Cody-Waite fast reduction + Payne-Hanek `trigReduce`), `exp` (`internal/kernel/math.go`, `internal/kernel/math_trig.go`)
- [x] `TestImports` updated; repro measured on Linux x86_64 (`cos` 76.2 → 39.1 ms, `sin` 71.4 → 39.0 ms, `tan` 77.4 → 43.4 ms, `exp` 76.6 → 49.7 ms vs `sqrt` 11.7 ms on 2.0 GHz Xeon; macOS arm64 measurement pending)
- [ ] Go/no-go: macOS arm64 repro row ≤ 2× the `sqrt` row on rig hardware. **Missed.** Milliseconds on an Apple M4 Max, 2026-12-31:

      | | `sqrt` | `sin` | `cos` | `tan` | `exp` | `pow` |
      |---|---|---|---|---|---|---|
      | host calls (v1.10.0) | 6 | 25 | 25 | 29 | 33 | 60 |
      | in the module, as first landed | 6 | 35 | 35 | 37 | 42 | 86 |
      | with saturating conversions | 6 | 20 | 20 | 22 | 26 | 54 |

      As first landed they were *slower* than host calls: on ARM, wazero clears and reads the floating-point status register
      around each `i64.trunc_f64_s`. `TestNoTrappingFloatToInt` keeps that instruction out.

**Phase 2: The rest of the everyday family** (~3 days — implemented 2026-12-31)
- [x] `log`, `log10`, `log2`, `log1p`, `expm1`, `tanh`, `sinh`, `cosh`, `asinh`, `acosh`, `atanh` (`internal/kernel/math_log.go`, `internal/kernel/math_hyperbolic.go`)
- [x] `asin`, `acos`, `atan`, `atan2`, `hypot`, `copysign`, `round`, `pow`, `cbrt`, and the
      `mathPreds` (`isInf`, `isFinite`) (`internal/kernel/math.go`, `internal/kernel/math_invtrig.go`, `internal/kernel/math_log.go`)
- [x] Full bit-parity sweep + SHA-256 golden digest checks (`internal/kernel/math_phase2_test.go`), end-to-end VM-vs-WASM parity (`internal/runner/kernels_math_test.go`), and `TestImports` shrunk to 7 host imports (`poll`, `toInt`, `sameString`, `findString`, `lgamma`, `erf`, `erfc`)

**Phase 3: Special functions** (~3 days — implemented 2026-12-31)
- [x] `lgamma`, `erf`, `erfc` (`internal/kernel/math_special.go`, sharing `math:erfP0Q0`, `math:erfP1Q1`, `math:erfcRS`, `math:sinPi`, `math:exp`, `math:log`, `math:sin`, `math:cos`)
- [x] Full bit-parity sweep + SHA-256 golden digest checks (`internal/kernel/math_phase3_test.go`), end-to-end VM-vs-WASM parity (`internal/runner/kernels_math_test.go`), and `TestImports` shrunk to the 4 irreducible non-math host imports (`poll`, `toInt`, `sameString`, `findString`)

**Measurement and docs** (~1 day)
- [ ] Before/after table on the repro and on `hidden_signal`'s PNG stage; CHANGELOG entry when
      shipped; this doc moves to `implemented/`.

### Pipeline Pass Coverage

This design does not add or modify a compiler pipeline pass (it changes code *emission inside*
the kernel, not the elaboration/lowering pipeline), so the contract-expression checklist does
not apply. The regression surface is the kernel ↔ VM parity suite instead — see Testing Strategy.

### Files to Modify/Create

**New files:**
- `internal/kernel/math.go` (~900 LOC across the three tranches; Phase 1 ~350) — ported algorithms as helper emitters
- `internal/kernel/math_test.go` (~250 LOC) — wazero-vs-mathx bit parity over the sweep corpus, per tranche

**Modified files:**
- `internal/kernel/library.go` (+~40/-~10 LOC) — route ported names to helpers; `isMaths`; names
      leave `hostFuncs` (also `library.go`) per tranche
- `internal/kernel/host.go` (+~10 LOC) — `Module.load` builds host imports from `hostFuncs`
      generically (it iterates the table), so only the load path's error surface changes if at all;
      the names themselves leave `library.go`
- `internal/kernel/kernel_test.go` (+~10) — `TestImports` allowed list shrinks per tranche

**Untouched (and why that matters):** `internal/mathx/*` (the reference implementation and its
goldens are frozen — go1.26.6-derived, BSD, see `LICENSE-GO`), `internal/vm/*`, `internal/eval/*`,
`cmd/ailang/*`, `std/math/*`.

## Conflict Surface

This change touches the kernel's emission of `std/math` calls (`internal/kernel`), so the
conflict surface is enumerated here.

1. **Position extended:** the default arms of `gen.maths` (`internal/kernel/library.go`): the
   one-argument arm that ends in `c.host(name)`, the two-argument `mathFuncs2` arm, and the
   `mathPreds` arm.
2. **Constructs already in those positions (must keep working, unchanged):**
   - `PI`/`E` — emitted as `f64` constants, not calls.
   - `inPlace` single instructions: `sqrt` (`f64.sqrt`), `floor`, `ceil`, `absFloat`, `intToFloat`.
   - `absInt` — the i64 select sequence.
   - `floatToInt` — in-range `i64.trunc_f64_s`, out-of-range via **host `toInt`** (stays an import).
   - Wrong-arity and unknown-name refusal (`refuse`) for every other name.
   - `mathFuncs` names *not yet ported* — they must keep emitting `c.host(name)` in the same
     tranches where they are not ported, so a single module can mix internal and imported math.
3. **Disambiguation:** none needed at the language level — this is a switch on the library
   function's *name* inside the kernel; no parser, typechecker or elaboration change.
4. **Programs that MUST still work (fixtures):**
   - `examples/runnable/math_trig.ail` — the runnable trig demo.
   - `internal/kernel/kernel_test.go` `TestImports` / `TestMathIsTheVMs` — updated in-tranche,
     still pinning exactly what compiled code can reach and that the VM's math is mathx.
   - `internal/vm/builtins_math_test.go` — the VM's own math tests (unchanged code path).
   - The repro program of the Appendix (expected: faster, bit-identical output).
   - The `vm-parity` suite over examples and corpus, compiled `off`/`on`/`always`.
   - `internal/runner/kernels_*` tests — the hot-compiling driver is untouched.
5. **Deliberate changes (intentional incompatibilities):** the module import list shrinks per
   tranche (observable in `AILANG_COMPILE_TRACE` and the wasm bytes; `TestImports` is the guard).
   No observable program output changes.
6. **Boundary crossing:** string helpers and `poll` stay imports, so the *only* new thing compiled
   code does is call its own functions — the module's reach into Go shrinks.

## Examples

### Example 1: The repro loop

**Before** (today, v1.8.0): `cosines` compiled to wasm whose body ends in

```wasm
call 3      ;; host "cos" — leave the module, api.GoFunc.Call, mathx.Cos in Go, return
f64.const 0.5
f64.mul
```

**After:** `call N` where `N` is the module-internal `cos` helper — same polynomial, same
coefficients, same bits, no boundary. The AILANG source is unchanged:

```ailang
pure func cosines(i: int, x: float) -> float =
  if i <= 0 then x else cosines(i - 1, cos(x) * 0.5 + 0.3)
```

### Example 2: A program that mixes ported and not-yet-ported math

```ailang
import std/math (sin, lgamma)
pure func go(x: float) -> float = sin(x) + lgamma(x)
```

With only Phase 1 landed: `sin` is emitted as an internal helper (no import), `lgamma` still
`call`s the host import. One module, both paths, both bit-identical to the VM. The module imports
`lgamma` but not `sin`; `TestImports` says exactly that.

## Success Criteria

- [ ] `sin`, `cos`, `tan`, `exp` (Phase 1) called from compiled code never cross the module
      boundary; the import list of a module using only them contains none of those names
- [ ] Bit parity: every ported function's wazero output equals mathx's, bit for bit, over the
      full sweep corpus (specials + 20,000 seeded inputs per function); SHA-256 digests match
      `internal/mathx/golden_test.go`'s pins (see `golden_test.go` for the existing digests)
- [ ] Repro on macOS arm64: `sin`/`cos` rows ≤ 2× the `sqrt` row (from 26 ms toward ~14 ms or
      better); measured with runs and machine stated in the sprint report
- [ ] `vm-parity` off/on/always: 0 failed (M-KERNEL-HOT-BUDGET bar, 415 programs)
- [ ] A math-free module's `encode` output differs from today's only by the import section
      (no code growth); module compile time of a math-free program unchanged (measured)
- [ ] `TestImports`, `TestMathIsTheVMs` updated per tranche and green
- [ ] `make test`, `make fmt`, `make lint`, `make check-boundaries` pass
- [ ] Documentation: kernel package comment (module imports) updated; CHANGELOG entry on release

## Testing Strategy

**Unit tests (parity, per tranche):** the harness compiles one throwaway program per ported
name (or a small program calling them all), instantiates the module through wazero exactly as
`Module.load` does, calls the helper, and compares `math.Float64bits` against mathx for every
input of the mathx sweep corpus (`corpus_test.go`: fixed splitmix64 stream, specials + 20,000
seeded inputs — deterministic on every architecture). Any single differing bit fails the tranche.

**Integration tests:** extend the kernel runner tests with a sin/cos/exp/tan/pow/lgamma program
run on VM and compiled, asserting identical values — the existing pattern of
`TestKernelArrayFloatOps` (`internal/runner/kernels_test.go:641`, VM-vs-WASM parity).
`TestKernelStops` and the memory-limit tests already cover that helpers poll and free correctly;
the new helpers must appear in their sweep too (they are ordinary helpers, so the existing
coverage applies).

**Manual testing:** the repro of the Appendix on macOS arm64 and one Linux box, before/after;
`hidden_signal` demo timing (PNG stage) if available to the sprint machine.

## Deferred Decisions

- Coefficient representation in the emitted bodies (inline `f64.const`s vs a data segment) — agent
- Corpus generator sharing: move mathx's splitmix sweep into a non-test file both packages use, or
  duplicate the ~40-line generator and pin the corpus by digest — agent may choose; a shared
  non-test file is preferred if it keeps `internal/mathx`'s public surface unchanged
- Emitter style inside `math.go` (one `func(h *gen)` per algorithm vs a small expression DSL) — agent
- Benchmark placement for the repro numbers (a `Benchmark` in `internal/runner`, a bench/ entry,
  or the example + a script) — agent
- Order within Phase 3 — agent
- Whether `round` and `copysign` (exact, trivial) move in Phase 2 or ride with whichever tranche
  is convenient — agent

## Non-Goals

- **No change to `std/math`'s surface** — no new functions, no vectorized `sin` over arrays.
  Elementwise transcendentals over arrays would be new library surface (see
  [M-ECOSYSTEM-NUMERIC-PACKAGES](../v1_7_0/m-ecosystem-numeric-packages.md) and
  [M-CORE2-ARRAY-OPS-BLAS](../v1_7_0/m-core2-array-ops-blas.md)); this design shrinks the
  *scalar* cost that every one of those would otherwise pay per element.
- **No change to the VM's math** — `internal/vm/builtins_math.go` and the evaluator are the
  definition; only the compiled lane changes.
- **No porting of `poll`, `toInt`, `sameString`, `findString`** — each exists for a reason that
  is not about speed (see High-Impact Decisions).
- **No new build tooling** — the wasm is emitted by existing in-repo code; no Go→wasm compiler,
  no TinyGo, no embedded blobs.
- **No Go backend work** — there is no Go emitter since #2389; engine parity means evaluator +
  strict VM, both unchanged.

## Timeline

**Week 1** (~4 days): Phase 1 — mechanism, parity harness, `sin`/`cos`/`tan`/`exp`, `TestImports`,
repro measurement, go/no-go review.

**Week 2** (~3 days): Phase 2 — log family, hyperbolics, inverse trig, `pow`, `atan2`, `hypot`,
`copysign`, `round`, `cbrt`, preds; parity per name.

**Week 3** (~3 days): Phase 3 — `lgamma`, `erf`, `erfc`; docs, before/after tables on the repro
and demo, CHANGELOG.

**Total: ~10 days across 3 weeks**, each tranche landable and revertible on its own (a name that
misses parity simply stays on the host import).

## Risks & Mitigations

| Risk | Impact | Mitigation |
|------|--------|------------|
| A transliteration error changes a result bit | High | Per-function bit parity over the full corpus is the gate; any miss reverts that name to the host import until fixed. The algorithms are short, branch-poor and golden-pinned in mathx today |
| NaN payload nondeterminism: wasm MVP permits any NaN payload where an arithmetic op produces NaN (spec: "nondeterministic NaN") | Med | mathx returns special values early (`IsNaN` guards return the input unchanged), so NaN payloads do not flow through arithmetic in practice; the corpus includes NaN/Inf/±0/±denormal specials, so any deviation is caught by the same gate. If a name cannot reproduce mathx's bits on specials, it stays imported |
| Larger modules / longer wazero compile | Med | Helpers are emitted on first reference only (the existing mechanism), so only referenced math is compiled; measured in the sprint (success criterion) |
| mathx and the port drift if either is edited | Med | mathx is frozen to its go1.26.6-derived source (LICENSE-GO); its goldens and the port's digests are both regenerated by the same corpus, and `TestMathIsTheVMs` keeps the VM wired to mathx. Any future math change must move both, in one tranche, through the same gate |
| Index reallocation bug (helper base shifts when imports shrink) | Med | All index math derives from `len(hostFuncs)`/`len(fs)`/`len(hs)` in the two places cited above; `TestImports` counts the imports, and the existing encode/runner tests call every helper path |
| Ported code hits a wasm trap the Go path does not (e.g. division semantics) | Low | wasm f64 ops do not trap (integer ops on constants cannot trap; `trunc` is not used by these algorithms — `floatToInt` keeps its host fallback); parity over specials covers the residual |

## Axiom Compliance

**Canonical reference:** [Design Axioms](/docs/references/axioms)

### Scoring

| Axiom | Score | Justification |
|-------|-------|---------------|
| A1: Determinism | +1 | The ported functions' bits stop depending on the *host's* Go compilation (mathx's no-fusion wrapping) and depend only on wasm's per-op IEEE 754 rounding — the same guarantee, held by the ISA instead of by discipline. Compiled and VM runs of the same pure program agree bit for bit, gated by test |
| A2: Replayability | 0 | No trace or replay changes |
| A3: Effect Legibility | 0 | Pure math, no effects; the effect row of a caller is unchanged |
| A4: Explicit Authority | 0 | No capability or authority changes |
| A5: Bounded Verification | +1 | The parity corpus is a bounded, local, machine-runnable gate per function; the import surface that `TestImports` pins shrinks |
| A6: Safe Concurrency | 0 | No concurrency changes |
| A7: Machines First | 0 | No syntax or token-surface change |
| A8: Minimal Syntax | 0 | No syntax |
| A9: Cost Visibility | 0 | No resource accounting changes |
| A10: Composability | +1 | The `mathWasm` table is the same mechanism as existing helpers, so any future pure library function that must live in-module composes with it |
| A11: Structured Failure | 0 | No error-surface changes |
| A12: System Boundary | +1 | Compiled code's reach into Go shrinks one tranche at a time; the boundary is *more* explicit |

**Net Score: +4** ✅ Proceed to implementation

### Hard Violation Check

- [x] A1 (Determinism): no implicit nondeterminism introduced; the one spec-level caveat (NaN payloads) is gated by the parity corpus and falls back to host import on any miss
- [x] A3 (Effects): no hidden side effects
- [x] A4 (Authority): no ambient access granted
- [x] A7 (Machines First): nothing optimized for human convenience over machine analysis

## Related Documents

The auto-search (SimHash + neural) returned keyword noise for this name; the real lineage was
read by hand and is below. No planned or implemented doc covers in-module math — the duplicate
gate passes (nearest topics: the kernel family, none of which touch math emission).

**Implemented (may inform design):**
- [M-KERNEL-HOT-ONLY](../../implemented/v1_8_0/m-kernel-hot-only.md) — sampling for hot functions, in v1.8.0 (compiled code is on by default since v1.9.0); this doc inherits its module-budget regime
- [M-VM-SINGLE-ENGINE](../v1_7_0/m-vm-single-engine.md) (see M-NUMERIC-WORKLOADS Phase 3) — the evaluator/VM parity this design must not disturb

**Planned (check for overlap):**
- [M-WASM-NUMERIC-KERNELS](../v1_6_0/m-wasm-numeric-kernels.md) — the kernel itself; its "24 ns per Go→wasm call" measurement is this doc's cost model. Distinct: it built the compiler, this removes host calls from its output
- [M-KERNEL-LIST-MEMORY](../v1_7_0/m-kernel-list-memory.md) — the helper/memory machinery this design reuses
- [M-KERNEL-HOT-BUDGET](../../implemented/v1_9_0/m-kernel-hot-budget.md) — shipped in v1.9.0; orthogonal (how often the VM compiles vs what compiled code emits). No overlap found
- [M-NUMERIC-WORKLOADS](../v1_7_0/m-numeric-workloads.md) — the workload motivation
- [M-ECOSYSTEM-NUMERIC-PACKAGES](../v1_7_0/m-ecosystem-numeric-packages.md), [M-CORE2-ARRAY-OPS-BLAS](../v1_7_0/m-core2-array-ops-blas.md) — future array-level math that would sit on top of this

## References

- **The determinism contract:** `internal/mathx/doc.go` — why mathx exists (issue #1465, arm64 vs x86_64 last bits), what its canonical values are, and the "GOARCH=wasm, no assembly, no fusion" definition this port inherits
- **The goldens:** `internal/mathx/golden_test.go` (pinned SHA-256 per function), `internal/mathx/corpus_test.go` (the sweep corpus: splitmix64, specials + 20,000 seeded inputs)
- **The boundary cost:** `internal/kernel/library.go:89–104` (`hostFuncs`, `api.GoFunc` via `host.go`), `library.go:328` (`gen.maths` → `c.host`), `internal/kernel/wasm.go:138` (`encode` — imports first in the index space)
- **The helper mechanism:** `internal/kernel/memory.go:26–60` (`helper`, lazily written, called by index)
- **The import guard:** `internal/kernel/kernel_test.go:16` (`TestImports`, TST-KERNEL-09)
- **Report:** task brief of 2026-12-29 (23/23/30 ns per call, macOS arm64 table, `hidden_signal` profile, model-error 0.80/0.34/0.046 ms)
- **Demo:** sunholo-data/ailang-demos#9 (`hidden_signal`)

## Verification Log

Every load-bearing claim above, checked against the code or a live run (AILANG v1.8.0,
`/usr/local/bin/ailang`, commit 62b6b16; repo `bc82a210`):

| # | Claim | How verified | Result |
|---|-------|--------------|--------|
| 1 | Every `std/math` transcendental in compiled code is an imported host function; each call crosses the module boundary | Read `internal/kernel/library.go:89–104` (`hostFuncs` = poll, toInt, string helpers + `preds`/`maths` over mathx), `internal/kernel/host.go:179–193` (`NewHostModuleBuilder` + `api.GoFunc`), `library.go:328` (`gen.maths` ends in `c.host(name)`), `compile.go:342` (`host` emits `call` to the import index) | Confirmed |
| 2 | No in-module transcendental emission exists today (negative existence) | `grep -rn "opF64Sqrt\|0x9f" internal/kernel/*.go` — the only transcendental opcode in the kernel is `f64.sqrt` (0x9f), in `inPlace` (`library.go:162`); every other math name routes to `host` | Confirmed |
| 3 | wasm MVP has no fused operations; each f64 op is separately rounded IEEE 754 binary64 (the port's determinism premise) | `internal/mathx/doc.go` states the canonical values are the no-fusion pure-Go algorithms (what Go returns on `GOARCH=wasm`); WebAssembly 1.0 defines `f64.add`/`f64.mul`/`f64.div` as individual correctly-rounded ops with no FMA in the instruction set | Confirmed (spec + mathx doc) |
| 4 | `hostFuncs` wraps mathx, not `math` — the VM's and compiled code's math are the same today | `internal/kernel/library.go:108–119` (`mathFuncs` values are `mathx.*`), guarded by `TestMathIsTheVMs` (`kernel_test.go:34`) | Confirmed |
| 5 | The repro numbers (host boundary dominates trig/exp loops) | Ran the Appendix program in-session, Linux x86_64 VM, v1.8.0: on — plain 4–5 ms, sqrt 10–11 ms, sin 62, cos 61–67, exp 62–65 ms; off — plain ~90, sqrt ~160, sin/cos ~165, exp ~185 ms. Same shape as the reported macOS arm64 table; the report's numbers are quoted as reported | Confirmed (this machine) + reported (arm64) |
| 6 | Helpers are emitted lazily and called by internal index; indices derive from `len(hostFuncs)` | Read `memory.go:45–60` (`helper` writes on first reference), `select.go:161` (`newHelpers(len(hostFuncs)+len(fs))`), `wasm.go:138–170` (`encode`: imports, then `fs`, then `hs`) | Confirmed |
| 7 | `TestImports` pins the import set and counts it in the emitted module | Read `kernel_test.go:16–31`: allowed list asserts every `hostFuncs` name is in it, and counts `\x04host` occurrences in `encode(nil,nil,1)` | Confirmed — this test is the tranche's intentional edit |
| 8 | A bit-parity oracle exists and is pinned: corpus + goldens | Read `internal/mathx/golden_test.go` (SHA-256 per function over the sweep corpus) and `corpus_test.go` (splitmix64 corpus, specials + 20,000 inputs, deterministic on every architecture) | Confirmed |
| 9 | `poll`, `toInt`, `sameString`, `findString` are load-bearing imports (not portable for speed) | Read `library.go:89–104`: `poll` returns the context's error state (called every `pollEvery` loop turns, `compile.go:328–340`); `toInt` exists because "what Go makes of a float outside int64 depends on the CPU" (`library.go:93`) and wasm `i64.trunc_f64_s` traps (MVP trap semantics; `library.go:293`-area `floatToInt` keeps the host fallback); string helpers read module memory from Go | Confirmed |
| 10 | No existing or planned doc covers in-module math (no duplicate) | Read the kernel doc family (`m-wasm-numeric-kernels`, `m-kernel-list-memory`, `m-kernel-hot-only`, `m-kernel-hot-budget`, `m-numeric-workloads`); grep of `design_docs/planned/` + `implemented/v1_6_0`–`v1_8_0` for `mathx\|GoFunc\|host function\|host import` — hits: `v1_7_0/m-ecosystem-numeric-packages` and `v1_7_0/m-core2-array-ops-blas` (mathx as *library surface*, array bulk ops), `ailang-core-backlog` line 30 (`std/array` float intrinsics, fixed as in-module array ops 2026-12-28) — none cover transcendental math emission into the kernel module | Confirmed |
| 11 | Regression fixtures exist and are named correctly | `ls examples/runnable/math_trig.ail` — exists (trig constants + functions); `internal/vm/builtins_math_test.go` — exists; `internal/runner/kernels_*_test.go` — exists (incl. `TestKernelArrayFloatOps` VM-vs-WASM parity pattern at `kernels_test.go:641`) | Confirmed |
| 12 | vm-parity bar "415 programs, 0 failed" | Cited from [M-KERNEL-HOT-BUDGET](../../implemented/v1_9_0/m-kernel-hot-budget.md); **not re-run in-session** — re-verify in the sprint before quoting as measured | Reported (re-verify) |
| 13 | The `hidden_signal` profile (14% in `api.GoFunc.Call`, half in `mathx.Cos`) and model-error timings (0.80/0.34/0.046 ms) | From the task brief, which cites the demo PR (sunholo-data/ailang-demos#9) and the profile | Reported |
| 14 | `internal/gen/stmt` → kernel is the only emission path; no Go backend exists to keep in parity | `grep -rn "GoCodegenSpec" internal/ cmd/` — no hits (removed in #2389, per design-doc-creator resources: "Engine parity means the evaluator and the strict VM") | Confirmed |

## Swarm Execution Contract

Single-agent execution is expected (one package owns the change); omit the matrix. If a swarm is
used for the three tranches, note that `internal/kernel/math.go` is a **single file with one
table** — merge conflicts are certain if two workers port into it concurrently; run tranches
serially or split by function with the table edited by one coordinator.

## Future Work

- Elementwise transcendentals over `std/array` (sin/cos/exp over a `Array[float]` in one helper,
  no per-element call at all) — library surface, on top of this design; see
  [M-ECOSYSTEM-NUMERIC-PACKAGES](../v1_7_0/m-ecosystem-numeric-packages.md)
- A `AILANG_COMPILE_TRACE` line that says which math helpers a module emitted (cost visibility for
  the boundary that remains)
- Reusing `mathWasm` for any future pure builtin that today costs a host call

## Appendix: The Repro Program

`ailang check` clean in-session (module name warning only, temp dir):

```ailang
module trig
import std/clock (now)
import std/math (cos, sin, exp, sqrt)
pure func plain(i: int, x: float) -> float = if i <= 0 then x else plain(i - 1, x * 0.5 + 0.3)
pure func roots(i: int, x: float) -> float = if i <= 0 then x else roots(i - 1, sqrt(x) * 0.5 + 0.3)
pure func cosines(i: int, x: float) -> float = if i <= 0 then x else cosines(i - 1, cos(x) * 0.5 + 0.3)
pure func sines(i: int, x: float) -> float = if i <= 0 then x else sines(i - 1, sin(x) * 0.5 + 0.3)
pure func exps(i: int, x: float) -> float = if i <= 0 then x else exps(i - 1, exp(0.0 - x) * 0.5 + 0.3)
func rounds(k: int) -> () ! {IO, Clock} = if k <= 0 then () else {
  let n = 1000000
  let t0 = now()
  let a = plain(n, 1.0)
  let t1 = now()
  let b = roots(n, 1.0)
  let t2 = now()
  let c = cosines(n, 1.0)
  let t3 = now()
  let d = sines(n, 1.0)
  let t4 = now()
  let e = exps(n, 1.0)
  let t5 = now()
  println("plain ${show(t1 - t0)}  sqrt ${show(t2 - t1)}  cos ${show(t3 - t2)}  sin ${show(t4 - t3)}  exp ${show(t5 - t4)} ms ${show(a + b + c + d + e > 0.0)}")
  rounds(k - 1)
}
export func main() -> () ! {IO, Clock} = rounds(5)
```

Run: `AILANG_COMPILE=on ailang run --caps IO,Clock --entry main trig.ail`
(the `Clock` capability import is `std/clock`; use the module path your layout expects — the
program is path-agnostic apart from the module name).

---

**Document created**: 2026-12-29
**Last updated**: 2026-12-29