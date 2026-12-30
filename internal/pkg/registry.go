package pkg

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/sunholo-data/ailang/internal/config"
)

// DefaultRegistryURL is the default AILANG package registry.
const DefaultRegistryURL = config.DefaultRegistryURL

// RegistryClient fetches packages and metadata from the AILANG registry.
type RegistryClient struct {
	BaseURL    string
	httpClient *http.Client
	indexCache *RegistryIndex
	indexETag  string
}

// ExportOverlap returns other package names sharing at least one exact export.
// Results are unique, self-excluding, and sorted for deterministic reports.
// Packages whose moved_to points to name are exempt (self-migration, M-PKG-NAMESPACE-MIGRATION).
func ExportOverlap(index *RegistryIndex, name string, exports []string) []string {
	if index == nil {
		return nil
	}
	wanted := make(map[string]struct{}, len(exports))
	for _, export := range exports {
		wanted[export] = struct{}{}
	}
	var overlap []string
	for _, entry := range index.Packages {
		if entry.Name == name || entry.MovedTo == name {
			continue
		}
		for _, export := range entry.Exports {
			if _, ok := wanted[export]; ok {
				overlap = append(overlap, entry.Name)
				break
			}
		}
	}
	sort.Strings(overlap)
	return overlap
}

// NewRegistryClient creates a client using AILANG_REGISTRY env var or default URL.
func NewRegistryClient() *RegistryClient {
	baseURL := config.RegistryURL()
	return &RegistryClient{
		BaseURL:    strings.TrimRight(baseURL, "/"),
		httpClient: HTTPClient("fetching from the registry", 30*time.Second),
	}
}

// NewRegistryClientWithHTTPClient creates a RegistryClient backed by an explicit
// base URL and http.Client (used by hermetic tests with custom transports).
func NewRegistryClientWithHTTPClient(baseURL string, client *http.Client) *RegistryClient {
	if client == nil {
		client = HTTPClient("fetching from the registry", 30*time.Second)
	}
	return &RegistryClient{
		BaseURL:    strings.TrimRight(baseURL, "/"),
		httpClient: client,
	}
}

// FetchIndex downloads and parses the registry index.json.
// Uses ETag caching — returns cached version if unchanged.
func (rc *RegistryClient) FetchIndex() (*RegistryIndex, error) {
	if err := RefuseIfConfined("fetching from the registry"); err != nil {
		return nil, err
	}
	url := rc.BaseURL + "/index.json"

	// Cache-bust: append timestamp to bypass GCS CDN stale cache
	url = url + "?t=" + fmt.Sprintf("%d", time.Now().Unix())

	req, err := http.NewRequest("GET", url, nil)
	if err != nil {
		return nil, fmt.Errorf("failed to create request: %w", err)
	}
	req.Header.Set("Cache-Control", "no-cache")

	// ETag-based caching (within same session)
	if rc.indexETag != "" {
		req.Header.Set("If-None-Match", rc.indexETag)
	}

	resp, err := rc.httpClient.Do(req)
	if err != nil {
		// If network fails but we have cache, return cached
		if rc.indexCache != nil {
			return rc.indexCache, nil
		}
		return nil, fmt.Errorf("failed to fetch registry index: %w", err)
	}
	defer resp.Body.Close()

	// 304 Not Modified — use cache
	if resp.StatusCode == http.StatusNotModified && rc.indexCache != nil {
		return rc.indexCache, nil
	}

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("registry returned HTTP %d for %s", resp.StatusCode, url)
	}

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("failed to read registry index: %w", err)
	}

	var index RegistryIndex
	if err := json.Unmarshal(body, &index); err != nil {
		return nil, fmt.Errorf("failed to parse registry index: %w", err)
	}

	// Cache for future requests
	rc.indexCache = &index
	if etag := resp.Header.Get("ETag"); etag != "" {
		rc.indexETag = etag
	}

	return &index, nil
}

// FetchPackage downloads a package tarball from the registry.
func (rc *RegistryClient) FetchPackage(name, version string) ([]byte, error) {
	if err := RefuseIfConfined("fetching from the registry"); err != nil {
		return nil, err
	}
	parts := strings.SplitN(name, "/", 2)
	if len(parts) != 2 {
		return nil, fmt.Errorf("invalid package name: %s (must be vendor/name)", name)
	}

	url := fmt.Sprintf("%s/packages/%s/%s/%s/package.tar.gz", rc.BaseURL, parts[0], parts[1], version)

	resp, err := rc.httpClient.Get(url)
	if err != nil {
		return nil, fmt.Errorf("failed to download %s@%s: %w", name, version, err)
	}
	defer resp.Body.Close()

	if resp.StatusCode == http.StatusNotFound {
		return nil, rc.notFoundError(name, version)
	}
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("registry returned HTTP %d for %s@%s", resp.StatusCode, name, version)
	}

	return io.ReadAll(resp.Body)
}

