// Schema for `[[ai_provider]]` blocks in ailang.toml.
// See design_docs/planned/v0_15_0/m-ai-provider-config.md.
//
// A package may declare zero or more [[ai_provider]] blocks. Each block
// registers a config-driven AI provider that integrates with the AI effect,
// budget tracking, AI cap gating, and trace system identically to the
// hardcoded built-in providers (openai, anthropic, gemini, ollama, openrouter).

package pkg

import (
	"fmt"
	"github.com/sunholo-data/ailang/internal/strutil"
	"strings"
)

// AIProviderSchemaV1 is the original schema version (v0.15.0).
// AIProviderSchemaV2 adds package-backed codecs (request_shape = "package",
// allowed_paths, codec_package, codec_module) while keeping v1 manifests valid.
const (
	AIProviderSchemaV1  = 1
	AIProviderSchemaV2  = 2
	AIProviderSchemaMax = AIProviderSchemaV2
)

// validRequestShapes enumerates the supported request-shape catalog.
var validRequestShapes = map[string]bool{
	"openai_chat":        true, // OpenAI / OpenRouter / Together / Groq / Anyscale / Fireworks / vLLM / llama.cpp openai-compat
	"anthropic_messages": true, // Anthropic native (messages with content blocks)
	"simple_completion":  true, // Ollama-style single-string prompt
	"custom":             true, // request_template escape hatch (Go template)
	"package":            true, // schema v2: pure AILANG wire codec package over std/ai/transport
}

// validAuthTypes enumerates the v1 auth-shape catalog.
// auth_headers escape hatch covers anything else.
var validAuthTypes = map[string]bool{
	"bearer":       true, // Authorization: Bearer ${env}
	"x-api-key":    true, // x-api-key: ${env}
	"query-param":  true, // ?<name>=${env}
	"none":         true, // no auth (local endpoints)
	"aws-sigv4":    true, // AWS Signature Version 4 (Bedrock, etc.)
	"token-source": true, // short-lived bearer token from Azure IMDS or HTTP endpoint
}

// envInterpolationPattern restricts ${VAR} syntax to uppercase-snake-case
// identifiers. Literal substitution only — no shell expansion, no command
// substitution, no nested fallbacks. Documented as v1 scope; v2 may expand.
var envInterpolationPattern = strutil.NewLazyRegexp(`\$\{([A-Z_][A-Z0-9_]*)\}`)

// AIProviderSpec is a single [[ai_provider]] block in ailang.toml.
type AIProviderSpec struct {
	SchemaVersion int    `toml:"schema_version"` // required; must be 1
	Name          string `toml:"name"`           // routing prefix (e.g. "vllm" → call("vllm/...", ...))
	Endpoint      string `toml:"endpoint"`       // request URL
	RequestShape  string `toml:"request_shape"`  // openai_chat | anthropic_messages | simple_completion | custom
	ResponseShape string `toml:"response_shape"` // optional; if absent, mirrors request_shape conventions
	ResponsePath  string `toml:"response_path"`  // JSONPath to extract result text on 2xx
	ErrorPath     string `toml:"error_path"`     // JSONPath to extract error message on 4xx/5xx

	// request_template is consulted only when request_shape == "custom".
	// Go template string with {{prompt}}/{{model}}/{{messages}} variables.
	RequestTemplate string `toml:"request_template"`

	// Schema v2 package-backed provider fields (M-AI-PACKAGE-BACKED-PROVIDERS).
	AllowedPaths []string `toml:"allowed_paths,omitempty"` // optional relative-path allowlist for std/ai/transport
	CodecPackage string   `toml:"codec_package,omitempty"` // required when request_shape == "package" (e.g. "sunholo/openai_responses")
	CodecModule  string   `toml:"codec_module,omitempty"`  // required when request_shape == "package" (e.g. "sunholo/openai_responses/adapter")

	Auth         AIProviderAuth         `toml:"auth"`
	AuthHeaders  map[string]string      `toml:"auth_headers"` // escape hatch; literal ${ENV_VAR} interpolation
	Cost         AIProviderCost         `toml:"cost"`
	Capabilities AIProviderCapabilities `toml:"capabilities"`
	Streaming    AIProviderStreaming    `toml:"streaming"`
	Models       AIProviderModels       `toml:"models"`
}

