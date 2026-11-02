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
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"

	authjwt "nilswitt.dev/tileserve-go/internal/auth/jwt"
	"nilswitt.dev/tileserve-go/internal/store"
)

const testUsername = "alice"

const testAPIKeyUsername = "sync-bot"

// testAudience is the server UUID the tests' verifiers require as an API-key
// JWT's aud.
const testAudience = "019a0000-0000-7000-8000-0000000000aa"

func testVerifier(secret []byte, creds authjwt.CredentialStore) authjwt.Verifier {
	return authjwt.Verifier{LoginSecret: secret, Audience: testAudience, Credentials: creds}
}

// testSessionID is the login session of signToken's tokens. Credential stores
// built with activeTestSessions treat it as active.
var testSessionID = uuid.MustParse("019a0000-0000-7000-8000-000000000001")

var activeTestSessions = map[uuid.UUID]bool{testSessionID: true}

// signToken signs a login token in testSessionID.
func signToken(t *testing.T, secret []byte, subject string, ttl time.Duration) string {
	t.Helper()

	now := time.Now()

	return signLoginClaims(t, secret, testLoginClaims(subject, testSessionID.String(), now, now.Add(ttl)))
}

// testLoginClaims leaves out sid when it is empty and iat when it is zero.
func testLoginClaims(subject, sid string, iat, exp time.Time) jwt.MapClaims {
	claims := jwt.MapClaims{"sub": subject, "exp": exp.Unix()}

	if sid != "" {
		claims["sid"] = sid
	}

	if !iat.IsZero() {
		claims["iat"] = iat.Unix()
	}

	return claims
}

func signLoginClaims(t *testing.T, secret []byte, claims jwt.MapClaims) string {
	t.Helper()

	token, err := jwt.NewWithClaims(jwt.SigningMethodHS256, claims).SignedString(secret)
	if err != nil {
		t.Fatalf("sign token: %v", err)
	}

	return token
}

func testRSAKeyPair(t *testing.T) *rsa.PrivateKey {
	t.Helper()

	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatalf("generate rsa key: %v", err)
	}

	return key
}

// signAPIKeyToken sets subject, which the server must ignore in favor of the
// key's registered username, and testAudience as aud.
func signAPIKeyToken(t *testing.T, key *rsa.PrivateKey, keyID uuid.UUID, subject string, iat time.Time, ttl time.Duration) string {
	t.Helper()

	return signAPIKeyTokenFor(t, key, keyID, subject, iat, ttl, testAudience)
}

// signAPIKeyTokenFor leaves out aud when audience is empty.
func signAPIKeyTokenFor(t *testing.T, key *rsa.PrivateKey, keyID uuid.UUID, subject string, iat time.Time, ttl time.Duration, audience string) string {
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

type fakeCredentialStore struct {
	keyID          uuid.UUID
	username       string
	publicKeyPEM   string
	activeSessions map[uuid.UUID]bool
	sessionErr     error
}

func (f fakeCredentialStore) ResolveAPIKeySigningKey(_ context.Context, id uuid.UUID) (string, string, error) {
	if f.publicKeyPEM != "" && id == f.keyID {
		return f.username, f.publicKeyPEM, nil
	}

	return "", "", errInvalidAPIKeyForTest
}

func (f fakeCredentialStore) LoginSessionActive(_ context.Context, id uuid.UUID) (bool, error) {
	if f.sessionErr != nil {
		return false, f.sessionErr
	}

	return f.activeSessions[id], nil
}

var errInvalidAPIKeyForTest = errors.New("invalid or revoked api key")

func pemEncodePublicKey(t *testing.T, key *rsa.PrivateKey) string {
	t.Helper()

	der, err := x509.MarshalPKIXPublicKey(&key.PublicKey)
	if err != nil {
		t.Fatalf("marshal public key: %v", err)
	}

	return string(pem.EncodeToMemory(&pem.Block{Type: "PUBLIC KEY", Bytes: der}))
}

type parseBearerTokenCase struct {
	name         string
	authHeader   string
	queryToken   string
	wantUsername string
	wantAPIKeyID uuid.UUID
	wantHadToken bool
	wantValid    bool
}

func runParseBearerTokenCases(t *testing.T, secret []byte, resolver authjwt.CredentialStore, tests []parseBearerTokenCase) {
	t.Helper()

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			r := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/maps", nil)
			if tc.authHeader != "" {
				r.Header.Set("Authorization", tc.authHeader)
			}

			if tc.queryToken != "" {
				q := r.URL.Query()
				q.Set("token", tc.queryToken)
				r.URL.RawQuery = q.Encode()
			}

			username, apiKeyID, hadToken, valid := authjwt.ParseBearerToken(testVerifier(secret, resolver), r)
			if username != tc.wantUsername || apiKeyID != tc.wantAPIKeyID || hadToken != tc.wantHadToken || valid != tc.wantValid {
				t.Fatalf("authjwt.ParseBearerToken() = (%q, %s, %v, %v), want (%q, %s, %v, %v)",
					username, apiKeyID, hadToken, valid, tc.wantUsername, tc.wantAPIKeyID, tc.wantHadToken, tc.wantValid)
			}
		})
	}
}

