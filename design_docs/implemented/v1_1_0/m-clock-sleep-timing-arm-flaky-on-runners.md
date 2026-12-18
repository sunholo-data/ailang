# M-Clock-Sleep-Timing-Arm-Flaky-On-Runners: A Real-Sleep Test That Separates Runtime Delay Regressions From Runner Scheduling

**Status**: Implemented
**Target**: v1.1.0
**Priority**: P1 — Medium (`Build macos-latest` is a required release-gate context; every red is a human decision or a silent re-run)
**Estimated**: ~0.5 day (one test file, mutation drill, CI evidence window)
**Dependencies**: None hard. Contextual: [m-e3-test-time-effect-substitutes](m-e3-test-time-effect-substitutes.md) (distinct — see "Relationship to the E3 doc" under Non-Goals), [m-effect-clock-net-fs-modes](m-effect-clock-net-fs-modes.md) (owns the Clock mode taxonomy this test exercises).

## Axiom Compliance

**Canonical reference:** [Design Axioms](/docs/references/axioms)

### Axiom Scoring

| Axiom | Score | Justification |
|-------|-------|---------------|
| A1: Determinism | +1 | Removes the last nondeterministic input from the Clock real-mode test: after this change, every assertion in `clock_test.go` is either a documented runtime contract ("at least the duration d") or a statistic empirically noise-free under 3× CPU oversubscription. The flake rate of the current per-sample ceiling is measured, not guessed: 0.88–1.25% per assertion under contention. |
| A2: Replayability | 0 | Traces, effects and annotations unchanged — test-file only. |
| A3: Effect Legibility | 0 | No signature, annotation or trace changes. |
| A4: Explicit Authority | 0 | No capability changes. (The redesign makes an *accidental* authority state — a leaked `AILANG_SEED` silently flipping a real-mode test to virtual mode — fail loudly instead of passing silently, which is A4-spirited but scores 0 as no language surface moves.) |
| A5: Bounded Verification | +1 | The no-early-return guarantee becomes locally, deterministically verifiable, and the regression classes the ceiling exists for get provable killers (mutation drill, §Testing Strategy) — today the ceiling has no killer that a shared runner cannot also produce. |
| A6: Safe Concurrency | 0 | No concurrency changes. (The redesign deliberately does NOT introduce `t.Parallel` — see Conflict Surface.) |
| A7: Machines First | +1 | `Build macos-latest` is one of the per-OS contexts the release gate reads (D-68). A machine coordinator (or an agent triaging a red) cannot distinguish a timing flake from a real regression today; after this change, a red on this test means a genuine `clockSleep` regression by construction. Trustworthy gates are a machine-first property. |
| A8: Minimal Syntax | +1 | Zero language surface; test file only. |
| A9: Cost Visibility | 0 | Test runtime grows ~100ms → ~1.0–1.1s; charged to the package budget visibly and documented here. |
| A10: Composability | +1 | Reuses the existing `internal/testutil.HangGuardContext` rather than inventing new timeout machinery; the derived-ratio guard pattern is the one already landed in `internal/coordinator/watcher_test.go` (iter-318), so the two compose into one house idiom. |
| A11: Structured Failure | +1 | A unit-conversion regression (`ms`→`s`) currently consumes up to the 900s package `-timeout` and reads as a hang with no message naming the cause; the hang-guard arm fails loudly in ≈2s naming the test and the likely regression class. |
| A12: System Boundary | 0 | No boundary changes. |

**Net Score: +6** → **Decision: Proceed**

### Hard Violation Check

- [x] A1 (Determinism): No implicit nondeterminism introduced — the opposite: the current test's only nondeterministic assertion is removed.
- [x] A3 (Effects): No hidden side effects.
- [x] A4 (Authority): No ambient access granted; one silent mode-fallthrough is made loud.
- [x] A7 (Machines First): Not optimizing for human convenience — the assertions become decidable by machines.

### Decision Thresholds

| Net Score | Decision |
|-----------|----------|
| ≥ +2 | ✅ Proceed to implementation |
| 0 to +1 | ⚠️ Needs stronger justification |
| < 0 | ❌ Reject or redesign |
| Any −1 on A1/A3/A4/A7 | ❌ Automatic rejection |

## Problem Statement

**Incident (triage 97).** At dev `0113d79f889416da63e17632486b28dd2036a4a6`, the *Build and Release* workflow failed its `Run tests` step on a `Build macos-latest` leg: `TestClockSleep_RealDelay` measured a 100ms `Clock.sleep` request at **212ms against a 150ms ceiling** ([`internal/effects/clock_test.go:86-87`](../../../internal/effects/clock_test.go)) — `t.Errorf("clockSleep took too long: %dms", elapsed)`. Eight subsequent workflow steps were skipped (build, artifact, upload, post-steps — API-verified, Verification Log V2). The scheduler and runtime causes were unresolved at triage.

**Current State (all environment facts first-party from the public GitHub API, V2–V4):**

