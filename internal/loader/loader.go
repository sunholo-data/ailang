package loader

import (
	"bytes"
	stderrors "errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strings"

	"github.com/sunholo-data/ailang/internal/ast"
	"github.com/sunholo-data/ailang/internal/core"
	"github.com/sunholo-data/ailang/internal/errors"
	"github.com/sunholo-data/ailang/internal/eval"
	"github.com/sunholo-data/ailang/internal/iface"
	"github.com/sunholo-data/ailang/internal/lexer"
	"github.com/sunholo-data/ailang/internal/parser"
	"github.com/sunholo-data/ailang/internal/types"
)

// ModuleLoader loads and caches modules
type ModuleLoader struct {
	SourceOverride     *SourceOverride
	cache              map[string]*LoadedModule
	basePath           string              // Base directory for relative imports
	strictSyntaxMode   bool                // When true, syntactic sugar is not allowed
	stdlibResolver     *StdlibResolver     // Stdlib path resolver (initialized lazily)
	pkgLoader          PackageResolver     // Optional package loader for pkg/ imports
	modulePrefixMap    map[string][]string // module_prefix → package names sharing it (e.g., "docparse" → ["sunholo/ailang_parse"])
	currentPackageName string              // <vendor>/<name> of the package being compiled, when known. Enables bare-canonical self-imports (e.g., "import sunholo/linkedin/types" from within sunholo/linkedin).

	// canonicalOf memoises (importing package, spelling) -> canonical module
	// identity, and resolvedByID the package module each package-resolved
	// identity names (canonical_identity.go). Cleared whenever an input to the
	// mapping (resolver, prefix map, current package) changes.
	canonicalOf  map[string]canonicalResult
	resolvedByID map[string]resolvedModule

	// identityOfFile / fileOfIdentity record which file each module was read
	// from; identityConflicts lists every violation of one-file-one-identity
	// (IdentityConflicts).
	identityOfFile    map[string]string
	fileOfIdentity    map[string]string
	identityConflicts []string
	scopeWarnings     []string // canonical_scope.go warnImportsRoot

	// pkgResolverAbsentReason explains why pkgLoader is nil, as diagnosed by
	// whoever wired (or failed to wire) the resolver. The loader cannot know:
	// a nil resolver has several causes, and the message must not assert one.
	// See ailang#671 — users were told to create an ailang.toml/ailang.lock
	// that were sitting next to the source file the whole time.
	pkgResolverAbsentReason string
}

// PackageResolver resolves package imports to source file paths.
// Implemented by pkg.PackageLoader.
type PackageResolver interface {
	ResolveImport(importPath string) (string, error)
}

// LoadedModule represents a loaded and parsed module
type LoadedModule struct {
	Path          string
	File          *ast.File
	SourceContent *string                  // Exact source text parsed by the lexer; nil when unavailable
	Imports       []string                 // Module paths this module imports
	Exports       map[string]*ast.FuncDecl // Export table (for now, just functions)
	Types         map[string]*ast.TypeDecl // Exported type declarations
	Constructors  map[string]string        // Constructor name -> Type name mapping
	Core          *core.Program            // Core representation (after elaboration)
	Iface         *iface.Iface             // Module interface (after type checking)
	CoreTI        interface{}              // Type info for Core expressions (types.CoreTypeInfo, interface{} to avoid import cycle)
	Reexports     map[string]Reexport      // `export import` names (loader_reexport.go)
}

// NewModuleLoader creates a new module loader
func NewModuleLoader(basePath string) *ModuleLoader {
	return &ModuleLoader{
		cache:            make(map[string]*LoadedModule),
		basePath:         basePath,
		strictSyntaxMode: false, // Default: allow syntactic sugar
	}
}

// SetStrictSyntaxMode enables or disables strict syntax mode
func (ml *ModuleLoader) SetStrictSyntaxMode(strict bool) {
	ml.strictSyntaxMode = strict
}

