// Package gcptls provides google.golang.org/api/option.ClientOption helpers
// that carry darwin SSL_CERT_FILE / SSL_CERT_DIR root CAs onto GCP gRPC
// transports.
//
// Google Cloud Go gRPC clients (Firestore, Pub/Sub, Secret Manager, Cloud Run,
// Cloud Trace) create TLS credentials with RootCAs: nil via
// cloud.google.com/go/auth/internal/transport/cba.go, bypassing
// http.DefaultTransport. Passing ClientOptions() overrides the gRPC transport
// credentials with tlstrust.TLSConfig(nil) when SSL_CERT_FILE / SSL_CERT_DIR is
// active on macOS, and returns (nil, nil) otherwise.
package gcptls

import (
	"crypto/tls"

	"github.com/sunholo-data/ailang/internal/tlstrust"
	"google.golang.org/api/option"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials"
)

// ClientOptions returns Google API ClientOptions configuring gRPC TLS with
// platform-augmented root CAs when configured (macOS with SSL_CERT_FILE or
// SSL_CERT_DIR). Returns (nil, nil) when no override is active, or an error
// when the configured CA bundle cannot be loaded.
func ClientOptions() ([]option.ClientOption, error) {
	cfg, err := tlstrust.TLSConfig(nil)
	if err != nil {
		return nil, err
	}
	return ClientOptionsFromTLS(cfg), nil
}

// ClientOptionsFromTLS converts a *tls.Config into gRPC ClientOptions. Returns
// nil when cfg is nil so callers fall through to default Google credentials.
func ClientOptionsFromTLS(cfg *tls.Config) []option.ClientOption {
	if cfg == nil {
		return nil
	}
	return []option.ClientOption{
		option.WithGRPCDialOption(grpc.WithTransportCredentials(credentials.NewTLS(cfg))),
	}
}