func TestParseBearerToken(t *testing.T) {
	t.Parallel()

	secret := []byte("test-secret")
	validToken := signToken(t, secret, testUsername, time.Hour)
	expiredToken := signToken(t, secret, testUsername, -time.Hour)
	wrongSecretToken := signToken(t, []byte("other-secret"), testUsername, time.Hour)
	resolver := fakeCredentialStore{activeSessions: activeTestSessions}

	runParseBearerTokenCases(t, secret, resolver, []parseBearerTokenCase{
		{
			name:         "no token at all",
			wantUsername: "",
			wantHadToken: false,
			wantValid:    false,
		},
		{
			name:         "valid bearer header",
			authHeader:   "Bearer " + validToken,
			wantUsername: testUsername,
			wantHadToken: true,
			wantValid:    true,
		},
		{
			name:         "valid token via query param",
			queryToken:   validToken,
			wantUsername: testUsername,
			wantHadToken: true,
			wantValid:    true,
		},
		{
			name:         "expired token",
			authHeader:   "Bearer " + expiredToken,
			wantUsername: "",
			wantHadToken: true,
			wantValid:    false,
		},
		{
			name:         "wrong signing secret",
			authHeader:   "Bearer " + wrongSecretToken,
			wantUsername: "",
			wantHadToken: true,
			wantValid:    false,
		},
		{
			name:         "malformed token",
			authHeader:   "Bearer not-a-jwt",
			wantUsername: "",
			wantHadToken: true,
			wantValid:    false,
		},
		{
			name:         "header missing Bearer prefix falls back to query, which is also empty",
			authHeader:   validToken,
			wantUsername: "",
			wantHadToken: false,
			wantValid:    false,
		},
	})
}

func signSessionToken(t *testing.T, secret []byte, sid string) string {
	t.Helper()

	now := time.Now()

	return signLoginClaims(t, secret, testLoginClaims(testUsername, sid, now, now.Add(time.Hour)))
}

func TestParseBearerTokenLoginSession(t *testing.T) {
	t.Parallel()

	secret := []byte("test-secret")
	activeID := uuid.New()
	revokedID := uuid.New()

	activeToken, err := authjwt.IssueLoginToken(secret, testUsername, activeID, time.Now().Add(time.Hour))
	if err != nil {
		t.Fatalf("IssueLoginToken: %v", err)
	}

	revokedToken, err := authjwt.IssueLoginToken(secret, testUsername, revokedID, time.Now().Add(time.Hour))
	if err != nil {
		t.Fatalf("IssueLoginToken: %v", err)
	}

	creds := fakeCredentialStore{activeSessions: map[uuid.UUID]bool{activeID: true}}

	runParseBearerTokenCases(t, secret, creds, []parseBearerTokenCase{
		{
			name:         "token of an active session",
			authHeader:   "Bearer " + activeToken,
			wantUsername: testUsername,
			wantHadToken: true,
			wantValid:    true,
		},
		{
			name:         "token of a revoked session",
			authHeader:   "Bearer " + revokedToken,
			wantHadToken: true,
			wantValid:    false,
		},
		{
			name:         "token with a malformed sid",
			authHeader:   "Bearer " + signSessionToken(t, secret, "not-a-uuid"),
			wantHadToken: true,
			wantValid:    false,
		},
		{
			name:         "token without a sid",
			authHeader:   "Bearer " + signSessionToken(t, secret, ""),
			wantHadToken: true,
			wantValid:    false,
		},
	})

	failing := fakeCredentialStore{sessionErr: errors.New("database unavailable")}

	runParseBearerTokenCases(t, secret, failing, []parseBearerTokenCase{
		{
			name:         "session lookup failure fails closed",
			authHeader:   "Bearer " + activeToken,
			wantHadToken: true,
			wantValid:    false,
		},
	})
}

