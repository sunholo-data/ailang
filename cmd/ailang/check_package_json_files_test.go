package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestCheckPackageJSON_EmitsPerFileStatusesAndExitsNonZero(t *testing.T) {
	bin := buildAilang(t)
	dir := t.TempDir()
	t.Setenv("AILANG_CACHE_DIR", t.TempDir())

	files := map[string]string{
		"ailang.toml": `[package]
name = "acme/ifcdx"
version = "0.1.0"
edition = "1"

[exports]
modules = ["acme/ifcdx/clean", "acme/ifcdx/leak"]

[ifc]
egress_forbid = ["pii"]
`,
		"clean.ail": `module acme/ifcdx/clean
export pure func ok(x: int) -> int = x + 1
`,
		"leak.ail": `module acme/ifcdx/leak
import std/io (println)

func getPII() -> string<pii> ! {} { "ssn" }
export func bad() -> () ! {IO} { println(getPII()) }
`,
	}
	for name, src := range files {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(src), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	stdout, stderr, code := runAilangBin(t, bin, "check", "--package-dir", dir, "--json")
	if code == 0 {
		t.Fatalf("expected non-zero exit code for package with IFC leak (D-TRIAGE-61 = A), got 0\nstdout: %s\nstderr: %s", stdout, stderr)
	}

	var out checkJSONOutput
	if err := json.Unmarshal([]byte(stdout), &out); err != nil {
		t.Fatalf("unmarshal check --package-dir --json output: %v\nstdout:\n%s", err, stdout)
	}
	if out.Passed {
		t.Fatalf("expected passed=false, got true: %+v", out)
	}
	if len(out.Files) != 2 {
		t.Fatalf("expected 2 per-file status entries in files[], got %d: %+v", len(out.Files), out.Files)
	}
	byFile := map[string]checkJSONFileResult{}
	for _, f := range out.Files {
		byFile[f.File] = f
	}
	clean, ok := byFile["clean.ail"]
	if !ok || clean.Status != "passed" || clean.ErrorCount != 0 {
		t.Errorf("expected clean.ail passed/0, got %+v", clean)
	}
	leak, ok := byFile["leak.ail"]
	if !ok || leak.Status != "compile_error" || leak.ErrorCount == 0 {
		t.Errorf("expected leak.ail compile_error/>0, got %+v", leak)
	}
	if !strings.Contains(stdout, "[ifc] egress_forbid") {
		t.Errorf("expected JSON output to include [ifc] egress_forbid error, got:\n%s", stdout)
	}
}
