# M-WINDOWS-FIRST-CHUNK-LATENCY-FLAKE: Deterministic First-Chunk Delivery Test for Process Sources

**Status**: Planned
**Target**: v1.1.0
**Priority**: P1 (High) — intermittent/false `test-windows` red on dev degrades the Windows CI signal; the same vulnerable assertion shape exists in a sibling test
**Estimated**: 0.5–1 day (2h test-only implementation + harness smoke + CI round-trips)
**Dependencies**: None

## Related Documents

- [m-windows-exec-bit-assertion.md](../v1_1_0/m-windows-exec-bit-assertion.md) — the **prior, different** Windows dev-CI red (TestReleaseLinuxAMD64Baseline's exec-bit assertion in `internal/cihygiene`, addressed by PR 2838). Same CI job, **unrelated mechanism**: that failure was a host-filesystem mode approximation; this one is a wall-clock ceiling on an OS-spawn-inclusive clock. Explicitly distinct; listed here because a triager may assume recurrence.
- [PROGRAM.md](../../PROGRAM.md) — routing: test-only fix, no language surface.

## Problem Statement

**Current State.** On dev `d9919b3884c2a3838169399326a64355aea3a36e`, the `test-windows` leg
(GitHub Actions run 50533235099, job 155924413794) failed in
`TestProcessStreamSource_LowLatencyAndExit` at `internal/effects/stream_process_test.go:360`:

> first chunk took **209.6978 ms**, expected < 200 ms.

The parent commit `35b3ff20f` was green. The failing test spawns
`sh -c "echo a; sleep 0.25; echo b"` through `NewProcessStreamSource` and asserts the first
2-byte chunk `"a\n"` arrives within a **200 ms wall-clock ceiling** measured from *before*
process creation (test line 342), the intent (comment at line 349) being that bytes must
arrive immediately rather than wait to fill the 4096-byte chunk or EOF.

**Adjudication: startup latency, not buffering.** Every available fact says the guarded
semantics held and only the *measurement construction* is at fault:

1. **The failure is timing-only.** The content assertions on the same event
   (kind `source_bytes`, sourceName `raw`, data exactly `"a\n"`, lines 356–358) execute
   *before* the elapsed check at 359–360 and did not fail. A fill-to-chunk or
   batch-to-EOF regression would have delivered `"a\nb\n"` as one 4-byte chunk **after**
   the 250 ms sleep and failed the content assertion first. The bytes were incremental.
2. **Delivery-before-completion held.** The measured 209.6978 ms is *less than* the child's
   own 250 ms sleep: the first chunk arrived while the child was provably still mid-script.
   The property the test documents — first-chunk delivery before completion — was satisfied;
   only the absolute ceiling broke.
3. **The clock includes OS process startup.** `start := time.Now()` at line 342 precedes
   `NewProcessStreamSource`, whose path (`internal/effects/stream_process.go:104–152`)
   includes `os.Pipe`, `runlife.Prepare`, and `cmd.Start()` of `sh.exe`. On
   `windows-latest`, `sh` is Git-for-Windows' sh.exe; spawning a shell there costs
   a large fraction of the 250 ms budget — 209.6978 ms was consumed before `echo a`'s bytes
   could traverse the pipe.
4. **No code regression exists in the area.** The failing commit's diff against its parent
   contains **zero** files under `internal/effects/` (see Verification Log V3); its 42 files
   are parser/VM/REPL/SMT/fmt bug fixes. The same test passed on the parent's run.
5. **The sibling test proves marginality.** `TestProcessLineSource_LowLatencyAndExit`
   (lines 275–314) uses the *identical* command, spawn path and 200 ms ceiling, differing
   only in read mode; it was green in the same Windows run. One of two structurally
   identical tests failing is the signature of load-dependent startup jitter, not of a
   behavior change.

**The structural defect: an uninhabitable band.** The test discriminates "delivered
immediately" from "delivered at completion" via a 50 ms gap between its ceiling (200 ms) and
the child's sleep (250 ms). That gap must absorb **all** of: `CreateProcess` of sh.exe,
shell initialization, pipe write/read, and scheduler noise — on Windows, spawn alone
measured 209.7 ms here, i.e. it exceeds the entire remaining band. Consequences:

- Any ceiling that stays below 250 ms (required to remain non-vacuous against the
  batching regression) is by construction startup-sensitive on Windows → flaky.
- Any ceiling raised above 250 ms becomes vacuous: a batching regression would deliver at
  ~250 ms + overhead and pass.

**No ceiling value fixes this shape.** The property must be asserted structurally, not
metrically.

**Impact:** dev's `test-windows` leg intermittently red (and, since the ceiling sits ~5 %
above the measured startup, possibly systematically red); the sibling line test carries the
same landmine; every re-triage costs a human or agent session.

