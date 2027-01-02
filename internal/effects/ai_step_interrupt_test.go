package effects

import (
	"context"
	"testing"
	"time"

	"github.com/sunholo-data/ailang/internal/eval"
	"github.com/sunholo-data/ailang/pkg/ai"
)

type blockedStepProvider struct {
	ai.Provider
	started chan struct{}
	release chan struct{}
}

func (p *blockedStepProvider) Step(ctx context.Context, req *ai.Request) (*ai.Response, error) {
	close(p.started)
	select {
	case <-ctx.Done():
		return nil, ctx.Err()
	case <-p.release:
		return &ai.Response{}, nil
	}
}

func (p *blockedStepProvider) StreamStep(ctx context.Context, req *ai.Request, _ func(ai.StreamChunk)) (*ai.Response, error) {
	return p.Step(ctx, req)
}

func TestAIStepCallerCancellation(t *testing.T) {
	parent, cancel := context.WithCancel(context.Background())
	defer cancel()
	p := &blockedStepProvider{started: make(chan struct{}), release: make(chan struct{})}
	defer close(p.release)
	ctx := &EffContext{GoCtx: parent, AI: NewAIContext(ai.NewHandler(p, "model"))}
	done := make(chan eval.Value, 1)
	go func() {
		out, _ := aiStep(ctx, []eval.Value{&eval.StringValue{}, &eval.ListValue{}, &eval.ListValue{}})
		done <- out
	}()
	select {
	case <-p.started:
	case <-time.After(3 * time.Second):
		t.Fatal("provider did not start")
	}
	cancel()
	select {
	case out := <-done:
		tagged := out.(*eval.TaggedValue)
		if tagged.CtorName != "Err" {
			t.Fatalf("expected Err, got %v", out)
		}
		rec := tagged.Fields[0].(*eval.RecordValue)
		if rec.Fields["code"].(*eval.StringValue).Value != "Cancelled" || rec.Fields["retryable"].(*eval.BoolValue).Value {
			t.Fatalf("expected non-retryable cancellation, got %v", out)
		}
	case <-time.After(time.Second):
		t.Fatal("provider step ignored caller cancellation")
	}
}
