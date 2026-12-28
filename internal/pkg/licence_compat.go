package pkg

// Licence compatibility (M-REGISTRY-LICENCE-PROVENANCE D4). Three answers, and
// the third is the default: a pair that no row covers needs review by a person.
// This is not legal advice. Each row cites a published statement; add a row only
// with one.

// Compatibility is the answer for one pair of licences.
type Compatibility string

const (
	LicenceCompatible  Compatibility = "compatible"
	LicenceConflict    Compatibility = "conflict"
	LicenceNeedsReview Compatibility = "needs-review"
)

// licenceUse says how the other work is used. It changes the answer: a licence
// can allow use as a separate package and still govern code taken into this one.
type licenceUse int

const (
	useIncluded   licenceUse = 1 << iota // code or data is in this package
	useDependency                        // a separate package that this one imports

	useAny = useIncluded | useDependency
)

// Published statements the rows rest on.
const (
	citeASFPolicy   = "https://www.apache.org/legal/resolved.html#category-a"
	citeASFPublic   = "https://www.apache.org/legal/resolved.html#handling-public-domain-licensed-works"
	citeApacheText  = "https://spdx.org/licenses/Apache-2.0.html section 1, Derivative Works"
	citeGNUList     = "https://www.gnu.org/licenses/license-list.html"
	citeGNUApache   = "https://www.gnu.org/licenses/license-list.html#apache2"
	citeGNUMatrix   = "https://www.gnu.org/licenses/gpl-faq.html#AllCompatibility"
	citeMPLFAQ      = "https://www.mozilla.org/en-US/MPL/2.0/FAQ/ Q11 and Q13"
	citeNoticeOnly  = "https://spdx.org/licenses/ licence text: asks at most that its notice is kept"
	citeGPL2Text    = "https://spdx.org/licenses/GPL-2.0-only.html section 2(b)"
	citeGPL3Text    = "https://spdx.org/licenses/GPL-3.0-only.html section 5(c)"
	citeAGPL3Text   = "https://spdx.org/licenses/AGPL-3.0-only.html section 5(c)"
	citeLGPL21Text  = "https://spdx.org/licenses/LGPL-2.1-only.html section 2(c)"
	citeLGPL3Text   = "https://spdx.org/licenses/LGPL-3.0-only.html section 2"
	citeSameLicence = "the same licence on both sides"
)

var (
	noticeLicences = []string{"MIT", "BSD-2-Clause", "BSD-3-Clause", "ISC"}
	permissive     = append([]string{"Apache-2.0"}, noticeLicences...)
	gpl2           = []string{"GPL-2.0-only", "GPL-2.0-or-later"}
	gpl3           = []string{"GPL-3.0-only", "GPL-3.0-or-later"}
	agpl3          = []string{"AGPL-3.0-only", "AGPL-3.0-or-later"}
	lgpl21         = []string{"LGPL-2.1-only", "LGPL-2.1-or-later"}
	lgpl3          = []string{"LGPL-3.0-only", "LGPL-3.0-or-later"}
)

func ids(lists ...[]string) []string {
	var out []string
	for _, l := range lists {
		out = append(out, l...)
	}
	return out
}

// licenceRow answers for work under any of from, used in a package under any of in.
type licenceRow struct {
	from, in []string
	use      licenceUse
	result   Compatibility
	cite     string
}

