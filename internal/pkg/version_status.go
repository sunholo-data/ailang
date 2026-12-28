package pkg

import (
	"fmt"
	"sort"
	"strings"
	"unicode"
)

// A published version is active until the registry's maintainer hides or removes
// it (M-REGISTRY-LICENCE-PROVENANCE, phase 3). Each change is added to the
// version's public status.json and never edited; index.json carries the current
// state, which is what clients read.
const (
	VersionActive  = "active"
	VersionHidden  = "hidden"  // not offered; projects that lock it keep working
	VersionRemoved = "removed" // files gone, record kept, number never reused

	VersionStatusSchema = "ailang.version-status/v1"
	statusNoteLimit     = 300
)

// StatusCategories are the reasons a change can give.
var StatusCategories = []string{"licence", "security", "author-request", "other"}

// StatusChange is one change of a version's state. Everything in it is public.
type StatusChange struct {
	State    string `json:"state"`
	Date     string `json:"date"`
	By       string `json:"by"`
	Category string `json:"category"`
	Note     string `json:"note"`
}

// VersionStatusRecord is status.json: every change, oldest first. A version
// without the file has always been active.
type VersionStatusRecord struct {
	Schema  string         `json:"schema"`
	Name    string         `json:"name"`
	Version string         `json:"version"`
	Changes []StatusChange `json:"changes"`
}

// Current is the last change, or a bare "active" when there is none.
func (r *VersionStatusRecord) Current() StatusChange {
	if len(r.Changes) == 0 {
		return StatusChange{State: VersionActive}
	}
	return r.Changes[len(r.Changes)-1]
}

// Normalize fills in the category and a neutral note, and refuses what cannot
// go on a public page or into a terminal.
func (c *StatusChange) Normalize() error {
	if !oneOf(c.State, []string{VersionActive, VersionHidden, VersionRemoved}) {
		return fmt.Errorf("state %q must be %s, %s or %s", c.State, VersionActive, VersionHidden, VersionRemoved)
	}
	if c.Category == "" {
		c.Category = "other"
	}
	if !oneOf(c.Category, StatusCategories) {
		return fmt.Errorf("category %q must be one of %s", c.Category, strings.Join(StatusCategories, ", "))
	}
	c.Note = strings.TrimSpace(c.Note)
	if c.Note == "" {
		c.Note = map[string]string{
			VersionActive:  "Available again.",
			VersionHidden:  "Not offered while a question about this version is looked into.",
			VersionRemoved: "This version is no longer available.",
		}[c.State]
	}
	if len(c.Note) > statusNoteLimit {
		return fmt.Errorf("the note is %d bytes; the limit is %d", len(c.Note), statusNoteLimit)
	}
	if strings.IndexFunc(c.Note, func(r rune) bool { return !unicode.IsPrint(r) }) >= 0 {
		return fmt.Errorf("the note must be one line of plain text")
	}
	return nil
}

// Describe is the sentence shown wherever a withdrawn version comes up.
func (c StatusChange) Describe(name, version string) string {
	date, _, _ := strings.Cut(c.Date, "T")
	what := "was removed from the registry"
	if c.State == VersionHidden {
		what = "is hidden in the registry"
	}
	return fmt.Sprintf("%s@%s %s (%s, %s): %s", name, version, what, date, c.Category, c.Note)
}

// WithdrawnVersion returns the state of a hidden or removed version.
func (idx *RegistryIndex) WithdrawnVersion(name, version string) (StatusChange, bool) {
	for i := range idx.Packages {
		if idx.Packages[i].Name == name {
			c, ok := idx.Packages[i].Withdrawn[version]
			return c, ok
		}
	}
	return StatusChange{}, false
}

// SortVersions sorts oldest first by number, so 0.10.0 follows 0.9.0. A version
// that is not three numbers sorts before those that are.
func SortVersions(versions []string) {
	sort.SliceStable(versions, func(i, j int) bool { return versionLess(versions[i], versions[j]) })
}

// LatestVersion is the highest version, "" for none.
func LatestVersion(versions []string) string {
	latest := ""
	for _, v := range versions {
		if latest == "" || versionLess(latest, v) {
			latest = v
		}
	}
	return latest
}

func versionLess(a, b string) bool {
	if cmp, err := compareSemver(a, b); err == nil {
		return cmp < 0
	}
	_, aErr := compareSemver(a, a)
	_, bErr := compareSemver(b, b)
	if (aErr == nil) != (bErr == nil) {
		return aErr != nil
	}
	return a < b
}
