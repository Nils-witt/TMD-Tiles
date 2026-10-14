package oidc

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net/http"
	"time"

	"nilswitt.dev/tileserve-go/internal/httputil"
)

// backchannelLogoutEvent is the member of a logout token's "events" claim
// that marks it as an OpenID Connect Back-Channel Logout token, and so tells
// it apart from any other JWT the provider signs for this client, such as an
// ID token.
const backchannelLogoutEvent = "http://schemas.openid.net/event/backchannel-logout"

const (
	// maxLogoutRequestBytes caps a back-channel logout request body. The
	// endpoint is unauthenticated until the logout token is verified, and a
	// form carrying one signed JWT never comes close to this.
	maxLogoutRequestBytes = 64 << 10

	// logoutClockSkew is how far ahead of the logout token's iat a session
	// may have started on this server's clock and still be revoked by it,
	// tolerating a provider clock running behind this one.
	logoutClockSkew = 2 * time.Minute
)

// SessionRevoker revokes the login sessions a verified logout token names.
// *store.Store satisfies it via RevokeOIDCLoginSessions; it's an interface
// so BackchannelLogoutHandler can be tested without Postgres.
type SessionRevoker interface {
	RevokeOIDCLoginSessions(ctx context.Context, subject, sid string, issuedBefore time.Time) (int, error)
}

// logoutTokenClaims is the subset of logout token claims that the ID token
// verifier doesn't already check or expose (see verifyLogoutToken).
type logoutTokenClaims struct {
	SID    string                     `json:"sid"`
	JTI    string                     `json:"jti"`
	Events map[string]json.RawMessage `json:"events"`
	// Nonce is kept raw so that its mere presence, even as "" or null, is
	// detectable: a logout token must not carry one.
	Nonce json.RawMessage `json:"nonce"`
}

// logoutTarget is what a verified logout token asks this server to end:
// the sessions of subject, or those under sid, or both narrowed together
// (see store.RevokeOIDCLoginSessions), started no later than revokeBefore.
type logoutTarget struct {
	subject      string
	sid          string
	revokeBefore time.Time
}

// BackchannelLogoutHandler serves POST /login/oidc/backchannel-logout, the
// OpenID Connect Back-Channel Logout 1.0 endpoint registered with the
// provider as this client's backchannel_logout_uri. The provider calls it
// directly, not through the user's browser, when a user's session there
// ends: the form-encoded logout_token names the subject and/or provider
// session id, and every matching login session here is revoked, together
// with its refresh tokens and its outstanding login JWTs (see
// jwt.ParseBearerToken).
//
// It answers 200 once the sessions are revoked, and 400 with an OAuth-style
// JSON error if the token is invalid or revocation fails, as the spec
// requires; neither response may be cached.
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
			log.Printf("oidc: back-channel logout: rejected logout token: %v", err)
			writeLogoutError(w, "invalid_request", "invalid logout_token")

			return
		}

		revoked, err := sessions.RevokeOIDCLoginSessions(r.Context(), target.subject, target.sid, target.revokeBefore)
		if err != nil {
			log.Printf("oidc: back-channel logout: %v", err)
			writeLogoutError(w, "server_error", "failed to revoke sessions")

			return
		}

		log.Printf("oidc: back-channel logout: revoked %d login session(s)", revoked)
		w.WriteHeader(http.StatusOK)
	}
}

// writeLogoutError answers a back-channel logout request with 400 and an
// error body in the shape the spec prescribes.
func writeLogoutError(w http.ResponseWriter, code, description string) {
	httputil.WriteJSON(w, http.StatusBadRequest, map[string]string{
		"error":             code,
		"error_description": description,
	})
}

// verifyLogoutToken validates rawToken as a logout token per section 2.6 of
// the Back-Channel Logout spec, as of now, and returns what it asks to log
// out. The signature, alg, iss, aud and exp are checked exactly as for an ID
// token, by the same verifier the login callback uses. The returned error
// describes why a token was rejected; it's for the server log, not the
// caller.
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

// logoutTargetFromClaims checks the logout-token-specific claims of an
// otherwise verified token (subject and issuedAt are its sub and iat) and
// turns them into a logoutTarget. Sessions are revoked if they started
// before iat (plus logoutClockSkew), but never later than now, so neither a
// replayed token nor one with a future iat can end a session that started
// after the logout it announces.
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

// isJSONObject reports whether raw is a JSON object (as opposed to absent,
// null, or any other JSON value).
func isJSONObject(raw json.RawMessage) bool {
	trimmed := bytes.TrimSpace(raw)
	if len(trimmed) == 0 || trimmed[0] != '{' {
		return false
	}

	var obj map[string]json.RawMessage

	return json.Unmarshal(trimmed, &obj) == nil
}