## Goals

**Primary Goal:** Make both first-chunk tests (`TestProcessStreamSource_LowLatencyAndExit`,
`TestProcessLineSource_LowLatencyAndExit`) deterministic — no wall-clock ceiling on any clock
that includes OS process startup — while preserving exactly the four guarded properties:

1. first-chunk delivery before process completion,
2. chunk order (`"a\n"` then `"b\n"`; `"a"` then `"b"` for the line variant),
3. terminal `process_exited(name, 0)` after the data events, and
4. bounded waits at every receive (no unbounded channel reads).

**Success Metrics:**
- Zero wall-clock ceilings in these two tests whose clock starts before `cmd.Start()`.
- All four properties still asserted (see Solution Design mapping).
- `test-windows` green with no timing flakes across ≥10 consecutive dev runs.
- Test runtime ≤ ~2 s per variant on every CI OS (current shape burns 250 ms minimum).
- No product-code changes (test-file-only diff).

## High-Impact Decisions

| Decision | Why High Impact | Chosen By | Deadline | Change Cost |
|---|---|---|---|---|
| Structural handshake (flag-file) instead of tuning/raising the 200 ms ceiling | The absolute-latency form has **no** robust ceiling value (uninhabitable-band proof above); the wrong choice perpetuates the flake class | human | design | med |
| Remove the absolute latency assertion entirely; latency stays measured by benchmarks, not `go test` | Keeps CI verdicts decidable; a "gross latency" regression is a performance concern, not a correctness gate | human | design | med |
| Redesign the sibling line test with the same helper in the same change (systemic fix) | Same vulnerable band; fixing only the failing instance repeats this incident for `TestProcessLineSource_LowLatencyAndExit` | agent | design | low |
| Handshake via env var + `while [ ! -f ]` block in the child, unlocked by the test writing a file | The child provably cannot complete until released, turning "delivered before completion" into a theorem rather than a margin | agent | design | low |
| All receives bounded (select with deadlines); no `for evt := range` whose writer is not guaranteed to terminate | Preserves bounded-wait discipline | agent | design | low |

### Design Freeze

- [x] Structural handshake chosen; ceiling-tuning (Option A) and band-widening as primary (Option B) rejected — rationale below.
- [x] Both LowLatencyAndExit tests redesigned with one shared helper.
- [x] Test-only diff: `internal/effects/stream_process_test.go` + one changelog entry; no product code.
- [x] Property set fixed to the four named above.

## Deferred Decisions

- Helper name and exact placement in the test file — agent may choose.
- Poll interval for the child's flag wait loop (design sketch uses 0.25 s) — agent may choose within [0.05 s, 0.5 s].
- Exact bound values for the bounded waits (design sketch uses 10 s) — agent may choose within [5 s, 30 s].
- Whether to additionally assert `src.Done()` stays open alongside the empty-channel check — agent may choose.
- Changelog file wording — agent may choose, mirroring the wave entries.

## Solution Design

### Overview

Make the child process **provably unable to complete until the test releases it**, then assert
delivery of the first chunk *while the child is still blocked*. The child:

