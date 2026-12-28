//go:build !js

package main

import (
	"flag"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/sunholo-data/ailang/internal/testutil"
)

var updateHost = flag.Bool("update-host", false, "record testdata/host.txt again")

// TestHost runs the browser build in Node, with testdata/host.js as the page: it
// calls AILANG functions, has effects in JavaScript, and keeps functions that AILANG
// code gave it to call them later (TST-ONEENG-09). None of this can be seen from Go.
func TestHost(t *testing.T) {
	testutil.SkipInFastLoop(t, "builds the browser binary, about 7 s")
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("no node") // ci.yml asserts that this test ran
	}
	wasm := filepath.Join(t.TempDir(), "ailang.wasm")
	build := exec.Command("go", "build", "-o", wasm, ".")
	build.Env = append(os.Environ(), "GOOS=js", "GOARCH=wasm")
	if out, err := build.CombinedOutput(); err != nil {
		t.Fatalf("build: %v\n%s", err, out)
	}
	root, err := exec.Command("go", "env", "GOROOT").Output()
	if err != nil {
		t.Fatal(err)
	}
	support := filepath.Join(strings.TrimSpace(string(root)), "lib", "wasm", "wasm_exec.js")
	run := exec.Command(node, "--stack-size=8192", "testdata/host.js", wasm, support)
	var stderr strings.Builder
	run.Stderr = &stderr
	got, err := run.Output()
	if err != nil {
		t.Fatalf("host.js: %v\n%s\n%s", err, got, stderr.String())
	}
	const golden = "testdata/host.txt"
	if *updateHost {
		if err := os.WriteFile(golden, got, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	want, err := os.ReadFile(golden)
	if err != nil {
		t.Fatal(err)
	}
	gotLines, wantLines := strings.Split(string(got), "\n"), strings.Split(string(want), "\n")
	for i := range max(len(gotLines), len(wantLines)) {
		var g, w string
		if i < len(gotLines) {
			g = gotLines[i]
		}
		if i < len(wantLines) {
			w = wantLines[i]
		}
		if g != w {
			t.Errorf("line %d\n  got  %s\n  want %s", i+1, g, w)
		}
	}
}