// SetPackageResolver sets the resolver for pkg/ imports.
func (ml *ModuleLoader) SetPackageResolver(resolver PackageResolver) {
	ml.pkgLoader = resolver
	ml.resetCanonical()
}

// SetPackageResolverAbsentReason records WHY no package resolver could be
// wired, so a failing pkg/ import can report the actual cause instead of
// guessing one. Callers that wire a resolver need not call this.
func (ml *ModuleLoader) SetPackageResolverAbsentReason(reason string) {
	ml.pkgResolverAbsentReason = reason
}

// SetModulePrefixMap sets the module_prefix → package name mapping.
// Input is pkgName → prefix (as built by the pipeline); this method inverts it
// to prefix → []pkgName for fast lookup during bare import resolution.
// Multiple packages may share a prefix; all are stored
// so the resolver can try each until one succeeds. Each list is sorted, so
// which package a shared prefix resolves to does not depend on Go's map
// iteration order — the canonical identity must not either.
func (ml *ModuleLoader) SetModulePrefixMap(prefixMap map[string]string) {
	ml.modulePrefixMap = make(map[string][]string)
	for pkgName, prefix := range prefixMap {
		ml.modulePrefixMap[prefix] = append(ml.modulePrefixMap[prefix], pkgName)
	}
	for _, names := range ml.modulePrefixMap {
		sort.Strings(names)
	}
	ml.resetCanonical()
}

// Preload adds a pre-loaded module to the cache
//
// This is used to inject modules that were already loaded and elaborated
// by the pipeline, avoiding redundant loading and elaboration.
//
// Parameters:
//   - path: The module path
//   - loaded: The LoadedModule with Core AST already populated
func (ml *ModuleLoader) Preload(path string, loaded *LoadedModule) {
	canonicalID := CanonicalModuleID(path)
	ml.cache[canonicalID] = loaded
}

// DeleteCached removes a module from the loader cache, forcing re-load on next access.
// This is used by hot reload to invalidate stale modules.
func (ml *ModuleLoader) DeleteCached(modulePath string) {
	canonicalID := CanonicalModuleID(modulePath)
	delete(ml.cache, canonicalID)
}

// canonicalizeModulePath normalizes import paths
//
// Returns the canonical path.
// Modern pattern: "std/io" → canonical: "std/io"
func canonicalizeModulePath(path string) string {
	// Strip leading "./" or ".\" for cross-platform safety
	path = strings.TrimPrefix(strings.TrimPrefix(path, "./"), ".\\")
	return path
}

