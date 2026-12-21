package pkg

import (
	"fmt"
	"github.com/sunholo-data/ailang/internal/strutil"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/sunholo-data/ailang/internal/config"
)

// VersionConflictError is returned when the dependency graph has incompatible
// version requirements for the same package.
type VersionConflictError struct {
	Package          string // e.g., "sunholo/firestore"
	DirectVersion    string // root manifest's version (empty if not a direct dep)
	ExistingVersion  string // version already resolved
	RequestedVersion string // conflicting version requested
	RequestedBy      string // package that requested the conflicting version
}

func (e *VersionConflictError) Error() string {
	var b strings.Builder
	fmt.Fprintf(&b, "version conflict: %s\n", e.Package)
	if e.DirectVersion != "" {
		fmt.Fprintf(&b, "  root requires: %s\n", e.DirectVersion)
	}
	fmt.Fprintf(&b, "  already resolved: %s\n", e.ExistingVersion)
	fmt.Fprintf(&b, "  transitive requires: %s (via %s)\n", e.RequestedVersion, e.RequestedBy)
	b.WriteString("\nresolution aborted\n\nsuggestion:\n")
	if e.DirectVersion != "" {
		fmt.Fprintf(&b, "  - republish %s against %s@%s\n", e.RequestedBy, e.Package, e.DirectVersion)
		fmt.Fprintf(&b, "  - or change root dependency to %s@%s explicitly\n", e.Package, e.ExistingVersion)
		fmt.Fprintf(&b, "  - or add to root ailang.toml:\n      [overrides]\n      %q = %q\n", e.Package, e.DirectVersion)
	} else {
		fmt.Fprintf(&b, "  - pin %s in root ailang.toml to resolve ambiguity\n", e.Package)
		if e.ExistingVersion != "" {
			fmt.Fprintf(&b, "  - or add to root ailang.toml:\n      [overrides]\n      %q = %q\n", e.Package, e.ExistingVersion)
		}
	}
	return b.String()
}

// ResolvedPackage is a fully resolved dependency with computed hash.
type ResolvedPackage struct {
	Name          string
	Version       string
	AILANG        string // Minimum AILANG version from package manifest
	ContentHash   string
	InterfaceHash string
	Source        string // "path", "git", or "registry"
	Path          string // absolute path for path/git deps
	GitURL        string // git repo URL (git deps only)
	GitRev        string // resolved commit hash (git deps only)
	GitTag        string // manifest tag the rev was resolved from (git deps pinned by tag)
	GitSubdir     string // path within repo (git deps only)
	Effects       []string
	Exports       []string
	// Checkpoint resolution (M-PKG-PARALLEL-AGENTS C2); mirrors LockedPackage,
	// which is converted from this struct field for field.
	CheckpointDigest string
	CheckpointDir    string
	// Root [overrides] provenance (#2687); mirrors LockedPackage.
	OverriddenFrom []string
	OverrideReason string
}

// ResolveDependencies resolves all dependencies from a manifest.
// rootDir is the directory containing the manifest.
// Returns resolved packages in topological order.
func ResolveDependencies(manifest *PackageManifest, rootDir string) ([]ResolvedPackage, error) {
	return ResolveDependenciesFrom(manifest, rootDir, nil)
}

// ResolveDependenciesFrom is ResolveDependencies given the previous lock
// file (nil when there is none). Under confinement or AILANG_PACKAGE_ROOT a
// git dependency resolves only by carrying its prev entry forward (#1720 D2).
func ResolveDependenciesFrom(manifest *PackageManifest, rootDir string, prev *LockFile) ([]ResolvedPackage, error) {
	return ResolveDependenciesOpts(manifest, rootDir, prev, false)
}

// ResolveDependenciesOpts is ResolveDependenciesFrom with checkpoint refresh:
// refreshCheckpoints advances every checkpoint-resolved dependency to its
// HEAD instead of keeping the checkpoint prev already names.
func ResolveDependenciesOpts(manifest *PackageManifest, rootDir string, prev *LockFile, refreshCheckpoints bool) ([]ResolvedPackage, error) {
	return ResolveDependenciesWithOptions(manifest, rootDir, prev, ResolveOptions{RefreshCheckpoints: refreshCheckpoints})
}

