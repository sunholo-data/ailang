package pkg

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func newTestRegistryClient(index RegistryIndex) *RegistryClient {
	body, _ := json.Marshal(index)
	return NewRegistryClientWithHTTPClient("https://registry.test", &http.Client{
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
	})
}

func TestManifest_StabilityDeprecationValidation(t *testing.T) {
	tests := []struct {
		name    string
		toml    string
		wantErr string
	}{
		{
			name: "deprecated without moved_to is valid",
			toml: `[package]
name = "sunholo/relativity"
version = "0.15.1"
edition = "1"

[stability]
level = "deprecated"
deprecation_note = "Legacy package, no replacement."
`,
		},
		{
			name: "deprecated with moved_to and note is valid",
			toml: `[package]
name = "sunholo/relativity"
version = "0.15.1"
edition = "1"

[stability]
level = "deprecated"
moved_to = "stapledon/relativity"
deprecation_note = "Moved to the stapledon/ namespace; 0.15.x remains frozen here."
`,
		},
		{
			name: "moved_to rejected when level is stable",
			toml: `[package]
name = "sunholo/relativity"
version = "0.15.1"
edition = "1"

[stability]
level = "stable"
moved_to = "stapledon/relativity"
`,
			wantErr: "deprecated",
		},
		{
			name: "moved_to rejected when level is empty",
			toml: `[package]
name = "sunholo/relativity"
version = "0.15.1"
edition = "1"

[stability]
moved_to = "stapledon/relativity"
`,
			wantErr: "deprecated",
		},
		{
			name: "deprecation_note rejected when level is experimental",
			toml: `[package]
name = "sunholo/relativity"
version = "0.15.1"
edition = "1"

[stability]
level = "experimental"
deprecation_note = "not deprecated yet"
`,
			wantErr: "deprecated",
		},
		{
			name: "self-redirect rejected",
			toml: `[package]
name = "sunholo/relativity"
version = "0.15.1"
edition = "1"

[stability]
level = "deprecated"
moved_to = "sunholo/relativity"
`,
			wantErr: "same as",
		},
		{
			name: "invalid moved_to format missing slash",
			toml: `[package]
name = "sunholo/relativity"
version = "0.15.1"
edition = "1"

[stability]
level = "deprecated"
moved_to = "relativity"
`,
			wantErr: "vendor/name",
		},
		{
			name: "invalid moved_to format extra slash",
			toml: `[package]
name = "sunholo/relativity"
version = "0.15.1"
edition = "1"

[stability]
level = "deprecated"
moved_to = "stapledon/relativity/extra"
`,
			wantErr: "vendor/name",
		},
		{
			name: "invalid moved_to format empty segment",
			toml: `[package]
name = "sunholo/relativity"
version = "0.15.1"
edition = "1"

[stability]
level = "deprecated"
moved_to = "stapledon/"
`,
			wantErr: "vendor/name",
		},
		{
			name: "invalid moved_to format whitespace",
			toml: `[package]
name = "sunholo/relativity"
version = "0.15.1"
edition = "1"

[stability]
level = "deprecated"
moved_to = "stapledon/rel ativity"
`,
			wantErr: "vendor/name",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), ManifestFile)
			if err := os.WriteFile(path, []byte(tc.toml), 0644); err != nil {
				t.Fatalf("write manifest: %v", err)
			}
			m, err := LoadManifestFile(path)
			if tc.wantErr != "" {
				if err == nil {
					t.Fatalf("expected error containing %q, got nil", tc.wantErr)
				}
				if !strings.Contains(err.Error(), tc.wantErr) {
					t.Fatalf("error = %q, want substring %q", err.Error(), tc.wantErr)
				}
				return
			}
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if m.Stability.Level != "deprecated" {
				t.Errorf("Stability.Level = %q, want deprecated", m.Stability.Level)
			}
		})
	}
}

