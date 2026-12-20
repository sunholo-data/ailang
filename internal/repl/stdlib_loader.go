package repl

import (
	"fmt"
	"strings"

	"github.com/sunholo-data/ailang/internal/lexer"
	"github.com/sunholo-data/ailang/internal/parser"
	"github.com/sunholo-data/ailang/std"
)

// LoadEmbeddedStdlibModule loads a std/* module and its transitive std/*
// dependencies from the embedded stdlib filesystem into registry.
// Already-loaded modules are returned directly without recompilation.
func LoadEmbeddedStdlibModule(registry *ModuleRegistry, module string) (*RegisteredModule, error) {
	if registry == nil {
		return nil, fmt.Errorf("module registry is nil")
	}
	if mod, ok := registry.GetModule(module); ok {
		return mod, nil
	}
	visiting := make(map[string]bool)
	return loadEmbeddedStdlibRecursive(registry, module, visiting)
}

func loadEmbeddedStdlibRecursive(registry *ModuleRegistry, module string, visiting map[string]bool) (*RegisteredModule, error) {
	if mod, ok := registry.GetModule(module); ok {
		return mod, nil
	}
	if !strings.HasPrefix(module, "std/") {
		return nil, fmt.Errorf("not a stdlib module: %s", module)
	}
	if visiting[module] {
		return nil, fmt.Errorf("cyclic stdlib import involving %s", module)
	}
	visiting[module] = true
	defer delete(visiting, module)

	relPath := strings.TrimPrefix(module, "std/") + ".ail"
	content, err := std.FS.ReadFile(relPath)
	if err != nil {
		return nil, fmt.Errorf("unknown stdlib module %s", module)
	}
	src := string(content)

	// Load transitive std/* imports before compiling this module.
	p := parser.New(lexer.New(src, relPath))
	prog := p.Parse()
	if len(p.Errors()) > 0 {
		return nil, fmt.Errorf("parse error in %s: %s", module, p.Errors()[0])
	}
	if prog != nil && prog.File != nil {
		for _, imp := range prog.File.Imports {
			if imp.Path == "std/prelude" || !strings.HasPrefix(imp.Path, "std/") {
				continue
			}
			if _, ok := registry.GetModule(imp.Path); ok {
				continue
			}
			if _, err := loadEmbeddedStdlibRecursive(registry, imp.Path, visiting); err != nil {
				return nil, fmt.Errorf("dependency %s of %s: %w", imp.Path, module, err)
			}
		}
	}

	if _, err := registry.LoadModule(module, src); err != nil {
		return nil, err
	}
	mod, ok := registry.GetModule(module)
	if !ok {
		return nil, fmt.Errorf("module %s failed to register after loading", module)
	}
	return mod, nil
}
