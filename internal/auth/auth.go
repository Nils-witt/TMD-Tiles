// Package auth provides the refresh and logout handlers, the bearer-token
// middleware and the context helpers that carry the authenticated identity
// downstream.
package auth

import (
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"

	"nilswitt.dev/tileserve-go/internal/auth/jwt"
	"nilswitt.dev/tileserve-go/internal/httputil"
	"nilswitt.dev/tileserve-go/internal/store"
)

type loginResponse struct {
	Token        string `json:"token"`
	RefreshToken string `json:"refresh_token"`
}

type refreshRequest struct {
	RefreshToken string `json:"refresh_token"`
}

func writeStoreError(w http.ResponseWriter, err, sentinel error, sentinelStatus int, sentinelMsg, failMsg string) {
	if errors.Is(err, sentinel) {
		http.Error(w, sentinelMsg, sentinelStatus)
		return
	}

	http.Error(w, failMsg, http.StatusInternalServerError)
}

// decodeRefreshToken reads the {"refresh_token": ...} body /refresh and
// /logout share, answering 400 if it has none.
func decodeRefreshToken(w http.ResponseWriter, r *http.Request) (string, bool) {
	if !httputil.RequireMethod(w, r, http.MethodPost) {
		return "", false
	}

	var req refreshRequest
	if !httputil.DecodeJSON(w, r, &req) {
		return "", false
	}

	if req.RefreshToken == "" {
		http.Error(w, "invalid request body", http.StatusBadRequest)
		return "", false
	}

	return req.RefreshToken, true
}

// RefreshHandler serves POST /refresh, redeeming a refresh token for a new
// login JWT and a replacement refresh token in the same login session. Each
// refresh token is single-use, and one whose session was revoked or has
// outlived lifetimes.Max is rejected.
func RefreshHandler(secret []byte, st *store.Store, lifetimes store.SessionLifetimes) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		refreshToken, ok := decodeRefreshToken(w, r)
		if !ok {
			return
		}

		rotated, err := st.RotateRefreshToken(r.Context(), refreshToken, lifetimes)
		if err != nil {
			writeStoreError(w, err, store.ErrInvalidRefreshToken, http.StatusUnauthorized, "invalid or expired refresh token", "failed to refresh token")
			return
		}

		token, err := jwt.IssueLoginToken(secret, rotated.Username, rotated.SessionID, rotated.SessionExpiresAt)
		if err != nil {
			http.Error(w, "failed to issue token", http.StatusInternalServerError)
			return
		}

		w.Header().Set("Content-Type", "application/json")
		//nolint:gosec // this endpoint's purpose is to hand the refresh token to the client
		_ = json.NewEncoder(w).Encode(loginResponse{Token: token, RefreshToken: rotated.Token})
	}
}

// LogoutHandler serves POST /logout, ending the login session of the refresh
// token in the body: its refresh tokens and login JWTs stop working at once.
// It answers 204 for an unknown token too, so it reveals nothing about which
// tokens exist, and signing out twice isn't an error.
func LogoutHandler(st *store.Store) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		refreshToken, ok := decodeRefreshToken(w, r)
		if !ok {
			return
		}

		username, err := st.RevokeLoginSession(r.Context(), refreshToken)

		switch {
		case errors.Is(err, store.ErrInvalidRefreshToken):
		case err != nil:
			slog.ErrorContext(r.Context(), "failed to end login session", "error", err)
			http.Error(w, "failed to sign out", http.StatusInternalServerError)

			return
		default:
			slog.InfoContext(r.Context(), "signed out", "user", username)
		}

		w.WriteHeader(http.StatusNoContent)
	}
}
