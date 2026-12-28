package main

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/sunholo-data/ailang/internal/config"
	"github.com/sunholo-data/ailang/internal/effects"
	"github.com/sunholo-data/ailang/pkg/ai"
	"github.com/sunholo-data/ailang/pkg/ai/configdriven"
	"github.com/sunholo-data/ailang/pkg/ai/factory"
	"github.com/sunholo-data/ailang/pkg/ai/openrouter"
	"github.com/sunholo-data/ailang/pkg/modelreg"
)

// prepareRunAIHandler resolves/fixes structural configuration before main, but
// defers credential file reads, client creation and readiness until an AI effect.
// Explicit setupAIHandler callers (including serve-api) retain eager setup.
func prepareRunAIHandler(effCtx *effects.EffContext, cfg aiSetup, routing *ai.AIRoutingPolicy, attr *ai.Attribution) error {
	if err := cfg.validateReasoningEffort(); err != nil {
		return err
	}
	allowUnverified, err := cfg.resolveAllowUnverifiedEffort()
	if err != nil {
		return err
	}
	routes, err := parseAIRoutes(cfg.Routes)
	if err != nil {
		return err
	}
	httpTimeout, err := cfg.resolveTimeout()
	if err != nil {
		return err
	}
	if cfg.resolvedHost() != "" || cfg.Stub || cfg.Model == "" || cfg.StubFixtures != "" {
		if err := setupAIHandler(effCtx, cfg, routing, attr); err != nil {
			return err
		}
		effCtx.WithProviderLookup(snapshotNamedProviders())
		return nil
	}
	explicitMax, err := cfg.resolvedMaxTokens()
	if err != nil {
		return err
	}
	cwd, _ := os.Getwd()
	if err := HarvestAndRegisterFromDir(cwd); err != nil {
		return fmt.Errorf("AI provider registration failed: %w", err)
	}
	for _, diag := range ai.GlobalProviderRegistry.Diagnostics() {
		fmt.Fprintln(os.Stderr, diag)
	}

	binding, err := prepareRunAIBinding(cfg.Model)
	if err != nil {
		return err
	}

	path := cfg.KeyFile
	if path == "" {
		path = config.AIKeyFile()
	}
	if path != "" {
		var err error
		path, err = filepath.Abs(path)
		if err != nil {
			return fmt.Errorf("--ai-key-file path: %w", err)
		}
	}
	frozenVars := []string{binding.keyEnv}
	if binding.models != nil {
		for _, r := range routes {
			if row, err := binding.models.GetModel(r.Model); err == nil && row.EnvVar != "" {
				frozenVars = append(frozenVars, row.EnvVar)
			}
		}
	}
	frozen := factory.FreezeConfiguration(frozenVars...)
	opts := []ai.HandlerOption{ai.WithAttribution(openrouter.FrozenAttribution(attr))}
	if routing != nil {
		copy := *routing
		copy.Order = append([]string(nil), routing.Order...)
		copy.Require = append([]ai.AICapability(nil), routing.Require...)
		opts = append(opts, ai.WithRoutingPolicy(&copy))
	}
	if explicitMax > 0 {
		opts = append(opts, ai.WithExplicitMaxTokens(explicitMax))
	} else if binding.maxTokens > 0 {
		opts = append(opts, ai.WithMaxTokens(binding.maxTokens))
	}
	if binding.modelMaxTokens != nil {
		opts = append(opts, ai.WithModelMaxTokens(binding.modelMaxTokens))
	}
	if cfg.ReasoningEffort != "" {
		opts = append(opts, ai.WithReasoningEffort(cfg.ReasoningEffort))
	}
	if allowUnverified != nil {
		opts = append(opts, ai.WithAllowUnverifiedReasoningEffort(allowUnverified))
	}
	prepared := preparedRunAI{
		binding:               binding,
		path:                  path,
		noADC:                 cfg.NoADC,
		httpTimeout:           httpTimeout,
		frozen:                frozen,
		opts:                  opts,
		routes:                routes,
		reasoningEffort:       cfg.ReasoningEffort,
		allowUnverifiedEffort: allowUnverified,
		explicitMax:           explicitMax,
	}
	effCtx.AI = effects.NewLazyAIContext(prepared.initialize)
	effCtx.WithProviderLookup(snapshotNamedProviders())
	return nil
}

