package main

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/sunholo-data/ailang/internal/pkg"
)

func TestUnpublishAsksForExactlyOneChange(t *testing.T) {
	var got map[string]string
	var calls []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls = append(calls, r.Method+" "+r.URL.Path)
		got = nil
		_ = json.NewDecoder(r.Body).Decode(&got)
		_, _ = io.WriteString(w, `{"message":"done","remaining_versions":[]}`)
	}))
	defer srv.Close()
	t.Setenv("AILANG_REGISTRY_VALIDATOR", srv.URL)
	t.Setenv("AILANG_REGISTRY_API_KEY", "k")
	for flags, state := range map[string]string{"--force": "removed", "--hide": "hidden", "--restore": "active"} {
		if err := pkgUnpublishCommand([]string{"test/a@1.0.0", flags, "--category", "licence"}); err != nil {
			t.Fatalf("%s: %v", flags, err)
		}
		if got["state"] != state || got["category"] != "licence" || got["name"] != "test/a" || got["version"] != "1.0.0" {
			t.Errorf("%s sent %v", flags, got)
		}
	}
	n := len(calls)
	for _, args := range [][]string{{"test/a@1.0.0", "--hide", "--restore"}, {"test/a", "--force"}, {"test/a@1.0.0", "--force", "--category", "x"}} {
		if err := pkgUnpublishCommand(args); err == nil {
			t.Errorf("%v accepted", args)
		}
	}
	if len(calls) != n {
		t.Errorf("a refused command reached the registry: %v", calls[n:])
	}
}

// A registry from before phase 3 deletes everything on DELETE /unpublish.
func TestUnpublishNeverFallsBackToDeleting(t *testing.T) {
	var calls []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls = append(calls, r.Method+" "+r.URL.Path)
		http.NotFound(w, r)
	}))
	defer srv.Close()
	t.Setenv("AILANG_REGISTRY_VALIDATOR", srv.URL)
	t.Setenv("AILANG_REGISTRY_API_KEY", "k")
	err := pkgUnpublishCommand([]string{"test/a@1.0.0", "--hide"})
	if err == nil || !strings.Contains(err.Error(), "does not support") || len(calls) != 1 || calls[0] != "POST /admin/version-status" {
		t.Errorf("err = %v, calls = %v", err, calls)
	}
}

func TestInstallRefusesWithdrawnVersions(t *testing.T) {
	index := pkg.RegistryIndex{Packages: []pkg.IndexEntry{{Name: "test/a", Versions: []string{}, Withdrawn: map[string]pkg.StatusChange{
		"1.0.0": {State: pkg.VersionHidden, Note: "n"}, "2.0.0": {State: pkg.VersionRemoved, Note: "n"}}}}}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { _ = json.NewEncoder(w).Encode(index) }))
	defer srv.Close()
	t.Setenv("AILANG_REGISTRY", srv.URL)
	t.Chdir(t.TempDir())
	check := func(version string) error { return refuseWithdrawn(pkg.NewRegistryClient(), "test/a", version) }
	if check("1.0.0") == nil || check("2.0.0") == nil || check("3.0.0") != nil {
		t.Errorf("hidden %v, removed %v, other %v", check("1.0.0"), check("2.0.0"), check("3.0.0"))
	}
	for version, allowed := range map[string]bool{"1.0.0": true, "2.0.0": false} {
		lock := pkg.NewLockFile([]pkg.LockedPackage{{Name: "test/a", Version: version, Source: "registry", ContentHash: "sha256:0"}}, "test")
		if err := lock.Save("."); err != nil {
			t.Fatal(err)
		}
		if err := check(version); (err == nil) != allowed {
			t.Errorf("%s in the lock: %v", version, err)
		}
	}
}
