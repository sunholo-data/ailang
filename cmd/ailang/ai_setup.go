package main

import (
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/sunholo-data/ailang/internal/config"
	"github.com/sunholo-data/ailang/internal/effects"
	"github.com/sunholo-data/ailang/pkg/ai"
	"github.com/sunholo-data/ailang/pkg/ai/factory"
)

// aiSetup is everything the AI flags of `ailang run` / `serve-api` say about
// the handler, bundled so a new flag does not widen runFile's parameter list.
type aiSetup struct {
	// Stub selects the built-in deterministic stub handler (--ai-stub).
	Stub bool
	// StubFixtures is the --ai-stub-fixtures file: the stub replays its
	// recorded responses and a request with no fixture is an error (#1497).
	StubFixtures string
	// Model is the --ai model name; "" means no real provider.
	Model string
	// NoADC disables Google's Application Default Credentials lane
	// (--ai-no-adc; AILANG_AI_NO_ADC=1 does the same process-wide).
	NoADC bool
	// KeyFile is the --ai-key-file path; "" falls back to AILANG_AI_KEY_FILE.
	KeyFile string
	// Host is the --ai-host Unix domain socket address; "" falls back to
	// AILANG_AI_HOST. When non-empty, all AI ops forward to the external host
	// over NDJSON and no in-process provider, API key, or ADC is used.
	Host string
	// MaxTokens is the --ai-max-tokens per-call output-token cap; 0 falls back
	// to AILANG_AI_MAX_TOKENS, else the model registry's max_output_tokens.
	MaxTokens int
	// ReasoningEffort is the --ai-reasoning-effort default effort level
	// (""|off|low|medium|high|xhigh|max). Empty = unset (provider default).
	ReasoningEffort string
	// AllowUnverifiedEffort is the --ai-allow-unverified-effort opt-in spec;
	// "" falls back to AILANG_AI_ALLOW_UNVERIFIED_EFFORT. Explicit "0"/"false"
	// overrides an inherited enabled env var.
	AllowUnverifiedEffort string
	// Timeout is the --ai-timeout HTTP deadline (positive Go duration like 30s,
	// 2m, or integer seconds like 120); "" falls back to AILANG_AI_TIMEOUT,
	// else the provider's built-in default (120s).
	Timeout string
	// Routes holds repeatable --ai-route <provider>=<model> secondary provider
	// declarations for multi-provider execution within one process (#1536).
	Routes []string
}

// resolveTimeout parses --ai-timeout, falling back to AILANG_AI_TIMEOUT when
// unset. Returns (0, nil) when neither is set so each provider keeps its
// built-in default timeout. Rejects invalid or non-positive values loudly.
func (s aiSetup) resolveTimeout() (time.Duration, error) {
	if raw := strings.TrimSpace(s.Timeout); raw != "" {
		d, err := config.ParseAITimeout(raw)
		if err != nil {
			return 0, fmt.Errorf("--ai-timeout: %w", err)
		}
		return d, nil
	}
	d, err := config.AITimeout()
	if err != nil {
		return 0, fmt.Errorf("%s: %w", config.EnvAITimeout, err)
	}
	return d, nil
}

// resolvedMaxTokens validates and resolves the explicit per-call output-token
// cap (--ai-max-tokens wins over AILANG_AI_MAX_TOKENS; 0 means unset).
func (s aiSetup) resolvedMaxTokens() (int, error) {
	if s.MaxTokens < 0 {
		return 0, fmt.Errorf("--ai-max-tokens must be >= 0 (got %d)", s.MaxTokens)
	}
	if s.MaxTokens > 0 {
		return s.MaxTokens, nil
	}
	if raw := config.AIMaxTokens(); raw != "" {
		n, err := strconv.Atoi(raw)
		if err != nil || n <= 0 {
			return 0, fmt.Errorf("%s=%q must be a positive integer", config.EnvAIMaxTokens, raw)
		}
		return n, nil
	}
	return 0, nil
}

// validateReasoningEffort validates s.ReasoningEffort against the shared
// reasoning effort vocabulary. Empty is valid (unset).
func (s aiSetup) validateReasoningEffort() error {
	if !ai.IsValidReasoningEffort(s.ReasoningEffort) {
		return fmt.Errorf("--ai-reasoning-effort: invalid value %q (expected one of: off, low, medium, high, xhigh, max)", s.ReasoningEffort)
	}
	return nil
}

// resolveAllowUnverifiedEffort parses --ai-allow-unverified-effort, winning over
// AILANG_AI_ALLOW_UNVERIFIED_EFFORT when non-empty (including "0"/"false" to
// disable an inherited env var). Returns (nil, nil) when disabled.
func (s aiSetup) resolveAllowUnverifiedEffort() (*ai.UnverifiedEffortAllowlist, error) {
	if raw := strings.TrimSpace(s.AllowUnverifiedEffort); raw != "" {
		allow, err := ai.ParseUnverifiedEffortAllowlist(raw)
		if err != nil {
			return nil, fmt.Errorf("--ai-allow-unverified-effort: %w", err)
		}
		return allow, nil
	}
	raw := config.AIAllowUnverifiedEffort()
	if raw == "" {
		return nil, nil
	}
	allow, err := ai.ParseUnverifiedEffortAllowlist(raw)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", config.EnvAIAllowUnverifiedEffort, err)
	}
	return allow, nil
}

