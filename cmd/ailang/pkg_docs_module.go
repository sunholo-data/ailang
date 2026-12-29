package main

// M-PKG-PARALLEL-AGENTS C7: reading a neighbour's interface.
//
// `ailang pkg docs <vendor/name>/<module>` (and its twin `ailang docs
// pkg/<vendor>/<name>/<module>`) prints one package module's exported types and
// functions with their effects and contracts, so an agent can compose with a
// dependency without reading its source. Reported by sunholo/filecrm,
// 2026-12-05: composing on sunholo/ailang_parse meant grepping a checkout.
//
// One rule answers both of the triage's open questions: show the interface the
// caller COMPILES AGAINST.
//   - Which file: the module is resolved by pkg.PackageLoader.ResolveImport,
//     the resolver the compiler itself uses, so docs and build cannot disagree.
//   - Which version: the caller's ailang.lock. Outside a package (or for a
//     package the lock lacks) the registry cache is read at the highest semver,
//     and the header says so — never a silent fallback.
// The page is rendered from pipeline.BuildCanonicalJSON, the computation behind
// `ailang iface` and the interface identity the cascade classifies with.

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/sunholo-data/ailang/internal/strutil"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"unicode"

	"github.com/sunholo-data/ailang/internal/config"
	"github.com/sunholo-data/ailang/internal/pipeline"
	"github.com/sunholo-data/ailang/internal/pkg"
)

// pkgModuleTarget is a parsed `[pkg/]<vendor>/<name>[@<version>][/<module>]`.
type pkgModuleTarget struct {
	Pkg     string // vendor/name
	Version string // explicit @version, or ""
	Module  string // path below the package, or "" for the whole package
}

func parsePkgModuleTarget(arg string) (pkgModuleTarget, error) {
	parts := strings.Split(strings.TrimPrefix(arg, "pkg/"), "/")
	if len(parts) < 2 || parts[0] == "" || parts[1] == "" {
		return pkgModuleTarget{}, fmt.Errorf("invalid package module %q: expected <vendor>/<name>[@<version>]/<module>", arg)
	}
	t := pkgModuleTarget{Pkg: parts[0] + "/" + parts[1], Module: strings.Join(parts[2:], "/")}
	if name, ver, ok := strings.Cut(parts[1], "@"); ok {
		if ver == "" {
			return pkgModuleTarget{}, fmt.Errorf("invalid package module %q: empty @version", arg)
		}
		t.Pkg, t.Version = parts[0]+"/"+name, ver
	}
	return t, nil
}

// pkgModuleSource says where the package was found; the header prints it.
type pkgModuleSource struct {
	Version string
	From    string // "ailang.lock" or "the registry cache, not your lock"
	Dir     string // the package root the compiler would read
	// CallerRoot is set when the package came from the caller's lock: the
	// interface is then read from the caller's own build of the module
	// (pipeline.BuildImportedInterfaceJSON). From the cache it is "".
	CallerRoot string
	loader     *pkg.PackageLoader
}

const fromLock = "ailang.lock"
const fromCache = "the registry cache, not your lock"

