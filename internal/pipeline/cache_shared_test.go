package pipeline

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"sync"
	"testing"

	"github.com/sunholo-data/ailang/internal/core"
	"github.com/sunholo-data/ailang/internal/types"

	"github.com/sunholo-data/ailang/internal/testutil"
)

// One cache serves every project of a user (M-STARTUP-TIME phase 2a). These
// tests compile through the pipeline and ask what a second compile was served.

// compileCounted compiles root in the working directory and returns the ids of
// the modules it compiled rather than took from the cache.
func compileCounted(t *testing.T, cfg Config, root string) (Result, []string, error) {
	t.Helper()
	var fresh []string
	var warnings bytes.Buffer
	deps := cacheDependencies{stderr: &warnings, newStore: NewCacheStore, loadArtifacts: func(cs *CacheStore, module, key string) (*CachedModule, error) {
		cm, err := cs.LoadArtifacts(module, key)
		if err != nil {
			fresh = append(fresh, module)
		}
		return cm, err
	}}
	result, err := runModuleWithCacheDependencies(t.Context(), cfg, Source{Filename: root}, deps)
	if warnings.Len() != 0 {
		t.Fatalf("cache warnings: %s", warnings.String())
	}
	return result, fresh, err
}

func mustCompile(t *testing.T, cfg Config, root string) (Result, []string) {
	t.Helper()
	result, fresh, err := compileCounted(t, cfg, root)
	if err != nil {
		t.Fatalf("compile %s: %v", root, err)
	}
	return result, fresh
}

// inProject writes the files to a new directory, makes it the working
// directory and returns it.
func inProject(t *testing.T, files map[string]string) string {
	t.Helper()
	dir := t.TempDir()
	t.Chdir(dir)
	for name, text := range files {
		if err := os.MkdirAll(filepath.Dir(name), 0o755); err != nil {
			t.Fatal(err)
		}
		writeFileForTest(t, name, text)
	}
	return dir
}

func compiled(fresh []string, module string) bool {
	for _, m := range fresh {
		if m == module {
			return true
		}
	}
	return false
}

// TST-STARTUP-16: two projects with the same module ids and other code keep
// their entries side by side.
func TestSharedCache_TwoProjectsWithTheSameModuleIDs(t *testing.T) {
	cache := userCache(t)
	project := func(n string) string {
		return inProject(t, map[string]string{
			"dep.ail":  "module dep\nexport pure func value() -> int = " + n + "\n",
			"main.ail": "module main\nimport dep (value)\nexport pure func main() -> int = value() + 1\n",
		})
	}
	dirs := map[string]string{"41": project("40"), "8": project("7")}
	for round := range 3 {
		for want, dir := range dirs {
			t.Chdir(dir)
			result, fresh := mustCompile(t, Config{Mode: ModeCheck}, "main.ail")
			if got := executePipelineMain(t, result); got != want {
				t.Fatalf("round %d: %s printed %s, want %s", round, dir, got, want)
			}
			if round > 0 && len(fresh) != 0 {
				t.Fatalf("round %d: %s compiled %v again", round, dir, fresh)
			}
		}
	}
	// main's text and dep's interface are equal in both: one entry serves both.
	if n := len(storedModules(t, cache, "dep")); n != 2 {
		t.Errorf("%d entries of dep, want 2", n)
	}
	storedModule(t, cache, "main")
}

// Two builds of the compiler do not evict each other: an entry of another
// build stays, whatever this one writes.
func TestSharedCache_KeepsTheEntriesOfAnotherBuild(t *testing.T) {
	cs := newArtifactTestStore(t)
	source := "module main\n"
	inputs := testKeyInputs("main", "main.ail")
	keyA := ModuleCacheKey(compilerIdentity("commit", "build-a", Config{}), source, inputs)
	keyB := ModuleCacheKey(compilerIdentity("commit", "build-b", Config{}), source, inputs)
	mustStoreArtifacts(t, cs, "main", keyA, testCachedModule("main", 1))
	mustStoreArtifacts(t, cs, "main", keyB, testCachedModule("main", 2))
	for key, want := range map[string]int{keyA: 1, keyB: 2} {
		cm, err := cs.LoadArtifacts("main", key)
		if err != nil || cachedLiteral(t, cm) != want {
			t.Fatalf("entry %s: %v, want %d", key, err, want)
		}
	}
}