func TestRegistryTypes_DeprecationJSONRoundTrip(t *testing.T) {
	entry := IndexEntry{
		Name:            "sunholo/relativity",
		Latest:          "0.15.1",
		Stability:       "deprecated",
		MovedTo:         "stapledon/relativity",
		DeprecationNote: "Moved to stapledon/ namespace.",
	}
	data, err := json.Marshal(entry)
	if err != nil {
		t.Fatalf("marshal IndexEntry: %v", err)
	}
	if !strings.Contains(string(data), `"moved_to":"stapledon/relativity"`) {
		t.Errorf("expected moved_to in JSON, got %s", string(data))
	}
	if !strings.Contains(string(data), `"deprecation_note":"Moved to stapledon/ namespace."`) {
		t.Errorf("expected deprecation_note in JSON, got %s", string(data))
	}

	var decoded IndexEntry
	if err := json.Unmarshal(data, &decoded); err != nil {
		t.Fatalf("unmarshal IndexEntry: %v", err)
	}
	if decoded.MovedTo != entry.MovedTo || decoded.DeprecationNote != entry.DeprecationNote {
		t.Errorf("round-trip mismatch: got %+v", decoded)
	}

	// Backward compatibility: omitempty omits fields when empty.
	plain := IndexEntry{Name: "sunholo/auth", Latest: "0.1.0", Stability: "stable"}
	plainJSON, err := json.Marshal(plain)
	if err != nil {
		t.Fatalf("marshal plain IndexEntry: %v", err)
	}
	if strings.Contains(string(plainJSON), "moved_to") || strings.Contains(string(plainJSON), "deprecation_note") {
		t.Errorf("empty deprecation fields must be omitted, got %s", string(plainJSON))
	}

	meta := MetadataManifest{
		Stability:       "deprecated",
		MovedTo:         "stapledon/relativity",
		DeprecationNote: "Moved.",
	}
	metaJSON, err := json.Marshal(meta)
	if err != nil {
		t.Fatalf("marshal MetadataManifest: %v", err)
	}
	var decodedMeta MetadataManifest
	if err := json.Unmarshal(metaJSON, &decodedMeta); err != nil {
		t.Fatalf("unmarshal MetadataManifest: %v", err)
	}
	if decodedMeta.MovedTo != "stapledon/relativity" || decodedMeta.DeprecationNote != "Moved." {
		t.Errorf("MetadataManifest round-trip mismatch: %+v", decodedMeta)
	}
}

func TestRegistryClient_SearchExcludesDeprecatedByDefault(t *testing.T) {
	rc := newTestRegistryClient(RegistryIndex{
		Schema: "ailang.registry/v1",
		Packages: []IndexEntry{
			{Name: "sunholo/relativity", Latest: "0.15.1", Stability: "deprecated", MovedTo: "stapledon/relativity", AISummary: "Relativity physics", Tags: []string{"physics"}},
			{Name: "stapledon/relativity", Latest: "0.16.0", Stability: "stable", AISummary: "Relativity physics", Tags: []string{"physics"}},
		},
	})

	// Default SearchPackages hides deprecated packages.
	results, err := rc.SearchPackages("relativity", "")
	if err != nil {
		t.Fatalf("SearchPackages: %v", err)
	}
	if len(results) != 1 || results[0].Name != "stapledon/relativity" {
		t.Fatalf("default search = %+v, want only stapledon/relativity", results)
	}

	// SearchPackagesWithOptions(..., true) includes deprecated packages.
	allResults, err := rc.SearchPackagesWithOptions("relativity", "", true)
	if err != nil {
		t.Fatalf("SearchPackagesWithOptions: %v", err)
	}
	if len(allResults) != 2 {
		t.Fatalf("include-deprecated search = %d results, want 2", len(allResults))
	}
}

