package pkg

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestLoadManifestPackageVersion(t *testing.T) {
	dir := t.TempDir()
	load := func(version string) error {
		t.Helper()
		data := fmt.Sprintf("[package]\nname = \"test/lib\"\nversion = %q\nedition = \"1\"\n", version)
		if err := os.WriteFile(filepath.Join(dir, ManifestFile), []byte(data), 0600); err != nil {
			t.Fatal(err)
		}
		m, err := LoadManifest(dir)
		if err == nil && m.Package.Version != version {
			t.Errorf("version changed from %q to %q", version, m.Package.Version)
		}
		return err
	}
	for _, version := range []string{
		"0.0.0", "1.20.300", "1.2.3-rc.1", "1.2.3+build.007",
		"1.2.3-0.01a.beta-2+linux-x86.00",
	} {
		if err := load(version); err != nil {
			t.Errorf("valid version %q rejected: %v", version, err)
		}
	}
	for _, version := range []string{
		"one", "dev", "unknown", "v1.2.3", "1.2", "1.2.3.4",
		"01.2.3", "1.02.3", "1.2.03", "1.-2.3", "1.2.+3",
		"1.2.3-", "1.2.3-rc..1", "1.2.3-rc.01", "1.2.3-rc_1",
		"1.2.3+", "1.2.3+build.", "1.2.3+a+b", "1.2.3+bad metadata",
	} {
		if err := load(version); err == nil || !strings.Contains(err.Error(), "[package].version") || !strings.Contains(err.Error(), version) {
			t.Errorf("expected diagnostic naming [package].version and %q, got %v", version, err)
		}
	}
}