func TestParseBearerTokenLoginLifetime(t *testing.T) {
	t.Parallel()

	secret := []byte("test-secret")
	creds := fakeCredentialStore{activeSessions: activeTestSessions}
	now := time.Now()

	loginToken := func(iat, exp time.Time) string {
		return signLoginClaims(t, secret, testLoginClaims(testUsername, testSessionID.String(), iat, exp))
	}

	runParseBearerTokenCases(t, secret, creds, []parseBearerTokenCase{
		{
			name:         "token with the issued lifetime",
			authHeader:   "Bearer " + loginToken(now, now.Add(time.Hour)),
			wantUsername: testUsername,
			wantHadToken: true,
			wantValid:    true,
		},
		{
			name:         "token outliving the issued lifetime",
			authHeader:   "Bearer " + loginToken(now, now.Add(365*24*time.Hour)),
			wantHadToken: true,
			wantValid:    false,
		},
		{
			name:         "token issued in the future to pass the lifetime gap",
			authHeader:   "Bearer " + loginToken(now.Add(364*24*time.Hour), now.Add(365*24*time.Hour)),
			wantHadToken: true,
			wantValid:    false,
		},
		{
			name:         "token without iat",
			authHeader:   "Bearer " + loginToken(time.Time{}, now.Add(time.Hour)),
			wantHadToken: true,
			wantValid:    false,
		},
	})
}

func TestParseBearerTokenAPIKey(t *testing.T) {
	t.Parallel()

	secret := []byte("test-secret")

	apiKey := testRSAKeyPair(t)
	otherKey := testRSAKeyPair(t)
	keyID := uuid.New()
	resolver := fakeCredentialStore{keyID: keyID, username: testAPIKeyUsername, publicKeyPEM: pemEncodePublicKey(t, apiKey)}

	now := time.Now()
	validAPIKeyToken := signAPIKeyToken(t, apiKey, keyID, "spoofed-subject-should-be-ignored", now, 5*time.Minute)
	tooLongAPIKeyToken := signAPIKeyToken(t, apiKey, keyID, testAPIKeyUsername, now, 20*time.Minute)
	wrongKeyAPIKeyToken := signAPIKeyToken(t, otherKey, keyID, testAPIKeyUsername, now, 5*time.Minute)
	unknownKidToken := signAPIKeyToken(t, apiKey, uuid.New(), testAPIKeyUsername, now, 5*time.Minute)
	futureIATAPIKeyToken := signAPIKeyToken(t, apiKey, keyID, testAPIKeyUsername, now.AddDate(10, 0, 0), 5*time.Minute)
	slightlyFutureIATAPIKeyToken := signAPIKeyToken(t, apiKey, keyID, testAPIKeyUsername, now.Add(time.Minute), 5*time.Minute)
	otherServerAPIKeyToken := signAPIKeyTokenFor(t, apiKey, keyID, testAPIKeyUsername, now, 5*time.Minute, uuid.NewString())
	noAudienceAPIKeyToken := signAPIKeyTokenFor(t, apiKey, keyID, testAPIKeyUsername, now, 5*time.Minute, "")

	runParseBearerTokenCases(t, secret, resolver, []parseBearerTokenCase{
		{
			name:         "valid api key token resolves to the registered username, not the claimed subject",
			authHeader:   "Bearer " + validAPIKeyToken,
			wantUsername: testAPIKeyUsername,
			wantAPIKeyID: keyID,
			wantHadToken: true,
			wantValid:    true,
		},
		{
			name:         "api key token with unknown kid",
			authHeader:   "Bearer " + unknownKidToken,
			wantUsername: "",
			wantHadToken: true,
			wantValid:    false,
		},
		{
			name:         "api key token signed by the wrong private key",
			authHeader:   "Bearer " + wrongKeyAPIKeyToken,
			wantUsername: "",
			wantHadToken: true,
			wantValid:    false,
		},
		{
			name:         "api key token exceeding the max lifetime is rejected",
			authHeader:   "Bearer " + tooLongAPIKeyToken,
			wantUsername: "",
			wantHadToken: true,
			wantValid:    false,
		},
		{
			name:         "api key token with iat and exp far in the future is rejected",
			authHeader:   "Bearer " + futureIATAPIKeyToken,
			wantUsername: "",
			wantHadToken: true,
			wantValid:    false,
		},
		{
			name:         "api key token for another server is rejected",
			authHeader:   "Bearer " + otherServerAPIKeyToken,
			wantHadToken: true,
			wantValid:    false,
		},
		{
			name:         "api key token without aud is rejected",
			authHeader:   "Bearer " + noAudienceAPIKeyToken,
			wantHadToken: true,
			wantValid:    false,
		},
		{
			name:         "api key token from a slightly fast clock is accepted",
			authHeader:   "Bearer " + slightlyFutureIATAPIKeyToken,
			wantUsername: testAPIKeyUsername,
			wantAPIKeyID: keyID,
			wantHadToken: true,
			wantValid:    true,
		},
	})
}

