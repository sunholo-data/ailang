package wire

import (
	"net/http"
	"strings"
	"testing"

	"github.com/sunholo-data/ailang/internal/config"
)

// The one behaviour the SDK had and this client drops: it signed requests to
// ollama.com with the `ollama signin` device key. An unsigned request there
// would 401 far from its cause, so the client refuses the host up front.
func TestNewClientRefusesOllamaCom(t *testing.T) {
	for _, host := range []string{"ollama.com", "https://ollama.com", "http://ollama.com:8080", "  'ollama.com'  "} {
		t.Run(host, func(t *testing.T) {
			t.Setenv(config.EnvOllamaHost, host)
			c, err := ClientFromEnvironment()
			if err == nil || c != nil {
				t.Fatalf("ClientFromEnvironment() with OLLAMA_HOST=%q = (%v, %v), want a refusal", host, c, err)
			}
			if !strings.Contains(err.Error(), "OLLAMA_HOST") || !strings.Contains(err.Error(), "ollama.com") {
				t.Errorf("refusal should name the host and the fix, got %q", err)
			}
		})
	}
}

func TestNewClientAcceptsOtherHosts(t *testing.T) {
	for _, host := range []string{"", "127.0.0.1:11434", "https://ollama.example.com", "http://api.ollama.com.internal:1"} {
		if _, err := NewClient(ParseHost(host), http.DefaultClient); err != nil {
			t.Errorf("NewClient(%q) = %v, want ok", host, err)
		}
	}
}

// The SDK replaced an unusable port with the scheme's default, so a typo in
// OLLAMA_HOST silently reached a different server (#2215). The client refuses
// it up front instead.
func TestNewClientRefusesInvalidPort(t *testing.T) {
	for _, tc := range []struct{ host, port string }{
		{"10.0.0.5:99999", "99999"},
		{"http://10.0.0.5:65536", "65536"},
		{"http://10.0.0.5:-1", "-1"},
		{"https://ollama.example.com:https", "https"},
		{"[::1]:114344", "114344"},
		{"http://localhost:11436?harness=motoko", "11436?harness=motoko"},
	} {
		t.Run(tc.host, func(t *testing.T) {
			t.Setenv(config.EnvOllamaHost, tc.host)
			c, err := ClientFromEnvironment()
			if err == nil || c != nil {
				t.Fatalf("ClientFromEnvironment() with OLLAMA_HOST=%q = (%v, %v), want a refusal", tc.host, c, err)
			}
			if !strings.Contains(err.Error(), "OLLAMA_HOST") || !strings.Contains(err.Error(), `"`+tc.port+`"`) {
				t.Errorf("refusal should name the port and the fix, got %q", err)
			}
		})
	}
}

// A user:password@host value parses as host "user" and port "password@host";
// the refusal must not print the password.
func TestInvalidPortErrorHidesCredentials(t *testing.T) {
	_, err := NewClient(ParseHost("http://user:hunter2@10.0.0.5"), http.DefaultClient)
	if err == nil {
		t.Fatal("want a refusal")
	}
	if strings.Contains(err.Error(), "hunter2") {
		t.Errorf("error prints the password: %q", err)
	}
}

func TestNewClientAcceptsPortBounds(t *testing.T) {
	for host, want := range map[string]string{
		"10.0.0.5:65535":   "10.0.0.5:65535",
		"10.0.0.5:0":       "10.0.0.5:0",
		"10.0.0.5:":        "10.0.0.5:11434", // no port given: the default applies
		"http://10.0.0.5:": "10.0.0.5:80",
	} {
		u := ParseHost(host)
		if u.Host != want {
			t.Errorf("ParseHost(%q).Host = %q, want %q", host, u.Host, want)
		}
		if _, err := NewClient(u, http.DefaultClient); err != nil {
			t.Errorf("NewClient(%q) = %v, want ok", host, err)
		}
	}
}

// Zero-value and null arguments marshal the way the SDK's did: {} when the
// arguments were never set, null when they were decoded from JSON null.
func TestToolCallFunctionArgumentsZeroAndNull(t *testing.T) {
	var zero ToolCallFunctionArguments
	if got := zero.String(); got != "{}" {
		t.Errorf("zero String() = %q, want {}", got)
	}
	var fromNull ToolCallFunctionArguments
	if err := fromNull.UnmarshalJSON([]byte("null")); err != nil {
		t.Fatal(err)
	}
	if got := fromNull.String(); got != "null" {
		t.Errorf("null String() = %q, want null", got)
	}
}
