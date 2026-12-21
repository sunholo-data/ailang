package main

import (
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/sunholo-data/ailang/internal/pkg"
	"github.com/sunholo-data/ailang/internal/pkgmsg"
)

func pkgNotifyUpgradeCommand(args []string) error {
	fs := flag.NewFlagSet("pkg notify-upgrade", flag.ExitOnError)
	summary := fs.String("summary", "", "Change summary")
	action := fs.String("action", "", "Recommended action")
	dryRun := fs.Bool("dry-run", false, "Print message without sending")
	help := fs.Bool("help", false, "Show help")

	if err := parseNormalizedFlags(fs, args); err != nil {
		return err
	}

	if *help || fs.NArg() < 1 {
		fmt.Println("Usage: ailang pkg notify-upgrade <package>@<version> [flags]")
		fmt.Println()
		fmt.Println("Emit an upgrade-available message for a new package version.")
		fmt.Println("Compares current lockfile state with the published version to")
		fmt.Println("determine interface hash changes and change class.")
		fmt.Println()
		fmt.Println("Flags:")
		fmt.Println("  --summary TEXT     Change summary")
		fmt.Println("  --action TEXT      Recommended action for consumers")
		fmt.Println("  --dry-run          Print message JSON without sending")
		fmt.Println()
		fmt.Println("Example:")
		fmt.Println("  ailang pkg notify-upgrade sunholo/auth@0.2.0 --summary 'Tightened bearer validation'")
		return nil
	}

	// Parse package@version
	spec := fs.Arg(0)
	parts := strings.SplitN(spec, "@", 2)
	if len(parts) != 2 || parts[0] == "" || parts[1] == "" {
		return fmt.Errorf("expected <package>@<version> format, got %q", spec)
	}
	pkgName, toVersion := parts[0], parts[1]

	// Load current lockfile to find previous version info
	cwd, err := os.Getwd()
	if err != nil {
		return err
	}

	var fromVersion, fromInterfaceHash, fromContentHash string
	lf, err := pkg.LoadLockFile(cwd)
	if err == nil {
		for _, lp := range lf.Packages {
			if lp.Name == pkgName {
				fromVersion = lp.Version
				fromInterfaceHash = lp.InterfaceHash
				fromContentHash = lp.ContentHash
				break
			}
		}
	}

	// Load manifest to get current interface hash
	manifest, err := pkg.LoadManifest(cwd)
	if err != nil {
		return fmt.Errorf("no ailang.toml found: %w", err)
	}

	// Determine change class based on interface hash change.
	// Three cases:
	//   A. Running from inside the package directory itself.
	//   B. Running from a consumer that has the package as a path dep.
	//   C. Running from a consumer that doesn't have the package (registry-only
	//      or completely unrelated workspace) — hashes stay empty.
	changeClass := "A" // default: internal only
	toInterfaceHash := ""
	toContentHash := ""

	if manifest.Package.Name == pkgName {
		// Case A: we ARE the package being upgraded.
		// Compute hashes directly from the current manifest and directory.
		toInterfaceHash = pkg.InterfaceHash(manifest)
		if h, err := pkg.ContentHash(cwd); err == nil {
			toContentHash = h
		}
	} else {
		// Case B: look for a path dep in the consumer's manifest.
		for depName, dep := range manifest.Dependencies {
			if depName != pkgName || dep.Path == "" {
				continue
			}
			depDir := dep.Path
			if !filepath.IsAbs(depDir) {
				depDir = filepath.Join(cwd, dep.Path)
			}
			depManifest, loadErr := pkg.LoadManifest(depDir)
			if loadErr == nil {
				toInterfaceHash = pkg.InterfaceHash(depManifest)
				if h, err := pkg.ContentHash(depDir); err == nil {
					toContentHash = h
				}
			}
			break
		}
		// Case C: package not found locally — hashes remain empty.
		// The registry-resolver path is omitted: it would require network
		// access and was the path that failed for path deps.
	}

	if fromInterfaceHash != "" && toInterfaceHash != "" && fromInterfaceHash != toInterfaceHash {
		changeClass = "C" // contract change
	} else if fromContentHash != "" && toContentHash != "" && fromContentHash != toContentHash {
		changeClass = "B" // content changed, interface same
	}

	// Find affected workspaces by scanning for lockfiles that depend on this package
	to := findAffectedWorkspaces(pkgName)
	if len(to) == 0 {
		to = []string{pkgmsg.FormatPackageInbox(pkgName)}
	}

	env := &pkgmsg.PackageMessageEnvelope{
		Schema:    pkgmsg.PackageMessageSchema,
		Kind:      pkgmsg.PkgMsgUpgradeAvailable,
		From:      pkgmsg.FormatPackageInbox(pkgName),
		To:        to,
		Timestamp: time.Now().UTC(),
		Package: pkgmsg.PackageRef{
			Name:              pkgName,
			FromVersion:       fromVersion,
			ToVersion:         toVersion,
			FromInterfaceHash: fromInterfaceHash,
			ToInterfaceHash:   toInterfaceHash,
			FromContentHash:   fromContentHash,
			ToContentHash:     toContentHash,
			ChangeClass:       changeClass,
		},
		Summary:           *summary,
		RecommendedAction: *action,
		Status:            "open",
	}

	if *dryRun {
		data, err := json.MarshalIndent(env, "", "  ")
		if err != nil {
			return err
		}
		fmt.Println(string(data))
		return nil
	}

	// Validate before sending
	if err := pkgmsg.ValidatePackageMessage(env); err != nil {
		return fmt.Errorf("invalid package message: %w", err)
	}

	if pkgSendUpgradeEnvelopeHook == nil {
		return fmt.Errorf("ailang pkg notify-upgrade: requires ops message plane (not available in language-only build; use ailang-ops)")
	}
	return pkgSendUpgradeEnvelopeHook(env)
}

