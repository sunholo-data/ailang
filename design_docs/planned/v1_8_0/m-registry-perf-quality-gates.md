# M-REGISTRY-PERF-QUALITY-GATES: Static Bytecode/Kernel Performance Checks (`PUB040`–`PUB042`) & Attested `_bench.ail`

- **Status**: Partially Implemented (Phases 1–2 implemented: `PUB032` kernel refusal breakdown, `PUB040` linear non-tail self-recursion, `PUB041` quadratic loop / `LIST_TAKE_AFTER_FLATMAP` lints, and `PUB042` unbounded effectful recursion; Phases 3–4 corpus calibration and `_bench.ail` remaining)
- **Target**: `v1.8.0`
- **Priority**: P1 (Medium-High — feeds package quality visibility & automated AILANG optimization loops)
- **Estimated**: 4–5 engineering days
- **Dependencies**: [M-REGISTRY-QUALITY-GATES-V2](../v1_7_0/m-registry-quality-gates-v2.md) (`PUB029`–`PUB032`, shipped in `v1.7.0`), [M-REGISTRY-LICENCE-PROVENANCE](m-registry-licence-provenance.md) (`PUB033`–`PUB039`)

## Related Documents

- [M-REGISTRY-QUALITY-GATES-V2](../v1_7_0/m-registry-quality-gates-v2.md) — introduced `PUB029` (vacuous contracts), `PUB030` (`--strict-bytecode`), `PUB031` (`ProofTier` + pure hygiene), and `PUB032` (bare WASM kernel `eligible/total` count). This doc extends `PUB032` with refusal breakdowns and adds `PUB040`–`PUB042` + attested benchmarks.
- [M-REGISTRY-LICENCE-PROVENANCE](m-registry-licence-provenance.md) — allocates `PUB033`–`PUB039` (`internal/pkg/quality_licence.go`); all new performance codes start at **`PUB040`** to avoid collision.
- [M-ECOSYSTEM-NUMERIC-PACKAGES](../v1_7_0/m-ecosystem-numeric-packages.md) — TST-ECO-05 benchmarks and `#3016` demonstrated that static refusal tracing (`AILANG_COMPILE_TRACE=1`) and tail-call hygiene directly separate 3–10× Python speedups (`prng`, `ndarray`, `stats_desc`) from VM-bound hotspots (`fft`, `ode`, `distributions`).

---

## Problem Statement

The cloud registry validator (`cmd/registry-validator/`) deliberately **never executes untrusted package code** — tests and `_smoke.ail` run locally on the publisher's machine as `[attested]` evidence while the server recomputes static checks on upload.

In `v1.7.0`, `ailang pkg quality` checks whether a package compiles to bytecode (`PUB030`) and counts how many functions qualify for WASM numeric kernels (`PUB032`), but leaves four major performance blind spots:

1. **Opaque `PUB032` counts**: Reporting `WASM numeric kernels: 11/19 function(s) eligible` does not tell the author (or an optimizing agent) *which* functions missed compilation or *why* (`CLOSURE`, `RECORD_ALLOC`, `CALL_INDIRECT`, etc.), even though `KernelEligibility.Reasons []string` already exists in `internal/pkg/quality.go:138`.
2. **Silent O(N) stack cliffs**: Non-tail self-recursive loops compile cleanly (`OpCall` / `OpCallDirect` instead of `OpTailCall` / `OpTailCallDirect`), pass small unit tests, and then hit recursion-limit failures or O(N) stack overhead on real datasets.
3. **Quadratic loop allocations**: `xs ++ [x]` or repeated `std/string.concat` inside a recursive accumulator loop passes all tests while silently scaling at O(N²); similarly, pipeline performance warnings like `LIST_TAKE_AFTER_FLATMAP` are not surfaced in `ailang pkg quality`.
4. **No visible runtime benchmark signal**: Consumers comparing packages on the registry have no attested `vm_ms` vs `compiled_ms` speedup signal, even when a package already ships a micro-benchmark.

---

## Goals

