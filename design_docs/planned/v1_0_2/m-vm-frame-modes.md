# M-VM-FRAME-MODES — let the bytecode VM enforce moded effect frames (`@limit`/`@min` budgets, `Rand` mode, `Net` scope)

**Status**: Planned — proposer output of `design-doc-creator`; nothing here is approved until a human rules on the High-Impact Decisions.
**Target**: v1.0.2
**Priority**: P1 — a measured ~11–20× performance cliff on a documented, first-class language feature (`@limit`, [docs/docs/reference/effects.md:285–323](../../../docs/docs/reference/effects.md)), and a hard `--strict-bytecode` gate (BC001) that rejects *every* budgeted program. No wrong results, no data loss on HEAD, so not P0.
**Estimated**: ~4 days (2× the ~2-day naive estimate: 1.5d plumbing + 1d budget parity + 1d Rand/Net + 0.5d docs/benches)
**Dependencies**: none blocking. Complementary, not duplicate: the user-ADT bridge identity lane stays with [M-VM-COVERAGE Phase 2c](../v0_55_0/m-vm-coverage-letrec-prelude-bridge.md) (see Lane Comparison); the package-side workaround (drop `@limit` from `terminal_ui` adapters) is [M-TERMINAL-UI-LOOP-LAB-HARDENING D1](../m-terminal-ui-loop-lab-hardening.md), which explicitly cross-tracks this doc as the core lane.
**Source**: field shift report (sf-1, 2026-12): AILANG v1.0.0-rc.5 pinned runtime (reporter binary commit `06a47fd44`, md5 `53e8d3bb`), `--bytecode`. All claims re-verified first-party this session on this checkout's v1.0.1 binary (commit `d12bfa34`); the warning text, mechanism, and behavior are identical on both. See Verification Log.

## Problem Statement

A function that declares an effect-budget annotation (`IO @limit=1`), a seeded/crypto Rand mode, or a
Net public scope carries a *frame mode*: the evaluator pushes a frame onto the shared effect context
when the function is applied and pops it on return
(`internal/eval/eval_apply.go:62, 138`, `internal/eval/eval_evaluator.go:349–425`). The bytecode VM has no
moded-frame hook — a documented deferral since [M-NET-SCOPE-PUBLIC D-C/V9](../implemented/v0_52_0/m-net-scope-public.md)
(v0.52.0: "the bytecode VM has no moded-frame hook") — so `internal/gen/lower/program.go:320–335`
lowers every such function to an **EvalOnly stub**: the call routes through the interop bridge and the
**whole body, including every callee, runs on the tree-walking evaluator**, ~11–20× slower than the VM.

That is bad but bounded (a bridge call is cheap: measured below). The measured cliff is the
**cascade**: a VM caller that passes a value the bridge cannot convert — a user ADT, per
`internal/vm/convert.go:104–112` — cannot call its EvalOnly callee at all, so
`internal/bytecode/compiler/bridge_safety.go:65` (`markBridgeUnsafeCallers`) demotes the **caller** to
evaluator-only too, transitively up to the entry, and `internal/runner/vm.go:259–277` then hands the
**entire program** to the evaluator. All the pure work in those callers — the part that should be the
VM's fastest case — silently runs on the evaluator, with only a non-fatal warning.

**The repro** (18 lines, `vmt2.ail` — from the field report, reproduced first-party this session):

```ailang
module vmt2
import std/io (println)
type Mode = Fast | Slow
pure func fib(n: int) -> int = if n < 2 then n else fib(n - 1) + fib(n - 2)
func ask(m: Mode) -> int ! {IO @limit=1} = { println("asked"); match m { Fast => 1, Slow => 2 } }
export func plainMain() -> () ! {IO} = println(show(fib(30)))
export func limitedMain() -> () ! {IO} = { let k = ask(Fast); println(show(fib(30) + k)) }
```

```
$ ailang run --quiet --bytecode --caps IO --entry plainMain   vmt2.ail  →  0.17 s   (reporter)   / 0.81 s (this session)
$ ailang run --quiet --bytecode --caps IO --entry limitedMain vmt2.ail  →  3.22 s   (reporter)   / 9.09 s (this session)
  ⚠ bytecode: 1 evaluator-only function(s) reachable from limitedMain …
    vmt2.limitedMain at vmt2.ail:7: references evaluator-only vmt2.ask, whose parameter 1
    (ADT Mode) cannot cross the VM/evaluator bridge; vmt2.ask is evaluator-only because:
    IO @limit=1 frame needs the evaluator (the bytecode VM cannot push it)
```

**The cliff is the compound of two independent gaps** (both isolated first-party, this session —
see Verification Log V3/V4):

| Variant | What it isolates | `--bytecode` time (this session) |
|---|---|---|
| `plainMain` | no budget, no ADT | 0.81 s |
| `framedMain` — `askInt(n: int) ! {IO @limit=1}` | frame mode alone; caller bridges with an `int` | **0.81 s** (only the tiny callee runs on the evaluator) |
| `adtMain` — `askMode(m: Mode) ! {IO}` (no `@limit`) | ADT parameter alone | **0.78 s** (compiles to the VM fine) |
| `limitedMain` — `ask(m: Mode) ! {IO @limit=1}` | **both**: EvalOnly callee × unbridgeable signature | **9.09 s** — caller cascades to evaluator-only; `fib(30)` (8.47 s on the evaluator, 0.75 s on the VM) drags down with it |

