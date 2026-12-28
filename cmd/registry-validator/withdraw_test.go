package main

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/sunholo-data/ailang/internal/pkg"
)

// registryWith returns a registry whose bucket holds the given versions of
// test/ported, published in that order. Every tarball was uploaded twice, so an
// old generation exists as well.
func registryWith(t *testing.T, versions ...string) (*validator, *fakeStore) {
	t.Helper()
	store, client := newFakeStore(t)
	v := &validator{bucket: client.Bucket("public"), private: client.Bucket("private"), apiKey: testSuperKey}
	v.cache = newRegistryCache(v.bucket, time.Hour)
	for _, version := range versions {
		publishRecord(t, v, store, version)
	}
	return v, store
}

func publishRecord(t *testing.T, v *validator, store *fakeStore, version string) {
	t.Helper()
	meta := pkg.PackageMetadata{Name: "test/ported", Version: version, PublishedAt: "2026-01-01T00:00:00Z",
		Manifest: pkg.MetadataManifest{AISummary: "summary of " + version, License: "MIT", Exports: []string{"test/ported/fit"},
			EffectsMax: []string{}, Tags: []string{"tag-" + version}, Dependencies: []string{"test/dep"}}}
	data, err := json.Marshal(meta)
	if err != nil {
		t.Fatal(err)
	}
	prefix := versionPrefix("test/ported", version)
	store.mu.Lock()
	store.put("public", prefix+"package.tar.gz", []byte("old "+version))
	store.put("public", prefix+"package.tar.gz", []byte("files of "+version))
	store.put("public", prefix+"AGENT.md", []byte("guide "+version))
	store.put("public", prefix+"metadata.json", data)
	store.mu.Unlock()
	if err := v.addToIndex(context.Background(), &meta); err != nil {
		t.Fatal(err)
	}
}

func setState(t *testing.T, v *validator, key, version, state string) *httptest.ResponseRecorder {
	t.Helper()
	body := `{"name":"test/ported","version":"` + version + `","state":"` + state + `","category":"licence"}`
	r := httptest.NewRequest(http.MethodPost, "/admin/version-status", strings.NewReader(body))
	r.Header.Set("X-API-Key", key)
	w := httptest.NewRecorder()
	v.handleVersionStatus(w, r)
	return w
}

func mustSet(t *testing.T, v *validator, version, state string) {
	t.Helper()
	if w := setState(t, v, testSuperKey, version, state); w.Code != http.StatusOK {
		t.Fatalf("%s to %s: %d %s", version, state, w.Code, w.Body.String())
	}
}

func rebuild(t *testing.T, v *validator) *httptest.ResponseRecorder {
	t.Helper()
	r := httptest.NewRequest(http.MethodPost, "/rebuild-index", nil)
	r.Header.Set("X-API-Key", testSuperKey)
	w := httptest.NewRecorder()
	v.handleRebuildIndex(w, r)
	return w
}

func currentEntry(t *testing.T, v *validator) pkg.IndexEntry {
	t.Helper()
	data, _, err := v.readObject(context.Background(), indexObject)
	if err != nil {
		t.Fatal(err)
	}
	var index pkg.RegistryIndex
	if err := json.Unmarshal(data, &index); err != nil {
		t.Fatal(err)
	}
	if len(index.Packages) != 1 {
		t.Fatalf("packages = %+v", index.Packages)
	}
	return index.Packages[0]
}

func record(t *testing.T, v *validator, version string) *pkg.VersionStatusRecord {
	t.Helper()
	r, _, err := v.readStatus(context.Background(), "test/ported", version)
	if err != nil {
		t.Fatal(err)
	}
	return r
}

// under lists a bucket's files of one version.
func under(store *fakeStore, bucket, version string, all bool) []string {
	files := []string{}
	for _, name := range store.names(bucket, all) {
		if file, ok := strings.CutPrefix(name, versionPrefix("test/ported", version)); ok {
			files = append(files, file)
		}
	}
	return files
}

