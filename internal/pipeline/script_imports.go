package pipeline

import (
	"path/filepath"
	"sort"

	"github.com/sunholo-data/ailang/internal/elaborate"
	"github.com/sunholo-data/ailang/internal/loader"
)

// detectScriptImports is MOD018 (#2548 review): no module may import a
// script, a file whose top level evaluates an expression
// (elaborate.ScriptExpr). The runtime loads an imported file by binding its
// top level, so the script's expression either crashed the importer's `run`
// ("unexpected module-level expression type") or bound a let…in's name.
// Checked once the import closure is loaded, before anything compiles, in
// module order then import order. Implicit (prelude) imports name std
// modules, which are never scripts.
func detectScriptImports(modules map[string]*loader.LoadedModule) error {
	ids := make([]string, 0, len(modules))
	for id := range modules {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	for _, id := range ids {
		mod := modules[id]
		if mod == nil || mod.File == nil {
			continue
		}
		for _, imp := range mod.File.Imports {
			if imp == nil || imp.Implicit {
				continue
			}
			target := modules[imp.Path]
			if target == nil {
				target = modules[loader.CanonicalModuleID(imp.Path)]
			}
			if target == nil || target.File == nil {
				continue
			}
			if expr := elaborate.ScriptExpr(target.File); expr != nil {
				return elaborate.ImportScriptError(mod.File.Path, imp, scriptPath(target), expr)
			}
		}
	}
	return nil
}

// scriptPath names an imported script cleanly: prefer a relative file path
// (as the author sees it), otherwise the module ID when the file path is
// absolute (e.g. package imports loaded from a cache or temp directory).
func scriptPath(m *loader.LoadedModule) string {
	if m.File != nil && m.File.Path != "" && !filepath.IsAbs(m.File.Path) {
		return m.File.Path
	}
	if m.Path != "" {
		return m.Path
	}
	if m.File != nil {
		return m.File.Path
	}
	return ""
}
