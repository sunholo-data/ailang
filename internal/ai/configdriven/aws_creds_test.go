package configdriven

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/sunholo-data/ailang/internal/ai"
	"github.com/sunholo-data/ailang/internal/pkg"
)

func TestAWSCreds_ContainerFullURI_CachingAndRefresh(t *testing.T) {
	t.Setenv("AWS_ACCESS_KEY_ID", "")
	t.Setenv("AWS_SECRET_ACCESS_KEY", "")
	t.Setenv("AWS_SESSION_TOKEN", "")
	t.Setenv("AWS_CONTAINER_CREDENTIALS_RELATIVE_URI", "")
	t.Setenv("AWS_CONTAINER_AUTHORIZATION_TOKEN", "pod-identity-secret")

	now := time.Date(2026, 12, 17, 10, 0, 0, 0, time.UTC)
	var credFetches atomic.Int32

	credServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "pod-identity-secret" {
			w.WriteHeader(http.StatusForbidden)
			return
		}
		n := credFetches.Add(1)
		exp := now.Add(1 * time.Hour).Format(time.RFC3339)
		_ = json.NewEncoder(w).Encode(map[string]string{
			"AccessKeyId":     "AKIA-CONT-" + string(rune('0'+n)),
			"SecretAccessKey": "secret-cont",
			"Token":           "tok-cont-" + string(rune('0'+n)),
			"Expiration":      exp,
		})
	}))
	defer credServer.Close()

	t.Setenv("AWS_CONTAINER_CREDENTIALS_FULL_URI", credServer.URL+"/v1/credentials")

	var lastAuth, lastSecTok string
	aiServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		lastAuth = r.Header.Get("Authorization")
		lastSecTok = r.Header.Get("X-Amz-Security-Token")
		_, _ = w.Write([]byte(`{"text":"ok"}`))
	}))
	defer aiServer.Close()

	spec := &pkg.AIProviderSpec{
		SchemaVersion: 1,
		Name:          "bedrock",
		Endpoint:      aiServer.URL,
		RequestShape:  "simple_completion",
		ResponsePath:  "$.text",
		Auth: pkg.AIProviderAuth{
			Type:        "aws-sigv4",
			Service:     "bedrock",
			Region:      "us-east-1",
			Credentials: "default",
		},
	}

	p := New(spec, withClock(func() time.Time { return now }))

	// Call 1: fetches container credentials.
	if _, err := p.Generate(context.Background(), &ai.Request{Model: "m", UserPrompt: "hi"}); err != nil {
		t.Fatalf("call 1: %v", err)
	}
	if credFetches.Load() != 1 || lastSecTok != "tok-cont-1" || !strings.Contains(lastAuth, "Credential=AKIA-CONT-1/") {
		t.Fatalf("call 1 unexpected: fetches=%d tok=%q auth=%q", credFetches.Load(), lastSecTok, lastAuth)
	}

	// Call 2 (30 minutes later, still > 5m before expiry): uses cached credentials.
	now = now.Add(30 * time.Minute)
	if _, err := p.Generate(context.Background(), &ai.Request{Model: "m", UserPrompt: "hi2"}); err != nil {
		t.Fatalf("call 2: %v", err)
	}
	if credFetches.Load() != 1 {
		t.Fatalf("call 2 should have used cached creds, fetches=%d", credFetches.Load())
	}

	// Call 3 (56 minutes after fetch, within 5m of expiry): refreshes credentials.
	now = now.Add(26 * time.Minute)
	if _, err := p.Generate(context.Background(), &ai.Request{Model: "m", UserPrompt: "hi3"}); err != nil {
		t.Fatalf("call 3: %v", err)
	}
	if credFetches.Load() != 2 || lastSecTok != "tok-cont-2" {
		t.Fatalf("call 3 should have refreshed creds: fetches=%d tok=%q", credFetches.Load(), lastSecTok)
	}
}

