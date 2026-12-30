package pkg

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func mockIndexClient(index RegistryIndex) *RegistryClient {
	data, _ := json.Marshal(index)
	return &RegistryClient{
		BaseURL: "https://registry.test",
		httpClient: &http.Client{
			Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
				if strings.HasPrefix(r.URL.Path, "/index.json") {
					return &http.Response{
						StatusCode: http.StatusOK,
						Header:     http.Header{"Content-Type": []string{"application/json"}},
						Body:       io.NopCloser(bytes.NewReader(data)),
					}, nil
				}
				return &http.Response{
					StatusCode: http.StatusNotFound,
					Body:       io.NopCloser(strings.NewReader("not found")),
				}, nil
			}),
		},
	}
}

func TestLoadManifest_DeprecatedStability(t *testing.T) {
	cases := []struct {
		name      string
		stability string
		wantErr   string
		wantLevel string
		wantMoved string
		wantNote  string
	}{
		{
			name: "valid deprecated with moved_to and note",
			stability: `[stability]
level = "deprecated"
moved_to = "stapledon/relativity"
deprecation_note = "Moved to the stapledon/ namespace; 0.15.x remains frozen here."
`,
			wantLevel: "deprecated",
			wantMoved: "stapledon/relativity",
			wantNote:  "Moved to the stapledon/ namespace; 0.15.x remains frozen here.",
		},
		{
			name: "valid deprecated without moved_to",
			stability: `[stability]
level = "deprecated"
deprecation_note = "Use std/json instead."
`,
			wantLevel: "deprecated",
			wantNote:  "Use std/json instead.",
		},
		{
			name: "rejects moved_to when level is stable",
			stability: `[stability]
level = "stable"
moved_to = "stapledon/relativity"
`,
			wantErr: "moved_to",
		},
		{
			name: "rejects moved_to when level is omitted",
			stability: `[stability]
moved_to = "stapledon/relativity"
`,
			wantErr: "moved_to",
		},
		{
			name: "rejects deprecation_note when level is experimental",
			stability: `[stability]
level = "experimental"
deprecation_note = "stale"
`,
			wantErr: "deprecation_note",
		},
		{
			name: "rejects invalid moved_to format single segment",
			stability: `[stability]
level = "deprecated"
moved_to = "relativity"
`,
			wantErr: "vendor/name",
		},
		{
			name: "rejects invalid moved_to format three segments",
			stability: `[stability]
level = "deprecated"
moved_to = "stapledon/relativity/core"
`,
			wantErr: "vendor/name",
		},
		{
			name: "rejects invalid moved_to with empty segment",
			stability: `[stability]
level = "deprecated"
moved_to = "stapledon/"
`,
			wantErr: "vendor/name",
		},
		{
			name: "rejects invalid moved_to with whitespace",
			stability: `[stability]
level = "deprecated"
moved_to = "staple don/relativity"
`,
			wantErr: "moved_to",
		},
		{
			name: "rejects self-redirect moved_to",
			stability: `[stability]
level = "deprecated"
moved_to = "sunholo/relativity"
`,
			wantErr: "self",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			content := `[package]
name = "sunholo/relativity"
version = "0.15.1"
edition = "1"

` + tc.stability
			if err := os.WriteFile(filepath.Join(dir, ManifestFile), []byte(content), 0644); err != nil {
				t.Fatal(err)
			}
			m, err := LoadManifest(dir)
			if tc.wantErr != "" {
				if err == nil {
					t.Fatalf("expected error containing %q, got nil", tc.wantErr)
				}
				if !strings.Contains(strings.ToLower(err.Error()), strings.ToLower(tc.wantErr)) {
					t.Fatalf("error %q does not contain %q", err.Error(), tc.wantErr)
				}
				return
			}
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if m.Stability.Level != tc.wantLevel {
				t.Errorf("Level = %q, want %q", m.Stability.Level, tc.wantLevel)
			}
			if m.Stability.MovedTo != tc.wantMoved {
				t.Errorf("MovedTo = %q, want %q", m.Stability.MovedTo, tc.wantMoved)
			}
			if m.Stability.DeprecationNote != tc.wantNote {
				t.Errorf("DeprecationNote = %q, want %q", m.Stability.DeprecationNote, tc.wantNote)
			}
		})
	}
}

