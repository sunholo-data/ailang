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
	"sort"
	"strings"
	"time"

	"cloud.google.com/go/storage"
	"github.com/sunholo-data/ailang/internal/pkg"
	"google.golang.org/api/googleapi"
	"google.golang.org/api/iterator"
)

// index.go holds every writer of index.json. Publishing, withdrawing and
// rebuilding share one rule for "latest" and one description of a package, so
// they cannot disagree.

const indexObject = "index.json"

// readObject returns an object and the generation read. A missing object is
// (nil, 0, nil): generation 0 is also "must not exist" when writing.
func (v *validator) readObject(ctx context.Context, path string) ([]byte, int64, error) {
	reader, err := v.bucket.Object(path).NewReader(ctx)
	if errors.Is(err, storage.ErrObjectNotExist) {
		return nil, 0, nil
	}
	if err != nil {
		return nil, 0, fmt.Errorf("read %s: %w", path, err)
	}
	defer reader.Close()
	data, err := io.ReadAll(reader)
	if err != nil {
		return nil, 0, fmt.Errorf("read %s: %w", path, err)
	}
	return data, reader.Attrs.Generation, nil
}

// writeJSON writes an object that changes over time, only if it is still at the
// generation read. Such objects must not be cached.
func (v *validator) writeJSON(ctx context.Context, path string, value interface{}, generation int64) error {
	data, err := json.MarshalIndent(value, "", "  ")
	if err != nil {
		return err
	}
	cond := storage.Conditions{GenerationMatch: generation}
	if generation == 0 {
		cond = storage.Conditions{DoesNotExist: true}
	}
	writer := v.bucket.Object(path).If(cond).NewWriter(ctx)
	writer.ContentType = "application/json"
	writer.CacheControl = "no-cache, no-store, must-revalidate"
	if _, err := io.Copy(writer, bytes.NewReader(data)); err != nil {
		writer.Close()
		return fmt.Errorf("write %s: %w", path, err)
	}
	return writer.Close()
}

// changedMeanwhile reports a write refused because someone else wrote first.
func changedMeanwhile(err error) bool {
	var apiErr *googleapi.Error
	return errors.As(err, &apiErr) && apiErr.Code == http.StatusPreconditionFailed
}

// changeIndex applies change to index.json, again from a fresh copy if another
// writer got in between. An index that cannot be read stops the change: writing
// then would drop every other package.
func (v *validator) changeIndex(ctx context.Context, change func(*pkg.RegistryIndex) error) error {
	const attempts = 5
	for attempt := 0; attempt < attempts; attempt++ {
		time.Sleep(time.Duration(attempt*200) * time.Millisecond)
		data, generation, err := v.readObject(ctx, indexObject)
		if err != nil {
			return err
		}
		index := pkg.RegistryIndex{Schema: "ailang.registry/v1"}
		if data != nil {
			if err := json.Unmarshal(data, &index); err != nil {
				return fmt.Errorf("parse index.json: %w", err)
			}
		}
		if err := change(&index); err != nil {
			return err
		}
		index.UpdatedAt = time.Now().UTC().Format(time.RFC3339)
		err = v.writeJSON(ctx, indexObject, index, generation)
		if err == nil || !changedMeanwhile(err) {
			return err
		}
		log.Printf("index.json changed meanwhile, trying again (%d/%d)", attempt+1, attempts)
	}
	return fmt.Errorf("index.json kept changing; gave up after %d attempts", attempts)
}

// addToIndex adds a published version. It describes the package only if it is
// the latest: a fix for an older line does not take over the entry.
func (v *validator) addToIndex(ctx context.Context, meta *pkg.PackageMetadata) error {
	return v.changeIndex(ctx, func(index *pkg.RegistryIndex) error {
		entry := indexEntry(index, meta.Name)
		if !containsString(entry.Versions, meta.Version) {
			entry.Versions = append(entry.Versions, meta.Version)
		}
		if entry.Latest = pkg.LatestVersion(entry.Versions); entry.Latest == meta.Version {
			describePackage(entry, meta)
		}
		return nil
	})
}

