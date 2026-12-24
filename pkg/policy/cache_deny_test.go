package policy

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/sunholo-data/ailang/pkg/fileguard"
)

func TestCompileCacheDenyWrite(t *testing.T) {
	home := t.TempDir()
	for _, tc := range []struct {
		name, xdg, dir, root string
		want                 []string
	}{
		{"sandbox is the home", home + "/.cache", "", home, []string{".cache/ailang/compile/**"}},
		{"sandbox elsewhere", home + "/.cache", "", home + "/project", nil},
		{"named cache in the sandbox, user cache outside", home + "/.cache", home + "/project/c", home + "/project", []string{"c/compile/**"}},
		{"both in the sandbox", home + "/.cache", home + "/c[1]", home, []string{".cache/ailang/compile/**", `c\[1]/compile/**`}},
		{"sandbox in the cache", home + "/.cache", "", home + "/.cache/ailang/compile/v22", []string{"**"}},
		{"relative cache directory", home + "/.cache", "c", home + "/project", nil},
	} {
		t.Setenv("XDG_CACHE_HOME", filepath.FromSlash(tc.xdg))
		t.Setenv("AILANG_CACHE_DIR", filepath.FromSlash(tc.dir))
		if got := compileCacheDenyWrite(filepath.FromSlash(tc.root)); !slices.Equal(got, tc.want) {
			t.Errorf("%s: %q, want %q", tc.name, got, tc.want)
		}
	}
}

// Resolve adds the cache patterns only when it knows the root, so FS without
// fs_sandbox must stay an error: were it admitted, the program could write the
// cache with nothing to refuse it.
func TestResolve_NoFSWithoutARootToProtect(t *testing.T) {
	for _, mode := range []string{"", ModeRestricted, ModeTrustedHost} {
		p := restricted("IO", "FS")
		p.SecurityMode, p.FSSandbox = mode, ""
		if _, err := Resolve(p, "d"); err == nil || !strings.Contains(err.Error(), "fs_sandbox") {
			t.Errorf("mode %q: FS without fs_sandbox must be refused, got %v", mode, err)
		}
	}
}

// Two write paths read Resolved.DenyWrite: the FS effect of `run --policy`
// and ailang-ops' policy-tool (write, edit, delete), which checks each path
// with this same Protection. So the resolved policy itself must refuse the
// cache, for a write and for a removal or rename.
func TestResolve_ProtectionRefusesTheCompileCache(t *testing.T) {
	home := t.TempDir()
	t.Setenv("XDG_CACHE_HOME", filepath.Join(home, ".cache"))
	t.Setenv("AILANG_CACHE_DIR", "")
	entry := ".cache/ailang/compile/v22/key/core.gob"
	if err := os.MkdirAll(filepath.Join(home, filepath.Dir(entry)), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(home, entry), []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	p := restricted("IO", "FS")
	p.FSSandbox = home
	res, err := Resolve(p, "d")
	if err != nil {
		t.Fatal(err)
	}
	root, err := fileguard.Open(res.Root)
	if err != nil {
		t.Fatal(err)
	}
	defer root.Close()
	guard := fileguard.Protection{GitDir: true, DenyWrite: res.DenyWrite}
	for _, path := range []string{entry, ".cache/ailang/compile/v22/new", ".CACHE/ailang/Compile/v22/key/core.gob", filepath.Join(home, entry)} {
		if !root.CheckPath(guard, path, false).Protected() {
			t.Errorf("write %s is allowed", path)
		}
	}
	for _, path := range []string{entry, ".cache/ailang/compile", ".cache/ailang", ".cache"} {
		if !root.CheckPath(guard, path, true).Protected() {
			t.Errorf("remove %s is allowed", path)
		}
	}
	if v := root.CheckPath(guard, "notes.md", false); v.Protected() {
		t.Errorf("an ordinary write is refused: %+v", v)
	}
}
