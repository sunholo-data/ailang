//go:build !ailang_lang

package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"testing"

	"github.com/sunholo-data/ailang/internal/pkg"
)

// M-PKG-PARALLEL-AGENTS Sprint 3, M6: `ailang pkg claim | release | claims |
// commit`.

// The reviewed declarations for the lease verbs live with them, so the
// command-table tests (#1720 D5 authority, confinement matrix) cover them
// without another milestone's file changing. None needs authority at
// dispatch: the store write under ~/.ailang is gated in internal/pkg
// (ensureDir), and a commit inside ~/.ailang by GitCommitPackage.
func init() {
	for _, verb := range []string{"claim", "release", "claims", "commit"} {
		pkgVerbAuthority[verb] = nil
	}
	pkgVerbMatrix["claim"] = []matrixRow{{args: []string{"pkg", "claim", ".", "--agent", "a"}, kind: mustRefuse}}
	pkgVerbMatrix["release"] = []matrixRow{{args: []string{"pkg", "release", ".", "--agent", "a"}, kind: anyExit}}
	pkgVerbMatrix["claims"] = []matrixRow{{args: []string{"pkg", "claims", "--json"}, kind: mustSucceed}}
	pkgVerbMatrix["commit"] = []matrixRow{{args: []string{"pkg", "commit", "-m", "x", "--agent", "a"}, kind: anyExit}}
}

func leaseGit(t *testing.T, dir string, args ...string) string {
	t.Helper()
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "GIT_TERMINAL_PROMPT=0")
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, out)
	}
	return string(out)
}

func leaseWrite(t *testing.T, root string, files map[string]string) {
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

func manifestFor(name string) string {
	return "[package]\nname = \"" + name + "\"\nversion = \"0.1.0\"\nedition = \"1\"\n"
}

// leaseRepo is a committed git repo holding files, with the lease store in a
// temp AILANG_CHECKPOINT_ROOT and no agent ID in the environment.
func leaseRepo(t *testing.T, files map[string]string) string {
	t.Helper()
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not installed")
	}
	t.Setenv("AILANG_CHECKPOINT_ROOT", t.TempDir())
	t.Setenv("AILANG_AGENT_ID", "")
	repo, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	leaseGit(t, repo, "init", "-q")
	leaseGit(t, repo, "config", "user.name", "lease-test")
	leaseGit(t, repo, "config", "user.email", "lease-test@example.invalid")
	leaseGit(t, repo, "config", "commit.gpgsign", "false")
	leaseWrite(t, repo, files)
	leaseGit(t, repo, "add", "-A")
	leaseGit(t, repo, "commit", "-qm", "init")
	return repo
}

func lines(s string) []string {
	var out []string
	for _, l := range strings.Split(strings.TrimSpace(s), "\n") {
		if l = strings.TrimSpace(l); l != "" {
			out = append(out, filepath.ToSlash(l))
		}
	}
	sort.Strings(out)
	return out
}

func runLease(t *testing.T, fn func(w *bytes.Buffer, args []string) error, args ...string) (string, error) {
	t.Helper()
	var out bytes.Buffer
	err := fn(&out, args)
	return out.String(), err
}

func claimFn(w *bytes.Buffer, a []string) error   { return runPkgClaim(w, a) }
func releaseFn(w *bytes.Buffer, a []string) error { return runPkgRelease(w, a) }
func claimsFn(w *bytes.Buffer, a []string) error  { return runPkgClaims(w, a) }
func commitFn(w *bytes.Buffer, a []string) error  { return runPkgCommit(w, a) }

