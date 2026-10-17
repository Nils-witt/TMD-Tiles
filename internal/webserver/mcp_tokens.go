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
	// maxMCPTokenNameLen caps an MCP token's name, in characters.
	maxMCPTokenNameLen = 100
	// maxMCPTokenMaps caps the maps a token's map list may name on
	// creation, since each one is looked up and permission-checked.
	maxMCPTokenMaps = 1000
)

// mcpTokenRequest is the body of POST /mcp-tokens. ExpiresAt is optional:
// omitted or null, the token is valid until revoked. Grants is what the
// token may do; whatever it leaves out, the token can't do, reading
// included.
type mcpTokenRequest struct {
	Name      string               `json:"name"`
	ExpiresAt *time.Time           `json:"expiresAt"`
	Grants    store.MCPTokenGrants `json:"grants"`
}

// createdMCPToken is the response to POST /mcp-tokens: the stored record
// plus the token itself, which is never returned again.
type createdMCPToken struct {
	store.MCPTokenRecord

	Token string `json:"token"`
}

// Errors returned by validateMCPTokenRequest; their text is the 400 response body.
var (
	errMCPTokenNameRequired = errors.New("name is required")
	errMCPTokenNameTooLong  = fmt.Errorf("name must be at most %d characters", maxMCPTokenNameLen)
	errMCPTokenExpiryPast   = errors.New("expiresAt must be in the future")
	errMCPTokenTooManyMaps  = fmt.Errorf("grants.mapIds may name at most %d maps", maxMCPTokenMaps)
)

// validateMCPTokenRequest trims req's name and checks it and the expiry
// against now.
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

// requireInteractiveCaller rejects a request authenticated by an API key
// with a 403. An API key is short-lived and may be scoped to some maps; one
// that could mint itself a long-lived, unscoped MCP token would escape both
// limits. It returns true when the caller may continue.
func requireInteractiveCaller(w http.ResponseWriter, r *http.Request) bool {
	if _, ok := auth.APIKeyIDFromContext(r.Context()); ok {
		http.Error(w, "api keys can't manage mcp tokens", http.StatusForbidden)
		return false
	}

	return true
}

// MCPTokensListHandler serves GET /mcp-tokens: the caller's own active MCP
// tokens, without their secrets.
func MCPTokensListHandler(st *store.Store) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !requireInteractiveCaller(w, r) {
			return
		}

		listMCPTokens(w, r, st, auth.UsernameFromContext(r.Context()))
	}
}

// MCPTokenCreateHandler serves POST /mcp-tokens: issues the caller a new
// MCP token, for use on /mcp only, limited to the request's grants. The
// token is in the response and nowhere else; it can't be shown again.
// Tokens are always issued to the caller themselves, never on someone
// else's behalf, so even an admin can't mint a token that acts as another
// user. A token's map list may only name maps the caller can see (see
// requireVisibleMaps). Grants can't be changed after creation.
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

		auditlog.RecordAudit(r, st, "create", "mcp_token", rec.ID.String(), fmt.Sprintf("owner=%s name=%q %s", username, req.Name, describeMCPTokenGrants(rec.Grants)))

		httputil.WriteJSON(w, http.StatusCreated, createdMCPToken{MCPTokenRecord: rec, Token: token})
	}
}

// requireVisibleMaps checks that username may see every map in mapIDs,
// writing a 400 naming the first one they can't and returning false
// otherwise. Listing a map its owner can't see would grant the token
// nothing, so it can only be a mistake; and without this check, the
// foreign key on the map list would tell a caller which map ids exist. A
// map that doesn't exist therefore gets the same response as a hidden one.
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

// mapVisibleTo reports whether id exists and username may see it.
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

