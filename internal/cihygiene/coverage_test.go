package cihygiene

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

// Exercise the shared package selector through the CI profile filter (#2897).
func TestCoverageFromProfileKeepsExternalTests(t *testing.T) {
	mk, err := filepath.Abs("../../make/coverage.mk")
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	const want = "mode: set\n" +
		"example.org/m/internaltest/x.go:2.10,2.22 1 1\n" +
		"example.org/m/externaltest/x.go:2.10,2.22 1 1\n"
	for name, content := range map[string]string{
		"go.mod":                 "module example.org/m\n\ngo 1.22\n",
		"internaltest/x.go":      "package x\nfunc X() int { return 1 }\n",
		"internaltest/x_test.go": "package x\n",
		"externaltest/x.go":      "package x\nfunc X() int { return 1 }\n",
		"externaltest/x_test.go": "package x_test\n",
		"untested/x.go":          "package x\nfunc X() int { return 1 }\n",
		"coverage/raw.out":       want + "example.org/m/untested/x.go:2.10,2.22 1 0\n",
	} {
		path := filepath.Join(dir, name)
		if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(content), 0600); err != nil {
			t.Fatal(err)
		}
	}

	t.Setenv("GOWORK", "off")
	cmd := exec.Command("make", "-f", mk, "GOCMD=go", "coverage-from-profile")
	cmd.Dir = dir
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("coverage-from-profile: %v\n%s", err, out)
	}
	got, err := os.ReadFile(filepath.Join(dir, "coverage/coverage.out"))
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != want {
		t.Errorf("filtered profile = %q, want %q", got, want)
	}
}
