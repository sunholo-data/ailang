package configdriven

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"math"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/sunholo-data/ailang/internal/pkg"
)

const (
	defaultAzureIMDSURL        = "http://169.254.169.254/metadata/identity/oauth2/token"
	defaultAWSContainerBaseURL = "http://169.254.170.2"
	defaultAWSIMDSBaseURL      = "http://169.254.169.254"
	defaultTokenTimeout        = 5 * time.Second
	defaultFallbackTokenTTL    = 5 * time.Minute
	maxTokenResponseBytes      = 1 << 20 // 1 MiB safety cap
)

// authCache holds per-Provider cached short-lived bearer tokens and temporary
// AWS credentials, protected by a read/write mutex and a singleflight refresh
// lock so concurrent callers do not stampede token or metadata endpoints.
type authCache struct {
	mu        sync.Mutex
	refreshMu sync.Mutex

	now         func() time.Time
	tokenClient *http.Client

	azureIMDSURL        string
	awsContainerBaseURL string
	awsIMDSBaseURL      string

	// Cached token-source state
	token       string
	tokenExpiry time.Time
	tokenTTL    time.Duration

	// Cached AWS temporary credentials state
	awsCreds  *awsCredentials
	awsExpiry time.Time
	awsTTL    time.Duration
}

func newTokenHTTPClient() *http.Client {
	return &http.Client{
		Timeout: defaultTokenTimeout,
		CheckRedirect: func(*http.Request, []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}
}

func newAuthCache() *authCache {
	return &authCache{
		now:                 time.Now,
		tokenClient:         newTokenHTTPClient(),
		azureIMDSURL:        defaultAzureIMDSURL,
		awsContainerBaseURL: defaultAWSContainerBaseURL,
		awsIMDSBaseURL:      defaultAWSIMDSBaseURL,
	}
}

func (c *authCache) currentTime() time.Time {
	if c != nil && c.now != nil {
		return c.now()
	}
	return time.Now()
}

func (c *authCache) httpClient() *http.Client {
	if c != nil && c.tokenClient != nil {
		return c.tokenClient
	}
	return newTokenHTTPClient()
}

func (c *authCache) effectiveAzureIMDSURL() string {
	if c != nil && c.azureIMDSURL != "" {
		return c.azureIMDSURL
	}
	return defaultAzureIMDSURL
}

func (c *authCache) effectiveAWSContainerBaseURL() string {
	if c != nil && c.awsContainerBaseURL != "" {
		return c.awsContainerBaseURL
	}
	return defaultAWSContainerBaseURL
}

func (c *authCache) effectiveAWSIMDSBaseURL() string {
	if c != nil && c.awsIMDSBaseURL != "" {
		return c.awsIMDSBaseURL
	}
	return defaultAWSIMDSBaseURL
}

// tokenRefreshMargin returns the proactive refresh window: 60s or 10% of TTL,
// whichever is smaller.
func tokenRefreshMargin(ttl time.Duration) time.Duration {
	if ttl <= 0 {
		return 0
	}
	tenPct := ttl / 10
	if tenPct < 60*time.Second {
		return tenPct
	}
	return 60 * time.Second
}

func (c *authCache) cachedToken() (string, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.token == "" {
		return "", false
	}
	margin := tokenRefreshMargin(c.tokenTTL)
	if !c.tokenExpiry.IsZero() && !c.currentTime().Add(margin).Before(c.tokenExpiry) {
		return "", false
	}
	return c.token, true
}

// invalidateToken clears the cached bearer token (called once on HTTP 401).
func (c *authCache) invalidateToken() {
	if c == nil {
		return
	}
	c.mu.Lock()
	c.token = ""
	c.tokenExpiry = time.Time{}
	c.tokenTTL = 0
	c.mu.Unlock()
}

func (c *authCache) getToken(ctx context.Context, auth pkg.AIProviderAuth, lookup func(string) string) (string, error) {
	if tok, ok := c.cachedToken(); ok {
		return tok, nil
	}
	c.refreshMu.Lock()
	defer c.refreshMu.Unlock()
	if tok, ok := c.cachedToken(); ok {
		return tok, nil
	}
	tok, expiry, ttl, err := c.fetchToken(ctx, auth, lookup)
	if err != nil {
		return "", err
	}
	c.mu.Lock()
	c.token = tok
	c.tokenExpiry = expiry
	c.tokenTTL = ttl
	c.mu.Unlock()
	return tok, nil
}

func (c *authCache) fetchToken(ctx context.Context, auth pkg.AIProviderAuth, lookup func(string) string) (string, time.Time, time.Duration, error) {
	switch auth.Source {
	case "azure-imds":
		return c.fetchAzureIMDSToken(ctx, auth, lookup)
	case "http":
		return c.fetchHTTPToken(ctx, auth, lookup)
	default:
		return "", time.Time{}, 0, fmt.Errorf("unknown token-source %q", auth.Source)
	}
}

func (c *authCache) fetchAzureIMDSToken(ctx context.Context, auth pkg.AIProviderAuth, lookup func(string) string) (string, time.Time, time.Duration, error) {
	if auth.Resource == "" {
		return "", time.Time{}, 0, fmt.Errorf("token-source azure-imds requires auth.resource")
	}

	identityEndpoint := lookup("IDENTITY_ENDPOINT")
	identityHeader := lookup("IDENTITY_HEADER")

	var rawURL string
	var apiVersion string
	var hdrName, hdrVal string

	if identityEndpoint != "" && identityHeader != "" {
		rawURL = identityEndpoint
		apiVersion = "2019-08-01"
		hdrName = "X-IDENTITY-HEADER"
		hdrVal = identityHeader
	} else {
		rawURL = c.effectiveAzureIMDSURL()
		apiVersion = "2018-02-01"
		hdrName = "Metadata"
		hdrVal = "true"
	}

	u, err := url.Parse(rawURL)
	if err != nil {
		return "", time.Time{}, 0, fmt.Errorf("token-source azure-imds: invalid endpoint URL: %w", err)
	}
	q := u.Query()
	q.Set("api-version", apiVersion)
	q.Set("resource", auth.Resource)
	if auth.ClientIDEnv != "" {
		if cid := lookup(auth.ClientIDEnv); cid != "" {
			q.Set("client_id", cid)
		}
	}
	u.RawQuery = q.Encode()

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u.String(), nil)
	if err != nil {
		return "", time.Time{}, 0, fmt.Errorf("token-source azure-imds: build request: %w", err)
	}
	req.Header.Set(hdrName, hdrVal)

	body, err := c.doTokenRequest(req, "azure-imds")
	if err != nil {
		return "", time.Time{}, 0, err
	}

	var parsed any
	if err := json.Unmarshal(body, &parsed); err != nil {
		return "", time.Time{}, 0, fmt.Errorf("token-source azure-imds: invalid JSON response")
	}

	token, err := extractString(parsed, "$.access_token")
	if err != nil || token == "" {
		return "", time.Time{}, 0, fmt.Errorf("token-source azure-imds: missing access_token in response")
	}

	expiry, ttl := c.resolveTokenExpiry(parsed, "$.expires_in", "$.expires_on")
	return token, expiry, ttl, nil
}

