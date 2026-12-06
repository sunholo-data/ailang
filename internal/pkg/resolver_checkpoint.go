package pkg

import (
	"fmt"
	"path/filepath"
	"sort"
)

// Checkpoint resolution for `ailang lock` (M-PKG-PARALLEL-AGENTS C2).
//
// A path dependency that resolves to a checkpoint is locked to one verified
// checkpoint: the one the previous lock already names (so `ailang lock` never
// silently advances a dependent), or the dependency's HEAD when there is none
// or when refreshing (`ailang lock --refresh-checkpoints`). Its transitive
// entries come from the checkpoint's own pinned lock, never from the live
// sibling's manifest, so an edit in progress anywhere below cannot leak in.

// checkpointResolution is a checkpoint dependency and its pinned closure, as
// flat lock entries.
type checkpointResolution struct {
	direct     ResolvedPackage
	transitive []ResolvedPackage
}

func resolveCheckpointDep(depName, depDir, rootDir string, prev *LockFile, refresh bool) (*checkpointResolution, error) {
	digest, dir, err := selectCheckpoint(depName, depDir, prev, refresh)
	if err != nil {
		return nil, err
	}
	meta, err := VerifyCheckpoint(dir, digest)
	if err != nil {
		return nil, fmt.Errorf("dependency %s: %w", depName, err)
	}
	snap, err := LoadManifest(dir)
	if err != nil {
		return nil, checkpointErr(CheckpointCorrupt, "checkpoint %s of %s has no loadable manifest: %v", digest, depName, err)
	}
	if snap.Package.Name != depName {
		return nil, fmt.Errorf("dependency name mismatch: declared %q but checkpoint %s is of %q", depName, digest, snap.Package.Name)
	}
	res := &checkpointResolution{direct: ResolvedPackage{
		Name:             depName,
		Version:          snap.Package.Version,
		AILANG:           snap.Package.AILANG,
		ContentHash:      meta.ContentHash,
		InterfaceHash:    InterfaceHash(snap),
		Source:           "path",
		Path:             portablePathDep(rootDir, depDir),
		Effects:          snap.Effects.Max,
		Exports:          snap.Exports.Modules,
		CheckpointDigest: digest,
		CheckpointDir:    dir,
	}}
	if len(meta.Closure) == 0 {
		return res, nil
	}
	inner, err := LoadLockFile(dir)
	if err != nil {
		return nil, checkpointErr(CheckpointCorrupt, "checkpoint %s of %s pins %d dependencies but its lock is unreadable: %v", digest, depName, len(meta.Closure), err)
	}
	if err := matchPins(inner, meta, depName); err != nil {
		return nil, err
	}
	for _, e := range inner.Packages {
		res.transitive = append(res.transitive, ResolvedPackage(e))
	}
	return res, nil
}

// selectCheckpoint picks the checkpoint a dependent locks to.
func selectCheckpoint(depName, depDir string, prev *LockFile, refresh bool) (digest, dir string, err error) {
	if !refresh && prev != nil {
		if e, ok := prev.FindPackage(depName); ok && e.IsCheckpoint() {
			return e.CheckpointDigest, e.CheckpointDir, nil
		}
	}
	store, err := StoreForPackage(depDir)
	if err != nil {
		return "", "", err
	}
	head, err := store.Head(depName)
	if err != nil {
		return "", "", err
	}
	if head == nil {
		return "", "", checkpointErr(CheckpointMissing, "%s resolves to a checkpoint but has none; run `ailang pkg checkpoint` in %s", depName, filepath.ToSlash(depDir))
	}
	return head.Digest, store.HeadDir(depName, head), nil
}

// matchPins checks that the snapshot's lock holds exactly the pinned closure
// the digest covers: the lock is not itself hashed, so it must agree with
// CHECKPOINT.json entry for entry.
func matchPins(inner *LockFile, meta *CheckpointMeta, depName string) error {
	if len(inner.Packages) != len(meta.Closure) {
		return checkpointErr(CheckpointCorrupt, "checkpoint %s of %s: its lock has %d entries, CHECKPOINT.json pins %d", meta.Digest, depName, len(inner.Packages), len(meta.Closure))
	}
	for _, pin := range meta.Closure {
		e, ok := inner.FindPackage(pin.Name)
		if !ok || e.Version != pin.Version || e.ContentHash != pin.ContentHash || e.CheckpointDigest != pin.CheckpointDigest || e.GitRev != pin.GitRev {
			return checkpointErr(CheckpointCorrupt, "checkpoint %s of %s: its lock disagrees with CHECKPOINT.json on %s", meta.Digest, depName, pin.Name)
		}
	}
	return nil
}

// sameLockedIdentity reports whether two flat entries for one name are the
// same pin. A clash is the flat-resolution conflict, never a silent pick.
func sameLockedIdentity(a, b ResolvedPackage) bool {
	return a.Version == b.Version && a.ContentHash == b.ContentHash && a.CheckpointDigest == b.CheckpointDigest && a.GitRev == b.GitRev
}

// CheckpointHeads returns, for each direct dependency of m that resolves to a
// checkpoint, the dependency's current HEAD checkpoint, without resolving the
// whole graph. `lock --refresh-checkpoints --dry-run` uses it when a full
// refresh would be refused (for example a diamond where one path's checkpoint
// still pins an older shared dependency), so the dry run can still say what
// each dependency's HEAD changes. A dependency with no checkpoint yet is an
// error (MOD019), as in resolution.
func CheckpointHeads(m *PackageManifest, rootDir string) ([]ResolvedPackage, error) {
	names := make([]string, 0, len(m.Dependencies))
	for n := range m.Dependencies {
		names = append(names, n)
	}
	sort.Strings(names)
	var out []ResolvedPackage
	for _, depName := range names {
		dep := m.Dependencies[depName]
		if dep.Path == "" || m.DependencyResolve(depName) != ResolveCheckpoint {
			continue
		}
		depDir := dep.Path
		if !filepath.IsAbs(depDir) {
			depDir = filepath.Join(rootDir, depDir)
		}
		depDir, err := filepath.Abs(depDir)
		if err != nil {
			return nil, fmt.Errorf("failed to resolve path for %s: %w", depName, err)
		}
		digest, dir, err := selectCheckpoint(depName, depDir, nil, true)
		if err != nil {
			return nil, err
		}
		out = append(out, ResolvedPackage{Name: depName, CheckpointDigest: digest, CheckpointDir: dir})
	}
	return out, nil
}