// Load loads a module by path
func (ml *ModuleLoader) Load(path string) (*LoadedModule, error) {
	// Canonicalize the import path. Every spelling that resolves to one
	// package module shares ONE identity and ONE cache entry (M1b,
	// canonical_identity.go).
	// An identity an importer's scope already resolved (canonical_scope.go) is
	// loaded as resolved — never re-resolved in the root's scope. Any other
	// path is canonicalised as written by the root.
	canonPath := canonicalizeModulePath(path)
	if _, scoped := ml.resolvedByID[CanonicalModuleID(canonPath)]; !scoped {
		var err error
		if canonPath, err = ml.canonicalImportPath(path); err != nil {
			return nil, err
		}
	}

	// Use canonicalized path for all subsequent operations
	canonicalID := CanonicalModuleID(canonPath)

	// Check cache with canonical ID
	if loaded, ok := ml.cache[canonicalID]; ok {
		return loaded, nil
	}

	// Track search attempts for error reporting
	var searchTrace []string

	// Resolve path and track attempts
	fullPath := ""
	var content []byte // Pre-loaded content (from embedded stdlib fallback)

	// The package whose module this is: its imports are read in its scope.
	owner := ml.currentPackageName

	if res, ok := ml.resolvedByID[canonicalID]; ok {
		// A package module: read the file the identity was derived from.
		fullPath = res.file
		owner = res.pkg
		searchTrace = append(searchTrace, "package("+res.pkg+"): "+res.file)
	} else if strings.HasPrefix(canonPath, "./") || strings.HasPrefix(canonPath, "../") {
		// Try relative path first
		relPath := filepath.Join(ml.basePath, canonPath) + ".ail"
		searchTrace = append(searchTrace, "relative: "+relPath)
		fullPath = relPath
	} else if strings.HasPrefix(canonPath, "pkg/") {
		// External package import — resolve via PackageLoader
		if ml.pkgLoader == nil {
			reason := ml.pkgResolverAbsentReason
			if reason == "" {
				reason = "no package resolver is configured for this compilation"
			}
			return nil, fmt.Errorf("package import %q cannot be resolved: %s", canonPath, reason)
		}
		// Strip pkg/ prefix for the package resolver
		pkgImportPath := strings.TrimPrefix(canonPath, "pkg/")
		resolvedPath, err := ml.pkgLoader.ResolveImport(pkgImportPath)
		if err != nil {
			return nil, fmt.Errorf("failed to resolve package import %q: %w", canonPath, err)
		}
		fullPath = resolvedPath
		searchTrace = append(searchTrace, "package: "+resolvedPath)
	} else if strings.HasPrefix(canonPath, "std/") {
		// Standard library path - use StdlibResolver
		// Initialize resolver lazily if not configured
		if ml.stdlibResolver == nil {
			ml.stdlibResolver = NewStdlibResolver("", false, false)
		}

		// An IMPORT is always a bare module path ("std/io"), but this branch is
		// also reached when a std/ FILE is the entry — `ailang check std/io.ail`
		// or `ailang iface std/io`, which check.go turns into "std/io.ail". That
		// path reached validateModuleName as a module NAME, where the "." in
		// ".ail" fails the [a-zA-Z0-9_/-] guard, so NO file under std/ could be
		// type-checked or introspected at all. (The embedded fallback below then
		// compounded it by looking up "io.ail.ail".) Stripping the extension here
		// cannot mask a legitimate module, because "." is not a valid character
		// in a module name in the first place.
		canonPath = strings.TrimSuffix(canonPath, ".ail")

		// One root per run (M-STDLIB-ROOT-RESOLUTION): the embedded copy is
		// that root when no on-disk stdlib was found, never a per-module fallback.
		resolvedPath, embContent, err := ml.stdlibResolver.ReadStdlib(canonPath)
		if err != nil {
			return nil, err
		}
		fullPath = resolvedPath
		content = embContent
		searchTrace = append(searchTrace, "std: "+resolvedPath)
	} else if strings.HasSuffix(canonPath, ".ail") {
		// Absolute path
		searchTrace = append(searchTrace, "absolute: "+canonPath)
		fullPath = canonPath
	} else if ml.pkgLoader != nil && ml.currentPackageName != "" && pathMatchesPackagePrefix(canonPath, ml.currentPackageName) {
		// Bare canonical self-import: `import sunholo/linkedin/types` from
		// within the `sunholo/linkedin` package. The natural author form —
		// module declarations use this same path. Route through the package
		// resolver's self-reference path so it resolves to the sibling file.
		resolvedPath, err := ml.pkgLoader.ResolveImport(canonPath)
		if err != nil {
			searchTrace = append(searchTrace, "self("+ml.currentPackageName+"): failed: "+err.Error())
			// Don't fall through — if the prefix matches but resolution fails,
			// the author's intent was clear and the surfaced error (e.g. "not
			// in exports list") is more useful than a project-relative miss.
			report := newLDR001(canonicalID, searchTrace, ml.suggestSimilar(path), nil)
			return nil, errors.WrapReport(report)
		}
		fullPath = resolvedPath
		searchTrace = append(searchTrace, "self("+ml.currentPackageName+"): "+resolvedPath)
	} else if ml.pkgLoader != nil && ml.modulePrefixMap != nil {
		// Try module_prefix resolution: bare imports like "docparse/types/document"
		// may be intra-package imports where "docparse" is a module_prefix.
		// Remap to canonical pkg/ path and resolve via the package loader.
		// Multiple packages may share a prefix, so try each until one resolves.
		resolved := false
		firstSeg := canonPath
		if idx := strings.Index(canonPath, "/"); idx >= 0 {
			firstSeg = canonPath[:idx]
		}
		if pkgNames, ok := ml.modulePrefixMap[firstSeg]; ok {
			for _, pkgName := range pkgNames {
				// Remap: "docparse/types/document" → "sunholo/ailang_parse/types/document"
				canonImport := pkgName + strings.TrimPrefix(canonPath, firstSeg)
				resolvedPath, err := ml.pkgLoader.ResolveImport(canonImport)
				if err == nil {
					fullPath = resolvedPath
					searchTrace = append(searchTrace, "prefix("+firstSeg+"→"+pkgName+"): "+resolvedPath)
					resolved = true
					break
				}
				searchTrace = append(searchTrace, "prefix("+firstSeg+"→"+pkgName+"): failed: "+err.Error())
			}
		}
		if !resolved {
			// Fall through to project-relative
			projPath := filepath.Join(ml.basePath, canonPath) + ".ail"
			searchTrace = append(searchTrace, "project: "+projPath)
			fullPath = projPath
		}
	} else {
		// Project-relative - join with basePath for absolute resolution
		projPath := filepath.Join(ml.basePath, canonPath) + ".ail"
		searchTrace = append(searchTrace, "project: "+projPath)
		fullPath = projPath
	}

	// Read file (skip if content already loaded from embedded stdlib). Through
	// the source snapshot when one is enabled (M-EXECUTOR-POLICY-HARDENING M3):
	// admission and execution then see the same bytes for the same path.
	if content == nil {
		var err error
		content, err = ml.SourceOverride.read(fullPath)
		if err != nil {
			if stderrors.Is(err, ErrSourceTooLarge) {
				return nil, err
			}
			// Collect similar module suggestions
			similar := ml.suggestSimilar(path)
			report := newLDR001(canonicalID, searchTrace, similar, nil)
			return nil, errors.WrapReport(report)
		}
	}

	// Parse the exact source snapshot retained on the loaded module. The pointer
	// distinguishes known-empty source from source that was never available.
	sourceText := string(content)
	l := lexer.New(sourceText, fullPath)
	p := parser.New(l)
	p.SetStrictSyntaxMode(ml.strictSyntaxMode)
	file := p.ParseFile()
	// Record the resolved source path on the AST so downstream consumers
	// (e.g., apiserver route filtering, MOD011 collision detection) can
	// distinguish "same file loaded under two canonical IDs" from "two
	// different files claiming the same module header". The parser itself
	// doesn't set this field.
	if file != nil {
		file.Path = fullPath
	}
	if len(p.Errors()) > 0 {
		return nil, &ParseErrors{Path: path, Errs: p.Errors()}
	}

	// Extract imports from the file
	imports, err := ml.extractImportsFor(owner, file)
	if err != nil {
		return nil, err
	}
	// DEBUG: Show imports (commented out - pollutes output for benchmarks)
	//if len(imports) > 0 {
	//	fmt.Printf("DEBUG loader: module %s imports %v\n", path, imports)
	//}

	// M-PRELUDE-OPTION-RESULT: modules implicitly import std/option +
	// std/result so Option/Some/None and Result/Ok/Err resolve with no explicit
	// import. This mutates file.Imports (AST) and the imports slice together, so
	// BOTH the compile pipeline (reads mod.File.Imports) and the runtime (reads
	// LoadedModule.Imports) pick up the implicit deps from this single call-site.
	// Every module but std's (#2371; entry modules only before), lowest
	// precedence, deduped against the user's own imports.
	imports = injectPreludeImports(file, canonicalID, sourceText, imports)

	// Build export table
	exports := ml.buildExports(file)

	// Build types and constructors tables
	types, constructors := ml.buildTypes(file)

	// Note: Core elaboration is done by the runtime to avoid import cycles
	// (elaborate imports loader, so loader can't import elaborate)

	// Cache and return with canonical ID — the canonical spelling's, never
	// the one this call happened to arrive with.
	canonicalID = CanonicalModuleID(canonPath)
	loaded := &LoadedModule{
		Path:          canonicalID, // Store canonical form
		File:          file,
		SourceContent: &sourceText,
		Imports:       imports,
		Exports:       exports,
		Types:         types,
		Constructors:  constructors,
		Core:          nil, // Will be populated by runtime
		Reexports:     buildReexports(file),
	}
	registerDerivedJsonExports(file, loaded) // DERIVE-JSON: encode<T>/decode<T> visible to importers pre-elaboration
	ml.cache[canonicalID] = loaded
	ml.recordIdentity(canonicalID, fullPath)

	return loaded, nil
}

