package loader

import (
	"fmt"
	"strings"
	"testing"

	"github.com/sunholo-data/ailang/internal/ast"
)

// internalMockResolver implements PackageResolver, PackageLayoutResolver, and
// InternalPackageResolver with explicit export gating.
type internalMockResolver struct {
	layouts map[string]struct {
		dir, prefix string
		deps        []string
	}
	files    map[string]string
	exported map[string]bool
}

func (r *internalMockResolver) ResolveImport(importPath string) (string, error) {
	if !r.exported[importPath] {
		return "", fmt.Errorf("module %q is not exported", importPath)
	}
	f, ok := r.files[importPath]
	if !ok {
		return "", fmt.Errorf("module %q not found", importPath)
	}
	return f, nil
}

func (r *internalMockResolver) ResolveInternalImport(importPath string) (string, error) {
	f, ok := r.files[importPath]
	if !ok {
		return "", fmt.Errorf("module %q not found", importPath)
	}
	return f, nil
}

func (r *internalMockResolver) PackageLayout(pkgName string) (dir, prefix string, deps []string, ok bool) {
	l, found := r.layouts[pkgName]
	return l.dir, l.prefix, l.deps, found
}

// #2614: A relative ./ import resolves an unexported sibling inside the same
// package, while an explicit pkg/ import from the same or another package is
// still rejected — even after the relative import populated resolvedByID.
func TestRelativeImportAllowsPrivateSiblingButBlocksPkgImport(t *testing.T) {
	rootDir := t.TempDir()
	depDir := t.TempDir()
	privFile := writeModule(t, rootDir, "_fixtures.ail", "module probe/fixt/_fixtures\nexport func config() -> int = 42\n")
	depPriv := writeModule(t, depDir, "_internal.ail", "module dep/pkg/_internal\nexport func secret() -> int = 7\n")

	res := &internalMockResolver{
		layouts: map[string]struct {
			dir, prefix string
			deps        []string
		}{
			"probe/fixt": {dir: rootDir, deps: []string{"dep/pkg"}},
			"dep/pkg":    {dir: depDir},
		},
		files: map[string]string{
			"probe/fixt/_fixtures": privFile,
			"dep/pkg/_internal":    depPriv,
		},
		exported: map[string]bool{},
	}
	ml := NewModuleLoader(rootDir)
	ml.SetPackageResolver(res)
	ml.SetCurrentPackageName("probe/fixt")

	// Root package test module uses `./_fixtures`.
	testFile := &ast.File{
		Module: &ast.ModuleDecl{Path: "probe/fixt/lib_test"},
		Imports: []*ast.ImportDecl{
			{Path: "./_fixtures", IsRelative: true, RelativePath: "_fixtures"},
		},
	}
	got, err := ml.extractImportsFor("probe/fixt", testFile)
	if err != nil {
		t.Fatalf("root relative import of private sibling failed: %v", err)
	}
	if got[0] != "probe/fixt/_fixtures" {
		t.Fatalf("got %q, want probe/fixt/_fixtures", got[0])
	}
	if testFile.Imports[0].WrittenPath != "./_fixtures" {
		t.Fatalf("WrittenPath = %q, want ./_fixtures", testFile.Imports[0].WrittenPath)
	}
	if _, err := ml.Load(got[0]); err != nil {
		t.Fatalf("Load(%q) failed: %v", got[0], err)
	}

	// Dependency uses `./_internal` inside dep/pkg.
	depFile := &ast.File{
		Module: &ast.ModuleDecl{Path: "dep/pkg/lib"},
		Imports: []*ast.ImportDecl{
			{Path: "./_internal", IsRelative: true, RelativePath: "_internal"},
		},
	}
	depGot, err := ml.extractImportsFor("dep/pkg", depFile)
	if err != nil {
		t.Fatalf("dep relative import of private sibling failed: %v", err)
	}
	if depGot[0] != "pkg/dep/pkg/_internal" {
		t.Fatalf("got %q, want pkg/dep/pkg/_internal", depGot[0])
	}

	// Root importing pkg/dep/pkg/_internal explicitly MUST still be rejected
	// even though dep/pkg already loaded it into resolvedByID via `./_internal`.
	extFile := &ast.File{
		Module: &ast.ModuleDecl{Path: "probe/fixt/caller"},
		Imports: []*ast.ImportDecl{
			{Path: "pkg/dep/pkg/_internal", IsPackage: true, PackageName: "dep/pkg"},
		},
	}
	_, err = ml.extractImportsFor("probe/fixt", extFile)
	if err == nil || !strings.Contains(err.Error(), "not exported") {
		t.Fatalf("explicit pkg/ import of unexported dep module: err=%v, want 'not exported'", err)
	}
}
