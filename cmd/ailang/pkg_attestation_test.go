package main

import (
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/sunholo-data/ailang/internal/testutil"
)

// #3027: an ordinary source file can contribute failing properties even
// when every named test in the package passes.
func TestPublishDryRun_AttestsDerivedProperties(t *testing.T) {
	bin := buildAilang(t)
	registry, _ := smokeTestRegistry(t)
	t.Setenv("AILANG_REGISTRY", registry)
	dir := t.TempDir()
	writeFile(t, filepath.Join(dir, "ailang.toml"), `[package]
name = "probe/attest"
version = "0.1.0"
edition = "1"
[exports]
modules = ["probe/attest/m"]
`)
	writeFile(t, filepath.Join(dir, "m.ail"), `module probe/attest/m
export pure func broken(x: int) -> int
  ensures { result == 1 }
{ 0 }
`)
	for _, tc := range []struct {
		name, want string
		files      int
	}{
		{"contract only", "1 files, 0 passed, 1 failed, 0 skipped", 1},
		{"with passing named test", "2 files, 1 passed, 1 failed, 0 skipped", 2},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if tc.files == 2 {
				writeFile(t, filepath.Join(dir, "m_test.ail"), `module probe/attest/m_test
test "passes" { true }
`)
			}
			out, stderr, _ := testutil.RunBounded(t, dir, 90*time.Second, bin, "publish", "--dry-run")
			if !strings.Contains(out, "[attested] "+tc.want) {
				t.Errorf("want %s in dry run:\n%s%s", tc.want, out, stderr)
			}
			if got := discoverAttestedChecks(dir).Tests; got.Files != tc.files || got.Failed != 0 {
				t.Errorf("discovery should count %d files without executing: %+v", tc.files, got)
			}
		})
	}
}
