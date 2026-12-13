# M-TERMINAL-INTERRUPT-FS-VM-NATIVE — deliver Ctrl-C as an `Interrupted` event, and run `std/fs` natively on the bytecode VM

**Status**: Planned — proposer output of `design-doc-creator`; **nothing here is approved until a human rules on D1** (see High-Impact Decisions). Lane T revisits a documented, PTY-tested v0.54.0 behavior, so it is a semantic change, not a bug patch.
**Target**: v1.0.1
**Priority**: P1 — blocks the first real full-screen TUI consumer (`stapledons-godot` `design/loop-lab`, `sim/tools/loop_play.ail`); no wrong results, no data loss on HEAD, so not P0.
**Estimated**: ~3.5 days total — Lane T ~2.5d (T0 0.5d + T1 1d + T2 1d), Lane F ~1d (F1 0.5d + F2 0.5d). Lanes are separable; either lands independently useful.
**Dependencies**: none blocking. Builds on implemented [M-TERMINAL-UI-NATIVE-INPUT](../../implemented/v0_54_0/m-terminal-ui-native-input.md) (v0.54.0) and the M-BYTECODE-VM line; interacts with the LANDED B4 no-replay policy from [m-bytecode-vm-parity-bugs](../v1_0_0/m-bytecode-vm-parity-bugs.md).
**Source**: field shift report (stapledons-godot, 2026-12-13): two reproducible gaps on AILANG v1.0.0 (binary `32083c851ac1938a6a23f580893b5ad7881d5f8a`, md5 `742ab5a52c43d5d1be4b7d9afbf1f15a`). Both reproduced first-party for this doc with the same binary; see Verification Log.

## Problem Statement

A real consumer is building a full-screen TUI on the shipped native terminal + `[bin]` stack
(`withTerminal` / `readEvent`) and runs it under `ailang run --bytecode`. Two independent gaps
in the native/bytecode path make the app unusable as designed:

### Bug 1 — Ctrl-C in a native terminal session never produces an `Interrupted` event

`withTerminal({alternate_screen: true, hide_cursor: true}, body)` where `body` loops
`readEvent(s, -1)`. Press Ctrl-C: the terminal is restored and the process exits 130, and the
body's `readEvent` never sees `Ok(Interrupted)` — the loop's next iteration (if it gets one
before the process dies) reports `Err(InvalidSession("session is closed"))`.

First-party repro (PTY driver, this session, v1.0.0 binary — full transcript in Verification Log):

```
$ ailang run --relax-modules --caps IO examples/runnable/terminal_keys.ail   # under a PTY, send 0x03
... Arrow keys respond immediately. Press q or Escape to quit.
InvalidSession("session is closed")
[driver] final exit=130
```

The app therefore **cannot save state on interrupt** (loop-lab writes a run file on exit): the
session is force-closed out from under the body and `os.Exit(130)` follows within milliseconds.

The API the app was written against advertises exactly the missing case: `std/terminal`'s
`TerminalEvent = Key(..) | Resize(..) | EndOfInput | Interrupted | Idle`, and the *shipped
example* `examples/runnable/terminal_keys.ail` treats `Interrupted` as a quit event
(`finished`, lines 25–34). But in native mode `Interrupted` is **unreachable**:

- raw activation deliberately keeps `ISIG` on (`terminal_darwin.go:12`,
  `terminal_linux.go:12`: `state.Lflag |= unix.ISIG` after `MakeRaw`), so the kernel converts
  Ctrl-C to SIGINT and the `0x03` byte never reaches the decoder (whose map at
  `terminal_decoder.go:99–102` is the only other `Interrupted` producer);
- the CLI's process-global signal handler (`internal/runner/run.go:679–687` →
  `EffContext.HandleWorkerSignal`, `terminal_lifecycle.go:44–56`) immediately restores all
  active sessions and calls `TerminalSignalExit` = `os.Exit` (`cmd/ailang/main_run_exec.go:102`).

So the implemented CLI semantics ("restore first, then terminate 130/143" —
M-TERMINAL-UI-NATIVE-INPUT, "Native session lifecycle") and the event contract the surface
advertises (`Interrupted`, used by the shipped example) contradict each other. Resolving that
contradiction is a **semantic decision** (D1), not a mechanical fix: the current behavior is
as-designed per v0.54.0, PTY-tested, and documented.

### Bug 2 — `std/fs` `readFile`/`writeFile` are not wired into the bytecode VM

Every `_fs_*` builtin is an effectful builtin absent from `bytecode.EffectBuiltinNames`
(`internal/bytecode/effect_names.go`), so any stdlib `std/fs` wrapper that calls one is tagged
`EvalOnly` at compile time (`internal/bytecode/compiler/builtins.go:135–141`:
`compiler: effectful builtin "__fs_readFile" not yet wired (Phase 2E)`). On `--bytecode`, every
run of a program that touches the file system prints a warning and executes the whole stdlib
wrapper function through the evaluator bridge, per call:

```
$ ailang run --bytecode --caps FS,IO fsfull.ail
⚠ bytecode: 4 evaluator-only function(s) reachable from main run on the evaluator via the bridge (--strict-bytecode rejects them as BC001):
    std/fs.readFile at std/fs.ail:20: compiler: effectful builtin "__fs_readFile" not yet wired (Phase 2E)
    std/fs.writeFile at std/fs.ail:36: compiler: effectful builtin "__fs_writeFile" not yet wired (Phase 2E)
    std/fs.readFileResult at std/fs.ail:127: ... __fs_readFileResult ...
    std/fs.readFileRaw at std/fs.ail:170: ... __fs_readFileRaw ...
written
ok:written
raw-done
```

Consequences, all verified: (a) the warning fires on **every** run (field complaint); (b)
`--strict-bytecode` rejects the program outright with `BC001`, so packages held to the
zero-fallback gate cannot use `std/fs` at all; (c) fs calls pay a full evaluator-bridge
round-trip per call. Correctness is NOT wrong — bridged results are right — which is why this
is P1, not P0. The fix is mechanical because the native dispatch mechanism
(`OpEffectCall` → `callEffectBuiltin` → registered spec → `effects.Call`) already exists and
already serves io/terminal/env/process/stream/ai_embed.

