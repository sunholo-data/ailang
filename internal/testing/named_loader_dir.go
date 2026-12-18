package testing

import (
	"path/filepath"
	"strings"

	"github.com/sunholo-data/ailang/internal/ast"
	"github.com/sunholo-data/ailang/internal/pkg"
)

// namedTestLoaderDir is the directory a named-test body's imports resolve from.
//
// Inside a package (an ailang.toml at or above the file) it is the manifest's
// directory (the package/project root), NOT the file's own subdirectory:
// `packageSearchDir` still finds the manifest there, flat packages have
// manifestDir == filepath.Dir(modulePath), and subdirectory modules importing a
// sibling by project-relative path (e.g. `import repro/sub` from
// `repro/main_test_gaps.ail`) resolve against the project root just as
// `ailang check` does.
//
// Outside a package a canonical import such as `tools/gate/rules` is resolved
// against the loader base, so the base must be the module ROOT that the file's
// own `module` line implies: for /repo/tools/gate/rules_test.ail declaring
// `module tools/gate/rules_test`, that is /repo. With the file's directory as
// the base the import looked for /repo/tools/gate/tools/gate/rules.ail, so
// every named test that imported a sibling module failed with LDR001 while
// `ailang check` and the file's inline tests, resolving from the root, passed.
//
// When the declared path does not match the file's location, nothing implies a
// root and the file's directory is kept.
func namedTestLoaderDir(modulePath string, file *ast.File) string {
	dir := filepath.Dir(modulePath)
	if manifestDir := pkg.FindManifest(dir); manifestDir != "" {
		return manifestDir
	}
	if file != nil && file.Module != nil {
		if root, ok := moduleRoot(modulePath, file.Module.Path); ok {
			return root
		}
	}
	return dir
}

// moduleRoot returns the directory that holds module `declared` when it lives
// at filePath, e.g. ("/repo/a/b.ail", "a/b") → "/repo".
func moduleRoot(filePath, declared string) (string, bool) {
	abs, err := filepath.Abs(filePath)
	if err != nil || declared == "" {
		return "", false
	}
	stem := filepath.ToSlash(strings.TrimSuffix(abs, ".ail"))
	if !strings.HasSuffix(stem, "/"+declared) {
		return "", false
	}
	return filepath.FromSlash(strings.TrimSuffix(stem, "/"+declared)), true
}
