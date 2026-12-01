package effects

import (
	"context"
	"github.com/sunholo-data/ailang/internal/ai"
	"strings"
	"testing"

	"github.com/sunholo-data/ailang/internal/eval"
)

type testEmbedder struct {
	Embedder
	calls int
	err   error
}

func (e *testEmbedder) Embed(string) ([]float32, error) {
	e.calls++
	return []float32{0.25, 0.5}, e.err
}

func TestAIEmbed(t *testing.T) {
	ctx := NewEffContext(nil)
	args := []eval.Value{&eval.StringValue{Value: "example"}}
	embedder := &testEmbedder{}
	ctx.Embedder = embedder
	if _, err := Call(ctx, "AI", "embed", args); err == nil || embedder.calls != 0 {
		t.Fatalf("denied call reached provider: %v, %d", err, embedder.calls)
	}
	ctx.Grant(NewCapability("AI"))
	zero := 0
	denied := ctx.WithBudget(NewBudgetContext(map[string]*int{"AI": &zero}))
	if _, err := Call(denied, "AI", "embed", args); err == nil || embedder.calls != 0 {
		t.Fatalf("budget denial reached provider: %v, %d", err, embedder.calls)
	}
	for _, test := range []struct {
		err  error
		want string
	}{
		{nil, "Ok([0.25, 0.5])"},
		{&ai.ProviderError{StatusCode: 401, Message: "Unauthorized"}, "AuthFailed"},
		{&ai.ProviderError{StatusCode: 429, Message: "Too Many Requests"}, "RateLimit"},
		{context.DeadlineExceeded, "Timeout"},
	} {
		embedder.err = test.err
		value, err := Call(ctx.Clone().(*EffContext), "AI", "embed", args)
		if err != nil || !strings.Contains(value.String(), test.want) {
			t.Fatalf("want %q, got %v, %v", test.want, value, err)
		}
	}
	ctx.Embedder = nil
	value, err := Call(ctx, "AI", "embed", args)
	if err != nil || !strings.Contains(value.String(), "ProviderNotFound") {
		t.Fatalf("got %v, %v", value, err)
	}
}
