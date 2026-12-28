// Package factory builds an ai.Provider from a provider name, resolving the
// credential, base URL and auth lane in ONE place.
//
// Before M-V1-SIMPLIFY-S3 M4 five callers (cmd/ailang exec.go and
// ai_handlers.go ×2, eval_harness/ai_provider.go, mission/quorum/call.go,
// coordinator_lifecycle.go) each carried their own env-key → NewClient switch,
// and they had drifted: exec.go read GEMINI_API_KEY where the others read
// GOOGLE_API_KEY, pinned its own ollama endpoint, and only two of the five
// honoured OPENAI_BASE_URL. Those switches are now calls to New.
//
// It lives beside internal/ai rather than inside it because every provider
// package imports ai (they implement ai.Provider); ai importing them back
// would be a cycle.
package factory

import (
	"fmt"
	"strings"
	"time"

	"github.com/sunholo-data/ailang/internal/config"
	"github.com/sunholo-data/ailang/pkg/ai"
	"github.com/sunholo-data/ailang/pkg/ai/anthropic"
	"github.com/sunholo-data/ailang/pkg/ai/chatgpt"
	"github.com/sunholo-data/ailang/pkg/ai/gemini"
	"github.com/sunholo-data/ailang/pkg/ai/ollama"
	"github.com/sunholo-data/ailang/pkg/ai/openai"
	"github.com/sunholo-data/ailang/pkg/ai/openrouter"
)

// Lane names how the provider was authenticated. Safe to log — never the secret.
type Lane string

const (
	LaneAPIKey          Lane = "api-key"         // a metered key from the environment or WithAPIKey
	LaneOAuth           Lane = "oauth"           // an Anthropic subscription token (ai.ResolveAnthropicCredential)
	LaneADC             Lane = "adc"             // Google Application Default Credentials via Vertex AI
	LaneLocal           Lane = "local"           // ollama: no credential, the daemon is local (or proxies with its device key)
	LaneUnauthenticated Lane = "unauthenticated" // an OpenAI-compatible endpoint that takes no key (OPENAI_BASE_URL set, no key)
	LaneConfigDriven    Lane = "config-driven"   // an [[ai_provider]] block resolved by the registry hook
)

// Client is a constructed provider plus how it was built.
type Client struct {
	Provider  ai.Provider
	Type      ai.ProviderType
	Lane      Lane
	KeySource string // optional non-secret credential source name (e.g. "GOOGLE_API_KEY")
	Transport *ai.TransportTarget
}

// Option configures construction.
type Option func(*options)

type options struct {
	apiKey       string
	apiKeyEnv    string
	baseURL      string
	gcpProject   string
	gcpLocation  string
	noADC        bool
	httpTimeout  time.Duration
	configDriven func(name string) ai.Provider
	frozen       *frozenConfiguration
}

// WithAPIKey supplies the credential explicitly; the environment is not read.
func WithAPIKey(key string) Option { return func(o *options) { o.apiKey = key } }

// WithAPIKeyEnv names the environment variable holding the key (a models.yml
// env_var) instead of the provider's standard one. Empty is a no-op.
func WithAPIKeyEnv(name string) Option {
	return func(o *options) { o.apiKeyEnv = strings.TrimSpace(name) }
}

// WithEndpoint overrides the endpoint: an OpenAI-compatible base URL for
// openai/lyceum/zai/openrouter, the daemon endpoint for ollama.
func WithEndpoint(u string) Option { return func(o *options) { o.baseURL = u } }

// WithGCPProject pins the Vertex AI project for Google's ADC lane and makes
// that lane the ONLY one tried — a caller that names a project has chosen
// Vertex, and falling back to an AI Studio key would change which project
// is billed (mission/quorum reviewers). Empty means no pinned project: an
// explicit API key (GOOGLE_API_KEY / GEMINI_API_KEY) wins over ambient ADC.
func WithGCPProject(p string) Option { return func(o *options) { o.gcpProject = p } }

// WithGCPLocation pins the Vertex AI location for Google's ADC lane (a models.yml
// gcp_location), over GOOGLE_CLOUD_LOCATION. Empty is a no-op.
func WithGCPLocation(l string) Option {
	return func(o *options) { o.gcpLocation = strings.TrimSpace(l) }
}

// WithNoADC disables Google's Application Default Credentials lane (#1499):
// the key from WithAPIKey or the environment is the only credential, and its
// absence is a hard AuthFailed error. AILANG_AI_NO_ADC=1 sets the same switch
// for every caller in the process, so a host that runs on its USER's key can
// never silently bill the developer's gcloud project.
func WithNoADC(disable bool) Option { return func(o *options) { o.noADC = o.noADC || disable } }

