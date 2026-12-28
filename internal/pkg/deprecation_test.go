package pkg

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func writeManifestTOML(t *testing.T, content string) string {
	t.Helper()
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, ManifestFile), []byte(content), 0644); err != nil {
		t.Fatalf("write ailang.toml: %v", err)
	}
	return dir
}

func TestStabilityDeprecatedManifest_Valid(t *testing.T) {
	t.Run("deprecated with moved_to and note", func(t *testing.T) {
		dir := writeManifestTOML(t, `
[package]
name = "sunholo/relativity"
version = "0.15.1"
edition = "1"

[exports]
modules = ["sunholo/relativity/core"]

[stability]
level = "deprecated"
moved_to = "stapledon/relativity"
deprecation_note = "Moved to the stapledon/ namespace; 0.15.x remains frozen here."
`)
		m, err := LoadManifest(dir)
		if err != nil {
			t.Fatalf("LoadManifest failed: %v", err)
		}
		if m.Stability.Level != "deprecated" {
			t.Errorf("level = %q, want deprecated", m.Stability.Level)
		}
		if m.Stability.MovedTo != "stapledon/relativity" {
			t.Errorf("moved_to = %q, want stapledon/relativity", m.Stability.MovedTo)
		}
		if m.Stability.DeprecationNote != "Moved to the stapledon/ namespace; 0.15.x remains frozen here." {
			t.Errorf("deprecation_note = %q", m.Stability.DeprecationNote)
		}
	})

	t.Run("deprecated without moved_to", func(t *testing.T) {
		dir := writeManifestTOML(t, `
[package]
name = "sunholo/old_pkg"
version = "0.1.0"
edition = "1"

[stability]
level = "deprecated"
deprecation_note = "No longer maintained."
`)
		m, err := LoadManifest(dir)
		if err != nil {
			t.Fatalf("LoadManifest failed: %v", err)
		}
		if m.Stability.Level != "deprecated" || m.Stability.MovedTo != "" {
			t.Errorf("got stability = %+v", m.Stability)
		}
	})
}

func TestStabilityDeprecatedManifest_Invalid(t *testing.T) {
	cases := []struct {
		name    string
		toml    string
		wantErr string
	}{
		{
			name: "moved_to with stable level",
			toml: `
[package]
name = "sunholo/relativity"
version = "0.15.0"
edition = "1"

[stability]
level = "stable"
moved_to = "stapledon/relativity"
`,
			wantErr: "deprecated",
		},
		{
			name: "moved_to with empty level",
			toml: `
[package]
name = "sunholo/relativity"
version = "0.15.0"
edition = "1"

[stability]
moved_to = "stapledon/relativity"
`,
			wantErr: "deprecated",
		},
		{
			name: "self redirect",
			toml: `
[package]
name = "sunholo/relativity"
version = "0.15.0"
edition = "1"

[stability]
level = "deprecated"
moved_to = "sunholo/relativity"
`,
			wantErr: "itself",
		},
		{
			name: "bad moved_to single segment",
			toml: `
[package]
name = "sunholo/relativity"
version = "0.15.0"
edition = "1"

[stability]
level = "deprecated"
moved_to = "relativity"
`,
			wantErr: "vendor/name",
		},
		{
			name: "bad moved_to three segments",
			toml: `
[package]
name = "sunholo/relativity"
version = "0.15.0"
edition = "1"

[stability]
level = "deprecated"
moved_to = "stapledon/relativity/core"
`,
			wantErr: "vendor/name",
		},
		{
			name: "bad moved_to empty vendor",
			toml: `
[package]
name = "sunholo/relativity"
version = "0.15.0"
edition = "1"

[stability]
level = "deprecated"
moved_to = "/relativity"
`,
			wantErr: "must not be empty",
		},
		{
			name: "bad moved_to whitespace",
			toml: `
[package]
name = "sunholo/relativity"
version = "0.15.0"
edition = "1"

[stability]
level = "deprecated"
moved_to = "stapledon/rel ativity"
`,
			wantErr: "whitespace",
		},
		{
			name: "deprecation_note without deprecated level",
			toml: `
[package]
name = "sunholo/relativity"
version = "0.15.0"
edition = "1"

[stability]
level = "experimental"
deprecation_note = "Soon moving."
`,
			wantErr: "deprecated",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			dir := writeManifestTOML(t, tc.toml)
			_, err := LoadManifest(dir)
			if err == nil {
				t.Fatalf("expected error containing %q, got nil", tc.wantErr)
			}
			if !strings.Contains(strings.ToLower(err.Error()), strings.ToLower(tc.wantErr)) {
				t.Errorf("error = %q, want substring %q", err.Error(), tc.wantErr)
			}
		})
	}
}

