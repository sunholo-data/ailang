package modelreg

import (
	"strings"
	"testing"
)

func TestAILANGProfileValidation(t *testing.T) {
	const head = "models:\n  m:\n    api_name: m\n    provider: openai\n    ailang_profile:\n"
	for _, tc := range []struct{ name, profile, want string }{
		{"measured suggestion", "      measured_on: v1\n      first_try_pct: {a: 90}\n      runs: {a: 20}\n      suggested_prompt: a\n", ""},
		{"no suggestion", "      measured_on: v1\n      first_try_pct: {a: 10}\n      runs: {a: 20}\n", ""},
		{"unmeasured suggestion", "      measured_on: v1\n      first_try_pct: {a: 90}\n      runs: {a: 20}\n      suggested_prompt: b\n", "did not measure"},
		{"percent without runs", "      measured_on: v1\n      first_try_pct: {a: 90}\n", "over 0 runs"},
		{"no version", "      first_try_pct: {a: 90}\n      runs: {a: 20}\n", "no measured_on"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			c, err := LoadModelsConfigBytes([]byte(head + tc.profile))
			if err != nil {
				t.Fatal(err)
			}
			got := strings.Join(c.validateAILANGProfiles([]string{"m"}), "\n")
			if (tc.want == "") != (got == "") || !strings.Contains(got, tc.want) {
				t.Errorf("want problem containing %q, got %q", tc.want, got)
			}
		})
	}
}

func TestEmbeddedAILANGProfilesLoad(t *testing.T) {
	c, err := LoadModelsConfigBytes(embeddedModelsYAML)
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"gpt6-3-astra", "gpt6-2-sol", "gemini-4-argon"} {
		p := c.Models[name].AILANGProfile
		if p == nil || p.SuggestedPrompt != "note-string-concat" {
			t.Errorf("%s: profile = %+v", name, p)
		}
		if got := c.Models[name].DefaultPromptVersion; got != "" {
			t.Errorf("%s: a suggestion must not set default_prompt_version, got %q", name, got)
		}
	}
}
