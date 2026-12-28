package pkg

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/sunholo-data/ailang/internal/testutil"
)

func smokeStageFixture(t *testing.T) (string, string) {
	t.Helper()
	root := t.TempDir()
	if err := os.CopyFS(root, os.DirFS("testdata/smoke_staged_lock")); err != nil {
		t.Fatal(err)
	}
	testutil.SetHomeDir(t, t.TempDir())
	t.Setenv("AILANG_PACKAGE_ROOT", filepath.Join(root, "registry"))
	t.Setenv("AILANG_REGISTRY", "http://127.0.0.1:1")
	t.Setenv("AILANG_NO_CACHE", "1")
	std, err := filepath.Abs("../../std")
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("AILANG_STDLIB_PATH", std)
	author := filepath.Join(root, "a")
	m, err := LoadManifest(author)
	if err != nil {
		t.Fatal(err)
	}
	lf, err := ResolveLock(m, author, "fixture")
	if err != nil {
		t.Fatal(err)
	}
	if err := lf.Save(author); err != nil {
		t.Fatal(err)
	}
	return root, author
}

func TestSmokeStage_PublishedSourceAndAssetBytes(t *testing.T) {
	_, author := smokeStageFixture(t)
	beforeManifest, _ := os.ReadFile(filepath.Join(author, ManifestFile))
	beforeLock, _ := os.ReadFile(filepath.Join(author, LockFileName))
	result, err := RunSmokeInTempDir(author, findAilangBinary(t), 30*time.Second)
	if err != nil {
		t.Fatal(err)
	}
	if !result.Passed {
		t.Fatalf("published stage failed: exit=%d output=%s", result.ExitCode, result.Output)
	}
	for _, marker := range []string{"REGISTRY_SOURCE", "REGISTRY_SOURCE_ASSET", "STAGED_ROOT"} {
		if !strings.Contains(result.Output, marker) {
			t.Errorf("missing %q: %s", marker, result.Output)
		}
	}
	if strings.Contains(result.Output, "LOCAL_SOURCE") {
		t.Fatal("smoke read author dependency instead of published bytes")
	}
	afterManifest, _ := os.ReadFile(filepath.Join(author, ManifestFile))
	afterLock, _ := os.ReadFile(filepath.Join(author, LockFileName))
	if string(afterManifest) != string(beforeManifest) || string(afterLock) != string(beforeLock) {
		t.Fatal("staging mutated author manifest/lock")
	}
}

func TestSmokeStage_RegeneratesRegistryLock(t *testing.T) {
	root, author := smokeStageFixture(t)
	stage := t.TempDir()
	if err := stagePublishedPackage(author, stage); err != nil {
		t.Fatal(err)
	}
	m, err := LoadManifest(stage)
	if err != nil {
		t.Fatal(err)
	}
	if m.Dependencies["test/b"].Path != "" || m.Dependencies["test/b"].Version != "0.1.0" {
		t.Fatalf("not published manifest: %+v", m.Dependencies)
	}
	lf, err := LoadLockFile(stage)
	if err != nil {
		t.Fatal(err)
	}
	b, ok := lf.FindPackage("test/b")
	if !ok || b.Source != "registry" || b.Path != "" {
		t.Fatalf("copied path lock survived: %+v", b)
	}
	published := filepath.Join(root, "registry", "test", "b", "0.1.0")
	expected, err := ContentHash(published)
	if err != nil {
		t.Fatal(err)
	}
	local, err := ContentHash(filepath.Join(root, "b"))
	if err != nil {
		t.Fatal(err)
	}
	pm, err := LoadManifest(published)
	if err != nil {
		t.Fatal(err)
	}
	if b.ContentHash != expected || b.ContentHash == local || b.InterfaceHash != InterfaceHash(pm) {
		t.Fatalf("not published hashes: %+v", b)
	}
	loader := NewPackageLoader(lf, stage)
	self, _, ok := loader.AssetTarget("test/a")
	if !ok || self != stage {
		t.Fatalf("self target not staged: %q", self)
	}
	dep, _, ok := loader.AssetTarget("test/b")
	if !ok || dep != published {
		t.Fatalf("dependency target: %q", dep)
	}
}

