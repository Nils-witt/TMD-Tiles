package webserver

import (
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"
	"unicode/utf8"

	"nilswitt.dev/tileserve-go/internal/auth"
	"nilswitt.dev/tileserve-go/internal/httputil"
	"nilswitt.dev/tileserve-go/internal/store"
	"nilswitt.dev/tileserve-go/internal/webserver/auditlog"
)

// maxMCPTokenNameLen caps an MCP token's name, in characters.
const maxMCPTokenNameLen = 100

// mcpTokenRequest is the body of POST /mcp-tokens. ExpiresAt is optional:
// omitted or null, the token is valid until revoked.
type mcpTokenRequest struct {
	Name      string     `json:"name"`
	ExpiresAt *time.Time `json:"expiresAt"`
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
// MCP token, for use on /mcp only. The token is in the response and nowhere
// else; it can't be shown again. Tokens are always issued to the caller
// themselves, never on someone else's behalf, so even an admin can't mint a
// token that acts as another user.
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

		rec, token, err := st.CreateMCPToken(r.Context(), username, req.Name, req.ExpiresAt)
		if err != nil {
			if errors.Is(err, store.ErrTooManyMCPTokens) {
				http.Error(w, err.Error(), http.StatusConflict)
				return
			}

			writeStoreError(w, err, store.ErrUserNotFound, http.StatusNotFound, "user not found", "failed to create mcp token")

			return
		}

		auditlog.RecordAudit(r, st, "create", "mcp_token", rec.ID.String(), fmt.Sprintf("owner=%s name=%q", username, req.Name))

		httputil.WriteJSON(w, http.StatusCreated, createdMCPToken{MCPTokenRecord: rec, Token: token})
	}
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