```sh
echo a; while [ ! -f "$AILANG_TEST_UNLOCK" ]; do sleep 0.25; done; echo b
```

The test:

1. Sets the unlock path via `t.Setenv("AILANG_TEST_UNLOCK", filepath.ToSlash(filepath.Join(t.TempDir(), "unlock")))`.
   The test binary's environment is inherited by the child: `newProcessSource` never sets
   `cmd.Env` (stream_process.go; grep-verified), `runlife.Prepare` rebuilds the environment
   from `StripEnvironment(os.Environ())` which strips **only** the reserved
   `AILANG_INTERNAL_RUN_LIFETIME` key (internal/runlife/protocol.go:15), and
   `proctree.Configure` does not touch `Env` (internal/proctree/proctree.go:28–35).
2. Creates the source; receives the first chunk within a **generous bounded wait** (10 s —
   >40× headroom over the observed 209.7 ms Windows startup). Asserts kind/sourceName and
   **exact content `"a\n"`** (2 bytes — the existing content assertion already kills any
   coalescing/batching regression *if* the chunk arrives with wrong shape).
3. **The deterministic core:** with the unlock file deliberately not yet created, the child
   is still inside the `while` loop; it cannot have exited, so `waitLoop` cannot have
   enqueued `process_exited` nor closed the channel. Non-blocking checks assert: no event
   pending on `src.Events()` and (optionally) `src.Done()` still open. Holding chunk 1 in
   hand while the source is provably incomplete is the delivery-before-completion property,
   **asserted, not measured** — no race exists, because the child cannot transition to
   exited before the unlock file exists, whenever the scheduler runs the check.
4. Writes the unlock file from Go (`os.WriteFile` — no shell `touch` dependency), releasing
   the child.
5. Bounded-drains the remainder: `"b\n"` (`source_text "b"` for the line variant), then
   `process_exited(name, 0)`, then channel close — each with a `select` deadline.

If the SUT regresses to batch-to-EOF / fill-to-chunk, the first chunk never arrives (the
child never completes), step 2's 10 s bound fires and the test fails **with a bound** —
the detection is the bounded wait itself. Failure messages are structured per property:
"timeout waiting for first chunk (process blocked; delivery appears deferred to
completion)", "process exited before unlock was written", "second chunk out of order",
"missing process_exited".

### Why the current shape cannot be repaired by constants (Option A, rejected)

Ceiling c must satisfy: c > Windows startup (observed 209.6978 ms, load-variable) to avoid
false reds, and c < 250 ms (child sleep) to remain non-vacuous. Startup alone already
exceeds the entire 50 ms band. Any c < 250 ms is startup-flaky; any c ≥ 250 ms passes a
batching regression that delivers at ~250 ms. QED — tune-constants is structurally dead.

### Option B (fallback, not primary): widen the band

`sleep 2` + ceiling 1 s. Keeps the metric form with 5× startup headroom; still
wall-clock-coupled (a >1 s runner stall inside the spawn window re-flakes it, the exact
class being eliminated) and burns ≥2 s per OS per run. Held as the documented fallback **if
the Phase-0 smoke shows an MSYS/sh.exe quirk in the handshake constructs**, not as primary.

### Architecture (test code sketch)