// AIProviderAuth declares one of the named auth shapes. Either Type+Env
// (named shape) or top-level AuthHeaders on the parent spec (escape hatch);
// not both.
type AIProviderAuth struct {
	Type string `toml:"type"`           // bearer | x-api-key | query-param | none | aws-sigv4 | token-source
	Env  string `toml:"env"`            // env var name holding the secret (uppercase-snake-case)
	Name string `toml:"name,omitempty"` // for query-param: query string parameter name

	// aws-sigv4 fields (Bedrock & AWS-signed endpoints)
	Service     string `toml:"service,omitempty"`     // required for aws-sigv4; SigV4 service name (e.g. "bedrock")
	Region      string `toml:"region,omitempty"`      // optional if AWS_REGION / AWS_DEFAULT_REGION is set
	RegionEnv   string `toml:"region_env,omitempty"`  // optional; default "AWS_REGION" (falls back to AWS_DEFAULT_REGION)
	Credentials string `toml:"credentials,omitempty"` // "default" (default) | "env" | "imds"

	// token-source fields (Azure Managed Identity, GCP WI & generic HTTP token endpoints)
	Source        string            `toml:"source,omitempty"`          // "azure-imds" | "http"
	Resource      string            `toml:"resource,omitempty"`        // required for source = "azure-imds"
	ClientIDEnv   string            `toml:"client_id_env,omitempty"`   // optional env var holding user-assigned managed identity client_id
	TokenURL      string            `toml:"token_url,omitempty"`       // required for source = "http"
	TokenMethod   string            `toml:"token_method,omitempty"`    // optional for source = "http": "GET" (default) | "POST"
	TokenHeaders  map[string]string `toml:"token_headers,omitempty"`   // optional for source = "http"; supports ${ENV} interpolation
	TokenPath     string            `toml:"token_path,omitempty"`      // optional JSONPath (default "$.access_token")
	ExpiresInPath string            `toml:"expires_in_path,omitempty"` // optional JSONPath for TTL seconds
	ExpiresOnPath string            `toml:"expires_on_path,omitempty"` // optional JSONPath for Unix epoch seconds or RFC3339
	Header        string            `toml:"header,omitempty"`          // optional target header (default "Authorization")
	Prefix        string            `toml:"prefix,omitempty"`          // optional header value prefix (default "Bearer ")
}

// AIProviderCost declares per-token and/or per-call pricing for the budget
// tracker. Either or both may be set; runtime uses what's available.
type AIProviderCost struct {
	InputPer1MUSD  float64 `toml:"input_per_1m_usd"`  // USD per 1M input tokens
	OutputPer1MUSD float64 `toml:"output_per_1m_usd"` // USD per 1M output tokens
	PerCallUSD     float64 `toml:"per_call_usd"`      // flat USD per call (e.g. fixed-fee endpoints)
	Currency       string  `toml:"currency"`          // currency code; defaults to USD
}

// AIProviderCapabilities flags features this provider supports. TOML keys
// match the stable wire identifiers in internal/ai/routing.go (AICapability)
// so registration-time declarations and request-time AIRoutingPolicy.Require
// share one vocabulary. Calls requiring unsupported capabilities fail with
// AIError{code: "CapabilityNotSupported"}.
type AIProviderCapabilities struct {
	ToolCalling       bool `toml:"tool_calling"`       // function/tool calling (CapToolCalling)
	JSONMode          bool `toml:"json_mode"`          // schema-enforced JSON output (CapJSONMode)
	Streaming         bool `toml:"streaming"`          // SSE token streaming (CapStreaming) — consumed by M-AI-STREAMING-HELPER
	Vision            bool `toml:"vision"`             // multimodal image input (CapVision)
	StructuredOutputs bool `toml:"structured_outputs"` // schema-enforced structured output (CapStructuredOutputs)
}

// AIProviderStreaming carries SSE streaming params consumed by the
// M-AI-STREAMING-HELPER milestone (v0.17.0). Optional in v0.15.0; runtime
// hook lands when the streaming milestone ships.
type AIProviderStreaming struct {
	Enabled       bool   `toml:"enabled"`
	Endpoint      string `toml:"endpoint"`       // optional; defaults to AIProviderSpec.Endpoint
	DeltaPath     string `toml:"delta_path"`     // JSONPath into delta event for content text
	ReasoningPath string `toml:"reasoning_path"` // JSONPath for reasoning_content / thinking (optional)
	DoneSentinel  string `toml:"done_sentinel"`  // OpenAI-style "[DONE]"; Anthropic uses event types instead
}

// AIProviderModels optionally constrains which model identifiers route to
// this provider. If empty, prefix-match accepts any model under <name>/.
type AIProviderModels struct {
	Allowed []string `toml:"allowed"`
}

// HasNamedAuth reports whether this provider declares an auth shape from the
// named catalog (vs only auth_headers escape hatch).
func (s *AIProviderSpec) HasNamedAuth() bool {
	return s.Auth.Type != ""
}

