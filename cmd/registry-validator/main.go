// Registry Validator — AILANG package registry quality gate.
//
// Receives package tarballs via POST /publish, validates them
// (compile, effects, contracts), and uploads to GCS if valid.
//
// Environment:
//
//	REGISTRY_BUCKET  — GCS bucket name (required)
//	PORT             — HTTP port (default: 8080)
//	GOOGLE_CLOUD_PROJECT — GCP project (for GCS auth)
//	REGISTRY_API_KEY — superuser key (scope "*"; mints scoped keys)
//	FIRESTORE_DATABASE — Firestore db holding scoped keys (unset → superuser only)
//	FIRESTORE_KEYS_COLLECTION — collection name (default: ailang_registry_keys)
package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"cloud.google.com/go/storage"
	"github.com/sunholo-data/ailang/internal/config"
	"github.com/sunholo-data/ailang/internal/pkg"
	"github.com/sunholo-data/ailang/internal/stdlibhistory"
	"github.com/sunholo-data/ailang/internal/strutil"
)

const cacheTTL = 5 * time.Minute

// maxPublishBodyBytes caps a /publish request body: the tarball limit
// (pkg.MaxTarballBytes, see internal/pkg/tarball_limits.go) plus 1 MiB for
// the multipart envelope.
const maxPublishBodyBytes = pkg.MaxTarballBytes + 1<<20

func main() {
	port := config.Port()
	if port == "" {
		port = "8080"
	}

	var capSource string
	checkRSSCap, capSource = instanceRSSCap(os.ReadFile)
	log.Printf("check memory cap %s (%s)", mib(checkRSSCap), capSource)

	bucket := config.RegistryBucket()
	if bucket == "" {
		log.Fatal("REGISTRY_BUCKET environment variable is required")
	}

	ctx := context.Background()
	gcsClient, err := storage.NewClient(ctx)
	if err != nil {
		log.Fatalf("Failed to create GCS client: %v", err)
	}
	defer gcsClient.Close()

	bucketHandle := gcsClient.Bucket(bucket)
	v := &validator{
		bucket:     bucketHandle,
		bucketName: bucket,
		apiKey:     config.RegistryServiceAPIKey(),
		cache:      newRegistryCache(bucketHandle, cacheTTL),
	}

	// Scoped keys (M-PKG-MULTI-NAMESPACE-AUTH). Without FIRESTORE_DATABASE the
	// validator runs superuser-only and says so on every scoped-key request.
	if db := config.FirestoreDatabase(); db != "" {
		col := config.FirestoreKeysCollection()
		project, err := config.CloudProject(ctx)
		if err != nil {
			log.Fatalf("Scoped keys need a cloud project: %v", err)
		}
		ks, err := newFirestoreKeyStore(ctx, project, db, col)
		if err != nil {
			log.Fatalf("Failed to create Firestore key store (db=%s): %v", db, err)
		}
		v.keys = ks
		log.Printf("Scoped keys enabled (firestore db=%s collection=%s)", db, col)
	} else {
		log.Printf("FIRESTORE_DATABASE unset — scoped keys disabled, superuser key only")
	}

	http.HandleFunc("/publish", v.handlePublish)
	http.HandleFunc("/unpublish", v.handleUnpublish)
	http.HandleFunc("/rebuild-index", v.handleRebuildIndex)
	http.HandleFunc("/admin/keys", v.handleAdminKeys)
	http.HandleFunc("/admin/keys/", v.handleAdminKeys)
	http.HandleFunc("/health", handleHealth)
	http.HandleFunc("/version", handleVersion)

	// Read-only API for package explorer website
	http.HandleFunc("/api/packages", corsMiddleware(v.handleAPIPackages))
	http.HandleFunc("/api/packages/", corsMiddleware(v.handleAPIPackageDetail))
	http.HandleFunc("/api/stats", corsMiddleware(v.handleAPIStats))

	log.Printf("Registry validator listening on :%s (bucket: %s)", port, bucket)
	log.Fatal(http.ListenAndServe(":"+port, nil))
}

