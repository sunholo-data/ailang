package main

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/sunholo-data/ailang/internal/config"
	"github.com/sunholo-data/ailang/internal/pkg"
	"github.com/sunholo-data/ailang/internal/strutil"
)

// Subprocess and HTTP wall-clock caps for untrusted upload validation
// (m-registry-validator-unbounded-compile). Vars (not consts) so unit tests
// can tighten them without waiting minutes.
var (
	checkFallbackWallCap  = checkWallCap
	verifyProcessWallCap  = verifyWallCap + 15*time.Second
	strictBytecodeWallCap = 60 * time.Second
	versionWallCap        = 5 * time.Second
	indexLookupTimeout    = 15 * time.Second
)

// runAilangCheck runs ailang check on the package directory.
// Uses `ailang check --package .` for packages with ailang.toml (resolves dependencies
// and cross-module types), falls back to per-file checks for bare packages.
// A non-nil error means the check was stopped by the validator's budget or
// request cancellation, not that the package failed to compile.
func runAilangCheck(dir string) (bool, string, error) {
	return runAilangCheckCtx(context.Background(), dir)
}

func runAilangCheckCtx(ctx context.Context, dir string) (bool, string, error) {
	// If ailang.toml exists, use package-level check (resolves deps + cross-module types)
	if strutil.FileExists(filepath.Join(dir, "ailang.toml")) {
		// Step 1: Rewrite any remaining path deps to registry versions.
		// The publish command now rewrites path deps client-side, but older clients
		// may still send tarballs with path deps.
		manifest, err := pkg.LoadManifest(dir)
		if err == nil {
			hasPathDeps := false
			for _, dep := range manifest.Dependencies {
				if dep.Path != "" {
					hasPathDeps = true
					break
				}
			}
			if hasPathDeps {
				if err := rewritePathDepsToRegistry(ctx, dir, manifest); err != nil {
					log.Printf("Warning: failed to rewrite path deps: %v", err)
				}
			}
		}

		// Step 2: Resolve deps and generate lock file directly via Go API.
		// This downloads all transitive deps to cache and writes ailang.lock.
		// We call the resolver directly instead of shelling out to avoid issues
		// with ailang install modifying ailang.toml or ailang lock silently failing.
		resolveManifest, err := pkg.LoadManifest(dir)
		if err != nil {
			return false, fmt.Sprintf("Failed to load manifest for dependency resolution: %v", err), nil
		}

		if len(resolveManifest.Dependencies) > 0 {
			resolved, err := pkg.ResolveDependencies(resolveManifest, dir)
			if err != nil {
				return false, fmt.Sprintf("Dependency resolution failed: %v", err), nil
			}

			locked := make([]pkg.LockedPackage, len(resolved))
			for i, r := range resolved {
				locked[i] = pkg.LockedPackage(r)
			}

			lf := pkg.NewLockFile(locked, "registry-validator")
			if err := lf.Save(dir); err != nil {
				return false, fmt.Sprintf("Failed to write lock file: %v", err), nil
			}
			log.Printf("Resolved %d dependencies, lock file written", len(resolved))
		} else {
			// No deps — write empty lock file for consistency
			lf := pkg.NewLockFile(nil, "registry-validator")
			if err := lf.Save(dir); err != nil {
				return false, fmt.Sprintf("Failed to write lock file: %v", err), nil
			}
		}

		// Step 3: Run package-level type check, bounded (see bounded.go)
		output, err := runBoundedCombinedCtx(ctx, dir, checkRSSCap, checkWallCap, procRSS, "ailang", "check", "--package", ".")
		if ctx != nil && ctx.Err() != nil {
			return false, "", ctx.Err()
		}
		if be, ok := asBudgetError(err); ok {
			return false, "", be
		}
		if err != nil {
			return false, string(output), nil
		}
		return true, "", nil
	}

	// Fallback: check individual files (for packages without ailang.toml),
	// bounded across the whole loop by checkFallbackWallCap + checkRSSCap.
	var files []string
	filepath.Walk(dir, func(path string, info os.FileInfo, err error) error {
		if err == nil && !info.IsDir() && strings.HasSuffix(path, ".ail") {
			files = append(files, path)
		}
		return nil
	})
	sort.Strings(files)

	deadline := time.Now().Add(checkFallbackWallCap)
	for _, f := range files {
		if ctx != nil && ctx.Err() != nil {
			return false, "", ctx.Err()
		}
		remaining := time.Until(deadline)
		if remaining <= 0 {
			return false, "", &budgetError{
				cmd:      "ailang check",
				resource: "time",
				limit:    checkFallbackWallCap.String(),
				observed: "still running at the cap",
			}
		}
		output, err := runBoundedCombinedCtx(ctx, dir, checkRSSCap, remaining, procRSS, "ailang", "check", f)
		if ctx != nil && ctx.Err() != nil {
			return false, "", ctx.Err()
		}
		if be, ok := asBudgetError(err); ok {
			return false, "", be
		}
		if err != nil {
			return false, string(output), nil
		}
	}
	return true, "", nil
}

