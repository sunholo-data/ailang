// AI effect handlers for the CLI
//
// Provides real AI handlers for --ai flag using the unified internal/ai package.
// Supports multiple providers: anthropic, openai, google
// Uses models.yml configuration for model lookup.

package main

import (
	"context"
	"fmt"
	"github.com/sunholo-data/ailang/pkg/ai/openrouter"
	"github.com/sunholo-data/ailang/pkg/modelreg"
	"os"
	"strings"

	"github.com/sunholo-data/ailang/internal/config"
	"github.com/sunholo-data/ailang/internal/effects"
	"github.com/sunholo-data/ailang/pkg/ai"
	"github.com/sunholo-data/ailang/pkg/ai/factory"
)

// setupAIHandler configures the AI effect handler based on CLI flags.
// Uses the unified internal/ai package for all providers.
//
// routingPolicy is optional. When non-nil it is attached to the handler so
// every outgoing AI call carries the policy. Only the OpenRouter provider
// consumes it; other providers will surface ai.ErrRoutingNotSupported on
// the first call. If aiModel is empty (no AI configured) and the caller
// passed a non-nil routingPolicy, we treat that as a configuration mistake
// and warn — there is no handler to attach the policy to.
func setupAIHandler(effCtx *effects.EffContext, cfg aiSetup, routingPolicy *ai.AIRoutingPolicy, attr *ai.Attribution) error {
	if err := cfg.validateReasoningEffort(); err != nil {
		return err
	}
	if _, err := cfg.resolveAllowUnverifiedEffort(); err != nil {
		return err
	}
	if _, err := parseAIRoutes(cfg.Routes); err != nil {
		return err
	}
	aiStub, aiModel := cfg.Stub, cfg.Model
	// M-AI-PROVIDER-CONFIG: harvest [[ai_provider]] blocks from the project's
	// ailang.toml + dependency manifests before consulting the registry in
	// setupAIHandlerFromConfig / setupAIHandlerDirect. Idempotent — safe to
	// call repeatedly across multiple AI handler setups in the same process.
	cwd, _ := os.Getwd()
	if err := HarvestAndRegisterFromDir(cwd); err != nil {
		// Cross-package duplicate-name conflicts are surfaced here as fatal —
		// the user must resolve before the program can be reasoned about.
		return fmt.Errorf("AI provider registration failed: %w", err)
	}
	if diags := ai.GlobalProviderRegistry.Diagnostics(); len(diags) > 0 {
		for _, msg := range diags {
			fmt.Fprintln(os.Stderr, msg)
		}
	}

	if cfg.resolvedHost() != "" {
		h, err := cfg.hostHandler()
		if err != nil {
			return err
		}
		effCtx.AI = effects.NewAIContext(h)
		return nil
	}
	if _, err := cfg.resolvedMaxTokens(); err != nil {
		return err
	}

	if cfg.StubFixtures != "" && !aiStub {
		return fmt.Errorf("--ai-stub-fixtures requires --ai-stub")
	}
	if aiStub {
		// Stub handler ignores routing policy — that's fine, this is for
		// flag-shape testing without any real provider call.
		h, err := cfg.stubHandler()
		if err != nil {
			return err
		}
		effCtx.AI = effects.NewAIContext(h)
		return nil
	}

	if aiModel == "" {
		// No AI handler configured - warn early if AI capability was granted
		if effCtx.HasCap("AI") && effCtx.Embedder == nil {
			fmt.Fprintf(os.Stderr, "Warning: --caps AI requires --ai <model> flag.\n"+
				"  No AI model configured. Programs using AI.call will fail.\n"+
				"  Fix: ailang run --caps AI --ai gemini-2-5-flash ...\n"+
				"  Or for testing: ailang run --caps AI --ai-stub ...\n")
		}
		if routingPolicy.HasRouting() {
			fmt.Fprintln(os.Stderr, "Warning: --routing-* flags set but --ai not configured; routing policy ignored.")
		}
		return nil
	}

	// #1499: --ai-no-adc / --ai-key-file, read here — once, before the
	// program runs — and handed to the factory; the key never leaves memory.
	auth, err := cfg.resolveAuth()
	if err != nil {
		return err
	}

	// Load models config to look up model details
	if err := modelreg.InitModelsConfig(); err != nil {
		// Config not found - try to use model name directly with guessed provider
		return setupAIHandlerDirectWithRoutes(effCtx, aiModel, routingPolicy, attr, 0, []aiAuth{auth}, cfg)
	}

	// Per-model OpenRouter routing options apply to every call this process
	// makes, including models a program picks per call (std/ai step(model, …)).
	openrouter.SetProviderDefaults(modelreg.GlobalModelsConfig.OpenRouterProviderByAPIName())
	openrouter.SetReasoningDefaults(modelreg.GlobalModelsConfig.OpenRouterReasoningEffortByAPIName())

	// Look up model in config
	model, err := modelreg.GlobalModelsConfig.GetModel(aiModel)
	if err != nil {
		// Model not in config - try direct usage with guessed provider
		return setupAIHandlerDirectWithRoutes(effCtx, aiModel, routingPolicy, attr, declaredMaxOutputTokens(aiModel), []aiAuth{auth}, cfg)
	}

	if err := setupAIHandlerFromConfig(effCtx, model, aiModel, routingPolicy, attr, auth); err != nil {
		return err
	}
	return attachEagerAIRoutes(effCtx.AI, model.Provider, cfg, auth)
}

