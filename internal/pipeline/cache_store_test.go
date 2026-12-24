package pipeline

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/sunholo-data/ailang/internal/ast"
	"github.com/sunholo-data/ailang/internal/core"
	"github.com/sunholo-data/ailang/internal/iface"
	"github.com/sunholo-data/ailang/internal/types"
)

func TestCacheStore_RoundTrip(t *testing.T) {
	dir := t.TempDir()
	cs, err := NewCacheStore(dir)
	if err != nil {
		t.Fatalf("NewCacheStore: %v", err)
	}

	// Store an entry
	cs.Store("std/list", &CacheEntry{
		CacheKey:      "abc123",
		IfaceDigest:   "digest456",
		CompileTimeMs: 5,
		Timestamp:     time.Now(),
	})

	// Save to disk
	if err := cs.Save(); err != nil {
		t.Fatalf("Save: %v", err)
	}

	// Reload from disk
	cs2, err := NewCacheStore(dir)
	if err != nil {
		t.Fatalf("NewCacheStore reload: %v", err)
	}

	// Lookup with correct key
	entry, ok := cs2.Lookup("std/list", "abc123")
	if !ok {
		t.Fatal("expected cache hit for std/list")
	}
	if entry.IfaceDigest != "digest456" {
		t.Errorf("digest mismatch: got %s", entry.IfaceDigest)
	}

	// Lookup with wrong key = miss
	_, ok = cs2.Lookup("std/list", "wrong_key")
	if ok {
		t.Error("expected cache miss for wrong key")
	}

	// Lookup missing module = miss
	_, ok = cs2.Lookup("std/nonexistent", "abc123")
	if ok {
		t.Error("expected cache miss for missing module")
	}
}

func TestCacheStore_Clear(t *testing.T) {
	dir := t.TempDir()
	cs, err := NewCacheStore(dir)
	if err != nil {
		t.Fatalf("NewCacheStore: %v", err)
	}

	cs.Store("mod1", &CacheEntry{CacheKey: "k1", Timestamp: time.Now()})
	cs.Store("mod2", &CacheEntry{CacheKey: "k2", Timestamp: time.Now()})
	if err := cs.Save(); err != nil {
		t.Fatalf("Save: %v", err)
	}

	entries, _ := cs.Stats()
	if entries != 2 {
		t.Errorf("expected 2 entries, got %d", entries)
	}

	if err := cs.Clear(); err != nil {
		t.Fatalf("Clear: %v", err)
	}

	entries, _ = cs.Stats()
	if entries != 0 {
		t.Errorf("expected 0 entries after clear, got %d", entries)
	}
}

