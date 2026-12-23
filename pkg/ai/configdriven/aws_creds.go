package configdriven

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/sunholo-data/ailang/internal/pkg"
)

const (
	awsCredRefreshMargin = 5 * time.Minute
	imdsTokenTTLHeader   = "X-aws-ec2-metadata-token-ttl-seconds"
	imdsTokenHeader      = "X-aws-ec2-metadata-token"
	imdsTokenTTLValue    = "21600"
)

type awsJSONCredentials struct {
	AccessKeyID     string `json:"AccessKeyId"`
	SecretAccessKey string `json:"SecretAccessKey"`
	Token           string `json:"Token"`
	Expiration      string `json:"Expiration"`
}

func resolveAWSRegion(auth pkg.AIProviderAuth, lookup func(string) string) (string, error) {
	if auth.Region != "" {
		return auth.Region, nil
	}
	regionEnv := auth.RegionEnv
	if regionEnv == "" {
		regionEnv = "AWS_REGION"
	}
	if r := lookup(regionEnv); r != "" {
		return r, nil
	}
	if regionEnv == "AWS_REGION" {
		if r := lookup("AWS_DEFAULT_REGION"); r != "" {
			return r, nil
		}
	}
	return "", fmt.Errorf("aws-sigv4: region is unset (set auth.region or %s)", regionEnv)
}

func awsCredMargin(ttl time.Duration) time.Duration {
	if ttl <= 0 {
		return 0
	}
	tenPct := ttl / 10
	if tenPct < awsCredRefreshMargin {
		return tenPct
	}
	return awsCredRefreshMargin
}

func (c *authCache) cachedAWSCreds() (*awsCredentials, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.awsCreds == nil {
		return nil, false
	}
	margin := awsCredMargin(c.awsTTL)
	if !c.awsExpiry.IsZero() && !c.currentTime().Add(margin).Before(c.awsExpiry) {
		return nil, false
	}
	cp := *c.awsCreds
	return &cp, true
}

func (c *authCache) getAWSCredentials(ctx context.Context, auth pkg.AIProviderAuth, lookup func(string) string) (awsCredentials, error) {
	mode := auth.Credentials
	if mode == "" {
		mode = "default"
	}

	switch mode {
	case "env":
		creds, ok, err := awsEnvCredentials(lookup)
		if err != nil {
			return awsCredentials{}, err
		}
		if !ok {
			return awsCredentials{}, fmt.Errorf("aws-sigv4: AWS_ACCESS_KEY_ID and AWS_SECRET_ACCESS_KEY are unset (credentials=%q)", mode)
		}
		return creds, nil

	case "imds":
		if cached, ok := c.cachedAWSCreds(); ok {
			return *cached, nil
		}
		c.refreshMu.Lock()
		defer c.refreshMu.Unlock()
		if cached, ok := c.cachedAWSCreds(); ok {
			return *cached, nil
		}
		creds, expiry, ttl, err := c.fetchIMDSv2Credentials(ctx)
		if err != nil {
			return awsCredentials{}, err
		}
		c.storeAWSCreds(creds, expiry, ttl)
		return creds, nil

	case "default":
		// 1. Static/session env vars (checked directly; respects WithFrozenAuthEnvironment).
		if creds, ok, err := awsEnvCredentials(lookup); err != nil {
			return awsCredentials{}, err
		} else if ok {
			return creds, nil
		}

		// Cached dynamic credentials (container or IMDSv2).
		if cached, ok := c.cachedAWSCreds(); ok {
			return *cached, nil
		}
		c.refreshMu.Lock()
		defer c.refreshMu.Unlock()
		if cached, ok := c.cachedAWSCreds(); ok {
			return *cached, nil
		}

		var errs []string

		// 2. ECS/EKS Pod Identity container credentials.
		if hasAWSContainerEnv(lookup) {
			creds, expiry, ttl, err := c.fetchContainerCredentials(ctx, lookup)
			if err == nil {
				c.storeAWSCreds(creds, expiry, ttl)
				return creds, nil
			}
			errs = append(errs, "container: "+err.Error())
		}

		// 3. EC2 IMDSv2.
		creds, expiry, ttl, err := c.fetchIMDSv2Credentials(ctx)
		if err == nil {
			c.storeAWSCreds(creds, expiry, ttl)
			return creds, nil
		}
		errs = append(errs, "imds: "+err.Error())

		return awsCredentials{}, fmt.Errorf("aws-sigv4: failed to resolve AWS credentials (%s)", strings.Join(errs, "; "))

	default:
		return awsCredentials{}, fmt.Errorf("aws-sigv4: unknown credentials mode %q", mode)
	}
}