// WithHTTPTimeout overrides the HTTP client timeout for constructed providers.
// Non-positive values are ignored (AILANG_AI_TIMEOUT or the provider's default applies).
func WithHTTPTimeout(d time.Duration) Option {
	return func(o *options) {
		if d > 0 {
			o.httpTimeout = d
		}
	}
}

// WithConfigDriven supplies the registry lookup for names that are not
// built-in (M-AI-PROVIDER-CONFIG [[ai_provider]] blocks). Built-ins win on a
// name collision (D4). Without it an unknown name is an error.
func WithConfigDriven(lookup func(name string) ai.Provider) Option {
	return func(o *options) { o.configDriven = lookup }
}

// NewProvider is New without the lane.
func NewProvider(name string, opts ...Option) (ai.Provider, error) {
	c, err := New(name, opts...)
	if err != nil {
		return nil, err
	}
	return c.Provider, nil
}

// New builds the provider for a name as ai.ProviderFromString reads it
// ("gemini"/"google"/"vertex", "z-ai", an ai.ProviderType, or a config-driven
// name). It fails loudly when the credential the lane needs is absent —
// there is no safe default lane to fall back to (CLAUDE.md §2).
func New(name string, opts ...Option) (*Client, error) {
	var o options
	for _, opt := range opts {
		opt(&o)
	}
	timeout, err := o.resolvedHTTPTimeout()
	if err != nil {
		return nil, err
	}
	typ := ai.ProviderFromString(name)

	switch typ {
	case ai.ProviderCodex:
		return nil, ai.NewAIError(ai.CodeCapabilityNotSupported,
			"codex AI-effect routing is unavailable in Phase 1 (#903); use chatgpt/<model> for the interim ChatGPT subscription lane, or explicitly select provider openai for metered API use", false)
	case ai.ProviderOpenAI:
		baseURL := o.baseURL
		if baseURL == "" {
			baseURL = o.envTrim(config.EnvOpenAIBaseURL)
		}
		key := o.key(typ)
		if key == "" && baseURL == "" {
			return nil, fmt.Errorf("%s environment variable required (or set OPENAI_BASE_URL for a custom unauthenticated endpoint)", o.keyEnv(typ))
		}
		var copts []openai.ClientOption
		if baseURL != "" {
			copts = append(copts, openai.WithBaseURL(baseURL))
		}
		if timeout > 0 {
			copts = append(copts, openai.WithHTTPTimeout(timeout))
		}
		lane := LaneAPIKey
		if key == "" {
			lane = LaneUnauthenticated
		}
		return &Client{Provider: openai.NewClient(key, copts...), Type: typ, Lane: lane, Transport: bearerTransport("openai", baseURL, key, timeout)}, nil

	case ai.ProviderChatGPT:
		// Subscription OAuth only: the codex CLI's ChatGPT login. Checked here
		// so a missing or expired login fails at setup, not on the first call.
		load := chatgpt.LoadCredential
		if o.frozen != nil {
			load = func() (chatgpt.Credential, error) {
				if o.frozen.chatPathErr != nil {
					return chatgpt.Credential{}, o.frozen.chatPathErr
				}
				return chatgpt.LoadCredentialAt(o.frozen.chatPath)
			}
		}
		if _, err := load(); err != nil {
			return nil, err
		}
		var copts []chatgpt.Option
		if o.frozen != nil {
			copts = append(copts, chatgpt.WithCredentialPath(o.frozen.chatPath))
		}
		if o.baseURL != "" {
			copts = append(copts, chatgpt.WithBaseURL(o.baseURL))
		}
		if timeout > 0 {
			copts = append(copts, chatgpt.WithTimeout(timeout))
		}
		return &Client{Provider: chatgpt.NewClient(copts...), Type: typ, Lane: LaneOAuth}, nil

	case ai.ProviderLyceum, ai.ProviderZAI:
		// Same openai transport, a different endpoint (ai.LyceumBaseURL /
		// ai.ZAIBaseURL honour their *_BASE_URL overrides).
		key, err := o.requireKey(typ)
		if err != nil {
			return nil, err
		}
		baseURL := o.baseURL
		if baseURL == "" {
			if typ == ai.ProviderLyceum {
				baseURL = o.endpoint(config.EnvLyceumBaseURL, config.DefaultLyceumBaseURL)
			} else {
				baseURL = o.endpoint(config.EnvZAIBaseURL, config.DefaultZAIBaseURL)
			}
		}
		copts := []openai.ClientOption{openai.WithBaseURL(baseURL)}
		if timeout > 0 {
			copts = append(copts, openai.WithHTTPTimeout(timeout))
		}
		return &Client{Provider: openai.NewClient(key, copts...), Type: typ, Lane: LaneAPIKey, Transport: bearerTransport(string(typ), baseURL, key, timeout)}, nil

	case ai.ProviderAnthropic:
		// The credential's lane decides the header shape: an OAuth token in
		// x-api-key is a 401, not a degraded run. ai.ResolveAnthropicCredential
		// is the single source of truth, so this cannot disagree with the
		// cost classifier (ai.AnthropicLaneIsOAuth).
		if key := o.key(typ); key != "" {
			p := anthropic.NewClient(key, o.anthropicOpts(timeout)...)
			return &Client{Provider: p, Type: typ, Lane: LaneAPIKey, Transport: fromTransportProvider(p)}, nil
		}
		if o.apiKeyEnv != "" {
			return nil, fmt.Errorf("%s environment variable required", o.apiKeyEnv)
		}
		resolve := ai.ResolveAnthropicCredential
		if o.frozen != nil {
			resolve = o.frozen.anthropic
		}
		cred, err := resolve()
		if err != nil {
			return nil, err
		}
		copts := o.anthropicOpts(timeout)
		lane := LaneAPIKey
		if cred.OAuth {
			copts = append(copts, anthropic.WithOAuth())
			lane = LaneOAuth
		}
		p := anthropic.NewClient(cred.Value, copts...)
		return &Client{Provider: p, Type: typ, Lane: lane, Transport: fromTransportProvider(p)}, nil

	case ai.ProviderGoogle:
		// Precedence:
		// 1. Explicit key from WithAPIKey (e.g. --ai-key-file) -> AI Studio.
		// 2. Pinned Vertex project (WithGCPProject) -> Vertex AI (ADC) only;
		//    do not fall back to an API key so the intended project is billed
		//    (mission/quorum reviewers, models.yml gcp_project).
		// 3. Explicit key from environment: the models.yml env_var if given,
		//    else GOOGLE_API_KEY, else GEMINI_API_KEY (Google's SDKs accept
		//    either name) -> AI Studio.
		// 4. Ambient Application Default Credentials (ADC) -> Vertex AI
		//    fallback, unless WithNoADC / AILANG_AI_NO_ADC=1 disables it.
		if o.apiKey != "" {
			p := gemini.NewClient(o.apiKey, o.geminiOpts(timeout)...)
			return &Client{Provider: p, Type: typ, Lane: LaneAPIKey, Transport: fromTransportProvider(p)}, nil
		}
		noADC := o.noADC || o.envTrim(config.EnvAINoADC) == "1"
		if o.gcpProject != "" {
			if noADC {
				return nil, fmt.Errorf("Gemini: gcp_project=%q pins Vertex ADC, but ADC is disabled (--ai-no-adc / %s=1)", o.gcpProject, config.EnvAINoADC)
			}
			client, adcErr := gemini.NewVertexAIClient(o.gcpProject, o.geminiOpts(timeout)...)
			if adcErr != nil {
				return nil, fmt.Errorf("Vertex ADC (gcp_project=%q) unavailable: %w", o.gcpProject, adcErr)
			}
			return &Client{Provider: client, Type: typ, Lane: LaneADC, Transport: fromTransportProvider(client)}, nil
		}
		keySource := o.keyEnv(typ)
		key := strings.TrimSpace(o.key(typ))
		if key == "" && o.apiKeyEnv == "" {
			keySource = config.EnvGeminiAPIKey
			key = strings.TrimSpace(o.env(config.EnvGeminiAPIKey))
		}
		if key != "" {
			p := gemini.NewClient(key, o.geminiOpts(timeout)...)
			return &Client{Provider: p, Type: typ, Lane: LaneAPIKey, KeySource: keySource, Transport: fromTransportProvider(p)}, nil
		}
		if noADC {
			return nil, ai.NewAIError(ai.CodeAuthFailed, fmt.Sprintf(
				"Gemini auth failed: %s is not set and Application Default Credentials (ADC) are disabled "+
					"(--ai-no-adc / %s=1); set %s or pass --ai-key-file",
				o.keyEnv(typ), config.EnvAINoADC, o.keyEnv(typ)), false)
		}
		client, adcErr := gemini.NewVertexAIClient("", o.geminiOpts(timeout)...)
		if adcErr == nil {
			return &Client{Provider: client, Type: typ, Lane: LaneADC, Transport: fromTransportProvider(client)}, nil
		}
		return nil, fmt.Errorf("Gemini auth failed: Application Default Credentials (ADC) not configured, and %s is not set.\n"+
			"  Option 1: gcloud auth application-default login  (recommended, for Vertex AI)\n"+
			"  Option 2: export %s=<key>  (get one at https://aistudio.google.com/apikey; GEMINI_API_KEY is accepted too)\n"+
			"  ADC error: %w", o.keyEnv(typ), o.keyEnv(typ), adcErr)

	case ai.ProviderOllama:
		// No credential: the daemon is local, or proxies `-cloud` models to
		// ollama.com with the device key from `ollama signin`. The endpoint is
		// decided ONCE, in ollama.NewClient: OLLAMA_HOST, else 127.0.0.1:11434
		// (IPv4-pinned so the harness cannot silently reach an uncapped
		// Ollama.app listener over ::1 — see defaultEndpoint there).
		var copts []ollama.ClientOption
		if o.frozen != nil {
			endpoint := o.frozen.env[config.EnvOllamaHost]
			if endpoint == "" {
				endpoint = o.baseURL
			}
			copts = append(copts, ollama.WithFrozenEndpoint(endpoint))
		} else if o.baseURL != "" {
			copts = append(copts, ollama.WithEndpoint(o.baseURL))
		}
		if timeout > 0 {
			copts = append(copts, ollama.WithHTTPTimeout(timeout))
		}
		client, err := ollama.NewClient(copts...)
		if err != nil {
			return nil, fmt.Errorf("failed to create Ollama client: %w", err)
		}
		return &Client{Provider: client, Type: typ, Lane: LaneLocal, Transport: fromTransportProvider(client)}, nil

	case ai.ProviderOpenRouter:
		key, err := o.requireKey(typ)
		if err != nil {
			return nil, err
		}
		var copts []openrouter.ClientOption
		if o.baseURL != "" {
			copts = append(copts, openrouter.WithBaseURL(o.baseURL))
		}
		if timeout > 0 {
			copts = append(copts, openrouter.WithHTTPTimeout(timeout))
		}
		p := openrouter.NewClient(key, copts...)
		return &Client{Provider: p, Type: typ, Lane: LaneAPIKey, Transport: fromTransportProvider(p)}, nil
	}

	if o.configDriven != nil {
		if p := o.configDriven(name); p != nil {
			return &Client{Provider: p, Type: typ, Lane: LaneConfigDriven}, nil
		}
	}
	return nil, fmt.Errorf("unsupported AI provider: %q (built-in: openai, anthropic, gemini, ollama, openrouter, lyceum, zai)", name)
}