1. **The assertion that flaked is an absolute ceiling with a 1.5× margin over the request.** `TestClockSleep_RealDelay` sleeps 100ms in production mode and asserts `elapsed` (a) `>= 100` (no-early-return) and (b) `<= 150` ("Allow 50ms variance for OS scheduling", `clock_test.go:84`). The second assertion is exactly the shape the v1 mission calls **rule 3m**: *"a wall-clock bound calibrated on the machine it was written on"* — 50ms of headroom on a sleep the Go runtime only promises to *at least* fulfill.
2. **The environment, not the diff, moved the outcome.** On the failing SHA, the *sibling* macOS leg — same `runs-on: macos-latest`, same runner image, same architecture, byte-identical suite (GOARCH differs only at the build step) — **passed** the same `go test ./...`, while the failing leg ran 24m32s against the sibling's 23m00s. On the parent commit `9274efa4c`, *both* macOS legs passed. The triage also reports ten local repetitions green (triage-attested, not first-party). The failing commit is a feature wave (stdlib process/stream/crypto) that plausibly *added test-suite load*, shifting the machine's scheduling profile — which is the honest mechanism this design must tolerate, not diagnose away: *"my change did not cause it" is supported and "my change did not shift the margin" is not* (mission doctrine, iter-318).
3. **This is chronic, not one bad coin flip.** 11 of the last 40 `dev` runs of *Build and Release* concluded `failure`; **every one of the 11 failed legs is macOS or Windows** (8 macOS legs, 8 Windows legs across those runs; ubuntu-latest never red). The mission log already records the standing exposure: **51** `_test.go` files under `internal/`+`cmd/` carry a hardcoded `N * time.Millisecond` bound, and **zero** vary `GOMAXPROCS`.
4. **A red on this leg is expensive.** Since D-68, the release gate requires `build.yml`'s per-OS jobs — a flaky macOS leg blocks a release until re-run. And per the mission's launchd-row doctrine: *"an amber that everyone learns to re-run is how a required one eventually gets waved through."*

**Impact:** every flake of this test costs either a human decision or an unearned re-run; worse, the current assertion cannot distinguish *a genuine `clockSleep` delay regression* (which the ceiling exists to catch) from *runner scheduling* (which it cannot), so a real red on it is untriageable — the incident had to be escalated to design because no reading of the failure distinguishes the two.

## Goals

**Primary Goal:** Redesign the real-delay test so that **a red means a genuine `clockSleep` runtime regression by construction**: the no-early-return guarantee stays strictly asserted, and the upper bound separates runtime delay bugs from runner scheduling noise.

**Success Metrics:**
- The upper-bound arm's false-positive rate under CI-representative contention is **measured 0/80 windows** (vs 0.88–1.25% per assertion today) — see Evidence, E3–E4.
- Multiplicative delay regressions > 1.5× are caught **deterministically** (all samples shift; the min statistic cannot miss them) — proven by mutation drill.
- The no-early-return arm keeps the strict lower bound `elapsed >= request` with **no tolerance added**.
- Test runtime ≤ ~1.1s (10 × 100ms samples + overhead), charged visibly against the 900s package budget.
- Zero reds on this test across the next 25 `dev` runs of the macOS legs (CI evidence window, the `m-debugcacheforms` AC6 house precedent — a single green is not evidence).

## High-Impact Decisions

| Decision | Why High Impact | Chosen By | Deadline | Change Cost |
|----------|-----------------|-----------|----------|-------------|
| D1: Upper bound becomes **min-of-N samples ≤ 1.5×request** instead of per-sample ≤ 1.5×request | This is the entire separation mechanism; N and the statistic are the design | Design (this doc), human approval gate | design | Low (test file) |
| D2: Lower bound stays **strict, per-sample, zero tolerance** (`elapsed >= request`) | Weakens nothing of the guarantee; tolerance would silently absorb early-return bugs | Design (this doc) | design | None |
| D3: Ceiling is **not enlarged** (150ms at request=100ms, a ratio not a bigger absolute constant) | Rule 3n: "making a flaky assertion pass more often is the same defect with a longer mean time to discovery"; rule 3m: "never a bigger absolute constant" | Ruled upstream (mission iter-318 doctrine) — binding on this doc | pre-design | None |
| D4: Catastrophic-regression arm reuses `testutil.HangGuardContext` + a per-sample watchdog | Avoids new timeout machinery; gives ×1000-class unit bugs a loud, attributed failure instead of a 900s package hang | Design (this doc) | design | Low |
| D5: Sibling `TestClockVirtualTime_Deterministic` 10ms absolute guard becomes **derived from the stimulus** (`< virtualRequest/2`) | Same class, same file; the current guard is 100 flake windows per test run | Design (this doc) | design | Low |
| D6: `AILANG_SEED` handling moves to `t.Setenv` + a loud mode-degeneracy guard | A leaked seed silently flips later tests to virtual mode; today that produces a *misleading* "returned too early" failure | Design (this doc) | design | Low |
| D7: Policy enforcement (lint/gate for bare sub-second wall-clock ceilings) is **deferred** | The audit table ships with this doc; enforcement tooling needs its own non-vacuity design | Deferred to follow-up | post-design | n/a |

## Solution Design

### Overview

The redesign is a change of **statistic**, not of bound. The Go timer contract is strictly one-sided — `time.Sleep`/`time.After` fire **at least** `d` late, never early (E2, verified from the Go source) — so runner scheduling noise is strictly *additive and positive*. That asymmetry is the free lunch: the **minimum over N samples** of an `elapsed` measurement converges to the true sleep duration as noise grows, because noise can only raise samples, and the min discards raised samples. A *multiplicative* runtime delay regression (unit conversion, retry loop, duration arithmetic) shifts **every** sample, so no min can hide it.

Three arms replace the two assertions, plus one instrument guard:

