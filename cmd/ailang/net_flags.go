package main

import (
	"flag"

	"github.com/sunholo-data/ailang/internal/runner"
)

// netDestFlags are the Net/Stream destination flags every command that grants
// Net from the CLI registers through ONE helper, so their names, help text
// and meaning cannot drift between commands again. `ailang run` had
// --net-allow-domains and --net-timeout from the start; serve-api had
// neither, so a route granted Net reached any public host and every request
// ran under the fixed 30s timeout (Daneel, 2026-10-26).
//
// The scheme/loopback/metadata switches are NOT here: run defaults them off
// and exposes --net-allow-http/-localhost/-metadata, while serve-api turns
// all three on (Cloud Run needs the metadata server). The allowlist below
// applies on top of either — with it set, localhost and the metadata server
// are reachable only if listed too.
type netDestFlags struct {
	netAllowDomains      *string
	netAllowPrivateCIDRs *string
	netAllowPrivateHosts *string
	netTimeout           *string
	netMaxBytes          *string
	streamAllowDomains   *string
}

// registerNetDestFlags registers the shared flags on fs.
func registerNetDestFlags(fs *flag.FlagSet) *netDestFlags {
	return &netDestFlags{
		netAllowDomains:      fs.String("net-allow-domains", "", "Domain allowlist for Net requests (comma-separated host or host:PORT, *.example.com wildcards); unset = any public host"),
		netAllowPrivateCIDRs: fs.String("net-allow-private-cidrs", "", "Operator allowlist of private CIDRs/IPs (e.g. 10.20.0.0/16) permitted for Net including Net[scope=public]; unset = AILANG_NET_ALLOW_PRIVATE_CIDRS (never admits cloud metadata or loopback)"),
		netAllowPrivateHosts: fs.String("net-allow-private-hosts", "", "Operator allowlist of hostnames or *.suffix wildcards (e.g. *.privatelink.blob.core.windows.net) permitted to resolve to private IPs including Net[scope=public]; unset = AILANG_NET_ALLOW_PRIVATE_HOSTS"),
		netTimeout:           fs.String("net-timeout", "", "Per-request timeout for Net effect HTTP calls (e.g. 300s, 5m; default 30s)"),
		netMaxBytes:          fs.String("net-max-bytes", "", "Cap on each Net HTTP response body (e.g. 50MB); unset = AILANG_NET_MAX_BYTES, else 5MB. Buffered in memory; over the cap is BodyTooLarge. Needs --caps Net"),
		streamAllowDomains:   fs.String("stream-allow-domains", "", "Domain allowlist for Stream connections (comma-separated host or host:PORT)"),
	}
}

// netOptions is the runner.NetOptions these flags select, given the
// command's own scheme/loopback/metadata switches.
func (f *netDestFlags) netOptions(allowHTTP, allowLocalhost, allowMetadata bool) runner.NetOptions {
	return runner.NetOptions{
		AllowHTTP:         allowHTTP,
		AllowDomains:      *f.netAllowDomains,
		AllowLocalhost:    allowLocalhost,
		AllowMetadata:     allowMetadata,
		AllowPrivateCIDRs: *f.netAllowPrivateCIDRs,
		AllowPrivateHosts: *f.netAllowPrivateHosts,
		Timeout:           *f.netTimeout,
		MaxBytes:          *f.netMaxBytes,
	}
}
