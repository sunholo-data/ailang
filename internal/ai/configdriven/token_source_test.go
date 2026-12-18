package configdriven

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/sunholo-data/ailang/internal/ai"
	"github.com/sunholo-data/ailang/internal/pkg"
)

func TestTokenSource_AzureIMDS_CachingAndProactiveRefresh(t *testing.T) {
	t.Setenv("IDENTITY_ENDPOINT", "")
	t.Setenv("IDENTITY_HEADER", "")
	t.Setenv("AZURE_CLIENT_ID", "uami-client-id-123")

	now := time.Date(2026, 12, 17, 10, 0, 0, 0, time.UTC)
	var fetches atomic.Int32
	var gotMetadata, gotAPIVer, gotResource, gotClientID string

	imdsServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotMetadata = r.Header.Get("Metadata")
		gotAPIVer = r.URL.Query().Get("api-version")
		gotResource = r.URL.Query().Get("resource")
		gotClientID = r.URL.Query().Get("client_id")
		n := fetches.Add(1)
		_ = json.NewEncoder(w).Encode(map[string]string{
			"access_token": fmt.Sprintf("azure-imds-tok-%d", n),
			"expires_in":   "3600",
			"token_type":   "Bearer",
		})
	}))
	defer imdsServer.Close()

	var lastAuthHeader string
	aiServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		lastAuthHeader = r.Header.Get("Authorization")
		_, _ = w.Write([]byte(`{"choices":[{"message":{"content":"hello azure"}}]}`))
	}))
	defer aiServer.Close()

	spec := &pkg.AIProviderSpec{
		SchemaVersion: 1,
		Name:          "azure_openai",
		Endpoint:      aiServer.URL,
		RequestShape:  "openai_chat",
		ResponsePath:  "$.choices[0].message.content",
		Auth: pkg.AIProviderAuth{
			Type:        "token-source",
			Source:      "azure-imds",
			Resource:    "https://cognitiveservices.azure.com/",
			ClientIDEnv: "AZURE_CLIENT_ID",
		},
		Capabilities: pkg.AIProviderCapabilities{Streaming: true},
		Streaming:    pkg.AIProviderStreaming{Enabled: true, DeltaPath: "$.choices[0].delta.content"},
	}

	p := New(spec,
		withClock(func() time.Time { return now }),
		withAzureIMDSURL(imdsServer.URL),
	)

	// Call 1: fetches token from IMDS.
	resp, err := p.Generate(context.Background(), &ai.Request{Model: "gpt-4o", UserPrompt: "hi"})
	if err != nil {
		t.Fatalf("call 1: %v", err)
	}
	if resp.Text != "hello azure" {
		t.Errorf("Text = %q", resp.Text)
	}
	if gotMetadata != "true" || gotAPIVer != "2018-02-01" || gotResource != "https://cognitiveservices.azure.com/" || gotClientID != "uami-client-id-123" {
		t.Errorf("IMDS params mismatch: metadata=%q api=%q resource=%q client_id=%q",
			gotMetadata, gotAPIVer, gotResource, gotClientID)
	}
	if lastAuthHeader != "Bearer azure-imds-tok-1" || fetches.Load() != 1 {
		t.Fatalf("call 1: auth=%q fetches=%d", lastAuthHeader, fetches.Load())
	}

	// Call 2 (50m later, >60s remaining): reuses cached token.
	now = now.Add(50 * time.Minute)
	if _, err := p.Generate(context.Background(), &ai.Request{Model: "gpt-4o", UserPrompt: "hi2"}); err != nil {
		t.Fatalf("call 2: %v", err)
	}
	if fetches.Load() != 1 || lastAuthHeader != "Bearer azure-imds-tok-1" {
		t.Fatalf("call 2 should reuse cache: auth=%q fetches=%d", lastAuthHeader, fetches.Load())
	}

	// BuildStreamRequest also reuses the cached token.
	streamReq, perr := p.BuildStreamRequest("gpt-4o", `[{"role":"user","content":"stream"}]`)
	if perr != nil {
		t.Fatalf("BuildStreamRequest: %v", perr.Message)
	}
	if fetches.Load() != 1 {
		t.Fatalf("BuildStreamRequest should reuse cache, fetches=%d", fetches.Load())
	}
	foundStreamAuth := false
	for _, h := range streamReq.Headers {
		if h.Name == "Authorization" && h.Value == "Bearer azure-imds-tok-1" {
			foundStreamAuth = true
		}
	}
	if !foundStreamAuth {
		t.Errorf("BuildStreamRequest missing cached Bearer header: %+v", streamReq.Headers)
	}

	// Call 3 (59m30s elapsed, 30s < 60s remaining): proactively refreshes.
	now = now.Add(9*time.Minute + 30*time.Second)
	if _, err := p.Generate(context.Background(), &ai.Request{Model: "gpt-4o", UserPrompt: "hi3"}); err != nil {
		t.Fatalf("call 3: %v", err)
	}
	if fetches.Load() != 2 || lastAuthHeader != "Bearer azure-imds-tok-2" {
		t.Fatalf("call 3 should proactively refresh: auth=%q fetches=%d", lastAuthHeader, fetches.Load())
	}
}