// ResolveDependenciesWithOptions resolves all dependencies from a manifest with
// optional checkpoint refresh and structured warning reporting (OVR002/OVR003).
func ResolveDependenciesWithOptions(manifest *PackageManifest, rootDir string, prev *LockFile, opts ResolveOptions) ([]ResolvedPackage, error) {
	refreshCheckpoints := opts.RefreshCheckpoints
	emitWarning := func(w ResolveWarning) {
		if opts.OnWarning != nil {
			opts.OnWarning(w)
		}
	}
	rootDir, err := filepath.Abs(rootDir)
	if err != nil {
		return nil, fmt.Errorf("failed to resolve root dir: %w", err)
	}

	// Track visited packages for cycle detection
	visited := make(map[string]bool) // fully resolved
	inStack := make(map[string]bool) // currently being resolved (cycle detection)
	resolved := []ResolvedPackage{}
	resolvedSet := make(map[string]string) // name → resolved version

	// Root-only [overrides] (#2687): never read from transitive dependency manifests.
	rootOverrides := manifest.Overrides
	overriddenPins := make(map[string]map[string]bool)
	overrideSourceUsed := make(map[string]bool)
	compatChecked := make(map[string]bool)
	type compatPair struct {
		depName, requestedBy, requestedVer, resolvedVer string
	}
	var compatPairs []compatPair

	recordOverride := func(depName, reqBy, reqByVer, reqLabel, reqVer, resVer string, sourceReplaced bool) {
		if sourceReplaced {
			overrideSourceUsed[depName] = true
		}
		if reqLabel == "" {
			return
		}
		if overriddenPins[depName] == nil {
			overriddenPins[depName] = make(map[string]bool)
		}
		overriddenPins[depName][fmt.Sprintf("%s@%s->%s", reqBy, reqByVer, reqLabel)] = true
		if reqVer != "" && resVer != "" && reqVer != resVer {
			key := depName + "\x00" + reqBy + "\x00" + reqVer + "\x00" + resVer
			if !compatChecked[key] {
				compatChecked[key] = true
				compatPairs = append(compatPairs, compatPair{depName: depName, requestedBy: reqBy, requestedVer: reqVer, resolvedVer: resVer})
			}
		}
	}

	// Collect root direct dependency versions (authoritative)
	directDeps := make(map[string]string) // name → version
	// Direct root path dependencies are also authoritative over transitive
	// registry/git pins (and legacy path deps inside registry packages) so a
	// transitive dependency processed earlier in sorted order can never shadow
	// a user's local path dependency with a registry tarball or git clone (#2442).
	rootPathDeps := make(map[string]Dependency)
	for depName, dep := range manifest.Dependencies {
		if dep.Version != "" {
			directDeps[depName] = dep.Version
		}
		if dep.Path != "" {
			rootPathDeps[depName] = dep
		}
	}

	// Shared registry client for all registry lookups in this resolution
	var registryClient *RegistryClient

	// addPinned adds a checkpoint entry (or one of its pinned closure). The
	// same name already resolved to a different identity is the flat
	// resolution conflict, never a silent pick.
	addPinned := func(rp ResolvedPackage, requestedBy string) error {
		if ov, hasOv := rootOverrides[rp.Name]; hasOv && !checkpointMatchesOverride(rp, ov) {
			return fmt.Errorf("OVR001: dependency %s is pinned inside checkpoint closure (%s via %s) and cannot be overridden by root [overrides] to a different identity", rp.Name, rp.Version, requestedBy)
		}
		if _, already := resolvedSet[rp.Name]; !already {
			resolved = append(resolved, rp)
			resolvedSet[rp.Name] = rp.Version
			return nil
		}
		for _, have := range resolved {
			if have.Name == rp.Name && !sameLockedIdentity(have, rp) {
				return fmt.Errorf("dependency conflict: %s is pinned as %s (%s) via %s but already resolved as %s (%s); one checkout cannot build both", rp.Name, rp.Version, firstNonEmpty(rp.CheckpointDigest, rp.ContentHash), requestedBy, have.Version, firstNonEmpty(have.CheckpointDigest, have.ContentHash))
			}
		}
		return nil
	}

	var resolve func(m *PackageManifest, dir string, fromRegistry bool, path []string) error
	resolve = func(m *PackageManifest, dir string, fromRegistry bool, path []string) error {
		name := m.Package.Name

		if inStack[name] {
			cycle := append(path, name)
			return fmt.Errorf("circular dependency: %s", strings.Join(cycle, " → "))
		}
		if visited[name] {
			return nil
		}

		// Non-root [overrides] are never applied; warn loudly with OVR003 (#2687).
		if len(path) > 0 && len(m.Overrides) > 0 {
			for _, ovName := range strutil.SortedKeys(m.Overrides) {
				emitWarning(ResolveWarning{
					Code:    "OVR003",
					Package: ovName,
					Message: fmt.Sprintf("ignoring [overrides] entry %q in dependency %s@%s (only root ailang.toml may declare [overrides])", ovName, name, m.Package.Version),
				})
			}
		}

		inStack[name] = true
		defer func() { delete(inStack, name) }()

		// Resolve each dependency (sorted for deterministic order)
		depNames := make([]string, 0, len(m.Dependencies))
		for n := range m.Dependencies {
			depNames = append(depNames, n)
		}
		sort.Strings(depNames)

		for _, depName := range depNames {
			dep := m.Dependencies[depName]
			origDep := dep
			depBaseDir := dir
			depResolveMode := m.DependencyResolve(depName)
			shadowedByRootPath := false
			overridden := false
			overrideSourceReplaced := false
			requestedVersion := ""
			requestedLabel := func() string {
				if origDep.Version != "" {
					return origDep.Version
				}
				if origDep.Path != "" {
					return "path"
				}
				if origDep.Git != "" {
					return "git"
				}
				return ""
			}

			// 1. Root [overrides] take highest precedence (#2687).
			if ov, hasOv := rootOverrides[depName]; hasOv {
				switch {
				case ov.Path != "":
					sameRootPath := origDep.Path != "" && depBaseDir == rootDir && filepath.Clean(origDep.Path) == filepath.Clean(ov.Path)
					if !sameRootPath {
						dep = Dependency{Path: ov.Path}
						depBaseDir = rootDir
						depResolveMode = ResolveLive
						overridden = true
						overrideSourceReplaced = origDep.Path == ""
					}
				case ov.Git != "":
					sameGit := origDep.Git == ov.Git && origDep.Tag == ov.Tag && origDep.Rev == ov.Rev && origDep.Subdir == ov.Subdir
					if !sameGit {
						dep = Dependency{Git: ov.Git, Tag: ov.Tag, Rev: ov.Rev, Subdir: ov.Subdir}
						depResolveMode = ResolveLive
						overridden = true
						overrideSourceReplaced = origDep.Git == ""
					}
				case ov.Version != "":
					if origDep.Version != ov.Version {
						dep = Dependency{Version: ov.Version}
						depResolveMode = ResolveLive
						overridden = true
						overrideSourceReplaced = origDep.Version == ""
					}
				}
			}

			// 2. Direct root path deps (#2442) when no override replaced dep.
			if !overridden && len(path) > 0 && (dep.Path == "" || fromRegistry) {
				if rootDep, ok := rootPathDeps[depName]; ok {
					requestedVersion = dep.Version
					dep = rootDep
					depBaseDir = rootDir
					depResolveMode = manifest.DependencyResolve(depName)
					shadowedByRootPath = true
				}
			}

			// When inside a registry package, path deps can't be resolved locally.
			// Convert them to registry lookups using the registry index.
			if !shadowedByRootPath && !overridden && fromRegistry && dep.Path != "" {
				if registryClient == nil {
					registryClient = NewRegistryClient()
				}
				// Look up the dep's latest version from the registry index
				index, err := registryClient.FetchIndex()
				if err != nil {
					return fmt.Errorf("failed to fetch registry index to resolve transitive dep %s: %w", depName, err)
				}
				version := ""
				for _, entry := range index.Packages {
					if entry.Name == depName {
						version = entry.Latest
						break
					}
				}
				if version == "" {
					return fmt.Errorf("transitive dependency %s (path dep in registry package %s) not found in registry", depName, name)
				}
				// Replace the path dep with a registry version dep for resolution
				dep = Dependency{Version: version}
			}

			if dep.Path != "" {
				// Path dependency — resolve relative to current package dir
				// (or rootDir when overridden by a direct root path dependency).
				depDir := dep.Path
				if !filepath.IsAbs(depDir) {
					depDir = filepath.Join(depBaseDir, depDir)
				}
				depDir, err := filepath.Abs(depDir)
				if err != nil {
					return fmt.Errorf("failed to resolve path for %s: %w", depName, err)
				}

				if depResolveMode == ResolveCheckpoint {
					cr, cErr := resolveCheckpointDep(depName, depDir, rootDir, prev, refreshCheckpoints)
					if cErr != nil {
						return cErr
					}
					if shadowedByRootPath && requestedVersion != "" && cr.direct.Version != requestedVersion {
						return &VersionConflictError{
							Package:          depName,
							DirectVersion:    cr.direct.Version,
							ExistingVersion:  cr.direct.Version,
							RequestedVersion: requestedVersion,
							RequestedBy:      name,
						}
					}
					for _, rp := range cr.transitive {
						if err := addPinned(rp, depName+"'s checkpoint"); err != nil {
							return err
						}
					}
					if err := addPinned(cr.direct, name); err != nil {
						return err
					}
					continue
				}

				depManifest, err := LoadManifest(depDir)
				if err != nil {
					return fmt.Errorf("failed to load dependency %s at %s: %w", depName, depDir, err)
				}

				// Verify declared name matches
				if depManifest.Package.Name != depName {
					return fmt.Errorf("dependency name mismatch: declared %q but manifest at %s has name %q",
						depName, depDir, depManifest.Package.Name)
				}

				if shadowedByRootPath && requestedVersion != "" && depManifest.Package.Version != requestedVersion {
					return &VersionConflictError{
						Package:          depName,
						DirectVersion:    depManifest.Package.Version,
						ExistingVersion:  depManifest.Package.Version,
						RequestedVersion: requestedVersion,
						RequestedBy:      name,
					}
				}
				if overridden {
					recordOverride(depName, name, m.Package.Version, requestedLabel(), origDep.Version, depManifest.Package.Version, overrideSourceReplaced)
				}

				// Recursively resolve transitive deps
				if err := resolve(depManifest, depDir, false, append(path, name)); err != nil {
					return err
				}

				// Add this dep if not already resolved (with version conflict detection)
				if existingVer, already := resolvedSet[depName]; already {
					for _, have := range resolved {
						if have.Name == depName && have.CheckpointDigest != "" {
							return fmt.Errorf("dependency conflict: %s is resolved from checkpoint %s but %s needs it live; declare it resolve = %q there too", depName, have.CheckpointDigest, name, ResolveCheckpoint)
						}
					}
					if shadowedByRootPath && requestedVersion != "" && existingVer != requestedVersion {
						return &VersionConflictError{
							Package:          depName,
							DirectVersion:    existingVer,
							ExistingVersion:  existingVer,
							RequestedVersion: requestedVersion,
							RequestedBy:      name,
						}
					}
					if existingVer != depManifest.Package.Version {
						return &VersionConflictError{
							Package:          depName,
							DirectVersion:    directDeps[depName],
							ExistingVersion:  existingVer,
							RequestedVersion: depManifest.Package.Version,
							RequestedBy:      name,
						}
					}
				} else {
					hash, err := ContentHash(depDir)
					if err != nil {
						return fmt.Errorf("failed to hash %s: %w", depName, err)
					}

					resolved = append(resolved, ResolvedPackage{
						Name:          depName,
						Version:       depManifest.Package.Version,
						AILANG:        depManifest.Package.AILANG,
						ContentHash:   hash,
						InterfaceHash: InterfaceHash(depManifest),
						Source:        "path",
						Path:          portablePathDep(rootDir, depDir),
						Effects:       depManifest.Effects.Max,
						Exports:       depManifest.Exports.Modules,
					})
					resolvedSet[depName] = depManifest.Package.Version
				}
			} else if dep.Git != "" {
				// Git dependency — clone/fetch to cache, or (confined / package
				// root) carry the provisioned copy forward with no git at all.
				localPath, resolvedRev, err := resolveGitSource(depName, dep, prev)
				if err != nil {
					return err
				}

				depManifest, err := LoadManifest(localPath)
				if err != nil {
					return fmt.Errorf("failed to load git dep %s at %s: %w", depName, localPath, err)
				}

				if depManifest.Package.Name != depName {
					return fmt.Errorf("git dependency name mismatch: declared %q but manifest has name %q",
						depName, depManifest.Package.Name)
				}

				if err := resolve(depManifest, localPath, false, append(path, name)); err != nil {
					return err
				}

				if overridden {
					recordOverride(depName, name, m.Package.Version, requestedLabel(), origDep.Version, depManifest.Package.Version, overrideSourceReplaced)
				}
				if existingVer, already := resolvedSet[depName]; already {
					if existingVer != depManifest.Package.Version {
						return &VersionConflictError{
							Package:          depName,
							DirectVersion:    directDeps[depName],
							ExistingVersion:  existingVer,
							RequestedVersion: depManifest.Package.Version,
							RequestedBy:      name,
						}
					}
				} else {
					hash, err := ContentHash(localPath)
					if err != nil {
						return fmt.Errorf("failed to hash git dep %s: %w", depName, err)
					}

					resolved = append(resolved, ResolvedPackage{
						Name:          depName,
						Version:       depManifest.Package.Version,
						AILANG:        depManifest.Package.AILANG,
						ContentHash:   hash,
						InterfaceHash: InterfaceHash(depManifest),
						Source:        "git",
						// Path omitted — resolved at runtime from GitURL (portable lock file)
						GitURL:    dep.Git,
						GitRev:    resolvedRev,
						GitTag:    gitTag(dep),
						GitSubdir: dep.Subdir,
						Effects:   depManifest.Effects.Max,
						Exports:   depManifest.Exports.Modules,
					})
					resolvedSet[depName] = depManifest.Package.Version
				}
			} else {
				// Registry dependency — download from registry, cache locally
				if overridden {
					recordOverride(depName, name, m.Package.Version, requestedLabel(), origDep.Version, dep.Version, overrideSourceReplaced)
				}
				if existingVer, already := resolvedSet[depName]; already {
					if existingVer != dep.Version {
						return &VersionConflictError{
							Package:          depName,
							DirectVersion:    directDeps[depName],
							ExistingVersion:  existingVer,
							RequestedVersion: dep.Version,
							RequestedBy:      name,
						}
					}
				} else {
					if registryClient == nil {
						registryClient = NewRegistryClient()
					}
					client := registryClient
					cachePath, err := PackageDir(depName, dep.Version)
					if err != nil {
						return fmt.Errorf("failed to compute cache path for %s: %w", depName, err)
					}

					// Check if already cached
					if _, statErr := os.Stat(filepath.Join(cachePath, ManifestFile)); statErr != nil {
						if config.PackageRoot() != "" {
							return fmt.Errorf("registry package %s@%s is not provisioned in AILANG_PACKAGE_ROOT at %s; ask the operator to provision it", depName, dep.Version, cachePath)
						}
						// Not cached — download from registry. No lock entry yet,
						// so there is no content_hash to verify against.
						tarballData, err := client.FetchPackage(depName, dep.Version)
						if err != nil {
							return fmt.Errorf("failed to download %s@%s from registry: %w", depName, dep.Version, err)
						}
						if err := placeRegistryPackage(tarballData, cachePath, ""); err != nil {
							return fmt.Errorf("failed to cache %s@%s: %w", depName, dep.Version, err)
						}
					}

					depManifest, err := LoadManifest(cachePath)
					if err != nil {
						return fmt.Errorf("failed to load cached %s@%s: %w", depName, dep.Version, err)
					}

					if err := resolve(depManifest, cachePath, true, append(path, name)); err != nil {
						return err
					}

					hash, err := ContentHash(cachePath)
					if err != nil {
						return fmt.Errorf("failed to hash %s: %w", depName, err)
					}

					resolved = append(resolved, ResolvedPackage{
						Name:          depName,
						Version:       dep.Version,
						AILANG:        depManifest.Package.AILANG,
						ContentHash:   hash,
						InterfaceHash: InterfaceHash(depManifest),
						Source:        "registry",
						// Path omitted — resolved at runtime from name+version (portable lock file)
						Effects: depManifest.Effects.Max,
						Exports: depManifest.Exports.Modules,
					})
					resolvedSet[depName] = dep.Version
				}
			}
		}

		visited[name] = true
		return nil
	}

	if err := resolve(manifest, rootDir, false, nil); err != nil {
		return nil, err
	}

	// Post-resolution validation: verify direct deps are authoritative
	// If a transitive dep resolved a different version than the root manifest
	// specifies, the resolve() above should have caught it. But as a safety
	// net, verify here too. Root local/git [overrides] intentionally supersede
	// a direct registry pin's version/source.
	for depName, directVersion := range directDeps {
		if ov, hasOv := rootOverrides[depName]; hasOv && ov.IsLocal() {
			continue
		}
		if resolvedVersion, ok := resolvedSet[depName]; ok && resolvedVersion != directVersion {
			return nil, &VersionConflictError{
				Package:          depName,
				DirectVersion:    directVersion,
				ExistingVersion:  resolvedVersion,
				RequestedVersion: directVersion,
				RequestedBy:      "(root manifest)",
			}
		}
	}

	// Attach override provenance to resolved packages and emit OVR002/OVR003 warnings.
	if len(rootOverrides) > 0 {
		for _, cp := range compatPairs {
			if w := checkOverrideCompat(cp.depName, cp.requestedBy, cp.requestedVer, cp.resolvedVer); w != nil {
				emitWarning(*w)
			}
		}
		for _, ovName := range strutil.SortedKeys(rootOverrides) {
			pinsSet := overriddenPins[ovName]
			if len(pinsSet) == 0 && !overrideSourceUsed[ovName] {
				emitWarning(ResolveWarning{
					Code:    "OVR003",
					Package: ovName,
					Message: fmt.Sprintf("stale [overrides] entry for %s (no conflicting transitive pin matched); consider removing it", ovName),
				})
				continue
			}
			pins := strutil.SortedKeys(pinsSet)
			reason := rootOverrides[ovName].Reason
			for i := range resolved {
				if resolved[i].Name == ovName {
					resolved[i].OverriddenFrom = pins
					resolved[i].OverrideReason = reason
					break
				}
			}
		}
	}

	return resolved, nil
}

