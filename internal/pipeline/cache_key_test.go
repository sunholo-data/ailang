package pipeline

import (
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

func TestModuleCacheKey_Deterministic(t *testing.T) {
	key1 := ModuleCacheKey("v0.9.3", "let x = 1", map[string]string{"std/list": "abc123"})
	key2 := ModuleCacheKey("v0.9.3", "let x = 1", map[string]string{"std/list": "abc123"})
	if key1 != key2 {
		t.Errorf("same inputs produced different keys: %s != %s", key1, key2)
	}
}

func TestModuleCacheKey_DifferentSource(t *testing.T) {
	key1 := ModuleCacheKey("v0.9.3", "let x = 1", map[string]string{})
	key2 := ModuleCacheKey("v0.9.3", "let x = 2", map[string]string{})
	if key1 == key2 {
		t.Errorf("different sources produced same key")
	}
}

func TestModuleCacheKey_DifferentVersion(t *testing.T) {
	key1 := ModuleCacheKey("v0.9.3", "let x = 1", map[string]string{})
	key2 := ModuleCacheKey("v0.9.4", "let x = 1", map[string]string{})
	if key1 == key2 {
		t.Errorf("different versions produced same key")
	}
}

func TestModuleCacheKey_DifferentDep(t *testing.T) {
	key1 := ModuleCacheKey("v0.9.3", "let x = 1", map[string]string{"std/list": "abc123"})
	key2 := ModuleCacheKey("v0.9.3", "let x = 1", map[string]string{"std/list": "def456"})
	if key1 == key2 {
		t.Errorf("different dep digests produced same key")
	}
}

func TestModuleCacheKey_DepOrderIndependent(t *testing.T) {
	key1 := ModuleCacheKey("v0.9.3", "let x = 1", map[string]string{
		"std/list":   "aaa",
		"std/option": "bbb",
	})
	key2 := ModuleCacheKey("v0.9.3", "let x = 1", map[string]string{
		"std/option": "bbb",
		"std/list":   "aaa",
	})
	if key1 != key2 {
		t.Errorf("different dep ordering produced different keys: %s != %s", key1, key2)
	}
}

// TestModuleCacheKey_CommitChange verifies that changing the compiler-identity
// component (e.g. the build commit) invalidates the cache key.
//
// Regression test for M-POLY-ORD M1: callers used to pass the format constant
// "v1" as compilerVersion, so rebuilding ailang did not invalidate cache.
// Now pipeline_module.go threads internal/version.Commit here.
func TestModuleCacheKey_CommitChange(t *testing.T) {
	src := "let max = \\x.\\y. if x > y then x else y"
	deps := map[string]string{"std/list": "abc123"}

	keyOldCommit := ModuleCacheKey("commit-aaaaaa", src, deps)
	keyNewCommit := ModuleCacheKey("commit-bbbbbb", src, deps)

	if keyOldCommit == keyNewCommit {
		t.Errorf("changing compiler commit must invalidate cache key: got %s == %s",
			keyOldCommit, keyNewCommit)
	}

	// And the same commit should be stable.
	keyOldCommit2 := ModuleCacheKey("commit-aaaaaa", src, deps)
	if keyOldCommit != keyOldCommit2 {
		t.Errorf("same commit should produce same key: got %s != %s",
			keyOldCommit, keyOldCommit2)
	}
}

func TestModuleCacheKey_NoDeps(t *testing.T) {
	key := ModuleCacheKey("v0.9.3", "let x = 1", nil)
	if key == "" {
		t.Errorf("empty key for nil deps")
	}
	key2 := ModuleCacheKey("v0.9.3", "let x = 1", map[string]string{})
	if key != key2 {
		t.Errorf("nil deps and empty deps produced different keys")
	}
}

// A --release compile erases Debug calls, so it must never share a cache key
// with a normal compile of the same source (measured 2026-09-11: a release
// run poisoned the cache and every later normal run lost all Debug output).
func TestCompilerIdentity_ReleaseModeChangesKey(t *testing.T) {
	src := "module m\nexport func f() -> int = 1\n"
	normal := ModuleCacheKey(compilerIdentity("abc", "", Config{}), src, nil)
	release := ModuleCacheKey(compilerIdentity("abc", "", Config{ReleaseMode: true}), src, nil)
	if normal == release {
		t.Fatal("release and normal compiles share a cache key")
	}
	if compilerIdentity("abc", "", Config{}) != "abc" {
		t.Errorf("normal mode must leave the commit identity untouched (existing keys stay valid)")
	}
}

// TestCompilerIdentity_DirtyFingerprint: two builds of one commit with
// different fingerprints must not share cache keys (#1275); a clean build
// (no fingerprint) keeps the bare commit identity and so its hit rate.
func TestCompilerIdentity_DirtyFingerprint(t *testing.T) {
	a := compilerIdentity("abc", "100-1", Config{})
	b := compilerIdentity("abc", "100-2", Config{})
	if a == b {
		t.Fatalf("different builds of one commit share identity %q", a)
	}
	if got := compilerIdentity("abc", "", Config{}); got != "abc" {
		t.Errorf("clean identity = %q, want the bare commit", got)
	}
	if rel := compilerIdentity("abc", "100-1", Config{ReleaseMode: true}); rel == a {
		t.Errorf("release mode must still separate the key: %q", rel)
	}
}

// TST-STARTUP-04: every Config field either changes the cache key or is listed
// here with the reason why it need not. A new field fails until it is decided.
func TestConfigFieldsAreInTheCacheKey(t *testing.T) {
	const (
		reports = "changes only what is printed or recorded"
		always  = "acts before the cache is read, on every run"
		repl    = "passed in by the REPL and tests"
		noCache = "such a run does not use the cache (TestSharedCache_RunsThatDoNotCache)"
	)
	notInKey := map[string]string{
		"SkipTestRowValidation": "in the key as $test-bodies, for a root with tests (moduleKeyInputs)",
		"StrictSyntaxMode":      always, "RelaxModules": always,
		"Mode": "both modes compile alike", "JSON": reports, "Compact": reports,
		"DumpCore": reports, "DumpCoreLowered": reports, "DumpTyped": reports, "TraceDefaulting": reports,
		"DryLink": reports, "LedgerHook": reports, "DebugCompile": reports,
		"DebugTypesNode":  reports,
		"RequireLowering": "matters only with ExperimentalBinopShim (below)",
		"FailOnShim":      "matters only with ExperimentalBinopShim (below)",
		"NoCache":         "turns the cache off",
		"DebugTypes":      noCache, "TrackInstantiations": noCache, "TypeEnv": noCache, "InstEnv": noCache,
		"DictReg": repl, "Instances": repl, "EvalEnv": repl, "GlobalResolver": repl,
		"PackageDir": "selects files, whose content is in the key", "BaseDir": "selects files, whose content is in the key", "TransientRoot": "the root is not cached",
		"pkg": "set by the pipeline from ailang.toml",
	}
	plain := compilerIdentity("abc", "", Config{})
	typ := reflect.TypeFor[Config]()
	for i := range typ.NumField() {
		name := typ.Field(i).Name
		_, listed := notInKey[name]
		inKey := false
		if typ.Field(i).Type.Kind() == reflect.Bool {
			var cfg Config
			reflect.ValueOf(&cfg).Elem().Field(i).SetBool(true)
			inKey = compilerIdentity("abc", "", cfg) != plain
		}
		if inKey == listed {
			t.Errorf("Config.%s: in the cache key %v, listed as not needing it %v. If it changes the compiled code, add it to compilerIdentity; if not, list it with the reason", name, inKey, listed)
		}
	}
	seen := map[string]Config{}
	for _, cfg := range []Config{
		{}, {ReleaseMode: true}, {DisableMonomorphization: true}, {DisableVarResolution: true},
		{ExperimentalBinopShim: true}, {ExperimentalBinopShim: true, FailOnShim: true},
		{ExperimentalBinopShim: true, FailOnShim: true, RequireLowering: true},
	} {
		id := compilerIdentity("abc", "", cfg)
		if other, dup := seen[id]; dup {
			t.Errorf("%+v and %+v share the identity %q", cfg, other, id)
		}
		seen[id] = cfg
	}
}

// --no-mono used to be ignored when a normal run had filled the cache, and the
// other way round.
func TestNoMonoIsKeptApartInTheCache(t *testing.T) {
	t.Setenv("AILANG_CACHE_DIR", t.TempDir())
	src := filepath.Join(t.TempDir(), "m.ail")
	code := "module m\nexport func f(k: int) -> int { let g = \\x. k; g(0) + g(\"a\") }\n" // g is specialized at each call
	if err := os.WriteFile(src, []byte(code), 0o600); err != nil {
		t.Fatal(err)
	}
	compiled := func(cfg Config) string {
		t.Helper()
		cfg.Mode, cfg.RelaxModules = ModeCheck, true
		res, err := Run(cfg, Source{Filename: src})
		if err != nil || len(res.Errors) > 0 {
			t.Fatal(err, res.Errors)
		}
		return fmt.Sprint(res.Modules[res.RootModuleKey].Core.Decls)
	}
	mono, noMono := compiled(Config{NoCache: true}), compiled(Config{NoCache: true, DisableMonomorphization: true})
	if mono == noMono {
		t.Fatalf("the program compiles to %s either way: it shows nothing", mono)
	}
	for range 2 { // cold, then warm
		if got := compiled(Config{}); got != mono {
			t.Errorf("default: %s, want %s", got, mono)
		}
		if got := compiled(Config{DisableMonomorphization: true}); got != noMono {
			t.Errorf("--no-mono: %s, want %s", got, noMono)
		}
	}
}
