package main

import (
	"bytes"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/sunholo-data/ailang/internal/config"
	"github.com/sunholo-data/ailang/internal/pkg"
	"github.com/sunholo-data/ailang/internal/pkgmsg"
)

const defaultPublishTimeout = 10 * time.Minute

func resolvePublishTimeout(flagVal string) (time.Duration, error) {
	raw := strings.TrimSpace(flagVal)
	source := "--timeout"
	if raw == "" {
		raw = strings.TrimSpace(config.PublishTimeout())
		source = config.EnvPublishTimeout
	}
	if raw == "" {
		return defaultPublishTimeout, nil
	}
	d, err := time.ParseDuration(raw)
	if err != nil || d <= 0 {
		return 0, fmt.Errorf("invalid %s %q: expected a positive Go duration such as 10m", source, raw)
	}
	return d, nil
}

func pkgPublishCommand(args []string) error {
	flagSet := flag.NewFlagSet("publish", flag.ExitOnError)
	helpFlag := flagSet.Bool("help", false, "Show help")
	keyFileFlag := flagSet.String("key-file", "", "Read publisher key from an explicit protected file (macOS/Linux)")
	dryRunFlag := flagSet.Bool("dry-run", false, "Create tarball but don't upload")
	timeoutFlag := flagSet.String("timeout", "", "HTTP upload/validation timeout (e.g. 10m; overrides AILANG_PUBLISH_TIMEOUT, default 10m)")
	allowDottedToolNames := flagSet.Bool("allow-dotted-tool-names", false,
		"Migration grace: downgrade the M-EXT-AUTHOR-DX naming gate from error to warning. Removed in v0.21.0.")

	if err := parseNormalizedFlags(flagSet, args); err != nil {
		return err
	}

	if *helpFlag {
		fmt.Println("Usage: ailang publish [--key-file PATH] [--dry-run] [--timeout DURATION] [--allow-dotted-tool-names]")
		fmt.Println()
		fmt.Println("Publish the current package to the AILANG registry.")
		fmt.Println("Reads ailang.toml, creates a tarball, and uploads to the validation service.")
		fmt.Println()
		fmt.Println("Flags:")
		fmt.Println("  --key-file PATH              Protected publisher key file (macOS/Linux, owner-only 0400/0600)")
		fmt.Println("  --dry-run                    Create tarball and show what would be published, without uploading")
		fmt.Println("  --timeout DURATION           Upload/validation timeout (default: 10m, or $AILANG_PUBLISH_TIMEOUT)")
		fmt.Println("  --allow-dotted-tool-names    Downgrade naming-gate errors to warnings (Bedrock-incompatible names")
		fmt.Println("                               like 'ctx.execute' rejected by default; one-cycle migration grace, removed in v0.21.0)")
		fmt.Println()
		fmt.Println("Registry: $AILANG_REGISTRY (default: https://storage.googleapis.com/ailang-registry)")
		return nil
	}

	publishTimeout, err := resolvePublishTimeout(*timeoutFlag)
	if err != nil {
		return err
	}

	fileSelected := false
	flagSet.Visit(func(f *flag.Flag) {
		if f.Name == "key-file" {
			fileSelected = true
		}
	})
	credential, err := resolvePublishCredential(*keyFileFlag, fileSelected, *dryRunFlag)
	if err != nil {
		return err
	}
	if credential.fromEnv {
		fmt.Fprintln(os.Stderr, "Warning: AILANG_REGISTRY_API_KEY is inherited by publishing subprocesses. Prefer --key-file and avoid shell startup exports.")
	}

	cwd, err := os.Getwd()
	if err != nil {
		return fmt.Errorf("failed to get working directory: %w", err)
	}

	manifest, err := pkg.LoadManifest(cwd)
	if err != nil {
		return fmt.Errorf("no ailang.toml found: %w\nRun 'ailang init package' first", err)
	}

	fmt.Printf("Publishing %s@%s...\n", manifest.Package.Name, manifest.Package.Version)

	// Warn if ailang version constraint is missing
	if manifest.Package.AILANG == "" {
		constraint := pkg.FormatVersionConstraint(Version)
		fmt.Printf("%s No ailang version constraint in ailang.toml\n", yellow("⚠"))
		if constraint != "" {
			fmt.Printf("  Consider adding: ailang = %q\n", constraint)
		}
	}

	// Rewrite path deps to registry versions in ailang.toml before creating tarball.
	// Published packages must reference dependencies by registry version, not local paths.
	// We save and restore the original so the developer's local file isn't permanently changed.
	tomlPath := filepath.Join(cwd, pkg.ManifestFile)
	originalToml, _ := os.ReadFile(tomlPath)

	if pathDepsRewritten, err := rewritePathDepsForPublish(cwd, manifest); err != nil {
		return fmt.Errorf("failed to rewrite path deps: %w", err)
	} else if pathDepsRewritten {
		// Restore original after tarball creation (deferred)
		defer os.WriteFile(tomlPath, originalToml, 0644)
		// Reload manifest after rewrite
		manifest, err = pkg.LoadManifest(cwd)
		if err != nil {
			return fmt.Errorf("failed to reload manifest after path dep rewrite: %w", err)
		}
	}

	// M-EXT-PORTABILITY-GATE (v0.19.0): verify declared assets exist before
	// shipping a tarball whose runtime assetPath() lookups would all return Err.
	if err := pkg.VerifyDeclaredAssets(cwd, manifest); err != nil {
		return fmt.Errorf("asset validation failed: %w", err)
	}

	// M-PKG-BIN-ENTRYPOINTS (v0.40.0): every [bin] command must resolve to a
	// file that exports its entry, or `ailang install` would shim a command
	// that fails at first use.
	if err := pkg.VerifyBinEntrypoints(cwd, manifest); err != nil {
		return fmt.Errorf("[bin] validation failed: %w", err)
	}

	// M-PKG-QUALITY-LADDER M3: the same quality report the validator will
	// compute — compile, Z3 contracts, signature identity (v2) — plus the
	// attested checks only this machine runs: tests and the
	// M-EXT-PORTABILITY-GATE _smoke.ail (v0.19.0), which stays a hard local
	// gate (PUB015 / PUB014 for extension packages). Any gate refuses here,
	// before a tarball is built, with the same PUB code the validator would
	// have returned.
	_, inputs, err := measurePackageQuality(cwd, qualityMeasureOptions{RunAttested: true, Z3Timeout: 5 * time.Second})
	if err != nil {
		return err
	}
	report := pkg.BuildQualityReport(manifest, pkg.ModePublisher, inputs, false)
	printQualityHuman(report)
	if report.HasGates() {
		return fmt.Errorf("publish blocked by %d quality gate(s) — see PUB codes above (ailang pkg quality --json . for the report)", len(report.Gates))
	}

	// Create tarball (uses the rewritten ailang.toml with registry deps)
	tarballData, err := pkg.CreateTarball(cwd)
	if err != nil {
		return fmt.Errorf("failed to create package tarball: %w", err)
	}

	tarballHash := pkg.TarballHash(tarballData)
	contentHash, _ := pkg.ContentHash(cwd)
	interfaceHash := inputs.InterfaceHashV1
	// The validator recomputes the v2 identity and refuses (PUB005) if the
	// two binaries disagree; in shadow mode (D6) a local build failure is a
	// badge on both sides, not a refusal.
	v2Hash := inputs.InterfaceHashV2

	fmt.Println()
	printPublishDigests(os.Stdout, len(tarballData), tarballHash, contentHash, interfaceHash, v2Hash)
	fmt.Printf("  Exports: %v\n", manifest.Exports.Modules)
	fmt.Printf("  Effects: %v\n", manifest.Effects.Max)

	if *dryRunFlag {
		fmt.Printf("\n%s Dry run complete. Tarball ready but not uploaded. Publishing credentials were not loaded or verified.\n", yellow("⚠"))
		return nil
	}

	// Upload to validator
	validatorURL := registryValidatorURL()

	fmt.Printf("  Uploading to %s...\n", validatorURL)

	if err := uploadTarballWithTimeout(validatorURL+"/publish", tarballData, *allowDottedToolNames, v2Hash, inputs.Attested, credential.key, publishTimeout); err != nil {
		return err
	}

	fmt.Printf("%s Published %s@%s\n", green("✓"), manifest.Package.Name, manifest.Package.Version)

	// Auto-emit package coordination messages (M-PKG-MSG)
	emitPublishMessages(manifest, cwd, contentHash, interfaceHash, inputs.Signatures)

	return nil
}

