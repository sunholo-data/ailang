package pkg

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/sunholo-data/ailang/internal/ast"
)

// PackageLoader resolves package imports against a lock file.
type PackageLoader struct {
	lockFile  *LockFile
	manifests map[string]*PackageManifest // cached manifests by package name
	rootDir   string
	// verified caches checkpoint directories already verified by this loader,
	// so a checkpoint is hashed once per build, not once per import.
	verified map[string]bool
	// selfName is the name in rootDir's ailang.toml ("" if it cannot be
	// loaded), read on the first import that needs it: a large package imports
	// its own modules hundreds of times.
	selfName *string
}

// NewPackageLoader creates a loader from a lock file and root directory.
func NewPackageLoader(lf *LockFile, rootDir string) *PackageLoader {
	return &PackageLoader{
		lockFile:  lf,
		manifests: make(map[string]*PackageManifest),
		rootDir:   rootDir,
	}
}

// NewSelfOnlyPackageLoader creates a loader that can only resolve
// self-references against the package declared in rootDir's ailang.toml.
// External pkg/<other>/... imports return a clear "no lock file" error
// instead of LDR001. Useful during authoring before `ailang lock` runs.
func NewSelfOnlyPackageLoader(rootDir string) (*PackageLoader, error) {
	if _, err := LoadManifest(rootDir); err != nil {
		return nil, fmt.Errorf("not a package (no ailang.toml in %s): %w", rootDir, err)
	}
	return &PackageLoader{
		lockFile:  &LockFile{Schema: LockFileSchema, Version: "1.0.0"},
		manifests: make(map[string]*PackageManifest),
		rootDir:   rootDir,
	}, nil
}

// ResolveImport resolves a package import path to a source file path.
// importPath is the path without the pkg/ prefix: "vendor/name/module"
// Returns the absolute path to the .ail source file.
func (pl *PackageLoader) ResolveImport(importPath string) (string, error) {
	return pl.resolveImport(importPath, true)
}

// ResolveInternalImport resolves an intra-package import path (without the
// pkg/ prefix) to a source file path without enforcing [exports] visibility.
// Callers must only invoke this for relative (./...) imports within the same
// package; external imports must go through ResolveImport.
func (pl *PackageLoader) ResolveInternalImport(importPath string) (string, error) {
	return pl.resolveImport(importPath, false)
}

func (pl *PackageLoader) resolveImport(importPath string, checkExports bool) (string, error) {
	// Extract package name (first two segments)
	parts := strings.SplitN(importPath, "/", 3)
	if len(parts) < 2 {
		return "", fmt.Errorf("invalid package import path %q: must be vendor/name or vendor/name/module", importPath)
	}
	pkgName := parts[0] + "/" + parts[1]

	// Look up in lock file
	locked, found := pl.lockFile.FindPackage(pkgName)
	var pkgDir string
	if !found {
		// Self-reference: if the import matches the current package name,
		// resolve against the root directory (intra-package imports).
		if pl.isSelfReference(pkgName) {
			pkgDir = pl.rootDir
		} else {
			return "", fmt.Errorf("package %q not found in ailang.lock; run 'ailang lock' to resolve dependencies", pkgName)
		}
	} else {
		// Get the package directory from the lock file entry
		var err error
		pkgDir, err = pl.packageDir(locked)
		if err != nil {
			return "", err
		}
	}

	// Check export visibility
	if checkExports {
		if err := pl.checkExportVisibility(pkgName, importPath, pkgDir); err != nil {
			return "", err
		}
	}

	// Map import path to file path
	// vendor/name/module → module.ail (relative to package dir)
	// vendor/name → core.ail (default module)
	//
	// If module_prefix is set, the file uses the prefix-based name:
	// import pkg/sunholo/docparse/services/api → maps to services/api.ail
	// (because module_prefix="docparse" remaps the lookup)
	var modulePath string
	if len(parts) == 2 {
		// Import the package root module
		modulePath = "core.ail"
	} else {
		// Import a specific module within the package
		modulePath = parts[2] + ".ail"
	}

	// If package has module_prefix, also try prefix-based file paths.
	// e.g., import "pkg/sunholo/ailang_parse/types/document" with module_prefix="docparse"
	//   → parts[2] = "types/document" → modulePath = "types/document.ail"
	//   → but the file is at "docparse/types/document.ail"
	// Use MapImportToModulePath to construct the prefix-based path.
	manifest, _ := pl.loadManifest(pkgName, pkgDir)

	// Try src/ subdirectory first, then root, then the canonical checkout
	// layout (<pkgdir>/<vendor>/<name>/<module>.ail) — the same three
	// candidates as ResolveModuleToFile, so a package resolves its own
	// siblings identically in a flat tarball and in a source checkout
	// (M-PKG-QUALITY-LADDER: the v2 identity is built in both).
	candidates := []string{
		filepath.Join(pkgDir, "src", modulePath),
		filepath.Join(pkgDir, modulePath),
		filepath.Join(pkgDir, filepath.FromSlash(strings.TrimPrefix(importPath, "pkg/"))+".ail"),
	}

	// Add prefix-based candidates if module_prefix is set
	if manifest != nil && manifest.Package.ModulePrefix != "" && len(parts) == 3 {
		remapped := manifest.MapImportToModulePath(importPath)
		prefixModulePath := remapped + ".ail"
		candidates = append(candidates,
			filepath.Join(pkgDir, "src", prefixModulePath),
			filepath.Join(pkgDir, prefixModulePath),
		)
	}

	for _, candidate := range candidates {
		if _, err := os.Stat(candidate); err == nil {
			return candidate, nil
		}
	}

	return "", fmt.Errorf("module %q not found in package %q (tried %s)", importPath, pkgName, strings.Join(candidates, ", "))
}

