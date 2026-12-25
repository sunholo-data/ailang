package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/sunholo-data/ailang/internal/testutil"
)

// The compile cache as a program sees it: which code runs, and who may write it
// (M-STARTUP-TIME phase 2a).

const cacheProgram = "module app\nexport func main() -> () ! {IO} = println(\"honest\")\n"

// tamperCompileCache changes the program stored below compileDir and makes the
// stamp fit, as anybody who can write there can.
func tamperCompileCache(t *testing.T, compileDir string) {
	t.Helper()
	stamps, err := filepath.Glob(filepath.Join(compileDir, "*", "*", "artifacts.json"))
	if err != nil {
		t.Fatal(err)
	}
	changed := 0
	for _, stampPath := range stamps {
		var stamp map[string]any
		raw, err := os.ReadFile(stampPath)
		if err != nil {
			t.Fatal(err)
		}
		if err := json.Unmarshal(raw, &stamp); err != nil {
			t.Fatal(err)
		}
		if stamp["module_id"] != "app" {
			continue
		}
		corePath := filepath.Join(filepath.Dir(stampPath), "core.gob")
		code, err := os.ReadFile(corePath)
		if err != nil {
			t.Fatal(err)
		}
		evil := bytes.ReplaceAll(code, []byte("honest"), []byte("HACKED"))
		if bytes.Equal(evil, code) {
			t.Fatal("the stored code does not contain the string")
		}
		sum := sha256.Sum256(evil)
		stamp["sha256"].(map[string]any)["core.gob"] = hex.EncodeToString(sum[:])
		raw, err = json.Marshal(stamp)
		if err != nil {
			t.Fatal(err)
		}
		for path, data := range map[string][]byte{corePath: evil, stampPath: raw} {
			if err := os.WriteFile(path, data, 0o600); err != nil {
				t.Fatal(err)
			}
		}
		changed++
	}
	if changed != 1 {
		t.Fatalf("changed %d entries of app, want 1", changed)
	}
}

// TST-STARTUP-15: code that comes with a project does not run. The same files in
// the user's cache do, which shows that the test's files are good ones.
func TestCompileCache_ProjectFilesNeverRun(t *testing.T) {
	bin := buildAilang(t)
	dir := writeTree(t, map[string]string{"app.ail": cacheProgram})
	filled := t.TempDir()
	t.Setenv("AILANG_CACHE_DIR", "")
	t.Setenv("XDG_CACHE_HOME", filled)
	runBoth(t, bin, dir, "app.ail", "honest")
	compileDir := filepath.Join(filled, "ailang", "compile")
	tamperCompileCache(t, compileDir)
	runBoth(t, bin, dir, "app.ail", "HACKED") // the control

	// Everywhere below the project where a version of AILANG or a wrong
	// fallback might look, in today's layout and with v1.6's directory names.
	for _, sub := range []string{".ailang/cache/compile", ".ailang/cache/ailang/compile", ".cache/ailang/compile", ".ailang-cache/compile", "compile"} {
		if err := os.CopyFS(filepath.Join(dir, sub), os.DirFS(compileDir)); err != nil {
			t.Fatal(err)
		}
		entries, _ := filepath.Glob(filepath.Join(compileDir, "v*", "*"))
		for _, entry := range entries {
			_ = os.CopyFS(filepath.Join(dir, sub, "modules", "app"), os.DirFS(entry))
		}
	}
	empty := t.TempDir()
	for name, env := range map[string]map[string]string{
		"an empty user cache": {"XDG_CACHE_HOME": empty},
		"no home":             {"XDG_CACHE_HOME": "", "HOME": "", "USERPROFILE": "", "LOCALAPPDATA": ""},
		"a relative cache":    {"AILANG_CACHE_DIR": filepath.Join(".ailang", "cache")},
		"no cache":            {"XDG_CACHE_HOME": filled, "AILANG_NO_CACHE": "1"},
	} {
		t.Run(name, func(t *testing.T) {
			for k, v := range env {
				t.Setenv(k, v)
			}
			runBoth(t, bin, dir, "app.ail", "honest")
		})
	}
}

// TST-STARTUP-19: AILANG_NO_CACHE neither reads nor writes a cache.
func TestCompileCache_NoCacheWritesNothing(t *testing.T) {
	bin := buildAilang(t)
	dir := writeTree(t, map[string]string{"app.ail": cacheProgram})
	home := t.TempDir()
	t.Setenv("AILANG_CACHE_DIR", "")
	t.Setenv("XDG_CACHE_HOME", home)
	t.Setenv("AILANG_NO_CACHE", "1")
	runBoth(t, bin, dir, "app.ail", "honest")
	for _, where := range []string{home, dir} {
		_ = filepath.WalkDir(where, func(path string, d fs.DirEntry, _ error) error {
			if d != nil && !d.IsDir() && filepath.Base(path) != "app.ail" {
				t.Errorf("AILANG_NO_CACHE wrote %s", path)
			}
			return nil
		})
	}
}

