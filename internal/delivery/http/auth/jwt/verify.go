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

// Verifier is what ParseBearerToken checks an API-key JWT against.
type Verifier struct {
	// Audience identifies this server: its UUID. Every API-key JWT must name
	// it in `aud`, so a token sent to one server, such as by sync, can't be
	// replayed against another that trusts the same key.
	Audience string
	Keys     APIKeySigningKeyResolver
}

// maxAPIKeyTokenLifetime caps an API-key JWT's lifetime, since the caller
// holding the private key controls exp and iat. jwt/v5 has no parser option
// for this, so it's checked by hand.
const maxAPIKeyTokenLifetime = 15 * time.Minute

// apiKeyKeyfunc verifies a token against the registered public key of the
// API key its `kid` names. A Keyfunc can only return the key, so the
// database-resolved identity is written to resolved.
func apiKeyKeyfunc(ctx context.Context, keys APIKeySigningKeyResolver, resolved *apiKeyIdentity) jwt.Keyfunc {
	return func(t *jwt.Token) (any, error) {
		if t.Method != jwt.SigningMethodRS256 {
			return nil, jwt.ErrTokenSignatureInvalid
		}

		kidStr, ok := t.Header["kid"].(string)
		if !ok {
			return nil, jwt.ErrTokenMalformed
		}

		keyID, err := uuid.Parse(kidStr)
		if err != nil {
			return nil, jwt.ErrTokenMalformed
		}

		username, publicKeyPEM, err := keys.ResolveAPIKeySigningKey(ctx, keyID)
		if err != nil {
			return nil, err
		}

		publicKey, err := jwt.ParseRSAPublicKeyFromPEM([]byte(publicKeyPEM))
		if err != nil {
			return nil, err
		}

		*resolved = apiKeyIdentity{username: username, keyID: keyID}

		return publicKey, nil
	}
}

type apiKeyIdentity struct {
	username string
	keyID    uuid.UUID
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
// BearerTokenFromRequest) as an API-key JWT: RS256, its `kid` an API key
// whose identity comes from the database, never from `sub`, its `aud` naming
// v.Audience and its lifetime at most maxAPIKeyTokenLifetime. hadToken tells
// an anonymous request apart from bad credentials.
func ParseBearerToken(v Verifier, r *http.Request) (username string, apiKeyID uuid.UUID, hadToken, valid bool) {
	tokenString := BearerTokenFromRequest(r)
	if tokenString == "" {
		return "", uuid.Nil, false, false
	}

	var resolved apiKeyIdentity

	claims := &jwt.RegisteredClaims{}

	token, err := jwt.ParseWithClaims(tokenString, claims, apiKeyKeyfunc(r.Context(), v.Keys, &resolved), jwt.WithExpirationRequired())
	if err != nil || !token.Valid {
		return "", uuid.Nil, true, false
	}

	// An empty Audience would accept tokens without aud, so it accepts none.
	audienceOK := v.Audience != "" && slices.Contains(claims.Audience, v.Audience)
	if !audienceOK || !withinLifetime(claims, time.Now(), maxAPIKeyTokenLifetime) {
		return "", uuid.Nil, true, false
	}

	return resolved.username, resolved.keyID, true, true
}
