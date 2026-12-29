package pipeline

import (
	"os"
	"strings"
	"testing"
)

func TestExtraScriptExpression(t *testing.T) {
	t.Chdir(t.TempDir())
	if err := os.WriteFile("script.ail", []byte("1 + 1\n2 + 2\n"), 0600); err != nil {
		t.Fatal(err)
	}
	_, err := Run(Config{Mode: ModeCheck, NoCache: true}, Source{Filename: "script.ail"})
	if err == nil || !strings.Contains(err.Error(), "script.ail:2:") || !strings.Contains(err.Error(), "MOD017") {
		t.Fatalf("expected MOD017 on second expression, got %v", err)
	}
}