// resolvePath resolves a module path to a file path.
//
// A std/ path goes through the SAME StdlibResolver Load uses, which reads the one
// stdlib root of the process (internal/stdlibroot: flag, AILANG_STDLIB_PATH,
// ./std, binary-relative, user and system dirs, then the embedded copy). Until M-V1-SIMPLIFY-S4 M1 this function had its own second
// implementation — AILANG_STDLIB_PATH else "." — so with the variable unset it
// named `./std/<module>.ail` relative to whatever the process cwd happened to
// be: a stale cwd meant the wrong stdlib, or a path to nothing, with no error.
// No caller wants "."; an unresolvable stdlib module is an error here exactly
// as it is in Load.
func (ml *ModuleLoader) resolvePath(path string) (string, error) {
	// If path already ends with .ail, use it as-is (absolute)
	if strings.HasSuffix(path, ".ail") {
		return path, nil
	}

	// Handle explicit relative imports (starts with ./ or ../)
	if strings.HasPrefix(path, "./") || strings.HasPrefix(path, "../") {
		return filepath.Join(ml.basePath, path) + ".ail", nil
	}

	// Handle standard library imports (always relative to the std root the
	// resolver finds — never the cwd)
	if strings.HasPrefix(path, "std/") {
		if ml.stdlibResolver == nil {
			ml.stdlibResolver = NewStdlibResolver("", false, false)
		}
		return ml.stdlibResolver.ResolveStdlib(path)
	}

	// Default: treat as project-relative (join with basePath)
	// Example: "examples/v3_3/math/gcd" → "/abs/path/examples/v3_3/math/gcd.ail"
	return filepath.Join(ml.basePath, path) + ".ail", nil
}

