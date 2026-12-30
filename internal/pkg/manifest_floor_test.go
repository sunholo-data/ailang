package pkg

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func writeManifestFixture(t *testing.T, content string) string {
	t.Helper()
	dir := t.TempDir()
	path := filepath.Join(dir, ManifestFile)
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	return dir
}

func TestRaisePackageFloor_HappyPathBytePreserving(t *testing.T) {
	orig := `# Top-level header comment
[package]
name = "sunholo/auth_server"
version = "0.1.0"
edition = "1"
# ailang = ">=0.1.0"  -- commented-out floor must not match
ailang = ">=0.9.5" # keep inline comment

[exports]
modules = ["sunholo/auth_server/cli", "sunholo/auth_server/types"]

[effects]
max = ["IO"]
`
	dir := writeManifestFixture(t, orig)

	raised, oldFloor, err := RaisePackageFloor(dir, ">=0.31.0")
	if err != nil {
		t.Fatalf("RaisePackageFloor: %v", err)
	}
	if !raised {
		t.Fatal("expected raised = true")
	}
	if oldFloor != ">=0.9.5" {
		t.Errorf("oldFloor = %q, want %q", oldFloor, ">=0.9.5")
	}

	gotBytes, err := os.ReadFile(filepath.Join(dir, ManifestFile))
	if err != nil {
		t.Fatal(err)
	}
	want := strings.Replace(orig, `ailang = ">=0.9.5"`, `ailang = ">=0.31.0"`, 1)
	if string(gotBytes) != want {
		t.Errorf("rewritten manifest mismatch:\ngot:\n%s\nwant:\n%s", string(gotBytes), want)
	}

	m, err := LoadManifest(dir)
	if err != nil {
		t.Fatalf("LoadManifest after rewrite: %v", err)
	}
	if m.Package.AILANG != ">=0.31.0" {
		t.Errorf("parsed Package.AILANG = %q, want %q", m.Package.AILANG, ">=0.31.0")
	}
}

func TestRaisePackageFloor_PackageSectionNotFirst(t *testing.T) {
	orig := `[exports]
modules = ["test/pkg/core"]

[package]
name = "test/pkg"
version = "0.1.0"
edition = "1"
ailang = ">=0.9.5"
`
	dir := writeManifestFixture(t, orig)

	raised, oldFloor, err := RaisePackageFloor(dir, ">=0.27.0")
	if err != nil {
		t.Fatalf("RaisePackageFloor: %v", err)
	}
	if !raised || oldFloor != ">=0.9.5" {
		t.Fatalf("got raised=%v oldFloor=%q, want true, >=0.9.5", raised, oldFloor)
	}
	got, err := os.ReadFile(filepath.Join(dir, ManifestFile))
	if err != nil {
		t.Fatal(err)
	}
	want := strings.Replace(orig, `">=0.9.5"`, `">=0.27.0"`, 1)
	if string(got) != want {
		t.Errorf("rewritten manifest mismatch:\ngot:\n%s\nwant:\n%s", string(got), want)
	}
}

func TestRaisePackageFloor_IgnoresMultilineStringValue(t *testing.T) {
	orig := `[package]
name = "test/pkg"
version = "0.1.0"
edition = "1"
description = """
Example:
ailang = ">=0.9.5"
"""
ailang = ">=0.9.5"

[exports]
modules = ["test/pkg/core"]
`
	dir := writeManifestFixture(t, orig)

	raised, _, err := RaisePackageFloor(dir, ">=0.31.0")
	if err != nil {
		t.Fatalf("RaisePackageFloor: %v", err)
	}
	if !raised {
		t.Fatal("expected raised = true")
	}
	got, err := os.ReadFile(filepath.Join(dir, ManifestFile))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(got), "Example:\nailang = \">=0.9.5\"\n\"\"\"") {
		t.Errorf("multiline description was corrupted:\n%s", string(got))
	}
	m, err := LoadManifest(dir)
	if err != nil {
		t.Fatalf("LoadManifest: %v", err)
	}
	if m.Package.AILANG != ">=0.31.0" {
		t.Errorf("parsed Package.AILANG = %q, want >=0.31.0", m.Package.AILANG)
	}
}

func TestRaisePackageFloor_EqualIsNoOp(t *testing.T) {
	orig := `[package]
name = "test/pkg"
version = "0.1.0"
edition = "1"
ailang = ">=0.31.0"

[exports]
modules = ["test/pkg/core"]
`
	dir := writeManifestFixture(t, orig)

	raised, oldFloor, err := RaisePackageFloor(dir, ">=0.31.0")
	if err != nil {
		t.Fatalf("unexpected error on equal floor: %v", err)
	}
	if raised {
		t.Fatal("expected raised = false for equal floor")
	}
	if oldFloor != ">=0.31.0" {
		t.Errorf("oldFloor = %q, want >=0.31.0", oldFloor)
	}
	got, err := os.ReadFile(filepath.Join(dir, ManifestFile))
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != orig {
		t.Errorf("file modified on no-op")
	}
}

