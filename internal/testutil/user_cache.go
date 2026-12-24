package testutil

import "os"

// IsolateUserCache points the user's cache directory at a temporary one for a
// whole test binary and returns the function that removes it. Call it from
// TestMain: every test build has cache keys of its own, so compiles would
// otherwise fill the developer's ~/.cache/ailang with entries nobody reads.
// (The names are spelled out because internal/config's own tests import this.)
func IsolateUserCache() (remove func()) {
	dir, err := os.MkdirTemp("", "ailang-test-cache-")
	if err != nil {
		panic(err)
	}
	if err := os.Setenv("XDG_CACHE_HOME", dir); err != nil {
		panic(err)
	}
	return func() { _ = os.RemoveAll(dir) }
}
