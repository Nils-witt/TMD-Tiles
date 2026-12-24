package auth

import (
	"context"
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"encoding/pem"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"

	kitauth "nilswitt.dev/tmd-kit/auth"
	"nilswitt.dev/tmd-kit/oidcauth"
	"nilswitt.dev/tmd-kit/tokens"

	authjwt "nilswitt.dev/tmd-tiles/internal/delivery/http/auth/jwt"
	"nilswitt.dev/tmd-tiles/internal/usecase"
)

const (
	testUsername       = "alice"
	testAPIKeyUsername = "sync-bot"
)

// testAudience is the server UUID the tests' verifiers require as an API-key
// JWT's aud.
const testAudience = "019a0000-0000-7000-8000-0000000000aa"

func testRSAKeyPair(t *testing.T) *rsa.PrivateKey {
	t.Helper()

	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatalf("generate rsa key: %v", err)
	}

	return key
}

// signAPIKeyToken sets subject, which the server must ignore in favor of the
// key's registered username. An empty audience leaves out aud.
func signAPIKeyToken(t *testing.T, key *rsa.PrivateKey, keyID uuid.UUID, subject string, iat time.Time, ttl time.Duration, audience string) string {
	t.Helper()

	claims := jwt.RegisteredClaims{
		Subject:   subject,
		IssuedAt:  jwt.NewNumericDate(iat),
		ExpiresAt: jwt.NewNumericDate(iat.Add(ttl)),
	}

	if audience != "" {
		claims.Audience = jwt.ClaimStrings{audience}
	}

	token := jwt.NewWithClaims(jwt.SigningMethodRS256, claims)
	token.Header["kid"] = keyID.String()

	signed, err := token.SignedString(key)
	if err != nil {
		t.Fatalf("sign api key token: %v", err)
	}

	return signed
}

type fakeKeys struct {
	keyID        uuid.UUID
	username     string
	publicKeyPEM string
}

func (f fakeKeys) ResolveAPIKeySigningKey(_ context.Context, id uuid.UUID) (string, string, error) {
	if f.publicKeyPEM != "" && id == f.keyID {
		return f.username, f.publicKeyPEM, nil
	}

	return "", "", errors.New("invalid or revoked api key")
}

func pemEncodePublicKey(t *testing.T, key *rsa.PrivateKey) string {
	t.Helper()

	der, err := x509.MarshalPKIXPublicKey(&key.PublicKey)
	if err != nil {
		t.Fatalf("marshal public key: %v", err)
	}

	return string(pem.EncodeToMemory(&pem.Block{Type: "PUBLIC KEY", Bytes: der}))
}

// apiKeyFixture is a registered API key and a verifier that knows it.
type apiKeyFixture struct {
	key      *rsa.PrivateKey
	keyID    uuid.UUID
	verifier authjwt.Verifier
}

func newAPIKeyFixture(t *testing.T) apiKeyFixture {
	t.Helper()

	key, keyID := testRSAKeyPair(t), uuid.New()

	return apiKeyFixture{
		key: key, keyID: keyID,
		verifier: authjwt.Verifier{
			Audience: testAudience,
			Keys:     fakeKeys{keyID: keyID, username: testAPIKeyUsername, publicKeyPEM: pemEncodePublicKey(t, key)},
		},
	}
}

func (f apiKeyFixture) token(t *testing.T) string {
	t.Helper()

	return signAPIKeyToken(t, f.key, f.keyID, "claimed-subject", time.Now(), 5*time.Minute, testAudience)
}

