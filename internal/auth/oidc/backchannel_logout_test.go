package oidc

import (
	"context"
	"crypto"
	"crypto/rand"
	"crypto/rsa"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/coreos/go-oidc/v3/oidc"
	"github.com/golang-jwt/jwt/v5"
)

const (
	testIssuer   = "https://idp.example.com/realms/test"
	testClientID = "tileserve"
	testSID      = "idp-session-1"
	testSubject  = "subject-1"
	claimExp     = "exp"
)

// fakeSessionRevoker records the one RevokeOIDCLoginSessions call a
// back-channel logout request is expected to make, failing it with err if
// set.
type fakeSessionRevoker struct {
	called       bool
	subject      string
	sid          string
	issuedBefore time.Time
	err          error
}

func (f *fakeSessionRevoker) RevokeOIDCLoginSessions(_ context.Context, subject, sid string, issuedBefore time.Time) (int, error) {
	f.called = true
	f.subject = subject
	f.sid = sid
	f.issuedBefore = issuedBefore

	if f.err != nil {
		return 0, f.err
	}

	return 1, nil
}

// testAuthenticator returns an Authenticator for testIssuer/testClientID
// whose verifier trusts exactly key, standing in for the provider's JWKS.
func testAuthenticator(key *rsa.PrivateKey) *Authenticator {
	keySet := &oidc.StaticKeySet{PublicKeys: []crypto.PublicKey{&key.PublicKey}}

	return &Authenticator{
		issuer:   testIssuer,
		verifier: oidc.NewVerifier(testIssuer, keySet, &oidc.Config{ClientID: testClientID}),
	}
}

// validLogoutClaims returns the claims of a valid logout token naming both
// testSubject and testSID, issued now; tests remove or override claims to
// make it invalid.
func validLogoutClaims(now time.Time) jwt.MapClaims {
	return jwt.MapClaims{
		"iss":    testIssuer,
		"aud":    testClientID,
		"sub":    testSubject,
		"sid":    testSID,
		"iat":    now.Unix(),
		claimExp: now.Add(2 * time.Minute).Unix(),
		"jti":    "logout-1",
		"events": map[string]any{backchannelLogoutEvent: map[string]any{}},
	}
}

// signLogoutToken signs claims as an RS256 logout token with key.
func signLogoutToken(t *testing.T, key *rsa.PrivateKey, claims jwt.MapClaims) string {
	t.Helper()

	token := jwt.NewWithClaims(jwt.SigningMethodRS256, claims)
	token.Header["typ"] = "logout+jwt"

	signed, err := token.SignedString(key)
	if err != nil {
		t.Fatalf("sign logout token: %v", err)
	}

	return signed
}

func testRSAKey(t *testing.T) *rsa.PrivateKey {
	t.Helper()

	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatalf("generate rsa key: %v", err)
	}

	return key
}

// postLogout sends rawToken (omitted if "") to the handler as the
// form-encoded logout_token, the way a provider does.
func postLogout(t *testing.T, auth *Authenticator, revoker SessionRevoker, rawToken string) *httptest.ResponseRecorder {
	t.Helper()

	form := url.Values{}
	if rawToken != "" {
		form.Set("logout_token", rawToken)
	}

	r := httptest.NewRequestWithContext(t.Context(), http.MethodPost, "/login/oidc/backchannel-logout", strings.NewReader(form.Encode()))
	r.Header.Set("Content-Type", "application/x-www-form-urlencoded")

	w := httptest.NewRecorder()
	BackchannelLogoutHandler(auth, revoker).ServeHTTP(w, r)

	return w
}