func TestAWSCreds_ContainerRelativeURIWithTokenFile(t *testing.T) {
	t.Setenv("AWS_ACCESS_KEY_ID", "")
	t.Setenv("AWS_SECRET_ACCESS_KEY", "")
	t.Setenv("AWS_CONTAINER_CREDENTIALS_FULL_URI", "")
	t.Setenv("AWS_CONTAINER_AUTHORIZATION_TOKEN", "")

	tokFile := filepath.Join(t.TempDir(), "token")
	if err := os.WriteFile(tokFile, []byte("file-auth-token\n"), 0600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("AWS_CONTAINER_AUTHORIZATION_TOKEN_FILE", tokFile)
	t.Setenv("AWS_CONTAINER_CREDENTIALS_RELATIVE_URI", "/v2/credentials/abc")

	credServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v2/credentials/abc" || r.Header.Get("Authorization") != "file-auth-token" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]string{
			"AccessKeyId":     "AKIA-REL",
			"SecretAccessKey": "secret-rel",
			"Token":           "tok-rel",
			"Expiration":      time.Now().Add(time.Hour).UTC().Format(time.RFC3339),
		})
	}))
	defer credServer.Close()

	cache := newAuthCache()
	cache.awsContainerBaseURL = credServer.URL

	creds, err := cache.getAWSCredentials(context.Background(), pkg.AIProviderAuth{
		Type:        "aws-sigv4",
		Service:     "bedrock",
		Credentials: "default",
	}, os.Getenv)
	if err != nil {
		t.Fatalf("getAWSCredentials: %v", err)
	}
	if creds.AccessKeyID != "AKIA-REL" || creds.SessionToken != "tok-rel" {
		t.Errorf("unexpected creds: %+v", creds)
	}
}

func TestAWSCreds_IMDSv2_FlowCachingAndRefresh(t *testing.T) {
	t.Setenv("AWS_ACCESS_KEY_ID", "")
	t.Setenv("AWS_SECRET_ACCESS_KEY", "")
	t.Setenv("AWS_CONTAINER_CREDENTIALS_RELATIVE_URI", "")
	t.Setenv("AWS_CONTAINER_CREDENTIALS_FULL_URI", "")

	now := time.Date(2026, 12, 17, 14, 0, 0, 0, time.UTC)
	var tokenPuts, roleCredGets atomic.Int32

	imdsServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == http.MethodPut && r.URL.Path == "/latest/api/token":
			if r.Header.Get(imdsTokenTTLHeader) != imdsTokenTTLValue {
				w.WriteHeader(http.StatusBadRequest)
				return
			}
			tokenPuts.Add(1)
			_, _ = w.Write([]byte("imds-session-token-xyz"))
		case r.Method == http.MethodGet && r.URL.Path == "/latest/meta-data/iam/security-credentials/":
			if r.Header.Get(imdsTokenHeader) != "imds-session-token-xyz" {
				w.WriteHeader(http.StatusUnauthorized)
				return
			}
			_, _ = w.Write([]byte("bedrock-worker-role\n"))
		case r.Method == http.MethodGet && r.URL.Path == "/latest/meta-data/iam/security-credentials/bedrock-worker-role":
			if r.Header.Get(imdsTokenHeader) != "imds-session-token-xyz" {
				w.WriteHeader(http.StatusUnauthorized)
				return
			}
			n := roleCredGets.Add(1)
			_ = json.NewEncoder(w).Encode(map[string]string{
				"AccessKeyId":     "AKIA-IMDS-" + string(rune('0'+n)),
				"SecretAccessKey": "secret-imds",
				"Token":           "tok-imds-" + string(rune('0'+n)),
				"Expiration":      now.Add(1 * time.Hour).Format(time.RFC3339),
			})
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer imdsServer.Close()

	cache := newAuthCache()
	cache.now = func() time.Time { return now }
	cache.awsIMDSBaseURL = imdsServer.URL

	auth := pkg.AIProviderAuth{Type: "aws-sigv4", Service: "bedrock", Credentials: "imds"}

	c1, err := cache.getAWSCredentials(context.Background(), auth, os.Getenv)
	if err != nil {
		t.Fatalf("imds call 1: %v", err)
	}
	if c1.AccessKeyID != "AKIA-IMDS-1" || tokenPuts.Load() != 1 || roleCredGets.Load() != 1 {
		t.Fatalf("unexpected call 1: %+v puts=%d gets=%d", c1, tokenPuts.Load(), roleCredGets.Load())
	}

	// Within validity window: cached.
	now = now.Add(40 * time.Minute)
	c2, err := cache.getAWSCredentials(context.Background(), auth, os.Getenv)
	if err != nil {
		t.Fatalf("imds call 2: %v", err)
	}
	if c2.AccessKeyID != "AKIA-IMDS-1" || roleCredGets.Load() != 1 {
		t.Fatalf("expected cached creds on call 2, gets=%d", roleCredGets.Load())
	}

	// Within 5 minutes of expiry: refreshes.
	now = now.Add(16 * time.Minute)
	c3, err := cache.getAWSCredentials(context.Background(), auth, os.Getenv)
	if err != nil {
		t.Fatalf("imds call 3: %v", err)
	}
	if c3.AccessKeyID != "AKIA-IMDS-2" || roleCredGets.Load() != 2 {
		t.Fatalf("expected refreshed creds on call 3: %+v gets=%d", c3, roleCredGets.Load())
	}
}