// TestParseBearerTokenAPIKeyWithoutAudience covers a verifier missing its
// audience, which must not fall back to accepting any aud.
func TestParseBearerTokenAPIKeyWithoutAudience(t *testing.T) {
	t.Parallel()

	apiKey := testRSAKeyPair(t)
	keyID := uuid.New()
	resolver := fakeCredentialStore{keyID: keyID, username: testAPIKeyUsername, publicKeyPEM: pemEncodePublicKey(t, apiKey)}
	verifier := authjwt.Verifier{LoginSecret: []byte("test-secret"), Credentials: resolver}

	for _, audience := range []string{testAudience, ""} {
		r := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/maps", nil)
		r.Header.Set("Authorization", "Bearer "+signAPIKeyTokenFor(t, apiKey, keyID, testAPIKeyUsername, time.Now(), 5*time.Minute, audience))

		if _, _, _, valid := authjwt.ParseBearerToken(verifier, r); valid {
			t.Errorf("token with aud %q accepted by a verifier without an audience", audience)
		}
	}
}

func requireAuth(secret []byte, resolver authjwt.CredentialStore, next http.Handler) http.Handler {
	return Middleware(testVerifier(secret, resolver), nil, nil, next, true)
}

func optionalAuth(secret []byte, resolver authjwt.CredentialStore, next http.Handler) http.Handler {
	return Middleware(testVerifier(secret, resolver), nil, nil, next, false)
}

type authProbe struct {
	called        bool
	username      string
	apiKeyID      uuid.UUID
	hasAPIKeyID   bool
	apiTokenID    uuid.UUID
	hasAPITokenID bool
}

func (p *authProbe) handler() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		p.called = true
		p.username = UsernameFromContext(r.Context())
		p.apiKeyID, p.hasAPIKeyID = APIKeyIDFromContext(r.Context())
		p.apiTokenID, p.hasAPITokenID = APITokenIDFromContext(r.Context())

		w.WriteHeader(http.StatusOK)
	})
}

func assertInvalidTokenRejected(t *testing.T, secret []byte, resolver authjwt.CredentialStore, wrap func([]byte, authjwt.CredentialStore, http.Handler) http.Handler) {
	t.Helper()

	probe := &authProbe{}
	r := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/maps", nil)
	r.Header.Set("Authorization", "Bearer garbage")

	w := httptest.NewRecorder()
	wrap(secret, resolver, probe.handler()).ServeHTTP(w, r)

	if probe.called {
		t.Fatal("next should not be called with an invalid token")
	}

	if w.Code != http.StatusUnauthorized {
		t.Fatalf("status = %d, want %d", w.Code, http.StatusUnauthorized)
	}
}

