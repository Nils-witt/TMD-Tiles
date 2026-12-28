package handler

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"os"
	"path/filepath"

	"github.com/google/uuid"
	"nilswitt.dev/tmd-tiles/internal/delivery/http/auth"
	"nilswitt.dev/tmd-tiles/internal/delivery/http/handler/auditlog"
	"nilswitt.dev/tmd-tiles/internal/delivery/http/httputil"
	"nilswitt.dev/tmd-tiles/internal/domain"
	"nilswitt.dev/tmd-tiles/internal/usecase/access"

	"nilswitt.dev/tmd-tiles/internal/infrastructure/postgres"
	"nilswitt.dev/tmd-tiles/internal/infrastructure/tilearchive"
)

// UploadMapVersionHandler serves POST /maps/{id}/upload, which takes the
// whole archive in one request. Large archives over unreliable links go
// through the resumable upload sessions instead (upload_sessions.go).
// maxSize caps the archive in bytes.
func UploadMapVersionHandler(st *postgres.Store, dataRoot string, perms tilearchive.ArchivePerms, maxSize int64) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		id, ok := httputil.PathUUID(w, r, "id", "map id")
		if !ok {
			return
		}

		if !requireMapPermission(w, r, st, id, access.ActionUploadVersion) {
			return
		}

		if !requireNotSynced(w, r, st, id) {
			return
		}

		tmpPath, ok := receiveUpload(w, r, maxSize)
		if !ok {
			return
		}
		defer func() { _ = os.Remove(tmpPath) }()

		m, verr := publishVersion(r.Context(), st, dataRoot, perms, id, auth.UsernameFromContext(r.Context()), tmpPath)
		if verr != nil {
			http.Error(w, verr.msg, verr.status)
			return
		}

		auditlog.Record(r, st, auditlog.MapVersion("upload", id, m.CurrentVersion))

		httputil.WriteJSON(w, http.StatusCreated, m)
	}
}

// versionError is publishVersion's answer to the client. A status below 500
// means the archive itself is unusable, so retrying it can't help.
type versionError struct {
	status int
	msg    string
}

// publishVersion turns the archive at archivePath into map id's next version:
// it extracts and indexes it, builds its download archive and only then
// records the version, the moment it goes live. The archive file is left to
// the caller.
func publishVersion(
	ctx context.Context, st *postgres.Store, dataRoot string, perms tilearchive.ArchivePerms, id uuid.UUID, actor, archivePath string,
) (domain.MapRecord, *versionError) {
	dir := tilearchive.MapDir(dataRoot, id)

	stagingDir, verr := extractUploadedArchive(archivePath, dir)
	if verr != nil {
		return domain.MapRecord{}, verr
	}
	defer func() { _ = os.RemoveAll(stagingDir) }()

	if err := tilearchive.WriteTileIndex(stagingDir); err != nil {
		return domain.MapRecord{}, &versionError{http.StatusInternalServerError, "failed to build tile index"}
	}

	// Computed from the staging directory so the version is recorded with
	// its bounds in one step.
	bounds, err := tilearchive.ComputeBounds(stagingDir)
	if err != nil && !errors.Is(err, tilearchive.ErrNoTiles) {
		return domain.MapRecord{}, &versionError{http.StatusInternalServerError, "failed to compute bounds"}
	}

	// Built before the version is recorded, so no version lacks its
	// archive. The number isn't known yet, so it's staged next to the
	// staging directory and renamed into place below, atomically on the
	// same filesystem.
	stagingArchive := stagingDir + ".zip"
	if err := tilearchive.WriteVersionArchive(stagingDir, stagingArchive, perms.File); err != nil {
		return domain.MapRecord{}, &versionError{http.StatusInternalServerError, "failed to build version archive"}
	}
	defer func() { _ = os.Remove(stagingArchive) }()

	m, err := st.IncrementMapVersion(ctx, id, actor, (*domain.MapVersionBounds)(bounds))
	if errors.Is(err, domain.ErrMapNotFound) {
		return domain.MapRecord{}, &versionError{http.StatusNotFound, "map not found"}
	}

	if err != nil {
		return domain.MapRecord{}, &versionError{http.StatusInternalServerError, "failed to record new version"}
	}

	destDir := filepath.Join(dir, m.CurrentVersion)
	if err := os.Rename(stagingDir, destDir); err != nil {
		return domain.MapRecord{}, &versionError{http.StatusInternalServerError, "failed to store version"}
	}

	// The archive handlers zip on the fly if this is missing, and the next
	// startup rebuilds it.
	if err := storeStagedArchive(stagingArchive, dataRoot, perms, id, m.CurrentVersion); err != nil {
		slog.ErrorContext(ctx, "failed to store version archive", "map_id", id, "version", m.CurrentVersion, "error", err)
	}

	return m, nil
}

func receiveUpload(w http.ResponseWriter, r *http.Request, maxSize int64) (string, bool) {
	r.Body = http.MaxBytesReader(w, r.Body, maxSize)

	tmpFile, err := os.CreateTemp("", "tileserve-upload-*")
	if err != nil {
		http.Error(w, "failed to buffer upload", http.StatusInternalServerError)
		return "", false
	}
	defer func() { _ = tmpFile.Close() }()

	if _, err := io.Copy(tmpFile, r.Body); err != nil {
		_ = os.Remove(tmpFile.Name())

		if _, ok := errors.AsType[*http.MaxBytesError](err); ok {
			http.Error(w, "upload too large", http.StatusRequestEntityTooLarge)
			return "", false
		}

		http.Error(w, "failed to read upload", http.StatusBadRequest)

		return "", false
	}

	if err := tmpFile.Close(); err != nil {
		_ = os.Remove(tmpFile.Name())

		http.Error(w, "failed to buffer upload", http.StatusInternalServerError)

		return "", false
	}

	return tmpFile.Name(), true
}

// extractUploadedArchive returns a staging directory the caller must remove.
// On failure it has cleaned up.
func extractUploadedArchive(archivePath, dir string) (string, *versionError) {
	stagingDir, err := tilearchive.ExtractArchive(archivePath, dir)
	if err == nil {
		return stagingDir, nil
	}

	switch {
	case errors.Is(err, tilearchive.ErrArchiveTooLarge):
		return "", &versionError{http.StatusRequestEntityTooLarge, err.Error()}
	case errors.Is(err, tilearchive.ErrUnsupportedFormat), errors.Is(err, tilearchive.ErrInvalidArchive):
		return "", &versionError{http.StatusBadRequest, err.Error()}
	default:
		return "", &versionError{http.StatusInternalServerError, "failed to extract archive"}
	}
}

// storeStagedArchive creates the archives directory for the first archive.
func storeStagedArchive(stagingArchive, dataRoot string, perms tilearchive.ArchivePerms, id uuid.UUID, version string) error {
	if err := tilearchive.EnsureArchivesDir(dataRoot, perms.Dir); err != nil {
		return err
	}

	return os.Rename(stagingArchive, tilearchive.MapVersionArchivePath(dataRoot, id, version))
}
