package auth

import (
	"context"
	"net/http"

	"github.com/google/uuid"
	"nilswitt.dev/tileserve-go/internal/auth/jwt"
)

// AccessTokenAuthenticator authenticates bearer tokens issued by an
// external identity provider (see oidc.AccessTokenAuthenticator). handled
// is false for a token it doesn't recognize as its own, which then falls
// through to jwt.ParseBearerToken; err is non-nil for a token it does
// recognize but rejects.
type AccessTokenAuthenticator interface {
	AuthenticateAccessToken(ctx context.Context, raw string) (username string, handled bool, err error)
}

// Middleware authenticates a request's bearer token (see
// jwt.ParseBearerToken, which consults creds for API keys and login
// sessions) and stores the resolved username/API-key id in
// context for next, retrievable via UsernameFromContext/APIKeyIDFromContext.
// If requireToken is true, a missing token is rejected with 401 (this is
// what used to be called RequireAuth); if false, a missing token passes
// through anonymously (what used to be OptionalAuth) — either way, a
// present but invalid/expired token is always rejected. accessTokens, if
// non-nil, is tried first, letting an OIDC provider's access tokens be used
// directly as bearer tokens.
func Middleware(secret []byte, creds jwt.CredentialStore, accessTokens AccessTokenAuthenticator, next http.Handler, requireToken bool) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if accessTokens != nil && serveAccessToken(w, r, accessTokens, next) {
			return
		}

		username, apiKeyID, hadToken, valid := jwt.ParseBearerToken(secret, creds, r)
		if requireToken && !hadToken {
			http.Error(w, "missing bearer token", http.StatusUnauthorized)
			return
		}

		if hadToken && !valid {
			http.Error(w, "invalid or expired token", http.StatusUnauthorized)
			return
		}

		ctx := ContextWithUsername(r.Context(), username)
		if apiKeyID != uuid.Nil {
			ctx = ContextWithAPIKeyID(ctx, apiKeyID)
		}

		next.ServeHTTP(w, r.WithContext(ctx))
	})
}

// serveAccessToken hands r's bearer token to accessTokens and, if it
// handles the token, either rejects the request or serves next as the
// authenticated user, reporting true either way. It reports false (having
// written nothing) for a token accessTokens doesn't handle, or none at all.
func serveAccessToken(w http.ResponseWriter, r *http.Request, accessTokens AccessTokenAuthenticator, next http.Handler) bool {
	raw := jwt.BearerTokenFromRequest(r)
	if raw == "" {
		return false
	}

	username, handled, err := accessTokens.AuthenticateAccessToken(r.Context(), raw)
	if !handled {
		return false
	}

	if err != nil {
		http.Error(w, "invalid or expired token", http.StatusUnauthorized)
		return true
	}

	next.ServeHTTP(w, r.WithContext(ContextWithUsername(r.Context(), username)))

	return true
}