func TestInterfaceHash_UnaffectedByDeprecationMetadata(t *testing.T) {
	base := &PackageManifest{
		Package: PackageInfo{Name: "sunholo/relativity", Version: "0.15.1", Edition: "1"},
		Exports: ExportConfig{Modules: []string{"sunholo/relativity/core"}},
		Effects: EffectConfig{Max: []string{}},
	}
	deprecated := &PackageManifest{
		Package: PackageInfo{Name: "sunholo/relativity", Version: "0.15.1", Edition: "1"},
		Exports: ExportConfig{Modules: []string{"sunholo/relativity/core"}},
		Effects: EffectConfig{Max: []string{}},
		Stability: StabilityConfig{
			Level:           "deprecated",
			MovedTo:         "stapledon/relativity",
			DeprecationNote: "Moved to stapledon/",
		},
	}
	if got, want := InterfaceHash(deprecated), InterfaceHash(base); got != want {
		t.Fatalf("InterfaceHash changed on deprecation: got %q, want %q", got, want)
	}
}

func TestRegistryTypes_DeprecationJSON(t *testing.T) {
	plain := IndexEntry{Name: "sunholo/json", Latest: "0.1.0", Stability: "stable"}
	rawPlain, err := json.Marshal(plain)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(rawPlain), "moved_to") || strings.Contains(string(rawPlain), "deprecation_note") {
		t.Fatalf("non-deprecated IndexEntry should omit moved_to/deprecation_note, got: %s", rawPlain)
	}

	dep := IndexEntry{
		Name:            "sunholo/relativity",
		Latest:          "0.15.1",
		Stability:       "deprecated",
		MovedTo:         "stapledon/relativity",
		DeprecationNote: "Moved to stapledon/",
	}
	rawDep, err := json.Marshal(dep)
	if err != nil {
		t.Fatal(err)
	}
	var roundTrip IndexEntry
	if err := json.Unmarshal(rawDep, &roundTrip); err != nil {
		t.Fatal(err)
	}
	if roundTrip.MovedTo != "stapledon/relativity" || roundTrip.DeprecationNote != "Moved to stapledon/" {
		t.Fatalf("round-trip mismatch: %+v", roundTrip)
	}

	mm := MetadataManifest{
		Edition:         "1",
		Stability:       "deprecated",
		MovedTo:         "stapledon/relativity",
		DeprecationNote: "Moved to stapledon/",
	}
	rawMM, err := json.Marshal(mm)
	if err != nil {
		t.Fatal(err)
	}
	var rtMM MetadataManifest
	if err := json.Unmarshal(rawMM, &rtMM); err != nil {
		t.Fatal(err)
	}
	if rtMM.MovedTo != "stapledon/relativity" || rtMM.DeprecationNote != "Moved to stapledon/" {
		t.Fatalf("MetadataManifest round-trip mismatch: %+v", rtMM)
	}

	idx := &RegistryIndex{Packages: []IndexEntry{plain, dep}}
	if found := idx.FindEntry("sunholo/relativity"); found == nil || found.MovedTo != "stapledon/relativity" {
		t.Fatalf("FindEntry failed: %+v", found)
	}
	if missing := idx.FindEntry("sunholo/nonexistent"); missing != nil {
		t.Fatalf("FindEntry should return nil for missing, got %+v", missing)
	}
}

func TestSearchPackagesWithOptions_DeprecatedFiltering(t *testing.T) {
	index := RegistryIndex{
		Schema: "ailang.registry/v1",
		Packages: []IndexEntry{
			{
				Name:            "sunholo/relativity",
				Latest:          "0.15.1",
				Stability:       "deprecated",
				MovedTo:         "stapledon/relativity",
				DeprecationNote: "Moved to stapledon/",
				AISummary:       "Special relativity physics",
				Tags:            []string{"physics", "domain:sim"},
			},
			{
				Name:      "stapledon/relativity",
				Latest:    "0.16.0",
				Stability: "stable",
				AISummary: "Special relativity physics",
				Tags:      []string{"physics", "domain:sim"},
			},
		},
	}
	client := mockIndexClient(index)

	// Default SearchPackages hides deprecated packages.
	got, err := client.SearchPackages("relativity", "")
	if err != nil {
		t.Fatalf("SearchPackages: %v", err)
	}
	if len(got) != 1 || got[0].Name != "stapledon/relativity" {
		t.Fatalf("default search = %+v, want only stapledon/relativity", got)
	}

	// Opt-in includeDeprecated returns both.
	gotAll, err := client.SearchPackagesWithOptions("relativity", "", true)
	if err != nil {
		t.Fatalf("SearchPackagesWithOptions: %v", err)
	}
	if len(gotAll) != 2 {
		t.Fatalf("includeDeprecated search len = %d, want 2 (%+v)", len(gotAll), gotAll)
	}
}