func TestCacheStore_ClearArtifacts(t *testing.T) {
	for _, tc := range []struct {
		name     string
		override bool
	}{
		{name: "default"},
		{name: "override", override: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			testRoot := t.TempDir()
			projectDir := filepath.Join(testRoot, "project")
			if tc.override {
				t.Setenv("AILANG_CACHE_DIR", filepath.Join(testRoot, "session-cache"))
			} else {
				t.Setenv("AILANG_CACHE_DIR", "")
			}

			cs, err := NewCacheStore(projectDir)
			if err != nil {
				t.Fatalf("NewCacheStore: %v", err)
			}
			seedClearArtifacts(t, cs)

			compileSentinel := filepath.Join(cs.dir, "keep.txt")
			if err := os.WriteFile(compileSentinel, []byte("keep compile sibling"), 0o644); err != nil {
				t.Fatal(err)
			}
			cacheParentSentinel := filepath.Join(filepath.Dir(cs.dir), "package-cache", "keep.txt")
			if err := os.MkdirAll(filepath.Dir(cacheParentSentinel), 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(cacheParentSentinel, []byte("keep cache sibling"), 0o644); err != nil {
				t.Fatal(err)
			}
			otherSessionSentinel := filepath.Join(testRoot, "other-session-cache", "compile", "modules", "keep.txt")
			if err := os.MkdirAll(filepath.Dir(otherSessionSentinel), 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(otherSessionSentinel, []byte("keep other session"), 0o644); err != nil {
				t.Fatal(err)
			}

			if err := cs.Clear(); err != nil {
				t.Fatalf("Clear: %v", err)
			}
			if _, err := os.Stat(filepath.Join(cs.dir, "modules")); !errors.Is(err, os.ErrNotExist) {
				t.Fatalf("modules subtree still exists or stat failed: %v", err)
			}
			for _, sentinel := range []string{compileSentinel, cacheParentSentinel, otherSessionSentinel} {
				if data, err := os.ReadFile(sentinel); err != nil || !strings.HasPrefix(string(data), "keep") {
					t.Errorf("sentinel %s was changed or removed: data=%q err=%v", sentinel, data, err)
				}
			}

			reopened, err := NewCacheStore(projectDir)
			if err != nil {
				t.Fatalf("reopen: %v", err)
			}
			if entries, _ := reopened.Stats(); entries != 0 {
				t.Fatalf("reopened cache has %d entries, want 0", entries)
			}
			if reopened.manifest.Version != cacheKeyVersion {
				t.Fatalf("manifest version = %q, want %q", reopened.manifest.Version, cacheKeyVersion)
			}
			if err := reopened.Clear(); err != nil {
				t.Fatalf("idempotent Clear: %v", err)
			}
		})
	}

	t.Run("remove failure", func(t *testing.T) {
		t.Setenv("AILANG_CACHE_DIR", filepath.Join(t.TempDir(), "cache"))
		cs, err := NewCacheStore(t.TempDir())
		if err != nil {
			t.Fatal(err)
		}
		seedClearArtifacts(t, cs)
		removeErr := errors.New("injected remove failure")
		cs.artifactIO.removeAll = func(string) error { return removeErr }
		err = cs.Clear()
		if !errors.Is(err, removeErr) || !strings.Contains(err.Error(), "remove compilation cache artifacts") {
			t.Fatalf("Clear error = %v, want contextual removal error", err)
		}
		if _, statErr := os.Stat(filepath.Join(cs.dir, "modules")); statErr != nil {
			t.Fatalf("failed removal unexpectedly removed modules: %v", statErr)
		}
	})

	t.Run("save failure", func(t *testing.T) {
		t.Setenv("AILANG_CACHE_DIR", filepath.Join(t.TempDir(), "cache"))
		cs, err := NewCacheStore(t.TempDir())
		if err != nil {
			t.Fatal(err)
		}
		seedClearArtifacts(t, cs)
		saveErr := errors.New("injected save failure")
		cs.writeManifest = func(string, []byte, os.FileMode) error { return saveErr }
		err = cs.Clear()
		if !errors.Is(err, saveErr) || !strings.Contains(err.Error(), "save empty compilation cache manifest") {
			t.Fatalf("Clear error = %v, want contextual save error", err)
		}
		// Ordering is load-bearing, not incidental: the manifest is what
		// authorises the artifacts, so a clear that cannot RECORD itself must
		// not have already destroyed them. Removing first would leave a saved
		// manifest still naming blobs that are gone. This arm pins Save before
		// removeAll; without it, swapping the two halves of Clear passes the
		// whole package.
		if _, statErr := os.Stat(filepath.Join(cs.dir, "modules")); statErr != nil {
			t.Fatalf("artifacts were removed despite the manifest save failing: %v", statErr)
		}
	})
}

func seedClearArtifacts(t *testing.T, cs *CacheStore) {
	t.Helper()
	cs.Store("valid/module", &CacheEntry{CacheKey: "valid-key", Timestamp: time.Now()})
	if err := cs.StoreArtifacts("valid/module", "valid-key", testCachedModule("valid/module", 42)); err != nil {
		t.Fatalf("StoreArtifacts: %v", err)
	}
	if err := cs.Save(); err != nil {
		t.Fatalf("Save: %v", err)
	}
	for path, data := range map[string]string{
		filepath.Join(cs.dir, "modules", "legacy__orphan", "core.gob"):          "legacy",
		filepath.Join(cs.dir, "modules", "partial__module", "iface.json"):       "partial",
		filepath.Join(cs.dir, "modules", "temp__module", ".artifacts-dead.tmp"): "temporary stamp",
	} {
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(data), 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

func TestCacheStore_CorruptedManifest(t *testing.T) {
	dir := t.TempDir()

	// Create corrupt manifest
	cacheDir := dir + "/.ailang/cache/compile"
	os.MkdirAll(cacheDir, 0755)
	os.WriteFile(cacheDir+"/manifest.json", []byte("not json"), 0644)

	// Should handle gracefully
	cs, err := NewCacheStore(dir)
	if err != nil {
		t.Fatalf("NewCacheStore should not fail on corrupt: %v", err)
	}

	entries, _ := cs.Stats()
	if entries != 0 {
		t.Errorf("expected 0 entries for fresh cache, got %d", entries)
	}
}

func TestCacheStore_Stats(t *testing.T) {
	dir := t.TempDir()
	cs, err := NewCacheStore(dir)
	if err != nil {
		t.Fatalf("NewCacheStore: %v", err)
	}

	cs.Store("mod1", &CacheEntry{CacheKey: "k1", CompileTimeMs: 10, Timestamp: time.Now()})
	cs.Store("mod2", &CacheEntry{CacheKey: "k2", CompileTimeMs: 20, Timestamp: time.Now()})

	entries, totalMs := cs.Stats()
	if entries != 2 {
		t.Errorf("expected 2 entries, got %d", entries)
	}
	if totalMs != 30 {
		t.Errorf("expected 30ms total, got %d", totalMs)
	}
}

// M-INCREMENTAL-TYPECHECK: Round-trip test for CachedModule serialization.

func TestCacheStore_ArtifactRoundTrip(t *testing.T) {
	tmpDir := t.TempDir()
	cs, err := NewCacheStore(tmpDir)
	if err != nil {
		t.Fatal(err)
	}

	cm := &CachedModule{
		Core: &core.Program{
			Decls: []core.CoreExpr{
				&core.Let{
					CoreNode: core.CoreNode{NodeID: 1, CoreSpan: ast.Pos{Line: 1, Column: 1}},
					Name:     "x",
					Value:    &core.Lit{CoreNode: core.CoreNode{NodeID: 2}, Kind: core.IntLit, Value: 42},
					Body: &core.App{
						CoreNode: core.CoreNode{NodeID: 3},
						Func:     &core.Var{CoreNode: core.CoreNode{NodeID: 4}, Name: "print"},
						Args:     []core.CoreExpr{&core.Var{CoreNode: core.CoreNode{NodeID: 5}, Name: "x"}},
					},
				},
				&core.Lambda{
					CoreNode: core.CoreNode{NodeID: 10},
					Params:   []string{"a", "b"},
					Body: &core.BinOp{
						CoreNode: core.CoreNode{NodeID: 11},
						Op:       "+",
						Left:     &core.Var{CoreNode: core.CoreNode{NodeID: 12}, Name: "a"},
						Right:    &core.Var{CoreNode: core.CoreNode{NodeID: 13}, Name: "b"},
					},
				},
			},
			Meta: map[string]*core.DeclMeta{
				"x":   {Name: "x", IsExport: true, IsPure: true},
				"add": {Name: "add", IsExport: true, IsPure: true},
			},
			Flags: core.ProgramFlags{Lowered: true},
		},
		CoreTI: types.CoreTypeInfo{
			1:  &types.TCon{Name: "int"},
			2:  &types.TCon{Name: "int"},
			3:  &types.TCon{Name: "()"},
			10: &types.TFunc2{Params: []types.Type{&types.TCon{Name: "int"}, &types.TCon{Name: "int"}}, Return: &types.TCon{Name: "int"}},
		},
		Iface: &iface.Iface{
			Module: "test/module",
			Schema: iface.SchemaVersion,
			Digest: "abc123",
			Exports: map[string]*iface.IfaceItem{
				"x": {
					IFC:    types.EmptyIFCSummary(),
					Name:   "x",
					Type:   &types.Scheme{Type: &types.TCon{Name: "int"}},
					Purity: true,
					Ref:    core.GlobalRef{Module: "test/module", Name: "x"},
				},
			},
			Constructors: map[string]*iface.ConstructorScheme{
				"Some": {
					TypeName:   "Option",
					CtorName:   "Some",
					FieldTypes: []types.Type{&types.TVar2{Name: "a", Kind: types.Star}},
					ResultType: &types.TApp{Constructor: &types.TCon{Name: "Option"}, Args: []types.Type{&types.TVar2{Name: "a", Kind: types.Star}}},
					Arity:      1,
				},
			},
			Types: map[string]*iface.TypeExport{
				"Option": {Name: "Option", Arity: 1},
			},
			TypeAliases: map[string]types.Type{
				"Point": &types.TRecord{
					Fields:   map[string]types.Type{"x": &types.TCon{Name: "float"}, "y": &types.TCon{Name: "float"}},
					TypeName: "Point",
				},
				// M-XMOD-ALIAS-POLY: a parameterized alias body.
				"Box": &types.TRecord{
					Fields: map[string]types.Type{"items": &types.TList{Element: &types.TVar2{Name: "a", Kind: types.Star}}},
				},
			},
			// M-XMOD-ALIAS-POLY: params for the parameterized alias must round-trip.
			AliasParams: map[string][]string{"Box": {"a"}},
		},
		Constructors: map[string]*ConstructorInfo{
			"Some": {
				TypeName:           "Option",
				CtorName:           "Some",
				Arity:              1,
				TypeParamCount:     1,
				TypeParamNames:     []string{"a"},
				InternalFieldTypes: []types.Type{&types.TVar2{Name: "a", Kind: types.Star}},
			},
		},
	}

	// Store
	if err := cs.StoreArtifacts("test/module", "round-trip-key", cm); err != nil {
		t.Fatalf("StoreArtifacts failed: %v", err)
	}

	// Load
	got, err := cs.LoadArtifacts("test/module", "round-trip-key")
	if err != nil {
		t.Fatalf("LoadArtifacts failed: %v", err)
	}

	// Verify core.Program
	if len(got.Core.Decls) != 2 {
		t.Errorf("Core.Decls count: got %d, want 2", len(got.Core.Decls))
	}
	if !got.Core.Flags.Lowered {
		t.Error("Core.Flags.Lowered should be true")
	}
	if let, ok := got.Core.Decls[0].(*core.Let); !ok {
		t.Errorf("Decl[0] type: got %T, want *core.Let", got.Core.Decls[0])
	} else if let.Name != "x" {
		t.Errorf("Decl[0].Name: got %q, want %q", let.Name, "x")
	} else if let.ID() != 1 {
		t.Errorf("Decl[0].ID: got %d, want 1", let.ID())
	}

	// Verify Meta
	if got.Core.Meta == nil || got.Core.Meta["x"] == nil {
		t.Fatal("Core.Meta missing 'x'")
	}
	if !got.Core.Meta["x"].IsExport {
		t.Error("Meta['x'].IsExport should be true")
	}

	// Verify CoreTypeInfo
	if len(got.CoreTI) != 4 {
		t.Errorf("CoreTI count: got %d, want 4", len(got.CoreTI))
	}
	if ti, ok := got.CoreTI[1]; !ok || !ti.Equals(&types.TCon{Name: "int"}) {
		t.Errorf("CoreTI[1] mismatch")
	}

	// Verify Iface
	if got.Iface.Module != "test/module" {
		t.Errorf("Iface.Module: got %q, want %q", got.Iface.Module, "test/module")
	}
	if got.Iface.Digest != "abc123" {
		t.Errorf("Iface.Digest: got %q", got.Iface.Digest)
	}
	if some := got.Iface.Constructors["Some"]; some == nil {
		t.Error("Iface.Constructors missing 'Some'")
	} else if some.Arity != 1 {
		t.Errorf("Constructor Some.Arity: got %d, want 1", some.Arity)
	}
	if pt, ok := got.Iface.TypeAliases["Point"]; !ok {
		t.Error("Iface.TypeAliases missing 'Point'")
	} else if rec, ok := pt.(*types.TRecord); !ok {
		t.Errorf("TypeAlias Point: got %T, want *types.TRecord", pt)
	} else if rec.TypeName != "Point" {
		t.Errorf("TypeAlias Point.TypeName: got %q", rec.TypeName)
	}
	// M-XMOD-ALIAS-POLY: AliasParams must round-trip through the JSON cache.
	if params, ok := got.Iface.AliasParams["Box"]; !ok {
		t.Error("Iface.AliasParams missing 'Box'")
	} else if len(params) != 1 || params[0] != "a" {
		t.Errorf("AliasParams[Box]: got %v, want [a]", params)
	}

	// Verify Constructors
	if some := got.Constructors["Some"]; some == nil {
		t.Error("Constructors missing 'Some'")
	} else if some.TypeParamCount != 1 {
		t.Errorf("Some.TypeParamCount: got %d, want 1", some.TypeParamCount)
	}
}

func TestCacheStore_ArtifactRoundTrip_DiverseExprTypes(t *testing.T) {
	tmpDir := t.TempDir()
	cs, err := NewCacheStore(tmpDir)
	if err != nil {
		t.Fatal(err)
	}

	cm := &CachedModule{
		Core: &core.Program{
			Decls: []core.CoreExpr{
				&core.Match{
					CoreNode:  core.CoreNode{NodeID: 100},
					Scrutinee: &core.Var{CoreNode: core.CoreNode{NodeID: 101}, Name: "x"},
					Arms: []core.MatchArm{
						{
							Pattern: &core.ConstructorPattern{Name: "Some", Args: []core.CorePattern{&core.VarPattern{Name: "v"}}},
							Body:    &core.Var{CoreNode: core.CoreNode{NodeID: 102}, Name: "v"},
						},
						{
							Pattern: &core.WildcardPattern{},
							Body:    &core.Lit{CoreNode: core.CoreNode{NodeID: 103}, Kind: core.IntLit, Value: 0},
						},
					},
					Exhaustive: true,
				},
				&core.Record{
					CoreNode: core.CoreNode{NodeID: 200},
					Fields: map[string]core.CoreExpr{
						"x": &core.Lit{CoreNode: core.CoreNode{NodeID: 201}, Kind: core.FloatLit, Value: 1.5},
					},
				},
				&core.If{
					CoreNode: core.CoreNode{NodeID: 300},
					Cond:     &core.Lit{CoreNode: core.CoreNode{NodeID: 301}, Kind: core.BoolLit, Value: true},
					Then:     &core.Lit{CoreNode: core.CoreNode{NodeID: 302}, Kind: core.StringLit, Value: "yes"},
					Else:     &core.Lit{CoreNode: core.CoreNode{NodeID: 303}, Kind: core.StringLit, Value: "no"},
				},
				&core.VarGlobal{
					CoreNode: core.CoreNode{NodeID: 500},
					Ref:      core.GlobalRef{Module: "std/list", Name: "map"},
				},
				&core.Intrinsic{
					CoreNode: core.CoreNode{NodeID: 600},
					Op:       core.OpAdd,
					Args: []core.CoreExpr{
						&core.Var{CoreNode: core.CoreNode{NodeID: 601}, Name: "a"},
						&core.Var{CoreNode: core.CoreNode{NodeID: 602}, Name: "b"},
					},
				},
				&core.DictRef{
					CoreNode:  core.CoreNode{NodeID: 700},
					ClassName: "Num",
					TypeName:  "Int",
				},
			},
			Meta:  map[string]*core.DeclMeta{},
			Flags: core.ProgramFlags{},
		},
		CoreTI:       types.CoreTypeInfo{100: &types.TCon{Name: "int"}},
		Iface:        &iface.Iface{Module: "test/diverse", Schema: iface.SchemaVersion, Exports: map[string]*iface.IfaceItem{}, Constructors: map[string]*iface.ConstructorScheme{}, Types: map[string]*iface.TypeExport{}, TypeAliases: map[string]types.Type{}},
		Constructors: map[string]*ConstructorInfo{},
	}

	if err := cs.StoreArtifacts("test/diverse", "diverse-key", cm); err != nil {
		t.Fatalf("StoreArtifacts failed: %v", err)
	}

	got, err := cs.LoadArtifacts("test/diverse", "diverse-key")
	if err != nil {
		t.Fatalf("LoadArtifacts failed: %v", err)
	}

	if len(got.Core.Decls) != 6 {
		t.Fatalf("Core.Decls count: got %d, want 6", len(got.Core.Decls))
	}

	// Verify Match
	if m, ok := got.Core.Decls[0].(*core.Match); !ok {
		t.Errorf("Decl[0]: got %T, want *core.Match", got.Core.Decls[0])
	} else if !m.Exhaustive || len(m.Arms) != 2 {
		t.Errorf("Match: exhaustive=%v, arms=%d", m.Exhaustive, len(m.Arms))
	}

	// Verify VarGlobal
	if vg, ok := got.Core.Decls[3].(*core.VarGlobal); !ok {
		t.Errorf("Decl[3]: got %T, want *core.VarGlobal", got.Core.Decls[3])
	} else if vg.Ref.Module != "std/list" {
		t.Errorf("VarGlobal.Ref.Module: got %q", vg.Ref.Module)
	}

	// Verify DictRef
	if dr, ok := got.Core.Decls[5].(*core.DictRef); !ok {
		t.Errorf("Decl[5]: got %T, want *core.DictRef", got.Core.Decls[5])
	} else if dr.ClassName != "Num" {
		t.Errorf("DictRef.ClassName: got %q", dr.ClassName)
	}
}

// TestNewCacheStore_HonorsEnvOverride covers M-MOTOKO-PARALLEL-EXECUTION-
// ISOLATION (v0.18.2) M2a — when AILANG_CACHE_DIR is set, NewCacheStore
// uses the override instead of <projectDir>/.ailang/cache. This lets
// orchestrators (e.g. the motoko adapter) give parallel sessions
// isolated cache dirs without copying source trees.
func TestNewCacheStore_HonorsEnvOverride(t *testing.T) {
	override := t.TempDir()
	projectDir := t.TempDir() // Should be ignored when env is set.

	t.Setenv("AILANG_CACHE_DIR", override)

	cs, err := NewCacheStore(projectDir)
	if err != nil {
		t.Fatalf("NewCacheStore: %v", err)
	}

	// Cache must live under the override path, not under projectDir.
	cs.Store("std/test", &CacheEntry{
		CacheKey:      "k1",
		IfaceDigest:   "d1",
		CompileTimeMs: 1,
		Timestamp:     time.Now(),
	})
	if err := cs.Save(); err != nil {
		t.Fatalf("Save: %v", err)
	}

	// Manifest must exist in the override dir, NOT projectDir.
	if _, err := os.Stat(override + "/compile/manifest.json"); err != nil {
		t.Errorf("manifest not found in override dir: %v", err)
	}
	if _, err := os.Stat(projectDir + "/.ailang/cache/compile/manifest.json"); err == nil {
		t.Error("manifest UNEXPECTEDLY created in projectDir; should be in override only")
	}
}

// TestNewCacheStore_EmptyEnvFallsBackToProjectDir verifies that an EMPTY
// AILANG_CACHE_DIR is treated as unset (back-compat: operators with stale
// env from a previous session must not break).
func TestNewCacheStore_EmptyEnvFallsBackToProjectDir(t *testing.T) {
	projectDir := t.TempDir()
	t.Setenv("AILANG_CACHE_DIR", "")

	cs, err := NewCacheStore(projectDir)
	if err != nil {
		t.Fatalf("NewCacheStore: %v", err)
	}
	cs.Store("std/test", &CacheEntry{
		CacheKey:      "k1",
		IfaceDigest:   "d1",
		CompileTimeMs: 1,
		Timestamp:     time.Now(),
	})
	if err := cs.Save(); err != nil {
		t.Fatalf("Save: %v", err)
	}

	// Manifest in projectDir (default behavior).
	if _, err := os.Stat(projectDir + "/.ailang/cache/compile/manifest.json"); err != nil {
		t.Errorf("expected default-path manifest, got: %v", err)
	}
}

// The manifest is read on every start. It says which artifacts are valid; the
// interfaces are in the artifacts, and a copy here was most of the file.
// Replacing it leaves no temporary file and keeps the old one if that fails.
func TestManifestIsSmallAndReplacedWhole(t *testing.T) {
	t.Setenv("AILANG_CACHE_DIR", "")
	root := t.TempDir()
	src := filepath.Join(root, "m.ail")
	if err := os.WriteFile(src, []byte("module m\nexport func f(x: int) -> int = x + 1\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	for range 2 { // write it, then replace it
		if res, err := Run(Config{Mode: ModeCheck, RelaxModules: true}, Source{Filename: src}); err != nil || len(res.Errors) > 0 {
			t.Fatal(err, res.Errors)
		}
	}
	dir := filepath.Join(root, ".ailang", "cache", "compile")
	data, err := os.ReadFile(filepath.Join(dir, "manifest.json"))
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(data), "iface_json") {
		t.Errorf("the manifest holds interfaces:\n%s", data)
	}
	if left, _ := filepath.Glob(filepath.Join(dir, "*.tmp")); len(left) != 0 {
		t.Errorf("temporary files left: %v", left)
	}

	path := filepath.Join(t.TempDir(), "manifest.json")
	if err := replaceFile(path, []byte("old"), 0o644); err != nil {
		t.Fatal(err)
	}
	before := statOpen(t, path)
	if err := replaceFile(path, []byte("new"), 0o644); err != nil {
		t.Fatal(err)
	}
	if os.SameFile(before, statOpen(t, path)) {
		t.Error("the file was written in place: a reader could see half of it")
	}
	if err := replaceFile(filepath.Join(path, "below-a-file"), nil, 0o644); err == nil {
		t.Error("no error for a path that cannot be written")
	}
}

// statOpen stats a file through a handle. On Windows, os.Stat leaves the file's
// identity to os.SameFile, which would look at whatever has the path by then.
func statOpen(t *testing.T, path string) os.FileInfo {
	t.Helper()
	f, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil {
		t.Fatal(err)
	}
	return info
}