// debugLocations returns the "file:line" strings in the compiled root.
func debugLocations(t *testing.T, result Result) []string {
	t.Helper()
	var out []string
	var walk func(core.CoreExpr) core.CoreExpr
	walk = func(e core.CoreExpr) core.CoreExpr {
		if lit, ok := e.(*core.Lit); ok && lit.Kind == core.StringLit {
			if s, _ := lit.Value.(string); strings.Contains(s, ".ail:") {
				out = append(out, s)
			}
		}
		return mapCoreChildren(e, walk)
	}
	for _, decl := range result.Modules[result.RootModuleKey].Core.Decls {
		walk(decl)
	}
	return out
}

// TST-STARTUP-17: a std/debug position names the file as the program that runs
// now sees it, not as the program that filled the cache saw it.
func TestSharedCache_DebugPositionsFollowTheWorkingDirectory(t *testing.T) {
	userCache(t)
	dir := inProject(t, map[string]string{
		"sub/p.ail": "module p\nimport std/debug (log)\nexport func main() -> () ! {Debug} = log(\"x\")\n",
	})
	file := filepath.Join(dir, "sub", "p.ail")
	if real, err := filepath.EvalSymlinks(file); err == nil {
		file = real // os.Getwd returns the resolved path on macOS
	}
	for _, step := range []struct{ cwd, want string }{
		{filepath.Dir(filepath.Dir(file)), "sub/p.ail:3"}, {filepath.Dir(file), "p.ail:3"},
		{filepath.Dir(filepath.Dir(file)), "sub/p.ail:3"}, {filepath.Dir(file), "p.ail:3"},
	} {
		t.Chdir(step.cwd)
		result, _ := mustCompile(t, Config{Mode: ModeCheck, RelaxModules: true}, file)
		if got := debugLocations(t, result); len(got) != 1 || got[0] != step.want {
			t.Fatalf("from %s the position is %q, want %q", step.cwd, got, step.want)
		}
	}
}

// A dependency's path is in no artifact of its importer, so the importer's key
// leaves it out.
func TestSharedCache_ArtifactsDoNotNameADependencysFile(t *testing.T) {
	cache := userCache(t)
	inProject(t, map[string]string{
		"zdep.ail": "module zdep\nexport type T = A(int) | B\nexport pure func inc(x: int) -> int = x + 1\nexport pure func twice[a](f: (a) -> a, x: a) -> a = f(f(x))\n",
		"zmain.ail": "module zmain\nimport zdep (T, A, B, inc, twice)\n" +
			"export pure func main() -> int = match A(twice(inc, 1)) { A(n) => n, B => 0 }\n",
	})
	mustCompile(t, Config{Mode: ModeCheck}, "zmain.ail")
	files := snapshotDir(t, storedModule(t, cache, "zmain").dir)
	all := bytes.Join(files, nil)
	if !bytes.Contains(all, []byte("zmain.ail")) {
		t.Fatal("the artifacts do not name their own file: this test sees nothing")
	}
	if bytes.Contains(all, []byte("zdep.ail")) {
		t.Fatal("an artifact names the dependency's file: its path belongs in the key")
	}
}

func snapshotDir(t *testing.T, dir string) [][]byte {
	t.Helper()
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	var out [][]byte
	for _, e := range entries {
		out = append(out, mustRead(t, filepath.Join(dir, e.Name())))
	}
	return out
}

