# M-TERMINAL-PTY-SIGINT-FLAKE — adjudicate the intermittent double-SIGINT PTY reds and pin the native-interrupt contract with a deterministic regression check

**Status**: Planned — proposer output of `design-doc-creator`; nothing here is approved until sprint routing rules on it.
**Target**: v1.4.0
**Priority**: P1 (High) — an intermittent red on the primary Ubuntu Build/CI legs degrades the merge signal for *every* PR (this doc's PR merges on green checks, as does everyone else's); no user-facing wrongness exists on HEAD, so not P0.
**Estimated**: 0.5–1 day (test-only implementation + CI round-trips; 2× the naive ~3h estimate).
**Dependencies**: None. Preserves, and depends on, the #2734 interrupt contract exactly as landed in `ff093335f` (v1.2.0 Wave 2) and specified by [m-terminal-interrupt-fs-vm-native](../v1_0_1/m-terminal-interrupt-fs-vm-native.md).

## Related Documents

Found by **manual** search; the create-script's auto-search (keyword query "terminal pty sigint
flake") returned irrelevant SimHash/keyword matches (jsonschema, deflate) and missed every doc
below — recorded here so the duplicate gate is judged on the real neighbors, not the noise.

- [m-terminal-interrupt-fs-vm-native](../v1_0_1/m-terminal-interrupt-fs-vm-native.md) — **the
  origin spec of the mechanism under investigation** (#2734, Lane T). Its D2 escalation rule, its
  "Known window (accepted, documented)" paragraph (line 172), and its AC2/AC6 define the contract
  this doc must preserve. **Distinct**: that doc specifies semantics; this doc adjudicates a CI
  flake in the *test harness* that asserts those semantics, and closes the deterministic-coverage
  gap (its AC6 unit test exercises the offer function with hand-set flags, not the real
  signal→handler→offer→`readEvent` path).
- [m-windows-first-chunk-latency-flake](../v1_1_0/m-windows-first-chunk-latency-flake.md) — the
  house precedent for this exact doc class: an intermittent CI red adjudicated (there: an
  uninhabitable timing band; here: an unsynchronized kill) with the same evidence discipline
  (green parent, zero-diff failing commit, sibling-test marginality). Structure reused.
- [m-terminal-ui-native-input](../../implemented/v0_54_0/m-terminal-ui-native-input.md)
  (implemented, v0.54.0) — the native terminal surface and the PTY test discipline
  ("verify restoration bytes and signal exit behavior, not just process completion") that the
  harness changes below must keep satisfying.
- [m-platform-split-m5-nested-module](m-platform-split-m5-nested-module.md) — shares the
  v1_4_0 target folder; unrelated content, no interaction.

**Duplicate/coverage gate**: no planned or implemented doc covers this topic. The closest,
m-terminal-interrupt-fs-vm-native, is the *origin* of the tested behavior and explicitly
documents the window this flake lives in, but contains no adjudication of the PTY harness race
and no deterministic e2e signal-path check. Proceeding per the 0.45–0.65-style "warn and note
the distinction" rule.

## Problem Statement

### Current State

`TestTerminalCLIPTYLifecycle` (`internal/runner/terminal_pty_test.go:21`) and its sibling
`TestWorkerTerminalPTYLifecycle` (`internal/runner/worker_terminal_pty_test.go:14`, same shared
Python harness constant) fail intermittently on the Ubuntu CI legs in the `sigint` and
`sigint_double` scenarios, across the `eval` and `strict` backends. Observed shape (shift
report + CI API, verified below):

- GitHub Actions run `50905214492`, job `157135548794` (CI workflow, "Run tests with timeout
  (M-DX11)" step) on commit `3086e9ccc`: `eval/sigint_double` — the probe child **exited 130
  after READY without ever printing `GOT_INTERRUPTED`**.
- "Build ubuntu-latest" job `157135547049` on `3086e9ccc`: strict-mode failures (reported).
- "Build ubuntu-latest" job `157457581656` on `e5adbb44a`: eval-mode failures (reported).
- Green before and after: `5d2ff4644` (both workflows success) and `63fcf394b` (CI success;
  Ubuntu Build green per shift report).

A `sigint_double` run is *supposed* to print `GOT_INTERRUPTED` (first SIGINT delivered as
`Ok(Interrupted)` to an in-flight `readEvent`) and then exit 130 (second SIGINT escalates). The
failure shows the **first** SIGINT taking the escalation path instead.

### Adjudication: test synchronization, not a runtime regression

Every available fact says the runtime behaved exactly per the #2734 contract and the test
harness killed at a moment the contract does not cover:

1. **The runtime bytes are identical green→red→green.** `git diff 5d2ff4644 63fcf394b --
   internal/effects internal/runner` is **empty** — zero changes across the entire
   green→red→red→green range. The first red `3086e9ccc` is a fleet model-pinning commit whose
   only Go files are model-registry metadata (`internal/modelreg/models.yml`,
   `roles_test.go`) and a flag help string (`cmd/ailang/design_quorum.go`); nothing in any
   terminal, signal, runner, or eval path. A runtime regression cannot exist in a range where
   the runtime did not change.
2. **The failure fingerprint matches the documented pre-reader window exactly.** The #2734
   offer gate (`terminal_lifecycle.go:56`) delivers SIGINT as `Ok(Interrupted)` **only if**
   `readEventInFlight > 0` at signal-arrival time; otherwise the CLI handler escalates:
   restore all sessions → exit 130 (`run.go:684–690` → `HandleWorkerSignal`). The PTY
   harness kills *blindly after observing `READY`* (`terminal_pty_test.go:86,94,96`), but
   `READY` is printed by the probe program *before* it evaluates `readEvent(session, -1)`
   — so `READY` proves the callback is running, **not** that a reader is in flight. A SIGINT
   that lands after the `println("READY")` flush but before
   `session.readEventInFlight.Add(1)` (`terminal.go:324`) is a contract-legal escalation:
   exit 130, terminal restored, no `GOT_INTERRUPTED`. That is precisely what CI saw. The
   origin doc names this the "Known window (accepted, documented)" — a SIGINT while the body
   is *between* `readEvent` calls (here: between `println` and the first `readEvent`)
   terminates at 130.
3. **The alternative mechanisms are excluded.**
   - *Delivered-but-unflushed*: impossible — the CLI's escalation hook calls
     `effCtx.FlushIO()` (`run.go:686`) before `opts.TerminalSignalExit(code)` (`run.go:689`), and in the
     offered path the child stays alive until the harness observes `GOT_INTERRUPTED`.
   - *Offered-but-missed*: impossible — the offer is lock-free on `session.mu`
     (`terminal_lifecycle.go:52–63`, gate at `:56`) and `TerminalReadEvent` re-checks
     `session.interrupted` at the head of every ≤20 ms poll slice (`terminal.go:333`), so a
     flag set while a reader is in flight is always consumed.
   - *Harness read-drain race*: for the first `until(b'GOT_INTERRUPTED')` to fail with the
     delivery path having run, the child would have to exit first — it cannot: after delivery
     the child blocks in the second `readEvent` until the harness's *second* kill.
4. **When the race was born.** `ff093335f` (2026-12-19, #2734) landed the offer gate and, in
   the *same commit*, added the `sigint_double` scenario with the strict
   `until(b'GOT_INTERRUPTED')` assertion that assumes the first kill always lands in flight
   (pre-#2734 the `sigint` scenario killed blindly and expected the then-universal 130, which
   was timing-proof). The green `5d2ff4644` is two days *later* — the "first red after green"
   is the first **observed** loss of a race that has existed since `ff093335f`, not the
   introduction point. The child needs only microseconds to get from the `READY` flush to
   `readEventInFlight.Add(1)`, and the harness's own read+kill latency (up to a 50 ms
   `select` slice) usually gives it that time; the child loses only when the CI runner
   deschedules it across exactly that window. Hence: rare, load-correlated, commit-uncorrelated.
5. **Sibling marginality.** The `sigterm` scenario kills at the same point but is green in the
   failing runs — SIGTERM is *never* offered (origin doc D3), so it is deterministic at the
   same kill point. Same harness, same timing, different outcome class: the signature of a
   synchronization gap, not a behavior change.

**Causal attribution status**: no runtime commit is implicated; the attribution is to the
test-harness synchronization gap introduced with the #2734 scenario assertions in
`ff093335f`. This is as far as the evidence reaches; the design below adds the measurement
(regression check) that would catch a *future* runtime regression in this path.

**Exposure census (the same race, everywhere it lives).** The first-kill race affects six
subtests, all via the one shared `terminalPTYHarness` constant: `TestTerminalCLIPTYLifecycle`
{eval,strict}×{sigint,sigint_double} (4) and `TestWorkerTerminalPTYLifecycle` {eval,strict}×
{sigint} (2 — its scenario list has no `sigint_double`). Any fix must land in the shared
constant, not per-test.

### Impact

- Every PR's merge signal is hostage to a ~load-dependent coin flip on 6 subtests (2 CI legs ×
  observed reds on 3 days of runs).
- Worse than noise: a red whose failure text ("exited 130 … without GOT_INTERRUPTED") reads
  like an interrupt-contract regression, sending triagers (human and agent) hunting for a
  runtime bug that does not exist — this doc is that hunt, written once so it is not repeated.
- Conversely, today nothing deterministically pins the *real* contract at the signal level: the
  only SIGINT-path unit test (`TestTerminalOfferInterruptLifecycle`) hand-sets the atomics and
  calls the offer function directly; no test drives a real SIGINT through
  `InstallWorkerSignalHandler` → offer → `readEvent` delivery → second-SIGINT escalation.

## Goals

**Primary goal:** eliminate the intermittent red by making the PTY harness's kills
synchronized (or safely classified+retried), and add a **deterministic** regression check of
the #2734 interrupt contract, with zero runtime/semantics changes.

**The contract to preserve** (enumerated so the regression check has something to pin; from
#2734 as landed and the origin doc's D2/D3):

- **C1**: SIGINT arriving while a `readEvent` is in flight on an active native session →
  delivered as `Ok(Interrupted)` to that reader, within one ≤20 ms poll slice; exactly once
  per session (`interruptOffered` CAS).
- **C2**: SIGINT with **no** in-flight reader (including before the first `readEvent`, or
  between two `readEvent`s) → escalate: restore every active session, flush, exit 130. Never
  swallowed, never latched for later.
- **C3**: a second SIGINT on a session that already consumed one offer → escalate (C2), even
  if a reader is in flight. Double-Ctrl-C is the universal escape.
- **C4**: SIGTERM → never offered; restore + exit 143 on both signal states.
- **C5**: restoration precedes the exit hook on every escalation path (termios + escape
  sequences observable before death).

**Success metrics:**
1. The six exposed subtests stop failing under adversarial scheduling (CI-red frequency → 0
   across N≥20 subsequent runs; no `t.Skip`ing, no assertion weakening).
2. A new in-package test drives a **real SIGINT** through the managed handler and pins
   C1→C3→(C5) deterministically — no PTY, no timing windows, no flake budget.
3. `make test` / `make check-boundaries` / `make lint` green; harness anchors consumed by
   `worker_terminal_pty_test.go`'s `strings.Replace` edits remain valid.

## High-Impact Decisions

| Decision | Why High Impact | Chosen By | Deadline | Change Cost |
|---|---|---|---|---|
| **D1 — adjudication on record**: the reds are a test-synchronization gap in the harness born with the #2734 assertions (`ff093335f`); no runtime regression exists in the observed range; no runtime change is made | Prevents a future triager (or sprint) from "fixing" the runtime to latch pre-reader SIGINTs, which would silently violate C2 (the no-swallowed-signal guarantee) | agent (recorded here; a reviewer may push back) | design | med |
| **D2 — the deterministic check lives at the Go level** (`internal/effects`, in-package, real SIGINT to the test process via the managed handler), because at the CLI/PTY level no observable barrier can mean "reader in flight" — AILANG cannot print from inside a blocking `readEvent` | This is the load-bearing choice: it accepts that the CLI-level e2e scenario *cannot* be made fully deterministic and assigns the determinism duty to a layer where the in-flight atomic is directly observable | agent | design | low |
| **D3 — e2e scenario strategy: settle delay + contract-legal outcome classification + bounded retry (K=3)**, rather than either (a) tolerating both outcomes silently or (b) asserting strictly as today | (a) would let a genuine offer regression pass e2e; (b) is the status quo flake. Retry is safe *only because* D2's deterministic test carries the semantics — a never-delivering regression fails D2's test regardless of retries | agent | design | med |
| **D4 — retry classification is itself asserted**: an "early escalation" outcome is only retryable if it is *well-formed* (exit exactly 130, restore bytes `\x1b[?1049l` present, `READY` seen, no `GOT_INTERRUPTED`); anything else is a hard failure | Prevents the retry loop from masking malformed escalations (C2/C5 violations) | agent | design | low |

### Design Freeze

- [x] D1–D4 recorded (all agent-decidable at this scope: test-only, no language surface, no
  semantics change — the sprint may push back but no human ruling is required per the work
  routing table; trivial/feature gate satisfied by this doc + normal sprint routing).

## Solution Design

### Overview

Two layers, one contract:

- **Layer 1 (deterministic, `internal/effects`)**: a new in-package test
  (`TestTerminalManagedSignalOfferAndEscalation`) drives a **real SIGINT** through the exact
  CLI path — `InstallWorkerSignalHandler` → `offerInterruptToActiveSessions` →
  `TerminalReadEvent` delivery — plus the second-SIGINT escalation, synchronizing on the
  `readEventInFlight` atomic rather than on output bytes. No timing window can change the
  outcome; every wait is a progress-guaranteed barrier with a deadlock-guard timeout.
- **Layer 2 (e2e, `internal/runner`)**: the shared `terminalPTYHarness` gains (a) a settle
  delay before the first signal-kill, (b) classification of the contract-legal early
  escalation as a distinct, asserted outcome, and (c) a bounded retry (K=3) at the Go level
  for `sigint`/`sigint_double` when the harness reports that classification.

No production file changes. The interrupt contract C1–C5 is untouched.

### Architecture

**Layer 1 — deterministic in-process signal test.** The existing
`TestTerminalOfferInterruptLifecycle` proves the offer *function* (hand-set flags); the new
test proves the *path*: real kernel signal → `signal.Notify` channel → handler goroutine →
offer → in-flight reader consumes it; then the second signal escalates through
`HandleWorkerSignal` with a stubbed exit hook. Sketch (in-package, so unexported identifiers
are legal; reuses the established `fakeTerminalContext` fixture):

```go
func TestTerminalManagedSignalOfferAndEscalation(t *testing.T) {
    ctx, session, device := fakeTerminalContext(nil)   // no queued input
    registerTerminalSession(session)
    defer func() { _ = session.close() }()             // close unregisters; idempotent

    var exitCode atomic.Int32
    stop := ctx.InstallWorkerSignalHandler(func(code int) { exitCode.Store(int32(code)) })
    defer stop()

    handle := terminalTag("TerminalSession", &eval.IntValue{Value: session.id})
    read := func() string {                             // blocking readEvent(-1)
        ev, err := TerminalReadEvent(ctx, []eval.Value{handle, &eval.IntValue{Value: -1}})
        if err != nil { return "err:" + err.Error() }
        return ev.String()
    }

    // C1: in-flight reader turns a real SIGINT into Ok(Interrupted).
    results := make(chan string, 2)
    go func() { results <- read() }()
    waitInFlight(t, session, 1)                         // poll readEventInFlight; barrier, not timing
    syscall.Kill(os.Getpid(), syscall.SIGINT)
    if got := <-results; got != "Ok(Interrupted)" { t.Fatalf("first = %s", got) }
    if code := exitCode.Load(); code != 0 { t.Fatalf("offered signal escalated: %d", code) }

    // C3 (+C2, C5): second SIGINT escalates even with a reader in flight.
    go func() { results <- read() }()
    waitInFlight(t, session, 1)
    syscall.Kill(os.Getpid(), syscall.SIGINT)
    waitCode(t, &exitCode, 130)                         // stubbed hook — no os.Exit
    if got := <-results; !strings.Contains(got, "InvalidSession") { t.Fatalf("second read = %s", got) }
    if device.restores != 1 { t.Fatalf("restores = %d", device.restores) }   // C5 restore-before-exit
    if !strings.Contains(ctx.IOWriter.(*bytes.Buffer).String(), "\x1b[?25h\x1b[?1049l") {
        t.Fatal("no restoration bytes before exit hook")
    }
}
```

Why each step is deterministic:

- `waitInFlight` polls `session.readEventInFlight.Load() == 1` under a generous deadline.
  Progress is guaranteed by the Go memory model (the `Add(1)` at `terminal.go:324`
  happens-before the blocking poll), so the deadline guards deadlock only, never a legal
  interleaving. Once in flight, delivery is assured: the offer is lock-free and the reader
  re-checks `interrupted` every slice head — no interleaving of signal arrival can change the
  outcome.
- The fake device's `poll` returns false with no queued input, so `readEvent(-1)` blocks in
  the loop exactly like a real PTY reader (`terminal_host_test.go:33`).
- The stubbed exit hook makes `HandleWorkerSignal`'s 130 observable without ending the test
  process; `restoreActiveTerminals()` closing the session first is itself the C5 assertion
  (the reader's `InvalidSession` return proves close-before-hook-… ordering, and
  `device.restores == 1` plus the escape-sequence bytes prove restoration bytes precede the
  hook).
- Process-global safety: the handler is installed and stopped within the test; no test in
  `internal/effects` uses `t.Parallel()` (only a comment warning against it,
  `clock_test.go:77`); no existing test sends a real process signal (grep, Verification Log
  V9), so the `signal.Notify` capture cannot race another test's expectations. The
  `signal.Notify` buffer (capacity 2, `terminal_lifecycle.go:88`) covers the test's two
  signals; the handler loop drains anyway.

**Layer 2 — e2e harness: settle, classify, retry.**

1. **Settle before the first kill** (`terminal_pty_test.go`, harness scenarios `sigint` and
   `sigint_double` only): after `until(b'READY')`, `time.sleep(0.25)` before
   `os.kill(…)`. The child needs microseconds to reach `readEventInFlight.Add(1)`; 250 ms
   makes the harness lose the race almost surely even under load. This does **not** claim
   determinism (a >250 ms descheduling can still interleave) — it shifts probability; D3's
   classification+retry closes the remainder, and D2 carries the actual determinism.
2. **Classification**: today any assertion failure is a flat `assert`. Change the harness so
   that for `sigint`/`sigint_double`, after the first kill, an outcome of
   {exit code 130, `READY` in output, `GOT_INTERRUPTED` not in output, restoration bytes
   `\x1b[?25h`/`\x1b[?1049l` present, termios restored} is reported as a **distinct,
   well-formed classification** (e.g. `sys.exit(42)` after printing
   `EARLY_ESCALATION <detail>`), not an assert failure. Every other outcome at this point —
   including a malformed escalation (D4), a delivered-but-wrong exit, a hang past the 12 s
   budget — stays a hard failure. The classification asserts C2/C5 *while* retrying: the
   contract-legal outcome is never accepted blindly.
3. **Bounded retry at the Go level**: `TestTerminalCLIPTYLifecycle` and
   `TestWorkerTerminalPTYLifecycle` run the probe via `runCLIProbe`; for the
   signal scenarios, on exit 42 they relaunch the probe (fresh temp dir, fresh PTY, fresh
   child) up to K=3 attempts, failing with the full output if all attempts early-escalate.
   Three independent attempts at the (already settle-delayed) window is a residual flake
   probability far below the CI noise floor; and a *systematic* failure (offer path
   genuinely broken) fails all 3 attempts here **and** fails Layer 1 deterministically — the
   retry cannot mask a real regression.

**Why not fix it purely at the CLI level (rejected alternatives, recorded):**

- *Print a stronger sentinel from the program* (`READER_LIVE` after a first consumed event):
  the kill still races the child's transition back into `readEvent` — same window, new
  name. No AILANG construct can emit output from inside a blocking `readEvent`, so no
  output-based barrier can mean "reader in flight". This is the structural reason for D2.
- *Latch pre-reader SIGINTs in the runtime* (pending-interrupt consumed by the next
  `readEvent`): makes the e2e test trivially deterministic but violates C2 — the origin
  doc's D2 froze exactly this ("a SIGINT with no in-flight readEvent consumer … takes the
  current path unchanged"); Ctrl-C while an app is computing must terminate immediately,
  not be swallowed and delivered later. Rejected on contract grounds.
- *Bounded grace window (offer + N ms)*: the origin doc already lists this as deferred
  future work if dogfooding demands it; a test flake is not that evidence. Out of scope.

### Implementation Plan

**Phase 1 — Layer 1 deterministic test** (~2h)
- [ ] Add `TestTerminalManagedSignalOfferAndEscalation` to
  `internal/effects/terminal_interrupt_test.go` (or a sibling file), per the sketch: C1
  offered+delivered, no escalation on the offered signal; C3 second signal escalates to a
  stubbed 130; C5 restoration bytes + `InvalidSession` to the stranded reader.
- [ ] Run `go test ./internal/effects/ -count=100 -run TerminalManagedSignal` and `-race` —
  the test must be invariant, not merely usually-green.

**Phase 2 — Layer 2 harness changes** (~2h)
- [ ] `terminal_pty_test.go`: settle sleep before first kill in `sigint`/`sigint_double`;
  classification exit (42) for well-formed early escalation; keep every substring anchor
  that `worker_terminal_pty_test.go` `strings.Replace`-es intact: `until(b'READY')` line,
  `after = termios.tcgetattr(slave)` line, `output = b''`, `os.close(master);
  os.close(slave)`, the `effects =` and `--caps` lines (verified anchor list in V10).
- [ ] Go-level bounded retry (K=3) in both tests for the signal scenarios on exit 42;
  final failure message includes all attempts' classified outputs.
- [ ] Confirm `TestWorkerTerminalPTYLifecycle` (which patches the shared harness) still
  applies its replacements — the anchors are unchanged by construction; its sigint scenario
  inherits settle+classification+retry for free.

**Phase 3 — validation + docs** (~1h + CI round-trips)
- [ ] Adversarial local replay: run the two PTY tests under load (e.g. alongside
  `stress`-class CPU contention or `-count=20`) — zero classification-retries expected
  locally; CI round-trips watch the Ubuntu legs over the next N runs.
- [ ] Note the flake adjudication in the v1.4.0 changelog fragment (one paragraph; point
  to this doc), so the `3086e9ccc`/`e5adbb44a` reds have a written cause.

### Files to Modify/Create

**Modified (test-only):**
- `internal/runner/terminal_pty_test.go` — harness: settle sleep, classification exit,
  expected-map untouched (~25 LOC in the const string); Go-side retry loop (~20 LOC)
- `internal/effects/terminal_interrupt_test.go` — new deterministic signal-path test (~70 LOC)
- `changelogs/` — v1.4.0 fragment paragraph (~5 LOC)

**No new files; no production code changes.**

## Conflict Surface

The change touches test files in `internal/effects/` and `internal/runner/`; the mandatory
section applies (the honest answer is not "no conflicts"):

1. **Process-global signal state** (`signal.Notify`, `activeTerminalSessions`): the Layer 1
   test raises real SIGINT in the shared test binary. What else lives there: every other
   test in `internal/effects` runs in the same process, sequentially (no `t.Parallel` in the
   package — V9/V11), and no existing test installs a process signal handler or asserts on
   default SIGINT behavior. Disambiguation: `signal.Notify` captures the signal before any
   default disposition applies; the handler is fully stopped (`stop()` drains the goroutine)
   before the test returns. The fake session is registered/unregistered exactly as
   `TestTerminalOfferInterruptLifecycle` already does.
2. **Shared harness constant** (`terminalPTYHarness`): consumed by two tests — directly by
   `TestTerminalCLIPTYLifecycle` and patched via seven `strings.Replace` anchors by
   `TestWorkerTerminalPTYLifecycle` (V10). What else lives there: the worker test *injects*
   code around `until(b'READY')` and around the termios/exit assertions; any edit to those
   exact lines breaks the replacement silently (strings.Replace no-ops). Mitigation: settle
   sleep goes on a *new* line after the unchanged `until(b'READY')` line; classification goes
   before the untouched `after = termios.tcgetattr(slave)` anchor; a sprint-AC asserts the
   worker test's replacements still apply (e.g. assert the patched harness contains the
   worker pid-file logic before running it — the worker test itself failing loudly is the
   existing signal).
3. **Tests that MUST still pass byte-identically**: `TestTerminalOfferInterruptLifecycle`
   (offer-function contract), `TestTerminalWorkerSignal_CleanupBeforeExitHook` (cleanup
   ordering, untouched), every non-signal PTY scenario (`normal`, `exit`, `error`, `budget`,
   `panic` — input-driven, deterministic, no changes), `sigterm` (deterministic escalation,
   gains only the settle sleep — harmless to a never-offered signal), and the strict-VM
   variants of all of these (both engines route `terminalReadEvent` through the same
   registered host builtin, so the fix is engine-agnostic by construction).
4. **Intentional changes**: `sigint`/`sigint_double` probes may now take up to 3 attempts
   (wall-clock ≤ ~3× a probe's few seconds, inside the existing 30 s `terminalPTYBudget` —
   verify headroom in Phase 2; the budget constant exists precisely for this) and the
   harness exits 42 on classified early escalation. Nothing else: exit codes, restoration
   assertions, termios checks, expected-maps all unchanged.
5. **CI consumers**: the "Assert binary-gated integration tests ran (no silent skips)" step
   and the M-DX11 timeout wrapper see the same tests, longer tail latency only.

## Examples

### Before (the flake, timeline)

```
child : println("READY") ──flush──▶ [evaluates readEvent(session,-1) … μs later]
harness:      reads READY ── os.kill(SIGINT) ──▶ lands HERE (child descheduled)
                                     │
                        readEventInFlight == 0 at signal time
                        offerInterruptToActiveSessions() → false
                        CLI handler: restore → exit 130
harness: until(GOT_INTERRUPTED) → assert fails: "exited 130 after READY, no GOT_INTERRUPTED"
```

### After

```
Layer 1 (deterministic, always):
  wait readEventInFlight == 1  →  real SIGINT  →  Ok(Interrupted)   [C1 pinned]
  wait readEventInFlight == 1  →  real SIGINT  →  stubbed exit 130, restores==1, reader sees
  InvalidSession               [C3+C5 pinned]

Layer 2 (e2e, flake→0):
  READY → sleep(0.25) → SIGINT → {GOT_INTERRUPTED → proceed as today}
                         └─ {130 + restore bytes, no GOT_INTERRUPTED → exit 42 → Go retries,
                             up to 3; all-3-fail = real failure (and Layer 1 is red too)}
```

## Success Criteria

- [ ] **AC1** (Phase 1): `TestTerminalManagedSignalOfferAndEscalation` green under
  `-count=100` and `-race`, pinning C1 (offer+delivery, no escalation), C3 (second signal →
  stubbed 130 despite in-flight reader), C5 (restoration bytes and one restore before the
  exit hook).
- [ ] **AC2** (Phase 2): harness settle sleep present before the first kill in both signal
  scenarios; all seven `strings.Replace` anchors in `worker_terminal_pty_test.go` unchanged
  (diff-verifiable) and `TestWorkerTerminalPTYLifecycle` green.
- [ ] **AC3** (Phase 2): classification only for the well-formed early escalation (D4's
  four-condition check); malformed escalation, wrong exit codes, and hangs remain hard
  failures — proven by temporarily corrupting one condition locally (sprint-time check, not a
  committed test).
- [ ] **AC4** (Phase 2): bounded retry K=3, final failure aggregates all attempts' output;
  `terminalPTYBudget` not exceeded for any scenario (worst case 3 attempts within 30 s).
- [ ] **AC5**: every existing terminal/PTY test green unmodified except the two harness
  files: `make test`, `make check-boundaries`, `make fmt`/`make lint`.
- [ ] **AC6**: changelog fragment records the adjudication and points to this doc.
- [ ] **AC7** (observational, post-merge): zero signal-scenario reds across the next ≥20
  Ubuntu Build/CI runs (tracked in the sprint report; a recurrence reopens the doc rather
  than being re-triaged from scratch).

## Testing Strategy

**Unit (deterministic):** AC1 — the new in-package signal-path test; plus invariance runs
(`-count=100`, `-race`).

**Integration (e2e, classification-tolerant):** AC2–AC4 — the existing PTY probes with
settle+classify+retry; adversarial local load run.

**Manual:** none beyond CI observation (AC7).

## Verification Log

First-party, this session, worktree `5e92cf2a` (shallow clone deepened to full history to
reach the cited SHAs). CI facts verified against the public GitHub Actions API
(`api.github.com/repos/sunholo-data/ailang`); raw log download requires admin auth (403,
checked), so step-level conclusions come from the jobs API and the shift-reported failure
line is attributed as such.

| # | Claim | How verified | Outcome |
|---|-------|---------------|---------|
| V1 | First red after green: CI run `50905214492` job `157135548794` (steps: `Run tests with timeout (M-DX11)` → failure) on head `3086e9ccc…`; job name field reads "test failure", started 2026-12-21T21:38:36Z | `curl api.github.com/.../actions/jobs/157135548794` — step list parsed | **Confirmed** (job failed at the test step on `3086e9ccc`). The within-log detail "eval/sigint_double exited 130 after READY without GOT_INTERRUPTED" is **shift-reported** (log endpoint 403 without admin token) |
| V2 | "Build ubuntu-latest" jobs `157135547049` (head `3086e9ccc`, conclusion failure) and `157457581656` (head `e5adbb44a`, conclusion failure) | jobs API, both parsed | **Confirmed** |
| V3 | Green bookends: `5d2ff4644` → runs `50904031953` (Build and Release) + `50904032075` (CI) both `success`; `63fcf394b` → CI run `51002796191` `success`, Build run `51002796198` conclusion `None` (in flight at query time) — Ubuntu Build green on `63fcf394b` is shift-reported | runs API filtered by full head SHA | **Confirmed** (with the noted in-flight caveat) |
| V4 | Zero runtime diffs across the whole green→red→green range: `git diff 5d2ff4644 63fcf394b -- internal/effects internal/runner` empty; `git log 5d2ff4644..63fcf394b -- <terminal/signal files>` empty | git, after `--unshallow` fetch | **Confirmed** — the runtime bytes are identical across green, red, red, green |
| V5 | The first-red commit's only Go changes are model-registry metadata + a help string: `3086e9ccc` touches `internal/modelreg/models.yml`, `internal/modelreg/roles_test.go`, `cmd/ailang/design_quorum.go` (2-line help text), rest docs/skills/launchd/benchmarks | `git show --stat 3086e9ccc` + read the three diffs | **Confirmed** — nothing in any terminal/signal/runner path |
| V6 | The offer gate and its vintage: `offerInterruptToActiveSessions` requires `readEventInFlight > 0` + one-offer CAS (`terminal_lifecycle.go:52–63`, gate at `:56`); reader side `Add(1)`/`defer Add(-1)` at `terminal.go:324–325`, `interrupted` check at slice head `:333`; all introduced by `ff093335f` (2026-12-19, #2734), 2 days before green `5d2ff4644` | read current files + `git show ff093335f` | **Confirmed** |
| V7 | The same commit `ff093335f` added the `sigint_double` scenario and the strict `until(b'GOT_INTERRUPTED')` first-kill assertion (pre-#2734 `sigint` killed blindly expecting then-universal 130) | `git show ff093335f -- internal/runner/terminal_pty_test.go` | **Confirmed** — the race is as old as the assertion |
| V8 | The origin doc explicitly accepts the window: "Known window (accepted, documented). A SIGINT that arrives while the body is *between* two `readEvent` calls … has no in-flight consumer and terminates at 130" (`m-terminal-interrupt-fs-vm-native.md:172`) | read the doc | **Confirmed** — the flake observes contract-legal behavior |
| V9 | No existing test drives a real SIGINT or installs the managed handler: grep `InstallWorkerSignalHandler` over `*_test.go` → empty; grep real-signal sends in `internal/effects` tests → only channel-injected `os.Interrupt` (`terminal_host_test.go:350,355`, embedder path) and hand-set flags (`terminal_interrupt_test.go`) | grep | **Confirmed** — the deterministic-coverage gap is real (negative-existence, checked) |
| V10 | The harness is shared and patched: `TestWorkerTerminalPTYLifecycle` builds on `terminalPTYHarness` via `strings.Replace` with anchor substrings incl. `until(b'READY')`, `after = termios.tcgetattr(slave)`, `output = b''`, `os.close(master); os.close(slave)`, the `effects =` and `--caps` lines | read `worker_terminal_pty_test.go` in full | **Confirmed** — anchor list enumerated; Phase 2 must not alter those lines |
| V11 | The harness has no settle/backoff between `READY` and the kill (kills at lines 94/96/97/99 immediately after the line-86 `until(b'READY')`); no `t.Parallel` in `internal/effects` tests (only a warning comment, `clock_test.go:77`) | read `terminal_pty_test.go`; grep `t.Parallel` | **Confirmed** (both negatives, checked) |
| V12 | Escalation cannot lose buffered output: the CLI handler flushes before the exit hook (`run.go:684–690`: `runlife.Complete` :685, `effCtx.FlushIO()` :686, trace emit :687–688, then `opts.TerminalSignalExit(code)` :689); `signal.Notify` buffer capacity 2 (`terminal_lifecycle.go:88`) | read `internal/runner/run.go`, `terminal_lifecycle.go` | **Confirmed** — the failure fingerprint uniquely identifies the pre-reader window |
| V13 | `fakeTerminalContext` supports a blocking `readEvent(-1)`: fake `poll` returns false on empty input, no deadline when timeout −1, `state.active` prewired, `close()` idempotent, `device.restores` observable | read `terminal_host_test.go:36–63` and `TestTerminalSessionOwnershipAndRestoration` (double-close asserted) | **Confirmed** — Layer 1's fixture exists as assumed |
| V14 | Exposure census: signal-scenario subtests = CLI test {eval,strict}×{sigint,sigint_double} (4) + worker test {eval,strict}×{sigint} (2) | read both test files' loops | **Confirmed** — six subtests, one shared constant |

**Claim not first-party-verified (flagged):** the exact per-subtest names inside the two
Build-job reds (shift-reported as "strict" on `3086e9ccc` and "eval" on `e5adbb44a`) — the
jobs API confirms the jobs failed at their test steps, but the log text is admin-gated. The
adjudication does not depend on which backend lost the race: both backends share the effects
runtime and the CLI handler (V6), and the failure fingerprint (V12) is backend-independent.

## Axiom Compliance

Test-only design; scored against the 12 axioms.

| Axiom | Score | Justification |
|-------|-------|---------------|
| A1: Determinism | +1 | Removes a nondeterministic *assertion of* a deterministic contract and replaces the load-dependent first-kill observation with barrier-synchronized checks; CI verdicts become reproducible |
| A2: Replayability | 0 | No trace/eval semantics touched; the flake's outcomes are exactly the two contract classes, now recorded distinctly |
| A3: Effect Legibility | 0 | No signature or effect changes; C1–C5 restated, not altered |
| A4: Explicit Authority | 0 | No capability surface touched |
| A5: Bounded Verification | +1 | The interrupt contract becomes machine-checkable without a PTY or a timing window (progress-guaranteed barriers with deadlock-guard timeouts only) |
| A6: Safe Concurrency | 0 | Adds no concurrency to production; the new test exercises the existing lock-free offer path and stops its handler deterministically |
| A7: Machines First | +1 | A CI red whose text mimics a semantics regression is exactly the trap an autonomous triager falls into; the adjudication + deterministic check make the signal machine-decidable |
| A8: Minimal Syntax | +1 | Zero language/syntax surface change |
| A9: Cost Visibility | 0 | Retry cost bounded (K=3, inside the existing probe budget constant) |
| A10: Composability | +1 | Layer 1 reuses the established fixture/handler; Layer 2 edits the one shared harness constant, so both PTY tests and both engines are fixed by one mechanism |
| A11: Structured Failure | +1 | The contract-legal early escalation becomes a classified, asserted outcome instead of an indistinguishable assert failure; final failures aggregate all attempts |
| A12: System Boundary | 0 | Terminal/signal ownership stays in the host; policy unchanged |

**Net: +6.** Hard-violation check: A1/A3/A4/A7 carry no −1. Author assessment, not
independent review.

## Deferred Decisions

The implementer may choose (within the frozen D1–D4 and contract C1–C5):
- Layer 1's wait-helper shape (poll interval, timeout constant) and whether the test lives in
  `terminal_interrupt_test.go` or a new sibling file — agent.
- The classification's exact exit code (42 assumed here; any distinct code the Go side agrees
  on) and message format — agent.
- The settle-delay value (250 ms assumed; anything ≥100 ms is fine) and retry count K (3
  assumed; 2–5 acceptable) — agent, subject to the `terminalPTYBudget` headroom check.
- Whether the worker test gains an explicit anchor-apply assertion (Conflict Surface §2's
  option) or relies on its own loud failure — agent.

## Non-Goals

- **Any runtime or semantics change** to the interrupt path — the escalation rule (C2/C3) is
  the #2734 design working as specified; this doc changes only how tests synchronize.
- **A pre-reader SIGINT latch or grace window** — rejected on contract grounds (see Solution
  Design); remains the origin doc's deferred future work.
- **Other PTY flake classes** — e.g. the macOS `PENDIN` termios carve-out (already handled
  in the harness) or unrelated runner flakes; each gets its own adjudication if observed.
- **`--strict`-engine-specific coverage** — both engines share the host builtin path; Layer 1
  is engine-agnostic, and the PTY matrix already covers both engines e2e.
- **Rewriting the Python harness in Go** — repeatedly proposed, repeatedly out of scope for
  a flake fix; the harness works, it needs two guards.

## Timeline

**Week 1** (~0.5–1 day total, 2× the naive ~3 h):
- Phase 1 (Layer 1 deterministic test + invariance runs): ~2 h
- Phase 2 (harness settle/classify/retry + anchor check): ~2 h
- Phase 3 (load replay, changelog, CI round-trips): ~1 h + wall-clock CI latency
- AC7 observation runs with the following merges; no dedicated calendar slot.

## Risks & Mitigations

| Risk | Impact | Mitigation |
|------|--------|-----------|
| Layer 1's real SIGINT interacts with another package test now or in future | Med | No `t.Parallel` in the package (V11); handler fully stopped per test; a doc note in the test file stating the constraint; CI round-trips |
| Harness edit breaks `worker_terminal_pty_test.go`'s `strings.Replace` silently | Med | Anchor list frozen (V10); settle/classify added on new lines around untouched anchors; worker test green is an explicit AC2 |
| Retry masks a genuine offer regression | High | Cannot: Layer 1 fails deterministically on any offer/escalation regression; retry only ever retries the *escalation* class, and K=3 exhaustion is itself a failure |
| Budget overrun from 3-attempt worst case | Low | `terminalPTYBudget = 30 s` per probe is the existing headroom; Phase 2 measures; retry count is a deferred knob |
| The adjudication is wrong (a real regression exists outside the diffed range) | Med | The fingerprint analysis (V12) excludes every alternative mechanism for the observed shape; and Layer 1 now pins the path — if a hidden regression exists, AC1 goes red on the first sprint run, which is exactly what the check is for |
| `sys.exit(42)` collides with a Python-level meaning | Low | Distinct code verified against the harness's own conventions in Phase 2; any collision would surface as an immediate, obvious assert |

## References

- Shift report (sf-1): run/job IDs, commit list, and the observed `eval/sigint_double` failure line — the triggering facts, cross-verified in V1–V3.
- [#2734] origin spec: [m-terminal-interrupt-fs-vm-native](../v1_0_1/m-terminal-interrupt-fs-vm-native.md) (Lane T, D2, "Known window", AC2/AC6).
- Implementation commit `ff093335f` (v1.2.0 Wave 2) — mechanism + scenario assertions, same commit.
- House precedent for flake adjudication: [m-windows-first-chunk-latency-flake](../v1_1_0/m-windows-first-chunk-latency-flake.md).
- [Design Axioms](/docs/references/axioms) — scoring above.

## Future Work

- If dogfooding (loop-lab/`terminal_keys`) ever shows the between-`readEvent` window matters
  to users, the origin doc's deferred bounded grace window becomes the design to write —
  this doc's Layer 1 would then be extended with a grace-window state test.
- The auto-search's keyword-only miss (Related Documents header) is a small data point for
  the docs-search improvement lane: flake/adjudication docs name the *symptom*, their true
  neighbors name the *mechanism*.

---

**Document created**: 2026-12-22
**Last updated**: 2026-12-22
**Author**: `design-doc-creator` (design request only — investigation + design; no implementation or sprint executed, per task scope)
**Quorum**: not run this session — the optional off-Anthropic quorum was skipped deliberately: every premise is first-party code-read or CI-API-verified (V1–V14), the change is test-only, and the prior quorum attempt from this sandbox class recorded all reviewers ABSENT (see the origin doc's footer). Re-run `ailang design-quorum` from a connected machine before sprint-planning if an independent signal is wanted.
