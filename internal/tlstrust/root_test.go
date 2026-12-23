package tlstrust

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"io"
	"math/big"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

// generateTestCAAndLeaf creates a self-signed CA cert (PEM) and a leaf TLS
// certificate valid for 127.0.0.1 / localhost signed by that CA.
func generateTestCAAndLeaf(t *testing.T, cn string) (caPEM []byte, leaf tls.Certificate) {
	t.Helper()

	caKey, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatalf("generate CA key: %v", err)
	}
	caTmpl := &x509.Certificate{
		SerialNumber:          big.NewInt(1),
		Subject:               pkix.Name{CommonName: cn},
		NotBefore:             time.Now().Add(-time.Hour),
		NotAfter:              time.Now().Add(time.Hour),
		KeyUsage:              x509.KeyUsageCertSign | x509.KeyUsageCRLSign,
		BasicConstraintsValid: true,
		IsCA:                  true,
	}
	caDER, err := x509.CreateCertificate(rand.Reader, caTmpl, caTmpl, &caKey.PublicKey, caKey)
	if err != nil {
		t.Fatalf("create CA cert: %v", err)
	}
	caCert, err := x509.ParseCertificate(caDER)
	if err != nil {
		t.Fatalf("parse CA cert: %v", err)
	}
	caPEM = pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: caDER})

	leafKey, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatalf("generate leaf key: %v", err)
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
		t.Fatalf("create leaf cert: %v", err)
	}
	leaf = tls.Certificate{
		Certificate: [][]byte{leafDER},
		PrivateKey:  leafKey,
	}
	return caPEM, leaf
}

func envMap(m map[string]string) func(string) string {
	return func(k string) string { return m[k] }
}

func TestLoadRootCAsFromEnv_Unset(t *testing.T) {
	pool, err := LoadRootCAsFromEnv(envMap(map[string]string{}))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if pool != nil {
		t.Fatalf("expected nil pool when env vars unset, got %v", pool)
	}
}

func TestLoadRootCAsFromEnv_ValidSingleAndMultiCertFile(t *testing.T) {
	ca1PEM, leaf1 := generateTestCAAndLeaf(t, "Test Proxy CA 1")
	ca2PEM, leaf2 := generateTestCAAndLeaf(t, "Test Proxy CA 2")

	bundle := append(append([]byte{}, ca1PEM...), ca2PEM...)
	certPath := filepath.Join(t.TempDir(), "bundle.pem")
	if err := os.WriteFile(certPath, bundle, 0o600); err != nil {
		t.Fatalf("write bundle: %v", err)
	}

	pool, err := LoadRootCAsFromEnv(envMap(map[string]string{"SSL_CERT_FILE": certPath}))
	if err != nil {
		t.Fatalf("LoadRootCAsFromEnv failed: %v", err)
	}
	if pool == nil {
		t.Fatal("expected non-nil cert pool")
	}

	for i, leaf := range []tls.Certificate{leaf1, leaf2} {
		srv := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			_, _ = w.Write([]byte("ok"))
		}))
		srv.TLS = &tls.Config{Certificates: []tls.Certificate{leaf}}
		srv.StartTLS()
		defer srv.Close()

		tr := ApplyToTransport(http.DefaultTransport.(*http.Transport).Clone(), pool, nil)
		client := &http.Client{Transport: tr}
		resp, err := client.Get(srv.URL)
		if err != nil {
			t.Fatalf("server %d HTTPS request failed with loaded CA: %v", i+1, err)
		}
		body, _ := io.ReadAll(resp.Body)
		_ = resp.Body.Close()
		if string(body) != "ok" {
			t.Fatalf("server %d unexpected body %q", i+1, string(body))
		}
	}
}