func TestRaisePackageFloor_LoweringRefused(t *testing.T) {
	orig := `[package]
name = "test/pkg"
version = "0.1.0"
edition = "1"
ailang = ">=0.31.0"

[exports]
modules = ["test/pkg/core"]
`
	dir := writeManifestFixture(t, orig)

	raised, oldFloor, err := RaisePackageFloor(dir, ">=0.27.0")
	if err == nil {
		t.Fatal("expected error when attempting to lower floor")
	}
	if raised {
		t.Error("expected raised = false on error")
	}
	if oldFloor != ">=0.31.0" {
		t.Errorf("oldFloor = %q, want >=0.31.0", oldFloor)
	}
	if !strings.Contains(err.Error(), "lower") && !strings.Contains(err.Error(), "raise-only") {
		t.Errorf("expected raise-only/lower error message, got: %v", err)
	}
	got, readErr := os.ReadFile(filepath.Join(dir, ManifestFile))
	if readErr != nil {
		t.Fatal(readErr)
	}
	if string(got) != orig {
		t.Error("file must remain untouched after refused lowering")
	}
}

func TestRaisePackageFloor_LoudRefusals(t *testing.T) {
	cases := []struct {
		name     string
		manifest string
		newFloor string
	}{
		{
			name: "missing ailang key",
			manifest: `[package]
name = "test/pkg"
version = "0.1.0"
edition = "1"

[exports]
modules = ["test/pkg/core"]
`,
			newFloor: ">=0.31.0",
		},
		{
			name: "comment-only false match",
			manifest: `[package]
name = "test/pkg"
version = "0.1.0"
edition = "1"
# ailang = ">=0.9.5"

[exports]
modules = ["test/pkg/core"]
`,
			newFloor: ">=0.31.0",
		},
		{
			name: "unsupported current constraint caret",
			manifest: `[package]
name = "test/pkg"
version = "0.1.0"
edition = "1"
ailang = "^0.9.5"

[exports]
modules = ["test/pkg/core"]
`,
			newFloor: ">=0.31.0",
		},
		{
			name: "unsupported current constraint range",
			manifest: `[package]
name = "test/pkg"
version = "0.1.0"
edition = "1"
ailang = ">=0.9.5, <1.0.0"

[exports]
modules = ["test/pkg/core"]
`,
			newFloor: ">=0.31.0",
		},
		{
			name: "unsupported current constraint dev",
			manifest: `[package]
name = "test/pkg"
version = "0.1.0"
edition = "1"
ailang = "dev"

[exports]
modules = ["test/pkg/core"]
`,
			newFloor: ">=0.31.0",
		},
		{
			name: "unsupported target floor without >=",
			manifest: `[package]
name = "test/pkg"
version = "0.1.0"
edition = "1"
ailang = ">=0.9.5"

[exports]
modules = ["test/pkg/core"]
`,
			newFloor: "0.31.0",
		},
		{
			name: "unsupported multiline ailang spelling",
			manifest: `[package]
name = "test/pkg"
version = "0.1.0"
edition = "1"
ailang = """
>=0.9.5"""

[exports]
modules = ["test/pkg/core"]
`,
			newFloor: ">=0.31.0",
		},
		{
			name: "dotted package.ailang spelling refused loudly",
			manifest: `package.name = "test/pkg"
package.version = "0.1.0"
package.edition = "1"
package.ailang = ">=0.9.5"

[exports]
modules = ["test/pkg/core"]
`,
			newFloor: ">=0.31.0",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			dir := writeManifestFixture(t, tc.manifest)
			raised, _, err := RaisePackageFloor(dir, tc.newFloor)
			if err == nil {
				t.Fatalf("expected error for %s, got nil (raised=%v)", tc.name, raised)
			}
			if raised {
				t.Fatalf("expected raised=false on error for %s", tc.name)
			}
			got, readErr := os.ReadFile(filepath.Join(dir, ManifestFile))
			if readErr != nil {
				t.Fatal(readErr)
			}
			if string(got) != tc.manifest {
				t.Errorf("manifest was modified despite error in %s", tc.name)
			}
		})
	}
}

func TestRewritePackageFloorBytes_AmbiguousMatchesRefused(t *testing.T) {
	dupKeys := `[package]
name = "test/pkg"
ailang = ">=0.9.5"
ailang = ">=0.10.0"
`
	if _, err := rewritePackageFloorBytes([]byte(dupKeys), ">=0.31.0", "ailang.toml"); err == nil || !strings.Contains(err.Error(), "ambiguous") {
		t.Fatalf("expected ambiguous key error, got: %v", err)
	}

	dupHeaders := `[package]
name = "test/pkg"
ailang = ">=0.9.5"
[package]
version = "0.1.0"
`
	if _, err := rewritePackageFloorBytes([]byte(dupHeaders), ">=0.31.0", "ailang.toml"); err == nil || !strings.Contains(err.Error(), "ambiguous") {
		t.Fatalf("expected ambiguous [package] header error, got: %v", err)
	}
}