func TestSmokeStage_FailClosedPreparation(t *testing.T) {
	for _, kind := range []string{"malformed_lock", "invalid_schema", "missing_exact_registry"} {
		t.Run(kind, func(t *testing.T) {
			root, author := smokeStageFixture(t)
			switch kind {
			case "malformed_lock":
				if err := os.WriteFile(filepath.Join(author, LockFileName), []byte("{"), 0600); err != nil {
					t.Fatal(err)
				}
			case "invalid_schema":
				if err := os.WriteFile(filepath.Join(author, LockFileName), []byte(`{"schema":"bad","schema_version":"1.0.0","packages":[]}`), 0600); err != nil {
					t.Fatal(err)
				}
			case "missing_exact_registry":
				old := filepath.Join(root, "registry", "test", "b", "0.1.0")
				newer := filepath.Join(root, "registry", "test", "b", "0.2.0")
				if err := os.Rename(old, newer); err != nil {
					t.Fatal(err)
				}
			}
			stage := t.TempDir()
			err := stagePublishedPackage(author, stage)
			if err == nil {
				t.Fatal("invalid preparation accepted")
			}
			want := LockFileName
			if kind == "missing_exact_registry" {
				want = "test/b@0.1.0"
			}
			if !strings.Contains(err.Error(), want) {
				t.Fatalf("expected named cause %q: %v", want, err)
			}
		})
	}
}

