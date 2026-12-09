package testing

import (
	"path/filepath"
	"strings"

	"github.com/sunholo-data/ailang/internal/ast"
	"github.com/sunholo-data/ailang/internal/pkg"
)

// namedTestLoaderDir is the directory a named-test body's imports resolve from.
//
// Inside a package (an ailang.toml at or above the file) it is the file's own
// directory, as before: the manifest says where every module lives.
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
	if file == nil || file.Module == nil || pkg.FindManifest(dir) != "" {
		return dir
	}
	if root, ok := moduleRoot(modulePath, file.Module.Path); ok {
		return root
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
