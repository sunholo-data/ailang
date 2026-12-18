package main

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/sunholo-data/ailang/internal/ai"
	"github.com/sunholo-data/ailang/internal/config"
	"github.com/sunholo-data/ailang/internal/modelreg"
)

func setupTestModelsRegistry(t *testing.T) *modelreg.ModelsConfig {
	t.Helper()
	oldModels := modelreg.GlobalModelsConfig
	t.Cleanup(func() { modelreg.GlobalModelsConfig = oldModels })

	modelsPath := filepath.Join(t.TempDir(), "models.yml")
	content := `models:
  gpt5:
    provider: openai
    api_name: gpt-5
  gemini-2-5-flash:
    provider: google
    api_name: gemini-2.5-flash
  claude-sonnet-4-6:
    provider: anthropic
    api_name: claude-sonnet-4-6
`
	if err := os.WriteFile(modelsPath, []byte(content), 0600); err != nil {
		t.Fatalf("write test models.yml: %v", err)
	}
	t.Setenv(modelreg.ModelsPathEnv, modelsPath)
	if err := modelreg.InitModelsConfig(); err != nil {
		t.Fatalf("InitModelsConfig: %v", err)
	}
	return modelreg.GlobalModelsConfig
}

func assertModelNotAllowed(t *testing.T, err error) {
	t.Helper()
	if err == nil {
		t.Fatal("expected CodeModelNotAllowed error, got nil")
	}
	var typed *ai.AIError
	if !errors.As(err, &typed) || typed.Code != ai.CodeModelNotAllowed {
		t.Fatalf("err = %v, want *ai.AIError with code %q", err, ai.CodeModelNotAllowed)
	}
}

func TestModelResolver_SameProviderResolution(t *testing.T) {
	setupTestModelsRegistry(t)

	for _, baseURL := range []string{"", "http://localhost:4000/v1"} {
		name := "default_endpoint"
		if baseURL != "" {
			name = "custom_openai_base_url"
		}
		t.Run(name, func(t *testing.T) {
			t.Setenv(config.EnvOpenAIBaseURL, baseURL)

			resolver := makeModelResolver("openai")
			got, err := resolver("gpt5")
			if err != nil {
				t.Fatalf("resolver(gpt5) unexpected error: %v", err)
			}
			if got != "gpt-5" {
				t.Errorf("resolver(gpt5) = %q, want %q", got, "gpt-5")
			}

			got, err = resolver("unregistered-custom-model")
			if err != nil {
				t.Fatalf("resolver(unregistered-custom-model) unexpected error: %v", err)
			}
			if got != "unregistered-custom-model" {
				t.Errorf("resolver(unregistered-custom-model) = %q, want passthrough", got)
			}
		})
	}

	t.Run("google_same_provider", func(t *testing.T) {
		t.Setenv(config.EnvOpenAIBaseURL, "")
		resolver := makeModelResolver("google")
		got, err := resolver("gemini-2-5-flash")
		if err != nil {
			t.Fatalf("resolver(gemini-2-5-flash) unexpected error: %v", err)
		}
		if got != "gemini-2.5-flash" {
			t.Errorf("resolver(gemini-2-5-flash) = %q, want %q", got, "gemini-2.5-flash")
		}
	})
}

func TestModelResolver_CrossProviderRefusedWithoutBaseURL(t *testing.T) {
	setupTestModelsRegistry(t)

	cases := []struct {
		name          string
		boundProvider string
		baseURL       string
		model         string
	}{
		{
			name:          "openai_without_base_url_refuses_google",
			boundProvider: "openai",
			baseURL:       "",
			model:         "gemini-2-5-flash",
		},
		{
			name:          "openai_whitespace_base_url_refuses_anthropic",
			boundProvider: "openai",
			baseURL:       "   ",
			model:         "claude-sonnet-4-6",
		},
		{
			name:          "google_with_openai_base_url_still_refuses_openai",
			boundProvider: "google",
			baseURL:       "http://localhost:4000/v1",
			model:         "gpt5",
		},
		{
			name:          "anthropic_with_openai_base_url_still_refuses_google",
			boundProvider: "anthropic",
			baseURL:       "http://localhost:4000/v1",
			model:         "gemini-2-5-flash",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Setenv(config.EnvOpenAIBaseURL, tc.baseURL)
			resolver := makeModelResolver(tc.boundProvider)
			_, err := resolver(tc.model)
			assertModelNotAllowed(t, err)
		})
	}
}

