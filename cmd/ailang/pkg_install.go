package main

import (
	"bytes"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/sunholo-data/ailang/internal/pkg"
)

func pkgInstallCommand(args []string) error {
	flagSet := flag.NewFlagSet("install", flag.ExitOnError)
	helpFlag := flagSet.Bool("help", false, "Show help")
	pathFlag := flagSet.String("path", "", "Install the [bin] commands of a local package directory instead of a registry package (the developer loop)")
	binDirFlag := flagSet.String("bin-dir", "", "Where [bin] shims are written (default: ~/.ailang/bin)")
	noBinFlag := flagSet.Bool("no-bin", false, "Library only: do not write [bin] shims")
	grantNewCapsFlag := flagSet.Bool("grant-new-caps", false, "Allow reinstalling a [bin] command whose pinned capabilities widened")

	if err := parseNormalizedFlags(flagSet, args); err != nil {
		return err
	}

	if *helpFlag || (flagSet.NArg() < 1 && *pathFlag == "") {
		fmt.Println("Usage: ailang install <vendor/name[@version]> [--bin-dir DIR] [--no-bin] [--grant-new-caps]")
		fmt.Println("       ailang install --path <package-dir> [--bin-dir DIR] [--grant-new-caps]")
		fmt.Println()
		fmt.Println("Download a package from the registry, verify its hash, and update ailang.toml and ailang.lock in the consuming package.")
		fmt.Println("A package that declares [bin] in its ailang.toml also gets each command shimmed")
		fmt.Println("onto PATH (~/.ailang/bin by default); see `ailang bin`.")
		fmt.Println()
		fmt.Println("Examples:")
		fmt.Println("  ailang install sunholo/auth           # installs latest version")
		fmt.Println("  ailang install sunholo/auth@latest     # same as above")
		fmt.Println("  ailang install sunholo/auth@0.1.0      # installs exact version")
		fmt.Println("  ailang install --path packages/email   # shim this checkout's [bin] commands")
		fmt.Println()
		fmt.Println("Registry: $AILANG_REGISTRY (default: https://storage.googleapis.com/ailang-registry)")
		return nil
	}

	if *pathFlag != "" {
		if flagSet.NArg() > 0 {
			return fmt.Errorf("--path installs a local package; drop the vendor/name argument")
		}
		return installLocalBinsWithGrant(*pathFlag, *binDirFlag, *grantNewCapsFlag)
	}

	spec := flagSet.Arg(0)
	parts := strings.SplitN(spec, "@", 2)
	name := parts[0]
	if name == "" {
		return fmt.Errorf("invalid package spec: %q (must be vendor/name or vendor/name@version)\nExample: ailang install sunholo/auth", spec)
	}

	// Validate name format early
	nameParts := strings.SplitN(name, "/", 2)
	if len(nameParts) != 2 {
		if looksLikeToolchainVersion(name) {
			tag := name
			if !strings.HasPrefix(tag, "v") {
				tag = "v" + tag
			}
			return fmt.Errorf("%q looks like an AILANG toolchain version, but `ailang install` installs registry packages (vendor/name), not the AILANG toolchain itself.\n\nTo install the AILANG toolchain at %s:\n  go install github.com/sunholo-data/ailang/cmd/ailang@%s\n  (or download a binary: https://github.com/sunholo-data/ailang/releases/tag/%s)\n\nTo install a package: ailang install sunholo/auth", name, tag, tag, tag)
		}
		return fmt.Errorf("invalid package name: %q (must be vendor/name)\nExample: ailang install sunholo/auth", name)
	}

	client := pkg.NewRegistryClient()

	// Determine version: bare name or @latest → resolve from registry
	var version string
	if len(parts) == 1 || parts[1] == "" || parts[1] == "latest" {
		fmt.Printf("Resolving latest version of %s...\n", name)
		resolved, err := client.ResolveLatestVersion(name)
		if err != nil {
			return fmt.Errorf("failed to resolve latest version: %w\n\nTip: use an exact version instead: ailang install %s@0.1.0", err, name)
		}
		version = resolved
		fmt.Printf("Resolved %s@latest → %s@%s\n", name, name, version)
	} else {
		version = parts[1]
		// Reject semver ranges — only exact versions allowed
		if strings.ContainsAny(version, "^~><=") {
			return fmt.Errorf("semver ranges not supported: %q\n\nUse an exact version or @latest:\n  ailang install %s@latest\n  ailang install %s@0.1.0", version, name, name)
		}
	}

	if err := refuseWithdrawn(client, name, version); err != nil {
		return err
	}

	// Download metadata for hash verification
	fmt.Printf("Fetching %s@%s from %s...\n", name, version, client.BaseURL)
	meta, err := client.FetchMetadata(name, version)
	if err != nil {
		return fmt.Errorf("failed to fetch package metadata: %w", err)
	}

	// Check AILANG version compatibility (pre-download fast-fail from registry metadata).
	// The tarball's own ailang.toml is authoritative and is enforced after extract (D1).
	if meta.Manifest.AILANG != "" {
		ok, checkErr := pkg.SatisfiesAILANGVersion(meta.Manifest.AILANG, Version)
		if checkErr != nil {
			fmt.Fprintf(os.Stderr, "%s version check: %v\n", yellow("⚠"), checkErr)
		} else if !ok {
			return fmt.Errorf("%s@%s requires AILANG %s (you have %s)\n\n  Options:\n    1. Upgrade AILANG:  go install github.com/sunholo-data/ailang@latest\n    2. Use older version: ailang install %s@<older-version>",
				name, version, meta.Manifest.AILANG, Version, name)
		} else {
			fmt.Printf("  AILANG compatibility: %s (you have %s) %s\n", meta.Manifest.AILANG, Version, green("✓"))
		}
	} else {
		fmt.Printf("  %s registry metadata lacks the ailang floor; deferring to the package's ailang.toml\n", yellow("⚠"))
	}

	// Download tarball
	tarballData, err := client.FetchPackage(name, version)
	if err != nil {
		return err
	}

	_ = client.WarnIfWithdrawn(os.Stderr, name, version) // an unreadable index was reported above

	// Verify tarball hash
	actualHash := pkg.TarballHash(tarballData)
	if meta.TarballHash != "" && actualHash != meta.TarballHash {
		return fmt.Errorf("tarball hash mismatch for %s@%s: expected %s, got %s\nThe package may have been tampered with", name, version, meta.TarballHash, actualHash)
	}

	// Extract to cache
	if _, err := pkg.EnsureRegistryCacheDir(); err != nil {
		return err
	}
	cachePath, err := pkg.CachedPackagePath(name, version)
	if err != nil {
		return err
	}

	if err := os.MkdirAll(cachePath, 0755); err != nil {
		return fmt.Errorf("failed to create cache dir: %w", err)
	}

	if err := pkg.ExtractTarball(tarballData, cachePath); err != nil {
		return fmt.Errorf("failed to extract package: %w", err)
	}

	// Authoritative post-extract floor check against the tarball's own ailang.toml (D1).
	if extractedManifest, mErr := pkg.LoadManifest(cachePath); mErr == nil {
		if err := enforceInstallFloor(os.Stdout, os.Stderr, name, version, meta.Manifest.AILANG, extractedManifest.Package.AILANG, Version); err != nil {
			_ = os.RemoveAll(cachePath)
			return err
		}
	}

	fmt.Printf("%s Downloaded %s@%s (%d bytes)\n", green("✓"), name, version, len(tarballData))

	// M-PKG-BIN-ENTRYPOINTS: a package that declares [bin] becomes a program
	// root in the cache (lock beside its manifest) and each command a shim.
	if !*noBinFlag {
		if err := installBinsWithGrant(cachePath, *binDirFlag, *grantNewCapsFlag); err != nil {
			return err
		}
	}

	// Add to ailang.toml if we're in a package project
	cwd, err := os.Getwd()
	if err != nil {
		return nil // non-fatal
	}

	if manifest, err := pkg.LoadManifest(cwd); err == nil {
		if manifest.Package.Name == name {
			fmt.Printf("Skipped adding %s as a dependency of itself.\n", name)
			return nil
		}
		return lockInstalledDependency(cwd, manifest, name, version)
	}

	fmt.Println()
	fmt.Println("To use this package, add to your ailang.toml:")
	fmt.Printf("  \"%s\" = %q\n", name, version)
	fmt.Println("Then run: ailang lock")

	return nil
}

