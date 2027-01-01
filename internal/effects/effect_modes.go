package effects

import (
	"fmt"
	"sync"
)

// M-EFFECT-CLOCK-NET-FS-MODES (Phase 5): runtime mode stacks and fail-loud
// dispatch checks for Clock[mode=wall|pinned], FS[mode=real|fixture], and
// Net[mode=live|recorded].
//
// Lifecycle mirrors randModeState and netScopeState: held behind a pointer on
// EffContext so WithBudget scopes (same logical execution) share the stacks and
// Clone (per-request isolation) resets them. The mutex lives inside the pointee,
// so copying an EffContext never copies a lock by value.
//
// Default modes ("wall", "real", "live") are NEVER pushed onto the stacks: an
// empty stack means the default, so bare stdlib wrappers called from inside a
// moded function never shadow the outer mode.
type effectModeState struct {
	mu    sync.Mutex
	clock []string // active non-wall Clock modes ("pinned")
	fs    []string // active non-real FS modes ("fixture")
	net   []string // active non-live Net modes ("recorded")
}

func (ctx *EffContext) effectModeStateFor() *effectModeState {
	if ctx.effectModes == nil {
		ctx.effectModes = &effectModeState{}
	}
	return ctx.effectModes
}

// ClockPinnedNoSeedError is returned when a Clock[mode=pinned] operation runs
// without deterministic time configured (no AILANG_SEED/--seed and no
// --virtual-time). Never silently falls back to the wall clock.
type ClockPinnedNoSeedError struct {
	Op string
}

func (e *ClockPinnedNoSeedError) Error() string {
	return fmt.Sprintf(
		"CLOCK_PINNED_NO_SEED: %s ran under Clock[mode=pinned] without a deterministic time source. "+
			"mode=pinned requires pinned virtual time and never falls back to the wall clock.\n"+
			"  Fix: set AILANG_SEED (e.g. AILANG_SEED=42 ailang run ...) or pass --seed / --virtual-time.",
		e.Op)
}

// FSFixtureNoSandboxError is returned when an FS[mode=fixture] operation runs
// without a configured sandbox root (AILANG_FS_SANDBOX / --sandbox / policy
// fs_sandbox). Never silently falls back to the host filesystem.
type FSFixtureNoSandboxError struct {
	Op string
}

func (e *FSFixtureNoSandboxError) Error() string {
	op := e.Op
	if op == "" {
		op = "fs"
	}
	return fmt.Sprintf(
		"FS_FIXTURE_NO_SANDBOX: %s ran under FS[mode=fixture] without a sandbox root configured. "+
			"mode=fixture requires a confined fixture tree and never falls back to the host filesystem.\n"+
			"  Fix: set AILANG_FS_SANDBOX=<fixture-dir> (or pass --sandbox <fixture-dir>).",
		op)
}

// NetRecordedNotSupportedError is returned when a Net[mode=recorded] operation
// runs. No Net record/replay store is wired yet, so recorded mode fails loudly
// rather than issuing a live network request (Design Freeze: no stub behaviour).
type NetRecordedNotSupportedError struct {
	Op string
}

func (e *NetRecordedNotSupportedError) Error() string {
	return fmt.Sprintf(
		"NET_RECORDED_UNSUPPORTED: %s ran under Net[mode=recorded], which has no record/replay harness configured. "+
			"mode=recorded never silently falls back to live network requests.\n"+
			"  Fix: use bare Net / Net[mode=live] for live HTTP calls until a Net replay harness is attached.",
		e.Op)
}

// PushClockMode enters a frame declaring Clock[mode=mode]. "wall"/"" are no-ops.
func (ctx *EffContext) PushClockMode(mode string) {
	if mode == "" || mode == "wall" {
		return
	}
	st := ctx.effectModeStateFor()
	st.mu.Lock()
	st.clock = append(st.clock, mode)
	st.mu.Unlock()
}

// PopClockMode leaves a frame entered with PushClockMode(mode).
func (ctx *EffContext) PopClockMode(mode string) {
	if mode == "" || mode == "wall" || ctx.effectModes == nil {
		return
	}
	st := ctx.effectModes
	st.mu.Lock()
	if n := len(st.clock); n > 0 {
		st.clock = st.clock[:n-1]
	}
	st.mu.Unlock()
}

// CurrentClockMode returns the active Clock mode ("pinned" or default "wall").
func (ctx *EffContext) CurrentClockMode() string {
	if ctx == nil || ctx.effectModes == nil {
		return "wall"
	}
	st := ctx.effectModes
	st.mu.Lock()
	defer st.mu.Unlock()
	if n := len(st.clock); n > 0 {
		return st.clock[n-1]
	}
	return "wall"
}

