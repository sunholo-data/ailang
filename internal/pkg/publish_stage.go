package pkg

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"

	"github.com/BurntSushi/toml"
	"github.com/sunholo-data/ailang/internal/config"
	"github.com/sunholo-data/ailang/internal/strutil"
)

// publishedSmokeResolveError marks a failure from ResolveLockFrom while staging
// published smoke dependencies so RunSmokeInTempDir can distinguish an
// unpublished local path dep from manifest/lock/rewrite validation errors.
type publishedSmokeResolveError struct {
	err error
}

func (e *publishedSmokeResolveError) Error() string {
	return fmt.Sprintf("resolve published smoke dependencies: %v", e.err)
}

func (e *publishedSmokeResolveError) Unwrap() error { return e.err }

// canonicalizeDir resolves symlinks (e.g., macOS /var -> /private/var) so
// relative lock paths computed during staging match the canonicalized rootDir
// observed by the child process via os.Getwd(). Falls back to filepath.Abs when
// the path does not yet exist or cannot be symlink-resolved.
func canonicalizeDir(dir string) string {
	if resolved, err := filepath.EvalSymlinks(dir); err == nil {
		if abs, absErr := filepath.Abs(resolved); absErr == nil {
			return abs
		}
		return resolved
	}
	if abs, err := filepath.Abs(dir); err == nil {
		return abs
	}
	return dir
}

// stageSmokePackage prepares an isolated smoke workspace. Published bytes are
// always preferred (and AILANG_PACKAGE_ROOT remains strictly fail-closed); when
// no operator package root is configured and a package with local path deps
// fails to fetch an unpublished version from the registry, it falls back to
// staging those local path deps (including transitive path deps) from disk.
func stageSmokePackage(sourceDir, stageDir string) error {
	sourceDir = canonicalizeDir(sourceDir)
	stageDir = canonicalizeDir(stageDir)
	err := stagePublishedPackage(sourceDir, stageDir)
	if err == nil {
		return nil
	}
	if !shouldFallbackToLocalSmoke(sourceDir, err) {
		return err
	}
	if localErr := stageLocalPathDeps(sourceDir, stageDir); localErr != nil {
		return localErr
	}
	return nil
}

// stagePublishedPackage regenerates the smoke execution lock. Previous metadata
// is only an input to the existing confined-git carry-forward, never a copied
// path lock used by the child. Resolver I/O retains its authority chokepoints.
func stagePublishedPackage(sourceDir, stageDir string) error {
	sourceDir = canonicalizeDir(sourceDir)
	stageDir = canonicalizeDir(stageDir)
	if err := copyPackageContents(sourceDir, stageDir); err != nil {
		return fmt.Errorf("copy package: %w", err)
	}
	previous, err := LoadLockFile(stageDir)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("read previous smoke lock: %w", err)
	}
	if _, err := RewritePathDeps(stageDir, sourceDir); err != nil {
		return fmt.Errorf("rewrite smoke manifest: %w", err)
	}
	if err := os.Remove(filepath.Join(stageDir, LockFileName)); err != nil && !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("remove copied smoke lock: %w", err)
	}
	manifest, err := LoadManifest(stageDir)
	if err != nil {
		return err
	}
	lock, err := ResolveLockFrom(manifest, stageDir, "ailang publish smoke stage", previous)
	if err != nil {
		return &publishedSmokeResolveError{err: err}
	}
	if err := lock.Save(stageDir); err != nil {
		return fmt.Errorf("save published smoke lock: %w", err)
	}
	return nil
}

func shouldFallbackToLocalSmoke(sourceDir string, err error) bool {
	if config.PackageRoot() != "" {
		return false
	}
	var resolveErr *publishedSmokeResolveError
	if !errors.As(err, &resolveErr) || resolveErr.err == nil {
		return false
	}
	if IsConfinedError(resolveErr.err) {
		return false
	}
	var vcErr *VersionConflictError
	if errors.As(resolveErr.err, &vcErr) {
		return false
	}
	msg := resolveErr.err.Error()
	isRegistryLookupFailure := strings.Contains(msg, "from registry:") ||
		strings.Contains(msg, "not found in registry") ||
		strings.Contains(msg, "fetch registry index")
	if !isRegistryLookupFailure {
		return false
	}
	manifest, loadErr := LoadManifest(sourceDir)
	if loadErr != nil {
		return false
	}
	for _, dep := range manifest.Dependencies {
		if dep.Path != "" {
			return true
		}
	}
	return false
}