- **Primary Goal**: Add deterministic, zero-execution static performance checks (`PUB032` refusal breakdown, `PUB040` non-tail self-recursion, `PUB041` quadratic loop / pipeline perf lints, `PUB042` unbounded effectful recursion) to `ailang pkg quality` + `registry-validator`, plus optional publisher-attested `_bench.ail` timings.
- **Success Metrics**:
  1. `PUB032` surfaces grouped refusal reasons (`CLOSURE=3, RECORD_ALLOC=2`) in both human and `--json` output with zero execution overhead.
  2. `PUB040` catches non-tail self-recursion via static bytecode inspection (`OpCall` / `OpCallDirect` vs `OpTailCall` / `OpTailCallDirect`) with < 5% false positives on standard tree/divide-and-conquer recursion (distinguished via single vs multi-recursive call sites).
  3. `PUB041` catches O(N²) `++` / `concat` accumulator patterns inside loops and surfaces `LIST_TAKE_AFTER_FLATMAP` into `QualityReport`.
  4. `PUB042` warns when exported recursive functions with `IO`/`Net`/`FS`/`AI`/`Process` effects omit `@limit`.
  5. Optional `_bench.ail` runs locally on `ailang pkg quality` / `ailang publish` (skipped under `--no-run` / `--no-bench`, never executed by `registry-validator`), storing attested `vm_ms`, `compiled_ms`, and `speedup` in `metadata.json`.
  6. Server validation time increases by < 150ms per package on average (purely in-memory bytecode/Core inspection).

---

## Solution Design

All new server checks start in **advisory (`info` / `warn`)** mode — never hard publish blockers by default — so existing packages are never unexpectedly broken while `--strict` and optimization agents get full signal.

### M1: `PUB032` Refusal Breakdown (Extends Existing `KernelEligibility`)

`internal/pkg/quality.go:135-139` already defines:
```go
type KernelEligibility struct {
    Eligible int      `json:"eligible"`
    Total    int      `json:"total"`
    Reasons  []string `json:"reasons,omitempty"`
}
```
Wire the static eligibility classifier from `internal/kernel/` (the same classifier used by `AILANG_COMPILE_TRACE=1` in `internal/runner/kernels.go`) to populate `Reasons` with sorted, aggregated refusal tags plus top function examples (e.g. `["CLOSURE (3): rk4Solve, rk4Step, integrate", "RECORD_ALLOC (2): butterfly, fftStage"]`).
- Output line: `kernels:   11/19 eligible (58%) — top refusals: CLOSURE=3, RECORD_ALLOC=2`
- Badge: `PUB032` stays `info` (never blocks even under `--strict`).

### M2: `PUB040` — Non-Tail Linear Self-Recursion (Static Bytecode Scan)

Scan compiled `bytecode.FuncPrototype` instructions in `internal/pkg/quality_perf.go`:
- Identify functions containing a self-call (`OpCall` or `OpCallDirect` targeting the current prototype, verified in `internal/bytecode/opcode.go:63,139`) rather than `OpTailCall` / `OpTailCallDirect` (`opcode.go:64,140`).
- **False-positive guard**: Distinguish *linear* non-tail recursion (exactly 1 self-call site in the prototype, e.g. `sum(x :: xs) = x + sum(xs)`, which is almost always better written tail-recursively with an accumulator) from *branching* divide-and-conquer / tree recursion (≥ 2 self-call sites like quicksort, mergesort, AST traversal, FFT butterflies). Only flag **linear** non-tail self-recursion by default (branching recursion can be reported only in `--json` metadata if needed).
- Severity: `info` on general packages, `warn` on pure numeric/collection packages (or under `--strict`? Keep `info` initially in `v1.8.0` to observe false-positive rate across all 133 registry packages before promoting to `warn`).

### M3: `PUB041` — Quadratic Loop & Pipeline Perf Lints (Static AST / Core Scan)

In `internal/pkg/quality_perf.go`:
1. **Quadratic accumulator append**: Detect self-recursive functions where a parameter `acc` is updated via `acc ++ [elem]` (list append on the right) or `std/string.concat(acc, piece)` across the recursive call — recommend `elem :: acc` + `reverse` or `std/string.join` / `std/array`.
2. **Surface existing pipeline perf warnings**: Forward compiler warnings such as `LIST_TAKE_AFTER_FLATMAP` from `pipeline.Result.Warnings` into `QualityReport.Perf.Warnings` under `PUB041`.
- Severity: `warn` (advisory by default, blocks under `--strict`).

### M4: `PUB042` — Unbounded Effectful Recursion (Static AST / Effect Scan)

Detect exported functions that:
- Declare at least one I/O/external effect (`IO`, `Net`, `FS`, `AI`, `Process`, `Stream`),
- Are self-recursive (directly or via top-level `letrec`), AND
- Declare **no** `@limit` budget on those effects.
- Severity: `info` (surfaces retry/polling/pagination loops that could exhaust quotas or spin unboundedly without an explicit capability budget).

