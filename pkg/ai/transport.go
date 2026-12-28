package ai

import "net/http"

// TransportTarget exposes a configured provider's origin, HTTP client, and
// host-owned auth header builder to the ! {AI} std/ai/transport seam.
// Secret bytes stay exclusively inside Go and are never returned to guest code.
type TransportTarget struct {
	Provider     string
	BaseURL      string
	HTTPClient   *http.Client
	AuthHeaders  func() (http.Header, error)
	AllowedPaths []string
}

// TransportProvider is an optional interface implemented by providers that
// expose their configured HTTP origin and host-owned auth headers to
// std/ai/transport (postJson / postSseFold).
type TransportProvider interface {
	TransportTarget() TransportTarget
}