// setupAIHandlerFromConfig configures the AI effect handler from a resolved
// models.yml entry. Extracted from setupAIHandler so tests can drive the
// dispatch path (built-in switch + config-driven registry default) without
// going through modelreg.GlobalModelsConfig.
//
// auth (at most one; tests omit it) carries the #1499 options from
// aiSetup.resolveAuth; a key from --ai-key-file wins over the model's env_var.
func setupAIHandlerFromConfig(effCtx *effects.EffContext, model *modelreg.ModelConfig, aiModel string, routingPolicy *ai.AIRoutingPolicy, attr *ai.Attribution, auth ...aiAuth) error {
	a := firstAuth(auth)
	// Build handler options from model config
	opts := []ai.HandlerOption{ai.WithModelMaxTokens(declaredMaxOutputTokens)}
	if a.explicitMaxTokens > 0 {
		opts = append(opts, ai.WithExplicitMaxTokens(a.explicitMaxTokens))
	} else if model.MaxOutputTokens > 0 {
		opts = append(opts, ai.WithMaxTokens(model.MaxOutputTokens))
	}
	if routingPolicy != nil {
		opts = append(opts, ai.WithRoutingPolicy(routingPolicy))
	}
	if attr != nil {
		opts = append(opts, ai.WithAttribution(attr))
	}
	if a.reasoningEffort != "" {
		opts = append(opts, ai.WithReasoningEffort(a.reasoningEffort))
	}
	if a.allowUnverifiedEffort != nil {
		opts = append(opts, ai.WithAllowUnverifiedReasoningEffort(a.allowUnverifiedEffort))
	}

	// One factory resolves the credential (from the model's env_var), the
	// endpoint and the lane; built-ins win over a same-named [[ai_provider]]
	// block (M-AI-PROVIDER-CONFIG D4).
	fopts := append([]factory.Option{
		factory.WithAPIKeyEnv(model.EnvVar),
		factory.WithConfigDriven(LookupConfigDrivenProvider),
	}, a.options...)
	client, err := factory.New(model.Provider, fopts...)
	if err != nil {
		if names := ai.GlobalProviderRegistry.Names(); len(names) > 0 {
			return fmt.Errorf("%w (model %s; config-driven providers: %v)", err, aiModel, names)
		}
		return fmt.Errorf("%w (model %s)", err, aiModel)
	}
	if err := readyForCalls(client, a.fromKeyFile); err != nil {
		return err
	}

	handler := ai.NewHandler(client.Provider, model.APIName, opts...)
	effCtx.AI = effects.NewAIContext(handler).
		WithPrimaryProvider(model.Provider).
		WithPrimaryTransport(client.Transport).
		WithModelResolver(makeModelResolver(model.Provider))
	return nil
}

