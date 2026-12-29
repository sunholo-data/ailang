package pipeline

import (
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"reflect"
	"sort"
	"strconv"
	"strings"
	"testing"

	"github.com/sunholo-data/ailang/internal/config"
	"github.com/sunholo-data/ailang/internal/iface"
)

// These tests fail when a compile starts to read something that its cache key
// does not hold. One cache serves every project of a user, so such an input is
// not a missed recompile but another program's code (M-STARTUP-TIME phase 2a).
// The fix is an entry in moduleKeyInputs, or a line here that says why the
// input cannot change what is stored.

const inKey = "in the key"

// The settings that come from the environment, by the getter's variable.
func TestCacheKeyGuard_EnvironmentSettings(t *testing.T) {
	for _, name := range []string{config.EnvNoPrelude, config.EnvRecordsV2} {
		t.Setenv(name, "")
		normal := ModuleCacheKey("c", "source", environmentKeyInputs())
		t.Setenv(name, "1")
		if ModuleCacheKey("c", "source", environmentKeyInputs()) == normal {
			t.Errorf("%s does not change the cache key", name)
		}
		t.Setenv(name, "")
	}
}

// interfaceFields: every field of a dependency's interface either changes the
// digest its importers' keys hold, or is one no importer's compile reads.
// "encoded" means marshalIfaceFull writes it.
var interfaceFields = map[string]string{
	"Iface.Module": "encoded", "Iface.Exports": "encoded", "Iface.Constructors": "encoded", "Iface.Types": "encoded",
	"Iface.TypeAliases": "encoded", "Iface.AliasParams": "encoded", "Iface.DerivedEq": "encoded", "Iface.Schema": "encoded",
	"Iface.Digest": "encoded", "Iface.Tier": "encoded", "Iface.Reexported": "encoded", "Iface.IFCTypes": "encoded",
	"TypeExport.Name": "encoded", "TypeExport.Arity": "encoded",
	"IfaceItem.IFC": "encoded", "IfaceItem.Name": "encoded", "IfaceItem.Type": "encoded", "IfaceItem.Purity": "encoded",
	"IfaceItem.Ref": "encoded", "IfaceItem.Tier": "encoded", "IfaceItem.ReplacedBy": "encoded",
	"IfaceItem.DeprecationNote": "encoded", "IfaceItem.Contracts": "encoded",
	"ConstructorScheme.TypeName": "encoded", "ConstructorScheme.CtorName": "encoded", "ConstructorScheme.FieldTypes": "encoded",
	"ConstructorScheme.ResultType": "encoded", "ConstructorScheme.Arity": "encoded",
}

func TestCacheKeyGuard_InterfaceFields(t *testing.T) {
	seen := map[string]bool{}
	for _, v := range []any{iface.Iface{}, iface.TypeExport{}, iface.IfaceItem{}, iface.ConstructorScheme{}} {
		typ := reflect.TypeOf(v)
		for i := range typ.NumField() {
			name := typ.Name() + "." + typ.Field(i).Name
			seen[name] = true
			if interfaceFields[name] == "" {
				t.Errorf("iface.%s is new: encode it in marshalIfaceFull (importers are keyed by those bytes), then list it in interfaceFields", name)
			}
		}
	}
	for name := range interfaceFields {
		if !seen[name] {
			t.Errorf("interfaceFields lists %s, which no longer exists", name)
		}
	}
}

// compilePackages do the work between a module's text and its artifacts, so
// each read of the environment or the file system in them is listed in
// compileReads. resolvePackages choose which files are loaded, and a module's
// text, path and resolved imports are in its key; only their settings are
// listed. The packages in otherPackages take no part in it.
var (
	compilePackages = []string{
		"internal/ast", "internal/core", "internal/dtree", "internal/elaborate", "internal/errors", "internal/iface",
		"internal/importhint", "internal/lexer", "internal/link", "internal/linked", "internal/parser", "internal/pcoll",
		"internal/pipeline", "internal/schema", "internal/strutil", "internal/typedast", "internal/types",
		"internal/types/exhaust", "internal/types/traverse", "internal/verification", "internal/stdlibhistory",
	}
	resolvePackages = []string{"internal/loader", "internal/pkg", "internal/stdlibroot", "std", "pkg/statedir"}
	otherPackages   = map[string]string{
		"internal/builtins":  "a table of types, the same in every process of a build; the rest runs with the program",
		"internal/config":    "the getters that this test looks for",
		"internal/effects":   "runs with the program",
		"internal/eval":      "runs with the program",
		"internal/gitexec":   "runs with the program",
		"internal/mathx":     "pure functions",
		"internal/proctree":  "runs with the program",
		"internal/replay":    "runs with the program",
		"internal/runlife":   "runs with the program",
		"internal/secrets":   "runs with the program",
		"internal/telemetry": "observes",
		"internal/trace":     "observes",
		"pkg/ai":             "runs with the program", "pkg/ai/ollama/wire": "runs with the program",
		"pkg/fileguard": "runs with the program", "pkg/simhash": "runs with the program",
		"pkg/version": "the build, which is in the key (compilerIdentity)",
	}
)