```go
// blockedEchoScript prints first, blocks on $unlockEnv, then prints second and exits 0.
const blockedEchoScript = `echo a; while [ ! -f "$AILANG_TEST_UNLOCK" ]; do sleep 0.25; done; echo b`

// startBlockedEchoSource returns a process source on a child that cannot
// complete until unlock is written, plus the func that releases it.
func startBlockedEchoSource(t *testing.T, newSrc func() (EventSource, error)) (EventSource, func()) {
	t.Helper()
	unlockPath := filepath.Join(t.TempDir(), "unlock")
	// t.Setenv requires the test not be parallel (none in this file are).
	// ToSlash: MSYS sh handles C:/... in [ -f ]; raw backslashes are the risky form.
	t.Setenv("AILANG_TEST_UNLOCK", filepath.ToSlash(unlockPath))
	src, err := newSrc()
	if err != nil {
		t.Fatalf("start blocked-echo source: %v", err)
	}
	t.Cleanup(func() { _ = src.Close() })
	return src, func() {
		if err := os.WriteFile(unlockPath, nil, 0o644); err != nil {
			t.Fatalf("write unlock file: %v", err)
		}
	}
}

func TestProcessStreamSource_LowLatencyAndExit(t *testing.T) {
	src, unlock := startBlockedEchoSource(t, func() (EventSource, error) {
		return NewProcessStreamSource(context.Background(), "sh",
			[]string{"-c", blockedEchoScript}, "raw", 5, 4096)
	})

	// P1a (bounded): first chunk arrives while the child is blocked.
	select {
	case evt, ok := <-src.Events():
		if !ok {
			t.Fatal("channel closed before first chunk")
		}
		if evt.kind != "source_bytes" || evt.sourceName != "raw" || string(evt.data) != "a\n" {
			t.Fatalf("event[0] = (%q, %q, %q), want (source_bytes, raw, \"a\\n\")",
				evt.kind, evt.sourceName, string(evt.data))
		}
	case <-time.After(10 * time.Second):
		t.Fatal("timeout waiting for first chunk — delivery appears deferred to fill/EOF (child is blocked, cannot have exited)")
	}

	// P1b (deterministic): the child is provably still inside its while loop,
	// so the source cannot have completed. No clock involved.
	select {
	case evt, ok := <-src.Events():
		t.Fatalf("source completed before unlock was written: %+v (ok=%v)", evt, ok)
	default:
	}

	// P2+P3+P4 (bounded): release, then b, exit(0), close.
	unlock()
	// ... bounded receives: "b\n" → process_exited(raw, 0) → channel closed ...
}
```

`TestProcessLineSource_LowLatencyAndExit` is rewritten identically with
`NewProcessLineSource` (name `"lines"`, maxLineBytes 1024×1024), asserting
`source_text "a"` / `"b"`. The deferred `src.Close()` already in both tests remains the
kill path for early-failure cleanup (exercising `RequestStop`), as today.

### Property → assertion map

| Property | Assertion | Determinism |
|---|---|---|
| P1 first chunk before completion | chunk received (bounded) **and** no second event / channel open before unlock (non-blocking) | structural: child cannot exit before unlock |
| P2 chunk order | exact content assertions `"a\n"` then `"b\n"` (or `"a"`/`"b"`) | content-based, no clock |
| P3 exit | `process_exited(name, 0)` received after data events, then channel closes | order-based, no clock |
| P4 bounded waits | every receive is a `select` with a deadline (10 s sketch) | bounded by construction |

### Implementation Plan

**Phase 0: Harness smoke (OS matrix)** (~1 h)
- [ ] Land nothing yet: on Linux, run the sketch test once; confirm handshake works.
- [ ] Push to a CI branch: confirm `test-windows` leg passes the new tests (proves sh.exe
      honors `while [ ! -f ]`, the inherited `AILANG_TEST_UNLOCK` value with forward slashes,
      and fractional `sleep` inside the loop). Fractional `sleep` and `echo` on
      windows-latest are already evidenced by the failing run itself (the child's
      `sleep 0.25` executed on the way to the 209.7 ms measurement).

**Phase 1: Rewrite both tests + helper** (~2 h)
- [ ] Add `blockedEchoScript`, `startBlockedEchoSource`, rewrite both LowLatencyAndExit
      tests per the sketch; remove the `start := time.Now()`/`elapsed` assertions.
- [ ] Add imports `os`, `path/filepath` to the test file.
- [ ] Add changelog entry `changelogs/unreleased/2026-12-19-v1-1-0-windows-first-chunk-latency-flake.md`.