func TestSmokeStage_LocalPathDepOffline(t *testing.T) {
	// Transitive local path deps: test/a -> test/b -> test/c, none published
	// in the registry or cache, AILANG_PACKAGE_ROOT unset.
	root := t.TempDir()
	testutil.SetHomeDir(t, t.TempDir())
	t.Setenv("AILANG_PACKAGE_ROOT", "")
	t.Setenv("AILANG_REGISTRY", "http://127.0.0.1:1")
	t.Setenv("AILANG_NO_CACHE", "1")
	std, err := filepath.Abs("../../std")
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("AILANG_STDLIB_PATH", std)

	dirA := filepath.Join(root, "a")
	dirB := filepath.Join(root, "b")
	dirC := filepath.Join(root, "c")
	for _, d := range []string{dirA, dirB, dirC} {
		if err := os.MkdirAll(d, 0755); err != nil {
			t.Fatal(err)
		}
	}

	write := func(path, content string) {
		t.Helper()
		if err := os.WriteFile(path, []byte(content), 0644); err != nil {
			t.Fatal(err)
		}
	}

	write(filepath.Join(dirC, ManifestFile), `[package]
name = "test/c"
version = "0.1.0"
edition = "1"
[exports]
modules = ["test/c/leaf"]
`)
	write(filepath.Join(dirC, "leaf.ail"), `module test/c/leaf
export pure func label() -> string = "LOCAL_C"
`)

	write(filepath.Join(dirB, ManifestFile), `[package]
name = "test/b"
version = "0.1.0"
edition = "1"
[exports]
modules = ["test/b/mid"]
[dependencies]
"test/c" = { path = "../c" }
`)
	write(filepath.Join(dirB, "mid.ail"), `module test/b/mid
import pkg/test/c/leaf (label)
export pure func midLabel() -> string = "LOCAL_B+${label()}"
`)

	write(filepath.Join(dirA, ManifestFile), `[package]
name = "test/a"
version = "0.1.0"
edition = "1"
[exports]
modules = ["test/a/top"]
[dependencies]
"test/b" = { path = "../b", resolve = "live" }
[effects]
max = ["IO"]
`)
	write(filepath.Join(dirA, "top.ail"), `module test/a/top
import pkg/test/b/mid (midLabel)
export pure func summary() -> string = "LOCAL_A+${midLabel()}"
`)
	write(filepath.Join(dirA, SmokeFile), `module _smoke
import std/io (println)
import pkg/test/a/top (summary)

export func main() -> () ! {IO} =
  println(summary())
`)

	mA, err := LoadManifest(dirA)
	if err != nil {
		t.Fatal(err)
	}
	lfA, err := ResolveLock(mA, dirA, "fixture")
	if err != nil {
		t.Fatal(err)
	}
	if err := lfA.Save(dirA); err != nil {
		t.Fatal(err)
	}
	beforeManifest, _ := os.ReadFile(filepath.Join(dirA, ManifestFile))
	beforeLock, _ := os.ReadFile(filepath.Join(dirA, LockFileName))

	// Staging via stageSmokePackage rewrites direct path dep to absolute and
	// resolves both test/b and transitive test/c offline.
	stage := t.TempDir()
	if err := stageSmokePackage(dirA, stage); err != nil {
		t.Fatalf("stageSmokePackage offline failed: %v", err)
	}
	stagedManifest, err := LoadManifest(stage)
	if err != nil {
		t.Fatal(err)
	}
	if got := stagedManifest.Dependencies["test/b"].Path; !filepath.IsAbs(got) {
		t.Fatalf("expected rewritten absolute path dep, got %q", got)
	}
	if got := stagedManifest.Dependencies["test/b"].Resolve; got != ResolveLive {
		t.Fatalf("expected resolve option preserved, got %q", got)
	}
	stagedLock, err := LoadLockFile(stage)
	if err != nil {
		t.Fatal(err)
	}
	for _, pkgName := range []string{"test/b", "test/c"} {
		entry, ok := stagedLock.FindPackage(pkgName)
		if !ok || entry.Source != "path" {
			t.Fatalf("expected local path lock entry for %s, got %+v", pkgName, entry)
		}
	}

	// End-to-end RunSmokeInTempDir passes completely offline.
	res, err := RunSmokeInTempDir(dirA, findAilangBinary(t), 30*time.Second)
	if err != nil {
		t.Fatalf("RunSmokeInTempDir offline error: %v", err)
	}
	if !res.Passed {
		t.Fatalf("RunSmokeInTempDir offline failed: exit=%d output=%s", res.ExitCode, res.Output)
	}
	if !strings.Contains(res.Output, "LOCAL_A+LOCAL_B+LOCAL_C") {
		t.Fatalf("unexpected smoke output: %s", res.Output)
	}

	// Author manifest and lock must remain untouched.
	afterManifest, _ := os.ReadFile(filepath.Join(dirA, ManifestFile))
	afterLock, _ := os.ReadFile(filepath.Join(dirA, LockFileName))
	if string(afterManifest) != string(beforeManifest) || string(afterLock) != string(beforeLock) {
		t.Fatal("offline smoke staging mutated author manifest or lock")
	}

	// Strict contract: when AILANG_PACKAGE_ROOT IS set, an unprovisioned path
	// dep must still fail closed rather than falling back to local disk.
	t.Setenv("AILANG_PACKAGE_ROOT", filepath.Join(root, "empty-registry"))
	if err := stageSmokePackage(dirA, t.TempDir()); err == nil || !strings.Contains(err.Error(), "AILANG_PACKAGE_ROOT") {
		t.Fatalf("expected AILANG_PACKAGE_ROOT fail-closed error, got: %v", err)
	}
}

