package pipeline

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/sunholo-data/ailang/internal/ast"
	"github.com/sunholo-data/ailang/internal/core"
	"github.com/sunholo-data/ailang/internal/iface"
	"github.com/sunholo-data/ailang/internal/types"
)

// Clear removes the entries of every format and what older versions left under
// the same root, and nothing else.
func TestCacheStore_Clear(t *testing.T) {
	seed := func(t *testing.T) (*CacheStore, string) {
		root := t.TempDir()
		cs, err := openCacheStore(root, false)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(cs.Close)
		mustStoreArtifacts(t, cs, "valid/module", "valid-key", testCachedModule("valid/module", 42))
		for path, data := range map[string]string{
			"compile/v9/0ldkey/core.gob":         "another format",
			"compile/manifest.json":              "v21",
			"compile/modules/legacy/core.gob":    "v21",
			"compile/keep.txt":                   "keep",
			"prompts/v0.1/full.md":               "keep",
			"other-session/compile/v9/x/keep.md": "keep",
		} {
			path = filepath.Join(root, filepath.FromSlash(path))
			if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
				t.Fatal(err)
			}
			mustWriteArtifactTest(t, path, []byte(data))
		}
		return cs, root
	}

	t.Run("removes only the cache", func(t *testing.T) {
		cs, root := seed(t)
		if got := cs.Stats(); got.Entries != 2 || got.Bytes == 0 {
			t.Fatalf("Stats before = %+v, want 2 entries", got)
		}
		for range 2 { // the second Clear finds nothing and succeeds
			if err := cs.Clear(); err != nil {
				t.Fatalf("Clear: %v", err)
			}
		}
		if got := cs.Stats(); got.Entries != 0 {
			t.Fatalf("Stats after = %+v", got)
		}
		var left []string
		_ = filepath.WalkDir(root, func(path string, d os.DirEntry, err error) error {
			if err == nil && !d.IsDir() {
				rel, _ := filepath.Rel(root, path)
				left = append(left, filepath.ToSlash(rel))
			}
			return err
		})
		if want := []string{"compile/keep.txt", "other-session/compile/v9/x/keep.md", "prompts/v0.1/full.md"}; !slices.Equal(left, want) {
			t.Fatalf("Clear left %v, want %v", left, want)
		}
		mustStoreArtifacts(t, cs, "valid/module", "valid-key", testCachedModule("valid/module", 42)) // still usable
	})

	t.Run("a failed removal is reported", func(t *testing.T) {
		cs, _ := seed(t)
		removeErr := errors.New("injected remove failure")
		cs.artifactIO.removeAll = func(string) error { return removeErr }
		if err := cs.Clear(); !errors.Is(err, removeErr) || !strings.Contains(err.Error(), "remove compilation cache artifacts") {
			t.Fatalf("Clear error = %v, want contextual removal error", err)
		}
	})
}

// M-INCREMENTAL-TYPECHECK: Round-trip test for CachedModule serialization.

func TestCacheStore_ArtifactRoundTrip(t *testing.T) {
	cs := newArtifactTestStore(t)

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
	cs := newArtifactTestStore(t)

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
