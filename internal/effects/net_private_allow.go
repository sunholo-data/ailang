package effects

import (
	"fmt"
	"net"
	"strings"
)

// M-NET-PUBLIC-PRIVATE-ALLOWLIST: operator-controlled allowlist for private
// CIDRs and private hostnames (e.g. Azure Private Link / AWS PrivateLink
// endpoints) under Net[scope=public] and bare Net.
//
// Security invariants:
//   - Off by default (empty slices admit no private IPs).
//   - Only relaxes RFC 1918, IPv6 ULA (fc00::/7), and CGNAT/Tailscale
//     (100.64.0.0/10) checks.
//   - Cloud metadata (169.254.169.254, fd00:ec2::254), loopback, link-local,
//     0.0.0.0/8, unspecified, and multicast addresses are NEVER admitted by
//     these allowlists.

// ParsePrivateCIDR parses one operator private-CIDR entry: either a CIDR
// ("10.20.0.0/16", "fd12:3456::/32") or a bare IP literal ("10.20.1.5",
// normalized to /32 or /128).
func ParsePrivateCIDR(raw string) (*net.IPNet, error) {
	s := strings.TrimSpace(raw)
	if s == "" {
		return nil, fmt.Errorf("empty CIDR entry")
	}
	if strings.Contains(s, "/") {
		_, ipNet, err := net.ParseCIDR(s)
		if err != nil {
			return nil, fmt.Errorf("invalid CIDR %q: %w", raw, err)
		}
		return ipNet, nil
	}
	ip := net.ParseIP(s)
	if ip == nil {
		return nil, fmt.Errorf("invalid IP or CIDR %q", raw)
	}
	if v4 := ip.To4(); v4 != nil {
		return &net.IPNet{IP: v4, Mask: net.CIDRMask(32, 32)}, nil
	}
	return &net.IPNet{IP: ip.To16(), Mask: net.CIDRMask(128, 128)}, nil
}

// ParsePrivateHost parses one operator private-host entry: an exact hostname
// ("storage.internal") or a label-boundary wildcard ("*.privatelink.blob.core.windows.net").
// Rejects empty strings, paths, ports, bare "*", loopback names, and IP literals.
func ParsePrivateHost(raw string) (string, error) {
	s := normalizeHost(raw)
	if s == "" {
		return "", fmt.Errorf("empty host entry")
	}
	if strings.ContainsAny(s, "/:") {
		return "", fmt.Errorf("%q is not a hostname or *.wildcard (no scheme, path, or port)", raw)
	}
	if s == "*" || s == "*." {
		return "", fmt.Errorf("%q: bare wildcard is not allowed", raw)
	}
	if strings.Contains(s, "*") {
		if !strings.HasPrefix(s, "*.") || strings.Contains(s[2:], "*") || len(s) <= 2 {
			return "", fmt.Errorf("%q: wildcard must be of the form *.example.com", raw)
		}
	}
	if net.ParseIP(s) != nil {
		return "", fmt.Errorf("%q is an IP literal; use --net-allow-private-cidrs instead", raw)
	}
	if IsLoopbackEntryHost(s) {
		return "", fmt.Errorf("%q is a loopback host; use --net-allow-localhost instead", raw)
	}
	return s, nil
}

// parsePrivateCIDRs parses CIDR entries, dropping malformed ones (fail closed).
func parsePrivateCIDRs(raw []string) []*net.IPNet {
	if len(raw) == 0 {
		return nil
	}
	out := make([]*net.IPNet, 0, len(raw))
	for _, entry := range raw {
		ipNet, err := ParsePrivateCIDR(entry)
		if err != nil {
			continue
		}
		out = append(out, ipNet)
	}
	return out
}

// parsePrivateHosts parses hostname patterns, dropping malformed ones (fail closed).
func parsePrivateHosts(raw []string) []string {
	if len(raw) == 0 {
		return nil
	}
	out := make([]string, 0, len(raw))
	for _, entry := range raw {
		h, err := ParsePrivateHost(entry)
		if err != nil {
			continue
		}
		out = append(out, h)
	}
	return out
}

// isAllowedPrivateHost reports whether hostname (non-literal DNS name) matches
// an operator-allowlisted private hostname or *.suffix wildcard.
func isAllowedPrivateHost(hostname string, patterns []string) bool {
	if len(patterns) == 0 {
		return false
	}
	host := normalizeHost(literalHost(hostname))
	if host == "" || net.ParseIP(host) != nil || IsLoopbackEntryHost(host) {
		return false
	}
	for _, pat := range patterns {
		if matchDomain(host, pat) {
			return true
		}
	}
	return false
}
