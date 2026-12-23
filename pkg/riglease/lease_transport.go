// Package riglease provides the client-side HTTP transport that carries the
// local rig lease token (AILANG_RIG_LEASE) on loopback requests to the rig
// gateway. It is a language-side leaf (M-PLATFORM-SPLIT S5) so AI clients in
// internal/ai/* do not depend on the ops-side internal/riglock package.
package riglease

import (
	"net"
	"net/http"

	"github.com/sunholo-data/ailang/internal/config"
)

// LeaseHeader is the header the rig gateway reads first (internal/riggate).
const LeaseHeader = "X-Rig-Lease"

// WithLease returns a client that adds X-Rig-Lease to requests for loopback
// hosts while the process carries a live lease. The token is read per request,
// because a process that takes the lock itself (eval-suite) exports it after its
// clients were built. It never leaves the machine: remote hosts get no header.
func WithLease(c *http.Client) *http.Client {
	if c == nil {
		c = http.DefaultClient
	}
	if _, ok := c.Transport.(leaseTransport); ok {
		return c
	}
	cp := *c
	cp.Transport = leaseTransport{base: c.Transport}
	return &cp
}

type leaseTransport struct{ base http.RoundTripper }

func (t leaseTransport) RoundTrip(r *http.Request) (*http.Response, error) {
	base := t.base
	if base == nil {
		base = http.DefaultTransport
	}
	tok := config.RigLease()
	if tok == "" || tok == config.RigLeaseNone || r.Header.Get(LeaseHeader) != "" || !loopbackHost(r.URL.Hostname()) {
		return base.RoundTrip(r)
	}
	r2 := r.Clone(r.Context())
	r2.Header.Set(LeaseHeader, tok)
	return base.RoundTrip(r2)
}

func loopbackHost(h string) bool {
	if h == "localhost" {
		return true
	}
	ip := net.ParseIP(h)
	return ip != nil && ip.IsLoopback()
}
