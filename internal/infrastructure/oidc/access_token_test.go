package oidc

import (
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"errors"
	"maps"
	"testing"
	"time"

	"github.com/go-jose/go-jose/v4"
	"github.com/golang-jwt/jwt/v5"
	"nilswitt.dev/tmd-kit/oidcauth"
	"nilswitt.dev/tmd-kit/oidcauth/oidctest"
)

const (
	testAccessUser = "alice"
	testAudience   = "tmd-tiles"
	claimSID       = "sid"
)

type accessTokenFixture struct {
	a                      *AccessTokenAuthenticator
	login, extra, readOnly *oidctest.Provider
}

func newAccessTokenFixture(t *testing.T) accessTokenFixture {
	t.Helper()

	f := accessTokenFixture{
		login: oidctest.New(t, testAudience), extra: oidctest.New(t, testAudience), readOnly: oidctest.New(t, "another-app"),
	}

	v, err := oidcauth.New(t.Context(), oidcauth.Options{
		Issuer: f.login.Issuer(), Audience: testAudience,
		TrustedIssuers: []string{f.extra.Issuer()}, ReadOnlyIssuers: []string{f.readOnly.Issuer()},
	})
	if err != nil {
		t.Fatalf("oidcauth.New: %v", err)
	}

	f.a = NewAccessTokenAuthenticator(v, []string{f.login.Issuer(), f.extra.Issuer(), f.readOnly.Issuer()}, "groups", nil)

	return f
}

func (f accessTokenFixture) loginToken(t *testing.T, overrides map[string]any) string {
	t.Helper()

	claims := f.login.Claims()
	maps.Copy(claims, overrides)

	return f.login.Token(t, claims)
}

func TestAccessTokenAuthenticatorVerify(t *testing.T) {
	t.Parallel()

	f := newAccessTokenFixture(t)

	tests := []struct {
		name         string
		token        string
		wantReadOnly bool
	}{
		{name: "login issuer", token: f.loginToken(t, nil)},
		{name: "trusted issuer", token: f.extra.Token(t, f.extra.Claims())},
		{name: "read-only issuer, whatever the audience", token: f.readOnly.Token(t, f.readOnly.Claims()), wantReadOnly: true},
		{name: "one accepted among several audiences", token: f.loginToken(t, map[string]any{"aud": []string{"account", testAudience}})},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			if !f.a.handles(tc.token) {
				t.Fatal("token should be handled")
			}

			p, err := f.a.verify(t.Context(), tc.token)
			if err != nil {
				t.Fatalf("verify: %v", err)
			}

			if p.Subject != "user-123" {
				t.Fatalf("subject = %q, want user-123", p.Subject)
			}

			if p.ReadOnly != tc.wantReadOnly {
				t.Fatalf("read-only = %v, want %v", p.ReadOnly, tc.wantReadOnly)
			}
		})
	}
}

func TestAccessTokenAuthenticatorRejects(t *testing.T) {
	t.Parallel()

	f := newAccessTokenFixture(t)

	otherKey, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatalf("generate rsa key: %v", err)
	}

	foreignKey := f.login.Claims()

	tests := []struct {
		name        string
		token       string
		wantHandled bool
	}{
		{name: "not a jwt", token: "garbage", wantHandled: false},
		{name: "untrusted issuer", token: f.loginToken(t, map[string]any{"iss": "https://elsewhere.example.com"}), wantHandled: false},
		{name: "local login jwt", token: mustHS256(t, jwt.MapClaims{"sub": "alice", "exp": time.Now().Add(time.Hour).Unix()}), wantHandled: false},
		{name: "wrong audience", token: f.loginToken(t, map[string]any{"aud": "someone-else"}), wantHandled: true},
		{name: "no audience", token: f.loginToken(t, map[string]any{"aud": []string{}}), wantHandled: true},
		{name: "expired", token: f.loginToken(t, map[string]any{"exp": time.Now().Add(-time.Minute).Unix()}), wantHandled: true},
		{name: "wrong signing key", token: oidctest.TokenWith(t, jose.RS256, otherKey, foreignKey), wantHandled: true},
		{name: "other trusted issuer's key", token: f.loginToken(t, map[string]any{"iss": f.extra.Issuer()}), wantHandled: true},
		{name: "keycloak id token", token: f.loginToken(t, map[string]any{"typ": "ID"}), wantHandled: true},
		{name: "id token", token: f.loginToken(t, map[string]any{"scope": nil, "azp": nil}), wantHandled: true},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			token, handled, err := f.a.AuthenticateAccessToken(t.Context(), tc.token)
			if handled != tc.wantHandled {
				t.Fatalf("handled = %v, want %v", handled, tc.wantHandled)
			}

			if token.Username != "" {
				t.Fatalf("username = %q, want none", token.Username)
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

func TestNilAccessTokenAuthenticator(t *testing.T) {
	t.Parallel()

	var a *AccessTokenAuthenticator
	if _, handled, _ := a.AuthenticateAccessToken(t.Context(), "anything"); handled {
		t.Fatal("a nil authenticator must never handle a token")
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

	const subject = "user-123"

	f := newAccessTokenFixture(t)
	f.a.SetRevocations(fakeRevocations{subject: subject, sid: "s1"})

	revoked := f.loginToken(t, map[string]any{claimSID: "s1"})
	if _, handled, err := f.a.AuthenticateAccessToken(t.Context(), revoked); !handled || !errors.Is(err, errSignedOut) {
		t.Fatalf("revoked token: handled %v, err %v; want errSignedOut", handled, err)
	}

	// A token verified before the logout is refused from the cache, too.
	cachedRevoked := f.loginToken(t, map[string]any{claimSID: "s1", "jti": "cached"})
	f.a.store(sha256.Sum256([]byte(cachedRevoked)), cachedAccessToken{username: testAccessUser, principal: oidcauth.Principal{Subject: subject, SID: "s1"}}, time.Now().Add(time.Hour))

	if _, _, err := f.a.AuthenticateAccessToken(t.Context(), cachedRevoked); !errors.Is(err, errSignedOut) {
		t.Fatalf("cached revoked token: err %v; want errSignedOut", err)
	}

	otherSession := f.loginToken(t, map[string]any{claimSID: "s2"})
	f.a.store(sha256.Sum256([]byte(otherSession)), cachedAccessToken{username: testAccessUser, principal: oidcauth.Principal{Subject: subject, SID: "s2", ReadOnly: true}}, time.Now().Add(time.Hour))

	if token, _, err := f.a.AuthenticateAccessToken(t.Context(), otherSession); err != nil || token.Username != testAccessUser {
		t.Fatalf("token of another session: %q, %v; want alice", token.Username, err)
	}

	if token, _, _ := f.a.AuthenticateAccessToken(t.Context(), otherSession); !token.ReadOnly || token.Principal.Subject != subject {
		t.Fatalf("a cached token must keep its principal: read-only %v, subject %q", token.ReadOnly, token.Principal.Subject)
	}
}
