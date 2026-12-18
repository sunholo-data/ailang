package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/sunholo-data/ailang/internal/pipeline"
)

// TST-STATEM-07
// Regression surface for the TC_MATCH_002 suggestion change (D5): `check
// --fix` on a match missing two constructors still inserts both arms as
// `<pattern> => _?` stubs — the quickfix parses the message, not the
// suggestion.
func TestCheckFixInsertsMissingArmsAfterSuggestionChange(t *testing.T) {
	path := filepath.Join(t.TempDir(), "light.ail")
	src := `module light

type Light = Red | Amber | Green

export pure func next(l: Light) -> Light =
  match l {
    Red => Green
  }
`
	if err := os.WriteFile(path, []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	applied, err := runCheckFix(path, pipeline.Config{DryLink: true, RelaxModules: true, NoCache: true})
	if err != nil {
		t.Fatalf("runCheckFix: %v", err)
	}
	got, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if applied < 1 || !strings.Contains(string(got), "Amber => _?") || !strings.Contains(string(got), "Green => _?") {
		t.Fatalf("missing arms not inserted (applied %d):\n%s", applied, got)
	}
}