**Impact:**
- **Real consumer**: Stapledon's Voyage loop lab. The terminal shell (`sunholo/terminal_ui` 0.3.0
  adapters `choose`/`readInput`/`writeFrame` declare `IO @limit` — see
  [M-TERMINAL-UI-LOOP-LAB-HARDENING F1](../m-terminal-ui-loop-lab-hardening.md)) drives a pure
  strict-bytecode kernel; with the real star catalogue (302,808 stars) the opening takes ~9–13 s on
  the VM but ~55 s in the shell, because the shell's cascade pushes the pure kernel onto the evaluator.
- **Feature-level**: `@limit`/`@min` are first-class, documented semantics
  ([effects.md](../../../docs/docs/reference/effects.md)). Under `--strict-bytecode` **any** program
  declaring them is rejected wholesale as BC001 before it starts — the language's flagship
  cost-visibility feature (A9) is incompatible with its flagship fast engine, and the only "fix" a
  consumer has today is to *delete the annotation* (the loop-lab hardening doc's D1 trade).
- **Severity floor**: worst case today is a silent ~11–20× slowdown with a warning; correctness is
  preserved (the evaluator enforces the frames). The `--strict-bytecode` path fails loudly (BC001).

## Goals

**Primary Goal:** Functions declaring `@limit`/`@min` budgets (and, by the same mechanism, `Rand`
mode and `Net` scope) compile to native VM bytecode that enforces the identical frames — so the
frame-mode EvalOnly class disappears and no caller ever cascades to the evaluator *because of a
budget annotation*.

**Success Metrics:**
1. `limitedMain` (vmt2 shape, new regression fixture) under `ailang run --bytecode
   --strict-bytecode --caps IO --entry limitedMain` runs with **zero** BC001, evaluator-identical
   output, and wall time within **1.5×** of `plainMain` on the same machine (measured; today:
   rejected under strict, 11× slower non-strict).
2. **Zero** functions appear in `WarnEvalOnly`/`EvalOnlyReachable` with a frame-mode reason
   (top-level functions; the "frame needs the evaluator" reason string leaves the reachable set).
3. Engine parity (evaluator vs strict VM, `internal/testing/engine_parity_test.go` shape):
   identical results AND identical errors for `@limit` exhaustion, `@min` underrun (normal exit and
   error-suppressed exit), charge bubbling to the innermost frame, per-invocation isolation,
   `Rand[mode=seeded]` draws, `Net[scope=public]` enforcement.
4. `examples/runnable` VM-native coverage count does not decrease (`docs/LIMITATIONS.md` row:
   186/205 today); budget/rand/net fixtures move from fallback to NATIVE.

## High-Impact Decisions

| Decision | Why High Impact | Chosen By | Deadline | Change Cost |
|----------|-----------------|-----------|----------|-------------|
| D1: The VM pushes moded frames through the **shared `EffContext`** (`vm.Effects.PushBudgetFrame`/`PopBudgetFrame`, `PushRandMode`/`PopRandMode`, `PushNetScope`/`PopNetScope`), not VM-local counters | One enforcement point for both engines → byte-identical budget errors, and VM-native effect builtins (`OpEffectCall` → `spec.Impl(vm.Effects, …)`) are charged automatically. A VM-local scheme would fork the semantics | human (this doc's approval) | design | high |
| D2: Mode scope — budgets (`@limit`/`@min`) **and** `Rand` mode **and** `Net` scope in one milestone (one mechanism, three annotations) vs budgets only | All three share the push/pop mechanism (`internal/gen/lower/frame_modes.go:38–56`); shipping one and re-stubbing the others leaves the BC001 gate half-closed. But Rand/Net add parity surface | human at design review (recommendation: all three) | design | med |
| D3: **Framed functions lose tail-call optimization on the VM** — the compiler must not emit `OpTailCall` from a framed caller (today `internal/bytecode/compiler/call.go:294` emits it unconditionally) | This matches the evaluator's existing D4 rule (`internal/eval/eval_apply.go` `replaceable`: budget/rand/net frames are never replaced — `internal/eval/tail_call_test.go:133` `TestTailCall_DisqualifiedFramesStayNested`); diverging would double-pop or skip pops. Consequence: framed self-recursion is depth-bounded on **both** engines (already evaluator truth today) | compiler semantics (agent), human sign-off on the documented consequence | design | med |
| D4: Nested lambdas declaring frame modes stay evaluator-only this milestone (`frameModePanic` in `internal/gen/lower/frame_modes.go:77–81` retained) | Lifting it means closures carrying per-call frames through `OpCallClosure`/HOF paths — more surface than the reported pain needs | agent (Phase 4 optional) | design | low |
| D5: Prototype annotation layout — new `FuncPrototype` fields (a `FrameModes` struct) vs an image-level side table | In-memory image only (no serialization format — V14), so both are safe; fields are simpler and disasm-visible | agent | implementation | low |
| D6: No new error/diagnostic codes — `WarnEvalOnly` and BC001 sets shrink naturally; a frame-mode prototype that *also* fails to compile keeps today's EvalOnly behavior (annotations ignored on stubs) | Error codes are a shared namespace; none are needed. Evaluator's own FunctionValue frames remain authoritative for the bridge path | agent | implementation | low |

### Design Freeze

Before implementation begins, these must be resolved:

- [ ] D1 — VM pushes frames on the shared `EffContext` (the core mechanism choice of this doc)
- [ ] D2 — mode scope for v1.0.2 (recommendation: all three modes)
- [ ] D3 — human sign-off that framed-recursion-is-depth-bounded (matching the evaluator's D4
      rule) is acceptable *as the documented semantic on both engines*, since it becomes observable
      on the VM for the first time

## Deferred Decisions

The following are intentionally left open for the implementer:

- Exact `FrameModes` field spelling and where it renders in `ailang disasm` — agent
- Push/pop mechanics (per-`Frame` push bookkeeping vs wrapped call sites at `acquireFrame`/`OpReturn`) — agent, constrained by the frame-stack-balance invariant test below
- Which existing fixtures become formal parity-table rows vs new files — agent
- Whether `ailang doctor`/coverage tooling surfaces "framed functions now VM-native" — agent

## Solution Design

### Overview

Stop stubbing. A function with a frame mode is *ordinary code plus an annotation*: lower it
normally, record its frame modes on the `FuncPrototype`, and have every VM path that begins
executing a function body push the declared frames on the shared effect context before the body
and pop them (with the exact evaluator semantics) on every exit. Because the VM and the evaluator
already share one `EffContext` (`internal/runner/vm.go:246–249` wires `machine.Effects` from the
runtime's evaluator), enforcement, budget charging, exhaustion errors, `@min` underrun checks and
Rand/Net modes all come from the same code — there is exactly one place in the system that knows
what a budget frame means, and both engines now call it.

This closes the reported cliff at its root: `vmt2.ask` compiles to the VM, `limitedMain` never
meets an EvalOnly callee, the ADT never approaches the bridge, and `fib(30)` stays on the VM. It
also un-blocks `--strict-bytecode` for every budgeted program (BC001 set shrinks by the whole
frame-mode class), which is the gate the loop lab's Makefile enforces — and it means
`terminal_ui`'s adapters can **keep** their `@limit` annotations (A9) instead of trading them away
(the package lane's D1 workaround remains available but stops being forced).

### Architecture

**Components:**

1. **Prototype annotations** (`internal/bytecode/image.go`, `internal/gen/stmt/stmt.go`):
   a `FrameModes` struct — `BudgetLimits map[string]int`, `BudgetMins map[string]int`,
   `RandMode string`, `NetScope string` — on `stmt.FuncDecl` (IR) and `FuncPrototype` (image).
   Populated by the lowering from `types.TFunc2.EffectRow` using the *same extraction* the stub
   decision uses today (`frameModeReason`; refactor it to return the data, keep the reason string
   derived from it so the two can never drift). `FuncPrototype` validation gains: an EvalOnly stub
   must have empty annotations (annotations without a body are meaningless — the bridge path lets
   the evaluator push its own frames).
2. **Lowering change** (`internal/gen/lower/program.go:320–335`): delete the top-level
   frame-mode stub branch — fall through to normal compilation and annotate. The `frameModePanic`
   for *nested* lambdas stays (D4). Every other EvalOnly trigger is untouched.
3. **VM enforcement** (`internal/vm/`): one helper —
   `pushFrameModes(proto) (popFn func(bodyErr error) error)` — called at every site that installs
   an active frame: `Run` (entry), `OpCall` (`vm.go:353` acquireFrame), `OpTailCall` (frame reuse),
   `CallClosure` (`closure_call.go:50`, used by HOF builtins and the terminal body callback). Pop
   at the matching frame exit: `OpReturn` and every error unwinding past that frame. Pop semantics
   **must** copy the evaluator exactly: `PopBudgetFrame(fnName, bodyErr)` runs the `@min` check only
   on normal exit (suppressed on error), Rand/Net pop unconditionally in LIFO order. Per-frame
   push bookkeeping makes a multi-frame error unwind correct.
4. **TCO rule** (`internal/bytecode/compiler/call.go`, `compileTailReturn`): if the *currently
   compiled* function is framed, emit `OpCall`, not `OpTailCall` (D3). Tail calls *into* a framed
   callee are fine: the reused frame pushes the callee's modes on entry and pops on its exit.
5. **Bridge interplay — unchanged**: `bridge_safety.go` is not touched; its EvalOnly input set
   simply loses the frame-mode class. A framed VM function that calls a still-EvalOnly callee
   (e.g. an unwired effectful builtin) crosses the bridge with its frames **active on the shared
   context**, so the callee's effects charge to the VM-pushed frame — one parity test pins this.
6. **Strict/warning surfaces — unchanged machinery**: `strict_report.go`/`WarnEvalOnly` shrink
   automatically; no new codes (D6).

### Implementation Plan

**Phase 1: Plumbing — budgets on the VM** (~1.5 days)
- [ ] `FrameModes` on `stmt.FuncDecl` + `FuncPrototype`; extractor refactor in `frame_modes.go`; image validation
- [ ] Remove the top-level stub branch in `lower/program.go`; annotate instead
- [ ] VM push/pop helper + wiring at `Run`/`OpCall`/`OpTailCall`/`CallClosure`; per-frame pop bookkeeping; `OpEffectCall` unchanged (charges flow through `vm.Effects`)
- [ ] TCO rule in `compileTailReturn`
- [ ] Unit tests: annotations survive lowering→compilation; framed `OpCall` charges a VM-native effect; frame-stack depth is **identical at VM exit to VM entry** (the balance invariant — run after every parity/bench test)

**Phase 2: Budget parity** (~1 day)
- [ ] Parity (evaluator vs strict VM): `@limit` exhaustion error identical; `@min` underrun on normal exit, suppressed on error exit; innermost-frame attribution (charge bubbling); per-invocation isolation (fresh frame per call, caller's prior ops don't shrink callee's `@limit` — the documented semantics, effects.md:310–323)
- [ ] Framed function calling a (still) EvalOnly callee through the bridge: charges land on the VM-pushed frame
- [ ] vmt2-shaped regression fixture: `limitedMain` strict-clean, time-bounded vs `plainMain` (Success Metric 1)
- [ ] `--strict-bytecode` accepts `examples/tests/test_capability_budget_exhausted.ail` and `examples/reference/capability_budgets.ail` shapes

**Phase 3: Rand + Net modes** (~1 day, contingent on D2)
- [ ] Same push/pop plumbing for `Rand[mode=seeded|crypto]` and `Net[scope=public]`; VM rand/net builtins honor the shared context (they already route through `spec.Impl(vm.Effects, …)`)
- [ ] Parity: seeded draws identical on both engines; public-only network policy identical; mode frames pop on error
- [ ] Fixtures: `examples/modal_rand.ail`, `examples/runnable/net_scope_public.ail` strict-clean

**Phase 4 (optional): lift `frameModePanic` for nested lambdas** (~0.5 days)
- [ ] Closures with frame modes compile; frames push at `OpCallClosure` call time
- [ ] Only if Phase 1–3 lands green and the loop lab confirms no need first

### Pipeline Pass Coverage

This design does not add or modify a compiler pipeline pass (the lowering pass gains an
annotation, not a new traversal) — but per the checklist, the frame-mode extraction today reads
`types.TFunc2.EffectRow` at two sites (`program.go:324` top-level, `expr.go:192` nested lambdas)
and **both** keep working from the same extractor after the refactor. Contract expressions
(`requires`/`ensures`) are unaffected (they are not lambdas and cannot declare frames).

### Files to Modify/Create

**Modified files:**
- `internal/gen/stmt/stmt.go` (+8) — `FrameModes` on `FuncDecl`
- `internal/gen/lower/frame_modes.go` (+30/−10) — extractor returns data; reason string derived
- `internal/gen/lower/program.go` (+6/−12) — stub branch → normal compile + annotate
- `internal/bytecode/image.go` (+25) — `FrameModes` on `FuncPrototype` + validation
- `internal/bytecode/compiler/compiler.go` (+10) — copy annotations into the prototype
- `internal/bytecode/compiler/call.go` (+6) — TCO rule (D3)
- `internal/vm/vm.go` (+55) — push/pop at `Run`/`OpCall`/`OpTailCall`; pop bookkeeping on `Frame`
- `internal/vm/closure_call.go` (+12) — `CallClosure` path
- `docs/docs/reference/effects.md` (+5) — note VM enforcement (remove any evaluator-only caveat)
- `docs/LIMITATIONS.md` (±2) — update the `--bytecode` VM coverage row

**New files:**
- `internal/vm/frame_modes_test.go` (~250 LOC) — push/pop, balance invariant, charging, error paths
- parity additions in `internal/testing/engine_parity_test.go` (+~120 LOC) — budget/rand/net rows
- a vmt2-shaped fixture (module + entry pair) under `examples/tests/` or `internal/testing/testdata` (~20 LOC)

## Examples

### Example 1 — the reported repro, before/after

**Before (measured this session, v1.0.1):** `limitedMain` warns (`… references evaluator-only vmt2.ask,
whose parameter 1 (ADT Mode) cannot cross the VM/evaluator bridge …`), runs 9.09 s, and is
**rejected** under `--strict-bytecode`.

**After (expected, Success Metric 1):** `ask` compiles to VM bytecode with
`FrameModes{BudgetLimits: {"IO": 1}}`; `OpCall` to `ask` pushes the frame on the shared context,
`println` inside `ask` charges it, `OpReturn` pops it. `limitedMain` is an ordinary VM function —
no bridge, no cascade, no warning. Same output, ~0.8 s, strict-clean.

### Example 2 — budgets still bite on the VM

```ailang
func twice() -> () ! {IO @limit=1} = { println("a"); println("b") }  -- second println: budget error
```

Runs under `--bytecode --strict-bytecode` and fails with the **same** budget-exhaustion error the
evaluator produces (same `effects` package, same context) — enforcement parity, not just speed.

### Example 3 — the loop lab keeps its annotations

`sunholo/terminal_ui` adapters keep `! {IO @limit=1}`; the strict gate the Stapledon Makefile
enforces passes with the annotations intact. The package lane's D1 (delete the budgets) stops
being forced by the engine — it becomes a genuine, unconstrained A9 trade for that package to make
on its own merits.

## Success Criteria

- [ ] vmt2 fixture: `limitedMain` strict-clean, evaluator-identical output, ≤1.5× `plainMain` time (measured, recorded in the implementation report)
- [ ] Zero frame-mode reasons in `WarnEvalOnly`/`BC001` output for top-level functions (reason string grep on a corpus run)
- [ ] Parity green: `@limit` exhaustion, `@min` normal/error exit, charge bubbling, per-call isolation, `Rand[mode=seeded]`, `Net[scope=public]` — evaluator vs strict VM, identical results and errors
- [ ] TCO parity: framed self-recursion depth-bounded identically on both engines; **non-framed** tail calls still run 1,000,000 iterations in constant stack (existing VM TCO tests stay green)
- [ ] Frame-stack balance invariant: `EffContext` frame depth at program exit equals depth at entry, across the whole parity corpus and `examples/runnable`
- [ ] `make test`, `make test-core`, `make check-boundaries` pass; `make fmt`/`make lint` clean
- [ ] Documentation updated: `effects.md` (VM enforcement), `LIMITATIONS.md` coverage row; changelog entry for v1.0.2
- [ ] `examples/runnable` NATIVE count ≥ 186/205 (no regression; budget/rand/net fixtures move up)

## Conflict Surface

### Syntactic positions touched

No parser/lexer/type-system change: the *language* is untouched; a frame mode is an effect-row
annotation the type checker already resolves. The touched positions are all in the back end:

- **P1 — the lowering stub branch** (`internal/gen/lower/program.go:320–335`, the
  `lambdaFrameModeReason != ""` guard): currently occupied by *every* framed top-level lambda
  (module functions and top-level `let`-bound lambdas go through this path). After the change the
  same lambdas fall through to normal compilation. Nested lambdas keep the `frameModePanic`
  recovery path (`lower/expr.go:192`) — unchanged.
- **P2 — `FuncPrototype` schema** (`internal/bytecode/image.go:11`): gains `FrameModes`.
  Co-occupants of the position: `EvalOnly`/`EvalReason` (stub rollback clears
  `Instructions`/`LineInfo`/… via `markEvalOnly`). Interaction rule: **EvalOnly wins** — a framed
  function that fails to compile for another reason stays a stub, annotations are cleared with the
  body, and the bridge path (evaluator pushes its own frames from `FunctionValue`) is unchanged.
- **P3 — VM frame lifecycle** (`internal/vm/vm.go:101–122` `Run`, `:353` `OpCall`, `:364`+ `OpTailCall`,
  `:431` `OpReturn`, `internal/vm/closure_call.go:50` `CallClosure`): every site that installs an
  active frame. Co-occupants: the EvalOnly interop dispatch inside `OpCall` (mutually exclusive by
  construction — a proto is either a stub or compiled+annotated, never both executing), `overApply`
  (currying; each *full* application of a framed callee pushes once, matching the evaluator's
  per-application frames), HOF builtins and the `withTerminal` body callback (both enter via
  `CallClosure`).
- **P4 — tail-call emission** (`internal/bytecode/compiler/call.go:294`, unconditional today):
  framed *callers* stop emitting `OpTailCall`. Co-occupants of tail position: `IfExpr` branches
  (recursively tail), `OpReturn`. Callee-side framing does not block `OpTailCall` (the reused frame
  pushes the callee's modes at entry).

### What else lives here (shape table)

| Position | Existing valid form | Shape |
|---|---|---|
| `OpCall` on a proto | normal VM call | push frame, execute, pop at `OpReturn` |
| `OpCall` on a proto | EvalOnly stub | bridge dispatch, **no** VM frame, no push (evaluator pushes from `FunctionValue`) |
| `OpCall` over-applied | `overApply` curry | partial application holds no frames; full application pushes |
| `OpTailCall` | frame reuse | caller framed ⇒ not emitted (D3); callee framed ⇒ push at entry, pop at exit |
| `FuncPrototype` | stub vs compiled | annotations only on compiled protos (validation enforces) |
| lowering guard | framed vs non-framed lambda | same extraction function feeds both the reason string and the annotation |

### Disambiguation strategy

The push/pop decision is made from the callee prototype's static annotations — no dynamic type
tests, no lookahead. The stub-vs-compiled exclusivity is by construction (P2). The TCO rule reads
the *current function's* annotations in the compiler, not the callee's.

### Programs that MUST still work

All verified to exist (V17). These become regression fixtures:

1. `examples/reference/capability_budgets.ail` — the documented `@limit`/`@min` demo
2. `examples/tests/test_capability_budget_exhausted.ail` — exhaustion behavior
3. `examples/runnable/v1_dx_showcase.ail` — `budgeted() ! {IO @limit=5}` on the showcase path
4. `examples/runnable/net_scope_public.ail` — `Net[scope=public]` (Phase 3)
5. `examples/modal_rand.ail` — `Rand` modes (Phase 3)
Plus, evaluator-side semantics to mirror (read, not re-derived): `internal/eval/tail_call_test.go:133`
(D4 disqualification incl. `@limit`/`@min`/rand-mode cases) and `internal/effects/budget_frame_test.go`
(charge bubbling, innermost-first attribution, `@min` on normal exit, suppressed on error).

### What deliberately changes

- Non-strict `--bytecode`: framed functions move from the evaluator to the VM. The `WarnEvalOnly`
  list shrinks by that class; the reason string "… frame needs the evaluator (the bytecode VM cannot
  push it)" leaves the *reachable* set for top-level functions (no Go test pins that string — V19;
  two design docs quote it, both historical records and correct as of their writing).
- `--strict-bytecode`: programs previously rejected *solely* for frame modes now run. Anything that
  still fails does so for its real reason.
- Framed recursion on the VM is depth-bounded, not TCO'd (D3) — the evaluator's existing semantics
  made observable on a second engine. Programs relying on deep framed tail-recursion overflow on
  the evaluator **today**; they are not a regression, but this must be documented in `effects.md`.
- Not changed: nested lambdas declaring frame modes still make the enclosing function EvalOnly
  (Phase 4 would lift it); the ADT/closure bridge limits (M-VM-COVERAGE 2c); the B4 no-replay
  policy ([m-bytecode-vm-parity-bugs](../v1_0_0/m-bytecode-vm-parity-bugs.md)).

## Testing Strategy

**Unit tests** (`internal/vm/frame_modes_test.go`, `internal/bytecode/compiler/*_test.go`):
- annotations survive lowering → compilation → image validation
- push/pop on `Run`/`OpCall`/`OpTailCall`/`CallClosure`; pop on error paths; `@min` suppressed on error
- frame-stack balance invariant (depth at exit == depth at entry)
- TCO rule: framed caller emits `OpCall`; framed callee via `OpTailCall` pushes/pops

**Integration / parity** (`internal/testing/engine_parity_test.go` additions):
- budget exhaustion, `@min` underrun (both exits), charge bubbling, per-invocation isolation
- seeded Rand draws, Net public scope — evaluator vs strict VM identical results and errors
- framed VM function → bridged EvalOnly callee: charges land on the VM-pushed frame

**Regression-surface tests** (one per "Programs that MUST still work" fixture):
- each fixture runs NATIVE, strict-clean, evaluator-identical output

**Manual / bench**:
- vmt2 timing pair recorded before/after (`internal/runner/vm_bench_test.go` family)
- `scripts/verify_bytecode_parity.go` corpus: NATIVE count not below 186/205

## Non-Goals

**Not in this feature:**
- User-ADT bridge identity (both directions) — stays with [M-VM-COVERAGE Phase 2c](../v0_55_0/m-vm-coverage-letrec-prelude-bridge.md), which planned it first. This doc supplies new *perf* evidence for raising that lane's priority (see Lane Comparison) but does not re-plan it
- Eval→VM callbacks ("let pure callees of an EvalOnly function run on the VM") — deferred with rationale below
- Closures crossing the bridge (M-BYTECODE-2E)
- The quadratic VM list-cons regression from the same field report (200k-element tail-recursive cons build+map: 100k 11 s → 200k 39 s, evaluator 2× faster there) — a separate engine bug; the reporter offered a separate repro. File it as its own lane when the repro lands; do not widen this doc
- Go backend parity (removed in #2389; engines are the evaluator and the strict VM only)
- Nested-lambda frame modes (Phase 4 optional, not promised)

## Lane Comparison — the three candidate fixes from the field report

The report asked which lane to take. All three were analyzed; the mechanism evidence (V1–V13) decides:

| Lane | What it fixes | Effort | Residual gaps | Routing |
|---|---|---|---|---|
| **(c) VM pushes moded frames** (this doc) | The frame-mode EvalOnly class, root and branch: budgeted functions run natively; the repro's `ask` never becomes EvalOnly, so the cascade never starts; strict mode un-blocked | ~4 days | Other EvalOnly *causes* (unwired effectful builtins, polymorphism, closures in signatures) still exist, and unbridgeable-signature calls to *those* still cascade | **This doc** |
| **(b) Let ADTs cross the bridge** | The cascade for ADT-typed calls to any EvalOnly callee — including this repro (`limitedMain` stays on the VM, bridges `ask` with `Mode` converted) | ~2–3 days (planned estimate) | Framed functions remain evaluator-only: per-call bridge overhead, and **strict mode still rejects the program** (the loop lab's gate stays red). Value-shape wall remains for closures/erased types | Already queued: [M-VM-COVERAGE Phase 2c](../v0_55_0/m-vm-coverage-letrec-prelude-bridge.md) — recommend raising its priority to P1 on this doc's perf evidence; do not duplicate |
| **(a) Eval→VM callback** ("pure callees of an EvalOnly function run on the VM") | The *amplification* universally: any EvalOnly cause stops dragging pure callees onto the evaluator | largest — bidirectional bridge, reentrancy, per-call conversion cost | Does **not** shrink the EvalOnly set: strict mode still fails; every hot loop calling across the boundary pays a crossing per iteration | Future work (M-BYTECODE-2E, where "effect-trap callbacks" is already cross-referenced in `internal/runner/bridge.go:27`). Revisit only if a measured cascade survives both (b) and (c) |

**Recommendation:** (c) now — it is the root cause named in the warning itself ("the bytecode VM
cannot push it"), it is the only lane that fixes `--strict-bytecode`, and the shared `EffContext`
makes it the *least* new semantics of the three (the enforcement code already exists and is
exercised by the evaluator; the VM only learns to call it at the right moments). Then (b) via
M-VM-COVERAGE 2c with raised priority — it is the systemic antidote to the remaining cascade class
and this doc's measurements convert it from a correctness nicety to a measured perf item. (a) stays
deferred.

## Timeline

**Days 1–2** (~10 h): Phase 1 plumbing + Phase 2 budget parity start
**Day 3** (~5 h): finish Phase 2, fixtures, strict-mode runs
**Day 4** (~5 h): Phase 3 Rand/Net parity (contingent on D2), docs, benches, `verify_bytecode_parity` corpus run

**Total: ~4 days** (Phase 4 optional +0.5 day, only after Phase 1–3 is green)

## Risks & Mitigations

| Risk | Impact | Mitigation |
|------|--------|-----------|
| A call path is missed (HOF `CallClosure`, `overApply` full application, terminal body callback, entry `Run`) → frames not pushed, or worse: **not popped** (silent budget corruption, stale Rand/Net state) | High | Single push/pop helper; per-frame pop bookkeeping; the frame-stack **balance invariant test** runs across the parity corpus; `TestBudgetFrame_HasAnnotations`-style state assertions in `internal/effects` reused |
| Error-path divergence: `@min` check must be suppressed exactly when the body errored; multi-frame unwind (e.g. recursion limit) must pop at the right levels | High | Copy `PopBudgetFrame(fnName, bodyErr)` semantics verbatim (V8); mirror `TestTailCall_DisqualifiedFramesStayNested` and `TestEffContext_ErrorUnwind_NoStaleFrame` VM-side |
| TCO divergence: a framed caller's `OpTailCall` would skip its pop (LIFO violation) | High | The compiler rule (D3) removes the emission; a compiler test asserts no `OpTailCall` in a framed function's body |
| Rand/Net interaction with context cloning (`WithBudget` scopes share `randMode`/`netScope`/`BudgetFrames` — V7) | Medium | Phase 3 parity tests for seeded draws and public scope across scopes; if cloning semantics surprise, Phase 3 (not Phase 1) is where it surfaces, and D2 allows shipping budgets alone |
| Framed recursion now visibly depth-bounded on the VM (D3) surprises a consumer | Medium | Document in `effects.md`; the evaluator already behaves this way, so no cross-engine divergence is possible |
| `terminal_ui` D1 (drop `@limit`) lands meanwhile, weakening the field motivation | Low | The core lane is consumer-independent: any user code declaring `@limit` hits the same cliff; fixtures are in-repo, not in the package |

## Axiom Compliance

**Canonical reference:** [Design Axioms](/docs/references/axioms)

### Scoring

| Axiom | Score | Justification |
|-------|-------|---------------|
| A1: Determinism | 0 | Same enforcement code (shared `EffContext`); no new nondeterminism; seeded Rand unchanged in semantics |
| A2: Replayability | 0 | Trace/event semantics unchanged |
| A3: Effect Legibility | +1 | Budget/mode annotations are now honored on **every** execution engine instead of routing the whole dynamic extent to the evaluator (and being impossible under strict mode) |
| A4: Explicit Authority | 0 | No capability changes |
| A5: Bounded Verification | 0 | Type checking unchanged |
| A6: Safe Concurrency | 0 | No concurrency changes |
| A7: Machines First | +1 | Model-written budgeted code gets the VM's ~11–20× without restructuring; the machine-checkable strict gate (BC001) stops rejecting a documented feature |
| A8: Minimal Syntax | 0 | No syntax changes |
| A9: Cost Visibility | +1 | `@limit`/`@min` **are** the cost-visibility feature; today adding one degrades callers ~11× and forces consumers to delete annotations (loop-lab D1). Keeping them VM-runnable preserves the axiom's usability |
| A10: Composability | 0 | No module-system changes |
| A11: Structured Failure | +1 | Budget exhaustion/underrun errors are byte-identical across engines (one `effects` package); strict mode stops failing at dispatch |
| A12: System Boundary | 0 | No boundary changes |

**Net Score: +4** ✅ Proceed to implementation

### Hard Violation Check

- [x] A1 (Determinism): no implicit nondeterminism introduced
- [x] A3 (Effects): no hidden side effects; frames enforced identically on both engines
- [x] A4 (Authority): no ambient access granted
- [x] A7 (Machines First): measured speedup for model-written code, machine-checkable gates improved

## References

- **Package lane (same consumer, same defect F1)**: [m-terminal-ui-loop-lab-hardening.md](../m-terminal-ui-loop-lab-hardening.md) — its Problem Statement explicitly routes "VM moded frames" to "its own design doc"; this is that doc. Its D1 (drop `@limit` from the adapters) is the workaround this doc makes optional
- **ADT identity lane**: [m-vm-coverage-letrec-prelude-bridge.md](../v0_55_0/m-vm-coverage-letrec-prelude-bridge.md) Phase 2c (planned) — user-ADT bridge crossing; recommend priority raise on this doc's evidence
- **Deferral origin**: [m-net-scope-public.md](../implemented/v0_52_0/m-net-scope-public.md) (implemented v0.52.0) — D-C documented the VM's missing moded-frame hook as "fails closed"
- **VM lineage**: [m-bytecode-vm.md](../implemented/v0_11_0/m-bytecode-vm.md) (implemented) — M-BYTECODE-2E scope notes in `internal/vm/convert.go`, `internal/runner/bridge.go`
- **No-replay policy**: [m-bytecode-vm-parity-bugs.md](../v1_0_0/m-bytecode-vm-parity-bugs.md) (B4) — why the cascade's evaluator handoff must never silently re-run effects
- **Feature docs**: [docs/docs/reference/effects.md](../../../docs/docs/reference/effects.md) (`@limit`/`@min` per-invocation semantics), [docs/LIMITATIONS.md](../../../docs/LIMITATIONS.md) (`--bytecode` VM coverage row)
- **Field report**: sf-1 shift report 2026-12 (v1.0.0-rc.5, binary `06a47fd44`, md5 `53e8d3bb…`) — source of the vmt2 repro and the loop-lab measurements

## Verification Log

All claims verified first-party this session (v1.0.1 binary, commit `d12bfa34…`) unless marked "reporter".
Per the skill's hard gates: every "cannot/does not/has no" claim carries its evidence; the repro
timings were re-measured, not copied.

| # | Claim | Evidence | Status |
|---|---|---|---|
| V1 | The repro: `limitedMain` is ~11× slower than `plainMain` under `--bytecode`, with the quoted warning | Live run this session: `plainMain` 0.81 s, `limitedMain` 9.09 s, warning text matches the report verbatim (transcript in session); reporter's machine: 0.17 s / 3.22 s | Confirmed |
| V2 | The two causes are independent: frame mode alone is cheap (caller bridges), ADT param alone is fine | Live: `framedMain` (int param, `@limit=1`) 0.81 s ≈ `plainMain`; `adtMain` (ADT param, no `@limit`) 0.78 s, no warning | Confirmed |
| V3 | Pure work on the evaluator vs VM: `fib(30)` 8.47 s vs 0.75 s wall (≈11×; user time 9.2 s vs 0.5 s ≈ 18×) | Live: `ailang run --caps IO vmfib.ail` vs `--bytecode`, same machine this session; report's ratio ~20× | Confirmed |
| V4 | Frame-mode functions lower to EvalOnly stubs | Code read: `internal/gen/lower/program.go:320–335` (stub branch), `internal/gen/lower/frame_modes.go:38–56` (`frameModeReason`, exact reason string), `eval_apply.go:62` (evaluator pushes frames on apply) | Confirmed (code read, not inferred from output) |
| V5 | The VM has no moded-frame hook (negative) | `grep -rn 'PushBudgetFrame\|PushRandMode\|PushNetScope' internal/vm internal/bytecode` → empty; corroborated by M-NET-SCOPE-PUBLIC V9 (same grep, v0.52.0 era) | Confirmed (negative) |
| V6 | `FuncPrototype` carries no frame-mode annotations (negative) | Read `internal/bytecode/image.go:11–81` — fields end at EvalOnly/EvalReason; no budgets/rand/net | Confirmed (negative) |
| V7 | Frame enforcement lives on the shared `EffContext`, and rand/net state is shared across `WithBudget` scopes | Read `internal/effects/context.go:531–560` (`PushBudgetFrame`/`PopBudgetFrame`, @min suppressed on error), `:77–83, 523–524` (randMode/netScope shared), `internal/eval/eval_evaluator.go:60–90` (enforcer interfaces) | Confirmed |
| V8 | VM-performed effects charge through the shared context, so VM-pushed frames bill them automatically | Read `internal/vm/vm.go:665–667` (`OpEffectCall`), `internal/vm/effects.go:52–56` (`spec.Impl(vm.Effects, …)`); `context.go:388` `RequireCapWithBudget` | Confirmed |
| V9 | The runner shares one `EffContext` between engines | Read `internal/runner/vm.go:246–249` (`machine.Effects = effCtx` from the evaluator's context) | Confirmed |
| V10 | The bridge cannot carry user ADTs VM→evaluator, nor user-ADT results back (std ADTs only) | Read `internal/vm/convert.go:104–112` ("ADT values not yet supported (M-BYTECODE-2E scope)"), `:186–195` (`stdADTTag` only) | Confirmed |
| V11 | The cascade mechanism: unbridgeable signature to an EvalOnly callee demotes the caller, transitively to entry; entry-EvalOnly hands the whole program to the evaluator | Read `internal/bytecode/compiler/bridge_safety.go:33–77` (`markBridgeUnsafeCallers` fixed point), `internal/runner/vm.go:209–215` (reachable set), `:259–277` (entry-EvalOnly → `runtime.CallEntrypoint`) | Confirmed |
| V12 | Evaluator TCO disqualifies framed functions (D4); the VM/compiler emits `OpTailCall` unconditionally today | Read `internal/eval/eval_apply.go` `replaceable` ("budget frame pops with an @min check … such frames stay nested"), `internal/eval/tail_call_test.go:133–153` (asserts nested for @limit/@min/rand), `internal/bytecode/compiler/call.go:294` (unconditional emit) | Confirmed |
| V13 | The frame-mode reason string is produced in exactly one place and would leave the reachable set | Read `frame_modes.go:58–69` (reason built from modes); live warning quoting it; see V19 for tests | Confirmed |
| V14 | The bytecode image has no serialized format; prototypes are in-memory only (negative) | `grep -n 'Encode\|Decode\|Marshal\|Version' internal/bytecode/image.go` → empty; no file-format versioning needed for new prototype fields | Confirmed (negative) |
| V15 | User-ADT bridge identity is already planned (not duplicated here) | Read [M-VM-COVERAGE](../v0_55_0/m-vm-coverage-letrec-prelude-bridge.md) G4 + Phase 2c ("Give VM ADT values their type identity … round-trip user ADTs") — planned, unlanded (V10 shows convert.go still rejects) | Confirmed |
| V16 | The core lane was explicitly routed to its own doc by the package lane | Read [m-terminal-ui-loop-lab-hardening.md](../m-terminal-ui-loop-lab-hardening.md) Problem Statement ("a **core** question (VM moded frames) that deserves its own design doc") + D1 freeze item | Confirmed |
| V17 | All cited regression fixtures exist | `ls`: `examples/reference/capability_budgets.ail`, `examples/tests/test_capability_budget_exhausted.ail`, `examples/runnable/v1_dx_showcase.ail` (`budgeted() ! {IO @limit=5}` at :62), `examples/runnable/net_scope_public.ail`, `examples/modal_rand.ail` — all present | Confirmed |
| V18 | `@limit`/`@min` are documented first-class semantics (not an edge case) | Read `docs/docs/reference/effects.md:285–323` (per-invocation frames, isolation); no `std/*.ail` uses `@limit` (grep → 0 hits; corroborates M-TERMINAL-UI-LOOP-LAB-HARDENING's audit) | Confirmed |
| V19 | No Go test pins the "frame needs the evaluator" reason string (negative) | `grep -rn "frame needs the evaluator" internal/ cmd/` (Go files) → only the producer `frame_modes.go`; hits otherwise are design-doc history | Confirmed (negative) |
| V20 | No new error codes are proposed; existing budget error surface is shared | `grep -rn 'BudgetUnderrunError\|budget exceeded' internal/effects/` → existing typed errors; D6 proposes none | Confirmed |
| V21 | Every VM body-execution entry point is enumerated (no missed path) | Read `internal/vm/vm.go:101` (`Run`), `:353` (`OpCall` acquireFrame), `:364+` (`OpTailCall` frame reuse), `:431` (`OpReturn`), `internal/vm/closure_call.go:50` (`CallClosure`, used by HOF builtins and the `withTerminal` callback at `effects.go:55–67`) | Confirmed |
| V22 | Loop-lab impact numbers (~9–13 s VM vs ~55 s shell, 302,808 stars) | Reporter's measurement (sf-1); not re-run here (the catalogue and shell are consumer-side). The deterministic proxy is the vmt2 fixture (Success Metric 1) | Reporter (unre-run) |

## Future Work

- **Eval→VM callback bridge** (lane (a)): let an evaluator-executed body call pure VM-compiled callees back through the bridge, so *any* EvalOnly cause stops amplifying. Revisit after (b) and (c) land, with a measured surviving cascade in hand (M-BYTECODE-2E territory).
- **M-VM-COVERAGE Phase 2c priority raise**: this doc's V1–V3 convert the user-ADT bridge from a correctness item to a measured perf item; a one-line priority edit on that planned doc (human) would sequence it right after this one.
- **Quadratic VM list cons**: the field report's second repro (tail-recursive cons build+map at 100k/200k: 11 s/39 s, evaluator 2× faster) — separate engine bug, awaiting the promised repro; likely a `MAKE_LIST`/append cost profile in the VM, not a semantics gap.
- **Phase 4**: nested-lambda frame modes (lift `frameModePanic`), if a real consumer appears.
