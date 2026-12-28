package pkg

import (
	"fmt"
	"os"
	"path/filepath"

	"github.com/sunholo-data/ailang/internal/config"
)

// registry_fetch.go is the ONE path by which a registry package reaches the
// local cache, and the ONE answer to "where does this locked registry package
// live". Before it, a lock pinning a version this machine had never fetched
// failed every check/run/test with a raw lstat, and the hint (`ailang
// install`) rewrote ailang.toml. Resolution (`ailang lock`) and the compile
// gate now share the fetch, and the loader and the content-hash check share
// the location, so the directory that is verified is the directory that is
// compiled.

// lockedRegistryDir is the directory a locked registry package loads from,
// read-only: the AILANG_PACKAGE_ROOT layout exclusively when that is set,
// else the HOME cache, else (old lock files) the recorded Path. A package
// that is not present is a named error, never a filesystem error.
func lockedRegistryDir(locked *LockedPackage) (string, error) {
	dir, err := PackageDir(locked.Name, locked.Version)
	if err == nil && pathExists(dir) {
		return dir, nil
	}
	if config.PackageRoot() != "" {
		if err != nil {
			return "", fmt.Errorf("cannot resolve registry dependency %s: %w", locked.Name, err)
		}
		return "", fmt.Errorf("registry package %s@%s is not provisioned in AILANG_PACKAGE_ROOT at %s; ask the operator to provision it", locked.Name, locked.Version, dir)
	}
	// Old lock files recorded the absolute cache path; honoured while it exists.
	if locked.Path != "" && pathExists(locked.Path) {
		return locked.Path, nil
	}
	if err != nil {
		return "", fmt.Errorf("cannot resolve registry dependency %s: %w", locked.Name, err)
	}
	return "", &MissingRegistryPackageError{Name: locked.Name, Version: locked.Version, Dir: dir}
}

// MissingRegistryPackageError is a locked registry package absent from the
// cache. FetchMissingRegistryPackages is what clears it.
type MissingRegistryPackageError struct{ Name, Version, Dir string }

func (e *MissingRegistryPackageError) Error() string {
	return fmt.Sprintf("registry package %s@%s is pinned by %s but not in the cache at %s; 'ailang check', 'run' or 'test' of the package fetches the locked version", e.Name, e.Version, LockFileName, e.Dir)
}

// FetchMissingRegistryPackages downloads every registry package the lock pins
// that is not in the cache: exactly the locked version, verified against the
// lock's content_hash before it is placed. It never resolves, so it never
// picks a different version and never writes the lock. Every failure (offline,
// version absent from the registry, hash mismatch, confinement) is a
// *RegistryContentError naming the package@version and the cause.
//
// With AILANG_PACKAGE_ROOT set nothing is fetched (the root is operator
// provisioned and exclusive); under AILANG_AGENT_POLICY the registry client
// refuses, so a confined compile still reaches no network.
func (lf *LockFile) FetchMissingRegistryPackages() error {
	var client *RegistryClient
	for i := range lf.Packages {
		p := &lf.Packages[i]
		if p.Source != "registry" {
			continue
		}
		_, err := lockedRegistryDir(p)
		missing, ok := err.(*MissingRegistryPackageError)
		if !ok {
			continue // present, or an error the content-hash check reports
		}
		if client == nil {
			client = NewRegistryClient()
		}
		if err := fetchLockedRegistryPackage(client, p, missing.Dir); err != nil {
			return &RegistryContentError{err}
		}
	}
	return nil
}

func fetchLockedRegistryPackage(client *RegistryClient, p *LockedPackage, dir string) error {
	data, err := client.FetchPackage(p.Name, p.Version)
	if err != nil {
		if IsConfinedError(err) {
			return fmt.Errorf("registry package %s@%s is pinned by %s but not in the cache at %s: %w", p.Name, p.Version, LockFileName, dir, err)
		}
		return fmt.Errorf("registry package %s@%s is pinned by %s but not in the cache, and fetching it from %s failed: %w\nRetry with access to the registry, or provision the package in AILANG_PACKAGE_ROOT", p.Name, p.Version, LockFileName, client.BaseURL, err)
	}
	if err := placeRegistryPackage(data, dir, p.ContentHash); err != nil {
		return fmt.Errorf("registry package %s@%s from %s: %w", p.Name, p.Version, client.BaseURL, err)
	}
	// A notice on a download that worked, so an unreadable index is no error: a
	// removed version is stopped by its files being gone.
	_ = client.WarnIfWithdrawn(os.Stderr, p.Name, p.Version)
	return nil
}

// placeRegistryPackage extracts a downloaded tarball into the registry cache
// at dir. It extracts into a staging directory beside dir and renames it into
// place, so an interrupted fetch or a refused tarball never leaves a partial
// package that a later compile would trust. A non-empty wantHash (the lock's
// content_hash) must match the extracted content or nothing is placed.
func placeRegistryPackage(data []byte, dir, wantHash string) error {
	if _, err := EnsureRegistryCacheDir(); err != nil {
		return err
	}
	parent := filepath.Dir(dir)
	if err := os.MkdirAll(parent, 0755); err != nil {
		return fmt.Errorf("failed to create cache dir: %w", err)
	}
	staging, err := os.MkdirTemp(parent, "."+filepath.Base(dir)+".fetch-")
	if err != nil {
		return fmt.Errorf("failed to create staging dir: %w", err)
	}
	defer os.RemoveAll(staging) // no-op once renamed into place
	if err := ExtractTarball(data, staging); err != nil {
		return fmt.Errorf("failed to extract: %w", err)
	}
	if wantHash != "" {
		got, err := ContentHash(staging)
		if err != nil {
			return err
		}
		if got != wantHash {
			return fmt.Errorf("downloaded content does not match %s (locked content_hash: %s, downloaded: %s); it was not cached.\nThe registry copy differs from the one the lock was written against: re-run 'ailang lock' only if you trust the registry's current copy", LockFileName, wantHash, got)
		}
	}
	// A directory without a manifest is debris from an interrupted fetch by
	// an older ailang; replace it rather than compile it.
	if pathExists(dir) && !pathExists(filepath.Join(dir, ManifestFile)) {
		if err := os.RemoveAll(dir); err != nil {
			return fmt.Errorf("failed to remove incomplete cache dir %s: %w", dir, err)
		}
	}
	if err := os.Rename(staging, dir); err != nil {
		if pathExists(filepath.Join(dir, ManifestFile)) {
			return nil // a concurrent fetch placed it first; the hash check verifies it
		}
		return fmt.Errorf("failed to place package in cache: %w", err)
	}
	return nil
}

func pathExists(p string) bool {
	_, err := os.Stat(p)
	return err == nil
}
