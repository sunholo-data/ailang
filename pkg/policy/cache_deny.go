package policy

import (
	"path/filepath"
	"strings"

	"github.com/sunholo-data/ailang/internal/config"
)

// The compile cache holds executable code that every later run of this user
// trusts, so a confined program must not be able to write it, whatever its
// sandbox contains (M-STARTUP-TIME phase 2a). A sandbox that is a home
// directory contains ~/.cache.

// compileCacheDenyWrite returns the fs_deny_write patterns that protect the
// compile caches which lie inside root: the user's own, which other runs use,
// and the one AILANG_CACHE_DIR names.
func compileCacheDenyWrite(root string) []string {
	var dirs []string
	if dir, err := config.UserCacheRoot(); err == nil {
		dirs = append(dirs, dir)
	}
	if dir, explicit, err := config.CacheRoot(); err == nil && explicit {
		dirs = append(dirs, dir)
	}
	var out []string
	for _, dir := range dirs {
		dir = filepath.Join(dir, "compile")
		if rel, ok := RelInSandbox(root, dir); ok {
			out = append(out, escapeGlob(filepath.ToSlash(rel))+"/**")
		} else if _, ok := RelInSandbox(dir, root); ok {
			out = append(out, "**") // the sandbox lies inside the cache
		}
	}
	return out
}

// RelInSandbox returns path relative to root when it lies in root, with the
// symbolic links of both resolved. Parts of path that do not exist yet are
// kept as written below the nearest part that does, so a missing leaf under a
// link cannot hide where it leads.
func RelInSandbox(root, path string) (string, bool) {
	if root == "" {
		return "", false
	}
	rel, err := filepath.Rel(resolveExisting(root), resolveExisting(path))
	if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return "", false
	}
	return rel, true
}

func resolveExisting(path string) string {
	abs, err := filepath.Abs(path)
	if err != nil {
		return filepath.Clean(path)
	}
	ancestor, missing := abs, ""
	for {
		if real, err := filepath.EvalSymlinks(ancestor); err == nil {
			return filepath.Join(real, missing)
		}
		parent := filepath.Dir(ancestor)
		if parent == ancestor {
			return abs
		}
		missing = filepath.Join(filepath.Base(ancestor), missing)
		ancestor = parent
	}
}

// escapeGlob quotes the characters that path.Match gives a meaning.
func escapeGlob(s string) string {
	return strings.NewReplacer(`\`, `\\`, `*`, `\*`, `?`, `\?`, `[`, `\[`).Replace(s)
}
