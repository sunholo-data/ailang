// Package riglock provides mutual exclusion for local-rig eval jobs that share
// a single GPU. It is the Go counterpart to tools/launchd/rig-lock.sh and uses
// the SAME lock directory and staleness semantics, so a Go-side `ailang
// eval-suite` and a shell-side launchd job (nightly-eval, lang-eval,
// os-rotation-filler) never run concurrently.
//
// Why: the rig is a single GPU / bandwidth-bound box. Concurrent runs thrash,
// and an ollama model reload mid-request silently kills a stream — which (on the
// /v1 tool-calling path) can hang a run for hours. Historically only the shell
// jobs took the lock; an ad-hoc `ailang eval-suite` from a shell did NOT, so it
// could collide with the rotation. This package closes that gap so the lock is
// enforced by the command we already run, not by remembering to source a script.
//
// The lock is an atomic mkdir (portable; macOS has no flock). A lock whose
// directory is older than the staleness window is stolen (crash recovery).
package riglock

import (
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	config "github.com/sunholo-data/ailang/internal/ops/opsconfig"
	"github.com/sunholo-data/ailang/pkg/statedir"
)

const (
	// EnvHeld is exported by an ancestor that already holds the lock
	// (tools/launchd/rig-lock.sh sets it after acquiring, and Acquire sets it
	// for child processes). When present, Acquire is a no-op so a wrapper-driven
	// eval-suite does not deadlock against its own parent's lock.
	EnvHeld = config.EnvRigLockHeld

	// EnvLockDir overrides the lock directory (mirrors rig-lock.sh RIG_LOCK_DIR).
	EnvLockDir = config.EnvRigLockDir

	// EnvSharedDir overrides the machine-wide parent directory (RIG_SHARED_DIR).
	EnvSharedDir = config.EnvRigSharedDir

	// DefaultSharedDir is the machine-wide home for the lock on a rig where more
	// than one OS user runs GPU jobs. It is used ONLY when it already exists:
	// the directory is created deliberately by an operator (group-owned,
	// inheritable ACL so any member can reclaim another member's stale holder),
	// never by this package, so a rig with one user keeps the per-user path.
	// A symlink cannot stand in for this — the take is an atomic mkdir, and
	// mkdir on a symlink is EEXIST forever.
	DefaultSharedDir = config.DefaultRigSharedDir

	// EnvStaleMin overrides the staleness window in minutes (RIG_LOCK_STALE_MIN).
	EnvStaleMin = config.EnvRigLockStale
)

// Mode controls Acquire's blocking behaviour.
type Mode int

const (
	// NoWait returns immediately with held=false if the lock is taken.
	NoWait Mode = iota
	// Wait blocks (polling) until the lock is free.
	Wait
)

// Release frees the lock. It is always safe to call (idempotent, nil-safe).
type Release func()

// lockDir resolves where the lock lives, in this order: an explicit
// RIG_LOCK_DIR; the machine-wide directory if it exists on this rig; the
// per-user path. The middle step is what lets two OS users (the eval fleet
// and a virtual employee drafting on the same GPU) hold ONE lock; without it
// each would hold a private lock and both would run, and both would degrade.
func lockDir() string {
	if d := config.RigLockDir(); d != "" {
		return d
	}
	shared := config.RigSharedDir()
	if st, err := os.Stat(shared); err == nil && st.IsDir() {
		return filepath.Join(shared, "rig.lock.d")
	}
	dir, err := statedir.Path("rig.lock.d")
	if err != nil {
		// The lock is a coordination aid, not data: without a resolvable
		// state tree it lives in the OS temp dir, as before.
		return filepath.Join(os.TempDir(), ".ailang-rig.lock.d")
	}
	return dir
}

func staleWindow() time.Duration {
	return config.RigLockStaleWindow()
}

// HeldByAncestor reports whether an ancestor process already holds the lock
// (via EnvHeld). Callers can skip their own acquire when true.
func HeldByAncestor() bool {
	return config.RigLockHeld()
}

