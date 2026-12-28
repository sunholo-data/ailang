package pkg

import (
	"fmt"
	"io"
	"strings"
)

// FindPackage returns the registry index entry for name, if present.
func (idx *RegistryIndex) FindPackage(name string) (*IndexEntry, bool) {
	if idx == nil {
		return nil, false
	}
	for i := range idx.Packages {
		if idx.Packages[i].Name == name {
			return &idx.Packages[i], true
		}
	}
	return nil, false
}

// IsDeprecated reports whether an index entry is marked deprecated or moved.
func (e *IndexEntry) IsDeprecated() bool {
	if e == nil {
		return false
	}
	return e.Stability == "deprecated" || e.MovedTo != ""
}

// FormatDeprecationWarning formats the DEP001 consumer diagnostic for a
// deprecated dependency (M-PKG-NAMESPACE-MIGRATION).
func FormatDeprecationWarning(pkgName, version string, entry *IndexEntry) string {
	var b strings.Builder
	ref := pkgName
	if version != "" {
		ref = pkgName + "@" + version
	}
	if entry != nil && entry.MovedTo != "" {
		fmt.Fprintf(&b, "WARNING DEP001: dependency %s is deprecated — moved to %s\n", ref, entry.MovedTo)
		if entry.DeprecationNote != "" {
			fmt.Fprintf(&b, "  Note: %s\n", entry.DeprecationNote)
		}
		fmt.Fprintf(&b, "  Run: ailang pkg migrate %s %s\n", pkgName, entry.MovedTo)
		return b.String()
	}
	fmt.Fprintf(&b, "WARNING DEP001: dependency %s is deprecated\n", ref)
	if entry != nil && entry.DeprecationNote != "" {
		fmt.Fprintf(&b, "  Note: %s\n", entry.DeprecationNote)
	}
	return b.String()
}

// WarnDeprecatedPackages checks locked registry dependencies against the
// registry index and emits DEP001 warnings to w. Offline or confined runs
// return quietly without failing lock generation (A1/A4 determinism).
func (rc *RegistryClient) WarnDeprecatedPackages(w io.Writer, locked []LockedPackage) {
	if RefuseIfConfined("reading the registry index") != nil {
		return
	}
	var regPkgs []LockedPackage
	for _, p := range locked {
		if p.Source == "registry" {
			regPkgs = append(regPkgs, p)
		}
	}
	if len(regPkgs) == 0 {
		return
	}
	index := rc.indexCache
	if index == nil {
		var err error
		if index, err = rc.FetchIndex(); err != nil {
			return
		}
	}
	seen := make(map[string]bool, len(regPkgs))
	for _, p := range regPkgs {
		if seen[p.Name] {
			continue
		}
		seen[p.Name] = true
		entry, ok := index.FindPackage(p.Name)
		if !ok || !entry.IsDeprecated() {
			continue
		}
		fmt.Fprint(w, FormatDeprecationWarning(p.Name, p.Version, entry))
	}
}

// MovedToTargetMissing reports whether manifest declares [stability].moved_to
// pointing to a package that is not yet present in the registry index.
func MovedToTargetMissing(index *RegistryIndex, manifest *PackageManifest) bool {
	if index == nil || manifest == nil || manifest.Stability.MovedTo == "" {
		return false
	}
	_, ok := index.FindPackage(manifest.Stability.MovedTo)
	return !ok
}