**Phase 2: Verify** (~CI round-trips)
- [ ] `go test ./internal/effects/ -count=5` locally on Linux.
- [ ] Watch `test-windows` on the PR; require green.
- [ ] Flake-watch: no timing failure across ≥10 dev runs post-merge (observability: triage
      loop; no new instrumentation needed).

### Files to Modify/Create

**Modified files:**
- `internal/effects/stream_process_test.go` (+~90/−40 LOC) — both LowLatencyAndExit tests
  + one helper + 2 imports. No product code.

**New files:**
- `changelogs/unreleased/2026-12-19-v1-1-0-windows-first-chunk-latency-flake.md` (~8 LOC).

## Examples

**Before (flaky — clock starts before process creation; 50 ms band):**
```go
start := time.Now()
src, _ := NewProcessStreamSource(ctx, "sh", []string{"-c", "echo a; sleep 0.25; echo b"}, "raw", 5, 4096)
select {
case evt := <-src.Events():
	if elapsed := time.Since(start); elapsed > 200*time.Millisecond { // 209.6978ms on Windows CI
		t.Errorf("first chunk took %v, expected < 200ms ...", elapsed)
	}
case <-time.After(3 * time.Second):
	t.Fatal("timeout waiting for first chunk")
}
```

**After (deterministic — delivery-before-completion is asserted structurally):**
```go
src, unlock := startBlockedEchoSource(t, /* NewProcessStreamSource on blockedEchoScript */)
// bounded receive of "a\n"  → P1a/P2
// non-blocking assert: nothing else delivered, channel open → P1b
unlock()
// bounded receives: "b\n", process_exited(raw, 0), channel closed → P2/P3/P4
```

## Success Criteria

- [ ] Neither LowLatencyAndExit test contains a wall-clock ceiling on a spawn-inclusive clock (grep: no `elapsed >`/`time.Since(start)` in either).
- [ ] All four properties (P1–P4) asserted in both variants.
- [ ] `go test ./internal/effects/ -count=5` green on Linux; `test-windows` and macOS legs green.
- [ ] No timing flake of these tests across ≥10 consecutive dev runs post-merge.
- [ ] Test-only diff (no `internal/effects/*.go` non-test file touched).
- [ ] Changelog entry added under `changelogs/unreleased/`.
- [ ] Documentation updated: this doc's status note; no other docs touch this area.

## Conflict Surface

This change touches `internal/effects/` **test harness only** — no language syntax, effect
rows, parser, typechecker, or runtime code. The conflict surface is the test-file layer:

### Positions touched

1. The two `LowLatencyAndExit` test bodies (lines 275–314 and 341–379) are rewritten.
2. A new file-scope helper + file-scope test env var name `AILANG_TEST_UNLOCK` +
   file-scope script constant are added to the test package.

### What else lives here

| Position | Existing occupant | Interaction |
|---|---|---|
| Test-process environment | `runlife.Prepare` rebuilds child env from `StripEnvironment(os.Environ())` (internal/runlife/child.go:77–83) | Only `AILANG_INTERNAL_RUN_LIFETIME` is stripped (protocol.go:15); `AILANG_TEST_UNLOCK` survives. The name must never collide with that key — it doesn't. |
| Env inheritance | `newProcessSource` never sets `cmd.Env` (grep-verified empty in stream_process.go); `proctree.Configure` sets group/cancel/WaitDelay only (proctree.go:28–35) | Inheritance chain intact; `t.Setenv` reaches the child. |
| `t.Setenv` | Panics if the test calls `t.Parallel()` | No test in this file is parallel (grep-verified); the two rewritten tests must stay non-parallel — noted in the sketch. |
| Other tests' commands | 11 sibling tests in the same file spawn `echo`/`printf`/`sh -c`/`sleep`/`true` | Untouched; the env var is only read by the two new child scripts. `AILANG_TEST_*` naming means a stray export in a developer shell cannot collide meaningfully (and `t.Setenv` overrides it). |

### Disambiguation

