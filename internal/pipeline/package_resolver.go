package pipeline

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/sunholo-data/ailang/internal/loader"
	"github.com/sunholo-data/ailang/internal/pkg"
)

// packageContext is the package one pipeline run compiles: its manifest and
// the module_prefix of it and each dependency (package name → prefix). It
// rides on that run's Config. It used to be three package-level variables, so
// two compiles in one process (serve-api, the LSP, parallel tests) read each
// other's manifest and checked one package's [effects].max against another's
// (found by the nightly race job, 2026-12-09). nil means no ailang.toml.
type packageContext struct {
	manifest *pkg.PackageManifest
	prefixes map[string]string
}

func newPackageContext(manifest *pkg.PackageManifest) *packageContext {
	p := &packageContext{manifest: manifest, prefixes: map[string]string{}}
	if manifest.Package.ModulePrefix != "" {
		p.prefixes[manifest.Package.Name] = manifest.Package.ModulePrefix
	}
	return p
}

// name is the root package's name, "" outside a package.
func (p *packageContext) name() string {
	if p == nil || p.manifest == nil {
		return ""
	}
	return p.manifest.Package.Name
}

// effectsMax is the package's [effects].max; nil when none is declared.
func (p *packageContext) effectsMax() []string {
	if p == nil || p.manifest == nil {
		return nil
	}
	return p.manifest.Effects.Max
}

// ifcEgressForbid is the package's [ifc].egress_forbid; nil when none is declared.
func (p *packageContext) ifcEgressForbid() []string {
	if p == nil || p.manifest == nil || len(p.manifest.IFC.EgressForbid) == 0 {
		return nil
	}
	return append([]string(nil), p.manifest.IFC.EgressForbid...)
}

// prefixMap is module_prefix by package name; nil outside a package.
func (p *packageContext) prefixMap() map[string]string {
	if p == nil {
		return nil
	}
	return p.prefixes
}

// tryLoadPackageResolver attempts to set up a package resolver from
// ailang.toml + ailang.lock in the given directory, and returns the package
// context the run compiles under. Returns (nil, nil, nil) if no package
// manifest exists (backward compatible — bare projects work unchanged), and a
// context with a nil resolver when the manifest has no lock file yet.
func tryLoadPackageResolver(dir string) (loader.PackageResolver, *packageContext, error) {
	// Check if ailang.toml exists
	manifestDir := pkg.FindManifest(dir)
	if manifestDir == "" {
		return nil, nil, nil // No package manifest — use legacy module resolution
	}

	// Load manifest for effect ceiling checks
	manifest, err := pkg.LoadManifest(manifestDir)
	if err != nil {
		return nil, nil, fmt.Errorf("cannot load package manifest %s: %w", filepath.Join(manifestDir, pkg.ManifestFile), err)
	}
	pc := newPackageContext(manifest)

	// Load lock file
	lf, err := pkg.LoadLockFile(manifestDir)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil, pc, nil // Lock files are optional while authoring a package.
		}
		return nil, nil, fmt.Errorf("cannot load package lock file %s: %w", filepath.Join(manifestDir, pkg.LockFileName), err)
	}

	// A locked registry version this machine has never fetched (fresh
	// machine, CI, a sandbox) is fetched exactly as locked and verified
	// against its content_hash; anything else fails here, named.
	if err := lf.FetchMissingRegistryPackages(); err != nil {
		return nil, nil, err
	}

	// Validate content hashes — detect stale lock files
	if err := lf.ValidateContentHashesFrom(manifestDir); err != nil {
		var registryErr *pkg.RegistryContentError
		if errors.As(err, &registryErr) {
			return nil, nil, err
		}
		fmt.Fprintf(os.Stderr, "Warning: %v\n", err)
	}

	// Load module_prefix from dependency manifests
	pkgLoader := pkg.NewPackageLoader(lf, manifestDir)
	for depName := range manifest.Dependencies {
		if depManifest, err := loadDepManifest(pkgLoader, depName); err == nil {
			if depManifest.Package.ModulePrefix != "" {
				pc.prefixes[depName] = depManifest.Package.ModulePrefix
			}
		}
	}

	return pkgLoader, pc, nil
}