// setStateInIndex moves a version between the offered and the withdrawn ones,
// and describes the package from whichever version is then the latest.
func (v *validator) setStateInIndex(ctx context.Context, name, version string, status pkg.StatusChange) (remaining []string, err error) {
	err = v.changeIndex(ctx, func(index *pkg.RegistryIndex) error {
		entry := indexEntry(index, name)
		offered := []string{} // never null: readers iterate it
		for _, other := range entry.Versions {
			if other != version {
				offered = append(offered, other)
			}
		}
		if status.State == pkg.VersionActive {
			offered = append(offered, version)
			delete(entry.Withdrawn, version)
		} else {
			if entry.Withdrawn == nil {
				entry.Withdrawn = map[string]pkg.StatusChange{}
			}
			entry.Withdrawn[version] = status
		}
		pkg.SortVersions(offered)
		entry.Versions, remaining = offered, offered
		latest := pkg.LatestVersion(offered)
		if latest != "" && latest != entry.Latest {
			meta, err := v.readMetadata(ctx, name, latest)
			if err != nil {
				return err
			}
			if meta == nil {
				return fmt.Errorf("%s@%s is in the index but has no metadata.json", name, latest)
			}
			describePackage(entry, meta)
		}
		entry.Latest = latest
		return nil
	})
	return remaining, err
}

// readMetadata returns a version's record, nil if there is none.
func (v *validator) readMetadata(ctx context.Context, name, version string) (*pkg.PackageMetadata, error) {
	path := versionPrefix(name, version) + "metadata.json"
	data, _, err := v.readObject(ctx, path)
	if err != nil || data == nil {
		return nil, err
	}
	var meta pkg.PackageMetadata
	if err := json.Unmarshal(data, &meta); err != nil {
		return nil, fmt.Errorf("parse %s: %w", path, err)
	}
	return &meta, nil
}

func versionPrefix(name, version string) string {
	return "packages/" + name + "/" + version + "/"
}

// indexEntry finds a package's entry, adding one if needed.
func indexEntry(index *pkg.RegistryIndex, name string) *pkg.IndexEntry {
	for i := range index.Packages {
		if index.Packages[i].Name == name {
			return &index.Packages[i]
		}
	}
	index.Packages = append(index.Packages, pkg.IndexEntry{Name: name, Versions: []string{}})
	return &index.Packages[len(index.Packages)-1]
}

// describePackage fills the entry from the latest version's record. Records
// written before tags and dependencies were kept leave the entry's own in place.
func describePackage(entry *pkg.IndexEntry, meta *pkg.PackageMetadata) {
	m := &meta.Manifest
	entry.AISummary = m.AISummary
	entry.Effects = m.EffectsMax
	entry.Stability = m.Stability
	entry.MovedTo = m.MovedTo
	entry.DeprecationNote = m.DeprecationNote
	entry.Exports = m.Exports
	entry.ContractsVerified = meta.Validation.ContractsVerified
	entry.ContractsTotal = meta.Validation.ContractsTotal
	entry.ReleaseKind = ""
	if meta.Quality != nil {
		entry.ReleaseKind = meta.Quality.Release.Kind
	}
	entry.HasAgentDoc = m.HasAgentDoc
	entry.LastUpdated = meta.PublishedAt
	entry.UpdatedBy = meta.PublishedBy
	entry.Repository = m.Repository
	entry.Homepage = m.Homepage
	entry.LicenseURL = m.LicenseURL
	entry.License = m.License
	entry.Attribution = m.Attribution.Summary()
	if m.Tags != nil {
		entry.Tags = m.Tags
	}
	if m.Dependencies != nil {
		entry.Dependencies = m.Dependencies
	}
}

func dependencyNames(manifest *pkg.PackageManifest) []string {
	names := make([]string, 0, len(manifest.Dependencies))
	for name := range manifest.Dependencies {
		names = append(names, name)
	}
	sort.Strings(names)
	return names
}

