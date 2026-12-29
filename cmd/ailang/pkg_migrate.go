package main

import (
	"flag"
	"fmt"
	"io"
	"os"

	"github.com/sunholo-data/ailang/internal/check"
	"github.com/sunholo-data/ailang/internal/pkg"
)

func pkgMigrateCommand(args []string) error {
	cwd, err := os.Getwd()
	if err != nil {
		return fmt.Errorf("failed to get working directory: %w", err)
	}
	return runPkgMigrate(os.Stdout, cwd, pkg.NewRegistryClient(), args)
}

func runPkgMigrate(w io.Writer, dir string, client *pkg.RegistryClient, args []string) error {
	flagSet := flag.NewFlagSet("migrate", flag.ContinueOnError)
	flagSet.SetOutput(io.Discard)
	dryRun := flagSet.Bool("dry-run", false, "Preview changes without modifying files")
	noLock := flagSet.Bool("no-lock", false, "Skip running ailang lock and ailang check after rewriting")
	versionFlag := flagSet.String("version", "", "Target package version (defaults to latest in registry)")
	helpFlag := flagSet.Bool("help", false, "Show help")

	if err := parseNormalizedFlags(flagSet, args); err != nil {
		return err
	}

	if *helpFlag || flagSet.NArg() == 0 {
		fmt.Fprintln(w, "Usage: ailang pkg migrate <old-vendor/name> [<new-vendor/name>] [--dry-run] [--no-lock] [--version VER]")
		fmt.Fprintln(w)
		fmt.Fprintln(w, "Rewrite a consumer package's ailang.toml and .ail imports from a deprecated")
		fmt.Fprintln(w, "package namespace to its new vendor/name.")
		fmt.Fprintln(w)
		fmt.Fprintln(w, "Flags:")
		fmt.Fprintln(w, "  --dry-run       Show planned changes without writing files")
		fmt.Fprintln(w, "  --no-lock       Skip regenerating ailang.lock and running package check")
		fmt.Fprintln(w, "  --version VER   Pin an explicit version of the target package")
		fmt.Fprintln(w)
		fmt.Fprintln(w, "Examples:")
		fmt.Fprintln(w, "  ailang pkg migrate sunholo/relativity")
		fmt.Fprintln(w, "  ailang pkg migrate sunholo/relativity stapledon/relativity --dry-run")
		fmt.Fprintln(w, "  ailang pkg migrate sunholo/relativity stapledon/relativity --version 0.16.0")
		if *helpFlag {
			return nil
		}
		return fmt.Errorf("expected <old-vendor/name> argument")
	}

	if flagSet.NArg() > 2 {
		return fmt.Errorf("expected at most 2 positional arguments (<old-vendor/name> [<new-vendor/name>]), got %d", flagSet.NArg())
	}

	oldPkg := flagSet.Arg(0)
	if !pkg.IsValidPackageName(oldPkg) {
		return fmt.Errorf("invalid old package name %q (must be vendor/name)", oldPkg)
	}

	var index *pkg.RegistryIndex
	fetchIndexOnce := func() (*pkg.RegistryIndex, error) {
		if index != nil {
			return index, nil
		}
		if client == nil {
			return nil, fmt.Errorf("registry client unavailable")
		}
		idx, err := client.FetchIndex()
		if err != nil {
			return nil, err
		}
		index = idx
		return index, nil
	}

	newPkg := ""
	if flagSet.NArg() == 2 {
		newPkg = flagSet.Arg(1)
	} else {
		idx, err := fetchIndexOnce()
		if err != nil {
			return fmt.Errorf("cannot resolve moved_to for %s (pass target explicitly): %w", oldPkg, err)
		}
		entry, ok := idx.FindPackage(oldPkg)
		if !ok {
			return fmt.Errorf("package %s not found in registry index; specify target explicitly: ailang pkg migrate %s <new-vendor/name>", oldPkg, oldPkg)
		}
		if entry.Stability != "deprecated" || entry.MovedTo == "" {
			return fmt.Errorf("package %s is not marked deprecated with moved_to in the registry; specify target explicitly: ailang pkg migrate %s <new-vendor/name>", oldPkg, oldPkg)
		}
		newPkg = entry.MovedTo
	}

	if !pkg.IsValidPackageName(newPkg) {
		return fmt.Errorf("invalid new package name %q (must be vendor/name)", newPkg)
	}

	manifest, err := pkg.LoadManifest(dir)
	if err != nil {
		return fmt.Errorf("cannot load ailang.toml in %s: %w", dir, err)
	}

	targetVersion := *versionFlag
	if targetVersion == "" && needsRegistryVersion(manifest, oldPkg) {
		idx, err := fetchIndexOnce()
		if err != nil {
			return fmt.Errorf("cannot resolve latest version of %s (pass --version VER): %w", newPkg, err)
		}
		entry, ok := idx.FindPackage(newPkg)
		if !ok || entry.Latest == "" {
			return fmt.Errorf("target package %s has no published version in registry index (pass --version VER)", newPkg)
		}
		targetVersion = entry.Latest
	}

	summary, err := pkg.MigratePackageDir(dir, pkg.MigrateOptions{
		OldPkg:  oldPkg,
		NewPkg:  newPkg,
		Version: targetVersion,
		DryRun:  *dryRun,
	})
	if err != nil {
		return err
	}

	modePrefix := ""
	if *dryRun {
		modePrefix = "[dry-run] "
	}
	fmt.Fprintf(w, "%sMigrating %s → %s", modePrefix, cyan(oldPkg), cyan(newPkg))
	if targetVersion != "" {
		fmt.Fprintf(w, " (@%s)", targetVersion)
	}
	fmt.Fprintln(w)
	if summary.ManifestChanged {
		fmt.Fprintf(w, "  %s ailang.toml\n", green("✓"))
	}
	if summary.PathPreserved {
		fmt.Fprintf(w, "  %s local path dependency preserved — verify the directory path in ailang.toml still points to %s\n", yellow("!"), newPkg)
	}
	for _, f := range summary.FilesChanged {
		fmt.Fprintf(w, "  %s %s\n", green("✓"), f)
	}
	fmt.Fprintf(w, "%sSummary: manifest updated=%v, %d file(s), %d import(s) rewritten\n",
		modePrefix, summary.ManifestChanged, len(summary.FilesChanged), summary.ImportsRewritten)

	if *dryRun || *noLock {
		return nil
	}

	// Re-lock and type-check the migrated package.
	updatedManifest, err := pkg.LoadManifest(dir)
	if err != nil {
		return fmt.Errorf("reload migrated manifest: %w", err)
	}
	prevLF, err := loadPreviousLock(dir)
	if err != nil {
		return err
	}
	resolved, err := pkg.ResolveDependenciesWithOptions(updatedManifest, dir, prevLF, pkg.ResolveOptions{
		OnWarning: func(rw pkg.ResolveWarning) {
			fmt.Fprintf(w, "%s\n", rw.String())
		},
	})
	if err != nil {
		return fmt.Errorf("post-migrate lock failed: %w", err)
	}
	lf := pkg.NewLockFile(pkg.LockedFromResolved(resolved), fmt.Sprintf("ailang pkg migrate %s", Version))
	lf.AILANGVersion = Version
	preserveLockGeneration(prevLF, lf, Version)
	if err := lf.Save(dir); err != nil {
		return fmt.Errorf("write %s: %w", pkg.LockFileName, err)
	}
	fmt.Fprintf(w, "  %s regenerated %s (%d package(s))\n", green("✓"), pkg.LockFileName, len(resolved))

	sourceFiles, _, err := check.DiscoverPackageSources(dir)
	if err != nil {
		return fmt.Errorf("discover sources after migrate: %w", err)
	}
	if len(sourceFiles) > 0 {
		report := check.CheckPackageFiles(dir, updatedManifest, sourceFiles, check.PackageOptions{})
		if report.Failed > 0 {
			return fmt.Errorf("post-migrate check failed (%d file(s) with errors) — run `ailang check --package .` for details", report.Failed)
		}
		fmt.Fprintf(w, "  %s package check passed (%d file(s))\n", green("✓"), report.Passed)
	}

	return nil
}

func needsRegistryVersion(m *pkg.PackageManifest, name string) bool {
	if dep, ok := m.Dependencies[name]; ok && dep.Version != "" && dep.Path == "" && dep.Git == "" {
		return true
	}
	if dep, ok := m.DevDeps[name]; ok && dep.Version != "" && dep.Path == "" && dep.Git == "" {
		return true
	}
	if ov, ok := m.Overrides[name]; ok && ov.Version != "" && ov.Path == "" && ov.Git == "" {
		return true
	}
	return false
}