| Arm | Assertion | What it detects | Determinism status |
|---|---|---|---|
| 1. No-early-return (lower bound) | **every** sample `elapsed >= request` | early return, no sleep, faster-unit bugs (ms→µs) | Strict — documented Go contract; a red is a real regression (or a Go bug worth surfacing, never absorbing) |
| 2. Delay-regression (upper bound) | **min(samples) <= request × 3/2** | multiplicative delay > 1.5× | Empirically noise-free under 3× oversubscription (0/80 windows, E4); noise is one-sided and min-annihilated |
| 3. Hang guard (watchdog) | each sample completes within `HangGuardContext(t, max(10×request, 2s))` | catastrophic regressions (ms→s: 100s) | Fails in ≈2s with the test name and a message naming the likely unit bug, instead of consuming the 900s package budget |
| 4. Instrument guard | `ctx.Env.Seed == 0` before sampling | the real-mode test accidentally running in virtual mode (leaked `AILANG_SEED`) | Loud floor, house style (mission: "give a degenerate stimulus a loud floor so it reports instrument failure rather than passing quietly") |

Arm 2's ceiling **stays 150ms for a 100ms request** — the same number, now applied to a statistic the runner cannot perturb. This is the rule-3m remedy ("derive the bound from the stimulus measured in-test") in its strongest form: the *stimulus samples themselves* are the measurement, and the bound is a **ratio** (`request × 3/2`), true by construction on any machine — the `readTimeout := hold / 20` idiom the launchd row cites, applied to minima.

### The redesign, concretely (design, not implementation)

`TestClockSleep_RealDelay` becomes (pseudocode with the real names; final form is executor latitude, §Deferred):

```go
func TestClockSleep_RealDelay(t *testing.T) {
	ctx := NewEffContext([]string{})
	ctx.Grant(NewCapability("Clock"))

	// Arm 4: this is the PRODUCTION-mode arm. A leaked AILANG_SEED (see
	// Conflict Surface C1) would silently switch clockSleep to virtual time and
	// every assertion below would misreport. Fail loudly instead.
	if ctx.Env.Seed != 0 {
		t.Fatalf("instrument failure: AILANG_SEED is set (%d): the real-delay arm requires production mode", ctx.Env.Seed)
	}

	const (
		request  = 100 * time.Millisecond
		samples  = 10
		minCeil  = request * 3 / 2   // 150ms — the historical bound, a ratio
		watchdog = max(10*request, 2*time.Second)
	)

	min := time.Duration(1 << 62) // +inf-ish
	for i := 0; i < samples; i++ {
		// Arm 3: EACH sample gets its own house hang guard, so a unit regression
		// (ms→s) fails loudly in ≈2s instead of consuming the 900s package budget.
		// The stray sleeping goroutine outlives the guard fire by design: it holds
		// no shared state and the test binary does not wait for it.
		guard, cancel := testutil.HangGuardContext(t, watchdog)
		start := time.Now()
		done := make(chan struct{}, 1)
		go func() { _, _ = clockSleep(ctx, []eval.Value{&eval.IntValue{Value: 100}}); close(done) }()
		select {
		case <-done:
			cancel()
			elapsed := time.Since(start)
			if elapsed < request {                                  // Arm 1, per-sample, STRICT
				t.Errorf("clockSleep returned early: %v < %v (sample %d) — documented Go contract is 'at least d'", elapsed, request, i)
			}
			if elapsed < min {
				min = elapsed
			}
		case <-guard.Done():                                        // Arm 3
			t.Fatalf("clockSleep sample %d exceeded the %v hang guard — likely unit regression (ms→s) or hang", i, watchdog)
		}
	}
	if min > minCeil {                                              // Arm 2, on the min
		t.Errorf("clockSleep consistently delayed: min over %d samples %v > %v — all samples overshot, this is not scheduling noise", samples, min, minCeil)
	}
}
```

Notes binding the executor:
- Measure `elapsed` as a `time.Duration` (monotonic, ns precision), **not** `.Milliseconds()` — the current code truncates (150.9ms reads as 150 and passes); Arm 1 must compare durations, not truncated ints.
- The watchdog goroutine may outlive the test if the hang-guard fires (the sleep keeps running in the background). That is harmless and expected: it holds no shared state, and the test binary does not wait for stray goroutines. Document this in a comment so a future reader does not "fix" it.
- `samples = 10` costs ~1.0s wall time. The choice is justified by E4 (min-of-10 was the measured statistic; 0/80 windows over the ceiling under contention, max-of-mins 100.1ms) — do not tune N down without re-running that experiment.
- Do **not** add `t.Parallel` to this file (Conflict Surface, C2).

### Sibling fix in the same file (D5, same class, same sprint)

`TestClockVirtualTime_Deterministic` asserts `elapsed > 10`ms (clock_test.go:126) — an absolute rule-3m guard — and runs that flake window **100 times** per test invocation, each window needing < 11ms of goroutine descheduling to redden the suite. The derived-bound fix: the guard proves the sleep is *virtual*, so derive it from the virtual request itself:

```go
// Verify no real time elapsed (virtual sleep is instant). The bound is
// derived from the stimulus: a REAL 500ms sleep would take ~500ms, so
// half the request separates virtual from real on any machine by
// construction. Never an absolute constant (rule 3m).
if elapsed >= time.Duration(500)*time.Millisecond/2 {
    t.Errorf("run %d: virtual sleep took real time: %v", run, elapsed)
}
```

The same `t.Fatalf` calls between `os.Setenv("AILANG_SEED", "42")` (clock_test.go:100) and `os.Unsetenv` (clock_test.go:142) leak the seed to every later test in the package on any mid-test failure — the exact hazard Arm 4 guards against in the real-delay test. Replace the manual setenv/unsetenv pair with **`t.Setenv("AILANG_SEED", "42")`**, which restores the environment even on `t.Fatalf`/`runtime.Goexit` (Go 1.17+; CI pins Go 1.26.12, V9).

### Evidence for the timing criterion

This section is the load-bearing justification for the per-arm criteria. Every item states where it came from.

