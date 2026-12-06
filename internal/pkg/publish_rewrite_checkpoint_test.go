package pkg

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// M-PKG-PARALLEL-AGENTS Sprint 3, M5: publishing a package whose path
// dependencies resolve to checkpoints pins the registry version with the
// checkpoint's bytes, or refuses (PUB026).

type fakeRegistry struct {
	versions map[string]map[string]string // name -> version -> content hash
	failOn   string                       // version whose metadata fetch fails
}

func (f *fakeRegistry) FetchIndex() (*RegistryIndex, error) {
	idx := &RegistryIndex{}
	for name, vs := range f.versions {
		e := IndexEntry{Name: name}
		for v := range vs {
			e.Versions = append(e.Versions, v)
		}
		idx.Packages = append(idx.Packages, e)
	}
	return idx, nil
}

func (f *fakeRegistry) FetchMetadata(name, version string) (*PackageMetadata, error) {
	if version == f.failOn {
		return nil, fmt.Errorf("registry returned HTTP 503 for metadata of %s@%s", name, version)
	}
	return &PackageMetadata{Name: name, Version: version, ContentHash: f.versions[name][version]}, nil
}

// TST-PKGPAR-24 (a)-(d)
func TestPinCheckpointDependencyVersion(t *testing.T) {
	reg := &fakeRegistry{versions: map[string]map[string]string{"demo/core": {
		"0.1.0": "sha256:old", "0.2.0": "sha256:cp", "0.10.0": "sha256:cp", "0.11.0": "sha256:newer",
	}}}
	// (a) exact match pinned; (c) two matches pin the lowest (semver, not
	// lexical: 0.2.0 < 0.10.0); (d) a newer version with other bytes is not chosen.
	if v, err := PinCheckpointDependencyVersion(reg, "demo/core", "sha256:cp"); err != nil || v != "0.2.0" {
		t.Fatalf("pin = %q, %v; want 0.2.0", v, err)
	}
	// (b) the checkpoint is ahead of everything published: PUB026.
	_, err := PinCheckpointDependencyVersion(reg, "demo/core", "sha256:ahead")
	if !IsPUB026(err) || !strings.Contains(err.Error(), "publish demo/core first") || !strings.Contains(err.Error(), "sha256:ahead") {
		t.Fatalf("checkpoint ahead of the registry: %v", err)
	}
	if _, err := PinCheckpointDependencyVersion(reg, "demo/absent", "sha256:cp"); !IsPUB026(err) {
		t.Fatalf("package never published: %v", err)
	}
	// A lookup failure is not "no match": it must not read as PUB026.
	reg.failOn = "0.1.0"
	if _, err := PinCheckpointDependencyVersion(reg, "demo/core", "sha256:cp"); err == nil || IsPUB026(err) {
		t.Fatalf("lookup failure reported as %v", err)
	}
}

func TestRewritePathDepsPinsCheckpointDeps(t *testing.T) {
	old := checkpointPinRegistry
	t.Cleanup(func() { checkpointPinRegistry = old })
	checkpointPinRegistry = func() registryVersionSource {
		return &fakeRegistry{versions: map[string]map[string]string{"demo/core": {"0.3.0": "sha256:cp", "0.4.0": "sha256:other"}}}
	}

	root := t.TempDir()
	write := func(rel, body string) {
		p := filepath.Join(root, filepath.FromSlash(rel))
		_ = os.MkdirAll(filepath.Dir(p), 0o755)
		if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("core/ailang.toml", "[package]\nname = \"demo/core\"\nversion = \"0.9.0\"\nedition = \"1\"\n")
	write("util/ailang.toml", "[package]\nname = \"demo/util\"\nversion = \"0.5.0\"\nedition = \"1\"\n")
	write("app/ailang.toml", "[package]\nname = \"demo/app\"\nversion = \"1.0.0\"\nedition = \"1\"\n[dependencies]\n"+
		"\"demo/core\" = { path = \"../core\", resolve = \"checkpoint\" }\n\"demo/util\" = { path = \"../util\" }\n")
	app := filepath.Join(root, "app")
	cp := LockedPackage{Name: "demo/core", Version: "0.9.0", ContentHash: "sha256:cp", Source: "path", Path: "../core", CheckpointDigest: "sha256:d", CheckpointDir: "/store/d"}
	util := LockedPackage{Name: "demo/util", Version: "0.5.0", ContentHash: "sha256:u", Source: "path", Path: "../util"}
	if err := NewLockFile([]LockedPackage{cp, util}, "test").Save(app); err != nil {
		t.Fatal(err)
	}

	rewrites, err := RewritePathDeps(app, app)
	if err != nil {
		t.Fatal(err)
	}
	got, _ := os.ReadFile(filepath.Join(app, ManifestFile))
	// The checkpoint dep is pinned to the registry version with its bytes,
	// never its local manifest version (0.9.0); the plain path dep is unchanged
	// behaviour (local manifest version).
	if !strings.Contains(string(got), "\"demo/core\" = \"0.3.0\"") || !strings.Contains(string(got), "\"demo/util\" = \"0.5.0\"") {
		t.Fatalf("rewritten manifest:\n%s", got)
	}
	if len(rewrites) != 2 {
		t.Fatalf("rewrites: %+v", rewrites)
	}

	// Checkpoint ahead of the registry: PUB026 and the manifest untouched.
	write("app/ailang.toml", "[package]\nname = \"demo/app\"\nversion = \"1.0.0\"\nedition = \"1\"\n[dependencies]\n"+
		"\"demo/core\" = { path = \"../core\", resolve = \"checkpoint\" }\n")
	cp.ContentHash = "sha256:ahead"
	_ = NewLockFile([]LockedPackage{cp}, "test").Save(app)
	before, _ := os.ReadFile(filepath.Join(app, ManifestFile))
	if _, err := RewritePathDeps(app, app); !IsPUB026(err) {
		t.Fatalf("want PUB026, got %v", err)
	}
	if after, _ := os.ReadFile(filepath.Join(app, ManifestFile)); string(after) != string(before) {
		t.Fatal("PUB026 rewrote the manifest")
	}
}

func TestIsPUB026Wrapped(t *testing.T) {
	err := fmt.Errorf("publish: %w", &PublishPinError{Package: "demo/core", ContentHash: "sha256:x"})
	if !IsPUB026(err) || IsPUB026(errors.New("PUB026 in text only")) {
		t.Fatal("IsPUB026 must match the typed error, not text")
	}
}
