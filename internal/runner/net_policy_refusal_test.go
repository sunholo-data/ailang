package runner

import (
	"strings"
	"testing"
)

// #3052. The address passes the domain allowlist but fails IP validation
// before dialing. Keep the existing Transport payload for exhaustive matches.
func TestNetPolicyRefusal(t *testing.T) {
	unsetenv(t, "AILANG_NET_ALLOW_PRIVATE_CIDRS")
	unsetenv(t, "AILANG_NET_ALLOW_PRIVATE_HOSTS")
	file := writeProgram(t, "refusal.ail", `module refusal
import std/net (httpRequest, isPolicyRefusal, Transport, DisallowedHost, InvalidHeader, BodyTooLarge)

export func main() -> bool ! {Net} =
  match httpRequest("GET", "http://192.168.1.1/", [], "") {
    Ok(_) => false,
    Err(e) => match e {
      Transport(msg) =>
        isPolicyRefusal(e) &&
        isPolicyRefusal(DisallowedHost("blocked.example")) &&
        isPolicyRefusal(Transport("E_NET_DOMAIN_BLOCKED: redirect")) &&
        isPolicyRefusal(Transport("E_NET_DNS_REBINDING: blocked IP")) &&
        isPolicyRefusal(Transport("E_NET_PROTOCOL_BLOCKED: http")) &&
        isPolicyRefusal(Transport("E_NET_PROXY_REFUSED: restricted mode")) &&
        not isPolicyRefusal(Transport("E_NET_DNS_FAILED: lookup failed")) &&
        not isPolicyRefusal(Transport("timeout: E_NET_IP_BLOCKED: embedded text")) &&
        not isPolicyRefusal(InvalidHeader("Host")) &&
        not isPolicyRefusal(BodyTooLarge("limit")),
      _ => false
    }
  }
`)
	opts := Options{
		Filename: file, Entry: "main", ArgsJSON: "null", Caps: "Net", Quiet: true,
		Net: NetOptions{AllowHTTP: true, AllowDomains: "192.168.1.1"},
	}
	for _, evaluator := range []bool{false, true} {
		opts.Evaluator, opts.StrictBytecode = evaluator, !evaluator
		r := runWithDefault(t, true, opts)
		if r.code != 0 || strings.TrimSpace(r.out) != "true" {
			t.Errorf("evaluator=%t: %+v", evaluator, r)
		}
	}
}
