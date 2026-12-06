package check

import (
	"os"
	"path/filepath"
	"testing"
)

// A package whose own directory is hidden (~/.ailang/cache/…, a checkpoint's
// .tmp-* staging dir) is still discovered; hidden directories below it are
// still skipped. Before the fix the root itself was skipped, so `check
// --package` checked nothing and reported success.
func TestDiscoverPackageSourcesHiddenRoot(t *testing.T) {
	root := filepath.Join(t.TempDir(), ".tmp-snapshot")
	for rel, body := range map[string]string{
		"lib.ail":          "module demo/core/lib\nexport pure func one() -> int = 1\n",
		".hidden/skip.ail": "module demo/core/skip\n",
	} {
		p := filepath.Join(root, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	sources, _, err := DiscoverPackageSources(root)
	if err != nil {
		t.Fatal(err)
	}
	if len(sources) != 1 || filepath.Base(sources[0]) != "lib.ail" {
		t.Fatalf("sources = %v, want only lib.ail", sources)
	}
}