// resolvePkgSource finds the package the way the compiler would from cwd.
func resolvePkgSource(cwd string, t pkgModuleTarget) (*pkgModuleSource, error) {
	if t.Version == "" {
		if root := pkg.FindManifest(cwd); root != "" {
			lf, err := pkg.LoadLockFile(root)
			switch {
			case err == nil:
				if locked, ok := lf.FindPackage(t.Pkg); ok {
					loader := pkg.NewPackageLoader(lf, root)
					dir, ok := loader.LockedPackageDirs()[t.Pkg]
					if !ok {
						return nil, fmt.Errorf("%s@%s is in %s but its directory cannot be resolved; run 'ailang lock'", t.Pkg, locked.Version, filepath.Join(root, pkg.LockFileName))
					}
					return &pkgModuleSource{Version: locked.Version, From: fromLock, Dir: dir, CallerRoot: root, loader: loader}, nil
				}
			case !errors.Is(err, os.ErrNotExist):
				return nil, err
			}
		}
	}
	version := t.Version
	if version == "" {
		latest, err := highestCachedVersion(t.Pkg)
		if err != nil {
			return nil, err
		}
		version = latest
	}
	// The same resolver as the lock path, fed a one-entry registry lock, so the
	// registry layout (flat tarball, module_prefix) is mapped by one function.
	lf := &pkg.LockFile{Schema: pkg.LockFileSchema, Packages: []pkg.LockedPackage{{Name: t.Pkg, Version: version, Source: "registry"}}}
	loader := pkg.NewPackageLoader(lf, cwd)
	dir, ok := loader.LockedPackageDirs()[t.Pkg]
	if !ok {
		return nil, fmt.Errorf("%s@%s is not in the registry cache; run 'ailang pkg install %s@%s'", t.Pkg, version, t.Pkg, version)
	}
	return &pkgModuleSource{Version: version, From: fromCache, Dir: dir, loader: loader}, nil
}

// highestCachedVersion picks the highest semver among cached versions — not the
// last directory entry, which sorts 0.10.0 before 0.9.0.
// Respects AILANG_PACKAGE_ROOT when configured.
func highestCachedVersion(name string) (string, error) {
	vendorName := strings.SplitN(name, "/", 2)
	pkgRoot := config.PackageRoot()
	cache := pkgRoot
	var err error
	if cache == "" {
		cache, err = pkg.RegistryCacheDir()
		if err != nil {
			return "", err
		}
	}
	pkgDir := filepath.Join(cache, vendorName[0], vendorName[1])
	entries, err := os.ReadDir(pkgDir)
	if err != nil {
		if pkgRoot != "" {
			return "", fmt.Errorf("package %s is not provisioned in AILANG_PACKAGE_ROOT at %s; ask the operator to provision it", name, pkgDir)
		}
		return "", fmt.Errorf("%s is neither in this package's ailang.lock nor in the registry cache; run 'ailang pkg install %s'", name, name)
	}
	best, bestV := "", [3]int{-1, -1, -1}
	for _, e := range entries {
		if !e.IsDir() {
			continue
		}
		sv, perr := pkg.ParseSemver(e.Name())
		if perr != nil {
			continue
		}
		v := [3]int{sv.Major, sv.Minor, sv.Patch}
		if v[0] > bestV[0] || (v[0] == bestV[0] && (v[1] > bestV[1] || (v[1] == bestV[1] && v[2] > bestV[2]))) {
			best, bestV = e.Name(), v
		}
	}
	if best == "" {
		return "", fmt.Errorf("%s has no versioned directory in the registry cache", name)
	}
	return best, nil
}

// pkgIface is the subset of the canonical interface JSON the page renders.
type pkgIface struct {
	Module string `json:"module"`
	Types  []struct {
		Name  string   `json:"name"`
		Ctors []string `json:"ctors"`
		Alias string   `json:"alias"`
	} `json:"types"`
	Funcs []struct {
		Name       string   `json:"name"`
		Type       string   `json:"type"`
		Contracts  []string `json:"contracts"`
		Tier       string   `json:"tier"`
		ReplacedBy string   `json:"replaced_by"`
	} `json:"funcs"`
}

// moduleDocComments holds leading `--` summary comments extracted from a
// module's .ail source file, keyed by exported type or function name.
type moduleDocComments struct {
	Types map[string]string
	Funcs map[string]string
}

var (
	pkgExportTypeRe = strutil.NewLazyRegexp(`^export\s+type\s+(\w+)`)
	pkgExportFuncRe = strutil.NewLazyRegexp(`^export\s+(?:pure\s+)?func\s+(\w+)`)
)

