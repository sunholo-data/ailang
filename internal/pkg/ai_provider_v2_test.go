package pkg

import (
	"strings"
	"testing"
)

func TestValidateAIProviders_SchemaV2PackageBacked(t *testing.T) {
	valid := []AIProviderSpec{{
		SchemaVersion: AIProviderSchemaV2,
		Name:          "openai-responses",
		Endpoint:      "https://api.openai.com/v1",
		AllowedPaths:  []string{"/responses"},
		RequestShape:  "package",
		CodecPackage:  "sunholo/openai_responses",
		CodecModule:   "sunholo/openai_responses/adapter",
		Auth:          AIProviderAuth{Type: "bearer", Env: "OPENAI_API_KEY"},
	}}
	if err := validateAIProviders(valid); err != nil {
		t.Fatalf("valid schema v2 package provider rejected: %v", err)
	}

	cases := []struct {
		name    string
		spec    AIProviderSpec
		wantErr string
	}{
		{
			name: "package shape rejected in v1",
			spec: AIProviderSpec{
				SchemaVersion: AIProviderSchemaV1,
				Name:          "p",
				Endpoint:      "https://api.example/v1",
				RequestShape:  "package",
				CodecPackage:  "a/b",
				CodecModule:   "a/b/m",
				Auth:          AIProviderAuth{Type: "none"},
			},
			wantErr: "requires schema_version = 2",
		},
		{
			name: "missing codec_package",
			spec: AIProviderSpec{
				SchemaVersion: AIProviderSchemaV2,
				Name:          "p",
				Endpoint:      "https://api.example/v1",
				RequestShape:  "package",
				CodecModule:   "a/b/m",
				Auth:          AIProviderAuth{Type: "none"},
			},
			wantErr: "codec_package",
		},
		{
			name: "missing codec_module",
			spec: AIProviderSpec{
				SchemaVersion: AIProviderSchemaV2,
				Name:          "p",
				Endpoint:      "https://api.example/v1",
				RequestShape:  "package",
				CodecPackage:  "a/b",
				Auth:          AIProviderAuth{Type: "none"},
			},
			wantErr: "codec_module",
		},
		{
			name: "v1 rejects v2 fields",
			spec: AIProviderSpec{
				SchemaVersion: AIProviderSchemaV1,
				Name:          "p",
				Endpoint:      "https://api.example/v1",
				RequestShape:  "openai_chat",
				ResponsePath:  "$.choices[0].message.content",
				AllowedPaths:  []string{"/chat/completions"},
				Auth:          AIProviderAuth{Type: "none"},
			},
			wantErr: "require schema_version = 2",
		},
		{
			name: "bad allowed_paths traversal",
			spec: AIProviderSpec{
				SchemaVersion: AIProviderSchemaV2,
				Name:          "p",
				Endpoint:      "https://api.example/v1",
				RequestShape:  "package",
				CodecPackage:  "a/b",
				CodecModule:   "a/b/m",
				AllowedPaths:  []string{"/v1/../secret"},
				Auth:          AIProviderAuth{Type: "none"},
			},
			wantErr: "allowed_paths[0]",
		},
		{
			name: "schema version 3 rejected",
			spec: AIProviderSpec{
				SchemaVersion: 3,
				Name:          "p",
				Endpoint:      "https://api.example/v1",
				RequestShape:  "package",
				CodecPackage:  "a/b",
				CodecModule:   "a/b/m",
				Auth:          AIProviderAuth{Type: "none"},
			},
			wantErr: "max: 2",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			err := validateAIProviders([]AIProviderSpec{tc.spec})
			if err == nil || !strings.Contains(err.Error(), tc.wantErr) {
				t.Fatalf("got err=%v, want substring %q", err, tc.wantErr)
			}
		})
	}
}