// CanonicalModuleID returns the canonical module ID for a path
// Canonical form: repo-relative, forward slashes, no .ail extension
func CanonicalModuleID(p string) string {
	// Clean the path first
	p = filepath.Clean(p)

	// Remove .ail extension if present
	p = strings.TrimSuffix(p, ".ail")

	// Normalize to forward slashes (cross-platform)
	p = strings.ReplaceAll(p, "\\", "/")

	// Remove leading ./ if present
	p = strings.TrimPrefix(p, "./")

	// Remove leading / for absolute paths (make repo-relative)
	p = strings.TrimPrefix(p, "/")

	return p
}

// buildExports builds the export table for a module
func (ml *ModuleLoader) buildExports(file *ast.File) map[string]*ast.FuncDecl {
	exports := make(map[string]*ast.FuncDecl)

	// For now, just export all functions (since we don't have export declarations yet)
	// TODO: Once we have export declarations, use those
	for _, fn := range file.Funcs {
		// Export all public (non-underscore) functions
		if !strings.HasPrefix(fn.Name, "_") {
			exports[fn.Name] = fn
		}
	}

	return exports
}

// buildTypes extracts type declarations and constructors from a module
func (ml *ModuleLoader) buildTypes(file *ast.File) (map[string]*ast.TypeDecl, map[string]string) {
	types := make(map[string]*ast.TypeDecl)
	constructors := make(map[string]string) // ctor name -> type name

	// Check both Decls and Statements for type declarations
	allDecls := append(file.Decls, file.Statements...)
	for _, decl := range allDecls {
		if typeDecl, ok := decl.(*ast.TypeDecl); ok {
			// Only export if marked as exported
			if typeDecl.Exported {
				types[typeDecl.Name] = typeDecl

				// Extract constructors from algebraic types
				if algType, ok := typeDecl.Definition.(*ast.AlgebraicType); ok {
					for _, ctor := range algType.Constructors {
						constructors[ctor.Name] = typeDecl.Name
					}
				}
			}
		}
	}

	return types, constructors
}