// EffectiveStreamingEndpoint returns the streaming endpoint URL, falling back
// to the main endpoint if streaming.endpoint is unset.
func (s *AIProviderSpec) EffectiveStreamingEndpoint() string {
	if s.Streaming.Endpoint != "" {
		return s.Streaming.Endpoint
	}
	return s.Endpoint
}

// EffectiveCurrency returns the currency code, defaulting to USD when unset.
func (c *AIProviderCost) EffectiveCurrency() string {
	if c.Currency == "" {
		return "USD"
	}
	return c.Currency
}

// validateAIProviders checks all [[ai_provider]] blocks in a manifest for
// required fields, schema version, enum membership, and conflict-free names
// (within a single manifest). Cross-package conflict detection happens at
// load time after dependency resolution — see internal/pkg/loader.go.
func validateAIProviders(providers []AIProviderSpec) error {
	seen := make(map[string]int) // name → index of first declaration

	for i, p := range providers {
		idx := i + 1 // 1-indexed for human-readable error messages

		if p.SchemaVersion == 0 {
			return fmt.Errorf("[[ai_provider]] #%d: schema_version is required (supported: %d..%d)", idx, AIProviderSchemaV1, AIProviderSchemaMax)
		}
		if p.SchemaVersion > AIProviderSchemaMax {
			return fmt.Errorf("[[ai_provider]] #%d: schema_version %d is newer than this AILANG runtime supports (max: %d) — upgrade AILANG to use this package",
				idx, p.SchemaVersion, AIProviderSchemaMax)
		}
		if p.SchemaVersion < AIProviderSchemaV1 {
			return fmt.Errorf("[[ai_provider]] #%d: schema_version %d is older than the minimum supported version %d",
				idx, p.SchemaVersion, AIProviderSchemaV1)
		}

		if p.Name == "" {
			return fmt.Errorf("[[ai_provider]] #%d: name is required (used as routing prefix)", idx)
		}
		if strings.Contains(p.Name, "/") {
			return fmt.Errorf("[[ai_provider]] #%d: name %q must be a single segment (no slashes) — slashes separate provider from model in call(\"%s/<model>\", ...)",
				idx, p.Name, p.Name)
		}
		if firstIdx, exists := seen[p.Name]; exists {
			return fmt.Errorf("[[ai_provider]] #%d: provider name %q already declared in [[ai_provider]] #%d of this manifest",
				idx, p.Name, firstIdx+1)
		}
		seen[p.Name] = i

		if p.Endpoint == "" {
			return fmt.Errorf("[[ai_provider]] #%d (%q): endpoint is required", idx, p.Name)
		}
		if !strings.HasPrefix(p.Endpoint, "http://") && !strings.HasPrefix(p.Endpoint, "https://") {
			return fmt.Errorf("[[ai_provider]] #%d (%q): endpoint must be an http:// or https:// URL, got %q",
				idx, p.Name, p.Endpoint)
		}

		if p.RequestShape == "" {
			return fmt.Errorf("[[ai_provider]] #%d (%q): request_shape is required (one of: openai_chat, anthropic_messages, simple_completion, custom, package)",
				idx, p.Name)
		}
		if !validRequestShapes[p.RequestShape] {
			return fmt.Errorf("[[ai_provider]] #%d (%q): unknown request_shape %q — valid: openai_chat, anthropic_messages, simple_completion, custom, package",
				idx, p.Name, p.RequestShape)
		}
		if p.RequestShape == "custom" && p.RequestTemplate == "" {
			return fmt.Errorf("[[ai_provider]] #%d (%q): request_shape=\"custom\" requires request_template",
				idx, p.Name)
		}
		if p.RequestShape == "package" {
			if p.SchemaVersion < AIProviderSchemaV2 {
				return fmt.Errorf("[[ai_provider]] #%d (%q): request_shape=\"package\" requires schema_version = %d (got %d)",
					idx, p.Name, AIProviderSchemaV2, p.SchemaVersion)
			}
			if strings.TrimSpace(p.CodecPackage) == "" {
				return fmt.Errorf("[[ai_provider]] #%d (%q): request_shape=\"package\" requires codec_package", idx, p.Name)
			}
			if strings.TrimSpace(p.CodecModule) == "" {
				return fmt.Errorf("[[ai_provider]] #%d (%q): request_shape=\"package\" requires codec_module", idx, p.Name)
			}
		} else if p.SchemaVersion == AIProviderSchemaV1 && (len(p.AllowedPaths) > 0 || p.CodecPackage != "" || p.CodecModule != "") {
			return fmt.Errorf("[[ai_provider]] #%d (%q): allowed_paths, codec_package, and codec_module require schema_version = %d",
				idx, p.Name, AIProviderSchemaV2)
		}
		for j, ap := range p.AllowedPaths {
			if !strings.HasPrefix(ap, "/") || strings.HasPrefix(ap, "//") || strings.Contains(ap, "://") || strings.Contains(ap, "..") {
				return fmt.Errorf("[[ai_provider]] #%d (%q): allowed_paths[%d] %q must be a relative path starting with '/' (no '//', scheme, or '..')",
					idx, p.Name, j, ap)
			}
		}

		if p.ResponsePath == "" && p.RequestShape != "package" {
			return fmt.Errorf("[[ai_provider]] #%d (%q): response_path is required (JSONPath to extract result text)",
				idx, p.Name)
		}

		// Auth: must declare exactly one of (named auth.type) or (top-level auth_headers).
		// Both is allowed (auth_headers extends headers from the named shape).
		// Neither is an error — even local "none" auth requires an explicit declaration
		// to avoid silent insecure defaults.
		hasNamedAuth := p.Auth.Type != ""
		hasAuthHeaders := len(p.AuthHeaders) > 0
		if !hasNamedAuth && !hasAuthHeaders {
			return fmt.Errorf("[[ai_provider]] #%d (%q): must declare auth.type (bearer|x-api-key|query-param|none|aws-sigv4|token-source) or auth_headers", idx, p.Name)
		}

		if hasNamedAuth {
			if !validAuthTypes[p.Auth.Type] {
				return fmt.Errorf("[[ai_provider]] #%d (%q): unknown auth.type %q — valid: bearer, x-api-key, query-param, none, aws-sigv4, token-source",
					idx, p.Name, p.Auth.Type)
			}
			if err := validateAIProviderAuth(idx, p.Name, p.Auth); err != nil {
				return err
			}
		}

		// auth_headers: every value may contain ${VAR} interpolation; verify the
		// pattern is well-formed (no unmatched braces, no lowercase identifiers).
		for headerName, headerVal := range p.AuthHeaders {
			if headerName == "" {
				return fmt.Errorf("[[ai_provider]] #%d (%q): auth_headers contains empty header name", idx, p.Name)
			}
			if err := validateInterpolation(headerVal); err != nil {
				return fmt.Errorf("[[ai_provider]] #%d (%q): auth_headers[%q]: %w",
					idx, p.Name, headerName, err)
			}
		}

		// Streaming sub-block: if enabled, delta_path is required.
		if p.Streaming.Enabled && p.Streaming.DeltaPath == "" {
			return fmt.Errorf("[[ai_provider]] #%d (%q): streaming.enabled = true requires streaming.delta_path (JSONPath into delta event for content text)",
				idx, p.Name)
		}

		// Cost: if all three pricing fields are zero AND no per-call price set,
		// log nothing — cost = 0 is a valid declaration (e.g. local llama.cpp).
		// Currency code, if set, must be a 3-letter uppercase code.
		if p.Cost.Currency != "" {
			if !isUpperASCIIAlpha3(p.Cost.Currency) {
				return fmt.Errorf("[[ai_provider]] #%d (%q): cost.currency %q must be a 3-letter uppercase ISO 4217 code (e.g. USD, EUR)",
					idx, p.Name, p.Cost.Currency)
			}
		}
	}

	return nil
}

