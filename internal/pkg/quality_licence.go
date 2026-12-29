package pkg

import (
	"fmt"
	"strings"

	"github.com/sunholo-data/ailang/internal/strutil"
)

// PUB033 to PUB039 (M-REGISTRY-LICENCE-PROVENANCE): whether a package states its
// licence and its sources, in a form that people and programs can read. They
// compare statements with each other and with the files in the package. They
// cannot show that code was not copied, and no message says so.

// AttributionGateHardFrom is the first ailang version at which PUB033 to PUB037
// block a publish. Empty means never: no version has been chosen.
const AttributionGateHardFrom = ""

// AttributionGatesHard reports whether PUB033 to PUB037 block at the given
// ailang version string (same parsing as ReleaseGatesHard).
func AttributionGatesHard(ailangVersion string) bool {
	return gatesHardFrom(ailangVersion, AttributionGateHardFrom)
}

// LicenceSection is what the author declared and what the checks compared.
type LicenceSection struct {
	Source      string        `json:"source"`
	License     string        `json:"license,omitempty"`
	Files       []LicenceFile `json:"files,omitempty"`
	Attribution *Attribution  `json:"attribution,omitempty"` // absent = not declared
	// Dependencies are the versions this side resolved. On the publisher's
	// machine they are a preview: the registry resolves for itself.
	Dependencies        []DependencyLicence `json:"dependencies,omitempty"`
	DependenciesPreview bool                `json:"dependencies_preview,omitempty"`
	Error               string              `json:"error,omitempty"`
}

// licenceFindings adds the section and PUB033 to PUB039.
func licenceFindings(r *QualityReport, m *PackageManifest, mode QualityMode, in *LicenceInputs, hard bool) {
	if in == nil {
		return
	}
	r.Licence = &LicenceSection{
		Source: SourceServer, License: m.Package.License, Files: in.Files, Attribution: m.Attribution,
		DependenciesPreview: mode == ModePublisher && len(in.Dependencies) > 0, Error: in.Err,
	}
	if in.Err != "" {
		r.badge("PUB034", "warn", "the licence checks did not run: "+firstLine(in.Err))
		return
	}
	licence, err := ParseLicenceExpression(m.Package.License)
	switch {
	case strings.TrimSpace(m.Package.License) == "":
		r.finding("PUB033", hard, "warn", "[package] license is not set — name the licence with an SPDX identifier (https://spdx.org/licenses/)")
	case err != nil:
		r.finding("PUB033", hard, "warn", fmt.Sprintf("[package] license = %q: %v (https://spdx.org/licenses/)", m.Package.License, err))
	}
	if !hasOwnLicenceText(in.Files) {
		r.finding("PUB034", hard, "warn", "no licence text in the package — add a LICENSE file next to ailang.toml; it is published with the code")
	}
	if m.Attribution == nil {
		r.finding("PUB035", hard, "warn", "[attribution] is not declared — list what the package is based on, or set sources = \"none\"")
	} else if problems := m.Attribution.Problems(in.packaged); len(problems) > 0 {
		r.finding("PUB035", hard, "warn", "[attribution] is incomplete: "+strings.Join(problems, "; "))
	}
	noticeFindings(r, m.Attribution, in, hard)
	compatibilityFindings(r, m.Attribution, licence, mode, in, hard)
	if undeclared := in.undeclaredMentions(m); len(undeclared) > 0 {
		r.advice("PUB038", "text in the package names a source that [attribution] does not list: "+limited(undeclared, 5))
	}
	if len(in.claims) > 0 {
		r.advice("PUB039", "a reader cannot check this wording: "+limited(in.claims, 5)+" — say what was done instead: which sources were read, and what was written from them")
	}
}

func hasOwnLicenceText(files []LicenceFile) bool {
	for _, f := range files {
		if f.isOwnText() {
			return true
		}
	}
	return false
}

