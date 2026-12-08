package handler

import (
	"context"
	"errors"
	"fmt"
	"net/http"

	"github.com/google/uuid"
	"nilswitt.dev/tmd-tiles/internal/auth"
	"nilswitt.dev/tmd-tiles/internal/delivery/http/handler/auditlog"
	"nilswitt.dev/tmd-tiles/internal/domain"
	"nilswitt.dev/tmd-tiles/internal/events"
	"nilswitt.dev/tmd-tiles/internal/httputil"

	"nilswitt.dev/tmd-tiles/internal/infrastructure/postgres"
)

// syncManager keeps webserver from importing internal/sync.
type syncManager interface {
	Trigger(id uuid.UUID) error
	Logs(id uuid.UUID) []domain.SyncLogEntry
	ListRemoteMaps(ctx context.Context, id uuid.UUID) ([]domain.MapRecord, error)
	// Reconcile starts workers for new enabled remotes at once.
	Reconcile(ctx context.Context)
}

type syncRemoteRequest struct {
	Name            string `json:"name"`
	BaseURL         string `json:"baseUrl"`
	PollIntervalSec int    `json:"pollIntervalSec"`
	Enabled         bool   `json:"enabled"`
	SyncAllMaps     bool   `json:"syncAllMaps"`
	SyncNewMaps     bool   `json:"syncNewMaps"`
	SyncGeoObjects  bool   `json:"syncGeoObjects"`
	// SelectedMapIDs is a pointer so omitting it leaves the selection alone,
	// while an empty list clears it.
	SelectedMapIDs *[]string `json:"selectedMapUuids,omitempty"`
}

// input converts a decoded request into the store's input for actor.
func (req syncRemoteRequest) input(actor string) domain.SyncRemoteInput {
	return domain.SyncRemoteInput{
		Name:            req.Name,
		BaseURL:         req.BaseURL,
		PollIntervalSec: req.PollIntervalSec,
		Enabled:         req.Enabled,
		SyncAllMaps:     req.SyncAllMaps,
		SyncNewMaps:     req.SyncNewMaps,
		SyncGeoObjects:  req.SyncGeoObjects,
		Actor:           actor,
	}
}

// SyncRemotesListHandler serves GET /sync/remotes (admin-only).
func SyncRemotesListHandler(st *postgres.Store) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		remotes, err := st.ListSyncRemotes(r.Context())
		if err != nil {
			http.Error(w, "failed to list sync remotes", http.StatusInternalServerError)
			return
		}

		httputil.WriteJSON(w, http.StatusOK, remotes)
	}
}

// SyncRemoteCreateHandler serves POST /sync/remotes (admin-only) and starts an
// enabled remote's sync at once. The base URL must use https unless allowHTTP
// is set (see httputil.ValidateBaseURL).
func SyncRemoteCreateHandler(st *postgres.Store, mgr syncManager, allowHTTP bool) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var req syncRemoteRequest
		if !httputil.DecodeJSON(w, r, &req) {
			return
		}

		if !validateSyncRemoteRequest(w, req, allowHTTP) {
			return
		}

		var rawSelection []string
		if req.SelectedMapIDs != nil {
			rawSelection = *req.SelectedMapIDs
		}

		selectedMapIDs, ok := parseUUIDList(w, rawSelection)
		if !ok {
			return
		}

		sr, err := st.CreateSyncRemote(r.Context(), req.input(auth.UsernameFromContext(r.Context())))
		if err != nil {
			http.Error(w, "failed to create sync remote", http.StatusInternalServerError)
			return
		}

		if err := st.SetSyncRemoteSelectedMaps(r.Context(), sr.ID, selectedMapIDs); err != nil {
			http.Error(w, "failed to save selected maps", http.StatusInternalServerError)
			return
		}

		auditlog.Record(r, st, auditlog.Admin(events.EntitySyncRemote, "create", sr.ID.String(), fmt.Sprintf("name=%q baseUrl=%q", sr.Name, sr.BaseURL)))

		mgr.Reconcile(r.Context())

		httputil.WriteJSON(w, http.StatusCreated, sr)
	}
}

func validateSyncRemoteRequest(w http.ResponseWriter, req syncRemoteRequest, allowHTTP bool) bool {
	if req.Name == "" || req.BaseURL == "" {
		http.Error(w, "name and baseUrl are required", http.StatusBadRequest)
		return false
	}

	if err := httputil.ValidateBaseURL(req.BaseURL, allowHTTP); err != nil {
		hint := ""
		if !allowHTTP {
			hint = " (plain http needs SYNC_ALLOW_HTTP)"
		}

		http.Error(w, "baseUrl: "+err.Error()+hint, http.StatusBadRequest)

		return false
	}

	if req.PollIntervalSec <= 0 {
		http.Error(w, "pollIntervalSec must be positive", http.StatusBadRequest)
		return false
	}

	return true
}

func parseUUIDList(w http.ResponseWriter, raw []string) ([]uuid.UUID, bool) {
	ids := make([]uuid.UUID, 0, len(raw))

	for _, s := range raw {
		id, err := uuid.Parse(s)
		if err != nil {
			http.Error(w, "selectedMapUuids must be valid uuids", http.StatusBadRequest)
			return nil, false
		}

		ids = append(ids, id)
	}

	return ids, true
}

