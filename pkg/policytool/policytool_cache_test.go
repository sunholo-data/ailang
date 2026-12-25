package policytool

import (
	"os"
	"path/filepath"
	"testing"
)

// The user's compile cache holds executable code that every later ailang run
// trusts. When the sandbox contains it (a home directory), no tool may write,
// edit or delete in it, though the policy names no fs_deny_write.
func TestPolicyTool_CannotTouchTheCompileCache(t *testing.T) {
	f := newFixture(t, "")
	t.Setenv("XDG_CACHE_HOME", filepath.Join(f.sandbox, ".cache"))
	t.Setenv("AILANG_CACHE_DIR", "")
	entry := ".cache/ailang/compile/v22/key/core.gob"
	file := filepath.Join(f.sandbox, filepath.FromSlash(entry))
	if err := os.MkdirAll(filepath.Dir(file), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(file, []byte("compiled"), 0o600); err != nil {
		t.Fatal(err)
	}
	host, err := Open(f.policyPath) // the policy resolves with the cache in place
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = host.Close() })
	for _, req := range []Request{
		{Op: "write", Path: entry, Content: "x"},
		{Op: "write", Path: ".cache/ailang/compile/v22/new", Content: "x"},
		{Op: "write", Path: ".CACHE/ailang/Compile/v22/key/core.gob", Content: "x"},
		{Op: "write", Path: file, Content: "x"},
		{Op: "edit", Path: entry, OldText: "compiled", NewText: "x"},
		{Op: "delete", Path: entry},
	} {
		if r := host.Dispatch(req); r.OK || r.Refused == "" {
			t.Errorf("%s %s: %+v, want a refusal", req.Op, req.Path, r)
		}
	}
	if b, err := os.ReadFile(file); err != nil || string(b) != "compiled" {
		t.Errorf("the entry changed: %q, %v", b, err)
	}
	if r := host.Dispatch(Request{Op: "write", Path: ".cache/other/x", Content: "x"}); !r.OK {
		t.Errorf("a write beside the cache is refused: %+v", r)
	}
}
