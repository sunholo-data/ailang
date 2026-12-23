// Package tlstrust appends operator-supplied TLS root certificates from
// SSL_CERT_FILE and SSL_CERT_DIR onto Go's system certificate pool on macOS.
//
// On Unix platforms other than macOS, Go's crypto/x509 already honors
// SSL_CERT_FILE and SSL_CERT_DIR natively (crypto/x509/root_unix.go). On
// macOS (darwin), Go delegates certificate verification to the Security
// framework Keychain (SecTrustEvaluateWithError) and ignores those variables,
// causing every outbound HTTPS/WSS/gRPC call to fail behind local MITM proxies
// (such as Antigravity sessions) that inject an ephemeral CA via SSL_CERT_FILE.
//
// Appending PEM certificates onto x509.SystemCertPool() preserves systemPool:
// true on darwin, so Go verifies certificates against BOTH the macOS Keychain
// (direct / NO_PROXY hosts) and the operator-supplied CA bundle.
//
// This package is deliberately stdlib-only so core packages (internal/effects)
// and the language-only binary (-tags ailang_lang) can import it with zero
// third-party or gRPC dependencies.
package tlstrust

import (
	"crypto/tls"
	"crypto/x509"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
)

const (
	envCertFile = "SSL_CERT_FILE"
	envCertDir  = "SSL_CERT_DIR"
)

var (
	cacheMu    sync.Mutex
	cacheReady bool
	cachedPool *x509.CertPool
	cachedErr  error
)

// LoadRootCAsFromEnv builds a certificate pool containing the system roots plus
// any PEM certificates configured via SSL_CERT_FILE and/or SSL_CERT_DIR read
// from getenv. It runs identically on all operating systems so unit tests
// exercise PEM parsing and fail-loud diagnostics on both Linux and macOS CI.
//
// When both SSL_CERT_FILE and SSL_CERT_DIR are unset or whitespace-only, it
// returns (nil, nil) so callers keep Go's default verification unchanged.
// When either variable is set to an unreadable path or contains zero valid PEM
// certificates, it returns a non-nil error naming the variable and path.
func LoadRootCAsFromEnv(getenv func(string) string) (*x509.CertPool, error) {
	if getenv == nil {
		getenv = os.Getenv
	}
	certFile := strings.TrimSpace(getenv(envCertFile))
	certDir := strings.TrimSpace(getenv(envCertDir))
	if certFile == "" && certDir == "" {
		return nil, nil
	}

	pool, err := x509.SystemCertPool()
	if err != nil || pool == nil {
		pool = x509.NewCertPool()
	}

	if certFile != "" {
		data, readErr := os.ReadFile(certFile)
		if readErr != nil {
			return nil, fmt.Errorf("tlstrust: %s %q: %w", envCertFile, certFile, readErr)
		}
		if !pool.AppendCertsFromPEM(data) {
			return nil, fmt.Errorf("tlstrust: %s %q: no valid PEM certificates found", envCertFile, certFile)
		}
	}

	if certDir != "" {
		dirCount := 0
		dirLoaded := false
		for _, rawDir := range filepath.SplitList(certDir) {
			dir := strings.TrimSpace(rawDir)
			if dir == "" {
				continue
			}
			dirCount++
			entries, readErr := os.ReadDir(dir)
			if readErr != nil {
				return nil, fmt.Errorf("tlstrust: %s %q: %w", envCertDir, dir, readErr)
			}
			for _, entry := range entries {
				fullPath := filepath.Join(dir, entry.Name())
				info, statErr := os.Stat(fullPath) // follows symlinks (c_rehash style)
				if statErr != nil || info.IsDir() {
					continue
				}
				data, fileErr := os.ReadFile(fullPath)
				if fileErr != nil {
					continue
				}
				if pool.AppendCertsFromPEM(data) {
					dirLoaded = true
				}
			}
		}
		if dirCount > 0 && certFile == "" && !dirLoaded {
			return nil, fmt.Errorf("tlstrust: %s %q: no valid PEM certificates found", envCertDir, certDir)
		}
	}

	return pool, nil
}

// RootCAs returns the cached additional root CA pool for the current platform.
// On darwin it loads SSL_CERT_FILE / SSL_CERT_DIR once on first call; on other
// platforms it returns (nil, nil) because Go's crypto/x509 handles them natively.
func RootCAs() (*x509.CertPool, error) {
	return platformRootCAs()
}

// ResetForTest clears the cached platform root CA pool so tests modifying
// SSL_CERT_FILE / SSL_CERT_DIR observe fresh environment values.
func ResetForTest() {
	cacheMu.Lock()
	cacheReady = false
	cachedPool = nil
	cachedErr = nil
	cacheMu.Unlock()
}

// TLSConfigFromPool returns a TLS config using pool as RootCAs while leaving
// any explicit caller RootCAs untouched. When pool is nil, base is returned
// unchanged. When non-nil, base is cloned so callers never share mutable state.
func TLSConfigFromPool(base *tls.Config, pool *x509.CertPool) *tls.Config {
	if pool == nil {
		return base
	}
	if base != nil && base.RootCAs != nil {
		return base
	}
	if base == nil {
		return &tls.Config{RootCAs: pool}
	}
	cloned := base.Clone()
	cloned.RootCAs = pool
	return cloned
}

// TLSConfig returns a TLS config augmented with the platform's additional root
// CAs when needed. If base already sets RootCAs, it is returned unchanged
// without consulting environment variables.
func TLSConfig(base *tls.Config) (*tls.Config, error) {
	if base != nil && base.RootCAs != nil {
		return base, nil
	}
	pool, err := RootCAs()
	if err != nil {
		return nil, err
	}
	return TLSConfigFromPool(base, pool), nil
}

// ApplyToTransport returns a RoundTripper derived from base that trusts pool
// (when non-nil) or fails loudly on https:// requests with loadErr (when
// non-nil). Plain http:// requests continue to use base unchanged.
func ApplyToTransport(base http.RoundTripper, pool *x509.CertPool, loadErr error) http.RoundTripper {
	if loadErr != nil {
		return &httpsFailTransport{base: base, err: loadErr}
	}
	if pool == nil {
		return base
	}
	tr, ok := base.(*http.Transport)
	if !ok {
		return base
	}
	cloned := tr.Clone()
	cloned.TLSClientConfig = TLSConfigFromPool(cloned.TLSClientConfig, pool)
	return cloned
}

// InstallDefaultTransport updates http.DefaultTransport once at binary startup
// so default HTTP clients (including OAuth2, GCS, package registry, dashboard,
// and AI providers) honor darwin SSL_CERT_FILE / SSL_CERT_DIR.
//
// If SSL_CERT_FILE / SSL_CERT_DIR is invalid, InstallDefaultTransport does NOT
// exit or write to stderr (preserving silent offline commands like `ailang
// check` and `ailang --version`); instead it installs a RoundTripper that fails
// loudly on any https:// request with the exact configuration error.
func InstallDefaultTransport() {
	pool, err := RootCAs()
	http.DefaultTransport = ApplyToTransport(http.DefaultTransport, pool, err)
}

// httpsFailTransport surfaces a deferred TLS trust-root load error on https://
// requests while letting plain http:// requests (e.g. localhost) pass through.
type httpsFailTransport struct {
	base http.RoundTripper
	err  error
}

func (t *httpsFailTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	if req.URL != nil && strings.EqualFold(req.URL.Scheme, "https") {
		if req.Body != nil {
			_ = req.Body.Close()
		}
		return nil, t.err
	}
	return t.base.RoundTrip(req)
}
