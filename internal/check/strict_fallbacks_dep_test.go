package check

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/sunholo-data/ailang/internal/pkg"
	"github.com/sunholo-data/ailang/internal/testutil/prefixpkg"
)

// Regression test for #2992: `check --package` (and `publish`) on a consumer
// package must NOT fail or emit STRICT_FALLBACK_001 for code inside an external
// path dependency, while `check --package` on the dependency itself still fails
// with FileStrictFallback.
func TestCheckPackageFiles_SkipsDependencyStrictFallbacks(t *testing.T) {
	t.Setenv("AILANG_CACHE_DIR", filepath.Join(t.TempDir(), "cache"))

	const depMod = `module me/dep/a
import std/result (Result, Ok, Err)

export type Made = { again: bool, saved: int, say: [string] }

export pure func room(n: int) -> Result[Made, string] =
  if n < 0 then Err("negative")
  else if n == 0 then Ok({ again: false, saved: 0, say: [] })
  else Ok({ again: true, saved: n, say: [] })
`
	const appMod = `module me/app/core
import std/result (Result, Ok, Err)
import pkg/me/dep/a (Made, room)

export pure func checkRoom(n: int) -> Result[int, string] =
  match room(n) {
    Ok(m) => Ok(m.saved + 1),
    Err(e) => Err(e)
  }
`
	root := prefixpkg.Tree(t, map[string]string{
		"dep/ailang.toml": prefixpkg.Manifest("me/dep", "", []string{"me/dep/a"}, nil, nil),
		"dep/a.ail":       depMod,
		"app/ailang.toml": prefixpkg.Manifest("me/app", "", []string{"me/app/core"}, map[string]string{"me/dep": "../dep"}, nil),
		"app/core.ail":    appMod,
	})
	depDir := filepath.Join(root, "dep")
	appDir := filepath.Join(root, "app")
	prefixpkg.Lock(t, appDir, prefixpkg.Dep{Name: "me/dep", Dir: "../dep"})

	depManifest, err := pkg.LoadManifest(depDir)
	if err != nil {
		t.Fatal(err)
	}
	depReport := CheckPackageFiles(depDir, depManifest, []string{filepath.Join(depDir, "a.ail")}, PackageOptions{})
	if depReport.Failed != 1 || len(depReport.Files) != 1 || depReport.Files[0].Status != FileStrictFallback {
		t.Fatalf("dep CheckPackageFiles: want 1 FileStrictFallback failure, got %+v", depReport)
	}

	appManifest, err := pkg.LoadManifest(appDir)
	if err != nil {
		t.Fatal(err)
	}
	appReport := CheckPackageFiles(appDir, appManifest, []string{filepath.Join(appDir, "core.ail")}, PackageOptions{})
	if appReport.Failed != 0 {
		t.Fatalf("consumer CheckPackageFiles failed on dependency STRICT_FALLBACK_001: %+v", appReport.Errors)
	}
	for _, w := range appReport.CompileWarnings {
		if w != nil && strings.Contains(w.String(), "STRICT_FALLBACK_001") {
			t.Errorf("consumer CompileWarnings leaked dependency STRICT_FALLBACK_001: %s", w.String())
		}
	}
}
