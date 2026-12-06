package pkg

import (
	"fmt"
	"sort"
)

// CopyPublishableFiles copies the file set a checkpoint snapshots: the same
// set the publish validator stages (copyPackageContents/shouldStageFile), so
// a checkpoint never holds a file a publish would not.
func CopyPublishableFiles(srcDir, destDir string) error {
	return copyPackageContents(srcDir, destDir)
}

// PinCheckpointClosure pins every dependency of the package immutably, from
// the package's own lock (the closure its agent built and tested against):
// registry and git entries as locked, path entries to their locked checkpoint.
// It returns the closure for the digest and the lock the snapshot carries,
// whose checkpoint entries name the store directory, never the live path.
//
// A path entry that resolves live is MOD021: a transitive live edit could
// otherwise break a dependent already locked to this checkpoint. A manifest
// dependency missing from the lock, or declared checkpoint but locked live,
// means the lock is stale.
func PinCheckpointClosure(m *PackageManifest, lf *LockFile) ([]PinnedDependency, []LockedPackage, error) {
	if lf == nil {
		if len(m.Dependencies) == 0 {
			return []PinnedDependency{}, nil, nil
		}
		return nil, nil, fmt.Errorf("%s has dependencies but no %s; run `ailang lock` first", m.Package.Name, LockFileName)
	}
	names := make([]string, 0, len(m.Dependencies))
	for name := range m.Dependencies {
		names = append(names, name)
	}
	sort.Strings(names)
	for _, name := range names {
		if _, ok := lf.FindPackage(name); !ok {
			return nil, nil, fmt.Errorf("dependency %s is not in %s; run `ailang lock` first", name, LockFileName)
		}
	}

	pins := make([]PinnedDependency, 0, len(lf.Packages))
	entries := make([]LockedPackage, 0, len(lf.Packages))
	for _, p := range lf.Packages {
		pin := PinnedDependency{Name: p.Name, Version: p.Version, Source: p.Source, ContentHash: p.ContentHash}
		entry := p
		switch {
		case p.IsCheckpoint():
			pin.CheckpointDigest, pin.CheckpointDir = p.CheckpointDigest, p.CheckpointDir
			entry.Path = p.CheckpointDir
		case p.Source == "path":
			if m.DependencyResolve(p.Name) == ResolveCheckpoint {
				return nil, nil, checkpointErr(CheckpointLiveDep, "%s is declared resolve = %q but %s locks it live; run `ailang lock` (after `ailang pkg checkpoint` in %s)", p.Name, ResolveCheckpoint, LockFileName, p.Name)
			}
			return nil, nil, checkpointErr(CheckpointLiveDep, "path dependency %s resolves live (%s), and a checkpoint pins its whole closure. Fix: mark it resolve = %q in ailang.toml (or set [workspace-resolution] default = %q), run `ailang pkg checkpoint` in %s, then `ailang lock`", p.Name, p.Path, ResolveCheckpoint, ResolveCheckpoint, p.Name)
		case p.Source == "git":
			pin.GitURL, pin.GitRev = p.GitURL, p.GitRev
		}
		pins = append(pins, pin)
		entries = append(entries, entry)
	}
	return pins, entries, nil
}