// An export with more than NumVariantEager numeric types has only the variants
// its own module uses. When the library stops using one, its interface stays
// the same, and an importer that calls that variant must be compiled again: its
// old code names a function that is gone.
func TestSharedCache_ADroppedNumericVariantInvalidatesImporters(t *testing.T) {
	userCache(t)
	lib := func(use string) string {
		return "module lib\nexport pure func W(a, b, c, d, e) = (a + 1, b + 1, c + 1, d + 1, e + 1)\n" +
			"export pure func local() -> int = match " + use + " { (_, _, _, _, z) => z }\n"
	}
	if types.NumVariantEager >= 5 {
		t.Fatal("five numeric types are compiled eagerly now: give W more of them")
	}
	inProject(t, map[string]string{
		"lib.ail":  lib("W(1.5, 1, 1, 1, 1)"),
		"main.ail": "module main\nimport lib (W)\nexport pure func main() -> int = match W(2.5, 1, 1, 1, 4) { (_, _, _, _, z) => z }\n",
	})
	result, _ := mustCompile(t, Config{Mode: ModeCheck}, "main.ail")
	if got := executePipelineMain(t, result); got != "5" {
		t.Fatalf("got %s, want 5", got)
	}
	writeFileForTest(t, "lib.ail", lib("W(1, 1, 1, 1, 1)"))
	_, _, cached := compileCounted(t, Config{Mode: ModeCheck}, "main.ail")
	_, uncached := Run(Config{Mode: ModeCheck, NoCache: true}, Source{Filename: "main.ail"})
	if uncached == nil {
		t.Fatal("the edit is legal without a cache: this test sees nothing")
	}
	if cached == nil || cached.Error() != uncached.Error() {
		t.Fatalf("with the cache: %v\nwithout: %v", cached, uncached)
	}
}

// A change to a private function leaves the importers' entries valid; a change
// to what the module exports does not, down to a type's parameters.
func TestSharedCache_InterfaceDecidesAboutImporters(t *testing.T) {
	userCache(t)
	lib := "module lib\nexport type Box[a] = Box(a)\nfunc helper(x: int) -> int = x\nexport func f(x: int) -> int = helper(x)\n"
	inProject(t, map[string]string{
		"lib.ail":  lib,
		"main.ail": "module main\nimport lib (f)\nexport func main() -> int = f(1)\n",
	})
	mustCompile(t, Config{Mode: ModeCheck}, "main.ail")
	for _, tc := range []struct {
		name, lib string
		again     bool
	}{
		{"private body", strings.Replace(lib, "helper(x: int) -> int = x", "helper(x: int) -> int = x + 1 + 2", 1), false},
		{"private function added", lib + "pure func poly[a](x: a) -> a = x\n", false},
		{"exported type gains a parameter", strings.Replace(lib, "Box[a] = Box(a)", "Box[a, b] = Box(a)", 1), true},
		{"exported type added", lib + "export type Extra = Extra(int)\n", true},
		{"exported function added", lib + "export func g() -> int = 1\n", true},
	} {
		writeFileForTest(t, "lib.ail", tc.lib)
		if _, fresh := mustCompile(t, Config{Mode: ModeCheck}, "main.ail"); compiled(fresh, "main") != tc.again || !compiled(fresh, "lib") {
			t.Errorf("%s: compiled %v, want main again: %v", tc.name, fresh, tc.again)
		}
	}
}

