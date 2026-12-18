package pkg

import (
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"
)

// M-PKG-PARALLEL-AGENTS Sprint 3, M6: ownership is the nearest ailang.toml.

func writeTree(t *testing.T, root string, files map[string]string) {
	t.Helper()
	for rel, body := range files {
		p := filepath.Join(root, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

func realDir(t *testing.T, dir string) string {
	t.Helper()
	r, err := filepath.EvalSymlinks(dir)
	if err != nil {
		t.Fatal(err)
	}
	return r
}

func nestedFixture(t *testing.T) string {
	t.Helper()
	root := realDir(t, t.TempDir())
	writeTree(t, root, map[string]string{
		"ailang.toml":                           "root",
		"src/main.ail":                          "",
		"packages/child/ailang.toml":            "child",
		"packages/child/c.ail":                  "",
		"packages/child/deep/inner/ailang.toml": "inner",
		"packages/other/ailang.toml":            "other",
		"packages/notapkg/x.ail":                "",
		".git/ailang.toml":                      "never a package",
	})
	return root
}

func TestOwningPackageNearestManifest(t *testing.T) {
	root := nestedFixture(t)
	cases := map[string]string{
		"src/main.ail":                    root,
		"src/new_file_not_yet.ail":        root,
		"packages/notapkg/x.ail":          root,
		"packages/child/c.ail":            filepath.Join(root, "packages/child"),
		"packages/child":                  filepath.Join(root, "packages/child"),
		"packages/child/deep/inner/a.ail": filepath.Join(root, "packages/child/deep/inner"),
		"packages/child/deep/z.ail":       filepath.Join(root, "packages/child"),
		"brand/new/dir/f.ail":             root,
	}
	for rel, want := range cases {
		got, err := OwningPackage(filepath.Join(root, filepath.FromSlash(rel)))
		if err != nil {
			t.Errorf("%s: %v", rel, err)
			continue
		}
		if filepath.ToSlash(got) != filepath.ToSlash(want) {
			t.Errorf("OwningPackage(%s) = %s, want %s", rel, got, want)
		}
	}
	if _, err := OwningPackage(t.TempDir()); err == nil {
		t.Error("a path under no ailang.toml must be an error")
	}
}

func TestNestedPackageRootsSkipsSelfAndDescendsOnce(t *testing.T) {
	root := nestedFixture(t)
	got, err := NestedPackageRoots(root)
	if err != nil {
		t.Fatal(err)
	}
	var rel []string
	for _, g := range got {
		r, _ := filepath.Rel(root, g)
		rel = append(rel, filepath.ToSlash(r))
	}
	// packages/child/deep/inner is inside packages/child, so the child's
	// exclude already covers it; .git is never walked.
	want := []string{"packages/child", "packages/other"}
	if !reflect.DeepEqual(rel, want) {
		t.Fatalf("NestedPackageRoots = %v, want %v", rel, want)
	}
	child, err := NestedPackageRoots(filepath.Join(root, "packages/child"))
	if err != nil {
		t.Fatal(err)
	}
	if len(child) != 1 || !strings.HasSuffix(filepath.ToSlash(child[0]), "packages/child/deep/inner") {
		t.Fatalf("child's nested roots: %v", child)
	}
}

// gitRepo makes a temp repo with an identity and no signing.
func gitRepo(t *testing.T) string {
	t.Helper()
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not installed")
	}
	dir := realDir(t, t.TempDir())
	ownGit(t, dir, "init", "-q")
	ownGit(t, dir, "config", "user.name", "lease-test")
	ownGit(t, dir, "config", "user.email", "lease-test@example.invalid")
	ownGit(t, dir, "config", "commit.gpgsign", "false")
	return dir
}

func ownGit(t *testing.T, dir string, args ...string) string {
	t.Helper()
	out, err := gitCommand(dir, args...).CombinedOutput()
	if err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, out)
	}
	return string(out)
}

func TestCommitPathspecsUseTopAndExcludes(t *testing.T) {
	repo := gitRepo(t)
	writeTree(t, repo, map[string]string{
		"ailang.toml":                "root",
		"packages/child/ailang.toml": "child",
		"libs/a b/ailang.toml":       "spaced",
	})
	specs, err := CommitPathspecs(repo)
	if err != nil {
		t.Fatal(err)
	}
	want := []string{":(top)", ":(top,exclude,literal)libs/a b", ":(top,exclude,literal)packages/child"}
	if !reflect.DeepEqual(specs, want) {
		t.Fatalf("root pathspecs %q, want %q", specs, want)
	}
	specs, err = CommitPathspecs(filepath.Join(repo, "packages", "child"))
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{":(top,literal)packages/child"}; !reflect.DeepEqual(specs, want) {
		t.Fatalf("child pathspecs %q, want %q", specs, want)
	}
}

// A commit that meets another git process's index.lock waits and retries.
func TestGitCommitPackageRetriesIndexLock(t *testing.T) {
	repo := gitRepo(t)
	writeTree(t, repo, map[string]string{"pkg/ailang.toml": "p", "pkg/a.ail": "1"})
	ownGit(t, repo, "add", "-A")
	ownGit(t, repo, "commit", "-qm", "init")
	writeTree(t, repo, map[string]string{"pkg/a.ail": "2"})

	lock := filepath.Join(repo, ".git", "index.lock")
	if err := os.WriteFile(lock, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	go func() {
		time.Sleep(300 * time.Millisecond)
		_ = os.Remove(lock)
	}()
	if _, err := GitCommitPackage(filepath.Join(repo, "pkg"), "edit a"); err != nil {
		t.Fatalf("commit did not ride out a transient index.lock: %v", err)
	}
	if got := strings.TrimSpace(ownGit(t, repo, "log", "-1", "--format=%s")); got != "edit a" {
		t.Fatalf("HEAD subject %q", got)
	}
}

// A lock that never goes away is reported, not broken.
func TestGitCommitPackageIndexLockBounded(t *testing.T) {
	repo := gitRepo(t)
	writeTree(t, repo, map[string]string{"pkg/ailang.toml": "p", "pkg/a.ail": "1"})
	ownGit(t, repo, "add", "-A")
	ownGit(t, repo, "commit", "-qm", "init")
	writeTree(t, repo, map[string]string{"pkg/a.ail": "2"})
	lock := filepath.Join(repo, ".git", "index.lock")
	if err := os.WriteFile(lock, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	old := commitRetryWaits
	commitRetryWaits = []time.Duration{time.Millisecond, time.Millisecond}
	t.Cleanup(func() { commitRetryWaits = old })
	_, err := GitCommitPackage(filepath.Join(repo, "pkg"), "edit a")
	if err == nil || !strings.Contains(err.Error(), "index.lock") {
		t.Fatalf("want an index.lock error after bounded retries, got %v", err)
	}
	if _, sErr := os.Stat(lock); sErr != nil {
		t.Fatal("the commit removed another process's index.lock")
	}
}
