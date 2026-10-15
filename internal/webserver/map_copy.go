package webserver

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"os"

	"github.com/google/uuid"
	"nilswitt.dev/tileserve-go/internal/auth"
	"nilswitt.dev/tileserve-go/internal/httputil"
	"nilswitt.dev/tileserve-go/internal/store"
	"nilswitt.dev/tileserve-go/internal/tilearchive"
	"nilswitt.dev/tileserve-go/internal/webserver/auditlog"
)

type mapCopyRequest struct {
	Name string `json:"name"`
}

// mayAdminMap reports whether username may administer m: they're a global
// admin or the map's owner, the same rule as requireMapAdmin — which is also
// who may list the map's grants.
func mayAdminMap(ctx context.Context, st *store.Store, m store.MapRecord, username string) (bool, error) {
	if m.Owner == username {
		return true, nil
	}

	perms, err := st.GetPermissions(ctx, username)
	if err != nil {
		return false, err
	}

	return perms.IsAdmin, nil
}

// copyVersionFiles copies the extracted tiles and the pre-built archive of
// each of versions from srcID's directory to dstID's, which it creates. A
// version without a directory (nothing was ever extracted for it) is skipped, matching how
// the row alone is enough for the rest of the server to list it.
func copyVersionFiles(ctx context.Context, dataRoot string, srcID, dstID uuid.UUID, versions []string) error {
	if err := os.MkdirAll(tilearchive.MapDir(dataRoot, dstID), 0o750); err != nil {
		return fmt.Errorf("create map directory: %w", err)
	}

	if err := os.MkdirAll(tilearchive.ArchivesDir(dataRoot), 0o750); err != nil {
		return fmt.Errorf("create archives directory: %w", err)
	}

	for _, v := range versions {
		src := tilearchive.MapVersionDir(dataRoot, srcID, v)

		if _, err := os.Stat(src); errors.Is(err, os.ErrNotExist) {
			continue
		}

		if err := tilearchive.CopyDir(ctx, src, tilearchive.MapVersionDir(dataRoot, dstID, v)); err != nil {
			return fmt.Errorf("copy version %s: %w", v, err)
		}

		// A version stored before archives existed has none until the
		// startup backfill builds it; the copy then gets one the same way.
		err := tilearchive.CopyFile(tilearchive.MapVersionArchivePath(dataRoot, srcID, v), tilearchive.MapVersionArchivePath(dataRoot, dstID, v))
		if err != nil && !errors.Is(err, os.ErrNotExist) {
			return fmt.Errorf("copy version %s archive: %w", v, err)
		}
	}

	return nil
}

// mapCopyPlan is what MapCopyHandler has decided to copy.
type mapCopyPlan struct {
	name        string
	actor       string
	versions    []string
	permissions bool
}

// planMapCopy reads the request's optional body and decides what of src the
// acting user gets in their copy (see MapCopyHandler). It writes the error
// response and returns ok=false if the request can't go ahead.
func planMapCopy(w http.ResponseWriter, r *http.Request, st *store.Store, src store.MapRecord) (plan mapCopyPlan, ok bool) {
	var req mapCopyRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil && !errors.Is(err, io.EOF) {
		http.Error(w, "invalid request body", http.StatusBadRequest)
		return mapCopyPlan{}, false
	}

	if req.Name == "" {
		req.Name = src.Name + " (copy)"
	}

	actor := auth.UsernameFromContext(r.Context())

	versions, err := viewableMapVersions(r.Context(), st, src)
	if err != nil {
		writeStoreError(w, err, store.ErrMapNotFound, http.StatusNotFound, "map not found", "failed to list map versions")
		return mapCopyPlan{}, false
	}

	permissions, err := mayAdminMap(r.Context(), st, src, actor)
	if err != nil {
		http.Error(w, "failed to check permissions", http.StatusInternalServerError)
		return mapCopyPlan{}, false
	}

	names := make([]string, len(versions))
	for i, v := range versions {
		names[i] = v.Version
	}

	return mapCopyPlan{name: req.Name, actor: actor, versions: names, permissions: permissions}, true
}

// MapCopyHandler serves POST /maps/{id}/copy: creates a copy of the map,
// owned by the acting user, and returns it (201). The optional JSON body's
// "name" names the copy; it defaults to the original's name plus " (copy)".
// It needs the global can_create permission, like creating a map, and view
// access to the original. The copy holds the original's visibility flags and
// every version the acting user may see (see viewableMapVersions) — their
// tiles, geo objects, layers and aliases. The original's per-user and
// per-group grants come along only if the acting user could list them (an
// admin or the original's owner, see mayAdminMap); for anyone else they are
// left out rather than revealed. A synced map can be copied: the copy is a
// plain local map that can be edited. A copy made through an MCP token is
// added to the token's map list (see addCreatedMapToMCPToken).
func MapCopyHandler(st *store.Store, dataRoot string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		id, ok := httputil.PathUUID(w, r, "id", "map id")
		if !ok {
			return
		}

		if !RequirePermission(w, r, st, func(p store.Permissions) bool { return p.CanCreate }) {
			return
		}

		src, ok := getViewableMap(w, r, st, id)
		if !ok {
			return
		}

		plan, ok := planMapCopy(w, r, st, src)
		if !ok {
			return
		}

		// Files first, then rows: a map row never points at missing tiles. A
		// failure of either step removes what the other put in place.
		newID := uuid.Must(uuid.NewV7())

		if err := copyVersionFiles(r.Context(), dataRoot, id, newID, plan.versions); err != nil {
			removeCopyDir(dataRoot, newID)
			slog.Error("failed to copy map files", "map_id", id, "copy_id", newID, "error", err)
			http.Error(w, "failed to copy map files", http.StatusInternalServerError)

			return
		}

		m, err := st.CopyMap(r.Context(), store.MapCopy{
			SourceID:    id,
			NewID:       newID,
			Name:        plan.name,
			Versions:    plan.versions,
			Permissions: plan.permissions,
			Actor:       plan.actor,
		})
		if err != nil {
			removeCopyDir(dataRoot, newID)

			switch {
			case errors.Is(err, store.ErrMapNotFound):
				http.Error(w, "map not found", http.StatusNotFound)
			case errors.Is(err, store.ErrMapCopyStale):
				http.Error(w, "the map changed while it was being copied; try again", http.StatusConflict)
			default:
				slog.Error("failed to copy map", "map_id", id, "copy_id", newID, "error", err)
				http.Error(w, "failed to copy map", http.StatusInternalServerError)
			}

			return
		}

		auditlog.RecordAudit(r, st, "copy", "map", m.UUID.String(), fmt.Sprintf("source=%s name=%q versions=%d permissions=%v", id, m.Name, len(plan.versions), plan.permissions))
		addCreatedMapToMCPToken(r, st, m.UUID)

		httputil.WriteJSON(w, http.StatusCreated, m)
	}
}

// removeCopyDir removes a half-made copy's directory and archives.
func removeCopyDir(dataRoot string, id uuid.UUID) {
	if err := tilearchive.RemoveMapFiles(dataRoot, id); err != nil {
		slog.Error("failed to remove map copy directory", "map_id", id, "error", err)
	}
}