// noticeFindings raises PUB036 for code taken from, or close to, a source whose
// name and licence text are not in the package.
func noticeFindings(r *QualityReport, a *Attribution, in *LicenceInputs, hard bool) {
	if a == nil {
		return
	}
	var missing []string
	for _, s := range a.Source {
		if s.Name == "" || (s.Relation != RelationPortedFrom && s.Relation != RelationCloseTo) {
			continue
		}
		if !in.hasNotice(s) && !oneOf(s.Label(), missing) {
			missing = append(missing, s.Label())
		}
	}
	if len(missing) > 0 {
		r.finding("PUB036", hard, "warn", fmt.Sprintf(
			"no notice found for %s — put the project's name, copyright line and licence text in %s or %s/ (this check looks for the name and the licence text; it cannot tell whether a notice is complete)",
			strings.Join(missing, ", "), ThirdPartyNoticesFile, LicencesDir))
	}
}

// licencePhrases are words from each official text by which it is recognised,
// lower case with single spaces.
var licencePhrases = map[string]string{
	"MIT":          "permission is hereby granted, free of charge, to any person obtaining a copy",
	"MIT-0":        "permission is hereby granted, free of charge, to any person obtaining a copy",
	"BSD-2-Clause": "redistribution and use in source and binary forms, with or without modification",
	"BSD-3-Clause": "redistribution and use in source and binary forms, with or without modification",
	"ISC":          "permission to use, copy, modify, and/or distribute this software for any purpose",
	"Apache-2.0":   "terms and conditions for use, reproduction, and distribution",
	"MPL-2.0":      "mozilla public license version 2.0",
	"PSF-2.0":      "python software foundation license version 2",
	"CC0-1.0":      "cc0 1.0 universal",
}

var noticeHeading = strutil.NewLazyRegexp(`(?im)^#+ .*\bnotices?\b.*$`)

// hasNotice looks for the source's name and its licence text in the notice files,
// and in AGENT.md from a heading about notices onwards: AGENT.md is published,
// and packages kept their notices there while licence files were not.
func (in *LicenceInputs) hasNotice(s AttributionSource) bool {
	texts := map[string]string{}
	for _, f := range in.Files {
		if f.Path == ThirdPartyNoticesFile || strings.HasPrefix(f.Path, LicencesDir+"/") {
			texts[f.Path] = f.text
		}
	}
	if at := noticeHeading.Get().FindStringIndex(in.agentDoc); at != nil {
		texts["AGENT.md"] = in.agentDoc[at[0]:]
	}
	var all strings.Builder
	for _, path := range strutil.SortedKeys(texts) {
		all.WriteString(strings.ToLower(texts[path]) + "\n")
	}
	joined := strings.Join(strings.Fields(all.String()), " ")
	if !strings.Contains(joined, strings.ToLower(s.Name)) {
		return false
	}
	licence, err := ParseLicenceExpression(s.License)
	return err != nil || hasLicenceText(licence, joined, texts)
}

func hasLicenceText(e *LicenceExpression, joined string, texts map[string]string) bool {
	switch e.Op {
	case "OR":
		return hasLicenceText(e.Left, joined, texts) || hasLicenceText(e.Right, joined, texts)
	case "AND":
		return hasLicenceText(e.Left, joined, texts) && hasLicenceText(e.Right, joined, texts)
	}
	for path, text := range texts {
		name := strings.TrimPrefix(path, LicencesDir+"/")
		if name != path && strings.TrimSpace(text) != "" && strings.HasPrefix(name, e.ID+".") {
			return true
		}
	}
	// A licence whose text is not known here is not held against the package.
	return strings.Contains(joined, licencePhrases[e.ID])
}