func TestStabilityDeprecated_DoesNotChangeInterfaceHash(t *testing.T) {
	base := &PackageManifest{
		Package: PackageInfo{Name: "sunholo/relativity", Version: "0.15.0", Edition: "1"},
		Exports: ExportConfig{Modules: []string{"sunholo/relativity/core"}},
		Effects: EffectConfig{Max: []string{}},
	}
	deprecated := &PackageManifest{
		Package: base.Package,
		Exports: base.Exports,
		Effects: base.Effects,
		Stability: StabilityConfig{
			Level:           "deprecated",
			MovedTo:         "stapledon/relativity",
			DeprecationNote: "Moved to stapledon/",
		},
	}
	if InterfaceHash(base) != InterfaceHash(deprecated) {
		t.Errorf("InterfaceHash changed when adding deprecation metadata: %s vs %s",
			InterfaceHash(base), InterfaceHash(deprecated))
	}
}

func TestRegistryTypes_DeprecationJSONOmitEmpty(t *testing.T) {
	plain := IndexEntry{Name: "sunholo/a", Latest: "1.0.0", Stability: "stable"}
	data, err := json.Marshal(plain)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(data), "moved_to") || strings.Contains(string(data), "deprecation_note") {
		t.Errorf("empty deprecation fields must be omitted: %s", data)
	}

	dep := IndexEntry{
		Name:            "sunholo/relativity",
		Latest:          "0.15.1",
		Stability:       "deprecated",
		MovedTo:         "stapledon/relativity",
		DeprecationNote: "Moved to stapledon/",
	}
	data, err = json.Marshal(dep)
	if err != nil {
		t.Fatal(err)
	}
	var roundTrip IndexEntry
	if err := json.Unmarshal(data, &roundTrip); err != nil {
		t.Fatal(err)
	}
	if roundTrip.MovedTo != dep.MovedTo || roundTrip.DeprecationNote != dep.DeprecationNote {
		t.Errorf("roundtrip mismatch: %+v", roundTrip)
	}

	meta := MetadataManifest{
		Edition:         "1",
		Stability:       "deprecated",
		MovedTo:         "stapledon/relativity",
		DeprecationNote: "Moved to stapledon/",
	}
	metaBytes, err := json.Marshal(meta)
	if err != nil {
		t.Fatal(err)
	}
	var metaRT MetadataManifest
	if err := json.Unmarshal(metaBytes, &metaRT); err != nil {
		t.Fatal(err)
	}
	if metaRT.MovedTo != meta.MovedTo || metaRT.DeprecationNote != meta.DeprecationNote {
		t.Errorf("MetadataManifest roundtrip mismatch: %+v", metaRT)
	}
}

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func deprecatedTestRegistry(t *testing.T) *RegistryClient {
	t.Helper()
	index := RegistryIndex{Packages: []IndexEntry{
		{
			Name:            "sunholo/relativity",
			Latest:          "0.15.1",
			Versions:        []string{"0.15.0", "0.15.1"},
			AISummary:       "Relativistic physics",
			Tags:            []string{"domain:sim", "physics"},
			Stability:       "deprecated",
			MovedTo:         "stapledon/relativity",
			DeprecationNote: "Moved to stapledon/ namespace.",
			Exports:         []string{"relativity/core"},
		},
		{
			Name:      "stapledon/relativity",
			Latest:    "0.16.0",
			Versions:  []string{"0.16.0"},
			AISummary: "Relativistic physics",
			Tags:      []string{"domain:sim", "physics"},
			Stability: "experimental",
			Exports:   []string{"relativity/core"},
		},
		{
			Name:            "sunholo/abandoned",
			Latest:          "0.1.0",
			Versions:        []string{"0.1.0"},
			AISummary:       "Old utility",
			Stability:       "deprecated",
			DeprecationNote: "No longer maintained.",
		},
	}}
	body, err := json.Marshal(index)
	if err != nil {
		t.Fatal(err)
	}
	client := &http.Client{
		Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
			if r.URL.Path == "/index.json" {
				return &http.Response{
					StatusCode: http.StatusOK,
					Header:     http.Header{"Content-Type": []string{"application/json"}},
					Body:       io.NopCloser(bytes.NewReader(body)),
				}, nil
			}
			return &http.Response{
				StatusCode: http.StatusNotFound,
				Body:       io.NopCloser(strings.NewReader("not found")),
			}, nil
		}),
	}
	return &RegistryClient{BaseURL: "https://registry.test", httpClient: client}
}

