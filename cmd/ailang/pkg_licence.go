package main

import (
	"fmt"
	"io"
	"strings"

	"github.com/sunholo-data/ailang/internal/pkg"
)

// Rendering of the declared licence and sources (M-REGISTRY-LICENCE-PROVENANCE)
// for `pkg quality` and `pkg docs`. Everything shown is the author's statement
// and is labelled so.

// printLicences adds the licence lines to the human quality report.
func printLicences(w io.Writer, s *pkg.LicenceSection) {
	if s == nil {
		return
	}
	var files []string
	for _, f := range s.Files {
		files = append(files, f.Path)
	}
	fmt.Fprintf(w, "  licence:   %s  files %s\n", orDash(s.License), orDash(strings.Join(files, ", ")))
	fmt.Fprintf(w, "  sources:   %s\n", s.Attribution.Summary())
	if len(s.Dependencies) == 0 {
		return
	}
	var deps []string
	for _, d := range s.Dependencies {
		deps = append(deps, fmt.Sprintf("%s@%s %s [%s]", d.Name, orDash(d.Version), orDash(d.License), d.Result))
	}
	fmt.Fprintf(w, "  dep licences: %s\n", strings.Join(deps, ", "))
	if s.DependenciesPreview {
		fmt.Fprintln(w, "    preview of the versions resolved here; the registry checks the versions it resolves")
	}
}

// printAttribution adds the licence and the declared sources to a package's docs.
func printAttribution(w io.Writer, m *pkg.PackageManifest) {
	if m.Package.License == "" && m.Attribution == nil {
		return
	}
	fmt.Fprintln(w, "## Licence and Sources (declared by the author)")
	fmt.Fprintln(w)
	fmt.Fprintf(w, "- Licence: %s\n", orDash(m.Package.License))
	a := m.Attribution
	if a == nil {
		fmt.Fprintln(w, "- Sources: not declared")
		fmt.Fprintln(w)
		return
	}
	if a.Sources == "none" && len(a.Source) == 0 {
		fmt.Fprintln(w, "- Sources: none")
	}
	if ai := joinNonEmpty(": ", a.AI, a.AINote); ai != "" {
		fmt.Fprintf(w, "- AI: %s\n", ai)
	}
	if a.ExpectedValues != "" {
		fmt.Fprintf(w, "- Expected values in the tests: %s\n", a.ExpectedValues)
	}
	for _, s := range a.Source {
		relation := s.Relation
		if relation == "" {
			relation = "relation not given"
		}
		fmt.Fprintf(w, "- %s: %s\n", relation, joinNonEmpty("; ", s.Label(), s.What, s.Authors, s.License, s.URL))
	}
	fmt.Fprintln(w)
}

func joinNonEmpty(sep string, parts ...string) string {
	var kept []string
	for _, p := range parts {
		if p != "" {
			kept = append(kept, p)
		}
	}
	return strings.Join(kept, sep)
}
