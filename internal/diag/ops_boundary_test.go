package diag_test

import (
	"os"
	"path/filepath"
	"testing"
)

// TestNoOpsTreesInPublicRepo enforces the Stage 3C post-extraction boundary
// (M-PLATFORM-SPLIT Phase 3, ADR-003): private ops and cloud deployment trees
// live exclusively in private sunholo-data/ailang-ops and must never be
// reintroduced into public sunholo-data/ailang.
func TestNoOpsTreesInPublicRepo(t *testing.T) {
	root := repoRoot(t)
	forbidden := []string{
		"internal/ops",
		"cmd/ailang-ops",
		"docker",
		"deploy",
		"executor_oauth",
		"tools/finetune",
		"cloudbuild-dev.yaml",
		"cloudbuild-release.yaml",
		"cloudbuild-registry-validator.yaml",
	}
	for _, rel := range forbidden {
		if _, err := os.Stat(filepath.Join(root, filepath.FromSlash(rel))); err == nil {
			t.Errorf("private ops tree %q exists in public sunholo-data/ailang (belongs in sunholo-data/ailang-ops per ADR-003)", rel)
		}
	}
}
