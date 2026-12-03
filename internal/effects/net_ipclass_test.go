package effects

import (
	"net"
	"testing"
)

func TestEffectiveIP_UnwrapsEmbeddedIPv4(t *testing.T) {
	cases := map[string]string{
		"64:ff9b::a00:1":       "10.0.0.1",        // NAT64 well-known prefix
		"64:ff9b:1::a9fe:a9fe": "169.254.169.254", // NAT64 local-use prefix
		"::a00:1":              "10.0.0.1",        // IPv4-compatible
		"::ffff:100.64.0.1":    "100.64.0.1",      // IPv4-mapped
		"10.0.0.1":             "10.0.0.1",
		"2001:4860:4860::8888": "2001:4860:4860::8888", // ordinary IPv6 untouched
		"::1":                  "::1",                  // loopback keeps its IPv6 meaning
		"::":                   "::",
	}
	for in, want := range cases {
		got := EffectiveIP(net.ParseIP(in))
		if !got.Equal(net.ParseIP(want)) {
			t.Errorf("EffectiveIP(%s) = %s, want %s", in, got, want)
		}
	}
}

// validateIP must refuse every non-public address however it is written, and
// must still admit a public address, including one wrapped in NAT64 (a
// NAT64-only network reaches the public internet that way).
func TestValidateIP_NonPublicForms(t *testing.T) {
	p := destinationPolicy{kind: "NET", blockPrivate: true}
	deny := []string{
		"100.64.0.1", "100.100.100.100", "100.127.255.254", // 100.64.0.0/10
		"::ffff:100.64.0.1",
		"64:ff9b::a00:1", "64:ff9b::6440:1", "64:ff9b::7f00:1", "64:ff9b:1::a9fe:a9fe",
		"::a00:1", "::6440:1", "::7f00:1",
		"0.1.2.3",
	}
	for _, s := range deny {
		if err := p.validateIP(net.ParseIP(s)); err == nil {
			t.Errorf("validateIP(%s) = nil, want refusal", s)
		}
	}
	allow := []string{
		"8.8.8.8", "100.63.255.255", "100.128.0.0", // just outside 100.64/10
		"64:ff9b::808:808",     // NAT64 of a public address
		"2001:4860:4860::8888", // public IPv6
	}
	for _, s := range allow {
		if err := p.validateIP(net.ParseIP(s)); err != nil {
			t.Errorf("validateIP(%s) = %v, want allowed", s, err)
		}
	}
}