// verifyWallCap bounds the whole-package Z3 run (M-PKG-QUALITY-LADDER M2).
// Per-function timeouts already exist inside verify; this caps the package so
// a 60-module upload cannot hold a validator worker for minutes.
const verifyWallCap = 120 * time.Second

// runAilangVerify runs `ailang verify --package` and decodes the shared
// PackageVerifyReport (M-PKG-QUALITY-LADDER M1/M2).
//
// History: until 2026-09-17 this ran `ailang verify --json <abs file>` per
// file — MOD010 on every flat tarball — and decoded a bare array the command
// never printed, so all 373 published versions banked contracts_total=0 while
// sunholo/deontic alone proves 7/7. A failed run now returns an error the
// caller BANKS (validation.contracts_error) rather than counting zero.
func runAilangVerify(dir string) (*pkg.PackageVerifyReport, error) {
	return runAilangVerifyCtx(context.Background(), dir)
}

func runAilangVerifyCtx(ctx context.Context, dir string) (*pkg.PackageVerifyReport, error) {
	stdout, stderr, runErr := runBoundedSplitCtx(ctx, dir, checkRSSCap, verifyProcessWallCap, procRSS,
		"ailang", "verify", "--package", ".", "--json", "--wall-cap", verifyWallCap.String())
	if ctx != nil && ctx.Err() != nil {
		return nil, fmt.Errorf("verify --package cancelled: %w", ctx.Err())
	}
	if be, ok := asBudgetError(runErr); ok {
		return nil, be
	}
	// verify exits 1 on counterexamples/errors but still prints the report;
	// decode first and only surface runErr when there is nothing to decode.
	report, decodeErr := pkg.DecodePackageVerifyReport(stdout)
	if decodeErr != nil {
		if runErr != nil {
			return nil, fmt.Errorf("verify --package: %v: %s", runErr, strutil.Truncate(strings.TrimSpace(string(stderr)), 400))
		}
		return nil, decodeErr
	}
	return report, nil
}

// runAilangStrictBytecode checks non-test, non-smoke .ail files in dir using
// `ailang check --strict-bytecode --relax-modules --json` and returns a
// deterministic StrictBytecodeResult for QualityReport (PUB030).
func runAilangStrictBytecode(dir string) *pkg.StrictBytecodeResult {
	return runAilangStrictBytecodeCtx(context.Background(), dir)
}

