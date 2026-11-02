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

const maxTokenNameLen = 100

// The errors' text is the 400 response body.
var (
	errTokenNameRequired = errors.New("name is required")
	errTokenNameTooLong  = fmt.Errorf("name must be at most %d characters", maxTokenNameLen)
	errTokenExpiryPast   = errors.New("expiresAt must be in the future")
)

// validateTokenNameAndExpiry checks what MCP and API token requests share. It
// returns name trimmed.
func validateTokenNameAndExpiry(name string, expiresAt *time.Time, now time.Time) (string, error) {
	name = strings.TrimSpace(name)

	switch {
	case name == "":
		return name, errTokenNameRequired
	case utf8.RuneCountInString(name) > maxTokenNameLen:
		return name, errTokenNameTooLong
	case expiresAt != nil && !expiresAt.After(now):
		return name, errTokenExpiryPast
	}

	return name, nil
}

// apiTokenRequest's nil ExpiresAt means valid until revoked.
type apiTokenRequest struct {
	Name      string     `json:"name"`
	ExpiresAt *time.Time `json:"expiresAt"`
}

// createdAPIToken carries the token itself, which is never returned again.
type createdAPIToken struct {
	store.APITokenRecord

	Token string `json:"token"`
}

// APITokensListHandler serves GET /api-tokens: the caller's own active tokens.
func APITokensListHandler(st *store.Store) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !requireInteractiveCaller(w, r) {
			return
		}

		listAPITokens(w, r, st, auth.UsernameFromContext(r.Context()))
	}
}

// APITokenCreateHandler serves POST /api-tokens, issuing a token to the
// caller. The token is shown only in the response.
func APITokenCreateHandler(st *store.Store) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !requireInteractiveCaller(w, r) {
			return
		}

		createAPIToken(w, r, st, auth.UsernameFromContext(r.Context()))
	}
}

// APITokenDeleteHandler serves DELETE /api-tokens/{id} for the caller's own
// tokens.
func APITokenDeleteHandler(st *store.Store) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !requireInteractiveCaller(w, r) {
			return
		}

		revokeAPIToken(w, r, st, auth.UsernameFromContext(r.Context()))
	}
}

// UserAPITokensListHandler serves GET /users/{username}/api-tokens
// (admin-only).
func UserAPITokensListHandler(st *store.Store) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		listAPITokens(w, r, st, r.PathValue("username"))
	}
}

// UserAPITokenCreateHandler serves POST /users/{username}/api-tokens
// (admin-only): it issues a token acting as that user, shown only to the
// admin in the response.
func UserAPITokenCreateHandler(st *store.Store) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		createAPIToken(w, r, st, r.PathValue("username"))
	}
}

// UserAPITokenDeleteHandler serves DELETE /users/{username}/api-tokens/{id}
// (admin-only), e.g. for a leaked token.
func UserAPITokenDeleteHandler(st *store.Store) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		revokeAPIToken(w, r, st, r.PathValue("username"))
	}
}

func listAPITokens(w http.ResponseWriter, r *http.Request, st *store.Store, username string) {
	tokens, err := st.ListAPITokens(r.Context(), username)
	if err != nil {
		http.Error(w, "failed to list api tokens", http.StatusInternalServerError)
		return
	}

	httputil.WriteJSON(w, http.StatusOK, tokens)
}

// createAPIToken issues a token to owner on behalf of the caller, who is owner
// or an admin.
func createAPIToken(w http.ResponseWriter, r *http.Request, st *store.Store, owner string) {
	var req apiTokenRequest
	if !httputil.DecodeJSON(w, r, &req) {
		return
	}

	name, err := validateTokenNameAndExpiry(req.Name, req.ExpiresAt, time.Now())
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}

	issuer := auth.UsernameFromContext(r.Context())

	rec, token, err := st.CreateAPIToken(r.Context(), owner, store.APITokenSpec{Name: name, ExpiresAt: req.ExpiresAt, CreatedBy: issuer})
	if err != nil {
		writeStoreError(w, err, store.ErrUserNotFound, http.StatusNotFound, "user not found", "failed to create api token")
		return
	}

	auditlog.Record(r, st, auditlog.APIToken("create", rec.ID, owner, describeAPIToken(rec)))

	httputil.WriteJSON(w, http.StatusCreated, createdAPIToken{APITokenRecord: rec, Token: token})
}

func describeAPIToken(rec store.APITokenRecord) string {
	expires := "never"
	if rec.ExpiresAt != nil {
		expires = rec.ExpiresAt.UTC().Format(time.RFC3339)
	}

	return fmt.Sprintf("name=%q expiresAt=%s", rec.Name, expires)
}

func revokeAPIToken(w http.ResponseWriter, r *http.Request, st *store.Store, owner string) {
	id, ok := httputil.PathUUID(w, r, "id", "api token id")
	if !ok {
		return
	}

	if err := st.RevokeAPIToken(r.Context(), owner, id); err != nil {
		writeStoreError(w, err, store.ErrAPITokenNotFound, http.StatusNotFound, "api token not found", "failed to revoke api token")
		return
	}

	auditlog.Record(r, st, auditlog.APIToken("revoke", id, owner, ""))

	w.WriteHeader(http.StatusNoContent)
}