// TST-LIC-09.
func TestRemovedVersionLeavesOnlyItsRecord(t *testing.T) {
	v, store := registryWith(t, "0.0.9", "0.1.0")
	mustSet(t, v, "0.1.0", pkg.VersionRemoved)

	if got := under(store, "public", "0.1.0", true); !reflect.DeepEqual(got, []string{"metadata.json", "status.json"}) {
		t.Errorf("public files, old generations included = %v", got)
	}
	private := under(store, "private", "0.1.0", true)
	if len(private) != 3 || strings.Count(strings.Join(private, " "), "package.tar.gz") != 2 {
		t.Errorf("private copies = %v, want both tarballs and AGENT.md", private)
	}
	entry := currentEntry(t, v)
	if entry.Latest != "0.0.9" || !reflect.DeepEqual(entry.Versions, []string{"0.0.9"}) || entry.AISummary != "summary of 0.0.9" || entry.Tags[0] != "tag-0.0.9" {
		t.Errorf("the package is not described by the version left: %+v", entry)
	}
	if entry.Withdrawn["0.1.0"].State != pkg.VersionRemoved {
		t.Errorf("withdrawn = %+v", entry.Withdrawn)
	}
	if changes := record(t, v, "0.1.0").Changes; len(changes) != 1 || changes[0].Category != "licence" || changes[0].Note == "" || changes[0].Date == "" {
		t.Errorf("record = %+v", changes)
	}

	// The number stays taken (the fixture is test/ported 0.1.0).
	v.apiKey = ""
	if w := postFixtureTarball(t, v, filepath.Join("..", "licence", "ported"), nil); w.Code != http.StatusConflict {
		t.Errorf("publishing a removed number: %d %s", w.Code, w.Body.String())
	}
	v.apiKey = testSuperKey

	// And a rebuild changes nothing.
	if w := rebuild(t, v); w.Code != http.StatusOK {
		t.Fatalf("rebuild: %d %s", w.Code, w.Body.String())
	}
	if again := currentEntry(t, v); !reflect.DeepEqual(again, entry) {
		t.Errorf("rebuild changed the entry:\nbefore %+v\nafter  %+v", entry, again)
	}

	for _, state := range []string{pkg.VersionActive, pkg.VersionHidden} {
		if w := setState(t, v, testSuperKey, "0.1.0", state); w.Code != http.StatusConflict {
			t.Errorf("removed to %s: %d, want 409", state, w.Code)
		}
	}
}

func TestHiddenVersionKeepsItsFilesAndCanComeBack(t *testing.T) {
	v, store := registryWith(t, "0.9.0", "0.10.0")
	v.private = nil // hiding does not need it
	before := under(store, "public", "0.10.0", false)
	mustSet(t, v, "0.10.0", pkg.VersionHidden)
	if entry := currentEntry(t, v); entry.Latest != "0.9.0" || entry.Withdrawn["0.10.0"].State != pkg.VersionHidden {
		t.Errorf("hidden: %+v", entry)
	}
	if after := under(store, "public", "0.10.0", false); !reflect.DeepEqual(after, append(before, "status.json")) {
		t.Errorf("files after hiding = %v, before %v", after, before)
	}

	// The package page shows it, marked.
	detail, err := v.cache.GetPackageDetail(context.Background(), "test/ported")
	if err != nil {
		t.Fatal(err)
	}
	if n := len(detail.Versions); n != 2 || detail.Versions[1].Status == nil || detail.Versions[0].Status != nil {
		t.Errorf("detail = %+v", detail.Versions)
	}

	mustSet(t, v, "0.9.0", pkg.VersionHidden)
	if entry := currentEntry(t, v); entry.Latest != "" || entry.Versions == nil || len(entry.Versions) != 0 {
		t.Errorf("with everything hidden: latest %q versions %#v", entry.Latest, entry.Versions)
	}
	mustSet(t, v, "0.10.0", pkg.VersionActive)
	if entry := currentEntry(t, v); entry.Latest != "0.10.0" || entry.AISummary != "summary of 0.10.0" || len(entry.Withdrawn) != 1 {
		t.Errorf("restored: %+v", entry)
	}
	if changes := record(t, v, "0.10.0").Changes; len(changes) != 2 {
		t.Errorf("record = %+v, want both changes", changes)
	}
}

func TestInterruptedRemovalCanBeFinished(t *testing.T) {
	v, store := registryWith(t, "0.1.0")

	store.refuse = func(method, bucket, _ string) bool { return method == http.MethodPost && bucket == "private" }
	if w := setState(t, v, testSuperKey, "0.1.0", pkg.VersionRemoved); w.Code != http.StatusInternalServerError {
		t.Fatalf("without a private copy: %d", w.Code)
	}
	if got := under(store, "public", "0.1.0", true); len(got) != 4 || len(record(t, v, "0.1.0").Changes) != 0 || currentEntry(t, v).Latest != "0.1.0" {
		t.Fatalf("something changed although no private copy was made: %v", got)
	}

	store.refuse = func(method, _, _ string) bool { return method == http.MethodDelete }
	if w := setState(t, v, testSuperKey, "0.1.0", pkg.VersionRemoved); w.Code != http.StatusInternalServerError || !strings.Contains(w.Body.String(), "same command again") {
		t.Fatalf("delete refused: %d %s", w.Code, w.Body.String())
	}
	store.refuse = nil
	mustSet(t, v, "0.1.0", pkg.VersionRemoved)
	if got := under(store, "public", "0.1.0", true); len(got) != 2 {
		t.Errorf("left after finishing: %v", got)
	}
	if changes := record(t, v, "0.1.0").Changes; len(changes) != 1 {
		t.Errorf("finishing added to the record: %+v", changes)
	}
}