// stageLocalPathDeps stages a package whose local path dependencies are not
// published in the registry by rewriting relative path deps in the staged
// ailang.toml to absolute local paths and regenerating ailang.lock from disk.
// Transitive path deps inside those dependencies are resolved relative to each
// dependency's own directory by ResolveLockFrom.
func stageLocalPathDeps(sourceDir, stageDir string) error {
	sourceDir = canonicalizeDir(sourceDir)
	stageDir = canonicalizeDir(stageDir)
	if err := clearDirContents(stageDir); err != nil {
		return fmt.Errorf("clear smoke stage: %w", err)
	}
	if err := copyPackageContents(sourceDir, stageDir); err != nil {
		return fmt.Errorf("copy package: %w", err)
	}
	previous, err := LoadLockFile(stageDir)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("read previous smoke lock: %w", err)
	}
	if err := rewriteLocalPathDepsToAbs(stageDir, sourceDir); err != nil {
		return fmt.Errorf("rewrite local smoke manifest: %w", err)
	}
	if err := os.Remove(filepath.Join(stageDir, LockFileName)); err != nil && !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("remove copied smoke lock: %w", err)
	}
	manifest, err := LoadManifest(stageDir)
	if err != nil {
		return err
	}
	lock, err := ResolveLockFrom(manifest, stageDir, "ailang pkg quality local smoke stage", previous)
	if err != nil {
		return fmt.Errorf("resolve local smoke dependencies: %w", err)
	}
	if err := lock.Save(stageDir); err != nil {
		return fmt.Errorf("save local smoke lock: %w", err)
	}
	return nil
}

func clearDirContents(dir string) error {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return err
	}
	for _, entry := range entries {
		if err := os.RemoveAll(filepath.Join(dir, entry.Name())); err != nil {
			return err
		}
	}
	return nil
}

// rewriteLocalPathDepsToAbs rewrites relative `{ path = "..." }` dependencies
// in targetDir/ailang.toml to absolute paths resolved from resolveFromDir,
// preserving any accompanying options (such as resolve = "live"|"checkpoint").
func rewriteLocalPathDepsToAbs(targetDir, resolveFromDir string) error {
	resolveFromDir = canonicalizeDir(resolveFromDir)
	manifest, err := LoadManifest(targetDir)
	if err != nil {
		return err
	}
	manifestPath := filepath.Join(targetDir, ManifestFile)
	data, err := os.ReadFile(manifestPath)
	if err != nil {
		return err
	}
	content := string(data)
	rewrote := false
	for _, name := range strutil.SortedKeys(manifest.Dependencies) {
		dep := manifest.Dependencies[name]
		if dep.Path == "" || filepath.IsAbs(dep.Path) {
			continue
		}
		absDep, err := filepath.Abs(filepath.Join(resolveFromDir, dep.Path))
		if err != nil {
			return fmt.Errorf("cannot resolve local path dependency %s (%s): %w", name, dep.Path, err)
		}
		absDep = canonicalizeDir(absDep)
		absQuoted := strconv.Quote(filepath.ToSlash(absDep))
		pattern := fmt.Sprintf(`("%s"\s*=\s*\{[^}]*\bpath\s*=\s*)"%s"`, regexp.QuoteMeta(name), regexp.QuoteMeta(dep.Path))
		re, err := regexp.Compile(pattern)
		if err != nil {
			return fmt.Errorf("bad rewrite pattern for %s: %w", name, err)
		}
		if !re.MatchString(content) {
			return fmt.Errorf("cannot rewrite local path dependency %s in %s: unsupported manifest spelling", name, manifestPath)
		}
		content = re.ReplaceAllStringFunc(content, func(match string) string {
			sub := re.FindStringSubmatchIndex(match)
			if len(sub) < 4 {
				return match
			}
			return match[sub[2]:sub[3]] + absQuoted
		})
		rewrote = true
	}
	if !rewrote {
		return nil
	}
	var candidate PackageManifest
	if err := toml.Unmarshal([]byte(content), &candidate); err != nil {
		return fmt.Errorf("invalid rewritten manifest: %w", err)
	}
	for name, dep := range candidate.Dependencies {
		if dep.Path != "" && !filepath.IsAbs(dep.Path) {
			return fmt.Errorf("local path dependency %s was not rewritten to an absolute path in %s", name, manifestPath)
		}
	}
	if err := candidate.Validate(); err != nil {
		return fmt.Errorf("invalid rewritten manifest: %w", err)
	}
	return os.WriteFile(manifestPath, []byte(content), 0644)
}
