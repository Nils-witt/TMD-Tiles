package oidc

import (
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"maps"
	"math/big"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"
)

const testKeyID = "test-key"

func fakeProvider(t *testing.T, key *rsa.PrivateKey) *httptest.Server {
	t.Helper()

	mux := http.NewServeMux()
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)

	mux.HandleFunc("/.well-known/openid-configuration", func(w http.ResponseWriter, _ *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{
			"issuer":                 srv.URL,
			"authorization_endpoint": srv.URL + "/auth",
			"token_endpoint":         srv.URL + "/token",
			"jwks_uri":               srv.URL + "/jwks",
		})
	})
	mux.HandleFunc("/jwks", func(w http.ResponseWriter, _ *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{"keys": []map[string]string{{
			"kty": "RSA",
			"alg": "RS256",
			"use": "sig",
			"kid": testKeyID,
			"n":   base64.RawURLEncoding.EncodeToString(key.N.Bytes()),
			"e":   base64.RawURLEncoding.EncodeToString(big.NewInt(int64(key.E)).Bytes()),
		}}})
	})

	return srv
}

func signAccessToken(t *testing.T, key *rsa.PrivateKey, claims jwt.MapClaims) string {
	t.Helper()

	token := jwt.NewWithClaims(jwt.SigningMethodRS256, claims)
	token.Header["kid"] = testKeyID

	raw, err := token.SignedString(key)
	if err != nil {
		t.Fatalf("sign access token: %v", err)
	}

	return raw
}

const (
	testAccessSubject = "user-1"
	testAccessUser    = "alice"
	testAudience      = "tileserve-api"
	testOtherAudience = "other-api"
	claimAud          = "aud"
)

func testKey(t *testing.T) *rsa.PrivateKey {
	t.Helper()

	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatalf("generate rsa key: %v", err)
	}

	return key
}

type accessTokenFixture struct {
	a                  *AccessTokenAuthenticator
	loginIssuer, extra string
	loginKey, extraKey *rsa.PrivateKey
}

func newAccessTokenFixture(t *testing.T) accessTokenFixture {
	t.Helper()

	f := accessTokenFixture{loginKey: testKey(t), extraKey: testKey(t)}

	loginSrv := fakeProvider(t, f.loginKey)
	extraSrv := fakeProvider(t, f.extraKey)
	f.loginIssuer, f.extra = loginSrv.URL, extraSrv.URL

	login, err := NewAuthenticator(t.Context(), loginSrv.URL, "client", "secret", loginSrv.URL+"/callback")
	if err != nil {
		t.Fatalf("NewAuthenticator: %v", err)
	}

	f.a, err = NewAccessTokenAuthenticator(t.Context(), nil, login, []string{extraSrv.URL}, []string{testAudience, testOtherAudience})
	if err != nil {
		t.Fatalf("NewAccessTokenAuthenticator: %v", err)
	}

	return f
}

func accessClaims(issuer string, overrides jwt.MapClaims) jwt.MapClaims {
	c := jwt.MapClaims{
		"iss":    issuer,
		"sub":    testAccessSubject,
		claimAud: testAudience,
		"exp":    time.Now().Add(time.Hour).Unix(),
		"iat":    time.Now().Unix(),
	}

	maps.Copy(c, overrides)

	return c
}

func TestAccessTokenAuthenticatorVerify(t *testing.T) {
	t.Parallel()

	f := newAccessTokenFixture(t)

	tests := []struct {
		name  string
		token string
	}{
		{name: "login issuer", token: signAccessToken(t, f.loginKey, accessClaims(f.loginIssuer, nil))},
		{name: "additional issuer", token: signAccessToken(t, f.extraKey, accessClaims(f.extra, nil))},
		{name: "second audience", token: signAccessToken(t, f.loginKey, accessClaims(f.loginIssuer, jwt.MapClaims{claimAud: testOtherAudience}))},
		{name: "one accepted among several audiences", token: signAccessToken(t, f.extraKey, accessClaims(f.extra, jwt.MapClaims{claimAud: []string{"account", testOtherAudience}}))},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			verifier := f.a.verifierFor(tc.token)
			if verifier == nil {
				t.Fatal("token should be handled")
			}

			token, _, err := f.a.verify(t.Context(), verifier, tc.token)
			if err != nil {
				t.Fatalf("verify: %v", err)
			}

			if token.Subject != testAccessSubject {
				t.Fatalf("subject = %q, want %q", token.Subject, testAccessSubject)
			}
		})
	}
}

