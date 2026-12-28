package pkg

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"
)

func withdrawnRegistry(t *testing.T) *RegistryClient {
	t.Helper()
	index := RegistryIndex{Packages: []IndexEntry{
		{Name: "test/a", Latest: "1.0.0", Versions: []string{"1.0.0"}, Withdrawn: map[string]StatusChange{
			"1.1.0": {State: VersionHidden, Date: "2026-12-01T10:00:00Z", Category: "licence", Note: "Being looked into."},
			"1.2.0": {State: VersionRemoved, Date: "2026-12-02T10:00:00Z", Category: "security", Note: "Use 1.3.0."},
		}},
		{Name: "test/b", Versions: []string{}, Withdrawn: map[string]StatusChange{"1.0.0": {State: VersionRemoved}}},
	}}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/index.json":
			_ = json.NewEncoder(w).Encode(index)
		case "/packages/test/a/1.0.0/package.tar.gz", "/packages/test/a/1.1.0/package.tar.gz":
			_, _ = w.Write([]byte("tarball"))
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(srv.Close)
	return &RegistryClient{BaseURL: srv.URL, httpClient: srv.Client()}
}

func TestWithdrawnVersionsAreNotOffered(t *testing.T) {
	rc := withdrawnRegistry(t)
	if latest, err := rc.ResolveLatestVersion("test/a"); err != nil || latest != "1.0.0" {
		t.Errorf("latest = %q, %v", latest, err)
	}
	if _, err := rc.ResolveLatestVersion("test/b"); err == nil || !strings.Contains(err.Error(), "no version available") {
		t.Errorf("a package with nothing left: %v", err)
	}
	found, err := rc.SearchPackages("", "")
	if err != nil || len(found) != 1 || found[0].Name != "test/a" {
		t.Errorf("search = %+v, %v", found, err)
	}
}

func TestDownloadingAWithdrawnVersion(t *testing.T) {
	rc := withdrawnRegistry(t)
	if data, err := rc.FetchPackage("test/a", "1.1.0"); err != nil || string(data) != "tarball" {
		t.Errorf("a hidden version must still download: %q %v", data, err)
	}
	_, err := rc.FetchPackage("test/a", "1.2.0")
	if err == nil || !strings.Contains(err.Error(), "removed from the registry (2026-12-02, security): Use 1.3.0.") {
		t.Errorf("removed: %v", err)
	}
	if _, err := rc.FetchPackage("test/a", "9.9.9"); err == nil || !strings.Contains(err.Error(), "not found") {
		t.Errorf("never published: %v", err)
	}
}

func TestLockedWithdrawnVersionsAreNamedOnce(t *testing.T) {
	rc := withdrawnRegistry(t)
	locked := []LockedPackage{
		{Name: "test/a", Version: "1.0.0", Source: "registry"}, {Name: "test/a", Version: "1.1.0", Source: "registry"},
		{Name: "test/a", Version: "1.2.0", Source: "registry"}, {Name: "test/a", Version: "1.2.0", Source: "path"},
	}
	var out bytes.Buffer
	rc.WarnWithdrawnPackages(&out, locked)
	rc.WarnWithdrawnPackages(&out, locked)
	if got := out.String(); strings.Count(got, "warning:") != 2 || !strings.Contains(got, "test/a@1.1.0 is hidden") || !strings.Contains(got, "test/a@1.2.0 was removed") {
		t.Errorf("warnings:\n%s", got)
	}
	out.Reset()
	unreachable := &RegistryClient{BaseURL: "http://127.0.0.1:1", httpClient: &http.Client{}}
	unreachable.WarnWithdrawnPackages(&out, locked)
	if got := out.String(); strings.Count(got, "could not check") != 1 {
		t.Errorf("an unreachable registry must be said once: %q", got)
	}
}

func TestVersionsSortByNumber(t *testing.T) {
	versions := []string{"0.10.0", "odd", "0.9.0", "0.9.10", "0.9.9"}
	SortVersions(versions)
	if want := []string{"odd", "0.9.0", "0.9.9", "0.9.10", "0.10.0"}; !reflect.DeepEqual(versions, want) {
		t.Errorf("sorted = %v", versions)
	}
	if LatestVersion([]string{"0.10.0", "0.9.0", "odd"}) != "0.10.0" || LatestVersion(nil) != "" {
		t.Error("latest is not the highest")
	}
}

func TestStatusNoteIsOnePlainLine(t *testing.T) {
	for note, ok := range map[string]bool{"": true, "Use 1.3.0.": true, "two\nlines": false, "\x1b[31mred": false, strings.Repeat("x", 301): false} {
		c := StatusChange{State: VersionHidden, Note: note}
		if err := c.Normalize(); (err == nil) != ok || ok && (c.Note == "" || c.Category != "other") {
			t.Errorf("%.20q: %+v, %v", note, c, err)
		}
	}
}
