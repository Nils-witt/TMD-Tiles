// Package auth provides the refresh handler, the bearer-token middleware and
// the context helpers that carry the authenticated identity downstream.
package auth

import (
	"encoding/json"
	"errors"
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

// RefreshHandler serves POST /refresh, redeeming a refresh token for a new
// login JWT and a replacement refresh token in the same login session. Each
// refresh token is single-use, and one whose session was revoked is rejected.
func RefreshHandler(secret []byte, st *store.Store) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !httputil.RequireMethod(w, r, http.MethodPost) {
			return
		}

		var req refreshRequest
		if !httputil.DecodeJSON(w, r, &req) {
			return
		}

		if req.RefreshToken == "" {
			http.Error(w, "invalid request body", http.StatusBadRequest)
			return
		}

		rotated, err := st.RotateRefreshToken(r.Context(), req.RefreshToken, jwt.RefreshTokenTTL)
		if err != nil {
			writeStoreError(w, err, store.ErrInvalidRefreshToken, http.StatusUnauthorized, "invalid or expired refresh token", "failed to refresh token")
			return
		}

		token, err := jwt.IssueLoginToken(secret, rotated.Username, rotated.SessionID)
		if err != nil {
			http.Error(w, "failed to issue token", http.StatusInternalServerError)
			return
		}

		w.Header().Set("Content-Type", "application/json")
		//nolint:gosec // this endpoint's purpose is to hand the refresh token to the client
		_ = json.NewEncoder(w).Encode(loginResponse{Token: token, RefreshToken: rotated.Token})
	}
}
