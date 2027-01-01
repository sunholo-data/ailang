package pkg

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func writeManifestTOML(t *testing.T, content string) string {
	t.Helper()
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, ManifestFile), []byte(content), 0o644); err != nil {
		t.Fatalf("write manifest: %v", err)
	}
	return dir
}

func TestManifestIFC_ValidEgressForbid(t *testing.T) {
	dir := writeManifestTOML(t, `[package]
name = "acme/docapp"
version = "0.1.0"
edition = "1"

[exports]
modules = ["acme/docapp/core"]

[ifc]
egress_forbid = ["pii", "doc_content"]
`)
	m, err := LoadManifest(dir)
	if err != nil {
		t.Fatalf("LoadManifest failed for valid [ifc] egress_forbid: %v", err)
	}
	if len(m.IFC.EgressForbid) != 2 || m.IFC.EgressForbid[0] != "pii" || m.IFC.EgressForbid[1] != "doc_content" {
		t.Fatalf("unexpected EgressForbid: %v", m.IFC.EgressForbid)
	}
}

func TestManifestIFC_EmptyOrAbsentAllowed(t *testing.T) {
	for _, tc := range []struct {
		name string
		toml string
	}{
		{
			name: "absent ifc table",
			toml: "[package]\nname = \"acme/plain\"\nversion = \"0.1.0\"\nedition = \"1\"\n[exports]\nmodules = [\"acme/plain/core\"]\n",
		},
		{
			name: "empty egress_forbid",
			toml: "[package]\nname = \"acme/plain\"\nversion = \"0.1.0\"\nedition = \"1\"\n[exports]\nmodules = [\"acme/plain/core\"]\n[ifc]\negress_forbid = []\n",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := writeManifestTOML(t, tc.toml)
			m, err := LoadManifest(dir)
			if err != nil {
				t.Fatalf("LoadManifest failed: %v", err)
			}
			if len(m.IFC.EgressForbid) != 0 {
				t.Fatalf("expected empty EgressForbid, got %v", m.IFC.EgressForbid)
			}
		})
	}
}

func TestManifestIFC_InvalidEgressForbidRejected(t *testing.T) {
	cases := []struct {
		name    string
		entries string
		wantErr string
	}{
		{name: "empty string", entries: `[""]`, wantErr: "egress_forbid"},
		{name: "wildcard star", entries: `["*"]`, wantErr: "egress_forbid"},
		{name: "hyphenated label", entries: `["bad-label"]`, wantErr: "egress_forbid"},
		{name: "leading digit", entries: `["1secret"]`, wantErr: "egress_forbid"},
		{name: "whitespace", entries: `["my label"]`, wantErr: "egress_forbid"},
		{name: "duplicate entries", entries: `["pii", "doc_content", "pii"]`, wantErr: "duplicate"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			dir := writeManifestTOML(t, `[package]
name = "acme/bad"
version = "0.1.0"
edition = "1"

[exports]
modules = ["acme/bad/core"]

[ifc]
egress_forbid = `+tc.entries+"\n")
			_, err := LoadManifest(dir)
			if err == nil {
				t.Fatalf("expected LoadManifest error for %s, got nil", tc.name)
			}
			if !strings.Contains(err.Error(), tc.wantErr) {
				t.Errorf("error %q should mention %q", err.Error(), tc.wantErr)
			}
		})
	}
}
