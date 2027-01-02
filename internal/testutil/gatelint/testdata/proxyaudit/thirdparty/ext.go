// Package thirdparty simulates an external dependency outside first-party scan roots.
package thirdparty

import "net/http"

// AliasTransport is a cross-package type alias for net/http.Transport.
type AliasTransport = http.Transport

// ExternalTransport simulates an opaque third-party *http.Transport factory.
func ExternalTransport() *http.Transport {
	return &http.Transport{}
}

// ExternalRT simulates an opaque third-party http.RoundTripper factory.
func ExternalRT() http.RoundTripper {
	return &http.Transport{}
}
