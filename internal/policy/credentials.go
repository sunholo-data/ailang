package policy

import (
	"github.com/sunholo-data/ailang/internal/ai"
	"github.com/sunholo-data/ailang/internal/config"
	"github.com/sunholo-data/ailang/internal/effects"
)

// PolicyCredentialVars names the environment variables a program policy's
// worker may select: the pinned AI provider's credentials when the policy
// admits AI, and std/web's backend key when it admits Net to that host. It is
// the one list shared by the restricted worker (`ailang run --policy`) and the
// agent child that launches it — a key the child does not hold cannot reach
// the worker.
func PolicyCredentialVars(res *Resolved) []string {
	if res == nil {
		return nil
	}
	var vars []string
	if res.Admits("AI") {
		vars = append(vars, ProviderCredentialVars(res.AIProvider)...)
	}
	if res.Admits("Net") {
		vars = append(vars, effects.WebCredentialVars(res.NetAllow)...)
	}
	return vars
}

// ProviderCredentialVars names the environment variables the pinned AI
// provider reads. "stub" needs none.
func ProviderCredentialVars(aiProvider string) []string {
	if aiProvider == "" || aiProvider == "stub" {
		return nil
	}
	provider := ai.GuessProvider(aiProvider)
	var vars []string
	if v := ai.EnvVarForProvider(provider); v != "" {
		vars = append(vars, v)
	}
	switch provider {
	case ai.ProviderGoogle:
		vars = append(vars, config.EnvGeminiAPIKey, "GOOGLE_APPLICATION_CREDENTIALS", "GOOGLE_CLOUD_PROJECT", "GOOGLE_CLOUD_LOCATION", "GOOGLE_GENAI_USE_VERTEXAI")
	case ai.ProviderOllama:
		vars = append(vars, "OLLAMA_HOST", config.EnvOllamaAPIKey)
	}
	return vars
}
