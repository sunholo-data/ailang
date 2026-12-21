// lease_transport.go — re-exports of internal/riglease kept for riglock/riggate
// callers after M-PLATFORM-SPLIT S5 moved the client-side transport to a
// language-side leaf.
package riglock

import (
	"net/http"

	"github.com/sunholo-data/ailang/internal/riglease"
)

// LeaseHeader is the header the rig gateway reads first (internal/riggate).
const LeaseHeader = riglease.LeaseHeader

// WithLease returns a client that adds X-Rig-Lease to requests for loopback
// hosts while the process carries a live lease.
func WithLease(c *http.Client) *http.Client {
	return riglease.WithLease(c)
}