Not applicable in the parser sense; the only "choice" risk is the env var name colliding with
a real variable — mitigated by the `AILANG_TEST_` prefix and `t.Setenv` (sets and restores).

### Programs/tests that MUST still work (regression fixtures)

1. `TestProcessSource_EchoOutput` — fixed-chunk mode basics.
2. `TestProcessSource_ExitNonZeroAndCausalOrdering` — exit code + ADT mapping (sh on Windows, evidenced green).
3. `TestProcessLineSource_StripsCRLF` — line mode parsing.
4. `TestStreamAsyncExecProcessLinesAndStream_Ops` — capability gating + both ops end-to-end.
5. `TestProcessSource_CloseKillsProcess` / `TestProcessSource_ContextCancellation` — stop/kill paths.

All are in `internal/effects/stream_process_test.go` and are run by the same suite; none
share state with the rewritten tests (each creates its own source; the env var is
restored by `t.Setenv` cleanup before any later test runs).

### What deliberately changes

- The two tests no longer fail on >200 ms first-chunk latency **as such**; they fail on
  deferred-to-completion delivery, wrong order, wrong content, wrong exit, or unbounded
  stalls >10 s. A hypothetical gross-latency regression (e.g. a 1 s read debounce) is no
  longer a CI failure — deliberate: it becomes a benchmark-ladder concern (see Non-Goals).

## Testing Strategy

**Unit/integration (test-of-the-test):**
- Phase 0 smoke proves the harness itself (handshake constructs, env inheritance, ToSlash
  paths) on Linux and on the `test-windows` leg before the old assertions are deleted.
- Anti-vacuity arm (local, Linux-only, short-lived or tagged `testing.Short()`-skipped):
  temporarily point the source at a `readFixedChunk`-mode or EOF-batched variant and
  confirm the new test **fails** (bounded timeout fires) — i.e., the redesigned test can
  actually detect the batching regression it guards. Executor may implement this as a
  table arm with a deliberately wrong mode rather than code deletion.

**Regression surface:** the five fixtures named in Conflict Surface stay green.

**Manual/CI:**
- `go test ./internal/effects/ -count=5` locally; `test-windows` + macOS legs on the PR.
- Post-merge flake-watch via the existing triage loop (no new instrumentation).

## Non-Goals

- **No product-code changes** to `stream_process.go`, `runlife`, or `proctree` — the
  delivered semantics are correct; only the test's measurement construction is defective.
- **Not hardening `net_with_test.go:71–81`** — the same ceiling-below-guard-window *shape*
  (300 ms ceiling vs 350 ms server hold) but on an in-process httptest clock with no OS
  spawn inside the measured window and 3.75× headroom (80 ms request timeout vs 300 ms
  ceiling); no observed flake. Recorded here as future work if it ever bites.
- **No latency benchmarking harness** — gross-latency regressions move to the benchmark
  ladder, not CI verdicts (out of scope for this doc).
- **No change to `clock_test.go:117`** — that is a *lower*-bound assertion (Go's documented
  "at least d" contract); immune to startup jitter by direction.

## Timeline

**Day 1** (~4 h):
- Phase 0 harness smoke (1 h) · Phase 1 implementation (2 h) · changelog + local
  verification (1 h)

**Day 2** (~2 h): CI round-trips (Windows/macOS legs), flake-watch begins.
**Total: ~0.5–1 day** (2× initial 3 h estimate as buffers).

## Risks & Mitigations