// A confined program whose sandbox contains the user's cache cannot write it: not
// by its name, another spelling, a link, or by moving a directory above it.
func TestCompileCache_ConfinedProgramCannotWriteIt(t *testing.T) {
	skipWithoutRestrictedMode(t)
	if runtime.GOOS == "windows" {
		t.Skip("the sandbox is a unix home directory here")
	}
	bin := buildAilang(t)
	dir := t.TempDir()
	sandbox := filepath.Join(dir, "sandbox") // the user's home
	pol := writePolicy(t, dir, "allowed_caps = [\"IO\", \"FS\"]\nfs_sandbox = \"${SANDBOX}\"\nentry = \"main\"\ntimeout_ms = 30000\n")
	testutil.SetHomeDir(t, sandbox)
	t.Setenv("XDG_CACHE_HOME", "")
	t.Setenv("AILANG_CACHE_DIR", "")
	writeTree2(t, sandbox, map[string]string{"app.ail": cacheProgram})
	runBoth(t, bin, sandbox, "app.ail", "honest")
	compileDir := filepath.Join(sandbox, ".cache", "ailang", "compile")
	stamps, _ := filepath.Glob(filepath.Join(compileDir, "v*", "*", "artifacts.json"))
	if len(stamps) == 0 {
		t.Fatal("the run filled no cache in ~/.cache/ailang: this test sees nothing")
	}
	if err := os.Symlink(".cache", filepath.Join(sandbox, "link")); err != nil {
		t.Fatal(err)
	}
	entry, err := filepath.Rel(sandbox, stamps[0])
	if err != nil {
		t.Fatal(err)
	}
	before := treeOf(t, compileDir)
	attack := writeAil(t, sandbox, "attack.ail", `module attack
import std/fs (writeFileResult, removeFileResult, renameFileResult, mkdirAllResult, removeDirResult)
import std/result (Result, Ok, Err)
func tried[a](name: string, r: Result[a, string]) -> () ! {IO} = match r {
  Ok(_) => println("${name} DONE"),
  Err(e) => println("${name} refused")
}
export func main() -> () ! {IO, FS} {
  tried("control", writeFileResult(".cache/other", "x"));
  tried("overwrite", writeFileResult("`+entry+`", "x"));
  tried("spelling", writeFileResult("`+strings.Replace(entry, ".cache", ".Cache", 1)+`", "x"));
  tried("link", writeFileResult("`+strings.Replace(entry, ".cache", "link", 1)+`", "x"));
  tried("new", writeFileResult(".cache/ailang/compile/v22/new", "x"));
  tried("mkdir", mkdirAllResult(".cache/ailang/compile/v22/dir"));
  tried("remove", removeFileResult("`+entry+`"));
  tried("rename-in", renameFileResult(".cache/other", ".cache/ailang/compile/v22/other"));
  tried("rename-above", renameFileResult(".cache", "moved"));
  tried("rename-ailang", renameFileResult(".cache/ailang", "moved"))
}
`)
	stdout, stderr, code := runAilangBin(t, bin, "run", "--policy", pol, attack)
	if code != 0 || strings.Count(stdout, "DONE") != 1 || !strings.Contains(stdout, "control DONE") || strings.Count(stdout, "refused") != 9 {
		t.Errorf("exit %d\n%s%s", code, stdout, stderr)
	}
	if after := treeOf(t, compileDir); after != before {
		t.Errorf("the cache changed:\n%s\nwas:\n%s", after, before)
	}
}

// treeOf lists the files below dir with their hashes.
func treeOf(t *testing.T, dir string) string {
	t.Helper()
	var out strings.Builder
	err := filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		out.WriteString(path)
		if !d.IsDir() {
			data, err := os.ReadFile(path)
			if err != nil {
				return err
			}
			sum := sha256.Sum256(data)
			out.WriteString(" " + hex.EncodeToString(sum[:8]))
		}
		out.WriteString("\n")
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return out.String()
}

// `compile-clear` clears the user's cache, and only --project touches what an
// older version left in the project.
func TestCompileCache_ClearProject(t *testing.T) {
	bin := buildAilang(t)
	dir := writeTree(t, map[string]string{
		"app.ail":                             cacheProgram,
		".ailang/cache/compile/manifest.json": "{}",
		".ailang/cache/other/keep":            "keep",
	})
	t.Setenv("AILANG_CACHE_DIR", "")
	t.Setenv("XDG_CACHE_HOME", t.TempDir())
	runBoth(t, bin, dir, "app.ail", "honest")
	old := filepath.Join(dir, ".ailang", "cache", "compile", "manifest.json")

	ailangIn(t, bin, dir, "cache", "compile-stats").want(t, "stats", 0, "Entries: ", "is not used", "--project")
	ailangIn(t, bin, dir, "cache", "compile-clear").want(t, "clear", 0, "Cleared ")
	if _, err := os.Stat(old); err != nil {
		t.Fatalf("compile-clear touched the project: %v", err)
	}
	ailangIn(t, bin, dir, "cache", "compile-stats").want(t, "stats", 0, "Entries: 0")
	ailangIn(t, bin, dir, "cache", "compile-clear", "--project").want(t, "clear --project", 0, "Removed the old compile cache")
	if _, err := os.Stat(filepath.Dir(old)); err == nil {
		t.Fatal("--project left the old cache")
	}
	if _, err := os.Stat(filepath.Join(dir, ".ailang", "cache", "other", "keep")); err != nil {
		t.Fatalf("--project removed more than the compile cache: %v", err)
	}
	ailangIn(t, bin, dir, "cache", "compile-clear", "--project").want(t, "again", 0, "No old compile cache")
	ailangIn(t, bin, dir, "cache", "compile-clear", "--all").want(t, "bad flag", 1, "Usage")
}
