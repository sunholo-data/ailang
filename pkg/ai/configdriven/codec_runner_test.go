package configdriven

import (
	"context"
	"strings"
	"testing"

	"github.com/sunholo-data/ailang/internal/pkg"
	"github.com/sunholo-data/ailang/pkg/ai"
)

func TestPackageCodecRunner_DelegatesWithTransportTarget(t *testing.T) {
	spec := &pkg.AIProviderSpec{
		SchemaVersion: pkg.AIProviderSchemaV2,
		Name:          "openai-responses",
		Endpoint:      "https://api.openai.com/v1",
		AllowedPaths:  []string{"/responses"},
		RequestShape:  "package",
		CodecPackage:  "sunholo/openai_responses",
		CodecModule:   "sunholo/openai_responses/adapter",
	}

	// Without runner: fails loudly with CodeCapabilityNotSupported.
	pNoRunner := New(spec)
	if _, err := pNoRunner.Step(context.Background(), &ai.Request{Model: "gpt-6-luna"}); err == nil || !strings.Contains(err.Error(), "no PackageCodecRunner configured") {
		t.Fatalf("expected explicit missing-runner error, got %v", err)
	}

	// With runner: receives codec metadata + confined TransportTarget + request.
	var got PackageCodecRequest
	p := New(spec, WithPackageCodecRunner(func(_ context.Context, req PackageCodecRequest) (*ai.Response, error) {
		got = req
		return &ai.Response{Text: "ok", Model: req.Request.Model}, nil
	}))
	resp, err := p.Step(context.Background(), &ai.Request{Model: "gpt-6-luna"})
	if err != nil {
		t.Fatalf("Step with PackageCodecRunner: %v", err)
	}
	if resp.Text != "ok" {
		t.Fatalf("got text=%q, want ok", resp.Text)
	}
	if got.CodecPackage != spec.CodecPackage || got.CodecModule != spec.CodecModule {
		t.Fatalf("codec metadata mismatch: %+v", got)
	}
	if got.Target.BaseURL != spec.Endpoint || len(got.Target.AllowedPaths) != 1 || got.Target.AllowedPaths[0] != "/responses" {
		t.Fatalf("transport target mismatch: %+v", got.Target)
	}
}
