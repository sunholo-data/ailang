### Fixed — Net refuses 100.64.0.0/10 and IPv4 wrapped in IPv6

`Net` (outside trusted-host mode) refused private, loopback and link-local
destinations, but it used Go's `IsPrivate`, which does not cover 100.64.0.0/10
(RFC 6598 shared address space: carrier-grade NAT and every Tailscale node). A
public hostname resolving there reached the private network. An IPv4 address
written inside IPv6 (NAT64 `64:ff9b::/96` and `64:ff9b:1::/48`, or the
IPv4-compatible `::a.b.c.d`) was also judged as a public IPv6 address. A NAT64
gateway on the host's network translates `64:ff9b::a00:1` to `10.0.0.1`.

The destination policy and the restricted-mode `net_allow` config check now
share one classifier (`internal/effects/net_ipclass.go`). It unwraps the
embedded IPv4 address, then refuses 100.64.0.0/10 and 0.0.0.0/8 along with the
existing ranges. A public address wrapped in NAT64 (`64:ff9b::808:808`) is
still allowed. Reported by Daneel, 2026-11-29.
