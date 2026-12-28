package main

import (
	"fmt"
	"strings"
	"time"

	"github.com/sunholo-data/ailang/internal/effects"
	"github.com/sunholo-data/ailang/pkg/ai"
	"github.com/sunholo-data/ailang/pkg/ai/factory"
	"github.com/sunholo-data/ailang/pkg/modelreg"
)

// aiRouteSpec is a parsed --ai-route <provider>=<model> flag entry (#1536).
type aiRouteSpec struct {
	Provider string // canonical key ("google" normalized to "gemini")
	Model    string // configured model or api_name for the route
}

// stringSliceFlag collects repeatable CLI flags such as --ai-route.
type stringSliceFlag []string

func (s *stringSliceFlag) String() string {
	return strings.Join(*s, ",")
}

func (s *stringSliceFlag) Set(val string) error {
	*s = append(*s, val)
	return nil
}

func normalizeAIRouteKey(provider string) string {
	p := strings.ToLower(strings.TrimSpace(provider))
	if p == "google" {
		return "gemini"
	}
	return p
}

// parseAIRoutes validates repeatable --ai-route provider=model entries.
func parseAIRoutes(raw []string) ([]aiRouteSpec, error) {
	if len(raw) == 0 {
		return nil, nil
	}
	seen := make(map[string]struct{}, len(raw))
	out := make([]aiRouteSpec, 0, len(raw))
	for _, entry := range raw {
		prov, model, ok := strings.Cut(entry, "=")
		if !ok {
			return nil, fmt.Errorf("--ai-route %q: expected <provider>=<model> (e.g. gemini=gemini-2.5-flash-image)", entry)
		}
		prov = normalizeAIRouteKey(prov)
		model = strings.TrimSpace(model)
		if prov == "" || model == "" {
			return nil, fmt.Errorf("--ai-route %q: both provider and model must be non-empty", entry)
		}
		if _, dup := seen[prov]; dup {
			return nil, fmt.Errorf("--ai-route %q: duplicate route for provider %q", entry, prov)
		}
		seen[prov] = struct{}{}
		out = append(out, aiRouteSpec{Provider: prov, Model: model})
	}
	return out, nil
}

// makeRouteModelLookup wraps a models.yml snapshot for AIContext routing.
func makeRouteModelLookup(models *modelreg.ModelsConfig) effects.RouteModelLookup {
	if models == nil {
		return nil
	}
	return func(model string) (string, string, bool) {
		row, err := models.GetModel(model)
		if err != nil {
			return "", "", false
		}
		return row.Provider, row.APIName, true
	}
}

