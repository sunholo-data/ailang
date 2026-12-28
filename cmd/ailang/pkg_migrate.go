package main

import (
	"flag"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"

	"github.com/sunholo-data/ailang/internal/pkg"
)

func pkgMigrateCommand(args []string) error {
	return runPkgMigrate(os.Stdout, args, pkg.NewRegistryClient(), defaultMigratePostCheck)
}

func runPkgMigrate(w io.Writer, args []string, client *pkg.RegistryClient, postCheck func(dir string) error) error {
	fs := flag.NewFlagSet("migrate", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	dryRun := fs.Bool("dry-run", false, "Preview manifest and import rewrites without writing files")
	noLock := fs.Bool("no-lock", false, "Skip running `ailang lock` and `ailang check --package .` after rewriting")
	versionFlag := fs.String("version", "", "Exact registry version to pin for the target package")
	dirFlag := fs.String("dir", ".", "Consumer package directory to migrate")
	helpFlag := fs.Bool("help", false, "Show help")

	pos, err := parseInterleaved(fs, args)
	if err != nil {
		return err
	}
	if *helpFlag || len(pos) == 0 || len(pos) > 2 {
		printPkgMigrateHelp(w)
		if !*helpFlag && (len(pos) == 0 || len(pos) > 2) {
			return fmt.Errorf("expected <old-vendor/name> [<new-vendor/name>]")
		}
		return nil
	}

	oldPkg := pos[0]
	if err := pkg.ValidatePackageName(oldPkg); err != nil {
		return fmt.Errorf("source package %w", err)
	}

	var index *pkg.RegistryIndex
	fetchIndex := func() (*pkg.RegistryIndex, error) {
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
	if len(pos) == 2 {
		newPkg = pos[1]
	} else {
		idx, err := fetchIndex()
		if err != nil {
			return fmt.Errorf("cannot look up moved_to for %s in registry: %w\nPass the target explicitly: ailang pkg migrate %s <new-vendor/name>", oldPkg, err, oldPkg)
		}
		entry, ok := idx.FindPackage(oldPkg)
		if !ok || entry.MovedTo == "" {
			return fmt.Errorf("package %q has no moved_to target in the registry index; pass target explicitly: ailang pkg migrate %s <new-vendor/name>", oldPkg, oldPkg)
		}
		newPkg = entry.MovedTo
	}

	if err := pkg.ValidatePackageName(newPkg); err != nil {
		return fmt.Errorf("target package %w", err)
	}
	if oldPkg == newPkg {
		return fmt.Errorf("source and target package are identical (%q)", oldPkg)
	}

	absDir, err := filepath.Abs(*dirFlag)
	if err != nil {
		return fmt.Errorf("resolve dir: %w", err)
	}

	newVersion := *versionFlag
	if newVersion == "" && hasRegistryDep(absDir, oldPkg) && !*noLock {
		idx, err := fetchIndex()
		if err != nil {
			return fmt.Errorf("cannot resolve latest version of %s from registry: %w\nPass --version <ver> (or --no-lock to keep the current version)", newPkg, err)
		}
		targetEntry, ok := idx.FindPackage(newPkg)
		if !ok || targetEntry.Latest == "" {
			return fmt.Errorf("target package %q not found in registry index; publish it first or pass --version <ver>", newPkg)
		}
		newVersion = targetEntry.Latest
	}

	report, err := pkg.MigratePackageWorkspace(absDir, oldPkg, newPkg, newVersion, *dryRun)
	if err != nil {
		return err
	}

	prefix := ""
	if *dryRun {
		prefix = "[dry-run] "
	}
	if !report.ManifestChanged && report.ImportsRewritten == 0 {
		fmt.Fprintf(w, "%sNo references to %s found in %s\n", prefix, oldPkg, absDir)
		return nil
	}

	fmt.Fprintf(w, "%sMigrated %s → %s\n", prefix, oldPkg, newPkg)
	if report.ManifestChanged {
		if report.NewVersion != "" && report.RegistryDepsUpdated > 0 {
			fmt.Fprintf(w, "  updated ailang.toml (%d registry dep(s) → %s)\n", report.RegistryDepsUpdated, report.NewVersion)
		} else {
			fmt.Fprintf(w, "  updated ailang.toml\n")
		}
		if report.HasPathDep {
			fmt.Fprintf(w, "  note: path dependency preserved — update its local path in ailang.toml if the directory moved\n")
		}
	}
	for _, f := range report.FilesChanged {
		fmt.Fprintf(w, "  rewrote %s\n", f)
	}
	fmt.Fprintf(w, "  summary: %d file(s), %d import(s) rewritten\n", len(report.FilesChanged), report.ImportsRewritten)

	if *dryRun || *noLock {
		return nil
	}
	if postCheck != nil {
		if err := postCheck(absDir); err != nil {
			return err
		}
	}
	return nil
}

func hasRegistryDep(dir, pkgName string) bool {
	m, err := pkg.LoadManifest(dir)
	if err != nil {
		return false
	}
	if dep, ok := m.Dependencies[pkgName]; ok && dep.Version != "" && dep.Path == "" && dep.Git == "" {
		return true
	}
	if dep, ok := m.DevDeps[pkgName]; ok && dep.Version != "" && dep.Path == "" && dep.Git == "" {
		return true
	}
	return false
}

func defaultMigratePostCheck(dir string) error {
	bin, err := os.Executable()
	if err != nil {
		return fmt.Errorf("locate ailang binary: %w", err)
	}
	for _, sub := range [][]string{{"lock"}, {"check", "--package", "."}} {
		cmd := exec.Command(bin, sub...)
		cmd.Dir = dir
		out, err := cmd.CombinedOutput()
		if err != nil {
			return fmt.Errorf("ailang %v failed after migration: %w\n%s", sub, err, string(out))
		}
	}
	return nil
}

func printPkgMigrateHelp(w io.Writer) {
	fmt.Fprintln(w, "Usage: ailang pkg migrate <old-vendor/name> [<new-vendor/name>] [--dry-run] [--no-lock] [--version VER] [--dir DIR]")
	fmt.Fprintln(w)
	fmt.Fprintln(w, "Migrate a consumer package from a deprecated/moved dependency to its new namespace.")
	fmt.Fprintln(w, "Rewrites ailang.toml and all pkg/<old>/... imports in .ail files using the AILANG lexer.")
	fmt.Fprintln(w)
	fmt.Fprintln(w, "Flags:")
	fmt.Fprintln(w, "  --dry-run        Show what would change without modifying files")
	fmt.Fprintln(w, "  --no-lock        Skip running `ailang lock` and `ailang check --package .`")
	fmt.Fprintln(w, "  --version VER    Pin exact target version in ailang.toml (otherwise resolves latest)")
	fmt.Fprintln(w, "  --dir DIR        Target workspace directory (default: .)")
	fmt.Fprintln(w)
	fmt.Fprintln(w, "Examples:")
	fmt.Fprintln(w, "  ailang pkg migrate sunholo/relativity stapledon/relativity")
	fmt.Fprintln(w, "  ailang pkg migrate sunholo/relativity --dry-run")
}