// packageDir returns the directory for a locked package.
func (pl *PackageLoader) packageDir(locked *LockedPackage) (string, error) {
	if locked.IsCheckpoint() {
		return pl.checkpointDir(locked)
	}
	switch locked.Source {
	case "path":
		// Relative (forward-slash) paths resolve against the lock's directory
		// (ailang#1498); an absolute path is an old lock, still honoured
		// while it exists.
		dir := filepath.FromSlash(locked.Path)
		if !filepath.IsAbs(dir) {
			dir = filepath.Join(pl.rootDir, dir)
		}
		if _, err := os.Stat(dir); err != nil {
			return "", fmt.Errorf("package directory not found: %s%s", dir, staleAbsolutePathHint(locked))
		}
		return dir, nil
	case "git":
		// Shared with the content-hash check (lockedGitDir), so the directory
		// that is verified is the directory that is compiled (#1720 D4).
		return lockedGitDir(locked)
	case "registry":
		// Shared with the content-hash check, so the directory that is
		// verified is the directory that is compiled. Read-only: the compile
		// gate (FetchMissingRegistryPackages) is what fetches.
		return lockedRegistryDir(locked)
	default:
		return "", fmt.Errorf("unknown package source: %s", locked.Source)
	}
}

// checkExportVisibility verifies that the imported module is exported by the package.
func (pl *PackageLoader) checkExportVisibility(pkgName, importPath, pkgDir string) error {
	manifest, err := pl.loadManifest(pkgName, pkgDir)
	if err != nil {
		return err
	}

	// If no exports are declared, all modules are accessible (permissive default)
	if len(manifest.Exports.Modules) == 0 {
		return nil
	}

	// Check if the import path matches an exported module.
	// If module_prefix is set, also check the remapped path:
	//   import "sunholo/docparse/services/api" matches export "docparse/services/api"
	remapped := manifest.MapImportToModulePath(importPath)
	for _, exported := range manifest.Exports.Modules {
		if importPath == exported || remapped == exported {
			return nil
		}
	}

	// Build helpful error message with available exports
	return fmt.Errorf("module %q is not exported by package %q\nAvailable exports:\n  %s",
		importPath, pkgName, strings.Join(manifest.Exports.Modules, "\n  "))
}

// loadManifest loads and caches a package's manifest.
func (pl *PackageLoader) loadManifest(pkgName, pkgDir string) (*PackageManifest, error) {
	if m, ok := pl.manifests[pkgName]; ok {
		return m, nil
	}

	m, err := LoadManifest(pkgDir)
	if err != nil {
		return nil, fmt.Errorf("failed to load manifest for %s: %w", pkgName, err)
	}

	pl.manifests[pkgName] = m
	return m, nil
}

// LoadManifestByName loads a package's manifest by its name.
// Returns the cached manifest or loads it from the package directory.
func (pl *PackageLoader) LoadManifestByName(pkgName string) (*PackageManifest, error) {
	locked, found := pl.lockFile.FindPackage(pkgName)
	if !found {
		return nil, fmt.Errorf("package %q not found in lock file", pkgName)
	}
	pkgDir, err := pl.packageDir(locked)
	if err != nil {
		return nil, err
	}
	return pl.loadManifest(pkgName, pkgDir)
}