// describeMCPTokenGrants renders g for an audit log entry, e.g.
// "maps=rw- layers=r-- geoObjects=--- createMaps=false allMaps=false
// mapIds=2".
func describeMCPTokenGrants(g store.MCPTokenGrants) string {
	return fmt.Sprintf("maps=%s layers=%s geoObjects=%s createMaps=%v allMaps=%v mapIds=%d",
		describeMCPTokenAccess(g.Maps), describeMCPTokenAccess(g.Layers), describeMCPTokenAccess(g.GeoObjects),
		g.CreateMaps, g.AllMaps, len(g.MapIDs))
}

// describeMCPTokenAccess renders a as three flags: r(ead), w(rite) and
// d(elete), with "-" for each one not granted.
func describeMCPTokenAccess(a store.MCPTokenAccess) string {
	flag := func(set bool, c byte) byte {
		if set {
			return c
		}

		return '-'
	}

	return string([]byte{flag(a.Read, 'r'), flag(a.Write, 'w'), flag(a.Delete, 'd')})
}

// MCPTokenDeleteHandler serves DELETE /mcp-tokens/{id}: revokes one of the
// caller's own MCP tokens.
func MCPTokenDeleteHandler(st *store.Store) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !requireInteractiveCaller(w, r) {
			return
		}

		revokeMCPToken(w, r, st, auth.UsernameFromContext(r.Context()))
	}
}

// UserMCPTokensListHandler serves GET /users/{username}/mcp-tokens
// (admin-only): username's active MCP tokens.
func UserMCPTokensListHandler(st *store.Store) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		listMCPTokens(w, r, st, r.PathValue("username"))
	}
}

// UserMCPTokenDeleteHandler serves DELETE /users/{username}/mcp-tokens/{id}
// (admin-only): revokes one of username's MCP tokens, e.g. one that leaked.
func UserMCPTokenDeleteHandler(st *store.Store) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		revokeMCPToken(w, r, st, r.PathValue("username"))
	}
}

// listMCPTokens writes username's active MCP tokens.
func listMCPTokens(w http.ResponseWriter, r *http.Request, st *store.Store, username string) {
	tokens, err := st.ListMCPTokens(r.Context(), username)
	if err != nil {
		http.Error(w, "failed to list mcp tokens", http.StatusInternalServerError)
		return
	}

	httputil.WriteJSON(w, http.StatusOK, tokens)
}

// revokeMCPToken revokes the token named by the {id} path value, if it
// belongs to username.
func revokeMCPToken(w http.ResponseWriter, r *http.Request, st *store.Store, username string) {
	id, ok := httputil.PathUUID(w, r, "id", "mcp token id")
	if !ok {
		return
	}

	if err := st.RevokeMCPToken(r.Context(), username, id); err != nil {
		writeStoreError(w, err, store.ErrMCPTokenNotFound, http.StatusNotFound, "mcp token not found", "failed to revoke mcp token")
		return
	}

	auditlog.RecordAudit(r, st, "revoke", "mcp_token", id.String(), "owner="+username)

	w.WriteHeader(http.StatusNoContent)
}

// addCreatedMapToMCPToken adds mapID, which the request has just created, to
// the map list of the MCP token (if any) that authenticated it: a token
// limited to a list of maps could otherwise not touch the map it made. A
// token with AllMaps already reaches it. A failure is logged rather than
// returned, since the map exists either way and the response has to say
// so; the token then just can't reach it.
func addCreatedMapToMCPToken(r *http.Request, st *store.Store, mapID uuid.UUID) {
	token, ok := auth.MCPTokenFromContext(r.Context())
	if !ok || token.Grants.AllMaps {
		return
	}

	if err := st.AddMCPTokenMap(r.Context(), token.ID, mapID); err != nil {
		slog.Error("failed to add created map to mcp token", "map_id", mapID, "mcp_token_id", token.ID, "error", err)
		return
	}

	auditlog.RecordAudit(r, st, "update", "mcp_token", token.ID.String(), fmt.Sprintf("owner=%s addedMap=%s", token.Username, mapID))
}