func (c *authCache) storeAWSCreds(creds awsCredentials, expiry time.Time, ttl time.Duration) {
	cp := creds
	c.mu.Lock()
	c.awsCreds = &cp
	c.awsExpiry = expiry
	c.awsTTL = ttl
	c.mu.Unlock()
}

func awsEnvCredentials(lookup func(string) string) (awsCredentials, bool, error) {
	ak := lookup("AWS_ACCESS_KEY_ID")
	sk := lookup("AWS_SECRET_ACCESS_KEY")
	st := lookup("AWS_SESSION_TOKEN")
	if ak == "" && sk == "" {
		return awsCredentials{}, false, nil
	}
	if ak == "" || sk == "" {
		return awsCredentials{}, false, fmt.Errorf("aws-sigv4: incomplete env credentials (both AWS_ACCESS_KEY_ID and AWS_SECRET_ACCESS_KEY must be set)")
	}
	return awsCredentials{
		AccessKeyID:     ak,
		SecretAccessKey: sk,
		SessionToken:    st,
	}, true, nil
}

func hasAWSContainerEnv(lookup func(string) string) bool {
	return lookup("AWS_CONTAINER_CREDENTIALS_RELATIVE_URI") != "" ||
		lookup("AWS_CONTAINER_CREDENTIALS_FULL_URI") != ""
}

func (c *authCache) fetchContainerCredentials(ctx context.Context, lookup func(string) string) (awsCredentials, time.Time, time.Duration, error) {
	var endpoint string
	if rel := lookup("AWS_CONTAINER_CREDENTIALS_RELATIVE_URI"); rel != "" {
		base := strings.TrimRight(c.effectiveAWSContainerBaseURL(), "/")
		if !strings.HasPrefix(rel, "/") {
			rel = "/" + rel
		}
		endpoint = base + rel
	} else if full := lookup("AWS_CONTAINER_CREDENTIALS_FULL_URI"); full != "" {
		endpoint = full
	} else {
		return awsCredentials{}, time.Time{}, 0, fmt.Errorf("no container credentials URI configured")
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return awsCredentials{}, time.Time{}, 0, fmt.Errorf("build request: %w", err)
	}

	authTok, err := resolveContainerAuthToken(lookup)
	if err != nil {
		return awsCredentials{}, time.Time{}, 0, err
	}
	if authTok != "" {
		req.Header.Set("Authorization", authTok)
	}

	body, err := c.doTokenRequest(req, "aws-container")
	if err != nil {
		return awsCredentials{}, time.Time{}, 0, err
	}
	return c.parseAWSJSONCredentials(body, "aws-container")
}

func resolveContainerAuthToken(lookup func(string) string) (string, error) {
	if tok := lookup("AWS_CONTAINER_AUTHORIZATION_TOKEN"); tok != "" {
		return tok, nil
	}
	if tokFile := lookup("AWS_CONTAINER_AUTHORIZATION_TOKEN_FILE"); tokFile != "" {
		data, err := os.ReadFile(tokFile)
		if err != nil {
			return "", fmt.Errorf("read AWS_CONTAINER_AUTHORIZATION_TOKEN_FILE: %w", err)
		}
		return strings.TrimSpace(string(data)), nil
	}
	return "", nil
}

