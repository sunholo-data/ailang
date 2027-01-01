package eval

import (
	"context"
	"sync/atomic"
)

// evalStopMask controls how often evalCoreT checks the per-evaluation stop flag
// (every 256 Core expression evaluations).
const evalStopMask = 0xFF

// goContextProvider is implemented by *effects.EffContext so CoreEvaluator can
// observe GoCtx cancellation without importing internal/effects.
type goContextProvider interface {
	GoContext() context.Context
}

// SetContext binds a cancellation context to the evaluator. When nil, the
// evaluator falls back to its effect context's GoContext() if available.
func (e *CoreEvaluator) SetContext(ctx context.Context) {
	e.ctx = ctx
}

func (e *CoreEvaluator) runCtx() context.Context {
	if e.ctx != nil {
		return e.ctx
	}
	if p, ok := e.effContext.(goContextProvider); ok {
		return p.GoContext()
	}
	return nil
}

func noopEvalStop() {}

// armStop installs a per-evaluation stop flag wired to runCtx(). Nested calls
// reuse an already-armed outer flag. When no cancellable context is set, it
// allocates nothing and registers no callback.
func (e *CoreEvaluator) armStop() (func(), error) {
	ctx := e.runCtx()
	if ctx == nil {
		return noopEvalStop, nil
	}
	if err := ctx.Err(); err != nil {
		return noopEvalStop, err
	}
	if e.stopFlag != nil {
		return noopEvalStop, nil
	}
	if ctx.Done() == nil {
		return noopEvalStop, nil
	}
	flag := new(atomic.Bool)
	prev := e.stopFlag
	e.stopFlag = flag
	stop := context.AfterFunc(ctx, func() {
		flag.Store(true)
	})
	return func() {
		stop()
		e.stopFlag = prev
	}, nil
}

func (e *CoreEvaluator) checkStop() error {
	e.stopTick++
	if e.stopTick&evalStopMask == 0 && e.stopFlag.Load() {
		return e.stopErr()
	}
	return nil
}

func (e *CoreEvaluator) stopErr() error {
	if ctx := e.runCtx(); ctx != nil && ctx.Err() != nil {
		return ctx.Err()
	}
	return context.Canceled
}
