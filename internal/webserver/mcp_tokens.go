package webserver

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
	"nilswitt.dev/tileserve-go/internal/access"
	"nilswitt.dev/tileserve-go/internal/auth"
	"nilswitt.dev/tileserve-go/internal/httputil"
	"nilswitt.dev/tileserve-go/internal/store"
	"nilswitt.dev/tileserve-go/internal/webserver/auditlog"
)

const (
	maxMCPTokenNameLen = 100
	// maxMCPTokenMaps bounds the lookups and permission checks one creation
	// makes.
	maxMCPTokenMaps = 1000
)

// mcpTokenRequest's nil ExpiresAt means valid until revoked. Whatever Grants
// leave out, reading included, the token can't do.
type mcpTokenRequest struct {
	Name      string               `json:"name"`
	ExpiresAt *time.Time           `json:"expiresAt"`
	Grants    store.MCPTokenGrants `json:"grants"`
}

// createdMCPToken carries the token itself, which is never returned again.
type createdMCPToken struct {
	store.MCPTokenRecord

	Token string `json:"token"`
}

// The errors' text is the 400 response body.
var (
	errMCPTokenNameRequired = errors.New("name is required")
	errMCPTokenNameTooLong  = fmt.Errorf("name must be at most %d characters", maxMCPTokenNameLen)
	errMCPTokenExpiryPast   = errors.New("expiresAt must be in the future")
	errMCPTokenTooManyMaps  = fmt.Errorf("grants.mapIds may name at most %d maps", maxMCPTokenMaps)
)

func validateMCPTokenRequest(req mcpTokenRequest, now time.Time) (mcpTokenRequest, error) {
	req.Name = strings.TrimSpace(req.Name)

	switch {
	case req.Name == "":
		return req, errMCPTokenNameRequired
	case utf8.RuneCountInString(req.Name) > maxMCPTokenNameLen:
		return req, errMCPTokenNameTooLong
	case req.ExpiresAt != nil && !req.ExpiresAt.After(now):
		return req, errMCPTokenExpiryPast
	case len(req.Grants.MapIDs) > maxMCPTokenMaps:
		return req, errMCPTokenTooManyMaps
	}

	return req, nil
}

// requireInteractiveCaller answers 403 for an API key: one that could mint a
// long-lived, unscoped MCP token would escape both its lifetime and its scope.
func requireInteractiveCaller(w http.ResponseWriter, r *http.Request) bool {
	if _, ok := auth.APIKeyIDFromContext(r.Context()); ok {
		http.Error(w, "api keys can't manage mcp tokens", http.StatusForbidden)
		return false
	}

	return true
}

// MCPTokensListHandler serves GET /mcp-tokens: the caller's own active tokens.
func MCPTokensListHandler(st *store.Store) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !requireInteractiveCaller(w, r) {
			return
		}

		listMCPTokens(w, r, st, auth.UsernameFromContext(r.Context()))
	}
}

// MCPTokenCreateHandler serves POST /mcp-tokens. The token is shown only in the
// response. Tokens are only ever issued to the caller, so not even an admin can
// mint one acting as another user, and its map list may only name maps the
// caller can see.
func MCPTokenCreateHandler(st *store.Store) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !requireInteractiveCaller(w, r) {
			return
		}

		var req mcpTokenRequest
		if !httputil.DecodeJSON(w, r, &req) {
			return
		}

		req, err := validateMCPTokenRequest(req, time.Now())
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}

		username := auth.UsernameFromContext(r.Context())

		if !req.Grants.AllMaps && !requireVisibleMaps(w, r, st, username, req.Grants.MapIDs) {
			return
		}

		rec, token, err := st.CreateMCPToken(r.Context(), username, store.MCPTokenSpec{Name: req.Name, ExpiresAt: req.ExpiresAt, Grants: req.Grants})
		if err != nil {
			switch {
			case errors.Is(err, store.ErrTooManyMCPTokens):
				http.Error(w, err.Error(), http.StatusConflict)
			case errors.Is(err, store.ErrMCPTokenMapNotFound):
				// A listed map was deleted since requireVisibleMaps saw it.
				http.Error(w, "unknown map in grants.mapIds", http.StatusBadRequest)
			default:
				writeStoreError(w, err, store.ErrUserNotFound, http.StatusNotFound, "user not found", "failed to create mcp token")
			}

			return
		}

		auditlog.Record(r, st, auditlog.MCPToken("create", rec.ID, username, fmt.Sprintf("name=%q %s", req.Name, describeMCPTokenGrants(rec.Grants))))

		httputil.WriteJSON(w, http.StatusCreated, createdMCPToken{MCPTokenRecord: rec, Token: token})
	}
}

