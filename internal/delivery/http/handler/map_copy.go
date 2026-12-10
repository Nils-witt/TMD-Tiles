package handler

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
	"nilswitt.dev/tmd-tiles/internal/delivery/http/auth"
	"nilswitt.dev/tmd-tiles/internal/delivery/http/handler/auditlog"
	"nilswitt.dev/tmd-tiles/internal/delivery/http/httputil"
	"nilswitt.dev/tmd-tiles/internal/domain"
	"nilswitt.dev/tmd-tiles/internal/infrastructure/postgres"
	"nilswitt.dev/tmd-tiles/internal/infrastructure/tilearchive"
	"nilswitt.dev/tmd-tiles/internal/usecase/access"
)

type mapCopyRequest struct {
	Name string `json:"name"`
}

// copyVersionFiles skips a version without a directory, whose row alone is
// enough to list it.
func copyVersionFiles(ctx context.Context, dataRoot string, perms tilearchive.ArchivePerms, srcID, dstID uuid.UUID, versions []string) error {
	if err := os.MkdirAll(tilearchive.MapDir(dataRoot, dstID), 0o750); err != nil {
		return fmt.Errorf("create map directory: %w", err)
	}

	if err := tilearchive.EnsureArchivesDir(dataRoot, perms.Dir); err != nil {
		return err
	}

	for _, v := range versions {
		src := tilearchive.MapVersionDir(dataRoot, srcID, v)

		if _, err := os.Stat(src); errors.Is(err, os.ErrNotExist) {
			continue
		}

		if err := tilearchive.CopyDir(ctx, src, tilearchive.MapVersionDir(dataRoot, dstID, v)); err != nil {
			return fmt.Errorf("copy version %s: %w", v, err)
		}

		// A version without an archive gets one from the startup backfill, the
		// copy too.
		err := tilearchive.CopyArchive(tilearchive.MapVersionArchivePath(dataRoot, srcID, v), tilearchive.MapVersionArchivePath(dataRoot, dstID, v), perms.File)
		if err != nil && !errors.Is(err, os.ErrNotExist) {
			return fmt.Errorf("copy version %s archive: %w", v, err)
		}
	}

	return nil
}

type mapCopyPlan struct {
	name        string
	actor       string
	versions    []string
	permissions bool
}

// planMapCopy reads the optional body and decides what of src the acting user's
// copy gets.
func planMapCopy(w http.ResponseWriter, r *http.Request, st *postgres.Store, src domain.MapRecord) (plan mapCopyPlan, ok bool) {
	var req mapCopyRequest

	body := http.MaxBytesReader(w, r.Body, httputil.MaxJSONBodySize)
	if err := json.NewDecoder(body).Decode(&req); err != nil && !errors.Is(err, io.EOF) {
		http.Error(w, "invalid request body", http.StatusBadRequest)
		return mapCopyPlan{}, false
	}

	if req.Name == "" {
		req.Name = src.Name + " (copy)"
	}

	actor := auth.UsernameFromContext(r.Context())

	versions, err := viewableMapVersions(r.Context(), st, src)
	if err != nil {
		writeStoreError(w, err, domain.ErrMapNotFound, http.StatusNotFound, "map not found", "failed to list map versions")
		return mapCopyPlan{}, false
	}

	// Whoever may administer the original may list its grants, so may carry
	// them over.
	permissions, err := access.New(st).CanAdminMap(r.Context(), auth.PrincipalFromContext(r.Context()), src.UUID)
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

// MapCopyHandler serves POST /maps/{id}/copy, creating a copy owned by the
// acting user. It needs can_create and view access to the original. The copy
// gets the original's visibility flags and every version the user may see, with
// tiles, geo objects, layers and aliases. Grants come along only if the user
// may administer the original, rather than being revealed. A synced map's copy
// is a local, editable map. A copy made through an MCP token joins the token's
// map list.
func MapCopyHandler(st *postgres.Store, dataRoot string, perms tilearchive.ArchivePerms, scopes MCPTokenScopes) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		id, ok := httputil.PathUUID(w, r, "id", "map id")
		if !ok {
			return
		}

		if !RequirePermission(w, r, st, func(p domain.Permissions) bool { return p.CanCreate }) {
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

		// Files first, then rows, so a map row never points at missing tiles. A
		// failure of either step removes what the other put in place.
		newID := uuid.Must(uuid.NewV7())

		if err := copyVersionFiles(r.Context(), dataRoot, perms, id, newID, plan.versions); err != nil {
			removeCopyDir(dataRoot, newID)
			slog.Error("failed to copy map files", "map_id", id, "copy_id", newID, "error", err)
			http.Error(w, "failed to copy map files", http.StatusInternalServerError)

			return
		}

		m, err := st.CopyMap(r.Context(), domain.MapCopy{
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
			case errors.Is(err, domain.ErrMapNotFound):
				http.Error(w, "map not found", http.StatusNotFound)
			case errors.Is(err, domain.ErrMapCopyStale):
				http.Error(w, "the map changed while it was being copied; try again", http.StatusConflict)
			default:
				slog.Error("failed to copy map", "map_id", id, "copy_id", newID, "error", err)
				http.Error(w, "failed to copy map", http.StatusInternalServerError)
			}

			return
		}

		auditlog.Record(r, st, auditlog.Map("copy", m.UUID, fmt.Sprintf("source=%s name=%q versions=%d permissions=%v", id, m.Name, len(plan.versions), plan.permissions)))
		addCreatedMapToMCPToken(r, st, scopes, m.UUID)

		httputil.WriteJSON(w, http.StatusCreated, m)
	}
}

func removeCopyDir(dataRoot string, id uuid.UUID) {
	if err := tilearchive.RemoveMapFiles(dataRoot, id); err != nil {
		slog.Error("failed to remove map copy directory", "map_id", id, "error", err)
	}
}