const (
	debugOutput  = "prints, or panics; the result is the same"
	keyedPath    = "a path in the key ($path, $shown-path)"
	isTheCache   = "the cache and its key"
	resolution   = "chooses the files; text, path and imports are in the key"
	notCompile   = "not part of a module compile"
	beforeLookup = "a check that runs before every lookup, on a hit too"
)

var compileReads = map[string]string{
	"internal/elaborate/file_funcs.go env DEBUG_PARAM_ANNOTS":            debugOutput,
	"internal/elaborate/scc.go env DEBUG_STRICT":                         debugOutput,
	"internal/loader config.StdlibVersionWarningsSuppressed":             debugOutput,
	"internal/loader env DEBUG_LOADER":                                   debugOutput,
	"internal/loader env DEBUG_PRELUDE":                                  debugOutput,
	"internal/parser/debug.go env DEBUG_PARSER":                          debugOutput,
	"internal/parser/delimiter_trace.go env DEBUG_DELIMITERS":            debugOutput,
	"internal/parser/testutil.go os.ReadFile":                            notCompile,
	"internal/pipeline/cache_key_inputs.go config.NoPrelude":             inKey,
	"internal/pipeline/cache_key_inputs.go config.RecordsV2":             inKey,
	"internal/pipeline/cache_key_inputs.go runtime.GOARCH":               inKey,
	"internal/pipeline/cache_key_inputs.go runtime.GOOS":                 inKey,
	"internal/pipeline/cache_runtime.go config.CacheRoot":                isTheCache,
	"internal/pipeline/cache_store.go config.CacheRoot":                  isTheCache,
	"internal/pipeline/cache_store.go os.OpenRoot":                       isTheCache,
	"internal/pipeline/cache_store.go os.Stat":                           isTheCache,
	"internal/pipeline/canonical_json.go os.ReadFile":                    notCompile,
	"internal/pipeline/debug_location.go os.Getwd":                       keyedPath,
	"internal/pipeline/imported_interface.go filepath.Abs":               notCompile,
	"internal/pipeline/imported_interface.go os.ReadFile":                notCompile,
	"internal/pipeline/metrics.go config.AttachHubToken":                 notCompile,
	"internal/pipeline/metrics.go config.HubURL":                         notCompile,
	"internal/pipeline/metrics.go config.Metrics":                        notCompile,
	"internal/pipeline/metrics.go config.MetricsDebug":                   notCompile,
	"internal/pipeline/metrics.go config.MetricsVerbose":                 notCompile,
	"internal/pipeline/mod010.go filepath.Abs":                           beforeLookup,
	"internal/pipeline/mod010.go os.Getwd":                               beforeLookup,
	"internal/pipeline/mod010.go os.Stat":                                beforeLookup,
	"internal/pipeline/package_resolver.go filepath.Abs":                 resolution,
	"internal/pipeline/pipeline_module.go filepath.Abs":                  beforeLookup,
	"internal/pipeline/pipeline_module.go filepath.EvalSymlinks":         beforeLookup,
	"internal/pipeline/pipeline_module_cache.go os.Executable":           isTheCache,
	"internal/pipeline/pipeline_module_cache.go os.Stat":                 isTheCache,
	"internal/pipeline/pipeline_module_phases.go config.NoCache":         isTheCache,
	"internal/pipeline/prelude.go env DEBUG_PRELUDE":                     debugOutput,
	"internal/pipeline/specialize_clone.go env DEBUG_MONO_VERBOSE":       debugOutput,
	"internal/pipeline/specialize_clone.go env DEBUG_STRICT":             debugOutput,
	"internal/pipeline/specialize_expr.go env DEBUG_MONO_VERBOSE":        debugOutput,
	"internal/pipeline/specialize_expr.go env DEBUG_STRICT":              debugOutput,
	"internal/pipeline/specialize_lambda.go env DEBUG_MONO_VERBOSE":      debugOutput,
	"internal/pipeline/specialize_types.go env DEBUG_MONO_VERBOSE":       debugOutput,
	"internal/pipeline/validate_effects.go env DEBUG_EFFECTS":            debugOutput,
	"internal/pkg config.AgentPolicy":                                    resolution,
	"internal/pkg config.AilangHome":                                     resolution,
	"internal/pkg config.CheckpointRoot":                                 resolution,
	"internal/pkg config.DefaultRegistryURL":                             resolution,
	"internal/pkg config.DevStdlib":                                      notCompile,
	"internal/pkg config.PackageRoot":                                    resolution,
	"internal/pkg config.RegistryURL":                                    resolution,
	"internal/pkg os.Environ":                                            resolution,
	"internal/stdlibroot config.AppData":                                 resolution,
	"internal/stdlibroot config.Home":                                    resolution,
	"internal/stdlibroot config.StdlibPath":                              resolution,
	"internal/stdlibroot config.XDGDataHome":                             resolution,
	"internal/strutil/strutil.go os.Stat":                                notCompile,
	"internal/types/typechecker_core.go config.NoPrelude":                inKey,
	"internal/types/typechecker_core.go config.RecordsV2":                inKey,
	"internal/types/typechecker_effect_row_issue386.go env DEBUG_STRICT": debugOutput,
	"internal/types/typechecker_functions.go env DEBUG_PARAM_ANNOTS":     debugOutput,
	"internal/types/typechecker_substitution.go env DEBUG_TYPENAME":      debugOutput,
	"pkg/statedir env (computed)":                                        resolution,
	"internal/strutil/lazyregexp.go os.Args":                             notCompile, // true in a test binary only
}