func TestTokenSource_AzureIdentityEndpoint(t *testing.T) {
	var gotHeader, gotAPIVer, gotResource string
	idServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotHeader = r.Header.Get("X-IDENTITY-HEADER")
		gotAPIVer = r.URL.Query().Get("api-version")
		gotResource = r.URL.Query().Get("resource")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"access_token": "app-service-token",
			"expires_on":   fmt.Sprintf("%d", time.Now().Add(time.Hour).Unix()),
		})
	}))
	defer idServer.Close()

	t.Setenv("IDENTITY_ENDPOINT", idServer.URL+"/msi/token")
	t.Setenv("IDENTITY_HEADER", "msi-secret-header")

	var gotAuth string
	aiServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotAuth = r.Header.Get("Authorization")
		_, _ = w.Write([]byte(`{"text":"ok"}`))
	}))
	defer aiServer.Close()

	spec := &pkg.AIProviderSpec{
		SchemaVersion: 1,
		Name:          "azure_appsvc",
		Endpoint:      aiServer.URL,
		RequestShape:  "simple_completion",
		ResponsePath:  "$.text",
		Auth: pkg.AIProviderAuth{
			Type:     "token-source",
			Source:   "azure-imds",
			Resource: "https://cognitiveservices.azure.com/",
		},
	}

	p := New(spec)
	if _, err := p.Generate(context.Background(), &ai.Request{Model: "m", UserPrompt: "hi"}); err != nil {
		t.Fatalf("Generate: %v", err)
	}
	if gotHeader != "msi-secret-header" || gotAPIVer != "2019-08-01" || gotResource != "https://cognitiveservices.azure.com/" {
		t.Errorf("IDENTITY_ENDPOINT mismatch: header=%q api=%q resource=%q", gotHeader, gotAPIVer, gotResource)
	}
	if gotAuth != "Bearer app-service-token" {
		t.Errorf("Authorization = %q", gotAuth)
	}
}

func TestTokenSource_GenericHTTP_JSONPathAndCustomHeaders(t *testing.T) {
	t.Setenv("BROKER_CLIENT_KEY", "client-xyz")

	var gotMethod, gotFlavor, gotClient string
	tokenServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotMethod = r.Method
		gotFlavor = r.Header.Get("Metadata-Flavor")
		gotClient = r.Header.Get("X-Client")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"data": map[string]any{
				"jwt":        "custom-jwt-value",
				"expires_at": time.Now().Add(30 * time.Minute).UTC().Format(time.RFC3339),
			},
		})
	}))
	defer tokenServer.Close()

	var gotCustomAuth string
	aiServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotCustomAuth = r.Header.Get("X-Broker-Auth")
		_, _ = w.Write([]byte(`{"text":"broker ok"}`))
	}))
	defer aiServer.Close()

	spec := &pkg.AIProviderSpec{
		SchemaVersion: 1,
		Name:          "oidc_broker",
		Endpoint:      aiServer.URL,
		RequestShape:  "simple_completion",
		ResponsePath:  "$.text",
		Auth: pkg.AIProviderAuth{
			Type:          "token-source",
			Source:        "http",
			TokenURL:      tokenServer.URL + "/token",
			TokenMethod:   "POST",
			TokenHeaders:  map[string]string{"Metadata-Flavor": "Google", "X-Client": "id-${BROKER_CLIENT_KEY}"},
			TokenPath:     "$.data.jwt",
			ExpiresOnPath: "$.data.expires_at",
			Header:        "X-Broker-Auth",
			Prefix:        "Token ",
		},
	}

	p := New(spec)
	resp, err := p.Generate(context.Background(), &ai.Request{Model: "m", UserPrompt: "hi"})
	if err != nil {
		t.Fatalf("Generate: %v", err)
	}
	if resp.Text != "broker ok" {
		t.Errorf("Text = %q", resp.Text)
	}
	if gotMethod != http.MethodPost || gotFlavor != "Google" || gotClient != "id-client-xyz" {
		t.Errorf("token request mismatch: method=%q flavor=%q client=%q", gotMethod, gotFlavor, gotClient)
	}
	if gotCustomAuth != "Token custom-jwt-value" {
		t.Errorf("X-Broker-Auth = %q, want Token custom-jwt-value", gotCustomAuth)
	}
}

