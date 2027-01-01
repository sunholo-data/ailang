package eval

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/sunholo-data/ailang/internal/core"
)

type fakeGoCtxEff struct {
	ctx context.Context
}

func (f *fakeGoCtxEff) GoContext() context.Context { return f.ctx }

func spinBody() core.CoreExpr {
	return &core.If{
		Cond: bin("==", v("n"), ilit(-1)),
		Then: ilit(0),
		Else: call("spin", bin("+", v("n"), ilit(0))),
	}
}

func TestCoreEvaluator_CooperativeCancelTailLoopAndReuse(t *testing.T) {
	e := newTestEvaluator()
	spin := newRecFn(e.Env(), "spin", []string{"n"}, spinBody())

	ctx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer cancel()
	e.SetContext(ctx)

	start := time.Now()
	_, err := e.CallFunction(spin, []Value{&IntValue{Value: 5}})
	elapsed := time.Since(start)

	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("CallFunction(spin, 5) err = %v, want context.DeadlineExceeded", err)
	}
	if elapsed > 2*time.Second {
		t.Fatalf("CallFunction(spin, 5) took %v after 50ms timeout", elapsed)
	}

	// Evaluator must be reusable with a fresh context after cancellation.
	e.SetContext(context.Background())
	val, err := e.CallFunction(spin, []Value{&IntValue{Value: -1}})
	got := intResult(t, val, err)
	if got != 0 {
		t.Fatalf("spin(-1) = %d, want 0", got)
	}
}

func TestCoreEvaluator_CooperativeCancelViaEffContext(t *testing.T) {
	e := newTestEvaluator()
	spin := newRecFn(e.Env(), "spin", []string{"n"}, spinBody())

	ctx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer cancel()
	e.SetEffContext(&fakeGoCtxEff{ctx: ctx})

	_, err := e.CallFunction(spin, []Value{&IntValue{Value: 0}})
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("CallFunction via effContext err = %v, want context.DeadlineExceeded", err)
	}
}

func TestCoreEvaluator_AlreadyCanceledContextStopsImmediately(t *testing.T) {
	e := newTestEvaluator()
	spin := newRecFn(e.Env(), "spin", []string{"n"}, spinBody())

	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	e.SetContext(ctx)

	_, err := e.CallFunction(spin, []Value{&IntValue{Value: -1}})
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("CallFunction with canceled ctx err = %v, want context.Canceled", err)
	}
}
