package pipeline

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/sunholo-data/ailang/internal/elaborate"
	"github.com/sunholo-data/ailang/internal/types"
)

func mapKeyWarnings(ws []elaborate.Warning) []*MapKeyWarning {
	var out []*MapKeyWarning
	for _, w := range ws {
		if mw, ok := w.(*MapKeyWarning); ok {
			out = append(out, mw)
		}
	}
	return out
}

func checkMapKeyModule(t *testing.T, name, src string) []*MapKeyWarning {
	t.Helper()
	if err := os.WriteFile(name+".ail", []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	res, err := runModuleWithCacheDependencies(t.Context(), Config{Mode: ModeCheck}, Source{Filename: name + ".ail"}, productionCacheDependencies())
	if err != nil {
		t.Fatalf("%s: TC_MAP_KEY_001 must be non-blocking, got error: %v", name, err)
	}
	return mapKeyWarnings(res.Warnings)
}

func TestFindInvalidMapKeyPart(t *testing.T) {
	fnType := &types.TFunc2{Params: []types.Type{types.TInt}, Return: types.TInt}
	adtDefs := map[string][]*ConstructorInfo{
		"SafeADT": {
			{TypeName: "SafeADT", CtorName: "Leaf", InternalFieldTypes: []types.Type{types.TInt}},
			{TypeName: "SafeADT", CtorName: "Node", InternalFieldTypes: []types.Type{&types.TCon{Name: "SafeADT"}, &types.TCon{Name: "SafeADT"}}},
		},
		"BadADT": {
			{TypeName: "BadADT", CtorName: "Wrap", InternalFieldTypes: []types.Type{fnType}},
		},
		"BadRecADT": {
			{TypeName: "BadRecADT", CtorName: "End"},
			{TypeName: "BadRecADT", CtorName: "Step", InternalFieldTypes: []types.Type{&types.TList{Element: types.TInt}, &types.TCon{Name: "BadRecADT"}}},
		},
		"Box": {
			{TypeName: "Box", CtorName: "Box", TypeParamNames: []string{"a"}, InternalFieldTypes: []types.Type{&types.TVar2{Name: "a"}}},
		},
	}

	valid := []struct {
		name string
		typ  types.Type
	}{
		{"int", types.TInt},
		{"string", types.TString},
		{"bool", types.TBool},
		{"float", types.TFloat},
		{"unit", types.TUnit},
		{"tuple", &types.TTuple{Elements: []types.Type{types.TInt, types.TString, types.TUnit}}},
		{"anon record", &types.TRecord{Fields: map[string]types.Type{"name": types.TString, "id": types.TInt}}},
		{"open record valid", &types.TRecordOpen{Fields: map[string]types.Type{"id": types.TInt}}},
		{"recursive valid ADT", &types.TCon{Name: "SafeADT"}},
		{"Option[int]", &types.TApp{Constructor: &types.TCon{Name: "Option", Module: "std/option"}, Args: []types.Type{types.TInt}}},
		{"Result[string, int]", &types.TApp{Constructor: &types.TCon{Name: "Result", Module: "std/result"}, Args: []types.Type{types.TString, types.TInt}}},
		{"Box[int]", &types.TApp{Constructor: &types.TCon{Name: "Box"}, Args: []types.Type{types.TInt}}},
		{"poly TVar", &types.TVar{Name: "k"}},
		{"poly TVar2", &types.TVar2{Name: "k"}},
		{"unknown external ADT", &types.TCon{Name: "ExternalOpaque", Module: "other/mod"}},
	}
	for _, tc := range valid {
		if !isSupportedMapKeyType(tc.typ, adtDefs) {
			t.Errorf("valid key %s (%s) falsely rejected", tc.name, tc.typ)
		}
	}

	invalid := []struct {
		name     string
		typ      types.Type
		wantKind string
	}{
		{"function", fnType, "function"},
		{"list", &types.TList{Element: types.TInt}, "list"},
		{"array", &types.TArray{Element: types.TInt}, "array"},
		{"map", &types.TMap{Key: types.TString, Value: types.TInt}, "map"},
		{"bytes", types.TBytes, "bytes"},
		{"Set[int]", &types.TApp{Constructor: &types.TCon{Name: "Set", Module: "std/set"}, Args: []types.Type{types.TInt}}, "map"},
		{"tuple with fn", &types.TTuple{Elements: []types.Type{types.TString, fnType}}, "function"},
		{"record with list", &types.TRecord{Fields: map[string]types.Type{"xs": &types.TList{Element: types.TInt}}}, "list"},
		{"Option[fn]", &types.TApp{Constructor: &types.TCon{Name: "Option", Module: "std/option"}, Args: []types.Type{fnType}}, "function"},
		{"Result[[int], string]", &types.TApp{Constructor: &types.TCon{Name: "Result", Module: "std/result"}, Args: []types.Type{&types.TList{Element: types.TInt}, types.TString}}, "list"},
		{"local ADT with fn", &types.TCon{Name: "BadADT"}, "function"},
		{"recursive ADT with list", &types.TCon{Name: "BadRecADT"}, "list"},
		{"Box[fn]", &types.TApp{Constructor: &types.TCon{Name: "Box"}, Args: []types.Type{fnType}}, "function"},
	}
	for _, tc := range invalid {
		_, kind, bad := findInvalidMapKeyPart(tc.typ, adtDefs, nil, 0)
		if !bad || kind != tc.wantKind {
			t.Errorf("invalid key %s (%s): got bad=%v kind=%q, want bad=true kind=%q", tc.name, tc.typ, bad, kind, tc.wantKind)
		}
	}
}

func TestMapKeyWarning_Pipeline(t *testing.T) {
	root := t.TempDir()
	t.Chdir(root)
	t.Setenv("AILANG_CACHE_DIR", filepath.Join(root, "cache"))

	cases := []struct {
		name     string
		body     string
		want     int
		wantKind string
	}{
		{
			name: "map_nested_box_fn",
			body: "import std/map (fromList, size)\n" +
				"type Box[a] = Box(a)\n" +
				"export pure func f() -> int = size(fromList([(Box(Box(\\x. x + 1)), 1)]))\n",
			want:     1,
			wantKind: "function",
		},
		{
			name: "set_nested_box_fn",
			body: "import std/set (fromList, size)\n" +
				"type Box[a] = Box(a)\n" +
				"export pure func f() -> int = size(fromList([Box(Box(\\x. x + 1))]))\n",
			want:     1,
			wantKind: "function",
		},
		{
			name: "valid_nested_box",
			body: "import std/set (fromList, size)\n" +
				"type Box[a] = Box(a)\n" +
				"export pure func f() -> int = size(fromList([Box(Box(1))]))\n",
			want: 0,
		},
		{
			name: "map_fn_key",
			body: "import std/map as M\n" +
				"export pure func f() -> Map[int -> int, string] =\n" +
				"  M.insert(M.empty(), \\x. x + 1, \"inc\")\n",
			want:     1,
			wantKind: "function",
		},
		{
			name: "map_list_key",
			body: "import std/map as M\n" +
				"export pure func f() -> Map[[int], string] =\n" +
				"  M.insert(M.empty(), [1, 2], \"pair\")\n",
			want:     1,
			wantKind: "list",
		},
		{
			name: "set_fn_key",
			body: "import std/set as S\n" +
				"import std/set (Set)\n" +
				"export pure func f() -> Set[int -> int] =\n" +
				"  S.insert(S.empty(), \\x. x + 1)\n",
			want:     1,
			wantKind: "function",
		},
		{
			name: "set_list_key",
			body: "import std/set as S\n" +
				"import std/set (Set)\n" +
				"export pure func f() -> Set[[int]] =\n" +
				"  S.insert(S.empty(), [1, 2])\n",
			want:     1,
			wantKind: "list",
		},
		{
			name: "groupby_fn_key",
			body: "import std/list as L\n" +
				"export pure func f(xs: [int]) -> Map[int -> int, [int]] =\n" +
				"  L.groupBy(\\x. \\y. x + y, xs)\n",
			want:     1,
			wantKind: "function",
		},
		{
			name: "map_nested_tuple_fn",
			body: "import std/map as M\n" +
				"export pure func f() -> Map[(string, int -> int), int] =\n" +
				"  M.insert(M.empty(), (\"k\", \\x. x), 1)\n",
			want:     1,
			wantKind: "function",
		},
		{
			name: "map_nested_record_fn",
			body: "import std/map as M\n" +
				"export pure func f() -> Map[{ f: int -> int }, int] =\n" +
				"  M.insert(M.empty(), { f: \\x. x }, 1)\n",
			want:     1,
			wantKind: "function",
		},
		{
			name: "map_empty_annotated_fn",
			body: "import std/map as M\n" +
				"export pure func f() -> Map[int -> int, string] = M.empty()\n",
			want:     1,
			wantKind: "function",
		},
		{
			name: "valid_unit_key",
			body: "import std/map as M\n" +
				"export pure func f() -> Map[(), int] = M.insert(M.empty(), (), 1)\n",
			want: 0,
		},
		{
			name: "valid_record_and_adt_keys",
			body: "import std/map as M\n" +
				"type Tag = A | B\n" +
				"export pure func f() -> int {\n" +
				"  let m1 = M.insert(M.empty(), { name: \"a\", id: 1 }, 10);\n" +
				"  let m2 = M.insert(M.empty(), A, 20);\n" +
				"  let m3 = M.insert(M.empty(), (1, \"x\", true), 30);\n" +
				"  M.size(m1) + M.size(m2) + M.size(m3)\n" +
				"}\n",
			want: 0,
		},
		{
			name: "valid_primitives",
			body: "import std/map as M\n" +
				"export pure func f() -> int {\n" +
				"  let mi = M.insert(M.empty(), 1, \"a\");\n" +
				"  let ms = M.insert(M.empty(), \"k\", 2);\n" +
				"  let mb = M.insert(M.empty(), true, 3);\n" +
				"  let mf = M.insert(M.empty(), 1.5, 4);\n" +
				"  M.size(mi) + M.size(ms) + M.size(mb) + M.size(mf)\n" +
				"}\n",
			want: 0,
		},
		{
			name: "valid_polymorphic_wrapper",
			body: "import std/map as M\n" +
				"export pure func put[k, v](m: Map[k, v], key: k, val: v) -> Map[k, v] =\n" +
				"  M.insert(m, key, val)\n",
			want: 0,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			src := "module " + tc.name + "\n" + tc.body
			for _, pass := range []string{"cold", "warm"} {
				ws := checkMapKeyModule(t, tc.name, src)
				if len(ws) != tc.want {
					t.Fatalf("%s run: got %d TC_MAP_KEY_001 warnings, want %d: %v", pass, len(ws), tc.want, ws)
				}
				if tc.want > 0 {
					w := ws[0]
					if w.Code() != CodeMapKey {
						t.Errorf("Code() = %q, want %q", w.Code(), CodeMapKey)
					}
					if tc.wantKind != "" && w.LeafKind != tc.wantKind {
						t.Errorf("LeafKind = %q, want %q (msg=%q)", w.LeafKind, tc.wantKind, w.Message())
					}
					if !strings.Contains(w.String(), CodeMapKey) {
						t.Errorf("String() missing %s: %q", CodeMapKey, w.String())
					}
				}
			}
		})
	}
}

func TestMapKeyWarning_RunnableFixtureZeroWarnings(t *testing.T) {
	// Ensure existing structured-key example emits zero TC_MAP_KEY_001 warnings.
	fixture, err := filepath.Abs(filepath.Join("..", "..", "examples", "runnable", "map_tuple_record_keys.ail"))
	if err != nil {
		t.Fatal(err)
	}
	res, err := runModuleWithCacheDependencies(t.Context(), Config{Mode: ModeCheck}, Source{Filename: fixture}, productionCacheDependencies())
	if err != nil {
		t.Fatalf("map_tuple_record_keys.ail failed to check: %v", err)
	}
	if ws := mapKeyWarnings(res.Warnings); len(ws) != 0 {
		t.Fatalf("map_tuple_record_keys.ail emitted unexpected TC_MAP_KEY_001 warnings: %v", ws)
	}
}