// Holder returns a human-readable description of the current lock holder
// ("PID 123 since 2026-...") or "" if the lock is free/unreadable. Best-effort.
func Holder() string {
	b, err := os.ReadFile(filepath.Join(lockDir(), "holder"))
	if err != nil {
		return ""
	}
	fields := strings.Fields(strings.TrimSpace(string(b)))
	switch len(fields) {
	case 0:
		return ""
	case 1:
		return "PID " + fields[0]
	default:
		return "PID " + fields[0] + " since " + fields[1]
	}
}

// holderAlive reports whether the recorded holder PID is still running.
// Returns true (assume alive — do NOT steal) when the holder file is missing
// or unparseable: stealing is only safe when the holder is positively gone.
// Both this package and rig-lock.sh write "PID timestamp", and the shell
// holder's PID lives for the whole job, so the check is valid for either.
// The PID liveness probe itself is platform-specific (pid_unix.go /
// pid_windows.go): Unix uses signal 0; Windows uses OpenProcess, because
// os.FindProcess errors there for any dead PID — which the Unix-style code
// misread as "assume alive", so dead-holder locks were never stolen.
func holderAlive(dir string) bool {
	b, err := os.ReadFile(filepath.Join(dir, "holder"))
	if err != nil {
		return true
	}
	fields := strings.Fields(strings.TrimSpace(string(b)))
	if len(fields) == 0 {
		return true
	}
	pid, err := strconv.Atoi(fields[0])
	if err != nil || pid <= 0 {
		return true
	}
	return pidAlive(pid)
}

// stealable decides whether a held lock may be taken over, reaping orphaned GPU
// children on the way (children.go).
//
//   - holder dead, a registered child still running, window not yet passed:
//     NOT stealable. The job's agent is still on the GPU; admitting a second
//     tenant beside it is the thrash the lock exists to prevent (2026-09-22,
//     2026-09-27: orphaned opencode streaming at the 27B model, lock reading free).
//   - holder dead, otherwise: stealable. Any children still running past the
//     window are orphans nothing will ever cancel, so they are reaped first.
//   - holder alive but past the staleness window: stealable as before (crash
//     recovery for a wedged holder). Its children are NOT reaped — the holder is
//     not positively gone, and reapChildren only acts on orphans.
func stealable(dir string, stale bool) bool {
	if holderAlive(dir) {
		return stale
	}
	if !stale && len(liveChildren(dir)) > 0 {
		return false
	}
	reapChildren(dir)
	return true
}

// Acquire attempts to take the rig lock as an unnamed caller. See AcquireAs.
func Acquire(mode Mode) (bool, Release, error) {
	return AcquireAs(mode, "")
}

// AcquireAs attempts to take the rig lock on behalf of a named requester.
//
//   - If an ancestor already holds it (EnvHeld=1), returns (true, noop-release,
//     nil) without touching the filesystem — the ancestor owns release.
//   - In NoWait mode, returns (false, noop, nil) if the lock is held by another
//     live holder; the caller should report Holder() and exit.
//   - In Wait mode, blocks until the lock is free.
//
// A stale lock (directory older than the staleness window) is stolen. On
// success it writes a holder file and sets EnvHeld=1 for child processes.
//
// requester names this caller for the cooperative-yield protocol (yield.go).
// While a handoff to SOMEONE ELSE is in force, the gap the holder opened
// belongs to the named requester: a NoWait caller is refused rather than
// allowed to race into it, and a Wait caller queues behind it. Pass the same
// name here that was given to RequestYield; "" means "not the requester", which
// is the right default for every caller that never asks for a yield.
//
// Once the handoff is over, the gap belongs to the holder that lent it, for as
// long as its reclaim claim stands (reclaim.go). Every caller is refused or
// queued until that holder has taken the lock back.
func AcquireAs(mode Mode, requester string) (bool, Release, error) {
	if HeldByAncestor() {
		return true, func() {}, nil
	}
	requester = strings.TrimSpace(requester)
	return acquireDir(mode, func() bool { return admitted(requester) })
}

// waitPollInterval is how long a Wait-mode acquirer sleeps between attempts on a
// held lock. A variable only so tests can run the queued-waiter race in
// milliseconds; nothing in production changes it.
var waitPollInterval = 30 * time.Second

