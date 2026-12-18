package main

import (
	"encoding/json"
	"fmt"
	"io"

	"github.com/sunholo-data/ailang/internal/pkg"
)

// refreshEntry is one checkpoint dependency in a refresh dry run. Status is
// "new" (not yet checkpoint-locked), "current" (lock already names HEAD) or
// "change" (HEAD differs; Class, Added and Removed say how).
type refreshEntry struct {
	Name         string   `json:"name"`
	Status       string   `json:"status"`
	LockedDigest string   `json:"locked_digest,omitempty"`
	HeadDigest   string   `json:"head_digest"`
	Class        string   `json:"class,omitempty"`
	DepsChanged  bool     `json:"deps_changed,omitempty"`
	Added        []string `json:"added,omitempty"`
	Removed      []string `json:"removed,omitempty"`
}

// refreshReport is the --json document: written is always false (a dry run).
// RefreshError is set when the refresh itself would be refused now; the
// entries then cover the direct checkpoint dependencies, each HEAD compared
// with what the lock names.
type refreshReport struct {
	Dependencies []refreshEntry `json:"dependencies"`
	RefreshError string         `json:"refresh_error,omitempty"`
	Written      bool           `json:"written"`
}

// checkpointRefreshEntries computes, per checkpoint dependency, what moving
// from the locked checkpoint to HEAD would change. It writes nothing.
func checkpointRefreshEntries(prev *pkg.LockFile, resolved []pkg.ResolvedPackage) ([]refreshEntry, error) {
	entries := []refreshEntry{}
	for _, r := range resolved {
		if r.CheckpointDigest == "" {
			continue
		}
		var old *pkg.LockedPackage
		if prev != nil {
			if e, ok := prev.FindPackage(r.Name); ok && e.IsCheckpoint() {
				old = e
			}
		}
		switch {
		case old == nil:
			entries = append(entries, refreshEntry{Name: r.Name, Status: "new", HeadDigest: r.CheckpointDigest})
			continue
		case old.CheckpointDigest == r.CheckpointDigest:
			entries = append(entries, refreshEntry{Name: r.Name, Status: "current", LockedDigest: old.CheckpointDigest, HeadDigest: r.CheckpointDigest})
			continue
		}
		oldMeta, err := pkg.VerifyCheckpoint(old.CheckpointDir, old.CheckpointDigest)
		if err != nil {
			return nil, err
		}
		newMeta, err := pkg.VerifyCheckpoint(r.CheckpointDir, r.CheckpointDigest)
		if err != nil {
			return nil, err
		}
		class, added, removed, depsDiff := classifyCheckpointChange(oldMeta, newMeta)
		entries = append(entries, refreshEntry{
			Name: r.Name, Status: "change", LockedDigest: old.CheckpointDigest, HeadDigest: r.CheckpointDigest,
			Class: class, DepsChanged: depsDiff, Added: added, Removed: removed,
		})
	}
	return entries, nil
}

// reportCheckpointRefresh is `ailang lock --refresh-checkpoints --dry-run`.
// Agents poll it at their own cadence (checkpoints send no messages); a
// harness passes --json to read the class without parsing prose.
// refreshErr, when non-nil, is why the full refresh would be refused; resolved
// then holds only the direct dependencies' HEADs (pkg.CheckpointHeads).
func reportCheckpointRefresh(w io.Writer, prev *pkg.LockFile, resolved []pkg.ResolvedPackage, refreshErr error, asJSON bool) error {
	entries, err := checkpointRefreshEntries(prev, resolved)
	if err != nil {
		return err
	}
	if asJSON {
		rep := refreshReport{Dependencies: entries, Written: false}
		if refreshErr != nil {
			rep.RefreshError = refreshErr.Error()
		}
		enc := json.NewEncoder(w)
		enc.SetIndent("", "  ")
		return enc.Encode(rep)
	}
	for _, e := range entries {
		switch e.Status {
		case "new":
			fmt.Fprintf(w, "%s %s: not yet checkpoint-locked → %s\n", cyan("+"), e.Name, shortDigest(e.HeadDigest))
		case "current":
			fmt.Fprintf(w, "%s %s: up to date (%s)\n", green("="), e.Name, shortDigest(e.HeadDigest))
		default:
			note := ""
			if e.DepsChanged {
				note = ", deps changed"
			}
			fmt.Fprintf(w, "%s %s: %s → %s  class %s%s\n", yellow("→"), e.Name, shortDigest(e.LockedDigest), shortDigest(e.HeadDigest), e.Class, note)
			for _, s := range e.Added {
				fmt.Fprintf(w, "    + %s\n", s)
			}
			for _, s := range e.Removed {
				fmt.Fprintf(w, "    - %s\n", s)
			}
		}
	}
	if len(entries) == 0 {
		fmt.Fprintln(w, "no resolve = \"checkpoint\" dependencies")
	}
	if refreshErr != nil {
		fmt.Fprintf(w, "%s the refresh would be refused now (classes above compare each direct dependency's HEAD with the lock): %v\n", red("!"), refreshErr)
	}
	fmt.Fprintln(w, "(dry run: ailang.lock not written)")
	return nil
}