func TestSmokeStage_SymlinkedStageDir(t *testing.T) {
	// Regression test for macOS /var -> /private/var symlink-depth mismatch:
	// when stageDir is accessed through a symlink at a different directory
	// depth than its canonical target, relative lock paths computed during
	// staging must still resolve cleanly from EvalSymlinks(stageDir).
	rawRoot := t.TempDir()
	realRoot, err := filepath.EvalSymlinks(rawRoot)
	if err != nil {
		t.Fatal(err)
	}
	testutil.SetHomeDir(t, t.TempDir())
	t.Setenv("AILANG_PACKAGE_ROOT", "")
	t.Setenv("AILANG_REGISTRY", "http://127.0.0.1:1")
	t.Setenv("AILANG_NO_CACHE", "1")
	std, err := filepath.Abs("../../std")
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("AILANG_STDLIB_PATH", std)

	// Workspace holds a -> ../b -> ../c.
	ws := filepath.Join(realRoot, "ws")
	dirA := filepath.Join(ws, "a")
	dirB := filepath.Join(ws, "b")
	dirC := filepath.Join(ws, "c")
	// Real stage dir is two levels deeper than the symlink path so un-eval'd
	// relative paths from linkStage produce too few ".." segments.
	realStage := filepath.Join(realRoot, "deep", "nested", "stage")
	for _, d := range []string{dirA, dirB, dirC, realStage} {
		if err := os.MkdirAll(d, 0755); err != nil {
			t.Fatal(err)
		}
	}
	linkStage := filepath.Join(realRoot, "s")
	if err := os.Symlink(realStage, linkStage); err != nil {
		t.Fatal(err)
	}
	// Also test a symlinked sourceDir whose depth differs from ws/a.
	linkA := filepath.Join(realRoot, "link-a")
	if err := os.Symlink(dirA, linkA); err != nil {
		t.Fatal(err)
	}

	write := func(path, content string) {
		t.Helper()
		if err := os.WriteFile(path, []byte(content), 0644); err != nil {
			t.Fatal(err)
		}
	}
	write(filepath.Join(dirC, ManifestFile), `[package]
name = "test/c"
version = "0.1.0"
edition = "1"
[exports]
modules = ["test/c/leaf"]
`)
	write(filepath.Join(dirC, "leaf.ail"), `module test/c/leaf
export pure func label() -> string = "SYMLINK_C"
`)
	write(filepath.Join(dirB, ManifestFile), `[package]
name = "test/b"
version = "0.1.0"
edition = "1"
[exports]
modules = ["test/b/mid"]
[dependencies]
"test/c" = { path = "../c" }
`)
	write(filepath.Join(dirB, "mid.ail"), `module test/b/mid
import pkg/test/c/leaf (label)
export pure func midLabel() -> string = "SYMLINK_B+${label()}"
`)
	write(filepath.Join(dirA, ManifestFile), `[package]
name = "test/a"
version = "0.1.0"
edition = "1"
[exports]
modules = ["test/a/top"]
[dependencies]
"test/b" = { path = "../b" }
[effects]
max = ["IO"]
`)
	write(filepath.Join(dirA, "top.ail"), `module test/a/top
import pkg/test/b/mid (midLabel)
export pure func summary() -> string = "SYMLINK_A+${midLabel()}"
`)
	write(filepath.Join(dirA, SmokeFile), `module _smoke
import std/io (println)
import pkg/test/a/top (summary)

export func main() -> () ! {IO} =
  println(summary())
`)

	if err := stageSmokePackage(linkA, linkStage); err != nil {
		t.Fatalf("stageSmokePackage via symlinks failed: %v", err)
	}
	canonicalStage, err := filepath.EvalSymlinks(linkStage)
	if err != nil {
		t.Fatal(err)
	}
	lf, err := LoadLockFile(canonicalStage)
	if err != nil {
		t.Fatal(err)
	}
	wantDirs := map[string]string{
		"test/b": dirB,
		"test/c": dirC,
	}
	loader := NewPackageLoader(lf, canonicalStage)
	for name, wantDir := range wantDirs {
		entry, ok := lf.FindPackage(name)
		if !ok || entry.Source != "path" {
			t.Fatalf("expected path lock entry for %s, got %+v", name, entry)
		}
		resolved := filepath.Clean(filepath.Join(canonicalStage, entry.Path))
		if resolved != wantDir {
			t.Fatalf("%s resolved from EvalSymlinks(stageDir) to %q (entry.Path=%q), want %q", name, resolved, entry.Path, wantDir)
		}
		if _, err := os.Stat(filepath.Join(resolved, ManifestFile)); err != nil {
			t.Fatalf("%s manifest missing at %q: %v", name, resolved, err)
		}
		gotDir, _, ok := loader.AssetTarget(name)
		if !ok || filepath.Clean(gotDir) != wantDir {
			t.Fatalf("loader.AssetTarget(%s) = (%q, %v), want %q", name, gotDir, ok, wantDir)
		}
	}
	if err := lf.ValidateContentHashesFrom(canonicalStage); err != nil {
		t.Fatalf("ValidateContentHashesFrom(canonicalStage) failed: %v", err)
	}
}
