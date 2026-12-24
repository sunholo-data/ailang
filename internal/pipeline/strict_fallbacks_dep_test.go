package pipeline

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/sunholo-data/ailang/internal/testutil/prefixpkg"
)

// Regression test for #2992: per-module compile lints (STRICT_FALLBACK_001,
// TC_MATCH_003, ...) inside an external path/registry dependency must NOT leak
// into a consumer project's pipeline.Result.Warnings, on either a cold compile
// or a warm cache hit. Checking the dependency inside its own package still
// reports its warnings.
func TestModuleWarnings_SkipExternalDependencies(t *testing.T) {
	cacheDir := filepath.Join(t.TempDir(), "cache")
	t.Setenv("AILANG_CACHE_DIR", cacheDir)

	const depMod = `module me/dep/a
import std/result (Result, Ok, Err)

export type Made = { again: bool, saved: int, say: [string] }
type Flag = On | Off

pure func redundant(f: Flag) -> int =
  match f {
    On => 1,
    _ => 0,
    Off => 2
  }

export pure func room(n: int) -> Result[Made, string] =
  if n < 0 then Err("negative")
  else if n == 0 then Ok({ again: false, saved: 0, say: [] })
  else Ok({ again: true, saved: redundant(On) + n, say: [] })
`
	const appMain = `module main
import std/io (println)
import std/result (Result, Ok, Err)
import pkg/me/dep/a (Made, room)

export func main() -> () ! {IO} =
  match room(0) {
    Ok(m) => println(show(m.saved)),
    Err(e) => println(e)
  }
`
	root := prefixpkg.Tree(t, map[string]string{
		"dep/ailang.toml": prefixpkg.Manifest("me/dep", "", []string{"me/dep/a"}, nil, nil),
		"dep/a.ail":       depMod,
		"app/ailang.toml": prefixpkg.Manifest("me/app", "", nil, map[string]string{"me/dep": "../dep"}, nil),
		"app/main.ail":    appMain,
	})
	depDir := filepath.Join(root, "dep")
	appDir := filepath.Join(root, "app")
	prefixpkg.Lock(t, appDir, prefixpkg.Dep{Name: "me/dep", Dir: "../dep"})

	// 1. Checking the dependency in its own package reports STRICT_FALLBACK_001
	// and TC_MATCH_003 (and warms the cache entry for dep/a.ail).
	depRes, err := Run(Config{Mode: ModeCheck, RelaxModules: true, PackageDir: depDir}, Source{Filename: filepath.Join(depDir, "a.ail")})
	if err != nil {
		t.Fatalf("compile dep/a.ail: %v", err)
	}
	depJoined := joinWarningStrings(depRes)
	if !strings.Contains(depJoined, "STRICT_FALLBACK_001") {
		t.Fatalf("checking me/dep directly must report STRICT_FALLBACK_001, got: %v", depRes.Warnings)
	}
	if !strings.Contains(depJoined, "TC_MATCH_003") {
		t.Fatalf("checking me/dep directly must report TC_MATCH_003, got: %v", depRes.Warnings)
	}

	// 2. Checking the consumer app (cold and warm cache) must report NO warnings
	// from pkg/me/dep/a.
	for _, pass := range []string{"cold", "warm"} {
		appRes, err := Run(Config{Mode: ModeCheck, PackageDir: appDir}, Source{Filename: filepath.Join(appDir, "main.ail")})
		if err != nil {
			t.Fatalf("%s compile app/main.ail: %v", pass, err)
		}
		if got := joinWarningStrings(appRes); got != "" {
			t.Errorf("%s consumer check leaked dependency warning(s):\n%s", pass, got)
		}
	}
}

func joinWarningStrings(res Result) string {
	var parts []string
	for _, w := range res.Warnings {
		if w != nil {
			parts = append(parts, w.String())
		}
	}
	return strings.Join(parts, "\n")
}