// printPublishDigests prints the identity about to become permanent. The
// digests are printed in full: publishing is immutable and --dry-run is the
// last reversible moment to confirm them, so a truncated digest would only
// look like verification (#636).
func printPublishDigests(w io.Writer, tarballBytes int, tarballHash, contentHash, interfaceHash, interfaceHashV2 string) {
	fmt.Fprintf(w, "  Tarball: %d bytes\n", tarballBytes)
	fmt.Fprintf(w, "  Tarball hash: %s\n", tarballHash)
	fmt.Fprintf(w, "  Content hash: %s\n", contentHash)
	fmt.Fprintf(w, "  Interface hash: %s\n", interfaceHash)
	if interfaceHashV2 != "" {
		fmt.Fprintf(w, "  Interface hash (v2): %s\n", interfaceHashV2)
	}
}

// rewritePathDepsForPublish replaces path dependencies in ailang.toml with
// registry version strings. Published packages must not contain path deps
// since consumers won't have the local filesystem layout.
//
// Returns true if any deps were rewritten.
func rewritePathDepsForPublish(dir string, _ *pkg.PackageManifest) (bool, error) {
	rewrites, err := pkg.RewritePathDeps(dir, dir)
	if err != nil {
		return false, err
	}
	for _, rewrite := range rewrites {
		fmt.Printf("  %s Rewrote dep %s: path %q → registry %s\n", cyan("→"), rewrite.Name, rewrite.Path, rewrite.Version)
	}
	return len(rewrites) != 0, nil
}