| Risk | Impact | Mitigation |
|---|---|---|
| MSYS sh.exe quirk: `[ -f ]`/`while` on `C:/...` env value misbehaves on windows-latest | High (fallback needed) | Phase 0 CI smoke lands the harness check *before* deleting old assertions; `filepath.ToSlash` prescribed; documented Option B fallback (sleep 2 / ceiling 1 s) if quirk is real. Fractional `sleep` + `echo` on this leg are already evidenced by the failing run itself. |
| `while`-loop spawn churn on Windows (each `sleep 0.25` is a process spawn) | Low | At most a handful of iterations (~0.5–1 s detection); all waits bounded at 10 s; loop ends on unlock. |
| A stray developer-shell `AILANG_TEST_UNLOCK` changes behavior | Low | `t.Setenv` overrides for the test duration and restores after; child only tests file existence, not content. |
| Killing an early-failure child leaves the blocked `sh` orphaned briefly | Low | `t.Cleanup(src.Close())` kills the leader (Windows leader-only); orphaned `sleep` children self-exit within 0.25 s. |
| Anti-vacuity gap: redesigned test silently can't detect batching regressions | Medium | Testing Strategy's anti-vacuity arm (deliberately wrong read mode must fail the test) executed in-sprint. |

## Axiom Compliance

**Canonical reference:** [Design Axioms](/docs/references/axioms)

### Axiom Scoring

| Axiom | Score | Justification |
|---|---|---|
| A1: Determinism | +1 | Removes wall-clock/OS-startup nondeterminism from a CI verdict; delivery-before-completion becomes a structural assertion true by construction on every OS, every run. |
| A2: Replayability | 0 | No trace/replay surface changes. |
| A3: Effect Legibility | 0 | No effect annotations touched (test-only). |
| A4: Explicit Authority | 0 | No capability changes; the `Process`/`Stream` gating tests are untouched. |
| A5: Bounded Verification | +1 | Every wait in the redesigned tests is explicitly bounded; the property is locally decidable on all three CI OSes. |
| A6: Safe Concurrency | 0 | No concurrency changes (the P1b check is race-free because the child cannot exit before unlock). |
| A7: Machines First | +1 | Green/red becomes decidable without a latency judgment call; failure messages state which property broke instead of a millisecond delta. |
| A8: Minimal Syntax | 0 | No syntax changes. |
| A9: Cost Visibility | 0 | No resource accounting changes. |
| A10: Composability | +1 | `startBlockedEchoSource` is a reusable pattern for any future "delivered before completion" test of an EventSource. |
| A11: Structured Failure | +1 | Failures name the violated property (deferred-to-fill/EOF, completed-before-unlock, order, exit, stall) — all bounded. |
| A12: System Boundary | 0 | No boundary changes. |

**Net Score: +5** ✅ Proceed to implementation

### Hard Violation Check

- [x] A1: removes nondeterminism (no new nondeterminism introduced).
- [x] A3: no hidden side effects (env var set/restored via `t.Setenv`; temp file auto-cleaned).
- [x] A4: no ambient access granted.
- [x] A7: not optimizing for human convenience over machine decidability — the opposite.

## Verification Log

Every load-bearing claim, checked against named files in this working tree at
`d9919b3884c2a3838169399326a64355aea3a36e`. CI-run facts are quoted from the tasking
directive (the run/job URLs it names); everything else was verified locally.

