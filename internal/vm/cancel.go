package vm

import (
	"context"
	"sync/atomic"
)

// cancelState holds cooperative cancellation state for a VM.
// stopFlag is non-nil only while a cancellable Run/runClosure is active and is
// owned by the single goroutine running the VM; the context.AfterFunc callback
// only performs an atomic Store on the per-run flag.
type cancelState struct {
	ctx      context.Context
	stopFlag *atomic.Bool
}

// SetContext sets a context whose cancellation or deadline stops VM execution.
// When nil, Run falls back to vm.Effects.GoCtx (if vm.Effects is non-nil).
func (vm *VM) SetContext(ctx context.Context) {
	vm.ctx = ctx
}

// activeContext returns the cancellation context for the current run:
// vm.ctx if explicitly configured, otherwise vm.Effects.GoCtx.
func (vm *VM) activeContext() context.Context {
	if vm.ctx != nil {
		return vm.ctx
	}
	if vm.Effects != nil {
		return vm.Effects.GoCtx
	}
	return nil
}

// armCancel binds a fresh per-run atomic stop flag to activeContext() for the
// duration of Run or runClosure. Nested calls reuse the outer flag. When no
// cancellable context is active, armCancel does nothing with zero allocations.
func (vm *VM) armCancel() (func(), error) {
	if vm.stopFlag != nil {
		if vm.stopFlag.Load() {
			return func() {}, vm.cancelErr()
		}
		return func() {}, nil
	}
	ctx := vm.activeContext()
	if ctx == nil || ctx.Done() == nil {
		return func() {}, nil
	}
	if err := ctx.Err(); err != nil {
		return func() {}, err
	}
	flag := &atomic.Bool{}
	stop := context.AfterFunc(ctx, func() { flag.Store(true) })
	vm.stopFlag = flag
	return func() {
		stop()
		vm.stopFlag = nil
	}, nil
}

func (vm *VM) cancelErr() error {
	if ctx := vm.activeContext(); ctx != nil {
		if err := ctx.Err(); err != nil {
			return err
		}
	}
	return context.Canceled
}
