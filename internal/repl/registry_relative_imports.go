package repl

import (
	"path"
	"strings"

	"github.com/sunholo-data/ailang/internal/ast"
)

// resolveRelativeImports rewrites relative imports (./foo, ../bar) in file to
// canonical module paths relative to the importing module's directory, matching
// the CLI loader's module-space semantics (#2597).
//
// If the importing module is "demo/bar" and imports "./foo", the resolved path
// is "demo/foo" (or "pkg/demo/foo" if that is how the dependency is registered).
// Likewise, "pkg/demo/bar" importing "./foo" resolves to "pkg/demo/foo" (or
// "demo/foo" if registered without the "pkg/" prefix).
//
// The author's original spelling is preserved in imp.WrittenPath for diagnostics.
func (mr *ModuleRegistry) resolveRelativeImports(name string, file *ast.File) {
	if file == nil || len(file.Imports) == 0 {
		return
	}
	mr.mu.RLock()
	defer mr.mu.RUnlock()

	for _, imp := range file.Imports {
		if imp == nil || imp.Implicit {
			continue
		}
		if !imp.IsRelative && !strings.HasPrefix(imp.Path, "./") && !strings.HasPrefix(imp.Path, "../") {
			continue
		}

		resolved := mr.resolveRelativeImportPath(name, file.Module, imp.Path)
		if resolved == "" || resolved == imp.Path {
			continue
		}
		if imp.WrittenPath == "" {
			imp.WrittenPath = imp.Path
		}
		imp.Path = resolved
		if strings.HasPrefix(resolved, "pkg/") {
			imp.IsPackage = true
			rest := strings.TrimPrefix(resolved, "pkg/")
			parts := strings.SplitN(rest, "/", 3)
			if len(parts) >= 2 {
				imp.PackageName = parts[0] + "/" + parts[1]
			}
		} else {
			imp.IsPackage = false
			imp.PackageName = ""
		}
	}
}

func (mr *ModuleRegistry) resolveRelativeImportPath(modName string, modDecl *ast.ModuleDecl, rawPath string) string {
	candidates := make([]string, 0, 2)
	if modName != "" {
		candidates = append(candidates, joinRelativeModulePath(modName, rawPath))
	}
	if modDecl != nil && modDecl.Path != "" && modDecl.Path != modName {
		candidates = append(candidates, joinRelativeModulePath(modDecl.Path, rawPath))
	}
	if len(candidates) == 0 {
		return rawPath
	}

	// Prefer an exact or pkg/-prefixed match that is already loaded in the registry.
	for _, cand := range candidates {
		if cand == "" {
			continue
		}
		if _, ok := mr.modules[cand]; ok {
			return cand
		}
		if strings.HasPrefix(cand, "pkg/") {
			bare := strings.TrimPrefix(cand, "pkg/")
			if _, ok := mr.modules[bare]; ok {
				return bare
			}
		} else {
			withPkg := "pkg/" + cand
			if _, ok := mr.modules[withPkg]; ok {
				return withPkg
			}
		}
	}

	// No loaded module matched yet — return the primary canonical path so
	// diagnostics report the resolved module identity rather than raw "./foo".
	return candidates[0]
}

// joinRelativeModulePath resolves rawPath (e.g. "./foo", "../sibling/baz")
// against importingMod's directory using forward-slash module-space semantics.
func joinRelativeModulePath(importingMod, rawPath string) string {
	base := strings.ReplaceAll(importingMod, "\\", "/")
	rel := strings.ReplaceAll(rawPath, "\\", "/")
	dir := path.Dir(base)
	return path.Clean(path.Join(dir, rel))
}
