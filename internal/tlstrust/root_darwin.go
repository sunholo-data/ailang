//go:build darwin

package tlstrust

import (
	"crypto/x509"
	"os"
)

func platformRootCAs() (*x509.CertPool, error) {
	cacheMu.Lock()
	defer cacheMu.Unlock()
	if !cacheReady {
		cachedPool, cachedErr = LoadRootCAsFromEnv(os.Getenv)
		cacheReady = true
	}
	return cachedPool, cachedErr
}