// extractModuleDocComments reads the first meaningful `--` summary line from
// the contiguous comment block immediately above each exported type/func in
// filePath, matching the stdlib `ailang docs` convention.
func extractModuleDocComments(filePath string) moduleDocComments {
	out := moduleDocComments{}
	data, err := os.ReadFile(filePath)
	if err != nil {
		return out
	}
	var currentDoc string
	for _, line := range strings.Split(string(data), "\n") {
		trimmed := strings.TrimSpace(line)
		if strings.HasPrefix(trimmed, "--") {
			comment := strings.TrimSpace(strings.TrimPrefix(trimmed, "--"))
			if currentDoc == "" && isSummaryLine(comment) {
				currentDoc = comment
			}
			continue
		}
		if strings.HasPrefix(trimmed, "@") {
			continue
		}
		if trimmed == "" {
			currentDoc = ""
			continue
		}
		if match := pkgExportTypeRe.Get().FindStringSubmatch(trimmed); match != nil {
			if currentDoc != "" {
				if out.Types == nil {
					out.Types = make(map[string]string)
				}
				out.Types[match[1]] = currentDoc
			}
			currentDoc = ""
			continue
		}
		if match := pkgExportFuncRe.Get().FindStringSubmatch(trimmed); match != nil {
			if currentDoc != "" {
				if out.Funcs == nil {
					out.Funcs = make(map[string]string)
				}
				out.Funcs[match[1]] = currentDoc
			}
			currentDoc = ""
			continue
		}
		currentDoc = ""
	}
	return out
}

// loadedModule is one rendered-ready module interface.
type loadedModule struct {
	iface      *pkgIface
	importPath string // canonical pkg/... path, from the module the file declares
	docs       moduleDocComments
}

// loadModuleIface resolves one module and builds its interface.
func loadModuleIface(src *pkgModuleSource, pkgName, module string) (loadedModule, error) {
	got, errs := loadModuleIfaces(src, pkgName, []string{module})
	if err := errs[module]; err != nil {
		return loadedModule{}, err
	}
	return got[module], nil
}

// loadModuleIfaces builds the interfaces of several modules of one package.
// From the caller's lock they are read from ONE probe build (the dependency is
// compiled once, not once per module); if that build fails, each module is
// retried alone so the error is attributed to the module that caused it.
func loadModuleIfaces(src *pkgModuleSource, pkgName string, modules []string) (map[string]loadedModule, map[string]error) {
	got := make(map[string]loadedModule, len(modules))
	errs := make(map[string]error)
	files := make(map[string]string, len(modules))
	var batch []pipeline.ImportedModule
	for _, module := range modules {
		// The resolver's own error already lists the package's exports.
		file, err := src.loader.ResolveImport(pkgName + "/" + module)
		if err != nil {
			errs[module] = err
			continue
		}
		files[module] = file
		batch = append(batch, pipeline.ImportedModule{ImportPath: "pkg/" + pkgName + "/" + module, File: file})
	}

	jsonFor := make(map[string][]byte, len(batch))
	buildErr := func(module string, err error) error {
		hint := ""
		if src.CallerRoot == "" {
			hint = " (outside a package only the package itself is resolvable; run this inside a package that locks " + pkgName + " to see modules that import other packages)"
		}
		return fmt.Errorf("cannot build the interface of %s/%s: %w%s", pkgName, module, err, hint)
	}
	if src.CallerRoot != "" {
		all, err := pipeline.BuildImportedInterfacesJSON(context.Background(), src.CallerRoot, batch)
		if err == nil {
			for _, m := range batch {
				jsonFor[strings.TrimPrefix(m.ImportPath, "pkg/"+pkgName+"/")] = all[m.ImportPath]
			}
		} else {
			for _, m := range batch {
				module := strings.TrimPrefix(m.ImportPath, "pkg/"+pkgName+"/")
				one, oErr := err, error(nil)
				if len(batch) > 1 {
					var res map[string][]byte
					res, oErr = pipeline.BuildImportedInterfacesJSON(context.Background(), src.CallerRoot, []pipeline.ImportedModule{m})
					if oErr == nil {
						jsonFor[module] = res[m.ImportPath]
						continue
					}
					one = oErr
				}
				errs[module] = buildErr(module, one)
			}
		}
	} else {
		for module, file := range files {
			js, err := pipeline.BuildCanonicalJSON(context.Background(), src.Dir, file)
			if err != nil {
				errs[module] = buildErr(module, err)
				continue
			}
			jsonFor[module] = js
		}
	}

	manifest, mErr := pkg.LoadManifest(src.Dir)
	for module, js := range jsonFor {
		var iface pkgIface
		if err := json.Unmarshal(js, &iface); err != nil {
			errs[module] = err
			continue
		}
		importPath := "pkg/" + pkgName + "/" + module
		if mErr == nil && iface.Module != "" {
			if mapped := manifest.MapModuleToImportPath(iface.Module); strings.HasPrefix(mapped, pkgName+"/") {
				importPath = "pkg/" + mapped
			}
		}
		got[module] = loadedModule{
			iface:      &iface,
			importPath: importPath,
			docs:       extractModuleDocComments(files[module]),
		}
	}
	return got, errs
}