type preparedRunAI struct {
	binding               runAIBinding
	path                  string
	noADC                 bool
	httpTimeout           time.Duration
	frozen                factory.Option
	opts                  []ai.HandlerOption
	routes                []aiRouteSpec
	reasoningEffort       string
	allowUnverifiedEffort *ai.UnverifiedEffortAllowlist
	explicitMax           int
}

func (p preparedRunAI) initialize() (*effects.AIContext, error) {
	fopts := []factory.Option{p.frozen, factory.WithNoADC(p.noADC), factory.WithAPIKeyEnv(p.binding.keyEnv), factory.WithConfigDriven(func(name string) ai.Provider {
		if name == p.binding.provider {
			return p.binding.configDriven
		}
		return nil
	})}
	if p.httpTimeout > 0 {
		fopts = append(fopts, factory.WithHTTPTimeout(p.httpTimeout))
	}
	if p.path != "" {
		key, err := factory.ReadKeyFile(p.path)
		if err != nil {
			return nil, lazyAuthError(err)
		}
		fopts = append(fopts, factory.WithAPIKey(key))
	}
	client, err := factory.New(p.binding.provider, fopts...)
	if err != nil {
		return nil, lazyAuthError(err)
	}
	if err := readyForCalls(client, p.path != ""); err != nil {
		return nil, err
	}
	aiCtx := effects.NewAIContext(ai.NewHandler(client.Provider, p.binding.model, p.opts...)).
		WithPrimaryProvider(p.binding.provider).
		WithPrimaryTransport(client.Transport).
		WithModelResolver(p.binding.resolver)
	if err := initAIRoutes(aiCtx, p.binding.provider, p.routes, p.binding.models, p.noADC, p.httpTimeout, p.frozen, p.reasoningEffort, p.allowUnverifiedEffort, p.explicitMax); err != nil {
		return nil, lazyAuthError(err)
	}
	return aiCtx, nil
}

// Initialization auth failures now enter the operation's established error
// channel: plain error for call, Err(AIError) for Result APIs. Preserve a
// provider's pre-typed error rather than replacing capability/model codes.
func lazyAuthError(err error) error {
	var typed *ai.AIError
	if errors.As(err, &typed) {
		return err
	}
	return ai.NewAIError(ai.CodeAuthFailed, err.Error(), false)
}

type runAIBinding struct {
	provider, model, keyEnv string
	maxTokens               int
	resolver                effects.ModelResolver
	modelMaxTokens          func(string) int
	models                  *modelreg.ModelsConfig
	configDriven            ai.Provider
}