// SyncRemoteGetHandler serves GET /sync/remotes/{id} (admin-only).
func SyncRemoteGetHandler(st *postgres.Store) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		id, ok := httputil.PathUUID(w, r, "id", "sync remote id")
		if !ok {
			return
		}

		sr, err := st.GetSyncRemote(r.Context(), id)
		if err != nil {
			writeStoreError(w, err, domain.ErrSyncRemoteNotFound, http.StatusNotFound, "sync remote not found", "failed to get sync remote")
			return
		}

		httputil.WriteJSON(w, http.StatusOK, sr)
	}
}

// SyncRemoteUpdateHandler serves PUT /sync/remotes/{id} (admin-only), with the
// same base URL rule as SyncRemoteCreateHandler.
func SyncRemoteUpdateHandler(st *postgres.Store, allowHTTP bool) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		id, ok := httputil.PathUUID(w, r, "id", "sync remote id")
		if !ok {
			return
		}

		var req syncRemoteRequest
		if !httputil.DecodeJSON(w, r, &req) {
			return
		}

		if !validateSyncRemoteRequest(w, req, allowHTTP) {
			return
		}

		var selectedMapIDs []uuid.UUID

		if req.SelectedMapIDs != nil {
			var ok bool

			selectedMapIDs, ok = parseUUIDList(w, *req.SelectedMapIDs)
			if !ok {
				return
			}
		}

		sr, err := st.UpdateSyncRemote(r.Context(), id, req.input(auth.UsernameFromContext(r.Context())))
		if err != nil {
			writeStoreError(w, err, domain.ErrSyncRemoteNotFound, http.StatusNotFound, "sync remote not found", "failed to update sync remote")
			return
		}

		if req.SelectedMapIDs != nil {
			if err := st.SetSyncRemoteSelectedMaps(r.Context(), sr.ID, selectedMapIDs); err != nil {
				http.Error(w, "failed to save selected maps", http.StatusInternalServerError)
				return
			}
		}

		auditlog.Record(r, st, auditlog.Admin(events.EntitySyncRemote, "update", sr.ID.String(), fmt.Sprintf("name=%q baseUrl=%q enabled=%v", sr.Name, sr.BaseURL, sr.Enabled)))

		httputil.WriteJSON(w, http.StatusOK, sr)
	}
}

// SyncRemoteDeleteHandler serves DELETE /sync/remotes/{id} (admin-only).
//
//nolint:dupl // structurally the same simple "delete by id" handler as GroupDeleteHandler; each entity's own delete endpoint follows this same idiom throughout the package, and a shared generic helper isn't worth the indirection for a handful of lines
func SyncRemoteDeleteHandler(st *postgres.Store) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		id, ok := httputil.PathUUID(w, r, "id", "sync remote id")
		if !ok {
			return
		}

		if err := st.DeleteSyncRemote(r.Context(), id); err != nil {
			writeStoreError(w, err, domain.ErrSyncRemoteNotFound, http.StatusNotFound, "sync remote not found", "failed to delete sync remote")
			return
		}

		auditlog.Record(r, st, auditlog.Admin(events.EntitySyncRemote, "delete", id.String(), ""))

		w.WriteHeader(http.StatusNoContent)
	}
}

// SyncRemoteTriggerHandler serves POST /sync/remotes/{id}/trigger (admin-only).
func SyncRemoteTriggerHandler(st *postgres.Store, mgr syncManager) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		id, ok := httputil.PathUUID(w, r, "id", "sync remote id")
		if !ok {
			return
		}

		if err := mgr.Trigger(id); err != nil {
			http.Error(w, "sync remote is not currently running (check it exists and is enabled)", http.StatusConflict)
			return
		}

		auditlog.Record(r, st, auditlog.Admin(events.EntitySyncRemote, "trigger", id.String(), ""))

		w.WriteHeader(http.StatusAccepted)
	}
}

// SyncRemoteLogsHandler serves GET /sync/remotes/{id}/logs (admin-only). An
// unknown id simply has no entries, so it gets no 404.
func SyncRemoteLogsHandler(mgr syncManager) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		id, ok := httputil.PathUUID(w, r, "id", "sync remote id")
		if !ok {
			return
		}

		httputil.WriteJSON(w, http.StatusOK, mgr.Logs(id))
	}
}

// SyncRemoteRemoteMapsHandler serves GET /sync/remotes/{id}/remote-maps
// (admin-only): the maps available on the remote, for the selective-sync
// picker. An unreachable remote is a 502.
func SyncRemoteRemoteMapsHandler(mgr syncManager) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		id, ok := httputil.PathUUID(w, r, "id", "sync remote id")
		if !ok {
			return
		}

		maps, err := mgr.ListRemoteMaps(r.Context(), id)
		if err != nil {
			if errors.Is(err, domain.ErrSyncRemoteNotFound) {
				http.Error(w, "sync remote not found", http.StatusNotFound)
				return
			}

			http.Error(w, "failed to list remote maps: "+err.Error(), http.StatusBadGateway)

			return
		}

		httputil.WriteJSON(w, http.StatusOK, maps)
	}
}

// SyncRemoteSelectedMapsHandler serves GET /sync/remotes/{id}/selected-maps
// (admin-only).
func SyncRemoteSelectedMapsHandler(st *postgres.Store) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		id, ok := httputil.PathUUID(w, r, "id", "sync remote id")
		if !ok {
			return
		}

		ids, err := st.ListSyncRemoteSelectedMaps(r.Context(), id)
		if err != nil {
			http.Error(w, "failed to list selected maps", http.StatusInternalServerError)
			return
		}

		httputil.WriteJSON(w, http.StatusOK, ids)
	}
}
