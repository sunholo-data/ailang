package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"path"
	"strings"
	"time"

	"cloud.google.com/go/storage"
	"github.com/sunholo-data/ailang/internal/pkg"
	"google.golang.org/api/iterator"
)

// Withdrawing a version (M-REGISTRY-LICENCE-PROVENANCE, phase 3): hidden ones
// are no longer offered, removed ones lose their files. The record of what was
// published stays either way, and so the number cannot be published again.
// Maintainer only.

// recordFiles stay public when a version is removed.
var recordFiles = []string{"metadata.json", "history.json", "status.json"}

type versionStatusRequest struct {
	Name    string `json:"name"`
	Version string `json:"version"`
	pkg.StatusChange
}

// handleVersionStatus serves POST /admin/version-status.
func (v *validator) handleVersionStatus(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}
	if aerr := v.requireSuperuser(r.Context(), r); aerr != nil {
		jsonError(w, aerr.status, "%s", aerr.msg)
		return
	}
	var req versionStatusRequest
	if err := json.NewDecoder(io.LimitReader(r.Body, 16<<10)).Decode(&req); err != nil {
		jsonError(w, http.StatusBadRequest, "Invalid request: %v", err)
		return
	}
	v.respondToStatusChange(w, r, req)
}

// handleUnpublish serves DELETE /unpublish, which released clients call. It
// removes under the same rules.
func (v *validator) handleUnpublish(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodDelete {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}
	if aerr := v.requireSuperuser(r.Context(), r); aerr != nil {
		jsonError(w, aerr.status, "%s", aerr.msg)
		return
	}
	v.respondToStatusChange(w, r, versionStatusRequest{
		Name: r.URL.Query().Get("name"), Version: r.URL.Query().Get("version"),
		StatusChange: pkg.StatusChange{State: pkg.VersionRemoved},
	})
}

func (v *validator) respondToStatusChange(w http.ResponseWriter, r *http.Request, req versionStatusRequest) {
	parts := strings.Split(req.Name, "/")
	if len(parts) != 2 || parts[0] == "" || parts[1] == "" || req.Version == "" || strings.Contains(req.Version, "/") {
		jsonError(w, http.StatusBadRequest, "name must be vendor/name, and version is required")
		return
	}
	if err := req.Normalize(); err != nil {
		jsonError(w, http.StatusBadRequest, "%v", err)
		return
	}
	req.Date = time.Now().UTC().Format(time.RFC3339)
	req.By = "registry maintainer"
	if v.bucket == nil {
		jsonError(w, http.StatusInternalServerError, "No GCS bucket configured")
		return
	}
	remaining, aerr := v.setVersionState(r.Context(), req.Name, req.Version, req.StatusChange)
	if v.cache != nil {
		v.cache.Invalidate() // also after a failure: part of it may be done
	}
	if aerr != nil {
		log.Printf("%s@%s to %s: %s", req.Name, req.Version, req.State, aerr.msg)
		jsonError(w, aerr.status, "%s", aerr.msg)
		return
	}
	log.Printf("%s@%s is now %s (%s)", req.Name, req.Version, req.State, req.Category)
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]interface{}{
		"message":            fmt.Sprintf("%s@%s is now %s", req.Name, req.Version, req.State),
		"remaining_versions": remaining,
	})
}

// setVersionState makes the change in an order that is safe to stop anywhere:
// keep a private copy, record, update the index, and only then delete. Asking
// again for the state a version is already in finishes what was interrupted,
// and adds nothing to the record.
func (v *validator) setVersionState(ctx context.Context, name, version string, change pkg.StatusChange) ([]string, *authError) {
	fail := func(step string, err error) *authError {
		return &authError{http.StatusInternalServerError, fmt.Sprintf("%s: %v. Run the same command again to finish", step, err)}
	}
	meta, err := v.readMetadata(ctx, name, version)
	if err != nil {
		return nil, fail("could not read the version", err)
	}
	if meta == nil && change.State == pkg.VersionRemoved {
		if meta, err = v.restoreRecord(ctx, name, version); err != nil {
			return nil, fail("could not read the version", err)
		}
	}
	if meta == nil {
		return nil, &authError{http.StatusNotFound, fmt.Sprintf("Package %s@%s not found in registry", name, version)}
	}
	record, generation, err := v.readStatus(ctx, name, version)
	if err != nil {
		return nil, fail("could not read the status", err)
	}
	current := record.Current()
	if current.State == pkg.VersionRemoved && change.State != pkg.VersionRemoved {
		return nil, &authError{http.StatusConflict, fmt.Sprintf("%s@%s was removed, which is final. Publish a new version instead", name, version)}
	}

	if current.State == change.State {
		change = current
	} else {
		if change.State == pkg.VersionRemoved {
			if v.private == nil {
				return nil, &authError{http.StatusServiceUnavailable, "removing needs REGISTRY_PRIVATE_BUCKET on the server, to keep the files privately. Nothing was changed; hiding works without it"}
			}
			if err := v.keepPrivately(ctx, name, version, change.Date); err != nil {
				return nil, fail("could not keep a private copy, so nothing was removed", err)
			}
		}
		record.Changes = append(record.Changes, change)
		err := v.writeJSON(ctx, versionPrefix(name, version)+"status.json", record, generation)
		if changedMeanwhile(err) {
			return nil, &authError{http.StatusConflict, "someone else changed this version at the same time; look at it and try again"}
		}
		if err != nil {
			return nil, fail("could not record the change", err)
		}
	}

	remaining, err := v.setStateInIndex(ctx, name, version, change)
	if err != nil {
		return nil, fail("recorded, but the index was not updated", err)
	}
	if change.State == pkg.VersionRemoved {
		if err := v.deleteFiles(ctx, name, version); err != nil {
			return nil, fail("recorded, but not all files were deleted", err)
		}
	}
	return remaining, nil
}