// compatibilityFindings raises PUB037. A conflict is one finding each; what needs
// review is one list, which never blocks.
func compatibilityFindings(r *QualityReport, a *Attribution, licence *LicenceExpression, mode QualityMode, in *LicenceInputs, hard bool) {
	var review []string
	if a != nil {
		for _, s := range a.Source {
			if !s.includesWork() {
				continue
			}
			from, _ := ParseLicenceExpression(s.License)
			result, cite := compareLicences(from, licence, useIncluded)
			what := fmt.Sprintf("%s %s (%s)", s.Relation, s.Label(), licenceLabel(s.License))
			switch {
			case result == LicenceConflict && s.Relation != RelationCloseTo:
				r.finding("PUB037", hard, "warn", fmt.Sprintf("license = %q conflicts with %s; see %s", licence, what, cite))
			case result != LicenceCompatible:
				review = append(review, what)
			}
		}
	}
	preview := ""
	if mode == ModePublisher {
		preview = " (preview: the registry resolves dependencies itself and checks those versions)"
	}
	for _, dep := range in.Dependencies {
		what := fmt.Sprintf("dependency %s@%s", dep.Name, orUnknown(dep.Version))
		if !dep.checked {
			// On the publisher's machine this is a local or unfetched package,
			// shown as not checked in the list; the registry has to say more.
			dep.Result = licenceNotChecked
			if mode == ModeServer {
				review = append(review, what+" (its ailang.toml could not be read)")
			}
		} else {
			from, _ := ParseLicenceExpression(dep.License)
			result, cite := compareLicences(from, licence, useDependency)
			dep.Result = string(result)
			if result != LicenceNeedsReview {
				dep.Cite = cite
			}
			what += " (" + licenceLabel(dep.License) + ")"
			switch result {
			case LicenceConflict:
				r.finding("PUB037", hard && mode == ModeServer, "warn", fmt.Sprintf("license = %q conflicts with %s; see %s%s", licence, what, cite, preview))
			case LicenceNeedsReview:
				review = append(review, what)
			}
		}
		r.Licence.Dependencies = append(r.Licence.Dependencies, dep)
	}
	if len(review) > 0 {
		r.advice("PUB037", fmt.Sprintf("licences to review by hand — no rule covers them together with license = %s: %s%s",
			licenceLabel(r.Licence.License), limited(review, 8), preview))
	}
}

func licenceLabel(license string) string {
	if license == "" {
		return "no licence declared"
	}
	return license
}

func orUnknown(version string) string {
	if version == "" {
		return "unknown version"
	}
	return version
}

// limited joins the first n items and counts the rest.
func limited(items []string, n int) string {
	if len(items) <= n {
		return strings.Join(items, "; ")
	}
	return fmt.Sprintf("%s; and %d more", strings.Join(items[:n], "; "), len(items)-n)
}

// undeclaredMentions are the mentions that share no word with a declared source.
// One shared word is enough to count as declared: a missed mention costs less
// than a false one.
func (in *LicenceInputs) undeclaredMentions(m *PackageManifest) []string {
	declared := map[string]bool{}
	if m.Attribution != nil {
		for _, s := range m.Attribution.Source {
			for _, w := range words(s.Name + " " + s.Citation + " " + s.Authors + " " + s.URL) {
				declared[w] = true
			}
		}
	}
	own := ""
	if url, _ := m.Metadata["repository"].(string); url != "" {
		if match := codeLink.Get().FindStringSubmatch(url); match != nil {
			own = strings.ToLower(match[1] + "/" + match[2] + "/")
		}
	}
	var out []string
	for _, mention := range in.mentions {
		text := mention.text
		if mention.repository != "" {
			if own != "" && strings.HasPrefix(mention.repository, own) {
				continue
			}
			text = mention.repository[strings.Index(mention.repository, "/"):]
		} else if at := takenFrom.Get().FindStringIndex(text); at != nil {
			text = text[at[0]:]
		}
		found := false
		for _, w := range words(text) {
			found = found || declared[w]
		}
		if !found {
			out = append(out, fmt.Sprintf("%s %q", mention.where, strutil.Truncate(strings.TrimSpace(strings.TrimLeft(mention.text, "-/ ")), 100)))
		}
	}
	return out
}

// commonWords would match any two texts about sources.
var commonWords = map[string]bool{
	"the": true, "from": true, "and": true, "for": true, "with": true, "https": true, "http": true, "www": true,
	"com": true, "org": true, "github": true, "gitlab": true, "code": true, "ported": true, "adapted": true,
	"translated": true, "transcribed": true, "copied": true, "developers": true, "contributors": true, "others": true,
}

func words(text string) []string {
	var out []string
	for _, w := range strings.FieldsFunc(strings.ToLower(text), func(r rune) bool {
		return !(r >= 'a' && r <= 'z' || r >= '0' && r <= '9' || r > 127)
	}) {
		if len(w) >= 3 && !commonWords[w] {
			out = append(out, w)
		}
	}
	return out
}
