package runner

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/sunholo-data/ailang/internal/testutil/prefixpkg"
)

// Regression test for #2992: `ailang run` (default quiet, explicit --quiet, and
// direct runner.Run embedder calls) must not print STRICT_FALLBACK_001 lint
// lines to stderr, whether the empty-Ok lives in an imported dependency or in
// the entry module itself.
func TestRun_DoesNotPrintStrictFallbackLint(t *testing.T) {
	t.Setenv("AILANG_CACHE_DIR", filepath.Join(t.TempDir(), "cache"))

	const depMod = `module me/dep/a
import std/result (Result, Ok, Err)

export type Made = { again: bool, saved: int, say: [string] }

export pure func room(n: int) -> Result[Made, string] =
  if n < 0 then Err("negative")
  else if n == 0 then Ok({ again: false, saved: 0, say: [] })
  else Ok({ again: true, saved: n, say: [] })
`
	const appMain = `module main
import std/io (println)
import std/result (Result, Ok, Err)
import pkg/me/dep/a (room)

pure func localEmpty(n: int) -> Result[[int], string] =
  if n < 0 then Err("neg") else Ok([])

export func main() -> () ! {IO} =
  match room(0) {
    Ok(m) => match localEmpty(0) {
      Ok(_) => println(show(m.saved)),
      Err(e) => println(e)
    },
    Err(e) => println(e)
  }
`
	root := prefixpkg.Tree(t, map[string]string{
		"dep/ailang.toml": prefixpkg.Manifest("me/dep", "", []string{"me/dep/a"}, nil, nil),
		"dep/a.ail":       depMod,
		"app/ailang.toml": prefixpkg.Manifest("me/app", "", nil, map[string]string{"me/dep": "../dep"}, nil),
		"app/main.ail":    appMain,
	})
	appDir := filepath.Join(root, "app")
	prefixpkg.Lock(t, appDir, prefixpkg.Dep{Name: "me/dep", Dir: "../dep"})
	mainFile := filepath.Join(appDir, "main.ail")

	// Also verify single-file non-import path.
	singleFile := filepath.Join(t.TempDir(), "single.ail")
	const singleSrc = `module single
import std/io (println)
import std/result (Result, Ok, Err)

pure func empty(n: int) -> Result[string, string] =
  if n < 0 then Err("neg") else Ok("")

export func main() -> () ! {IO} =
  match empty(0) {
    Ok(_) => println("ok"),
    Err(e) => println(e)
  }
`
	if err := os.WriteFile(singleFile, []byte(singleSrc), 0o600); err != nil {
		t.Fatal(err)
	}

	for _, tc := range []struct {
		name string
		file string
		opts Options
		want string
	}{
		{"default quiet with dep", mainFile, Options{Quiet: true}, "0\n"},
		{"explicit --quiet with dep", mainFile, Options{Quiet: true, ExplicitQuiet: true}, "0\n"},
		{"embedder zero-Quiet with dep", mainFile, Options{}, "0\n"},
		{"explicit --quiet single module", singleFile, Options{Quiet: true, ExplicitQuiet: true, RelaxModules: true}, "ok\n"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			tc.opts.Filename = tc.file
			tc.opts.Entry = "main"
			tc.opts.Caps = "IO"
			tc.opts.ArgsJSON = "null"
			r := runWithDefault(t, true, tc.opts)
			if r.code != 0 || r.out != tc.want {
				t.Fatalf("exit=%d stdout=%q want=%q stderr=%q", r.code, r.out, tc.want, r.errOut)
			}
			if strings.Contains(r.errOut, "STRICT_FALLBACK_001") {
				t.Errorf("run printed STRICT_FALLBACK_001 to stderr:\n%s", r.errOut)
			}
		})
	}
}
