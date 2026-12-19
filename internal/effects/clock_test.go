package effects

import (
	"testing"
	"time"

	"github.com/sunholo-data/ailang/internal/eval"
	"github.com/sunholo-data/ailang/internal/testutil"
)

// TestClockNow_RealTime verifies that now() returns a reasonable timestamp
func TestClockNow_RealTime(t *testing.T) {
	ctx := NewEffContext([]string{})
	ctx.Grant(NewCapability("Clock"))

	// Real time mode (monotonic)
	before := int(time.Now().UnixMilli())
	result, err := clockNow(ctx, []eval.Value{})
	after := int(time.Now().UnixMilli())

	if err != nil {
		t.Fatalf("clockNow failed: %v", err)
	}

	intVal, ok := result.(*eval.IntValue)
	if !ok {
		t.Fatalf("expected IntValue, got %T", result)
	}

	// Allow 2ms tolerance for CI timing variance
	if intVal.Value < before-2 || intVal.Value > after+2 {
		t.Errorf("clockNow returned %d, expected between %d and %d (±2ms tolerance)", intVal.Value, before, after)
	}
}

// TestClockNow_Monotonic is a flaky-guard test that verifies time never goes backwards
//
// This test calls now() multiple times and ensures the returned values are
// strictly non-decreasing. This protects against NTP adjustments, DST changes,
// and manual clock changes.
func TestClockNow_Monotonic(t *testing.T) {
	ctx := NewEffContext([]string{})
	ctx.Grant(NewCapability("Clock"))

	// Call now() 10 times with small delays
	times := make([]int, 10)
	for i := 0; i < 10; i++ {
		result, err := clockNow(ctx, []eval.Value{})
		if err != nil {
			t.Fatalf("clockNow failed on iteration %d: %v", i, err)
		}

		intVal := result.(*eval.IntValue)
		times[i] = intVal.Value

		// Small delay to allow time to advance
		time.Sleep(1 * time.Millisecond)
	}

	// Verify monotonic (never decreases)
	for i := 1; i < 10; i++ {
		if times[i] < times[i-1] {
			t.Errorf("time went backwards! times[%d]=%d < times[%d]=%d", i, times[i], i-1, times[i-1])
		}
	}
}

// TestClockSleep_RealDelay verifies that sleep() actually blocks for the specified duration.
//
// Uses four arms to separate runtime delay regressions from runner scheduling noise
// (see design_docs/implemented/v1_1_0/m-clock-sleep-timing-arm-flaky-on-runners.md):
//   - Arm 1 (lower bound): every sample must be >= request (strict Go "at least d" contract).
//   - Arm 2 (upper bound): min(samples) <= request * 3/2 (one-sided scheduling noise is discarded by min).
//   - Arm 3 (hang guard): each sample bounded by HangGuardContext so catastrophic unit regressions (ms→s) fail in ~2s.
//   - Arm 4 (instrument guard): ctx.Env.Seed == 0 so a leaked AILANG_SEED fails loudly instead of flipping to virtual mode.
//
// Do NOT add t.Parallel() to this file: AILANG_SEED is process-global.
func TestClockSleep_RealDelay(t *testing.T) {
	ctx := NewEffContext([]string{})
	ctx.Grant(NewCapability("Clock"))

	// Arm 4: this is the PRODUCTION-mode arm. A leaked AILANG_SEED would silently
	// switch clockSleep to virtual time and every assertion below would misreport.
	// Fail loudly instead.
	if ctx.Env.Seed != 0 {
		t.Fatalf("instrument failure: AILANG_SEED is set (%d): the real-delay arm requires production mode", ctx.Env.Seed)
	}

	const (
		request  = 100 * time.Millisecond
		samples  = 10
		minCeil  = request * 3 / 2 // 150ms — the historical bound, expressed as a ratio
		watchdog = max(10*request, 2*time.Second)
	)

	minElapsed := time.Duration(1 << 62)
	for i := 0; i < samples; i++ {
		// Arm 3: EACH sample gets its own house hang guard, so a unit regression
		// (ms→s) fails loudly in ≈2s instead of consuming the package budget.
		// The stray sleeping goroutine outlives the guard fire by design: it holds
		// no shared state and the test binary does not wait for it.
		guard, cancel := testutil.HangGuardContext(t, watchdog)
		start := time.Now()
		errCh := make(chan error, 1)
		go func() {
			_, err := clockSleep(ctx, []eval.Value{&eval.IntValue{Value: int(request / time.Millisecond)}})
			errCh <- err
		}()

		select {
		case err := <-errCh:
			cancel()
			if err != nil {
				t.Fatalf("clockSleep failed (sample %d): %v", i, err)
			}
			elapsed := time.Since(start)
			if elapsed < request { // Arm 1: per-sample, STRICT (no tolerance, no .Milliseconds() truncation)
				t.Errorf("clockSleep returned early: %v < %v (sample %d) — documented Go contract is 'at least d'", elapsed, request, i)
			}
			if elapsed < minElapsed {
				minElapsed = elapsed
			}
		case <-guard.Done(): // Arm 3
			cancel()
			t.Fatalf("clockSleep sample %d exceeded the %v hang guard — likely unit regression (ms→s) or hang", i, watchdog)
		}
	}

	if minElapsed > minCeil { // Arm 2: min-of-N ratio upper bound
		t.Errorf("clockSleep consistently delayed: min over %d samples %v > %v — all samples overshot, this is not scheduling noise", samples, minElapsed, minCeil)
	}
}