func TestModelResolver_CrossProviderAllowedWithOpenAIBaseURL(t *testing.T) {
	setupTestModelsRegistry(t)
	t.Setenv(config.EnvOpenAIBaseURL, "http://localhost:4000/v1")

	cases := []struct {
		name          string
		boundProvider string
		model         string
		want          string
	}{
		{
			name:          "google_model_passed_through_verbatim",
			boundProvider: "openai",
			model:         "gemini-2-5-flash",
			want:          "gemini-2-5-flash",
		},
		{
			name:          "anthropic_model_passed_through_verbatim",
			boundProvider: "openai",
			model:         "claude-sonnet-4-6",
			want:          "claude-sonnet-4-6",
		},
		{
			name:          "mixed_case_openai_bound_provider",
			boundProvider: "OpenAI",
			model:         "claude-sonnet-4-6",
			want:          "claude-sonnet-4-6",
		},
		{
			name:          "same_provider_still_resolves_api_name",
			boundProvider: "openai",
			model:         "gpt5",
			want:          "gpt-5",
		},
		{
			name:          "unknown_gateway_model_passed_through",
			boundProvider: "openai",
			model:         "litellm/custom-model",
			want:          "litellm/custom-model",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			resolver := makeModelResolver(tc.boundProvider)
			got, err := resolver(tc.model)
			if err != nil {
				t.Fatalf("resolver(%q) unexpected error: %v", tc.model, err)
			}
			if got != tc.want {
				t.Errorf("resolver(%q) = %q, want %q", tc.model, got, tc.want)
			}
		})
	}
}

func TestModelResolver_FrozenResolverMatchesOpenAIBaseURL(t *testing.T) {
	models := setupTestModelsRegistry(t)

	t.Run("refuses_cross_provider_without_base_url", func(t *testing.T) {
		t.Setenv(config.EnvOpenAIBaseURL, "")
		resolver := frozenModelResolver(models, "openai")
		_, err := resolver("gemini-2-5-flash")
		assertModelNotAllowed(t, err)
	})

	t.Run("allows_cross_provider_with_openai_base_url", func(t *testing.T) {
		t.Setenv(config.EnvOpenAIBaseURL, "http://localhost:4000/v1")
		resolver := frozenModelResolver(models, "openai")

		// Mutating env after freeze must not change the frozen decision.
		t.Setenv(config.EnvOpenAIBaseURL, "")

		got, err := resolver("gemini-2-5-flash")
		if err != nil {
			t.Fatalf("frozen resolver(gemini-2-5-flash) unexpected error: %v", err)
		}
		if got != "gemini-2-5-flash" {
			t.Errorf("frozen resolver(gemini-2-5-flash) = %q, want %q", got, "gemini-2-5-flash")
		}

		got, err = resolver("gpt5")
		if err != nil {
			t.Fatalf("frozen resolver(gpt5) unexpected error: %v", err)
		}
		if got != "gpt-5" {
			t.Errorf("frozen resolver(gpt5) = %q, want %q", got, "gpt-5")
		}
	})

	t.Run("google_bound_still_refuses_even_with_openai_base_url", func(t *testing.T) {
		t.Setenv(config.EnvOpenAIBaseURL, "http://localhost:4000/v1")
		resolver := frozenModelResolver(models, "google")
		_, err := resolver("claude-sonnet-4-6")
		assertModelNotAllowed(t, err)
	})
}
