package pkg

import (
	"errors"
	"fmt"
	"sort"
)

// Publishing a package whose path dependencies resolve to checkpoints
// (M-PKG-PARALLEL-AGENTS C2, V34). A plain path dependency is pinned to its
// local manifest version, as before. A checkpoint dependency was built and
// tested against one checkpoint's bytes, so publish pins the registry version
// with exactly those bytes: the LOWEST version whose recorded content hash
// equals the checkpoint's (equal bytes make the lowest choice deterministic).
// No match is PUB026, with no fallback to latest or to the local version.

// registryVersionSource is the slice of the registry client the pin needs.
type registryVersionSource interface {
	FetchIndex() (*RegistryIndex, error)
	FetchMetadata(name, version string) (*PackageMetadata, error)
}

// checkpointPinRegistry is the registry publish pins against (a test seam).
var checkpointPinRegistry = func() registryVersionSource { return NewRegistryClient() }

// PublishPinError is PUB026: no registry version holds the checkpoint's bytes.
type PublishPinError struct {
	Package     string
	ContentHash string
}

func (e *PublishPinError) Error() string {
	return fmt.Sprintf("PUB026: checkpointed dependency %s has no registry version with content %s; publish %s first", e.Package, e.ContentHash, e.Package)
}

// IsPUB026 reports whether err is (or wraps) a PUB026 refusal.
func IsPUB026(err error) bool {
	var pe *PublishPinError
	return errors.As(err, &pe)
}

// PinCheckpointDependencyVersion returns the lowest registry version of name
// whose content hash is contentHash. A registry lookup failure is returned as
// such and never as PUB026: "could not look" is not "nothing matches".
func PinCheckpointDependencyVersion(reg registryVersionSource, name, contentHash string) (string, error) {
	idx, err := reg.FetchIndex()
	if err != nil {
		return "", fmt.Errorf("registry lookup for checkpointed dependency %s failed: %w", name, err)
	}
	var versions []string
	for _, e := range idx.Packages {
		if e.Name == name {
			versions = append(versions, e.Versions...)
		}
	}
	if err := sortSemverAscending(versions); err != nil {
		return "", fmt.Errorf("registry versions of %s: %w", name, err)
	}
	for _, v := range versions {
		meta, err := reg.FetchMetadata(name, v)
		if err != nil {
			return "", fmt.Errorf("registry lookup for checkpointed dependency %s@%s failed: %w", name, v, err)
		}
		if meta.ContentHash == contentHash {
			return v, nil
		}
	}
	return "", &PublishPinError{Package: name, ContentHash: contentHash}
}

func sortSemverAscending(vs []string) error {
	var bad error
	sort.SliceStable(vs, func(i, j int) bool {
		c, err := compareSemver(vs[i], vs[j])
		if err != nil && bad == nil {
			bad = err
		}
		return c < 0
	})
	return bad
}

// checkpointDepVersion is the version publish writes for a checkpoint
// dependency of the package at sourceDir, from the content hash its lock
// records for that checkpoint.
func checkpointDepVersion(sourceDir, name string) (string, error) {
	lf, err := LoadLockFile(sourceDir)
	if err != nil {
		return "", fmt.Errorf("checkpointed dependency %s: %w; run `ailang lock` first", name, err)
	}
	e, ok := lf.FindPackage(name)
	if !ok || !e.IsCheckpoint() {
		return "", fmt.Errorf("checkpointed dependency %s is not checkpoint-locked in %s; run `ailang lock`", name, LockFileName)
	}
	return PinCheckpointDependencyVersion(checkpointPinRegistry(), name, e.ContentHash)
}
