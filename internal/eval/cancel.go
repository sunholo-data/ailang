package eval

import (
	"context"
	"sync/atomic"
)

// SetContext sets a context whose cancellation or deadline stops evaluation.
// Passing nil clears the context.
func (e *CoreEvaluator) SetContext(ctx context.Context) {
	e.ctx = ctx
}

// Context returns the cancellation context configured via SetContext, or nil.
func (e *CoreEvaluator) Context() context.Context {
	return e.ctx
}

// armCancel binds a fresh per-run atomic stop flag to e.ctx for the duration
// of a top-level evaluation entry point. Nested entries (such as a builtin
// callback re-entering CallFunction) reuse the outer flag. Uncancellable
// contexts (nil or ctx.Done() == nil) perform zero allocations.
func (e *CoreEvaluator) armCancel() (func(), error) {
	if e.stopFlag != nil {
		if e.stopFlag.Load() {
			return func() {}, e.cancelErr()
		}
		return func() {}, nil
	}
	ctx := e.ctx
	if ctx == nil || ctx.Done() == nil {
		return func() {}, nil
	}
	if err := ctx.Err(); err != nil {
		return func() {}, err
	}
	flag := &atomic.Bool{}
	stop := context.AfterFunc(ctx, func() { flag.Store(true) })
	e.stopFlag = flag
	e.cancelTick = 0
	return func() {
		stop()
		e.stopFlag = nil
	}, nil
}

func (e *CoreEvaluator) cancelErr() error {
	if e.ctx != nil {
		if err := e.ctx.Err(); err != nil {
			return err
		}
	}
	return context.Canceled
}