**E1 — The incident (env, not diff).** At `0113d79f`, `Build macos-latest` leg `153751964663` failed step 9 (`Run tests`) with `TestClockSleep_RealDelay`: 212ms measured vs 150ms ceiling, +112ms overshoot on a 100ms request. The sibling macOS leg `153751964664` passed the byte-identical suite on the same runner image/arch (GOARCH applies only to the later build step); ubuntu and windows legs passed. On parent `9274efa4c`, both macOS legs passed (run `49883187409`, jobs `153724039134`, `153724039216`). Attribution per the mission's divergence-control doctrine: outcome moved with the environment on a near-constant tree — the variable is the environment (runner scheduling under the heavier post-Wave-2 suite), not the clock semantics. *(First-party: GitHub Actions jobs API, V2–V3.)*

**E2 — The runtime contract is one-sided.** Go's documented contract for `time.Sleep`: *"Sleep pauses the current goroutine for **at least** the duration d"* (go.dev/src/time/sleep.go, fetched live at design time, V5); `time.After` is equivalent to `NewTimer(d).C`, and `NewTimer` fires "*after at least duration d*". **No upper bound is documented or intended** — so a per-sample upper-bound assertion measures the runner, not the runtime. This grounds two design choices: (a) Arm 1 is a *deterministic* assertion — a violation is a genuine regression; (b) any per-sample upper bound at the noise scale is untestable *in principle* on shared runners, and only the one-sided noise (timers fire late, never early) makes a noise-robust upper statistic possible at all.

**E3 — The noise scale, measured.** A timer-overshoot experiment on the design machine (Linux shared VM; `time.sleep(0.1)` ×800 per condition; 4 sleeping processes in parallel — the no-Go-toolchain analog of a 4-vCPU runner running the package — under 3× CPU oversubscription to model `go test ./...` saturating a small runner):
- **Idle:** mean 100.1ms, p95 100.1ms, p99 100.4ms, **max 111.9ms**, 0/800 over 150ms.
- **Contended:** mean 101.3ms, p99 **170.1ms**, **max 179.1ms**, **10/800 (1.25%) over 150ms** in run 1; 7/800 (0.88%), max 174.7ms in run 2.
So a 150ms per-sample ceiling flakes at ~1% per assertion *on a Linux VM with modest load* — the macOS incident's 212ms (+112ms) is the same tail on a noisier platform (GitHub macOS runners are time-sliced with host neighbours the test cannot observe). One in ~100 executions red — and this arm runs twice per push (two macOS legs), on every push.

**E4 — The min statistic annihilates the noise.** Same experiment, sliding windows of 10 samples under the same 3× oversubscription: **0/80 windows have a min > 150ms**; max-of-mins **100.1ms**; median-of-mins 100.1ms — i.e. the minimum sits *at the true duration* despite every window containing tail samples up to 179ms. This is the measured form of the E2 argument: additive one-sided noise is discarded by the min; only a systematic shift (a runtime delay regression, which multiplies the request for *every* sample) can raise the min.

**E5 — Regression classes the ceiling exists for are all ≥1.5× multiplicative.** `clockSleep`'s production path is one line — `<-time.After(time.Duration(ms.Value) * time.Millisecond)` (clock.go, V6). The plausible delay regressions: wrong unit (ms→s: ×1000), doubled/retried sleep (×2), duration arithmetic (×N). All shift every sample; all are caught by Arm 2's min-of-10 at the unchanged 150ms ceiling (anything strictly above 1.5× detected; ×1000 additionally trips Arm 3 in ≈2s instead of 100s). Faster-unit bugs (ms→µs: ×0.001) and no-sleep bugs return early and trip Arm 1's strict lower bound.

