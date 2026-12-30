package motoko

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestParseSessionJSONL_CapturesResolvedProfile verifies the parser surfaces
// the profile the subject ACTUALLY loaded into ProviderData, so the harness can
// assert it against the models.yml claim (M-EVAL-MEASUREMENT-CONTRACT M4).
//
// Ten cloud motoko entries silently ran `dogfood` — no ailang_docs, no
// microrag, and a verify gate that cannot work in a benchmark workspace — for
// weeks while advertising the opposite. Nothing caught it because the claim was
// never compared against reality.
func TestParseSessionJSONL_CapturesResolvedProfile(t *testing.T) {
	tests := []struct {
		name  string
		field string // extra field on the broadcast
		want  string
	}{
		{name: "profile present", field: `,"profile":"cloud"`, want: "cloud"},
		{name: "ollama profile", field: `,"profile":"ollama"`, want: "ollama"},
		{
			// A motoko predating the profile field must not break, and must not
			// fabricate a value: absent means "cannot assert", not "mismatch".
			name: "absent on older motoko", field: "", want: "",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			p := filepath.Join(t.TempDir(), "session.jsonl")
			lines := []string{
				`{"schema_version":"1","session_id":"s","type":"session_start","task":"t","model":"m"}`,
				`{"schema_version":"1","session_id":"s","type":"runtime_config_resolved","model":"m","step_budget":60,"system_md":"set"` + tt.field + `}`,
				`{"schema_version":"1","session_id":"s","type":"run_summary","model":"m","finish_reason":"stop","steps_executed":1,"duration_ms":1000}`,
			}
			if err := os.WriteFile(p, []byte(strings.Join(lines, "\n")+"\n"), 0o644); err != nil {
				t.Fatal(err)
			}

			res, err := parseSessionJSONL(p)
			if err != nil {
				t.Fatalf("parseSessionJSONL: %v", err)
			}

			got, _ := res.ProviderData["resolved_profile"].(string)
			if got != tt.want {
				t.Errorf("ProviderData[resolved_profile] = %q, want %q", got, tt.want)
			}

			// The pre-existing delivery signal must keep working.
			if sys, _ := res.ProviderData["system_md"].(string); sys != "set" {
				t.Errorf("system_md = %q, want set (M4 must not disturb M-RIG-RELIABILITY)", sys)
			}
		})
	}
}

// TestParseSessionJSONL_MotokoMainStep0Config verifies that motoko main (ABI 8.0),
// which never emits runtime_config_resolved, still surfaces resolved_profile and
// resolved_extensions from its launcher session_start event — even when the v2
// core emits a second session_start line that omits those fields — and that
// runtime_config_resolved retains precedence on older fork streams.
func TestParseSessionJSONL_MotokoMainStep0Config(t *testing.T) {
	t.Run("dual session_start preserves launcher profile, extensions, and commit", func(t *testing.T) {
		p := filepath.Join(t.TempDir(), "session.jsonl")
		lines := []string{
			`{"type":"session_start","task":"t","model":"openrouter/deepseek/deepseek-v4-flash","motoko_commit":"34e3729b","config_profile":"cloud","loaded_extensions":["empty_stop_guard","compaction_ai","ailang_tools"]}`,
			`{"schema_version":"1","session_id":"s-v2","type":"session_start","task":"t","model":"openrouter/deepseek/deepseek-v4-flash","mode":"v2"}`,
			`{"schema_version":"1","session_id":"s-v2","type":"run_summary","model":"openrouter/deepseek/deepseek-v4-flash","finish_reason":"stop","steps_executed":1,"duration_ms":500}`,
		}
		if err := os.WriteFile(p, []byte(strings.Join(lines, "\n")+"\n"), 0o644); err != nil {
			t.Fatal(err)
		}

		res, err := parseSessionJSONL(p)
		if err != nil {
			t.Fatalf("parseSessionJSONL: %v", err)
		}
		if got, _ := res.ProviderData["resolved_profile"].(string); got != "cloud" {
			t.Errorf("resolved_profile = %q, want %q", got, "cloud")
		}
		wantExt := "empty_stop_guard,compaction_ai,ailang_tools"
		if got, _ := res.ProviderData["resolved_extensions"].(string); got != wantExt {
			t.Errorf("resolved_extensions = %q, want %q", got, wantExt)
		}
		if got, _ := res.ProviderData["motoko_commit"].(string); got != "34e3729b" {
			t.Errorf("motoko_commit = %q, want %q (second session_start must not wipe it)", got, "34e3729b")
		}
	})

	t.Run("runtime_config_resolved overrides session_start when both exist", func(t *testing.T) {
		p := filepath.Join(t.TempDir(), "session.jsonl")
		lines := []string{
			`{"schema_version":"1","session_id":"s","type":"session_start","task":"t","model":"m","config_profile":"dogfood","loaded_extensions":["context_mode"]}`,
			`{"schema_version":"1","session_id":"s","type":"runtime_config_resolved","model":"m","system_md":"set","profile":"ollama","extensions":"compaction_ai,context_mode"}`,
			`{"schema_version":"1","session_id":"s","type":"run_summary","model":"m","finish_reason":"stop","steps_executed":1,"duration_ms":500}`,
		}
		if err := os.WriteFile(p, []byte(strings.Join(lines, "\n")+"\n"), 0o644); err != nil {
			t.Fatal(err)
		}

		res, err := parseSessionJSONL(p)
		if err != nil {
			t.Fatalf("parseSessionJSONL: %v", err)
		}
		if got, _ := res.ProviderData["resolved_profile"].(string); got != "ollama" {
			t.Errorf("resolved_profile = %q, want %q", got, "ollama")
		}
		if got, _ := res.ProviderData["resolved_extensions"].(string); got != "compaction_ai,context_mode" {
			t.Errorf("resolved_extensions = %q, want %q", got, "compaction_ai,context_mode")
		}
	})
}