// GetExport retrieves an exported symbol from a module
// Returns (nil, nil) if the symbol is a type or constructor (not a function)
func (ml *ModuleLoader) GetExport(modulePath, symbol string) (*ast.FuncDecl, error) {
	return ml.getExport(modulePath, "", symbol)
}

// GetImportExport is GetExport for one import declaration: an IMP010 names
// the canonical module and, when the loader rewrote it, the spelling the
// author wrote (M1b).
func (ml *ModuleLoader) GetImportExport(imp *ast.ImportDecl, symbol string) (*ast.FuncDecl, error) {
	return ml.getExport(imp.Path, imp.WrittenPath, symbol)
}

func (ml *ModuleLoader) getExport(modulePath, written, symbol string) (*ast.FuncDecl, error) {
	module, err := ml.Load(modulePath)
	if err != nil {
		// If Load() returned a LoaderReport, pass it through
		return nil, err
	}

	// Check if it's a function export
	decl, ok := module.Exports[symbol]
	if ok {
		return decl, nil
	}

	// Check if it's a type name - return nil (not an error, just not a function).
	// Builtin structural types (Map, Array) are declared by no module but owned by
	// one; importing them from it is a no-op.
	if _, isType := module.Types[symbol]; isType || types.IsStructuralTypeOf(symbol, modulePath) {
		return nil, nil
	}

	// Check if it's a constructor - return nil (not an error, just not a function)
	if _, isCtor := module.Constructors[symbol]; isCtor {
		return nil, nil
	}

	// Symbol not found at all - build error report
	var available []string
	for name := range module.Exports {
		available = append(available, name)
	}
	for name := range module.Types {
		available = append(available, name+" (type)")
	}
	for name := range module.Constructors {
		available = append(available, name+" (ctor)")
	}
	sort.Strings(available)

	// Return structured error report (wrapped)
	errReport := newIMP010Loader(symbol, modulePath, available, nil)
	if written != "" && written != modulePath {
		errReport.Message = strings.Replace(errReport.Message,
			"'"+modulePath+"'", "'"+DisplayModule(modulePath, written)+"'", 1)
		errReport.Data["import_spelling"] = written
	}
	return nil, errors.WrapReport(errReport)
}

// LoadAll loads a module and all its transitive dependencies
func (ml *ModuleLoader) LoadAll(roots []string) (map[string]*LoadedModule, error) {
	modules := make(map[string]*LoadedModule)
	visited := make(map[string]bool)
	var searchTrace []string

	// DFS to load all dependencies
	var loadDeps func(path string) error
	loadDeps = func(path string) error {
		// Skip if already visited
		if visited[path] {
			return nil
		}
		visited[path] = true

		// Track search attempt
		searchTrace = append(searchTrace, fmt.Sprintf("Loading module: %s", path))

		// Load the module
		module, err := ml.Load(path)
		if err != nil {
			// Search trace is internal debugging info — only show with DEBUG_LOADER=1
			if os.Getenv("DEBUG_LOADER") == "1" {
				fmt.Fprintf(os.Stderr, "[debug-loader] search trace: %v\n", searchTrace)
			}
			return fmt.Errorf("failed to load %s: %w", path, err)
		}
		// Store with canonical ID (module.Path), not input path
		modules[module.Path] = module

		// Load its dependencies
		for _, dep := range module.Imports {
			searchTrace = append(searchTrace, fmt.Sprintf("  -> dependency: %s", dep))
			if err := loadDeps(dep); err != nil {
				return err
			}
		}

		return nil
	}

	// Load all root modules and their dependencies
	for _, root := range roots {
		if err := loadDeps(root); err != nil {
			return nil, err
		}
	}
	if err := resolveReexports(modules); err != nil {
		return nil, err
	}
	return modules, nil
}

