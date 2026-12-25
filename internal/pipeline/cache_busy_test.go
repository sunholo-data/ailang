package pipeline

import (
	"errors"
	"path/filepath"
	"testing"
)

var errBusy = errors.New("Access is denied")

// Windows refuses access to an entry that another process is removing or
// replacing. A run waits for that and neither fails nor calls the entry damaged.
func TestCacheStore_WaitsForABusyEntry(t *testing.T) {
	cs := newArtifactTestStore(t)
	cs.busy = func(err error) bool { return errors.Is(err, errBusy) }
	open, rename, opens, renames := cs.artifactIO.open, cs.artifactIO.rename, 0, 0
	cs.artifactIO.rename = func(from, to string) error {
		if renames++; renames <= 5 {
			return errBusy
		}
		return rename(from, to)
	}
	mustStoreArtifacts(t, cs, "main", "key", testCachedModule("main", 1))
	cs.artifactIO.open = func(path string) (artifactReadFile, error) {
		if filepath.Base(path) == artifactCoreTIName {
			if opens++; opens <= 5 { // more often than a missing file is looked for
				return nil, errBusy
			}
		}
		return open(path)
	}
	cm, err := cs.LoadArtifacts("main", "key")
	if err != nil || cachedLiteral(t, cm) != 1 || cs.invalid["key"] {
		t.Fatalf("load: %v, invalid %v", err, cs.invalid)
	}
	if renames != 6 || opens != 6 {
		t.Fatalf("%d renames and %d opens, want 6 each", renames, opens)
	}
}

// A refusal that stays is a fault, and all modules of a run together wait for it
// no longer than maxBusyWaits.
func TestCacheStore_BusyForGood(t *testing.T) {
	cs := newArtifactTestStore(t)
	mustStoreArtifacts(t, cs, "main", "key", testCachedModule("main", 1))
	cs.busy = func(err error) bool { return errors.Is(err, errBusy) }
	opens := 0
	cs.artifactIO.open = func(string) (artifactReadFile, error) { opens++; return nil, errBusy }
	for range 3 {
		if _, err := cs.LoadArtifacts("main", "key"); !errors.Is(err, errBusy) {
			t.Fatalf("load: %v", err)
		}
	}
	if opens != maxBusyWaits+3 {
		t.Fatalf("%d opens, want %d", opens, maxBusyWaits+3)
	}
}