// readyForCalls announces the Google lane (so an operator with both ADC and
// a key knows which one is billing) and probes a local ollama daemon before
// the first call, so a stopped daemon reads as "Ollama not running", not as a
// mid-program AI error.
//
// fromKeyFile is true when the credential came from --ai-key-file; a lane that
// takes no key (local ollama, a config-driven provider) then refuses to start
// rather than silently ignoring the file.
func readyForCalls(client *factory.Client, fromKeyFile bool) error {
	switch client.Lane {
	case factory.LaneADC:
		fmt.Fprintf(os.Stderr, "AI: Using Vertex AI (ADC)\n")
	case factory.LaneAPIKey:
		if client.Type == ai.ProviderGoogle {
			source := client.KeySource
			if source == "" {
				source = "GOOGLE_API_KEY"
			}
			if fromKeyFile {
				source = "--ai-key-file"
			}
			fmt.Fprintf(os.Stderr, "AI: Using Google AI Studio (%s)\n", source)
		}
	case factory.LaneLocal, factory.LaneConfigDriven, factory.LaneUnauthenticated:
		if fromKeyFile {
			return fmt.Errorf("--ai-key-file: provider %q (%s lane) takes no API key from a file", client.Type, client.Lane)
		}
	}
	if probe, ok := client.Provider.(interface{ CheckConnection(context.Context) error }); ok {
		return probe.CheckConnection(context.Background())
	}
	return nil
}

// allowsCustomBaseURLPassthrough reports whether boundProvider is backed by a
// caller-configured OpenAI-compatible gateway (OPENAI_BASE_URL). When set, the
// custom endpoint owns its own model namespace (e.g. LiteLLM routing gemini-*
// or claude-* behind an OpenAI-compatible URL), so per-call model names that
// happen to appear in models.yml under another provider are passed through
// verbatim instead of being refused (#2655).
func allowsCustomBaseURLPassthrough(boundProvider string) bool {
	return ai.ProviderFromString(boundProvider) == ai.ProviderOpenAI && config.OpenAIBaseURL() != ""
}

// makeModelResolver builds the per-call model resolver injected into the
// AIContext. It lets step()/stepWithCache()/stepWithStream() accept models.yml
// FRIENDLY names (e.g. "gemini-2-5-flash") the same way the --ai flag does,
// instead of forcing hand-written api_names ("gemini-2.5-flash").
//
// boundProvider is the provider of the --ai-selected handler; per-call routing
// stays within it, except when the caller explicitly configured an
// OpenAI-compatible gateway via OPENAI_BASE_URL. See effects.ModelResolver for
// the full contract.
func makeModelResolver(boundProvider string) effects.ModelResolver {
	passthrough := allowsCustomBaseURLPassthrough(boundProvider)
	return func(model string) (string, error) {
		apiName, provider, err := modelreg.ResolveModelName(model)
		if err != nil {
			// Unknown to models.yml — assume it is already an api_name and let
			// the provider be the final authority (preserves the pre-resolver
			// path where step("gemini-2.5-flash") already worked).
			return model, nil
		}
		if !strings.EqualFold(provider, boundProvider) {
			if passthrough {
				// Caller explicitly configured OPENAI_BASE_URL (e.g. a LiteLLM
				// or OpenAI-compatible proxy). Pass the requested model name
				// through verbatim and let the gateway be the final authority.
				return model, nil
			}
			// Cross-vendor per-call is not supported: the handler is bound to
			// one provider. Return a typed, non-retryable AIError with a hint.
			return "", ai.NewAIError(ai.CodeModelNotAllowed, fmt.Sprintf(
				"per-call model %q resolves to provider %q, but the bound --ai handler is %q; "+
					"per-call routing stays within the bound provider (use --ai %s to switch providers)",
				model, provider, boundProvider, model), false)
		}
		return apiName, nil
	}
}

// declaredMaxOutputTokens returns max_output_tokens for a --ai name that is not
// a models.yml key but that the registry resolves by another form: an api_name,
// an alias, or a harness wire name such as motoko's
// "openrouter/deepseek/deepseek-v4-flash-0731". Harnesses pass exactly those, so
// without this every step() they made through the direct path was capped at the
// handler's 4096 whatever the model declares; a reasoning model then spent the
// whole budget thinking and returned finish_reason=length with no text and no
// tool call (motoko A/B, 2026-09-27). Unknown or ambiguous names return 0, which
// keeps the handler default.
func declaredMaxOutputTokens(name string) int {
	if modelreg.GlobalModelsConfig == nil {
		return 0
	}
	_, model, err := modelreg.GlobalModelsConfig.Resolve(name)
	if err != nil || model == nil {
		return 0
	}
	return model.MaxOutputTokens
}