func TestRemovalNeedsThePrivateBucket(t *testing.T) {
	v, store := registryWith(t, "0.1.0")
	v.private = nil
	before := store.names("public", true)
	if w := setState(t, v, testSuperKey, "0.1.0", pkg.VersionRemoved); w.Code != http.StatusServiceUnavailable {
		t.Errorf("%d %s", w.Code, w.Body.String())
	}
	if after := store.names("public", true); !reflect.DeepEqual(before, after) {
		t.Errorf("changed: %v to %v", before, after)
	}
}

// Before phase 3 `unpublish` deleted current files only. Removing such a version
// now deletes what is still downloadable, and brings its record back.
func TestRemovingAVersionDeletedEarlier(t *testing.T) {
	v, store := registryWith(t, "0.1.0")
	for _, o := range store.objects {
		if strings.HasPrefix(o.name, "packages/") || o.name == indexObject {
			o.deleted = true
		}
	}
	if w := setState(t, v, testSuperKey, "0.1.0", pkg.VersionHidden); w.Code != http.StatusNotFound {
		t.Errorf("hiding a deleted version: %d, want 404", w.Code)
	}
	mustSet(t, v, "0.1.0", pkg.VersionRemoved)
	if got := strings.Join(under(store, "public", "0.1.0", true), " "); strings.Contains(got, "package.tar.gz") || strings.Contains(got, "AGENT.md") {
		t.Errorf("still stored: %s", got)
	}
	if got := under(store, "public", "0.1.0", false); !reflect.DeepEqual(got, []string{"metadata.json", "status.json"}) {
		t.Errorf("record = %v", got)
	}
	if entry := currentEntry(t, v); entry.Withdrawn["0.1.0"].State != pkg.VersionRemoved || entry.Latest != "" {
		t.Errorf("entry = %+v", entry)
	}
	if w := setState(t, v, testSuperKey, "7.7.7", pkg.VersionRemoved); w.Code != http.StatusNotFound {
		t.Errorf("a version that never existed: %d, want 404", w.Code)
	}
}

func TestOnlyTheMaintainerWithdraws(t *testing.T) {
	v, store := registryWith(t, "0.1.0")
	scoped, key := scopedValidator(t, "test/*")
	v.keys = scoped.keys
	before := store.names("public", true)
	for _, k := range []string{"", key} {
		if w := setState(t, v, k, "0.1.0", pkg.VersionHidden); w.Code != http.StatusForbidden {
			t.Errorf("status with key %.5q: %d", k, w.Code)
		}
		r := httptest.NewRequest(http.MethodDelete, "/unpublish?name=test/ported&version=0.1.0", nil)
		r.Header.Set("X-API-Key", k)
		w := httptest.NewRecorder()
		if v.handleUnpublish(w, r); w.Code != http.StatusForbidden {
			t.Errorf("unpublish with key %.5q: %d", k, w.Code)
		}
	}
	if after := store.names("public", true); !reflect.DeepEqual(before, after) {
		t.Errorf("changed: %v to %v", before, after)
	}

	// What released clients send removes under the same rules.
	r := httptest.NewRequest(http.MethodDelete, "/unpublish?name=test/ported&version=0.1.0", nil)
	r.Header.Set("X-API-Key", testSuperKey)
	w := httptest.NewRecorder()
	if v.handleUnpublish(w, r); w.Code != http.StatusOK || record(t, v, "0.1.0").Current().State != pkg.VersionRemoved {
		t.Errorf("maintainer's unpublish: %d %s", w.Code, w.Body.String())
	}
}

