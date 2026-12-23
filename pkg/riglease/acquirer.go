package riglease

import (
	"context"
	"errors"
	"fmt"
	"sync"
)

// ErrNoRigLeaseAcquirer is returned when a rig-bound local lane tries to
// acquire a rig lease without a registered Acquirer and without explicitly
// opting out via NoRigLease.
var ErrNoRigLeaseAcquirer = errors.New("no rig lease acquirer registered (run under ailang-ops or pass --no-rig-lease)")

// AcquireOptions configures a rig lease acquisition request.
type AcquireOptions struct {
	// Wait blocks until the lock is free; false returns immediately if held.
	Wait bool
	// Requester optionally identifies the caller for cooperative yield handoffs.
	Requester string
	// NoRigLease explicitly opts out of mutual exclusion when running without
	// an Acquirer (for example, standalone single-tenant local testing).
	NoRigLease bool
}

// Acquirer manages mutual exclusion and GPU child-process tracking for a
// single-GPU local rig. Wired by ailang-ops (internal/ops/riglock) at startup.
type Acquirer interface {
	Acquire(ctx context.Context, opts AcquireOptions) (held bool, release func(), err error)
	RegisterChild(pid int, execPath string)
}

var (
	acquirerMu sync.RWMutex
	acquirer   Acquirer
)

// RegisterAcquirer installs the process-wide rig lease Acquirer. Passing nil
// clears any registered acquirer.
func RegisterAcquirer(a Acquirer) {
	acquirerMu.Lock()
	acquirer = a
	acquirerMu.Unlock()
}

// CurrentAcquirer returns the currently registered Acquirer, or nil if none
// is installed.
func CurrentAcquirer() Acquirer {
	acquirerMu.RLock()
	a := acquirer
	acquirerMu.RUnlock()
	return a
}

// Acquire takes a rig lease through the registered Acquirer.
//
// Fail-loud contract (M-PLATFORM-SPLIT Stage 3A): if no Acquirer is registered
// and opts.NoRigLease is false, Acquire returns ErrNoRigLeaseAcquirer instead
// of silently proceeding without mutual exclusion. Passing opts.NoRigLease=true
// explicitly bypasses the lease and returns (true, noop, nil).
func Acquire(ctx context.Context, opts AcquireOptions) (bool, func(), error) {
	if opts.NoRigLease {
		return true, func() {}, nil
	}
	a := CurrentAcquirer()
	if a == nil {
		return false, func() {}, fmt.Errorf("%w", ErrNoRigLeaseAcquirer)
	}
	return a.Acquire(ctx, opts)
}

// RegisterChild records a spawned GPU subprocess against the active rig lock
// when an Acquirer is registered. Safe to call unconditionally after cmd.Start.
func RegisterChild(pid int, execPath string) {
	if a := CurrentAcquirer(); a != nil {
		a.RegisterChild(pid, execPath)
	}
}