// Resolve the prospective manifest first. A broken existing lock or an
// unresolvable transitive dependency must leave both project files intact.
func lockInstalledDependency(dir string, manifest *pkg.PackageManifest, name, version string) error {
	path := filepath.Join(dir, pkg.ManifestFile)
	before, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	previous, err := loadPreviousLock(dir)
	if err != nil {
		return err
	}
	if manifest.Dependencies == nil {
		manifest.Dependencies = make(map[string]pkg.Dependency)
	}
	manifest.Dependencies[name] = pkg.Dependency{Version: version}
	lock, err := pkg.ResolveLockFrom(manifest, dir, "ailang lock "+Version, previous)
	if err != nil {
		return fmt.Errorf("resolve dependencies for %s: %w", name, err)
	}
	lock.AILANGVersion = Version
	preserveLockGeneration(previous, lock, Version)

	updated, _, _ := upsertDependencyLine(string(before), name, fmt.Sprintf("%q = %q", name, version))
	current, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	if !bytes.Equal(current, before) {
		return fmt.Errorf("%s changed during dependency resolution; retry install", path)
	}
	if updated != string(before) {
		parseErr, writeErr := writeManifestChecked(path, before, updated)
		if err := errors.Join(parseErr, writeErr); err != nil {
			return err
		}
	}
	if err := lock.Save(dir); err != nil {
		if updated != string(before) {
			current, readErr := os.ReadFile(path)
			if readErr != nil {
				return errors.Join(err, readErr)
			}
			if string(current) == updated {
				return errors.Join(err, os.WriteFile(path, before, 0644))
			}
		}
		return err
	}
	fmt.Printf("%s Locked %s@%s in %s\n", green("✓"), name, version, pkg.LockFileName)
	return nil
}