func TestRequireAuth(t *testing.T) {
	t.Parallel()

	secret := []byte("test-secret")
	validToken := signToken(t, secret, testUsername, time.Hour)
	resolver := fakeCredentialStore{activeSessions: activeTestSessions}

	t.Run("missing token is rejected", func(t *testing.T) {
		t.Parallel()

		probe := &authProbe{}
		r := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/maps", nil)
		w := httptest.NewRecorder()
		requireAuth(secret, resolver, probe.handler()).ServeHTTP(w, r)

		if probe.called {
			t.Fatal("next should not be called without a token")
		}

		if w.Code != http.StatusUnauthorized {
			t.Fatalf("status = %d, want %d", w.Code, http.StatusUnauthorized)
		}
	})

	t.Run("invalid token is rejected", func(t *testing.T) {
		t.Parallel()
		assertInvalidTokenRejected(t, secret, resolver, requireAuth)
	})

	t.Run("valid token passes through with username in context", func(t *testing.T) {
		t.Parallel()

		probe := &authProbe{}
		r := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/maps", nil)
		r.Header.Set("Authorization", "Bearer "+validToken)

		w := httptest.NewRecorder()
		requireAuth(secret, resolver, probe.handler()).ServeHTTP(w, r)

		if !probe.called {
			t.Fatal("next should be called with a valid token")
		}

		if w.Code != http.StatusOK {
			t.Fatalf("status = %d, want %d", w.Code, http.StatusOK)
		}

		if probe.username != testUsername {
			t.Fatalf("username in context = %q, want %q", probe.username, testUsername)
		}

		if probe.hasAPIKeyID {
			t.Fatalf("apiKeyID in context = %v, want absent for a login token", probe.apiKeyID)
		}
	})

	t.Run("valid api key token passes through with the registered username and key id in context", func(t *testing.T) {
		t.Parallel()

		apiKey := testRSAKeyPair(t)
		keyID := uuid.New()
		keyResolver := fakeCredentialStore{keyID: keyID, username: testAPIKeyUsername, publicKeyPEM: pemEncodePublicKey(t, apiKey)}
		token := signAPIKeyToken(t, apiKey, keyID, testAPIKeyUsername, time.Now(), 5*time.Minute)

		probe := &authProbe{}
		r := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/maps", nil)
		r.Header.Set("Authorization", "Bearer "+token)

		w := httptest.NewRecorder()
		requireAuth(secret, keyResolver, probe.handler()).ServeHTTP(w, r)

		if !probe.called {
			t.Fatal("next should be called with a valid api key token")
		}

		if probe.username != testAPIKeyUsername {
			t.Fatalf("username in context = %q, want %q", probe.username, testAPIKeyUsername)
		}

		if !probe.hasAPIKeyID || probe.apiKeyID != keyID {
			t.Fatalf("apiKeyID in context = (%v, %v), want (%v, true)", probe.apiKeyID, probe.hasAPIKeyID, keyID)
		}
	})
}

func TestOptionalAuth(t *testing.T) {
	t.Parallel()

	secret := []byte("test-secret")
	validToken := signToken(t, secret, testUsername, time.Hour)
	resolver := fakeCredentialStore{activeSessions: activeTestSessions}

	t.Run("missing token passes through anonymously", func(t *testing.T) {
		t.Parallel()

		probe := &authProbe{}
		r := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/maps/some-id/version/1/0/0.png", nil)
		w := httptest.NewRecorder()
		optionalAuth(secret, resolver, probe.handler()).ServeHTTP(w, r)

		if !probe.called {
			t.Fatal("next should be called even without a token")
		}

		if w.Code != http.StatusOK {
			t.Fatalf("status = %d, want %d", w.Code, http.StatusOK)
		}

		if probe.username != "" {
			t.Fatalf("username in context = %q, want empty", probe.username)
		}
	})

	t.Run("invalid token is still rejected", func(t *testing.T) {
		t.Parallel()
		assertInvalidTokenRejected(t, secret, resolver, optionalAuth)
	})

	t.Run("valid token passes through with username in context", func(t *testing.T) {
		t.Parallel()

		probe := &authProbe{}
		r := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/maps", nil)
		r.Header.Set("Authorization", "Bearer "+validToken)

		w := httptest.NewRecorder()
		optionalAuth(secret, resolver, probe.handler()).ServeHTTP(w, r)

		if !probe.called {
			t.Fatal("next should be called with a valid token")
		}

		if probe.username != testUsername {
			t.Fatalf("username in context = %q, want %q", probe.username, testUsername)
		}
	})
}

const testOIDCToken = "oidc-token"

type fakeAccessTokens struct {
	token    string
	username string
	rejected bool
}

func (f fakeAccessTokens) AuthenticateAccessToken(_ context.Context, raw string) (string, bool, error) {
	if raw != f.token {
		return "", false, nil
	}

	if f.rejected {
		return "", true, errors.New("rejected")
	}

	return f.username, true, nil
}