// validateAIProviderAuth validates the fields of a named [ai_provider.auth] block.
func validateAIProviderAuth(idx int, name string, auth AIProviderAuth) error {
	switch auth.Type {
	case "none":
		return nil
	case "bearer", "x-api-key", "query-param":
		if auth.Env == "" {
			return fmt.Errorf("[[ai_provider]] #%d (%q): auth.type=%q requires auth.env (the env var holding the secret)",
				idx, name, auth.Type)
		}
		if auth.Type == "query-param" && auth.Name == "" {
			return fmt.Errorf("[[ai_provider]] #%d (%q): auth.type=\"query-param\" requires auth.name (the query string parameter name)",
				idx, name)
		}
		if !envInterpolationPattern.Get().MatchString("${" + auth.Env + "}") {
			return fmt.Errorf("[[ai_provider]] #%d (%q): auth.env %q must match [A-Z_][A-Z0-9_]*",
				idx, name, auth.Env)
		}
	case "aws-sigv4":
		if auth.Service == "" {
			return fmt.Errorf("[[ai_provider]] #%d (%q): auth.type=\"aws-sigv4\" requires auth.service (e.g. \"bedrock\")",
				idx, name)
		}
		if auth.Credentials != "" && auth.Credentials != "default" && auth.Credentials != "env" && auth.Credentials != "imds" {
			return fmt.Errorf("[[ai_provider]] #%d (%q): unknown auth.credentials %q — valid: default, env, imds",
				idx, name, auth.Credentials)
		}
		if auth.RegionEnv != "" && !envInterpolationPattern.Get().MatchString("${"+auth.RegionEnv+"}") {
			return fmt.Errorf("[[ai_provider]] #%d (%q): auth.region_env %q must match [A-Z_][A-Z0-9_]*",
				idx, name, auth.RegionEnv)
		}
	case "token-source":
		switch auth.Source {
		case "azure-imds":
			if auth.Resource == "" {
				return fmt.Errorf("[[ai_provider]] #%d (%q): auth.source=\"azure-imds\" requires auth.resource",
					idx, name)
			}
			if auth.ClientIDEnv != "" && !envInterpolationPattern.Get().MatchString("${"+auth.ClientIDEnv+"}") {
				return fmt.Errorf("[[ai_provider]] #%d (%q): auth.client_id_env %q must match [A-Z_][A-Z0-9_]*",
					idx, name, auth.ClientIDEnv)
			}
		case "http":
			if auth.TokenURL == "" {
				return fmt.Errorf("[[ai_provider]] #%d (%q): auth.source=\"http\" requires auth.token_url",
					idx, name)
			}
			if !strings.HasPrefix(auth.TokenURL, "http://") && !strings.HasPrefix(auth.TokenURL, "https://") {
				return fmt.Errorf("[[ai_provider]] #%d (%q): auth.token_url must be an http:// or https:// URL, got %q",
					idx, name, auth.TokenURL)
			}
			if auth.TokenMethod != "" && auth.TokenMethod != "GET" && auth.TokenMethod != "POST" {
				return fmt.Errorf("[[ai_provider]] #%d (%q): auth.token_method must be GET or POST, got %q",
					idx, name, auth.TokenMethod)
			}
			for k, v := range auth.TokenHeaders {
				if k == "" {
					return fmt.Errorf("[[ai_provider]] #%d (%q): auth.token_headers contains empty header name", idx, name)
				}
				if err := validateInterpolation(v); err != nil {
					return fmt.Errorf("[[ai_provider]] #%d (%q): auth.token_headers[%q]: %w", idx, name, k, err)
				}
			}
			if auth.TokenPath != "" && !strings.HasPrefix(auth.TokenPath, "$") {
				return fmt.Errorf("[[ai_provider]] #%d (%q): auth.token_path must start with $, got %q",
					idx, name, auth.TokenPath)
			}
			if auth.ExpiresInPath != "" && !strings.HasPrefix(auth.ExpiresInPath, "$") {
				return fmt.Errorf("[[ai_provider]] #%d (%q): auth.expires_in_path must start with $, got %q",
					idx, name, auth.ExpiresInPath)
			}
			if auth.ExpiresOnPath != "" && !strings.HasPrefix(auth.ExpiresOnPath, "$") {
				return fmt.Errorf("[[ai_provider]] #%d (%q): auth.expires_on_path must start with $, got %q",
					idx, name, auth.ExpiresOnPath)
			}
		case "":
			return fmt.Errorf("[[ai_provider]] #%d (%q): auth.type=\"token-source\" requires auth.source (azure-imds|http)",
				idx, name)
		default:
			return fmt.Errorf("[[ai_provider]] #%d (%q): unknown auth.source %q — valid: azure-imds, http",
				idx, name, auth.Source)
		}
	}
	return nil
}

// validateInterpolation checks a string for well-formed ${VAR} references.
// Catches common mistakes: unmatched ${, lowercase identifiers, empty braces.
func validateInterpolation(s string) error {
	for i := 0; i < len(s); i++ {
		if s[i] == '$' && i+1 < len(s) && s[i+1] == '{' {
			end := strings.Index(s[i:], "}")
			if end == -1 {
				return fmt.Errorf("unclosed ${...} at position %d", i)
			}
			ref := s[i : i+end+1]
			if !envInterpolationPattern.Get().MatchString(ref) {
				return fmt.Errorf("malformed env reference %q (must match ${[A-Z_][A-Z0-9_]*})", ref)
			}
			i += end
		}
	}
	return nil
}

// isUpperASCIIAlpha3 returns true for exactly 3 uppercase ASCII letters
// (matches ISO 4217 currency codes like USD, EUR, GBP).
func isUpperASCIIAlpha3(s string) bool {
	if len(s) != 3 {
		return false
	}
	for _, r := range s {
		if r < 'A' || r > 'Z' {
			return false
		}
	}
	return true
}