**Impact**: the loop-lab TUI needs both: Ctrl-C → save run file → clean exit, executed under
`--bytecode` without per-run warnings and without `BC001` blocking strict builds.

## Goals

1. **Lane T**: a SIGINT that arrives while a native session's `readEvent` is in flight is
   delivered as `Ok(Interrupted)` within ≤20 ms, so the app can save state and exit on its own
   terms; termination guarantees (restore-before-exit, no swallowed signals, no waiting on a
   blocked evaluator) are preserved for every case that cannot consume the event.
2. **Lane F**: the complete `_fs_*` builtin family dispatches natively via `OpEffectCall`
   through the existing FS capability/budget/trace path; the per-run bridge warning and the
   `BC001` refusal disappear for fs-using programs; evaluator/VM behavior stays identical.
3. Both engines agree byte-for-byte on every affected program (parity corpus re-run,
   reconciled by name).

**Success Metrics** (each an AC below, each fails on HEAD):
- PTY regression: Ctrl-C during `readEvent(s, -1)` yields `Interrupted` in the event stream,
  clean app-controlled exit, restored terminal; double-Ctrl-C still force-terminates at 130.
- `--bytecode` fs repro: zero `Phase 2E` / `evaluator-only` output; `--strict-bytecode` exits 0.
- Parity corpus: no currently-matching file regresses; reclassifications named in the report.

## High-Impact Decisions

| Decision | Why High Impact | Chosen By | Deadline | Change Cost |
|---|---|---|---|---|
| **D1 — default Ctrl-C semantics during an active native session**: (recommended) deliver `Ok(Interrupted)` to an in-flight `readEvent` by default, escalate to force-termination on the next signal; vs (alternative b) opt-in via a new `TerminalOptions` field, default unchanged; vs (alternative c) keep 130-exit and document that `Interrupted` is replay-only | Revises the documented, PTY-tested v0.54.0 contract "restore then terminate 130/143"; changes what every existing native-mode app does on Ctrl-C (a shipped example and the `terminal-ui` package's PTY tests are affected) | **human** | design | high |
| **D2 — escalation rule**: a SIGINT with no in-flight `readEvent` consumer, or any second SIGINT, takes the current path (restore all sessions → exit 130) unchanged | This is what preserves "no swallowed signal" and "restoration never waits for a blocked evaluator" | agent | design | med |
| **D3 — SIGTERM never becomes an event**: SIGTERM keeps restore → 143 exactly as today | SIGTERM must remain non-ignorable by an app that mishandles events | agent | design | low |
| **D4 — wire the whole 24-builtin `_fs_*` family**, not just the two named in the report | One mechanism, one conversion audit; a readFile-only fix leaves `writeFile`'s run-file write bridged and warning (the field app writes a file on exit) | agent | design | med |
| **D5 — the other unwired effectful families (dom 5, msg 5, env 3, secret 1, trace 1, cog 1) are explicitly deferred** with the census recorded here | Systemic audit says the pattern is wider than fs; each family still needs its own value-conversion audit before wiring | agent | design | low |

### Design Freeze

Before implementation begins, these must be resolved:

- [ ] **D1 ruled by a human** (attended decision; recommendation on record below). Lane T may
  not start without it. Lane F (D4/D5) may proceed independently — none of its changes are
  semantic.
- [ ] D2/D3 confirmed (agent-decidable, recorded here; a reviewer may push back).

## Solution Design

### Lane T — SIGINT as an `Interrupted` event (terminal)

**Recommended semantics for D1** (the design this doc proposes):

1. `terminalSession` gains two fields: `interrupted` (set by the signal path, read/cleared by
   the event path) and `readEventInFlight` (set by `TerminalReadEvent` for the duration of its
   poll loop). Both are plain atomics or guarded by the existing `session.mu`; the signal
   goroutine must never block on a session mutex held across a poll slice.
2. **Offer step.** `HandleWorkerSignal` (and the session-owned `watchSignals` path used when
   `TerminalSignalManaged` is false — embedders) first calls a new
   `offerInterruptToActiveSessions()`: for every registered active native session, if
   `readEventInFlight`, set `interrupted` and mark the signal *consumed*. The offer is
   non-blocking and never invokes AILANG code from the signal goroutine — it only sets data
   the evaluator observes.
3. **Delivery.** `TerminalReadEvent`'s poll loop (which already re-checks session state every
   ≤20 ms slice, `terminal.go` `nextEvent`/`TerminalReadEvent`) checks `interrupted` at the top
   of each slice: if set, clear it and return `Ok(Interrupted)`. Delivery preempts any queued
   key/resize events (an interrupt is urgent); the queue is preserved, not dropped, and
   `readEvent(s, 0)` polls return it too. Exactly one `Interrupted` per consumed signal.
4. **Escalation (D2).** If the offer found no in-flight consumer, the signal path proceeds
   exactly as today: `restoreActiveTerminals()` → `CloseWorkers()` → exit hook 130. If the
   offer succeeded, the signal goroutine does **not** exit; it re-arms in a force state, and a
   subsequent SIGINT (user pressed Ctrl-C twice because the app ignored the event) skips the
   offer and terminates at 130. The current one-shot goroutine
   (`terminal_lifecycle.go:74–88`) becomes a small two-state loop; the `signal.Notify` channel
   (capacity 2) and the existing stop/drain discipline carry over.
5. **SIGTERM (D3).** Terminate-only, both states, exactly as today.
6. **No other behavior changes.** No-session runs (plain CLI, non-TTY, blocked `readLine`/
   AI-call cases) never see the offer step succeed (no active native session), so their SIGINT
   behavior is byte-identical to HEAD. `TerminalInfo`, `TerminalOptions`,
   `withTerminal`/`readEvent` signatures, cleanup ordering, `ShutdownWorkersContext`, and the
   `InvalidSession`/`Busy` contracts are untouched.