func TestMiddlewareAccessTokens(t *testing.T) {
	t.Parallel()

	secret := []byte("test-secret")
	loginToken := signToken(t, secret, testUsername, time.Hour)

	tests := []struct {
		name         string
		accessTokens fakeAccessTokens
		token        string
		wantStatus   int
		wantUsername string
	}{
		{name: "handled access token authenticates", accessTokens: fakeAccessTokens{token: testOIDCToken, username: "bob"}, token: testOIDCToken, wantStatus: http.StatusOK, wantUsername: "bob"},
		{name: "rejected access token is 401", accessTokens: fakeAccessTokens{token: testOIDCToken, rejected: true}, token: testOIDCToken, wantStatus: http.StatusUnauthorized},
		{name: "unhandled token falls through to login jwt", accessTokens: fakeAccessTokens{token: testOIDCToken, username: "bob"}, token: loginToken, wantStatus: http.StatusOK, wantUsername: testUsername},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			probe := &authProbe{}
			r := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/maps", nil)
			r.Header.Set("Authorization", "Bearer "+tc.token)

			w := httptest.NewRecorder()
			Middleware(testVerifier(secret, fakeCredentialStore{activeSessions: activeTestSessions}), nil, tc.accessTokens, probe.handler(), true).ServeHTTP(w, r)

			if w.Code != tc.wantStatus {
				t.Fatalf("status = %d, want %d", w.Code, tc.wantStatus)
			}

			if probe.username != tc.wantUsername {
				t.Fatalf("username = %q, want %q", probe.username, tc.wantUsername)
			}

			if probe.hasAPIKeyID {
				t.Fatal("an access token must never carry an API key id")
			}
		})
	}
}

var testAPITokenID = uuid.MustParse("00000000-0000-0000-0000-0000000000a7")

const (
	testAPITokenOwner   = "carol"
	testAPIToken        = store.APITokenPrefix + "valid"
	testFailingAPIToken = store.APITokenPrefix + "store-down"
)

type fakeAPITokens struct{}

func (fakeAPITokens) ResolveAPIToken(_ context.Context, raw string) (store.ResolvedAPIToken, error) {
	switch raw {
	case testAPIToken:
		return store.ResolvedAPIToken{ID: testAPITokenID, Username: testAPITokenOwner}, nil
	case testFailingAPIToken:
		return store.ResolvedAPIToken{}, errors.New("database unavailable")
	default:
		return store.ResolvedAPIToken{}, store.ErrInvalidAPIToken
	}
}

func TestMiddlewareAPITokens(t *testing.T) {
	t.Parallel()

	secret := []byte("test-secret")
	loginToken := signToken(t, secret, testUsername, time.Hour)

	tests := []struct {
		name         string
		header       string
		query        string
		requireToken bool
		wantStatus   int
		wantUsername string
		wantAPIToken bool
	}{
		{name: "header token authenticates", header: testAPIToken, requireToken: true, wantStatus: http.StatusOK, wantUsername: testAPITokenOwner, wantAPIToken: true},
		{name: "query token authenticates", query: testAPIToken, requireToken: true, wantStatus: http.StatusOK, wantUsername: testAPITokenOwner, wantAPIToken: true},
		{name: "query token authenticates optional auth", query: testAPIToken, wantStatus: http.StatusOK, wantUsername: testAPITokenOwner, wantAPIToken: true},
		{name: "unknown token is 401", header: store.APITokenPrefix + "unknown", requireToken: true, wantStatus: http.StatusUnauthorized},
		{name: "unknown token is 401 on optional auth", header: store.APITokenPrefix + "unknown", wantStatus: http.StatusUnauthorized},
		{name: "store failure is 500", header: testFailingAPIToken, requireToken: true, wantStatus: http.StatusInternalServerError},
		{name: "login jwt falls through", header: loginToken, requireToken: true, wantStatus: http.StatusOK, wantUsername: testUsername},
		{name: "mcp token is rejected", header: store.MCPTokenPrefix + "x", requireToken: true, wantStatus: http.StatusUnauthorized},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			target := "/maps"
			if tt.query != "" {
				target += "?token=" + tt.query
			}

			r := httptest.NewRequestWithContext(t.Context(), http.MethodGet, target, nil)
			if tt.header != "" {
				r.Header.Set("Authorization", "Bearer "+tt.header)
			}

			probe := &authProbe{}
			w := httptest.NewRecorder()
			verifier := testVerifier(secret, fakeCredentialStore{activeSessions: activeTestSessions})
			Middleware(verifier, fakeAPITokens{}, nil, probe.handler(), tt.requireToken).ServeHTTP(w, r)

			if w.Code != tt.wantStatus {
				t.Fatalf("status = %d, want %d", w.Code, tt.wantStatus)
			}

			if probe.username != tt.wantUsername {
				t.Errorf("username = %q, want %q", probe.username, tt.wantUsername)
			}

			if probe.hasAPITokenID != tt.wantAPIToken || (tt.wantAPIToken && probe.apiTokenID != testAPITokenID) {
				t.Errorf("api token id = %s (present %v), want present %v", probe.apiTokenID, probe.hasAPITokenID, tt.wantAPIToken)
			}

			if probe.hasAPIKeyID {
				t.Error("an api token must never carry an api key id")
			}
		})
	}
}