type validator struct {
	bucket     *storage.BucketHandle
	bucketName string
	apiKey     string   // superuser key; if set, every write requires a key
	keys       keyStore // scoped keys; nil → superuser only
	cache      *registryCache

	// v2Streak counts consecutive publishes whose signature identity built
	// cleanly — the D6 shadow-mode readout (M-PKG-QUALITY-LADDER). Per
	// instance and in memory: it is a readout, not a ledger; the durable
	// record is interface_v2_error on each metadata.json.
	v2Mu     sync.Mutex
	v2Streak int
	v2Fails  int
}

// recordV2Outcome updates the shadow-mode streak after a publish attempt.
func (v *validator) recordV2Outcome(ok bool) {
	v.v2Mu.Lock()
	defer v.v2Mu.Unlock()
	if ok {
		v.v2Streak++
	} else {
		v.v2Streak = 0
		v.v2Fails++
	}
}

// v2Outcomes returns (clean streak, total failures) since this instance started.
func (v *validator) v2Outcomes() (int, int) {
	v.v2Mu.Lock()
	defer v.v2Mu.Unlock()
	return v.v2Streak, v.v2Fails
}

// validatorBuildVersion is set at build time via -ldflags.
// Falls back to git describe at runtime if not set.
var validatorBuildVersion = "dev"

func handleHealth(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	w.Write([]byte(`{"status":"ok"}`))
}

func handleVersion(w http.ResponseWriter, r *http.Request) {
	ailangVer := getAilangVersion()
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]string{
		"validator": validatorBuildVersion,
		"ailang":    ailangVer,
		"features":  "check-package,path-dep-rewrite,relative-imports,type-alias-propagation",
	})
}