var licenceRows = []licenceRow{
	// Notice-only licences.
	{ids(noticeLicences, []string{"MIT-0", "PSF-2.0"}), []string{"Apache-2.0"}, useAny, LicenceCompatible, citeASFPolicy},
	{[]string{"CC0-1.0"}, []string{"Apache-2.0"}, useAny, LicenceCompatible, citeASFPublic},
	{ids(noticeLicences, []string{"MIT-0", "CC0-1.0"}), noticeLicences, useAny, LicenceCompatible, citeNoticeOnly},
	{ids(noticeLicences, []string{"PSF-2.0", "CC0-1.0"}), ids(gpl2, gpl3), useAny, LicenceCompatible, citeGNUList},
	{[]string{"CC-BY-4.0"}, ids(gpl2, gpl3), useIncluded, LicenceCompatible, citeGNUList + "#ccby"},

	// Apache-2.0. Its text in a package under another permissive licence keeps
	// its own terms, which the package's licence field alone does not say: no row.
	{[]string{"Apache-2.0"}, gpl3, useAny, LicenceCompatible, citeGNUApache},
	{[]string{"Apache-2.0"}, []string{"GPL-2.0-only"}, useAny, LicenceConflict, citeGNUApache},
	{[]string{"GPL-2.0-only"}, []string{"Apache-2.0"}, useDependency, LicenceConflict, citeGNUApache},
	{[]string{"Apache-2.0"}, noticeLicences, useDependency, LicenceCompatible, citeApacheText},

	// MPL-2.0 applies file by file.
	{[]string{"MPL-2.0"}, permissive, useDependency, LicenceCompatible, citeMPLFAQ},

	// Copyleft code in a package offered under a permissive licence.
	{gpl2, permissive, useIncluded, LicenceConflict, citeGPL2Text},
	{gpl3, permissive, useIncluded, LicenceConflict, citeGPL3Text},
	{agpl3, permissive, useIncluded, LicenceConflict, citeAGPL3Text},
	{lgpl21, permissive, useIncluded, LicenceConflict, citeLGPL21Text},
	{lgpl3, permissive, useIncluded, LicenceConflict, citeLGPL3Text},

	// Between GNU licences: the cells of the matrix that leave the package under
	// the licence it declares. Cells that change it have no row.
	{[]string{"GPL-2.0-only"}, ids(gpl3, lgpl3), useAny, LicenceConflict, citeGNUMatrix},
	{ids(gpl3, agpl3, lgpl3), []string{"GPL-2.0-only"}, useAny, LicenceConflict, citeGNUMatrix},
	{[]string{"GPL-2.0-or-later"}, []string{"GPL-2.0-only", "GPL-3.0-or-later"}, useAny, LicenceCompatible, citeGNUMatrix},
	{lgpl21, ids(gpl2, []string{"GPL-3.0-or-later"}), useAny, LicenceCompatible, citeGNUMatrix},
	{[]string{"LGPL-2.1-or-later"}, []string{"LGPL-2.1-only", "LGPL-3.0-or-later"}, useAny, LicenceCompatible, citeGNUMatrix},
	{lgpl3, []string{"GPL-3.0-or-later"}, useAny, LicenceCompatible, citeGNUMatrix},
}

// sameLicenceKnown are the licences for which "the same on both sides" is an
// answer. Anything else, even if equal, may limit use in ways nobody looked at.
var sameLicenceKnown = ids(permissive, gpl2, gpl3, agpl3, lgpl21, lgpl3,
	[]string{"MIT-0", "MPL-2.0", "PSF-2.0", "CC0-1.0", "CC-BY-4.0"})

// licencePair answers for two single identifiers.
func licencePair(from, in string, use licenceUse) (Compatibility, string) {
	if from == in && oneOf(from, sameLicenceKnown) {
		return LicenceCompatible, citeSameLicence
	}
	for _, row := range licenceRows {
		if row.use&use != 0 && oneOf(from, row.from) && oneOf(in, row.in) {
			return row.result, row.cite
		}
	}
	return LicenceNeedsReview, ""
}

// compareLicences answers for work under from, used in a package under in, and
// cites the statement behind an answer that is not "needs review".
//
// A choice in from (OR) is the user's to make, so the best answer counts; with
// AND every part applies, so the worst does. A choice in the package's own
// licence is offered to its users, so every alternative must hold. A package
// under several licences at once says some part is under each, and which part is
// not known here: one conflict among them needs review.
func compareLicences(from, in *LicenceExpression, use licenceUse) (Compatibility, string) {
	if from == nil || in == nil {
		return LicenceNeedsReview, ""
	}
	if in.Op != "" {
		l, lc := compareLicences(from, in.Left, use)
		r, rc := compareLicences(from, in.Right, use)
		if in.Op == "AND" && l != r {
			return LicenceNeedsReview, ""
		}
		return worse(l, lc, r, rc)
	}
	if from.Op != "" {
		l, lc := compareLicences(from.Left, in, use)
		r, rc := compareLicences(from.Right, in, use)
		if from.Op == "OR" {
			return better(l, lc, r, rc)
		}
		return worse(l, lc, r, rc)
	}
	if from.OrLater || in.OrLater || from.Exception != "" || in.Exception != "" {
		return LicenceNeedsReview, ""
	}
	return licencePair(from.ID, in.ID, use)
}

var compatibilityRank = map[Compatibility]int{LicenceConflict: 0, LicenceNeedsReview: 1, LicenceCompatible: 2}

func worse(a Compatibility, ac string, b Compatibility, bc string) (Compatibility, string) {
	if compatibilityRank[b] < compatibilityRank[a] {
		return b, bc
	}
	return a, ac
}

func better(a Compatibility, ac string, b Compatibility, bc string) (Compatibility, string) {
	if compatibilityRank[b] > compatibilityRank[a] {
		return b, bc
	}
	return a, ac
}

// compareLicenceText is compareLicences over text. Text that does not parse,
// NOASSERTION included, needs review.
func compareLicenceText(from, in string, use licenceUse) (Compatibility, string) {
	f, ferr := ParseLicenceExpression(from)
	i, ierr := ParseLicenceExpression(in)
	if ferr != nil || ierr != nil {
		return LicenceNeedsReview, ""
	}
	return compareLicences(f, i, use)
}
