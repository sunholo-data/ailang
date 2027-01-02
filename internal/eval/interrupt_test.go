package eval

import (
	"errors"
	"testing"
	"time"

	"github.com/sunholo-data/ailang/internal/core"
)

func TestInterruptStopsTheEvaluator(t *testing.T) {
	env := NewEnvironment()
	// loop(i) = loop(i), and tree(i) = tree(i - 1) + tree(i - 1) down to 0.
	loop := newRecFn(env, "loop", []string{"i"}, call("loop", v("i")))
	less := call("tree", bin("-", v("i"), ilit(1)))
	tree := newRecFn(env, "tree", []string{"i"}, &core.If{
		Cond: bin("==", v("i"), ilit(0)), Then: ilit(1), Else: bin("+", less, less),
	})
	for name, fn := range map[string]*FunctionValue{"tail calls": loop, "nested calls": tree} {
		t.Run(name, func(t *testing.T) {
			e, stop := newTestEvaluator(), &Interrupt{}
			e.SetInterrupt(stop)
			defer time.AfterFunc(50*time.Millisecond, stop.Raise).Stop()
			if _, err := e.CallFunction(fn, []Value{&IntValue{Value: 200}}); !errors.Is(err, ErrInterrupted) {
				t.Fatalf("err = %v, want ErrInterrupted", err)
			}
			if _, err := e.Fork().CallFunction(fn, []Value{&IntValue{Value: 200}}); !errors.Is(err, ErrInterrupted) {
				t.Fatalf("a fork: err = %v, want ErrInterrupted", err)
			}
			stop.Clear()
			if got, err := e.CallFunction(tree, []Value{&IntValue{Value: 3}}); intResult(t, got, err) != 8 {
				t.Errorf("after Clear: tree(3) = %v, want 8", got)
			}
		})
	}
}

func TestInterruptNilIsNeverRaised(t *testing.T) {
	if (*Interrupt)(nil).Raised() {
		t.Error("a nil Interrupt is raised")
	}
}
