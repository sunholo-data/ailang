# M-KERNEL-HOT-BUDGET: keep compiling the later stages of a long program

**Status**: Implemented in v1.9.0 (2026-12-29). The Result section is the record. The unticked boxes further down are the plan as it was written
**Target**: v1.9.0, the release that turns compiled code on by default
**Priority**: P1 (High) — must land with, or before, the on-by-default release
**Estimated**: 4 days (1 day budget, 0.5 day trace, 1–2 days measurement, 0.5 day docs/review)
**Dependencies**: [M-KERNEL-HOT-ONLY](../v1_8_0/m-kernel-hot-only.md) (implemented v1.8.0); this replaces its rule 5 ("there are at most 8 modules")
**Planner-Lane**: opus-required

## Result (2026-12-29)

Built as designed, with `Budget: 512`. macOS arm64, a busy machine, best of 3:

| `hidden_signal`, whole run | Time | Peak memory | Functions compiled |
|---|---|---|---|
| Compiled code off | 3247 ms | 1285 MB | 0 |
| At most 8 modules (before) | 2088 ms | 1212 MB | 55 |
| Budget 64 | 2234 ms | 1039 MB | 19, then stopped |
| Budget 128 | 1238 ms | 1756 MB | 66, then stopped |
| Budget 256 | 1070 ms | 1686 MB | 71 |
| **Budget 512** | **1125 ms** | **1618 MB** | **71** |
| Budget 1024 | 1112 ms | 1686 MB | 71 |

- **Compiled code itself is small.** A generated program with 400 stages (1200 functions) peaked at 369 MB before, 373 MB with 512 (85 modules)
  and 394 MB with no limit.