// TST-PKGPAR-13
func TestPkgCommitLeaseAndOwnership(t *testing.T) {
	t.Run("a_lease_held_by_A_refuses_B", func(t *testing.T) {
		repo := leaseRepo(t, map[string]string{
			"core/ailang.toml": manifestFor("demo/core"),
			"core/lib.ail":     "v1\n",
		})
		core := filepath.Join(repo, "core")
		if _, err := runLease(t, claimFn, core, "--agent", "agent-a"); err != nil {
			t.Fatal(err)
		}
		leaseWrite(t, repo, map[string]string{"core/lib.ail": "v2\n"})
		before := leaseGit(t, repo, "rev-parse", "HEAD")
		t.Chdir(core)
		_, err := runLease(t, commitFn, "-m", "by B", "--agent", "agent-b")
		var held *pkg.LeaseHeldError
		if !errors.As(err, &held) || !strings.Contains(err.Error(), "agent-a") {
			t.Fatalf("commit under another agent's lease: want refusal naming agent-a, got %v", err)
		}
		if after := leaseGit(t, repo, "rev-parse", "HEAD"); after != before {
			t.Fatal("a refused commit moved HEAD")
		}
		if got := lines(leaseGit(t, repo, "status", "--porcelain")); len(got) != 1 || got[0] != "M core/lib.ail" {
			t.Fatalf("refused commit changed the tree state: %v", got)
		}
		// The holder commits.
		if _, err := runLease(t, commitFn, "-m", "by A", "--agent", "agent-a"); err != nil {
			t.Fatalf("holder's commit: %v", err)
		}
	})

	t.Run("no_lease_commits_only_pkgdir_and_keeps_other_staged", func(t *testing.T) {
		repo := leaseRepo(t, map[string]string{
			"core/ailang.toml": manifestFor("demo/core"),
			"core/lib.ail":     "v1\n",
			"app/ailang.toml":  manifestFor("demo/app"),
			"app/main.ail":     "v1\n",
		})
		leaseWrite(t, repo, map[string]string{"core/lib.ail": "v2\n", "app/main.ail": "v2\n"})
		leaseGit(t, repo, "add", "app/main.ail")
		// Run from the repo top, naming the package: pathspecs carry :(top),
		// so the working directory does not change what is committed.
		t.Chdir(repo)
		if _, err := runLease(t, commitFn, "core", "-m", "core only", "--agent", "agent-b"); err != nil {
			t.Fatal(err)
		}
		if got := lines(leaseGit(t, repo, "show", "--name-only", "--format=", "HEAD")); len(got) != 1 || got[0] != "core/lib.ail" {
			t.Fatalf("commit held %v, want only core/lib.ail", got)
		}
		if got := lines(leaseGit(t, repo, "diff", "--cached", "--name-only")); len(got) != 1 || got[0] != "app/main.ail" {
			t.Fatalf("staged after commit %v, want app/main.ail still staged", got)
		}
	})

	t.Run("root_commit_leaves_nested_child_edits_alone", func(t *testing.T) {
		repo := leaseRepo(t, map[string]string{
			"ailang.toml":                manifestFor("demo/root"),
			"root.ail":                   "v1\n",
			"packages/child/ailang.toml": manifestFor("demo/child"),
			"packages/child/c.ail":       "v1\n",
			"packages/child/d.ail":       "v1\n",
		})
		leaseWrite(t, repo, map[string]string{
			"root.ail":             "v2\n",
			"packages/child/c.ail": "v2\n",
			"packages/child/d.ail": "v2\n",
		})
		leaseGit(t, repo, "add", "packages/child/c.ail")
		// From inside the child's tree, naming the root package's directory.
		t.Chdir(filepath.Join(repo, "packages"))
		if _, err := runLease(t, commitFn, "-m", "root only", "--agent", "agent-r", repo); err != nil {
			t.Fatal(err)
		}
		if got := lines(leaseGit(t, repo, "show", "--name-only", "--format=", "HEAD")); len(got) != 1 || got[0] != "root.ail" {
			t.Fatalf("root commit held %v, want only root.ail", got)
		}
		// Porcelain XY: "M " = staged only, " M" = unstaged only.
		raw := leaseGit(t, repo, "status", "--porcelain")
		if raw != "M  packages/child/c.ail\n M packages/child/d.ail\n" {
			t.Fatalf("child edits lost their staging state:\n%q", raw)
		}
	})
}

func TestPkgClaimCLITakeoverAndClaimsJSON(t *testing.T) {
	repo := leaseRepo(t, map[string]string{"core/ailang.toml": manifestFor("demo/core")})
	t.Chdir(repo)
	// By name: resolved to its directory within the checkout.
	out, err := runLease(t, claimFn, "demo/core", "--agent", "agent-a", "--ttl", "1ns")
	if err != nil || !strings.Contains(out, "claimed demo/core") {
		t.Fatalf("claim: %q %v", out, err)
	}
	out, err = runLease(t, claimFn, "core", "--agent", "agent-b")
	if err != nil || !strings.Contains(out, "took over demo/core from agent-a") {
		t.Fatalf("takeover must be printed: %q %v", out, err)
	}
	if _, err := runLease(t, claimFn, "core", "--agent", "agent-c"); err == nil || !strings.Contains(err.Error(), "agent-b") {
		t.Fatalf("live lease must refuse naming agent-b: %v", err)
	}
	out, err = runLease(t, claimsFn, "--json")
	if err != nil {
		t.Fatal(err)
	}
	var got []leaseJSON
	if err := json.Unmarshal([]byte(out), &got); err != nil {
		t.Fatalf("claims --json does not parse: %v\n%s", err, out)
	}
	wantDir := filepath.ToSlash(filepath.Join(repo, "core"))
	if len(got) != 1 || got[0].Agent != "agent-b" || !got[0].Live || filepath.ToSlash(got[0].PackageDir) != wantDir {
		t.Fatalf("claims --json = %+v, want agent-b live at %s", got, wantDir)
	}
	if _, err := runLease(t, releaseFn, "core", "--agent", "agent-c"); err == nil {
		t.Fatal("non-holder release accepted")
	}
	if out, err := runLease(t, releaseFn, "core", "--agent", "agent-b"); err != nil || !strings.Contains(out, "released demo/core") {
		t.Fatalf("release: %q %v", out, err)
	}
	if out, err := runLease(t, claimsFn); err != nil || !strings.Contains(out, "no leases") {
		t.Fatalf("claims after release: %q %v", out, err)
	}
}

func TestPkgClaimAgentFromEnv(t *testing.T) {
	repo := leaseRepo(t, map[string]string{"core/ailang.toml": manifestFor("demo/core")})
	t.Chdir(filepath.Join(repo, "core"))
	if _, err := runLease(t, claimFn); err == nil || !strings.Contains(err.Error(), "--agent") {
		t.Fatalf("claim without an agent must say how to name one: %v", err)
	}
	t.Setenv("AILANG_AGENT_ID", "env-agent")
	if out, err := runLease(t, claimFn); err != nil || !strings.Contains(out, "env-agent") {
		t.Fatalf("claim with AILANG_AGENT_ID: %q %v", out, err)
	}
}