func TestParseBearerToken(t *testing.T) {
	t.Parallel()

	f := newAPIKeyFixture(t)
	now := time.Now()

	hs256, err := jwt.NewWithClaims(jwt.SigningMethodHS256, jwt.MapClaims{"sub": testUsername, "exp": now.Add(time.Hour).Unix()}).SignedString([]byte("secret"))
	if err != nil {
		t.Fatalf("sign hs256: %v", err)
	}

	tests := []struct {
		name         string
		header       string
		query        string
		wantUsername string
		wantHadToken bool
		wantValid    bool
	}{
		{name: "no token at all"},
		{name: "api key token in the header", header: "Bearer " + f.token(t), wantUsername: testAPIKeyUsername, wantHadToken: true, wantValid: true},
		{name: "api key token as ?token=", query: f.token(t), wantUsername: testAPIKeyUsername, wantHadToken: true, wantValid: true},
		{name: "malformed token", header: "Bearer not.a.jwt", wantHadToken: true},
		{name: "former login jwt (hs256, no kid)", header: "Bearer " + hs256, wantHadToken: true},
		{name: "unknown kid", header: "Bearer " + signAPIKeyToken(t, f.key, uuid.New(), "", now, 5*time.Minute, testAudience), wantHadToken: true},
		{name: "wrong private key", header: "Bearer " + signAPIKeyToken(t, testRSAKeyPair(t), f.keyID, "", now, 5*time.Minute, testAudience), wantHadToken: true},
		{name: "longer than the max lifetime", header: "Bearer " + signAPIKeyToken(t, f.key, f.keyID, "", now, time.Hour, testAudience), wantHadToken: true},
		{name: "iat and exp far ahead", header: "Bearer " + signAPIKeyToken(t, f.key, f.keyID, "", now.Add(24*time.Hour), 5*time.Minute, testAudience), wantHadToken: true},
		{name: "for another server", header: "Bearer " + signAPIKeyToken(t, f.key, f.keyID, "", now, 5*time.Minute, uuid.NewString()), wantHadToken: true},
		{name: "without aud", header: "Bearer " + signAPIKeyToken(t, f.key, f.keyID, "", now, 5*time.Minute, ""), wantHadToken: true},
		{
			name:         "slightly fast clock",
			header:       "Bearer " + signAPIKeyToken(t, f.key, f.keyID, "", now.Add(30*time.Second), 5*time.Minute, testAudience),
			wantUsername: testAPIKeyUsername, wantHadToken: true, wantValid: true,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			r := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/maps", nil)
			if tc.header != "" {
				r.Header.Set("Authorization", tc.header)
			}

			if tc.query != "" {
				r.URL.RawQuery = "token=" + tc.query
			}

			username, keyID, hadToken, valid := authjwt.ParseBearerToken(f.verifier, r)
			if username != tc.wantUsername || hadToken != tc.wantHadToken || valid != tc.wantValid {
				t.Fatalf("ParseBearerToken() = (%q, %v, %v), want (%q, %v, %v)", username, hadToken, valid, tc.wantUsername, tc.wantHadToken, tc.wantValid)
			}

			if valid && keyID != f.keyID {
				t.Fatalf("key id = %s, want %s", keyID, f.keyID)
			}
		})
	}
}

// TestParseBearerTokenWithoutAudience: an empty Audience would accept tokens
// without aud, so it accepts none.
func TestParseBearerTokenWithoutAudience(t *testing.T) {
	t.Parallel()

	f := newAPIKeyFixture(t)
	f.verifier.Audience = ""

	r := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/maps", nil)
	r.Header.Set("Authorization", "Bearer "+signAPIKeyToken(t, f.key, f.keyID, "", time.Now(), 5*time.Minute, ""))

	if _, _, _, valid := authjwt.ParseBearerToken(f.verifier, r); valid {
		t.Fatal("a verifier without an audience accepted a token")
	}
}

// probe records the identity a request reached the handler with.
type probe struct {
	called     bool
	username   string
	apiKeyID   uuid.UUID
	apiTokenID string
	readOnly   bool
	delegated  bool
	// method and manager are what tmd-kit's token routes see: the kit
	// principal's method, and whether it may manage tokens.
	method  kitauth.Method
	manager bool
}

func (p *probe) handler() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		p.called = true
		p.username = UsernameFromContext(r.Context())
		p.apiKeyID, _ = APIKeyIDFromContext(r.Context())
		p.apiTokenID, _ = APITokenIDFromContext(r.Context())
		p.readOnly = IsReadOnly(r.Context())
		p.delegated = IsDelegatedCredential(r.Context())

		if kp, ok := kitauth.FromContext(r.Context()); ok {
			p.method, p.manager = kp.Method, kp.IsOIDC()
		}

		w.WriteHeader(http.StatusOK)
	})
}

// The access tokens fakeAccessTokens knows.
const (
	fullAccess = "full"
	readOnly   = "read-only"
	rejected   = "rejected"
)

// fakeAccessTokens handles the three tokens above.
type fakeAccessTokens struct{}

func (fakeAccessTokens) AuthenticateAccessToken(_ context.Context, raw string) (usecase.AccessToken, bool, error) {
	switch raw {
	case fullAccess:
		return usecase.AccessToken{Username: "bob", Principal: oidcauth.Principal{Subject: "sub-bob"}}, true, nil
	case readOnly:
		return usecase.AccessToken{Username: "carol", ReadOnly: true, Principal: oidcauth.Principal{Subject: "sub-carol", ReadOnly: true}}, true, nil
	case rejected:
		return usecase.AccessToken{}, true, errors.New("expired")
	default:
		return usecase.AccessToken{}, false, nil
	}
}

var (
	testAPITokenID       = "019a0000-0000-7000-8000-0000000000bb"
	testAPIToken         = testAPIPrefix + "valid"
	testFailingAPIToken  = testAPIPrefix + "failing"
	testAPITokenOwner    = "dave"
	errAPITokenStoreDown = errors.New("database down")
)

