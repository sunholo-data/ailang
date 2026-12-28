package configdriven

import (
	"testing"

	"github.com/sunholo-data/ailang/internal/pkg"
)

func TestTransportTarget_PropagatesAllowedPathsAndAuth(t *testing.T) {
	t.Setenv("TEST_PKG_KEY", "sk-v2")
	p := New(&pkg.AIProviderSpec{
		SchemaVersion: pkg.AIProviderSchemaV2,
		Name:          "pkg-openai",
		Endpoint:      "https://api.example/v1",
		AllowedPaths:  []string{"/responses"},
		RequestShape:  "package",
		CodecPackage:  "sunholo/openai_responses",
		CodecModule:   "sunholo/openai_responses/adapter",
		Auth:          pkg.AIProviderAuth{Type: "bearer", Env: "TEST_PKG_KEY"},
	})
	target := p.TransportTarget()
	if target.Provider != "pkg-openai" || target.BaseURL != "https://api.example/v1" {
		t.Fatalf("unexpected target: %+v", target)
	}
	if len(target.AllowedPaths) != 1 || target.AllowedPaths[0] != "/responses" {
		t.Fatalf("AllowedPaths = %v, want [/responses]", target.AllowedPaths)
	}
	hdrs, err := target.AuthHeaders()
	if err != nil {
		t.Fatalf("AuthHeaders: %v", err)
	}
	if got := hdrs.Get("Authorization"); got != "Bearer sk-v2" {
		t.Fatalf("Authorization = %q, want Bearer sk-v2", got)
	}
}