// enforceInstallFloor enforces the tarball's own [package] ailang floor as the
// authoritative source at install time (M-PKG-VERSION-FLOOR-CONTRACT D1).
// When registry metadata carried a different floor, it warns loudly and
// enforces the tarball's value.
func enforceInstallFloor(out, errOut io.Writer, name, version, metaFloor, tarballFloor, binVersion string) error {
	if metaFloor != "" && tarballFloor != metaFloor {
		fmt.Fprintf(errOut, "%s registry metadata ailang floor (%q) disagrees with package ailang.toml (%q); enforcing ailang.toml\n",
			yellow("⚠"), metaFloor, tarballFloor)
	}
	if tarballFloor == "" {
		return nil
	}
	ok, checkErr := pkg.SatisfiesAILANGVersion(tarballFloor, binVersion)
	if checkErr != nil {
		fmt.Fprintf(errOut, "%s version check: %v\n", yellow("⚠"), checkErr)
		return nil
	}
	if !ok {
		return fmt.Errorf("%s@%s requires AILANG %s (you have %s)\n\n  Options:\n    1. Upgrade AILANG:  go install github.com/sunholo-data/ailang@latest\n    2. Use older version: ailang install %s@<older-version>",
			name, version, tarballFloor, binVersion, name)
	}
	if metaFloor == "" || metaFloor != tarballFloor {
		fmt.Fprintf(out, "  AILANG compatibility: %s (you have %s) %s\n", tarballFloor, binVersion, green("✓"))
	}
	return nil
}

// looksLikeToolchainVersion reports whether s resembles an AILANG version
// string (e.g. "v0.22.0", "0.23.0", "v1") rather than a vendor/name package
// spec. Used so `ailang install v0.23.0` returns an actionable "use go install"
// error instead of the opaque "invalid package name".
func looksLikeToolchainVersion(s string) bool {
	s = strings.TrimPrefix(s, "v")
	if s == "" || s[0] < '0' || s[0] > '9' {
		return false
	}
	for _, r := range s {
		if (r < '0' || r > '9') && r != '.' {
			return false
		}
	}
	return true
}
