package symbiosisstaleness_test

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/sunholo-data/ailang/internal/embed"
)

func repoRoot(t *testing.T) string {
	t.Helper()
	root, err := filepath.Abs(filepath.Join("..", ".."))
	if err != nil {
		t.Fatalf("resolve repo root: %v", err)
	}
	return root
}

func mustBool(t *testing.T, eng *embed.Engine, mod, fn string, args ...any) bool {
	t.Helper()
	val, err := eng.Call(mod, fn, args...)
	if err != nil {
		t.Fatalf("%s.%s(%v): %v", mod, fn, args, err)
	}
	b, err := embed.ToBool(val)
	if err != nil {
		t.Fatalf("ToBool(%s.%s): %v", mod, fn, err)
	}
	return b
}

func mustString(t *testing.T, eng *embed.Engine, mod, fn string, args ...any) string {
	t.Helper()
	val, err := eng.Call(mod, fn, args...)
	if err != nil {
		t.Fatalf("%s.%s(%v): %v", mod, fn, args, err)
	}
	s, err := embed.ToString(val)
	if err != nil {
		t.Fatalf("ToString(%s.%s): %v", mod, fn, err)
	}
	return s
}

func TestStalenessAilangModulesTypeCheckAndControlsPass(t *testing.T) {
	root := repoRoot(t)
	origWD, err := os.Getwd()
	if err != nil {
		t.Fatalf("getwd: %v", err)
	}
	if err := os.Chdir(root); err != nil {
		t.Fatalf("chdir %s: %v", root, err)
	}
	t.Cleanup(func() { _ = os.Chdir(origWD) })

	eng := embed.New(root)
	defer eng.Close()

	for _, mod := range []string{
		"tools/symbiosis_staleness/rules",
		"tools/symbiosis_staleness/rules_test",
		"tools/symbiosis_staleness/main",
	} {
		if err := eng.Load(mod); err != nil {
			msg := err.Error()
			if len(msg) > 1500 {
				msg = msg[:1500] + "...[truncated]"
			}
			t.Fatalf("Load(%s) failed type/effect check: %s", mod, msg)
		}
	}

	// 1. Durable path checks (Fault 3b: never /tmp)
	for _, tmpPath := range []string{"/tmp", "/tmp/mk-ollama-12b", "/private/tmp/eval_out", "/var/folders/ab/cd/T/x", ""} {
		if !mustBool(t, eng, "tools/symbiosis_staleness/rules", "isTempPath", tmpPath) {
			t.Errorf("isTempPath(%q) = false, want true", tmpPath)
		}
	}
	for _, okPath := range []string{"/Users/mark/models/finetune/staleness_run", "/Users/mark/dev/mk-12b", ".ailang/state/symbiosis/staleness"} {
		if mustBool(t, eng, "tools/symbiosis_staleness/rules", "isTempPath", okPath) {
			t.Errorf("isTempPath(%q) = true, want false", okPath)
		}
	}

	// 2. Language surface path filter
	cases := []struct {
		path string
		want string
	}{
		{"std/list.ail", "stdlib"},
		{".stdlib-golden/string.json", "stdlib"},
		{"std/list_test.ail", "none"},
		{"prompts/ft-compact-v1.md", "prompt"},
		{"prompts/versions.json", "prompt"},
		{"prompts/v0.16.21.md", "prompt"},
		{"prompts/python.md", "none"},
		{"internal/parser/parser.go", "syntax"},
		{"internal/errors/codes.go", "syntax"},
		{"internal/parser/parser_test.go", "none"},
		{"internal/parser/testdata/foo.go", "none"},
		{"design_docs/symbiosis-mission.md", "none"},
		{"tools/finetune/error_recovery_rate.py", "none"},
	}
	for _, tc := range cases {
		got := mustString(t, eng, "tools/symbiosis_staleness/rules", "classifyPath", tc.path)
		if got != tc.want {
			t.Errorf("classifyPath(%q) = %q, want %q", tc.path, got, tc.want)
		}
	}

	// 3. Live release manifest + prompts/ft-compact-v1.md + committed eval-paired fixtures
	manifestBytes, err := os.ReadFile(filepath.Join(root, "tools", "finetune", "ailang_12b_releases.json"))
	if err != nil {
		t.Fatalf("read manifest: %v", err)
	}
	promptBytes, err := os.ReadFile(filepath.Join(root, "prompts", "ft-compact-v1.md"))
	if err != nil {
		t.Fatalf("read ft-compact-v1.md: %v", err)
	}
	sum := sha256.Sum256(promptBytes)
	livePromptSha := hex.EncodeToString(sum[:])

	staleBytes, err := os.ReadFile(filepath.Join(root, "tools", "symbiosis_staleness", "testdata", "paired_stale_regression.json"))
	if err != nil {
		t.Fatalf("read paired_stale_regression.json: %v", err)
	}
	cleanBytes, err := os.ReadFile(filepath.Join(root, "tools", "symbiosis_staleness", "testdata", "paired_clean.json"))
	if err != nil {
		t.Fatalf("read paired_clean.json: %v", err)
	}

	// Run all pure AILANG controls in rules_test.ail + fixture end-to-end evaluation
	if !mustBool(t, eng, "tools/symbiosis_staleness/rules_test", "allControlsPass", string(manifestBytes), livePromptSha, string(staleBytes), string(cleanBytes)) {
		t.Fatalf("rules_test.allControlsPass returned false")
	}

	var parsedManifest map[string]any
	if err := json.Unmarshal(manifestBytes, &parsedManifest); err != nil {
		t.Fatalf("unmarshal manifest: %v", err)
	}
	if !strings.Contains(string(manifestBytes), livePromptSha) {
		t.Fatalf("manifest does not contain live ft-compact-v1.md sha256 %s", livePromptSha)
	}
}
