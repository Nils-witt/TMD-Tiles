// Package auth provides the login and refresh handlers, the bearer-token
// middleware and the context helpers that carry the authenticated identity
// downstream.
package auth

import (
	"context"
	"encoding/json"
	"errors"
	"math"
	"net/http"
	"strconv"

	"nilswitt.dev/tileserve-go/internal/auth/jwt"
	"nilswitt.dev/tileserve-go/internal/httputil"
	"nilswitt.dev/tileserve-go/internal/store"
)

type loginRequest struct {
	Username   string `json:"username"`
	Password   string `json:"password"`
	TTLSeconds int64  `json:"ttl_seconds,omitempty"`
}

type loginResponse struct {
	Token        string `json:"token"`
	RefreshToken string `json:"refresh_token"`
}

// LoginHandler serves POST /login, exchanging a local account's credentials for
// a login JWT (TTL capped at maxTokenTTL) and a single-use refresh token.
// Failed attempts are throttled per client by limiter.
func LoginHandler(secret []byte, st *store.Store, limiter *LoginLimiter) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !httputil.RequireMethod(w, r, http.MethodPost) {
			return
		}

		var req loginRequest
		if !httputil.DecodeJSON(w, r, &req) {
			return
		}

		clientKey := limiter.clientKey(r)
		if ok, retryAfter := limiter.take(clientKey); !ok {
			w.Header().Set("Retry-After", strconv.Itoa(int(math.Ceil(retryAfter.Seconds()))))
			http.Error(w, "too many failed login attempts", http.StatusTooManyRequests)

			return
		}

		if err := validateCredentials(r.Context(), st, req.Username, req.Password); err != nil {
			http.Error(w, "invalid credentials", http.StatusUnauthorized)
			return
		}

		limiter.refund(clientKey)

		session, err := st.CreateLoginSession(r.Context(), req.Username, "", jwt.RefreshTokenTTL)
		if err != nil {
			http.Error(w, "failed to issue token", http.StatusInternalServerError)
			return
		}

		token, err := jwt.IssueLoginToken(secret, req.Username, session.ID)
		if err != nil {
			http.Error(w, "failed to issue token", http.StatusInternalServerError)
			return
		}

		w.Header().Set("Content-Type", "application/json")
		//nolint:gosec // this endpoint's purpose is to hand the refresh token to the client
		_ = json.NewEncoder(w).Encode(loginResponse{Token: token, RefreshToken: session.RefreshToken})
	}
}

func validateCredentials(ctx context.Context, st *store.Store, username, password string) error {
	if username == "" || password == "" {
		return errors.New("username and password must not be empty")
	}

	return st.Authenticate(ctx, username, password)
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