// TestClockVirtualTime_Deterministic is a flaky-guard test that verifies full determinism
//
// This test runs the same sequence 100 times in virtual time mode and verifies
// that every run produces identical results. This ensures reproducibility for
// benchmarks and AI training data generation.
func TestClockVirtualTime_Deterministic(t *testing.T) {
	// Set AILANG_SEED via t.Setenv so it is always restored even on t.Fatalf/Goexit,
	// preventing seed leaks into later production-mode tests in this package.
	t.Setenv("AILANG_SEED", "42")

	const virtualRequest = 500 * time.Millisecond

	// Run 100 times to catch any flakiness
	for run := 0; run < 100; run++ {
		ctx := NewEffContext([]string{})
		ctx.Grant(NewCapability("Clock"))

		// Virtual now (should be 0)
		result, err := clockNow(ctx, []eval.Value{})
		if err != nil {
			t.Fatalf("run %d: clockNow failed: %v", run, err)
		}

		intVal := result.(*eval.IntValue)
		if intVal.Value != 0 {
			t.Errorf("run %d: initial time not 0, got %d", run, intVal.Value)
		}

		// Virtual sleep 500ms (no actual delay)
		start := time.Now()
		_, err = clockSleep(ctx, []eval.Value{&eval.IntValue{Value: int(virtualRequest / time.Millisecond)}})
		elapsed := time.Since(start)

		if err != nil {
			t.Fatalf("run %d: clockSleep failed: %v", run, err)
		}

		// Verify no real time elapsed (virtual sleep is instant). The bound is
		// derived from the stimulus: a REAL 500ms sleep would take ~500ms, so
		// half the request separates virtual from real on any machine by
		// construction. Never an absolute constant (rule 3m).
		if elapsed >= virtualRequest/2 {
			t.Errorf("run %d: virtual sleep took real time: %v (limit %v)", run, elapsed, virtualRequest/2)
		}

		// Virtual now (should be 500)
		result, err = clockNow(ctx, []eval.Value{})
		if err != nil {
			t.Fatalf("run %d: clockNow failed after sleep: %v", run, err)
		}

		intVal = result.(*eval.IntValue)
		if intVal.Value != 500 {
			t.Errorf("run %d: time not advanced to 500, got %d", run, intVal.Value)
		}
	}
}

// TestClockSleep_NegativeDuration verifies that sleep() rejects negative durations
func TestClockSleep_NegativeDuration(t *testing.T) {
	ctx := NewEffContext([]string{})
	ctx.Grant(NewCapability("Clock"))

	_, err := clockSleep(ctx, []eval.Value{&eval.IntValue{Value: -100}})

	if err == nil {
		t.Fatal("expected error for negative duration, got nil")
	}

	// Verify error code
	if err.Error()[:23] != "E_CLOCK_NEGATIVE_SLEEP:" {
		t.Errorf("expected E_CLOCK_NEGATIVE_SLEEP error, got: %v", err)
	}
}

// TestClockNow_NoCapability verifies that now() fails without Clock capability
func TestClockNow_NoCapability(t *testing.T) {
	ctx := NewEffContext([]string{})
	// Do NOT grant Clock capability

	_, err := Call(ctx, "Clock", "now", []eval.Value{})

	if err == nil {
		t.Fatal("expected capability error, got nil")
	}

	// Verify it's a capability error
	capErr, ok := err.(*CapabilityError)
	if !ok {
		t.Errorf("expected CapabilityError, got %T: %v", err, err)
	}

	if capErr.Effect != "Clock" {
		t.Errorf("expected effect 'Clock', got '%s'", capErr.Effect)
	}
}

// TestClockSleep_NoCapability verifies that sleep() fails without Clock capability
func TestClockSleep_NoCapability(t *testing.T) {
	ctx := NewEffContext([]string{})
	// Do NOT grant Clock capability

	_, err := Call(ctx, "Clock", "sleep", []eval.Value{&eval.IntValue{Value: 100}})

	if err == nil {
		t.Fatal("expected capability error, got nil")
	}

	capErr, ok := err.(*CapabilityError)
	if !ok {
		t.Errorf("expected CapabilityError, got %T: %v", err, err)
	}

	if capErr.Effect != "Clock" {
		t.Errorf("expected effect 'Clock', got '%s'", capErr.Effect)
	}
}

// TestClockNow_WrongArgCount verifies error handling for wrong argument count
func TestClockNow_WrongArgCount(t *testing.T) {
	ctx := NewEffContext([]string{})
	ctx.Grant(NewCapability("Clock"))

	_, err := clockNow(ctx, []eval.Value{&eval.IntValue{Value: 42}})

	if err == nil {
		t.Fatal("expected error for wrong arg count, got nil")
	}

	// Should mention expected 0 arguments
	if err.Error()[:21] != "E_CLOCK_TYPE_ERROR: n" {
		t.Errorf("expected E_CLOCK_TYPE_ERROR for arg count, got: %v", err)
	}
}

// TestClockSleep_WrongArgType verifies error handling for wrong argument type
func TestClockSleep_WrongArgType(t *testing.T) {
	ctx := NewEffContext([]string{})
	ctx.Grant(NewCapability("Clock"))

	_, err := clockSleep(ctx, []eval.Value{&eval.StringValue{Value: "not an int"}})

	if err == nil {
		t.Fatal("expected error for wrong arg type, got nil")
	}

	// Should mention expected Int
	if err.Error()[:21] != "E_CLOCK_TYPE_ERROR: s" {
		t.Errorf("expected E_CLOCK_TYPE_ERROR for arg type, got: %v", err)
	}
}
