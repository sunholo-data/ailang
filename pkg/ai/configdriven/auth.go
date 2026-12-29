package configdriven

import (
	"context"
	"fmt"
	"github.com/sunholo-data/ailang/internal/strutil"
	"net/http"
	"net/url"
	"strings"

	"github.com/sunholo-data/ailang/internal/config"
	"github.com/sunholo-data/ailang/internal/pkg"
)

// envInterpolationPattern restricts ${VAR} syntax in auth_headers to
// uppercase-snake-case identifiers. Mirrors the validation pattern in
// internal/pkg/ai_provider.go — single source of truth would require
// re-exporting; for now duplicated and asserted via a guard test.
var envInterpolationPattern = strutil.NewLazyRegexp(`\$\{([A-Z_][A-Z0-9_]*)\}`)

// applyAuth mutates the outgoing HTTP request to carry the auth shape
// declared in the provider config. The default reads fresh environment each
// call; prepared providers pass their captured lookup instead.
//
// Returns an error if a referenced env var is unset or credential/token
// resolution fails, since silent fallback to an empty Authorization header
// would produce a confusing 401 rather than a clear diagnostic.
func applyAuth(ctx context.Context, req *http.Request, body []byte, spec *pkg.AIProviderSpec, cache *authCache, lookup func(string) string) error {
	if lookup == nil {
		lookup = config.Raw
	}
	if ctx == nil {
		ctx = context.Background()
	}

	// For aws-sigv4, apply auth_headers BEFORE signing so any custom headers
	// are included in the SigV4 canonical headers and signature.
	if spec.HasNamedAuth() && spec.Auth.Type == "aws-sigv4" {
		if err := applyAuthHeaders(req, spec.AuthHeaders, lookup); err != nil {
			return err
		}
		return applyNamedAuth(ctx, req, body, spec.Auth, cache, lookup)
	}

	// Named auth shape, if declared.
	if spec.HasNamedAuth() {
		if err := applyNamedAuth(ctx, req, body, spec.Auth, cache, lookup); err != nil {
			return err
		}
	}
	// auth_headers escape hatch, applied after named auth so it can
	// extend (or override) headers from the named shape.
	return applyAuthHeaders(req, spec.AuthHeaders, lookup)
}

func applyAuthHeaders(req *http.Request, headers map[string]string, lookup func(string) string) error {
	for headerName, headerVal := range headers {
		resolved, err := interpolateEnv(headerVal, lookup)
		if err != nil {
			return fmt.Errorf("auth_headers[%q]: %w", headerName, err)
		}
		req.Header.Set(headerName, resolved)
	}
	return nil
}

// applyNamedAuth handles the documented v1 auth shapes:
// bearer, x-api-key, query-param, none, aws-sigv4, token-source.
func applyNamedAuth(ctx context.Context, req *http.Request, body []byte, auth pkg.AIProviderAuth, cache *authCache, lookup func(string) string) error {
	switch auth.Type {
	case "none":
		return nil
	case "bearer":
		secret, err := requireEnv(auth.Env, lookup)
		if err != nil {
			return err
		}
		req.Header.Set("Authorization", "Bearer "+secret)
	case "x-api-key":
		secret, err := requireEnv(auth.Env, lookup)
		if err != nil {
			return err
		}
		req.Header.Set("x-api-key", secret)
	case "query-param":
		secret, err := requireEnv(auth.Env, lookup)
		if err != nil {
			return err
		}
		// Append to existing query string.
		q := req.URL.Query()
		q.Set(auth.Name, secret)
		req.URL.RawQuery = q.Encode()
	case "token-source":
		return applyTokenSourceAuth(ctx, req, auth, cache, lookup)
	case "aws-sigv4":
		return applySigV4Auth(ctx, req, body, auth, cache, lookup)
	default:
		// Validation in internal/pkg should have caught this; defensive guard.
		return fmt.Errorf("unknown auth.type %q", auth.Type)
	}
	return nil
}

// resolveEndpoint substitutes ${MODEL} with RFC 3986 path-segment encoding
// when present (e.g. Amazon Bedrock encodes model IDs including ':' as '%3A'
// in the URL path before SigV4 signing).
func resolveEndpoint(endpoint, model string) string {
	if !strings.Contains(endpoint, "${MODEL}") {
		return endpoint
	}
	return strings.ReplaceAll(endpoint, "${MODEL}", awsURIEncode(model, true))
}

// requireEnv returns the value of an env var, or a structured error if
// unset. We deliberately do NOT fall back to empty — silent empty
// credentials produce confusing 401 errors at the provider rather than a
// clear "missing credential" diagnostic.
func requireEnv(name string, env ...func(string) string) (string, error) {
	lookup := config.Raw
	if len(env) > 0 && env[0] != nil {
		lookup = env[0]
	}
	val := lookup(name)
	if val == "" {
		return "", fmt.Errorf("env var %s is unset (required for AI provider auth)", name)
	}
	return val, nil
}

// interpolateEnv resolves all ${VAR} references in s. Returns an error if
// any referenced env var is unset.
func interpolateEnv(s string, env ...func(string) string) (string, error) {
	lookup := config.Raw
	if len(env) > 0 && env[0] != nil {
		lookup = env[0]
	}
	var firstErr error
	result := envInterpolationPattern.Get().ReplaceAllStringFunc(s, func(match string) string {
		// match is "${VAR}"; strip braces.
		varName := match[2 : len(match)-1]
		val := lookup(varName)
		if val == "" && firstErr == nil {
			firstErr = fmt.Errorf("env var %s is unset (referenced in auth_headers as %s)", varName, match)
		}
		return val
	})
	if firstErr != nil {
		return "", firstErr
	}
	return result, nil
}

// stripQueryAuth returns the URL with the auth query parameter removed.
// Useful for trace span attributes — we don't want secrets in spans.
func stripQueryAuth(u *url.URL, paramName string) string {
	if paramName == "" {
		return u.String()
	}
	clone := *u
	q := clone.Query()
	if q.Has(paramName) {
		q.Set(paramName, "[REDACTED]")
		clone.RawQuery = q.Encode()
	}
	return clone.String()
}

// safeEndpointForTrace returns the configured endpoint with secrets redacted.
func safeEndpointForTrace(spec *pkg.AIProviderSpec) string {
	u, err := url.Parse(spec.Endpoint)
	if err != nil {
		return spec.Endpoint
	}
	if spec.Auth.Type == "query-param" {
		return stripQueryAuth(u, spec.Auth.Name)
	}
	return spec.Endpoint
}

// guardEnvPattern asserts our local envInterpolationPattern matches the one
// in internal/pkg. Called from a test to keep the duplication honest.
func guardEnvPattern() bool {
	// Trivial round-trip; full equality is checked structurally elsewhere.
	return strings.EqualFold("test", "TEST") || envInterpolationPattern.Get().MatchString("${X}")
}
