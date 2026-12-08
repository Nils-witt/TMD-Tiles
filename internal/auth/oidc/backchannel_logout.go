package oidc

import (
	"context"
	"errors"
	"log/slog"
	"net/http"

	"nilswitt.dev/tmd-kit/logout"

	"nilswitt.dev/tmd-tiles/internal/httputil"
)

// maxLogoutRequestBytes caps the body of a request that stays unauthenticated
// until its logout token is verified.
const maxLogoutRequestBytes = 64 << 10

// LogoutReceiver verifies a back-channel logout token and applies the logout
// it announces (logout.Service). An error wrapping logout.ErrInvalid rejects
// the token.
type LogoutReceiver interface {
	BackchannelLogout(ctx context.Context, rawToken string) error
}

// BackchannelLogoutHandler serves POST /login/oidc/backchannel-logout (OpenID
// Connect Back-Channel Logout 1.0). The provider calls it directly when a
// user's session there ends; logouts revokes every matching login session with
// its refresh tokens and login JWTs, the provider's access tokens issued
// before it, and shares it with the other services. As the spec requires, it
// answers 200 or 400 with an OAuth-style JSON error, neither cacheable.
func BackchannelLogoutHandler(logouts LogoutReceiver) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !httputil.RequireMethod(w, r, http.MethodPost) {
			return
		}

		w.Header().Set("Cache-Control", "no-store")

		r.Body = http.MaxBytesReader(w, r.Body, maxLogoutRequestBytes)

		rawToken := r.PostFormValue("logout_token")
		if rawToken == "" {
			writeLogoutError(w, "invalid_request", "missing logout_token")
			return
		}

		err := logouts.BackchannelLogout(r.Context(), rawToken)

		switch {
		case err == nil:
			w.WriteHeader(http.StatusOK)
		case errors.Is(err, logout.ErrInvalid):
			slog.WarnContext(r.Context(), "rejected back-channel logout token", "error", err)
			writeLogoutError(w, "invalid_request", "invalid logout_token")
		default:
			slog.ErrorContext(r.Context(), "failed to apply back-channel logout", "error", err)
			writeLogoutError(w, "server_error", "failed to revoke sessions")
		}
	}
}

func writeLogoutError(w http.ResponseWriter, code, description string) {
	httputil.WriteJSON(w, http.StatusBadRequest, map[string]string{
		"error":             code,
		"error_description": description,
	})
}