func TestStatusChangeIsCheckedBeforeItIsPublic(t *testing.T) {
	v, _ := registryWith(t, "0.1.0")
	for _, body := range []string{
		`{"name":"test/ported","version":"0.1.0","state":"gone"}`,
		`{"name":"test/ported","version":"0.1.0","state":"hidden","category":"fraud"}`,
		`{"name":"test/ported","version":"0.1.0","state":"hidden","note":"two\nlines"}`,
		`{"name":"test/ported","version":"0.1.0","state":"hidden","note":"` + strings.Repeat("x", 301) + `"}`,
		`{"name":"test/ported","version":"","state":"hidden"}`,
		`{"name":"ported","version":"0.1.0","state":"hidden"}`,
	} {
		r := httptest.NewRequest(http.MethodPost, "/admin/version-status", strings.NewReader(body))
		r.Header.Set("X-API-Key", testSuperKey)
		w := httptest.NewRecorder()
		if v.handleVersionStatus(w, r); w.Code != http.StatusBadRequest {
			t.Errorf("%.80s: %d, want 400", body, w.Code)
		}
	}
}

func TestLatestIsTheHighestVersion(t *testing.T) {
	v, _ := registryWith(t, "0.9.0", "0.10.0", "0.9.1") // a fix for the older line, last
	entry := currentEntry(t, v)
	if entry.Latest != "0.10.0" || entry.AISummary != "summary of 0.10.0" || len(entry.Versions) != 3 {
		t.Errorf("after publishing: %+v", entry)
	}
	if w := rebuild(t, v); w.Code != http.StatusOK {
		t.Fatalf("rebuild: %d %s", w.Code, w.Body.String())
	}
	if entry = currentEntry(t, v); entry.Latest != "0.10.0" || !reflect.DeepEqual(entry.Versions, []string{"0.9.0", "0.9.1", "0.10.0"}) || entry.AISummary != "summary of 0.10.0" {
		t.Errorf("after a rebuild: %+v", entry)
	}
}

// A failure must never replace the index with a shorter one.
func TestFailedReadsLeaveTheIndexAlone(t *testing.T) {
	v, store := registryWith(t, "0.1.0")
	want := currentEntry(t, v)
	for what, refuse := range map[string]func(method, bucket, object string) bool{
		"listing":  func(m, _, o string) bool { return m == http.MethodGet && o == "" },
		"a record": func(m, _, o string) bool { return m == http.MethodGet && strings.HasSuffix(o, "metadata.json") },
		"index":    func(m, _, o string) bool { return m == http.MethodGet && o == indexObject },
	} {
		store.refuse = refuse
		if w := rebuild(t, v); w.Code != http.StatusInternalServerError {
			t.Errorf("%s unreadable: rebuild answered %d", what, w.Code)
		}
		if what == "index" {
			if err := v.addToIndex(context.Background(), &pkg.PackageMetadata{Name: "test/other", Version: "1.0.0"}); err == nil {
				t.Error("published into an index that could not be read")
			}
		}
		store.refuse = nil
		if got := currentEntry(t, v); !reflect.DeepEqual(got, want) {
			t.Errorf("%s unreadable: the index changed to %+v", what, got)
		}
	}
}

func TestIndexChangesAtTheSameTimeAreBothKept(t *testing.T) {
	v, store := registryWith(t, "0.1.0")
	once := false
	store.before = func(method, object string) {
		if method != http.MethodPost || object != indexObject || once {
			return
		}
		once = true // another publish lands between the read and the write
		if err := v.addToIndex(context.Background(), &pkg.PackageMetadata{Name: "test/ported", Version: "0.3.0"}); err != nil {
			t.Error(err)
		}
	}
	if err := v.addToIndex(context.Background(), &pkg.PackageMetadata{Name: "test/ported", Version: "0.2.0"}); err != nil {
		t.Fatal(err)
	}
	if entry := currentEntry(t, v); entry.Latest != "0.3.0" || len(entry.Versions) != 3 {
		t.Errorf("entry = %+v", entry)
	}
	for _, o := range store.objects {
		if o.name == indexObject && !strings.Contains(o.cacheControl, "no-store") {
			t.Errorf("the index may be cached: %q", o.cacheControl)
		}
	}
}

// Records from before tags and dependencies were kept say nothing about them.
func TestRebuildKeepsWhatOldRecordsLack(t *testing.T) {
	v, store := registryWith(t, "0.1.0")
	store.put("public", versionPrefix("test/ported", "0.1.0")+"metadata.json", []byte(`{"name":"test/ported","version":"0.1.0"}`))
	if w := rebuild(t, v); w.Code != http.StatusOK {
		t.Fatalf("rebuild: %d %s", w.Code, w.Body.String())
	}
	if entry := currentEntry(t, v); len(entry.Tags) != 1 || len(entry.Dependencies) != 1 {
		t.Errorf("tags %v, dependencies %v were lost", entry.Tags, entry.Dependencies)
	}
}
