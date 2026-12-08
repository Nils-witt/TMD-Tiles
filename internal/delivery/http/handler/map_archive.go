package handler

import (
	"archive/zip"
	"errors"
	"io"
	"io/fs"
	"log/slog"
	"net/http"
	"os"
	"path/filepath"

	"github.com/google/uuid"
	"nilswitt.dev/tmd-tiles/internal/delivery/http/httputil"

	"nilswitt.dev/tmd-tiles/internal/infrastructure/postgres"
	"nilswitt.dev/tmd-tiles/internal/infrastructure/tilearchive"
)

// mapVersionArchiveHandler serves a version's zip for MapVersionArchiveHandler
// (sync pullers) and MapVersionDownloadHandler (the UI, admin-only), neither
// reachable anonymously. It serves the archive built at upload, with Range
// support, and only streams a zip on the fly for a version whose archive hasn't
// been backfilled yet.
func mapVersionArchiveHandler(dataRoot string, id uuid.UUID, version string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		// Defense in depth before building a filesystem path.
		if !tilearchive.NumericSegmentRE.MatchString(version) {
			http.Error(w, "invalid version", http.StatusBadRequest)
			return
		}

		versionDir := tilearchive.MapVersionDir(dataRoot, id, version)

		if _, err := os.Stat(versionDir); err != nil {
			http.Error(w, "version not found", http.StatusNotFound)
			return
		}

		w.Header().Set("Content-Type", "application/zip")
		w.Header().Set("Content-Disposition", `attachment; filename="version.zip"`)

		if servePrebuiltArchive(w, r, tilearchive.MapVersionArchivePath(dataRoot, id, version)) {
			return
		}

		streamVersionArchive(w, versionDir)
	}
}

// servePrebuiltArchive writes nothing and returns false if the archive can't be
// opened.
func servePrebuiltArchive(w http.ResponseWriter, r *http.Request, archivePath string) bool {
	f, err := os.Open(archivePath) //nolint:gosec // G304: archivePath is built from a parsed map UUID and a numeric version under the server data root
	if err != nil {
		if !errors.Is(err, os.ErrNotExist) {
			slog.Error("failed to open version archive", "path", archivePath, "error", err)
		}

		return false
	}
	defer func() { _ = f.Close() }()

	fi, err := f.Stat()
	if err != nil {
		slog.Error("failed to stat version archive", "path", archivePath, "error", err)
		return false
	}

	http.ServeContent(w, r, "", fi.ModTime(), f)

	return true
}

func streamVersionArchive(w http.ResponseWriter, versionDir string) {
	zw := zip.NewWriter(w)
	defer func() { _ = zw.Close() }()

	// Headers are flushed once streaming starts, so a failure only truncates
	// the zip, which the puller's zip.OpenReader rejects.
	_ = filepath.WalkDir(versionDir, func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}

		rel, err := filepath.Rel(versionDir, path)
		if err != nil {
			return err
		}

		fw, err := zw.Create(filepath.ToSlash(rel))
		if err != nil {
			return err
		}

		f, err := os.Open(path) //nolint:gosec // path comes from WalkDir over versionDir, not user input
		if err != nil {
			return err
		}
		defer func() { _ = f.Close() }()

		_, err = io.Copy(fw, f)

		return err
	})
}

// MapVersionArchiveHandler serves GET /maps/{id}/version/{version}/archive for
// sync pullers.
func MapVersionArchiveHandler(st *postgres.Store, dataRoot string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		id, ok := httputil.PathUUID(w, r, "id", "map id")
		if !ok {
			return
		}

		if _, ok := getViewableMap(w, r, st, id); !ok {
			return
		}

		version, ok := resolveVersionSegment(w, r, st, id, r.PathValue("version"))
		if !ok {
			return
		}

		mapVersionArchiveHandler(dataRoot, id, version)(w, r)
	}
}

// MapVersionDownloadHandler serves GET /maps/{id}/version/{version}/download
// for the UI, admin-only through guardAdmin.
func MapVersionDownloadHandler(st *postgres.Store, dataRoot string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		id, ok := httputil.PathUUID(w, r, "id", "map id")
		if !ok {
			return
		}

		version, ok := resolveVersionSegment(w, r, st, id, r.PathValue("version"))
		if !ok {
			return
		}

		mapVersionArchiveHandler(dataRoot, id, version)(w, r)
	}
}