// requireVisibleMaps answers 400 naming the first map username can't see. Such
// a map would grant nothing, and without the check the foreign key would reveal
// which ids exist, so a missing map gets the same answer as a hidden one.
func requireVisibleMaps(w http.ResponseWriter, r *http.Request, st *store.Store, username string, mapIDs []uuid.UUID) bool {
	for _, id := range mapIDs {
		visible, err := mapVisibleTo(r.Context(), st, id, username)
		if err != nil {
			http.Error(w, "failed to check permissions", http.StatusInternalServerError)
			return false
		}

		if !visible {
			http.Error(w, "unknown map in grants.mapIds: "+id.String(), http.StatusBadRequest)
			return false
		}
	}

	return true
}

func mapVisibleTo(ctx context.Context, st *store.Store, id uuid.UUID, username string) (bool, error) {
	m, err := st.GetMap(ctx, id)
	if errors.Is(err, store.ErrMapNotFound) {
		return false, nil
	}

	if err != nil {
		return false, err
	}

	return access.New(st).UserCanViewMap(ctx, username, m)
}

// describeMCPTokenGrants renders e.g. "maps=rw- layers=r-- geoObjects=---
// createMaps=false allMaps=false mapIds=2".
func describeMCPTokenGrants(g store.MCPTokenGrants) string {
	return fmt.Sprintf("maps=%s layers=%s geoObjects=%s createMaps=%v allMaps=%v mapIds=%d",
		describeMCPTokenAccess(g.Maps), describeMCPTokenAccess(g.Layers), describeMCPTokenAccess(g.GeoObjects),
		g.CreateMaps, g.AllMaps, len(g.MapIDs))
}

func describeMCPTokenAccess(a store.MCPTokenAccess) string {
	flag := func(set bool, c byte) byte {
		if set {
			return c
		}

		return '-'
	}

	return string([]byte{flag(a.Read, 'r'), flag(a.Write, 'w'), flag(a.Delete, 'd')})
}

// MCPTokenDeleteHandler serves DELETE /mcp-tokens/{id} for the caller's own
// tokens.
func MCPTokenDeleteHandler(st *store.Store) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !requireInteractiveCaller(w, r) {
			return
		}

		revokeMCPToken(w, r, st, auth.UsernameFromContext(r.Context()))
	}
}

// UserMCPTokensListHandler serves GET /users/{username}/mcp-tokens
// (admin-only).
func UserMCPTokensListHandler(st *store.Store) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		listMCPTokens(w, r, st, r.PathValue("username"))
	}
}

// UserMCPTokenDeleteHandler serves DELETE /users/{username}/mcp-tokens/{id}
// (admin-only), e.g. for a leaked token.
func UserMCPTokenDeleteHandler(st *store.Store) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		revokeMCPToken(w, r, st, r.PathValue("username"))
	}
}

func listMCPTokens(w http.ResponseWriter, r *http.Request, st *store.Store, username string) {
	tokens, err := st.ListMCPTokens(r.Context(), username)
	if err != nil {
		http.Error(w, "failed to list mcp tokens", http.StatusInternalServerError)
		return
	}

	httputil.WriteJSON(w, http.StatusOK, tokens)
}

func revokeMCPToken(w http.ResponseWriter, r *http.Request, st *store.Store, username string) {
	id, ok := httputil.PathUUID(w, r, "id", "mcp token id")
	if !ok {
		return
	}

	if err := st.RevokeMCPToken(r.Context(), username, id); err != nil {
		writeStoreError(w, err, store.ErrMCPTokenNotFound, http.StatusNotFound, "mcp token not found", "failed to revoke mcp token")
		return
	}

	auditlog.Record(r, st, auditlog.MCPToken("revoke", id, username, ""))

	w.WriteHeader(http.StatusNoContent)
}

// addCreatedMapToMCPToken lets a token limited to a map list reach the map it
// just created. A failure is only logged, since the map exists either way.
func addCreatedMapToMCPToken(r *http.Request, st *store.Store, mapID uuid.UUID) {
	token, ok := auth.MCPTokenFromContext(r.Context())
	if !ok || token.Grants.AllMaps {
		return
	}

	if err := st.AddMCPTokenMap(r.Context(), token.ID, mapID); err != nil {
		slog.Error("failed to add created map to mcp token", "map_id", mapID, "mcp_token_id", token.ID, "error", err)
		return
	}

	auditlog.Record(r, st, auditlog.MCPToken("update", token.ID, token.Username, "addedMap="+mapID.String()))
}