func (c *authCache) fetchHTTPToken(ctx context.Context, auth pkg.AIProviderAuth, lookup func(string) string) (string, time.Time, time.Duration, error) {
	if auth.TokenURL == "" {
		return "", time.Time{}, 0, fmt.Errorf("token-source http requires auth.token_url")
	}
	method := auth.TokenMethod
	if method == "" {
		method = http.MethodGet
	}

	req, err := http.NewRequestWithContext(ctx, method, auth.TokenURL, nil)
	if err != nil {
		return "", time.Time{}, 0, fmt.Errorf("token-source http: build request: %w", err)
	}
	for k, v := range auth.TokenHeaders {
		resolved, err := interpolateEnv(v, lookup)
		if err != nil {
			return "", time.Time{}, 0, fmt.Errorf("token-source http: token_headers[%q]: %w", k, err)
		}
		req.Header.Set(k, resolved)
	}

	body, err := c.doTokenRequest(req, "http")
	if err != nil {
		return "", time.Time{}, 0, err
	}

	var parsed any
	if err := json.Unmarshal(body, &parsed); err != nil {
		return "", time.Time{}, 0, fmt.Errorf("token-source http: invalid JSON response")
	}

	tokenPath := auth.TokenPath
	if tokenPath == "" {
		tokenPath = "$.access_token"
	}
	token, err := extractString(parsed, tokenPath)
	if err != nil || token == "" {
		return "", time.Time{}, 0, fmt.Errorf("token-source http: failed to extract token at %s", tokenPath)
	}

	expiresInPath := auth.ExpiresInPath
	expiresOnPath := auth.ExpiresOnPath
	if expiresInPath == "" && expiresOnPath == "" {
		expiresInPath = "$.expires_in"
		expiresOnPath = "$.expires_on"
	}
	expiry, ttl := c.resolveTokenExpiry(parsed, expiresInPath, expiresOnPath)
	return token, expiry, ttl, nil
}