// resolvedHost returns the trimmed --ai-host flag, falling back to
// AILANG_AI_HOST when unset.
func (s aiSetup) resolvedHost() string {
	if h := strings.TrimSpace(s.Host); h != "" {
		return h
	}
	return config.AIHost()
}

// hostHandler validates mutually exclusive flags and builds the external
// --ai-host handler. Returns (nil, nil) when no AI host is configured.
func (s aiSetup) hostHandler() (effects.AIHandler, error) {
	host := s.resolvedHost()
	if host == "" {
		return nil, nil
	}
	if s.Stub {
		return nil, fmt.Errorf("--ai-host cannot be combined with --ai-stub")
	}
	if s.StubFixtures != "" {
		return nil, fmt.Errorf("--ai-host cannot be combined with --ai-stub-fixtures")
	}
	if s.KeyFile != "" {
		return nil, fmt.Errorf("--ai-host cannot be combined with --ai-key-file (the host owns provider credentials)")
	}
	if s.NoADC {
		return nil, fmt.Errorf("--ai-host cannot be combined with --ai-no-adc (the host owns provider credentials)")
	}
	if s.MaxTokens != 0 {
		return nil, fmt.Errorf("--ai-host cannot be combined with --ai-max-tokens (the host owns request parameters)")
	}
	if len(s.Routes) > 0 {
		return nil, fmt.Errorf("--ai-host cannot be combined with --ai-route (the host owns multi-provider routing)")
	}
	var opts []effects.HostAIOption
	if m := strings.TrimSpace(s.Model); m != "" {
		opts = append(opts, effects.WithHostAIDefaultModel(m))
	}
	return effects.NewHostAIHandler(host, opts...)
}

// stubHandler builds the --ai-stub handler: the default deterministic stub,
// or the fixture replayer when --ai-stub-fixtures names a file. A fixtures
// file without --ai-stub is refused rather than ignored.
func (s aiSetup) stubHandler() (effects.AIHandler, error) {
	if s.StubFixtures == "" {
		return effects.NewStubAIHandler(), nil
	}
	if !s.Stub {
		return nil, fmt.Errorf("--ai-stub-fixtures requires --ai-stub")
	}
	f, err := effects.LoadStubFixtures(s.StubFixtures)
	if err != nil {
		return nil, err
	}
	return effects.NewFixtureAIHandler(f), nil
}

// aiAuth is the resolved #1499 credential policy handed to the factory, plus
// handler-level reasoning defaults resolved from aiSetup.
type aiAuth struct {
	options               []factory.Option
	fromKeyFile           bool
	explicitMaxTokens     int
	reasoningEffort       string
	allowUnverifiedEffort *ai.UnverifiedEffortAllowlist
}

// resolveAuth reads the key file (flag, else AILANG_AI_KEY_FILE) once and
// turns the flags into factory options. The key lives only in the returned
// option closure: it is never logged, put in an error or exported to the
// environment, and the file is read before the program's first instruction.
func (s aiSetup) resolveAuth() (aiAuth, error) {
	if err := s.validateReasoningEffort(); err != nil {
		return aiAuth{}, err
	}
	allowUnverified, err := s.resolveAllowUnverifiedEffort()
	if err != nil {
		return aiAuth{}, err
	}
	maxTok, err := s.resolvedMaxTokens()
	if err != nil {
		return aiAuth{}, err
	}
	timeout, err := s.resolveTimeout()
	if err != nil {
		return aiAuth{}, err
	}
	a := aiAuth{
		explicitMaxTokens:     maxTok,
		reasoningEffort:       s.ReasoningEffort,
		allowUnverifiedEffort: allowUnverified,
	}
	if timeout > 0 {
		a.options = append(a.options, factory.WithHTTPTimeout(timeout))
	}
	if s.NoADC {
		a.options = append(a.options, factory.WithNoADC(true))
	}
	path := s.KeyFile
	if path == "" {
		path = config.AIKeyFile()
	}
	if path != "" {
		key, err := factory.ReadKeyFile(path)
		if err != nil {
			return aiAuth{}, err
		}
		a.options = append(a.options, factory.WithAPIKey(key))
		a.fromKeyFile = true
	}
	return a, nil
}

// firstAuth returns the single optional aiAuth argument, or the zero value.
func firstAuth(auth []aiAuth) aiAuth {
	if len(auth) == 0 {
		return aiAuth{}
	}
	return auth[0]
}
