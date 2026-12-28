package types

import (
	"fmt"
	"math"
	"time"
)

// M-WASM-TYPECHECK-LIMITS — the type-check budget state machine.
//
// This file carries NO build tag on purpose. The guard it implements only
// ever ARMS on WASM (BeginWasmTypeCheck is a no-op on native — see
// typechecker_wasm_depth_native.go), but the mechanism itself compiles and
// runs identically on both targets so it can be exercised by ordinary
// `go test ./internal/types`.
//
// Before ailang#662 the whole mechanism lived behind `//go:build js && wasm`,
// which put it outside the native build by construction: `go list` reports
// zero native Go files containing it, so no native test could reach it and
// none existed. A guard nothing can red when you remove it is not a guard.
//
// ailang#662 — the budget was also a hardcoded wall-clock constant, which
// makes shipped correctness hardware-dependent: the same bytes load on a fast
// desktop and fail on a slower laptop or a slower browser engine, and CI on
// fast runners cannot see it. Two things change here:
//
//  1. the limit is CONFIGURABLE by the embedder (SetWasmTypeCheckBudget), so a
//     host that knows its own tolerance is not held to ours; and
//  2. consumption is REPORTED — both the wall-clock elapsed and a deterministic
//     STEP count — so an embedder can watch headroom instead of discovering the
//     limit in production.
//
// The step count is deliberately NOT a gate yet. It is a reproducible measure
// of type-checker work (identical source ⇒ identical count, on every machine),
// and it exists so the step ceiling that would REPLACE the wall-clock limit can
// be chosen from measurements on real module corpora rather than guessed. See
// the queue row m-wasm-deterministic-typecheck-budget.

// DefaultWasmTypeCheckBudget is the opt-in wall-clock limit applied when an
// embedder has not chosen one. Since ailang#662 this defaults to 0 (disabled)
// so module loading is deterministic and hardware-independent — the default
// WASM guard is DefaultWasmTypeCheckStepBudget instead. Hosts that still want
// a wall-clock backstop may enable one via SetWasmTypeCheckBudget /
// ailangSetTypeCheckBudget(ms).
const DefaultWasmTypeCheckBudget time.Duration = 0

// DefaultWasmTypeCheckStepBudget is the deterministic step-count limit applied
// when BeginWasmTypeCheck arms the guard (ailang#662).
//
// Each entry to inferCore or Unify counts as one step, so identical source
// produces the exact same count on every CPU, browser engine, and throttling
// level. Chosen at 500,000 steps from real module corpora: the largest known
// ailang-parse module (eml_parser.ail) takes ~89k steps and step_ifc_parser.ail
// takes ~91k steps after splitting (241k pre-split), giving >5x headroom while
// still aborting genuinely pathological loops cleanly.
const DefaultWasmTypeCheckStepBudget uint64 = 500_000

// typeCheckBudget is the guard's state. Package-level rather than plumbed
// through every recursive type-checker call because WASM Go is single-threaded
// (the same reason the pre-#662 implementation used package-level vars).
//
// The clock is injectable so tests can drive the optional wall-clock backstop
// deterministically instead of sleeping — the defect ailang#662 reports IS a
// timing dependence, so a test that measures it by sleeping would inherit the
// flakiness it is meant to pin.
type typeCheckBudget struct {
	now       func() time.Time
	limit     time.Duration // 0 == no wall-clock limit (default)
	stepLimit uint64        // 0 == no step limit

	active      bool
	tripped     bool
	trippedStep bool // true when stepLimit tripped, false when wall-clock tripped
	deadline    time.Time
	started     time.Time
	module      string
	steps       uint64

	// Retained after end() so the bridge can report consumption for the
	// check that just finished, on success as well as on failure.
	lastSteps   uint64
	lastElapsed time.Duration
}

var wasmBudget = &typeCheckBudget{
	now:       time.Now,
	limit:     DefaultWasmTypeCheckBudget,
	stepLimit: DefaultWasmTypeCheckStepBudget,
}

// begin arms the guard for one type-check and resets per-check state.
func (b *typeCheckBudget) begin(module string) {
	b.active = true
	b.tripped = false
	b.trippedStep = false
	b.module = module
	b.steps = 0
	b.started = b.now()
	if b.limit > 0 {
		b.deadline = b.started.Add(b.limit)
	} else {
		b.deadline = time.Time{}
	}
}

