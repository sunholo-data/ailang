package pkg

import (
	"fmt"
	"net/url"
	"sort"
	"strings"
)

// The [attribution] table of ailang.toml (M-REGISTRY-LICENCE-PROVENANCE D1):
// what the author says the package is based on. It is a declaration. Nothing
// here can show that a source was left out, so no text built from it says more
// than "declared by the author".

// Relations of a package to a source.
const (
	RelationPortedFrom     = "ported-from"     // code was translated or adapted
	RelationCloseTo        = "close-to"        // code is close to an implementation, however it was written
	RelationDataFrom       = "data-from"       // tables, constants or test data
	RelationMethodFrom     = "method-from"     // a published method was followed, not code
	RelationSpecification  = "specification"   // a standard or format was implemented
	RelationInterfaceFrom  = "interface-from"  // names or behaviour are modelled on it
	RelationCheckedAgainst = "checked-against" // its results were used as a reference
	RelationInspiredBy     = "inspired-by"     // general inspiration
)

// AttributionRelations lists every relation, in the order summaries use.
var AttributionRelations = []string{
	RelationPortedFrom, RelationCloseTo, RelationDataFrom, RelationMethodFrom,
	RelationSpecification, RelationInterfaceFrom, RelationCheckedAgainst, RelationInspiredBy,
}

// attributionTemplate is what `ailang init package` leaves in a new manifest. It
// is a comment: only the author knows the licence and the sources, and a filled
// default would be a statement nobody made.
const attributionTemplate = `
# Before publishing: set license = "<SPDX id>" under [package], add a LICENSE
# file, and record what the package is based on as you work.
# https://ailang.sunholo.com/docs/guides/package-publishing
#
# [attribution]
# sources = "listed"          # "none" if the package has no outside sources
# ai = "generated"            # none | assisted | generated
#
# [[attribution.source]]
# name = "example-stats"      # or citation = "..." for a publication
# version = "2.1.0"
# url = "https://example.org/example-stats"
# license = "BSD-3-Clause"
# relation = "ported-from"    # ported-from | close-to | data-from | method-from |
#                             # specification | interface-from | checked-against | inspired-by
# what = "the fitting routine"
`

// Values of [attribution] sources and ai.
var (
	attributionSourcesValues = []string{"listed", "none"}
	attributionAIValues      = []string{"none", "assisted", "generated"}
)

// Attribution is the decoded [attribution] table.
type Attribution struct {
	Sources        string              `json:"sources,omitempty"` // "listed" or "none"
	AI             string              `json:"ai,omitempty"`      // "none", "assisted" or "generated"
	AINote         string              `json:"ai_note,omitempty"`
	ExpectedValues string              `json:"expected_values,omitempty"` // where the values in the tests come from
	Source         []AttributionSource `json:"source,omitempty"`

	// shape holds what could not be decoded. It becomes a PUB035 finding, never
	// a load error: the table must not decide whether a package compiles.
	shape []string
}

// AttributionSource is one [[attribution.source]] entry: a project (Name) or a
// publication (Citation). The same source may appear once per relation.
type AttributionSource struct {
	Name       string   `json:"name,omitempty"`
	Citation   string   `json:"citation,omitempty"`
	Version    string   `json:"version,omitempty"` // free text: a release, a commit or the date it was read
	URL        string   `json:"url,omitempty"`
	Authors    string   `json:"authors,omitempty"`
	License    string   `json:"license,omitempty"` // SPDX expression, or NOASSERTION when not stated
	LicenseURL string   `json:"license_url,omitempty"`
	Relation   string   `json:"relation,omitempty"`
	What       string   `json:"what,omitempty"`  // which part of the package or the source
	Files      []string `json:"files,omitempty"` // package files it applies to
	Changes    string   `json:"changes,omitempty"`
}

// Label names the source in messages.
func (s AttributionSource) Label() string {
	if s.Name != "" {
		return strings.TrimSpace(s.Name + " " + s.Version)
	}
	if s.Citation != "" {
		return s.Citation
	}
	return "unnamed source"
}