func exportedModulesHint(pkgDir string) string {
	m, err := pkg.LoadManifest(pkgDir)
	if err != nil || len(m.Exports.Modules) == 0 {
		return ""
	}
	var lines []string
	for _, mod := range m.Exports.Modules {
		lines = append(lines, "  pkg/"+m.MapModuleToImportPath(mod))
	}
	return "\nexported modules:\n" + strings.Join(lines, "\n")
}

// isTestHelperName reports an exported `test*` helper (testFoo, test_foo):
// exported so `ailang test` can run it, but not part of the API to compose with.
func isTestHelperName(name string) bool {
	rest, ok := strings.CutPrefix(name, "test")
	if !ok || rest == "" {
		return false
	}
	r := []rune(rest)[0]
	return r == '_' || unicode.IsUpper(r)
}

func funcLine(name, typ, replacedBy string) string {
	if replacedBy != "" {
		return fmt.Sprintf("%s : %s  -- deprecated: use %s", name, typ, replacedBy)
	}
	return fmt.Sprintf("%s : %s", name, typ)
}

// renderPkgModulePage writes the one-module page.
func renderPkgModulePage(w io.Writer, pkgName string, src *pkgModuleSource, mod loadedModule) {
	iface, importPath, docs := mod.iface, mod.importPath, mod.docs
	fmt.Fprintf(w, "# %s\n", importPath)
	fmt.Fprintf(w, "%s@%s, from %s\n\n", pkgName, src.Version, src.From)

	// The import line names everything a dependent can use: types, their
	// constructors (imported one by one) and functions — not test helpers.
	var names, api, tests []string
	for _, t := range iface.Types {
		names = append(names, t.Name)
		for _, c := range t.Ctors {
			ctor, _, _ := strings.Cut(c, "(")
			names = append(names, strings.TrimSpace(ctor))
		}
	}
	for _, f := range iface.Funcs {
		if isTestHelperName(f.Name) {
			tests = append(tests, funcLine(f.Name, f.Type, f.ReplacedBy))
			continue
		}
		api = append(api, f.Name)
	}
	names = append(names, api...)
	if len(names) > 0 {
		fmt.Fprintf(w, "import %s (%s)\n\n", importPath, strings.Join(names, ", "))
	} else {
		fmt.Fprintf(w, "import %s\n\n", importPath)
	}

	if len(iface.Types) > 0 {
		fmt.Fprintln(w, "## Types")
		for _, t := range iface.Types {
			switch {
			case len(t.Ctors) > 0:
				fmt.Fprintf(w, "  type %s = %s\n", t.Name, strings.Join(t.Ctors, " | "))
			case t.Alias != "":
				fmt.Fprintf(w, "  type %s = %s\n", t.Name, t.Alias)
			default:
				fmt.Fprintf(w, "  type %s\n", t.Name)
			}
			if doc := docs.Types[t.Name]; doc != "" {
				fmt.Fprintf(w, "    %s\n", doc)
			}
		}
		fmt.Fprintln(w)
	}
	if len(api) > 0 {
		fmt.Fprintln(w, "## Functions")
		for _, f := range iface.Funcs {
			if isTestHelperName(f.Name) {
				continue
			}
			fmt.Fprintf(w, "  %s\n", funcLine(f.Name, f.Type, f.ReplacedBy))
			if doc := docs.Funcs[f.Name]; doc != "" {
				fmt.Fprintf(w, "    %s\n", doc)
			}
			for _, c := range f.Contracts {
				fmt.Fprintf(w, "      %s\n", c)
			}
		}
		fmt.Fprintln(w)
	}
	if len(tests) > 0 {
		fmt.Fprintln(w, "## Test helpers (exported for `ailang test`, not API)")
		for _, l := range tests {
			fmt.Fprintf(w, "  %s\n", l)
		}
		fmt.Fprintln(w)
	}
}

