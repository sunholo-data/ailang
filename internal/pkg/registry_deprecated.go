package pkg

import (
	"fmt"
	"io"
	"strings"
	"unicode"
)

// Deprecation diagnostic codes (M-PKG-NAMESPACE-MIGRATION).
const (
	// DiagDepDeprecated warns consumers that a locked dependency is deprecated.
	DiagDepDeprecated = "DEP001"
	// DiagDepTargetMissing warns publishers when [stability].moved_to does not yet exist in the registry index.
	DiagDepTargetMissing = "DEP002"
)

// IsValidPackageName reports whether name is a valid two-segment vendor/name
// identifier (non-empty vendor and name, no extra slashes, no whitespace or
// control characters).
func IsValidPackageName(name string) bool {
	parts := strings.SplitN(name, "/", 3)
	if len(parts) != 2 || parts[0] == "" || parts[1] == "" {
		return false
	}
	for _, r := range name {
		if unicode.IsSpace(r) || unicode.IsControl(r) {
			return false
		}
	}
	return true
}

// FindPackage looks up a package entry by exact vendor/name in the registry index.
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

// HasPackage reports whether the registry index lists an active entry for name.
func (idx *RegistryIndex) HasPackage(name string) bool {
	entry, ok := idx.FindPackage(name)
	return ok && entry.Latest != ""
}

// FormatDeprecationWarning formats the consumer-facing DEP001 warning for a
// deprecated dependency.
func FormatDeprecationWarning(pkgName, version string, entry IndexEntry) string {
	ref := pkgName
	if version != "" {
		ref = pkgName + "@" + version
	}
	var b strings.Builder
	if entry.MovedTo != "" {
		fmt.Fprintf(&b, "WARNING %s: dependency %s is deprecated — moved to %s\n", DiagDepDeprecated, ref, entry.MovedTo)
		if entry.DeprecationNote != "" {
			fmt.Fprintf(&b, "  Note: %s\n", entry.DeprecationNote)
		}
		fmt.Fprintf(&b, "  Run: ailang pkg migrate %s %s\n", pkgName, entry.MovedTo)
		return b.String()
	}
	fmt.Fprintf(&b, "WARNING %s: dependency %s is deprecated\n", DiagDepDeprecated, ref)
	if entry.DeprecationNote != "" {
		fmt.Fprintf(&b, "  Note: %s\n", entry.DeprecationNote)
	}
	return b.String()
}

// WarnDeprecatedPackages checks locked dependencies against the registry index
// and prints a non-fatal DEP001 warning for each deprecated package.
// Offline or confined environments return silently without failing the build.
func (rc *RegistryClient) WarnDeprecatedPackages(w io.Writer, locked []LockedPackage) {
	if rc == nil || w == nil || len(locked) == 0 {
		return
	}
	if RefuseIfConfined("reading the registry index") != nil {
		return
	}
	index := rc.indexCache
	if index == nil {
		var err error
		if index, err = rc.FetchIndex(); err != nil {
			return
		}
	}
	seen := make(map[string]bool, len(locked))
	for _, p := range locked {
		if seen[p.Name] {
			continue
		}
		seen[p.Name] = true
		entry, ok := index.FindPackage(p.Name)
		if !ok || entry.Stability != "deprecated" {
			continue
		}
		fmt.Fprint(w, FormatDeprecationWarning(p.Name, p.Version, *entry))
	}
}