// Settings that change the code: the second compile must not be served the
// first one's, and going back must not compile again.
func TestSharedCache_SettingsHaveEntriesOfTheirOwn(t *testing.T) {
	files := map[string]string{
		"main.ail": "module main\nimport std/debug (log)\npure func twice[a](f: (a) -> a, x: a) -> a = f(f(x))\n" +
			"export func main() -> int ! {Debug} { log(\"seen\"); twice(\\x. x + 1, 1) }\n",
	}
	base := Config{Mode: ModeCheck}
	for name, set := range map[string]func(*Config){
		"--no-mono": func(c *Config) { c.DisableMonomorphization = true },
		"--release": func(c *Config) { c.ReleaseMode = true },
		"shim":      func(c *Config) { c.ExperimentalBinopShim = true },
	} {
		t.Run(name, func(t *testing.T) {
			userCache(t)
			inProject(t, files)
			changed := base
			set(&changed)
			uncached := changed
			uncached.NoCache = true
			code := func(result Result) string {
				var out strings.Builder
				for _, decl := range result.Modules["main"].Core.Decls {
					fmt.Fprintln(&out, decl)
				}
				return out.String()
			}
			normal, _ := mustCompile(t, base, "main.ail")
			got, fresh := mustCompile(t, changed, "main.ail")
			want, _ := mustCompile(t, uncached, "main.ail")
			if !compiled(fresh, "main") || code(got) != code(want) {
				t.Errorf("served the code of the other setting:\n%swant:\n%s", code(got), code(want))
			}
			if name == "--release" && code(normal) == code(want) {
				t.Error("--release does not change this program: this test sees nothing")
			}
			if _, fresh := mustCompile(t, base, "main.ail"); len(fresh) != 0 {
				t.Errorf("going back compiled %v again", fresh)
			}
		})
	}
}

