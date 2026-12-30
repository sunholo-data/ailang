package main

import (
	"testing"

	"github.com/sunholo-data/ailang/internal/pkg"
)

func TestDescribePackage_PropagatesDeprecationMetadata(t *testing.T) {
	entry := &pkg.IndexEntry{Name: "sunholo/relativity"}
	meta := &pkg.PackageMetadata{
		Name:    "sunholo/relativity",
		Version: "0.15.1",
		Manifest: pkg.MetadataManifest{
			Edition:         "1",
			Stability:       "deprecated",
			MovedTo:         "stapledon/relativity",
			DeprecationNote: "Moved to the stapledon/ namespace.",
		},
	}

	describePackage(entry, meta)

	if entry.Stability != "deprecated" {
		t.Errorf("Stability = %q, want deprecated", entry.Stability)
	}
	if entry.MovedTo != "stapledon/relativity" {
		t.Errorf("MovedTo = %q, want stapledon/relativity", entry.MovedTo)
	}
	if entry.DeprecationNote != "Moved to the stapledon/ namespace." {
		t.Errorf("DeprecationNote = %q, want note", entry.DeprecationNote)
	}

	// Subsequent un-deprecated version clears stale moved_to / note.
	metaClear := &pkg.PackageMetadata{
		Name:    "sunholo/relativity",
		Version: "0.16.0",
		Manifest: pkg.MetadataManifest{
			Edition:   "1",
			Stability: "stable",
		},
	}
	describePackage(entry, metaClear)
	if entry.MovedTo != "" || entry.DeprecationNote != "" {
		t.Errorf("expected cleared deprecation fields, got MovedTo=%q DeprecationNote=%q", entry.MovedTo, entry.DeprecationNote)
	}
}