const testAPIPrefix = "tmd_tiles_api_"

type fakeAPITokens struct{}

func (fakeAPITokens) IsAPIToken(raw string) bool {
	return strings.HasPrefix(raw, testAPIPrefix)
}

func (fakeAPITokens) AuthenticateAPIToken(_ context.Context, raw string) (string, tokens.Token, error) {
	switch raw {
	case testAPIToken:
		return testAPITokenOwner, tokens.Token{ID: testAPITokenID, Owner: "sub-dave", OwnerKind: tokens.OwnerUser}, nil
	case testFailingAPIToken:
		return "", tokens.Token{}, errAPITokenStoreDown
	default:
		return "", tokens.Token{}, tokens.ErrUnauthenticated
	}
}

func TestMiddleware(t *testing.T) {
	t.Parallel()

	f := newAPIKeyFixture(t)
	apiKeyToken := f.token(t)

	tests := []struct {
		name         string
		method       string
		header       string
		query        string
		requireToken bool
		wantStatus   int
		want         probe
	}{
		{name: "missing token is refused", requireToken: true, wantStatus: http.StatusUnauthorized},
		{name: "missing token passes anonymously on optional auth", wantStatus: http.StatusOK, want: probe{called: true}},
		{name: "invalid token is refused", header: "garbage", requireToken: true, wantStatus: http.StatusUnauthorized},
		{name: "invalid token is refused on optional auth", header: "garbage", wantStatus: http.StatusUnauthorized},
		{
			name: "api key token", header: apiKeyToken, requireToken: true, wantStatus: http.StatusOK,
			want: probe{called: true, username: testAPIKeyUsername, apiKeyID: f.keyID, delegated: true},
		},
		{
			name: "access token", header: fullAccess, requireToken: true, wantStatus: http.StatusOK,
			want: probe{called: true, username: "bob", method: kitauth.MethodOIDC, manager: true},
		},
		{
			name: "access token as ?token=", query: fullAccess, requireToken: true, wantStatus: http.StatusOK,
			want: probe{called: true, username: "bob", method: kitauth.MethodOIDC, manager: true},
		},
		{name: "rejected access token", header: rejected, wantStatus: http.StatusUnauthorized},
		{
			name: "read-only access token may read", header: readOnly, requireToken: true, wantStatus: http.StatusOK,
			want: probe{called: true, username: "carol", readOnly: true, delegated: true, method: kitauth.MethodOIDC},
		},
		{name: "read-only access token may not write", method: http.MethodPost, header: readOnly, requireToken: true, wantStatus: http.StatusForbidden},
		{
			name: "api token", header: testAPIToken, requireToken: true, wantStatus: http.StatusOK,
			want: probe{called: true, username: testAPITokenOwner, apiTokenID: testAPITokenID, delegated: true, method: kitauth.MethodAPIToken},
		},
		{
			name: "api token as ?token=", query: testAPIToken, wantStatus: http.StatusOK,
			want: probe{called: true, username: testAPITokenOwner, apiTokenID: testAPITokenID, delegated: true, method: kitauth.MethodAPIToken},
		},
		{name: "unknown api token", header: testAPIPrefix + "unknown", wantStatus: http.StatusUnauthorized},
		{name: "pre-kit api token is refused", header: "tsapi_old", wantStatus: http.StatusUnauthorized},
		{name: "api token store failure", header: testFailingAPIToken, requireToken: true, wantStatus: http.StatusInternalServerError},
		{name: "mcp token is refused", header: "tmd_tiles_mcp_x", requireToken: true, wantStatus: http.StatusUnauthorized},
		{name: "mcp token as ?token= is refused", query: "tmd_tiles_mcp_x", wantStatus: http.StatusUnauthorized},
		{name: "another service's api token is refused", header: "tmd_api_api_x", requireToken: true, wantStatus: http.StatusUnauthorized},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			method := tc.method
			if method == "" {
				method = http.MethodGet
			}

			r := httptest.NewRequestWithContext(t.Context(), method, "/maps", nil)
			if tc.header != "" {
				r.Header.Set("Authorization", "Bearer "+tc.header)
			}

			if tc.query != "" {
				r.URL.RawQuery = "token=" + tc.query
			}

			var p probe

			w := httptest.NewRecorder()
			Middleware(f.verifier, fakeAPITokens{}, fakeAccessTokens{}, p.handler(), tc.requireToken).ServeHTTP(w, r)

			if w.Code != tc.wantStatus {
				t.Fatalf("status = %d, want %d", w.Code, tc.wantStatus)
			}

			if p != tc.want {
				t.Fatalf("reached the handler as %+v, want %+v", p, tc.want)
			}
		})
	}
}
