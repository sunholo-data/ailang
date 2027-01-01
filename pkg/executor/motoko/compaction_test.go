package motoko

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestWarnCompactionModel(t *testing.T) {
	const profile = "ollama_35b_base"
	const active = "ollama/qwen4:35b-a3b"
	const stale = `{"model":"ollama/ailang-qwen4-35b-a3b-v1","threshold_pct":65}`
	for _, tc := range []struct {
		name, model, config, want string
	}{
		{"copied profile", active, stale, "ollama/ailang-qwen4-35b-a3b-v1"},
		{"same model", active, `{"model":"ollama/qwen4:35b-a3b"}`, ""},
		{"no file", active, "", ""},
		{"omitted", active, `{"threshold_pct":65}`, ""},
		{"empty", active, `{"model":""}`, ""},
		{"cloud", "openrouter/vendor/model", stale, ""},
		{"malformed", active, `{"model":`, "invalid"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			repo := t.TempDir()
			dir := filepath.Join(repo, ".motoko", "config", profile)
			if err := os.MkdirAll(dir, 0755); err != nil {
				t.Fatal(err)
			}
			if tc.config != "" {
				if err := os.WriteFile(filepath.Join(dir, "compaction_ai.json"), []byte(tc.config), 0644); err != nil {
					t.Fatal(err)
				}
			}
			var log strings.Builder
			warnCompactionModel(repo, profile, tc.model, &log)
			if tc.want == "" {
				if log.Len() != 0 {
					t.Errorf("unexpected warning %q", log.String())
				}
				return
			}
			for _, s := range []string{profile, "compaction_ai.json", tc.want, tc.model} {
				if !strings.Contains(log.String(), s) {
					t.Errorf("missing %q in warning %q", s, log.String())
				}
			}
		})
	}
}