// renderPkgSignatures writes every exported module of a package compactly:
// one agent-context dump of a neighbour's whole surface.
func renderPkgSignatures(w io.Writer, pkgName string, src *pkgModuleSource) error {
	m, err := pkg.LoadManifest(src.Dir)
	if err != nil {
		return err
	}
	fmt.Fprintf(w, "# %s@%s, from %s\n", pkgName, src.Version, src.From)
	mods := append([]string(nil), m.Exports.Modules...)
	sort.Strings(mods)
	// One module that cannot be type-checked here does not hide the others; it
	// is printed in place and the command still fails at the end.
	modules := make([]string, len(mods))
	for i, mod := range mods {
		modules[i] = strings.TrimPrefix(m.MapModuleToImportPath(mod), pkgName+"/")
	}
	loaded, errs := loadModuleIfaces(src, pkgName, modules)
	failed := 0
	for _, module := range modules {
		if err := errs[module]; err != nil {
			failed++
			fmt.Fprintf(w, "\nmodule pkg/%s/%s\n-- ERROR: %v\n", pkgName, module, err)
			continue
		}
		iface, importPath := loaded[module].iface, loaded[module].importPath
		fmt.Fprintf(w, "\nmodule %s\n", importPath)
		for _, t := range iface.Types {
			switch {
			case len(t.Ctors) > 0:
				fmt.Fprintf(w, "type %s = %s\n", t.Name, strings.Join(t.Ctors, " | "))
			case t.Alias != "":
				fmt.Fprintf(w, "type %s = %s\n", t.Name, t.Alias)
			default:
				fmt.Fprintf(w, "type %s\n", t.Name)
			}
		}
		for _, f := range iface.Funcs {
			if isTestHelperName(f.Name) {
				continue
			}
			line := funcLine(f.Name, f.Type, f.ReplacedBy)
			if len(f.Contracts) > 0 {
				line += "  -- " + strings.Join(f.Contracts, "; ")
			}
			fmt.Fprintln(w, line)
		}
	}
	if failed > 0 {
		return fmt.Errorf("%d of %d exported modules could not be type-checked (marked ERROR above)", failed, len(mods))
	}
	return nil
}

// runPkgModuleDocs is the shared entry for both front doors.
func runPkgModuleDocs(w io.Writer, cwd, arg string, signatures bool) error {
	t, err := parsePkgModuleTarget(arg)
	if err != nil {
		return err
	}
	src, err := resolvePkgSource(cwd, t)
	if err != nil {
		return err
	}
	if t.Module == "" {
		if !signatures {
			return fmt.Errorf("name a module (%s/<module>) or pass --signatures%s", t.Pkg, exportedModulesHint(src.Dir))
		}
		return renderPkgSignatures(w, t.Pkg, src)
	}
	mod, err := loadModuleIface(src, t.Pkg, t.Module)
	if err != nil {
		return err
	}
	renderPkgModulePage(w, t.Pkg, src, mod)
	return nil
}
