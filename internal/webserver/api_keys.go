// Package webserver implements the HTTP handlers for tileserve-go's API.
package webserver

import (
	"errors"
	"fmt"
	"net/http"

	"github.com/google/uuid"

	"nilswitt.dev/tileserve-go/internal/auth"
	"nilswitt.dev/tileserve-go/internal/events"
	"nilswitt.dev/tileserve-go/internal/httputil"
	"nilswitt.dev/tileserve-go/internal/webserver/auditlog"

	"nilswitt.dev/tileserve-go/internal/store"
)

// apiKeyRequest carries a caller-generated public key to register — the
// server never sees or stores a private key (see store.CreateAPIKey). ID is
// always required and must be a UUIDv7 (see parseAPIKeyID): for an ordinary
// key it's typically a freshly generated one; for a key representing another
// tileserve-go server (see internal/sync), it must be that server's own
// persistent serverUuid.
type apiKeyRequest struct {
	ID           string `json:"id"`
	Name         string `json:"name"`
	PublicKeyPEM string `json:"publicKeyPem"`
}

// Errors returned by parseAPIKeyID; their text is the 400 response body.
var (
	errAPIKeyIDInvalid = errors.New("id must be a valid uuid")
	errAPIKeyIDNotV7   = errors.New("id must be a UUIDv7")
)

// parseAPIKeyID parses s as the id of a new API key and rejects anything but
// an RFC 9562 UUIDv7. Version 7 keeps the api_keys primary key index
// time-ordered, like every id this server mints itself. Only creation checks
// this: keys registered before the rule keep working, since lookups by
// `kid` accept any version.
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

// APIKeysListHandler serves GET /users/{username}/api-keys (admin-only):
// lists API keys for username.
func APIKeysListHandler(st *store.Store) http.HandlerFunc {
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

// APIKeyCreateHandler serves POST /users/{username}/api-keys (admin-only):
// registers a new API key for username.
func APIKeyCreateHandler(st *store.Store) http.HandlerFunc {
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
			if errors.Is(err, store.ErrInvalidPublicKeyPEM) {
				http.Error(w, err.Error(), http.StatusBadRequest)
				return
			}

			if errors.Is(err, store.ErrAPIKeyIDExists) {
				http.Error(w, err.Error(), http.StatusConflict)
				return
			}

			writeStoreError(w, err, store.ErrUserNotFound, http.StatusNotFound, "user not found", "failed to create api key")

			return
		}

		auditlog.Record(r, st, auditlog.Admin(events.EntityAPIKey, "create", rec.ID.String(), fmt.Sprintf("owner=%s name=%q", username, req.Name)))

		httputil.WriteJSON(w, http.StatusCreated, rec)
	}
}

// APIKeyDeleteHandler serves DELETE /users/{username}/api-keys/{id}
// (admin-only): revokes a single API key belonging to username.
func APIKeyDeleteHandler(st *store.Store) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		username := r.PathValue("username")

		id, ok := httputil.PathUUID(w, r, "id", "api key id")
		if !ok {
			return
		}

		if err := st.RevokeAPIKey(r.Context(), username, id); err != nil {
			writeStoreError(w, err, store.ErrAPIKeyNotFound, http.StatusNotFound, "api key not found", "failed to revoke api key")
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
func APIKeyScopesListHandler(st *store.Store) http.HandlerFunc {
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

// APIKeyScopesClearHandler serves DELETE
// /users/{username}/api-keys/{id}/scopes (admin-only): clears every scope
// grant for the key, reverting it to unrestricted (all-maps) access.
func APIKeyScopesClearHandler(st *store.Store) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		username := r.PathValue("username")

		id, ok := httputil.PathUUID(w, r, "id", "api key id")
		if !ok {
			return
		}

		if err := st.ClearAPIKeyScope(r.Context(), username, id); err != nil {
			writeStoreError(w, err, store.ErrAPIKeyNotFound, http.StatusNotFound, "api key not found", "failed to clear api key scope")
			return
		}

		auditlog.Record(r, st, auditlog.Admin(events.EntityAPIKeyScope, "revoke", id.String(), "owner="+username+" cleared all scopes"))

		w.WriteHeader(http.StatusNoContent)
	}
}

// APIKeyScopeSetHandler serves PUT
// /users/{username}/api-keys/{id}/scopes/{mapId} (admin-only): grants (or
// replaces) a scope restricting the key to specific versions of mapId.
func APIKeyScopeSetHandler(st *store.Store) http.HandlerFunc {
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
			if errors.Is(err, store.ErrAPIKeyScopeInvalid) {
				http.Error(w, err.Error(), http.StatusBadRequest)
				return
			}

			writeStoreError(w, err, store.ErrAPIKeyNotFound, http.StatusNotFound, "api key not found", "failed to set api key scope")

			return
		}

		auditlog.Record(r, st, auditlog.Admin(events.EntityAPIKeyScope, "grant", id.String()+":"+mapID.String(), fmt.Sprintf("owner=%s versions=%v", username, req.Versions)))

		httputil.WriteJSON(w, http.StatusOK, scope)
	}
}

// APIKeyScopeDeleteHandler serves DELETE
// /users/{username}/api-keys/{id}/scopes/{mapId} (admin-only): revokes the
// key's scope grant for a single map.
func APIKeyScopeDeleteHandler(st *store.Store) http.HandlerFunc {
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
			writeStoreError(w, err, store.ErrAPIKeyNotFound, http.StatusNotFound, "api key not found", "failed to delete api key scope")
			return
		}

		auditlog.Record(r, st, auditlog.Admin(events.EntityAPIKeyScope, "revoke", id.String()+":"+mapID.String(), "owner="+username))

		w.WriteHeader(http.StatusNoContent)
	}
}