// admitted reports whether requester may take the lock right now. The borrower a
// live handoff names may enter. With no handoff in force, the gap belongs to the
// holder that is lending it (reclaim.go), and nobody else may take it while that
// holder's reclaim claim stands.
func admitted(requester string) bool {
	if y, pending := PendingYield(); pending {
		return y.Requester == requester
	}
	_, reclaiming := PendingReclaim()
	return !reclaiming
}

// acquireDir does the raw mkdir-lock work with no ancestor or handoff checks.
// Checkpoint re-acquires through here because both of those guards would be
// wrong for it: it IS the ancestor-held holder stepping back in, and the
// handoff it is honouring is the one it just served.
//
// admit, when non-nil, is the handoff/reclaim guard. It is consulted on EVERY
// attempt and again right after a successful mkdir, not once up front. A waiter
// that checked once and then slept in this loop would take the next gap a
// yielding holder opened, which is the race the guard exists to stop
// (2026-11-25: an attended test queued here since the day before took a
// fine-tune's yield gap and held the rig for 2h42m). The post-mkdir check closes
// the window between checking and creating. Every lender writes its marker
// before it removes the directory, so a mkdir that won a gap is guaranteed to
// see the marker and hand the directory straight back.
func acquireDir(mode Mode, admit func() bool) (bool, Release, error) {
	dir := lockDir()
	if err := os.MkdirAll(filepath.Dir(dir), 0o755); err != nil {
		return false, func() {}, fmt.Errorf("riglock: cannot create state dir: %w", err)
	}
	for {
		if admit != nil && !admit() {
			if mode == NoWait {
				return false, func() {}, nil
			}
			time.Sleep(yieldPollInterval)
			continue
		}
		err := os.Mkdir(dir, 0o755)
		if err == nil {
			if admit != nil && !admit() {
				_ = os.Remove(dir) // won a gap that is not ours: give it back untouched
				continue
			}
			break // acquired
		}
		if !os.IsExist(err) {
			return false, func() {}, fmt.Errorf("riglock: mkdir lock: %w", err)
		}
		// Lock is held — steal it if stale (holder crashed without releasing)
		// or if the recorded holder PID is no longer running (holder exited via
		// os.Exit, which skips the deferred release — observed 2026-07-11 when
		// a completed eval-suite left the lock held for its full 6h window).
		if fi, statErr := os.Stat(dir); statErr == nil {
			if stealable(dir, time.Since(fi.ModTime()) > staleWindow()) {
				_ = os.RemoveAll(dir)
				continue
			}
		}
		if mode == NoWait {
			return false, func() {}, nil
		}
		time.Sleep(waitPollInterval)
	}

	pid := os.Getpid()
	_ = os.WriteFile(filepath.Join(dir, "holder"),
		[]byte(fmt.Sprintf("%d %s", pid, time.Now().UTC().Format(time.RFC3339))), 0o644)
	_ = os.Setenv(EnvHeld, "1")
	tok, err := mintLease(dir)
	if err == nil {
		_ = os.Setenv(config.EnvRigLease, tok)
	} else {
		tok = ""
	}

	var released bool
	release := func() {
		if released {
			return
		}
		released = true
		if ownsLock(dir, tok, pid) {
			_ = os.RemoveAll(dir)
		}
		_ = os.Unsetenv(EnvHeld)
		_ = os.Setenv(config.EnvRigLease, config.RigLeaseNone)
	}
	return true, release, nil
}

// ownsLock reports whether the lock at dir is still the hold this caller took:
// the same lease token, or for a hold that has no token, the same holder pid.
//
// Release must check this. A holder that lends the GPU (yield.go) removes its
// directory and the borrower creates a new one. If the lender dies while it
// waits to take the lock back, an unconditional release deletes the BORROWER's
// lock. Measured 2026-11-30: rig-watchdog killed a lending filler chunk after
// 101 minutes without log output. The filler's EXIT trap then removed the lock
// a fine-tune had borrowed, and the fine-tune trained for hours with no lock
// while other jobs took the GPU beside it.
func ownsLock(dir, token string, pid int) bool {
	l := leaseAt(dir)
	if !l.Held {
		return false
	}
	if token != "" && l.Token != "" {
		return l.Token == token
	}
	f := strings.Fields(l.Holder)
	return len(f) > 0 && f[0] == strconv.Itoa(pid)
}
