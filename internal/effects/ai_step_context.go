package effects

import (
	"context"
	"sync"

	"github.com/sunholo-data/ailang/pkg/ai"
)

// Preserve the exact entry point for custom handlers, including a plain Step
// versus StepWithCache with no breakpoints.
type stepCall struct {
	plain, stream bool
	breakpoints   []ai.CacheBreakpoint
	opts          *ai.StepOptions
	onChunk       func(ai.StreamChunk)
}

func (c *AIContext) runStep(scope *EffContext, model string, messages []ai.Message, tools []ai.ToolSchema, call stepCall) (*ai.Response, error) {
	resolved, err := c.ready()
	if err != nil {
		return nil, err
	}
	handler, model, err := resolved.resolveRoute(model)
	if err != nil {
		return nil, err
	}
	var opts ai.StepOptions
	if call.opts != nil {
		opts = *call.opts
	}
	if h, ok := handler.(*ai.Handler); ok && scope != nil {
		ctx, finish := scope.beginStep()
		defer finish()
		var resp *ai.Response
		if ctx.Err() == nil {
			if call.stream {
				resp, err = h.StepWithStreamOptionsContext(ctx, model, messages, tools, call.breakpoints, opts, call.onChunk)
			} else {
				resp, err = h.StepWithOptionsContext(ctx, model, messages, tools, call.breakpoints, opts)
			}
		} else {
			err = ctx.Err()
		}
		if err != nil && ctx.Err() == context.Canceled {
			return nil, ai.NewAIErrorWithCause(ai.CodeCancelled, "AI step cancelled", false, context.Canceled)
		}
		return resp, err
	}

	if call.plain {
		return handler.Step(model, messages, tools)
	}
	if call.stream {
		if call.opts != nil {
			if h, ok := handler.(AIHandlerWithStreamOptions); ok {
				return h.StepWithStreamOptions(model, messages, tools, call.breakpoints, opts, call.onChunk)
			}
			if opts != (ai.StepOptions{}) {
				return nil, ai.NewAIError(ai.CodeCapabilityNotSupported, "stepWithStreamOptions: configured AI handler does not support per-call stream options", false)
			}
		}
		return handler.StepWithStream(model, messages, tools, call.breakpoints, call.onChunk)
	}
	if call.opts != nil {
		if h, ok := handler.(AIHandlerWithOptions); ok {
			return h.StepWithOptions(model, messages, tools, call.breakpoints, opts)
		}
		if opts != (ai.StepOptions{}) {
			return nil, ai.NewAIError(ai.CodeCapabilityNotSupported, "stepWithOptions: configured AI handler does not support per-call step options", false)
		}
	}
	return handler.StepWithCache(model, messages, tools, call.breakpoints)
}

// The CLI owns this registry for one run. Nested steps from stream callbacks
// and child budget scopes share it, without cancelling unrelated cleanup work.
type stepInterrupts struct {
	mu          sync.Mutex
	active      map[context.Context]context.CancelFunc
	interrupted bool
}

func (scope *EffContext) beginStep() (context.Context, func()) {
	parent := scope.GoCtx
	if parent == nil {
		parent = context.Background()
	}
	s := scope.stepSignals
	if s == nil {
		return parent, func() {}
	}
	ctx, cancel := context.WithCancel(parent)
	s.mu.Lock()
	if s.interrupted {
		cancel()
	} else {
		s.active[ctx] = cancel
	}
	s.mu.Unlock()
	return ctx, func() {
		s.mu.Lock()
		delete(s.active, ctx)
		s.mu.Unlock()
		cancel()
	}
}

func (s *stepInterrupts) interrupt() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if len(s.active) == 0 {
		return false
	}
	s.interrupted = true
	for _, cancel := range s.active {
		cancel()
	}
	return true
}
