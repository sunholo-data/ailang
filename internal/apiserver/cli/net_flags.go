package cli

import (
	"flag"
	"log"

	"github.com/sunholo-data/ailang/internal/effects"
	"github.com/sunholo-data/ailang/internal/runner"
)

// NetDestFlags holds the Net/Stream destination flags shared between `run` and `serve-api`.
type NetDestFlags struct {
	NetAllowDomains      *string
	NetAllowPrivateCIDRs *string
	NetAllowPrivateHosts *string
	NetTimeout           *string
	NetMaxBytes          *string
	StreamAllowDomains   *string
}

// RegisterNetDestFlags registers the shared Net/Stream destination flags on fs.
func RegisterNetDestFlags(fs *flag.FlagSet) *NetDestFlags {
	return &NetDestFlags{
		NetAllowDomains:      fs.String("net-allow-domains", "", "Domain allowlist for Net requests (comma-separated host or host:PORT, *.example.com wildcards); unset = any public host"),
		NetAllowPrivateCIDRs: fs.String("net-allow-private-cidrs", "", "Operator allowlist of private CIDRs/IPs (e.g. 10.20.0.0/16) permitted for Net including Net[scope=public]; unset = AILANG_NET_ALLOW_PRIVATE_CIDRS (never admits cloud metadata or loopback)"),
		NetAllowPrivateHosts: fs.String("net-allow-private-hosts", "", "Operator allowlist of hostnames or *.suffix wildcards (e.g. *.privatelink.blob.core.windows.net) permitted to resolve to private IPs including Net[scope=public]; unset = AILANG_NET_ALLOW_PRIVATE_HOSTS"),
		NetTimeout:           fs.String("net-timeout", "", "Per-request timeout for Net effect HTTP calls (e.g. 300s, 5m; default 30s)"),
		NetMaxBytes:          fs.String("net-max-bytes", "", "Cap on each Net HTTP response body (e.g. 50MB); unset = AILANG_NET_MAX_BYTES, else 5MB. Buffered in memory; over the cap is BodyTooLarge. Needs --caps Net"),
		StreamAllowDomains:   fs.String("stream-allow-domains", "", "Domain allowlist for Stream connections (comma-separated host or host:PORT)"),
	}
}

// NetOptions converts parsed flags into runner.NetOptions with command-specific defaults.
func (f *NetDestFlags) NetOptions(allowHTTP, allowLocalhost, allowMetadata bool) runner.NetOptions {
	return runner.NetOptions{
		AllowHTTP:         allowHTTP,
		AllowDomains:      *f.NetAllowDomains,
		AllowLocalhost:    allowLocalhost,
		AllowMetadata:     allowMetadata,
		AllowPrivateCIDRs: *f.NetAllowPrivateCIDRs,
		AllowPrivateHosts: *f.NetAllowPrivateHosts,
		Timeout:           *f.NetTimeout,
		MaxBytes:          *f.NetMaxBytes,
	}
}

// SetupNetStream configures Net and Stream on effCtx with serve-api defaults
// (http, loopback, and cloud metadata allowed unless narrowed by allowlists).
func SetupNetStream(effCtx *effects.EffContext, netDest *NetDestFlags) error {
	if err := runner.SetupNet(effCtx, netDest.NetOptions(true, true, true)); err != nil {
		return err
	}
	if effCtx.Net != nil && (len(effCtx.Net.AllowedPrivateCIDRs) > 0 || len(effCtx.Net.AllowedPrivateHosts) > 0) {
		log.Printf("Net private allowlist enabled: cidrs=%v hosts=%v (cloud metadata and loopback remain blocked in Net[scope=public])",
			effCtx.Net.AllowedPrivateCIDRs, effCtx.Net.AllowedPrivateHosts)
	}
	if err := runner.SetupStreamHandler(effCtx, runner.StreamOptions{
		AllowHTTP:      true,
		AllowLocalhost: true,
		AllowDomains:   *netDest.StreamAllowDomains,
	}); err != nil {
		return err
	}
	if effCtx.Stream != nil {
		log.Println("Stream capability enabled (SSE/WebSocket client)")
	}
	return nil
}

// InitStores initializes SharedMem and SharedIndex effect contexts when granted.
func InitStores(effCtx *effects.EffContext) {
	runner.SetupSharedMemHandler(effCtx)
	runner.SetupSharedIndexHandler(effCtx)
}