func prepareRunAIBinding(modelName string) (runAIBinding, error) {
	// Both the chosen row and the per-call name resolver are immutable snapshots.
	var models *modelreg.ModelsConfig
	loadErr := modelreg.InitModelsConfig()
	if loadErr != nil && config.ModelsPath() != "" {
		return runAIBinding{}, loadErr
	}
	if loadErr == nil && modelreg.GlobalModelsConfig != nil {
		// `ailang run` takes this deferred path, never setupAIHandler, so the
		// per-model OpenRouter routing options must be installed here too.
		// Measured 2026-10-13: without this, motoko's runtime sent no
		// provider.ignore and 118 GLM calls still landed on inference-net.
		openrouter.SetProviderDefaults(modelreg.GlobalModelsConfig.OpenRouterProviderByAPIName())
		openrouter.SetReasoningDefaults(modelreg.GlobalModelsConfig.OpenRouterReasoningEffortByAPIName())
		models = &modelreg.ModelsConfig{Models: make(map[string]modelreg.ModelConfig)}
		for name, row := range modelreg.GlobalModelsConfig.Models {
			row.Aliases = append([]string(nil), row.Aliases...)
			models.Models[name] = row
		}
	}
	provider, model, maxTokens, keyEnv := "", modelName, 0, ""
	var resolver effects.ModelResolver
	if models != nil {
		if row, err := models.GetModel(modelName); err == nil {
			if strings.TrimSpace(row.Provider) == "" || strings.TrimSpace(row.APIName) == "" {
				return runAIBinding{}, fmt.Errorf("model %q requires provider and api_name", modelName)
			}
			provider, model, maxTokens, keyEnv = row.Provider, row.APIName, row.MaxOutputTokens, row.EnvVar
			resolver = frozenModelResolver(models, provider)
		} else if _, row, err := models.Resolve(modelName); err == nil {
			maxTokens = row.MaxOutputTokens
		}
	}
	if provider == "" {
		provider = string(ai.GuessProvider(modelName))
		model = strings.TrimPrefix(strings.TrimPrefix(modelName, "ollama:"), "openrouter:")
		if provider == "" {
			if prefix, suffix, ok := strings.Cut(modelName, "/"); ok && LookupConfigDrivenProvider(prefix) != nil {
				provider, model = prefix, suffix
			} else {
				return runAIBinding{}, fmt.Errorf("cannot determine provider for model %s (use models.yml or a provider/model prefix)", modelName)
			}
		}
	}
	// Always attach the per-call model resolver whenever models.yml loaded,
	// even if --ai used a raw api_name or an unregistered model name resolved
	// via GuessProvider / config-driven prefix. Otherwise AI.step("friendly-name", ...)
	// sends the literal friendly name to the provider and fails with ModelNotFound.
	if resolver == nil && models != nil {
		resolver = frozenModelResolver(models, provider)
	}
	cd := snapshotConfigDriven(LookupConfigDrivenProvider(provider))
	typ := ai.ProviderFromString(provider)
	if typ == ai.ProviderCodex {
		return runAIBinding{}, ai.NewAIError(ai.CodeCapabilityNotSupported, "codex AI-effect routing is unavailable; select chatgpt/<model> or provider openai", false)
	}
	if !ai.IsBuiltinName(string(typ)) && typ != ai.ProviderGoogle && typ != ai.ProviderChatGPT && cd == nil {
		return runAIBinding{}, fmt.Errorf("unsupported AI provider: %q", provider)
	}

	return runAIBinding{
		provider:       provider,
		model:          model,
		maxTokens:      maxTokens,
		keyEnv:         keyEnv,
		resolver:       resolver,
		modelMaxTokens: frozenModelMaxTokens(models),
		models:         models,
		configDriven:   cd,
	}, nil
}

func frozenModelMaxTokens(models *modelreg.ModelsConfig) func(string) int {
	if models == nil {
		return nil
	}
	return func(name string) int {
		if _, row, err := models.Resolve(name); err == nil && row != nil {
			return row.MaxOutputTokens
		}
		return 0
	}
}

func frozenModelResolver(models *modelreg.ModelsConfig, bound string) effects.ModelResolver {
	passthrough := allowsCustomBaseURLPassthrough(bound)
	return func(name string) (string, error) {
		row, err := models.GetModel(name)
		if err != nil {
			return name, nil
		}
		if !strings.EqualFold(row.Provider, bound) {
			if passthrough {
				return name, nil
			}
			return "", ai.NewAIError(ai.CodeModelNotAllowed, fmt.Sprintf("per-call model %q resolves to provider %q, but the bound --ai handler is %q; per-call routing stays within the bound provider (use --ai %s to switch providers)", name, row.Provider, bound, name), false)
		}
		return row.APIName, nil
	}
}

func snapshotConfigDriven(provider ai.Provider) ai.Provider {
	if p, ok := provider.(*configdriven.Provider); ok {
		spec := *p.Spec()
		spec.Models.Allowed = append([]string(nil), spec.Models.Allowed...)
		if spec.AuthHeaders != nil {
			spec.AuthHeaders = make(map[string]string, len(p.Spec().AuthHeaders))
			for name, value := range p.Spec().AuthHeaders {
				spec.AuthHeaders[name] = value
			}
		}
		return configdriven.New(&spec, configdriven.WithFrozenAuthEnvironment())
	}
	return provider
}

// Named streaming can run without a selected --ai handler. Capture its full
// registry independently so every CLI branch obeys the same freeze boundary.
func snapshotNamedProviders() func(string) (ai.Provider, bool) {
	providers := make(map[string]ai.Provider)
	for _, name := range ai.GlobalProviderRegistry.Names() {
		if provider, ok := ai.GlobalProviderRegistry.Lookup(name); ok {
			providers[name] = snapshotConfigDriven(provider)
		}
	}
	return func(name string) (ai.Provider, bool) {
		provider, ok := providers[name]
		return provider, ok
	}
}
