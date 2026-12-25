package config

import "testing"

func TestAIAllowUnverifiedEffortEnv(t *testing.T) {
	t.Setenv(EnvAIAllowUnverifiedEffort, "")
	if got := AIAllowUnverifiedEffort(); got != "" {
		t.Fatalf("unset: got %q, want empty", got)
	}

	t.Setenv(EnvAIAllowUnverifiedEffort, "  ollama:deepseek-v4.1-flash:cloud  ")
	if got := AIAllowUnverifiedEffort(); got != "ollama:deepseek-v4.1-flash:cloud" {
		t.Fatalf("trimmed: got %q, want %q", got, "ollama:deepseek-v4.1-flash:cloud")
	}
}
