package main

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/sunholo-data/ailang/internal/loader"
	"github.com/sunholo-data/ailang/internal/pipeline"
	"github.com/sunholo-data/ailang/internal/testutil"
)

// mod010Fixture writes a module whose declaration does not match its path into
// a directory that is NOT a temp directory (MOD010 auto-relaxes there), and
// returns its absolute path. The compile cache is disabled so a relaxed run
// cannot serve a later strict one.
func mod010Fixture(t *testing.T) string {
	t.Helper()
	t.Setenv("AILANG_NO_CACHE", "1")
	dir, err := os.MkdirTemp(".", "iface-mod010-")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(dir) })
	abs, err := filepath.Abs(dir)
	if err != nil {
		t.Fatal(err)
	}
	if loader.IsTempPath(abs) {
		t.Skipf("checkout lives in a temp directory (%s); MOD010 auto-relaxes there", abs)
	}
	file := filepath.Join(abs, "mismatch.ail")
	src := "module some/other_name\n\nexport pure func answer() -> int = 42\n"
	if err := os.WriteFile(file, []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	return file
}

// #575: the MOD010 error `iface` prints says "use --relax-modules flag or set
// AILANG_RELAX_MODULES=1"; iface rejected the flag as undefined and ignored
// the variable.
func TestIface_RelaxModulesFlag(t *testing.T) {
	file := mod010Fixture(t)
	t.Setenv("AILANG_RELAX_MODULES", "")
	stdout, stderr, code := runCLI(t, "iface", "--relax-modules", file)
	if code != 0 || !strings.Contains(stdout, `"answer"`) {
		t.Fatalf("iface --relax-modules: exit %d, want 0 with the interface\nstdout: %s\nstderr: %s", code, stdout, stderr)
	}
}

func TestIface_RelaxModulesEnv(t *testing.T) {
	file := mod010Fixture(t)
	t.Setenv("AILANG_RELAX_MODULES", "1")
	stdout, stderr, code := runCLI(t, "iface", file)
	if code != 0 || !strings.Contains(stdout, `"answer"`) {
		t.Fatalf("AILANG_RELAX_MODULES=1 iface: exit %d, want 0 with the interface\nstdout: %s\nstderr: %s", code, stdout, stderr)
	}
}

func TestIface_StrictWithoutRelax(t *testing.T) {
	file := mod010Fixture(t)
	t.Setenv("AILANG_RELAX_MODULES", "")
	_, stderr, code := runCLI(t, "iface", file)
	if code == 0 || !strings.Contains(stderr, "MOD010") {
		t.Fatalf("iface without relax: exit %d, want MOD010 failure\nstderr: %s", code, stderr)
	}
}

// #574 part 3: an absolute path's canonical module ID has its leading "/"
// stripped, and the temp-path check resolved that against the cwd — so the
// same non-temp file auto-relaxed when iface (or check) ran from a temp
// directory and failed MOD010 from anywhere else. The outcome must not
// depend on the cwd.
func TestMOD010_AbsolutePathIndependentOfCwd(t *testing.T) {
	file := mod010Fixture(t)
	t.Setenv("AILANG_RELAX_MODULES", "")
	bin := buildAilang(t)
	for _, cmd := range []string{"iface", "check"} {
		_, rootErr, rootCode := runAilangBin(t, bin, cmd, file)
		_, tmpErr, tmpCode := testutil.RunBounded(t, os.TempDir(), 60*time.Second, bin, cmd, file)
		if rootCode == 0 || tmpCode == 0 {
			t.Errorf("%s %s: exit %d from the repo, %d from %s; want MOD010 failure from both\nrepo stderr: %s\ntemp stderr: %s",
				cmd, file, rootCode, tmpCode, os.TempDir(), rootErr, tmpErr)
		}
	}
}

// #1374: the JSON signatures of these stdlib modules carried Go type names
// ("<*types.TRecord2>", "<*types.TTuple>", ...) in place of the types.
func TestOutputInterface_StdlibNoGoTypeNames(t *testing.T) {
	t.Chdir(repoRoot(t))
	for _, mod := range []string{"std/ai", "std/array", "std/map", "std/sem", "std/secret", "std/list"} {
		got, err := pipeline.BuildCanonicalJSON(context.Background(), outputInterfacePackageDir, mod)
		if err != nil {
			t.Fatalf("%s: %v", mod, err)
		}
		if strings.Contains(string(got), "types.T") {
			t.Errorf("%s interface leaks a Go type name:\n%s", mod, got)
		}
	}
}

// #2615: `ailang check` and `ailang inspect` must accept an absolute path to a
// correctly named module relative to its repository root (.git), while still
// rejecting a genuine mismatch with MOD010. Uses UserCacheDir so the fixture
// is outside temp dirs even when the checkout itself lives under /tmp.
func TestMOD010_AbsolutePathCheckAndInspect(t *testing.T) {
	t.Setenv("AILANG_NO_CACHE", "1")
	t.Setenv("AILANG_RELAX_MODULES", "")
	cacheDir, err := os.UserCacheDir()
	if err != nil {
		t.Skipf("no user cache dir: %v", err)
	}
	if err := os.MkdirAll(cacheDir, 0o755); err != nil {
		t.Fatal(err)
	}
	repoDir, err := os.MkdirTemp(cacheDir, "ailang-mod010-cli-")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(repoDir) })
	if loader.IsTempPath(repoDir) {
		t.Skipf("user cache dir %s is under a temp root here", repoDir)
	}
	if err := os.MkdirAll(filepath.Join(repoDir, ".git"), 0o755); err != nil {
		t.Fatal(err)
	}
	exDir := filepath.Join(repoDir, "examples", "runnable")
	if err := os.MkdirAll(exDir, 0o755); err != nil {
		t.Fatal(err)
	}
	good := filepath.Join(exDir, "hello.ail")
	if err := os.WriteFile(good, []byte("module examples/runnable/hello\nexport pure func hi() -> int = 1\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	bad := filepath.Join(exDir, "mismatch.ail")
	if err := os.WriteFile(bad, []byte("module some/other_name\nexport pure func hi() -> int = 1\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	bin := buildAilang(t)
	for _, cwd := range []string{repoDir, os.TempDir()} {
		for _, args := range [][]string{{"check", good}, {"inspect", "--format=agent", good}} {
			stdout, stderr, code := testutil.RunBounded(t, cwd, 60*time.Second, bin, args...)
			if code != 0 || strings.Contains(stderr, "MOD010") {
				t.Errorf("cwd=%s %v: exit %d, want 0 without MOD010\nstdout: %s\nstderr: %s", cwd, args, code, stdout, stderr)
			}
		}
		for _, args := range [][]string{{"check", bad}, {"inspect", "--format=agent", bad}} {
			_, stderr, code := testutil.RunBounded(t, cwd, 60*time.Second, bin, args...)
			if code == 0 || !strings.Contains(stderr, "MOD010") {
				t.Errorf("cwd=%s %v: exit %d, want non-zero with MOD010\nstderr: %s", cwd, args, code, stderr)
			}
		}
	}
}
