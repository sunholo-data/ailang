package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// A caller that cannot set a child's working directory (an AILANG program:
// std/process.exec takes no cwd) runs a sandboxed program with --chdir. Module
// names resolve from the --chdir directory, so `module app/prog` in
// <sandbox>/app/prog.ail runs from any caller cwd; under --policy the --chdir
// directory must itself be inside fs_sandbox (it is the module root).
func TestRunPolicy_Chdir(t *testing.T) {
	bin := buildAilang(t)
	dir := t.TempDir()
	// FS admitted: without it the policy resolves no sandbox root (fs_sandbox
	// is "" when FS is not admitted), so neither the entry-file rule nor the
	// --chdir rule has a root to check against. Lane policies always admit FS.
	pol := writePolicyFixture(t, dir, `"IO","FS"`)
	sandbox := filepath.Join(dir, "sandbox")
	if err := os.MkdirAll(filepath.Join(sandbox, "app"), 0o755); err != nil {
		t.Fatal(err)
	}
	writeAil(t, filepath.Join(sandbox, "app"), "prog.ail", "module app/prog\nexport func main() -> () ! {IO} = println(\"chdir-ran\")\n")

	// Inside the sandbox: the module path resolves from --chdir.
	stdout, stderr, code := runAilangBin(t, bin, "run", "--policy", pol, "--chdir", sandbox, "app/prog.ail")
	if code != 0 || !strings.Contains(stdout, "chdir-ran") {
		t.Fatalf("--chdir inside the sandbox: exit %d\nstdout: %s\nstderr: %s", code, stdout, stderr)
	}

	// Outside the sandbox: refused before anything runs.
	stdout, stderr, code = runAilangBin(t, bin, "run", "--policy", pol, "--chdir", dir, filepath.Join(sandbox, "app", "prog.ail"))
	if code == 0 || strings.Contains(stdout, "chdir-ran") {
		t.Fatalf("--chdir outside the sandbox was not refused: exit %d\nstdout: %s", code, stdout)
	}
	if !strings.Contains(stderr, "--chdir") || !strings.Contains(stderr, "outside fs_sandbox") {
		t.Fatalf("refusal does not name --chdir and the sandbox:\n%s", stderr)
	}
}
