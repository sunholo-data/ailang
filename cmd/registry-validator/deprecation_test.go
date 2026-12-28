package main

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/sunholo-data/ailang/internal/pkg"
)

func TestDescribePackage_PropagatesDeprecationFields(t *testing.T) {
	entry := pkg.IndexEntry{Name: "sunholo/relativity"}
	describePackage(&entry, &pkg.PackageMetadata{
		Manifest: pkg.MetadataManifest{
			Stability:       "deprecated",
			MovedTo:         "stapledon/relativity",
			DeprecationNote: "Moved to the stapledon/ namespace.",
		},
	})
	if entry.Stability != "deprecated" {
		t.Errorf("Stability = %q, want deprecated", entry.Stability)
	}
	if entry.MovedTo != "stapledon/relativity" {
		t.Errorf("MovedTo = %q, want stapledon/relativity", entry.MovedTo)
	}
	if entry.DeprecationNote != "Moved to the stapledon/ namespace." {
		t.Errorf("DeprecationNote = %q", entry.DeprecationNote)
	}

	// Subsequent non-deprecated version clears stale deprecation metadata.
	describePackage(&entry, &pkg.PackageMetadata{
		Manifest: pkg.MetadataManifest{
			Stability: "stable",
		},
	})
	data, err := json.Marshal(entry)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(data), "moved_to") || strings.Contains(string(data), "deprecation_note") {
		t.Errorf("expected cleared deprecation fields to be omitted, got %s", data)
	}
}
