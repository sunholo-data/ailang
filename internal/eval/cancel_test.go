package eval

import (
	"context"
	"errors"
	"runtime"
	"testing"
	"time"

	"github.com/sunholo-data/ailang/internal/core"
)

func TestCoreEvaluator_CancelTailRecursion(t *testing.T) {
	e := newTestEvaluator()
	// spin(x) = spin(x)
	env := NewEnvironment()
	spin := newRecFn(env, "spin", []string{"x"}, call("spin", v("x")))

	before := runtime.NumGoroutine()
	ctx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer cancel()
	e.SetContext(ctx)

	start := time.Now()
	_, err := e.CallFunction(spin, []Value{&IntValue{Value: 0}})
	elapsed := time.Since(start)

	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("err = %v, want context.DeadlineExceeded", err)
	}
	if elapsed > 2*time.Second {
		t.Fatalf("took %v, expected prompt cancellation near 50ms", elapsed)
	}

	// Clearing the context allows the same evaluator to run normal code cleanly.
	e.SetContext(nil)
	okFn := newRecFn(NewEnvironment(), "inc", []string{"x"}, bin("+", v("x"), ilit(1)))
	got, err := e.CallFunction(okFn, []Value{&IntValue{Value: 41}})
	if n := intResult(t, got, err); n != 42 {
		t.Fatalf("after timeout: inc(41) = %d, want 42", n)
	}

	if after := runtime.NumGoroutine(); after > before+1 {
		t.Errorf("unexpected goroutine growth: before=%d after=%d", before, after)
	}
}

func TestCoreEvaluator_CancelNonTailExponentialRecursion(t *testing.T) {
	e := newTestEvaluator()
	// slow(n) = if n <= 1 then n else slow(n - 1) + slow(n - 2)
	env := NewEnvironment()
	body := &core.If{
		Cond: bin("<=", v("n"), ilit(1)),
		Then: v("n"),
		Else: bin("+", call("slow", bin("-", v("n"), ilit(1))), call("slow", bin("-", v("n"), ilit(2)))),
	}
	slow := newRecFn(env, "slow", []string{"n"}, body)

	ctx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer cancel()
	e.SetContext(ctx)

	_, err := e.CallFunction(slow, []Value{&IntValue{Value: 60}})
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("err = %v, want context.DeadlineExceeded", err)
	}
}

func TestCoreEvaluator_AlreadyCancelled(t *testing.T) {
	e := newTestEvaluator()
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	e.SetContext(ctx)

	_, err := e.Eval(ilit(7))
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("Eval on cancelled ctx: err = %v, want context.Canceled", err)
	}
}

func TestCoreEvaluator_CancelCallAtDepth(t *testing.T) {
	e := newTestEvaluator()
	env := NewEnvironment()
	spin := newRecFn(env, "spin", []string{"x"}, call("spin", v("x")))

	ctx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer cancel()
	e.SetContext(ctx)

	_, _, err := e.CallAtDepth(spin, []Value{&IntValue{Value: 1}}, 0)
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("CallAtDepth err = %v, want context.DeadlineExceeded", err)
	}
}
