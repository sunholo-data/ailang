package symbiosisworlddata_test

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/sunholo-data/ailang/internal/embed"
)

type heldOutManifest struct {
	Core            []string `json:"core"`
	Stretch         []string `json:"stretch"`
	RetiredExcluded []string `json:"retired_excluded"`
}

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

func TestWorldDataAilangModulesAndHeldOutSync(t *testing.T) {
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
		"tools/symbiosis_world_data/rules",
		"tools/symbiosis_world_data/rules_test",
	} {
		if err := eng.Load(mod); err != nil {
			t.Fatalf("Load(%s) failed: %v", mod, err)
		}
	}

	rawHeldOut, err := os.ReadFile(filepath.Join(root, "tools", "finetune", "heldout.json"))
	if err != nil {
		t.Fatalf("read heldout.json: %v", err)
	}
	var hm heldOutManifest
	if err := json.Unmarshal(rawHeldOut, &hm); err != nil {
		t.Fatalf("unmarshal heldout.json: %v", err)
	}

	var allSealed []string
	allSealed = append(allSealed, hm.Core...)
	allSealed = append(allSealed, hm.Stretch...)
	allSealed = append(allSealed, hm.RetiredExcluded...)
	if len(allSealed) == 0 {
		t.Fatalf("heldout.json contained 0 tasks")
	}
	for _, taskID := range allSealed {
		if !mustBool(t, eng, "tools/symbiosis_world_data/rules", "isSealedHeldOutTask", taskID) {
			t.Errorf("isSealedHeldOutTask(%q) = false, want true (in sync with tools/finetune/heldout.json)", taskID)
		}
	}
	if mustBool(t, eng, "tools/symbiosis_world_data/rules", "isSealedHeldOutTask", "pkgpar-chess-r1") {
		t.Errorf("isSealedHeldOutTask(pkgpar-chess-r1) = true, want false")
	}
}