func runAilangStrictBytecodeCtx(ctx context.Context, dir string) *pkg.StrictBytecodeResult {
	res := &pkg.StrictBytecodeResult{Checked: true, OK: true}
	var files []string
	_ = filepath.Walk(dir, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return nil
		}
		if info.IsDir() {
			name := info.Name()
			if path != dir && (strings.HasPrefix(name, ".") || name == "vendor" || name == "node_modules" || name == "tests") {
				return filepath.SkipDir
			}
			return nil
		}
		name := info.Name()
		if !strings.HasSuffix(name, ".ail") || strings.HasSuffix(name, "_test.ail") || name == pkg.SmokeFile || pkg.IsNamedTestBodyFile(name) {
			return nil
		}
		files = append(files, path)
		return nil
	})
	sort.Strings(files)
	if len(files) == 0 {
		return res
	}
	seen := make(map[string]bool)
	deadline := time.Now().Add(strictBytecodeWallCap)
	for _, f := range files {
		if ctx != nil && ctx.Err() != nil {
			res.OK = false
			res.Error = fmt.Sprintf("strict-bytecode %s: %v", filepath.Base(f), ctx.Err())
			return res
		}
		remaining := time.Until(deadline)
		if remaining <= 0 {
			res.OK = false
			res.Error = fmt.Sprintf("strict-bytecode %s: %v", filepath.Base(f), &budgetError{
				cmd:      "ailang check --strict-bytecode",
				resource: "time",
				limit:    strictBytecodeWallCap.String(),
				observed: "still running at the cap",
			})
			return res
		}
		stdout, stderr, runErr := runBoundedSplitCtx(ctx, dir, checkRSSCap, remaining, procRSS,
			"ailang", "check", "--strict-bytecode", "--relax-modules", "--json", f)
		if ctx != nil && ctx.Err() != nil {
			res.OK = false
			res.Error = fmt.Sprintf("strict-bytecode %s: %v", filepath.Base(f), ctx.Err())
			return res
		}
		if be, ok := asBudgetError(runErr); ok {
			res.OK = false
			res.Error = fmt.Sprintf("strict-bytecode %s: %v", filepath.Base(f), be)
			return res
		}
		var parsed struct {
			Passed bool `json:"passed"`
			Errors []struct {
				Code    string `json:"code"`
				Message string `json:"message"`
			} `json:"errors"`
		}
		if jErr := json.Unmarshal(stdout, &parsed); jErr != nil {
			if runErr != nil {
				res.OK = false
				res.Error = fmt.Sprintf("strict-bytecode %s: %v: %s", filepath.Base(f), runErr, strutil.Truncate(strings.TrimSpace(string(stderr)), 200))
				return res
			}
			continue
		}
		for _, e := range parsed.Errors {
			if e.Code == "BC001" {
				if !seen[e.Message] {
					seen[e.Message] = true
					res.Issues = append(res.Issues, e.Message)
				}
			} else if !parsed.Passed && e.Message != "" {
				res.OK = false
				res.Error = fmt.Sprintf("%s: %s", filepath.Base(f), e.Message)
				return res
			}
		}
	}
	if len(res.Issues) > 0 {
		sort.Strings(res.Issues)
		res.OK = false
	}
	return res
}

// rewritePathDepsToRegistry reads ailang.toml, replaces path dependencies with
// registry version strings (latest version from registry index), and writes back.
// This enables the validator to resolve deps that were local path deps during development.
func rewritePathDepsToRegistry(ctx context.Context, dir string, manifest *pkg.PackageManifest) error {
	tomlPath := filepath.Join(dir, "ailang.toml")
	data, err := os.ReadFile(tomlPath)
	if err != nil {
		return fmt.Errorf("read ailang.toml: %w", err)
	}
	content := string(data)

	for depName, dep := range manifest.Dependencies {
		if dep.Path == "" {
			continue // Not a path dep — skip
		}
		// Replace the path dep line with a version dep.
		// Look up the latest version from registry index.
		version := lookupLatestVersion(ctx, depName)
		if version == "" {
			log.Printf("Warning: dependency %s not found in registry, skipping", depName)
			continue
		}

		// Replace various path dep formats:
		//   "vendor/name" = { path = "..." }
		//   "vendor/name" = { path = "../something" }
		// with:
		//   "vendor/name" = "version"
		old := fmt.Sprintf(`"%s" = { path = "%s" }`, depName, dep.Path)
		new := fmt.Sprintf(`"%s" = "%s"`, depName, version)
		if strings.Contains(content, old) {
			content = strings.Replace(content, old, new, 1)
			log.Printf("Rewrote dep %s: path -> registry %s", depName, version)
		} else {
			// Try without quotes around path value
			old2 := fmt.Sprintf(`"%s" = {path = "%s"}`, depName, dep.Path)
			if strings.Contains(content, old2) {
				content = strings.Replace(content, old2, new, 1)
				log.Printf("Rewrote dep %s: path -> registry %s", depName, version)
			} else {
				log.Printf("Warning: could not find path dep pattern for %s in ailang.toml", depName)
			}
		}
	}

	return os.WriteFile(tomlPath, []byte(content), 0644)
}

