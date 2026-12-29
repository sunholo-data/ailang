package main

import (
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/sunholo-data/ailang/internal/pkg"
)

// depSlice implements flag.Value for repeated --dep flags.
type depSlice []string

func (d *depSlice) String() string { return strings.Join(*d, ", ") }
func (d *depSlice) Set(value string) error {
	*d = append(*d, value)
	return nil
}

func initPackageCommand(args []string) error {
	flagSet := flag.NewFlagSet("init package", flag.ExitOnError)
	nameFlag := flagSet.String("name", "", "Package name (vendor/name format)")
	modulePrefixFlag := flagSet.String("module-prefix", "", "Module prefix mapping (e.g., 'docparse' if modules use 'docparse/...')")
	licenseFlag := flagSet.String("license", "", "Licence as an SPDX identifier (default: "+pkg.StartingLicence+")")
	helpFlag := flagSet.Bool("help", false, "Show help")
	var deps depSlice
	flagSet.Var(&deps, "dep", "Add dependency (vendor/name format, repeatable)")

	if err := parseNormalizedFlags(flagSet, args); err != nil {
		return err
	}

	if *helpFlag {
		printInitPackageHelp()
		return nil
	}

	name := *nameFlag

	// If no --name flag, try to derive from directory name
	if name == "" {
		cwd, err := os.Getwd()
		if err != nil {
			return fmt.Errorf("failed to get working directory: %w", err)
		}
		dirName := filepath.Base(cwd)
		// Use a default vendor prefix
		name = "local/" + dirName
	}

	// Validate name format
	parts := strings.SplitN(name, "/", 3)
	if len(parts) != 2 || parts[0] == "" || parts[1] == "" {
		return fmt.Errorf("package name must be vendor/name format, got %q\nExample: ailang init package --name sunholo/mylib", name)
	}

	// For hyphenated package names: module paths use underscores (PAR_HYPHEN_IN_MODULE)
	// and the validator compares exports against the package name verbatim, so a
	// hyphenated scaffold would be an unsatisfiable manifest. Auto-set module_prefix
	// to the underscored last segment so the generated exports are valid
	// (observed 2026-08-28 with sunholo/ail-diag; internal/pkg.InitManifest also
	// normalizes the generated module path).
	if strings.Contains(name, "-") {
		prefix := strings.SplitN(name, "/", 2)[1]
		*modulePrefixFlag = strings.ReplaceAll(prefix, "-", "_")
	}

	cwd, err := os.Getwd()
	if err != nil {
		return fmt.Errorf("failed to get working directory: %w", err)
	}

	licence, err := chooseInitLicence(flagSet, cwd, *licenseFlag)
	if err != nil {
		return err
	}
	if err := pkg.InitManifest(cwd, name, Version, licence); err != nil {
		return err
	}
	// Older `ailang test` binaries could leave _namedtest_body_*.ail copies
	// in the package (#1502); keep them out of git from the start.
	if err := pkg.ScaffoldGitignore(cwd); err != nil {
		return fmt.Errorf("failed to scaffold .gitignore: %w", err)
	}

	// Add module_prefix if specified (auto-derived for hyphenated names)
	if *modulePrefixFlag != "" {
		if strings.Contains(*modulePrefixFlag, "/") {
			return fmt.Errorf("module-prefix must be a single segment (no slashes), got %q", *modulePrefixFlag)
		}
		if err := appendModulePrefixToFile(cwd, *modulePrefixFlag); err != nil {
			return fmt.Errorf("failed to add module_prefix: %w", err)
		}
	}

	fmt.Printf("%s Created %s\n", green("✓"), pkg.ManifestFile)
	absPath, _ := filepath.Abs(pkg.ManifestFile)
	fmt.Printf("  Path: %s\n", cyan(absPath))
	fmt.Printf("  Package: %s\n", cyan(name))
	if *modulePrefixFlag != "" {
		fmt.Printf("  Module prefix: %s\n", cyan(*modulePrefixFlag))
	}
	fmt.Printf("  Version: 0.1.0\n")
	printInitLicence(licence)

	// Add dependencies if specified
	for _, dep := range deps {
		// Parse dep as "vendor/name" or "vendor/name@version"
		depName, depVersion := parseDep(dep)
		if err := appendDependencyToFile(cwd, depName, depVersion, false); err != nil {
			return fmt.Errorf("failed to add dependency %s: %w", dep, err)
		}
	}

	fmt.Println()
	if len(deps) == 0 {
		fmt.Println("Next steps:")
		fmt.Println("  1. Edit ailang.toml to configure exports and dependencies")
		fmt.Println("  2. Create source files in src/")
		fmt.Printf("  3. Run %s to resolve dependencies\n", bold("ailang lock"))
	} else {
		fmt.Println("Next steps:")
		fmt.Println("  1. Edit ailang.toml to configure exports")
		fmt.Println("  2. Create source files in src/")
		fmt.Printf("  3. Run %s to resolve dependencies\n", bold("ailang lock"))
	}

	return nil
}