| # | Claim | Evidence | Result |
|---|---|---|---|
| V1 | Failure signature: 209.6978 ms vs 200 ms ceiling at stream_process_test.go:360, Windows leg of run 50533235099 / job 155924413794; parent 35b3ff20f green; earlier exec-bit incident a different test (PR 2838) | Directive facts + `sed -n '341,362p' internal/effects/stream_process_test.go` (line 360 = the `t.Errorf("first chunk took %v …")`) | Confirmed (directive + line-match) |
| V2 | Failure is timing-only: content assertions precede the elapsed check | stream_process_test.go:356–358 (kind/sourceName/data) before :359–360 (elapsed) | Confirmed by reading |
| V3 | Commit d9919b38 touches nothing in internal/effects | `git diff --name-only 35b3ff20f494…d9919b38…` → 42 files, none under `internal/effects/` (0-hit empty diff for that path) | Confirmed |
| V4 | Measured clock starts before process creation | stream_process_test.go:342 (`start := time.Now()` precedes `NewProcessStreamSource`); spawn path in stream_process.go:104–152 incl. `cmd.Start()` at :144 | Confirmed by reading |
| V5 | Delivery-before-completion held: 209.6978 ms < child's 250 ms sleep | 209.6978 (V1) vs `sleep 0.25` in the child command (stream_process_test.go:343) | Confirmed (arithmetic on cited values) |
| V6 | readAvailable delivers per pipe-Read without fill/EOF gating; batching mode is distinct | stream_process.go:186–190 (`n, err = ps.stdout.Read(buf)`) vs :191–193 (`io.ReadFull`, readFixedChunk); event send :195–198 | Confirmed by reading |
| V7 | Sibling test has identical vulnerable shape and was green in the failing run | stream_process_test.go:275–314 (same command at :277, same ceiling at :293); only the stream variant reported failing by the directive | Confirmed (directive names a single failing test) |
| V8 | Ceiling-vs-guard-window shape exists elsewhere but not spawn-coupled | `grep -n elapsed …`: net_with_test.go:71–81 (in-process httptest clock, 80 ms timeout vs 300 ms ceiling), clock_test.go:117–121 (lower-bound, direction-safe) | Confirmed by reading; out of scope (Non-Goals) |
| V9 | Env inheritance chain: t.Setenv reaches the child | stream_process.go has **no** `cmd.Env` assignment (grep 0-hit); runlife child.go:77–83 rebuilds env from `StripEnvironment(os.Environ())`; StripEnvironment (child.go:86–96) strips only `AILANG_INTERNAL_RUN_LIFETIME` (protocol.go:15); proctree.go:28–35 touches group/cancel/WaitDelay only | Confirmed by reading (negative-existence rows verified by grep) |
| V10 | sh.exe + `echo` + fractional `sleep` work on windows-latest | The failing run itself reached the elapsed assertion (child script executed); test-windows job runs `go test ./...` on windows-latest (ci.yml:729–743). **Not evidenced**: `while [ ! -f ]` on windows-latest — hence Phase 0 smoke before old assertions are deleted | Partially confirmed; gap covered by Phase 0 |
| V11 | No `t.Parallel()` in the file (t.Setenv precondition) | `grep -n "t.Parallel" internal/effects/stream_process_test.go` → 0 hits | Confirmed |
| V12 | t.Setenv precedent exists in effects tests | clock_test.go, context_test.go, env_test.go, process_confined_test.go, process_exec_with_test.go all use it | Confirmed by grep |
| V13 | No AILANG-language claims in this doc | The change is Go-test-only; no construct assertion made, so the `ailang check` hard gate has no language claim to verify. No Go toolchain was available in this design session (no local `go build`); the code sketch is therefore design-level and Phase 0/1 compile+smoke are mandatory before merge | Stated as limitation |
| V14 | A test-only change needs the Conflict Surface section | Skill rule: `internal/effects/` touched (test harness) → section included above | Confirmed (procedural) |

## References

- **CI failure**: GitHub Actions run 50533235099, job 155924413794 (`test-windows` leg), dev `d9919b38`; parent `35b3ff20f` green.
- **Prior distinct Windows incident**: [m-windows-exec-bit-assertion.md](../v1_1_0/m-windows-exec-bit-assertion.md) (PR 2838) — different test, different mechanism, listed to prevent mis-triage as recurrence.
- **Guarded implementation**: `internal/effects/stream_process.go` (NewProcessStreamSource :75, readAvailable loop :186–198, waitLoop ordering).
- **CI job definition**: `.github/workflows/ci.yml:729+` (`test-windows`, windows-latest).
- **Axiom reference**: [Design Axioms](/docs/references/axioms)

## Future Work

- Option B (sleep 2 / ceiling 1 s) remains documented as the fallback if Phase 0 exposes an MSYS quirk in the handshake.
- If `net_with_test.go:80`'s same-shape ceiling ever flakes, apply the same structural-first review (in-process clock gives it ~3.75× headroom today; no action warranted).
- The `startBlockedEchoSource` pattern can be extracted if a second future EventSource test needs blocked-children semantics.