// isSelfReference checks if the import matches the current package being compiled.
// This supports intra-package imports where a module imports a sibling via pkg/ prefix.
func (pl *PackageLoader) isSelfReference(pkgName string) bool {
	if pl.selfName == nil {
		pl.selfName = new(string)
		if manifest, err := LoadManifest(pl.rootDir); err == nil {
			*pl.selfName = manifest.Package.Name
		}
	}
	return *pl.selfName != "" && *pl.selfName == pkgName
}

// HasPackage returns true if the named package exists in the lock file.
func (pl *PackageLoader) HasPackage(pkgName string) bool {
	_, found := pl.lockFile.FindPackage(pkgName)
	return found
}

// EffectCeiling returns the max effects declared by a package, or nil if
// no ceiling is declared (meaning all effects are allowed).
func (pl *PackageLoader) EffectCeiling(pkgName string) []string {
	locked, found := pl.lockFile.FindPackage(pkgName)
	if !found {
		return nil
	}
	pkgDir, err := pl.packageDir(locked)
	if err != nil {
		return nil
	}
	manifest, err := pl.loadManifest(pkgName, pkgDir)
	if err != nil {
		return nil
	}
	return manifest.Effects.Max
}

// IsGhostEffect returns true if the named effect is a ghost effect.
// Ghost effects are invisible to callers and don't need ceiling declarations.
// Delegates to ast.IsGhostEffect as the single source of truth.
func IsGhostEffect(name string) bool {
	return ast.IsGhostEffect(name)
}

// CheckEffectCeiling validates that the given effects do not exceed a package's
// declared [effects].max ceiling. Returns nil if within bounds or if no ceiling.
func CheckEffectCeiling(pkgName string, functionEffects []string, maxEffects []string) error {
	if maxEffects == nil {
		return nil // No ceiling declared
	}

	allowed := make(map[string]bool, len(maxEffects))
	for _, e := range maxEffects {
		allowed[e] = true
	}

	var violations []string
	for _, eff := range functionEffects {
		if eff == "" {
			continue
		}
		// Skip effect variables (lowercase, typically single letter like 'e', 'r')
		// These are polymorphic — they get instantiated to concrete effects at call sites
		if len(eff) <= 2 && eff[0] >= 'a' && eff[0] <= 'z' {
			continue
		}
		// Skip ghost effects — they're invisible to packages and don't need ceiling declaration
		if IsGhostEffect(eff) {
			continue
		}
		if !allowed[eff] {
			violations = append(violations, eff)
		}
	}

	if len(violations) > 0 {
		return fmt.Errorf("effect ceiling violation in package %s: effects %v not in max %v\nAdd missing effects to [effects].max in ailang.toml",
			pkgName, violations, maxEffects)
	}
	return nil
}

// LockedPackageDirs maps every package in the lock file to the directory its
// modules load from, using the same resolution as ResolveImport. Runtime
// lookups that must agree with the compiled program (std/package.assetPath,
// #1772) read it instead of guessing a version from the registry cache.
// Packages whose directory cannot be resolved are left out.
func (pl *PackageLoader) LockedPackageDirs() map[string]string {
	dirs := make(map[string]string, len(pl.lockFile.Packages))
	for i := range pl.lockFile.Packages {
		locked := &pl.lockFile.Packages[i]
		if dir, err := pl.packageDir(locked); err == nil {
			dirs[locked.Name] = dir
		}
	}
	return dirs
}

// checkpointDir serves a checkpoint-resolved dependency from its store
// directory, after verifying it hashes to the locked digest. It never falls
// back to the live directory: a missing checkpoint is MOD019, a corrupt one
// MOD020 (M-PKG-PARALLEL-AGENTS C2).
func (pl *PackageLoader) checkpointDir(locked *LockedPackage) (string, error) {
	dir := locked.CheckpointDir
	if pl.verified[dir] {
		return dir, nil
	}
	if _, err := VerifyCheckpoint(dir, locked.CheckpointDigest); err != nil {
		return "", fmt.Errorf("dependency %s: %w", locked.Name, err)
	}
	if pl.verified == nil {
		pl.verified = make(map[string]bool)
	}
	pl.verified[dir] = true
	return dir, nil
}
