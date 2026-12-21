package main

import (
	"fmt"
	"path/filepath"
	"strings"
)

// resolvePackageDirFlag reconciles the canonical --package-dir <dir> flag
// with the legacy boolean --package [dir] mode on check and test.
// Returns (dir, isPackageMode, err).
func resolvePackageDirFlag(cmdName, packageDir string, packageBool, packageDirSet bool, paths []string) (string, bool, error) {
	if packageDirSet && packageDir == "" {
		return "", false, fmt.Errorf("--package-dir requires a non-empty directory path")
	}
	if packageDirSet && packageBool {
		if len(paths) > 1 {
			return "", false, fmt.Errorf("%s: --package-dir takes one package directory, got extra paths: %s", cmdName, strings.Join(paths, " "))
		}
		if len(paths) == 1 && filepath.Clean(paths[0]) != filepath.Clean(packageDir) {
			return "", false, fmt.Errorf("%s: --package-dir %q conflicts with positional path %q", cmdName, packageDir, paths[0])
		}
		return packageDir, true, nil
	}
	if packageDirSet {
		if len(paths) > 0 {
			return "", false, fmt.Errorf("%s: --package-dir %q cannot be combined with positional path(s): %s (pass the directory to --package-dir only)", cmdName, packageDir, strings.Join(paths, " "))
		}
		return packageDir, true, nil
	}
	if packageBool {
		if len(paths) > 1 {
			return "", false, fmt.Errorf("%s: --package takes one package directory, got %d paths: %s", cmdName, len(paths), strings.Join(paths, " "))
		}
		dir := "."
		if len(paths) == 1 {
			dir = paths[0]
		}
		return dir, true, nil
	}
	return "", false, nil
}

// resolveVerifyPackageDirFlag reconciles the canonical --package-dir <dir> flag
// with the legacy string --package <dir> flag on verify.
// Rejects empty values and conflicting explicit values.
func resolveVerifyPackageDirFlag(packageDir string, packageDirSet bool, packageLegacy string, packageLegacySet bool) (string, error) {
	if packageDirSet && packageDir == "" {
		return "", fmt.Errorf("--package-dir requires a non-empty directory path")
	}
	if packageLegacySet && packageLegacy == "" {
		return "", fmt.Errorf("--package requires a non-empty directory path")
	}
	if packageDirSet && packageLegacySet {
		if filepath.Clean(packageDir) != filepath.Clean(packageLegacy) {
			return "", fmt.Errorf("verify: --package-dir %q conflicts with --package %q", packageDir, packageLegacy)
		}
		return packageDir, nil
	}
	if packageDirSet {
		return packageDir, nil
	}
	if packageLegacySet {
		return packageLegacy, nil
	}
	return "", nil
}