func TestAWSCreds_AllSourcesFail_NoUnsignedRequestSent(t *testing.T) {
	t.Setenv("AWS_ACCESS_KEY_ID", "")
	t.Setenv("AWS_SECRET_ACCESS_KEY", "")
	t.Setenv("AWS_CONTAINER_CREDENTIALS_RELATIVE_URI", "")
	t.Setenv("AWS_CONTAINER_CREDENTIALS_FULL_URI", "")

	failingIMDS := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNotFound)
	}))
	defer failingIMDS.Close()

	var aiCalls atomic.Int32
	aiServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		aiCalls.Add(1)
		_, _ = w.Write([]byte(`{"text":"should never happen"}`))
	}))
	defer aiServer.Close()

	spec := &pkg.AIProviderSpec{
		SchemaVersion: 1,
		Name:          "bedrock",
		Endpoint:      aiServer.URL,
		RequestShape:  "simple_completion",
		ResponsePath:  "$.text",
		Auth: pkg.AIProviderAuth{
			Type:        "aws-sigv4",
			Service:     "bedrock",
			Region:      "us-east-1",
			Credentials: "default",
		},
	}

	p := New(spec, withAWSIMDSBaseURL(failingIMDS.URL))
	_, err := p.Generate(context.Background(), &ai.Request{Model: "m", UserPrompt: "hi"})
	if err == nil {
		t.Fatal("expected error when all AWS credential sources fail, got nil")
	}
	if aiCalls.Load() != 0 {
		t.Fatalf("unsigned request was sent to AI provider (%d calls)", aiCalls.Load())
	}
}

func TestAWSCreds_RegionResolution(t *testing.T) {
	t.Setenv("AWS_REGION", "eu-west-1")
	t.Setenv("AWS_DEFAULT_REGION", "ap-southeast-1")
	t.Setenv("CUSTOM_AWS_REGION", "ca-central-1")

	if r, err := resolveAWSRegion(pkg.AIProviderAuth{Region: "us-west-2"}, os.Getenv); err != nil || r != "us-west-2" {
		t.Errorf("explicit region = %q, %v", r, err)
	}
	if r, err := resolveAWSRegion(pkg.AIProviderAuth{}, os.Getenv); err != nil || r != "eu-west-1" {
		t.Errorf("AWS_REGION = %q, %v", r, err)
	}
	if r, err := resolveAWSRegion(pkg.AIProviderAuth{RegionEnv: "CUSTOM_AWS_REGION"}, os.Getenv); err != nil || r != "ca-central-1" {
		t.Errorf("custom region_env = %q, %v", r, err)
	}

	t.Setenv("AWS_REGION", "")
	if r, err := resolveAWSRegion(pkg.AIProviderAuth{}, os.Getenv); err != nil || r != "ap-southeast-1" {
		t.Errorf("AWS_DEFAULT_REGION fallback = %q, %v", r, err)
	}

	t.Setenv("AWS_DEFAULT_REGION", "")
	if _, err := resolveAWSRegion(pkg.AIProviderAuth{}, os.Getenv); err == nil {
		t.Error("expected error when no region configured")
	}
}