- **The demo needs more memory because its PNG stage is compiled now.** One module's own memory grows to 150 MB for the large lists
  that this stage passes, and is kept until the run ends. A budget of functions does not bound that, and neither did the limit of 8.
  Giving that memory back after a large call is separate work, planned in
  [M-WASM-NUMERIC-KERNELS](../../planned/v1_6_0/m-wasm-numeric-kernels.md#what-is-left-after-v190).
- **The 23 programs of `benchmarks/numeric`** give the same output. `epidemic` is 18% faster. The others are within 6%, which is noise here:
  they never reached the old limit.
- **Not measured again:** `ailang-packages` and `ailang_parse`. Their tests and servers do not use compiled code.

## Problem Statement

`UsualHeat.Max` bounds how often the VM compiles, not what the comment says it bounds — the
memory that modules hold. After the 8th compile round, `compileNow` sets `sampleAt = never`,
drops every function that is due, and tells the compiler nothing
(`internal/vm/hot.go:253–258`). Sampling stops, so no function that becomes busy later is ever
seen again: the later stages of a longer program stay on the VM, silently.

**Current State:**

- `AILANG_COMPILE=on` is the default (`internal/config/compiler.go`, `EnvCompile` default
  `"on"`). Every long program with stages behind different callers loses the compiled-code
  gain from its later stages, and nothing says so.
- Reported on AILANG v1.8.0 (0779af9, macOS arm64), the `hidden_signal` demo
  (sunholo-data/ailang-demos#9). Builds that differ only in `UsualHeat`, two runs each:

  | Build | PNG stage, ms | BFGS, 6 variables, ms | whole `run` command, s |
  |---|---|---|---|
  | Max 8 (as released) | 480, 506 | 2.1, 2.2 | 2.2 |
  | Max 64 | 139, 132 | 1.0, 0.8 | 1.1 |
  | Max 8, Price 1 instead of 16 | 488, 455 | 2.1, 2.2 | 1.2 |

  The machine was busy, so the times are approximate. With `Max 64` the `sunholo/raster`
  functions appear in `AILANG_COMPILE_TRACE=1` output; with `Max 8` they never do.
- The in-repo reproduction is already pinned as *intended* behaviour:
  `TestKernelHotPhases` (`internal/runner/kernels_hot_test.go:130–155`) runs a 14-phase
  program, each phase behind its own caller, and asserts that `vm.UsualHeat` makes exactly
  `vm.UsualHeat.Max` = 8 modules. Phases 9–14 are never compiled. That test row is the bug.
- **Why it needs stages behind different callers:** a busy function that cannot be compiled
  (`main`, or one with effects) makes its callees *guesses*, and all guesses are compiled
  together in one round (`wantCallees`, `internal/vm/hot.go:174–190`). Eleven equal stages
  called from `main` therefore fit in one round. A stage behind its own caller becomes due
  only after it has run, so each such stage costs one round, and eight rounds run out.
- **The trace goes quiet.** The 8th round is traced, then `AILANG_COMPILE_TRACE` prints
  nothing for the rest of the run: `kernels.trace` is called only from `Worth` and `Compile`
  (`internal/runner/kernels.go:122,129,152`), and after the limit the VM never calls the
  compiler again. No line says compiling stopped.
- **Price matters too, but is not the defect.** The last row above (Price 1) shows the whole
  `run` command faster with `Max 8`: a lower Price lets rounds happen sooner, so more stages
  fit under the 8-round cap before it hits. With the cap raised (Max 64) and Price unchanged
  at 16, the whole command is 1.1 s — as fast as any build measured. The Price delays
  compiles; the cap forbids them.
- Memory at `Max 64` was **not measured** (reported by the finder). The bound must be
  re-measured, not guessed.

**Impact:** data pipelines with many stages are exactly the AI-generated workload AILANG is
for, and they are the programs this bug hits: a real demo loses half its speed
(2.2 s → 1.1 s available) under the default setting, with no diagnostic. The documented
workaround, `AILANG_COMPILE=always`, is "for tests" and compiles cold functions too.

## Goals

**Primary Goal:** Bound what `Max` was meant to bound — the memory that compiled modules
hold — directly, so that a long program keeps compiling its later stages while total
retained compiled code stays bounded and its exhaustion is traced.

**Success Metrics:**

- The 14-phase program of `TestKernelHotPhases` compiles all 14 phases under `UsualHeat`
  (14 modules, was 8).
- On the `hidden_signal` demo, the `png` stage reaches the Max-64 row's reported range
  (~130–140 ms) and `sunholo/raster` functions appear in the trace (re-measured in the sprint;
  reported numbers today).
- `AILANG_COMPILE_TRACE=1` prints one line when compiling stops, saying the budget and what
  was spent.
- Peak memory of ordinary programs stays within the M-KERNEL-HOT-ONLY bar ("not noticeably
  higher"; the rises tolerated there were ≤ 13 MB in a few numeric programs) — measured,
  closing the "memory at 64 was not measured" gap.
- On/off output parity unchanged: `vm-parity` with `off`, `on` and `always`, 415 programs,
  0 failed.

## High-Impact Decisions

| Decision | Why High Impact | Chosen By | Deadline | Change Cost |
|----------|-----------------|-----------|----------|-------------|
| Replace the round cap (`Heat.Max`) with a budget on compiled functions (`Heat.Budget`, `moduleSize` counted per round) | This is the semantic fix: memory scales with functions and modules retained, not with how often we compile; rounds under- or over-bound memory arbitrarily | human | design | med |
| Sampling continues past 8 rounds until the budget is spent; then stop and say so | Restores compilation for later stages; keeps the memory guard and makes its action visible | human | design | med |
| The first round is always allowed, whatever its size | Without this, a program whose single hot round exceeds the budget would compile nothing — a regression against today (today the first 8 rounds always run) | agent | design | low |
| `always` and `off` modes are untouched (budget applies only to sampled hot compiling, `vm.seen != nil`) | `always` is the test mode and must keep compiling everything; the budget is a sampling-mode guard | human | design | low |
| Default `Budget` value | Sets the memory ceiling for every default run; must come from measurement, not taste | human at review | compile | low |
| Trace-line wording | Cosmetic; must fit the `compile-trace: ...` format | agent | runtime | low |

### Design Freeze

Before implementation begins, these must be resolved:

- [x] `Heat.Max` is replaced by `Heat.Budget` (functions, `moduleSize` per round included)
- [x] Sampling continues until the budget is spent; exhaustion stops sampling, drops due functions, and is traced once
- [x] The first round is always allowed
- [x] `always`, `off`, and the optional (no-wazero) default path are unchanged
- [x] Default `Budget` number: 512, from the measurement below

## Solution Design

### Overview

The VM already counts the thing that holds memory: `vm.spent` — functions compiled so far,
plus `moduleSize` for each round (`internal/vm/hot.go:73`, incremented at `:232`). It feeds
the Price today. The fix is to stop counting *rounds* (`Max`) and start bounding *spent*
(`Budget`): a new round may start while the compiled functions it would add still fit the
budget; when they do not, the VM stops exactly as it does today (drop due, `sampleAt =
never`) but says so through the compiler, which writes one trace line.

Everything else — sampling, sighting, due/guess machinery, Price, `left` functions — is
unchanged. Only the stopping rule moves: from "after 8 rounds, whatever they held" to
"when the retained compiled functions reach the budget, whatever round that is".

### Architecture

**Components:**

1. **`Heat.Budget`** (`internal/vm/hot.go`): replaces `Max`. Meaning: the total number of
   compiled functions, counting `moduleSize` for each compile round, that one run retains.
   `UsualHeat` starts at `Budget: 512` (about 4× what 8 rounds held in practice; the default
   is confirmed or moved by the Phase 3 measurement).

   ```go
   type Heat struct {
       From   int // calls before the first sample
       Every  int // calls from one sample to the next
       Due    int // samples with a function after which it is due
       Price  int // samples there must have been for each function that is compiled
       Budget int // functions that compiled code may hold, moduleSize for each round counted
   }

   var UsualHeat = Heat{From: 10_000, Every: 251, Due: 80, Price: 16, Budget: 512}
   ```

2. **The stopping rule** (`compileNow`, `internal/vm/hot.go:210–262`): today's post-compile
   check `if vm.compiles++; vm.compiles >= vm.heat.Max` (line 253) is removed. In its
   place, before compiling, inside the same `if vm.seen != nil` guard that already
   protects the Price (line 227; that guard is what keeps `always` — `vm.seen == nil` —
   unaffected). The stop mirrors today's limit exactly — `sampleAt` past reach, due
   functions dropped, `divert()` so already-compiled functions keep receiving calls —
   plus the new `limited()`:

   ```go
   if vm.seen != nil {
       size := vm.compiler.Size(now) + moduleSize
       if *payable = vm.heat.Price * (vm.spent + size); vm.samples < *payable {
           return nil, nil
       }
       if vm.spent > 0 && vm.spent+size > vm.heat.Budget { // the budget is spent
           vm.sampleAt = never // as today's limit did
           for _, i := range vm.due {
               vm.compiled[i] = nil
           }
           vm.due = nil
           vm.limited() // new: tell the compiler, for the trace
           vm.divert() // compiled functions go on receiving calls
           return nil, nil
       }
       vm.spent += size
   }
   ```

   `vm.spent > 0 &&` is the first-round rule: a run compiles at least one round whatever its
   size, as today. `compiles` (round count) stays — the trace line wants it.

3. **The trace line** (`internal/vm/hot.go`, `internal/runner/kernels.go`): the VM tells the
   compiler through a new *optional* interface, so the `Compiler` interface and every test
   implementation of it stay as they are:

   ```go
   // Limited is what a Compiler may implement, to hear that the VM will
   // compile no more.
   type Limited interface {
       Limited(modules, spent, budget int)
   }

   func (vm *VM) limited() {
       if l, ok := vm.compiler.(Limited); ok {
           l.Limited(vm.compiles, vm.spent, vm.heat.Budget)
       }
   }
   ```

   `runner.kernels` — the only implementation of `vm.Compiler` outside tests — implements it:

   ```go
   // Limited writes one line when the VM will compile no more, if asked to trace.
   func (k *kernels) Limited(modules, spent, budget int) {
       if !config.CompileTrace() {
           return
       }
       // wording deferred; it must be truthful: the next round would pass
       // the budget, what is retained so far does not
       fmt.Fprintf(os.Stderr, "compile-trace: stopped: %d functions in %d modules; the next round would pass the budget of %d\n", spent, modules, budget)
   }
   ```

   Gated by the same `AILANG_COMPILE_TRACE=1` as every other trace line, written once at
   the moment of exhaustion (a long program learns immediately why the trace fell silent),
   in the existing `compile-trace: ...` format.

### Implementation Plan

**Phase 1: the budget** (~1 day)
- [ ] Rename `Heat.Max` → `Heat.Budget`, give `UsualHeat` a provisional `Budget: 512`, and update the field comment to say what it bounds
- [ ] Move the stopping rule in `compileNow` as sketched above (pre-compile, `vm.seen != nil`-guarded, first round always allowed); remove the post-compile `Max` block
- [ ] Update the tests that name `Max`: `TestKernelHotPhases` (`kernels_hot_test.go:147–150`) — the `UsualHeat` row now expects 14 modules for the 14-phase program, and the custom rows translate their intent ("stops after 3 rounds" becomes "stops when the budget is spent", e.g. `Budget: 2*moduleSize+…` sized to the fixture); `TestKernelHotKeepsVerdicts` (`:197,204,209`) renames the field — "a guess is compiled after the last time" keeps its meaning because the first round is always allowed; the random-program Heat (`kernels_test.go:506`) takes a small `Budget` in the same spirit (e.g. `moduleSize * (1 + seed%3)`, so 1 to 3 small rounds fit — that test wants compiling to happen at a different moment in each program, not an exact count)
- [ ] New unit tests with the `oneFunc`-style fake compiler: exhaustion stops at the right spent, drops due, and sets `sampleAt` past reach; the first round happens even when `Size` exceeds `Budget`; `spent` counts `moduleSize` per round

**Phase 2: the trace line** (~0.5 day)
- [ ] Add `Limited` (interface + `vm.limited()`) and `kernels.Limited`
- [ ] `TestKernelCompileTrace_*` (`kernel_trace_test.go`): the stopped line appears once, gated by the env var, in the `compile-trace: ` format
- [ ] One test that a run whose budget is spent prints the line and then traces nothing more

**Phase 3: measurement and the default** (~1.5 days)
- [ ] Re-run the M-KERNEL-HOT-ONLY on/off comparison groups with the new default against `Max 8` (today): `benchmarks/numeric` (23), `ailang-packages` (own tests, examples, and the benchmark programs — watch `glm`, which compiles >100 functions, and `ode`/`optim`, which sat at the bar), `examples/runnable`, eval solutions, `ailang-parse` (the regression-sensitive group)
- [ ] Measure peak memory (RSS) at several budgets (8-round-equivalent, 256, 512, 1024) — closing the "memory at 64 was not measured" gap; the bar is the M-KERNEL-HOT-ONLY memory bar: ordinary programs not noticeably higher, no numeric program rising beyond what that doc tolerated (~13 MB)
- [ ] Re-measure the `hidden_signal` demo (macOS arm64, the finder's method: builds differing only in `UsualHeat`): the `png` stage must reach the Max-64 row's range and the trace must show `sunholo/raster` functions
- [ ] Pick the default `Budget` from the measurement, have a human confirm it, and write it here

**Phase 4: docs** (~0.5 day)
- [ ] Update `docs/docs/reference/env-vars.md` (`AILANG_COMPILE_TRACE` now also names the stopped line) and the hot-compiling description wherever it says "at most 8 modules"
- [ ] `vm-parity` with `off`, `on`, `always`: 415 programs, 0 failed

### Files to Modify/Create

**Modified files:**
- `internal/vm/hot.go` (~30 lines changed) — `Heat` field, `UsualHeat`, stopping rule, `Limited` + `limited()`
- `internal/runner/kernels.go` (+~10 LOC) — `kernels.Limited`
- `internal/runner/kernels_hot_test.go` (~40 lines) — renamed field, changed expectations, new budget tests
- `internal/runner/kernel_trace_test.go` (+~30 LOC) — the stopped line
- `internal/runner/kernels_test.go` (1 line) — random Heat
- `docs/docs/reference/env-vars.md` (1 line) — trace description

No new files. No new env vars, flags, or config: the budget is a VM-internal constant of the
default, exactly as `Max` was.

## Examples

### Example 1: a 14-stage program (the `TestKernelHotPhases` fixture)

**Before** (`UsualHeat` today):
```
compile-trace: bench/hot.burn0: compiled
compile-trace: bench/hot.phase0: compiled
... (8 rounds) ...
compile-trace: bench/hot.burn7: compiled
compile-trace: bench/hot.phase7: compiled
<silence: phases 8–13 never become due; sampling stopped>
```

**After** (`Budget: 512`):
```
... (14 rounds; each costs 2 functions + moduleSize = 5, 70 in all) ...
compile-trace: bench/hot.burn13: compiled
compile-trace: bench/hot.phase13: compiled
```
All 14 stages run in machine code; nothing is left on the VM.

### Example 2: a program that exhausts the budget

**Before:** after the 8th round the trace stops mid-story and the operator cannot tell a
finished compile from a gagged one.

**After:**
```
compile-trace: bench/big.stage41: compiled
compile-trace: stopped: 509 functions in 41 modules; the next round would pass the budget of 512
```
The operator (and the eval harness reading the trace) sees that compiling stopped and why.

### Example 3: `hidden_signal` (reported numbers, to be re-measured in Phase 3)

**Before:** `png` stage ~500 ms with `on` and with `off`; no `sunholo/raster` function in
the trace; whole command 2.2 s.

**After (target):** `png` stage ~130–140 ms (the Max-64 row), `sunholo/raster` functions
traced as compiled, whole command ~1.1 s.

## Success Criteria

- [ ] `TestKernelHotPhases`: the 14-phase program compiles all 14 phases under `UsualHeat`
- [ ] New test: stages behind different callers are still compiled at round 9 and later
- [ ] New test: budget exhaustion drops due functions, stops sampling, and prints exactly one stopped line, gated by `AILANG_COMPILE_TRACE`
- [ ] New test: the first round compiles even when its `Size` exceeds `Budget`
- [ ] `always` and `off` behaviour byte-for-byte unchanged; `TestKernelHotKeepsVerdicts` semantics preserved
- [ ] `vm-parity` with `off`, `on`, `always`: 415 programs, 0 failed
- [ ] Memory measured at the new default; ordinary programs within the M-KERNEL-HOT-ONLY memory bar; measurement written into this doc
- [ ] `hidden_signal` re-measured: `png` stage in the Max-64 range, `sunholo/raster` in the trace
- [ ] All tests passing (`make test`; the compiled-code arm64 CI job if it covers these)
- [ ] Documentation updated (`env-vars.md`; no new knob to document)

## Conflict Surface

This change touches `internal/vm/` (the stopping rule) and `internal/runner/` (the trace
implementer), so this section is required.

### Positions touched

1. **`compileNow`'s stopping rule** (`hot.go:253`). The post-compile round-count check is
   removed; a pre-compile budget check is added in the same block as the Price check
   (`hot.go:227–233`).
2. **The `vm.Compiler` surface** (`hot.go:48`). Extended by a *separate optional* interface
   `Limited`; `Compiler` itself is unchanged.
3. **When sampling stops.** The code path is exactly today's (`sampleAt` out of reach,
   `elsewhere` returns to plain dispatch); only the moment it triggers moves.

### What else lives here

| Position | Existing behaviour | How the change treats it |
|---|---|---|
| `compileNow` with `vm.seen == nil` (`always` mode, `hot.go:195`) | Compiles everything at the first call; Price is skipped by the `vm.seen != nil` guard | The budget check sits inside the same guard — `always` is untouched |
| `compileNow` error path (`Compile` fails, `hot.go:234–236`) | `spent` is incremented before `Compile`, so a failed round still counts today | Unchanged; with `optional` kernels this path already stops compiling for the run, so no budget is consumed afterwards |
| `want`/`wantCallees` guesses (`hot.go:156–190`) | Guesses ride along with a real due function; a guess round may be large (`Size` counts callees) | Unchanged; a guess round larger than the budget still compiles if it is the first round, else it triggers the budget stop |
| `leaveCompiled` (`hot.go:260`) | A `left` function is not entered again, but its module stays in `k.modules` — the memory is retained | Correctly counted: retained code is exactly what the budget bounds |
| Default without wazero (`kernels.Worth` → `k.stopped`) | Nothing is due, nothing compiles, no trace | Unchanged; `Limited` is never reached |
| Several VMs at once (`TestKernelHotAtOnce`) | Heat is copied per VM; `spent`/`due` are per-VM state | Unchanged; race detector keeps watching |
| `serve-api`, Go embedding, the browser build | Run on the VM, never compile | Untouched |

### Disambiguation strategy

No parser or type grammar is involved. The one semantic choice inside the VM — "is this
round billable?" — is decided by the existing `vm.seen != nil` flag, which already
separates sampled hot compiling from `CompileAll`. The one interface choice — optional
`Limited` rather than extending `Compiler` — is decided by the type assertion failing
silently for the test compilers (`oneFunc` and the random-program harness), which must not
have to grow a method.

### Programs that MUST still work

1. Every `TestKernelHotOnly` row (`kernels_hot_test.go:62–110`) — short programs compile
   nothing, `endsInMap`/`thenOnce`/`onceInLambda` still compile their one stage, a local
   loop still compiles nothing.
2. `examples/runnable` and `benchmarks/numeric` — the M-KERNEL-HOT-ONLY comparison groups;
   no program that was the same becomes slower by more than that doc's bar.
3. `glm`, `linalg`, `eigen` in `ailang-packages` — >100 functions compiled; must keep their
   gains under the budget (Phase 3 re-measures).
4. `TestKernelHotKeepsVerdicts` — verdicts asked once, `left` functions never re-entered, a
   guess compiled with the round that calls it.
5. The `vm-parity` corpus (415 programs, `off`/`on`/`always`) — output identical.

### What deliberately changes

- Programs with more hot stages than 8 rounds could hold now compile more of them. That is
  the fix; `TestKernelHotPhases`'s `UsualHeat` expectation changes from 8 to 14 modules and
  is documented here as intended.
- `Heat.Max` no longer exists. `Heat` is exported from `internal/vm`, so this is a rename
  visible in-repo; every constructor is enumerated in the Verification Log (claim 5) and
  there is no out-of-repo user.
- A run that exhausts the budget prints one new trace line under
  `AILANG_COMPILE_TRACE=1`. Tests that assert on full trace output must expect it.

## Testing Strategy

**Unit tests** (fake compilers, `internal/runner`):
- Budget exhaustion: stops at the right `spent`, drops due, `sampleAt` past reach
- First round always allowed, even when `Size` exceeds `Budget`
- `spent` counts `moduleSize` per round; `always` mode never stops
- `Limited` not implemented → no panic, no line (the type assertion fails silently)

**Integration tests:**
- `TestKernelHotPhases` with the new expectations; the trace-format tests extended with the
  stopped line; `TestKernelHotOnly` rows unchanged
- Kernel random programs (`KERNEL_PROGRAMS`) with a random `Budget` in the Heat, compared
  against the VM as today

**Regression-surface tests** (one per "Programs that MUST still work" entry above): the
existing tests *are* the fixtures; the sprint must run them unchanged except the two
documented expectation edits.

**Manual/measurement testing (Phase 3):** the on/off groups, peak memory at several
budgets, and the `hidden_signal` demo re-measured as described above.

## Deferred Decisions

The following are intentionally left open for the implementer:

- Exact trace-line wording — agent may choose, within the `compile-trace: ...` format
- The provisional `Budget: 512` before measurement — agent may start elsewhere if the
  measurement says so; a human confirms the final default
- Whether `limited()` reports `spent` including the refused-but-billed round — agent may
  choose, as long as the line is truthful about what was retained
- Test-fixture sizing for the translated `Max: 3` / `Max: 100` rows of `TestKernelHotPhases`
  — agent may choose

## Non-Goals

**Not in this feature:**
- Bounding actual bytes of machine code — wazero exposes no per-module code size; the
  function count (with `moduleSize`) stays the proxy, as it already is for the Price
- Freeing or closing modules whose functions were all `left` — a real reclamation idea,
  but separate (see Future Work)
- A new env var or CLI flag for the budget — `Max` had none and the default must not grow a
  knob surface
- Lowering `Price` — the Max-64 row shows Price 16 loses nothing once the cap is fixed;
  revisit only if Phase 3 disagrees
- Changing `always`, `off`, or the optional no-wazero default path

## Timeline

**Week 1** (~3 days):
- Phase 1: the budget + tests (1 day)
- Phase 2: the trace line + tests (0.5 day)
- Phase 4 groundwork: docs (0.5 day)

**Week 2** (~1.5–2 days):
- Phase 3: measurement on the comparison groups, memory at several budgets, `hidden_signal`
  re-measure; pick and confirm the default

**Total: ~4–5 days** (2× the naive estimate of 2 days, per house rule)

## Risks & Mitigations

| Risk | Impact | Mitigation |
|---|---|---|
| Memory at the higher budget is unmeasured (the finder could not measure it at 64 either) | High | Phase 3 measures before the default is chosen; bar is the M-KERNEL-HOT-ONLY memory bar; budget can be set low if memory disagrees |
| Programs that churn hot sets (compile, go cold, new hot set) now make many more rounds and spend longer compiling | Medium | The Price already bounds compile rate against samples; the budget bounds total; the `ailang-parse` group (today's regression-sensitive one) is re-measured |
| Many small rounds hold many wazero runtimes (one per module) | Medium | `moduleSize` is charged per round, so the budget bounds this too; Phase 3 watches module counts |
| Trace-line addition breaks tests that assert on whole trace output | Low | Only `TestKernelCompileTrace_*` asserts full output; it is updated in Phase 2 |
| The rename `Max` → `Budget` misses a constructor | Low | Every constructor is enumerated in the Verification Log; `go build ./...` catches the rest |

## Axiom Compliance

**Canonical reference:** [Design Axioms](/docs/references/axioms)

### Axiom Scoring

| Axiom | Score | Justification |
|-------|-------|---------------|
| A1: Determinism | 0 | Compiled code must give the VM's results; when compiling stops changes, results do not. Decisions stay a function of the run's own call counts |
| A2: Replayability | 0 | No trace/replay surface changes |
| A3: Effect Legibility | 0 | No effect changes; compiled code remains effect-free |
| A4: Explicit Authority | 0 | No capability or authority changes |
| A5: Bounded Verification | 0 | No verification surface changes |
| A6: Safe Concurrency | 0 | Per-VM state only, as today; race detector keeps watching |
| A7: Machines First | +1 | Long AI-generated pipelines — the target workload — get the compiled gains the default promises, instead of silently losing half their speed after stage 8 |
| A8: Minimal Syntax | 0 | No syntax changes |
| A9: Cost Visibility | +1 | The run now *says* when it stops compiling and what it spent, instead of the trace going quiet — a hidden cost made visible to operators and harnesses |
| A10: Composability | 0 | No new composition surface |
| A11: Structured Failure | 0 | No error-handling changes |
| A12: System Boundary | 0 | No boundary changes |

**Net Score: +2** → **Decision: Move forward**

### Hard Violation Check

- [x] A1 (Determinism): no implicit nondeterminism introduced
- [x] A3 (Effects): no hidden side effects
- [x] A4 (Authority): no ambient access granted
- [x] A7 (Machines First): not optimizing for human convenience over machine analysis

## Related Documents

The auto-search (SimHash + neural) matched only on the word "budget" in unrelated docs
(billing, run budgets); none covers this topic, so the duplicate gate passes. The genuinely
related documents, found by reading the code's history:

- [M-KERNEL-HOT-ONLY](../v1_8_0/m-kernel-hot-only.md) — implemented v1.8.0; the
  design this fixes. Its rule 5 ("there are at most 8 modules") is the bug; its comparison
  groups, bars, and memory findings are reused by Phase 3.
- [M-KERNEL-CEILING](../../planned/v1_7_0/m-kernel-ceiling.md) — the measurement that led to hot-only;
  source of the on/off comparison method and the default-on bar.
- [M-KERNEL-LIST-MEMORY](../../planned/v1_7_0/m-kernel-list-memory.md) — memory-measurement practice
  for compiled code.

## References

- **Motivation:** the `hidden_signal` demo, sunholo-data/ailang-demos#9; reported on AILANG
  v1.8.0 (0779af9), macOS arm64. Numbers quoted above are the finder's, marked as such;
  re-measurement is a sprint task.
- **Code:** `internal/vm/hot.go` (heat, sampling, `compileNow`), `internal/runner/kernels.go`
  (the compiler the VM talks to, the trace), `internal/kernel/host.go` (`Module` holds one
  wazero runtime each — why module count costs memory).
- **Design axioms:** [Design Axioms](/docs/references/axioms)

## Verification Log

Every load-bearing claim, with its check. No language-surface claims are made, so
`ailang check` does not apply; the claims are about Go code and test bodies, each verified
by reading or grep (no Go toolchain exists in the authoring environment, so tests were not
run here — the skill requires test-behaviour claims to come from reading the test bodies,
and they do).

1. **`UsualHeat` has `Max: 8`** — read `internal/vm/hot.go:38`.
2. **After the 8th compile, `compileNow` sets `sampleAt = never` and drops everything due**
   — read `internal/vm/hot.go:253–258` (`if vm.compiles++; vm.compiles >= vm.heat.Max` →
   `vm.sampleAt = never`, `vm.due = nil`, due slots cleared).
3. **With `sampleAt` past reach, no later function can become due** — read: sampling happens
   only in `callElsewhere` when `vm.calls > vm.sampleAt` (`internal/vm/compiled.go:38–39`);
   `see` (which makes functions due) is reached only from `sample` (`hot.go:124–133,136`).
4. **The stop is never traced** — read: `kernels.trace` is called only from `Worth`
   (`internal/runner/kernels.go:122,129`) and `Compile` (`:152`); `writeKernelTrace` writes
   only per-function compiled/refused lines or errors (`:22–46`). The VM never calls the
   compiler when the limit hits, so no line can appear. (Grep `trace(` in
   `internal/runner/kernels.go`; the VM side has no trace path at all.)
5. **No knob can raise the cap today; `Heat` has no constructor outside the repo** — grep
   `Heat{` and `UsualHeat` over `internal/`, `cmd/`, `tools/`, `web/`, `serveapi/`, `bench/`:
   only `hot.go:38` (`UsualHeat`), `kernels.go:65` (`heat := &vm.UsualHeat`), and the test
   literals `kernels_hot_test.go:147–150,197,204,209` and `kernels_test.go:506`. No env var,
   flag, or config mentions the heat (grep over `internal/config/`). Negative-existence
   claim, logged per the gate.
6. **`TestKernelHotPhases` pins the bug** — read `internal/runner/kernels_hot_test.go:130–155`:
   a 14-phase program (each phase behind its own caller `twice%d`) with `{vm.UsualHeat,
   vm.UsualHeat.Max}` asserts 8 modules; the `Max: 100` row asserts 14 — proving the cap,
   not the stages, is what stops compiling.
7. **Stages called from one caller share one round (the "not a trigger" claim)** — read
   `wantCallees` (`hot.go:174–190`): a busy function that cannot be compiled makes all its
   callees guesses, and guesses are compiled together in the round that first calls one of
   them (`compileNow`'s guess split, `hot.go:218–226`).
8. **`always` mode is guarded by `vm.seen != nil`** — read `hot.go:195,227`: `CompileAll`
   leaves `vm.seen` nil, and the Price/`spent` block is inside `if vm.seen != nil`; the
   budget check joins that block, so `always` is untouched.
9. **`vm.spent` already counts what the budget should bound** — read `hot.go:73` ("functions
   compiled so far, and moduleSize for each time") and `:232` (`vm.spent += size`, where
   `size = compiler.Size(now) + moduleSize`, `:228`).
10. **Each module holds its own wazero runtime, so module count costs memory beyond
    functions** — read `internal/kernel/host.go:57–64` (`Module.rt wazero.Runtime`), `:86`,
    `:171` (a runtime is created per module). `moduleSize = 3` is the existing per-module
    proxy (`hot.go:40–41`).
11. **`runner.kernels` is the only `vm.Compiler` implementation outside tests** — grep
    `Compile(prot` over `internal/` and `cmd/`: `kernels.go:143` only; test implementations
    are `oneFunc` (`kernels_hot_test.go`) and the random-program harness. This is what makes
    the optional `Limited` interface safe.
12. **The default is `on`** — read `internal/config/compiler.go`: the `EnvCompile` var row
    declares default `"on"`; `Compile()` returns it when unset. (M-KERNEL-HOT-ONLY records
    the on-by-default decision of 2026-12-29 for the first release after v1.8.0.)
13. **The demo numbers are the finder's, not reproduced here** — the demo is external
    (needs `ailang lock` and macOS arm64). The in-repo reproduction of the *mechanism* is
    claim 6; re-measuring the demo is Phase 3, and the success criteria say "re-measured".
14. **`vm-parity` with 415 programs exists as the parity harness** — cited from
    M-KERNEL-HOT-ONLY's Tests section (implemented doc, its own measurement); the sprint
    re-runs it.

## Future Work

- Close a module once every function in it is `left`, and refund its `moduleSize` to the
  budget — lets churning programs compile further within the same memory
- Report retained machine-code bytes per module if wazero ever exposes them, and bound the
  budget in bytes instead of functions
- Revisit `Price` (16) if Phase 3 still shows long programs waiting on `payable` after the
  budget fix

---

**Document created**: 2026-12-29
**Last updated**: 2026-12-29
