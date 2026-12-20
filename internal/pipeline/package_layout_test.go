package pipeline

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/sunholo-data/ailang/internal/ast"
	"github.com/sunholo-data/ailang/internal/loader"
)

// TestDeclaredModuleMatchesPackageLayout_AbsoluteEntryFromAnyCwd pins the
// defect email-parse measured on 2026-09-18: an installed [bin] shim runs
// `ailang run --package-dir <pkg> /abs/path/cli.ail`, CanonicalModuleID strips
// the leading "/", and the layout check then rooted the id at the caller's cwd
// — so the shim passed MOD010 from `/` and failed from everywhere else.
//
// The package deliberately sits under t.TempDir(): this function is called
// BEFORE the temp-path relaxation, so it must answer correctly on its own.
func TestDeclaredModuleMatchesPackageLayout_AbsoluteEntryFromAnyCwd(t *testing.T) {
	pkgDir := filepath.Join(t.TempDir(), "greeter")
	if err := os.MkdirAll(pkgDir, 0o755); err != nil {
		t.Fatal(err)
	}
	manifest := "[package]\nname = \"test/greeter\"\nversion = \"0.1.0\"\nedition = \"1\"\n[exports]\nmodules = [\"test/greeter/cli\"]\n"
	if err := os.WriteFile(filepath.Join(pkgDir, "ailang.toml"), []byte(manifest), 0o644); err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(pkgDir, "cli.ail")
	if err := os.WriteFile(file, []byte("module test/greeter/cli\nexport func main() -> () ! {IO} = ()\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	// A cwd that is neither "/" nor the package: the only cwd the old code
	// got right was "/".
	elsewhere := t.TempDir()
	cwd, _ := os.Getwd()
	if err := os.Chdir(elsewhere); err != nil {
		t.Fatal(err)
	}
	defer os.Chdir(cwd)

	modID := loader.CanonicalModuleID(file)
	if strings.HasPrefix(modID, "/") {
		t.Fatalf("premise: CanonicalModuleID keeps the leading slash (%q); the fallback below is then untested", modID)
	}

	// With the real file path (what the pipeline passes).
	if !declaredModuleMatchesPackageLayout(pkgDir, "test/greeter/cli", modID, file) {
		t.Errorf("absolute entry with file path must match the package layout from cwd %s", elsewhere)
	}
	// Without it: the stripped id alone must still resolve by reattaching "/".
	if !declaredModuleMatchesPackageLayout(pkgDir, "test/greeter/cli", modID, "") {
		t.Errorf("stripped absolute id must match by reattaching the leading slash")
	}
	// A cwd-relative id is still honoured (check --package from inside the package).
	if err := os.Chdir(pkgDir); err != nil {
		t.Fatal(err)
	}
	if !declaredModuleMatchesPackageLayout(pkgDir, "test/greeter/cli", "cli", "") {
		t.Errorf("relative id from inside the package must match")
	}
	// And a wrong declaration is still a mismatch.
	if declaredModuleMatchesPackageLayout(pkgDir, "test/greeter/other", modID, file) {
		t.Errorf("a module declared elsewhere must not match")
	}
}

// TestValidateModulePath_SingleFileInsidePackage pins the stapledons-godot
// report (2026-10-06): `ailang check sim/solar_departure_test.ail` from the
// repo root failed MOD010 for a module `check --package sim` accepts, because
// without --package the declared path was compared with the cwd-relative
// file path. The nearest ailang.toml above the file now decides. Paths are
// cwd-relative, as the CLI passes them, which also keeps the temp-dir MOD010
// relaxation out of the way so the strict branch is what is tested.
func TestValidateModulePath_SingleFileInsidePackage(t *testing.T) {
	// Not t.TempDir(): on Linux that is under /tmp, which IsTempPath always
	// relaxes, so the premise check below failed on every CI run. The user
	// cache dir is outside every temp root IsTempPath knows.
	cacheDir, err := os.UserCacheDir()
	if err != nil {
		t.Skipf("no user cache dir: %v", err)
	}
	if err := os.MkdirAll(cacheDir, 0o755); err != nil {
		t.Fatal(err)
	}
	root, err := os.MkdirTemp(cacheDir, "ailang-layout-test-")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(root) })
	if loader.IsTempPath(root) {
		t.Skipf("user cache dir %s is under a temp root here", root)
	}
	pkgDir := filepath.Join(root, "sim")
	if err := os.MkdirAll(pkgDir, 0o755); err != nil {
		t.Fatal(err)
	}
	manifest := "[package]\nname = \"stapledons/sim\"\nversion = \"0.1.0\"\nedition = \"1\"\n"
	if err := os.WriteFile(filepath.Join(pkgDir, "ailang.toml"), []byte(manifest), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(pkgDir, "x_test.ail"), []byte("module stapledons/sim/x_test\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	cases := []struct {
		cwd, file, declared string
		ok                  bool
	}{
		{root, "sim/x_test.ail", "stapledons/sim/x_test", true}, // repo root
		{pkgDir, "x_test.ail", "stapledons/sim/x_test", true},   // inside the package
		{root, "sim/x_test.ail", "stapledons/sim/other", false}, // wrong name still fails
		{root, "sim/x_test.ail", "sim/x_test", true},            // cwd-relative form unchanged
	}
	cwd, _ := os.Getwd()
	defer os.Chdir(cwd)
	for _, c := range cases {
		if err := os.Chdir(c.cwd); err != nil {
			t.Fatal(err)
		}
		if loader.IsTempPath(c.file) {
			t.Fatalf("premise: %q counts as a temp path, so MOD010 would be relaxed", c.file)
		}
		mod := &loader.LoadedModule{File: &ast.File{Path: c.file, Module: &ast.ModuleDecl{Path: c.declared}}}
		err := validateModulePath(mod, strings.TrimSuffix(c.file, ".ail"), &Config{})
		if got := err == nil; got != c.ok {
			t.Errorf("cwd=%s file=%s module %s: ok=%v, want %v (err=%v)", filepath.Base(c.cwd), c.file, c.declared, got, c.ok, err)
		}
	}
}

// TestValidateModulePath_AbsolutePathMatchesRoot pins #2615: an absolute (or
// outside-cwd) path to a correctly named module must match relative to the
// nearest upward ailang.toml, repository root (.git), or cwd, while genuine
// mismatches still fail MOD010.
func TestValidateModulePath_AbsolutePathMatchesRoot(t *testing.T) {
	cacheDir, err := os.UserCacheDir()
	if err != nil {
		t.Skipf("no user cache dir: %v", err)
	}
	if err := os.MkdirAll(cacheDir, 0o755); err != nil {
		t.Fatal(err)
	}
	root, err := os.MkdirTemp(cacheDir, "ailang-mod010-abs-")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(root) })
	if loader.IsTempPath(root) {
		t.Skipf("user cache dir %s is under a temp root here", root)
	}

	// Fake git repo root with examples/runnable/hello.ail
	repoDir := filepath.Join(root, "repo")
	helloDir := filepath.Join(repoDir, "examples", "runnable")
	if err := os.MkdirAll(filepath.Join(repoDir, ".git"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(helloDir, 0o755); err != nil {
		t.Fatal(err)
	}
	helloFile := filepath.Join(helloDir, "hello.ail")
	if err := os.WriteFile(helloFile, []byte("module examples/runnable/hello\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	// Separate project with ailang.toml (no .git)
	projDir := filepath.Join(root, "proj")
	subDir := filepath.Join(projDir, "src")
	if err := os.MkdirAll(subDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(projDir, "ailang.toml"), []byte("[package]\nname = \"acme/proj\"\nversion = \"0.1.0\"\nedition = \"1\"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	projFile := filepath.Join(subDir, "helper.ail")
	if err := os.WriteFile(projFile, []byte("module src/helper\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	elsewhere := t.TempDir()
	cwd, _ := os.Getwd()
	defer os.Chdir(cwd)

	cases := []struct {
		name     string
		cwd      string
		file     string
		declared string
		ok       bool
	}{
		{"git root abs from repo", repoDir, helloFile, "examples/runnable/hello", true},
		{"git root abs from subdir", helloDir, helloFile, "examples/runnable/hello", true},
		{"git root abs from elsewhere", elsewhere, helloFile, "examples/runnable/hello", true},
		{"git root outside-cwd rel", helloDir, "../../examples/runnable/hello.ail", "examples/runnable/hello", true},
		{"git root mismatch abs", elsewhere, helloFile, "some/other_name", false},
		{"git root partial path mismatch", repoDir, helloFile, "runnable/hello", false},
		{"manifest root abs from elsewhere", elsewhere, projFile, "src/helper", true},
		{"manifest root mismatch abs", elsewhere, projFile, "wrong/helper", false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if err := os.Chdir(c.cwd); err != nil {
				t.Fatal(err)
			}
			if loader.IsTempPath(c.file) {
				t.Fatalf("premise: %q counts as a temp path, so MOD010 would be relaxed", c.file)
			}
			mod := &loader.LoadedModule{File: &ast.File{Path: c.file, Module: &ast.ModuleDecl{Path: c.declared}}}
			err := validateModulePath(mod, loader.CanonicalModuleID(c.file), &Config{})
			if got := err == nil; got != c.ok {
				t.Errorf("cwd=%s file=%s module=%s: ok=%v, want %v (err=%v)", c.cwd, c.file, c.declared, got, c.ok, err)
			}
		})
	}
}
