package main

import (
	"flag"
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/sunholo-data/ailang/internal/check"
	"github.com/sunholo-data/ailang/internal/pkg"
)

// pkgMigrateCommand implements `ailang pkg migrate <old-vendor/name> [<new-vendor/name>]`
// (M-PKG-NAMESPACE-MIGRATION). Rewrites ailang.toml and all .ail imports in the
// current package/workspace using lexer-guided spans, then runs `ailang lock`
// and package type-checking unless --dry-run or --no-lock is passed.
func pkgMigrateCommand(args []string) error {
	fs := flag.NewFlagSet("migrate", flag.ContinueOnError)
	dryRunFlag := fs.Bool("dry-run", false, "Show planned changes without modifying files")
	noLockFlag := fs.Bool("no-lock", false, "Skip running `ailang lock` and `ailang check --package .` after rewriting")
	versionFlag := fs.String("version", "", "Exact semver version of the target package for registry dependencies")
	helpFlag := fs.Bool("help", false, "Show help")

	if err := parseNormalizedFlags(fs, args); err != nil {
		return err
	}

	if *helpFlag || fs.NArg() < 1 || fs.NArg() > 2 {
		fmt.Println("Usage: ailang pkg migrate <old-vendor/name> [<new-vendor/name>] [--dry-run] [--no-lock] [--version VER]")
		fmt.Println()
		fmt.Println("Migrate a consumer workspace from a deprecated package namespace to its replacement.")
		fmt.Println("If <new-vendor/name> is omitted, looks up [stability].moved_to in the registry index.")
		fmt.Println()
		fmt.Println("Flags:")
		fmt.Println("  --dry-run        Preview manifest and import rewrites without writing files")
		fmt.Println("  --no-lock        Skip `ailang lock` and package type-check after rewriting")
		fmt.Println("  --version VER    Exact semver version for registry dependencies (e.g. 0.16.0)")
		fmt.Println()
		fmt.Println("Examples:")
		fmt.Println("  ailang pkg migrate sunholo/relativity stapledon/relativity")
		fmt.Println("  ailang pkg migrate sunholo/relativity --dry-run")
		fmt.Println("  ailang pkg migrate sunholo/relativity stapledon/relativity --version 0.16.0 --no-lock")
		if *helpFlag {
			return nil
		}
		return fmt.Errorf("expected <old-vendor/name> [<new-vendor/name>]")
	}

	oldPkg := fs.Arg(0)
	if err := pkg.ValidatePackageName(oldPkg); err != nil {
		return fmt.Errorf("invalid source package %q: %w", oldPkg, err)
	}

	cwd, err := os.Getwd()
	if err != nil {
		return fmt.Errorf("failed to get working directory: %w", err)
	}

	manifest, err := pkg.LoadManifest(cwd)
	if err != nil {
		return fmt.Errorf("no valid %s found in %s: %w", pkg.ManifestFile, cwd, err)
	}

	var client *pkg.RegistryClient
	getClient := func() *pkg.RegistryClient {
		if client == nil {
			client = pkg.NewRegistryClient()
		}
		return client
	}

	newPkg := ""
	if fs.NArg() == 2 {
		newPkg = fs.Arg(1)
	} else {
		entry, err := getClient().LookupPackage(oldPkg)
		if err != nil {
			return fmt.Errorf("cannot resolve replacement for %s: %w (pass <new-vendor/name> explicitly)", oldPkg, err)
		}
		if entry.Stability != "deprecated" || entry.MovedTo == "" {
			return fmt.Errorf("package %q is not marked deprecated with a moved_to target in the registry (pass <new-vendor/name> explicitly)", oldPkg)
		}
		newPkg = entry.MovedTo
	}

	if err := pkg.ValidatePackageName(newPkg); err != nil {
		return fmt.Errorf("invalid target package %q: %w", newPkg, err)
	}

	newVersion := *versionFlag
	if newVersion == "" && needsRegistryVersion(manifest, oldPkg) {
		resolvedVer, err := getClient().ResolveLatestVersion(newPkg)
		if err != nil {
			return fmt.Errorf("could not resolve latest version of %s from registry: %w\nPass --version <ver> to specify the version offline", newPkg, err)
		}
		newVersion = resolvedVer
	}

	report, err := pkg.MigratePackageDir(cwd, pkg.MigrateOptions{
		OldPkg:     oldPkg,
		NewPkg:     newPkg,
		NewVersion: newVersion,
		DryRun:     *dryRunFlag,
	})
	if err != nil {
		return err
	}

	printMigrateReport(report)
	if *dryRunFlag || *noLockFlag {
		return nil
	}

	// Re-lock and verify the migrated package.
	if err := pkgLockCommand(nil); err != nil {
		return fmt.Errorf("post-migration lock failed: %w", err)
	}
	updatedManifest, err := pkg.LoadManifest(cwd)
	if err != nil {
		return fmt.Errorf("post-migration manifest reload failed: %w", err)
	}
	sourceFiles, _, err := check.DiscoverPackageSources(cwd)
	if err != nil {
		return fmt.Errorf("post-migration source discovery failed: %w", err)
	}
	if len(sourceFiles) > 0 {
		cr := check.CheckPackageFiles(cwd, updatedManifest, sourceFiles, check.PackageOptions{Timeout: 60 * time.Second})
		if cr.Failed > 0 {
			return fmt.Errorf("post-migration check failed (%d error(s)): %s", cr.Failed, strings.Join(cr.Errors, "; "))
		}
		fmt.Printf("%s Checked %d .ail file(s) after migration\n", green("✓"), cr.Passed)
	}
	return nil
}

// needsRegistryVersion reports whether oldPkg appears as a registry version
// dependency (rather than path or git) in any section of manifest.
func needsRegistryVersion(m *pkg.PackageManifest, oldPkg string) bool {
	if d, ok := m.Dependencies[oldPkg]; ok && d.Version != "" && d.Path == "" && d.Git == "" {
		return true
	}
	if d, ok := m.DevDeps[oldPkg]; ok && d.Version != "" && d.Path == "" && d.Git == "" {
		return true
	}
	if o, ok := m.Overrides[oldPkg]; ok && o.Version != "" && o.Path == "" && o.Git == "" {
		return true
	}
	return false
}

func printMigrateReport(r *pkg.MigrateReport) {
	verb := "Migrated"
	if r.DryRun {
		verb = "[dry-run] Would migrate"
	}
	fmt.Printf("%s %s %s → %s\n", cyan("→"), verb, bold(r.OldPkg), bold(r.NewPkg))
	if r.ManifestChanged {
		detail := strings.Join(r.SectionsUpdated, ", ")
		if r.NewVersion != "" {
			fmt.Printf("  %s %s ([%s], version %s)\n", green("✓"), pkg.ManifestFile, detail, r.NewVersion)
		} else {
			fmt.Printf("  %s %s ([%s])\n", green("✓"), pkg.ManifestFile, detail)
		}
	}
	if r.PathDepPreserved {
		fmt.Printf("  %s preserved path dependency %q — update path in %s if the local checkout moved\n",
			yellow("⚠"), r.PreservedPath, pkg.ManifestFile)
	}
	if r.GitDepPreserved {
		fmt.Printf("  %s preserved git dependency — verify git URL/subdir/tag in %s if the repo moved\n",
			yellow("⚠"), pkg.ManifestFile)
	}
	for _, f := range r.RewrittenFiles {
		fmt.Printf("  %s %s (%d import(s))\n", green("✓"), f.Path, f.Count)
	}
}
