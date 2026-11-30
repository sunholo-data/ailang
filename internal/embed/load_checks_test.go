package embed

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// A local module that fails the type checker must not load. Load used to
// discard the pipeline error and elaborate the module anyway through
// LoadAndEvaluate, which runs none of the pipeline's checks, so a policy with a
// non-exhaustive match loaded and ran (M-COUNTING-HOUSE-DISCIPLINE M1).
func TestLoadRefusesLocalModuleThatFailsTypeCheck(t *testing.T) {
	root := t.TempDir()
	dir := filepath.Join(root, "pol")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	src := `module pol/light
export type Light = Red | Amber | Green
export pure func next(l: Light) -> Light = match l {
  Red => Green,
  Green => Amber
}
`
	if err := os.WriteFile(filepath.Join(dir, "light.ail"), []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	eng := New(root)
	defer eng.Close()
	err := eng.Load("pol/light")
	if err == nil {
		t.Fatal("a module with a non-exhaustive match loaded")
	}
	if !strings.Contains(err.Error(), "TC_MATCH_002") {
		t.Fatalf("want the exhaustiveness error, got: %v", err)
	}
}
