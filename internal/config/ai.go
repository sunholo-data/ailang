package config

import (
	"fmt"
	"strconv"
	"strings"
	"time"
)

// The in-process AI clients (internal/ai): endpoint overrides for the
// OpenAI-compatible providers, OpenRouter's attribution headers and the raw
// HTTP wire log. Credentials are in providers.go; the Ollama knobs in
// ollama.go. A provider's credential variable is chosen at runtime by
// ai.EnvVarForProvider (or a --api-key-env flag) and read through Raw.
const (
	EnvOpenAIBaseURL           = "OPENAI_BASE_URL"
	EnvLyceumBaseURL           = "LYCEUM_BASE_URL"
	EnvZAIBaseURL              = "ZAI_BASE_URL"
	EnvOpenRouterReferer       = "OPENROUTER_HTTP_REFERER"
	EnvOpenRouterTitle         = "OPENROUTER_X_TITLE"
	EnvOpenRouterCategory      = "OPENROUTER_CATEGORIES"
	EnvOpenRouterSession       = "OPENROUTER_SESSION_ID"
	EnvOpenRouterProvider      = "AILANG_OPENROUTER_PROVIDER"
	EnvAIHTTPLog               = "AILANG_AI_HTTP_LOG"
	EnvBrowserbaseAPIKey       = "BROWSERBASE_API_KEY"
	EnvBrowserbaseProject      = "BROWSERBASE_PROJECT_ID"
	EnvAINoADC                 = "AILANG_AI_NO_ADC"
	EnvAIKeyFile               = "AILANG_AI_KEY_FILE"
	EnvAIHost                  = "AILANG_AI_HOST"
	EnvAIMaxTokens             = "AILANG_AI_MAX_TOKENS"
	EnvAITimeout               = "AILANG_AI_TIMEOUT"
	EnvAIAllowUnverifiedEffort = "AILANG_AI_ALLOW_UNVERIFIED_EFFORT"
)

// DefaultAITimeout is the default HTTP timeout for in-process AI provider
// calls when neither --ai-timeout nor AILANG_AI_TIMEOUT is set (#1259).
const DefaultAITimeout = 120 * time.Second

// DefaultLyceumBaseURL is the EU-hosted Lyceum OpenAI-compatible endpoint
// (M-LYCEUM-PROVIDER D2: constant + env override, not a models.yml field).
const DefaultLyceumBaseURL = "https://api.lyceum.technology/openai/v1"

// DefaultZAIBaseURL is z.ai's first-party OpenAI-compatible PAYG endpoint.
// NOT the coding-plan endpoint (/api/coding/paas/v4), which is contractually
// restricted to officially supported tools (M-ZAI-WINDOW-ROUTING V5).
const DefaultZAIBaseURL = "https://api.z.ai/api/paas/v4"

var aiVars = []Var{
	{EnvOpenAIBaseURL, "", AreaAI, "Base URL for the OpenAI provider when the caller gives none; set alone it allows an unauthenticated custom endpoint."},
	{EnvLyceumBaseURL, DefaultLyceumBaseURL, AreaAI, "Overrides the Lyceum OpenAI-compatible endpoint, for tests and proxies."},
	{EnvZAIBaseURL, DefaultZAIBaseURL, AreaAI, "Overrides z.ai's PAYG OpenAI-compatible endpoint, for tests and proxies; pointing it at the coding-plan endpoint is a usage-policy violation."},
	{EnvOpenRouterReferer, "", AreaAI, "HTTP-Referer attribution header sent to OpenRouter; unset uses the built-in default, and a per-request Attribution overrides both."},
	{EnvOpenRouterTitle, "", AreaAI, "X-Title attribution header sent to OpenRouter; same precedence as the referer."},
	{EnvOpenRouterCategory, "", AreaAI, "X-OpenRouter-Categories header sent to OpenRouter; same precedence as the referer."},
	{EnvOpenRouterSession, "", AreaAI, "x-session-id sent on every OpenRouter request, so OpenRouter keeps one conversation on one upstream host (warm prompt cache, consistent model behaviour); unset uses one id per process. Executors set it to their session id."},
	{EnvOpenRouterProvider, "", AreaAI, "JSON object merged into the OpenRouter `provider` routing block of every request, over the model registry's openrouter_provider and any caller routing policy (\"ignore\" lists are unioned). For experiments, e.g. '{\"sort\":\"throughput\"}'; a value that is not a JSON object fails the request."},
	{EnvAIHTTPLog, "", AreaAI, "Path the OpenAI-compatible clients append their raw HTTP wire log to; unset falls back to the ai-http-log sentinel file under the state dir, and no sentinel means logging off."},
	{EnvBrowserbaseAPIKey, "", AreaAI, "Browserbase API key for browser eval sessions when the benchmark's browser config does not name another variable (read through Raw, since the name is configurable)."},
	{EnvBrowserbaseProject, "", AreaAI, "Browserbase project id for browser eval sessions; same rule as the API key."},
	{EnvAINoADC, "", AreaAI, "Set to 1 to disable the Google provider's Application Default Credentials lane: a missing GOOGLE_API_KEY/GEMINI_API_KEY becomes a hard AuthFailed error instead of silently billing the gcloud project (same as ailang run --ai-no-adc)."},
	{EnvAIKeyFile, "", AreaAI, "Path to a file holding the API key for the --ai model's provider, read once on the first AI effect in run (eagerly for service setup) and never echoed (same as ailang run --ai-key-file, which wins); the file's contents replace the provider's key variable."},
	{EnvAIHost, "", AreaAI, "Unix domain socket path (or unix://<path>) of an external AI host handler that owns all AI effect calls, provider keys, network I/O, recording, and replay (same as ailang run --ai-host, which wins)."},
	{EnvAIMaxTokens, "", AreaAI, "Positive integer capping the per-call output-token budget of the in-process AI handler across every provider (same as ailang run --ai-max-tokens, which wins over both this variable and the model registry's max_output_tokens); non-positive or malformed values fail handler setup."},
	{EnvAITimeout, "120s", AreaAI, "HTTP deadline for AI provider calls as a positive Go duration (e.g. 30s, 2m) or integer seconds (e.g. 120); same as ailang run --ai-timeout, which wins."},
	{EnvAIAllowUnverifiedEffort, "", AreaAI, "Opt in to passing validated reasoning_effort / thinking_budget_tokens through to models not yet in the live-verified capability table: 1/true/* allows all, 0/false/empty keeps strict refusal, or comma-separated selectors (<provider>:*, <provider>:<model>, or <model>; google/vertex normalize to gemini, chatgpt/lyceum/zai normalize to openai, and colons inside Ollama tags such as ollama:deepseek-v4.1-flash:cloud are preserved). Same as ailang run --ai-allow-unverified-effort, which wins (including 0/false to disable an inherited env var)."},
}

