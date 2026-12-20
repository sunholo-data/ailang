package gemini

import (
	"net/http"
	"testing"
	"time"

	"github.com/sunholo-data/ailang/internal/ai"
)

func TestClientHTTPTimeout_DefaultAndOverrides(t *testing.T) {
	c := NewClient("test-key")
	if c.httpClient == nil || c.httpClient == http.DefaultClient {
		t.Fatal("NewClient must not default to http.DefaultClient")
	}
	if c.HTTPTimeout() != ai.DefaultHTTPTimeout || c.HTTPTimeout() <= 0 {
		t.Fatalf("default timeout = %v, want %v (> 0)", c.HTTPTimeout(), ai.DefaultHTTPTimeout)
	}

	vc, err := NewVertexAIClient("test-project", WithLocation("global"))
	if err != nil {
		t.Fatalf("NewVertexAIClient: %v", err)
	}
	if vc.httpClient == nil || vc.httpClient == http.DefaultClient {
		t.Fatal("NewVertexAIClient must not default to http.DefaultClient")
	}
	if vc.HTTPTimeout() != ai.DefaultHTTPTimeout || vc.HTTPTimeout() <= 0 {
		t.Fatalf("vertex default timeout = %v, want %v (> 0)", vc.HTTPTimeout(), ai.DefaultHTTPTimeout)
	}

	withTimeout := NewClient("test-key", WithHTTPTimeout(25*time.Second))
	if withTimeout.HTTPTimeout() != 25*time.Second {
		t.Fatalf("WithHTTPTimeout = %v, want 25s", withTimeout.HTTPTimeout())
	}
	if http.DefaultClient.Timeout != 0 {
		t.Fatalf("http.DefaultClient.Timeout mutated to %v", http.DefaultClient.Timeout)
	}

	custom := &http.Client{Timeout: 7 * time.Second}
	withCustom := NewClient("test-key", WithHTTPClient(custom))
	if withCustom.httpClient != custom || withCustom.HTTPTimeout() != 7*time.Second {
		t.Fatalf("WithHTTPClient not respected: client=%p timeout=%v", withCustom.httpClient, withCustom.HTTPTimeout())
	}
}
