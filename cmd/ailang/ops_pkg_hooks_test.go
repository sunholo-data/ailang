package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

// hookStub puts an ailang-ops that records its arguments and stdin next to a
// fake ailang, and returns the fake ailang's path and the record directory.
func hookStub(t *testing.T, exit string) (self, record string) {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("stub is a shell script")
	}
	dir, record := t.TempDir(), t.TempDir()
	self = filepath.Join(dir, "ailang")
	writeExecutableStub(t, self, "#!/bin/sh\nexit 0\n")
	writeExecutableStub(t, filepath.Join(dir, opsBinaryName()),
		"#!/bin/sh\necho \"$@\" > '"+record+"/args'\ncat > '"+record+"/stdin'\nexit "+exit+"\n")
	return self, record
}

func TestRunPkgHook_SendsPublishAsJSON(t *testing.T) {
	self, record := hookStub(t, "0")
	want := pkgHookPublish{Name: "a/b", Version: "1.2.0", EffectsMax: []string{"IO"}, Exports: []string{"a/b/c"}, Dir: "/x", ContentHash: "sha256:c", InterfaceHash: "sha256:i", Signatures: []string{"f: int -> int"}}
	if err := runPkgHook(self, "publish", want); err != nil {
		t.Fatal(err)
	}
	args, _ := os.ReadFile(filepath.Join(record, "args"))
	if got := strings.TrimSpace(string(args)); got != "pkg-hook publish" {
		t.Errorf("args = %q", got)
	}
	raw, _ := os.ReadFile(filepath.Join(record, "stdin"))
	var got map[string]any
	if err := json.Unmarshal(raw, &got); err != nil {
		t.Fatalf("stdin is not JSON: %v (%s)", err, raw)
	}
	// ailang-ops reads these names; a rename here breaks the pair silently.
	for _, k := range []string{"name", "version", "effects_max", "exports", "dir", "content_hash", "interface_hash", "signatures"} {
		if _, ok := got[k]; !ok {
			t.Errorf("payload lacks %q", k)
		}
	}
}

func TestRunPkgHook_FailureIsReported(t *testing.T) {
	self, _ := hookStub(t, "2")
	if err := runPkgHook(self, "publish", pkgHookPublish{}); err == nil || !strings.Contains(err.Error(), "pkg-hook publish") {
		t.Errorf("err = %v, want one naming the hook", err)
	}
	t.Setenv("PATH", t.TempDir())
	if err := runPkgHook(filepath.Join(t.TempDir(), "ailang"), "publish", pkgHookPublish{}); err == nil || !strings.Contains(err.Error(), "ailang-ops not found") {
		t.Errorf("err = %v, want ailang-ops not found", err)
	}
}
