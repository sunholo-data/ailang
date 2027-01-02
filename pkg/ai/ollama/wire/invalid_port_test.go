package wire

import (
	"net/http"
	"strings"
	"testing"

	"github.com/sunholo-data/ailang/internal/config"
)

// The SDK replaced an unusable port with the scheme's default, so
// OLLAMA_HOST=http://10.0.0.5:99999 silently talked to port 80 of that host.
// The client refuses it instead, naming the port and the variable (#2215).
func TestNewClientRefusesInvalidPort(t *testing.T) {
	for host, port := range map[string]string{
		"http://10.0.0.5:99999":  "99999",
		"http://10.0.0.5:-1":     "-1",
		"https://10.0.0.5:65536": "65536",
		"127.0.0.1:1143a":        "1143a",
		"[::1]:99999":            "99999",
		"10.0.0.5:99999/v1":      "99999",
		` "localhost:99999" `:    "99999",
	} {
		t.Run(host, func(t *testing.T) {
			t.Setenv(config.EnvOllamaHost, host)
			c, err := ClientFromEnvironment()
			if err == nil {
				t.Fatalf("ClientFromEnvironment() with OLLAMA_HOST=%q uses %s, want a refusal", host, c.base)
			}
			if c != nil {
				t.Errorf("client = %v, want nil with the error", c)
			}
			for _, want := range []string{"OLLAMA_HOST", `"` + port + `"`} {
				if !strings.Contains(err.Error(), want) {
					t.Errorf("error %q does not mention %s", err, want)
				}
			}
		})
	}
}

// An explicit endpoint takes the same path as OLLAMA_HOST.
func TestNewClientRefusesInvalidPortInExplicitEndpoint(t *testing.T) {
	t.Setenv(config.EnvOllamaHost, "")
	if c, err := NewClient(ResolveHost("http://10.0.0.5:99999"), http.DefaultClient); err == nil {
		t.Fatalf("NewClient uses %s, want a refusal", c.base)
	}
}

// Leaving the port out still means the default, and the range ends are valid.
func TestNewClientAcceptsValidAndAbsentPorts(t *testing.T) {
	for host, want := range map[string]string{
		"10.0.0.5":         "http://10.0.0.5:11434",
		"10.0.0.5:":        "http://10.0.0.5:11434",
		"http://10.0.0.5:": "http://10.0.0.5:80",
		"https://10.0.0.5": "https://10.0.0.5:443",
		"10.0.0.5:1":       "http://10.0.0.5:1",
		"10.0.0.5:65535":   "http://10.0.0.5:65535",
	} {
		c, err := NewClient(ParseHost(host), http.DefaultClient)
		if err != nil {
			t.Errorf("NewClient(%q) = %v, want ok", host, err)
			continue
		}
		if got := c.base.String(); got != want {
			t.Errorf("NewClient(%q) uses %s, want %s", host, got, want)
		}
	}
}