func uploadTarball(url string, tarballData []byte, allowDottedToolNames bool, interfaceHashV2 string, attested *pkg.AttestedBlock, apiKey string) error {
	return uploadTarballWithTimeout(url, tarballData, allowDottedToolNames, interfaceHashV2, attested, apiKey, defaultPublishTimeout)
}

func uploadTarballWithTimeout(url string, tarballData []byte, allowDottedToolNames bool, interfaceHashV2 string, attested *pkg.AttestedBlock, apiKey string, timeout time.Duration) (resultErr error) {
	defer func() { resultErr = redactPublishError(resultErr, apiKey) }()
	if err := pkg.Require(pkg.AuthNetwork, "uploading to the registry", pkg.OperatorRemedy); err != nil {
		return err
	}
	if apiKey == "" {
		return fmt.Errorf("publish upload requires a selected credential")
	}
	var buf bytes.Buffer
	writer := multipart.NewWriter(&buf)

	part, err := writer.CreateFormFile("package", "package.tar.gz")
	if err != nil {
		return fmt.Errorf("failed to create form file: %w", err)
	}
	if _, err := part.Write(tarballData); err != nil {
		return fmt.Errorf("failed to write tarball to form: %w", err)
	}
	// M-PKG-QUALITY-LADDER M3: what THIS machine executed (tests, smoke).
	// The validator banks it stamped with the key owner and never gates on it.
	if attested != nil {
		if data, jErr := json.Marshal(attested); jErr == nil {
			_ = writer.WriteField(pkg.AttestedFormField, string(data))
		}
	}
	if err := writer.Close(); err != nil {
		return err
	}

	if timeout <= 0 {
		timeout = defaultPublishTimeout
	}
	client := pkg.HTTPClient("uploading to the registry", timeout)
	req, err := http.NewRequest("POST", url, &buf)
	if err != nil {
		return fmt.Errorf("failed to create upload request: %w", err)
	}
	req.Header.Set("Content-Type", writer.FormDataContentType())

	// The invocation selected and froze this value before package subprocesses.
	req.Header.Set("X-API-Key", apiKey)

	// M-EXT-AUTHOR-DX M3 (v0.20.1): downgrade naming-gate errors to warnings
	// during the v0.20.x migration window for packages that still advertise
	// Bedrock-incompatible names (e.g. dotted aliases like "ctx.execute").
	if allowDottedToolNames {
		req.Header.Set("X-Allow-Dotted-Tool-Names", "true")
	}
	// M-PKG-QUALITY-LADDER M2: version-skew guard input (empty when the
	// local build failed — the validator then has nothing to compare).
	if interfaceHashV2 != "" {
		req.Header.Set("X-Interface-Hash-V2", interfaceHashV2)
		req.Header.Set(pkg.PublisherVersionHeader, Version)
	}

	resp, err := client.Do(req)
	if err != nil {
		return fmt.Errorf("upload failed: %w", err)
	}
	defer resp.Body.Close()

	body, _ := io.ReadAll(resp.Body)

	switch resp.StatusCode {
	case http.StatusOK:
		return nil
	case http.StatusConflict:
		return fmt.Errorf("version already published (immutable). Bump the version in ailang.toml")
	case http.StatusBadRequest:
		return fmt.Errorf("validation failed:\n%s", string(body))
	case http.StatusForbidden:
		return fmt.Errorf("not authorized to publish to this namespace")
	case http.StatusUnprocessableEntity:
		return fmt.Errorf("registry validator stopped the check:\n%s", string(body))
	case http.StatusServiceUnavailable, http.StatusBadGateway:
		return fmt.Errorf("publish failed (HTTP %d): %s\nThe validator instance went away mid-request, which usually means it ran out of memory or crashed; nothing was published. Retry once; if it repeats, report it to AILANG core with the package and version", resp.StatusCode, string(body))
	default:
		return fmt.Errorf("publish failed (HTTP %d): %s", resp.StatusCode, string(body))
	}
}