// OpenAIBaseURL returns the trimmed OPENAI_BASE_URL, "" when unset.
func OpenAIBaseURL() string { return strings.TrimSpace(get(EnvOpenAIBaseURL)) }

// LyceumBaseURL returns the trimmed LYCEUM_BASE_URL, else DefaultLyceumBaseURL.
func LyceumBaseURL() string {
	if v := strings.TrimSpace(get(EnvLyceumBaseURL)); v != "" {
		return v
	}
	return defaultOf(EnvLyceumBaseURL)
}

// ZAIBaseURL returns the trimmed ZAI_BASE_URL, else DefaultZAIBaseURL.
func ZAIBaseURL() string {
	if v := strings.TrimSpace(get(EnvZAIBaseURL)); v != "" {
		return v
	}
	return defaultOf(EnvZAIBaseURL)
}

// OpenRouterAttribution is the three OPENROUTER_* attribution overrides,
// each "" when unset.
type OpenRouterAttribution struct {
	HTTPReferer, XTitle, Categories string
}

// OpenRouterAttributionConfig returns the OPENROUTER_* attribution values verbatim.
func OpenRouterAttributionConfig() OpenRouterAttribution {
	return OpenRouterAttribution{
		HTTPReferer: get(EnvOpenRouterReferer),
		XTitle:      get(EnvOpenRouterTitle),
		Categories:  get(EnvOpenRouterCategory),
	}
}

// AIHTTPLog returns the trimmed AILANG_AI_HTTP_LOG, "" when unset.
func AIHTTPLog() string { return strings.TrimSpace(get(EnvAIHTTPLog)) }

// AINoADC reports whether AILANG_AI_NO_ADC=1 disables the Google ADC lane.
func AINoADC() bool { return strings.TrimSpace(get(EnvAINoADC)) == "1" }

// AIKeyFile returns the trimmed AILANG_AI_KEY_FILE path, "" when unset.
func AIKeyFile() string { return strings.TrimSpace(get(EnvAIKeyFile)) }

// AIHost returns the trimmed AILANG_AI_HOST socket address, "" when unset.
func AIHost() string { return strings.TrimSpace(get(EnvAIHost)) }

// AIMaxTokens returns the trimmed AILANG_AI_MAX_TOKENS value, "" when unset.
func AIMaxTokens() string { return strings.TrimSpace(get(EnvAIMaxTokens)) }

// AIAllowUnverifiedEffort returns the trimmed AILANG_AI_ALLOW_UNVERIFIED_EFFORT
// value, "" when unset.
func AIAllowUnverifiedEffort() string { return strings.TrimSpace(get(EnvAIAllowUnverifiedEffort)) }

// ParseAITimeout parses an AI HTTP timeout value: a positive Go duration
// (e.g. "30s", "2m", "1m30s") or a positive integer count of seconds (e.g. "120").
// An empty or whitespace-only string returns (0, nil) to signal "unset".
// Zero, negative, or malformed values return an error.
func ParseAITimeout(raw string) (time.Duration, error) {
	s := strings.TrimSpace(raw)
	if s == "" {
		return 0, nil
	}
	if d, err := time.ParseDuration(s); err == nil {
		if d <= 0 {
			return 0, fmt.Errorf("invalid AI timeout %q: must be a positive duration (e.g. 30s, 2m, or 120)", raw)
		}
		return d, nil
	}
	if secs, err := strconv.Atoi(s); err == nil {
		if secs <= 0 {
			return 0, fmt.Errorf("invalid AI timeout %q: must be a positive duration (e.g. 30s, 2m, or 120)", raw)
		}
		return time.Duration(secs) * time.Second, nil
	}
	return 0, fmt.Errorf("invalid AI timeout %q: expected a positive Go duration (e.g. 30s, 2m) or integer seconds", raw)
}

// AITimeout returns the parsed AILANG_AI_TIMEOUT duration, or (0, nil) when
// unset so callers can apply their built-in default (DefaultAITimeout).
func AITimeout() (time.Duration, error) {
	return ParseAITimeout(get(EnvAITimeout))
}

// OpenRouterSessionID returns the trimmed OPENROUTER_SESSION_ID, "" when unset.
func OpenRouterSessionID() string { return strings.TrimSpace(get(EnvOpenRouterSession)) }

// OpenRouterProviderOverride returns the trimmed AILANG_OPENROUTER_PROVIDER, "" when unset.
func OpenRouterProviderOverride() string { return strings.TrimSpace(get(EnvOpenRouterProvider)) }
