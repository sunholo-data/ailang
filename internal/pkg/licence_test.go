package pkg

import (
	"strings"
	"testing"
)

func TestParseLicenceExpression(t *testing.T) {
	valid := map[string]string{
		"MIT":                         "MIT",
		"apache-2.0":                  "Apache-2.0", // SPDX ignores case
		"MIT OR Apache-2.0 AND ISC":   "MIT OR (Apache-2.0 AND ISC)",
		"(MIT or Apache-2.0) and ISC": "(MIT OR Apache-2.0) AND ISC",
		"Apache-2.0+":                 "Apache-2.0+",
		"GPL-2.0+":                    "GPL-2.0+",
		"GPL-2.0-only WITH Classpath-exception-2.0": "GPL-2.0-only WITH Classpath-exception-2.0",
		"LicenseRef-house-terms":                    "LicenseRef-house-terms",
		"DocumentRef-a:LicenseRef-b":                "DocumentRef-a:LicenseRef-b",
	}
	for text, want := range valid {
		e, err := ParseLicenceExpression(text)
		if err != nil || e.String() != want {
			t.Errorf("%q = %q, %v; want %q", text, e, err, want)
		}
	}
	invalid := []string{
		"", "  ", "NotALicence-9", "MIT/Apache-2.0", "MIT Apache-2.0", "MIT OR", "OR MIT", "(MIT", "MIT)", "()",
		"MIT WITH", "MIT WITH NotAnException", "LicenseRef-", "LicenseRef-a_b", "x:LicenseRef-a", "+", "NOASSERTION",
		"Apache License 2.0", strings.Repeat("(", 5000) + "MIT",
	}
	for _, text := range invalid {
		if e, err := ParseLicenceExpression(text); err == nil {
			t.Errorf("%q parsed as %q, want an error", text, e)
		}
	}
}

// TST-LIC-06: every pair of listed licences answers from exactly one row, or
// needs review; nothing unknown is ever compatible.
func TestLicenceTable(t *testing.T) {
	known := map[string]bool{}
	for _, row := range licenceRows {
		if row.cite == "" || (row.result != LicenceCompatible && row.result != LicenceConflict) {
			t.Errorf("row %v → %v needs a source and a definite answer", row.from, row.in)
		}
		for _, id := range ids(row.from, row.in) {
			known[id] = true
		}
	}
	for id := range known {
		if spdxNames().licences[strings.ToLower(id)] != id {
			t.Errorf("%s is not an SPDX identifier", id)
		}
	}
	for from := range known {
		for in := range known {
			for _, use := range []licenceUse{useIncluded, useDependency} {
				var answers []Compatibility
				for _, row := range licenceRows {
					if row.use&use != 0 && oneOf(from, row.from) && oneOf(in, row.in) {
						answers = append(answers, row.result)
					}
				}
				got, _ := compareLicenceText(from, in, use)
				switch {
				case from == in:
					if got != LicenceCompatible {
						t.Errorf("%s with itself = %s", from, got)
					}
				case len(answers) > 1 && answers[0] != answers[1]:
					t.Errorf("%s in %s (use %d): rows disagree: %v", from, in, use, answers)
				case len(answers) == 0 && got != LicenceNeedsReview:
					t.Errorf("%s in %s (use %d) = %s without a row", from, in, use, got)
				case len(answers) > 0 && got != answers[0]:
					t.Errorf("%s in %s (use %d) = %s, row says %s", from, in, use, got, answers[0])
				}
			}
		}
	}
	// The pairs people meet, written out so that a changed row shows up here.
	pairs := []struct {
		from, in string
		use      licenceUse
		want     Compatibility
	}{
		{"MIT", "Apache-2.0", useIncluded, LicenceCompatible},
		{"BSD-3-Clause", "MIT", useIncluded, LicenceCompatible},
		{"PSF-2.0", "Apache-2.0", useIncluded, LicenceCompatible},
		{"PSF-2.0", "MIT", useIncluded, LicenceNeedsReview},
		{"CC0-1.0", "Apache-2.0", useIncluded, LicenceCompatible},
		{"CC-BY-4.0", "Apache-2.0", useIncluded, LicenceNeedsReview},
		{"Apache-2.0", "GPL-3.0-only", useIncluded, LicenceCompatible},
		{"Apache-2.0", "GPL-2.0-only", useIncluded, LicenceConflict},
		{"Apache-2.0", "GPL-2.0-or-later", useIncluded, LicenceNeedsReview},
		{"Apache-2.0", "MIT", useIncluded, LicenceNeedsReview},
		{"Apache-2.0", "MIT", useDependency, LicenceCompatible},
		{"MPL-2.0", "Apache-2.0", useIncluded, LicenceNeedsReview},
		{"MPL-2.0", "Apache-2.0", useDependency, LicenceCompatible},
		{"GPL-3.0-only", "Apache-2.0", useIncluded, LicenceConflict},
		{"GPL-3.0-only", "Apache-2.0", useDependency, LicenceNeedsReview},
		{"GPL-2.0-only", "Apache-2.0", useDependency, LicenceConflict},
		{"LGPL-2.1-only", "MIT", useIncluded, LicenceConflict},
		{"LGPL-2.1-only", "MIT", useDependency, LicenceNeedsReview},
		{"GPL-2.0-only", "GPL-3.0-or-later", useIncluded, LicenceConflict},
		{"GPL-2.0-or-later", "GPL-3.0-or-later", useIncluded, LicenceCompatible},
		{"GPL-3.0-only", "GPL-2.0-only", useIncluded, LicenceConflict},
	}
	for _, p := range pairs {
		if got, _ := compareLicenceText(p.from, p.in, p.use); got != p.want {
			t.Errorf("%s in %s (use %d) = %s, want %s", p.from, p.in, p.use, got, p.want)
		}
	}
}

func TestLicenceExpressionsAreComparedPartByPart(t *testing.T) {
	cases := []struct {
		from, in string
		want     Compatibility
	}{
		{"GPL-3.0-only OR MIT", "Apache-2.0", LicenceCompatible},        // the user may choose MIT
		{"GPL-3.0-only AND MIT", "Apache-2.0", LicenceConflict},         // both apply
		{"MIT AND EPL-2.0", "Apache-2.0", LicenceNeedsReview},           // one part is unknown
		{"GPL-3.0-only", "Apache-2.0 OR GPL-3.0-only", LicenceConflict}, // Apache-2.0 is offered too
		{"GPL-3.0-only", "Apache-2.0 AND GPL-3.0-only", LicenceNeedsReview},
		{"MIT", "Apache-2.0 AND ISC", LicenceCompatible},
		// Unknown, however it is written, is never compatible.
		{"", "Apache-2.0", LicenceNeedsReview},
		{"MIT", "", LicenceNeedsReview},
		{"NOASSERTION", "Apache-2.0", LicenceNeedsReview},
		{"NotALicence-9", "NotALicence-9", LicenceNeedsReview},
		{"LicenseRef-x", "LicenseRef-x", LicenceNeedsReview},
		{"CC-BY-NC-4.0", "CC-BY-NC-4.0", LicenceNeedsReview},
		{"MIT+", "Apache-2.0", LicenceNeedsReview},
		{"GPL-2.0-only WITH Classpath-exception-2.0", "Apache-2.0", LicenceNeedsReview},
	}
	for _, c := range cases {
		if got, _ := compareLicenceText(c.from, c.in, useIncluded); got != c.want {
			t.Errorf("%q in %q = %s, want %s", c.from, c.in, got, c.want)
		}
	}
}