// allVersions is the offered and the withdrawn versions, oldest first.
func allVersions(entry *pkg.IndexEntry) []string {
	versions := append([]string{}, entry.Versions...)
	if len(entry.Withdrawn) == 0 {
		return versions
	}
	for version := range entry.Withdrawn {
		versions = append(versions, version)
	}
	pkg.SortVersions(versions)
	return versions
}

// handleRebuildIndex writes index.json again from the record of every version.
// Hidden and removed versions stay so: their status.json is part of the record.
func (v *validator) handleRebuildIndex(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}
	// Rebuilding the index touches every namespace — superuser only.
	if v.apiKey != "" {
		if aerr := v.requireSuperuser(r.Context(), r); aerr != nil {
			jsonError(w, aerr.status, "%s", aerr.msg)
			return
		}
	}
	if v.bucket == nil {
		jsonError(w, http.StatusInternalServerError, "No GCS bucket configured")
		return
	}
	log.Printf("Rebuilding index.json from metadata files...")
	var packages int
	err := v.changeIndex(r.Context(), func(index *pkg.RegistryIndex) error {
		rebuilt, err := v.scanPackages(r.Context(), index)
		index.Packages, packages = rebuilt, len(rebuilt)
		return err
	})
	if err != nil {
		jsonError(w, http.StatusInternalServerError, "Index not rebuilt: %v", err)
		return
	}
	if v.cache != nil {
		v.cache.Invalidate()
	}
	log.Printf("Rebuilt index.json with %d packages", packages)
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]interface{}{"status": "ok", "packages": packages})
}

// scanPackages reads every version's record. Any failure ends it: an index
// missing packages would be worse than the one it replaces.
func (v *validator) scanPackages(ctx context.Context, old *pkg.RegistryIndex) ([]pkg.IndexEntry, error) {
	query := &storage.Query{Prefix: "packages/"}
	if err := query.SetAttrSelection([]string{"Name"}); err != nil {
		return nil, err
	}
	var records []string
	statuses := map[string]bool{}
	for it := v.bucket.Objects(ctx, query); ; {
		attrs, err := it.Next()
		if errors.Is(err, iterator.Done) {
			break
		}
		if err != nil {
			return nil, fmt.Errorf("list packages: %w", err)
		}
		if prefix, ok := strings.CutSuffix(attrs.Name, "metadata.json"); ok {
			records = append(records, prefix)
		} else if prefix, ok := strings.CutSuffix(attrs.Name, "status.json"); ok {
			statuses[prefix] = true
		}
	}

	index := &pkg.RegistryIndex{}
	latest := map[string]*pkg.PackageMetadata{}
	for _, prefix := range records {
		parts := strings.Split(prefix, "/") // packages/vendor/name/version/
		if len(parts) != 5 {
			continue
		}
		name, version := parts[1]+"/"+parts[2], parts[3]
		meta, err := v.readMetadata(ctx, name, version)
		if err != nil {
			return nil, err
		}
		if meta == nil {
			continue // deleted since it was listed
		}
		entry := indexEntry(index, name)
		if statuses[prefix] {
			record, _, err := v.readStatus(ctx, name, version)
			if err != nil {
				return nil, err
			}
			if status := record.Current(); status.State != pkg.VersionActive {
				if entry.Withdrawn == nil {
					entry.Withdrawn = map[string]pkg.StatusChange{}
				}
				entry.Withdrawn[version] = status
				if latest[name] == nil && len(entry.Versions) == 0 {
					describePackage(entry, meta) // until an offered version does
				}
				continue
			}
		}
		entry.Versions = append(entry.Versions, version)
		if entry.Latest = pkg.LatestVersion(entry.Versions); entry.Latest == version {
			latest[name] = meta
		}
	}
	for i := range index.Packages {
		entry := &index.Packages[i]
		pkg.SortVersions(entry.Versions)
		before := indexEntry(old, entry.Name)
		entry.Tags, entry.Dependencies = before.Tags, before.Dependencies
		if meta := latest[entry.Name]; meta != nil {
			describePackage(entry, meta)
		}
	}
	return index.Packages, nil
}