**E6 — The house precedents chose these exact criteria before, and CI enforced the lesson.** The landed `m-message-watcher-windows-wallclock-flake` fix (iter-318, PR #1015) — the repo's canonical 3m remedy — measures the scheduling latency in-test and derives the budget as `max(20 × measured latency, 10 × pollInterval)`, with the derivation only ever **raising** the historical bound. Its round-2 failure is binding on this design too: the degeneracy guard first shipped as `latency outside (0, 1s)` and **CI reddened it deterministically on coarse-clock Windows** (a sub-tick interval reads back as exactly `0s`); round 3 narrowed the predicate to `latency < 0`. This design's guards follow that shape: Arm 4 rejects `Seed != 0` (never a range a coarse clock could trip), and no zero-reading hazard exists at 100ms scale (E2's contract makes `elapsed < 100ms` a *real violation*, not an instrument artifact — a 100ms timer cannot read back below 100ms given the at-least contract and monotonic measurement in the same time domain).

**E7 — The repo's own margins table says 1.5×/50ms is the outlier.** Audit of every wall-clock upper-bound assertion found in `internal/` (V7), with margins:

| Site | Waits for | Ceiling | Margin | Class |
|---|---|---|---|---|
| `internal/effects/clock_test.go:86` (**this incident**) | 100ms sleep | 150ms | 1.5× (+50ms) | **flake, fix in this doc** |
| `internal/effects/clock_test.go:126` | 0 (virtual sleep) | 10ms ×100 reps | absolute | **flake, fix in this doc** |
| `internal/effects/net_with_test.go:80,120,287` | 80–120ms timeouts | 300–320ms | 2.5–3.75× (+180–220ms) | tail-risk, defer (D7) |
| `internal/riggate/gate_test.go:170` | local HTTP refusal | 100ms | absolute | rule-3m shape, defer (D7) |
| `internal/mission/iteration/runtime_stage_boundary_test.go:100` | 2s deadline | 3.5s | 1.75× (+1.5s) | slack ≫ observed tail, OK |
| `internal/mission/iteration/artifacts_test.go:244` | bound variable | in-test derived | derived | house pattern, OK |
| `internal/smt/solver_timeout_test.go:50,80` | 1–2s timeouts | 8–10s | 5–10× | OK |
| `internal/pkg/publish_validator_test.go:131,202` | 0.5–1s smoke | 5s | 5–10× | OK |
| `internal/testutil/subproc_test.go:36` | 2s cap | 10s | 5× | OK |
| `internal/coordinator/watcher_test.go:170` | — | in-test derived | derived | landed precedent (E6) |

Every sibling either derives its bound in-test or carries ≥3.5× / ≥220ms of slack. The incident ceiling is the only sub-second 1.5× absolute bound in the repo — it was the most fragile assertion in the codebase before it flaked.

**E8 — Frequency is consistent with the experiment, not with a runtime bug.** 11/40 recent `dev` runs of *Build and Release* failed, every failed leg macOS or Windows (V4). A ~1%-per-execution timing assertion running twice per push on the noisiest legs is *expected* to redden dev regularly. A genuine `clockSleep` regression would have failed all 4 legs and all ten local repetitions (triage) — it failed exactly one leg once.

### Separation analysis (what each cause does to each arm)

| Cause | Effect on samples | Arm 1 (per-sample ≥ req) | Arm 2 (min ≤ 1.5×) | Arm 3 (watchdog) |
|---|---|---|---|---|
| Runner scheduling noise (additive, one-sided, tail) | a few samples +50–120ms; min unaffected | green | **green (E4)** | green |
| ×1000 slower unit bug (ms→s) | every sample 100s | green (blocks) | — | **red in ≈2s, named** |
| ×2 slower bug (retry/doubled) | every sample 200ms | green | **red (min=200ms)** | green || Early return / no sleep / ms→µs | every sample ~0ms | **red, strict** | green | green |
| Leaked `AILANG_SEED` (virtual mode) | every sample ~0ms | would red misleadingly → | Arm 4 fires **first, named** | — |

**Documented residual (accepted):** an *additive* delay regression under +50ms (e.g. a hypothetical fixed `+20ms` bug) is undetectable by any single-machine wall-clock measurement — it is below the measured runner noise floor (+112ms observed in the incident). No wall-clock design can catch it; it is excluded by the lower bound's complement only in the early-return direction. The duration *arithmetic* (how many ms the runtime was asked to sleep) is covered deterministically in virtual mode, where `TestClockVirtualTime_Deterministic` already asserts `sleep(500)` advances virtual time by exactly 500 — the residual is only the physical behaviour of the production-mode sleep, whose plausible failure modes are all multiplicative (E5).

## Examples

**Before (today, `clock_test.go:69-90`):** one sample; the ceiling asserts against the runner's tail.
```go
start := time.Now()
_, err := clockSleep(ctx, []eval.Value{&eval.IntValue{Value: 100}})
elapsed := time.Since(start).Milliseconds()
if elapsed < 100 { t.Errorf("clockSleep returned too early: %dms", elapsed) }
// Allow 50ms variance for OS scheduling
if elapsed > 150 { t.Errorf("clockSleep took too long: %dms", elapsed) }
// macOS runner, 2026-12-16: elapsed = 212 → suite red, release gate blocked, no attribution possible.
```

**After (design):** the same two guarantees, but the ceiling is asserted on a statistic the runner cannot perturb, the guarantee stays strict, and every failure mode has a name. See §Solution Design for the sketch; the failure messages are the deliverable: a red now reads "consistently delayed: min over 10 samples 200ms > 150ms — all samples overshot, this is not scheduling noise" (a real regression) or "sample exceeded the 2s hang guard — likely unit regression" (a real hang) instead of an unattributable 212.

## Success Criteria

- [ ] `TestClockSleep_RealDelay` redesigned per §Solution Design: strict per-sample lower bound, min-of-10 ceiling at `request × 3/2`, `HangGuardContext` watchdog, `Seed == 0` instrument guard.
- [ ] No ceiling constant was enlarged (rule 3n compliance: 150ms stays 150ms).
- [ ] `TestClockVirtualTime_Deterministic`: 10ms absolute guard replaced by `virtualRequest/2` derived bound; `os.Setenv`/`os.Unsetenv` pair replaced by `t.Setenv`.
- [ ] Mutation drill (§Testing Strategy) proves each arm is the sole killer of its regression class, with byte-identical restoration after each mutant (house rule 3n).
- [ ] `go test ./internal/effects` green locally, repeatedly (≥10 consecutive runs, the triage baseline), and under a CPU-oversubscription condition chosen by the executor (e.g. background spinners); document the condition used.
- [ ] Whole-suite: `go test ./internal/effects` wall-time growth recorded (expected ≈ +0.9s).
- [ ] Docs: this doc moves to implemented/ per skill flow when the CI evidence window closes.
- [ ] CI evidence window: zero reds on `TestClockSleep_RealDelay` across the next 25 `dev` runs of the macOS legs; a single green is not evidence (house precedent, `m-debugcacheforms` AC6).
- [ ] All tests passing; `make fmt` and `make lint` clean.

## Testing Strategy

The deliverable *is* a test; its own verification has three legs:

1. **Mutation drill (non-vacuity, rule 3n — anchored to the diff).** Temporarily land each mutant, assert the red, restore byte-identical:
   - **MUT-1 (fast-unit):** `time.Duration(ms.Value) * time.Millisecond` → `* time.Microsecond` → Arm 1 must be the sole killer ("returned early").
   - **MUT-2 (double sleep):** `time.After(...)` twice sequentially (or `ms.Value*2`) → Arm 2 must be the sole killer (min ≈ 200ms > 150ms) — this mutant is the *separation proof*: today's test cannot distinguish it from the 212ms incident; the redesign fails it deterministically while E4's noise passes.
   - **MUT-3 (slow-unit):** `* time.Second` → Arm 3 must be the sole killer and must fire in ≈2s with the hang-guard message (not a 900s package timeout).
   - **MUT-4 (mode leak):** set `AILANG_SEED` in the test process before `NewEffContext` → Arm 4 must fire with the instrument-failure message before any sleep runs.
2. **Contention replay.** Rerun the package (≥3 times) under deliberate CPU oversubscription (the executor picks and documents the mechanism — background spinners or `-p` oversubscription). Expected: all green. Any red is evidence the criterion needs re-deriving — do not proceed to evidence window with one.
3. **CI evidence window.** The 25-run zero-red window on the macOS legs (the `m-debugcacheforms` AC6 house precedent — see Related Documents). This is the only arm that tests on real macOS runners; it is tracked to closure by the sprint-evaluator, not by this sprint.

## Deferred Decisions

Executor latitude (bounded by the Evidence section — re-derive, don't guess):
- Exact watchdog wiring: the pseudocode's `select` shape may be simplified (e.g. `done` channel + `time.After(watchdog)`) as long as the hang guard reuses `testutil.HangGuard`'s deadline arithmetic (`HangGuardContext`) and fires within ~2s on a stuck sample.
- Sample loop may be extracted into a local helper; the failure-message wording is latitude *except* the required elements: which arm fired, the measured value, and the bound.
- Whether Arm 1 reports the offending sample index and value per-sample or aggregates: latitude; strictness is not.
- The contention-replay mechanism in the drill: latitude; must be documented in the sprint report.

Explicitly deferred beyond this sprint (D7, for follow-up rows, not this doc's sprint):
- Policy enforcement tooling (a gatelint-style check on bare sub-second absolute wall-clock ceilings in `internal/**/*_test.go`), fed by the E7 audit table.
- The three at-risk siblings in `net_with_test.go` (two 300ms ceilings, one 320ms, at +180–220ms slack — above the incident's +112ms but below a 2×-tail) and `riggate/gate_test.go:170`'s absolute 100ms.
- `TestClockNow_RealTime`'s ±2ms wall-vs-monotonic tolerance: audit-row'd and left as-is — its flake window is an NTP step >2ms inside a microsecond-scale interval, far below the class's measured risk; widening it would weaken a guard that is currently doing its job.
- GOMAXPROCS variation for timing-sensitive tests (mission: "zero test files anywhere vary GOMAXPROCS").

## Non-Goals

- **No production change.** `internal/effects/clock.go` is untouched. This is a test-design doc; the runtime's semantics (both documented modes, the one-line production sleep) are inputs, not outputs.
- **No ceiling enlargement, anywhere.** Rule 3n: the fix is the statistic, not the number.
- **No `.ail`-level substitutes.** Host-level FS/Clock/Net stand-ins are [m-e3-test-time-effect-substitutes](m-e3-test-time-effect-substitutes.md) — that doc substitutes the effects *AILANG programs* see; this doc tests the *production-mode Go implementation* that no substitute can cover (a substitute by definition never exercises the real sleep). The two compose: E3 narrows what must touch the real host; this doc makes the one mandatory real-host touch testable. No overlap.
- **No fix for the other 51 files.** The E7 audit table ships as data; enforcement and the sibling fixes are follow-ups (D7), not a scope grab.
- **No CI retry automation** (retrying a flaky red is the "waved through" failure mode the mission warns about).

## Timeline

**Single sprint, ~4 hours:**
- Redesign `TestClockSleep_RealDelay` (1.5h)
- Sibling fix: virtual-time guard + `t.Setenv` (0.5h)
- Mutation drill MUT-1..4 with byte-identical restorations (1h)
- Contention replay + wall-time measurement + sprint report (1h)

**Post-sprint (evaluator-tracked, not executor):** 25-run CI evidence window on macOS legs (~25 dev pushes; closes the milestone or reopens the design).

## Risks & Mitigations

| Risk | Impact | Mitigation |
|------|--------|------------|
| min-of-10 still flakes on an extreme runner stall (all 10 samples delayed >50ms) | Low | Requires ~10 independent +50ms stalls in ~1s; the incident's *single* 212ms sample is the worst observed on real macOS. If it ever fires, the message ("all samples overshot") correctly routes to a runner-infra investigation, not a runtime one — the failure is *attributable* even in the worst case. |
| ×2 regression needs all 10 samples over 150ms — a *partially* flaky ×2 bug (alternating 200ms/140ms) could hide | Low | Not a plausible clockSleep implementation (one deterministic line, V6); documented residual (Separation analysis). Arm 3 still bounds the catastrophic end.
| Test wall time grows ~0.9s; under the 900s package budget this is noise, but two macOS legs pay it per push | Low | Accepted, visible (A9); 10 samples was chosen against the measured statistic, and the doc forbids tuning N without re-running E3/E4. |
| Stray watchdog goroutine outlives a hung sample (up to `2×request`+ overhead of real sleep) | Low | Documented in-code as expected; no shared state; test binary does not wait for goroutines. |
| `t.Setenv` panics if the test ever goes parallel | Low | Conflict Surface C2 forbids `t.Parallel` in this file; the constraint is stated in the doc and checkable in review. |
| macOS-only noise untestable pre-merge (CI is the only macOS we have) | Medium | The CI evidence window is the acceptance arm; the design is derived from platform-independent properties (E2) plus the Linux contended analog (E3/E4). |

## Conflict Surface

*(Required: this change touches `internal/effects/`. For a test-only change the surface is the assertion positions and the shared process state the tests occupy, not syntax.)*

**Positions touched:** the wall-clock assertion sites in `clock_test.go` — `:81-87` (RealDelay lower/upper bounds), `:126` (virtual-instant guard), `:100/:142` (seed env pair) — and *indirectly* every later test in the package via the seed env var.

**What else lives in these positions:**
1. **C1 — the `AILANG_SEED` process-global.** `NewEffContext` → `loadEffEnv()` (context.go:578) reads `config.Seed()` → `os.Getenv("AILANG_SEED")` at construction time. The current `os.Setenv`(clock_test.go:100)/`os.Unsetenv`(:142) pair **leaks the seed on any `t.Fatalf` between them** (Fatalf → FailNow → Goexit skips the unset), silently switching every *later* `NewEffContext` in the package to virtual mode. Today that latent leak would make `TestClockSleep_RealDelay` fail the *lower* bound with a misleading "returned too early" message. The design's Arm 4 (loud mode guard) plus `t.Setenv` (auto-restore on Goexit) close the hazard from both ends.
2. **C2 — no `t.Parallel` in this file, ever.** Verified: zero `t.Parallel` in `internal/effects/*_test.go` (V8). The seed env var is process-global; a parallel test constructing a context mid-window would race the mode flip. The redesign keeps the file sequential; `t.Setenv` also hard-fails on parallel tests, giving the constraint a runtime tripwire.
3. **C3 — `TestClockNow_RealTime` (±2ms) and `TestClockNow_Monotonic` are untouched.** The monotonic test asserts non-decreasing (one-sided, upper-bound-free — already the right shape). The ±2ms tolerance is audit-row'd (Deferred) with rationale, not changed: this sprint's diff stays confined to the two incident-class sites.
4. **C4 — the package's `-timeout 900s` contract (build.yml Run tests, V1).** Arm 3 is what keeps a ×1000 bug from *spending* that budget; the redesign must not add per-sample budgets that would exceed it under any plausible regression (watchdog 2s × 10 samples ≪ 900s).

**What must still work (fixtures/behaviours pinned by existing tests, read at design time):** `TestClockSleep_RealDelay` still exists and still asserts both directions; `TestClockVirtualTime_Deterministic` still runs its 100 iterations and still asserts virtual time advances by exactly 500 and starts at 0; `TestClockSleep_NegativeDuration`, `_NoCapability`, `_WrongArgType`, `_WrongArgCount` are untouched (they assert typed error prefixes — no timing surface); the effects package suite order is unchanged (no new files).

**What deliberately changes:** the upper-bound statistic (per-sample → min-of-N) and the measurement precision (`.Milliseconds()` truncation → `Duration`); the virtual guard's constant (10ms absolute → `request/2` derived); the seed env mechanics (`os.Setenv/Unsetenv` → `t.Setenv`); test runtime (~0.1s → ~1.0s). Nothing outside `clock_test.go`.

## Related Documents

- **[v1-mission.md](../../v1-mission.md)** — the ruling lineage this doc executes: rule 3m (derive the bound from the stimulus; "never a bigger absolute constant"), rule 3n (never enlarge a flaky ceiling; killers, not green runs), the landed `m-message-watcher-windows-wallclock-flake` fix (iter-318 — the canonical 3m remedy and the degeneracy-guard lesson this doc's Arm 4 follows), the queued `m-launchd-probe-timing-arm-flaky-on-runners` row (same class, `readTimeout := hold / 20` idiom), the `m-debugcacheforms-flaky-on-macos-ci` AC6 evidence-window precedent, and D-68 (build.yml per-OS legs are required release-gate contexts — why this red matters).
- **[m-e3-test-time-effect-substitutes](v1_1_0/m-e3-test-time-effect-substitutes.md)** — distinct, complementary (see Non-Goals): host-level stand-ins for `.ail` programs; this doc covers the real-mode production path no stand-in can.
- **[m-effect-clock-net-fs-modes](v1_1_0/m-effect-clock-net-fs-modes.md)** — owns the Clock mode taxonomy (production/deterministic) whose documented behaviour this test pins.
- **[m-message-watcher fix, `internal/coordinator/watcher_test.go`](../../../internal/coordinator/watcher_test.go)** — the landed in-test-derived-bound idiom this design reuses.

## References

- Incident: [Build and Release run 49891079969, job 153751964663](https://github.com/sunholo-data/ailang/actions/runs/49891079969/job/153751964663) (`TestClockSleep_RealDelay`, 212ms vs 150ms, step 9 `Run tests`, 8 steps skipped; sibling macOS leg green at the same SHA).
- Go runtime contract: [`time.sleep` — "at least the duration d"](https://go.dev/src/time/sleep.go) and [`time.Timer` — "after at least duration d"](https://pkg.go.dev/time) (fetched at design time, V5).
- `internal/effects/clock_test.go` (the test under redesign), `internal/effects/clock.go` (the one-line production sleep), `internal/testutil/gate.go` (`HangGuard`/`HangGuardContext`).
- GitHub Actions jobs API (V2–V4): run/job/step facts and the 40-run frequency sweep.
- Local overshoot experiment (V6): method and raw numbers in Evidence E3/E4; re-runnable from this doc's description.

## Verification Log

| # | Claim | Method | Result |
|---|---|---|---|
| V1 | The failing assertion is `clock_test.go:86-87`, ceiling 150ms over a 100ms request, with the comment "Allow 50ms variance for OS scheduling"; lower bound at `:81` | Read the file at HEAD (`0113d79f`) | Confirmed (lines 81, 86-87; comment at line 84) |
| V2 | Failing job facts: leg `153751964663`, step 9 `Run tests` = failure; 8 later steps skipped; sibling macOS leg `153751964664` green; ubuntu/windows green; run on dev at `0113d79f` | `GET /repos/sunholo-data/ailang/actions/runs/49891079969/jobs` (public API, unauthenticated) | Confirmed: 5 jobs parsed; skipped steps 10–15, 28–29 on the failed leg = 8 |
| V3 | Parent `9274efa4c`: both macOS legs green on *Build and Release* | `GET .../commits/9274efa4c` → runs at that SHA → `GET .../runs/49883187409/jobs` | Confirmed: jobs `153724039134`, `153724039216` `success` |
| V4 | 11 of last 40 `dev` *Build and Release* runs concluded `failure`; all failed legs macOS/Windows (never ubuntu) | Workflows API → 40-run list → per-failed-run jobs API (11 calls) | Confirmed: run IDs listed in Problem Statement; 8 macOS + 8 Windows leg failures across 11 runs |
| V5 | Go documents "at least the duration d" for `time.Sleep` and `time.Timer`, with no upper bound | `curl go.dev/src/time/sleep.go`, `curl pkg.go.dev/time`, grep | Confirmed: both wordings present verbatim |
| V6 | `clockSleep` production mode is a single `<-time.After(time.Duration(ms.Value) * time.Millisecond)`; virtual mode returns instantly by advancing `ctx.Clock.virtual` | Read `internal/effects/clock.go` | Confirmed |
| V7 | E7 margins table: every row read from the cited file/line at design time | `sed`/`grep` of each cited test | Confirmed (clock_test, net_with_test ×3 sites, gate_test:170, runtime_stage_boundary_test:100, solver_timeout_test, publish_validator_test, subproc_test, watcher_test) |
| V8 | No `t.Parallel` in any `internal/effects/*_test.go` (conflict-surface premise for sequential ordering) | `grep -rln "t.Parallel" internal/effects/*_test.go` | Confirmed: zero hits |
| V9 | CI Go version supports `t.Setenv` (1.17+) | build.yml `Setup Go` pins `1.26.12` | Confirmed |
| V10 | Negative-existence: no existing min-of-N / timing-statistic helper in `internal/testutil` (the design must not assume one) | `grep "min(\|Min\b" internal/testutil/*.go` excluding tests; only hit is `HangGuard`'s internal `min(cap, remaining)` | Confirmed: no reusable statistic helper; `HangGuard`/`HangGuardContext` exist (gate.go:94-135) and are the reuse point for Arm 3 |
| V11 | `NewEffContext` reads `AILANG_SEED` from the process env at construction (a leaked value flips later tests to virtual mode) | Read `internal/effects/context.go:578-588` → `loadEffEnv` → `config.Seed()` (`internal/config/compiler.go:93`) → `os.Getenv` | Confirmed: mode is decided per-context from process env |
| V12 | `os.Setenv`/`os.Unsetenv` pair in `TestClockVirtualTime_Deterministic` leaks on `t.Fatalf` (five `t.Fatalf` sites lie between the pair) | Read clock_test.go:100-142 | Confirmed: unsets only on the success path |
| V13 | E3/E4 experiment numbers (idle max 111.9ms, 0/800 over 150; contended p99 170.1ms, max 179.1ms, 10/800 then 7/800 over 150; min-of-10: 0/80 windows over 150, max-of-mins 100.1ms) | Python `time.sleep(0.1)` ×800/condition on this machine; 4 sleep processes parallel; 3× CPU oversubscription via spinner processes; `GOMAXPROCS` analog not applicable (no Go toolchain on the design runner — noted as a limit) | Confirmed: raw outputs reproduced in Evidence; method fully described for re-run |
| V14 | "Ten local repetitions passed" (triage-attested) | Triage intake, not re-measured here (no Go toolchain on the design runner) | Attributed, not first-party |
| V15 | House precedents quoted verbatim (rule 3m/3n wording, watcher fix details, launchd row, D-68, "51 files" exposure) | Read v1-mission.md rows at lines 583, 750-754, 4759+ (launchd), 137 (D-68); landed code read at `internal/coordinator/watcher_test.go:110-170` | Confirmed |

**Design-runner limits, stated honestly:** no Go toolchain and no macOS host on this machine — all Go-behaviour claims rest on the verified public contract (V5), the read source (V6, V11), the landed precedent's own CI history (V15), and the Python-analog experiment (V13, method disclosed). The mutation drill and contention replay (§Testing Strategy) are the executor's first-party verification steps, and the CI evidence window is the only macOS-native arm.

## Future Work

- **Timing-assertion policy enforcement** (D7): a gate that rejects new bare sub-second absolute wall-clock ceilings in `internal/**/*_test.go`, seeded with the E7 audit table — needs its own non-vacuity design (which of the 10 OK-pattern forms to allow).
- **The at-risk siblings** from E7 (`net_with_test.go`'s three ceilings; `riggate/gate_test.go:170`), and the `launchd` row's own queued fix — all the same rule-3m class.
- **A timing-stress CI lane** that runs the wall-clock-assertion tests under deliberate oversubscription with `GOMAXPROCS` variation (mission: zero files vary it today), so noise-robustness is proven on the runner class that produces the incidents, not inferred from analogs.
- **E3 follow-on:** once `m-e3-test-time-effect-substitutes` lands `--virtual-time` flags, this test's virtual-mode sibling can migrate from env-var seeding to the explicit flag, and the `AILANG_SEED` process-global (C1) can be retired from test infrastructure entirely.