// keyEnv is the variable the key is read from: WithAPIKeyEnv, else the
// provider's standard variable.
func (o *options) keyEnv(typ ai.ProviderType) string {
	if o.apiKeyEnv != "" {
		return o.apiKeyEnv
	}
	return ai.EnvVarForProvider(typ)
}

// key returns the explicit key, else the environment's ("" when unset).
func (o *options) key(typ ai.ProviderType) string {
	if o.apiKey != "" {
		return o.apiKey
	}
	if env := o.keyEnv(typ); env != "" {
		return o.env(env)
	}
	return ""
}

func (o *options) requireKey(typ ai.ProviderType) (string, error) {
	if key := o.key(typ); key != "" {
		return key, nil
	}
	return "", fmt.Errorf("%s environment variable required", o.keyEnv(typ))
}

func (o *options) resolvedHTTPTimeout() (time.Duration, error) {
	if o.httpTimeout > 0 {
		return o.httpTimeout, nil
	}
	raw := o.envTrim(config.EnvAITimeout)
	if raw == "" {
		return 0, nil
	}
	d, err := config.ParseAITimeout(raw)
	if err != nil {
		return 0, fmt.Errorf("%s: %w", config.EnvAITimeout, err)
	}
	return d, nil
}

func (o *options) anthropicOpts(timeout time.Duration) []anthropic.ClientOption {
	var opts []anthropic.ClientOption
	if o.baseURL != "" {
		opts = append(opts, anthropic.WithBaseURL(o.baseURL))
	}
	if timeout > 0 {
		opts = append(opts, anthropic.WithHTTPTimeout(timeout))
	}
	return opts
}

func (o *options) geminiOpts(timeout time.Duration) []gemini.ClientOption {
	var opts []gemini.ClientOption
	if o.baseURL != "" {
		opts = append(opts, gemini.WithBaseURL(o.baseURL))
	}
	if o.frozen != nil {
		opts = append(opts, o.frozen.vertex)
	}
	if o.gcpLocation != "" {
		opts = append(opts, gemini.WithLocation(o.gcpLocation))
	}
	if timeout > 0 {
		opts = append(opts, gemini.WithHTTPTimeout(timeout))
	}
	return opts
}