// setupAIHandlerDirect creates an AI handler using the model name directly
// (fallback when models.yml is not available).
//
// routingPolicy is optional and threaded onto the handler via WithRoutingPolicy
// when non-nil. Only OpenRouter consumes it; passing a routing policy with a
// non-OpenRouter provider yields ai.ErrRoutingNotSupported on the first call.
//
// maxTokens is the model's declared output budget when the registry knows the
// name under another form (0 = the handler default, 4096).
func setupAIHandlerDirect(effCtx *effects.EffContext, modelName string, routingPolicy *ai.AIRoutingPolicy, attr *ai.Attribution, maxTokens int, auth ...aiAuth) error {
	return setupAIHandlerDirectWithRoutes(effCtx, modelName, routingPolicy, attr, maxTokens, auth, aiSetup{})
}

func setupAIHandlerDirectWithRoutes(effCtx *effects.EffContext, modelName string, routingPolicy *ai.AIRoutingPolicy, attr *ai.Attribution, maxTokens int, auth []aiAuth, cfg aiSetup) error {
	a := firstAuth(auth)
	// Guess provider from model name
	provider := ai.GuessProvider(modelName)

	// Build handler options once; reused across providers.
	opts := []ai.HandlerOption{ai.WithModelMaxTokens(declaredMaxOutputTokens)}
	if a.explicitMaxTokens > 0 {
		opts = append(opts, ai.WithExplicitMaxTokens(a.explicitMaxTokens))
	} else if maxTokens > 0 {
		opts = append(opts, ai.WithMaxTokens(maxTokens))
	}
	if routingPolicy != nil {
		opts = append(opts, ai.WithRoutingPolicy(routingPolicy))
	}
	if attr != nil {
		opts = append(opts, ai.WithAttribution(attr))
	}
	if a.reasoningEffort != "" {
		opts = append(opts, ai.WithReasoningEffort(a.reasoningEffort))
	}
	if a.allowUnverifiedEffort != nil {
		opts = append(opts, ai.WithAllowUnverifiedReasoningEffort(a.allowUnverifiedEffort))
	}

	if provider == "" {
		// M-AI-PROVIDER-CONFIG: try config-driven provider via "<name>/<model>"
		// prefix. GuessProvider above already handles known OpenRouter vendor
		// prefixes; anything else with a "/" might be a config-driven provider.
		if slash := strings.Index(modelName, "/"); slash > 0 {
			if cd := LookupConfigDrivenProvider(modelName[:slash]); cd != nil {
				effCtx.AI = effects.NewAIContext(ai.NewHandler(cd, modelName[slash+1:], opts...)).
					WithPrimaryProvider(modelName[:slash]).
					WithModelResolver(makeModelResolver(modelName[:slash]))
				return attachEagerAIRoutes(effCtx.AI, modelName[:slash], cfg, a)
			}
		}
		return fmt.Errorf("cannot determine provider for model %s (use models.yml or prefix with claude-/gpt-/gemini-/ollama: or vendor/model for OpenRouter, or install a package declaring an [[ai_provider]] block)", modelName)
	}

	client, err := factory.New(string(provider), a.options...)
	if err != nil {
		return err
	}
	if err := readyForCalls(client, a.fromKeyFile); err != nil {
		return err
	}
	// Strip the routing prefix the guess consumed: "ollama:" for the local
	// daemon; "openrouter:" for the gateway, whose model names are
	// "vendor/model" (e.g. "anthropic/claude-sonnet-4.5") or "openrouter/auto".
	model := strings.TrimPrefix(strings.TrimPrefix(modelName, "ollama:"), "openrouter:")
	effCtx.AI = effects.NewAIContext(ai.NewHandler(client.Provider, model, opts...)).
		WithPrimaryProvider(string(provider)).
		WithPrimaryTransport(client.Transport).
		WithModelResolver(makeModelResolver(string(provider)))
	return attachEagerAIRoutes(effCtx.AI, string(provider), cfg, a)
}
