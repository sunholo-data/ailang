//go:build unix

package pipeline

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"testing"
)

func TestCacheOwnerRules(t *testing.T) {
	for _, tc := range []struct {
		owner, user int
		perm        fs.FileMode
		trusted     bool
	}{
		{501, 501, 0o700, true},
		{501, 501, 0o755, true},
		{0, 501, 0o755, true}, // filled by root in an image
		{0, 0, 0o700, true},
		{502, 501, 0o755, false},
		{501, 0, 0o700, false}, // sudo does not run code from a user's cache
		{501, 501, 0o775, false},
		{501, 501, 0o702, false},
		{0, 501, 0o1777, false},
	} {
		if got := untrustedOwnerOf(tc.owner, tc.user, tc.perm); (got == "") != tc.trusted {
			t.Errorf("owner %d, user %d, mode %04o: %q", tc.owner, tc.user, tc.perm, got)
		}
	}
	for _, tc := range []struct {
		owner, user int
		refused     bool
	}{{501, 0, true}, {0, 0, false}, {501, 501, false}, {0, 501, false}, {502, 501, false}} {
		if got := foreignToRootOf(tc.owner, tc.user); (got != "") != tc.refused {
			t.Errorf("directory of %d, user %d: %q", tc.owner, tc.user, got)
		}
	}
}

func TestCacheOwner_DirectoryOthersCanWrite(t *testing.T) {
	for _, level := range []string{"compile", filepath.Join("compile", cacheKeyVersion)} {
		root := t.TempDir()
		cs, err := openCacheStore(root, false)
		if err != nil {
			t.Fatal(err)
		}
		cs.Close()
		if err := os.Chmod(filepath.Join(root, level), 0o777); err != nil {
			t.Fatal(err)
		}
		var untrusted *untrustedCacheError
		if cs, err := openCacheStore(root, false); !errors.As(err, &untrusted) {
			cs.Close()
			t.Errorf("%s writable by everybody: %v", level, err)
		}
	}
}

func TestCacheOwner_FileOthersCanWrite(t *testing.T) {
	for _, name := range []string{artifactStampName, artifactCoreName} {
		cs := newArtifactTestStore(t)
		mustStoreArtifacts(t, cs, "main", "key", testCachedModule("main", 1))
		if err := os.Chmod(filepath.Join(cs.entryDir("key"), name), 0o666); err != nil {
			t.Fatal(err)
		}
		if _, err := cs.LoadArtifacts("main", "key"); err == nil || errors.Is(err, errCacheMiss) {
			t.Errorf("%s writable by everybody was used: %v", name, err)
		}
		mustStoreArtifacts(t, cs, "main", "key", testCachedModule("main", 2))
		if cm, err := cs.LoadArtifacts("main", "key"); err != nil || cachedLiteral(t, cm) != 2 {
			t.Errorf("the entry was not replaced: %v", err)
		}
	}
}

// Links do not lead out of the directory whose owner was checked.
func TestCacheOwner_Links(t *testing.T) {
	root, elsewhere := t.TempDir(), t.TempDir()
	good, err := openCacheStore(elsewhere, false)
	if err != nil {
		t.Fatal(err)
	}
	defer good.Close()
	mustStoreArtifacts(t, good, "main", "key", testCachedModule("main", 1))
	cs, err := openCacheStore(root, false)
	if err != nil {
		t.Fatal(err)
	}
	defer cs.Close()
	if err := os.Symlink(good.entryDir("key"), cs.entryDir("key")); err != nil {
		t.Fatal(err)
	}
	if _, err := cs.LoadArtifacts("main", "key"); err == nil {
		t.Error("an entry that is a link out of the cache was used")
	}
	mustRemove(t, cs.entryDir("key"))
	cs.Close()
	mustRemove(t, cs.dir)
	if err := os.Symlink(good.dir, cs.dir); err != nil {
		t.Fatal(err)
	}
	if again, err := openCacheStore(root, false); err == nil {
		again.Close()
		t.Error("a format directory that is a link was used")
	}
}

// The user's own cache is private; a named one can be read by other users, so
// that an image filled by root serves the user of the container.
func TestCacheOwner_Modes(t *testing.T) {
	for _, shared := range []bool{false, true} {
		cs, err := openCacheStore(filepath.Join(t.TempDir(), "root"), shared)
		if err != nil {
			t.Fatal(err)
		}
		mustStoreArtifacts(t, cs, "main", "key", testCachedModule("main", 1))
		cs.finishRun()
		cs.Close()
		err = filepath.WalkDir(cs.compileDir, func(path string, d fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			info, err := d.Info()
			if err != nil {
				return err
			}
			if others := info.Mode().Perm()&0o044 != 0; others != shared {
				t.Errorf("shared %v: %s has mode %04o", shared, path, info.Mode().Perm())
			}
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
	}
}