// end disarms the guard, capturing consumption for later reporting.
func (b *typeCheckBudget) end() {
	if b.active {
		b.lastSteps = b.steps
		b.lastElapsed = b.now().Sub(b.started)
	}
	b.active = false
	b.tripped = false
	b.trippedStep = false
	b.module = ""
	b.deadline = time.Time{}
}

// check is called from the instrumented type-checker entry points (inferCore
// and Unify). It counts one step and checks the deterministic step budget
// (plus the optional wall-clock backstop if the host enabled one).
//
// Sticky: once tripped, every later call returns the same error until end().
// Without this the type-checker's own error-recovery loop keeps trying
// alternate inference paths after Unify returns an error, and the enclosing
// loadModule never returns.
func (b *typeCheckBudget) check() error {
	if !b.active {
		return nil
	}
	b.steps++
	if b.tripped {
		return b.err()
	}
	if b.stepLimit > 0 && b.steps > b.stepLimit {
		b.tripped = true
		b.trippedStep = true
		return b.err()
	}
	// deadline is zero when limit <= 0 (default since ailang#662: wall-clock
	// disabled so correctness is hardware-independent).
	if !b.deadline.IsZero() && b.now().After(b.deadline) {
		b.tripped = true
		b.trippedStep = false
		return b.err()
	}
	return nil
}

func (b *typeCheckBudget) err() WasmTypeCheckerBudgetExceededError {
	return WasmTypeCheckerBudgetExceededError{
		Budget:     b.limit,
		StepBudget: b.stepLimit,
		Module:     b.module,
		Steps:      b.steps,
		ByStep:     b.trippedStep,
	}
}

// apart runs fn, which type-checks another module, with a budget of its own. What it
// uses does not count for the check in progress.
func (b *typeCheckBudget) apart(module string, fn func()) {
	if !b.active {
		fn()
		return
	}
	outer, from := *b, b.now()
	defer func() {
		took := b.now().Sub(from)
		*b = outer
		b.started = b.started.Add(took)
		if !b.deadline.IsZero() {
			b.deadline = b.deadline.Add(took)
		}
	}()
	b.begin(module)
	fn()
}

// WithOwnTypeCheckBudget runs fn, which type-checks module as part of loading
// another one, with a budget of its own if there is one in force.
func WithOwnTypeCheckBudget(module string, fn func()) { wasmBudget.apart(module, fn) }

// SetWasmTypeCheckBudget sets the optional wall-clock backstop for subsequent
// type-checks. A duration of 0 disables the wall-clock guard (the default). A
// negative duration is rejected and leaves the current limit unchanged.
//
// Takes effect at the next BeginWasmTypeCheck; an in-flight check keeps the
// deadline it was armed with.
func SetWasmTypeCheckBudget(d time.Duration) error {
	if d < 0 {
		return fmt.Errorf("type-check budget must be >= 0 (0 disables the wall-clock limit), got %s", d)
	}
	wasmBudget.limit = d
	return nil
}

// WasmTypeCheckBudget reports the configured optional wall-clock limit; 0 means
// the wall-clock guard is disabled (the default).
func WasmTypeCheckBudget() time.Duration {
	return wasmBudget.limit
}

// SetWasmTypeCheckStepBudget sets the deterministic step-count limit for
// subsequent type-checks. A value of 0 disables the step guard entirely (steps
// are still counted and reported).
func SetWasmTypeCheckStepBudget(steps uint64) {
	wasmBudget.stepLimit = steps
}

// WasmTypeCheckStepBudget reports the configured deterministic step-count
// limit; 0 means the step guard is disabled.
func WasmTypeCheckStepBudget() uint64 {
	return wasmBudget.stepLimit
}

// ParseBudgetSteps converts an embedder-supplied step-count value into uint64,
// rejecting NaN, negative, non-finite, or absurdly large values.
func ParseBudgetSteps(raw float64) (uint64, error) {
	if math.IsNaN(raw) || math.IsInf(raw, 0) {
		return 0, fmt.Errorf("type-check step budget must be a finite number, got %v", raw)
	}
	if raw < 0 {
		return 0, fmt.Errorf("type-check step budget must be >= 0 (0 disables the step limit), got %v", raw)
	}
	const maxBudgetSteps = float64(1 << 50) // well inside float64 exact integer range (2^53)
	if raw > maxBudgetSteps {
		return 0, fmt.Errorf("type-check step budget must be <= %.0f, got %v", maxBudgetSteps, raw)
	}
	if math.Trunc(raw) != raw {
		return 0, fmt.Errorf("type-check step budget must be an integer, got %v", raw)
	}
	return uint64(raw), nil
}