// includesWork reports whether part of the source itself is, or may be, in the
// package, so that its licence matters here. Following a method or a standard,
// or comparing answers, puts nothing of the source into the package.
func (s AttributionSource) includesWork() bool {
	return s.Relation == RelationPortedFrom || s.Relation == RelationCloseTo || s.Relation == RelationDataFrom
}

// UnmarshalTOML decodes the table and records, rather than returns, whatever
// does not fit it.
func (a *Attribution) UnmarshalTOML(data interface{}) error {
	table, ok := data.(map[string]interface{})
	if !ok {
		a.shape = append(a.shape, "[attribution] must be a table")
		return nil
	}
	d := attributionDecoder{table: table, where: "[attribution]"}
	a.Sources, a.AI, a.AINote, a.ExpectedValues = d.str("sources"), d.str("ai"), d.str("ai_note"), d.str("expected_values")
	entries, ok := tableList(table["source"])
	if !ok {
		d.problem("source must be a list of tables: [[attribution.source]]")
	}
	d.unknownKeys("sources", "ai", "ai_note", "expected_values", "source")
	a.shape = append(a.shape, d.problems...)
	for i, entry := range entries {
		e := attributionDecoder{table: entry, where: fmt.Sprintf("source %d", i+1)}
		a.Source = append(a.Source, AttributionSource{
			Name: e.str("name"), Citation: e.str("citation"), Version: e.str("version"), URL: e.str("url"),
			Authors: e.str("authors"), License: e.str("license"), LicenseURL: e.str("license_url"),
			Relation: e.str("relation"), What: e.str("what"), Files: e.strings("files"), Changes: e.str("changes"),
		})
		e.unknownKeys("name", "citation", "version", "url", "authors", "license", "license_url", "relation", "what", "files", "changes")
		a.shape = append(a.shape, e.problems...)
	}
	return nil
}

type attributionDecoder struct {
	table    map[string]interface{}
	where    string
	problems []string
}

func (d *attributionDecoder) problem(format string, args ...interface{}) {
	d.problems = append(d.problems, d.where+": "+fmt.Sprintf(format, args...))
}

func (d *attributionDecoder) str(key string) string {
	v, present := d.table[key]
	s, ok := v.(string)
	if present && !ok {
		d.problem("%s must be a string", key)
	}
	return strings.TrimSpace(s)
}

func (d *attributionDecoder) strings(key string) []string {
	v, present := d.table[key]
	if !present {
		return nil
	}
	items, ok := v.([]interface{})
	var out []string
	for _, item := range items {
		s, isString := item.(string)
		ok = ok && isString
		if isString {
			out = append(out, s)
		}
	}
	if !ok {
		d.problem("%s must be a list of strings", key)
	}
	return out
}

// unknownKeys reports keys outside known: a misspelt field would otherwise be
// dropped without a word.
func (d *attributionDecoder) unknownKeys(known ...string) {
	var extra []string
	for key := range d.table {
		if !oneOf(key, known) {
			extra = append(extra, key)
		}
	}
	sort.Strings(extra)
	for _, key := range extra {
		d.problem("unknown field %q", key)
	}
}

// tableList accepts both TOML spellings of a list of tables.
func tableList(v interface{}) ([]map[string]interface{}, bool) {
	switch list := v.(type) {
	case nil:
		return nil, true
	case []map[string]interface{}:
		return list, true
	case []interface{}:
		var out []map[string]interface{}
		for _, item := range list {
			table, ok := item.(map[string]interface{})
			if !ok {
				return nil, false
			}
			out = append(out, table)
		}
		return out, true
	}
	return nil, false
}

func oneOf(s string, values []string) bool {
	for _, v := range values {
		if s == v {
			return true
		}
	}
	return false
}