func TestAccessTokenAuthenticatorRejects(t *testing.T) {
	t.Parallel()

	f := newAccessTokenFixture(t)
	login := func(overrides jwt.MapClaims) string {
		return signAccessToken(t, f.loginKey, accessClaims(f.loginIssuer, overrides))
	}

	tests := []struct {
		name        string
		token       string
		wantHandled bool
	}{
		{name: "not a jwt", token: "garbage", wantHandled: false},
		{name: "untrusted issuer", token: login(jwt.MapClaims{"iss": "https://elsewhere.example.com"}), wantHandled: false},
		{name: "local login jwt", token: mustHS256(t, jwt.MapClaims{"sub": "alice", "exp": time.Now().Add(time.Hour).Unix()}), wantHandled: false},
		{name: "wrong audience", token: login(jwt.MapClaims{claimAud: "someone-else"}), wantHandled: true},
		{name: "no audience", token: login(jwt.MapClaims{claimAud: []string{}}), wantHandled: true},
		{name: "expired", token: login(jwt.MapClaims{"exp": time.Now().Add(-time.Minute).Unix()}), wantHandled: true},
		{name: "wrong signing key", token: signAccessToken(t, testKey(t), accessClaims(f.loginIssuer, nil)), wantHandled: true},
		{name: "other trusted issuer's key", token: signAccessToken(t, f.loginKey, accessClaims(f.extra, nil)), wantHandled: true},
		{name: "keycloak id token", token: login(jwt.MapClaims{"typ": "ID"}), wantHandled: true},
		{name: "id token with nonce", token: login(jwt.MapClaims{"nonce": "n"}), wantHandled: true},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			username, handled, err := f.a.AuthenticateAccessToken(t.Context(), tc.token)
			if handled != tc.wantHandled {
				t.Fatalf("handled = %v, want %v", handled, tc.wantHandled)
			}

			if username != "" {
				t.Fatalf("username = %q, want none", username)
			}

			if handled && err == nil {
				t.Fatal("a handled token here must be rejected with an error")
			}
		})
	}
}

func mustHS256(t *testing.T, claims jwt.MapClaims) string {
	t.Helper()

	raw, err := jwt.NewWithClaims(jwt.SigningMethodHS256, claims).SignedString([]byte("secret"))
	if err != nil {
		t.Fatalf("sign hs256: %v", err)
	}

	return raw
}

func TestNewAccessTokenAuthenticatorConfig(t *testing.T) {
	t.Parallel()

	extra := fakeProvider(t, testKey(t)).URL

	t.Run("disabled without audiences", func(t *testing.T) {
		t.Parallel()

		a, err := NewAccessTokenAuthenticator(t.Context(), nil, nil, nil, nil)
		if a != nil || err != nil {
			t.Fatalf("got (%v, %v), want (nil, nil)", a, err)
		}

		if _, handled, _ := a.AuthenticateAccessToken(t.Context(), "anything"); handled {
			t.Fatal("a nil authenticator must never handle a token")
		}
	})

	t.Run("additional issuer without login", func(t *testing.T) {
		t.Parallel()

		a, err := NewAccessTokenAuthenticator(t.Context(), nil, nil, []string{extra}, []string{testAudience})
		if err != nil || a == nil {
			t.Fatalf("got (%v, %v), want an authenticator", a, err)
		}
	})

	errorCases := []struct {
		name               string
		issuers, audiences []string
	}{
		{name: "issuers without audiences", issuers: []string{extra}},
		{name: "audiences without any issuer", audiences: []string{testAudience}},
		{name: "undiscoverable issuer", issuers: []string{"http://127.0.0.1:1"}, audiences: []string{testAudience}},
	}

	for _, tc := range errorCases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			if _, err := NewAccessTokenAuthenticator(t.Context(), nil, nil, tc.issuers, tc.audiences); err == nil {
				t.Fatal("expected a configuration error")
			}
		})
	}
}

type fakeRevocations struct {
	subject, sid string
}

func (f fakeRevocations) Revoked(subject, sid string, _ time.Time) bool {
	return subject == f.subject && sid == f.sid
}

func TestAccessTokenAuthenticatorRefusesRevokedTokens(t *testing.T) {
	t.Parallel()

	f := newAccessTokenFixture(t)
	f.a.SetRevocations(fakeRevocations{subject: testAccessSubject, sid: "s1"})

	revoked := signAccessToken(t, f.loginKey, accessClaims(f.loginIssuer, jwt.MapClaims{claimSID: "s1"}))
	if _, handled, err := f.a.AuthenticateAccessToken(t.Context(), revoked); !handled || !errors.Is(err, errSignedOut) {
		t.Fatalf("revoked token: handled %v, err %v; want errSignedOut", handled, err)
	}

	// A token verified before the logout is refused from the cache, too.
	cachedRevoked := signAccessToken(t, f.loginKey, accessClaims(f.loginIssuer, jwt.MapClaims{claimSID: "s1", "jti": "cached"}))
	f.a.store(sha256.Sum256([]byte(cachedRevoked)), cachedAccessToken{username: testAccessUser, subject: testAccessSubject, sid: "s1"}, time.Now().Add(time.Hour))

	if _, _, err := f.a.AuthenticateAccessToken(t.Context(), cachedRevoked); !errors.Is(err, errSignedOut) {
		t.Fatalf("cached revoked token: err %v; want errSignedOut", err)
	}

	otherSession := signAccessToken(t, f.loginKey, accessClaims(f.loginIssuer, jwt.MapClaims{claimSID: "s2"}))
	f.a.store(sha256.Sum256([]byte(otherSession)), cachedAccessToken{username: testAccessUser, subject: testAccessSubject, sid: "s2"}, time.Now().Add(time.Hour))

	if username, _, err := f.a.AuthenticateAccessToken(t.Context(), otherSession); err != nil || username != testAccessUser {
		t.Fatalf("token of another session: %q, %v; want alice", username, err)
	}
}