func TestSearchPackages_HidesDeprecatedByDefaultAndIncludesWithOption(t *testing.T) {
	rc := deprecatedTestRegistry(t)

	defaultRes, err := rc.SearchPackages("relativity", "")
	if err != nil {
		t.Fatalf("SearchPackages: %v", err)
	}
	if len(defaultRes) != 1 || defaultRes[0].Name != "stapledon/relativity" {
		t.Fatalf("default search = %+v, want only stapledon/relativity", defaultRes)
	}

	allRes, err := rc.SearchPackagesWithOptions("relativity", "", SearchOptions{IncludeDeprecated: true})
	if err != nil {
		t.Fatalf("SearchPackagesWithOptions: %v", err)
	}
	if len(allRes) != 2 {
		t.Fatalf("include-deprecated search = %d results, want 2", len(allRes))
	}
}

func TestExportOverlap_IgnoresDeprecatedSourceMovingToTarget(t *testing.T) {
	index := &RegistryIndex{Packages: []IndexEntry{
		{Name: "sunholo/relativity", Stability: "deprecated", MovedTo: "stapledon/relativity", Exports: []string{"relativity/core"}},
		{Name: "other/pkg", Stability: "stable", Exports: []string{"relativity/core"}},
	}}
	gotTarget := ExportOverlap(index, "stapledon/relativity", []string{"relativity/core"})
	if !reflect.DeepEqual(gotTarget, []string{"other/pkg"}) {
		t.Errorf("ExportOverlap for migration target = %v, want [other/pkg]", gotTarget)
	}
	// Negative control: unrelated package still sees both overlaps.
	gotUnrelated := ExportOverlap(index, "unrelated/pkg", []string{"relativity/core"})
	if !reflect.DeepEqual(gotUnrelated, []string{"other/pkg", "sunholo/relativity"}) {
		t.Errorf("ExportOverlap for unrelated package = %v, want [other/pkg sunholo/relativity]", gotUnrelated)
	}
}

func TestWarnDeprecatedPackages_EmitsDEP001(t *testing.T) {
	rc := deprecatedTestRegistry(t)
	locked := []LockedPackage{
		{Name: "sunholo/relativity", Version: "0.15.0", Source: "registry"},
		{Name: "stapledon/relativity", Version: "0.16.0", Source: "registry"},
		{Name: "sunholo/abandoned", Version: "0.1.0", Source: "registry"},
		{Name: "sunholo/relativity", Version: "0.15.0", Source: "path"},
	}
	var buf bytes.Buffer
	rc.WarnDeprecatedPackages(&buf, locked)
	out := buf.String()

	if !strings.Contains(out, "WARNING DEP001: dependency sunholo/relativity@0.15.0 is deprecated — moved to stapledon/relativity") {
		t.Errorf("missing moved DEP001 line in:\n%s", out)
	}
	if !strings.Contains(out, "Run: ailang pkg migrate sunholo/relativity stapledon/relativity") {
		t.Errorf("missing migrate command hint in:\n%s", out)
	}
	if !strings.Contains(out, "WARNING DEP001: dependency sunholo/abandoned@0.1.0 is deprecated") {
		t.Errorf("missing plain deprecated DEP001 line in:\n%s", out)
	}
	if !strings.Contains(out, "No longer maintained.") {
		t.Errorf("missing deprecation note in:\n%s", out)
	}
	if strings.Contains(out, "stapledon/relativity@0.16.0") {
		t.Errorf("active package should not emit DEP001:\n%s", out)
	}
}

func TestQualityReport_MovedToTargetMissingEmitsWarningBadge(t *testing.T) {
	idx := &RegistryIndex{Packages: []IndexEntry{
		{Name: "stapledon/existing", Latest: "0.1.0"},
	}}
	mMissing := &PackageManifest{
		Package:   PackageInfo{Name: "sunholo/foo", Version: "0.1.0", Edition: "1"},
		Stability: StabilityConfig{Level: "deprecated", MovedTo: "stapledon/missing"},
	}
	mPresent := &PackageManifest{
		Package:   PackageInfo{Name: "sunholo/bar", Version: "0.1.0", Edition: "1"},
		Stability: StabilityConfig{Level: "deprecated", MovedTo: "stapledon/existing"},
	}
	if !MovedToTargetMissing(idx, mMissing) {
		t.Fatal("expected MovedToTargetMissing true for absent target")
	}
	if MovedToTargetMissing(idx, mPresent) {
		t.Fatal("expected MovedToTargetMissing false for present target")
	}

	r := BuildQualityReport(mMissing, ModePublisher, QualityInputs{
		CompileOK:            true,
		MovedToTargetMissing: true,
	}, false)
	foundBadge := false
	for _, b := range r.Badges {
		if b.Code == "DEP002" && b.Level == "warn" {
			foundBadge = true
		}
	}
	if !foundBadge {
		t.Errorf("expected DEP002 warn badge, got badges=%+v", r.Badges)
	}
	for _, g := range r.Gates {
		if g.Code == "DEP002" {
			t.Errorf("DEP002 must be advisory warn badge, not a hard gate: %+v", g)
		}
	}
}