// LastWasmTypeCheckStats reports consumption for the most recently completed
// type-check: the deterministic step count and the wall-clock elapsed.
//
// ailang#662 ask 3 — "expose the consumed budget on success, so embedders can
// monitor headroom instead of discovering the limit in production". steps is
// the reproducible half: identical source yields an identical count on every
// machine, unlike elapsed.
func LastWasmTypeCheckStats() (steps uint64, elapsed time.Duration) {
	return wasmBudget.lastSteps, wasmBudget.lastElapsed
}

// CountTypeCheckSteps runs fn with the deterministic type-check step counter
// armed (both wall-clock and step limits disabled) and returns the exact step
// count recorded during fn. Safe on native builds where BeginWasmTypeCheck is
// a no-op.
func CountTypeCheckSteps(module string, fn func()) uint64 {
	origLimit := wasmBudget.limit
	origStepLimit := wasmBudget.stepLimit
	wasmBudget.limit = 0
	wasmBudget.stepLimit = 0
	wasmBudget.begin(module)
	defer func() {
		wasmBudget.end()
		wasmBudget.limit = origLimit
		wasmBudget.stepLimit = origStepLimit
	}()
	fn()
	wasmBudget.end()
	return wasmBudget.lastSteps
}

// WithWasmTypeCheckGuard runs fn with the configured WASM type-check budget
// (step limit and optional wall-clock backstop) armed, disarming it on return.
// On native builds BeginWasmTypeCheck is a no-op, so callers (such as tests
// in other packages or CI checks) can use this helper to exercise the exact
// guard configuration.
func WithWasmTypeCheckGuard(module string, fn func()) (steps uint64, elapsed time.Duration) {
	wasmBudget.begin(module)
	defer wasmBudget.end()
	fn()
	wasmBudget.end()
	return wasmBudget.lastSteps, wasmBudget.lastElapsed
}

// ParseBudgetMillis converts an embedder-supplied millisecond value into a
// duration, rejecting the shapes a JS host can hand us that a time.Duration
// cannot represent meaningfully.
//
// Lives here rather than in the WASM bridge so it is reachable from an
// ordinary native test: everything inside cmd/wasm is behind `js && wasm` and
// therefore untestable by `go test`.
func ParseBudgetMillis(ms float64) (time.Duration, error) {
	if math.IsNaN(ms) {
		return 0, fmt.Errorf("type-check budget must be a number, got NaN")
	}
	if ms < 0 {
		return 0, fmt.Errorf("type-check budget must be >= 0 milliseconds (0 disables the wall-clock limit), got %v", ms)
	}
	const maxBudgetMillis = 24 * 60 * 60 * 1000 // one day; well inside int64 nanoseconds
	if ms > maxBudgetMillis {
		return 0, fmt.Errorf("type-check budget must be <= %d milliseconds, got %v", int64(maxBudgetMillis), ms)
	}
	return time.Duration(ms * float64(time.Millisecond)), nil
}

// WasmTypeCheckerBudgetExceededError is returned when type-checking exceeds
// the deterministic step budget (default since ailang#662) or an opt-in
// wall-clock budget. The message lists common triggers and workarounds so the
// user can act without reading AILANG internals, and names the budget that was
// actually in force plus how to change it.
type WasmTypeCheckerBudgetExceededError struct {
	Budget     time.Duration
	StepBudget uint64
	Module     string
	// Steps is the deterministic work count reached when the budget blew.
	// Reproducible across machines for identical source, so it is the number
	// worth quoting in a bug report.
	Steps uint64
	// ByStep is true when the deterministic step budget tripped; false when an
	// opt-in wall-clock backstop tripped.
	ByStep bool
}

