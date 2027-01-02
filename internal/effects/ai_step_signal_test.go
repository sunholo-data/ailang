//go:build unix

package effects

import (
	"context"
	"os"
	"os/exec"
	"testing"
	"time"

	"github.com/sunholo-data/ailang/internal/eval"
	"github.com/sunholo-data/ailang/pkg/ai"
)

// Deliver a real interrupt only to a child test process, never to the suite.
func TestAIStepInterruptSignal(t *testing.T) {
	if os.Getenv("AILANG_TEST_STEP_SIGNAL") != "1" {
		deadline, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		cmd := exec.CommandContext(deadline, os.Args[0], "-test.run=^TestAIStepInterruptSignal$")
		cmd.Env = append(os.Environ(), "AILANG_TEST_STEP_SIGNAL=1")
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("signal helper: %v\n%s", err, out)
		}
		return
	}
	p := &blockedStepProvider{started: make(chan struct{}), release: make(chan struct{})}
	defer close(p.release)
	ctx := NewEffContext(nil)
	ctx.AI = NewLazyAIContext(func() (*AIContext, error) {
		return NewAIContext(NewStubAIHandler()).WithProviderHandler("openai", ai.NewHandler(p, "model"), nil), nil
	})
	exited := make(chan int, 1)
	stop := ctx.InstallWorkerSignalHandler(func(code int) { exited <- code })
	defer stop()
	done := make(chan *ai.AIError, 1)
	go func() {
		ctx := ctx.WithBudget(NewBudgetContext(nil))
		ctx.FnCaller = captureFnCaller(new([]eval.Value))
		_, _, err, _ := aiStreamDispatch(ctx, &eval.StringValue{Value: "openai/model"}, &eval.ListValue{}, &eval.ListValue{}, &eval.ListValue{}, nil, "stepWithStream", streamRecordPolicy{}, nil, encodeStreamChunk)
		done <- err
	}()
	select {
	case <-p.started:
	case err := <-done:
		t.Fatalf("step finished before signal: %v", err)
	}
	proc, err := os.FindProcess(os.Getpid())
	if err != nil {
		t.Fatal(err)
	}
	if err := proc.Signal(os.Interrupt); err != nil {
		t.Fatal(err)
	}
	select {
	case err := <-done:
		if err == nil || err.Code != "Cancelled" {
			t.Fatalf("expected cancelled stream, got %v", err)
		}
	case code := <-exited:
		t.Fatalf("exited %d before the program could handle cancellation", code)
	case <-time.After(3 * time.Second):
		t.Fatal("stream did not stop")
	}
	// A second signal ends the grace period even while the program is running.
	if err := proc.Signal(os.Interrupt); err != nil {
		t.Fatal(err)
	}
	select {
	case code := <-exited:
		if code != 130 {
			t.Fatalf("exit %d, want 130", code)
		}
	case <-time.After(time.Second):
		t.Fatal("second signal did not expedite exit")
	}
}