// Every name in the cache is one that Windows accepts, also for a module that is
// named by an absolute path with a drive.
func TestSharedCache_FileNames(t *testing.T) {
	cs := newArtifactTestStore(t)
	for _, module := range []string{"C:/work/m", `C:\work\m`, "std/list", `a<b>"|?*`} {
		key := ModuleCacheKey("c", "source", map[string]string{"$module": module})
		mustStoreArtifacts(t, cs, module, key, testCachedModule(module, 1))
		if _, err := cs.LoadArtifacts(module, key); err != nil {
			t.Errorf("%s: %v", module, err)
		}
	}
	cs.finishRun()
	accepted := regexp.MustCompile(`^[a-z0-9._-]*[a-z0-9]$`)
	err := filepath.WalkDir(cs.compileDir, func(path string, d os.DirEntry, err error) error {
		if err == nil && !accepted.MatchString(d.Name()) {
			t.Errorf("Windows may refuse the name %q", d.Name())
		}
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	for _, prefix := range []string{tempPrefix, removedPrefix} {
		if name := filepath.Base(cs.tempName(prefix, "0a")); !accepted.MatchString(name) {
			t.Errorf("Windows may refuse the name %q", name)
		}
	}
}

// The three ways to compile a module with tests do not share an entry: `check`
// of the module type-checks its test bodies, the test harness only looks up
// which variants the rows call, and an importer does neither (#2232, #2392).
func TestSharedCache_TestBodiesByRole(t *testing.T) {
	cache := userCache(t)
	inProject(t, map[string]string{
		"lib.ail":  "module lib\nexport pure func inc(x: int) -> int tests [(1, 2)] { x + 1 }\n",
		"main.ail": "module main\nimport lib (inc)\nexport pure func main() -> int = inc(1)\n",
	})
	mustCompile(t, Config{Mode: ModeCheck}, "main.ail")
	mustCompile(t, Config{Mode: ModeCheck, SkipTestRowValidation: true}, "lib.ail")
	mustCompile(t, Config{Mode: ModeCheck}, "lib.ail")
	if n := len(storedModules(t, cache, "lib")); n != 3 {
		t.Fatalf("lib has %d entries, want one for each role", n)
	}
}

// Runs whose result no key can describe leave the cache alone.
func TestSharedCache_RunsThatDoNotCache(t *testing.T) {
	for name, cfg := range map[string]Config{
		"--debug-types":        {DebugTypes: true},
		"--track":              {TrackInstantiations: true},
		"NoCache":              {NoCache: true},
		"a caller's TypeEnv":   {TypeEnv: types.NewTypeEnvWithBuiltins()},
		"a caller's instances": {InstEnv: types.LoadBuiltinInstances()},
	} {
		t.Run(name, func(t *testing.T) {
			cache := userCache(t)
			inProject(t, map[string]string{"main.ail": "module main\nexport pure func main() -> int = 1\n"})
			cfg.Mode = ModeCheck
			if _, err := Run(cfg, Source{Filename: "main.ail"}); err != nil {
				t.Fatal(err)
			}
			if _, err := os.Stat(cache); !errors.Is(err, os.ErrNotExist) {
				t.Fatalf("the run touched the cache (%v)", err)
			}
		})
	}
}

// TST-STARTUP-18: where the cache directory is not usable, a compile works, says
// so once, and writes nothing in the project instead.
func TestSharedCache_NoFallbackToTheProject(t *testing.T) {
	cases := map[string]func(t *testing.T) (want string){
		"no home": func(t *testing.T) string {
			t.Setenv("XDG_CACHE_HOME", "")
			testutil.SetHomeDir(t, "")
			return "no cache directory"
		},
		"relative AILANG_CACHE_DIR": func(t *testing.T) string {
			t.Setenv("AILANG_CACHE_DIR", "cache")
			return "not an absolute path"
		},
	}
	if runtime.GOOS != "windows" {
		cases["writable by others"] = func(t *testing.T) string {
			root := t.TempDir()
			t.Setenv("AILANG_CACHE_DIR", root)
			compile := filepath.Join(root, "compile")
			if err := os.Mkdir(compile, 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.Chmod(compile, 0o777); err != nil {
				t.Fatal(err)
			}
			return "lets other users write it"
		}
		cases["read-only and empty"] = func(t *testing.T) string {
			if os.Geteuid() == 0 {
				t.Skip("root writes everywhere")
			}
			root := t.TempDir()
			t.Setenv("AILANG_CACHE_DIR", root)
			if err := os.Chmod(root, 0o555); err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() { _ = os.Chmod(root, 0o755) })
			return "permission denied"
		}
	}
	for name, setup := range cases {
		t.Run(name, func(t *testing.T) {
			userCache(t)
			dir := inProject(t, map[string]string{"main.ail": "module main\nexport pure func main() -> int = 7\n"})
			want := setup(t)
			var warnings bytes.Buffer
			result, err := runModuleWithCacheDependencies(t.Context(), Config{Mode: ModeCheck}, Source{Filename: "main.ail"}, cacheDependencies{newStore: NewCacheStore, stderr: &warnings})
			if err != nil || executePipelineMain(t, result) != "7" {
				t.Fatalf("compile: %v", err)
			}
			if got := warnings.String(); strings.Count(got, "\n") != 1 || !strings.Contains(got, "CACHE_WRITE_FAILED stage=initialization") || !strings.Contains(got, want) {
				t.Errorf("want one line with %q, got %q", want, got)
			}
			left, _ := os.ReadDir(dir)
			if len(left) != 1 {
				t.Errorf("the compile wrote into the project: %v", left)
			}
		})
	}
}

// TST-STARTUP-19 (the read-only half): a filled cache that may only be read
// serves every module, without a warning.
func TestSharedCache_FilledReadOnlyCacheServesEverything(t *testing.T) {
	if runtime.GOOS == "windows" || os.Geteuid() == 0 {
		t.Skip("needs a directory that this user cannot write")
	}
	root := t.TempDir()
	t.Setenv("AILANG_CACHE_DIR", root)
	inProject(t, map[string]string{
		"dep.ail":  "module dep\nexport pure func value() -> int = 7\n",
		"main.ail": "module main\nimport dep (value)\nexport pure func main() -> int = value()\n",
	})
	mustCompile(t, Config{Mode: ModeCheck}, "main.ail")
	chmodTree(t, root, 0o555, 0o444)
	t.Cleanup(func() { chmodTree(t, root, 0o755, 0o644) })
	if _, fresh := mustCompile(t, Config{Mode: ModeCheck}, "main.ail"); len(fresh) != 0 {
		t.Fatalf("compiled %v again", fresh)
	}
	// Two new modules cannot be stored: one line, and the program still runs.
	writeFileForTest(t, "dep.ail", "module dep\nexport pure func value() -> int = 8\nexport pure func more() -> int = 9\n")
	var warnings bytes.Buffer
	result, err := runModuleWithCacheDependencies(t.Context(), Config{Mode: ModeCheck}, Source{Filename: "main.ail"}, cacheDependencies{newStore: NewCacheStore, stderr: &warnings})
	if err != nil || executePipelineMain(t, result) != "8" || strings.Count(warnings.String(), "CACHE_WRITE_FAILED") != 1 {
		t.Fatalf("err %v, warnings %q", err, warnings.String())
	}
}

func chmodTree(t *testing.T, root string, dirMode, fileMode os.FileMode) {
	t.Helper()
	_ = os.Chmod(root, 0o755)
	var dirs []string
	_ = filepath.WalkDir(root, func(path string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			_ = os.Chmod(path, 0o755)
			dirs = append(dirs, path)
			return nil
		}
		return os.Chmod(path, fileMode)
	})
	for i := len(dirs) - 1; i >= 0; i-- {
		if err := os.Chmod(dirs[i], dirMode); err != nil {
			t.Fatal(err)
		}
	}
}

// Many compiles at once, with somebody clearing and cleaning the cache under
// them: every one gets its own right answer and no warning.
func TestSharedCache_ConcurrentCompilesAndRemovals(t *testing.T) {
	userCache(t)
	inProject(t, map[string]string{
		"dep.ail": "module dep\nexport pure func value() -> int = 40\n",
		"a.ail":   "module a\nimport dep (value)\nexport pure func main() -> int = value() + 1\n",
		"b.ail":   "module b\nimport dep (value)\nexport pure func main() -> int = value() + 2\n",
	})
	stop := make(chan struct{})
	var removals, compiles sync.WaitGroup
	removals.Add(1)
	go func() {
		defer removals.Done()
		for i := 0; ; i++ {
			select {
			case <-stop:
				return
			default:
			}
			cs, err := NewCacheStore()
			if err != nil {
				t.Errorf("open: %v", err)
				return
			}
			cs.clean(allParts, 0, 0) // everything is too much
			cs.Close()
		}
	}()
	for worker := range 8 {
		compiles.Add(1)
		go func() {
			defer compiles.Done()
			root := []string{"a", "b"}[worker%2]
			for range 12 {
				var warnings bytes.Buffer
				result, err := runModuleWithCacheDependencies(t.Context(), Config{Mode: ModeCheck}, Source{Filename: root + ".ail"}, cacheDependencies{newStore: NewCacheStore, stderr: &warnings})
				if err != nil || warnings.Len() != 0 {
					t.Errorf("%s: %v %s", root, err, warnings.String())
					return
				}
				if result.Modules[root].Core == nil || result.Modules["dep"].Core == nil {
					t.Errorf("%s: incomplete result", root)
				}
			}
		}()
	}
	compiles.Wait()
	close(stop)
	removals.Wait()
}

// An entry that somebody replaces while it is read is read again: neither half
// of the old one nor a complaint about it.
func TestSharedCache_EntryReplacedDuringARead(t *testing.T) {
	cs := newArtifactTestStore(t)
	mustStoreArtifacts(t, cs, "main", "key", testCachedModule("main", 1))
	open, replaced := cs.artifactIO.open, false
	cs.artifactIO.open = func(path string) (artifactReadFile, error) {
		if filepath.Base(path) == artifactCoreTIName && !replaced {
			replaced = true
			other := laterRun(t, cs)
			other.clean(allParts, 0, 0)
			mustStoreArtifacts(t, other, "main", "key", testCachedModule("main", 1))
		}
		return open(path)
	}
	cm, err := cs.LoadArtifacts("main", "key")
	if err != nil || cachedLiteral(t, cm) != 1 || !replaced {
		t.Fatalf("replaced %v: %v", replaced, err)
	}
}