func (v *validator) handlePublish(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}

	// Step 0: Reject unkeyed requests before reading the body. The scope
	// check has to wait for the manifest (Step 5) — the package name is in it.
	ctx := r.Context()
	if v.apiKey != "" {
		if _, aerr := v.authenticate(ctx, r); aerr != nil {
			jsonError(w, aerr.status, "%s", aerr.msg)
			return
		}
	}

	// Step 1: Read tarball from multipart form. The body is capped before it
	// is parsed: ParseMultipartForm's argument only bounds what it keeps in
	// memory and spills the rest to /tmp, which on Cloud Run is memory too.
	r.Body = http.MaxBytesReader(w, r.Body, maxPublishBodyBytes)
	if err := r.ParseMultipartForm(maxPublishBodyBytes); err != nil {
		var tooBig *http.MaxBytesError
		if errors.As(err, &tooBig) {
			jsonError(w, http.StatusRequestEntityTooLarge,
				"publish request body exceeds %d bytes: the package tarball limit is %d MiB (pkg.MaxTarballBytes)",
				maxPublishBodyBytes, pkg.MaxTarballBytes>>20)
			return
		}
		jsonError(w, http.StatusBadRequest, "Failed to parse multipart form: %v", err)
		return
	}

	file, _, err := r.FormFile("package")
	if err != nil {
		jsonError(w, http.StatusBadRequest, "Missing 'package' field in form data")
		return
	}
	defer file.Close()

	tarballData, err := io.ReadAll(io.LimitReader(file, pkg.MaxTarballBytes+1))
	if err != nil {
		jsonError(w, http.StatusBadRequest, "Failed to read tarball: %v", err)
		return
	}
	if err := pkg.CheckTarballSize(int64(len(tarballData))); err != nil {
		jsonError(w, http.StatusRequestEntityTooLarge, "%v", err)
		return
	}

	// Step 2: Extract to temp dir
	tempDir, err := os.MkdirTemp("", "ailang-validate-*")
	if err != nil {
		jsonError(w, http.StatusInternalServerError, "Failed to create temp dir: %v", err)
		return
	}
	defer os.RemoveAll(tempDir)

	if err := pkg.ExtractTarball(tarballData, tempDir); err != nil {
		var limitErr *pkg.TarballLimitError
		if errors.As(err, &limitErr) {
			log.Printf("publish refused: %v", err)
			jsonError(w, http.StatusRequestEntityTooLarge, "%v", err)
			return
		}
		jsonError(w, http.StatusBadRequest, "Invalid tarball: %v", err)
		return
	}

	// Step 3: Parse ailang.toml
	manifest, err := pkg.LoadManifest(tempDir)
	if err != nil {
		jsonError(w, http.StatusBadRequest, "Invalid manifest: %v", err)
		return
	}

	name := manifest.Package.Name
	version := manifest.Package.Version
	publishStart := time.Now()
	log.Printf("Validating %s@%s", name, version)

	parts := strings.SplitN(name, "/", 2)
	if len(parts) != 2 {
		jsonError(w, http.StatusBadRequest, "Invalid package name: %s (must be vendor/name)", name)
		return
	}

	// Step 4: Check immutability — reject if version already exists
	metaPath := fmt.Sprintf("packages/%s/%s/%s/metadata.json", parts[0], parts[1], version)
	if v.bucket != nil {
		_, err = v.bucket.Object(metaPath).Attrs(ctx)
		if err == nil {
			jsonError(w, http.StatusConflict, "Version %s@%s already published (immutable)", name, version)
			return
		}
	}

	// Step 5: Namespace auth — the key's scopes must cover this package name.
	// Superuser publishes keep the client-declared identity; scoped keys stamp
	// the key owner so metadata records WHO published.
	publishedBy := r.Header.Get("X-Publisher-Identity")
	if v.apiKey != "" {
		p, aerr := v.authorizeWrite(ctx, r, name)
		if aerr != nil {
			jsonError(w, aerr.status, "%s", aerr.msg)
			return
		}
		if !p.isSuperuser() {
			publishedBy = p.Owner
		}
	}

	// Step 5.5: Provider-safe tool name validation (M-EXT-AUTHOR-DX M3,
	// v0.20.1). Reject publish if any advertised tool name contains
	// characters that Anthropic Bedrock + Vertex AI reject at the
	// tools[].custom.name validator (only [A-Za-z0-9_] survives). The
	// `--allow-dotted-tool-names` flag on the publisher side sends the
	// X-Allow-Dotted-Tool-Names header to downgrade to a warning during
	// the v0.20.x migration window.
	if r.Header.Get("X-Allow-Dotted-Tool-Names") != "true" {
		if names, badName, reason := validateToolNames(tempDir); badName != "" {
			jsonError(w, http.StatusBadRequest,
				"tool name %q is not provider-safe: %s\n"+
					"Anthropic Bedrock and Vertex AI reject names with characters outside [A-Za-z0-9_].\n"+
					"Suggestion: rename to %q (underscores) or %q (PascalCase).\n"+
					"Override (migration grace, v0.20.x only): publish with --allow-dotted-tool-names.\n"+
					"All advertised tool names scanned: %s",
				badName, reason, suggestSafeName(badName, "_"), suggestSafeName(badName, ""), strings.Join(names, ", "))
			return
		}
	}

	// Step 5.6: Stdlib floor validation (M-PKG-VERSION-FLOOR-CONTRACT, #2685).
	// Enforced server-side before compile/Z3 so older publisher binaries without
	// the embedded ledger cannot publish packages with stale [package] ailang floors.
	if manifest.Package.AILANG != "" {
		viols, fErr := pkg.AuditStdlibFloor(tempDir, manifest.Package.AILANG)
		if fErr != nil {
			jsonError(w, http.StatusUnprocessableEntity, "PUB027 stdlib floor audit failed: %v", fErr)
			return
		}
		if len(viols) > 0 {
			var lines []string
			for _, viol := range viols {
				lines = append(lines, stdlibhistory.FormatViolation(viol))
			}
			jsonError(w, http.StatusUnprocessableEntity,
				"PUB027 stdlib import below declared floor (%d violation(s)):\n  %s",
				len(viols), strings.Join(lines, "\n  "))
			return
		}
	}

	// Step 5.7: Reject local/git [overrides] server-side (PUB028, #2687).
	if manifest.HasLocalOverrides() {
		jsonError(w, http.StatusUnprocessableEntity,
			"PUB028 package manifest declares local/git [overrides] (%s) — remove local overrides before publishing (not reproducible for consumers)",
			strings.Join(manifest.LocalOverrideNames(), ", "))
		return
	}

	// Step 6: Compile check
	checkStart := time.Now()
	compileOk, compileErr, budgetErr := runAilangCheck(tempDir)
	checkDur := time.Since(checkStart)
	if budgetErr != nil {
		log.Printf("check over budget for %s@%s (check=%s): %v", name, version, checkDur.Round(time.Millisecond), budgetErr)
		jsonError(w, http.StatusUnprocessableEntity, "%v", budgetErr)
		return
	}

	// Step 7: Effect ceiling check (done as part of ailang check)

	if !compileOk {
		jsonError(w, http.StatusBadRequest, "Compilation failed:\n%s", compileErr)
		return
	}

	// Step 8: Contract verification — package-level, decoded from the shared
	// report; a failed RUN is banked as contracts_error, never as zero.
	validation := pkg.ValidationResult{Compiles: true, EffectsValid: true, AILANGVersion: getAilangVersion()}
	verifyStart := time.Now()
	verifyReport, verr := runAilangVerify(tempDir)
	verifyDur := time.Since(verifyStart)
	if verr != nil {
		validation.ContractsError = verr.Error()
		log.Printf("verify --package failed for %s@%s (verify=%s): %v", name, version, verifyDur.Round(time.Millisecond), verr)
	} else {
		validation.ContractsVerified = verifyReport.Verified
		validation.ContractsTotal = verifyReport.Total
		validation.ContractsSkipped = verifyReport.Skipped + verifyReport.Errors
		validation.ContractsCounterexample = verifyReport.Counterexample
	}

	// Step 9: Compute hashes. The v2 (signature-sensitive) identity runs in
	// SHADOW (design D6): it is banked and logged on every publish so the
	// refusal population is measured, but a failure to build it is not yet a
	// refusal. The one thing that IS refused is publisher/validator skew —
	// two binaries disagreeing about a package's identity.
	contentHash, _ := pkg.ContentHash(tempDir)
	interfaceHash := pkg.InterfaceHash(manifest)
	tarballHash := pkg.TarballHash(tarballData)
	v2Start := time.Now()
	v2Limits := pkg.DefaultPublishLimits()
	v2Limits.Overall = 180 * time.Second
	v2Hash, v2Sigs, v2Err := pkg.InterfaceHashV2(ctx, tempDir, manifest, v2Limits)
	v2Dur := time.Since(v2Start)
	if v2Err != nil {
		log.Printf("quality: pkg=%s@%s v2=fail reason=%q (check=%s verify=%s v2=%s total=%s)",
			name, version, v2Err.Error(),
			checkDur.Round(time.Millisecond), verifyDur.Round(time.Millisecond),
			v2Dur.Round(time.Millisecond), time.Since(publishStart).Round(time.Millisecond))
		if ctx.Err() != nil {
			// Client disconnected or Cloud Run request deadline fired — bail
			// before Step 9.5/11 so we never do wasted work on a dead request.
			return
		}
	} else {
		log.Printf("quality: pkg=%s@%s v2=ok signatures=%d contracts=%d/%d (check=%s verify=%s v2=%s)",
			name, version, len(v2Sigs), validation.ContractsVerified, validation.ContractsTotal,
			checkDur.Round(time.Millisecond), verifyDur.Round(time.Millisecond), v2Dur.Round(time.Millisecond))
		if claimed := r.Header.Get("X-Interface-Hash-V2"); claimed != "" && claimed != v2Hash {
			jsonError(w, http.StatusBadRequest, "%s",
				interfaceSkewMessage(claimed, v2Hash, r.Header.Get(pkg.PublisherVersionHeader), getAilangVersion()))
			return
		}
	}
	v.recordV2Outcome(v2Err == nil)

	// Step 9.5: the quality report (M3) — assembled from the measurements
	// above, in ModeServer: tests/smoke are whatever the upload attested,
	// stamped with the key owner, and never a gate here. Server-sourced
	// gates (compile, refuted contracts, stable/frozen ceiling rules) refuse.
	qualityInputs := pkg.QualityInputs{
		CompileOK:        true,
		CompileFiles:     len(manifest.Exports.Modules),
		Verify:           verifyReport,
		VerifyErr:        validation.ContractsError,
		InterfaceHashV1:  interfaceHash,
		InterfaceHashV2:  v2Hash,
		Signatures:       v2Sigs,
		InterfaceV2Err:   errString(v2Err),
		HasAgentDoc:      strutil.FileExists(filepath.Join(tempDir, "AGENT.md")),
		Attested:         decodeAttested(r.FormValue(pkg.AttestedFormField), publishedBy),
		ReleaseGatesHard: pkg.ReleaseGatesHard(getAilangVersion()),
		StrictBytecode:   runAilangStrictBytecode(tempDir),
		// After the compile check: it resolved the dependencies and wrote the lock.
		Licence:              pkg.MeasureLicences(tempDir, manifest),
		AttributionGatesHard: pkg.AttributionGatesHard(getAilangVersion()),
	}
	if vac, vacErr := pkg.AuditVacuousContractsDir(tempDir); vacErr == nil {
		qualityInputs.VacuousContracts = vac
	}
	if agentDoc, readErr := os.ReadFile(filepath.Join(tempDir, "AGENT.md")); readErr == nil {
		qualityInputs.AgentDocContent = string(agentDoc)
	}
	if v.cache == nil {
		qualityInputs.OverlapErr = "registry index cache unavailable"
	} else if index, indexErr := v.cache.GetIndex(r.Context()); indexErr != nil {
		qualityInputs.OverlapErr = indexErr.Error()
	} else {
		qualityInputs.Overlap = pkg.ExportOverlap(index, name, manifest.Exports.Modules)
	}
	changelogNotes, hasChangelog := pkg.ChangelogSection(tempDir, version)
	qualityInputs.ChangelogNotes, qualityInputs.HasChangelogSection = changelogNotes, hasChangelog
	report := pkg.BuildQualityReport(manifest, pkg.ModeServer, qualityInputs, false)
	if report.HasGates() {
		var lines []string
		for _, g := range report.Gates {
			lines = append(lines, g.Code+" "+g.Msg)
		}
		jsonError(w, http.StatusBadRequest, "publish refused by %d quality gate(s):\n%s\nRun `ailang pkg quality --json .` locally for the full report.", len(report.Gates), strings.Join(lines, "\n"))
		return
	}

	// Step 10: Generate metadata.json
	hasAgentDoc := strutil.FileExists(filepath.Join(tempDir, "AGENT.md"))

	meta := pkg.PackageMetadata{
		Schema:              pkg.PackageMetadataSchemaV2,
		Name:                name,
		Version:             version,
		PublishedAt:         time.Now().UTC().Format(time.RFC3339),
		PublishedBy:         publishedBy,
		ContentHash:         contentHash,
		InterfHash:          interfaceHash,
		TarballHash:         tarballHash,
		TarballSize:         int64(len(tarballData)),
		Validation:          validation,
		InterfaceHashV2:     v2Hash,
		InterfaceSignatures: v2Sigs,
		InterfaceV2Error:    errString(v2Err),
		Quality:             report,
		LicenseFiles:        qualityInputs.Licence.Files,
		Manifest: pkg.MetadataManifest{
			Edition:     manifest.Package.Edition,
			AILANG:      manifest.Package.AILANG,
			EffectsMax:  manifest.Effects.Max,
			Exports:     manifest.Exports.Modules,
			Stability:   manifest.Stability.Level,
			AISummary:   getMetaString(manifest.Metadata, "ai_summary"),
			HasAgentDoc: hasAgentDoc,
			Repository:  getMetaString(manifest.Metadata, "repository"),
			Homepage:    getMetaString(manifest.Metadata, "homepage"),
			LicenseURL:  getMetaString(manifest.Metadata, "license_url"),
			License:     manifest.Package.License,
			Attribution: manifest.Attribution,
		},
	}

	metaJSON, err := json.MarshalIndent(meta, "", "  ")
	if err != nil {
		jsonError(w, http.StatusInternalServerError, "Failed to marshal metadata: %v", err)
		return
	}

	// Step 11: Upload to GCS (skip if no bucket configured — dry-run/test mode)
	gcsStart := time.Now()
	if v.bucket != nil {
		tarballGCSPath := fmt.Sprintf("packages/%s/%s/%s/package.tar.gz", parts[0], parts[1], version)

		if err := v.uploadToGCS(ctx, tarballGCSPath, tarballData, "application/gzip"); err != nil {
			jsonError(w, http.StatusInternalServerError, "Failed to upload tarball: %v", err)
			return
		}

		if err := v.uploadToGCS(ctx, metaPath, metaJSON, "application/json"); err != nil {
			jsonError(w, http.StatusInternalServerError, "Failed to upload metadata: %v", err)
			return
		}

		// M-PKG-AUTONOMOUS-UPDATES: Upload AGENT.md as a separate first-class artifact.
		// Makes it directly queryable without downloading the tarball.
		agentMDPath := filepath.Join(tempDir, "AGENT.md")
		if hasAgentDoc {
			agentMDData, err := os.ReadFile(agentMDPath)
			if err == nil {
				gcsAgentPath := fmt.Sprintf("packages/%s/%s/%s/AGENT.md", parts[0], parts[1], version)
				if err := v.uploadToGCS(ctx, gcsAgentPath, agentMDData, "text/markdown"); err != nil {
					log.Printf("Warning: failed to upload AGENT.md: %v", err)
				} else {
					log.Printf("Uploaded AGENT.md as first-class artifact")
				}
			}
		}

		// Update index.json
		if err := v.updateIndex(ctx, manifest, &meta); err != nil {
			log.Printf("WARNING: Failed to update index.json: %v (package uploaded but index stale)", err)
		}
	} else {
		log.Printf("No GCS bucket configured — validation-only mode (no upload)")
	}

	gcsDur := time.Since(gcsStart)
	log.Printf("Published %s@%s (%d bytes, %d/%d contracts verified, check=%s verify=%s v2=%s gcs=%s total=%s)",
		name, version, len(tarballData), validation.ContractsVerified, validation.ContractsTotal,
		checkDur.Round(time.Millisecond), verifyDur.Round(time.Millisecond),
		v2Dur.Round(time.Millisecond), gcsDur.Round(time.Millisecond),
		time.Since(publishStart).Round(time.Millisecond))

	// Invalidate API cache so fresh data is served immediately
	if v.cache != nil {
		v.cache.Invalidate()
	}

	w.Header().Set("Content-Type", "application/json")
	w.Write(metaJSON)
}

