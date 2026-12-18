package main

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/sunholo-data/ailang/internal/config"
	"github.com/sunholo-data/ailang/internal/pkg"
	"github.com/sunholo-data/ailang/internal/testutil"
)

// The reported bug at the binary: a committed ailang.lock pins
// test/lib@0.1.0, the machine's cache has never seen it (fresh HOME, CI, a
// coordinator sandbox). `ailang check` fetches exactly the locked version and
// passes; offline it fails naming the package and the cause, never a raw
// lstat or an `ailang install` hint (install rewrites ailang.toml).
func TestPkgCheckFetchesLockedRegistryPackageMissingFromCache(t *testing.T) {
	bin := buildAilang(t)
	t.Setenv(config.EnvPackageRoot, "")
	t.Setenv(config.EnvAgentPolicy, "")

	src := filepath.Join(t.TempDir(), "lib")
	app := t.TempDir()
	if err := os.MkdirAll(src, 0755); err != nil {
		t.Fatal(err)
	}
	for path, data := range map[string]string{
		filepath.Join(app, "ailang.toml"): "[package]\nname = \"test/app\"\nversion = \"0.1.0\"\nedition = \"1\"\n[dependencies]\n\"test/lib\" = \"0.1.0\"\n",
		filepath.Join(app, "main.ail"):    "module test/app/main\nimport pkg/test/lib/core (answer)\nexport pure func main() -> int = answer()\n",
		filepath.Join(src, "ailang.toml"): "[package]\nname = \"test/lib\"\nversion = \"0.1.0\"\nedition = \"1\"\n",
		filepath.Join(src, "core.ail"):    "module test/lib/core\nexport pure func answer() -> int = 42\n",
	} {
		if err := os.WriteFile(path, []byte(data), 0644); err != nil {
			t.Fatal(err)
		}
	}
	tarball, err := pkg.CreateTarball(src)
	if err != nil {
		t.Fatal(err)
	}
	hash, err := pkg.ContentHash(src)
	if err != nil {
		t.Fatal(err)
	}
	lf := pkg.NewLockFile([]pkg.LockedPackage{{Name: "test/lib", Version: "0.1.0", Source: "registry", ContentHash: hash}}, "test")
	if err := lf.Save(app); err != nil {
		t.Fatal(err)
	}
	var fetches atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/packages/test/lib/0.1.0/package.tar.gz" {
			fetches.Add(1)
			w.Write(tarball)
			return
		}
		http.NotFound(w, r)
	}))
	defer server.Close()
	entry := filepath.Join(app, "main.ail")
	manifestBefore, _ := os.ReadFile(filepath.Join(app, "ailang.toml"))

	// Online, empty cache: fetched once, verified, check passes.
	testutil.SetHomeDir(t, t.TempDir())
	t.Setenv(config.EnvRegistry, server.URL)
	out, stderr, exit := runAilangBin(t, bin, "check", entry)
	if exit != 0 || fetches.Load() != 1 {
		t.Fatalf("check with the locked version missing from the cache: exit %d, %d fetches\n%s%s", exit, fetches.Load(), out, stderr)
	}
	if manifestAfter, _ := os.ReadFile(filepath.Join(app, "ailang.toml")); string(manifestAfter) != string(manifestBefore) {
		t.Fatal("check rewrote ailang.toml")
	}

	// Offline, empty cache: a named failure.
	testutil.SetHomeDir(t, t.TempDir())
	t.Setenv(config.EnvRegistry, "http://127.0.0.1:1")
	_, stderr, exit = runAilangBin(t, bin, "check", entry)
	if exit == 0 || !strings.Contains(stderr, "test/lib@0.1.0 is pinned by ailang.lock but not in the cache") ||
		strings.Contains(stderr, "lstat") || strings.Contains(stderr, "ailang install") {
		t.Fatalf("offline check: want a named fetch failure, got exit %d\n%s", exit, stderr)
	}
}
