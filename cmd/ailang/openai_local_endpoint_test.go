package main

import (
	"strings"
	"testing"

	"github.com/sunholo-data/ailang/internal/effects"
	eval_harness "github.com/sunholo-data/ailang/pkg/evalsuite/eval_harness"
)

// TestSetupAIHandlerFromConfig_OpenAIKeyRelaxation verifies the 4-case
// matrix for M-AI-OPENAI-LOCAL-ENDPOINT-RELAX in setupAIHandlerFromConfig.
func TestSetupAIHandlerFromConfig_OpenAIKeyRelaxation(t *testing.T) {
	model := &eval_harness.ModelConfig{
		APIName:  "gpt-5",
		Provider: "openai",
		EnvVar:   "OPENAI_API_KEY",
	}

	cases := []struct {
		name        string
		apiKey      string
		baseURL     string
		wantErr     bool
		errContains string
	}{
		{
			name:    "key set, no custom URL — creates handler",
			apiKey:  "sk-test",
			baseURL: "",
			wantErr: false,
		},
		{
			name:        "no key, no custom URL — returns error with hint",
			apiKey:      "",
			baseURL:     "",
			wantErr:     true,
			errContains: "OPENAI_BASE_URL",
		},
		{
			name:    "no key, custom URL set — creates handler (local endpoint)",
			apiKey:  "",
			baseURL: "http://localhost:8000/v1",
			wantErr: false,
		},
		{
			name:    "key set, custom URL set — creates handler",
			apiKey:  "sk-test",
			baseURL: "http://localhost:8000/v1",
			wantErr: false,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Setenv("OPENAI_API_KEY", tc.apiKey)
			t.Setenv("OPENAI_BASE_URL", tc.baseURL)

			effCtx := effects.NewEffContext([]string{})
			err := setupAIHandlerFromConfig(effCtx, model, "gpt-5", nil, nil)

			if tc.wantErr {
				if err == nil {
					t.Fatal("expected error, got nil")
				}
				if tc.errContains != "" && !strings.Contains(err.Error(), tc.errContains) {
					t.Errorf("error %q missing expected hint %q", err.Error(), tc.errContains)
				}
			} else {
				if err != nil {
					t.Errorf("expected no error, got: %v", err)
				}
				if effCtx.AI == nil {
					t.Error("expected AI handler to be installed on effCtx")
				}
			}
		})
	}
}
