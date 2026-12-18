package testing

// Named tests in a file OUTSIDE any package that import another module by its
// canonical path: the body compiled with the file's own directory as the loader
// base, so `import tools/gate/rules` looked for tools/gate/tools/gate/rules.ail
// and every such test failed LDR001, while `ailang check` and the same file's
// inline tests passed. Found porting the stable-surface gate to AILANG.

import (
	"os"
	"path/filepath"
	"testing"
)

func TestNamedTestImportsSiblingModuleOutsideAPackage(t *testing.T) {
	root := t.TempDir()
	dir := filepath.Join(root, "tools", "gate")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	lib := "module tools/gate/rules\n\nexport pure func inc(x: int) -> int = x + 1\n"
	if err := os.WriteFile(filepath.Join(dir, "rules.ail"), []byte(lib), 0o644); err != nil {
		t.Fatal(err)
	}
	src := "module tools/gate/rules_test\n\nimport tools/gate/rules (inc)\n\ntest \"canonical sibling import\" { inc(1) == 2 }\n"
	path := filepath.Join(dir, "rules_test.ail")
	if err := os.WriteFile(path, []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}

	result := runTestsOnFile(t, path, src)
	if result.FailedTests > 0 || result.PassedTests != 1 {
		t.Errorf("expected 1 pass, got %d passed / %d failed; first error: %s",
			result.PassedTests, result.FailedTests, firstFailureError(result))
	}
}

func TestModuleRoot(t *testing.T) {
	// Abs, as moduleRoot does: on Windows it adds the drive letter.
	repo, err := filepath.Abs(filepath.Join(string(filepath.Separator), "repo"))
	if err != nil {
		t.Fatal(err)
	}
	base := filepath.Join(repo, "tools", "gate", "rules_test.ail")
	if got, ok := moduleRoot(base, "tools/gate/rules_test"); !ok || got != repo {
		t.Errorf("moduleRoot = %q, %v; want %q, true", got, ok, repo)
	}
	// A declared path that is not where the file lives implies no root.
	if _, ok := moduleRoot(base, "other/rules_test"); ok {
		t.Error("moduleRoot matched a declared path the file does not live at")
	}
	// A suffix that is not a whole path segment must not match.
	if _, ok := moduleRoot(base, "ate/rules_test"); ok {
		t.Error("moduleRoot matched a partial path segment")
	}
}

func TestNamedTestImportsSiblingModuleInsideAPackageSubdir(t *testing.T) {
	root := t.TempDir()
	manifest := "[package]\nname = \"sunholo/my_pkg\"\nversion = \"0.1.0\"\nedition = \"1\"\n"
	if err := os.WriteFile(filepath.Join(root, "ailang.toml"), []byte(manifest), 0o644); err != nil {
		t.Fatal(err)
	}
	dir := filepath.Join(root, "repro")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	lib := "module repro/sub\n\nexport pure func makeVal(x: int) -> int = x + 1\n"
	if err := os.WriteFile(filepath.Join(dir, "sub.ail"), []byte(lib), 0o644); err != nil {
		t.Fatal(err)
	}
	src := "module repro/sub_test\n\nimport repro/sub (makeVal)\n\ntest \"sibling import inside package subdir\" { makeVal(41) == 42 }\n"
	path := filepath.Join(dir, "sub_test.ail")
	if err := os.WriteFile(path, []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}

	if got := namedTestLoaderDir(path, nil); got != root {
		t.Errorf("namedTestLoaderDir(%q) = %q, want manifest root %q", path, got, root)
	}

	result := runTestsOnFile(t, path, src)
	if result.FailedTests > 0 || result.PassedTests != 1 {
		t.Errorf("expected 1 pass, got %d passed / %d failed; first error: %s",
			result.PassedTests, result.FailedTests, firstFailureError(result))
	}
}
