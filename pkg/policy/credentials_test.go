package policy_test

import (
	"slices"
	"testing"

	"github.com/sunholo-data/ailang/pkg/policy"
)

func TestPolicyCredentialVars(t *testing.T) {
	for _, tc := range []struct {
		name     string
		resolved *policy.Resolved
		want     []string
	}{
		{"no policy", nil, nil},
		{"no capabilities", &policy.Resolved{AIProvider: "gpt-4", NetAllow: []string{"ollama.com"}}, nil},
		{"stub", &policy.Resolved{Effects: []string{"AI"}, AIProvider: "stub"}, nil},
		{"unrelated host", &policy.Resolved{Effects: []string{"Net"}, NetAllow: []string{"example.org"}}, nil},
		{"AI only", &policy.Resolved{Effects: []string{"AI"}, AIProvider: "gpt-4", NetAllow: []string{"ollama.com"}}, []string{"OPENAI_API_KEY"}},
		{"web only", &policy.Resolved{Effects: []string{"Net"}, AIProvider: "gpt-4", NetAllow: []string{"ollama.com"}}, []string{"OLLAMA_API_KEY"}},
		{"both", &policy.Resolved{Effects: []string{"AI", "Net"}, AIProvider: "gpt-4", NetAllow: []string{"ollama.com"}}, []string{"OPENAI_API_KEY", "OLLAMA_API_KEY"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := policy.PolicyCredentialVars(tc.resolved); !slices.Equal(got, tc.want) {
				t.Errorf("credential names = %v, want %v", got, tc.want)
			}
		})
	}
}
