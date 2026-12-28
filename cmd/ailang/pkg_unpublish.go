package main

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/sunholo-data/ailang/internal/config"
	"github.com/sunholo-data/ailang/internal/pkg"
)

const unpublishUsage = `Usage: ailang pkg unpublish <vendor/name@version> [flags]

Remove a published version. Its files are deleted from the registry, a notice
takes their place, and the version number can never be used again. The record of
what was published, and when, stays public. This cannot be undone.

With --hide the version is only no longer offered: projects that already lock it
keep working and see a warning. --restore offers a hidden version again.

For the registry's maintainers. To report a problem with a package, write to
ailang@sunholo.com.

Flags:
  --hide             Hide the version instead of removing it
  --restore          Offer a hidden version again
  --category <name>  licence, security, author-request or other (default other)
  --note <text>      One neutral sentence, shown publicly
  --force            Skip the confirmation prompt

Environment:
  AILANG_REGISTRY_VALIDATOR  Validator service URL (has default, overridable)
  AILANG_REGISTRY_API_KEY    The maintainer's API key (required)`

func pkgUnpublishCommand(args []string) error {
	flagSet := flag.NewFlagSet("unpublish", flag.ExitOnError)
	helpFlag := flagSet.Bool("help", false, "Show help")
	hide := flagSet.Bool("hide", false, "Hide the version instead of removing it")
	restore := flagSet.Bool("restore", false, "Offer a hidden version again")
	category := flagSet.String("category", "", "licence, security, author-request or other")
	note := flagSet.String("note", "", "One neutral sentence, shown publicly")
	forceFlag := flagSet.Bool("force", false, "Skip confirmation prompt")
	if err := parseNormalizedFlags(flagSet, args); err != nil {
		return err
	}
	if *helpFlag || flagSet.NArg() == 0 {
		fmt.Println(unpublishUsage)
		return nil
	}

	name, version, ok := strings.Cut(flagSet.Arg(0), "@")
	if !ok || version == "" {
		return fmt.Errorf("version required: use vendor/name@version (e.g., sunholo/auth@0.1.0)")
	}
	if parts := strings.Split(name, "/"); len(parts) != 2 || parts[0] == "" || parts[1] == "" {
		return fmt.Errorf("invalid package name: %s (must be vendor/name)", name)
	}
	if *hide && *restore {
		return fmt.Errorf("--hide and --restore exclude each other")
	}
	change := pkg.StatusChange{State: pkg.VersionRemoved, Category: *category, Note: *note}
	switch {
	case *hide:
		change.State = pkg.VersionHidden
	case *restore:
		change.State = pkg.VersionActive
	}
	if err := change.Normalize(); err != nil {
		return err
	}
	apiKey := config.RegistryAPIKey()
	if apiKey == "" {
		return fmt.Errorf("AILANG_REGISTRY_API_KEY not set\nThe maintainer's API key is required")
	}

	fmt.Printf("  %s@%s will be %s. Public note (%s): %s\n", name, version, change.State, change.Category, change.Note)
	if change.State == pkg.VersionRemoved && !*forceFlag {
		fmt.Printf("%s This cannot be undone, and projects that need to download it will fail.\n", yellow("⚠"))
		fmt.Printf("  Type the package version to confirm: ")
		input, _ := bufio.NewReader(os.Stdin).ReadString('\n')
		if input = strings.TrimSpace(input); input != version {
			return fmt.Errorf("confirmation failed (expected %q, got %q)", version, input)
		}
	}
	return changeVersionStatus(name, version, change, apiKey)
}

// changeVersionStatus asks the registry for the change. It never falls back to
// the older DELETE /unpublish: a registry without this endpoint would delete the
// record along with the files, whichever change was asked for.
func changeVersionStatus(name, version string, change pkg.StatusChange, apiKey string) error {
	body, err := json.Marshal(map[string]string{
		"name": name, "version": version,
		"state": change.State, "category": change.Category, "note": change.Note,
	})
	if err != nil {
		return err
	}
	req, err := http.NewRequest(http.MethodPost, registryValidatorURL()+"/admin/version-status", bytes.NewReader(body))
	if err != nil {
		return fmt.Errorf("failed to create request: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-API-Key", apiKey)
	resp, err := pkg.HTTPClient("changing a published version", 2*time.Minute).Do(req)
	if err != nil {
		return fmt.Errorf("request failed: %w", err)
	}
	defer resp.Body.Close()
	data, err := io.ReadAll(resp.Body)
	if err != nil {
		return fmt.Errorf("could not read the answer: %w", err)
	}
	var result struct {
		Message   string   `json:"message"`
		Error     string   `json:"error"`
		Remaining []string `json:"remaining_versions"`
	}
	if json.Unmarshal(data, &result) != nil && resp.StatusCode == http.StatusNotFound {
		return fmt.Errorf("this registry does not support hiding and removing versions yet; nothing was changed")
	}
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("not changed (HTTP %d): %s", resp.StatusCode, strings.TrimSpace(result.Error+" "+result.Message))
	}
	fmt.Printf("%s %s\n", green("✓"), result.Message)
	if len(result.Remaining) > 0 {
		fmt.Printf("  Offered versions: %s\n", strings.Join(result.Remaining, ", "))
	} else {
		fmt.Println("  No version of this package is offered now")
	}
	return nil
}

// refuseWithdrawn stops `ailang install` from adding a version that is no longer
// offered. A project whose lock already names a hidden one may go on using it.
func refuseWithdrawn(client *pkg.RegistryClient, name, version string) error {
	change, withdrawn, err := client.VersionWithdrawn(name, version)
	if err != nil {
		fmt.Fprintf(os.Stderr, "%s could not check whether %s@%s is still offered: %v\n", yellow("⚠"), name, version, err)
		return nil
	}
	if !withdrawn {
		return nil
	}
	if change.State == pkg.VersionHidden {
		lock, err := pkg.LoadLockFile(".")
		if err != nil && !errors.Is(err, os.ErrNotExist) {
			return err
		}
		if err == nil {
			for _, p := range lock.Packages {
				if p.Name == name && p.Version == version {
					return nil // the download warns
				}
			}
		}
	}
	return fmt.Errorf("%s\n'ailang pkg info %s' lists the versions you can install", change.Describe(name, version), name)
}