func TestExportOverlap_IgnoresMovedToPredecessor(t *testing.T) {
	index := &RegistryIndex{Packages: []IndexEntry{
		{
			Name:      "sunholo/relativity",
			Stability: "deprecated",
			MovedTo:   "stapledon/relativity",
			Exports:   []string{"relativity/core"},
		},
		{
			Name:    "other/relativity",
			Exports: []string{"relativity/core"},
		},
	}}

	got := ExportOverlap(index, "stapledon/relativity", []string{"relativity/core"})
	if strings.Join(got, ",") != "other/relativity" {
		t.Fatalf("ExportOverlap = %v, want [other/relativity] (sunholo/relativity has moved_to=stapledon/relativity)", got)
	}
}

func TestWarnDeprecatedPackages_DEP001(t *testing.T) {
	index := &RegistryIndex{Packages: []IndexEntry{
		{
			Name:            "sunholo/relativity",
			Latest:          "0.15.1",
			Stability:       "deprecated",
			MovedTo:         "stapledon/relativity",
			DeprecationNote: "Moved to stapledon/",
		},
		{
			Name:            "sunholo/old_util",
			Latest:          "0.2.0",
			Stability:       "deprecated",
			DeprecationNote: "Use std/string instead.",
		},
		{
			Name:      "sunholo/json",
			Latest:    "0.3.0",
			Stability: "stable",
		},
	}}
	locked := []LockedPackage{
		{Name: "sunholo/relativity", Version: "0.15.0", Source: "registry"},
		{Name: "sunholo/old_util", Version: "0.2.0", Source: "registry"},
		{Name: "sunholo/json", Version: "0.3.0", Source: "registry"},
	}

	var buf bytes.Buffer
	count := WarnDeprecatedPackages(index, &buf, locked)
	if count != 2 {
		t.Fatalf("WarnDeprecatedPackages count = %d, want 2; output:\n%s", count, buf.String())
	}
	out := buf.String()
	for _, want := range []string{
		"WARNING DEP001: dependency sunholo/relativity@0.15.0 is deprecated — moved to stapledon/relativity",
		"Run: ailang pkg migrate sunholo/relativity stapledon/relativity",
		"WARNING DEP001: dependency sunholo/old_util@0.2.0 is deprecated",
		"Use std/string instead.",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("output missing %q:\n%s", want, out)
		}
	}
	if strings.Contains(out, "sunholo/json") {
		t.Errorf("non-deprecated package should not be warned:\n%s", out)
	}
}

func TestBuildQualityReport_MovedToMissingTargetWarning(t *testing.T) {
	m := &PackageManifest{
		Package: PackageInfo{Name: "sunholo/relativity", Version: "0.15.1", Edition: "1"},
		Exports: ExportConfig{Modules: []string{"sunholo/relativity/core"}},
		Effects: EffectConfig{Max: []string{}},
		Stability: StabilityConfig{
			Level:   "deprecated",
			MovedTo: "stapledon/relativity",
		},
	}

	in := QualityInputs{
		CompileOK:            true,
		MovedToTargetMissing: true,
	}
	r := BuildQualityReport(m, ModePublisher, in, false)
	foundBadge := false
	for _, b := range r.Badges {
		if strings.Contains(b.Msg, "stapledon/relativity") && b.Level == "warn" {
			foundBadge = true
			break
		}
	}
	if !foundBadge {
		t.Fatalf("expected warn badge for missing moved_to target, got badges=%+v gates=%+v", r.Badges, r.Gates)
	}
	if r.HasGates() {
		t.Fatalf("missing moved_to target must be warn (not hard gate) by default, got gates=%+v", r.Gates)
	}

	// When target exists, no warning is emitted.
	in.MovedToTargetMissing = false
	rOK := BuildQualityReport(m, ModePublisher, in, false)
	for _, b := range rOK.Badges {
		if strings.Contains(b.Msg, "stapledon/relativity") {
			t.Fatalf("unexpected moved_to badge when target exists: %+v", b)
		}
	}
}