### M5: Optional Client-Attested `_bench.ail` (`AttestedBlock.Bench`)

Mirroring `_smoke.ail` (`internal/pkg/quality.go:142-146`):
- **Discovery**: Optional `_bench.ail` at package root (next to `ailang.toml`), exporting `main() -> () ! {}` (pure micro-benchmark; capped at 15s wall-clock per mode, skipped if absent or if `--no-run` / `--no-bench` is set).
- **Execution (client-side ONLY)**:
  1. Run with `AILANG_COMPILE=off` (VM baseline) → `vm_ms`.
  2. Run with `AILANG_COMPILE=on` (WASM numeric kernels) → `compiled_ms`.
  3. Record `BenchSection`:
     ```go
     type BenchSection struct {
         Present       bool    `json:"present"`
         Passed        bool    `json:"passed"`
         VMMS          float64 `json:"vm_ms,omitempty"`
         CompiledMS    float64 `json:"compiled_ms,omitempty"`
         Speedup       float64 `json:"speedup,omitempty"`
         Arch          string  `json:"arch,omitempty"` // e.g. "darwin/arm64"
         AILANGVersion string  `json:"ailang_version,omitempty"`
         Error         string  `json:"error,omitempty"`
     }
     ```
- **Server handling**: `cmd/registry-validator` **never executes `_bench.ail`**; it only validates schema/bounds of `Attested.Bench` and persists it in `metadata.json` with `[attested]` provenance (identical trust model to `Attested.Tests` and `Attested.Smoke`).
- **Security / hygiene**: `_bench.ail` is excluded from exported modules and `interface_hash_v2` (just like `*_test.ail` and `_smoke.ail`).

---

## High-Impact Decisions

| Decision | Options Considered | Chosen | Owner | Change Cost |
|---|---|---|---|---|
| **D1: Code allocation starting at `PUB040`** | (a) Reuse `PUB033`+; (b) Start at `PUB040` | **(b)** — `PUB033`–`PUB039` are owned by `M-REGISTRY-LICENCE-PROVENANCE` | Design | Low |
| **D2: Never execute `_bench.ail` on server** | (a) Sandboxed server benchmarking; (b) Client-side `[attested]` like `_smoke.ail` | **(b)** — preserves zero-untrusted-execution security boundary (`A4`, `A5`, `A7`) | Design | High |
| **D3: Linear-only filter for `PUB040`** | (a) Flag all non-tail recursion; (b) Flag only single-call-site linear recursion | **(b)** — avoids noisy false positives on tree/FFT/divide-and-conquer functions | Design | Low |
| **D4: Rollout severity** | (a) Hard gate on day 1; (b) `info`/`warn` shadow rollout first, calibrated across all 133 live packages | **(b)** — matches `PUB029`–`PUB032` precedent | Design | Low |

### Design Freeze Checklist
- [ ] Confirm `PUB040`–`PUB042` code assignment after `M-REGISTRY-LICENCE-PROVENANCE` merges
- [ ] Confirm `_bench.ail` pure-only (`! {}`) requirement (no `FS`/`Net`/`IO` in benchmarks)
- [ ] Calibrate false-positive rate of `PUB040` and `PUB041` across all 133 packages in `sunholo-data/ailang-packages` before promoting any code from `info` to `warn`

### Deferred Decisions (Implementer Latitude)
- Exact number of top refusal reasons shown inline in text output (suggested: top 5) vs full list in `--json`.
- Warmup iteration / median-of-3 strategy inside `ailang pkg quality` for `_bench.ail` (must respect 15s total cap).
- Whether `PUB041` inspects AST directly (like `quality_vacuous.go`) or Core IR after elaboration.

### Non-Goals
- Running untrusted package benchmarks on Cloud Run (`registry-validator`).
- Blocking publish on `PUB032` or `PUB040` (many valid packages are string/ADT/effect-heavy and legitimately stay on the VM).
- Replacing external cross-language benchmarks (`TST-ECO-05` vs Python/R).

---

## Verification Log

