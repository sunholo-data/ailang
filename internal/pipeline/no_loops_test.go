package pipeline

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestExpectedFail_ForLoop pins examples/expected_fail/for_loop.ail: a
// `for x in xs { ... }` loop must be rejected with ONE PAR022 no-loops
// diagnostic carrying a replacement and the docs link — not the PAR020
// "missing ';'" + PAR_NO_PREFIX_PARSE cascade it used to produce.
func TestExpectedFail_ForLoop(t *testing.T) {
	t.Setenv("AILANG_NO_CACHE", "1")
	root, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	for {
		if _, err := os.Stat(filepath.Join(root, "go.mod")); err == nil {
			break
		}
		parent := filepath.Dir(root)
		if parent == root {
			t.Fatal("repository go.mod not found")
		}
		root = parent
	}
	t.Chdir(root)

	_, err = Run(Config{Mode: ModeCheck}, Source{Filename: "examples/expected_fail/for_loop.ail"})
	if err == nil {
		t.Fatal("a for loop was accepted: AILANG has no loops")
	}
	msg := err.Error()
	for _, part := range []string{"PAR022", "AILANG has no loops", "forEachE(", "docs/reference/no-loops"} {
		if !strings.Contains(msg, part) {
			t.Errorf("diagnostic missing %q: %v", part, err)
		}
	}
	for _, cascade := range []string{"PAR020", "PAR_NO_PREFIX_PARSE"} {
		if strings.Contains(msg, cascade) {
			t.Errorf("cascade %s not suppressed: %v", cascade, err)
		}
	}
}
