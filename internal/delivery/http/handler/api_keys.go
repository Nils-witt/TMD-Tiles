// Package handler implements the HTTP API handlers.
package handler

import (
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

// apiKeyRequest's ID must be a UUIDv7. For a key representing another
// tile server, it must be that server's UUID.
type apiKeyRequest struct {
	ID           string `json:"id"`
	Name         string `json:"name"`
	PublicKeyPEM string `json:"publicKeyPem"`
}

// The errors' text is the 400 response body.
var (
	errAPIKeyIDInvalid = errors.New("id must be a valid uuid")
	errAPIKeyIDNotV7   = errors.New("id must be a UUIDv7")
)

// parseAPIKeyID only accepts UUIDv7, keeping the primary key index
// time-ordered. Only creation checks this, so older keys keep working.
func parseAPIKeyID(s string) (uuid.UUID, error) {
	id, err := uuid.Parse(s)
	if err != nil {
		return uuid.UUID{}, errAPIKeyIDInvalid
	}

	if id.Version() != 7 || id.Variant() != uuid.RFC4122 {
		return uuid.UUID{}, errAPIKeyIDNotV7
	}

	return id, nil
}

// APIKeysListHandler serves GET /users/{username}/api-keys (admin-only).
func APIKeysListHandler(st *postgres.Store) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		username := r.PathValue("username")

		keys, err := st.ListAPIKeys(r.Context(), username)
		if err != nil {
			http.Error(w, "failed to list api keys", http.StatusInternalServerError)
			return
		}

		httputil.WriteJSON(w, http.StatusOK, keys)
	}
}

// APIKeyCreateHandler serves POST /users/{username}/api-keys (admin-only).
func APIKeyCreateHandler(st *postgres.Store) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		username := r.PathValue("username")

		var req apiKeyRequest
		if !httputil.DecodeJSON(w, r, &req) {
			return
		}

		if req.PublicKeyPEM == "" {
			http.Error(w, "publicKeyPem is required", http.StatusBadRequest)
			return
		}

		if req.ID == "" {
			http.Error(w, "id is required", http.StatusBadRequest)
			return
		}

		id, err := parseAPIKeyID(req.ID)
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}

		rec, err := st.CreateAPIKey(r.Context(), username, req.Name, auth.UsernameFromContext(r.Context()), req.PublicKeyPEM, id)
		if err != nil {
			if errors.Is(err, domain.ErrInvalidPublicKeyPEM) {
				http.Error(w, err.Error(), http.StatusBadRequest)
				return
			}

			if errors.Is(err, domain.ErrAPIKeyIDExists) {
				http.Error(w, err.Error(), http.StatusConflict)
				return
			}

			writeStoreError(w, err, domain.ErrUserNotFound, http.StatusNotFound, "user not found", "failed to create api key")

			return
		}

		auditlog.Record(r, st, auditlog.Admin(events.EntityAPIKey, "create", rec.ID.String(), fmt.Sprintf("owner=%s name=%q", username, req.Name)))

		httputil.WriteJSON(w, http.StatusCreated, rec)
	}
}

// APIKeyDeleteHandler serves DELETE /users/{username}/api-keys/{id}
// (admin-only).
func APIKeyDeleteHandler(st *postgres.Store) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		username := r.PathValue("username")

		id, ok := httputil.PathUUID(w, r, "id", "api key id")
		if !ok {
			return
		}

		if err := st.RevokeAPIKey(r.Context(), username, id); err != nil {
			writeStoreError(w, err, domain.ErrAPIKeyNotFound, http.StatusNotFound, "api key not found", "failed to revoke api key")
			return
		}

		auditlog.Record(r, st, auditlog.Admin(events.EntityAPIKey, "revoke", id.String(), "owner="+username))

		w.WriteHeader(http.StatusNoContent)
	}
}

type apiKeyScopeRequest struct {
	Versions []string `json:"versions"`
}

// APIKeyScopesListHandler serves GET
// /users/{username}/api-keys/{id}/scopes (admin-only).
func APIKeyScopesListHandler(st *postgres.Store) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		username := r.PathValue("username")

		id, ok := httputil.PathUUID(w, r, "id", "api key id")
		if !ok {
			return
		}

		scopes, err := st.ListAPIKeyScopes(r.Context(), username, id)
		if err != nil {
			httputil.WriteJSON(w, http.StatusInternalServerError, map[string]string{"error": "failed to list api key scopes"})
			return
		}

		httputil.WriteJSON(w, http.StatusOK, scopes)
	}
}

// APIKeyScopesClearHandler serves DELETE /users/{username}/api-keys/{id}/scopes
// (admin-only), restoring unrestricted access.
func APIKeyScopesClearHandler(st *postgres.Store) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		username := r.PathValue("username")

		id, ok := httputil.PathUUID(w, r, "id", "api key id")
		if !ok {
			return
		}

		if err := st.ClearAPIKeyScope(r.Context(), username, id); err != nil {
			writeStoreError(w, err, domain.ErrAPIKeyNotFound, http.StatusNotFound, "api key not found", "failed to clear api key scope")
			return
		}

		auditlog.Record(r, st, auditlog.Admin(events.EntityAPIKeyScope, "revoke", id.String(), "owner="+username+" cleared all scopes"))

		w.WriteHeader(http.StatusNoContent)
	}
}

// APIKeyScopeSetHandler serves PUT
// /users/{username}/api-keys/{id}/scopes/{mapId} (admin-only).
func APIKeyScopeSetHandler(st *postgres.Store) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		username := r.PathValue("username")

		id, ok := httputil.PathUUID(w, r, "id", "api key id")
		if !ok {
			return
		}

		mapID, ok := httputil.PathUUID(w, r, "mapId", "map id")
		if !ok {
			return
		}

		var req apiKeyScopeRequest
		if !httputil.DecodeJSON(w, r, &req) {
			return
		}

		scope, err := st.SetAPIKeyScope(r.Context(), username, id, mapID, req.Versions)
		if err != nil {
			if errors.Is(err, domain.ErrAPIKeyScopeInvalid) {
				http.Error(w, err.Error(), http.StatusBadRequest)
				return
			}

			writeStoreError(w, err, domain.ErrAPIKeyNotFound, http.StatusNotFound, "api key not found", "failed to set api key scope")

			return
		}

		auditlog.Record(r, st, auditlog.Admin(events.EntityAPIKeyScope, "grant", id.String()+":"+mapID.String(), fmt.Sprintf("owner=%s versions=%v", username, req.Versions)))

		httputil.WriteJSON(w, http.StatusOK, scope)
	}
}

// APIKeyScopeDeleteHandler serves DELETE
// /users/{username}/api-keys/{id}/scopes/{mapId} (admin-only).
func APIKeyScopeDeleteHandler(st *postgres.Store) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		username := r.PathValue("username")

		id, ok := httputil.PathUUID(w, r, "id", "api key id")
		if !ok {
			return
		}

		mapID, ok := httputil.PathUUID(w, r, "mapId", "map id")
		if !ok {
			return
		}

		if err := st.DeleteAPIKeyScope(r.Context(), username, id, mapID); err != nil {
			writeStoreError(w, err, domain.ErrAPIKeyNotFound, http.StatusNotFound, "api key not found", "failed to delete api key scope")
			return
		}

		auditlog.Record(r, st, auditlog.Admin(events.EntityAPIKeyScope, "revoke", id.String()+":"+mapID.String(), "owner="+username))

		w.WriteHeader(http.StatusNoContent)
	}
}
