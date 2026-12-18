package configdriven

import (
	"context"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"

	"github.com/sunholo-data/ailang/internal/ai"
	"github.com/sunholo-data/ailang/internal/pkg"
)

func TestFrozenAuthEnvironment_MissingDoesNotAdoptLateCredential(t *testing.T) {
	t.Setenv("FROZEN_AUTH_TEST_KEY", "")
	var requests atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests.Add(1)
		w.Write([]byte(`{"text":"unexpected"}`))
	}))
	defer server.Close()
	spec := &pkg.AIProviderSpec{Name: "frozen", Endpoint: server.URL, RequestShape: "simple_completion", ResponsePath: "$.text", Auth: pkg.AIProviderAuth{Type: "bearer", Env: "FROZEN_AUTH_TEST_KEY"}}
	provider := New(spec, WithFrozenAuthEnvironment())
	t.Setenv("FROZEN_AUTH_TEST_KEY", "late-key")
	if _, err := provider.Generate(context.Background(), &ai.Request{Model: "test", UserPrompt: "hi"}); err == nil {
		t.Fatal("adopted late credential")
	}
	if requests.Load() != 0 {
		t.Fatal("missing auth contacted provider")
	}
	// An explicit eager provider retains its original per-call environment behavior.
	if _, err := New(spec).Generate(context.Background(), &ai.Request{Model: "test", UserPrompt: "hi"}); err != nil {
		t.Fatal(err)
	}
	if requests.Load() != 1 {
		t.Fatalf("requests=%d", requests.Load())
	}
}

func TestFrozenAuthEnvironment_StreamRequestUsesSameSnapshot(t *testing.T) {
	t.Setenv("FROZEN_STREAM_KEY", "selected-stream-key")
	spec := &pkg.AIProviderSpec{Name: "frozen", Endpoint: "http://127.0.0.1:1", RequestShape: "simple_completion", ResponsePath: "$.text", AuthHeaders: map[string]string{"X-Auth": "prefix ${FROZEN_STREAM_KEY}"}, Capabilities: pkg.AIProviderCapabilities{Streaming: true}, Streaming: pkg.AIProviderStreaming{Enabled: true}}
	provider := New(spec, WithFrozenAuthEnvironment())
	t.Setenv("FROZEN_STREAM_KEY", "late-stream-key")
	messages := `[{"role":"user","content":"hi"}]`
	frozen, err := provider.BuildStreamRequest("test", messages)
	if err != nil {
		t.Fatal(err)
	}
	eager, err := BuildStreamRequest(spec, "test", messages)
	if err != nil {
		t.Fatal(err)
	}
	find := func(req *StreamRequest) string {
		for _, header := range req.Headers {
			if header.Name == "X-Auth" {
				return header.Value
			}
		}
		return ""
	}
	if find(frozen) != "prefix selected-stream-key" || find(eager) != "prefix late-stream-key" {
		t.Fatalf("frozen=%q eager=%q", find(frozen), find(eager))
	}
}

func TestFrozenAuthEnvironment_AWSSigV4_CapturesAWSEnv(t *testing.T) {
	t.Setenv("AWS_ACCESS_KEY_ID", "AKIAFROZEN")
	t.Setenv("AWS_SECRET_ACCESS_KEY", "secret-frozen")
	t.Setenv("AWS_REGION", "us-east-1")

	var gotAuth string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotAuth = r.Header.Get("Authorization")
		_, _ = w.Write([]byte(`{"text":"ok"}`))
	}))
	defer server.Close()

	spec := &pkg.AIProviderSpec{
		SchemaVersion: 1,
		Name:          "bedrock-frozen",
		Endpoint:      server.URL,
		RequestShape:  "simple_completion",
		ResponsePath:  "$.text",
		Auth: pkg.AIProviderAuth{
			Type:        "aws-sigv4",
			Service:     "bedrock",
			Credentials: "env",
		},
	}

	p := New(spec, WithFrozenAuthEnvironment())

	// Mutate env after freeze; frozen provider must keep AKIAFROZEN / us-east-1.
	t.Setenv("AWS_ACCESS_KEY_ID", "AKIALATE")
	t.Setenv("AWS_SECRET_ACCESS_KEY", "secret-late")
	t.Setenv("AWS_REGION", "eu-west-1")

	if _, err := p.Generate(context.Background(), &ai.Request{Model: "m", UserPrompt: "hi"}); err != nil {
		t.Fatalf("frozen Generate failed: %v", err)
	}
	if !containsAll(gotAuth, "Credential=AKIAFROZEN/", "/us-east-1/bedrock/aws4_request") {
		t.Fatalf("frozen provider did not use frozen AWS env: %q", gotAuth)
	}
}

func TestFrozenAuthEnvironment_TokenSource_CapturesAzureAndTokenHeaders(t *testing.T) {
	var gotIdentityHdr string
	idServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotIdentityHdr = r.Header.Get("X-IDENTITY-HEADER")
		_, _ = w.Write([]byte(`{"access_token":"frozen-tok","expires_in":"3600"}`))
	}))
	defer idServer.Close()

	t.Setenv("IDENTITY_ENDPOINT", idServer.URL)
	t.Setenv("IDENTITY_HEADER", "frozen-msi-hdr")

	aiServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"text":"ok"}`))
	}))
	defer aiServer.Close()

	spec := &pkg.AIProviderSpec{
		SchemaVersion: 1,
		Name:          "azure-frozen",
		Endpoint:      aiServer.URL,
		RequestShape:  "simple_completion",
		ResponsePath:  "$.text",
		Auth: pkg.AIProviderAuth{
			Type:     "token-source",
			Source:   "azure-imds",
			Resource: "https://cognitiveservices.azure.com/",
		},
	}

	p := New(spec, WithFrozenAuthEnvironment())
	t.Setenv("IDENTITY_HEADER", "late-msi-hdr")

	if _, err := p.Generate(context.Background(), &ai.Request{Model: "m", UserPrompt: "hi"}); err != nil {
		t.Fatalf("frozen Generate failed: %v", err)
	}
	if gotIdentityHdr != "frozen-msi-hdr" {
		t.Fatalf("IDENTITY_HEADER = %q, want frozen-msi-hdr", gotIdentityHdr)
	}
}

func containsAll(s string, subs ...string) bool {
	for _, sub := range subs {
		found := false
		for i := 0; i+len(sub) <= len(s); i++ {
			if s[i:i+len(sub)] == sub {
				found = true
				break
			}
		}
		if !found {
			return false
		}
	}
	return true
}
