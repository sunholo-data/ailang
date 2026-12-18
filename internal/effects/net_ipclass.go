package effects

import "net"

// IP classification shared by the Net destination policy (validateIP) and the
// restricted-mode net_allow config check (internal/policy), so the two cannot
// disagree about which addresses are non-public.
//
// Go's net.IP.IsPrivate covers RFC 1918 and fc00::/7 only. Two gaps let a
// public hostname reach an internal network:
//   - 100.64.0.0/10 (RFC 6598 shared address space) is where carrier-grade NAT
//     and every Tailscale node live;
//   - an IPv4 address can arrive wrapped in IPv6: NAT64 (64:ff9b::/96,
//     RFC 6052, and the local-use 64:ff9b:1::/48, RFC 8215) or the deprecated
//     IPv4-compatible form (::a.b.c.d). A NAT64 gateway on the host's network
//     translates 64:ff9b::a00:1 to 10.0.0.1. (IPv4-mapped ::ffff:a.b.c.d is
//     already unwrapped by net.IP.To4.)

var (
	sharedAddressSpace = mustCIDR("100.64.0.0/10")
	thisNetwork        = mustCIDR("0.0.0.0/8")
	nat64WellKnown     = mustCIDR("64:ff9b::/96")
	nat64LocalUse      = mustCIDR("64:ff9b:1::/48")
	metadataIPv4       = net.IPv4(169, 254, 169, 254).To4()
	metadataAWSIPv6    = net.ParseIP("fd00:ec2::254")
)

func mustCIDR(s string) *net.IPNet {
	_, n, err := net.ParseCIDR(s)
	if err != nil {
		panic(err)
	}
	return n
}

// EffectiveIP returns the IPv4 address embedded in a NAT64 or IPv4-compatible
// IPv6 address, the IPv4 form of an IPv4-mapped address, and ip unchanged
// otherwise. Classify the result, not the wire form.
func EffectiveIP(ip net.IP) net.IP {
	if v4 := ip.To4(); v4 != nil {
		return v4
	}
	ip16 := ip.To16()
	if ip16 == nil {
		return ip
	}
	if nat64WellKnown.Contains(ip16) || nat64LocalUse.Contains(ip16) {
		// RFC 6052 /96 prefix: the IPv4 address is the last 32 bits. The
		// local-use /48 is operator-defined; treating its last 32 bits as the
		// embedded address is the conservative reading for a deny check.
		return net.IPv4(ip16[12], ip16[13], ip16[14], ip16[15]).To4()
	}
	if isIPv4Compatible(ip16) {
		return net.IPv4(ip16[12], ip16[13], ip16[14], ip16[15]).To4()
	}
	return ip
}

// isIPv4Compatible reports ::a.b.c.d (first 96 bits zero), excluding :: and
// ::1, which keep their IPv6 meaning (unspecified, loopback).
func isIPv4Compatible(ip16 net.IP) bool {
	for _, b := range ip16[:12] {
		if b != 0 {
			return false
		}
	}
	if ip16.Equal(net.IPv6unspecified) || ip16.Equal(net.IPv6loopback) {
		return false
	}
	return true
}

// IsSharedAddressSpace reports 100.64.0.0/10 (CGNAT, Tailscale).
func IsSharedAddressSpace(ip net.IP) bool {
	return sharedAddressSpace.Contains(ip)
}

// IsThisNetwork reports 0.0.0.0/8, which no public destination uses; a
// connect to 0.0.0.0 reaches the local host on Linux.
func IsThisNetwork(ip net.IP) bool {
	return thisNetwork.Contains(ip)
}

// IsCloudMetadata reports cloud instance metadata server addresses:
// 169.254.169.254 (GCP/AWS/Azure IPv4 IMDS) and fd00:ec2::254 (AWS IPv6 IMDSv2).
// EffectiveIP is applied first so IPv4-mapped, NAT64, and IPv4-compatible
// wrappings of 169.254.169.254 are also recognised.
func IsCloudMetadata(ip net.IP) bool {
	eff := EffectiveIP(ip)
	return eff.Equal(metadataIPv4) || eff.Equal(metadataAWSIPv6)
}