// uploadToGCS writes data to a GCS object.
func (v *validator) uploadToGCS(ctx context.Context, path string, data []byte, contentType string) error {
	obj := v.bucket.Object(path)
	writer := obj.NewWriter(ctx)
	writer.ContentType = contentType

	if _, err := io.Copy(writer, bytes.NewReader(data)); err != nil {
		writer.Close()
		return fmt.Errorf("write to %s: %w", path, err)
	}
	return writer.Close()
}

// updateIndex reads index.json, merges the new package entry, and writes back.
// Uses GCS generation preconditions for optimistic locking — retries on conflict.
func (v *validator) updateIndex(ctx context.Context, manifest *pkg.PackageManifest, meta *pkg.PackageMetadata) error {
	const maxRetries = 5
	for attempt := 0; attempt < maxRetries; attempt++ {
		if attempt > 0 {
			// Back off before retry
			time.Sleep(time.Duration(attempt*200) * time.Millisecond)
			log.Printf("Retrying index.json update (attempt %d/%d)", attempt+1, maxRetries)
		}

		err := v.tryUpdateIndex(ctx, manifest, meta)
		if err == nil {
			return nil
		}

		// If the error is a precondition failure (generation mismatch), retry
		if strings.Contains(err.Error(), "conditionNotMet") || strings.Contains(err.Error(), "generation") {
			log.Printf("index.json generation conflict, retrying: %v", err)
			continue
		}

		// Non-retryable error
		return err
	}
	return fmt.Errorf("failed to update index.json after %d retries (generation conflicts)", maxRetries)
}