**Why this shape.** The in-flight rule is self-selecting: a responsive event-loop TUI (which
spends its life in `readEvent`, like `loop_play.ail`) gets the event; a body blocked inside
another effect (the exact case the v0.54.0 design bought with ISIG-on) still terminates
immediately with restoration. Every documented guarantee survives: restoration happens before
any exit; the signal path never waits for the evaluator; no AILANG callback runs on the signal
goroutine; SIGKILL/power loss remain outside any in-process guarantee.

**Rejected alternative (recorded so the sprint doesn't rediscover it).** Turn `ISIG` off
(full `MakeRaw`) and let `0x03` arrive as a byte — the decoder already maps it to
`Interrupted` (`terminal_decoder.go:99`). Rejected: with ISIG off, a Ctrl-C that arrives while
the body is blocked inside another effect is never seen by anyone (no signal, no byte), which
silently destroys the v0.54.0 guarantee the ISIG choice was made for. ISIG stays on; the
decoder's `0x03` mapping remains live only for non-ISIG hosts (recorded/replay adapters).

**Known window (accepted, documented).** A SIGINT that arrives while the body is *between*
two `readEvent` calls (processing an event, saving state) has no in-flight consumer and
terminates at 130 as today. TUI event loops spend ~all blocked time inside `readEvent`, and
double-Ctrl-C remains the universal escape. If the field disagrees after dogfooding, the
escalation state can be extended with a bounded grace window (offer + N ms) — deliberately not
in v1 scope.

**Alternative (b) for D1, for the record.** Add `on_interrupt: "deliver" | "terminate"` to
`TerminalOptions`, default `"terminate"` (today's behavior), loop-lab opts in. Zero behavior
change for existing apps; costs a std surface change (`std/terminal.ail`
`TerminalOptions` + `TerminalWith` parsing), leaves the shipped `terminal_keys.ail` example
semantically wrong (its `Interrupted` arm stays dead by default), and every new TUI author must
discover the flag. This doc recommends the default change precisely because the shipped
example already encodes the event contract — but the ruling is D1, and the human may
reasonably prefer v1.0.x stability.

### Lane F — native VM dispatch for the `_fs_*` family (bytecode)

The mechanism already exists; this lane only admits the fs family to it:

1. **Append** the 24 `__fs_*` IR names to `EffectBuiltinNames`
   (`internal/bytecode/effect_names.go`) — `__fs_readFile`, `__fs_writeFile`,
   `__fs_readFileBytes`, `__fs_readFileRaw`, `__fs_writeFileBytes`, `__fs_writeFileBytesResult`,
   `__fs_appendFile`, `__fs_appendFileBytes`, `__fs_appendFileResult`, `__fs_exists`,
   `__fs_listDir`, `__fs_mkdir`, `__fs_mkdirAll`, `__fs_mkdirAllResult`, `__fs_mkdirResult`,
   `__fs_isDir`, `__fs_isFile`, `__fs_removeFile`, `__fs_removeFileResult`,
   `__fs_removeDirResult`, `__fs_rename`, `__fs_renameResult`, `__fs_readFileResult`,
   `__fs_writeFileResult`. (IR names carry the lower pass's `_` prefix — `std/fs.ail` calls
   `_fs_readFile(path)`; `internal/gen/lower/expr.go:262` emits `BuiltinCall{Name: "_" + ref}`,
   which is why the live warning says `__fs_readFile`.) **Append-only, in the listed order**:
   persisted bytecode images encode numeric indices; the existing pin
   `internal/bytecode/process_spawn_result_test.go:8–20` asserts indices 0–19 unchanged and
   must stay green untouched.
2. **No compiler or VM code change is expected.** `effectBuiltinIndex`
   (`compiler/builtins.go:48`) builds from the name list, `compileBuiltinCall` emits
   `OpEffectCall` for members, and `callEffectBuiltin` (`internal/vm/effects.go:25`) already
   dispatches any registered spec through `spec.Impl` → `effects.Call(ctx, "FS", …)` — the same
   capability (`--caps FS`), budget, trace, and `AILANG_FS_SANDBOX` enforcement the evaluator
   uses. M0/F1 re-verifies this with a probe before trusting it (claim, not yet a measurement:
   the generic path is why io/terminal/process needed no per-builtin VM code).
3. **Value conversion is already proven for every fs shape.** `EvalToBytecode`
   (`internal/vm/convert.go`) handles string, unit, bool, list, bytes, and std-ADT
   `Result[...]`/`Option[...]` via the general declaration-order table
   (`internal/vm/std_adt.go`); `BytecodeToEval` handles the string/bytes arguments. Live proof:
   the repro above ran `readFileResult` and `readFileRaw` (Result values) through the bridge
   successfully, and `cmd/ailang/fs_bytes_result_test.go` already runs
   `readFileRaw`/`writeFileBytesResult` on **both engines** end-to-end.
4. **No-silent-fallback interplay (B4).** `callEffectBuiltin` increments `vm.EffectCalls`
   (`internal/vm/effects.go:86`), so a VM run that already attempted an fs write can no longer
   silently restart on the evaluator — the landed B4 policy extends to fs for free. F1 adds
   the regression test proving it (fs write → induced VM failure → loud error, no re-run).
5. **After the fix**, stdlib fs wrappers (`readFile`, `writeFile`, `readLines`, `walk`, …)
   stop being `EvalOnly` because the builtins they call compile natively; functions that call
   fs *and* remain `EvalOnly` for other reasons (user-ADT bridge gaps etc.) keep bridging —
   this lane changes exactly the fs-attributed residue.

**Census (D5, deferred backlog, same mechanism, per-family conversion audit needed first):**
`_dom_*` (5), `_msg_*` (5 incl. `_msg_subscribe`), `_env_getEnv`/`_env_hasEnv`/`_env_getPid`
(3; `_env_getArgs` is already wired), `_secret_read` (1), `_trace_emit` (1), `_cog_drain` (1).
Not wired in this doc: each needs the same result-shape audit fs got here (msg/dom values are
more complex), and none is field-blocked.

### Implementation Plan

**Milestone T0 — freeze the delivery mechanics** (~0.5d)
- [ ] Probe: in-flight flag vs `session.mu` held across poll slices; confirm the signal
      goroutine's offer path is lock-free against a session mid-poll.
- [ ] Probe: re-arm loop for the managed handler; confirm stop/drain (`close`/`signal.Stop`
      ordering, `terminatePendingSignal`) still terminates the goroutine deterministically.
- [ ] Write the wire contract down (flag set/clear, exactly-once delivery, queue preemption
      order) before any code lands.

**Milestone T1 — implement Lane T** (~1d)
- [ ] `internal/effects/terminal.go`: session fields + `TerminalReadEvent` slice check + clear.
- [ ] `internal/effects/terminal_lifecycle.go`: offer step + two-state signal loop; embedder
      path (`watchSignals`) routes through the same offer.
- [ ] No changes to `internal/runner` or `cmd/ailang` (policy stays in `internal/effects`).

**Milestone T2 — Lane T tests, docs, coordination** (~1d)
- [ ] PTY regressions (AC1–AC5 below); update `terminal_worker_signal_test.go` (AC6).
- [ ] Docs: limitations.md interactive-stdin row; terminal reference note on interrupt
      semantics + escalation; CHANGELOG at release.
- [ ] **Coordination note**: the v0.54.0 terminal delivery pinned SIGINT → 130 as tested
      behavior (core: `terminal_worker_signal_test.go:39`; M-TERMINAL-UI-NATIVE-INPUT's PTY
      success criteria require "signal exit behavior" assertions, and the `terminal-ui`
      package was validated against that release). Under the recommended D1, any package-side
      demo or test that relies on Ctrl-C → 130 instead receives `Interrupted`. File a
      follow-up with the package repo to dogfood the new default (its `finished`-style
      handler decides) and record it in the implementation report — this repo's sprint does
      not edit the package repo. **Unverified premise, flagged as such:** whether the package
      repo's own test suite asserts exit 130 was not checked here (the repo is not in this
      worktree); the sprint verifies before relying on it.

**Milestone F1 — wire fs + VM tests** (~0.5d)
- [ ] Append the 24 names (ordered list above); new index pin test for the appended block.
- [ ] Table-driven VM test over all 24 builtins: arg shapes (string, bytes, string×2) and
      result shapes (string, unit, bool, `[string]`, `Result[string,string]`,
      `Result[bytes,string]`, `Result[(),string]`) round-trip exactly (AC9).
- [ ] Capability-denial parity (AC10); budget/trace charge + `EffectCalls` no-replay
      regression (AC12).

**Milestone F2 — strict gate, corpus, docs** (~0.5d)
- [ ] AC7/AC8 repro tests (warning gone; `--strict-bytecode` accepts).
- [ ] Full parity harness re-run; by-name reconciliation (AC12).
- [ ] Docs: `docs/docs/reference/limitations.md` VM-coverage row and implementation-status;
      CHANGELOG at release.

### Files to Modify/Create

**Modified (Lane T):**
- `internal/effects/terminal.go` — session fields, `TerminalReadEvent` delivery (~40 LOC)
- `internal/effects/terminal_lifecycle.go` — offer step + signal loop states (~60 LOC)
- `internal/effects/terminal_worker_signal_test.go`, `internal/effects/terminal_pty_test.go` — updated + new cases (~200 LOC tests)

**Modified (Lane F):**
- `internal/bytecode/effect_names.go` — 24 appended names (~26 LOC)
- `docs/docs/reference/limitations.md`, `docs/docs/reference/implementation-status.md` — rows

**New:**
- `internal/vm/fs_effect_test.go` — table-driven dispatch/shape/denial/no-replay tests (~200 LOC)
- `internal/bytecode/fs_effect_index_test.go` — appended-index pin (~40 LOC)
- PTY driver test case(s) live in `terminal_pty_test.go` (no new harness)

## Conflict Surface

Lane T touches `internal/effects/`; Lane F touches `internal/bytecode/` + `internal/vm/` —
the mandatory section applies to both.

**Lane T — shared positions and what else lives there:**

1. **`HandleWorkerSignal` / `InstallWorkerSignalHandler`** (`terminal_lifecycle.go`) — this is
   the process-global termination path for *every* run, not just terminal: non-TTY blocked
   reads and hung AI calls rely on it (M-TERMINAL-UI-NATIVE-INPUT: "a blocked input/AI call
   cannot bypass shutdown"). Constraint: with **no active native session**, behavior must be
   byte-identical (AC5). `TestTerminalWorkerSignal_CleanupBeforeExitHook` pins exit 130 and
   worker-cleanup-before-exit-hook ordering; the offer step must preserve both for the
   no-consumer case.
2. **`TerminalReadEvent` poll loop** — shared by every event consumer; adding an
   `interrupted` check at the slice head changes no timeout semantics (`0`/`1..60000`/`-1`
   contracts unchanged), must not starve queued events (preempt, never drop; queue-overflow →
   `InputFailure` rule unchanged), and must not extend worst-case poll latency beyond its
   current ≤20 ms slice.
3. **`terminalSession.close()`** — shared by normal completion, error unwind, exit sentinel,
   panic, and `restoreActiveTerminals`. The `interrupted` flag must not change any cleanup
   ordering; after force-termination the session is closed exactly as today, so a body that
   continues briefly still gets `InvalidSession("session is closed")` (observed on HEAD, kept).
4. **Embedder path** (`TerminalSignalManaged=false`, session-owned `signals` +
   `watchSignals`) — used by non-CLI hosts; the offer must route through the same code so the
   two paths cannot diverge.
5. **Programs that MUST still work:** `examples/runnable/terminal_keys.ail` (changes outcome
   *intentionally* under recommended D1: Ctrl-C now exits it cleanly via its `Interrupted`
   arm — that is the point of AC1), `examples/runnable/micro_io_echo.ail`,
   `examples/progress_bar.ail`, the plain/line adapters, and every non-TTY run.
6. **Intentional incompatibilities (D1 = default change only):** Ctrl-C during an in-flight
   `readEvent` yields an event instead of process death; exit code for an app that handles
   `Interrupted` and returns cleanly becomes 0 instead of 130. Everything else, including
   double-Ctrl-C (130) and SIGTERM (143), is unchanged.

**Lane F — shared positions and what else lives there:**

1. **`EffectBuiltinNames` index space** — shared with all persisted bytecode images and the
   existing entries (io×9, terminal×3, env, process×6, stream×2, `__ai_embed`).
   Append-only, order-pinned by `process_spawn_result_test.go:8–20`; a new pin covers the fs
   block. No existing index may shift (AC11).
2. **`OpEffectCall` dispatch** (`vm/effects.go`) — generic over registered specs; fs joins the
   existing members. The `_terminal_withTerminal` callback special-case is untouched.
3. **EvalOnly/bridge positions** — the set of functions tagged `EvalOnly` shrinks by exactly
   the fs-attributed ones; `WarnEvalOnly` and `BC001` machinery unchanged (`strict_report.go`);
   synthetic-count tests (`strict_report_test.go`, `check_strict_bytecode_test.go` fixtures)
   verified unaffected (fixtures use wide records / std-list helpers, not fs).
4. **Parity harness classifications** (`scripts/verify_bytecode_parity.go`) — fs-driven
   bridge/warning rows may reclassify (e.g. `tar_gzip_reader.ail`-class files whose remaining
   blocker was fs). Reconciliation must be by name; no currently-MATCH file may regress (AC12).
5. **Programs that MUST still work:** `cmd/ailang/fs_bytes_result_test.go` (both engines),
   every currently-wired effect builtin, `--strict-bytecode` behavior for non-fs EvalOnly
   functions, `TestPreludeSurfaceHasVMImplementation`, and
   `TestCompile_EffectfulBuiltinStillPhase2E` (pins `__net_httpRequest` — NOT wired here).
6. **Intentional changes:** fs-using `--bytecode` runs lose the per-run warning; fs-using
   programs pass `--strict-bytecode`; `--bytecode` fs calls no longer cross the evaluator
   bridge (identical observable results, one fewer hop).

## Examples

### Lane T — the field case, before/after (captured on HEAD; "after" is the AC1 target)

**Before (v1.0.0, reproduced this session):**
```
$ ailang run --caps IO loop_play.ail        # body: withTerminal({...}, loop readEvent(s, -1))
<Ctrl-C>  →  terminal restored, process exits 130,
            body never observes an event; a racing next readEvent reports
            Err(InvalidSession("session is closed")) — no state saved
```

**After (recommended D1):**
```
<Ctrl-C>  →  readEvent returns Ok(Interrupted) within ≤20 ms
            app: match event { Interrupted => (writeFile "run.json" state; exit 0), ... }
            terminal restored by the normal withTerminal scope, exit 0
<Ctrl-C><Ctrl-C> (app ignores the event) → restore + exit 130, as today
```

### Lane F — before/after (captured on HEAD)

**Before:**
```
$ ailang run --bytecode --caps FS,IO fsfull.ail
⚠ bytecode: 4 evaluator-only function(s) reachable from main run on the evaluator via the bridge (...)
    std/fs.readFile at std/fs.ail:20: compiler: effectful builtin "__fs_readFile" not yet wired (Phase 2E)
    ...
$ ailang check --strict-bytecode fsfull.ail   →  BC001 refusal
```

**After:**
```
$ ailang run --bytecode --caps FS,IO fsfull.ail
written
ok:written
raw-done
$ ailang check --strict-bytecode fsfull.ail   →  ✓ (exit 0)
```

## Success Criteria

Each AC belongs to exactly one milestone and names the artifact that can fail it. AC1–AC6
fail on HEAD by construction (behavior reproduced this session); AC7–AC8 fail on HEAD
(reproduced); AC9–AC12 are new tests that cannot pass on HEAD.

**Lane T:**
- [ ] **AC1** (T2, PTY): `examples/runnable/terminal_keys.ail` under a PTY — send `0x03` while
  the body is blocked in `readEvent(session, -1)`: stdout contains `Interrupted`, the process
  exits **0** (the app's own loop terminated on the event), and termios/alternate-screen state
  is restored (assert via the existing PTY attribute checks, not just exit status). HEAD:
  exit 130, no `Interrupted`.
- [ ] **AC2** (T2, PTY): an app whose handler receives `Interrupted` and deliberately keeps
  looping — a **second** `0x03` restores and exits 130.
- [ ] **AC3** (T2, PTY): a body blocked *outside* `readEvent` (e.g. a nested blocking
  `readLine`) — `0x03` restores and exits 130 with no event delivered; identical to HEAD.
- [ ] **AC4** (T2, PTY): SIGTERM → restore + exit 143, never `Interrupted`.
- [ ] **AC5** (T2, PTY): runs with **no** active native session (plain and non-TTY) — SIGINT
  behavior byte-identical to HEAD.
- [ ] **AC6** (T2, unit): `TestTerminalWorkerSignal_CleanupBeforeExitHook` updated to the new
  contract, still asserting worker-cleanup-before-exit ordering and that an unconsumed signal
  terminates at 130; new unit test: the offer returns "consumed" only when a readEvent is
  in flight, and never invokes evaluator code.

**Lane F:**
- [ ] **AC7** (F2): the `fsfull.ail` repro (writeFile + readFile + readFileResult +
  readFileRaw) under `--bytecode --caps FS,IO`: stderr contains neither `evaluator-only` nor
  `Phase 2E`, exit 0, stdout identical to the evaluator run. HEAD: warning + 4 entries.
- [ ] **AC8** (F2): the same program under `--strict-bytecode` exits 0 (HEAD: BC001 refusal).
- [ ] **AC9** (F1): table-driven VM test — all 24 `_fs_*` builtins dispatch via `OpEffectCall`
  with exact result shapes (string / unit / bool / `[string]` / `Result[string,string]` /
  `Result[bytes,string]` / `Result[(),string]`), including bytes arguments
  (`writeFileBytes`, `writeFileBytesResult`).
- [ ] **AC10** (F1): capability-denial parity — the same fs program run **without** `--caps FS`
  fails on the VM with the same typed error as the evaluator (no silent divergence, no
  fallback to a successful evaluator re-run).
- [ ] **AC11** (F1): `TestProcessSpawnResultAppendAndErrorOrdinals` passes unchanged, and the
  new fs-block index pin passes (append-only preserved).
- [ ] **AC12** (F2): full parity harness re-run — no currently-MATCH file regresses; every
  reclassification reconciled **by name** in the sprint report; regression test proving an
  attempted fs write blocks any VM→evaluator fallback re-run (B4 counter covers `OpEffectCall`
  fs dispatch).

**Both:** `make test`, `make check-boundaries`, `make fmt`/`make lint` green; documentation
rows updated; CHANGELOG entries at release.

## Testing Strategy

**Unit:** the AC6 signal-contract tests; the AC9/AC10/AC11 VM + index tests; conversion-shape
assertions reuse `internal/vm/convert_test.go` patterns.

**Integration/PTY:** AC1–AC5 extend `internal/effects/terminal_pty_test.go` (real
pseudo-terminal, asserting terminal attributes and restoration bytes, per the v0.54.0
discipline: "verify restoration bytes and signal exit behavior, not just process
completion").

**Whole-corpus:** AC12 parity harness before/after every Lane F change.

**Manual:** dogfood `loop_play.ail` on the stapledons-godot branch once both lanes land: Ctrl-C
saves the run file, clean exit, no warnings under `--bytecode`.

## Verification Log (first-party, this session — v1.0.0 binary `32083c85`, worktree `2e5494ef`)

| # | Claim | How verified | Outcome |
|---|-------|---------------|---------|
| V1 | Bug 1 behavior: Ctrl-C during native session → exit 130, `InvalidSession("session is closed")`, never `Ok(Interrupted)` | PTY driver (`pty.fork`, real winsize 80×24), `ailang run --relax-modules --caps IO examples/runnable/terminal_keys.ail`, sent `0x03` after 2 s; captured raw bytes | **Reproduced exactly**; captured bytes include `InvalidSession("session is closed")` and final exit 130; no `Interrupted` event |
| V2 | Bug 2 behavior: fs wrappers are `EvalOnly`, warning every `--bytecode` run, results still correct | `ailang run --bytecode --caps FS,IO` on a 4-call fs program; stderr captured | **Reproduced**; warning lists `std/fs.readFile:20`, `writeFile:36`, `readFileResult:127`, `readFileRaw:170`, each with `not yet wired (Phase 2E)`; output correct; exit 0 |
| V3 | `Interrupted` unreachable in native mode: ISIG retained, so `0x03` never reaches the decoder | Read `internal/effects/terminal_darwin.go:12`, `terminal_linux.go:12` (`Lflag |= unix.ISIG` after `MakeRaw`); decoder map `terminal_decoder.go:99–102`; plus V1's capture (no event) | Confirmed: the only in-process `Interrupted` producer is dead under ISIG; the signal path (V4) never emits events |
| V4 | CLI termination mechanism: managed handler restores all sessions then `os.Exit(130)`; session-local signal channel is nil in the CLI | Read `cmd/ailang/main_run_exec.go:102` (`TerminalSignalExit: os.Exit`), `internal/runner/run.go:679–687`, `internal/effects/terminal_lifecycle.go:44–56,74–88` (one-shot goroutine), `terminal.go:148–151` (`if !ctx.TerminalSignalManaged` → nil signals), `terminal.go:207–209` (`watchSignals` only when non-nil) | Confirmed mechanism, matches V1's observation |
| V5 | `readEvent` re-checks session state every ≤20 ms poll slice (delivery latency bound for the new flag) | Read `TerminalReadEvent` loop + `nextEvent` (`internal/effects/terminal.go:289–397`: slice head checks `closed`, `wait=20` default) | Confirmed; the interrupted check slots into an existing slice-head position |
| V6 | The shipped example already encodes the `Interrupted` contract | Read `examples/runnable/terminal_keys.ail:25–53` (`finished` treats `Interrupted` as quit; live loop + main) | Confirmed; today the arm is unreachable in native mode |
| V7 | Current signal behavior is as-designed (v0.54.0), PTY-tested — this is a semantic revision, hence D1 is human | Read M-TERMINAL-UI-NATIVE-INPUT "Native session lifecycle" (signal ownership, 130/143, "must not swallow", "restoration must not wait") and its Success Criteria (PTY SIGINT/SIGTERM assertions) | Confirmed; recommendation recorded, ruling reserved |
| V8 | fs absence from `EffectBuiltinNames` is the sole compile-side cause; mechanism is generic | Read `internal/bytecode/effect_names.go` (no `__fs_*`), `internal/bytecode/compiler/builtins.go:48,120–141` (index map; EvalOnly tagging on compile error), `internal/vm/effects.go:25–95` (`GetSpec` + `spec.Impl` → `effects.Call`; `EffectCalls++` at :86) | Confirmed; no per-builtin VM code needed (probe re-check scheduled in F1 — this is a code-read, not yet a live fs dispatch) |
| V9 | All fs result/arg shapes already cross the VM↔eval boundary | Read `internal/vm/convert.go` (`EvalToBytecode`/`BytecodeToEval`: string, unit, bool, list, bytes, record, std-ADT `TaggedValue` via `stdADTTag`), `internal/vm/std_adt.go` (general declaration-order table); live: V2's `readFileResult`/`readFileRaw` returned `Result` values correctly through the bridge; `cmd/ailang/fs_bytes_result_test.go:12–24` already runs both engines | Confirmed for all 24 (return types enumerated from `std/fs.ail:20–186`) |
| V10 | `_fs_*` family census: 24 registered builtins, all wrapped by `std/fs.ail` | `grep Name: "_fs_` over `internal/builtins/fs.go` (22) + `internal/builtins/fs_bytes_result.go` (2); wrapper list from `std/fs.ail` | Confirmed: 24; remaining unwired effectful families (D5 census): dom 5, msg 5, env 3, secret 1, trace 1, cog 1 |
| V11 | No test pins `_fs_*` as Phase 2E; strict/warn tests unaffected by wiring fs | Grep `_fs_` over `internal/bytecode/*_test.go`, `internal/vm/*_test.go` → empty; read `pure_unported_test.go` (pins only `__net_httpRequest`), `strict_report_test.go` (synthetic entries), `check_strict_bytecode_test.go` (fixtures: wide records + std-list helpers, no fs) | Confirmed; no fictional test edits required |
| V12 | Append-only constraint is real and test-enforced | Read `effect_names.go` comment + `internal/bytecode/process_spawn_result_test.go:8–20` (pins indices 0–19 and `__process_spawn_result` at 19) | Confirmed: appending at 20+ is safe; existing pin must stay green unmodified |
| V13 | `__fs_*` (double underscore) is the correct IR name form | Live warning text in V2 says `effectful builtin "__fs_readFile"`; read `internal/gen/lower/expr.go:262` (`BuiltinCall{Name: "_" + vg.Ref.Name}`) | Confirmed |
| V14 | B4 no-replay policy counts native dispatches (`vm.EffectCalls`) | Read `internal/vm/effects.go:62–86` + m-bytecode-vm-parity-bugs "B4 DECIDED and LANDED" section | Confirmed: fs dispatch joins the counter; AC12's no-replay regression is enforceable |
| V15 | `--quiet`/warning emission sites for AC7's assertions | Read `internal/runner/strict_report.go:106–120` (`WarnEvalOnly`) — the `⚠ bytecode: N evaluator-only…` line; reproduced in V2 | Confirmed text markers for the test: `evaluator-only` and `Phase 2E` |

**Known limit of this log:** behavior was measured with the installed v1.0.0 binary
(commit `32083c85`, per the field report); the source sites cited are from this worktree at
`2e5494ef` (same v1.0.0 line; the binary's exact commit is not in this worktree's history, so
line numbers may drift by a few lines). Every code claim was read in this worktree; every
behavior claim was measured on the binary. F1's first task re-verifies V8's "no VM code change"
with a live probe.

## Axiom Compliance

| Axiom | Score | Justification |
|-------|-------|---------------|
| A1: Determinism | +1 | Lane T replaces a racy force-close+exit (the body's observation of `session is closed` vs the exit is a race window) with a typed event the program decides on; Lane F removes a per-run bridge hop while keeping identical results (AC7 byte-identical output) |
| A2: Replayability | +1 | `Interrupted` becomes a real, recordable event (the terminal-ui transcript codec already models it) instead of an unrecordable process death |
| A3: Effect Legibility | +1 | Interrupt delivery happens inside the existing `IO`-charged `readEvent` (no new effect); fs dispatch keeps the explicit `FS` row and capability gate, on both engines |
| A4: Explicit Authority | 0 | No new authority: terminal lease/IO grants unchanged; `--caps FS` still required and enforced at the same dispatch (`effects.Call`) |
| A5: Bounded Verification | +1 | Interrupt semantics are state-machine-bounded (two signal states, ≤20 ms delivery bound, exactly-once per signal); fs shapes enumerated in one table-driven test |
| A6: Safe Concurrency | 0 | The signal goroutine gains a lock-free flag write only; it still never runs AILANG code and never waits on the evaluator |
| A7: Machines First | +1 | A machine agent running a TUI gets a decidable event (`match event { Interrupted => … }`) instead of an out-of-band process kill; `--strict-bytecode` (the machine gate) accepts fs programs |
| A8: Minimal Syntax | +1 | Zero grammar/type-surface change in the recommended D1 (no new fields, no new constructs); alternative (b) would add one record field — one more reason it is not the recommendation |
| A9: Cost Visibility | +1 | fs calls keep budget/trace charging, now visible on the VM path too (`EffectCalls` counted; B4 replay guard applies) |
| A10: Composability | +1 | Both fixes are instances of existing patterns (event ADT; `OpEffectCall` family) — no new mechanism |
| A11: Structured Failure | +1 | `InvalidSession`/typed terminal errors keep their contracts; escalation path preserves the original failure; fs errors surface identically on both engines |
| A12: System Boundary | +1 | Terminal/signal ownership stays in the host (`internal/effects`), policy out of the runner; fs stays behind the host FS capability + sandbox |

**Net: +9.** Hard-violation check: A1/A3/A4/A7 carry no −1. This is author assessment, not
independent review; D1 still requires the human ruling regardless of the score.

## Deferred Decisions

The implementer may choose (within the frozen contracts above):
- Exact synchronization primitive for the session flags (atomics vs `session.mu`) — agent,
  provided the offer path never blocks (T0's probe is the gate).
- Signal-goroutine loop shape (two-state select vs re-notify), provided stop/drain stays
  deterministic — agent.
- Test file organization and the PTY test harness details — agent.
- The ordered name list within the appended fs block is fixed by AC11's pin, but the pin's
  exact form is the implementer's — agent.
- Whether `terminal_keys.ail` gains a comment noting the new Ctrl-C behavior — agent.

## Non-Goals

- **Line/plain-mode Ctrl-C** — outside native sessions, Ctrl-C keeps default process semantics.
- **Windows native input / WASM** — unchanged (typed Unsupported).
- **AI/network-call cancellation** (#231, m-agent-step-cancellation) — the interrupt event does
  not cancel in-flight effects; a body blocked there still terminates via escalation.
- **Wiring the deferred effectful families** (dom/msg/env/secret/trace/cog — D5 census) or
  Net/Clock; each needs its own conversion audit; `__net_httpRequest` stays Phase 2E
  (pinned by `pure_unported_test.go`).
- **Changing SIGTERM semantics**, exit-code conventions (130/143 where they still apply), or
  the `terminal-ui` package repo (follow-up filed from T2, not edited here).
- **A bounded grace window for between-readEvent interrupts** — documented as a known window;
  revisit only if dogfooding demands it.
- **Editing `TerminalOptions`/`std/terminal.ail` surface** under the recommended D1 (no change
  needed); if the human rules alternative (b), that surface change is *the* deliverable of D1.

## Timeline

**Week 1** (~2 days): T0 + T1 (Lane T mechanics), F1 in parallel if D1 is ruled fast —
**Lane F may start immediately** (no decision blocks it).
**Week 2** (~1.5 days): T2 (PTY suite + docs), F2 (strict gate + corpus + docs).
**Total: ~3.5 days across ~2 weeks** (2× the naive estimate, per house convention). Lanes
separable: Lane F alone is a complete, shippable v1.0.1 improvement.

## Risks & Mitigations

| Risk | Impact | Mitigation |
|------|--------|------------|
| D1 default change breaks an existing native-mode consumer that relied on 130-exit | High | Human rules D1 before Lane T starts; double-Ctrl-C escalation preserves a guaranteed kill; terminal-ui package follow-up filed from T2; alternative (b) is a drop-in fallback needing only a `TerminalOptions` field |
| Signal-goroutine redesign introduces a swallowed-signal or missed-restoration regression for non-TTY runs | High | AC5 pins byte-identical no-session behavior; AC6 keeps the cleanup-ordering test; T0's stop/drain probe gates T1 |
| Race between the offer and a `readEvent` exiting makes the flag stick / event lost | Medium | Exactly-once clear-on-delivery contract frozen in T0; the miss degrades to today's terminate path (never a hang); PTY tests cover both interleavings |
| fs wiring shifts parity classifications silently | Medium | AC12: by-name reconciliation, no MATCH regression; zero-buckets enforced by existing harness discipline |
| An unconsidered `_fs_*` result shape fails `EvalToBytecode` at runtime | Medium | V9 enumerated all 24 return types from `std/fs.ail` + live bridge runs; AC9's table test is exhaustive over the family, so a gap fails CI, not a user |
| Appended indices drift in a future sprint | Low | New index pin (AC11) + existing pin; append-only comment strengthened |
| Lane T lands without Lane F (or vice versa) | Low | Lanes separable by design; loop-lab needs both but each is independently correct; sprint report records which landed |

## Related Documents

**Implemented (origin designs and mechanisms this builds on):**
- [m-terminal-ui-native-input](../../implemented/v0_54_0/m-terminal-ui-native-input.md) — the native terminal surface whose signal-ownership paragraph Lane T revises (D1); its PTY test discipline is reused
- [m-bytecode-vm](../../implemented/v0_11_0/m-bytecode-vm.md) and [m-bytecode-phase2e-sprint-plan](../../implemented/v0_11_0/m-bytecode-phase2e-sprint-plan.md) — the Phase 2E bridge whose fs residue Lane F closes
- [m-vm-stack-limit-parity](../../implemented/v1_0_0/m-vm-stack-limit-parity.md) — sibling option-C carve-out; its "print the fallback warning" stopgap context

**Planned (checked for overlap — the duplicate gate found no doc covering either lane):**
- [m-bytecode-vm-parity-bugs](../v1_0_0/m-bytecode-vm-parity-bugs.md) — its B4 (landed) is the no-replay policy Lane F inherits; its Non-Goals explicitly defer "closing the M-BYTECODE-2E bridge gaps themselves" to a future bridge milestone — **Lane F is that milestone's fs slice**, scoped to the field-reported family
- [m-effect-clock-net-fs-modes](../v1_1_0/m-effect-clock-net-fs-modes.md) — type-level effect *modes* for FS, orthogonal to VM dispatch; no overlap
- [m-agent-step-cancellation](../v1_1_0/m-agent-step-cancellation.md) — #231 AI-call cancellation; Lane T explicitly does not cancel in-flight effects

**Reference:**
- [docs/docs/reference/limitations.md](../../../docs/docs/reference/limitations.md) — "Interactive stdin & keyboard input" row (Lane T) and the VM-coverage row (Lane F); both updated by this sprint

## References

- Field shift report 2026-12-13 (stapledons-godot `design/loop-lab`, `sim/tools/loop_play.ail`; binary v1.0.0 `32083c85`, md5 `742ab5a52c43d5d1be4b7d9afbf1f15a`)
- [Design Axioms](/docs/references/axioms) — scoring above
- Repro materials from this session: PTY driver + fs programs preserved in the sprint notes at implementation time

## Future Work

- The deferred effectful-builtin families (D5), each as its own small lane with the Lane F
  conversion-audit pattern.
- A bounded interrupt grace window for between-`readEvent` signals, if dogfooding loop-lab
  shows the window matters.
- `terminal-ui` package interrupt handling + transcript tests for the new default (package
  repo follow-up).

---

**Document created**: 2026-12-13
**Last updated**: 2026-12-13
**Author**: `design-doc-creator` (proposer — awaiting human ruling on D1 and normal sprint routing; not approved for implementation)
**Quorum**: attempted 2026-12-13 (`ailang design-quorum`, 2 seats) — **every external reviewer ABSENT** (unreachable/quota in this sandbox; $0.00, zero verdicts; artifact `.ailang/state/mission-quorum/m-terminal-interrupt-fs-vm-native-2026-12-13T23-26-48Z.json`). No independent signal either way; the doc's own Verification Log (V1–V15) is the only review evidence. Re-run quorum from a connected machine before sprint-planning if wanted.