// doTokenRequest executes an HTTP request against a token or metadata endpoint
// using the non-redirecting short-timeout client. Never includes response bodies
// or secrets in returned errors.
func (c *authCache) doTokenRequest(req *http.Request, label string) ([]byte, error) {
	resp, err := c.httpClient().Do(req)
	if err != nil {
		return nil, fmt.Errorf("token-source %s: request failed: %w", label, err)
	}
	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode >= 300 && resp.StatusCode < 400 {
		return nil, fmt.Errorf("token-source %s: redirect refused (HTTP %d)", label, resp.StatusCode)
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, fmt.Errorf("token-source %s: endpoint returned HTTP %d", label, resp.StatusCode)
	}

	body, err := io.ReadAll(io.LimitReader(resp.Body, maxTokenResponseBytes))
	if err != nil {
		return nil, fmt.Errorf("token-source %s: read response failed: %w", label, err)
	}
	return body, nil
}

func (c *authCache) resolveTokenExpiry(parsed any, expiresInPath, expiresOnPath string) (time.Time, time.Duration) {
	now := c.currentTime()
	if expiresInPath != "" {
		if v, err := extractPath(parsed, expiresInPath); err == nil {
			if secs, ok := parseNumericSeconds(v); ok && secs > 0 {
				ttl := time.Duration(secs * float64(time.Second))
				return now.Add(ttl), ttl
			}
		}
	}
	if expiresOnPath != "" {
		if v, err := extractPath(parsed, expiresOnPath); err == nil {
			if exp, ok := parseExpiryTimestamp(v); ok {
				ttl := exp.Sub(now)
				if ttl < 0 {
					ttl = 0
				}
				return exp, ttl
			}
		}
	}
	return now.Add(defaultFallbackTokenTTL), defaultFallbackTokenTTL
}

func parseNumericSeconds(v any) (float64, bool) {
	switch n := v.(type) {
	case float64:
		if math.IsNaN(n) || math.IsInf(n, 0) {
			return 0, false
		}
		return n, true
	case int:
		return float64(n), true
	case string:
		f, err := strconv.ParseFloat(strings.TrimSpace(n), 64)
		if err != nil || math.IsNaN(f) || math.IsInf(f, 0) {
			return 0, false
		}
		return f, true
	}
	return 0, false
}

func parseExpiryTimestamp(v any) (time.Time, bool) {
	switch val := v.(type) {
	case float64:
		if math.IsNaN(val) || math.IsInf(val, 0) || val <= 0 {
			return time.Time{}, false
		}
		return time.Unix(int64(val), 0).UTC(), true
	case string:
		s := strings.TrimSpace(val)
		if s == "" {
			return time.Time{}, false
		}
		if secs, err := strconv.ParseInt(s, 10, 64); err == nil && secs > 0 {
			return time.Unix(secs, 0).UTC(), true
		}
		if t, err := time.Parse(time.RFC3339, s); err == nil {
			return t.UTC(), true
		}
		if t, err := time.Parse(time.RFC3339Nano, s); err == nil {
			return t.UTC(), true
		}
	}
	return time.Time{}, false
}

func applyTokenSourceAuth(ctx context.Context, req *http.Request, auth pkg.AIProviderAuth, cache *authCache, lookup func(string) string) error {
	if cache == nil {
		cache = newAuthCache()
	}
	token, err := cache.getToken(ctx, auth, lookup)
	if err != nil {
		return err
	}
	header := auth.Header
	if header == "" {
		header = "Authorization"
	}
	prefix := auth.Prefix
	if prefix == "" {
		prefix = "Bearer "
	}
	req.Header.Set(header, prefix+token)
	return nil
}
