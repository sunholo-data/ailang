package pipeline

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

// storedEntry is one module in a cache directory, as its stamp describes it.
type storedEntry struct {
	artifactStamp
	dir string
}

func (e storedEntry) ifaceDigest() string { return e.SHA256[artifactIfaceName] }

// userCache gives the test an empty cache of its own in the user's default
// place (AILANG_CACHE_DIR unset) and returns its root.
func userCache(t *testing.T) string {
	t.Helper()
	xdg := t.TempDir()
	t.Setenv("AILANG_NO_CACHE", "")
	t.Setenv("AILANG_CACHE_DIR", "")
	t.Setenv("XDG_CACHE_HOME", xdg)
	return filepath.Join(xdg, "ailang")
}

// storedModules lists the entries of module below a cache root, oldest key
// first by name; every variant of a module is an entry of its own.
func storedModules(t *testing.T, root, module string) []storedEntry {
	t.Helper()
	stamps, err := filepath.Glob(filepath.Join(root, "compile", "v*", "[0-9a-z]*", artifactStampName))
	if err != nil {
		t.Fatal(err)
	}
	var out []storedEntry
	for _, path := range stamps {
		if stamp := readArtifactStamp(t, path); module == "" || stamp.ModuleID == module {
			out = append(out, storedEntry{stamp, filepath.Dir(path)})
		}
	}
	return out
}

// storedModule returns the only entry of module.
func storedModule(t *testing.T, root, module string) storedEntry {
	t.Helper()
	entries := storedModules(t, root, module)
	if len(entries) != 1 {
		t.Fatalf("the cache %s holds %d entries of %s, want 1", root, len(entries), module)
	}
	return entries[0]
}

// newStoredModule returns the entry of module that is not in before.
func newStoredModule(t *testing.T, root, module string, before ...storedEntry) storedEntry {
	t.Helper()
	var fresh []storedEntry
next:
	for _, entry := range storedModules(t, root, module) {
		for _, old := range before {
			if old.CacheKey == entry.CacheKey {
				continue next
			}
		}
		fresh = append(fresh, entry)
	}
	if len(fresh) != 1 {
		t.Fatalf("the cache %s holds %d new entries of %s, want 1", root, len(fresh), module)
	}
	return fresh[0]
}

// isStoredFile reports whether path is the named file in a published entry of
// module: for the seams that watch which entries a run opens.
func isStoredFile(t *testing.T, path, module, name string) bool {
	t.Helper()
	if name != "" && filepath.Base(path) != name {
		return false
	}
	stamp := filepath.Join(filepath.Dir(path), artifactStampName)
	if _, err := os.Stat(stamp); err != nil {
		return false
	}
	return readArtifactStamp(t, stamp).ModuleID == module
}

// testKeyInputs are the key inputs of a module without imports, compiled with
// the default settings from a relative path (moduleKeyInputs spelled out).
func testKeyInputs(module, path string) map[string]string {
	return map[string]string{
		"$module":     `"` + module + `"`,
		"$path":       `"` + path + `"`,
		"$shown-path": `"` + path + `"`,
		"$imports":    "[]",
		"$platform":   runtime.GOOS + "/" + runtime.GOARCH,
	}
}