// BuildDependencyTree returns a printable dependency tree string.
func BuildDependencyTree(manifest *PackageManifest, rootDir string) (string, error) {
	var sb strings.Builder
	sb.WriteString(fmt.Sprintf("%s@%s\n", manifest.Package.Name, manifest.Package.Version))

	deps := strutil.SortedKeys(manifest.Dependencies)
	for i, name := range deps {
		dep := manifest.Dependencies[name]
		isLast := i == len(deps)-1
		prefix := "├── "
		if isLast {
			prefix = "└── "
		}

		if dep.Path != "" {
			sb.WriteString(fmt.Sprintf("%s%s (path: %s)\n", prefix, name, dep.Path))

			// Load transitive deps if possible
			depDir := dep.Path
			if !filepath.IsAbs(depDir) {
				depDir = filepath.Join(rootDir, depDir)
			}
			depManifest, err := LoadManifest(depDir)
			if err == nil && len(depManifest.Dependencies) > 0 {
				childPrefix := "│   "
				if isLast {
					childPrefix = "    "
				}
				printSubTree(&sb, depManifest, depDir, childPrefix)
			}
		} else {
			sb.WriteString(fmt.Sprintf("%s%s@%s\n", prefix, name, dep.Version))
		}
	}

	return sb.String(), nil
}