| Claim | Method | Result |
|---|---|---|
| `PUB033`–`PUB039` are already allocated | `grep -rnE 'PUB03[3-9]' internal/ cmd/` | Confirmed (`internal/pkg/quality_licence.go`, `M-REGISTRY-LICENCE-PROVENANCE`) |
| `PUB040`–`PUB049` are unallocated | `grep -rnE 'PUB04[0-9]' internal/ cmd/` | Confirmed (0 hits) |
| `KernelEligibility.Reasons` field already exists | Read `internal/pkg/quality.go:135-139` | Confirmed (`Reasons []string` already defined, `omitempty`) |
| Bytecode has distinct `OpCall`/`OpCallDirect` vs `OpTailCall`/`OpTailCallDirect` | Read `internal/bytecode/opcode.go:63-64,139-140` | Confirmed |
| `LIST_TAKE_AFTER_FLATMAP` warning already exists in pipeline | Read `internal/diag/footgun_fixtures_test.go:244` | Confirmed |
| `_bench.ail` is not currently discovered or executed | `grep -rn '_bench\.ail' cmd/ailang/ internal/pkg/` | Confirmed (0 hits) |

---

## Axiom Compliance

| Axiom | Score | Rationale |
|---|---|---|
| A1 Determinism | +1 | All server checks (`PUB032`, `PUB040`–`PUB042`) are 100% deterministic static analyses; `_bench.ail` is explicitly marked `[attested]`. |
| A2 Replayability | 0 | No runtime execution change. |
| A3 Effect Legibility | +1 | `PUB042` directly encourages explicit `@limit` effect budgets on recursive effectful APIs. |
| A4 Explicit Authority | +1 | Server validator never executes untrusted code; `_bench.ail` requires pure `! {}` locally. |
| A5 Bounded Resources | +2 | Catches O(N) stack cliffs (`PUB040`), O(N²) loops (`PUB041`), and unbounded effect loops (`PUB042`) statically; `_bench.ail` has a hard 15s cap. |
| A6 Compositional Verification | 0 | Orthogonal to Z3 contract proofs. |
| A7 Fail-Closed Semantics | +1 | Analysis errors report explicitly rather than silently claiming "clean" (mirrors `PUB030` error handling). |
| A8 Minimal Surface | +1 | Extends existing `QualityReport` / `AttestedBlock` schemas; zero new language syntax. |
| A9 AI-First Ergonomics | +2 | Gives both package authors and automated optimization agents exact per-function refusal reasons (`CLOSURE`, `RECORD_ALLOC`, non-tail call sites) in `--json`. |
| A10 Honest Provenance | +1 | Server-computed static badges are strictly separated from publisher-attested `_bench.ail` timings (`arch`, `ailang_version`). |
| A11 Zero Silent Fallback | +1 | Missing/errored static passes or timed-out benchmarks surface explicit error fields. |
| A12 Incremental Adoption | +1 | All new fields `omitempty`; advisory badges do not break existing packages. |
| **Net Score** | **+12** | **PASS** (≥ +2, zero -1 on A1/A3/A4/A7) |

---

## Implementation Plan

- **Phase 1 (1d)**: Populate `KernelEligibility.Reasons` from `internal/kernel/` static refusal classifier; surface in `ailang pkg quality` text + `--json` and `registry-validator`.
- **Phase 2 (1.5d)**: Implement `internal/pkg/quality_perf.go` with `PUB040` (linear non-tail self-recursion bytecode pass), `PUB041` (quadratic `++`/`concat` loop lint + `LIST_TAKE_AFTER_FLATMAP` forwarding), and `PUB042` (unbounded effectful recursion without `@limit`) + unit tests.
- **Phase 3 (1d)**: Calibrate `PUB040`–`PUB042` across `sunholo-data/ailang-packages` (133 packages) to verify < 5% false-positive rate and < 150ms median overhead.
- **Phase 4 (1d)**: Implement optional client-side `_bench.ail` runner (`--no-bench` / `--no-run`), `AttestedBlock.Bench`, and validator schema acceptance (zero server execution).

## Success Criteria

- [x] `PUB032` reports grouped kernel refusal reasons in `ailang pkg quality` and `--json`.
- [x] `PUB040` detects linear non-tail self-recursion without flagging multi-branch tree/divide-and-conquer recursion.
- [x] `PUB041` detects `acc ++ [x]` / `concat` inside recursive accumulators and forwards `LIST_TAKE_AFTER_FLATMAP`.
- [x] `PUB042` flags exported recursive effectful functions missing `@limit`.
- [ ] `_bench.ail` runs locally (pure `! {}`, 15s timeout, VM vs `AILANG_COMPILE=on`) and records `[attested]` timings; `registry-validator` persists them without executing package code.
- [x] All Go tests, `make check-planned-status`, `make check-file-sizes`, and `make lint` pass.