// readsOf lists what the non-test files of a package read from the process or
// the file system: "<package>/<file> <call>" with the file calls, else
// "<package> <call>". An os.Getenv names its variable.
func readsOf(t *testing.T, root, pkg string, files bool) map[string]bool {
	t.Helper()
	fileCalls := map[string]bool{
		"os.ReadFile": true, "os.Open": true, "os.OpenFile": true, "os.OpenRoot": true, "os.Stat": true, "os.Lstat": true, "os.ReadDir": true,
		"os.DirFS": true, "os.Getwd": true, "os.Executable": true, "os.UserHomeDir": true, "os.Hostname": true, "os.Args": true, "os.Getuid": true,
		"filepath.Abs": true, "filepath.EvalSymlinks": true, "filepath.Glob": true, "filepath.Walk": true, "filepath.WalkDir": true,
		"runtime.GOOS": true, "runtime.GOARCH": true, "exec.Command": true, "exec.CommandContext": true,
	}
	out := map[string]bool{}
	for name, file := range parsePackage(t, root, pkg, 0) {
		where := pkg
		if files {
			where += "/" + name
		}
		ast.Inspect(file, func(n ast.Node) bool {
			if call, ok := n.(*ast.CallExpr); ok && (selector(call.Fun) == "os.Getenv" || selector(call.Fun) == "os.LookupEnv") {
				out[where+" env "+argName(call)] = true
				return false
			}
			sel, ok := n.(*ast.SelectorExpr)
			if !ok {
				return true
			}
			name := selector(sel)
			switch {
			case strings.HasPrefix(name, "config.Env"): // a name, not a read
			case strings.HasPrefix(name, "config."), files && fileCalls[name], name == "os.Environ", name == "os.Getenv", name == "os.LookupEnv":
				out[where+" "+name] = true
			}
			return true
		})
	}
	return out
}

func selector(e ast.Expr) string {
	if sel, ok := e.(*ast.SelectorExpr); ok {
		if x, ok := sel.X.(*ast.Ident); ok && x.Obj == nil {
			return x.Name + "." + sel.Sel.Name
		}
	}
	return ""
}

func argName(call *ast.CallExpr) string {
	if len(call.Args) == 1 {
		switch arg := call.Args[0].(type) {
		case *ast.BasicLit:
			if name, err := strconv.Unquote(arg.Value); err == nil {
				return name
			}
		case *ast.SelectorExpr:
			return selector(arg)
		}
	}
	return "(computed)"
}

