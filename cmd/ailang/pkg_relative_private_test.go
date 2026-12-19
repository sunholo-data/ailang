package main

import (
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/sunholo-data/ailang/internal/testutil"
)

// #2614: A test module's `./` import of an unexported sibling helper inside
// the same package must pass `ailang check --package` and `ailang test --package`,
// while external callers importing `pkg/<self>/<private>` must still be blocked
// by `[exports]`.
func TestPackageRelativeImportOfPrivateHelper(t *testing.T) {
	bin := buildAilang(t)
	dir := t.TempDir()
	writeFile(t, filepath.Join(dir, "ailang.toml"), `[package]
name = "probe/fixt"
version = "0.1.0"
edition = "1"

[exports]
modules = ["probe/fixt/lib"]
`)
	writeFile(t, filepath.Join(dir, "_fixtures.ail"), `module probe/fixt/_fixtures
export pure func config() -> int = 42
`)
	writeFile(t, filepath.Join(dir, "lib.ail"), `module probe/fixt/lib
export pure func answer() -> int = 42
`)
	writeFile(t, filepath.Join(dir, "lib_test.ail"), `module probe/fixt/lib_test
import ./_fixtures (config)
import ./lib (answer)
test "uses private fixture" { config() == answer() }
`)

	if stdout, stderr, exit := runAilangBin(t, bin, "check", "--package", dir); exit != 0 {
		t.Fatalf("check --package failed: exit=%d\nstdout=%s\nstderr=%s", exit, stdout, stderr)
	}
	if stdout, stderr, exit := runAilangBin(t, bin, "test", "--package", dir); exit != 0 {
		t.Fatalf("test --package failed: exit=%d\nstdout=%s\nstderr=%s", exit, stdout, stderr)
	}

	// External consumer importing pkg/probe/fixt/_fixtures must still be blocked.
	consumer := t.TempDir()
	rel, err := filepath.Rel(consumer, dir)
	if err != nil {
		t.Fatal(err)
	}
	writeFile(t, filepath.Join(consumer, "ailang.toml"), `[package]
name = "other/app"
version = "0.1.0"
edition = "1"

[dependencies]
"probe/fixt" = { path = "`+filepath.ToSlash(rel)+`" }

[exports]
modules = ["other/app/main"]
`)
	writeFile(t, filepath.Join(consumer, "main.ail"), `module other/app/main
import pkg/probe/fixt/_fixtures (config)
export pure func bad() -> int = config()
`)
	if stdout, stderr, exit := testutil.RunBounded(t, consumer, 60*time.Second, bin, "lock"); exit != 0 {
		t.Fatalf("lock consumer failed: exit=%d\nstdout=%s\nstderr=%s", exit, stdout, stderr)
	}

	stdout, stderr, exit := runAilangBin(t, bin, "check", "--package", consumer)
	combined := stdout + "\n" + stderr
	if exit == 0 || !strings.Contains(combined, "not exported") {
		t.Fatalf("external import of unexported module must fail: exit=%d\nstdout=%s\nstderr=%s", exit, stdout, stderr)
	}
}
