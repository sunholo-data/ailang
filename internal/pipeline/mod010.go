// mod010 warning emission — extracted from pipeline_module.go to keep it under
// the 800-line AI-maintainability ceiling (CI file-size check). Pure process-level
// warning dedup; see M-DX-PI-HARNESS dogfooding findings.

package pipeline

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"

	"github.com/sunholo-data/ailang/internal/loader"
	"github.com/sunholo-data/ailang/internal/pkg"
)

// mod010WarnedOnce dedups relaxed-MOD010 warnings at process level: each named-test
// body runs its own pipeline cfg, so per-cfg dedup still warned once per test
// (observed 2026-08-28: 6 identical warnings for one module).
var mod010WarnedOnce = struct {
	sync.Mutex
	seen map[string]bool
}{seen: make(map[string]bool)}

// isTempModuleFile reports whether the module's source file lives in a temp
// directory (MOD010 auto-relax). It asks about the file path the module was
// read from, not modID: an absolute entry path's canonical ID has its leading
// "/" stripped, and loader.IsTempPath resolves that relative form against the
// cwd — so the same file auto-relaxed when run from /tmp and failed from a
// project directory (#574 part 3). A relative file path was opened relative
// to the cwd, so resolving it there is correct.
func isTempModuleFile(mod *loader.LoadedModule, modID string) bool {
	if mod.File != nil && mod.File.Path != "" {
		return loader.IsTempPath(mod.File.Path)
	}
	return loader.IsTempPath(modID)
}

func mod010Reason(isTempPath bool) string {
	if isTempPath {
		return "temp-path"
	}
	return "relaxed"
}

// warnMOD010Relaxed emits a warning for module path mismatch in relaxed mode.
// Deduplicated at process level per (declaredPath, canonicalPath) pair.
func warnMOD010Relaxed(declaredPath, canonicalPath, reason string) {
	mod010WarnedOnce.Lock()
	defer mod010WarnedOnce.Unlock()
	k := declaredPath + "\x00" + canonicalPath
	if mod010WarnedOnce.seen[k] {
		return
	}
	mod010WarnedOnce.seen[k] = true
	switch reason {
	case "temp-path":
		fmt.Fprintf(os.Stderr, "WARNING MOD010 (%s): module '%s' does not match canonical path '%s'\n  Auto-relaxed for temporary directory. For strict checking, move file outside temp directory.\n",
			reason, declaredPath, canonicalPath)
	case "relaxed":
		fmt.Fprintf(os.Stderr, "WARNING MOD010 (%s): module '%s' does not match canonical path '%s'\n  Running under --relax-modules; mismatch ignored. For strict checking, omit --relax-modules flag.\n",
			reason, declaredPath, canonicalPath)
	default:
		fmt.Fprintf(os.Stderr, "WARNING MOD010: module '%s' does not match canonical path '%s'\n",
			declaredPath, canonicalPath)
	}
}

// declaredModuleMatchesRoot reports whether an absolute or outside-cwd module
// path declares a module matching its path relative to the nearest upward
// ailang.toml, the nearest upward repository root (.git), or cwd.
//
// This allows `ailang check /abs/path/to/repo/examples/foo.ail` and
// `ailang inspect /abs/path/to/repo/examples/foo.ail` to pass when foo.ail
// declares `module examples/foo` (#2615), while still rejecting genuine
// mismatches (e.g. `module some/other_name`).
func declaredModuleMatchesRoot(declaredPath, modID, filePath string) bool {
	srcPath := filePath
	if srcPath == "" {
		srcPath = modID
	}
	if srcPath == "" {
		return false
	}
	isAbs := filepath.IsAbs(srcPath)
	isOutsideCwd := strings.HasPrefix(filepath.ToSlash(filepath.Clean(srcPath)), "../")
	if !isAbs && !isOutsideCwd {
		return false
	}
	absFile := canonicalFilePath(srcPath)
	startDir := filepath.Dir(absFile)
	var roots []string
	if dir := pkg.FindManifest(startDir); dir != "" {
		roots = append(roots, dir)
	}
	if dir := findGitRoot(startDir); dir != "" {
		roots = append(roots, dir)
	}
	if cwd, err := os.Getwd(); err == nil && cwd != "" {
		roots = append(roots, cwd)
	}
	for _, root := range roots {
		rel, err := filepath.Rel(canonicalFilePath(root), absFile)
		if err != nil || strings.HasPrefix(rel, "..") {
			continue
		}
		if strings.TrimSuffix(filepath.ToSlash(rel), ".ail") == declaredPath {
			return true
		}
	}
	return false
}

// findGitRoot walks up from dir looking for a .git directory or file (worktree).
// Returns the directory containing .git, or empty string if not found.
func findGitRoot(dir string) string {
	dir, _ = filepath.Abs(dir)
	for {
		if _, err := os.Stat(filepath.Join(dir, ".git")); err == nil {
			return dir
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return ""
		}
		dir = parent
	}
}