func TestBackchannelLogoutHandler(t *testing.T) {
	t.Parallel()

	key := testRSAKey(t)
	otherKey := testRSAKey(t)
	now := time.Now()

	without := func(claims ...string) jwt.MapClaims {
		c := validLogoutClaims(now)
		for _, claim := range claims {
			delete(c, claim)
		}

		return c
	}

	with := func(claim string, value any) jwt.MapClaims {
		c := validLogoutClaims(now)
		c[claim] = value

		return c
	}

	tests := []struct {
		name        string
		token       string
		wantStatus  int
		wantSubject string
		wantSID     string
	}{
		{name: "sub and sid", token: signLogoutToken(t, key, validLogoutClaims(now)), wantStatus: http.StatusOK, wantSubject: testSubject, wantSID: testSID},
		{name: "sid only", token: signLogoutToken(t, key, without("sub")), wantStatus: http.StatusOK, wantSID: testSID},
		{name: "sub only", token: signLogoutToken(t, key, without("sid")), wantStatus: http.StatusOK, wantSubject: testSubject},
		{name: "missing logout token", token: "", wantStatus: http.StatusBadRequest},
		{name: "not a jwt", token: "garbage", wantStatus: http.StatusBadRequest},
		{name: "signed by an untrusted key", token: signLogoutToken(t, otherKey, validLogoutClaims(now)), wantStatus: http.StatusBadRequest},
		{name: "other issuer", token: signLogoutToken(t, key, with("iss", "https://evil.example.com")), wantStatus: http.StatusBadRequest},
		{name: "other audience", token: signLogoutToken(t, key, with("aud", "other-client")), wantStatus: http.StatusBadRequest},
		{name: "expired", token: signLogoutToken(t, key, with(claimExp, now.Add(-time.Minute).Unix())), wantStatus: http.StatusBadRequest},
		{name: "missing exp", token: signLogoutToken(t, key, without(claimExp)), wantStatus: http.StatusBadRequest},
		{name: "missing iat", token: signLogoutToken(t, key, without("iat")), wantStatus: http.StatusBadRequest},
		{name: "missing jti", token: signLogoutToken(t, key, without("jti")), wantStatus: http.StatusBadRequest},
		{name: "neither sub nor sid", token: signLogoutToken(t, key, without("sub", "sid")), wantStatus: http.StatusBadRequest},
		{name: "missing events", token: signLogoutToken(t, key, without("events")), wantStatus: http.StatusBadRequest},
		{name: "events without the logout event", token: signLogoutToken(t, key, with("events", map[string]any{"other": map[string]any{}})), wantStatus: http.StatusBadRequest},
		{name: "logout event that is not an object", token: signLogoutToken(t, key, with("events", map[string]any{backchannelLogoutEvent: true})), wantStatus: http.StatusBadRequest},
		{name: "nonce present", token: signLogoutToken(t, key, with("nonce", "n")), wantStatus: http.StatusBadRequest},
		{name: "empty nonce present", token: signLogoutToken(t, key, with("nonce", "")), wantStatus: http.StatusBadRequest},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			revoker := &fakeSessionRevoker{}
			w := postLogout(t, testAuthenticator(key), revoker, tc.token)

			if w.Code != tc.wantStatus {
				t.Fatalf("status = %d, want %d (body %q)", w.Code, tc.wantStatus, w.Body.String())
			}

			if got := w.Header().Get("Cache-Control"); got != "no-store" {
				t.Errorf("Cache-Control = %q, want no-store", got)
			}

			if tc.wantStatus != http.StatusOK {
				if revoker.called {
					t.Fatal("sessions were revoked for a rejected logout token")
				}

				assertLogoutError(t, w, "invalid_request")

				return
			}

			if !revoker.called || revoker.subject != tc.wantSubject || revoker.sid != tc.wantSID {
				t.Fatalf("revoked (called=%v, subject=%q, sid=%q), want (subject=%q, sid=%q)",
					revoker.called, revoker.subject, revoker.sid, tc.wantSubject, tc.wantSID)
			}
		})
	}
}

func TestBackchannelLogoutHandlerRevocationFailure(t *testing.T) {
	t.Parallel()

	key := testRSAKey(t)
	revoker := &fakeSessionRevoker{err: errors.New("database unavailable")}

	w := postLogout(t, testAuthenticator(key), revoker, signLogoutToken(t, key, validLogoutClaims(time.Now())))

	if w.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want %d", w.Code, http.StatusBadRequest)
	}

	assertLogoutError(t, w, "server_error")
}

func TestBackchannelLogoutHandlerRejectsGet(t *testing.T) {
	t.Parallel()

	revoker := &fakeSessionRevoker{}
	r := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/login/oidc/backchannel-logout", nil)
	w := httptest.NewRecorder()

	BackchannelLogoutHandler(testAuthenticator(testRSAKey(t)), revoker).ServeHTTP(w, r)

	if w.Code != http.StatusMethodNotAllowed {
		t.Fatalf("status = %d, want %d", w.Code, http.StatusMethodNotAllowed)
	}

	if revoker.called {
		t.Fatal("sessions were revoked for a GET request")
	}
}

// assertLogoutError checks that w carries the spec's JSON error body with
// the given error code.
func assertLogoutError(t *testing.T, w *httptest.ResponseRecorder, wantCode string) {
	t.Helper()

	var body struct {
		Error string `json:"error"`
	}

	if err := json.Unmarshal(w.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode error body %q: %v", w.Body.String(), err)
	}

	if body.Error != wantCode {
		t.Fatalf("error = %q, want %q", body.Error, wantCode)
	}
}

func TestLogoutTargetFromClaims(t *testing.T) {
	t.Parallel()

	now := time.Date(2026, 10, 14, 12, 0, 0, 0, time.UTC)
	claims := logoutTokenClaims{
		SID:    testSID,
		JTI:    "logout-1",
		Events: map[string]json.RawMessage{backchannelLogoutEvent: json.RawMessage(`{}`)},
	}

	tests := []struct {
		name             string
		issuedAt         time.Time
		wantRevokeBefore time.Time
	}{
		{name: "past iat allows for clock skew", issuedAt: now.Add(-time.Hour), wantRevokeBefore: now.Add(-time.Hour + logoutClockSkew)},
		{name: "recent iat is capped at now", issuedAt: now.Add(-time.Second), wantRevokeBefore: now},
		{name: "future iat is capped at now", issuedAt: now.Add(time.Hour), wantRevokeBefore: now},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			got, err := logoutTargetFromClaims(testSubject, tc.issuedAt, claims, now)
			if err != nil {
				t.Fatalf("logoutTargetFromClaims: %v", err)
			}

			if !got.revokeBefore.Equal(tc.wantRevokeBefore) {
				t.Fatalf("revokeBefore = %v, want %v", got.revokeBefore, tc.wantRevokeBefore)
			}
		})
	}
}