// readStatus returns a version's record of changes, empty if it has none.
func (v *validator) readStatus(ctx context.Context, name, version string) (*pkg.VersionStatusRecord, int64, error) {
	record := &pkg.VersionStatusRecord{Schema: pkg.VersionStatusSchema, Name: name, Version: version}
	file := versionPrefix(name, version) + "status.json"
	data, generation, err := v.readObject(ctx, file)
	if err != nil {
		return nil, 0, err
	}
	if data != nil {
		if err := json.Unmarshal(data, record); err != nil {
			return nil, 0, fmt.Errorf("parse %s: %w", file, err)
		}
	}
	return record, generation, nil
}

// restoreRecord brings back the record of a version that was deleted before
// phase 3. `unpublish` then deleted every current file, but the bucket kept the
// old generations and still serves them. Returns nil if none is left.
func (v *validator) restoreRecord(ctx context.Context, name, version string) (*pkg.PackageMetadata, error) {
	prefix := versionPrefix(name, version)
	newest := map[string]*storage.ObjectAttrs{}
	for it := v.bucket.Objects(ctx, &storage.Query{Prefix: prefix, Versions: true}); ; {
		attrs, err := it.Next()
		if errors.Is(err, iterator.Done) {
			break
		}
		if err != nil {
			return nil, err
		}
		file := strings.TrimPrefix(attrs.Name, prefix)
		if containsString(recordFiles, file) && (newest[file] == nil || newest[file].Generation < attrs.Generation) {
			newest[file] = attrs
		}
	}
	if newest["metadata.json"] == nil {
		return nil, nil
	}
	// metadata.json last: it is what marks the version as present.
	for _, file := range []string{"history.json", "metadata.json"} {
		if attrs := newest[file]; attrs != nil {
			if err := copyObject(ctx, v.bucket, attrs, v.bucket.Object(attrs.Name)); err != nil {
				return nil, fmt.Errorf("%s: %w", attrs.Name, err)
			}
		}
	}
	return v.readMetadata(ctx, name, version)
}

// keepPrivately copies every stored generation of the files about to be
// removed. Each attempt has its own folder, so the service needs no right to
// read or replace what is there. The bucket deletes them after 12 months.
func (v *validator) keepPrivately(ctx context.Context, name, version, date string) error {
	return v.eachRemovableFile(ctx, name, version, func(attrs *storage.ObjectAttrs) error {
		target := fmt.Sprintf("%s%s/%d/%s", versionPrefix(name, version), date, attrs.Generation, path.Base(attrs.Name))
		return copyObject(ctx, v.bucket, attrs, v.private.Object(target))
	})
}

// copyObject copies one generation; the store refuses a damaged copy.
func copyObject(ctx context.Context, from *storage.BucketHandle, attrs *storage.ObjectAttrs, to *storage.ObjectHandle) error {
	reader, err := from.Object(attrs.Name).Generation(attrs.Generation).NewReader(ctx)
	if err != nil {
		return err
	}
	defer reader.Close()
	writer := to.NewWriter(ctx)
	writer.ContentType = attrs.ContentType
	writer.CRC32C, writer.SendCRC32C = attrs.CRC32C, true
	if _, err := io.Copy(writer, reader); err != nil {
		writer.Close()
		return err
	}
	return writer.Close()
}

// deleteFiles deletes every stored generation. The public bucket keeps old
// generations, and anyone can list and download them, so deleting only the
// current one would remove nothing.
func (v *validator) deleteFiles(ctx context.Context, name, version string) error {
	return v.eachRemovableFile(ctx, name, version, func(attrs *storage.ObjectAttrs) error {
		err := v.bucket.Object(attrs.Name).Generation(attrs.Generation).Delete(ctx)
		if errors.Is(err, storage.ErrObjectNotExist) {
			return nil
		}
		return err
	})
}

// eachRemovableFile visits every generation of every file that is not part of
// the public record.
func (v *validator) eachRemovableFile(ctx context.Context, name, version string, do func(*storage.ObjectAttrs) error) error {
	prefix := versionPrefix(name, version)
	for it := v.bucket.Objects(ctx, &storage.Query{Prefix: prefix, Versions: true}); ; {
		attrs, err := it.Next()
		if errors.Is(err, iterator.Done) {
			return nil
		}
		if err != nil {
			return err
		}
		if containsString(recordFiles, strings.TrimPrefix(attrs.Name, prefix)) {
			continue
		}
		if err := do(attrs); err != nil {
			return fmt.Errorf("%s: %w", attrs.Name, err)
		}
	}
}
