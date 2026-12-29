package main

import (
	"encoding/json"
	"testing"

	"github.com/sunholo-data/ailang/internal/pkg"
)

func TestDescribePackage_PropagatesDeprecationFields(t *testing.T) {
	entry := pkg.IndexEntry{Name: "sunholo/relativity"}
	describePackage(&entry, &pkg.PackageMetadata{
		Manifest: pkg.MetadataManifest{
			Stability:       "deprecated",
			MovedTo:         "stapledon/relativity",
			DeprecationNote: "Moved to stapledon/ namespace.",
		},
	})
	if entry.Stability != "deprecated" {
		t.Errorf("Stability = %q, want deprecated", entry.Stability)
	}
	if entry.MovedTo != "stapledon/relativity" {
		t.Errorf("MovedTo = %q, want stapledon/relativity", entry.MovedTo)
	}
	if entry.DeprecationNote != "Moved to stapledon/ namespace." {
		t.Errorf("DeprecationNote = %q", entry.DeprecationNote)
	}

	// Clearing deprecation in a newer version clears both fields and omits them from JSON.
	describePackage(&entry, &pkg.PackageMetadata{
		Manifest: pkg.MetadataManifest{Stability: "stable"},
	})
	data, err := json.Marshal(entry)
	if err != nil {
		t.Fatal(err)
	}
	var fields map[string]interface{}
	if err := json.Unmarshal(data, &fields); err != nil {
		t.Fatal(err)
	}
	if _, ok := fields["moved_to"]; ok {
		t.Errorf("expected moved_to omitted when cleared: %s", string(data))
	}
	if _, ok := fields["deprecation_note"]; ok {
		t.Errorf("expected deprecation_note omitted when cleared: %s", string(data))
	}
}