// FetchMetadata downloads the metadata.json for a specific package version.
func (rc *RegistryClient) FetchMetadata(name, version string) (*PackageMetadata, error) {
	if err := RefuseIfConfined("fetching from the registry"); err != nil {
		return nil, err
	}
	parts := strings.SplitN(name, "/", 2)
	if len(parts) != 2 {
		return nil, fmt.Errorf("invalid package name: %s", name)
	}

	url := fmt.Sprintf("%s/packages/%s/%s/%s/metadata.json", rc.BaseURL, parts[0], parts[1], version)

	resp, err := rc.httpClient.Get(url)
	if err != nil {
		return nil, fmt.Errorf("failed to fetch metadata for %s@%s: %w", name, version, err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("registry returned HTTP %d for metadata of %s@%s", resp.StatusCode, name, version)
	}

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, err
	}

	var meta PackageMetadata
	if err := json.Unmarshal(body, &meta); err != nil {
		return nil, fmt.Errorf("failed to parse metadata for %s@%s: %w", name, version, err)
	}

	return &meta, nil
}

// SearchPackages searches the index by keyword matching on name, ai_summary, and tags.
// Deprecated packages (stability == "deprecated") are excluded by default; use
// SearchPackagesWithOptions(..., true) to include them.
func (rc *RegistryClient) SearchPackages(query string, tagFilter string) ([]IndexEntry, error) {
	return rc.SearchPackagesWithOptions(query, tagFilter, false)
}

// SearchPackagesWithOptions searches the index by keyword and tag, optionally
// including deprecated packages (M-PKG-NAMESPACE-MIGRATION).
func (rc *RegistryClient) SearchPackagesWithOptions(query string, tagFilter string, includeDeprecated bool) ([]IndexEntry, error) {
	index, err := rc.FetchIndex()
	if err != nil {
		return nil, err
	}

	query = strings.ToLower(query)
	tagFilter = strings.ToLower(tagFilter)

	var results []IndexEntry
	for _, pkg := range index.Packages {
		if pkg.Latest == "" {
			continue // every version is hidden or removed
		}
		if !includeDeprecated && pkg.Stability == "deprecated" {
			continue
		}
		if tagFilter != "" {
			if !containsTag(pkg.Tags, tagFilter) {
				continue
			}
		}

		if query == "" {
			results = append(results, pkg)
			continue
		}

		// Match against name, ai_summary, or tags
		if strings.Contains(strings.ToLower(pkg.Name), query) ||
			strings.Contains(strings.ToLower(pkg.AISummary), query) ||
			containsTag(pkg.Tags, query) {
			results = append(results, pkg)
		}
	}

	return results, nil
}

// RegistryCacheDir returns the local cache directory for registry packages
// ($AILANG_HOME/cache/registry when AILANG_HOME is set, else
// ~/.ailang/cache/registry). It is pure: nothing is created
// (EnsureRegistryCacheDir is the gated writer).
func RegistryCacheDir() (string, error) { return UserDir("cache/registry") }

// CachedPackagePath returns the cache path for a specific package version.
func CachedPackagePath(name, version string) (string, error) {
	cacheDir, err := RegistryCacheDir()
	if err != nil {
		return "", err
	}
	parts := strings.SplitN(name, "/", 2)
	if len(parts) != 2 {
		return "", fmt.Errorf("invalid package name: %s", name)
	}
	// filepath.Join throughout: cacheDir is native (UserDir), so a "/"-joined
	// tail would give mixed separators on Windows.
	return filepath.Join(cacheDir, parts[0], parts[1], version), nil
}

// ResolveLatestVersion looks up the latest version of a package from the registry index.
// Returns the exact version string (e.g., "0.3.2").
func (rc *RegistryClient) ResolveLatestVersion(name string) (string, error) {
	index, err := rc.FetchIndex()
	if err != nil {
		return "", fmt.Errorf("failed to fetch registry index: %w", err)
	}

	nameLower := strings.ToLower(name)
	for _, pkg := range index.Packages {
		if strings.ToLower(pkg.Name) == nameLower {
			if pkg.Latest == "" {
				return "", fmt.Errorf("package %q has no version available in the registry", name)
			}
			return pkg.Latest, nil
		}
	}

	return "", fmt.Errorf("package %q not found in registry", name)
}

func containsTag(tags []string, target string) bool {
	for _, t := range tags {
		if strings.ToLower(t) == target {
			return true
		}
	}
	return false
}

// PackageDir selects the read-only package root exclusively when configured.
// Computing a package path never creates directories.
func PackageDir(name, version string) (string, error) {
	if root := config.PackageRoot(); root != "" {
		parts := strings.Split(name, "/")
		if len(parts) != 2 {
			return "", fmt.Errorf("invalid package name: %s", name)
		}
		for _, part := range append(parts, version) {
			if part == "" || part == "." || part == ".." || strings.ContainsAny(part, `/\`) || !filepath.IsLocal(part) {
				return "", fmt.Errorf("invalid package identity: %s@%s", name, version)
			}
		}
		return filepath.Join(root, parts[0], parts[1], version), nil
	}
	return CachedPackagePath(name, version)
}
