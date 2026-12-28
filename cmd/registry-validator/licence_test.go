package main

import (
	"encoding/json"
	"net/http"
	"os/exec"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/sunholo-data/ailang/internal/pkg"
	"github.com/sunholo-data/ailang/internal/smt"
)

// TST-LIC-04: `ailang pkg quality` on the working directory and the registry on
// the uploaded tarball report the same licence, files, sources and findings, and
// the registry banks them. The package has no dependencies, so nothing may differ.
func TestPublish_LicenceReportMatchesThePublishers(t *testing.T) {
	if !smt.Z3Available() {
		t.Skip("z3 not available (Windows CI has no z3)")
	}
	buildWorktreeAilangOnPath(t)
	fixture := filepath.Join("..", "licence", "ported") // relative to testdata/quality

	w := postFixtureTarball(t, &validator{}, fixture, nil)
	if w.Code != http.StatusOK {
		t.Fatalf("publish exited %d: %s", w.Code, w.Body.String())
	}
	var meta pkg.PackageMetadata
	if err := json.Unmarshal(w.Body.Bytes(), &meta); err != nil {
		t.Fatal(err)
	}
	dir := filepath.Join("..", "..", "internal", "pkg", "testdata", "licence", "ported")
	out, err := exec.Command("ailang", "pkg", "quality", "--json", "--no-run", dir).Output()
	if err != nil {
		t.Fatalf("pkg quality: %v\n%s", err, out)
	}
	var local pkg.QualityReport
	if err := json.Unmarshal(out, &local); err != nil {
		t.Fatal(err)
	}

	if meta.Quality == nil || meta.Quality.Licence == nil || !reflect.DeepEqual(meta.Quality.Licence, local.Licence) {
		t.Errorf("licensing differs:\nregistry  %+v\npublisher %+v", meta.Quality, local.Licence)
	}
	for side, r := range map[string]*pkg.QualityReport{"registry": meta.Quality, "publisher": &local} {
		for _, f := range append(r.Badges, r.Gates...) {
			if f.Code >= "PUB033" && f.Code <= "PUB039" {
				t.Errorf("%s: %s %s", side, f.Code, f.Msg)
			}
		}
	}

	// The record for the version.
	if meta.Manifest.License != "Apache-2.0" || meta.Manifest.Attribution == nil || len(meta.Manifest.Attribution.Source) != 2 {
		t.Errorf("declared licence and sources not banked: %+v", meta.Manifest)
	}
	if len(meta.LicenseFiles) != 2 || meta.LicenseFiles[0].Path != "LICENSE" || meta.LicenseFiles[0].SHA256 == "" || meta.LicenseFiles[1].Path != pkg.ThirdPartyNoticesFile {
		t.Errorf("license_files = %+v", meta.LicenseFiles)
	}
}

// The index follows the latest version, including back to "not declared".
func TestIndexEntryFollowsTheLatestDeclaration(t *testing.T) {
	entry := pkg.IndexEntry{Name: "test/x"}
	describePackage(&entry, &pkg.PackageMetadata{Manifest: pkg.MetadataManifest{License: "MIT", Attribution: &pkg.Attribution{
		Sources: "listed", Source: []pkg.AttributionSource{{Name: "a", Relation: pkg.RelationPortedFrom}}}}})
	if entry.License != "MIT" || entry.Attribution == nil || entry.Attribution.Relations[pkg.RelationPortedFrom] != 1 {
		t.Errorf("entry = %+v", entry)
	}
	describePackage(&entry, &pkg.PackageMetadata{})
	data, err := json.Marshal(entry)
	if err != nil {
		t.Fatal(err)
	}
	var fields map[string]interface{}
	if err := json.Unmarshal(data, &fields); err != nil {
		t.Fatal(err)
	}
	if _, ok := fields["attribution"]; ok || entry.License != "" {
		t.Errorf("an undeclared version kept the older statement: %s", data)
	}
}