func (v *validator) tryUpdateIndex(ctx context.Context, manifest *pkg.PackageManifest, meta *pkg.PackageMetadata) error {
	obj := v.bucket.Object("index.json")

	// Read current index with its generation number
	var index pkg.RegistryIndex
	var generation int64

	attrs, err := obj.Attrs(ctx)
	if err == nil {
		generation = attrs.Generation

		reader, err := obj.NewReader(ctx)
		if err == nil {
			data, _ := io.ReadAll(reader)
			reader.Close()
			json.Unmarshal(data, &index)
		}
	} else {
		// First publish — create new index
		index = pkg.RegistryIndex{Schema: "ailang.registry/v1"}
		generation = 0
	}

	// Extract dependency names from manifest (M-PKG-AUTONOMOUS-UPDATES)
	var depNames []string
	for depName := range manifest.Dependencies {
		depNames = append(depNames, depName)
	}

	// Find or create entry for this package
	found := false
	for i := range index.Packages {
		if index.Packages[i].Name == manifest.Package.Name {
			index.Packages[i].Latest = manifest.Package.Version
			if !containsString(index.Packages[i].Versions, manifest.Package.Version) {
				index.Packages[i].Versions = append(index.Packages[i].Versions, manifest.Package.Version)
			}
			index.Packages[i].ContractsVerified = meta.Validation.ContractsVerified
			index.Packages[i].ContractsTotal = meta.Validation.ContractsTotal
			index.Packages[i].ReleaseKind = manifest.Release.Kind
			index.Packages[i].Dependencies = depNames
			index.Packages[i].LastUpdated = meta.PublishedAt
			index.Packages[i].UpdatedBy = meta.PublishedBy
			index.Packages[i].Repository = meta.Manifest.Repository
			index.Packages[i].Homepage = meta.Manifest.Homepage
			index.Packages[i].LicenseURL = meta.Manifest.LicenseURL
			declareLicence(&index.Packages[i], &meta.Manifest)
			// Update metadata fields that may change between versions
			index.Packages[i].AISummary = getMetaString(manifest.Metadata, "ai_summary")
			index.Packages[i].Tags = getMetaStringSlice(manifest.Metadata, "tags")
			index.Packages[i].Effects = manifest.Effects.Max
			index.Packages[i].Stability = manifest.Stability.Level
			index.Packages[i].Exports = manifest.Exports.Modules
			index.Packages[i].HasAgentDoc = meta.Manifest.HasAgentDoc
			found = true
			break
		}
	}

	if !found {
		tags := getMetaStringSlice(manifest.Metadata, "tags")
		entry := pkg.IndexEntry{
			Name:              manifest.Package.Name,
			Latest:            manifest.Package.Version,
			Versions:          []string{manifest.Package.Version},
			AISummary:         getMetaString(manifest.Metadata, "ai_summary"),
			Tags:              tags,
			Effects:           manifest.Effects.Max,
			Stability:         manifest.Stability.Level,
			Exports:           manifest.Exports.Modules,
			ContractsVerified: meta.Validation.ContractsVerified,
			ContractsTotal:    meta.Validation.ContractsTotal,
			ReleaseKind:       manifest.Release.Kind,
			HasAgentDoc:       meta.Manifest.HasAgentDoc,
			Dependencies:      depNames,
			LastUpdated:       meta.PublishedAt,
			UpdatedBy:         meta.PublishedBy,
			Repository:        meta.Manifest.Repository,
			Homepage:          meta.Manifest.Homepage,
			LicenseURL:        meta.Manifest.LicenseURL,
		}
		declareLicence(&entry, &meta.Manifest)
		index.Packages = append(index.Packages, entry)
	}

	index.UpdatedAt = time.Now().UTC().Format(time.RFC3339)

	indexJSON, err := json.MarshalIndent(index, "", "  ")
	if err != nil {
		return err
	}

	// Write with generation precondition — fails if someone else updated since we read
	var writer *storage.Writer
	if generation > 0 {
		writer = obj.If(storage.Conditions{GenerationMatch: generation}).NewWriter(ctx)
	} else {
		writer = obj.If(storage.Conditions{DoesNotExist: true}).NewWriter(ctx)
	}
	writer.ContentType = "application/json"
	writer.CacheControl = "no-cache, no-store, must-revalidate" // prevent stale reads

	if _, err := io.Copy(writer, bytes.NewReader(indexJSON)); err != nil {
		writer.Close()
		return fmt.Errorf("write index.json: %w", err)
	}
	return writer.Close()
}

// declareLicence copies what the author of the latest version declared into its
// index entry. Every writer of an entry calls it, so an update and a rebuild
// agree, and an older version's statement never stays behind.
func declareLicence(entry *pkg.IndexEntry, m *pkg.MetadataManifest) {
	entry.License = m.License
	entry.Attribution = m.Attribution.Summary()
}

// errString is the omitempty-friendly spelling of an optional error.
func errString(err error) string {
	if err == nil {
		return ""
	}
	return err.Error()
}

// decodeAttested parses the publisher's attested block and stamps it with the
// authenticated key owner — the client cannot know who it is, and a client
// that claims one is ignored. Malformed input is dropped, not refused: the
// block never gates, so a bad one costs the publisher a badge, not a publish.
func decodeAttested(raw, owner string) *pkg.AttestedBlock {
	if strings.TrimSpace(raw) == "" {
		return nil
	}
	var block pkg.AttestedBlock
	if err := json.Unmarshal([]byte(raw), &block); err != nil {
		log.Printf("attested block ignored: %v", err)
		return nil
	}
	block.AttestedBy = owner
	return &block
}
