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
	calls      int
	batchCalls int
	lastBatch  []string
	batchVecs  [][]float32
	err        error
}

func (e *testEmbedder) Embed(string) ([]float32, error) {
	e.calls++
	return []float32{0.25, 0.5}, e.err
}

func (e *testEmbedder) EmbedBatch(texts []string) ([][]float32, error) {
	e.batchCalls++
	e.lastBatch = append([]string(nil), texts...)
	if e.err != nil {
		return nil, e.err
	}
	if e.batchVecs != nil {
		return e.batchVecs, nil
	}
	out := make([][]float32, len(texts))
	for i := range texts {
		out[i] = []float32{float32(i) + 0.25, 0.5}
	}
	return out, nil
}

func (e *testEmbedder) ModelName() string { return "test:embed" }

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

func TestAIEmbedBatch(t *testing.T) {
	ctx := NewEffContext(nil)
	listArg := func(items ...string) []eval.Value {
		elems := make([]eval.Value, len(items))
		for i, s := range items {
			elems[i] = &eval.StringValue{Value: s}
		}
		return []eval.Value{&eval.ListValue{Elements: elems}}
	}
	embedder := &testEmbedder{}
	ctx.Embedder = embedder

	// Denied without AI capability.
	if _, err := Call(ctx, "AI", "embedBatch", listArg("a", "b")); err == nil || embedder.batchCalls != 0 {
		t.Fatalf("denied call reached provider: %v, %d", err, embedder.batchCalls)
	}
	ctx.Grant(NewCapability("AI"))

	// Denied when AI budget is exhausted.
	zero := 0
	denied := ctx.WithBudget(NewBudgetContext(map[string]*int{"AI": &zero}))
	if _, err := Call(denied, "AI", "embedBatch", listArg("a", "b")); err == nil || embedder.batchCalls != 0 {
		t.Fatalf("budget denial reached provider: %v, %d", err, embedder.batchCalls)
	}

	// Empty list with configured embedder returns Ok([]) without calling provider.
	value, err := Call(ctx.Clone().(*EffContext), "AI", "embedBatch", listArg())
	if err != nil || value.String() != "Ok([])" || embedder.batchCalls != 0 {
		t.Fatalf("empty batch: got %v, %v, calls=%d", value, err, embedder.batchCalls)
	}

	// Happy path + classified provider errors.
	for _, test := range []struct {
		err  error
		want string
	}{
		{nil, "Ok([[0.25, 0.5], [1.25, 0.5]])"},
		{&ai.ProviderError{StatusCode: 401, Message: "Unauthorized"}, "AuthFailed"},
		{&ai.ProviderError{StatusCode: 429, Message: "Too Many Requests"}, "RateLimit"},
		{context.DeadlineExceeded, "Timeout"},
	} {
		embedder.err = test.err
		value, err := Call(ctx.Clone().(*EffContext), "AI", "embedBatch", listArg("a", "b"))
		if err != nil || !strings.Contains(value.String(), test.want) {
			t.Fatalf("want %q, got %v, %v", test.want, value, err)
		}
	}

	// Count mismatch from provider returns ProtocolError.
	embedder.err = nil
	embedder.batchVecs = [][]float32{{0.1}}
	value, err = Call(ctx.Clone().(*EffContext), "AI", "embedBatch", listArg("a", "b"))
	if err != nil || !strings.Contains(value.String(), "ProtocolError") {
		t.Fatalf("count mismatch: want ProtocolError, got %v, %v", value, err)
	}

	// Unconfigured embedder fails loudly even on empty input.
	ctx.Embedder = nil
	for _, args := range [][]eval.Value{listArg("a"), listArg()} {
		value, err := Call(ctx, "AI", "embedBatch", args)
		if err != nil || !strings.Contains(value.String(), "ProviderNotFound") {
			t.Fatalf("unconfigured embedder: want ProviderNotFound, got %v, %v", value, err)
		}
	}
}

type memEmbedCache struct {
	data map[string][]float32
}

func (m *memEmbedCache) GetCachedEmbedding(key, _ string, _ int64) ([]float32, error) {
	return m.data[key], nil
}

func (m *memEmbedCache) PutCachedEmbedding(key, _ string, vector []float32, _, _ int64) error {
	m.data[key] = vector
	return nil
}

func (m *memEmbedCache) CollectCachedEmbeddings(_ int64) error { return nil }

func TestCachedEmbedder_EmbedBatch(t *testing.T) {
	base := &testEmbedder{}
	cache := &memEmbedCache{data: map[string][]float32{}}
	ce := NewCachedEmbedder(base, cache, "ollama", 0)

	// Warm cache with "b".
	if _, err := ce.Embed("b"); err != nil {
		t.Fatal(err)
	}
	if base.calls != 1 {
		t.Fatalf("expected 1 single embed call, got %d", base.calls)
	}

	// Batch ["a", "b", "c"] should only send ["a", "c"] in one EmbedBatch call.
	vecs, err := ce.EmbedBatch([]string{"a", "b", "c"})
	if err != nil {
		t.Fatalf("EmbedBatch: %v", err)
	}
	if base.batchCalls != 1 || len(base.lastBatch) != 2 || base.lastBatch[0] != "a" || base.lastBatch[1] != "c" {
		t.Fatalf("unexpected underlying batch call: calls=%d lastBatch=%v", base.batchCalls, base.lastBatch)
	}
	if len(vecs) != 3 || vecs[0][0] != 0.25 || vecs[1][0] != 0.25 || vecs[2][0] != 1.25 {
		t.Fatalf("unexpected vectors: %v", vecs)
	}

	// Second identical batch hits cache completely (0 additional provider calls).
	if _, err := ce.EmbedBatch([]string{"a", "b", "c"}); err != nil {
		t.Fatalf("second EmbedBatch: %v", err)
	}
	if base.batchCalls != 1 {
		t.Fatalf("expected cached second batch to make 0 new calls, total=%d", base.batchCalls)
	}
}
