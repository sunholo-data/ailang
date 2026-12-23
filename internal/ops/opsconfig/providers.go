package opsconfig

import "strings"

// Provider credentials. The getters return the value so the caller can hand
// it to a client or a child process; nothing here logs or prints one. A
// provider whose credential variable is chosen at runtime
// (ai.EnvVarForProvider, a --api-key-env flag) reads it through Raw.
const (
	EnvAnthropicBaseURL     = "ANTHROPIC_BASE_URL"
	EnvAnthropicAPIKey      = "ANTHROPIC_API_KEY"
	EnvAnthropicAuthToken   = "ANTHROPIC_AUTH_TOKEN"
	EnvClaudeCodeOAuthToken = "CLAUDE_CODE_OAUTH_TOKEN"
	EnvOpenAIAPIKey         = "OPENAI_API_KEY"
	EnvOpenRouterAPIKey     = "OPENROUTER_API_KEY"
	EnvOpenRouterKeyShadow  = "OPENROUTER_API_KEY_SHADOW"
	EnvTypeSafeAPIKey       = "TYPESAFE_API_KEY"
	EnvOllamaAPIKey         = "OLLAMA_API_KEY"
	EnvGeminiAPIKey         = "GEMINI_API_KEY"
	EnvGoogleAPIKey         = "GOOGLE_API_KEY"
	EnvGeminiAgentsAPIKey   = "GEMINI_AGENTS_API_KEY"
	EnvGitHubToken          = "GITHUB_TOKEN"
	EnvCodexAuthSecret      = "AILANG_CODEX_AUTH_SECRET"
	EnvAgyAuthSecret        = "AILANG_AGY_AUTH_SECRET"
)

var providerVars = []Var{
	{EnvAnthropicBaseURL, "", AreaProviders, "Claude Messages API origin; the guarded credit lane requires the authenticated HTTPS budget gateway and refuses alternate provider routes."},
	{EnvAnthropicAPIKey, "", AreaProviders, "Anthropic API key (METERED); the in-process client resolves it first, and the claude executor requires it under AILANG_AUTH_MODE=apikey (the guarded credit lane)."},
	{EnvAnthropicAuthToken, "", AreaProviders, "Anthropic OAuth access token from a Claude subscription profile (SUBSCRIPTION QUOTA); the in-process client resolves it after ANTHROPIC_API_KEY, matching the official SDKs."},
	{EnvClaudeCodeOAuthToken, "", AreaProviders, "Claude Code subscription token: a raw `claude setup-token` token (`sk-ant-oat…`) held by ONE consumer, the cloud executors or the local mission loops, never both, so no other session can rotate it; or a legacy JSON credential blob, whose embedded refresh token dies when any other session rotates it. The claude executor passes a setup-token to the child in this variable and writes a blob to the credentials file. The in-process client resolves either third; the mission loop's Anthropic quota reader tries it after the login credential, since a setup-token cannot read usage (an empty-but-set value deliberately bypasses the keychain)."},
	{EnvOpenAIAPIKey, "", AreaProviders, "OpenAI API key (METERED), for the in-process OpenAI client and embedder. a cloud codex job never turns it into an auth.json; it runs only on the subscription credential (AILANG_CODEX_AUTH_SECRET)."},
	{EnvCodexAuthSecret, "", AreaProviders, "Secret Manager secret holding a ChatGPT-subscription codex auth.json. Cloud codex jobs install it as ~/.codex/auth.json (subscription billing) and write refreshed tokens back as a new version; without it the job fails loudly (there is no metered codex fallback)."},
	{EnvAgyAuthSecret, "", AreaProviders, "Secret Manager secret holding a cloud-only agy (Google AI subscription) token file. Cloud agy jobs lease it, install it under $AILANG_AGY_HOME_ROOT/subscription, and write refreshed tokens back as a new version; without it the job fails loudly (there is no metered agy cloud lane). Sign a holder in with tools/agy/signin.sh --profile cloud."},
	{EnvOpenRouterAPIKey, "", AreaProviders, "OpenRouter API key; required by motoko smoke runs and the OpenRouter quota observer."},
	{EnvOpenRouterKeyShadow, "", AreaProviders, "OpenRouter key for shadow runs only (M-AILANG-LANE-EXECUTOR-SHADOW D7), with its own monthly cap: a shadow job puts it in OPENROUTER_API_KEY before the agent starts, and refuses to run without it rather than spend the fleet's key."},
	{EnvTypeSafeAPIKey, "", AreaProviders, "TypeSafe direct API key (System One decision model, Jev): read by the sunholo/decisions package's TypeSafeDirect transport via std/env; the OpenRouter transport uses OPENROUTER_API_KEY instead. No Go code reads it — the row exists so the variable is documented and gated like every other provider key."},
	{EnvOllamaAPIKey, "", AreaProviders, "Ollama Cloud API key; the mission admission policy observes quota with it."},
	{EnvGeminiAPIKey, "", AreaProviders, "Gemini API key the factory falls back to when GOOGLE_API_KEY is unset, Vertex ADC is unavailable and no key was given."},
	{EnvGoogleAPIKey, "", AreaProviders, "Google API key: the Gemini provider's credential variable and the Gemini embedder's key."},
	{EnvGeminiAgentsAPIKey, "", AreaProviders, "Gemini Developer API key for the gemini_agents executor (METERED, capped by the AI Studio project spend cap). SA-bound and restricted to generativelanguage in the locked ailang-gemini-agents project (scripts/security/setup_gemini_agents_project.sh); the Developer API refuses service-account OAuth, so a key is the only route."},
	{EnvGitHubToken, "", AreaProviders, "GitHub token for PR creation, docs search and read-only API calls; falls back to `gh auth token` where a command can shell out."},
}

