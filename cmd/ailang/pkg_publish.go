package main

import (
	"bytes"
	"context"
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
	"github.com/sunholo-data/ailang/internal/messaging"
	"github.com/sunholo-data/ailang/internal/pkg"
	"github.com/sunholo-data/ailang/internal/pubsub"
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
// This is best-effort — failures are logged but don't block the publish.
func emitPublishMessages(manifest *pkg.PackageManifest, cwd, contentHash, interfaceHash string, signatures []string) {
	store, err := openPkgMsgStore(msgStoreWrite)
	if err != nil {
		return // No messaging store available
	}
	defer store.Close()

	pkgName := manifest.Package.Name
	newInfo := messaging.PackageVersionInfo{
		Name:          pkgName,
		Version:       manifest.Package.Version,
		InterfaceHash: interfaceHash,
		ContentHash:   contentHash,
		Effects:       manifest.Effects.Max,
		Exports:       manifest.Exports.Modules,
	}

	// Try to load previous version from lockfile
	var oldInfo messaging.PackageVersionInfo
	lf, err := pkg.LoadLockFile(cwd)
	if err == nil {
		for _, lp := range lf.Packages {
			if lp.Name == pkgName {
				oldInfo = messaging.PackageVersionInfo{
					Name:          lp.Name,
					Version:       lp.Version,
					InterfaceHash: lp.InterfaceHash,
					ContentHash:   lp.ContentHash,
					Effects:       lp.Effects,
					Exports:       lp.Exports,
				}
				break
			}
		}
	}

	recipients := []string{messaging.FormatPackageInbox(pkgName)}

	// Emit upgrade-available
	if msgID, err := messaging.EmitUpgradeAvailable(store, oldInfo, newInfo, recipients); err == nil && msgID != "" {
		fmt.Printf("%s Emitted upgrade-available (ID: %s)\n", green("✓"), msgID)
	}

	// Emit interface-change-notice if interface hash changed
	if msgID, err := messaging.EmitInterfaceChangeNotice(store, oldInfo, newInfo, recipients); err == nil && msgID != "" {
		fmt.Printf("%s Emitted interface-change-notice (ID: %s)\n", green("✓"), msgID)
	}

	// Emit effect-widening-warning if effects expanded
	if msgID, err := messaging.EmitEffectWideningWarning(store, pkgName, oldInfo, newInfo, recipients); err == nil && msgID != "" {
		fmt.Printf("%s Emitted effect-widening-warning (ID: %s)\n", yellow("⚠"), msgID)
	}

	// Supersede older messages
	if count, err := store.SupersedeOlderMessages(pkgName, manifest.Package.Version); err == nil && count > 0 {
		fmt.Printf("%s Superseded %d older message(s)\n", cyan("→"), count)
	}

	// Notify dependent packages (M-PKG-AUTONOMOUS-UPDATES)
	emitDependentNotifications(store, manifest, contentHash, interfaceHash, signatures)
}

// emitDependentNotifications queries the registry index for packages that depend on
// the just-published package and sends them upgrade-available messages.
// Best-effort — failures are logged but don't block the publish.
func emitDependentNotifications(store *messaging.Store, manifest *pkg.PackageManifest, contentHash, interfaceHash string, signatures []string) {
	client := pkg.NewRegistryClient()
	index, err := client.FetchIndex()
	if err != nil {
		// Registry unavailable — skip dependent notifications silently
		return
	}

	pkgName := manifest.Package.Name
	newVersion := manifest.Package.Version

	// Find all packages that list us as a dependency
	dependents := index.FindDependents(pkgName)

	if len(dependents) == 0 {
		return
	}

	// Determine change class from interface hash
	changeClass := "patch"
	// Check if interface hash changed (use the old info from lockfile if available)
	// Interface hash change → minor, same → patch
	lf, lfErr := pkg.LoadLockFile(".")
	if lfErr == nil {
		for _, lp := range lf.Packages {
			if lp.Name == pkgName && lp.InterfaceHash != "" && lp.InterfaceHash != interfaceHash {
				changeClass = "minor"
				break
			}
		}
	}

	// M-PKG-AUTONOMOUS-CASCADE-SAFE M2: Set up the cascade-topic publisher.
	// We dual-write: the legacy inbox path (for backward compat — agents
	// that still poll inboxes will see it but won't act per the M1 template
	// guard), AND the new ailang-cascade Pub/Sub topic with source=cascade
	// attribute (which triggers the agent to actually do the bump).
	//
	// Both writes are best-effort and logged. A failure on either side
	// doesn't abort the publish — the publish has already succeeded; this
	// is dependent notification.
	cascadePublisher := newCascadePublisher()
	defer func() {
		if cascadePublisher != nil {
			cascadePublisher.Stop()
		}
	}()

	rootRef := pkgName + "@" + newVersion

	// Look up previous version + its interface hash from the registry index.
	// Required by the messaging schema validator (upgrade-available demands
	// from_version + from_interface_hash). We pull the second-most-recent
	// version from the index entry and fetch its metadata.json for the hash.
	oldInfo := messaging.PackageVersionInfo{Name: pkgName, Version: pkg.PreviousPublishedVersion(index, pkgName, newVersion)}
	if oldInfo.Version != "" {
		if oldMeta, mErr := client.FetchMetadata(pkgName, oldInfo.Version); mErr == nil && oldMeta != nil {
			oldInfo.InterfaceHash = oldMeta.InterfHash
			oldInfo.ContentHash = oldMeta.ContentHash
			// M-PKG-CASCADE-DETERMINISTIC-FIRST: also pull effects + exports
			// so the cascade envelope can carry the old/new ceiling deltas
			// for the cloud coordinator's deterministic dispatcher.
			oldInfo.Effects = oldMeta.Manifest.EffectsMax
			oldInfo.Exports = oldMeta.Manifest.Exports
			// M-PKG-PARALLEL-AGENTS C4: the previous version's v2 signature set,
			// so the class is measured (A/B/C/U) instead of assumed from hashes.
			oldInfo.Signatures = oldMeta.InterfaceSignatures
		}
	}

	// Populate the new dep's Effects + Exports from the manifest we just published.
	depEffects := manifest.Effects.Max
	depExports := manifest.Exports.Modules

	for _, depName := range dependents {
		recipients := []string{messaging.FormatPackageInbox(depName)}
		depInfo := messaging.PackageVersionInfo{
			Name:          pkgName,
			Version:       newVersion,
			InterfaceHash: interfaceHash,
			ContentHash:   contentHash,
			Effects:       depEffects,
			Exports:       depExports,
			Signatures:    signatures,
		}
		msgID, err := messaging.EmitUpgradeAvailable(store, oldInfo, depInfo, recipients)
		if err == nil && msgID != "" {
			fmt.Printf("%s Notified dependent %s (ID: %s, class: %s, legacy inbox)\n", cyan("→"), depName, msgID, changeClass)
		} else if err != nil {
			fmt.Printf("%s Legacy inbox notify failed for %s: %v\n", yellow("⚠"), depName, err)
		}

		// Cascade-topic publish (M-PKG-AUTONOMOUS-CASCADE-SAFE M2).
		// Decoupled from the legacy inbox path: this is the authoritative,
		// IAM-restricted path that agents act on. If legacy inbox failed,
		// fabricate a stable correlation ID so the cascade still fires.
		cascadeMsgID := msgID
		if cascadeMsgID == "" {
			cascadeMsgID = fmt.Sprintf("cascade-%s-%s", strings.ReplaceAll(rootRef, "/", "_"), strings.ReplaceAll(depName, "/", "_"))
		}
		if cascadePublisher != nil {
			ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
			attrs := pubsub.MessageAttributes{
				Inbox:       messaging.FormatPackageInbox(depName),
				FromAgent:   "coordinator",
				Category:    changeClass,
				MessageType: "upgrade-available",
			}
			// M-PKG-CASCADE-DETERMINISTIC-FIRST: pass the full envelope so the
			// cloud coordinator can decide deterministic-bump vs AI-escalation
			// without fetching from a separate store. Map our local change-class
			// labels to the schema's A/B/C taxonomy.
			schemaClass := mapChangeClassToSchema(changeClass, oldInfo, depInfo)
			env := &pubsub.CascadeEnvelopeFields{
				RootPackage:       rootRef,
				ChangeClass:       schemaClass,
				FromVersion:       oldInfo.Version,
				ToVersion:         depInfo.Version,
				FromInterfaceHash: oldInfo.InterfaceHash,
				ToInterfaceHash:   depInfo.InterfaceHash,
				FromContentHash:   oldInfo.ContentHash,
				ToContentHash:     depInfo.ContentHash,
				EffectsWidened:    effectsWidened(oldInfo.Effects, depInfo.Effects),
				PrevEffectCeiling: oldInfo.Effects,
				NewEffectCeiling:  depInfo.Effects,
			}
			if cascadeErr := cascadePublisher.PublishCascadeWithEnvelope(ctx, cascadeMsgID, attrs, env); cascadeErr != nil {
				fmt.Printf("%s Cascade publish failed for %s: %v\n", yellow("⚠"), depName, cascadeErr)
			} else {
				fmt.Printf("%s Cascade-topic notification published for %s (root=%s, class=%s)\n", cyan("→"), depName, rootRef, schemaClass)
			}
			cancel()
		}
	}
}

// mapChangeClassToSchema converts the publish-flow change class label
// ("patch"/"minor"/"major") to the M-PKG-MSG schema taxonomy ("A"/"B"/"C")
// the cloud coordinator's deterministic dispatcher uses.
//
// Mapping:
//
//	A → content change only (interface hash unchanged)
//	B → interface changed AND new module exports added (purely additive at module level)
//	C → interface hash changed but module exports unchanged or shrunk
//	    (a function may have been removed/changed; without function-level diff,
//	    treat conservatively as breaking so the AI is invoked to verify)
//
// The conservative C-on-any-interface-change rule mirrors the original
// classifyChange in internal/messaging/pkg_events.go, with B reserved for
// the rare module-add case the wrapper can prove safe.
func mapChangeClassToSchema(localClass string, oldInfo, newInfo messaging.PackageVersionInfo) string {
	// M-PKG-PARALLEL-AGENTS C4: once either side carries a signature set the
	// class is MEASURED by the same classifier the inbox message uses, so the
	// two channels cannot disagree (a one-sided pair is U, review). This must
	// come before the hash check: contracts are deliberately absent from the
	// interface hash (D7), so equal hashes say nothing about a contract change.
	if len(oldInfo.Signatures) > 0 || len(newInfo.Signatures) > 0 {
		return messaging.ClassifyVersionChange(oldInfo, newInfo)
	}
	return legacyChangeClass(oldInfo, newInfo)
}

// legacyChangeClass is the pre-signature heuristic, kept for pairs where
// neither side has v2 signature metadata.
func legacyChangeClass(oldInfo, newInfo messaging.PackageVersionInfo) string {
	if oldInfo.InterfaceHash == "" || oldInfo.InterfaceHash == newInfo.InterfaceHash {
		return "A" // Content-only change
	}
	// Effects widening is always breaking (consumers may not declare new effects).
	if effectsWidened(oldInfo.Effects, newInfo.Effects) {
		return "C"
	}
	// Module-level export removal is definitely breaking.
	if exportsRemoved(oldInfo.Exports, newInfo.Exports) {
		return "C"
	}
	// New modules added with no removals → additive at module level.
	// Note: this is permissive — a new module could still hide a function-level
	// removal in an unchanged module. For now we trust the +module case.
	if len(newInfo.Exports) > len(oldInfo.Exports) {
		return "B"
	}
	// Interface hash changed but module exports list is unchanged. Without
	// signatures we cannot tell "added function" from "removed function", so
	// assume breaking: the AI escalates and confirms or repairs.
	return "C"
}

// effectsWidened mirrors messaging.effectsWidened (which is unexported).
// Returns true when newEffects contains any effect not present in oldEffects.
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

// newCascadePublisher constructs a Pub/Sub publisher targeting the cascade
// topic. Returns nil (with no error logged) when running outside cloud mode
// or when no cloud project resolves — the legacy inbox path still fires in
// those cases. This keeps `ailang publish` working unchanged for local
// laptop use.
func newCascadePublisher() *pubsub.Publisher {
	// #1720: Pub/Sub is network authority. The legacy inbox path is gated by
	// openPkgMsgStore; this publisher must not dial out either.
	if err := pkg.Require(pkg.AuthNetwork, "publishing cascade notifications", pkg.OperatorRemedy); err != nil {
		fmt.Fprintf(os.Stderr, "note: cascade topic skipped: %v\n", err)
		return nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	projectID, err := config.CloudProject(ctx)
	if err != nil {
		return nil
	}
	prefix := pubsub.TopicPrefixFromEnv()
	client, err := pubsub.NewClient(ctx, projectID, prefix)
	if err != nil {
		fmt.Printf("%s Cascade publisher init failed: %v (continuing without cascade topic)\n", yellow("⚠"), err)
		return nil
	}
	return pubsub.NewPublisher(client)
}
