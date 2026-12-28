package main

import (
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/sunholo-data/ailang/internal/config"
	"github.com/sunholo-data/ailang/internal/pkg"
)

func pkgDocsCommand(args []string) error {
	flagSet := flag.NewFlagSet("docs", flag.ExitOnError)
	helpFlag := flagSet.Bool("help", false, "Show help")
	signaturesFlag := flagSet.Bool("signatures", false, "Print every exported module's types and signatures (the interface you compile against)")
	allFunctionsFlag := flagSet.Bool("all-functions", false, "Alias for --signatures")
	moduleFlag := flagSet.String("module", "", "Inspect a single module within the package (same as <vendor/name>/<module>)")

	// Flags may follow the package name (`pkg docs sunholo/x --signatures`).
	positional, err := parseInterleaved(flagSet, args)
	if err != nil {
		return err
	}

	if *helpFlag || len(positional) < 1 {
		fmt.Println("Usage: ailang pkg docs <vendor/name>[/<module>] [--signatures|--all-functions] [--module <path>]")
		fmt.Println()
		fmt.Println("  <vendor/name>               the package's AGENT.md and canonical import lines")
		fmt.Println("  <vendor/name>/<module>      one module's exports: types, signatures, effects, contracts, doc comments")
		fmt.Println("  <vendor/name> --module <m>  same as <vendor/name>/<m>")
		fmt.Println("  <vendor/name> --signatures  every exported module's interface, one line per export")
		fmt.Println("  <vendor/name> --all-functions  alias for --signatures")
		fmt.Println()
		fmt.Println("Inside a package the version is the one in your ailang.lock (what you compile")
		fmt.Println("against); otherwise the highest cached version. The header says which.")
		fmt.Println("Pin one with <vendor/name>@<version>/<module>.")
		fmt.Println()
		fmt.Println("Examples:")
		fmt.Println("  ailang pkg docs sunholo/auth")
		fmt.Println("  ailang pkg docs sunholo/ailang_parse/services/xlsx_generator")
		fmt.Println("  ailang pkg docs sunholo/ailang_parse --module services/xlsx_generator")
		fmt.Println("  ailang pkg docs sunholo/ailang_parse --signatures")
		return nil
	}

	name := positional[0]
	if *moduleFlag != "" {
		name = strings.TrimSuffix(name, "/") + "/" + strings.TrimPrefix(*moduleFlag, "/")
	}
	wantSigs := *signaturesFlag || *allFunctionsFlag
	// C7 (M-PKG-PARALLEL-AGENTS): a module path or --signatures reads the
	// interface; a bare vendor/name keeps printing AGENT.md.
	if wantSigs || strings.Count(strings.TrimPrefix(name, "pkg/"), "/") >= 2 {
		cwd, err := os.Getwd()
		if err != nil {
			return err
		}
		return runPkgModuleDocs(os.Stdout, cwd, name, wantSigs)
	}
	nameParts := strings.SplitN(name, "/", 2)
	if len(nameParts) != 2 {
		return fmt.Errorf("invalid package name: %q (must be vendor/name)", name)
	}

	// Try to find AGENT.md in local cache (any version)
	cacheDir := config.PackageRoot()
	if cacheDir == "" {
		cacheDir, err = pkg.RegistryCacheDir()
	}
	if err != nil {
		return err
	}

	// Search cache for highest semver cached version of this package (fallback to
	// last directory entry if versions are non-semver).
	pkgCacheDir := filepath.Join(cacheDir, nameParts[0], nameParts[1])
	entries, err := os.ReadDir(pkgCacheDir)
	if err == nil && len(entries) > 0 {
		ver := entries[len(entries)-1].Name()
		if best, bErr := highestCachedVersion(name); bErr == nil {
			ver = best
		}
		latestDir := filepath.Join(pkgCacheDir, ver)
		agentMD := filepath.Join(latestDir, "AGENT.md")
		if data, err := os.ReadFile(agentMD); err == nil {
			printAgentDoc(os.Stdout, data, latestDir)
			return nil
		}
	}

	if config.PackageRoot() != "" {
		return fmt.Errorf("package %s is not provisioned in AILANG_PACKAGE_ROOT at %s; ask the operator to provision it", name, pkgCacheDir)
	}

	// Not in registry cache — check git cache
	gitCacheBase, _ := pkg.UserDir("cache/git") // pure: computes, never creates
	if entries, err := os.ReadDir(gitCacheBase); gitCacheBase != "" && err == nil {
		for _, entry := range entries {
			// Check each git cache dir for this package
			candidate := filepath.Join(gitCacheBase, entry.Name(), "packages", nameParts[1], "AGENT.md")
			if data, err := os.ReadFile(candidate); err == nil {
				printAgentDoc(os.Stdout, data, filepath.Dir(candidate))
				return nil
			}
		}
	}

	if err := pkg.RefuseIfConfined("fetching from the registry"); err != nil {
		return fmt.Errorf("package %s not provisioned: %w", name, err)
	}

	// Not cached — try fetching from registry
	client := pkg.NewRegistryClient()
	index, err := client.FetchIndex()
	if err != nil {
		return fmt.Errorf("package %s not found locally. Registry unavailable: %w", name, err)
	}

	// Find package in index to get latest version
	for _, p := range index.Packages {
		if p.Name == name {
			if p.Latest == "" {
				return fmt.Errorf("no version of %s is available; 'ailang pkg info %s' shows why", name, name)
			}
			tarball, err := client.FetchPackage(name, p.Latest)
			if err != nil {
				return fmt.Errorf("failed to download %s: %w", name, err)
			}
			// Extract to cache and display AGENT.md
			if _, err := pkg.EnsureRegistryCacheDir(); err != nil {
				return err
			}
			cachePath, err := pkg.CachedPackagePath(name, p.Latest)
			if err != nil {
				return err
			}
			if err := os.MkdirAll(cachePath, 0755); err != nil {
				return err
			}
			if err := pkg.ExtractTarball(tarball, cachePath); err != nil {
				return err
			}

			agentMD := filepath.Join(cachePath, "AGENT.md")
			if data, err := os.ReadFile(agentMD); err == nil {
				printAgentDoc(os.Stdout, data, cachePath)
				return nil
			}
			return fmt.Errorf("package %s@%s has no AGENT.md", name, p.Latest)
		}
	}

	return fmt.Errorf("package %s not found in registry or local cache", name)
}