// TestParseSessionJSONL_ContextLimitResolved pins Motoko Mission Row 22a:
// context_limit_resolved must distinguish absent (older motoko) from observed 0
// (compaction/budget ran blind) and from positive profile/catalogue resolutions.
func TestParseSessionJSONL_ContextLimitResolved(t *testing.T) {
	tests := []struct {
		name           string
		eventLine      string
		wantPresent    bool
		wantLimit      int
		wantArm        string
		wantSourcePart string
	}{
		{
			name:           "profile hit",
			eventLine:      `{"schema_version":"1","session_id":"s","type":"context_limit_resolved","context_limit":262144,"context_limit_source":{"arm":"profile","origin":"ollama_microrag"}}`,
			wantPresent:    true,
			wantLimit:      262144,
			wantArm:        "profile",
			wantSourcePart: "origin=ollama_microrag",
		},
		{
			name:           "catalogue hit with profile_miss",
			eventLine:      `{"schema_version":"1","session_id":"s","type":"context_limit_resolved","context_limit":16384,"context_limit_source":{"arm":"catalogue","profile_miss":"profile_key_absent","model":"marked/ailang-gemma-4-12b"}}`,
			wantPresent:    true,
			wantLimit:      16384,
			wantArm:        "catalogue",
			wantSourcePart: "model=marked/ailang-gemma-4-12b",
		},
		{
			name:           "unresolved zero (Row 22a defect)",
			eventLine:      `{"schema_version":"1","session_id":"s","type":"context_limit_resolved","context_limit":0,"context_limit_source":{"arm":"unknown","origin":"","profile_miss":"profile_key_absent","catalogue_miss":"catalogue_absent","model":""}}`,
			wantPresent:    true,
			wantLimit:      0,
			wantArm:        "unknown",
			wantSourcePart: "catalogue_miss=catalogue_absent",
		},
		{
			name:        "absent on older motoko",
			eventLine:   "",
			wantPresent: false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			p := filepath.Join(t.TempDir(), "session.jsonl")
			lines := []string{
				`{"schema_version":"1","session_id":"s","type":"session_start","task":"t","model":"m"}`,
			}
			if tt.eventLine != "" {
				lines = append(lines, tt.eventLine)
			}
			lines = append(lines, `{"schema_version":"1","session_id":"s","type":"run_summary","model":"m","finish_reason":"stop","steps_executed":1,"duration_ms":500}`)
			if err := os.WriteFile(p, []byte(strings.Join(lines, "\n")+"\n"), 0o644); err != nil {
				t.Fatal(err)
			}

			res, err := parseSessionJSONL(p)
			if err != nil {
				t.Fatalf("parseSessionJSONL: %v", err)
			}

			gotLimit, ok := res.ProviderData["context_limit"].(int)
			if ok != tt.wantPresent {
				t.Fatalf("ProviderData[context_limit] present=%v, want %v (value=%v)", ok, tt.wantPresent, res.ProviderData["context_limit"])
			}
			gotFlag, _ := res.ProviderData["context_limit_resolved"].(bool)
			if gotFlag != tt.wantPresent {
				t.Errorf("ProviderData[context_limit_resolved] = %v, want %v", gotFlag, tt.wantPresent)
			}
			if !tt.wantPresent {
				return
			}
			if gotLimit != tt.wantLimit {
				t.Errorf("context_limit = %d, want %d", gotLimit, tt.wantLimit)
			}
			if gotArm, _ := res.ProviderData["context_limit_arm"].(string); gotArm != tt.wantArm {
				t.Errorf("context_limit_arm = %q, want %q", gotArm, tt.wantArm)
			}
			gotSrc, _ := res.ProviderData["context_limit_source"].(string)
			if !strings.HasPrefix(gotSrc, tt.wantArm) {
				t.Errorf("context_limit_source = %q, want prefix %q", gotSrc, tt.wantArm)
			}
			if tt.wantSourcePart != "" && !strings.Contains(gotSrc, tt.wantSourcePart) {
				t.Errorf("context_limit_source = %q, want substring %q", gotSrc, tt.wantSourcePart)
			}
		})
	}
}
