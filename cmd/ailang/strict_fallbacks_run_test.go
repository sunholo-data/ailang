package main

import (
	"encoding/json"
	"path/filepath"
	"strings"
	"testing"

	"github.com/sunholo-data/ailang/internal/testutil/prefixpkg"
)

// End-to-end CLI regression test for #2992:
//   - `ailang run` and `ailang run --quiet` print NO STRICT_FALLBACK_001 lines
//     (neither for a path dependency nor for the app itself).
//   - `ailang check` on the app prints STRICT_FALLBACK_001 for the app's own
//     code, and NOT for the dependency.
//   - `ailang test` (file/dir and `--package`) prints STRICT_FALLBACK_001 on
//     stderr once for the author's own package while keeping `--json` stdout
//     pure JSON and exit 0, and does NOT print a dependency's STRICT_FALLBACK_001.
func TestStrictFallback_AuthorVsRunnerChannels(t *testing.T) {
	bin := buildAilang(t)
	t.Setenv("AILANG_CACHE_DIR", filepath.Join(t.TempDir(), "cache"))

	const depMod = `module me/dep/a
import std/result (Result, Ok, Err)

export type Made = { again: bool, saved: int, say: [string] }

export pure func room(n: int) -> Result[Made, string] =
  if n < 0 then Err("negative")
  else if n == 0 then Ok({ again: false, saved: 0, say: [] })
  else Ok({ again: true, saved: n, say: [] })
`
	const depTest = `module me/dep/a_test
import me/dep/a (room)
import std/result (Ok, Err)

test "room zero" {
  match room(0) {
    Ok(m) => m.saved == 0,
    Err(_) => false
  }
}
`
	const appMain = `module main
import std/io (println)
import std/result (Result, Ok, Err)
import pkg/me/dep/a (room)

pure func ownFallback(n: int) -> Result[[string], string] =
  if n < 0 then Err("neg") else Ok([])

export func main() -> () ! {IO} =
  match room(0) {
    Ok(m) => match ownFallback(0) {
      Ok(_) => println(show(m.saved)),
      Err(e) => println(e)
    },
    Err(e) => println(e)
  }
`
	const appTest = `module main_test
import pkg/me/dep/a (room)
import std/result (Ok, Err)

test "uses dep room" {
  match room(1) {
    Ok(m) => m.saved == 1,
    Err(_) => false
  }
}
`
	root := prefixpkg.Tree(t, map[string]string{
		"dep/ailang.toml":  prefixpkg.Manifest("me/dep", "", []string{"me/dep/a"}, nil, nil),
		"dep/a.ail":        depMod,
		"dep/a_test.ail":   depTest,
		"app/ailang.toml":  prefixpkg.Manifest("me/app", "", nil, map[string]string{"me/dep": "../dep"}, nil),
		"app/main.ail":     appMain,
		"app/app_test.ail": appTest,
	})
	depDir := filepath.Join(root, "dep")
	appDir := filepath.Join(root, "app")
	prefixpkg.Lock(t, appDir, prefixpkg.Dep{Name: "me/dep", Dir: "../dep"})
	mainFile := filepath.Join(appDir, "main.ail")

	// 1. `ailang run` and `ailang run --quiet` emit zero STRICT_FALLBACK_001 lines.
	for _, runArgs := range [][]string{
		{"run", "--caps", "IO", "--entry", "main", mainFile},
		{"run", "--quiet", "--caps", "IO", "--entry", "main", mainFile},
	} {
		stdout, stderr, exit := runAilangBin(t, bin, runArgs...)
		if exit != 0 || strings.TrimSpace(stdout) != "0" {
			t.Fatalf("%v: exit=%d stdout=%q stderr=%q", runArgs, exit, stdout, stderr)
		}
		if strings.Contains(stderr, "STRICT_FALLBACK_001") {
			t.Errorf("%v leaked STRICT_FALLBACK_001 to stderr:\n%s", runArgs, stderr)
		}
	}

	// 2. `ailang check` on app reports app's own STRICT_FALLBACK_001, NOT dep's.
	_, checkStderr, exit := runAilangBin(t, bin, "check", mainFile)
	if exit != 0 {
		t.Fatalf("ailang check main.ail: exit=%d stderr=%q", exit, checkStderr)
	}
	if got := strings.Count(checkStderr, "STRICT_FALLBACK_001 at "); got != 1 {
		t.Errorf("ailang check main.ail: want 1 STRICT_FALLBACK_001 (own code only), got %d:\n%s", got, checkStderr)
	}
	if strings.Contains(filepath.ToSlash(checkStderr), "dep/a.ail") {
		t.Errorf("ailang check main.ail leaked dependency path dep/a.ail:\n%s", checkStderr)
	}

	// 3. `ailang test` inside me/dep surfaces STRICT_FALLBACK_001 on stderr once,
	// exits 0, and keeps `--json` stdout valid JSON.
	testOut, testErr, exit := runAilangBin(t, bin, "test", "--package", "--json", depDir)
	if exit != 0 {
		t.Fatalf("ailang test --package --json dep: exit=%d stdout=%q stderr=%q", exit, testOut, testErr)
	}
	var parsed map[string]any
	if err := json.Unmarshal([]byte(testOut), &parsed); err != nil {
		t.Fatalf("ailang test --json stdout must be pure JSON: %v\n%s", err, testOut)
	}
	if got := strings.Count(testErr, "STRICT_FALLBACK_001 at "); got != 1 {
		t.Errorf("ailang test --package dep: want 1 STRICT_FALLBACK_001 on stderr, got %d:\n%s", got, testErr)
	}

	// 4. `ailang test` on the consumer app's test file (which only imports dep)
	// must NOT print dep's STRICT_FALLBACK_001.
	_, appTestErr, exit := runAilangBin(t, bin, "test", filepath.Join(appDir, "app_test.ail"))
	if exit != 0 {
		t.Fatalf("ailang test app_test.ail: exit=%d stderr=%q", exit, appTestErr)
	}
	if strings.Contains(appTestErr, "STRICT_FALLBACK_001") {
		t.Errorf("ailang test app_test.ail leaked dependency STRICT_FALLBACK_001:\n%s", appTestErr)
	}
}
