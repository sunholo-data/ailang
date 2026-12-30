package pkg

import (
	"fmt"
	"io"
	"path/filepath"
	"strings"
)

// FormatDeprecationWarning formats the canonical DEP001 warning for a
// deprecated dependency (M-PKG-NAMESPACE-MIGRATION).
func FormatDeprecationWarning(name, version, movedTo, note string) string {
	ref := name
	if version != "" {
		ref = name + "@" + version
	}
	var b strings.Builder
	if movedTo != "" {
		fmt.Fprintf(&b, "WARNING DEP001: dependency %s is deprecated — moved to %s\n", ref, movedTo)
		fmt.Fprintf(&b, "  Run: ailang pkg migrate %s %s\n", name, movedTo)
	} else {
		fmt.Fprintf(&b, "WARNING DEP001: dependency %s is deprecated\n", ref)
	}
	if strings.TrimSpace(note) != "" {
		fmt.Fprintf(&b, "  Note: %s\n", strings.TrimSpace(note))
	}
	return b.String()
}

// WarnDeprecatedPackages checks locked dependencies against index and writes a
// DEP001 warning to w for each deprecated entry. Returns the number of warnings
// emitted. Pure with respect to network I/O so callers and tests can run offline.
func WarnDeprecatedPackages(index *RegistryIndex, w io.Writer, locked []LockedPackage) int {
	if index == nil || w == nil {
		return 0
	}
	count := 0
	for _, p := range locked {
		entry := index.FindEntry(p.Name)
		if entry == nil || entry.Stability != "deprecated" {
			continue
		}
		fmt.Fprint(w, FormatDeprecationWarning(p.Name, p.Version, entry.MovedTo, entry.DeprecationNote))
		count++
	}
	return count
}

// WarnDeprecatedPackages fetches the registry index (using the client's cache
// when already loaded) and emits DEP001 warnings for any deprecated locked
// registry dependency. Skips silently when confined so offline builds stay clean.
func (rc *RegistryClient) WarnDeprecatedPackages(w io.Writer, locked []LockedPackage) {
	if RefuseIfConfined("reading the registry index") != nil {
		return
	}
	hasRegistry := false
	for _, p := range locked {
		if p.Source == "registry" {
			hasRegistry = true
			break
		}
	}
	if !hasRegistry {
		return
	}
	index := rc.indexCache
	if index == nil {
		var err error
		if index, err = rc.FetchIndex(); err != nil {
			return
		}
	}
	WarnDeprecatedPackages(index, w, locked)
}

// WarnDeprecatedLocalDeps inspects locked dependencies whose local or cached
// ailang.toml is readable on disk (zero network I/O) and emits DEP001 warnings
// for any marked [stability] level = "deprecated".
func WarnDeprecatedLocalDeps(lockDir string, w io.Writer, locked []LockedPackage) int {
	if w == nil {
		return 0
	}
	count := 0
	for _, p := range locked {
		var depDir string
		switch p.Source {
		case "path":
			if p.Path == "" {
				continue
			}
			depDir = p.Path
			if !filepath.IsAbs(depDir) {
				depDir = filepath.Join(lockDir, depDir)
			}
		case "registry":
			var err error
			depDir, err = PackageDir(p.Name, p.Version)
			if err != nil {
				continue
			}
		default:
			continue
		}
		m, err := LoadManifest(depDir)
		if err != nil || m.Stability.Level != "deprecated" {
			continue
		}
		fmt.Fprint(w, FormatDeprecationWarning(p.Name, p.Version, m.Stability.MovedTo, m.Stability.DeprecationNote))
		count++
	}
	return count
}