// emitPublishMessages auto-emits package coordination messages after a successful publish.
// Delegates to the ops-registered hook (M-PLATFORM-SPLIT S8); in language-only
// builds (-tags ailang_lang), prints an explicit notice to stderr rather than
// silently dropping notifications.
func emitPublishMessages(manifest *pkg.PackageManifest, cwd, contentHash, interfaceHash string, signatures []string) {
	if pkgEmitPublishMessagesHook == nil {
		fmt.Fprintln(os.Stderr, "note: package publish notifications not sent (not available in language-only build; use ailang-ops)")
		return
	}
	pkgEmitPublishMessagesHook(manifest, cwd, contentHash, interfaceHash, signatures)
}

// mapChangeClassToSchema converts the publish-flow change class label
// ("patch"/"minor"/"major") to the M-PKG-MSG schema taxonomy ("A"/"B"/"C")
// the cloud coordinator's deterministic dispatcher uses.
func mapChangeClassToSchema(localClass string, oldInfo, newInfo pkgmsg.PackageVersionInfo) string {
	if len(oldInfo.Signatures) > 0 || len(newInfo.Signatures) > 0 {
		return pkgmsg.ClassifyVersionChange(oldInfo, newInfo)
	}
	return legacyChangeClass(oldInfo, newInfo)
}

// legacyChangeClass is the pre-signature heuristic, kept for pairs where
// neither side has v2 signature metadata.
func legacyChangeClass(oldInfo, newInfo pkgmsg.PackageVersionInfo) string {
	if oldInfo.InterfaceHash == "" || oldInfo.InterfaceHash == newInfo.InterfaceHash {
		return "A" // Content-only change
	}
	if effectsWidened(oldInfo.Effects, newInfo.Effects) {
		return "C"
	}
	if exportsRemoved(oldInfo.Exports, newInfo.Exports) {
		return "C"
	}
	if len(newInfo.Exports) > len(oldInfo.Exports) {
		return "B"
	}
	return "C"
}

// effectsWidened returns true when newEffects contains any effect not present in oldEffects.
func effectsWidened(oldEffects, newEffects []string) bool {
	if len(oldEffects) == 0 && len(newEffects) > 0 {
		return true
	}
	old := make(map[string]bool, len(oldEffects))
	for _, e := range oldEffects {
		old[e] = true
	}
	for _, e := range newEffects {
		if !old[e] {
			return true
		}
	}
	return false
}

// exportsRemoved returns true when any export from oldExports is missing
// from newExports (a removal — definitely breaking).
func exportsRemoved(oldExports, newExports []string) bool {
	newSet := make(map[string]bool, len(newExports))
	for _, e := range newExports {
		newSet[e] = true
	}
	for _, e := range oldExports {
		if !newSet[e] {
			return true
		}
	}
	return false
}