// initAIRoutes builds one handler per explicitly configured --ai-route using
// that provider's own credentials (zero ambient lookup for unconfigured providers).
func initAIRoutes(aiCtx *effects.AIContext, primaryProvider string, routes []aiRouteSpec, models *modelreg.ModelsConfig, noADC bool, httpTimeout time.Duration, frozen factory.Option, reasoningEffort string, allowUnverified *ai.UnverifiedEffortAllowlist, explicitMax int) error {
	if aiCtx == nil {
		return nil
	}
	if primaryProvider != "" {
		aiCtx.WithPrimaryProvider(primaryProvider)
	}
	if len(routes) == 0 {
		return nil
	}
	if models != nil {
		aiCtx.WithRouteModelLookup(makeRouteModelLookup(models))
	}
	for _, r := range routes {
		modelName := r.Model
		keyEnv := ""
		maxTok := 0
		if models != nil {
			if row, err := models.GetModel(r.Model); err == nil {
				if normalizeAIRouteKey(row.Provider) != r.Provider {
					return fmt.Errorf("--ai-route %s=%s: model %q resolves to provider %q", r.Provider, r.Model, r.Model, row.Provider)
				}
				modelName = row.APIName
				keyEnv = row.EnvVar
				maxTok = row.MaxOutputTokens
			}
		}
		cd := snapshotConfigDriven(LookupConfigDrivenProvider(r.Provider))
		typ := ai.ProviderFromString(r.Provider)
		if !ai.IsBuiltinName(string(typ)) && typ != ai.ProviderGoogle && typ != ai.ProviderChatGPT && cd == nil {
			return fmt.Errorf("--ai-route %s=%s: unsupported AI provider %q", r.Provider, r.Model, r.Provider)
		}
		fopts := []factory.Option{
			factory.WithNoADC(noADC),
			factory.WithAPIKeyEnv(keyEnv),
			factory.WithConfigDriven(func(name string) ai.Provider {
				if normalizeAIRouteKey(name) == r.Provider {
					return cd
				}
				return nil
			}),
		}
		if frozen != nil {
			fopts = append([]factory.Option{frozen}, fopts...)
		}
		if httpTimeout > 0 {
			fopts = append(fopts, factory.WithHTTPTimeout(httpTimeout))
		}
		client, err := factory.New(r.Provider, fopts...)
		if err != nil {
			return fmt.Errorf("--ai-route %s=%s: %w", r.Provider, r.Model, err)
		}
		if err := readyForCalls(client, false); err != nil {
			return fmt.Errorf("--ai-route %s=%s: %w", r.Provider, r.Model, err)
		}
		hopts := []ai.HandlerOption{}
		if models != nil {
			hopts = append(hopts, ai.WithModelMaxTokens(frozenModelMaxTokens(models)))
		} else {
			hopts = append(hopts, ai.WithModelMaxTokens(declaredMaxOutputTokens))
		}
		if explicitMax > 0 {
			hopts = append(hopts, ai.WithExplicitMaxTokens(explicitMax))
		} else if maxTok > 0 {
			hopts = append(hopts, ai.WithMaxTokens(maxTok))
		}
		if reasoningEffort != "" {
			hopts = append(hopts, ai.WithReasoningEffort(reasoningEffort))
		}
		if allowUnverified != nil {
			hopts = append(hopts, ai.WithAllowUnverifiedReasoningEffort(allowUnverified))
		}
		var resolver effects.ModelResolver
		if models != nil {
			resolver = frozenModelResolver(models, r.Provider)
		} else {
			resolver = makeModelResolver(r.Provider)
		}
		aiCtx.WithProviderHandler(r.Provider, ai.NewHandler(client.Provider, modelName, hopts...), resolver)
		if client.Transport != nil {
			aiCtx.WithRouteTransport(r.Provider, client.Transport)
		}
	}
	return nil
}

// attachEagerAIRoutes attaches parsed --ai-route entries on the eager setupAIHandler path.
func attachEagerAIRoutes(aiCtx *effects.AIContext, primaryProvider string, cfg aiSetup, a aiAuth) error {
	routes, err := parseAIRoutes(cfg.Routes)
	if err != nil {
		return err
	}
	timeout, _ := cfg.resolveTimeout()
	var models *modelreg.ModelsConfig
	if modelreg.GlobalModelsConfig != nil {
		models = modelreg.GlobalModelsConfig
	}
	return initAIRoutes(aiCtx, primaryProvider, routes, models, cfg.NoADC, timeout, nil, a.reasoningEffort, a.allowUnverifiedEffort, a.explicitMaxTokens)
}

// snapshotGlobalModels copies GlobalModelsConfig into an immutable snapshot.
func snapshotGlobalModels() *modelreg.ModelsConfig {
	if modelreg.GlobalModelsConfig == nil {
		return nil
	}
	models := &modelreg.ModelsConfig{Models: make(map[string]modelreg.ModelConfig)}
	for name, row := range modelreg.GlobalModelsConfig.Models {
		row.Aliases = append([]string(nil), row.Aliases...)
		models.Models[name] = row
	}
	return models
}

// ensureModelConfigReady is a tiny helper for callers checking models.yml availability.
func ensureModelConfigReady() *modelreg.ModelsConfig {
	if err := modelreg.InitModelsConfig(); err != nil {
		return nil
	}
	return snapshotGlobalModels()
}

var _ = ensureModelConfigReady
