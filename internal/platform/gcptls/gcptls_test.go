package gcptls

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"math/big"
	"net"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/sunholo-data/ailang/internal/tlstrust"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials"
	"google.golang.org/grpc/health"
	healthpb "google.golang.org/grpc/health/grpc_health_v1"
)

func generateCAAndLeaf(t *testing.T) (caPEM []byte, leaf tls.Certificate) {
	t.Helper()
	caKey, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	caTmpl := &x509.Certificate{
		SerialNumber:          big.NewInt(1),
		Subject:               pkix.Name{CommonName: "Test gRPC Proxy CA"},
		NotBefore:             time.Now().Add(-time.Hour),
		NotAfter:              time.Now().Add(time.Hour),
		KeyUsage:              x509.KeyUsageCertSign | x509.KeyUsageCRLSign,
		BasicConstraintsValid: true,
		IsCA:                  true,
	}
	caDER, err := x509.CreateCertificate(rand.Reader, caTmpl, caTmpl, &caKey.PublicKey, caKey)
	if err != nil {
		t.Fatal(err)
	}
	caCert, err := x509.ParseCertificate(caDER)
	if err != nil {
		t.Fatal(err)
	}
	caPEM = pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: caDER})

	leafKey, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	leafTmpl := &x509.Certificate{
		SerialNumber: big.NewInt(2),
		Subject:      pkix.Name{CommonName: "localhost"},
		NotBefore:    time.Now().Add(-time.Hour),
		NotAfter:     time.Now().Add(time.Hour),
		KeyUsage:     x509.KeyUsageDigitalSignature,
		ExtKeyUsage:  []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
		IPAddresses:  []net.IP{net.ParseIP("127.0.0.1")},
		DNSNames:     []string{"localhost"},
	}
	leafDER, err := x509.CreateCertificate(rand.Reader, leafTmpl, caCert, &leafKey.PublicKey, caKey)
	if err != nil {
		t.Fatal(err)
	}
	return caPEM, tls.Certificate{
		Certificate: [][]byte{leafDER},
		PrivateKey:  leafKey,
	}
}

func TestClientOptionsFromTLS_Nil(t *testing.T) {
	if opts := ClientOptionsFromTLS(nil); opts != nil {
		t.Fatalf("expected nil options for nil tls.Config, got %v", opts)
	}
}

func TestGRPCHandshakeWithLoadedProxyCA(t *testing.T) {
	caPEM, leaf := generateCAAndLeaf(t)
	certPath := filepath.Join(t.TempDir(), "grpc_proxy_ca.pem")
	if err := os.WriteFile(certPath, caPEM, 0o600); err != nil {
		t.Fatal(err)
	}

	pool, err := tlstrust.LoadRootCAsFromEnv(func(k string) string {
		if k == "SSL_CERT_FILE" {
			return certPath
		}
		return ""
	})
	if err != nil {
		t.Fatalf("LoadRootCAsFromEnv: %v", err)
	}
	cfg := tlstrust.TLSConfigFromPool(nil, pool)
	if opts := ClientOptionsFromTLS(cfg); len(opts) != 1 {
		t.Fatalf("expected 1 ClientOption, got %d", len(opts))
	}

	lis, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	srv := grpc.NewServer(grpc.Creds(credentials.NewTLS(&tls.Config{
		Certificates: []tls.Certificate{leaf},
	})))
	hs := health.NewServer()
	hs.SetServingStatus("", healthpb.HealthCheckResponse_SERVING)
	healthpb.RegisterHealthServer(srv, hs)
	go func() { _ = srv.Serve(lis) }()
	defer srv.Stop()

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	// Without our CA, default TLS credentials must reject the self-signed server.
	badConn, err := grpc.NewClient(lis.Addr().String(), grpc.WithTransportCredentials(credentials.NewTLS(&tls.Config{})))
	if err != nil {
		t.Fatalf("grpc.NewClient (untrusted): %v", err)
	}
	defer badConn.Close()
	if _, err := healthpb.NewHealthClient(badConn).Check(ctx, &healthpb.HealthCheckRequest{}); err == nil {
		t.Fatal("expected untrusted gRPC TLS handshake to fail")
	}

	// With the loaded SSL_CERT_FILE CA, the gRPC TLS handshake must succeed.
	goodConn, err := grpc.NewClient(lis.Addr().String(), grpc.WithTransportCredentials(credentials.NewTLS(cfg)))
	if err != nil {
		t.Fatalf("grpc.NewClient (trusted): %v", err)
	}
	defer goodConn.Close()
	resp, err := healthpb.NewHealthClient(goodConn).Check(ctx, &healthpb.HealthCheckRequest{})
	if err != nil {
		t.Fatalf("trusted gRPC health check failed: %v", err)
	}
	if resp.GetStatus() != healthpb.HealthCheckResponse_SERVING {
		t.Fatalf("unexpected health status %v", resp.GetStatus())
	}
}

func TestClientOptions_FailLoudOnInvalidEnv_Darwin(t *testing.T) {
	missing := filepath.Join(t.TempDir(), "missing.pem")
	_, err := tlstrust.LoadRootCAsFromEnv(func(k string) string {
		if k == "SSL_CERT_FILE" {
			return missing
		}
		return ""
	})
	if err == nil || !strings.Contains(err.Error(), "SSL_CERT_FILE") {
		t.Fatalf("expected SSL_CERT_FILE error, got %v", err)
	}
}