// Problems lists what is incomplete or contradictory. packaged are the paths of
// the files in the package, slash-separated.
func (a *Attribution) Problems(packaged []string) []string {
	out := append([]string{}, a.shape...)
	switch {
	case !oneOf(a.Sources, attributionSourcesValues):
		out = append(out, fmt.Sprintf("[attribution]: sources must be %q or %q, got %q", "listed", "none", a.Sources))
	case a.Sources == "none" && len(a.Source) > 0:
		out = append(out, fmt.Sprintf("[attribution]: sources = \"none\", but %d source(s) are listed", len(a.Source)))
	case a.Sources == "listed" && len(a.Source) == 0:
		out = append(out, "[attribution]: sources = \"listed\", but there is no [[attribution.source]] entry")
	}
	if a.AI != "" && !oneOf(a.AI, attributionAIValues) {
		out = append(out, fmt.Sprintf("[attribution]: ai must be one of %s, got %q", strings.Join(attributionAIValues, "|"), a.AI))
	}
	for i, s := range a.Source {
		for _, p := range s.problems(packaged) {
			out = append(out, fmt.Sprintf("source %d (%s): %s", i+1, s.Label(), p))
		}
	}
	return out
}

func (s AttributionSource) problems(packaged []string) []string {
	var out []string
	if (s.Name == "") == (s.Citation == "") {
		out = append(out, "give either name (a project) or citation (a publication)")
	}
	if !oneOf(s.Relation, AttributionRelations) {
		out = append(out, fmt.Sprintf("relation must be one of %s, got %q", strings.Join(AttributionRelations, "|"), s.Relation))
	}
	if s.includesWork() {
		var missing []string
		if s.Name != "" && s.Version == "" {
			missing = append(missing, "version")
		}
		if s.Name != "" && s.URL == "" {
			missing = append(missing, "url")
		}
		if s.License == "" {
			missing = append(missing, "license (NOASSERTION when none is stated)")
		}
		if s.What == "" && len(s.Files) == 0 {
			missing = append(missing, "what or files")
		}
		if len(missing) > 0 {
			out = append(out, s.Relation+" also needs "+strings.Join(missing, ", "))
		}
	}
	if s.License != "" && s.License != licenceNotStated {
		if _, err := ParseLicenceExpression(s.License); err != nil {
			out = append(out, "license: "+err.Error())
		}
	}
	for _, link := range []string{s.URL, s.LicenseURL} {
		if link == "" {
			continue
		}
		if u, err := url.Parse(link); err != nil || (u.Scheme != "https" && u.Scheme != "http") || u.Host == "" {
			out = append(out, fmt.Sprintf("%q is not an http or https link", link))
		}
	}
	for _, f := range s.Files {
		if !inPackage(f, packaged) {
			out = append(out, fmt.Sprintf("file %q is not in the package", f))
		}
	}
	return out
}

// inPackage reports whether path names a packaged file, or a folder holding one.
func inPackage(path string, packaged []string) bool {
	folder := strings.TrimSuffix(path, "/") + "/"
	for _, f := range packaged {
		if f == path || strings.HasPrefix(f, folder) {
			return true
		}
	}
	return false
}

// AttributionSummary is the short form kept in the registry index.
type AttributionSummary struct {
	Sources   string         `json:"sources,omitempty"`
	Relations map[string]int `json:"relations,omitempty"` // relation → number of entries
	AI        string         `json:"ai,omitempty"`
}

// Summary counts entries by relation. It is nil for a package that declares
// nothing, which is shown as "not declared" and never as "no sources".
func (a *Attribution) Summary() *AttributionSummary {
	if a == nil {
		return nil
	}
	s := &AttributionSummary{Sources: a.Sources, AI: a.AI}
	for _, src := range a.Source {
		if s.Relations == nil {
			s.Relations = map[string]int{}
		}
		s.Relations[src.Relation]++
	}
	return s
}

// String renders the summary for people, always as the author's statement.
func (s *AttributionSummary) String() string {
	if s == nil {
		return "not declared"
	}
	var parts []string
	for _, relation := range AttributionRelations {
		if n := s.Relations[relation]; n > 0 {
			parts = append(parts, fmt.Sprintf("%s %d", relation, n))
		}
	}
	switch {
	case len(parts) > 0:
	case s.Sources == "none":
		parts = append(parts, "no sources")
	default:
		parts = append(parts, "incomplete")
	}
	if s.AI != "" {
		parts = append(parts, "AI "+s.AI)
	}
	return "declared by the author: " + strings.Join(parts, ", ")
}
