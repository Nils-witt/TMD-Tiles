package jwt

import (
	"context"
	"net/http"
	"strings"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"
)

// TokenWithinLifetime reports whether claims stay within
// maxAPIKeyTokenLifetime, the server-enforced ceiling on an API-key JWT's
// lifetime regardless of what the token itself claims. Both the exp-iat gap
// and the time left until exp (measured from now) must fit: the parser
// doesn't validate iat, so checking the gap alone would accept a token with
// iat and exp both set years ahead, valid until then.
func TokenWithinLifetime(claims *jwt.RegisteredClaims, now time.Time) bool {
	if claims.IssuedAt == nil || claims.ExpiresAt == nil {
		return false
	}

	return claims.ExpiresAt.Sub(claims.IssuedAt.Time) <= maxAPIKeyTokenLifetime &&
		claims.ExpiresAt.Sub(now) <= maxAPIKeyTokenLifetime
}

// APIKeySigningKeyResolver resolves a registered API key's id — which IS
// the JWT `kid` header a caller sets — to the username it authenticates as
// and its registered RSA public key PEM. *store.Store satisfies this
// automatically via ResolveAPIKeySigningKey; it's declared as its own
// interface here (rather than depending on *store.Store directly) so tests
// can substitute a fake without a live Postgres connection.
type APIKeySigningKeyResolver interface {
	ResolveAPIKeySigningKey(ctx context.Context, id uuid.UUID) (username, publicKeyPEM string, err error)
}

// LoginSessionChecker reports whether the login session a login JWT belongs
// to (its "sid" claim) is still active, i.e. exists and hasn't been revoked,
// e.g. by an OIDC back-channel logout. *store.Store satisfies this via
// LoginSessionActive.
type LoginSessionChecker interface {
	LoginSessionActive(ctx context.Context, id uuid.UUID) (bool, error)
}

// CredentialStore is the server-side state ParseBearerToken consults beyond
// the shared secret: API keys' registered public keys and login sessions.
// *store.Store satisfies it.
type CredentialStore interface {
	APIKeySigningKeyResolver
	LoginSessionChecker
}

// resolveTokenKey returns the jwt.Keyfunc parseBearerToken parses with: a
// token with no `kid` header is a human login/refresh JWT, verified against
// secret; one WITH a `kid` header is an API-key JWT, verified against the
// public key registered for that key id via resolver. A keyfunc has no way
// to report anything beyond the signing key itself, so on a successful
// API-key resolution it records the DB-resolved identity into
// *resolvedUsername/*isAPIKeyToken/*resolvedAPIKeyID for parseBearerToken to
// use afterward — that identity, not the token's own `sub` claim, is what a
// caller ultimately authenticates as (see parseBearerToken's doc comment).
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

// ParseBearerToken extracts and validates a bearer credential from the
// request's Authorization header or ?token= query parameter. Every
// credential is a JWT: one with no `kid` header is a human login/refresh
// token (HS256, shared secret, subject trusted as claimed, and rejected once
// the login session named by its "sid" claim is revoked — see
// loginSessionActive); one WITH a
// `kid` header is an API-key token (RS256, verified against the public key
// registered for that key id via resolver) whose identity comes from that
// DB lookup, never from the token's own `sub` claim — a caller can't claim
// to be a different user than the one their key is registered under just by
// setting a different subject. API-key tokens are additionally capped at
// maxAPIKeyTokenLifetime regardless of what they claim (see
// TokenWithinLifetime). hadToken is false if the request supplied no
// token at all (distinct from supplying an invalid one), so callers can
// tell "anonymous" apart from "bad credentials". apiKeyID is the zero UUID
// for a human login/refresh token (which never carries one); it is only
// ever non-zero alongside a successfully validated API-key token.
func ParseBearerToken(secret []byte, creds CredentialStore, r *http.Request) (username string, apiKeyID uuid.UUID, hadToken, valid bool) {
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
	keyfunc := resolveTokenKey(r.Context(), secret, creds, &resolvedUsername, &isAPIKeyToken, &resolvedAPIKeyID)

	token, err := jwt.ParseWithClaims(tokenString, claims, keyfunc, jwt.WithExpirationRequired())
	if err != nil || !token.Valid {
		return "", uuid.Nil, true, false
	}

	if !isAPIKeyToken {
		if !loginSessionActive(r.Context(), creds, claims.SessionID) {
			return "", uuid.Nil, true, false
		}

		return claims.Subject, uuid.Nil, true, true
	}

	if !TokenWithinLifetime(&claims.RegisteredClaims, time.Now()) {
		return "", uuid.Nil, true, false
	}

	return resolvedUsername, resolvedAPIKeyID, true, true
}

// loginSessionActive reports whether a login JWT whose "sid" claim is
// sessionID may still be used. It fails closed: a malformed sid, or a lookup
// error, counts as inactive. A token with no sid at all was issued before
// login sessions existed and is accepted until it expires (at most
// defaultTokenTTL after the upgrade); every token issued since carries one.
func loginSessionActive(ctx context.Context, sessions LoginSessionChecker, sessionID string) bool {
	if sessionID == "" {
		return true
	}

	id, err := uuid.Parse(sessionID)
	if err != nil {
		return false
	}

	active, err := sessions.LoginSessionActive(ctx, id)

	return err == nil && active
}