// extractImports extracts module paths from import declarations.
// Relative imports (./...) are normalized to canonical pkg/ paths using the
// current module's declaration. The AST's imp.Path is updated in-place so all
// downstream pipeline stages see the canonical identity (not the relative syntax).
// The spellings are read in the root package's scope; Load uses
// extractImportsFor with the package the module belongs to.
func (ml *ModuleLoader) extractImports(file *ast.File) ([]string, error) {
	return ml.extractImportsFor(ml.currentPackageName, file)
}

// extractImportsFor is extractImports for a module of package owner. An
// import that fails in owner's scope (canonical_scope.go) is an error.
func (ml *ModuleLoader) extractImportsFor(owner string, file *ast.File) ([]string, error) {
	var imports []string
	for _, imp := range file.Imports {
		// Normalize relative imports: ./plan → pkg/vendor/name/plan
		// Update imp.Path in-place so pipeline import resolution uses canonical paths
		if imp.IsRelative && file.Module != nil {
			canonical := NormalizeRelativeImport(file.Module.Path, imp.RelativePath)
			if canonical != "" {
				imp.Path = "pkg/" + canonical
				// Also mark as package import so the loader routes correctly
				imp.IsPackage = true
				parts := strings.SplitN(canonical, "/", 3)
				if len(parts) >= 2 {
					imp.PackageName = parts[0] + "/" + parts[1]
				}
			}
		}
		// module_prefix and bare self-import spellings get the same treatment:
		// the AST carries the canonical identity, WrittenPath the spelling (M1b).
		if err := ml.canonicalizeImportDecl(owner, imp); err != nil {
			return nil, err
		}
		imports = append(imports, imp.Path)
	}
	return imports, nil
}

// NormalizeRelativeImport resolves a relative import against the current module's
// canonical path. This is module-space resolution, not filesystem resolution.
//
// If current module is "sunholo/billing_entitlements/entitlement" and relative is "plan",
// the result is "sunholo/billing_entitlements/plan".
//
// If relative contains "/" (e.g., "sub/bar"), it resolves to the same prefix:
// "sunholo/billing_entitlements/sub/bar".
func NormalizeRelativeImport(currentModulePath, relativePath string) string {
	// Strip last segment (current module name) to get the prefix
	lastSlash := strings.LastIndex(currentModulePath, "/")
	if lastSlash == -1 {
		// Single-segment module path — relative resolves to same level
		return relativePath
	}
	prefix := currentModulePath[:lastSlash]
	return prefix + "/" + relativePath
}

// LoadInterface loads just the interface of a module (for the linker)
func (ml *ModuleLoader) LoadInterface(modulePath string) (*iface.Iface, error) {
	module, err := ml.Load(modulePath)
	if err != nil {
		return nil, err
	}

	// If the interface is already built, return it
	if module.Iface != nil {
		return module.Iface, nil
	}

	// Otherwise, we need to build it (requires type checking)
	// This will be done by the pipeline
	return nil, fmt.Errorf("interface not yet built for module %s", modulePath)
}

// EvaluateExport evaluates a specific export from a module
func (ml *ModuleLoader) EvaluateExport(ref core.GlobalRef) (eval.Value, error) {
	_, err := ml.Load(ref.Module)
	if err != nil {
		return nil, err
	}

	// This requires the module to be compiled and evaluated
	// The pipeline will handle this
	return nil, fmt.Errorf("export evaluation not yet implemented for %s.%s", ref.Module, ref.Name)
}

