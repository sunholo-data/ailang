package pkg

import (
	"fmt"
	"sort"
	"strings"
)

// Override maps a package name to a root-only resolution override in ailang.toml.
// Accepts the same exact-pin forms as Dependency, plus an optional reason string.
type Override struct {
	Version string `toml:"version,omitempty"`
	Path    string `toml:"path,omitempty"`
	Git     string `toml:"git,omitempty"`
	Tag     string `toml:"tag,omitempty"`
	Rev     string `toml:"rev,omitempty"`
	Subdir  string `toml:"subdir,omitempty"`
	Reason  string `toml:"reason,omitempty"`
}

// UnmarshalTOML implements custom TOML unmarshalling for Override.
// Supports:
//
//	"sunholo/relativity" = "0.14.0"
//	"sunholo/celestial"  = { version = "0.7.0", reason = "additive minor" }
//	"sunholo/social"     = { path = "../social", reason = "local patch" }
//	"sunholo/auth"       = { git = "https://...", subdir = "packages/auth", rev = "abc123" }
func (o *Override) UnmarshalTOML(data interface{}) error {
	switch v := data.(type) {
	case string:
		o.Version = v
		return nil
	case map[string]interface{}:
		stringField := func(key string, dst *string) error {
			raw, ok := v[key]
			if !ok {
				return nil
			}
			s, ok := raw.(string)
			if !ok {
				return fmt.Errorf("OVR001: [overrides] field %q must be a string, got %T", key, raw)
			}
			*dst = s
			return nil
		}
		for _, spec := range []struct {
			key string
			dst *string
		}{
			{"version", &o.Version},
			{"path", &o.Path},
			{"git", &o.Git},
			{"tag", &o.Tag},
			{"rev", &o.Rev},
			{"subdir", &o.Subdir},
			{"reason", &o.Reason},
		} {
			if err := stringField(spec.key, spec.dst); err != nil {
				return err
			}
		}
		o.Reason = strings.TrimSpace(o.Reason)
		return nil
	default:
		return fmt.Errorf("OVR001: override must be a version string or table, got %T", data)
	}
}

// IsLocal reports whether the override replaces resolution with a local path or git source.
func (o Override) IsLocal() bool {
	return o.Path != "" || o.Git != ""
}

// HasLocalOverrides reports whether the manifest declares any path or git [overrides] entries.
func (m *PackageManifest) HasLocalOverrides() bool {
	for _, ov := range m.Overrides {
		if ov.IsLocal() {
			return true
		}
	}
	return false
}

// LocalOverrideNames returns sorted package names with path or git [overrides].
func (m *PackageManifest) LocalOverrideNames() []string {
	var names []string
	for name, ov := range m.Overrides {
		if ov.IsLocal() {
			names = append(names, name)
		}
	}
	sort.Strings(names)
	return names
}