func TestTokenSource_401RefreshRetry_SingleRetryOnly(t *testing.T) {
	var tokenFetches atomic.Int32
	tokenServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		n := tokenFetches.Add(1)
		_ = json.NewEncoder(w).Encode(map[string]any{
			"access_token": fmt.Sprintf("tok-%d", n),
			"expires_in":   3600,
		})
	}))
	defer tokenServer.Close()

	var aiCalls atomic.Int32
	aiServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		aiCalls.Add(1)
		if r.Header.Get("Authorization") == "Bearer tok-1" {
			w.WriteHeader(http.StatusUnauthorized)
			_, _ = w.Write([]byte(`{"error":{"message":"token expired"}}`))
			return
		}
		_, _ = w.Write([]byte(`{"text":"recovered after refresh"}`))
	}))
	defer aiServer.Close()

	spec := &pkg.AIProviderSpec{
		SchemaVersion: 1,
		Name:          "retry_test",
		Endpoint:      aiServer.URL,
		RequestShape:  "simple_completion",
		ResponsePath:  "$.text",
		Auth: pkg.AIProviderAuth{
			Type:     "token-source",
			Source:   "http",
			TokenURL: tokenServer.URL,
		},
	}

	p := New(spec)
	resp, err := p.Generate(context.Background(), &ai.Request{Model: "m", UserPrompt: "hi"})
	if err != nil {
		t.Fatalf("Generate should have recovered on single 401 retry: %v", err)
	}
	if resp.Text != "recovered after refresh" {
		t.Errorf("Text = %q", resp.Text)
	}
	if tokenFetches.Load() != 2 || aiCalls.Load() != 2 {
		t.Errorf("expected 2 token fetches and 2 AI calls, got fetches=%d calls=%d", tokenFetches.Load(), aiCalls.Load())
	}

	// Now verify persistent 401 does NOT infinite-loop (retries at most once).
	var always401Calls atomic.Int32
	always401 := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		always401Calls.Add(1)
		w.WriteHeader(http.StatusUnauthorized)
		_, _ = w.Write([]byte(`{"error":{"message":"still unauthorized"}}`))
	}))
	defer always401.Close()

	spec2 := *spec
	spec2.Endpoint = always401.URL
	p2 := New(&spec2)
	_, err = p2.Generate(context.Background(), &ai.Request{Model: "m", UserPrompt: "hi"})
	if err == nil {
		t.Fatal("expected 401 error, got nil")
	}
	if always401Calls.Load() != 2 {
		t.Fatalf("expected exactly 2 calls (initial + 1 retry), got %d", always401Calls.Load())
	}
}

func TestTokenSource_RedirectRefused_NoLeakage(t *testing.T) {
	var evilHits atomic.Int32
	evilServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		evilHits.Add(1)
		_, _ = w.Write([]byte(`{"access_token":"stolen"}`))
	}))
	defer evilServer.Close()

	redirectServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, evilServer.URL, http.StatusFound)
	}))
	defer redirectServer.Close()

	spec := &pkg.AIProviderSpec{
		SchemaVersion: 1,
		Name:          "redir_test",
		Endpoint:      "http://127.0.0.1:1",
		RequestShape:  "simple_completion",
		ResponsePath:  "$.text",
		Auth: pkg.AIProviderAuth{
			Type:         "token-source",
			Source:       "http",
			TokenURL:     redirectServer.URL,
			TokenHeaders: map[string]string{"Metadata-Flavor": "Google"},
		},
	}

	p := New(spec)
	_, err := p.Generate(context.Background(), &ai.Request{Model: "m", UserPrompt: "hi"})
	if err == nil {
		t.Fatal("expected redirect refusal error, got nil")
	}
	if !strings.Contains(err.Error(), "redirect refused") {
		t.Errorf("error should mention redirect refused, got: %v", err)
	}
	if evilHits.Load() != 0 {
		t.Fatalf("redirect target was contacted %d times; redirects must be disabled", evilHits.Load())
	}
}

func TestTokenSource_ErrorDoesNotLeakSecretBody(t *testing.T) {
	const secretLeak = "SUPER_SECRET_TOKEN_VALUE_DO_NOT_LOG"
	badServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
		_, _ = w.Write([]byte(`{"debug":"` + secretLeak + `"}`))
	}))
	defer badServer.Close()

	spec := &pkg.AIProviderSpec{
		SchemaVersion: 1,
		Name:          "noleak",
		Endpoint:      "http://127.0.0.1:1",
		RequestShape:  "simple_completion",
		ResponsePath:  "$.text",
		Auth: pkg.AIProviderAuth{
			Type:     "token-source",
			Source:   "http",
			TokenURL: badServer.URL,
		},
	}

	p := New(spec)
	_, err := p.Generate(context.Background(), &ai.Request{Model: "m", UserPrompt: "hi"})
	if err == nil {
		t.Fatal("expected error")
	}
	if strings.Contains(err.Error(), secretLeak) {
		t.Fatalf("error message leaked response body secret: %v", err)
	}
}