func (c *authCache) fetchIMDSv2Credentials(ctx context.Context) (awsCredentials, time.Time, time.Duration, error) {
	base := strings.TrimRight(c.effectiveAWSIMDSBaseURL(), "/")

	// Step 1: PUT /latest/api/token for IMDSv2 session token.
	tokReq, err := http.NewRequestWithContext(ctx, http.MethodPut, base+"/latest/api/token", nil)
	if err != nil {
		return awsCredentials{}, time.Time{}, 0, fmt.Errorf("build IMDSv2 token request: %w", err)
	}
	tokReq.Header.Set(imdsTokenTTLHeader, imdsTokenTTLValue)
	tokBody, err := c.doTokenRequest(tokReq, "aws-imds-token")
	if err != nil {
		return awsCredentials{}, time.Time{}, 0, err
	}
	imdsToken := strings.TrimSpace(string(tokBody))
	if imdsToken == "" {
		return awsCredentials{}, time.Time{}, 0, fmt.Errorf("IMDSv2 returned empty session token")
	}

	// Step 2: GET /latest/meta-data/iam/security-credentials/ to discover role name.
	roleListReq, err := http.NewRequestWithContext(ctx, http.MethodGet, base+"/latest/meta-data/iam/security-credentials/", nil)
	if err != nil {
		return awsCredentials{}, time.Time{}, 0, fmt.Errorf("build IMDSv2 role list request: %w", err)
	}
	roleListReq.Header.Set(imdsTokenHeader, imdsToken)
	roleListBody, err := c.doTokenRequest(roleListReq, "aws-imds-role")
	if err != nil {
		return awsCredentials{}, time.Time{}, 0, err
	}
	roleName := firstNonEmptyLine(string(roleListBody))
	if roleName == "" {
		return awsCredentials{}, time.Time{}, 0, fmt.Errorf("IMDSv2 returned no IAM role")
	}

	// Step 3: GET /latest/meta-data/iam/security-credentials/<role>.
	credReq, err := http.NewRequestWithContext(ctx, http.MethodGet, base+"/latest/meta-data/iam/security-credentials/"+roleName, nil)
	if err != nil {
		return awsCredentials{}, time.Time{}, 0, fmt.Errorf("build IMDSv2 credentials request: %w", err)
	}
	credReq.Header.Set(imdsTokenHeader, imdsToken)
	credBody, err := c.doTokenRequest(credReq, "aws-imds-creds")
	if err != nil {
		return awsCredentials{}, time.Time{}, 0, err
	}
	return c.parseAWSJSONCredentials(credBody, "aws-imds")
}

func (c *authCache) parseAWSJSONCredentials(body []byte, label string) (awsCredentials, time.Time, time.Duration, error) {
	var parsed awsJSONCredentials
	if err := json.Unmarshal(body, &parsed); err != nil {
		return awsCredentials{}, time.Time{}, 0, fmt.Errorf("%s: invalid JSON credentials response", label)
	}
	if parsed.AccessKeyID == "" || parsed.SecretAccessKey == "" {
		return awsCredentials{}, time.Time{}, 0, fmt.Errorf("%s: response missing AccessKeyId or SecretAccessKey", label)
	}

	var expiry time.Time
	var ttl time.Duration
	if parsed.Expiration != "" {
		if t, ok := parseExpiryTimestamp(parsed.Expiration); ok {
			expiry = t
			ttl = expiry.Sub(c.currentTime())
			if ttl < 0 {
				ttl = 0
			}
		}
	}
	return awsCredentials{
		AccessKeyID:     parsed.AccessKeyID,
		SecretAccessKey: parsed.SecretAccessKey,
		SessionToken:    parsed.Token,
	}, expiry, ttl, nil
}

func firstNonEmptyLine(s string) string {
	for _, line := range strings.Split(s, "\n") {
		trimmed := strings.TrimSpace(line)
		if trimmed != "" {
			return trimmed
		}
	}
	return ""
}

func applySigV4Auth(ctx context.Context, req *http.Request, body []byte, auth pkg.AIProviderAuth, cache *authCache, lookup func(string) string) error {
	if auth.Service == "" {
		return fmt.Errorf("aws-sigv4: auth.service is required")
	}
	if cache == nil {
		cache = newAuthCache()
	}
	region, err := resolveAWSRegion(auth, lookup)
	if err != nil {
		return err
	}
	creds, err := cache.getAWSCredentials(ctx, auth, lookup)
	if err != nil {
		return err
	}
	signSigV4(req, body, creds, region, auth.Service, cache.currentTime())
	return nil
}