func parsePackage(t *testing.T, root, pkg string, mode parser.Mode) map[string]*ast.File {
	t.Helper()
	paths, err := filepath.Glob(filepath.Join(root, filepath.FromSlash(pkg), "*.go"))
	if err != nil || len(paths) == 0 {
		t.Fatalf("no Go files in %s (%v)", pkg, err)
	}
	out := map[string]*ast.File{}
	for _, path := range paths {
		if strings.HasSuffix(path, "_test.go") {
			continue
		}
		file, err := parser.ParseFile(token.NewFileSet(), path, nil, mode)
		if err != nil {
			t.Fatal(err)
		}
		out[filepath.Base(path)] = file
	}
	return out
}

func TestCacheKeyGuard_CompilePackagesAreClassified(t *testing.T) {
	const module = "github.com/sunholo-data/ailang/"
	class := map[string]bool{}
	for _, pkg := range append(append([]string{}, compilePackages...), resolvePackages...) {
		class[pkg] = true
	}
	for pkg := range otherPackages {
		class[pkg] = true
	}
	root := repoRootForGuard(t)
	seen := map[string]bool{}
	var walk func(pkg string)
	walk = func(pkg string) {
		if seen[pkg] {
			return
		}
		seen[pkg] = true
		if strings.HasPrefix(pkg, "internal/third_party/") {
			return
		}
		if !class[pkg] {
			t.Errorf("the pipeline now reaches package %s: list it in compilePackages, resolvePackages or otherPackages", pkg)
		}
		for _, file := range parsePackage(t, root, pkg, parser.ImportsOnly) {
			for _, imp := range file.Imports {
				if path, _ := strconv.Unquote(imp.Path.Value); strings.HasPrefix(path, module) {
					walk(strings.TrimPrefix(path, module))
				}
			}
		}
	}
	walk("internal/pipeline")
	for pkg := range class {
		if !seen[pkg] {
			t.Errorf("the pipeline no longer reaches package %s: remove it from the lists", pkg)
		}
	}
}

func TestCacheKeyGuard_CompileReads(t *testing.T) {
	root := repoRootForGuard(t)
	found := map[string]bool{}
	for _, pkg := range compilePackages {
		for read := range readsOf(t, root, pkg, true) {
			found[read] = true
		}
	}
	for _, pkg := range resolvePackages {
		for read := range readsOf(t, root, pkg, false) {
			found[read] = true
		}
	}
	var missing []string
	for read := range found {
		if compileReads[read] == "" {
			missing = append(missing, read)
		}
	}
	sort.Strings(missing)
	if len(missing) > 0 {
		t.Errorf("a compile package reads something new:\n  %s\nIf it can change the compiled code, the accepted programs or a message, "+
			"add it to moduleKeyInputs; then list it in compileReads with the reason", strings.Join(missing, "\n  "))
	}
	for read := range compileReads {
		if !found[read] {
			t.Errorf("compileReads lists %q, which no longer exists", read)
		}
	}
}

// The guard is only as good as its reader: every kind of read is found.
func TestCacheKeyGuard_FindsReads(t *testing.T) {
	root := t.TempDir()
	if err := os.Mkdir(filepath.Join(root, "p"), 0o755); err != nil {
		t.Fatal(err)
	}
	src := `package p
func f() {
	_ = config.Turbo()
	_ = os.Getenv("DEBUG_X")
	_, _ = os.LookupEnv(config.EnvY)
	_ = os.Environ()
	read := os.ReadFile
	_, _ = read("extern.txt")
	if runtime.GOOS == "plan9" { _, _ = os.Stat("lock") }
}
`
	writeFileForTest(t, filepath.Join(root, "p", "a.go"), src)
	want := "p/a.go config.Turbo|p/a.go env DEBUG_X|p/a.go env config.EnvY|p/a.go os.Environ|p/a.go os.ReadFile|p/a.go os.Stat|p/a.go runtime.GOOS"
	var got []string
	for read := range readsOf(t, root, "p", true) {
		got = append(got, read)
	}
	sort.Strings(got)
	if strings.Join(got, "|") != want {
		t.Errorf("found %q\nwant  %q", got, want)
	}
}

func repoRootForGuard(t *testing.T) string {
	t.Helper()
	root, err := filepath.Abs(filepath.Join("..", ".."))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(root, "go.mod")); err != nil {
		t.Fatal(err)
	}
	return root
}