func TestExportOverlap_SelfMigrationExemption(t *testing.T) {
	index := &RegistryIndex{Packages: []IndexEntry{
		{
			Name:      "sunholo/relativity",
			Stability: "deprecated",
			MovedTo:   "stapledon/relativity",
			Exports:   []string{"relativity/core"},
		},
		{
			Name:      "other/physics",
			Stability: "stable",
			Exports:   []string{"relativity/core"},
		},
	}}

	got := ExportOverlap(index, "stapledon/relativity", []string{"relativity/core"})
	if len(got) != 1 || got[0] != "other/physics" {
		t.Fatalf("ExportOverlap = %v, want [other/physics] (sunholo/relativity moved_to self must be exempt)", got)
	}
}

func TestQualityReport_MovedToTargetMissingWarnsNotBlocks(t *testing.T) {
	m := &PackageManifest{
		Package: PackageInfo{Name: "sunholo/relativity", Version: "0.15.1", Edition: "1"},
		Stability: StabilityConfig{
			Level:   "deprecated",
			MovedTo: "stapledon/relativity",
		},
		Effects: EffectConfig{Max: []string{}},
	}
	in := QualityInputs{
		CompileOK:            true,
		CompileFiles:         1,
		MovedToTargetMissing: true,
	}
	r := BuildQualityReport(m, ModeServer, in, false)
	if r.HasGates() {
		t.Fatalf("moved_to missing target must warn, not hard-gate: gates=%+v", r.Gates)
	}
	found := false
	for _, b := range r.Badges {
		if b.Code == DiagDepTargetMissing && b.Level == "warn" && strings.Contains(b.Msg, "stapledon/relativity") {
			found = true
			break
		}
	}
	if !found {
		t.Fatalf("expected %s warn badge naming stapledon/relativity, got badges=%+v", DiagDepTargetMissing, r.Badges)
	}

	// When target exists, no DEP002 badge.
	in.MovedToTargetMissing = false
	r2 := BuildQualityReport(m, ModeServer, in, false)
	for _, b := range r2.Badges {
		if b.Code == DiagDepTargetMissing {
			t.Fatalf("unexpected %s badge when target exists: %+v", DiagDepTargetMissing, b)
		}
	}
}

func TestRegistryClient_WarnDeprecatedPackages(t *testing.T) {
	rc := newTestRegistryClient(RegistryIndex{
		Schema: "ailang.registry/v1",
		Packages: []IndexEntry{
			{
				Name:            "sunholo/relativity",
				Latest:          "0.15.1",
				Stability:       "deprecated",
				MovedTo:         "stapledon/relativity",
				DeprecationNote: "Moved to stapledon/ namespace.",
			},
			{
				Name:      "sunholo/auth",
				Latest:    "0.2.0",
				Stability: "stable",
			},
		},
	})
	locked := []LockedPackage{
		{Name: "sunholo/relativity", Version: "0.15.0", Source: "registry"},
		{Name: "sunholo/auth", Version: "0.2.0", Source: "registry"},
	}

	var buf bytes.Buffer
	rc.WarnDeprecatedPackages(&buf, locked)
	out := buf.String()

	if !strings.Contains(out, "WARNING DEP001: dependency sunholo/relativity@0.15.0 is deprecated — moved to stapledon/relativity") {
		t.Errorf("missing DEP001 headline in output:\n%s", out)
	}
	if !strings.Contains(out, "Run: ailang pkg migrate sunholo/relativity stapledon/relativity") {
		t.Errorf("missing migrate hint in output:\n%s", out)
	}
	if strings.Contains(out, "sunholo/auth") {
		t.Errorf("non-deprecated package should not be warned:\n%s", out)
	}

	// Unreachable registry must not panic or error out.
	offline := NewRegistryClientWithHTTPClient("https://registry.invalid", &http.Client{
		Transport: roundTripFunc(func(*http.Request) (*http.Response, error) {
			return nil, errors.New("network unreachable")
		}),
	})
	var offBuf bytes.Buffer
	offline.WarnDeprecatedPackages(&offBuf, locked)
}