// printAgentDoc prints a package's AGENT.md followed by the canonical import
// line for each exported module, read from the package's own ailang.toml.
// The bare module_prefix spelling also resolves, but the loader lets several
// dependencies share a prefix; only pkg/<vendor>/<name>/... names exactly one
// package (M-PKG-PARALLEL-AGENTS M6). A missing or unreadable manifest prints
// the guide alone.
func printAgentDoc(w io.Writer, agentDoc []byte, pkgDir string) {
	fmt.Fprintln(w, string(agentDoc))
	m, err := pkg.LoadManifest(pkgDir)
	if err != nil {
		return
	}
	if inspiredBy := pkg.MetadataStringSlice(m.Metadata, "inspired_by"); len(inspiredBy) > 0 {
		fmt.Fprintln(w, "## Inspired By")
		fmt.Fprintln(w)
		for _, item := range inspiredBy {
			fmt.Fprintf(w, "- %s\n", item)
		}
		fmt.Fprintln(w)
	}
	printAttribution(w, m)
	if len(m.Exports.Modules) == 0 {
		return
	}
	fmt.Fprintln(w, "## Imports (canonical)")
	fmt.Fprintln(w)
	for _, mod := range m.Exports.Modules {
		fmt.Fprintf(w, "import pkg/%s\n", m.MapModuleToImportPath(mod))
	}
}
