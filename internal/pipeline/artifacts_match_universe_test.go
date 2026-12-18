package pipeline

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/sunholo-data/ailang/internal/types"
	"github.com/sunholo-data/ailang/internal/types/exhaust"
)

// M-EXPLICIT-STATE M1: Artifacts.MatchUniverse carries the root module's
// constructor universe out of the pipeline, on both the module path (a
// source file) and the single-file path (no filename), so a reader such as
// internal/stateaudit can rerun exhaust.Check on a match.
func TestArtifactsMatchUniverse(t *testing.T) {
	const src = `module light

type Light = Red | Amber | Green

export pure func next(l: Light) -> Light = match l {
  Red => Green,
  Green => Amber,
  Amber => Red
}
`
	want := []exhaust.CtorSig{{Name: "Amber"}, {Name: "Green"}, {Name: "Red"}}

	dir := t.TempDir()
	file := filepath.Join(dir, "light.ail")
	if err := os.WriteFile(file, []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	res, err := Run(Config{Mode: ModeCheck, DryLink: true, RelaxModules: true, NoCache: true}, Source{Code: src, Filename: file})
	if err != nil {
		t.Fatalf("module path: %v", err)
	}
	if len(res.Errors) > 0 {
		t.Fatalf("module path errors: %v", res.Errors)
	}
	got := res.Artifacts.MatchUniverse[types.NominalKey(res.RootModuleKey, "Light")]
	if !reflect.DeepEqual(got, want) {
		t.Errorf("module path: universe[Light] = %v, want %v (universe %v)", got, want, res.Artifacts.MatchUniverse)
	}

	single, err := Run(Config{Mode: ModeCheck}, Source{Code: `type Light = Red | Amber | Green
1`})
	if err != nil {
		t.Fatalf("single path: %v", err)
	}
	found := false
	for key, sigs := range single.Artifacts.MatchUniverse {
		if _, name := types.SplitNominalKey(key); name == "Light" && reflect.DeepEqual(sigs, want) {
			found = true
		}
	}
	if !found {
		t.Errorf("single path: no Light in universe %v", single.Artifacts.MatchUniverse)
	}
}