func pkgAffectedByCommand(args []string) error {
	fs := flag.NewFlagSet("pkg affected-by", flag.ExitOnError)
	help := fs.Bool("help", false, "Show help")
	jsonOut := fs.Bool("json", false, "Output as JSON")

	if err := parseNormalizedFlags(fs, args); err != nil {
		return err
	}

	if *help || fs.NArg() < 1 {
		fmt.Println("Usage: ailang pkg affected-by <package>[@<version>]")
		fmt.Println()
		fmt.Println("List workspaces that depend on a package.")
		fmt.Println("Scans lockfiles in known workspace directories.")
		fmt.Println()
		fmt.Println("Flags:")
		fmt.Println("  --json    Output as JSON array")
		fmt.Println()
		fmt.Println("Example:")
		fmt.Println("  ailang pkg affected-by sunholo/auth")
		return nil
	}

	spec := fs.Arg(0)
	pkgName := strings.SplitN(spec, "@", 2)[0]

	affected := findAffectedWorkspaces(pkgName)

	if *jsonOut {
		data, _ := json.MarshalIndent(affected, "", "  ")
		fmt.Println(string(data))
		return nil
	}

	if len(affected) == 0 {
		fmt.Printf("No workspaces found depending on %s\n", pkgName)
		fmt.Println("(Only scans lockfiles in the current workspace)")
		return nil
	}

	fmt.Printf("Workspaces depending on %s:\n", bold(pkgName))
	for _, ws := range affected {
		addr := pkgmsg.ParseInboxAddress(ws)
		fmt.Printf("  %s %s\n", cyan("→"), addr.Name)
	}

	return nil
}

// findAffectedWorkspaces finds workspaces that depend on a package
// by scanning the current workspace's lockfile.
func findAffectedWorkspaces(pkgName string) []string {
	cwd, err := os.Getwd()
	if err != nil {
		return nil
	}

	// Check if current workspace depends on this package
	lf, err := pkg.LoadLockFile(cwd)
	if err != nil {
		return nil
	}

	for _, lp := range lf.Packages {
		if lp.Name == pkgName {
			// Current workspace depends on this package
			manifest, mErr := pkg.LoadManifest(cwd)
			if mErr != nil {
				return []string{pkgmsg.FormatWorkspaceInbox("current")}
			}
			return []string{pkgmsg.FormatWorkspaceInbox(manifest.Package.Name)}
		}
	}

	return nil
}

// msgStoreMode says what a package command does when confinement forbids the
// store: a write (publish, notify-upgrade) refuses; a best-effort read
// (lock's silent-ratchet check) is skipped, and the caller says so (D7).
type msgStoreMode int

const (
	msgStoreWrite msgStoreMode = iota
	msgStoreBestEffort
)

// errSkippedConfined is a best-effort open declined under confinement.
var errSkippedConfined = errors.New("messaging store skipped (confined)")

// Ops-registered package messaging hooks (M-PLATFORM-SPLIT S8).
// Wired by cmd/ailang/ops_pkg_hooks.go in default builds; nil in -tags ailang_lang.
var (
	pkgEmitPublishMessagesHook func(manifest *pkg.PackageManifest, cwd, contentHash, interfaceHash string, signatures []string)
	pkgSendUpgradeEnvelopeHook func(env *pkgmsg.PackageMessageEnvelope) error
	pkgCheckRatchetInboxHook   func(changed []pkg.ResolvedPackage, prevVersions map[string]string)
)
