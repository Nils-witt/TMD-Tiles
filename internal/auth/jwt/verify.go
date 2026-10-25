package jwt

import (
	"context"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"
)

// withinLifetime reports whether claims stay within maxLifetime, a
// server-enforced ceiling regardless of what the token itself claims. Both the
// exp-iat gap and the time left until exp (measured from now) must fit: the
// parser doesn't validate iat, so checking the gap alone would accept a token
// with iat and exp both set years ahead, valid until then.
func withinLifetime(claims *jwt.RegisteredClaims, now time.Time, maxLifetime time.Duration) bool {
	if claims.IssuedAt == nil || claims.ExpiresAt == nil {
		return false
	}

	return claims.ExpiresAt.Sub(claims.IssuedAt.Time) <= maxLifetime &&
		claims.ExpiresAt.Sub(now) <= maxLifetime
}

// APIKeySigningKeyResolver resolves an API key id, which is the JWT `kid`, to
// the username it authenticates as and its RSA public key PEM.
type APIKeySigningKeyResolver interface {
	ResolveAPIKeySigningKey(ctx context.Context, id uuid.UUID) (username, publicKeyPEM string, err error)
}

// LoginSessionChecker reports whether a login session exists and hasn't been
// revoked, e.g. by an OIDC back-channel logout.
type LoginSessionChecker interface {
	LoginSessionActive(ctx context.Context, id uuid.UUID) (bool, error)
}

// CredentialStore is what ParseBearerToken consults beyond the shared secret.
type CredentialStore interface {
	APIKeySigningKeyResolver
	LoginSessionChecker
}

// Verifier is what ParseBearerToken checks a token against.
type Verifier struct {
	// LoginSecret signs and verifies login JWTs.
	LoginSecret []byte
	// Audience identifies this server: its UUID. Every API-key JWT must name
	// it in `aud`, so a token sent to one server, such as by sync, can't be
	// replayed against another that trusts the same key.
	Audience    string
	Credentials CredentialStore
}

// resolveTokenKey verifies a token without `kid` against secret and one with
// `kid` against that API key's registered public key. A Keyfunc can only return
// the key, so the database-resolved identity is written through the pointer
// arguments.
func resolveTokenKey(ctx context.Context, secret []byte, resolver APIKeySigningKeyResolver, resolvedUsername *string, isAPIKeyToken *bool, resolvedAPIKeyID *uuid.UUID) jwt.Keyfunc {
	return func(t *jwt.Token) (any, error) {
		kidRaw, hasKid := t.Header["kid"]
		if !hasKid {
			if t.Method != jwt.SigningMethodHS256 {
				return nil, jwt.ErrTokenSignatureInvalid
			}

			return secret, nil
		}

		if t.Method != jwt.SigningMethodRS256 {
			return nil, jwt.ErrTokenSignatureInvalid
		}

		kidStr, ok := kidRaw.(string)
		if !ok {
			return nil, jwt.ErrTokenMalformed
		}

		keyID, err := uuid.Parse(kidStr)
		if err != nil {
			return nil, jwt.ErrTokenMalformed
		}

		uname, publicKeyPEM, err := resolver.ResolveAPIKeySigningKey(ctx, keyID)
		if err != nil {
			return nil, err
		}

		publicKey, err := jwt.ParseRSAPublicKeyFromPEM([]byte(publicKeyPEM))
		if err != nil {
			return nil, err
		}

		*isAPIKeyToken = true
		*resolvedUsername = uname
		*resolvedAPIKeyID = keyID

		return publicKey, nil
	}
}

// BearerTokenFromRequest returns the raw bearer credential from the
// request's Authorization header, falling back to its ?token= query
// parameter, or "" if it supplied neither.
func BearerTokenFromRequest(r *http.Request) string {
	tokenString, ok := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
	if !ok || tokenString == "" {
		tokenString = r.URL.Query().Get("token")
	}

	return tokenString
}

// UnverifiedKeyID returns the `kid` header of raw without verifying it, ""
// for a token without one or no JWT at all. It is only fit for logging.
func UnverifiedKeyID(raw string) string {
	token, _, err := jwt.NewParser().ParseUnverified(raw, jwt.MapClaims{})
	if err != nil {
		return ""
	}

	kid, _ := token.Header["kid"].(string)

	return kid
}

// ParseBearerToken validates the request's bearer token (see
// BearerTokenFromRequest). A token without `kid` is a login JWT: it must name
// a login session that hasn't been revoked, and its lifetime is capped at
// maxLoginTokenLifetime. A token with `kid` is an API-key JWT whose identity
// comes from the database, never from `sub`, whose `aud` must name
// v.Audience and whose lifetime is capped at maxAPIKeyTokenLifetime. hadToken
// tells an anonymous request apart from bad credentials; apiKeyID is only
// non-zero for a valid API-key token.
func ParseBearerToken(v Verifier, r *http.Request) (username string, apiKeyID uuid.UUID, hadToken, valid bool) {
	tokenString := BearerTokenFromRequest(r)
	if tokenString == "" {
		return "", uuid.Nil, false, false
	}

	var (
		resolvedUsername string
		isAPIKeyToken    bool
		resolvedAPIKeyID uuid.UUID
	)

	claims := &loginClaims{}
	keyfunc := resolveTokenKey(r.Context(), v.LoginSecret, v.Credentials, &resolvedUsername, &isAPIKeyToken, &resolvedAPIKeyID)

	token, err := jwt.ParseWithClaims(tokenString, claims, keyfunc, jwt.WithExpirationRequired())
	if err != nil || !token.Valid {
		return "", uuid.Nil, true, false
	}

	if !isAPIKeyToken {
		if !withinLifetime(&claims.RegisteredClaims, time.Now(), maxLoginTokenLifetime) ||
			!loginSessionActive(r.Context(), v.Credentials, claims.SessionID) {
			return "", uuid.Nil, true, false
		}

		return claims.Subject, uuid.Nil, true, true
	}

	// An empty Audience would accept tokens without aud, so it accepts none.
	audienceOK := v.Audience != "" && slices.Contains(claims.Audience, v.Audience)
	if !audienceOK || !withinLifetime(&claims.RegisteredClaims, time.Now(), maxAPIKeyTokenLifetime) {
		return "", uuid.Nil, true, false
	}

	return resolvedUsername, resolvedAPIKeyID, true, true
}

// loginSessionActive fails closed on a missing or malformed sid or a lookup
// error. Every login token the server issues names its session, so one
// without a sid can't be revoked and is refused.
func loginSessionActive(ctx context.Context, sessions LoginSessionChecker, sessionID string) bool {
	id, err := uuid.Parse(sessionID)
	if err != nil {
		return false
	}

	active, err := sessions.LoginSessionActive(ctx, id)

	return err == nil && active
}
