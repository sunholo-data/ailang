package cli

import (
	"fmt"
	"os"

	"github.com/sunholo-data/ailang/internal/effects"
	"github.com/sunholo-data/ailang/pkg/ai"
	"github.com/sunholo-data/ailang/pkg/ai/factory"
	"github.com/sunholo-data/ailang/pkg/modelreg"
)

// setupDefaultAIHandler configures an AI effect handler using pkg/modelreg and
// pkg/ai/factory when serve-api is invoked through pkg/serveapicli.Run (e.g.
// hosted Cloud Run `ailang-ops serve-api --a2a --ai <model>`).
func setupDefaultAIHandler(effCtx *effects.EffContext, stub bool, aiModel string, maxTokens int) error {
	if stub {
		effCtx.AI = effects.NewAIContext(effects.NewStubAIHandler())
		return nil
	}
	if aiModel == "" {
		return nil
	}

	if modelreg.GlobalModelsConfig == nil {
		_ = modelreg.InitModelsConfig()
	}

	provider := ""
	apiName := aiModel
	envVar := ""
	var opts []ai.HandlerOption

	if modelreg.GlobalModelsConfig != nil {
		if m, err := modelreg.GlobalModelsConfig.GetModel(aiModel); err == nil && m != nil {
			provider = m.Provider
			apiName = m.APIName
			envVar = m.EnvVar
			if maxTokens > 0 {
				opts = append(opts, ai.WithExplicitMaxTokens(maxTokens))
			} else if m.MaxOutputTokens > 0 {
				opts = append(opts, ai.WithMaxTokens(m.MaxOutputTokens))
			}
		}
	}
	if provider == "" {
		provider = string(ai.GuessProvider(aiModel))
		if maxTokens > 0 {
			opts = append(opts, ai.WithExplicitMaxTokens(maxTokens))
		}
	}

	var fopts []factory.Option
	if envVar != "" {
		fopts = append(fopts, factory.WithAPIKeyEnv(envVar))
	}
	client, err := factory.New(provider, fopts...)
	if err != nil {
		return fmt.Errorf("%w (model %s)", err, aiModel)
	}
	if client.Lane == factory.LaneADC {
		fmt.Fprintf(os.Stderr, "AI: Using Vertex AI (ADC)\n")
	}

	handler := ai.NewHandler(client.Provider, apiName, opts...)
	effCtx.AI = effects.NewAIContext(handler).
		WithPrimaryProvider(provider).
		WithModelResolver(func(model string) (string, error) {
			resolved, _, err := modelreg.ResolveModelName(model)
			if err != nil {
				return model, nil
			}
			return resolved, nil
		})
	return nil
}