// validateOverrides validates the optional [overrides] table and checks for
// contradictions against direct [dependencies] entries (OVR001).
func (m *PackageManifest) validateOverrides() error {
	if len(m.Overrides) == 0 {
		return nil
	}
	keys := make([]string, 0, len(m.Overrides))
	for k := range m.Overrides {
		keys = append(keys, k)
	}
	sort.Strings(keys)

	for _, name := range keys {
		ov := m.Overrides[name]
		parts := strings.SplitN(name, "/", 3)
		if len(parts) != 2 || parts[0] == "" || parts[1] == "" {
			return fmt.Errorf("OVR001: [overrides] key %q must be vendor/name format", name)
		}

		sources := 0
		if ov.Version != "" {
			sources++
		}
		if ov.Path != "" {
			sources++
		}
		if ov.Git != "" {
			sources++
		}
		if sources == 0 {
			return fmt.Errorf("OVR001: override %q must specify exactly one of version, path, or git", name)
		}
		if sources > 1 {
			return fmt.Errorf("OVR001: override %q cannot combine multiple sources (version, path, git)", name)
		}

		if ov.Git != "" {
			if ov.Tag == "" && ov.Rev == "" {
				return fmt.Errorf("OVR001: git override %q must specify tag or rev", name)
			}
			for _, f := range [][2]string{{"git", ov.Git}, {"tag", ov.Tag}, {"rev", ov.Rev}, {"subdir", ov.Subdir}} {
				if strings.HasPrefix(f[1], "-") {
					return fmt.Errorf("OVR001: git override %q: %s value %q must not begin with '-'", name, f[0], f[1])
				}
			}
		}

		if ov.Version != "" {
			if ov.Version == "latest" || strings.ContainsAny(ov.Version, "^~><=") {
				return fmt.Errorf("OVR001: override %q has non-exact version %q — [overrides] requires exact semver (e.g., \"0.14.0\")", name, ov.Version)
			}
			if isSentinelSemver(ov.Version) {
				return fmt.Errorf("OVR001: override %q has invalid version %q — [overrides] requires exact semver (e.g., \"0.14.0\")", name, ov.Version)
			}
			if _, err := ParseSemver(ov.Version); err != nil {
				return fmt.Errorf("OVR001: override %q: %w", name, err)
			}
		}

		// Cross-check against direct [dependencies] entry for the same package.
		if dep, exists := m.Dependencies[name]; exists {
			switch {
			case dep.Version != "" && ov.Version != "" && ov.Version != dep.Version:
				return fmt.Errorf("OVR001: override %q specifies version %q which contradicts [dependencies] version %q — update [dependencies] to match or remove the override", name, ov.Version, dep.Version)
			case dep.Path != "" && ov.Path == "":
				return fmt.Errorf("OVR001: override %q contradicts direct path dependency in [dependencies] — remove the conflicting override or change [dependencies]", name)
			case dep.Git != "" && ov.Git == "":
				return fmt.Errorf("OVR001: override %q contradicts direct git dependency in [dependencies] — remove the conflicting override or change [dependencies]", name)
			}
		}
	}
	return nil
}

// ResolveWarning represents a structured non-fatal diagnostic emitted during
// dependency resolution (OVR002, OVR003).
type ResolveWarning struct {
	Code    string
	Package string
	Message string
}

// String formats the warning for stderr output.
func (w ResolveWarning) String() string {
	return fmt.Sprintf("WARNING %s: %s", w.Code, w.Message)
}

// ResolveOptions configures dependency resolution and optional warning collection.
type ResolveOptions struct {
	RefreshCheckpoints bool
	OnWarning          func(ResolveWarning)
}

func isSentinelSemver(v string) bool {
	s := strings.TrimPrefix(strings.TrimSpace(v), "v")
	return s == "" || s == "dev" || s == "unknown"
}

// checkOverrideCompat compares an overridden transitive pin against the resolved
// override version, returning an OVR002 warning on major-version boundary jumps
// or downgrades. Sentinel versions ("", "dev", "unknown") are skipped safely.
func checkOverrideCompat(depName, requestedBy, requestedVer, resolvedVer string) *ResolveWarning {
	if isSentinelSemver(requestedVer) || isSentinelSemver(resolvedVer) {
		return nil
	}
	req, err := ParseSemver(requestedVer)
	if err != nil {
		return nil
	}
	res, err := ParseSemver(resolvedVer)
	if err != nil {
		return nil
	}
	if res.Major != req.Major {
		return &ResolveWarning{
			Code:    "OVR002",
			Package: depName,
			Message: fmt.Sprintf("override for %s crosses major version boundary (%s -> %s, requested by %s)", depName, requestedVer, resolvedVer, requestedBy),
		}
	}
	if !res.gte(req) {
		return &ResolveWarning{
			Code:    "OVR002",
			Package: depName,
			Message: fmt.Sprintf("override for %s downgrades transitive pin (%s -> %s, requested by %s)", depName, requestedVer, resolvedVer, requestedBy),
		}
	}
	return nil
}

func checkpointMatchesOverride(rp ResolvedPackage, ov Override) bool {
	if ov.Version != "" {
		return rp.Version == ov.Version
	}
	if ov.Git != "" {
		if rp.Source != "git" || rp.GitURL != ov.Git || rp.GitSubdir != ov.Subdir {
			return false
		}
		if ov.Rev != "" && rp.GitRev != ov.Rev {
			return false
		}
		if ov.Tag != "" && rp.GitTag != ov.Tag {
			return false
		}
		return true
	}
	return false
}