// AnthropicAPIKey returns ANTHROPIC_API_KEY, "" when unset.
func AnthropicAPIKey() string { return get(EnvAnthropicAPIKey) }

// AnthropicAuthToken returns ANTHROPIC_AUTH_TOKEN, "" when unset.
func AnthropicAuthToken() string { return get(EnvAnthropicAuthToken) }

// GeminiAPIKey returns GEMINI_API_KEY, "" when unset.
func GeminiAPIKey() string { return get(EnvGeminiAPIKey) }

// GeminiAgentsAPIKey returns GEMINI_AGENTS_API_KEY, "" when unset.
func GeminiAgentsAPIKey() string { return get(EnvGeminiAgentsAPIKey) }

// GoogleAPIKey returns GOOGLE_API_KEY, "" when unset.
func GoogleAPIKey() string { return get(EnvGoogleAPIKey) }

// ClaudeCodeOAuthToken returns CLAUDE_CODE_OAUTH_TOKEN and whether it is
// present at all — an empty-but-set token is a deliberate bypass of the
// keychain lookup, so presence matters.
func ClaudeCodeOAuthToken() (string, bool) {
	if !isSet(EnvClaudeCodeOAuthToken) {
		return "", false
	}
	return get(EnvClaudeCodeOAuthToken), true
}

// CodexAuthSecret returns AILANG_CODEX_AUTH_SECRET, "" when unset.
func CodexAuthSecret() string { return get(EnvCodexAuthSecret) }

// AgyAuthSecret returns AILANG_AGY_AUTH_SECRET, "" when unset.
func AgyAuthSecret() string { return get(EnvAgyAuthSecret) }

// OpenAIAPIKey returns OPENAI_API_KEY, "" when unset.
func OpenAIAPIKey() string { return get(EnvOpenAIAPIKey) }

// OpenRouterAPIKey returns OPENROUTER_API_KEY, "" when unset.
func OpenRouterAPIKey() string { return get(EnvOpenRouterAPIKey) }

// OpenRouterKeyShadow returns OPENROUTER_API_KEY_SHADOW, "" when unset.
func OpenRouterKeyShadow() string { return get(EnvOpenRouterKeyShadow) }

// TypeSafeAPIKey returns TYPESAFE_API_KEY, "" when unset.
func TypeSafeAPIKey() string { return get(EnvTypeSafeAPIKey) }

// OllamaAPIKey returns OLLAMA_API_KEY, "" when unset.
func OllamaAPIKey() string { return get(EnvOllamaAPIKey) }

// GitHubToken returns the trimmed GITHUB_TOKEN, "" when unset. Secret
// Manager values carry trailing newlines that net/http rejects in a header.
func GitHubToken() string { return strings.TrimSpace(get(EnvGitHubToken)) }

func AnthropicBaseURL() string { return get(EnvAnthropicBaseURL) }
