package main

import (
	"fmt"
	"io"

	"github.com/sunholo-data/ailang/internal/pkg"
)

// reportCheckpointRefresh is `ailang lock --refresh-checkpoints --dry-run`:
// per checkpoint dependency, what moving from the locked checkpoint to HEAD
// would change. It writes nothing; agents poll it at their own cadence
// (checkpoints send no messages).
func reportCheckpointRefresh(w io.Writer, prev *pkg.LockFile, resolved []pkg.ResolvedPackage) error {
	n := 0
	for _, r := range resolved {
		if r.CheckpointDigest == "" {
			continue
		}
		n++
		var old *pkg.LockedPackage
		if prev != nil {
			if e, ok := prev.FindPackage(r.Name); ok && e.IsCheckpoint() {
				old = e
			}
		}
		switch {
		case old == nil:
			fmt.Fprintf(w, "%s %s: not yet checkpoint-locked → %s\n", cyan("+"), r.Name, shortDigest(r.CheckpointDigest))
			continue
		case old.CheckpointDigest == r.CheckpointDigest:
			fmt.Fprintf(w, "%s %s: up to date (%s)\n", green("="), r.Name, shortDigest(r.CheckpointDigest))
			continue
		}
		oldMeta, err := pkg.VerifyCheckpoint(old.CheckpointDir, old.CheckpointDigest)
		if err != nil {
			return err
		}
		newMeta, err := pkg.VerifyCheckpoint(r.CheckpointDir, r.CheckpointDigest)
		if err != nil {
			return err
		}
		class, added, removed, depsDiff := classifyCheckpointChange(oldMeta, newMeta)
		note := ""
		if depsDiff {
			note = ", deps changed"
		}
		fmt.Fprintf(w, "%s %s: %s → %s  class %s%s\n", yellow("→"), r.Name, shortDigest(old.CheckpointDigest), shortDigest(r.CheckpointDigest), class, note)
		for _, s := range added {
			fmt.Fprintf(w, "    + %s\n", s)
		}
		for _, s := range removed {
			fmt.Fprintf(w, "    - %s\n", s)
		}
	}
	if n == 0 {
		fmt.Fprintln(w, "no resolve = \"checkpoint\" dependencies")
	}
	fmt.Fprintln(w, "(dry run: ailang.lock not written)")
	return nil
}
