package motoko

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestParseSessionJSONL_ContextLimitResolved(t *testing.T) {
	t.Run("motoko main fixture surfaces profile, extensions, commit, and blind 0 context_limit", func(t *testing.T) {
		res, err := parseSessionJSONL("testdata/session_motoko_main_success.jsonl")
		if err != nil {
			t.Fatalf("parseSessionJSONL: %v", err)
		}
		if got, _ := res.ProviderData["resolved_profile"].(string); got != "cloud" {
			t.Errorf("ProviderData[resolved_profile] = %q, want %q", got, "cloud")
		}
		wantExts := "empty_stop_guard,compaction_ai,context_mode,ailang_docs,ailang_tools,microrag"
		if got, _ := res.ProviderData["resolved_extensions"].(string); got != wantExts {
			t.Errorf("ProviderData[resolved_extensions] = %q, want %q", got, wantExts)
		}
		if got, _ := res.ProviderData["motoko_commit"].(string); got != "dev" {
			t.Errorf("ProviderData[motoko_commit] = %q, want %q (from run_summary)", got, "dev")
		}
		if present, _ := res.ProviderData["context_limit_resolved_present"].(bool); !present {
			t.Errorf("ProviderData[context_limit_resolved_present] = false, want true")
		}
		limit, hasLimit := res.ProviderData["resolved_context_limit"].(int)
		if !hasLimit || limit != 0 {
			t.Errorf("ProviderData[resolved_context_limit] = (%v, %v), want (0, true)", res.ProviderData["resolved_context_limit"], hasLimit)
		}
		if arm, _ := res.ProviderData["resolved_context_limit_arm"].(string); arm != "unknown" {
			t.Errorf("ProviderData[resolved_context_limit_arm] = %q, want %q", arm, "unknown")
		}
		src, _ := res.ProviderData["resolved_context_limit_source"].(string)
		if src != "unknown:profile_key_absent/catalogue_absent" {
			t.Errorf("ProviderData[resolved_context_limit_source] = %q, want %q", src, "unknown:profile_key_absent/catalogue_absent")
		}
	})

	t.Run("profile-resolved non-zero context_limit and ABI 8.0 cumulative compaction_ai_applied", func(t *testing.T) {
		p := filepath.Join(t.TempDir(), "session.jsonl")
		lines := []string{
			`{"type":"session_start","task":"solve","model":"ollama/qwen4:35b-a3b-dflash2-nvfp4","config_profile":"ollama_microrag","loaded_extensions":["empty_stop_guard","compaction_ai","context_mode","ailang_docs","ailang_tools","microrag"],"motoko_commit":"7004de52"}`,
			`{"schema_version":"1","session_id":"s-22a","type":"session_start","task":"solve","model":"ollama/qwen4:35b-a3b-dflash2-nvfp4","mode":"v2","run_id":"s-22a.r0.0"}`,
			`{"schema_version":"1","session_id":"s-22a","type":"context_limit_resolved","run_id":"s-22a.r0.0","context_limit":131072,"context_limit_source":{"arm":"profile","origin":".motoko/config/ollama_microrag/config.json","profile_miss":"","catalogue_miss":"","model":"ollama/qwen4:35b-a3b-dflash2-nvfp4"}}`,
			`{"schema_version":"1","session_id":"s-22a","type":"state_delta","run_id":"s-22a.r0.0","step":3,"cumulative":{"compaction_ai_applied":0}}`,
			`{"schema_version":"1","session_id":"s-22a","type":"state_delta","run_id":"s-22a.r0.0","step":4,"cumulative":{"compaction_ai_applied":1}}`,
			`{"schema_version":"1","session_id":"s-22a","type":"state_delta","run_id":"s-22a.r0.0","step":8,"cumulative":{"compaction_ai_applied":2}}`,
			`{"schema_version":"1","session_id":"s-22a","type":"run_summary","model":"ollama/qwen4:35b-a3b-dflash2-nvfp4","finish_reason":"stop","steps_executed":9,"duration_ms":2500,"cumulative":{"compaction_ai_applied":2}}`,
		}
		if err := os.WriteFile(p, []byte(strings.Join(lines, "\n")+"\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		res, err := parseSessionJSONL(p)
		if err != nil {
			t.Fatalf("parseSessionJSONL: %v", err)
		}
		if got, _ := res.ProviderData["motoko_commit"].(string); got != "7004de52" {
			t.Errorf("motoko_commit = %q, want 7004de52 (must not be erased by second session_start)", got)
		}
		if got, _ := res.ProviderData["resolved_profile"].(string); got != "ollama_microrag" {
			t.Errorf("resolved_profile = %q, want ollama_microrag", got)
		}
		if got, _ := res.ProviderData["resolved_context_limit"].(int); got != 131072 {
			t.Errorf("resolved_context_limit = %d, want 131072", got)
		}
		if got, _ := res.ProviderData["resolved_context_limit_arm"].(string); got != "profile" {
			t.Errorf("resolved_context_limit_arm = %q, want profile", got)
		}
		if got, _ := res.ProviderData["resolved_context_limit_source"].(string); got != "profile:.motoko/config/ollama_microrag/config.json" {
			t.Errorf("resolved_context_limit_source = %q, want profile:.motoko/config/ollama_microrag/config.json", got)
		}
		if res.CompactionCount != 2 {
			t.Errorf("CompactionCount = %d, want 2 (from ABI 8.0 cumulative.compaction_ai_applied)", res.CompactionCount)
		}
		if res.CompactionFirstStep != 4 {
			t.Errorf("CompactionFirstStep = %d, want 4 (step 4 in 0-indexed state_delta -> first positive step)", res.CompactionFirstStep)
		}
	})

	t.Run("legacy pre-ABI-8.0 stream leaves context_limit absent rather than zero", func(t *testing.T) {
		res, err := parseSessionJSONL("testdata/session_success.jsonl")
		if err != nil {
			t.Fatalf("parseSessionJSONL: %v", err)
		}
		if _, exists := res.ProviderData["resolved_context_limit"]; exists {
			t.Errorf("legacy stream without context_limit_resolved must not fabricate resolved_context_limit=0")
		}
		if present, _ := res.ProviderData["context_limit_resolved_present"].(bool); present {
			t.Errorf("context_limit_resolved_present = true on legacy stream, want false")
		}
	})
}
