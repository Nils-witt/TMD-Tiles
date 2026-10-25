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
)

// backchannelLogoutEvent in the "events" claim tells a logout token apart from
// any other JWT the provider signs for this client.
const backchannelLogoutEvent = "http://schemas.openid.net/event/backchannel-logout"

const (
	// maxLogoutRequestBytes caps the body of a request that stays
	// unauthenticated until its logout token is verified.
	maxLogoutRequestBytes = 64 << 10

	// logoutClockSkew tolerates a provider clock running behind this one when
	// comparing session start times with the logout token's iat.
	logoutClockSkew = 2 * time.Minute
)

// SessionRevoker revokes the login sessions a verified logout token names.
type SessionRevoker interface {
	RevokeOIDCLoginSessions(ctx context.Context, subject, sid string, issuedBefore time.Time) (int, error)
}

type logoutTokenClaims struct {
	SID    string                     `json:"sid"`
	JTI    string                     `json:"jti"`
	Events map[string]json.RawMessage `json:"events"`
	// Nonce is kept raw so even "" or null is detectable: a logout token must
	// not carry one.
	Nonce json.RawMessage `json:"nonce"`
}

// logoutTarget selects sessions by subject, sid or both (see
// store.RevokeOIDCLoginSessions), started no later than revokeBefore.
type logoutTarget struct {
	subject      string
	sid          string
	revokeBefore time.Time
}

// BackchannelLogoutHandler serves POST /login/oidc/backchannel-logout (OpenID
// Connect Back-Channel Logout 1.0). The provider calls it directly when a
// user's session there ends, and every matching login session is revoked
// together with its refresh tokens and login JWTs. As the spec requires, it
// answers 200 or 400 with an OAuth-style JSON error, neither cacheable.
func BackchannelLogoutHandler(auth *Authenticator, sessions SessionRevoker) http.HandlerFunc {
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

		target, err := auth.verifyLogoutToken(r.Context(), rawToken, time.Now())
		if err != nil {
			slog.Warn("rejected back-channel logout token", "error", err)
			writeLogoutError(w, "invalid_request", "invalid logout_token")

			return
		}

		revoked, err := sessions.RevokeOIDCLoginSessions(r.Context(), target.subject, target.sid, target.revokeBefore)
		if err != nil {
			slog.Error("failed to revoke sessions for back-channel logout", "error", err)
			writeLogoutError(w, "server_error", "failed to revoke sessions")

			return
		}

		slog.Info("back-channel logout revoked login sessions", "sessions", revoked)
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
func (auth *Authenticator) verifyLogoutToken(ctx context.Context, rawToken string, now time.Time) (logoutTarget, error) {
	idToken, err := auth.verifier.Verify(ctx, rawToken)
	if err != nil {
		return logoutTarget{}, fmt.Errorf("verify: %w", err)
	}

	var claims logoutTokenClaims
	if err := idToken.Claims(&claims); err != nil {
		return logoutTarget{}, fmt.Errorf("decode claims: %w", err)
	}

	return logoutTargetFromClaims(idToken.Subject, idToken.IssuedAt, claims, now)
}

// logoutTargetFromClaims revokes sessions started before iat plus
// logoutClockSkew, but never later than now, so neither a replayed token nor
// one with a future iat can end a session that started after the logout it
// announces.
func logoutTargetFromClaims(subject string, issuedAt time.Time, claims logoutTokenClaims, now time.Time) (logoutTarget, error) {
	if issuedAt.IsZero() {
		return logoutTarget{}, errors.New("missing iat claim")
	}

	if claims.JTI == "" {
		return logoutTarget{}, errors.New("missing jti claim")
	}

	if subject == "" && claims.SID == "" {
		return logoutTarget{}, errors.New("neither sub nor sid claim present")
	}

	if !isJSONObject(claims.Events[backchannelLogoutEvent]) {
		return logoutTarget{}, errors.New("events claim lacks the back-channel logout event")
	}

	if len(claims.Nonce) > 0 {
		return logoutTarget{}, errors.New("nonce claim present")
	}

	revokeBefore := issuedAt.Add(logoutClockSkew)
	if revokeBefore.After(now) {
		revokeBefore = now
	}

	return logoutTarget{subject: subject, sid: claims.SID, revokeBefore: revokeBefore}, nil
}

func isJSONObject(raw json.RawMessage) bool {
	trimmed := bytes.TrimSpace(raw)
	if len(trimmed) == 0 || trimmed[0] != '{' {
		return false
	}

	var obj map[string]json.RawMessage

	return json.Unmarshal(trimmed, &obj) == nil
}
