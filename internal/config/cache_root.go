package config

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
)

// ErrNoCacheRoot is returned when nothing names a cache directory. There is no
// fallback to the project or the working directory: the compile cache holds
// executable code, and a project may come from anywhere (M-STARTUP-TIME 2a).
var ErrNoCacheRoot = errors.New("no cache directory: neither AILANG_CACHE_DIR, nor an absolute XDG_CACHE_HOME, nor a home directory is set")

// CacheRoot is the directory that holds AILANG's caches (compiled modules under
// compile/, prompts under prompts/). explicit reports that AILANG_CACHE_DIR
// chose it. A relative AILANG_CACHE_DIR is an error: it would name a different
// directory inside every project.
func CacheRoot() (dir string, explicit bool, err error) {
	if dir := CacheDir(); dir != "" {
		if !filepath.IsAbs(dir) {
			return "", true, fmt.Errorf("%s=%q is not an absolute path", EnvCacheDir, dir)
		}
		return filepath.Clean(dir), true, nil
	}
	dir, err = UserCacheRoot()
	return dir, false, err
}

// UserCacheRoot is CacheRoot without the AILANG_CACHE_DIR override: the user's
// own cache directory, $XDG_CACHE_HOME/ailang or ~/.cache/ailang. The XDG
// specification says to ignore a relative XDG_CACHE_HOME.
func UserCacheRoot() (string, error) {
	if xdg := XDGCacheHome(); filepath.IsAbs(xdg) {
		return filepath.Join(xdg, "ailang"), nil
	}
	home, err := os.UserHomeDir()
	if err != nil || !filepath.IsAbs(home) {
		return "", ErrNoCacheRoot
	}
	return filepath.Join(home, ".cache", "ailang"), nil
}
