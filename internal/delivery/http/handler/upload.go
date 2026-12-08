package handler

import (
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

const maxUploadSize = 1 << 30 // 1 GiB

// UploadMapVersionHandler serves POST /maps/{id}/upload.
func UploadMapVersionHandler(st *postgres.Store, dataRoot string, perms tilearchive.ArchivePerms) http.HandlerFunc {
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

		tmpPath, ok := receiveUpload(w, r)
		if !ok {
			return
		}
		defer func() { _ = os.Remove(tmpPath) }()

		dir := tilearchive.MapDir(dataRoot, id)

		stagingDir, ok := extractUploadedArchive(w, tmpPath, dir)
		if !ok {
			return
		}
		defer func() { _ = os.RemoveAll(stagingDir) }()

		if err := tilearchive.WriteTileIndex(stagingDir); err != nil {
			http.Error(w, "failed to build tile index", http.StatusInternalServerError)
			return
		}

		// Computed from the staging directory so the version is recorded with
		// its bounds in one step.
		bounds, err := tilearchive.ComputeBounds(stagingDir)
		if err != nil && !errors.Is(err, tilearchive.ErrNoTiles) {
			http.Error(w, "failed to compute bounds", http.StatusInternalServerError)
			return
		}

		// Built before the version is recorded, so no version lacks its
		// archive. The number isn't known yet, so it's staged next to the
		// staging directory and renamed into place below, atomically on the
		// same filesystem.
		stagingArchive := stagingDir + ".zip"
		if err := tilearchive.WriteVersionArchive(stagingDir, stagingArchive, perms.File); err != nil {
			http.Error(w, "failed to build version archive", http.StatusInternalServerError)
			return
		}
		defer func() { _ = os.Remove(stagingArchive) }()

		m, err := st.IncrementMapVersion(r.Context(), id, auth.UsernameFromContext(r.Context()), (*domain.MapVersionBounds)(bounds))
		if err != nil {
			writeStoreError(w, err, domain.ErrMapNotFound, http.StatusNotFound, "map not found", "failed to record new version")
			return
		}

		destDir := filepath.Join(dir, m.CurrentVersion)
		if err := os.Rename(stagingDir, destDir); err != nil {
			http.Error(w, "failed to store version", http.StatusInternalServerError)
			return
		}

		// The archive handlers zip on the fly if this is missing, and the next
		// startup rebuilds it.
		if err := storeStagedArchive(stagingArchive, dataRoot, perms, id, m.CurrentVersion); err != nil {
			slog.Error("failed to store version archive", "map_id", id, "version", m.CurrentVersion, "error", err)
		}

		auditlog.Record(r, st, auditlog.MapVersion("upload", id, m.CurrentVersion))

		httputil.WriteJSON(w, http.StatusCreated, m)
	}
}

func receiveUpload(w http.ResponseWriter, r *http.Request) (string, bool) {
	r.Body = http.MaxBytesReader(w, r.Body, maxUploadSize)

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

// extractUploadedArchive returns a staging directory the caller must remove. On
// failure it has answered and cleaned up.
func extractUploadedArchive(w http.ResponseWriter, tmpPath, dir string) (string, bool) {
	stagingDir, err := tilearchive.ExtractArchive(tmpPath, dir)
	if err == nil {
		return stagingDir, true
	}

	switch {
	case errors.Is(err, tilearchive.ErrArchiveTooLarge):
		http.Error(w, err.Error(), http.StatusRequestEntityTooLarge)
	case errors.Is(err, tilearchive.ErrUnsupportedFormat):
		http.Error(w, err.Error(), http.StatusBadRequest)
	case errors.Is(err, tilearchive.ErrInvalidArchive):
		http.Error(w, err.Error(), http.StatusBadRequest)
	default:
		http.Error(w, "failed to extract archive", http.StatusInternalServerError)
	}

	return "", false
}

// storeStagedArchive creates the archives directory for the first archive.
func storeStagedArchive(stagingArchive, dataRoot string, perms tilearchive.ArchivePerms, id uuid.UUID, version string) error {
	if err := tilearchive.EnsureArchivesDir(dataRoot, perms.Dir); err != nil {
		return err
	}

	return os.Rename(stagingArchive, tilearchive.MapVersionArchivePath(dataRoot, id, version))
}
