package pkg

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/sunholo-data/ailang/internal/config"
	"github.com/sunholo-data/ailang/internal/testutil"
)

// lockedFetchFixture is a fresh machine: an empty HOME cache, no package
// root, no agent policy, and a fake registry serving test/lib@0.2.3.
type lockedFetchFixture struct {
	home     string
	lock     *LockFile
	cacheDir string // where test/lib@0.2.3 lands
	mu       sync.Mutex
	requests []string
}

func newLockedFetchFixture(t *testing.T) *lockedFetchFixture {
	t.Helper()
	f := &lockedFetchFixture{home: t.TempDir()}
	testutil.SetHomeDir(t, f.home)
	t.Setenv(config.EnvPackageRoot, "")
	t.Setenv(config.EnvAgentPolicy, "")

	src := filepath.Join(t.TempDir(), "lib")
	writeManifest(t, src, "[package]\nname = \"test/lib\"\nversion = \"0.2.3\"\nedition = \"1\"\n")
	if err := os.WriteFile(filepath.Join(src, "core.ail"), []byte("module test/lib/core\nexport pure func answer() -> int = 42\n"), 0644); err != nil {
		t.Fatal(err)
	}
	tarball, err := CreateTarball(src)
	if err != nil {
		t.Fatal(err)
	}
	hash, err := ContentHash(src)
	if err != nil {
		t.Fatal(err)
	}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		f.mu.Lock()
		f.requests = append(f.requests, r.URL.Path)
		f.mu.Unlock()
		if r.URL.Path == "/packages/test/lib/0.2.3/package.tar.gz" {
			w.Write(tarball)
			return
		}
		http.NotFound(w, r)
	}))
	t.Cleanup(server.Close)
	t.Setenv(config.EnvRegistry, server.URL)

	f.lock = NewLockFile([]LockedPackage{{Name: "test/lib", Version: "0.2.3", Source: "registry", ContentHash: hash}}, "test")
	f.cacheDir, err = CachedPackagePath("test/lib", "0.2.3")
	if err != nil {
		t.Fatal(err)
	}
	return f
}

func (f *lockedFetchFixture) requestLog() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]string(nil), f.requests...)
}

// assertNothingCached: a refused fetch leaves neither the package nor a
// staging directory behind for a later compile to trust.
func (f *lockedFetchFixture) assertNothingCached(t *testing.T) {
	t.Helper()
	if pathExists(f.cacheDir) {
		t.Fatalf("refused fetch left %s in the cache", f.cacheDir)
	}
	entries, _ := os.ReadDir(filepath.Dir(f.cacheDir))
	for _, e := range entries {
		t.Errorf("refused fetch left debris: %s", e.Name())
	}
}

func assertNamedFetchError(t *testing.T, err error, cause string) {
	t.Helper()
	var rce *RegistryContentError
	if !errors.As(err, &rce) {
		t.Fatalf("want a *RegistryContentError (fatal at check), got %T: %v", err, err)
	}
	msg := err.Error()
	if !strings.Contains(msg, "test/lib@0.2.3") || !strings.Contains(msg, cause) {
		t.Fatalf("error must name test/lib@0.2.3 and %q: %v", cause, err)
	}
	if strings.Contains(msg, "lstat") || strings.Contains(msg, "no such file") || strings.Contains(msg, "ailang install") {
		t.Fatalf("raw filesystem error or ailang.toml-mutating hint leaked: %v", err)
	}
}

// The reported bug: a lock pinning a version this cache has never seen. The
// compile gate fetches exactly that version, verifies it against the lock's
// content_hash, and the hash check and the loader then find it.
func TestFetchMissingRegistryPackagesFetchesLockedVersion(t *testing.T) {
	f := newLockedFetchFixture(t)

	// Before the fetch the hash check names the package (the old raw lstat).
	if err := f.lock.ValidateContentHashesFrom(""); err == nil ||
		!strings.Contains(err.Error(), "test/lib@0.2.3 is pinned by ailang.lock but not in the cache") ||
		strings.Contains(err.Error(), "lstat") {
		t.Fatalf("missing locked package: want the named error, got %v", err)
	}

	if err := f.lock.FetchMissingRegistryPackages(); err != nil {
		t.Fatal(err)
	}
	// The index is read once afterwards, to say so if the version is hidden.
	if got := f.requestLog(); len(got) != 2 || got[0] != "/packages/test/lib/0.2.3/package.tar.gz" || got[1] != "/index.json" {
		t.Fatalf("want exactly one fetch of the locked version, then the index, got %v", got)
	}
	if err := f.lock.ValidateContentHashesFrom(""); err != nil {
		t.Fatalf("fetched package fails the lock's hash check: %v", err)
	}
	dir, err := NewPackageLoader(f.lock, t.TempDir()).packageDir(&f.lock.Packages[0])
	if err != nil || dir != f.cacheDir {
		t.Fatalf("loader: %q %v, want %q", dir, err, f.cacheDir)
	}
	entries, _ := os.ReadDir(filepath.Dir(f.cacheDir))
	if len(entries) != 1 || entries[0].Name() != "0.2.3" {
		t.Fatalf("cache must hold only the placed version, no staging debris: %v", entries)
	}

	// Present now: the next compile does not touch the network.
	if err := f.lock.FetchMissingRegistryPackages(); err != nil {
		t.Fatal(err)
	}
	if got := f.requestLog(); len(got) != 2 {
		t.Fatalf("cached package fetched again: %v", got)
	}
}

func TestFetchMissingRegistryPackagesHashMismatchFailsLoudly(t *testing.T) {
	f := newLockedFetchFixture(t)
	f.lock.Packages[0].ContentHash = "sha256:0000000000000000000000000000000000000000000000000000000000000000"
	err := f.lock.FetchMissingRegistryPackages()
	assertNamedFetchError(t, err, "downloaded content does not match ailang.lock")
	f.assertNothingCached(t)
}

func TestFetchMissingRegistryPackagesOfflineIsNamed(t *testing.T) {
	f := newLockedFetchFixture(t)
	t.Setenv(config.EnvRegistry, "http://127.0.0.1:1")
	err := f.lock.FetchMissingRegistryPackages()
	t.Log(err)
	assertNamedFetchError(t, err, "fetching it from http://127.0.0.1:1 failed")
	f.assertNothingCached(t)
}

func TestFetchMissingRegistryPackagesVersionAbsentFromRegistry(t *testing.T) {
	f := newLockedFetchFixture(t)
	f.lock.Packages[0].Version = "0.9.9"
	err := f.lock.FetchMissingRegistryPackages()
	if err == nil || !strings.Contains(err.Error(), "test/lib@0.9.9") || !strings.Contains(err.Error(), "not found in registry") {
		t.Fatalf("absent version: want a named not-found error, got %v", err)
	}
}

// Confined, the compile gate reaches no network and writes nothing under
// HOME: the registry client's refusal is the error.
func TestFetchMissingRegistryPackagesConfinedRefuses(t *testing.T) {
	f := newLockedFetchFixture(t)
	t.Setenv(config.EnvAgentPolicy, "policy.toml")
	err := f.lock.FetchMissingRegistryPackages()
	if !IsConfinedError(err) || !strings.Contains(err.Error(), "test/lib@0.2.3") {
		t.Fatalf("confined fetch: want a named confinement refusal, got %v", err)
	}
	if got := f.requestLog(); len(got) != 0 {
		t.Fatalf("confined compile reached the registry: %v", got)
	}
	if pathExists(filepath.Join(f.home, ".ailang")) {
		t.Fatal("confined compile wrote under HOME")
	}
}
