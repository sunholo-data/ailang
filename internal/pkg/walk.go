package pkg

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
)

// SkipVanished wraps a filepath.WalkFunc so that an entry removed between the
// directory read and its lstat is skipped instead of aborting the walk.
//
// filepath.Walk lists a directory and then lstats every name; a file deleted in
// between reaches the callback as an ErrNotExist error. In a checkout shared by
// several agents that is the normal case, not an anomaly: an agent (or an
// editor) writes a package's source by temp file + rename, and a dependent's
// `ailang lock` hashing that package catches the temp file mid-rename.
// Measured in the M-PKG-PARALLEL-AGENTS shared-checkout spike (2026-12-05):
// 6 `ailang lock` failures in 10 minutes, all
// "failed to hash spike/core: failed to walk directory: lstat …/.lib.tmp:
// no such file or directory". A vanished entry is not content at the moment
// the walk observes the directory, so skipping it is exact, not lenient.
//
// The root vanishing is still an error (there is no package to walk), and so
// is every other error, such as a permission failure.
func SkipVanished(root string, fn filepath.WalkFunc) filepath.WalkFunc {
	return func(path string, info os.FileInfo, err error) error {
		if err != nil && errors.Is(err, fs.ErrNotExist) && filepath.Clean(path) != filepath.Clean(root) {
			return nil
		}
		return fn(path, info, err)
	}
}
