package openrouter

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