// lookupLatestVersion fetches the registry index and finds the latest version of a package.
func lookupLatestVersion(ctx context.Context, pkgName string) string {
	registryURL := config.RegistryURL()
	indexURL := registryURL + "/index.json"

	if ctx == nil {
		ctx = context.Background()
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, indexURL, nil)
	if err != nil {
		log.Printf("Warning: failed to build registry index request: %v", err)
		return ""
	}
	client := &http.Client{Timeout: indexLookupTimeout}
	resp, err := client.Do(req)
	if err != nil {
		log.Printf("Warning: failed to fetch registry index: %v", err)
		return ""
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return ""
	}

	var index struct {
		Packages []struct {
			Name   string `json:"name"`
			Latest string `json:"latest"`
		} `json:"packages"`
	}
	if err := json.Unmarshal(body, &index); err != nil {
		return ""
	}
	for _, p := range index.Packages {
		if p.Name == pkgName {
			return p.Latest
		}
	}
	return ""
}

func getAilangVersion() string {
	return getAilangVersionCtx(context.Background())
}

func getAilangVersionCtx(ctx context.Context) string {
	stdout, _, err := runBoundedSplitCtx(ctx, "", checkRSSCap, versionWallCap, procRSS, "ailang", "--version")
	if err != nil {
		return "unknown"
	}
	return strings.TrimSpace(string(stdout))
}

func getMetaString(meta map[string]interface{}, key string) string {
	if meta == nil {
		return ""
	}
	if v, ok := meta[key]; ok {
		if s, ok := v.(string); ok {
			return s
		}
	}
	return ""
}

func getMetaStringSlice(meta map[string]interface{}, key string) []string {
	if meta == nil {
		return nil
	}
	v, ok := meta[key]
	if !ok {
		return nil
	}
	switch t := v.(type) {
	case []interface{}:
		result := make([]string, 0, len(t))
		for _, item := range t {
			if s, ok := item.(string); ok {
				result = append(result, s)
			}
		}
		return result
	default:
		return nil
	}
}

func containsString(slice []string, s string) bool {
	for _, item := range slice {
		if item == s {
			return true
		}
	}
	return false
}

func jsonError(w http.ResponseWriter, status int, format string, args ...interface{}) {
	msg := fmt.Sprintf(format, args...)
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(map[string]string{"error": msg})
}

// interfaceSkewMessage is the PUB005 refusal. It names both versions so the
// publisher can tell a real version gap from a same-version disagreement —
// "upgrade the publisher" alone sent one author through five rebuilds that
// could not help (2026-10-19: those publishers were computing the identity
// with an older `ailang` found on PATH, fixed in the CLI since).
func interfaceSkewMessage(claimed, computed, publisherVersion, validatorVersion string) string {
	validatorVersion = strings.TrimPrefix(strings.SplitN(validatorVersion, "\n", 2)[0], "AILANG ")
	msg := fmt.Sprintf("PUB005 interface identity skew: publisher computed %s, validator computed %s.\n", claimed, computed)
	switch {
	case publisherVersion == "":
		msg += fmt.Sprintf("Validator runs ailang %s; the publisher did not send its version. "+
			"Upgrade the publisher to %s and retry. An older publisher not run as a file named `ailang` "+
			"computes this hash with the first `ailang` on PATH instead of itself — check `which ailang`.", validatorVersion, validatorVersion)
	case publisherVersion != validatorVersion:
		msg += fmt.Sprintf("Publisher ran ailang %s, validator runs %s — upgrade the publisher to %s and retry.",
			publisherVersion, validatorVersion, validatorVersion)
	default:
		msg += fmt.Sprintf("Both sides ran ailang %s, so this is not a version gap: the validator hashes the uploaded tarball "+
			"(the lock file and tests/ directories are not in it). Report both hashes to AILANG core.", validatorVersion)
	}
	return msg
}