func printSubTree(sb *strings.Builder, m *PackageManifest, dir string, indent string) {
	deps := strutil.SortedKeys(m.Dependencies)
	for i, name := range deps {
		dep := m.Dependencies[name]
		isLast := i == len(deps)-1
		prefix := indent + "├── "
		if isLast {
			prefix = indent + "└── "
		}

		if dep.Path != "" {
			sb.WriteString(fmt.Sprintf("%s%s (path: %s)\n", prefix, name, dep.Path))
		} else {
			sb.WriteString(fmt.Sprintf("%s%s@%s\n", prefix, name, dep.Version))
		}
	}
}

// portablePathDep stores a path dependency RELATIVE to the lock file's
// directory so a committed ailang.lock works on every machine. The loader
// joins a relative Path with its root (loader.go packageDir), and
// ValidateContentHashes resolves against the lock's directory. Absolute is
// kept only when no relative form exists (another volume on Windows).
//
// Before this, 43 committed locks in ailang-packages carried
// /Users/<someone>/… paths and every other machine's `check --package`
// failed with "package directory not found" (core backlog 2026-09-15; the
// Daneel eparse outage).
func portablePathDep(rootDir, depDir string) string {
	rel, err := filepath.Rel(rootDir, depDir)
	if err != nil {
		return filepath.ToSlash(depDir)
	}
	return filepath.ToSlash(rel)
}

func firstNonEmpty(a, b string) string {
	if a != "" {
		return a
	}
	return b
}
