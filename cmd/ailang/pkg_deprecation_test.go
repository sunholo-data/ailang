package main

import (
	"bytes"
	"strings"
	"testing"

	"github.com/sunholo-data/ailang/internal/pkg"
)

func TestFormatSearchEntry_DeprecatedBadge(t *testing.T) {
	moved := formatSearchEntry(pkg.IndexEntry{
		Name:      "sunholo/relativity",
		Latest:    "0.15.1",
		AISummary: "Relativity physics",
		Stability: "deprecated",
		MovedTo:   "stapledon/relativity",
	})
	if !strings.Contains(moved, "[deprecated → stapledon/relativity]") {
		t.Errorf("moved search entry missing badge: %q", moved)
	}

	plainDep := formatSearchEntry(pkg.IndexEntry{
		Name:      "sunholo/old",
		Latest:    "0.1.0",
		AISummary: "Old lib",
		Stability: "deprecated",
	})
	if !strings.Contains(plainDep, "[deprecated]") {
		t.Errorf("deprecated search entry missing badge: %q", plainDep)
	}

	active := formatSearchEntry(pkg.IndexEntry{
		Name:      "stapledon/relativity",
		Latest:    "0.16.0",
		AISummary: "Relativity physics",
		Stability: "stable",
	})
	if strings.Contains(active, "deprecated") {
		t.Errorf("active search entry should not show deprecated badge: %q", active)
	}
}

func TestPrintDeprecationBanner(t *testing.T) {
	var buf bytes.Buffer
	printDeprecationBanner(&buf, "sunholo/relativity", "deprecated", "stapledon/relativity", "Moved to stapledon/ namespace.")
	out := buf.String()
	for _, want := range []string{"DEPRECATED", "stapledon/relativity", "Moved to stapledon/ namespace.", "ailang pkg migrate sunholo/relativity stapledon/relativity"} {
		if !strings.Contains(out, want) {
			t.Errorf("banner missing %q:\n%s", want, out)
		}
	}

	buf.Reset()
	printDeprecationBanner(&buf, "stapledon/relativity", "stable", "", "")
	if buf.Len() != 0 {
		t.Errorf("active package should print empty banner, got %q", buf.String())
	}
}