func TestLoadRootCAsFromEnv_ValidCertDirListAndSymlink(t *testing.T) {
	ca1PEM, leaf1 := generateTestCAAndLeaf(t, "Dir CA 1")
	ca2PEM, leaf2 := generateTestCAAndLeaf(t, "Dir CA 2")

	dir1 := t.TempDir()
	dir2 := t.TempDir()
	if err := os.Mkdir(filepath.Join(dir1, "subdir"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir1, "not-a-cert.txt"), []byte("hello"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir1, "ca1.pem"), ca1PEM, 0o600); err != nil {
		t.Fatal(err)
	}
	ca2Real := filepath.Join(t.TempDir(), "ca2-real.pem")
	if err := os.WriteFile(ca2Real, ca2PEM, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(ca2Real, filepath.Join(dir2, "ca2.0")); err != nil {
		// Symlinks may require elevated privilege on some Windows hosts; fall back to copy there.
		if err := os.WriteFile(filepath.Join(dir2, "ca2.0"), ca2PEM, 0o600); err != nil {
			t.Fatal(err)
		}
	}

	certDir := dir1 + string(os.PathListSeparator) + dir2
	pool, err := LoadRootCAsFromEnv(envMap(map[string]string{"SSL_CERT_DIR": certDir}))
	if err != nil {
		t.Fatalf("LoadRootCAsFromEnv(SSL_CERT_DIR) failed: %v", err)
	}
	if pool == nil {
		t.Fatal("expected non-nil cert pool")
	}

	for i, leaf := range []tls.Certificate{leaf1, leaf2} {
		parsed, err := x509.ParseCertificate(leaf.Certificate[0])
		if err != nil {
			t.Fatal(err)
		}
		if _, err := parsed.Verify(x509.VerifyOptions{Roots: pool, DNSName: "localhost"}); err != nil {
			t.Fatalf("leaf %d failed verification against SSL_CERT_DIR pool: %v", i+1, err)
		}
	}
}

func TestLoadRootCAsFromEnv_ErrorsFailLoudly(t *testing.T) {
	missingFile := filepath.Join(t.TempDir(), "does-not-exist.pem")
	badPEMFile := filepath.Join(t.TempDir(), "bad.pem")
	if err := os.WriteFile(badPEMFile, []byte("not pem data"), 0o600); err != nil {
		t.Fatal(err)
	}
	emptyDir := t.TempDir()
	missingDir := filepath.Join(t.TempDir(), "missing-dir")

	cases := []struct {
		name     string
		env      map[string]string
		wantSub1 string
		wantSub2 string
	}{
		{
			name:     "missing SSL_CERT_FILE",
			env:      map[string]string{"SSL_CERT_FILE": missingFile},
			wantSub1: "SSL_CERT_FILE",
			wantSub2: "does-not-exist.pem",
		},
		{
			name:     "malformed SSL_CERT_FILE",
			env:      map[string]string{"SSL_CERT_FILE": badPEMFile},
			wantSub1: "SSL_CERT_FILE",
			wantSub2: "no valid PEM certificates",
		},
		{
			name:     "missing SSL_CERT_DIR",
			env:      map[string]string{"SSL_CERT_DIR": missingDir},
			wantSub1: "SSL_CERT_DIR",
			wantSub2: "missing-dir",
		},
		{
			name:     "empty SSL_CERT_DIR",
			env:      map[string]string{"SSL_CERT_DIR": emptyDir},
			wantSub1: "SSL_CERT_DIR",
			wantSub2: "no valid PEM certificates",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			pool, err := LoadRootCAsFromEnv(envMap(tc.env))
			if err == nil {
				t.Fatalf("expected error, got pool=%v", pool)
			}
			msg := filepath.ToSlash(err.Error())
			if !strings.Contains(msg, tc.wantSub1) || !strings.Contains(msg, tc.wantSub2) {
				t.Fatalf("error %q missing expected substrings %q and %q", msg, tc.wantSub1, tc.wantSub2)
			}
		})
	}
}

