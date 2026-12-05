package pkg

import (
	"bytes"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// Package ownership (M-PKG-PARALLEL-AGENTS C3). A file belongs to the package
// of its nearest enclosing ailang.toml: a package owns the files under its
// directory minus every nested package root, so the root package of a
// workspace does not own packages/<child>/. Leases, the PreToolUse hook
// template and `ailang pkg commit` all use this one rule.

// OwningPackage returns the directory of the nearest ailang.toml enclosing
// path (a file or directory, which need not exist yet), symlinks resolved.
func OwningPackage(path string) (string, error) {
	abs, err := filepath.Abs(path)
	if err != nil {
		return "", err
	}
	dir := abs
	if st, sErr := os.Stat(dir); sErr != nil || !st.IsDir() {
		dir = filepath.Dir(dir)
	}
	for {
		if st, sErr := os.Stat(filepath.Join(dir, ManifestFile)); sErr == nil && !st.IsDir() {
			if real, rErr := filepath.EvalSymlinks(dir); rErr == nil {
				dir = real
			}
			return dir, nil
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return "", fmt.Errorf("%s is in no package: no %s in it or any parent directory", abs, ManifestFile)
		}
		dir = parent
	}
}

// NestedPackageRoots returns every directory below pkgDir that holds its own
// ailang.toml (IsNestedPackageRoot), outermost only: a package nested in a
// nested package is already excluded with it. .git is never walked.
func NestedPackageRoots(pkgDir string) ([]string, error) {
	var out []string
	err := filepath.WalkDir(pkgDir, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			if errors.Is(err, fs.ErrNotExist) && path != pkgDir {
				return nil // vanished mid-walk: another agent's edit
			}
			return err
		}
		if !d.IsDir() {
			return nil
		}
		if d.Name() == ".git" {
			return filepath.SkipDir
		}
		if IsNestedPackageRoot(path, pkgDir) {
			out = append(out, path)
			return filepath.SkipDir
		}
		return nil
	})
	return out, err
}

// gitTopLevel is the symlink-resolved top level of the repo holding dir.
func gitTopLevel(dir string) (string, error) {
	cmd := gitCommand(dir, "rev-parse", "--show-toplevel")
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		return "", fmt.Errorf("%s is not in a git repository: %s", dir, strings.TrimSpace(stderr.String()))
	}
	top := strings.TrimSpace(string(out))
	if real, rErr := filepath.EvalSymlinks(top); rErr == nil {
		top = real
	}
	return top, nil
}

// CommitPathspecs is the `git commit --` pathspec that holds exactly what the
// package at pkgDir owns: the package directory, then one exclude per nested
// package root (design V36). Every spec carries :(top), so it means the same
// thing whatever directory git runs in; literal keeps a directory name with
// glob characters from matching anything else.
func CommitPathspecs(pkgDir string) ([]string, error) {
	abs, err := filepath.Abs(pkgDir)
	if err != nil {
		return nil, err
	}
	if real, rErr := filepath.EvalSymlinks(abs); rErr == nil {
		abs = real
	}
	top, err := gitTopLevel(abs)
	if err != nil {
		return nil, err
	}
	rel, err := topRelative(top, abs)
	if err != nil {
		return nil, err
	}
	specs := []string{":(top)"} // the package is the whole repo
	if rel != "." {
		specs = []string{":(top,literal)" + rel}
	}
	nested, err := NestedPackageRoots(abs)
	if err != nil {
		return nil, err
	}
	for _, n := range nested {
		nrel, err := topRelative(top, n)
		if err != nil {
			return nil, err
		}
		specs = append(specs, ":(top,exclude,literal)"+nrel)
	}
	return specs, nil
}

func topRelative(top, path string) (string, error) {
	rel, err := filepath.Rel(top, path)
	if err != nil {
		return "", err
	}
	rel = filepath.ToSlash(rel)
	if rel == ".." || strings.HasPrefix(rel, "../") {
		return "", fmt.Errorf("%s is outside the git repository at %s", path, top)
	}
	return rel, nil
}

// commitRetryWaits is the bounded backoff while another git process holds
// the index lock (agents sharing a checkout commit concurrently).
var commitRetryWaits = []time.Duration{
	50 * time.Millisecond, 100 * time.Millisecond, 200 * time.Millisecond,
	400 * time.Millisecond, 800 * time.Millisecond, 1600 * time.Millisecond,
}

// GitCommitPackage commits what the package at pkgDir owns and nothing else:
// `git commit -m message -- <CommitPathspecs>`. Other staged paths stay
// staged, and a nested package's staged and unstaged edits stay as they are.
// It retries while git reports another process's index.lock, and never
// removes that lock. It adds no branch, merge or push behaviour (D4).
// Returns git's combined output.
func GitCommitPackage(pkgDir, message string) ([]byte, error) {
	if strings.TrimSpace(message) == "" {
		return nil, errors.New("a commit message is required (-m)")
	}
	specs, err := CommitPathspecs(pkgDir)
	if err != nil {
		return nil, err
	}
	top, err := gitTopLevel(pkgDir)
	if err != nil {
		return nil, err
	}
	if underUserDir(top) {
		if err := Require(AuthHomeWrite, "committing a package under ~/.ailang", OperatorRemedy); err != nil {
			return nil, err
		}
	}
	args := append([]string{"commit", "-m", message, "--"}, specs...)
	for attempt := 0; ; attempt++ {
		var out bytes.Buffer
		cmd := gitCommand(top, args...)
		cmd.Stdout, cmd.Stderr = &out, &out
		runErr := cmd.Run()
		if runErr == nil {
			return out.Bytes(), nil
		}
		if !strings.Contains(out.String(), "index.lock") || attempt >= len(commitRetryWaits) {
			return out.Bytes(), fmt.Errorf("git commit failed: %v\n%s", runErr, strings.TrimSpace(out.String()))
		}
		time.Sleep(commitRetryWaits[attempt])
	}
}

// FindPackageDir finds the package named name in the checkout holding from:
// the git top level, or from itself outside git. Hidden directories and
// manifests that do not load are skipped; zero or several matches are errors.
func FindPackageDir(from, name string) (string, error) {
	root, err := filepath.Abs(from)
	if err != nil {
		return "", err
	}
	if top, gErr := gitTopLevel(root); gErr == nil {
		root = top
	}
	var found []string
	err = filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			if errors.Is(err, fs.ErrNotExist) && path != root {
				return nil
			}
			return err
		}
		if d.IsDir() {
			if path != root && (strings.HasPrefix(d.Name(), ".") || d.Name() == "node_modules") {
				return filepath.SkipDir
			}
			return nil
		}
		if d.Name() != ManifestFile {
			return nil
		}
		if m, mErr := LoadManifest(filepath.Dir(path)); mErr == nil && m.Package.Name == name {
			found = append(found, filepath.Dir(path))
		}
		return nil
	})
	if err != nil {
		return "", err
	}
	switch len(found) {
	case 0:
		return "", fmt.Errorf("no package named %s under %s (pass its directory instead)", name, root)
	case 1:
		return found[0], nil
	}
	return "", fmt.Errorf("%d packages are named %s under %s (%s); pass a directory instead", len(found), name, root, strings.Join(found, ", "))
}
