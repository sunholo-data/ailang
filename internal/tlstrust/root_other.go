//go:build !darwin

package tlstrust

import "crypto/x509"

func platformRootCAs() (*x509.CertPool, error) {
	return nil, nil
}