// chooseInitLicence treats `--license ""` as a mistake (an unset shell variable),
// not as "use the default".
func chooseInitLicence(flagSet *flag.FlagSet, dir, requested string) (pkg.InitLicence, error) {
	var err error
	flagSet.Visit(func(f *flag.Flag) {
		if f.Name == "license" && strings.TrimSpace(requested) == "" {
			err = fmt.Errorf("--license is empty: give an SPDX identifier (https://spdx.org/licenses/), or leave the flag out to start with %s", pkg.StartingLicence)
		}
	})
	if err != nil {
		return pkg.InitLicence{}, err
	}
	return pkg.ChooseInitLicence(dir, requested)
}

func printInitLicence(licence pkg.InitLicence) {
	name, notes := licence.Summary()
	fmt.Printf("  License: %s\n", cyan(name))
	for _, note := range notes {
		fmt.Printf("    %s\n", note)
	}
}

// parseDep splits "vendor/name@version" into name and version parts.
// If no version is specified, defaults to "*".
func parseDep(dep string) (name, version string) {
	if idx := strings.LastIndex(dep, "@"); idx > 0 {
		return dep[:idx], dep[idx+1:]
	}
	return dep, "*"
}

// appendModulePrefixToFile adds module_prefix to the [package] section of ailang.toml.
func appendModulePrefixToFile(dir, prefix string) error {
	path := filepath.Join(dir, pkg.ManifestFile)
	data, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	content := string(data)
	// Insert module_prefix after the name line
	content = strings.Replace(content,
		"\nversion = ",
		fmt.Sprintf("\nmodule_prefix = %q\nversion = ", prefix),
		1)
	return os.WriteFile(path, []byte(content), 0644)
}

func printInitPackageHelp() {
	fmt.Println("Usage: ailang init package [--name vendor/name] [--module-prefix prefix] [--license spdx-id] [--dep vendor/name[@version]]...")
	fmt.Println()
	fmt.Println("Initialize a new AILANG package in the current directory.")
	fmt.Println("Creates an ailang.toml manifest file and a LICENSE file.")
	fmt.Println()
	fmt.Println("Flags:")
	fmt.Println("  --name           Package name in vendor/name format (default: local/<dirname>)")
	fmt.Println("  --module-prefix  Map existing module paths (e.g., 'docparse' if modules use 'docparse/...')")
	fmt.Println("  --license        SPDX licence identifier (default: " + pkg.StartingLicence + "). For another licence, add its text as LICENSE.")
	fmt.Println("                   An existing LICENSE is never replaced; without --license, a different one leaves the choice to you.")
	fmt.Println("  --dep            Add a dependency (repeatable). Format: vendor/name or vendor/name@version")
	fmt.Println()
	fmt.Println("Examples:")
	fmt.Println("  ailang init package --name sunholo/docparse --module-prefix docparse")
	fmt.Println("  ailang init package --name sunholo/billing_store --dep sunholo/config --dep sunholo/gcp_auth")
	fmt.Println("  ailang init package --license MIT")
	fmt.Println("  ailang init package --dep sunholo/http_helpers@0.2.0")
	fmt.Println("  ailang init package")
}