func (e WasmTypeCheckerBudgetExceededError) Error() string {
	mod := e.Module
	if mod == "" {
		mod = "(module name unavailable)"
	}
	if e.ByStep || (e.StepBudget > 0 && e.Budget == 0) {
		return fmt.Sprintf(
			"WASM type-checker step budget exceeded (%d / %d type-checker steps) while checking module %q.\n\n"+
				"This limit is DETERMINISTIC (independent of CPU speed and wall clock): the\n"+
				"same source produces the exact same step count on every machine.\n\n"+
				"If the module is simply large (rather than pathological), raise the limit from\n"+
				"the host and reload:\n"+
				"    ailangSetTypeCheckStepBudget(1000000);   // steps; 0 disables the limit\n"+
				"ailangLoadModule() reports typeCheckSteps / budgetSteps on success, so you can\n"+
				"watch headroom instead of discovering this in production.\n\n"+
				"Common triggers for genuinely pathological checking:\n"+
				"  - Triple-nested match patterns (match inside match inside match)\n"+
				"  - Multiple back-to-back matches on the same tagged-union value\n"+
				"      (e.g. Ok(s) => s.x, then Ok(s) => s.y, then Ok(s) => s.z)\n"+
				"  - Long chains of intra-package imports with destructured constructors\n"+
				"  - Deeply-extended record rows used inside match arms\n\n"+
				"Workarounds (in order of simplicity):\n"+
				"  1. Flatten nested matches into sequential let-bindings:\n"+
				"       let x = match foo { Ok(s) => s.x, Err(_) => 0.0 };\n"+
				"  2. Extract a helper function that does one match and returns a record:\n"+
				"       pure func unpack(r: Result[T, E]) -> { ok: bool, x: T } = match r { ... }\n"+
				"  3. Split the function into smaller top-level functions.\n\n"+
				"See: https://ailang.sunholo.com/docs/reference/limitations#wasm-type-checker-depth-limit-by-design-wasm-only\n"+
				"Headless smoke harness: demos/scripts/wasm-loadmodule-harness.js (exit code 4 = this error)",
			e.Steps, e.StepBudget, mod,
		)
	}
	return fmt.Sprintf(
		"WASM type-checker budget exceeded (%s, %d type-checker steps) while checking module %q.\n\n"+
			"This limit is WALL-CLOCK, so it depends on how fast this machine and browser\n"+
			"are: the same source may load elsewhere and fail here. The step count above is\n"+
			"hardware-independent — quote it if you report this.\n\n"+
			"If the module is simply large (rather than pathological), raise the limit from\n"+
			"the host and reload:\n"+
			"    ailangSetTypeCheckBudget(8000);   // milliseconds; 0 disables the limit\n"+
			"ailangLoadModule() reports typeCheckMs / typeCheckSteps on success, so you can\n"+
			"watch headroom instead of discovering this in production.\n\n"+
			"Common triggers for genuinely pathological checking:\n"+
			"  - Triple-nested match patterns (match inside match inside match)\n"+
			"  - Multiple back-to-back matches on the same tagged-union value\n"+
			"      (e.g. Ok(s) => s.x, then Ok(s) => s.y, then Ok(s) => s.z)\n"+
			"  - Long chains of intra-package imports with destructured constructors\n"+
			"  - Deeply-extended record rows used inside match arms\n\n"+
			"Workarounds (in order of simplicity):\n"+
			"  1. Flatten nested matches into sequential let-bindings:\n"+
			"       let x = match foo { Ok(s) => s.x, Err(_) => 0.0 };\n"+
			"  2. Extract a helper function that does one match and returns a record:\n"+
			"       pure func unpack(r: Result[T, E]) -> { ok: bool, x: T } = match r { ... }\n"+
			"  3. Split the function into smaller top-level functions.\n\n"+
			"See: https://ailang.sunholo.com/docs/reference/limitations#wasm-type-checker-depth-limit-by-design-wasm-only\n"+
			"Headless smoke harness: demos/scripts/wasm-loadmodule-harness.js (exit code 4 = this error)",
		e.Budget, e.Steps, mod,
	)
}

// checkWasmBudget is the instrumented hook called from Unify. It is inert
// until BeginWasmTypeCheck arms the guard, which only happens on WASM — so on
// native builds this is one predictable branch on a package-level bool, and
// tests can arm it explicitly to exercise the real code path rather than a
// build-tag twin of it.
func checkWasmBudget() error {
	return wasmBudget.check()
}

// wasmDepthEnter is called at the top of inferCore. Same hook, same inertness.
func (tc *CoreTypeChecker) wasmDepthEnter(_ *InferenceContext) error {
	return wasmBudget.check()
}

// wasmDepthExit is intentionally empty: the budget is checked on entry against
// package-level state, so there is no per-call bookkeeping to unwind. Retained
// so inferCore can `defer tc.wasmDepthExit(ctx)` unconditionally.
func (tc *CoreTypeChecker) wasmDepthExit(_ *InferenceContext) {
	// no-op — see comment above
}
