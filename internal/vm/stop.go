package vm

import (
	"context"
	"sync/atomic"

	"github.com/sunholo-data/ailang/internal/bytecode"
)

// stopCheckMask controls how often vm.run checks the per-run stop flag
// (every 1024 instructions). This keeps normal dispatch overhead negligible
// while stopping infinite loops within microseconds of cancellation.
const stopCheckMask = 0x3FF

// stopState holds cooperative cancellation state for a VM run.
// stopFlag is owned by the single goroutine executing the VM; only the pointed
// atomic.Bool is written concurrently by context.AfterFunc.
type stopState struct {
	stopFlag *atomic.Bool
	stopCtx  context.Context
}

// SetContext binds a cancellation context to the VM. When nil, the VM falls
// back to vm.Effects.GoCtx (the same context compiled kernels observe).
func (vm *VM) SetContext(ctx context.Context) {
	vm.stopCtx = ctx
}

func (vm *VM) runCtx() context.Context {
	if vm.stopCtx != nil {
		return vm.stopCtx
	}
	if vm.Effects != nil {
		return vm.Effects.GoCtx
	}
	return nil
}

func noopStop() {}

// armStop installs a per-run stop flag wired to runCtx(). When runCtx() is nil
// or has no Done channel, armStop allocates nothing and registers no callback.
// When runCtx() is already done, armStop returns its error immediately.
func (vm *VM) armStop() (func(), error) {
	ctx := vm.runCtx()
	if ctx == nil {
		return noopStop, nil
	}
	if err := ctx.Err(); err != nil {
		return noopStop, err
	}
	if vm.stopFlag != nil {
		// Outer Run/runClosure already armed cancellation for this call stack.
		return noopStop, nil
	}
	if ctx.Done() == nil {
		return noopStop, nil
	}
	flag := new(atomic.Bool)
	prev := vm.stopFlag
	vm.stopFlag = flag
	stop := context.AfterFunc(ctx, func() {
		flag.Store(true)
	})
	return func() {
		stop()
		vm.stopFlag = prev
	}, nil
}

func (vm *VM) isStopped() bool {
	return vm.stopFlag != nil && vm.stopFlag.Load()
}

func (vm *VM) stopErr(frame *Frame) error {
	err := context.Canceled
	if ctx := vm.runCtx(); ctx != nil && ctx.Err() != nil {
		err = ctx.Err()
	}
	if frame == nil {
		if len(vm.Stack) > 0 {
			frame = vm.Stack[len(vm.Stack)-1]
		} else {
			return err
		}
	}
	return vm.errWrap(frame, "", err, bytecode.Instruction(0))
}