func TestTLSConfigFromPool_PreservesCallerRootCAs(t *testing.T) {
	callerPool := x509.NewCertPool()
	extraPool := x509.NewCertPool()
	base := &tls.Config{RootCAs: callerPool, MinVersion: tls.VersionTLS13}

	got := TLSConfigFromPool(base, extraPool)
	if got != base {
		t.Fatal("expected explicit caller TLSConfig with RootCAs to be returned unchanged")
	}
	if got.RootCAs != callerPool {
		t.Fatal("caller RootCAs was overwritten")
	}

	// Nil RootCAs on base gets cloned (base not mutated).
	baseNoRoots := &tls.Config{MinVersion: tls.VersionTLS13}
	got2 := TLSConfigFromPool(baseNoRoots, extraPool)
	if got2 == baseNoRoots {
		t.Fatal("expected cloned TLSConfig when augmenting base without RootCAs")
	}
	if baseNoRoots.RootCAs != nil {
		t.Fatal("base TLSConfig was mutated in place")
	}
	if got2.RootCAs != extraPool || got2.MinVersion != tls.VersionTLS13 {
		t.Fatalf("unexpected cloned TLSConfig: RootCAs=%v MinVersion=%v", got2.RootCAs, got2.MinVersion)
	}
}

func TestApplyToTransport_HTTPSFailPassesHTTPThrough(t *testing.T) {
	plainSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte("plain-ok"))
	}))
	defer plainSrv.Close()

	_, leaf := generateTestCAAndLeaf(t, "Unused CA")
	tlsSrv := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte("tls-ok"))
	}))
	tlsSrv.TLS = &tls.Config{Certificates: []tls.Certificate{leaf}}
	tlsSrv.StartTLS()
	defer tlsSrv.Close()

	_, loadErr := LoadRootCAsFromEnv(envMap(map[string]string{"SSL_CERT_FILE": filepath.Join(t.TempDir(), "broken.pem")}))
	if loadErr == nil {
		t.Fatal("expected loadErr")
	}

	tr := ApplyToTransport(http.DefaultTransport.(*http.Transport).Clone(), nil, loadErr)
	client := &http.Client{Transport: tr}

	// Plain HTTP must still succeed.
	resp, err := client.Get(plainSrv.URL)
	if err != nil {
		t.Fatalf("plain HTTP unexpectedly failed: %v", err)
	}
	body, _ := io.ReadAll(resp.Body)
	_ = resp.Body.Close()
	if string(body) != "plain-ok" {
		t.Fatalf("unexpected plain body %q", string(body))
	}

	// HTTPS must fail loudly with the SSL_CERT_FILE error.
	_, err = client.Get(tlsSrv.URL)
	if err == nil || !strings.Contains(err.Error(), "SSL_CERT_FILE") {
		t.Fatalf("expected SSL_CERT_FILE error on HTTPS, got: %v", err)
	}
}

func TestPlatformRootCAs_DarwinIntegration(t *testing.T) {
	if runtime.GOOS != "darwin" {
		t.Skip("darwin-only integration test")
	}
	caPEM, leaf := generateTestCAAndLeaf(t, "Darwin Integration Proxy CA")
	certPath := filepath.Join(t.TempDir(), "proxy_cert.pem")
	if err := os.WriteFile(certPath, caPEM, 0o600); err != nil {
		t.Fatal(err)
	}

	t.Setenv("SSL_CERT_FILE", certPath)
	t.Setenv("SSL_CERT_DIR", "")
	ResetForTest()
	t.Cleanup(ResetForTest)

	origTransport := http.DefaultTransport
	t.Cleanup(func() { http.DefaultTransport = origTransport })
	InstallDefaultTransport()

	if _, ok := http.DefaultTransport.(*http.Transport); !ok {
		t.Fatalf("expected *http.Transport after valid InstallDefaultTransport, got %T", http.DefaultTransport)
	}

	srv := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte("darwin-ok"))
	}))
	srv.TLS = &tls.Config{Certificates: []tls.Certificate{leaf}}
	srv.StartTLS()
	defer srv.Close()

	resp, err := http.DefaultClient.Get(srv.URL)
	if err != nil {
		t.Fatalf("http.DefaultClient.Get failed on darwin with SSL_CERT_FILE: %v", err)
	}
	body, _ := io.ReadAll(resp.Body)
	_ = resp.Body.Close()
	if string(body) != "darwin-ok" {
		t.Fatalf("unexpected body %q", string(body))
	}
}