// NormalizeContent normalizes file content (CRLF, BOM, etc.)
func (ml *ModuleLoader) NormalizeContent(content []byte) []byte {
	// Remove BOM if present
	if bytes.HasPrefix(content, []byte{0xEF, 0xBB, 0xBF}) {
		content = content[3:]
	}

	// Normalize line endings (CRLF -> LF)
	content = bytes.ReplaceAll(content, []byte("\r\n"), []byte("\n"))
	content = bytes.ReplaceAll(content, []byte("\r"), []byte("\n"))

	return content
}

// CanonicalPath returns the canonical path for a module
func (ml *ModuleLoader) CanonicalPath(path string) (string, error) {
	// Resolve to absolute path
	fullPath, err := ml.resolvePath(path)
	if err != nil {
		return "", err
	}

	// Get canonical path (resolves symlinks, etc.)
	canonical, err := filepath.EvalSymlinks(fullPath)
	if err != nil {
		// If file doesn't exist yet, just clean the path
		canonical = filepath.Clean(fullPath)
	}

	// Convert back to module path format
	// Remove .ail extension and base path
	canonical = strings.TrimSuffix(canonical, ".ail")
	if strings.HasPrefix(canonical, ml.basePath) {
		canonical = strings.TrimPrefix(canonical, ml.basePath)
		canonical = strings.TrimPrefix(canonical, "/")
	}

	return canonical, nil
}

// IsTempPath returns true if the given path is in a temporary directory.
// This is used for relaxed module matching - files in temp directories
// are allowed to have mismatched module declarations.
//
// Detection is conservative: if uncertain, returns false (doesn't auto-relax).
//
// Patterns detected:
//   - os.TempDir() prefix (cross-platform)
//   - /tmp/ prefix (Unix)
//   - /var/folders/ prefix (macOS)
//   - Windows %TEMP% prefix
//   - Canonical paths starting with "tmp/" (after CanonicalModuleID strips leading /)
func IsTempPath(path string) bool {
	// First check for canonical paths that were originally in /tmp/
	// CanonicalModuleID strips leading "/" so /tmp/foo becomes tmp/foo
	if strings.HasPrefix(path, "tmp/") || path == "tmp" {
		return true
	}

	// Check for /var/folders/ canonical paths (macOS)
	if strings.HasPrefix(path, "var/folders/") {
		return true
	}

	// Normalize path for comparison
	absPath, err := filepath.Abs(path)
	if err != nil {
		// If we can't resolve the path, be conservative
		return false
	}

	// Check os.TempDir() first (cross-platform). On Windows this IS the
	// %TMP%-then-%TEMP% lookup, so there is no separate Windows branch
	// (M-V1-SIMPLIFY-S4 M4: the two reads it duplicated were the last
	// os.Getenv calls in the loader).
	tempDir := os.TempDir()
	if strings.HasPrefix(absPath, tempDir) {
		return true
	}

	// Platform-specific patterns
	if runtime.GOOS != "windows" {
		// Unix-like systems
		// Check /tmp/ prefix
		if strings.HasPrefix(absPath, "/tmp/") || absPath == "/tmp" {
			return true
		}

		// Check /var/folders/ prefix (macOS temp directories)
		if strings.HasPrefix(absPath, "/var/folders/") {
			return true
		}
	}

	return false
}

// ParseErrors is the error of a module that does not parse: every parser
// error, in order. Its text is unchanged ("parse errors in <path>:" and each
// error, preserving custom .Error() methods such as ParserError's
// suggestions), and it unwraps to the errors themselves, so errors.As finds
// the first *parser.ParserError and `check --json` reports its PAR_ code
// instead of the generic "ERROR".
type ParseErrors struct {
	Path string
	Errs []error
}

func (e *ParseErrors) Error() string {
	msgs := make([]string, len(e.Errs))
	for i, err := range e.Errs {
		msgs[i] = err.Error()
	}
	return fmt.Sprintf("parse errors in %s:\n%s", e.Path, strings.Join(msgs, "\n\n"))
}

// Unwrap exposes every parser error to errors.Is/As.
func (e *ParseErrors) Unwrap() []error { return e.Errs }