// PushFSMode enters a frame declaring FS[mode=mode]. "real"/"" are no-ops.
func (ctx *EffContext) PushFSMode(mode string) {
	if mode == "" || mode == "real" {
		return
	}
	st := ctx.effectModeStateFor()
	st.mu.Lock()
	st.fs = append(st.fs, mode)
	st.mu.Unlock()
}

// PopFSMode leaves a frame entered with PushFSMode(mode).
func (ctx *EffContext) PopFSMode(mode string) {
	if mode == "" || mode == "real" || ctx.effectModes == nil {
		return
	}
	st := ctx.effectModes
	st.mu.Lock()
	if n := len(st.fs); n > 0 {
		st.fs = st.fs[:n-1]
	}
	st.mu.Unlock()
}

// CurrentFSMode returns the active FS mode ("fixture" or default "real").
func (ctx *EffContext) CurrentFSMode() string {
	if ctx == nil || ctx.effectModes == nil {
		return "real"
	}
	st := ctx.effectModes
	st.mu.Lock()
	defer st.mu.Unlock()
	if n := len(st.fs); n > 0 {
		return st.fs[n-1]
	}
	return "real"
}

// PushNetMode enters a frame declaring Net[mode=mode]. "live"/"" are no-ops.
func (ctx *EffContext) PushNetMode(mode string) {
	if mode == "" || mode == "live" {
		return
	}
	st := ctx.effectModeStateFor()
	st.mu.Lock()
	st.net = append(st.net, mode)
	st.mu.Unlock()
}

// PopNetMode leaves a frame entered with PushNetMode(mode).
func (ctx *EffContext) PopNetMode(mode string) {
	if mode == "" || mode == "live" || ctx.effectModes == nil {
		return
	}
	st := ctx.effectModes
	st.mu.Lock()
	if n := len(st.net); n > 0 {
		st.net = st.net[:n-1]
	}
	st.mu.Unlock()
}

// CurrentNetMode returns the active Net mode ("recorded" or default "live").
func (ctx *EffContext) CurrentNetMode() string {
	if ctx == nil || ctx.effectModes == nil {
		return "live"
	}
	st := ctx.effectModes
	st.mu.Lock()
	defer st.mu.Unlock()
	if n := len(st.net); n > 0 {
		return st.net[n-1]
	}
	return "live"
}

// CurrentEffectMode returns the active runtime mode for effects participating
// in the mode-stack taxonomy (Rand, Clock, FS, Net).
func (ctx *EffContext) CurrentEffectMode(effectName string) (string, bool) {
	switch effectName {
	case "Rand":
		return ctx.CurrentRandMode(), true
	case "Clock":
		return ctx.CurrentClockMode(), true
	case "FS":
		return ctx.CurrentFSMode(), true
	case "Net":
		return ctx.CurrentNetMode(), true
	default:
		return "", false
	}
}

// ClockPinnedNow handles Clock[mode=pinned] for both effects.clockNow and
// builtins._clock_now. Returns (virtualMs, true, nil) when pinned mode is
// active and a seed or virtual-time flag is configured, (0, true, err) when
// pinned mode is active without deterministic time, and (0, false, nil) when
// Clock is in wall mode.
func (ctx *EffContext) ClockPinnedNow(op string) (int64, bool, error) {
	if ctx.CurrentClockMode() != "pinned" {
		return 0, false, nil
	}
	if ctx.Clock == nil || (!ctx.seedSet && !ctx.Clock.pinned.Load()) {
		return 0, true, &ClockPinnedNoSeedError{Op: op}
	}
	return ctx.Clock.virtual.Load(), true, nil
}

// ClockPinnedSleep handles Clock[mode=pinned] for both effects.clockSleep and
// builtins._clock_sleep.
func (ctx *EffContext) ClockPinnedSleep(op string, ms int64) (bool, error) {
	if ctx.CurrentClockMode() != "pinned" {
		return false, nil
	}
	if ctx.Clock == nil || (!ctx.seedSet && !ctx.Clock.pinned.Load()) {
		return true, &ClockPinnedNoSeedError{Op: op}
	}
	ctx.Clock.virtual.Add(ms)
	return true, nil
}

// CheckFSFixture fails loudly when FS[mode=fixture] runs without a sandbox root.
func (ctx *EffContext) CheckFSFixture(op string) error {
	if ctx.CurrentFSMode() == "fixture" && !ctx.fsSandboxed() {
		return &FSFixtureNoSandboxError{Op: op}
	}
	return nil
}

// CheckNetMode fails loudly when Net[mode=recorded] runs without a replay store.
func (ctx *EffContext) CheckNetMode(op string) error {
	if ctx.CurrentNetMode() == "recorded" {
		return &NetRecordedNotSupportedError{Op: op}
	}
	return nil
}
