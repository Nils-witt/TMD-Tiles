package webserver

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
	"nilswitt.dev/tileserve-go/internal/httputil"

	"nilswitt.dev/tileserve-go/internal/store"
	"nilswitt.dev/tileserve-go/internal/tilearchive"
)

// mapVersionArchiveHandler serves a zip of an entire map version's
// extracted tile directory (tiles + index.json) in one response. It backs
// two routes with different gating: MapVersionArchiveHandler (a
// server-to-server sync puller, internal/sync, can pull a whole version
// without one HTTP request per tile file, gated the same way as
// bounds/geo-objects, via getViewableMap) and MapVersionDownloadHandler (the
// UI's per-version download button, admin-only, gated via guardAdmin at
// registration). Unlike ServeMapVersionFileHandler, neither is reachable
// anonymously.
//
// The zip pre-built when the version was stored
// (tilearchive.MapVersionArchivePath) is served as a file, with Range and
// Content-Length support. Only if it's missing (a version stored before
// archives existed, before the startup backfill has reached it) is the zip
// streamed on the fly instead.
func mapVersionArchiveHandler(dataRoot string, id uuid.UUID, version string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		// Defense in depth: ensure version is a single numeric segment before
		// using it in filesystem path construction.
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

// servePrebuiltArchive serves the zip at archivePath, reporting false
// (having written nothing) if it doesn't exist or can't be opened, so the
// caller can fall back to streamVersionArchive.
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

// streamVersionArchive zips versionDir straight into the response.
func streamVersionArchive(w http.ResponseWriter, versionDir string) {
	zw := zip.NewWriter(w)
	defer func() { _ = zw.Close() }()

	// Errors from here on can't be surfaced as an HTTP status: headers
	// are already flushed once streaming starts. A failure mid-walk
	// just produces a truncated zip, which the puller's zip.OpenReader
	// on the fully-downloaded file naturally rejects — the standard
	// streaming-zip trade-off.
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

// MapVersionArchiveHandler serves GET /maps/{id}/version/{version}/archive:
// a whole-version zip for a server-to-server sync puller, gated the same
// way as bounds/geo-objects (getViewableMap).
func MapVersionArchiveHandler(st *store.Store, dataRoot string) http.HandlerFunc {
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

// MapVersionDownloadHandler serves GET /maps/{id}/version/{version}/download:
// the UI's per-version "download this version as a zip" button. It serves
// the same zip as MapVersionArchiveHandler, but is admin-only — gated via
// guardAdmin at registration rather than getViewableMap.
func MapVersionDownloadHandler(st *store.Store, dataRoot string) http.HandlerFunc {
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
