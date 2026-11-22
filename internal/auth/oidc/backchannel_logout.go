package oidc

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"time"

	"nilswitt.dev/tileserve-go/internal/httputil"
	"nilswitt.dev/tileserve-go/internal/logout"
)

// backchannelLogoutEvent in the "events" claim tells a logout token apart from
// any other JWT the provider signs for this client.
const backchannelLogoutEvent = "http://schemas.openid.net/event/backchannel-logout"

// maxLogoutRequestBytes caps the body of a request that stays unauthenticated
// until its logout token is verified.
const maxLogoutRequestBytes = 64 << 10

// LogoutReceiver applies a verified logout (logout.Service).
type LogoutReceiver interface {
	BackchannelLogout(ctx context.Context, l logout.Logout) error
}

type logoutTokenClaims struct {
	SID    string                     `json:"sid"`
	JTI    string                     `json:"jti"`
	Events map[string]json.RawMessage `json:"events"`
	// Nonce is kept raw so even "" or null is detectable: a logout token must
	// not carry one.
	Nonce json.RawMessage `json:"nonce"`
}

// BackchannelLogoutHandler serves POST /login/oidc/backchannel-logout (OpenID
// Connect Back-Channel Logout 1.0). The provider calls it directly when a
// user's session there ends; logouts revokes every matching login session with
// its refresh tokens and login JWTs, the provider's access tokens issued
// before it, and shares it with the other services. As the spec requires, it
// answers 200 or 400 with an OAuth-style JSON error, neither cacheable.
func BackchannelLogoutHandler(auth *Authenticator, logouts LogoutReceiver) http.HandlerFunc {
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

		l, err := auth.verifyLogoutToken(r.Context(), rawToken)
		if err != nil {
			slog.WarnContext(r.Context(), "rejected back-channel logout token", "error", err)
			writeLogoutError(w, "invalid_request", "invalid logout_token")

			return
		}

		if err := logouts.BackchannelLogout(r.Context(), l); err != nil {
			slog.ErrorContext(r.Context(), "failed to apply back-channel logout", "error", err)
			writeLogoutError(w, "server_error", "failed to revoke sessions")

			return
		}

		w.WriteHeader(http.StatusOK)
	}
}

func writeLogoutError(w http.ResponseWriter, code, description string) {
	httputil.WriteJSON(w, http.StatusBadRequest, map[string]string{
		"error":             code,
		"error_description": description,
	})
}

// verifyLogoutToken validates rawToken per section 2.6 of the Back-Channel
// Logout spec, using the login callback's ID token verifier for signature, alg,
// iss, aud and exp. The error is for the server log, not the caller.
func (auth *Authenticator) verifyLogoutToken(ctx context.Context, rawToken string) (logout.Logout, error) {
	idToken, err := auth.verifier.Verify(ctx, rawToken)
	if err != nil {
		return logout.Logout{}, fmt.Errorf("verify: %w", err)
	}

	var claims logoutTokenClaims
	if err := idToken.Claims(&claims); err != nil {
		return logout.Logout{}, fmt.Errorf("decode claims: %w", err)
	}

	return logoutFromClaims(idToken.Issuer, idToken.Subject, idToken.IssuedAt, claims)
}

func logoutFromClaims(issuer, subject string, issuedAt time.Time, claims logoutTokenClaims) (logout.Logout, error) {
	if issuedAt.IsZero() {
		return logout.Logout{}, errors.New("missing iat claim")
	}

	if claims.JTI == "" {
		return logout.Logout{}, errors.New("missing jti claim")
	}

	if subject == "" && claims.SID == "" {
		return logout.Logout{}, errors.New("neither sub nor sid claim present")
	}

	if !isJSONObject(claims.Events[backchannelLogoutEvent]) {
		return logout.Logout{}, errors.New("events claim lacks the back-channel logout event")
	}

	if len(claims.Nonce) > 0 {
		return logout.Logout{}, errors.New("nonce claim present")
	}

	return logout.Logout{
		ID: logout.ID(issuer, claims.JTI), Issuer: issuer, Subject: subject, SID: claims.SID, IssuedAt: issuedAt,
	}, nil
}

func isJSONObject(raw json.RawMessage) bool {
	trimmed := bytes.TrimSpace(raw)
	if len(trimmed) == 0 || trimmed[0] != '{' {
		return false
	}

	var obj map[string]json.RawMessage

	return json.Unmarshal(trimmed, &obj) == nil
}