// loadDepManifest loads a dependency's manifest via the package loader.
func loadDepManifest(pkgLoader *pkg.PackageLoader, depName string) (*pkg.PackageManifest, error) {
	// Use the loader's internal manifest cache
	return pkgLoader.LoadManifestByName(depName)
}

// tryLoadSelfOnlyPackageResolver attempts to set up a self-only package
// resolver from ailang.toml alone (no ailang.lock). Returns nil if no
// manifest exists. This is the authoring fallback: a freshly-initialized
// package can resolve sibling imports before `ailang lock` has been run.
// External pkg/<other>/... imports under this resolver fail with a clear
// "run ailang lock" error rather than LDR001.
func tryLoadSelfOnlyPackageResolver(dir string) (loader.PackageResolver, *packageContext) {
	manifestDir := pkg.FindManifest(dir)
	if manifestDir == "" {
		return nil, nil
	}

	manifest, err := pkg.LoadManifest(manifestDir)
	if err != nil {
		return nil, nil
	}
	pc := newPackageContext(manifest)

	pkgLoader, err := pkg.NewSelfOnlyPackageLoader(manifestDir)
	if err != nil {
		return nil, pc
	}
	return pkgLoader, pc
}

// packageSearchDir decides where to look for ailang.toml/ailang.lock.
//
// The package manifest belongs to the SOURCE FILE, not to the process CWD.
// Anchoring the search at "." meant an installed AILANG CLI invoked from
// anywhere but its own project root could not resolve its own package imports
// — and the failure blamed a missing ailang.toml/ailang.lock that were sitting
// next to the source file (ailang#671). The named-test harness already passed
// PackageDir for exactly this reason; every other entry point (run, check,
// serve-api, the MCP server, embed) did not.
//
// FindManifest walks upward, so anchoring at the file's directory is a superset
// of the old behaviour for any file inside its own project. An explicit
// PackageDir always wins.
func packageSearchDir(explicitPackageDir, loaderBaseDir, entryFilename string) string {
	if explicitPackageDir != "" {
		return explicitPackageDir
	}
	if dir := entrySourceDir(entryFilename); dir != "" {
		return dir
	}
	return loaderBaseDir
}

// entrySourceDir returns the directory named by the entry source path, or ""
// when the name does not locate a directory at all — a bare "service.ail"
// (already relative to the CWD, so the existing base is correct) or a
// synthetic label such as "<embedded>". Returning "" leaves the caller on its
// previous CWD-anchored behaviour rather than inventing a directory from a
// name that never named one.
//
// This is deliberately a PURE path computation: it does not touch the
// filesystem. FindManifest is where filesystem truth belongs, and it already
// stats as it walks upward, so probing here would add a second source of
// truth and a filesystem read of user-supplied input on every compile for no
// decision this function actually needs.
func entrySourceDir(filename string) string {
	if filename == "" {
		return ""
	}
	if !strings.ContainsRune(filename, filepath.Separator) && !strings.ContainsRune(filename, '/') {
		// No directory component: "service.ail", "<embedded>", "_test.ail".
		return ""
	}
	return filepath.Dir(filename)
}

// packageResolverAbsentReason explains why no package resolver could be wired
// for dir. The two causes need different user actions, and conflating them is
// what made ailang#671 tell users to create files that already existed.
func packageResolverAbsentReason(dir string) string {
	if dir == "" {
		dir = "."
	}
	searched := dir
	if abs, err := filepath.Abs(dir); err == nil {
		searched = abs
	}
	if manifestDir := pkg.FindManifest(dir); manifestDir != "" {
		return fmt.Sprintf("the package manifest %s exists but could not be loaded as a package",
			filepath.Join(manifestDir, pkg.ManifestFile))
	}
	return fmt.Sprintf("no %s was found in %s or any parent directory; run 'ailang init package' there, or invoke ailang from inside the package",
		pkg.ManifestFile, searched)
}
